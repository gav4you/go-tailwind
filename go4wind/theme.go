package go4wind

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file finds pages that choose the dark theme themselves, while the classes with
// dark: go by the setting of the system:
//
//	<html class="dark">
//
// So the button for the dark theme changes nothing, or only the colors that come from
// CSS of the project's own. One line in the stylesheet makes these classes go by the page:
//
//	@custom-variant dark (&:where(.dark, .dark *));
//
// With Tailwind 3 it is darkMode in the config, and people miss it when they move to
// version 4.

// themes has the first places where the project chooses a theme.
type themes struct {
	isUsed    bool // there are classes with dark:
	class     *choice
	attribute *choice
}

// hasDarkTheme reports whether a stylesheet has values for dark: itself, in a `@theme dark`.
func hasDarkTheme(c *tailwind4.Compiler) bool {
	return slices.ContainsFunc(c.Editor().ThemeParts(), func(p tailwind4.ThemePart) bool { return p.Variant == "dark" && len(p.Values) > 0 })
}

// choice is where a page or a script sets the class dark or the attribute data-theme.
type choice struct {
	*doc
	pos  int
	name string
}

var (
	darkRe = lazyregexp.New(`(?:^|:)dark:`)
	// themeRe matches whatever the next ones do.
	themeRe = lazyregexp.New(`data-(?:set-|toggle-|choose-)?theme|\.\s*theme\s*=|(?:add|toggle)(?:Class)?(?:\(\s*["'` + "`" + `]|\s+\.)dark|\badd\(\s*\w*[tT]heme|[{,\s:-]dark\s*[:=]|[?:]\s*["'` + "`" + `]dark["'` + "`" + `]`)
	// setClassRe matches classList.add("dark"), toggleClass("dark"), classList.add(theme), classList.add(isDark ? "dark" : "light"),
	// and "add .dark to <html/>" of hyperscript.
	setClassRe = lazyregexp.New(`\.\s*(?:add|toggle)(?:Class)?\(\s*["'` + "`" + `](dark)["'` + "`" + `]|\bclassList\s*\.\s*add\(\s*(\w*[tT]heme)\s*\)|\b(?:add|toggle)\s+\.(dark)\s+(?:to|on)\b` +
		`|\bclassList\s*\.\s*add\((?:[^()\n]|\([^()\n]*\))*\?\s*(?:["'` + "`" + `]\w+["'` + "`" + `]\s*:\s*)?["'` + "`" + `](dark)["'` + "`" + `]`)
	bindClassRe = lazyregexp.New(`<(?:html|body)\s(?:[^<>]*[\s:-])?class(?:\s*=\s*["'][^"'<>]*[{,]\s*(dark)\s*:|[-:](dark)\s*=)`) // :class="{ dark: isDark }"
	pageThemeRe = lazyregexp.New(`<(?:html|body)\s(?:[^<>]*\s)?(data-theme)\s*=\s*["'](?:dark|light)["']`)
	setThemeRe  = lazyregexp.New(`\bsetAttribute\(\s*["'` + "`" + `](data-theme)["'` + "`" + `]|\bdataset\s*\.\s*(theme)\s*=[^=]`)
	darkTextRe  = lazyregexp.New(`["'` + "`" + `]dark["'` + "`" + `]`)
	darkRuleRe  = lazyregexp.New(`\[data-theme=["']?dark["']?\]`)
	setDarkRe   = lazyregexp.New(`@custom-variant\s+dark\b|\bdarkMode\b`)
	systemRe    = lazyregexp.New(`@custom-variant\s+dark\b|\bdarkMode["']?\s*:\s*["']media["']`)
	// turnOnRe matches styles.ThemeSwitch = true, of package go4windhttp.
	turnOnRe = lazyregexp.New(`(?m)^[^/\n]*\.(ThemeSwitch)\s*=\s*true\b`)
	// darkButtonRe matches a button for the script behind it, or for theme-change, and darkBoxRe
	// a list or a box for it if the page has darkValueRe.
	darkButtonRe = lazyregexp.New(`\s(data-(?:set|toggle)-theme)\s*=\s*["'][^"'<>]*\bdark\b`)
	darkBoxRe    = lazyregexp.New(`\s(data-(?:set|choose)-theme)\b`)
	darkValueRe  = lazyregexp.New(`\bvalue\s*=\s*["'](?:\* )?dark["']|<option[^<>]*>\s*dark\b`)
	// chooseRe matches what a script has that asks somebody, or remembers what they chose.
	// Others only do what the system says.
	chooseRe = lazyregexp.New(`(?i)localStorage|sessionStorage|cookie|\bon[\s:]?click|@click|["']click["']`)
)

// look notes what a file has of this.
func (t *themes) look(c *checker, d *doc, lists []list) {
	src := d.src
	hasDark := strings.Contains(src, "dark")
	t.isUsed = t.isUsed || hasDark && slices.ContainsFunc(lists, func(l list) bool {
		return slices.ContainsFunc(l.Words, func(w classfind.Word) bool {
			return darkRe.MatchString(w.Text) && c.Exists(w.Text) && !c.isIgnored(w.Text)
		})
	})
	if t.class != nil || d.isApart {
		return
	}
	isPage := filepath.Ext(d.file) != ".go"
	if at := turnOnRe.FindStringSubmatchIndex(src); at != nil && !isPage {
		t.class = &choice{d, at[2], "ThemeSwitch"}
		return
	}
	if !hasDark && !strings.Contains(src, "theme") {
		return
	}
	if isPage {
		for _, l := range lists {
			for _, w := range l.Words {
				if l.Kind == classfind.Attr && w.Text == "dark" && c.isAround(d, w.Pos) {
					t.class = &choice{d, w.Pos, "dark"}
					return
				}
			}
		}
	}
	if !isPage && !strings.Contains(src, "dark:") || !themeRe.MatchString(src) { // without dark: it can be for a page without Tailwind
		return
	}
	src, _ = c.boxes(d)
	isChosen := func() bool { return chooseRe.MatchString(src) }
	if at := setClassRe.FindStringSubmatchIndex(src); at != nil && isChosen() && (at[4] < 0 || darkTextRe.MatchString(src)) {
		t.class = &choice{d, max(at[2], at[4], at[6], at[8]), "dark"}
	} else if at := bindClassRe.FindStringSubmatchIndex(src); at != nil {
		t.class = &choice{d, max(at[2], at[4]), "dark"}
	} else if t.attribute != nil {
	} else if at := pageThemeRe.FindStringSubmatchIndex(src); at != nil {
		t.attribute = &choice{d, at[2], "data-theme"}
	} else if at := darkButtonRe.FindStringSubmatchIndex(src); at != nil {
		t.attribute = &choice{d, at[2], src[at[2]:at[3]]}
	} else if at := darkBoxRe.FindStringSubmatchIndex(src); at != nil && darkValueRe.MatchString(src) {
		t.attribute = &choice{d, at[2], src[at[2]:at[3]]}
	} else if at := setThemeRe.FindStringSubmatchIndex(src); at != nil && isChosen() && (darkTextRe.MatchString(src) || darkRuleRe.MatchString(c.sheet)) {
		t.attribute = &choice{d, max(at[2], at[4]), "data-theme"}
	}
}

// isAround reports whether the element with a class at pos is the whole page, or has
// classes with dark: in it.
func (c *checker) isAround(d *doc, pos int) bool {
	plain, all := c.boxes(d)
	return slices.ContainsFunc(all, func(b *box) bool {
		return b.start < pos && pos < b.end && b.classNameAt() < 0 &&
			(b.tag == "html" || b.tag == "body" || strings.Contains(plain[b.end:max(b.end, b.inside)], "dark:"))
	})
}

// goesBySystem reports whether dark: is for the setting of the system, and for nothing
// that a page can set.
func (c *checker) goesBySystem() (bool, error) {
	name := "dark:" + c.Full("hidden") // no other class starts with it
	if lead := c.lead(); lead != "" {
		name = lead + "dark:hidden"
	}
	css, err := c.build([]string{name})
	if err != nil {
		return false, err
	}
	nodes, err := nodesOf(css)
	if err != nil {
		return false, err
	}
	const system = " @media (prefers-color-scheme: dark)"
	rule := " ." + strings.ReplaceAll(name, ":", `\:`)
	places := placesOf(nodes, rule, "")
	return len(places) == 1 && (places[0] == rule+system || places[0] == system+rule), nil
}

// placesOf returns what is around each declaration that a rule has.
func placesOf(nodes []*tailwind4.TreeNode, rule, around string) (places []string) {
	for _, n := range nodes {
		switch {
		case n.Type == "rule":
			places = append(places, placesOf(n.Nodes, rule, around+" "+n.Selector)...)
		case n.Type == "atrule" && n.Name == "layer":
			places = append(places, placesOf(n.Nodes, rule, around)...)
		case n.Type == "atrule":
			places = append(places, placesOf(n.Nodes, rule, around+" @"+n.Name+" "+n.Params)...)
		case n.Type == "decl" && strings.Contains(around, rule):
			places = append(places, around)
		}
	}
	return places
}

// saysDark reports whether the project says itself that dark: goes by the system, as with
// darkMode: "media", or whether another stylesheet, the config of one or a page that loads
// Tailwind itself says what it goes by: then the pages can be for that.
func (m *missing) saysDark() (says bool) {
	m.walk(func(name string) {
		isConfig, isSheet := configRe.MatchString(path.Base(name)), filekind.IsStylesheet(name)
		if says || !isConfig && !isSheet && !filekind.IsCode(name) {
			return
		}
		file, err := os.ReadFile(filepath.FromSlash(name))
		if err != nil {
			return
		}
		text := string(file)
		switch says = setDarkRe.MatchString(text); {
		case m.inputs[name] || isConfig && m.version == 4: // which can be one that is left over
			says = says && systemRe.MatchString(classfind.WithoutComments(text))
		case isConfig:
		case isSheet:
			s, _ := filekind.FindSign(text)
			says = says || strings.Contains(text, "@config") || m.version == 4 && s.Kind == filekind.Loads3
		default:
			says = says && cdnRe.MatchString(text)
		}
	})
	return says
}

// problems returns the problem, if there is one: one line corrects it for all pages.
func (t *themes) problems(c *checker) (map[string][]Problem, error) {
	at := t.class
	if at == nil {
		at = t.attribute
	}
	if at == nil || !t.isUsed && !c.darkTheme || c.isIgnored(at.name) {
		return nil, nil
	}
	unswitched := "the classes with dark:"
	if !t.isUsed {
		unswitched = `the values of "@theme dark"`
	}
	if c.missing.version == 3 && (c.separator != ":" || c.Full("") != "") {
		return nil, nil // the class has the prefix there
	}
	if is, err := c.goesBySystem(); !is || err != nil || c.missing.saysDark() {
		return nil, err
	}
	p := Problem{File: display(at.file), Class: at.name}
	p.Line, p.Column = position(at.src, at.pos)
	where := "tailwind.config.js"
	if c.plugins != "" {
		where = display(c.plugins)
	}
	add := `add "@custom-variant dark (&:where(.dark, .dark *));" to `
	switch isClass := at == t.class; {
	case c.missing.version == 3 && isClass:
		add = `set darkMode: "selector" in `
	case c.missing.version == 3:
		add = `set darkMode: ["selector", "[data-theme=dark]"] in `
	case !isClass:
		add = `add "@custom-variant dark (&:where([data-theme=dark], [data-theme=dark] *));" to `
	}
	p.Message = strconv.Quote(at.name) + " doesn't switch " + unswitched + ", because these go by the setting of the system; " + add + where
	return map[string][]Problem{at.file: {p}}, nil
}
