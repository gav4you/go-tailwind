package go4wind

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestCheckUnlayered checks a project with rules that are in no layer.
func TestCheckUnlayered(t *testing.T) {
	t.Parallel()
	o := writeProject(t, `
-- css/app.css --
@import "tailwindcss" source("..");
@import "./more.css";
@import "./tidy.css" layer(components);
@plugin "daisyui";
@theme { --color-brand: #f00; --radius-tile: 6px }
* { margin: 0; box-sizing: border-box }
H1, h2 { font-weight: 500; color: #111 !important }
.panel, a.tile {
  padding: 1rem 2rem;
  border-radius: var(--radius-tile);
  background: linear-gradient(red, blue);
}
.panel.wide { padding-inline: 4rem }
.panel:hover { opacity: .5 }
.topnav { display: none }
.topnav.open { display: block }
.card-body { padding: 1rem }
@media print { .panel { color: black } }
@layer components { .box { padding: 1rem } }
-- css/more.css --
.note { transition: color .3s; animation: note 1s; box-shadow: none; }
.note.hidden { display: block }
.flex-col { flex-direction: column }
[data-x="1"], .row { gap: 1px }
-- css/tidy.css --
.tidy { padding: 1rem }
-- views/home.templ --
package views

templ Home(open bool) {
	<h1 class="text-xl font-bold text-red-500">the color is an important one</h1>
	<h3 class="font-bold prose-sm">no h1</h3>
	<div class="panel p-4 px-8 rounded-md bg-brand">the same as in the rule, a part of it, or below an image</div>
	<div class="panel p-3 hover:p-3 md:rounded-full opacity-20 before:p-1 *:p-1"></div>
	<a class="panel wide px-16 mx-2"></a>
	<a class={ "tile p-3", templ.KV("panel p-9", open) } href="/">two lists</a>
	<b class="tile p-3">no a</b>
	<nav class="topnav flex">a script opens it</nav>
	<nav class="topnav md:flex">here it should open on large screens</nav>
	<p class="note hidden transition-colors [animation-delay:150ms] shadow-lg shadow-none"></p>
	<p class="card-body p-8 text-xs">a class of daisyUI</p>
	<p class="flex-col flex-row md:flex-row">a contradiction, except for the last one</p>
	<p class="row gap-2"></p>
	<p class="box tidy p-4 m-4! mt-1!">in a layer, or important</p>
}
-- views/list.go --
package views

var rowClass = "panel p-6 my-8"
-- docs/index.html --
<p class="panel p-7">
`)
	o = Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "css", "app.css")}
	check := func(co CheckOptions) string {
		return strings.ReplaceAll(filepath.ToSlash(problems(t, o, co)), filepath.ToSlash(o.Dir)+"/", "")
	}
	const reported = `
css/app.css:6:1: "*" is in no layer, so "mx-2" in views/home.templ:8 and 1 more of Tailwind's classes have no effect. To let them win, put the rule into @layer base
css/app.css:7:1: "H1, h2" is in no layer, so "font-bold" in views/home.templ:4 has no effect. To let it win, put the rule into @layer base
css/app.css:8:1: ".panel, a.tile" is in no layer, so "p-3" in views/home.templ:7 and 5 more of Tailwind's classes have no effect. To let them win, put the rule into @layer components
css/app.css:15:1: ".topnav" is in no layer, so "md:flex" in views/home.templ:12 has no effect. To let it win, put the rule into @layer components
css/app.css:17:1: ".card-body" is in no layer, so "p-8" in views/home.templ:14 has no effect. To let it win, put the rule into @layer utilities.own
css/more.css:1:1: ".note" is in no layer, so "[animation-delay:150ms]" in views/home.templ:13 and 1 more of Tailwind's classes have no effect. To let them win, put the rule into @layer components
css/more.css:3:1: ".flex-col" is in no layer, so "md:flex-row" in views/home.templ:15 has no effect
css/more.css:4:1: "[data-x='1'], .row" is in no layer, so "gap-2" in views/home.templ:16 has no effect. To let it win, put the rule into @layer components
`
	want(t, check(CheckOptions{}), reported)
	want(t, check(CheckOptions{Ignore: []string{"panel", "font-*", "md:*", "p-8", "gap-2", "m*-*"}}), `
css/more.css:1:1: ".note" is in no layer, so "[animation-delay:150ms]" in views/home.templ:13 and 1 more of Tailwind's classes have no effect. To let them win, put the rule into @layer components
`)
	// With this import daisyUI's classes are in the layer for components
	sheet, err := os.ReadFile(o.Input)
	if err != nil {
		t.Fatal(err)
	}
	corrected := strings.Replace(string(sheet), `@import "./more.css";`, `@import "go4wind/fixes.css"; @import "./more.css";`, 1)
	addFiles(t, o.Dir, "\n-- css/app.css --\n"+corrected)
	want(t, check(CheckOptions{}), strings.Replace(reported, "@layer utilities.own", "@layer components", 1))
	addFiles(t, o.Dir, "\n-- css/app.css --\n"+string(sheet))

	res, err := Check(o, CheckOptions{Files: []string{filepath.Join(o.Dir, "views", "list.go")}})
	if err != nil || len(res.Problems) != 2 || len(res.Files) != 2 {
		t.Errorf("one file: problems %v in %v, error %v", res.Problems, res.Files, err)
	}

	// With another stylesheet it is not certain which pages have the rule
	addFiles(t, o.Dir, `
-- css/admin.css --
@import "tailwindcss" source("../admin");
.panel { padding: 0 }
`)
	got := check(CheckOptions{})
	for rule, isThere := range map[string]bool{`"*"`: false, `"H1, h2"`: false, `".panel, a.tile"`: false, `".note"`: true} {
		if strings.Contains(got, rule) != isThere {
			t.Errorf("a problem with %s: want %t, got\n%s", rule, isThere, got)
		}
	}
}

// TestUnlayeredWarnings builds stylesheets with a rule for all elements.
func TestUnlayeredWarnings(t *testing.T) {
	const all = "* { margin: 0; padding: 0 }"
	for _, tt := range []struct{ css, page, warning string }{
		{all, "p-4", `input.css:2:1: "*" is in no layer, so "p-4" has no effect. To let it win, put the rule into @layer base`},
		{all, "mt-1 flex p-4 -m-2 hover:px-2 text-lg", `input.css:2:1: "*" is in no layer, so "-m-2" and 3 more of Tailwind's classes have no effect. To let them win, put the rule into @layer base`},
		{all, "m-0 p-0 flex mt-auto!", ""},
		{"@layer base { " + all + " }", "p-4", ""},
		{".card { padding: 0 }", "card p-4", ""}, // whether they are on one element is for Check to say
		{"*.card, *[hidden] { padding: 0 }", "card p-4", ""},
	} {
		res, err := BuildText(TextOptions{CSS: "@import \"tailwindcss\";\n" + tt.css, Content: []string{tt.page}})
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(res.Warnings, "\n"); got != tt.warning {
			t.Errorf("%s with %q: got\n%s\nwant\n%s", tt.css, tt.page, got, tt.warning)
		}
	}
}

// TestUnlayeredLater changes a page: a build only looks at the classes that are new then.
func TestUnlayeredLater(t *testing.T) {
	p := newProject(t, map[string]string{"app.css": "@import 'tailwindcss';\n* { margin: 0; padding: 0 }\n"})
	opts := Options{Dir: p.dir, Input: p.path("app.css")}
	b := NewBuilder(opts)
	for _, tt := range []struct{ page, warning string }{
		{"flex", ""},
		{"flex p-4", `"p-4" has no effect`},
		{"flex p-4 text-lg", `"p-4" has no effect`},
		{"-m-2 p-4 2xl:mt-[3px] hover:px-1 m-0", `"-m-2" and 3 more of Tailwind's classes have no effect`},
		{"2xl:mt-[3px]", `"2xl:mt-[3px]" has no effect`},
		{"text-lg", ""},
		{"text-lg -m-2", `"-m-2" has no effect`},
	} {
		p.write("a.html", tt.page)
		got, err := b.Build()
		if err != nil {
			t.Fatal(err)
		}
		want, err := NewBuilder(opts).Build()
		if err != nil {
			t.Fatal(err)
		}
		if text := strings.Join(got.Warnings, "\n"); !slices.Equal(got.Warnings, want.Warnings) || !strings.Contains(text, tt.warning) || (text == "") != (tt.warning == "") {
			t.Errorf("with %q: got\n%s\nwant\n%s", tt.page, text, strings.Join(want.Warnings, "\n"))
		}
	}
}

// TestOneLine: a message has up to 200 bytes of a stylesheet, without half a character at the end.
func TestOneLine(t *testing.T) {
	long := strings.Repeat("a", 199)
	for css, want := range map[string]string{
		".a {\n\tcolor:  red;\n}": ".a { color: red; }", long + "b": long + "b", long + "bc": long + "b…", long + "é": long + "…",
	} {
		if got := oneLine(css); got != want {
			t.Errorf("%q: got %q", css, got)
		}
	}
}
