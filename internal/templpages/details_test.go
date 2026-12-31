package templpages

import (
	"fmt"
	"strings"
	"testing"
)

// TestDetails has what the longer examples of TestPages lack. Mistakes that were planted in the
// code of this package showed that.
func TestDetails(t *testing.T) {
	for _, tt := range []struct{ name, code, want string }{
		{"methods of something of which only the type is known", `
type Props struct { Class string }

func (p Props) Kind() string { return "m-2" }
func (p Props) With(class string) Props { p.Class = class; return p }

func load() Props { return other.Load() }

templ Button(props Props) {
	<b class={ props.Class }></b>
}

templ Page() {
	{{ p := load() }}
	<i class={ p.Kind() }></i>
	@Button(p.With("m-3"))
}`, `<i class="m-2"></i><b class="m-3"></b>`},
		{"too few arguments, as while somebody types", `
func classOf(kind, size string) string { return kind + size }

templ Button(class, kind string) {
	<b class={ class, kind }></b>
}

templ Page() {
	@Button("m-2")
	<i class={ classOf("m-3") }></i>
}`, `<b class="m-2 {{.}}"></b><i class="m-3{{.}}"></i>`},
		{"addresses", `
templ Page(link string) {
	<a href={ templ.URL("/a") }></a>
	<a href={ templ.URL(link) }></a>
	<a href={ templ.URL("x:" + link) }></a>
}`, `<a href="/a"></a><a href="{{.}}"></a><a href="{{.}}"></a>`},
		{"a function that changes something, twice", `
type Props struct { Class string }

const none = "p-0"

func mark(p *Props) string {
	p.Class = "m-2"
	return "marked"
}

templ Page() {
	{{ p := &Props{Class: none} }}
	<i class={ mark(p) }></i>
	{{ p.Class = none }}
	<i class={ mark(p) }></i>
	<b class={ p.Class }></b>
}`, `<i class="marked"></i><i class="marked"></i><b class="m-2"></b>`},
		{"a change through a variable of the package, which can be the same thing", `
type Props struct { Class string }

var last *Props = other.Last()

func (p *Props) mark() string {
	p.Class = "m-3"
	return "marked"
}

templ Page(p *Props) {
	{{ p.Class = "m-2" }}
	<i class={ p.Class }></i>
	<u class={ last.mark() }></u>
	<b class={ p.Class }></b>
}`, `<i class="m-2"></i><u class="marked"></u><b class="{{.}}"></b>`},
		{"constants and variables without a value", `
const (
	a, b = "m-1", "m-2"
	c, d
)

const (
	e = "m-3"
	f, g
)

var (
	big = "text-lg"
	other string
)

templ Page() {
	<i class={ a, b, c, d }></i>
	<b class={ e, f }></b>
	<u class={ big, other }></u>
}`, `<i class="m-1 m-2 m-1 m-2"></i><b class="m-3 m-3"></b><u class="text-lg {{.}}"></u>`},
		{"a component or none", `
templ A() {
	<a></a>
}

templ B() {
	<b></b>
}

templ Page(is bool) {
	{{ var icon templ.Component }}
	if is {
		{{ icon = A() }}
	}
	@icon
	{{ icon = B() }}
	if is {
		{{ icon = other.Icon() }}
	}
	@icon
}`, `
<a></a>
<b></b>
{{if .}}{{end}}A{{if .}}{{end}}{{if .}}B{{else}}{{.}}{{end}}`},
		{"one of two", `
type Props struct { Class string }

templ Page(is bool) {
	{{ a, b := &Props{Class: "a"}, &Props{Class: "b"} }}
	{{ p := a }}
	if is {
		{{ p = b }}
	}
	{{ b.Class = "c" }}
	<i class={ p.Class }></i>
}`, `{{if .}}{{end}}<i class="{{.}}"></i>`},
		{"tags", `
templ Page(attrs templ.Attributes, name string) {
	<p class="" title=''>a<br></br>b<input></input></p>
	{{ more := templ.Attributes{"id": "x"} }}
	<b {more...} { more... /* all */ } {name}={name}></b>
}`, `<p class="" title=''>a<br>b<input></p><b id="x" id="x" {{.}}></b>`},
		{"comments", `
templ Button(class string) {
	<b class={ class }>{ children... }</b>
}

templ Page() {
	{{ is := true }}
	if is /* one; { two */ {
		<i class={ "a" /* }, "b" */ }></i>
	}
	{{ x := "c" // one; two }}
	}}
	<u class={ x }></u>
	@Button("m-2" /* ) { */) {
		<s></s>
	}
}`, `<i class="a"></i><u class="c"></u><b class="m-2"><s></s></b>`},
		{"code that is not gone through", `
templ Page(names chan string) {
	{{ class := "a" }}
	{{ select { case class = <-names: default: } }}
	<i class={ class }></i>
}`, `<i class="{{.}}"></i>`},
		{"a return for one type", `
templ Page(v any) {
	<a></a>
	{{ switch v.(type) { case string: return } }}
	<b></b>
}`, `<a></a>{{if .}}<b></b>{{end}}`},
		{"a return for one kind", `
templ Page(kind string) {
	<a></a>
	{{ switch kind { case "a": return } }}
	<b></b>
}`, `<a></a>{{if .}}<b></b>{{end}}`},
		{"a break in code", `
templ Page(is bool) {
	for _, one := range []string{"a", "b"} {
		<i>{ one }</i>
		{{ if is { break } }}
		<b>{ one }</b>
	}
	<p></p>
}`, `<i>a</i>{{if .}}<b>a</b>{{end}}{{if .}}<i>b</i>{{if .}}<b>b</b>{{end}}{{end}}<p></p>`},
		{"a break that ends only the switch, and a loop of its own", `
templ Page(kind string, all []string) {
	for _, one := range []string{"a", "b"} {
		<i>{ one }</i>
		{{ switch kind { case "a": break } }}
		{{ for range all { if kind == "a" { continue }; if kind == "b" { break } } }}
		<b>{ one }</b>
	}
	<p></p>
}`, `<i>a</i><b>a</b><i>b</i><b>b</b><p></p>`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := texts(pagesOf(t, "-- a.templ --\npackage a\n"+tt.code)); got != strings.TrimSpace(tt.want) {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// TestManyComponents has a place for one of more components than are looked at. So there can be
// another one.
func TestManyComponents(t *testing.T) {
	for _, n := range []int{maxBranches, maxBranches + 1} {
		var views, cases strings.Builder
		for i := range n {
			fmt.Fprintf(&views, "\ntempl C%d() {\n\t<i></i>\n}\n", i)
			if i > 0 {
				fmt.Fprintf(&cases, "\tif is[%d] {\n\t\t{{ icon = C%[1]d() }}\n\t}\n", i)
			}
		}
		all := texts(pagesOf(t, "-- a.templ --\npackage a\n"+views.String()+"\ntempl Page(is map[int]bool) {\n\t{{ icon := C0() }}\n"+cases.String()+"\t@icon\n}"))
		if got, want := strings.Contains(all, "{{else}}{{.}}{{end}}"), n > maxBranches; got != want {
			t.Errorf("one of %d components: it can be another one: %v, want %v\n%s", n, got, want, all)
		}
	}
}
