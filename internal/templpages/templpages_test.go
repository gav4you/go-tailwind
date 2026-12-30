package templpages

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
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
}`, `<i>none</i><button class="px-3 "></button><b>danger</b><b>big</b><button class="px-3 m-2" hidden title="Go"></button>`},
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
		{"out of the middle", `
templ Page(names []string, isFirst bool) {
	for _, name := range names {
		if name == "" {
			{{ continue }}
		}
		<b>{ name }</b>
	}
	for i, name := range []string{"a", "b", "c"} {
		if name == "c" {
			{{ break }}
		}
		if len(names) > i {
			{{ continue }}
		}
		<i>{ name }</i>
	}
	if isFirst {
		<u></u>
		{{ return }}
	}
	<s></s>
}`, `{{range .}}{{if .}}{{end}}{{if .}}<b>{{.}}</b>{{end}}{{end}}{{if .}}{{end}}{{if .}}<i>a</i>{{end}}{{if .}}{{end}}{{if .}}<i>b</i>{{end}}{{if .}}<u></u>{{end}}{{if .}}<s></s>{{end}}`},
		{"out of a switch", `
templ Page(kind string) {
	for _, name := range []string{"a", "b"} {
		switch kind {
			case "x":
				<i></i>
				{{ break }}
				<s></s>
			default:
				<b></b>
		}
		<u>{ name }</u>
	}
}`, `{{if .}}<i></i>{{else}}<b></b>{{end}}<u>a</u>{{if .}}<i></i>{{else}}<b></b>{{end}}<u>b</u>`},
		{"braces in a head", `
type Item struct{ Name string }

templ Page() {
	for _, one := range []*Item{{Name: "a"}, {Name: "b"}} {
		<b>{ one.Name }</b>
	}
	if one := (Item{Name: "c"}); one.Name != "" {
		<i>{ one.Name }</i>
	}
}`, `<b>a</b><b>b</b><i>c</i>`},
		{"a condition that changes something", `
type Item struct{ Name string }

func rename(one *Item) bool {
	one.Name = "b"
	return true
}

templ Page(is bool) {
	{{ one := &Item{Name: "a"} }}
	if is {
	} else if rename(one) {
		<b>{ one.Name }</b>
	}
	<i>{ one.Name }</i>
}`, `{{if .}}{{else}}<b>b</b>{{end}}<i>{{if .}}{{if .}}a{{else}}b{{end}}{{else}}b{{end}}</i>`},
		{"a variable from inside an element", `
templ Page(class string) {
	for _, class := range []string{"a"} {
		<div>
			{{ class := class + "b" }}
			<p class={ class }></p>
		</div>
		if class != "" {
			{{ class := "c" }}
			<i class={ class }></i>
		}
		<b class={ class }></b>
	}
}`, `<div><p class="ab"></p></div><i class="c"></i><b class="ab"></b>`},
		{"an expression that changes something in a loop", `
type List struct{ Class string }

func (l *List) add(class string) string {
	l.Class += class
	return l.Class
}

templ Page(all []string, is bool) {
	{{ one, two, three := List{Class: "a"}, List{Class: "a"}, List{Class: "a"} }}
	for range all {
		<b class={ one.add("b") }></b>
		if two.add("b") == "ab" {
			<br id={ one.Class }/>
		}
		switch is {
			case three.add("b") == "ab":
		}
	}
	<i class={ one.Class, two.Class, three.Class }></i>
}`, `{{range .}}<b class="{{.}}b"></b>{{if .}}<br id="{{.}}b">{{end}}{{if .}}{{end}}{{end}}<i class="{{.}}{{if .}}b{{end}} {{.}}{{if .}}b{{end}} {{.}}{{if .}}b{{end}}"></i>`},
		{"a component that changes what it gets", `
type List struct{ Class string }

var tabs = []string{"a"}

templ Row(l *List, all ...string) {
	{{ l.Class += "b" }}
	{{ all[0] = "c" }}
	<b class={ l.Class }></b>
}

templ (l *List) View() {
	{{ l.Class += "c" }}
	<i class={ l.Class }></i>
}

templ Copy(l List) {
	{{ l.Class += "d" }}
	<u class={ l.Class }></u>
}

templ Tab() {
	{{ tabs[0] = "b" }}
}

templ Page(all []string, is bool) {
	{{ one, two, three, four := &List{Class: "a"}, List{Class: "a"}, List{Class: "a"}, []string{"a"} }}
	for range all {
		<a class={ one.Class, two.Class, three.Class, four }></a>
		@Row(one, four...)
		if is {
			@two.View()
		}
		@Copy(three)
	}
	<p class={ one.Class, two.Class, three.Class, four, tabs }></p>
}`, `{{range .}}<a class="{{.}} {{.}} a {{.}}"></a><b class="{{.}}b"></b>{{if .}}<i class="{{.}}c"></i>{{end}}<u class="ad"></u>{{end}}<p class="{{.}} {{.}} a {{.}} {{.}}"></p>`},
		{"children that may not be there", `
type List struct{ Class string }

func (l *List) add(class string) string {
	l.Class += class
	return l.Class
}

templ Twice() {
	{ children... }
	{ children... }
}

templ Each(all []string) {
	for range all {
		@Twice() {
			{ children... }
		}
	}
}

templ If(is bool) {
	if is {
		{ children... }
	}
}

templ Page(all []string, is bool) {
	{{ one, two, three := List{Class: "a"}, List{Class: "a"}, List{Class: "a"} }}
	@Twice() {
		{{ one.add("b") }}
		<b class={ one.Class }></b>
	}
	@If(is) {
		{{ two.Class = "c" }}
		<i class={ two.Class }></i>
	}
	@Each(all) {
		<u class={ three.add("b") }></u>
	}
	@other.View() {
		<a class={ one.add("c") }></a>
	}
	<p class={ one.Class, two.Class, three.Class }></p>
}`, `<b class="ab"></b><b class="abb"></b>{{if .}}<i class="c"></i>{{end}}{{range .}}<u class="{{.}}b"></u><u class="{{.}}b"></u>{{end}}<div {{template "View" .}}><a class="{{.}}c"></a></div><p class="{{.}} {{.}} {{.}}"></p>`},
		{"a component on what a function gives back", `
type Props struct{ Class, id string }

func withID(p *Props) *Props {
	return &Props{Class: p.Class, id: rand.Text()}
}

templ (p *Props) field() {
	<select class={ "w-full", p.Class } id={ p.id }>{ children... }</select>
}

templ Select(p *Props) {
	@withID(p).field() {
		{ children... }
	}
}

templ Page() {
	@Select(&Props{Class: "w-fit"}) {
		<option></option>
	}
}`, `<select class="w-full w-fit" id="{{.}}"><option></option></select>`},
		{"a component that gets a variable twice", `
type Item struct{ Class string }

templ Add(item *Item) {
	{{ item.Class += "b" }}
}

templ (i *Item) Row(other *Item) {
	{{ i.Class += "b" }}
	{{ other.Class += "c" }}
	<b class={ i.Class, other.Class }></b>
}

templ (i *Item) Cell() {
	@Add(i)
	<i class={ i.Class }></i>
}

templ Page() {
	{{ one, two := &Item{Class: "a"}, Item{Class: "a"} }}
	@one.Row(one)
	@two.Cell()
}`, `<b class="abc abc"></b><i class="{{.}}"></i>`},
		{"what children change", `
type Item struct{ Class string }

templ Frame() {
	<b>{ children... }</b>
}

templ Page() {
	{{ item, all := &Item{Class: "a"}, []string{"a", "b"} }}
	@Frame() {
		{{ item.Class, all[0] = "c", "d" }}
		<i class={ item.Class }></i>
	}
	<u class={ item.Class, all }></u>
}`, `<b><i class="c"></i></b><u class="c d b"></u>`},
		{"attributes that may be missing", `
templ Page(is bool, name string) {
	{{ attrs := templ.Attributes{"title": "a", "lang": name} }}
	if is {
		{{ attrs["class"], attrs["hidden"] = "b", true }}
	}
	<a { attrs... } class="c"></a>
}`, `{{if .}}{{end}}<a{{if .}} class="{{if .}}b{{end}}"{{end}}{{if .}} hidden="{{.}}"{{end}}{{if .}} lang="{{.}}"{{end}} title="a" class="c"></a>`},
		{"attributes that a loop may add", `
templ Row(attrs templ.Attributes, is bool, all []string) {
	for range all {
		<a { attrs... }></a>
		if is && attrs != nil {
			{{ attrs["class"] = "b" }}
		}
	}
}

templ Page(is bool, all []string) {
	@Row(nil, is, all)
}`, `{{range .}}<a{{if .}} class="{{.}}"{{end}}></a>{{if .}}{{end}}{{end}}`},
		{"a list that may be longer", `
templ Page(is bool) {
	{{ names := []string{"a"} }}
	if is {
		{{ names = append(names, "b") }}
	}
	{{ names = append(names, "c") }}
	for i, name := range names {
		<b id={ i }>{ name }</b>
	}
	<i>{ names[1] }</i>
}`, `{{if .}}{{end}}<b id="0">a</b>{{if .}}<b id="{{.}}">{{if .}}b{{end}}</b>{{end}}{{if .}}<b id="{{.}}">c</b>{{end}}<i>{{.}}</i>`},
		{"classes with a condition, out of a list", `
func tab(of ...templ.KeyValue[string, bool]) templ.CSSClasses {
	all := templ.CSSClasses{"tab"}
	for _, one := range of {
		all = append(all, one)
	}
	return append(all, of[0])
}

templ Page(is bool) {
	<a class={ tab(templ.KV("on", is), templ.KV("off", !is)) }></a>
}`, `<a class="tab {{if .}}on{{end}} {{if .}}off{{end}} {{if .}}on{{end}}"></a>`},
		{"more behind what may be in a list", `
type key struct{ Name string }

func keys(is bool, tags []string) (all []key) {
	for _, name := range []string{"a", "b"} {
		if is {
			all = append(all, key{name})
		}
	}
	for _, tag := range tags {
		all = append(all, key{tag})
	}
	return all
}

templ Page(is bool, tags []string) {
	for _, one := range keys(is, tags) {
		<i>{ one.Name }</i>
	}
}`, `{{range .}}<i>{{.}}</i>{{end}}{{if .}}<i>a</i>{{end}}{{if .}}<i>b</i>{{end}}{{if .}}<i>{{.}}</i>{{end}}`},
		{"one of several, and one of them isn't known", `
templ Page(kind string, other templ.Component) {
	{{ var one templ.Component }}
	switch kind {
		case "a":
			{{ one = A() }}
		case "b":
			{{ one = other }}
	}
	@one
}

templ A() {
	<a></a>
}`, `{{if .}}{{else if .}}{{end}}{{if .}}<a></a>{{else}}{{.}}{{end}}`},
		{"no data, and data that isn't known", `
type Data struct {
	Names []string
	IsOpen bool
}

templ Names(d Data) {
	if len(d.Names) == 0 {
		<i>none</i>
	}
	for _, name := range d.Names {
		<b>{ name }</b>
	}
}

templ Page(d Data) {
	<main>
		@Names(Data{})
		@Names(d)
		@Names(Data{})
	</main>
}`, `<main><i>none</i>{{if .}}<i>none</i>{{end}}{{range .}}<b>{{.}}</b>{{end}}Names</main>`},
		{"methods with the same name", `
type Tab struct{ Name string }

type Row struct{ Name string }

func (t Tab) title() string { return "tab " + t.Name }

func (r Row) title() string { return "row " + r.Name }

templ (t Tab) Show() {
	<b>{ t.title() }</b>
}

templ (r Row) Show() {
	<i>{ r.title() }</i>
}

templ Page(tab Tab, all []Row, any interface{ Show() templ.Component }) {
	@tab.Show()
	for _, one := range all {
		@one.Show()
	}
	@any.Show()
}`, `<b>tab {{.}}</b>{{range .}}<i>row {{.}}</i>{{end}}{{template "Show" .}}`},
		{"the same code in two packages", `
-- go.mod --
module example.com/shop
-- a/a.templ --
package a

type Conf struct{ Name string }

func newConf(name string) *Conf { return &Conf{Name: "a " + name} }

templ Page() {
	{{ c := newConf("x") }}
	<a>{ c.Name }</a>
}
-- b/b.templ --
package b

type Conf struct{ Name string }

func newConf(name string) *Conf { return &Conf{Name: "b " + name} }

templ Page() {
	{{ c := newConf("x") }}
	<a>{ c.Name }</a>
}`, `
<a>a x</a>
<a>b x</a>`},
		{"code of other packages", `
-- go.mod --
module example.com/shop
-- styles/styles.go --
package looks

import "strings"

type Size string

const Large Size = "p-4"

type Sizes struct {
	Small string
	Of    map[string]string
}

var (
	All     = Sizes{Small: "p-1", Of: map[string]string{"x": "p-9"}}
	Other = &Sizes{Small: "p-2"}
)

func Join[T ~string](all ...T) string {
	var out []string
	for _, one := range all {
		out = append(out, string(one))
	}
	return strings.Join(out, " ")
}

func (s *Sizes) Make(small string) { s.Small = small }

func Grow(s *Sizes) { s.Make("p-3") }
-- views/page.templ --
package views

import (
	looks "example.com/shop/styles"
	"strings"
)

type Props struct {
	looks.Sizes
	Kind looks.Size
}

func grown(s looks.Sizes) looks.Sizes {
	looks.Grow(&s)
	return s
}

func upper(s string) string { return strings.ToUpper(s) }

templ Page(name string) {
	<a class={ looks.Join("a", "b") } id={ looks.All.Small } rel={ looks.All.Of["x"] }></a>
	<a class={ string(looks.Large) } id={ looks.Other.Small }></a>
	{{ p := Props{Kind: looks.Size("p-5")} }}
	{{ p.Small = "p-6" }}
	<a class={ string(p.Kind), p.Small }></a>
	{{ looks.Grow(&p.Sizes) }}
	<a class={ p.Small, grown(looks.All).Small, looks.All.Small }></a>
	{{ strings.NewReplacer() }}
	<a class={ upper("a") }></a>
}`, `<a class="a b" id="p-1" rel="p-9"></a><a class="p-4" id="p-2"></a><a class="p-5 p-6"></a><a class="p-3 p-3 p-1"></a><a class="{{.}}"></a>`},
		{"code that may leave", `
templ One(all []string, is bool) {
	{{ out := "a" }}
	{{
		for _, one := range all {
			if one == "x" {
				return
			}
			if one == "y" {
				continue
			}
			break
		}
		switch len(all) {
		case 1:
			break
		case 2:
			out = "b"
		}
		do := func() { return }
		do()
	}}
	<a class={ out }></a>
}

templ Two(all []string) {
	for _, one := range all {
		<b>{ one }</b>
		{{
			if one == "x" {
				continue
			}
			if one == "y" {
				break
			}
		}}
		<i></i>
	}
	<u></u>
}

templ Three(is bool) {
	<b></b>
	for _, one := range []string{"a", "b"} {
		<i class={ one }></i>
		if one == "b" {
			{{ return }}
		}
	}
	<u></u>
}

templ Four(is bool) {
	<b></b>
	for _, one := range []string{"a", "b"} {
		<i class={ one }></i>
		if is {
			{{ return }}
		}
	}
	<u></u>
}

templ Page(all []string, is bool) {
	@One(all, is)
	@Two(all)
	@Three(is)
	@Four(is)
	<p></p>
}`, `
{{if .}}<a class="{{if .}}a{{else}}b{{end}}"></a>{{end}}{{range .}}<b>{{.}}</b>{{if .}}<i></i>{{end}}{{end}}<u></u><b></b><i class="a"></i><i class="b"></i><b></b><i class="a"></i>{{if .}}{{end}}{{if .}}<i class="b"></i>{{if .}}{{end}}{{end}}{{if .}}<u></u>{{end}}<p></p>
Three`},
		{"a loop over a map", `
templ Page(all []string, name string) {
	{{ sizes := map[string]string{"a": "p-1", "b": "p-2"} }}
	if name != "" {
		{{ sizes["c"] = "p-3" }}
	}
	for key, one := range sizes {
		<i class={ key, one }></i>
	}
	{{ sizes[name] = "p-4" }}
	for key, one := range sizes {
		<b class={ key, one }></b>
	}
}`, `{{if .}}{{end}}<i class="a p-1"></i><i class="b p-2"></i>{{if .}}<i class="c {{if .}}p-3{{end}}"></i>{{end}}<b class="a {{if .}}p-1{{else}}p-4{{end}}"></b><b class="b {{if .}}p-2{{else}}p-4{{end}}"></b>{{if .}}<b class="c {{if .}}{{if .}}p-3{{end}}{{else}}p-4{{end}}"></b>{{end}}{{range .}}<b class="{{.}} {{.}}"></b>{{end}}`},
		{"a loop that changes the list", `
type Item struct{ Name string }

templ Page(name string) {
	{{ all := []*Item{{Name: "a"}, {Name: "b"}} }}
	for i, one := range all {
		<i class={ one.Name }></i>
		{{ all[1-i].Name = "x" }}
	}
	{{ texts := []string{"a", "b"} }}
	for i := range texts {
		<i class={ texts[i] }></i>
		{{ texts[1] = "x" }}
	}
	{{ last := "" }}
	{{ which := 0 }}
	for which, last = range texts {
		<i class={ last }></i>
	}
	<b class={ last } id={ fmt.Sprintf("%d", which) }></b>
}`, `<i class="a"></i><i class="{{.}}"></i><i class="a"></i><i class="x"></i><i class="{{.}}"></i><i class="{{.}}"></i><b class="{{.}}" id="{{.}}"></b>`},
		{"attributes of all kinds", `
templ Page(is bool, attrs templ.Attributes) {
	{{ more := templ.Attributes{"id": "x", ":class": "{'a': is}", "hidden": true, "open": false} }}
	<a { more... } class="p-1" disabled?={ true } checked?={ false }></a>
	{{ more["class"] = "p-2" }}
	if is {
		{{ more["title"] = "t" }}
	}
	<a { more... }></a>
	<a { attrs... } class="p-3"></a>
}`, `<a :class="{'a': is}" hidden id="x" class="p-1" disabled></a>{{if .}}{{end}}<a :class="{'a': is}" class="p-2" hidden id="x"{{if .}} title="{{if .}}t{{end}}"{{end}}></a><a {{.}} class="p-3"></a>`},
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

// TestLongPage has a page that would be 2.5 MB long, with 6,561 buttons.
func TestLongPage(t *testing.T) {
	files := "-- a.templ --\npackage a\n"
	for i := range 8 {
		files += fmt.Sprintf("\ntempl T%d(n int) {\n\t@T%[2]d(n * 3)\n\t@T%[2]d(n * 3 + 1)\n\t@T%[2]d(n * 3 + 2)\n}\n", i, i+1)
	}
	files += "\ntempl T8(n int) {\n\t<button class=\"" + strings.Repeat("p-1 ", 90) + "\">{ n }</button>\n}\n\ntempl Page() {\n\t<main>\n\t\t@T0(1)\n\t</main>\n}\n"
	pages := pagesOf(t, files)
	if len(pages) == 0 || !strings.HasPrefix(pages[0].Text, "<main>") {
		t.Fatal("the first page isn't the one that has the others in it")
	}
	if n := len(pages[0].Text); n < maxPage/2 || n > maxPage+maxPage/10 {
		t.Errorf("the page has %d bytes", n)
	}
}

// TestManyPlaces has components that are in many places of a page. Each of the four in each
// other in the first page has three places for the next one, so there are 27 for the last one.
func TestManyPlaces(t *testing.T) {
	const components = `
-- a.templ --
package a

templ Tag(name string) {
	switch name {
		case "a":
			<a>{ children... }</a>
		case "b":
			<b>{ children... }</b>
		default:
			<i>{ children... }</i>
	}
}

templ Box() {
	<div>
		@Inner() {
			{ children... }
		}
	</div>
}

templ Inner() {
	<p>{ children... }</p>
}
`
	for name, tt := range map[string]struct {
		page string
		want int
	}{
		"the same":          {strings.Repeat("@Tag(name) {\n", 4) + "<u></u>" + strings.Repeat("\n}", 4), 3 * maxPlaces},
		"with another text": {strings.Repeat("@Box() {\n<u></u>\n}\n", maxPlaces+5), maxPlaces + 5},
	} {
		all := texts(pagesOf(t, components+"\ntempl Page(name string) {\n"+tt.page+"\n}"))
		if got := strings.Count(all, "<u>"); got != tt.want {
			t.Errorf("%s: it is in %d places, want %d\n%s", name, got, tt.want, all)
		}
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
	<button class={ widths[p.Kind] }></button>
}

templ Page(name string) {
	@Button(Props{Kind: "big", Class: "given"}, nil)
	@Button(Props{Class: "given"}, templ.Attributes{"class": "from-attrs"})
	@Button(Props{Kind: name}, unknown(name))
}

var widths = map[string]string{"big": "w-9 mx-2", "": "w-8 mx-2"}`
	const all = `
<i> own:45 given:56 | mixed
<button> own:46 base:5 most:12 chosen text-lg:15 chosen both:15 chosen on:46 given:56 | mixed
<button> h-9:26 chosen px-4:26 | mixed
<button> h-9:26 px-4:26 on:48 | mixed
<b> late:49
<b> first:50
<i> one:51 merged given:56 merged | mixed
<button> w-9:61 chosen mx-2:61 | mixed
<i> own:45 given:57 | mixed
<button> own:46 base:5 most:12 chosen text-sm:19 chosen both:19 chosen on:46 given:57 | mixed
<button> h-8:28 chosen px-4:28 | mixed
<button> h-9:26 px-4:26 on:48 | mixed
<b> from-attrs:57 | mixed
<b> first:50
<i> one:51 merged given:57 merged | mixed
<button> w-8:61 chosen mx-2:61 | mixed
<i> own:45
<button> own:46 base:5 none:17 most:12 text-lg:15 both:15 text-sm:19 both:19 on:46 | mixed
<button> h-9:26 px-4:26 h-8:28 px-4:28 | mixed
<button> h-9:26 px-4:26 on:48 | mixed
<b> late:49 | other open
<b> first:50 | open
<i> one:51 merged
<button> w-9:61 mx-2:61 w-8:61 mx-2:61 | mixed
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

// examples returns the projects of the other tests, in the way of pagesOf.
func examples(t testing.TB) (all []string) {
	for file, head := range map[string]string{
		"templpages_test.go": "-- a.templ --\npackage a\n",
		"details_test.go":    "-- a.templ --\npackage a\n",
		"made_test.go":       views + inMain,
	} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range strings.Split(string(src), "`") {
			switch {
			case !strings.Contains(text, "\ntempl ") && !strings.Contains(text, "\nfunc ") && !strings.Contains(text, "\nvar ") || text == views:
			case strings.HasPrefix(text, "\n-- "):
				all = append(all, text)
			default:
				all = append(all, head+text)
			}
		}
	}
	slices.Sort(all)
	return all
}

// readAny goes through any text as pagesOf does, without files.
func readAny(t testing.TB, text string) {
	files := map[string]string{}
	var names []string
	for _, part := range strings.Split("\n"+text, "\n-- ") {
		name, src, ok := strings.Cut(part, " --\n")
		if !ok {
			name, src = "a.templ", part
		}
		name = filepath.Join("none", filepath.FromSlash(path.Clean("/"+name)))
		if _, ok := files[name]; !ok {
			names = append(names, name)
		}
		files[name] = src
	}
	read := func(name string) ([]byte, error) {
		if src, ok := files[name]; ok {
			return []byte(src), nil
		}
		return nil, os.ErrNotExist
	}
	New(names, read).Pages(func(p *Page) { check(t, p, read) })
}

// TestUnfinished has the examples as they are while somebody types them.
func TestUnfinished(t *testing.T) {
	before := ""
	for _, text := range examples(t) {
		same := 0 // so much is in the one before it too
		for same < min(len(before), len(text)) && before[same] == text[same] {
			same++
		}
		before = text
		t.Run("", func(t *testing.T) {
			t.Parallel()
			for end := same; end < len(text); end++ {
				readAny(t, text[:end])
			}
		})
	}
}

// FuzzPages reads any text as the files of a project.
func FuzzPages(f *testing.F) {
	for _, text := range examples(f) {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) { readAny(t, text) })
}
