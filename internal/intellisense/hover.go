package intellisense

import (
	"cmp"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// Hover is what an editor shows for a place in a document.
type Hover struct {
	Start, End int // what it is about
	Markdown   string
}

// Hover returns what there is to say about a place in a document: the CSS of a class, the
// value of the theme that a function stands for, what an option of @theme does, or what the
// braces in @source stand for.
func (s *System) Hover(d *Document, offset int) (h Hover, ok bool) {
	if w, _, ok := d.WordAt(offset); ok {
		if css := s.Rules(s.CSS(w.Text)); len(css) > 0 {
			return Hover{w.Start, w.End, fenced("css", s.Values.CSS(css, s.Indent))}, true
		}
		return h, false
	}
	sheet, ok := d.SheetAt(offset)
	if !ok {
		return h, false
	}
	for _, r := range d.References() {
		if offset < r.Start || offset > r.End {
			continue
		}
		value, ok := s.ThemeValue(r)
		if !ok {
			return h, false
		}
		text := fenced("css", s.Values.Annotated(value))
		if s.Version == 4 && strings.HasPrefix(r.Path, "--") {
			text = fenced("css", "@theme {\n"+s.Indent+r.Path+": "+s.Values.Annotated(value)+";\n}")
		}
		return Hover{r.Start, r.End, text}, true
	}
	if s.Version != 4 {
		return h, false
	}
	for _, o := range s.themeOptions(sheet) {
		if o.Start <= offset && offset <= o.End {
			return Hover{o.Start, o.End, o.Text}, true
		}
	}
	for _, m := range sourceRe.FindAllStringSubmatchIndex(sheet.Text, -1) {
		if start, end := m[2], m[3]; start <= offset && offset <= end {
			names := expanded(sheet.Text[start+1 : end-1])
			if len(names) < 2 {
				break
			}
			return Hover{start, end, "**Stands for " + number(len(names)) + "**\n" + fenced("plaintext", listed(names))}, true
		}
	}
	return h, false
}

func fenced(language, text string) string { return "```" + language + "\n" + text + "\n```" }

// maxListed is how many names an editor shows for a pattern.
const maxListed = 200

func listed(names []string) string {
	more := ""
	if len(names) > maxListed {
		names, more = names[:maxListed], "\n…"
	}
	return "- " + strings.Join(names, "\n- ") + more
}

var sourceRe = lazyregexp.New(`@source(?:\s+not)?\s*(?:inline\(\s*)?("[^"]+"|'[^']+')`)

// expanded returns the names that a pattern with braces stands for, each once.
func expanded(pattern string) (names []string) {
	if !strings.ContainsRune(pattern, '{') || !strings.ContainsRune(pattern, '}') {
		return nil
	}
	seen := map[string]bool{}
	for _, name := range tailwind4.ExpandBraces(pattern) {
		if name = strings.TrimSpace(name); name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	return names
}

// option is one of @theme, or of theme() in an @import.
type option struct {
	Start, End int
	Name, Text string
}

var (
	themeRe       = lazyregexp.New(`@theme\s+([^{;]+?)\s*\{`)
	importThemeRe = lazyregexp.New(`@(?:import|reference)\s[^;{]*?\btheme\(([^)]*)\)`)
)

// themeOptions returns the options in a stylesheet.
func (s *System) themeOptions(sheet Sheet) (all []option) {
	add := func(start, end int, isImport bool) {
		for _, name := range strings.Fields(sheet.Text[start:end]) {
			start += strings.Index(sheet.Text[start:], name)
			if text := cmp.Or(themeOptionText(name, isImport), s.themeVariantText(name)); text != "" {
				all = append(all, option{start, start + len(name), name, text})
			}
			start += len(name)
		}
	}
	for _, m := range themeRe.FindAllStringSubmatchIndex(sheet.Text, -1) {
		add(m[2], m[3], false)
	}
	for _, m := range importThemeRe.FindAllStringSubmatchIndex(sheet.Text, -1) {
		add(m[2], m[3], true)
	}
	return all
}

// themeOptionNames are the options of @theme.
var themeOptionNames = []string{"reference", "inline", "static", "default"}

// themeVariantText says what a variant does there, after `@import "go4wind/theme.css"`.
func (s *System) themeVariantText(name string) string {
	for _, part := range s.four.ThemeParts() {
		if part.Variant == name {
			return "These values are only for `" + name + ":`, so where this is on: `" + strings.TrimSpace(part.Media+" "+part.Selector) + "`"
		}
	}
	return ""
}

func themeOptionText(name string, isImport bool) string {
	these := "these values"
	if isImport {
		these = "the values of the theme there"
	}
	switch name {
	case "reference":
		return "The CSS gets no variables for " + these + ", only the classes that use them."
	case "inline":
		return "Classes have " + these + " themselves in their CSS, not `var(…)`."
	case "static":
		return "The CSS gets variables for all of " + these + ", also for those that nothing uses."
	case "default":
		return "A config or a plugin can change " + these + "."
	}
	return ""
}
