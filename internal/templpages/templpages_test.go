package templpages

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// pagesOf returns the pages of a project. Its files are in one string, each after a line
// "-- name --".
func pagesOf(t testing.TB, files string) []*Page {
	t.Helper()
	dir := t.TempDir()
	var names []string
	for _, part := range strings.Split("\n"+files, "\n-- ")[1:] {
		name, text, _ := strings.Cut(part, " --\n")
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		names = append(names, file)
	}
	var all []*Page
	New(names, os.ReadFile).Pages(func(p *Page) { all = append(all, p) })
	for _, p := range all {
		check(t, p, os.ReadFile)
	}
	return all
}

// check tests what is true of any page.
func check(t testing.TB, p *Page, read func(string) ([]byte, error)) {
	t.Helper()
	for i, tag := range p.Tags {
		if tag.Around >= i || tag.Start >= tag.End || tag.End > tag.Inside || tag.Inside > len(p.Text) {
			t.Fatalf("the tag %+v is not right in\n%s", tag, p.Text)
		}
		if tag.Around >= 0 {
			if up := p.Tags[tag.Around]; tag.Start < up.End || tag.Inside > up.Inside {
				t.Fatalf("the tag %+v is not in %+v in\n%s", tag, up, p.Text)
			}
		}
		if text := p.Text[tag.Start:tag.End]; tag.Name != "" && !strings.HasPrefix(text, "<"+tag.Name) || !strings.HasSuffix(text, ">") {
			t.Fatalf("%q is not the tag of %s in\n%s", text, tag.Name, p.Text)
		}
	}
	for _, one := range p.parts {
		file, from := p.Source(one.at)
		src, err := read(file)
		if err != nil || from > len(src) {
			t.Fatalf("a part of the page is from %s:%d", file, from)
		}
		if one.isPlain && one.at < len(p.Text) && p.Text[one.at] != src[from] {
			t.Fatalf("%q in the page is not %q in the file", p.Text[one.at:min(one.at+20, len(p.Text))], src[from:min(from+20, len(src))])
		}
	}
}

// texts returns the texts of pages, a line each.
func texts(pages []*Page) string {
	var all []string
	for _, p := range pages {
		all = append(all, strings.Join(strings.Fields(p.Text), " "))
	}
	return besideTagRe.ReplaceAllString(strings.Join(all, "\n"), "$1")
}

// besideTagRe matches the spaces next to a tag, or to what a page has for a condition or a
// loop.
var besideTagRe = regexp.MustCompile(` ?(</?\w[^<>]*[^<> ]>|</?\w+>|\{\{(?:if \.|range \.|else|else if \.|end)\}\}) ?`)

// TestPages has components, and the pages that they make.
func TestPages(t *testing.T) {
	for _, tt := range []struct{ name, files, want string }{
		{"one in the other", `
templ Button(class string) {
	<button class={ "px-3", class }>{ children... }</button>
}

templ Page(name string) {
	<main class="flex">
		@Button("px-2") {
			<span class="truncate">{ name }</span>
		}
	</main>
}`, `<main class="flex"><button class="px-3 px-2"><span class="truncate">{{.}}</span></button></main>`},
		{"alone", `
templ Button(class string, isBig bool) {
	<button class={ "px-3", class, templ.KV("text-lg", isBig) } disabled?={ isBig } type="button">Save</button>
}`, `<button class="px-3 {{.}} {{if .}}text-lg{{end}}" {{if .}}disabled{{end}} type="button">Save</button>`},
		{"fields", `
type Props struct {
	Class, Kind string
	Attrs templ.Attributes
	IsBig bool
}

templ Button(props Props) {
	if props.Kind != "" {
		<b>{ props.Kind }</b>
	} else {
		<i>none</i>
	}
	if props.IsBig {
		<b>big</b>
	}
	<button class={ "px-3 " + props.Class } { props.Attrs... }></button>
}

templ Page() {
	@Button(Props{})
	@Button(Props{Kind: "danger", Class: "m-2", IsBig: true, Attrs: templ.Attributes{"title": "Go", "hidden": true, "open": false}})
}`, `<i>none</i><button class="px-3 "></button><b>danger</b><b>big</b><button class="px-3 m-2" title="Go" hidden></button>`},
		{"a switch", `
templ Icon(kind string) {
	switch kind {
		case "a", "b":
			<i class="a"></i>
		case "c":
			<i class="c"></i>
		default:
			<i class="other"></i>
	}
}

templ Page() {
	@Icon("b")
	@Icon("x")
}

templ Any(kind string) {
	@Icon(kind)
}`, `
<i class="a"></i><i class="other"></i>
{{if .}}<i class="a"></i>{{else if .}}<i class="c"></i>{{else}}<i class="other"></i>{{end}}`},
		{"conditions", `
templ Page(a, b bool) {
	if a {
		<p class="a"></p>
	}
	if a {
		<p class="b"></p>
	} else if b {
		<p class="c"></p>
	} else {
		<p class="d"></p>
	}
	if class := ""; class != "" {
		<p class={ class }></p>
	}
	if true || a {
		<p class="e"></p>
	}
	if a && false {
		<p class="f"></p>
	}
}`, `{{if .}}<p class="a"></p>{{end}}{{if .}}<p class="b"></p>{{else if .}}<p class="c"></p>{{else}}<p class="d"></p>{{end}}<p class="e"></p>`},
		{"loops", `
var tabs = []struct{ Name, Class string }{{Name: "One", Class: "p-1"}, {Name: "Two"}}

templ Page(users []string) {
	for i, tab := range tabs {
		<a class={ tab.Class, templ.KV("first", i == 0) }>{ tab.Name }</a>
	}
	for _, user := range users {
		<b>{ user }</b>
	}
	for i := 0; i < 3; i++ {
		<i id={ i }></i>
	}
	for _, size := range []string{"p-3", "p-4"} {
		<u class={ size }></u>
	}
	for range nil {
		<s></s>
	}
}`, `<a class="p-1 first">One</a><a class="">Two</a>{{range .}}<b>{{.}}</b>{{end}}{{range .}}<i id="{{.}}"></i>{{end}}<u class="p-3"></u><u class="p-4"></u>`},
		{"attributes", `
templ Page(is bool, attrs templ.Attributes, name string) {
	<a class="a" if is { class="b" title="x" } else { rel={ name } }></a>
	<a { attrs... } class="c"></a>
	<a class="d" { attrs... }></a>
	<a data-x="{1}" checked @click="go()" { "data-" + name }={ name } href={ templ.URL("/a?b=1&c=\"") }/>
	<a class='e'></a>
	<a class=f></a>
	<input type="text" class={ templ.Classes("g", templ.SafeClass("h")) }/>
}`, `<a class="a"{{if .}}class="b" title="x"{{else}}rel="{{.}}"{{end}}></a><a {{.}} class="c"></a><a class="d" {{.}}></a><a data-x="{1}" checked @click="go()" {{.}} href="/a?b=1&c=&#34;"></a><a class='e'></a><a class=f></a><input type="text" class="g h">`},
		{"maps", `
var sizes = map[string]string{"sm": "text-sm px-2", "lg": "text-lg px-2"}

templ Page(size string, on bool) {
	<a class={ sizes["lg"] }></a>
	<a class={ sizes[size] }></a>
	<a class={ sizes["none"] }></a>
	<a class={ map[string]bool{"a": true, "b": false, "c": on} }></a>
	<a class={ sizeOf("sm") } id={ sizeOf("md") }></a>
}

func sizeOf(name string) string {
	if class, ok := sizes[name]; ok {
		return class
	}
	return "text-base"
}`, `<a class="text-lg px-2"></a><a class="{{if .}}text-sm px-2{{else if .}}text-lg px-2{{end}}"></a><a class=""></a><a class="a {{if .}}c{{end}}"></a><a class="text-sm px-2" id="text-base"></a>`},
		{"functions", `
func classOf(kind string, isBig bool) string {
	class := "base"
	switch kind {
	case "x":
		class += " x"
	default:
		class += " y"
	}
	if isBig {
		class = class + " big"
	}
	return class
}

func built(on bool) string {
	var b strings.Builder
	b.WriteString("one")
	b.WriteByte(' ')
	if on {
		b.WriteString("two")
	}
	return b.String()
}

func joined(names ...string) string {
	all := []string{"a"}
	for _, name := range names {
		if name == "skip" {
			continue
		}
		all = append(all, name)
	}
	return strings.Join(all, " ")
}

func early(kind string) (class string) {
	if kind == "" {
		return "none"
	}
	class = "some"
	return
}

func sprint(n int, name string) string { return fmt.Sprintf("grid-cols-%d %s 100%%", n, name) }

templ Page(is bool, name string) {
	<a class={ classOf("x", is) }></a>
	<a class={ classOf(name, true) }></a>
	<a class={ built(true) } id={ built(is) }></a>
	<a class={ joined("b", "skip", "c") }></a>
	<a class={ early("") } id={ early("x") } rel={ early(name) }></a>
	<a class={ sprint(3, name) }></a>
}`, `<a class="base x{{if .}} big{{end}}"></a><a class="base{{if .}} x{{else}} y{{end}} big"></a><a class="one two" id="one {{if .}}two{{end}}"></a><a class="a b c"></a><a class="none" id="some" rel="{{if .}}none{{else}}some{{end}}"></a><a class="grid-cols-3 {{.}} 100%"></a>`},
		{"other packages", `
-- go.mod --
module example.com/shop
-- ui/button.templ --
package ui

templ Button(kind Kind) {
	<button class={ kind.Class(), Base }></button>
}
-- ui/kinds.go --
package ui

type Kind int

const (
	Plain Kind = iota
	Danger
)

const Base = "rounded"

func (k Kind) Class() string {
	switch k {
	case Danger:
		return "red"
	}
	return "blue"
}
-- views/page.templ --
package views

import (
	b "example.com/shop/ui"
	"example.com/other/icons"
)

templ Page() {
	@b.Button(b.Danger)
	@b.Button(b.Plain)
	@icons.Icon("x")
	@icons.Box("y") {
		<p class={ b.Base }></p>
	}
}`, `<button class="red rounded"></button><button class="blue rounded"></button>{{template "Icon" .}}<div {{template "Box" .}}><p class="rounded"></p></div>`},
		{"merged", `
func cn(classes ...string) string { return twmerge.Merge(classes...) }

templ Page(class string) {
	<a class={ cn("px-3", "px-2") }></a>
	<a class={ utils.TwMerge("px-3", class) }></a>
	<a class={ other("px-3", "px-2") }></a>
}`, `<a class="px-3 px-2"></a><a class="px-3 {{.}}"></a><a class="{{.}}"></a>`},
		{"methods and fragments", `
type Card struct {
	Title string
}

templ (c Card) Body(class string) {
	<b class={ class }>{ c.Title }</b>
}

templ Page(content templ.Component, card Card) {
	@Card{Title: "A"}.Body("p-1")
	@card.Body("p-2")
	@templ.Fragment("x") {
		<i></i>
	}
	@handle.Once() {
		<u></u>
	}
	@content
	{! content }
	@templ.Raw("<b>")
	{ children... }
}`, `<b class="p-1">A</b><b class="p-2">{{.}}</b><i></i><u></u>{{template "content" .}} {{template "content" .}} {{template "Raw" .}} {{.}}`},
		{"code between", `
templ Page(is bool) {
	{{ class := "a" }}
	{{
		if is {
			class = "b"
		}
	}}
	<p class={ class }></p>
	for _, x := range []string{"c", "d"} {
		{{ class = x }}
	}
	<p class={ class }></p>
	if is {
		{{ class = "e" }}
	}
	<p class={ class }></p>
}`, `<p class="{{if .}}a{{else}}b{{end}}"></p><p class="d"></p>{{if .}}{{end}}<p class="{{if .}}d{{else}}e{{end}}"></p>`},
		{"text", `
// a comment
templ Page(name string) { // here too
	<!DOCTYPE html>
	<!-- <p class="x"></p> -->
	/* <p class="y"></p> */
	<p>If you like, { name }, write to ada@example.com or @Tag("b"). It is
	for <b>free</b><br>switch it off &amp; on</p>
	<script>if (a < b) { c("</p>", "</", "İİİİİİİİİİ") }</SCRIPT >
	<style type="text/css">a > b { color: red }</style>
	<textarea>{ "<b>" + name }</textarea>
	<svg viewBox="0 0 1 1"><path d="M0"></path></svg>
}

css red() {
	color: red;
}

script hello(name string) {
	alert(name)
}

templ Tag(name string) {
	<b>{ name }</b>
}`, `<!DOCTYPE html><p>If you like, {{.}} , write to ada@example.com or<b>b</b>. It is for<b>free</b><br>switch it off &amp; on</p><script></script><style type="text/css"></style><textarea>&lt;b>{{.}}</textarea><svg viewBox="0 0 1 1"></svg>`},
		{"round and round", `
templ Tree(depth int) {
	<ul class="p-1">
		@Tree(depth + 1)
	</ul>
}

templ A(class string) {
	<a class={ class }>
		@B("b")
	</a>
}

templ B(class string) {
	<b class={ class }>
		@A("a")
	</b>
}

templ Page() {
	<p class={ again("x") }></p>
	@Tree(1)
}

func again(s string) string { return again(s + "y") }`, `
<p class="{{.}}"></p><ul class="p-1"><ul class="p-1">{{template "Tree" .}}</ul></ul>
<a class="{{.}}"><b class="b"><a class="a"><b class="b">{{template "A" .}}</b></a></b></a>`},
		{"a rest", `
templ Tag(names ...string) {
	<b class={ "x", strings.Join(names, " ") }></b>
}

templ Page(more []string) {
	@Tag()
	@Tag("a", "b")
	@Tag([]string{"c"}...)
	@Tag(more...)
}`, `<b class="x"></b><b class="x a b"></b><b class="x c"></b><b class="x {{.}}"></b>`},
		{"a component as a parameter", `
templ Layout(title string, content templ.Component) {
	<main class="p-4">
		@content
	</main>
}

templ Home(name string) {
	<h1 class="truncate">{ name }</h1>
}

templ Page(name string) {
	@Layout("Home", Home(name))
}`, `<main class="p-4"><h1 class="truncate">{{.}}</h1></main>`},
		{"what is wrong stays alone", `
templ Bad() {
	<p class="a">
}

templ Good() {
	<p class="b"></p>
}

func f() { "

templ Better() {
	<p class="c"></p>
}`, `
<p class="b"></p>
<p class="c"></p>`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := tt.files
			if !strings.HasPrefix(files, "\n-- ") {
				files = "-- a.templ --\npackage a\n\nimport (\n\t\"fmt\"\n\t\"strings\"\n)\n" + files
			}
			if got := texts(pagesOf(t, files)); got != strings.TrimSpace(tt.want) {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// TestClasses has components, and where each class in their pages is from.
func TestClasses(t *testing.T) {
	const files = `
-- a.templ --
package a

import "strings"

const base = "base"

type Props struct {
	Kind, Class string
}

func classOf(p Props) string {
	class := "most"
	switch p.Kind {
	case "big":
		class += " text-lg both"
	case "none":
		return "none"
	default:
		class += " text-sm both"
	}
	return class
}

func sizeOf(p Props) string {
	if p.Kind == "big" {
		return "h-9 px-4"
	}
	return "h-8 px-4"
}

func cn(classes ...string) string { return merge.Merge(classes...) }

func join(classes ...string) string {
	var all []string
	for _, class := range classes {
		if class == "" {
			continue
		}
		all = append(all, class)
	}
	return strings.Join(all, " ")
}

templ Button(p Props, attrs templ.Attributes) {
	<i class={ join("own", p.Class) }></i>
	<button class={ "own", base, classOf(p), templ.KV("on", true), p.Class }></button>
	<button class={ sizeOf(p) }></button>
	<button class={ sizeOf(Props{Kind: "big"}), templ.KV("on", true) }></button>
	<b { attrs... } class="late"></b>
	<b class="first" { attrs... }></b>
	<i class={ cn("one", p.Class) }></i>
}

templ Page(name string) {
	@Button(Props{Kind: "big", Class: "given"}, nil)
	@Button(Props{Class: "given"}, templ.Attributes{"class": "from-attrs"})
	@Button(Props{Kind: name}, unknown(name))
}`
	const all = `
<i> own:45 given:55 | mixed
<button> own:46 base:5 most:12 chosen text-lg:15 chosen both:15 chosen on:46 given:55 | mixed
<button> h-9:26 chosen px-4:26 | mixed
<button> h-9:26 px-4:26 on:48 | mixed
<b> late:49
<b> first:50
<i> one:51 merged given:55 merged | mixed
<i> own:45 given:56 | mixed
<button> own:46 base:5 most:12 chosen text-sm:19 chosen both:19 chosen on:46 given:56 | mixed
<button> h-8:28 chosen px-4:28 | mixed
<button> h-9:26 px-4:26 on:48 | mixed
<b> from-attrs:56 | mixed
<b> first:50
<i> one:51 merged given:56 merged | mixed
<i> own:45
<button> own:46 base:5 none:17 most:12 text-lg:15 both:15 text-sm:19 both:19 on:46 | mixed
<button> h-9:26 px-4:26 h-8:28 px-4:28 | mixed
<button> h-9:26 px-4:26 on:48 | mixed
<b> late:49 | other open
<b> first:50 | open
<i> one:51 merged
`
	var got strings.Builder
	for _, p := range pagesOf(t, files) {
		for _, tag := range p.Tags {
			got.WriteString("<" + tag.Name + ">")
			for pos := tag.Class[0]; pos < tag.Class[1]; pos++ {
				if m := classRe.FindString(p.Text[pos:tag.Class[1]]); m != "" {
					file, at := p.Source(pos)
					src, _ := os.ReadFile(file)
					if !strings.HasPrefix(string(src[at:]), m) {
						t.Errorf("%s is not at %d of the file", m, at)
					}
					fmt.Fprintf(&got, " %s:%d", m, strings.Count(string(src[:at]), "\n")+1)
					for name, is := range map[string]bool{" merged": p.IsMerged(pos), " chosen": p.IsChosen(pos)} {
						if is {
							got.WriteString(name)
						}
					}
					pos += len(m) - 1
				} else if strings.HasPrefix(p.Text[pos:], "{{") {
					pos += strings.Index(p.Text[pos:], "}}") + 1
				}
			}
			var is []string
			for _, one := range []struct {
				name string
				is   bool
			}{{"mixed", tag.IsMixed}, {"other", tag.IsOther}, {"open", tag.IsOpen}} {
				if one.is {
					is = append(is, one.name)
				}
			}
			if len(is) > 0 {
				got.WriteString(" | " + strings.Join(is, " "))
			}
			got.WriteString("\n")
		}
	}
	if got.String() != strings.TrimPrefix(all, "\n") {
		t.Errorf("got\n%s\nwant%s", got.String(), all)
	}
}

var classRe = regexp.MustCompile(`^[a-z][\w-]*`)

// FuzzPages reads any text as a file of templ.
func FuzzPages(f *testing.F) {
	src, err := os.ReadFile("templpages_test.go") // the components of the other tests
	if err != nil {
		f.Fatal(err)
	}
	for _, text := range strings.Split(string(src), "`") {
		if strings.Contains(text, "\ntempl ") {
			f.Add("package a\n" + text)
		}
	}
	f.Fuzz(func(t *testing.T, text string) {
		read := func(name string) ([]byte, error) {
			if filepath.Base(name) == "a.templ" {
				return []byte(text), nil
			}
			return nil, os.ErrNotExist
		}
		New([]string{filepath.Join("none", "a.templ")}, read).Pages(func(p *Page) { check(t, p, read) })
	})
}
