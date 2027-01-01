package go4wind

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/classfind"
)

// wholePages is a project with mistakes that no file shows by itself.
const wholePages = `
-- go.mod --
module example.com/shop
-- app.css --
@import "tailwindcss";
-- ui/ui.go --
package ui

type Props struct {
	Class string
	Kind  string
	Attrs templ.Attributes
}

const inputClass = "w-full rounded"

func kindOf(p Props) string {
	switch p.Kind {
	case "danger":
		return "bg-amber-500 h-8"
	case "plain":
		return "bg-transparent"
	}
	return "bg-blue-600"
}
-- ui/ui.templ --
package ui

import "example.com/shop/utils"

templ Button(p Props) {
	<button class={ "rounded px-3 h-9 bg-slate-700", kindOf(p), p.Class } { p.Attrs... }>
		{ children... }
	</button>
}

templ Link(href, class string) {
	<a href={ templ.URL(href) } class={ utils.TwMerge("px-3 text-white", class) }>{ children... }</a>
}

templ Card(title string) {
	<section class="flex gap-2">
		<h2 class="font-bold">{ title }</h2>
		<div>{ children... }</div>
	</section>
}

templ Input(class string, isBad bool) {
	<input class={ inputClass, class, templ.KV("rounded-sm", isBad) }/>
}

templ Tool(class string) {
	<button class={ "p-1", class }>{ children... }</button>
}
-- views/page.templ --
package views

import "example.com/shop/ui"

const wide = "px-1"

templ Page(name string, isBad bool) {
	<main class="p-4">
		@ui.Button(ui.Props{Class: "px-2"}) { Save }
		@ui.Button(ui.Props{Kind: "danger", Class: "text-white m-1 p-2 h-7 z-10"}) { Delete }
		@ui.Button(ui.Props{Kind: "plain", Attrs: templ.Attributes{"class": "px-1"}}) { Cancel }
		@ui.Button(ui.Props{Class: wide}) { Print }
		@ui.Link("/", "px-2 text-black") { Home }
		@ui.Card("Name") {
			<p class="truncate">{ name }</p>
		}
		@ui.Input("border-gray-300", isBad)
		<div class="group flex">
			@ui.Tool("opacity-0 group-hover:opacity-100") { Copy }
			@ui.Tool("outline-none") { Undo }
		</div>
	</main>
}
`

// TestCheckWholePages checks what the components of a project are together.
func TestCheckWholePages(t *testing.T) {
	const (
		inCode = `
ui/ui.go:14:11: "bg-amber-500" has no effect next to "bg-slate-700" in ui/ui.templ:6, which is always there and comes later in Tailwind's CSS
ui/ui.go:14:24: "h-8" has no effect next to "h-9" in ui/ui.templ:6, which is always there and comes later in Tailwind's CSS
ui/ui.go:18:10: "bg-blue-600" has no effect next to "bg-slate-700" in ui/ui.templ:6, which is always there and comes later in Tailwind's CSS`
		inComponents = `
ui/ui.templ:18:3: "truncate" in views/page.templ:15 cuts nothing off, because this <div> is never narrower than the text in it; add "min-w-0"`
		inPage = `
views/page.templ:5:15: "px-1" has no effect next to "px-3" in ui/ui.templ:6, which comes later in Tailwind's CSS
views/page.templ:9:31: "px-2" has no effect on the <button> of Button, because its own "px-3" in ui/ui.templ:6 comes later in Tailwind's CSS; write "px-2!"
views/page.templ:10:66: "h-7" has no effect on the <button> of Button, because its own "h-9" in ui/ui.templ:6 comes later in Tailwind's CSS; write "h-7!"
views/page.templ:17:14: "border-gray-300" has no effect, because nothing gives this <input> a border; add "border", or load the plugin @tailwindcss/forms
views/page.templ:19:24: "group-hover:opacity-100" needs a mouse, so nobody sees this <button> on a phone or with the keyboard; add "pointer-coarse:opacity-100 focus-visible:opacity-100"
views/page.templ:20:14: "outline-none" hides the keyboard focus on this <button>; leave it out, since a click shows no outline anyway`
	)
	o := writeProject(t, wholePages)
	config, err := filepath.Abs(o.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(o.Dir)
	four := Options{Dir: ".", Input: "app.css"}
	three := Options{Dir: ".", ConfigPath: config, Content: []string{"./**/*.templ"}}
	inPage3 := strings.NewReplacer(`"px-2!"`, `"!px-2"`, `"h-7!"`, `"!h-7"`).Replace(inPage)
	inPage3 = regexp.MustCompile(`\n.*needs a mouse.*`).ReplaceAllString(inPage3, "") // a tap does the same there
	page, code := filepath.Join("views", "page.templ"), filepath.Join("ui", "ui.go")
	for _, tt := range []struct {
		name  string
		o     Options
		files []string
		want  string
	}{
		{"version 4", four, nil, inCode + inComponents + inPage},
		{"a page", four, []string{page}, inPage},
		{"code", four, []string{code}, inCode},
		{"both", four, []string{page, code}, inPage + inCode},
		{"version 3", three, nil, inComponents + inPage3 + inCode}, // its patterns have only the components
		{"a page with version 3", three, []string{filepath.Join(o.Dir, page)}, inPage3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := problems(t, tt.o, CheckOptions{Files: tt.files})
			want(t, filepath.ToSlash(got), tt.want+"\n")
		})
	}
}

// TestCheckPagesTogether checks how what several pages say about one place comes together.
func TestCheckPagesTogether(t *testing.T) {
	o := writeProject(t, `
-- app.css --
@import "tailwindcss";
-- views/ui.templ --
package views

templ Row() {
	<div class="flex">
		<div class="flex-1">{ children... }</div>
	</div>
}

templ Tool(class string) {
	<button class={ utils.TwMerge("p-1 opacity-0 group-hover:opacity-100", class) }>{ children... }</button>
}

templ Shown(class string) {
	<button class={ utils.TwMerge("p-1 opacity-0 group-hover:opacity-100", class) }>{ children... }</button>
}

templ Chip(kind string) {
	<b class={ chip(kind), "h-4" }>the last one wins</b>
	<b class={ "h-4", chip(kind) }>{ kind }</b>
}

templ Bar(name string) {
	<div class="md:flex"><div><p class="truncate">{ name }</p></div></div>
}
-- views/chip.go --
package views

func chip(kind string) string {
	if kind == "large" {
		return "h-6"
	}
	return "h-3 px-1"
}
-- views/pages.templ --
package views

templ One(name string) {
	@Row() {
		<p class="truncate">{ name }</p>
	}
	<div class="group flex">
		@Shown("opacity-100") { Save }
	</div>
	<nav class="sm:hidden">@Bar(name)</nav>
	@Chip("small")
}

templ Two(name string) {
	@Row() {
		<p class="truncate">{ name }</p>
	}
	<div class="group flex">
		@Tool("m-1") { Copy }
		@Tool("m-2") { Delete }
	</div>
	@Chip("small")
}
`)
	t.Chdir(o.Dir)
	got := problems(t, Options{Dir: ".", Input: "app.css"}, CheckOptions{})
	want(t, filepath.ToSlash(got), `views/chip.go:7:10: "h-3" has no effect next to "h-4" in views/ui.templ:19, which is always there and comes later in Tailwind's CSS
views/ui.templ:5:3: "truncate" in views/pages.templ:5 and views/pages.templ:16 cuts nothing off, because this <div> is never narrower than the text in it; add "min-w-0"
views/ui.templ:10:47: "group-hover:opacity-100" needs a mouse, so nobody sees this <button> on a phone or with the keyboard; add "pointer-coarse:opacity-100 focus-visible:opacity-100"
`)
}

// TestCheckGiven checks how many classes in a message are named, and those of a component that
// a script switches.
func TestCheckGiven(t *testing.T) {
	o := writeProject(t, `
-- app.css --
@import "tailwindcss";
-- views/ui.templ --
package views

templ Box(class string) {
	<div class={ "p-4 h-9 z-10 mt-2 opacity-50", class }>{ children... }</div>
}

templ Panel(class string) {
	<div class={ "h-12 px-4", class } :class="{ 'h-10': open, 'h-14': wide, 'px-6': wide }">{ children... }</div>
}
-- views/page.templ --
package views

templ Page(isBig bool) {
	@Box("p-2 h-8 z-0 mt-1 opacity-10") { five }
	@Box("p-2 h-8") { two }
	@Box("p-6 h-10") { none }
	@Panel("px-2") { one }
	@Panel(height(isBig)) { one of them }
}
-- views/height.go --
package views

func height(isBig bool) string {
	if isBig {
		return "h-32"
	}
	return "h-11 px-8"
}
`)
	t.Chdir(o.Dir)
	got := problems(t, Options{Dir: ".", Input: "app.css"}, CheckOptions{})
	want(t, filepath.ToSlash(got), `views/height.go:7:10: "h-11" has no effect next to "h-12" in views/ui.templ:8, which is always there and comes later in Tailwind's CSS
views/page.templ:4:16: "z-0", "mt-1", "h-8" and 2 more have no effect on the <div> of Box, because its own "z-10", "mt-2", "h-9" and 2 more in views/ui.templ:4 come later in Tailwind's CSS; write "z-0!" and so on
views/page.templ:5:12: "h-8" and "p-2" have no effect on the <div> of Box, because its own "h-9" and "p-4" in views/ui.templ:4 come later in Tailwind's CSS; write "h-8!" and "p-2!"
views/page.templ:7:10: "px-2" has no effect on the <div> of Panel, because its own "px-4" in views/ui.templ:8 comes later in Tailwind's CSS; write "px-2!"
views/ui.templ:8:47: "h-10" has no effect next to "h-12", which is always there and comes later in Tailwind's CSS
`)
}

// TestCheckPerhaps has classes that an element has under a condition. They keep the check quiet
// only if they are about the same.
func TestCheckPerhaps(t *testing.T) {
	o := writeProject(t, `
-- app.css --
@import "tailwindcss";
-- page.templ --
package main

templ Cells(name string, isOn bool) {
	<div class={ "flex-1", templ.KV("min-w-0", isOn) }><p class="truncate">{ name }</p></div>
	<div class={ "flex-1", templ.KV("font-bold", isOn) }><p class="truncate">{ name }</p></div>
	<button class={ "outline-none", templ.KV("focus:outline-solid", isOn) }>x</button>
	<button class={ "outline-none", templ.KV("font-bold", isOn) }>x</button>
}

templ Page(name string, isOn bool) {
	<main class="flex">@Cells(name, isOn)</main>
}
`)
	want(t, problems(t, Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "app.css")}, CheckOptions{}), `
page.templ:5:2: "truncate" in line 5 cuts nothing off, because this <div> is never narrower than the text in it; add "min-w-0"
page.templ:7:19: "outline-none" hides the keyboard focus on this <button>; leave it out, since a click shows no outline anyway
`)
}

// TestCheckPagesInGo checks pages that only the Go code of a project puts together.
func TestCheckPagesInGo(t *testing.T) {
	o := writeProject(t, `
-- go.mod --
module example.com/shop
-- app.css --
@import "tailwindcss";
-- views/layout.templ --
package views

templ Layout(title string, content templ.Component) {
	<div class="flex">
		<nav class="w-40">{ title }</nav>
		<main class="flex-1">@content</main>
	</div>
}

templ Rows() {
	<table><tbody>{ children... }</tbody></table>
}
-- views/pages.templ --
package views

type User struct {
	Name string
}

templ Home(u User) {
	<p class="truncate">{ u.Name }</p>
}

templ Row(u User, class string) {
	<tr class={ "h-9", class }><td>{ u.Name }</td></tr>
}

templ Card(u User) {
	<div class="w-40">
		<p class="truncate">{ u.Name }</p>
	</div>
}
-- server/server.go --
package server

import (
	"net/http"

	"example.com/shop/views"
	"github.com/a-h/templ"
)

func page(content templ.Component) http.Handler {
	return templ.Handler(views.Layout("Shop", content))
}

func home(w http.ResponseWriter, r *http.Request) {
	page(views.Home(userOf(r))).ServeHTTP(w, r)
}

func card(w http.ResponseWriter, r *http.Request) {
	page(views.Card(userOf(r))).ServeHTTP(w, r)
}

func row(w http.ResponseWriter, r *http.Request) {
	class := "h-8"
	ctx := templ.WithChildren(r.Context(), views.Row(userOf(r), class))
	if err := views.Rows().Render(ctx, w); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
`)
	t.Chdir(o.Dir)
	got := problems(t, Options{Dir: ".", Input: "app.css"}, CheckOptions{})
	want(t, filepath.ToSlash(got), `server/server.go:23:12: "h-8" has no effect next to "h-9" in views/pages.templ:12, which comes later in Tailwind's CSS
views/layout.templ:6:3: "truncate" in views/pages.templ:8 cuts nothing off, because this <main> is never narrower than the text in it; add "min-w-0"
`)
}

// TestWordsIn checks which classes are in an attribute of a page, and which of them are
// always there.
func TestWordsIn(t *testing.T) {
	for _, tt := range [][2]string{ // "?" is behind those with a condition, "…" stands for what isn't known
		{"", ""},
		{" p-2\n\tm-1 ", "p-2 m-1"},
		{"p-2 {{.}}", "p-2 …"},
		{"p-2{{.}} m-1", "m-1 …"},
		{"{{.}}p-2 m-1", "m-1 …"},
		{"p-2 {{if .}}m-1{{end}}", "p-2 m-1?"},
		{"p-2 {{if .}}m-1 z-10{{else}}m-2 z-10{{end}} w-4", "p-2 m-1? z-10 m-2? w-4"},
		{"{{if .}}m-1 z-10{{else if .}}m-2 z-10{{end}}", "m-1? z-10? m-2? z-10?"},
		{"p-2{{if .}} m-1{{end}} w-4", "p-2 m-1? w-4"},
		{"p-2{{if .}} m-1{{else}} m-2{{end}}", "p-2 m-1? m-2?"},
		{"p-2{{if .}}m-1{{end}} w-4", "w-4 …"},
		{"p-{{if .}}2{{else}}4{{end}} w-4", "w-4 …"},
		{"{{if .}}p-{{end}}2 w-4", "w-4 …"},
		{"{{if .}}p-2 {{end}}{{if .}}m-1 {{end}}w-4", "p-2? m-1? w-4"},
		{"{{if .}}p-2{{end}}{{if .}} m-1{{end}}", "p-2? m-1?"},
		{"{{if .}}p-2{{end}}{{if .}}m-1{{end}}", "…"},
		{"{{if .}}p-2 {{if .}}m-1{{end}}{{else}}w-4{{end}}", "p-2? m-1? w-4?"},
		{"{{if .}}p-2 {{if .}}m-1{{else}}m-1 m-2{{end}}{{else}}p-2 m-1{{end}}", "p-2 m-1 m-2?"},
		{"{{if .}}{{.}}{{end}} p-2", "p-2 …"},
		{"{{if .}}p-2{{else}}", "p-2?"},
		{"p-2 {{if", "p-2 …"},
	} {
		words, isWhole := wordsIn(tt[0], [2]int{0, len(tt[0])})
		var all []string
		for _, w := range words {
			if tt[0][w.Pos:w.Pos+len(w.Text)] != w.Text {
				t.Errorf("%q: %q is not at %d", tt[0], w.Text, w.Pos)
			}
			if w.When != classfind.Always {
				w.Text += "?"
			}
			all = append(all, w.Text)
		}
		if !isWhole {
			all = append(all, "…")
		}
		if got := strings.Join(all, " "); got != tt[1] {
			t.Errorf("%q: got %q, want %q", tt[0], got, tt[1])
		}
	}
}
