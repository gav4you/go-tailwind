package go4wind

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lsp"
	"github.com/gav4you/go4wind/internal/mcp"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file has the questions that an assistant can ask. That about files is in mcpserver_check.go.

// An assistant pays for each word of an answer, so there is a limit to them, in characters.
const (
	longestAnswer = 20_000
	longestList   = 6_000 // of classes that were found
	longestRule   = 2_000
	shortRule     = 400 // of one of the classes that were found
	mostProblems  = 50
	noLimit       = 1 << 30
)

func (s *mcpServer) tools() []mcp.Tool {
	file := mcp.Argument{Name: "file", Kind: mcp.Text, Description: "A file that the classes are for, such as web/index.templ. It is only needed if the folder has several projects with Tailwind CSS"}
	tools := []mcp.Tool{{
		Name: "explain_classes", Title: "Explain class names",
		Description: "Says what each class name does in this project: its CSS with the values of the project's theme, or that there is no such class, and which one could be meant. It also says which of the classes have no effect together, and which have a shorter form.",
		Takes: []mcp.Argument{{
			Name: "classes", Kind: mcp.List, IsNeeded: true,
			Description: `The class names of an element, such as ["px-4", "md:hover:bg-brand/50"]`,
		}, {Name: "whole", Kind: mcp.Switch, Description: "Whether to have long CSS to its end, such as that of prose. The answer can get very long"}, file},
		Call: s.explain,
	}, {
		Name: "find_classes", Title: "Find class names",
		Description: "Finds the class names and variants that this project has. For CSS, such as \"padding: 18px; color: #ff3e00\" or whole rules with selectors and @media, it returns the classes that do the same, and those that are nearest to it in the project's theme. For words, such as \"truncate text\", \"scroll-snap-type\" or \"brand\", it returns the classes that have them in their name or in their CSS.",
		Takes: []mcp.Argument{
			{Name: "query", Kind: mcp.Text, IsNeeded: true, Description: "CSS declarations or rules, or words"},
			{Name: "limit", Kind: mcp.Number, Description: "How many of the classes with the words to describe at most. It is 20 if you leave it out"},
			file,
		},
		Call: s.search,
	}, {
		Name: "show_theme", Title: "Show the project's theme",
		Description: "Says which version of Tailwind CSS the project has, and what is special about it: its own colors, fonts, sizes, breakpoints, variants and classes, and which of Tailwind's own are missing. With about, it lists all values of one part, also Tailwind's own.",
		Takes: []mcp.Argument{
			{Name: "about", Kind: mcp.Text, OneOf: intellisense.Parts, Description: "The only part to list, with all that there is of it"},
			file,
		},
		Call: s.show,
	}, {
		Name: "check_files", Title: "Check files for mistakes with classes",
		Description: "Reports the mistakes with Tailwind CSS in files, as they are saved: class names that do not exist, that the build does not find or that have no effect, values that the theme does not have, and what stops the build of a stylesheet. It says where each one is and what could be meant. Call it after changes to templates, components and stylesheets.",
		Takes:       []mcp.Argument{{Name: "files", Kind: mcp.List, Description: "The files or folders to check, such as [\"web/index.templ\"]. Without them it checks the whole project"}},
		Call:        s.check,
	}}
	for i := range tools {
		call := tools[i].Call
		tools[i].Call = func(a mcp.Arguments) (answer string, err error) {
			err = guard(func() (err error) {
				answer, err = call(a)
				return err
			})
			for _, note := range s.notes {
				answer += "\nNote: " + note + "\n"
			}
			s.notes = nil
			if err != nil {
				return "", errors.New(s.said(err))
			}
			return answer, nil
		}
	}
	return tools
}

// ---- explain_classes ----

func (s *mcpServer) explain(a mcp.Arguments) (string, error) {
	classes, pieces := classesIn(a.List("classes"))
	if len(classes) == 0 {
		return "", errors.New("there are no class names in that")
	}
	p, about, err := s.project(a.Text("file"))
	if err != nil {
		return "", err
	}
	longest, longestRule := longestAnswer, longestRule
	if a.Switch("whole") {
		longest, longestRule = noLimit, noLimit
	}
	c := s.checkedOf(p, false)
	var b strings.Builder
	b.WriteString(about)
	for i, class := range classes {
		if b.Len() > longest {
			fmt.Fprintf(&b, "… and %d more class names. Ask about fewer at once\n", len(classes)-i)
			break
		}
		b.WriteString(s.explainOne(p, c, class, longestRule) + "\n")
	}
	before := "  "
	for i, about := range s.together(p, c, pieces) {
		if i == 0 && len(classes) > 1 {
			b.WriteString("\nOn the same element:\n")
			before = "- "
		} else if b.Len() > longest {
			b.WriteString("- …\n")
			break
		}
		b.WriteString(before + shortened(about, longestRule) + "\n")
	}
	return b.String(), nil
}

// asPage is the name for a piece of a page that has none.
const asPage = "classes.html"

// classesIn returns the class names in some texts, each of them once, and the pieces of a page that
// have them. A text can be such a piece, or a class attribute. Names alone are for one element.
func classesIn(texts []string) (classes, pieces []string) {
	add := func(classes *[]string, class string) {
		if class != "" && !slices.Contains(*classes, class) {
			*classes = append(*classes, class)
		}
	}
	var names []string
	for _, text := range texts {
		if isPage(text) {
			page := text
			if !strings.Contains(page, "<") {
				page = "<p " + page + ">"
			}
			if lists := classfind.Find(asPage, page); len(lists) > 0 {
				for _, list := range lists {
					for _, w := range list.Words {
						add(&classes, w.Text)
					}
				}
				pieces = append(pieces, page)
				continue
			}
		}
		for _, word := range strings.Fields(text) {
			name := strings.TrimPrefix(strings.Trim(word, `"'`+"`,"), ".")
			add(&classes, name)
			add(&names, name)
		}
	}
	if len(names) > 0 {
		list := strings.Join(names, " ")
		quote := `"`
		if strings.Contains(list, quote) { // as in content-["x"]
			quote = "'"
		}
		pieces = append(pieces, "<p class="+quote+list+quote+">")
	}
	return classes, pieces
}

// isPage reports whether a text is a piece of a page or an attribute. In class names = and < are
// in brackets, as in data-[state=open]:flex.
func isPage(text string) bool {
	depth := 0
	for _, c := range text {
		switch c {
		case '[', '(':
			depth++
		case ']', ')':
			depth--
		case '=', '<':
			if depth <= 0 {
				return true
			}
		}
	}
	return false
}

// explainOne says what a class does.
func (s *mcpServer) explainOne(p *editorProject, c *askedProject, class string, longestRule int) string {
	system := p.system
	isExcluded := system.IsExcluded(class)
	if rule := system.Rule(class); rule != "" && !isExcluded {
		if c.c != nil && !c.c.Exists(class) { // it is only there for older projects, or no browser can read its value
			f := c.c.Judge(class)
			if bad := c.c.badValueOf(class); bad != nil {
				f = bad.finding()
			}
			return class + " " + shortened(rule, longestRule) + "\n  " + c.c.message(class, f)
		}
		return class + " " + shortened(rule, longestRule)
	}
	if file := system.Own(class); file != "" {
		about := "is a class of the project, with rules in " + s.nameOf(file)
		if rule := ownRule(system, class, file); rule != "" {
			return class + " " + shortened(rule, longestRule) + "\n  It " + about
		}
		return class + " " + about
	}
	switch {
	case isExcluded:
		return class + ": the project excludes this class, so there is no CSS for it"
	case c.c == nil:
		return class + ": there is no such class in Tailwind CSS"
	case system.IsMark(class):
		mark, name, isNamed := strings.Cut(class, "/")
		if system.Version == 3 { // tw-group is for group-hover:tw-flex, and tw:group for tw:group-hover:flex
			mark = strings.TrimPrefix(mark, system.Prefix)
		}
		if mark += "-hover"; isNamed {
			mark += "/" + name
		}
		return class + ": has no CSS of its own. It marks an element, so that others can have variants such as " + mark + ":"
	case c.c.Exists(class):
		return class + ": there is no CSS for this class itself, but the project's stylesheets, scripts or variants look for it"
	}
	if f := c.c.Judge(class); f.Likely || len(f.Suggestions) > 0 {
		message := c.c.message(class, f)
		if rest, ok := strings.CutPrefix(message, `unknown class "`+class+`"`); ok {
			message = "there is no such class" + rest
		}
		return class + ": " + message
	}
	return class + ": there is no such class, neither in Tailwind CSS nor in the project's stylesheets"
}

// ownRule returns what a class of the project does, which file has rules for.
func ownRule(system *intellisense.System, class, file string) string {
	return system.OwnRule(class, func() []*tailwind4.TreeNode {
		text, _ := jsmodule.FromDisk(file)
		return ownRules(class, file, string(text))
	})
}

// shortened cuts off a long rule.
func shortened(rule string, longest int) string {
	if len(rule) <= longest+50 {
		return rule
	}
	end := strings.LastIndexByte(rule[:longest], ' ')
	if end < longest/2 { // it is a long word, such as an image in a data URL
		for end = longest; !utf8.RuneStart(rule[end]); end-- {
		}
	}
	return fmt.Sprintf("%s … (%d more characters)", rule[:end], utf8.RuneCountInString(rule[end:]))
}

// together returns what is to say about the classes that are together on an element, in some pieces
// of a page.
func (s *mcpServer) together(p *editorProject, c *askedProject, pieces []string) (all []string) {
	for _, text := range pieces {
		j := &toLook{
			doc: &editorDoc{text: lsp.NewText(text, false)}, project: p, o: p.o, name: asPage, text: text, settings: s.settings.forDocs, root: s.settings.Tailwind.RootFontSize,
			severities: map[string]string{unknownClass: "ignore", invalidValue: "ignore", hiddenClass: "ignore", buildError: "ignore"},
		}
		found, _ := c.look(j, func([]intellisense.Problem) {})
		for _, one := range found {
			if text := about(one); !slices.Contains(all, text) {
				all = append(all, text)
			}
		}
	}
	return all
}

// about returns the message of a problem, with what to write in its place.
func about(p intellisense.Problem) string {
	text := p.Message
	var names []string
	for _, r := range p.Repairs {
		for _, e := range r.Edits {
			if e.Text != "" && !strings.Contains(text, e.Text) {
				names = append(names, e.Text)
			}
		}
	}
	if len(names) > 0 {
		text += ". In its place there can be " + strings.Join(names, " or ")
	}
	return text
}

// ---- find_classes ----

func (s *mcpServer) search(a mcp.Arguments) (string, error) {
	p, about, err := s.project(a.Text("file"))
	if err != nil {
		return "", err
	}
	s.countUsed(p)
	var b strings.Builder
	b.WriteString(about)
	isLong := false
	list := func(found []intellisense.Found) {
		for _, f := range found {
			b.WriteString(f.Name)
			if isLong = isLong || b.Len() > longestList; isLong {
				b.WriteByte('\n')
				continue
			}
			if f.File != "" {
				f.Rule = ownRule(p.system, f.Name, f.File)
			}
			if f.Rule != "" {
				b.WriteString(" " + shortened(f.Rule, shortRule))
			}
			if f.File != "" {
				b.WriteString(" in " + s.nameOf(f.File))
			}
			if len(f.Same) > 0 {
				b.WriteString("\n  the same: " + strings.Join(f.Same, " "))
			}
			if len(f.Near) == 1 && !isLong {
				b.WriteString("\n  near to it: " + f.Near[0].Name + " " + shortened(f.Near[0].Rule, shortRule))
			}
			b.WriteByte('\n')
		}
	}
	query := a.Text("query")
	if same, ok := p.system.FromCSS(query); ok {
		var classes []intellisense.Found
		for _, e := range same.Elements {
			var names []string
			for _, f := range e.Classes {
				names = append(names, f.Name)
				if f.Rule != "" && !slices.ContainsFunc(classes, func(other intellisense.Found) bool { return other.Name == f.Name }) {
					classes = append(classes, f)
				}
			}
			if p.sorter != nil {
				names = p.sorter.Names(names)
			}
			if e.Selector != "" {
				b.WriteString(e.Selector + ": ")
			}
			b.WriteString(strings.Join(names, " ") + "\n")
		}
		if len(classes) == 0 {
			b.WriteString("No class does that.\n")
		} else {
			b.WriteByte('\n')
		}
		list(classes)
		if len(classes) == 1 && len(classes[0].Near) > 1 {
			b.WriteString("\nNearest to it in the theme:\n")
			list(classes[0].Near)
		}
		if len(same.Notes) > 0 {
			b.WriteByte('\n')
		}
		for _, note := range same.Notes {
			b.WriteString("Note: " + note + "\n")
		}
		return b.String(), nil
	}
	const usual, most = 20, 200
	found := p.system.Find(query, min(cmp.Or(a.Number("limit"), usual), most))
	if len(found.Found) == 0 {
		return about + fmt.Sprintf("No class or variant has %q in its name or in its CSS. Try another word, or the CSS that you need, such as \"scroll-snap-type: x\".\n", query), nil
	}
	list(found.Found)
	if found.More > 0 {
		rows, more := found.Rows, ""
		const most = 60
		if len(rows) > most {
			rows, more = rows[:most], " …"
		}
		fmt.Fprintf(&b, "\nand %d more: %s%s\n", found.More, strings.Join(rows, " "), more)
	}
	return b.String(), nil
}

// ---- show_theme ----

func (s *mcpServer) show(a mcp.Arguments) (string, error) {
	p, about, err := s.project(a.Text("file"))
	if err != nil {
		return "", err
	}
	s.checkedOf(p, false)
	part := a.Text("about")
	answer := p.system.About(part)
	if answer == "" {
		answer = "There is nothing about " + part + " in the theme.\n"
	}
	return about + "The project has " + s.sheetOf(p) + ".\n\n" + answer, nil
}
