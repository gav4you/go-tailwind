package go4wind

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestCheckComponents checks that Check says the same about a page when pieces of it are in
// components of templ, and classes in parameters, constants and functions. The pages are
// those of TestInBrowser, where a browser says whether it is true. With a seed for them in
// COMPONENTS_SEED there are others, and more.
func TestCheckComponents(t *testing.T) {
	seed, count := uint64(1), 300
	if text := os.Getenv("COMPONENTS_SEED"); text != "" {
		var err error
		if seed, err = strconv.ParseUint(text, 10, 64); err != nil {
			t.Fatal(err)
		}
		count = 4000
	}
	for _, version := range []int{3, 4} {
		t.Run(strconv.Itoa(version), func(t *testing.T) {
			t.Parallel()
			r := randomPages{Rand: rand.New(rand.NewPCG(seed, uint64(version))), version: version}
			var pages []markup
			for i := range count {
				var in []markup
				switch i % 5 {
				case 0:
					in = []markup{r.hovered()}
				case 1:
					in = []markup{r.focused()}
				case 2:
					in = []markup{r.field()}
				default:
					in = r.amid(r.text(1+r.IntN(4), false, false), false, false)
				}
				pages = append(pages, elem("main", nil, in...))
			}
			inHTML, inOne, inMany := &pieces{randomPages: r, isHTML: true}, &pieces{randomPages: r}, &pieces{randomPages: r, isCut: true}
			want := inHTML.check(t, pages)
			wrong := 0
			for name, in := range map[string]*pieces{"as a component": inOne, "in components": inMany} {
				got := in.check(t, pages)
				for i, page := range pages {
					if slices.Equal(want[i], got[i]) {
						continue
					}
					if wrong++; wrong <= 3 {
						t.Errorf("page %d:\n%s\n%s\n%s:\n%s\n%s", i, page, strings.Join(want[i], "\n"), name, strings.Join(got[i], "\n"), in.text(i))
					}
				}
			}
			all := len(slices.Concat(want...))
			t.Logf("with Tailwind %d: %d compared, %d wrong, with %d problems, and cut into %d components", version, 2*len(pages), wrong, all, inMany.count)
			if all < count/3 {
				t.Error("Check says next to nothing about these pages")
			}
		})
	}
}

// pieces writes pages to files, whole or as components.
type pieces struct {
	randomPages
	isHTML, isCut bool
	count         int // of the components
	files         map[string][]piece
}

// piece is a line of a file, and where it is in which page.
type piece struct {
	text       string
	page, line int
}

// branch is an element or a text of a page.
type branch struct {
	line       int
	start, end string
	in         []*branch
}

var startRe = regexp.MustCompile(`^<(\w+)`)

// branches returns what is in a page from a line on, up to the end of the element.
func branches(p markup, at int) (all []*branch, next int) {
	for at < len(p) {
		text := strings.TrimLeft(p[at], "\t")
		if strings.HasPrefix(text, "</") {
			break
		}
		at++
		b := &branch{line: at, start: text}
		if tag := startRe.FindStringSubmatch(text); tag != nil && tag[1] != "img" && tag[1] != "input" {
			b.in, at = branches(p, at)
			b.end = strings.TrimLeft(p[at], "\t")
			at++
		}
		all = append(all, b)
	}
	return all, at
}

// target is where something is written.
type target struct {
	page         int
	folder, file string
	depth        int
}

func (at target) deeper() target {
	at.depth++
	return at
}

func (at target) line(from int, text string) piece {
	return piece{strings.Repeat("\t", at.depth) + text, at.page, from}
}

func (c *pieces) add(at target, lines ...piece) {
	if c.files[at.file] == nil {
		c.files[at.file] = []piece{{text: "package " + at.folder}, {text: `import ("fmt"; "strings"; "example.com/shop/ui")`}}
	}
	c.files[at.file] = append(c.files[at.file], lines...)
}

// component writes a component.
func (c *pieces) component(at target, name string, in ...piece) {
	at.depth = 0
	c.add(at, slices.Concat([]piece{at.line(0, "templ "+name+" {")}, in, []piece{at.line(0, "}")})...)
}

// all returns the lines for pieces of a page.
func (c *pieces) all(at target, in []*branch) (lines []piece) {
	for _, b := range in {
		switch {
		case !strings.HasPrefix(b.start, "<"):
			lines = append(lines, at.line(b.line, strings.ReplaceAll(b.start, "{{ .Name }}", "{ name }")))
		case c.isCut && c.IntN(3) == 0:
			lines = append(lines, c.cut(at, b)...)
		default:
			lines = append(lines, b.element(at, b.start, c.all(at.deeper(), b.in))...)
		}
	}
	return lines
}

func (b *branch) element(at target, start string, in []piece) []piece {
	lines := append([]piece{at.line(b.line, start)}, in...)
	if b.end != "" {
		lines = append(lines, at.line(b.line, b.end))
	}
	return lines
}

// value writes classes as a string of Go, in one of many ways.
func (c *pieces) value(classes []string) string {
	i := c.IntN(len(classes) + 1)
	first, rest := strings.Join(classes[:i], " "), strings.Join(classes[i:], " ")
	switch c.IntN(6) {
	case 0:
		return "`" + first + " " + rest + "`"
	case 1:
		return fmt.Sprintf("%q + %q", first+" ", rest)
	case 2:
		return fmt.Sprintf("strings.Join([]string{%q, %q}, \" \")", first, rest)
	case 3:
		return fmt.Sprintf("fmt.Sprintf(\"%%s %s\", %q)", rest, first)
	}
	return strconv.Quote(strings.Join(classes, " "))
}

// cut writes a component for an element, and returns the lines that call it.
func (c *pieces) cut(at target, b *branch) []piece {
	c.count++
	n := strconv.Itoa(c.count)
	to, from := target{at.page, at.folder, at.folder + "/more.templ", 1}, ""
	if at.folder == "views" && c.IntN(2) == 0 {
		to.folder, to.file, from = "ui", "ui/ui.templ", "ui."
	}

	// The first classes stay in the component
	var classes []string
	if m := classesRe.FindStringSubmatch(b.start); m != nil {
		classes = strings.Fields(m[1])
	}
	own := c.IntN(len(classes) + 1)
	given := classes[own:]
	var value []string
	if own > 0 {
		value = append(value, c.value(classes[:own]))
	}
	params, args, attrs := "name, class string", `name, ""`, ""
	inCode := func(before, line string, after ...string) {
		code := target{at.page, to.folder, to.folder + "/classes.go", 0}
		c.add(code, code.line(0, before), code.line(b.line, line))
		for _, text := range after {
			c.add(code, code.line(0, text))
		}
	}
	switch how := c.IntN(6); {
	case len(given) == 0:
	case how == 0:
		value = append(value, "K"+n)
		inCode("const K"+n+" =", c.quoted(given))
	case how == 1:
		value, args = append(value, "k"+n+"(class)"), `name, "large"`
		inCode("func k"+n+`(size string) string { switch size { case "large":`, "return "+c.value(given), "}", `return ""`, "}")
	case how == 2:
		value = append(value, "p.Class")
		params, args = "p Props", from+"Props{Name: name, Class: "+c.value(given)+"}"
	case how == 3 && own == 0:
		params, args, attrs = "name string, attrs templ.Attributes", `name, templ.Attributes{"class": `+c.value(given)+"}", " { attrs... }"
	default:
		value, args = append(value, "class"), "name, "+c.value(given)
	}
	start := strings.TrimSuffix(classesRe.ReplaceAllString(b.start, ""), ">") + attrs
	switch list := strings.Join(value, ", "); {
	case list == "":
	case c.IntN(3) == 0:
		start += " class={ templ.Classes(" + list + ") }"
	default:
		start += " class={ " + list + " }"
	}

	// Some of what is in the element stays there too, and the rest comes from the page
	first := c.IntN(len(b.in) + 1)
	last := first + c.IntN(len(b.in)-first+1)
	inner := to.deeper()
	lines, rest := c.all(inner, b.in[:first]), b.in[first:last]
	var call []piece
	switch isGiven := c.IntN(4) == 0; {
	case len(rest) == 0:
	case isGiven && params != "p Props":
		params, args = params+", in templ.Component", args+", in"+n+"(name)"
		lines = append(lines, inner.line(0, "@in"))
		of := target{at.page, at.folder, at.folder + "/more.templ", 1}
		c.component(of, "in"+n+"(name string)", c.all(of, rest)...)
	default:
		lines, call = append(lines, inner.line(0, "{ children... }")), c.all(at.deeper(), rest)
	}
	lines = append(lines, c.all(inner, b.in[last:])...)
	if params == "p Props" {
		lines = append([]piece{inner.line(0, "{{ name := p.Name }}")}, lines...)
	}
	c.component(to, "C"+n+"("+params+")", b.element(to, start+">", lines)...)
	name := "@" + from + "C" + n + "(" + args + ")"
	if call == nil {
		return []piece{at.line(b.line, name)}
	}
	return slices.Concat([]piece{at.line(b.line, name+" {")}, call, []piece{at.line(0, "}")})
}

func (c *pieces) quoted(classes []string) string { return strconv.Quote(strings.Join(classes, " ")) }

// text returns the lines that are from a page.
func (c *pieces) text(page int) string {
	var all []string
	for name, lines := range c.files {
		for i, p := range lines {
			if p.page == page && i > 1 {
				all = append(all, fmt.Sprintf("%s:%5d: %s\n", name, i+1, p.text))
			}
		}
	}
	slices.Sort(all)
	return strings.Join(all, "")
}

var inLinesRe = regexp.MustCompile(` in [^"]*? cuts nothing off`)

// check returns the problems in each page.
func (c *pieces) check(t *testing.T, pages []markup) [][]string {
	t.Helper()
	c.files = map[string][]piece{}
	for i, p := range pages {
		at := target{i, "views", fmt.Sprintf("views/%d.templ", i), 1}
		if c.isHTML {
			at.file = fmt.Sprintf("views/%d.html", i)
			c.files[at.file] = []piece{}
			for n, text := range p {
				c.files[at.file] = append(c.files[at.file], piece{text, i, n + 1})
			}
			continue
		}
		in, _ := branches(p, 0)
		c.component(at, fmt.Sprintf("Page%d(name string)", i), c.all(at, in)...)
	}
	const props = "type Props struct{ Name, Class string }\n"
	files := map[string]string{
		"go.mod":         "module example.com/shop\n",
		"in.css":         `@import "tailwindcss" source(none); @source "./views"; @source "./ui";`,
		"ui/props.go":    "package ui\n\n" + props,
		"views/props.go": "package views\n\n" + props,
	}
	if c.version == 3 {
		files["in.css"] = "@tailwind base; @tailwind components; @tailwind utilities;"
		files["tailwind.config.js"] = "module.exports = { content: ['./{views,ui}/*.{templ,go,html}'], future: { hoverOnlyWhenSupported: true } }"
	}
	for name, lines := range c.files {
		var text strings.Builder
		for _, p := range lines {
			text.WriteString(p.text + "\n")
		}
		files[name] = text.String()
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Check(Options{Dir: dir, Input: filepath.Join(dir, "in.css")}, CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	all := make([][]string, len(pages))
	for _, p := range res.Problems {
		if strings.Contains(p.Message, " no effect next to ") || strings.Contains(p.Message, " no effect on the <") || strings.HasPrefix(p.Message, "unknown ") {
			continue // these depend on where the classes are
		}
		name, err := filepath.Rel(dir, p.File)
		if err != nil {
			t.Fatal(err)
		}
		at := c.files[filepath.ToSlash(name)][p.Line-1]
		if at.line == 0 {
			t.Errorf("there is nothing of a page in this line: %s", p)
		}
		all[at.page] = append(all[at.page], fmt.Sprintf("line %3d: %s", at.line, inLinesRe.ReplaceAllString(p.Message, " cuts nothing off")))
	}
	for i, of := range all {
		slices.Sort(of)
		all[i] = slices.Compact(of)
	}
	return all
}
