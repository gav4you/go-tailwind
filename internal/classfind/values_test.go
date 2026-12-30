package classfind

import (
	"strings"
	"testing"
)

// values returns what the values of the first name in the first file that is put
// together can be, with "..." when that is not all. The files are in one string,
// each after a line "-- name --".
func values(t *testing.T, files string) string {
	t.Helper()
	var project Project
	var first, src string
	for _, part := range strings.Split("\n"+strings.TrimPrefix(files, "\n"), "\n-- ")[1:] {
		name, text, ok := strings.Cut(part, " --\n")
		if !ok {
			t.Fatalf("no name in %q", part)
		}
		if first == "" {
			first, src = name, text
		}
		project.Add(name, text)
	}
	for _, l := range Find(first, src) {
		for _, b := range l.Built {
			var out []string
			for _, v := range b.Names[0].Values {
				found, all := project.Values(first, v)
				if !all {
					found = append(found, "...")
				}
				out = append(out, strings.Join(found, " "))
			}
			return strings.Join(out, " | ")
		}
	}
	t.Fatalf("no name is put together in %s", src)
	return ""
}

func TestValues(t *testing.T) {
	tests := []struct{ name, files, want string }{
		// Set in the same function
		{"variable", `
-- a.templ --
templ A() {
	{{ color := "red" }}
	<p class={ "bg-" + color }>
}`, "red"},
		{"declared and set", `
-- a.go --
func A(kind string) string {
	var color string
	switch kind {
	case "ok":
		color = "green"
	case "bad", "worse":
		color = "red"
	default:
		color = pick(kind)
	}
	class := "bg-" + color + "-500"
	color = "blue"
	return class
}`, "green red ..."},
		{"declared with what is replaced", `
-- a.go --
func A(bad bool) string {
	color := "gray"
	if bad {
		color = "red"
	} else {
		color = "green"
	}
	return Class("bg-" + color)
}`, "red green ..."},
		{"two of a name", `
-- a.go --
func A(bad bool) string {
	if color := "gray"; bad { return color }
	color := "red"
	return Class("bg-" + color)
}`, "..."},
		{"counted up", `
-- a.templ --
templ A() {
	for i := 1; i < 5; i++ {
		<p class={ fmt.Sprintf("col-start-%d", i) }>
	}
}`, "..."},
		{"added to", `
-- a.go --
func A() string {
	color := "red"
	color += "-500"
	return Class("bg-" + color)
}`, "..."},
		{"calculated", `
-- a.go --
func A(cols int) string {
	n := 4 - cols
	m, ok := 5, true
	return Class(fmt.Sprintf("w-%d-%d", n, m))
}`, "... | ..."},
		{"compared", `
-- a.go --
func A() string {
	color := pick()
	if color == "none" || "off" == color {
		return ""
	}
	return Class("bg-" + color)
}

func pick() string {
	if x {
		return "none"
	}
	switch y {
	case 1: return "off"
	case 2: return "red"
	}
	return "blue"
}`, "red blue"},
		{"an attribute of that name", `
-- a.templ --
templ A(width string) {
	<svg width="24" height="24"/>
	<p class={ "w-" + width }>
}`, "..."},

		// Passed to the function
		{"arguments", `
-- ui/a.templ --
templ Badge(text, color string, on bool) {
	if color == "none" { <br/> }
	<p class={ "bg-" + color + "-500" }>{ text }</p>
}

templ A() {
	@Badge("red", "none", true)
	@Badge("red", "green", true)
}
-- pages/a.templ --
import "example.com/app/ui"

templ B() {
	@ui.Badge("a, b", "blue", f("c", "d"))
	@Badge("this is another", "pink", true)
}
-- pages/b.templ --
import (
	"example.com/app/other"
	kit "example.com/app/ui"
)

templ C() {
	@kit.Badge("", kit.Red, true)
	@other.Badge("", "teal", true)
}
-- ui/colors.go --
const (
	Green Color = "green"
	Red         = "red"
)
`, "green blue red"},
		{"numbers", `
-- a.templ --
templ Icon(size int) {
	if size > 0 {
		<i class={ fmt.Sprintf("size-%d", size) }></i>
	}
}

templ A(n int) {
	@Icon(4)
	@Icon(0)
	@Icon(n)
}`, "4 ..."},
		{"numbers with a limit", `
-- a.templ --
templ Icon(size int) {
	if size < 9 {
		<i class={ fmt.Sprintf("size-%d", size) }></i>
	}
}

templ A() {
	@Icon(4)
	@Icon(12)
}`, ""},
		{"through functions", `
-- a.templ --
templ Icon(color string) {
	<i class={ "text-" + color }></i>
}

templ Row(kind, color string) {
	@Icon(color)
}

templ A() {
	@Row("a", "red")
	@Row("b", "blue")
}`, "red blue"},
		{"a default", `
-- a.templ --
templ Icon(color string) {
	{{ if color == "" { color = "gray" } }}
	<i class={ "text-" + color }></i>
}

templ A() {
	@Icon("")
	@Icon("red")
}`, "gray red"},
		{"replaced", `
-- a.templ --
templ Icon(color string) {
	{{ color = strings.ToLower(color) }}
	<i class={ "text-" + color }></i>
}

templ A() {
	@Icon("RED")
}`, "..."},
		{"never called", `
-- a.templ --
templ Icon(color string) {
	<i class={ "text-" + color }></i>
}`, "..."},
		{"variadic", `
-- a.go --
func a(colors ...string) string { return Class("text-" + colors) }
func b() { a("red", "blue") }`, "..."},

		// Fields
		{"a struct", `
-- ui/a.templ --
templ Badge(p Props) {
	<p class={ fmt.Sprintf("bg-%s-%d", p.Color, p.Shade) }></p>
}
-- pages/a.templ --
import "example.com/app/ui"

templ A() {
	@ui.Badge(ui.Props{
		Icon: ui.Icon{Color: "blue"},
		Color: "red",
		Shade: 500,
	})
}`, "red | 500"},
		{"a struct in a variable", `
-- a.templ --
templ Badge(p *Props) {
	if p.Color == "" { {{ p.Color = "gray" }} }
	<p class={ "bg-" + p.Color }></p>
}

templ A() {
	{{ p := &Props{Color: "red", Text: "a"} }}
	@Badge(p)
	@Badge(&Props{Text: "b"})
}`, "gray red ..."},
		{"structs in a list", `
-- a.templ --
templ Stats(stats []Stat) {
	for _, s := range stats {
		<p class={ "bg-" + s.Color }></p>
	}
}
-- main.go --
func main() {
	stats := []Stat{
		{Name: "a", Color: "red"},
		{Name: "b", Color: Blue},
		{"c", "green"},
	}
	Stats(stats).Render(ctx, w)
}

const Blue = "blue"
`, "red blue ..."},
		{"structs without a name", `
-- a.templ --
templ Stats() {
	for _, s := range []struct{ Name, Color string }{{Name: "a", Color: "red"}, {Name: "b", Color: "blue"}} {
		<p class={ "bg-" + s.Color }></p>
	}
}`, "red blue"},
		{"a receiver", `
-- a.templ --
templ (b Badge) Show() {
	<p class={ "bg-" + b.Color }></p>
}

templ A() {
	@Badge{Color: "red"}.Show()
	@BigBadge{Color: "blue"}.Show()
}`, "red ..."},

		// Maps, lists and functions
		{"a map", `
-- a.templ --
var colors = map[Kind]string{
	Info: "blue", // "gray"
	Bad:  "red",
}

templ A(kind Kind) {
	<p class={ "bg-" + colors[kind] }></p>
}`, "blue red"},
		{"one of a map", `
-- a.templ --
templ A(kind Kind) {
	{{ colors := map[string]string{"a": "blue", "b": "red"} }}
	<p class={ "bg-" + colors["b"] }></p>
}`, "red"},
		{"a function", `
-- a.templ --
import "example.com/app/style"

templ A(kind string) {
	<p class={ "bg-" + style.Color(kind) + "-500" }></p>
}
-- style/a.go --
func Color(kind string) string {
	if kind == "a" {
		return "red"
	}
	return map[string]string{"b": "green", "c": "blue"}[kind]
}

func (s Style) Color() string { return "pink" }
-- style/b/a.go --
func Color(kind string) string { return "teal" }`, "red green blue"},
		{"a method", `
-- a.templ --
templ A(e Event) {
	<p class={ "bg-" + e.Kind.Color() }></p>
}
-- b.go --
func (k Kind) Color() string { return "red" }
func (k *Kind) Colors() []string { return []string{"pink"} }`, "red"},
		{"methods", `
-- a.templ --
templ A(e Event) {
	<p class={ "bg-" + e.Kind.Color() }></p>
}
-- b.go --
func (k Kind) Color() string { return "red" }
func (k Color) Color() string { return "blue" }`, "..."},
		{"what a function is given", `
-- a.templ --
templ A(on bool) {
	<p class={ "bg-" + pick(on, "red", "blue") }></p>
	<p class={ pick(on, "flex", "hidden") }></p>
}

func pick(on bool, a, b string) string {
	if on {
		return a
	}
	return b
}`, "red blue"},
		{"functions that call each other", `
-- a.go --
func a() string { return b() }
func b() string { return a() }
func c() string { return Class("bg-" + a()) }`, "..."},
		{"a function whose name ends like it", `
-- a.templ --
templ Badge(color string) {
	<p class={ "bg-" + color }></p>
}
templ B() {
	@MyBadge("blue")
	@Badge("red")
}`, "red"},
		{"converted", `
-- a.templ --
templ A(n int) {
	<p class={ "w-" + strconv.Itoa(n) }></p>
}

templ B() {
	@A(12)
}`, "12"},

		{"a comma after the last parameter", `
-- a.templ --
templ A(
	color string,
	size string,
) {
	<p class={ "bg-" + color }>
}
templ B() {
	@A(
		"red",
		"sm",
	)
	@A("blue", "lg")
}`, "red blue"},

		// Templates and JavaScript
		{"template", `
-- a.html --
{{ $color := "red" }}{{ if .Ok }}{{ $color = "green" }}{{ end }}
<p class="bg-{{ $color }}-500">`, "green ..."},
		{"quicktemplate", `
-- a.qtpl --
{% func A(kind int) %}
{% code
	color := ""
	switch kind {
		case Ok:
			color = "green"
		case Bad:
			color = "red"
	}
%}
<p class="bg-{%s color %}-500">`, "green red ..."},
		{"choice", `
-- a.tsx --
export function A({ on, kind }) {
	return <p className={` + "`bg-${on || kind === 'x' ? 'red' : \"blue\"}-500`" + `}/>
}`, "red blue"},
		{"a constant in JavaScript", `
-- a.tsx --
const color = "pink"
export function A({ on }) {
	const color = on ? "red" : 'blue'
	return <p className={"bg-" + color}/>
}
function B() {
	const color = "green"
}`, "red blue"},
		{"more than a value", `
-- a.tsx --
function A({ a }) {
	const color = a ? "red" : "blue" + a
	const b = ` + "`${a}`" + `
	return <p className={"bg-" + color + "-" + b}/>
}`, "... | ..."},
		{"an escape", `
-- a.tsx --
const color = "re\u0064"
el.className = "bg-" + color`, "..."},
		{"two values in a row", `
-- a.js --
"use strict"
el.className = "bg-" + a + b`, "..."},
		{"svelte", `
-- a.svelte --
<p class="bg-{color}-500">
<script>
	let color = 'red'
</script>`, "red"},
		{"vue", `
-- a.vue --
<p :class="'bg-' + colors[kind]">
<script setup>
const colors = { info: 'blue', bad: 'red' }
</script>`, "blue red"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := values(t, tt.files); got != tt.want {
				t.Errorf("got %s\nwant %s", got, tt.want)
			}
		})
	}
}

// TestUses has the names of files and the packages that code mentions.
func TestUses(t *testing.T) {
	var project Project
	project.Add("cmd/main.go", `package main

import (
	"fmt"

	ui "example.com/app/internal/views"
	_ "example.com/app/web/other" // for its init
	// "example.com/app/internal/old"
)

const about = "see internal/docs and views/later"`)
	project.Add("views/home.templ", `package views

import "example.com/app/components"

templ Home() {
	<script src="/js/menu.js?v=1"></script> <!-- /js/old.js -->
	<script type="module">import "./toast"; import x from 'vue'</script>
	<div data-load="/js/a.js /js/b.js"></div>
	@page("home.html", "static/app.css")
}`)
	for folder, want := range map[string]bool{
		"internal/views": true, "views": true, "web/other": true, "components": true, "app/components": true,
		"internal/old": false, "internal/docs": false, "views/later": false, "iews": false, "internal": false,
	} {
		if got := project.Imports(folder); got != want {
			t.Errorf("Imports(%q) = %v", folder, got)
		}
	}
	project.Add("web/web.go", `package web

//go:generate go tool goweb build --out static ./page ../shop/cart
//go:generate go tool goweb build ./all/...
//go:generate templ generate ./views
// go:generate go tool goweb build ./later

const about = "//go:generate go tool goweb build ./text"`)
	for folder, want := range map[string]bool{
		"web/page": true, "shop/cart": true, "web/all": true, "web/all/a/b": true,
		"page": false, "web/page/a": false, "web/allin": false, "web/static": false, "web/views": false, "web/later": false, "web/text": false, "web": false,
	} {
		if got := project.Builds(folder); got != want {
			t.Errorf("Builds(%q) = %v", folder, got)
		}
	}
	names := project.Named(func(file string) bool { return file == "views/home.templ" })
	for name, want := range map[string]bool{
		"menu.js": true, "toast": true, "a.js": true, "b.js": true, "home.html": true, "app.css": true, "components": true, "old.js": false, "vue": false, "views": false,
	} {
		if names[name] != want {
			t.Errorf("Named: %s is %v", name, names[name])
		}
	}
}
