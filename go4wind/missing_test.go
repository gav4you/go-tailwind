package go4wind

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// builtNames are names that are put together at run time, in the ways that code
// does that.
const builtNames = `
-- views/home.templ --
package views

templ Home(n int, kind, size string, on bool) {
	<main class={ "p-4 bg-" + color(kind) + "-500" }>
		<p class={ fmt.Sprintf("grid-cols-%d gap-2", n) }>x</p>
		<p class={ "text-" + size, "w-" + size, "col-" + strconv.Itoa(3), "tab-" + strconv.Itoa(4) }>x</p>
		@Box("rose", "mt-8")
		<p class="border-zinc-300 border-{ kind }"></p>
		<p class={ "btn-" + color(kind), "ring-" + color(kind) }>x</p>
	</main>
}

templ Box(tone, more string) {
	<p class={ "text-" + tone + "-400 " + more, "hover:text-" + tone + "-600" }>x</p>
}
-- views/color.go --
package views

func color(kind string) string {
	switch kind {
	case "error":
		return "red"
	case "ok":
		return "green"
	}
	return "zinc"
}
-- views/home_test.go --
package views

const testClass = "bg-" + "pink" + "-500"
-- static/app.js --
const tones = { a: "sky", b: "teal", c: "pink", d: "lime", e: "cyan", f: "blue", g: "fuchsia" };
el.className = ` + "`fill-${tones[key]}-200 flex`" + `;
other.className = ` + "`tracking-[3px]${on ? \" mt-8\" : \"\"}`" + `;
-- css/site.css --
.btn-red, .btn-green, .btn-zinc { color: red }
.ring-red { color: red }
`

func TestCheckBuilt(t *testing.T) {
	o := writeProject(t, builtNames+`
-- tailwind.config.js --
module.exports = { content: ["./views/*.{templ,go}", "./static/*.js"], safelist: ["hover:text-rose-600"] }
`)
	o = Options{Dir: o.Dir}
	const same = `
static/app.js:2:17: "fill-sky-200", "fill-teal-200", "fill-pink-200", "fill-lime-200" and 3 more are put together at run time, so Tailwind does not see them; write them out in full
`
	const templ = `views/home.templ:4:21: "bg-red-500", "bg-green-500" and "bg-zinc-500" are put together at run time, so Tailwind does not see them; write them out in full
views/home.templ:5:27: "grid-cols-*" is put together at run time, so Tailwind does not see it; write out each class in full
views/home.templ:14:14: "text-rose-400" is put together at run time, so Tailwind does not see it; write it out in full
`
	want(t, problems(t, o, CheckOptions{}), same+templ)
	want(t, problems(t, o, CheckOptions{Ignore: []string{"bg-*", "grid-*", "fill-*"}}), `
views/home.templ:14:14: "text-rose-400" is put together at run time, so Tailwind does not see it; write it out in full
`)
	want(t, problems(t, o, CheckOptions{Files: []string{filepath.Join(o.Dir, "views", "home_test.go"), filepath.Join(o.Dir, "views", "color.go")}}), "")

	// The classes are in the stylesheet once the name is written out, anywhere
	list := filepath.Join(o.Dir, "views", "list.go")
	if err := os.WriteFile(list, []byte("package views\n\n// bg-red-500 bg-green-500 bg-zinc-500 grid-cols-12 text-rose-400"), 0o644); err != nil {
		t.Fatal(err)
	}
	want(t, problems(t, o, CheckOptions{}), same)
	if err := os.Remove(list); err != nil {
		t.Fatal(err)
	}

	// Tailwind 4 does not see a class that touches a ${ either
	sheet := func(css string) Options {
		t.Helper()
		file := filepath.Join(o.Dir, "css", "app.css")
		if err := os.WriteFile(file, []byte(css), 0o644); err != nil {
			t.Fatal(err)
		}
		return Options{Dir: o.Dir, Input: file}
	}
	want(t, problems(t, sheet(`@import "tailwindcss"; @source inline("hover:text-rose-600");`), CheckOptions{}), same+
		`static/app.js:3:20: "tracking-[3px]" touches what is filled in after it, so Tailwind does not see it; put a space between them
`+templ)
	want(t, problems(t, sheet(`@import "tailwindcss"; @source inline("{hover:,}text-rose-{400,600} grid-cols-3 tracking-[3px]"); @source not inline("{bg,fill}-{red,green,zinc,sky,teal,pink,lime,cyan,blue,fuchsia}-{200,500}");`), CheckOptions{}), "")
	want(t, problems(t, sheet(`@layer theme, utilities; @import "tailwindcss/theme.css" layer(theme);`), CheckOptions{}), "")
	o = sheet(`@import "tailwindcss";`)
	o.Candidates = []string{"flex"}
	want(t, problems(t, o, CheckOptions{}), "")
}

// TestCheckBuiltOfTwo has names with more than one value in them. Only if each value is always
// the same is it known what they are.
func TestCheckBuiltOfTwo(t *testing.T) {
	o := writeProject(t, `
-- in.css --
@import "tailwindcss";
-- views/tone.go --
package views

const (
	side  = "t"
	color = "rose"
	shade = "400"
)

func tone(kind string) string {
	if kind == "error" {
		return "teal"
	}
	return "sky"
}
-- views/home.templ --
package views

templ Home(kind string) {
	<p class={ "text-" + color + "-" + shade }>x</p>
	<p class={ "bg-" + tone(kind) + "-" + shade }>x</p>
	<p class={ fmt.Sprintf("m%s-%s", side, "3") }>x</p>
}
`)
	want(t, problems(t, Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "in.css")}, CheckOptions{}), `
views/home.templ:4:14: "text-rose-400" is put together at run time, so Tailwind does not see it; write it out in full
views/home.templ:5:14: "bg-*-*" is put together at run time, so Tailwind does not see it; write out each class in full
views/home.templ:6:26: "mt-3" is put together at run time, so Tailwind does not see it; write it out in full
`)
}

// TestCheckPages has a page that the app uses and that Tailwind does not see.
func TestCheckPages(t *testing.T) {
	t.Parallel()
	const project = `
-- go.mod --
module example.com/app
-- main.go --
package main

import (
	"example.com/app/internal/views"
)

func main() { views.Home() }
-- internal/views/home.templ --
package views

templ Home() {
	<main class="flex gap-2 p-4 mt-8">
		<p class="text-red-500 card">x</p>
	</main>
}
-- internal/views/home_templ.go --
// Code generated by templ - DO NOT EDIT.

package views

const generatedClass = "flex gap-2 p-4 mt-8 text-red-500 card"
-- web/index.html --
<p class="p-4"></p>
<script src="/static/menu.js?v=1"></script>
-- static/menu.js --
el.classList.add("max-w-4xl", "max-h-40", "p-4");
-- css/card.css --
.card { color: red }
`
	const menu = "-- static/menu.js --\nel.className = 'p-4';" // which is in the stylesheet
	for _, tt := range []struct{ name, config, css, more, templ, js string }{
		{name: "as it is", templ: `"gap-2" and 3 more of its classes are not in the CSS`, js: `"max-w-4xl" and 1 more of its classes are not in the CSS`},
		{name: "one class", more: menu + "\n-- internal/views/home.templ --\npackage views\n\n// x\n<p class=\"p-4 mt-8\"></p><p class=\"sm:p-4 md:p-4\"></p>\n-- web/a.html --\n<p class=\"sm:p-4 md:p-4\">", templ: `"mt-8" is not in the CSS`},
		{name: "a space in the pattern", config: `"./web/*.html", "./internal/**/*.{html, templ}"`, css: `@source "../internal/**/*.{html, templ}";`,
			templ: `"gap-2" and 3 more of its classes are not in the CSS; write "./internal/**/*.{html,templ}" in place of "./internal/**/*.{html, templ}"`, js: `"max-w-4xl" and 1 more of its classes are not in the CSS`},
		{name: "patterns that find nothing", config: `"./web/*.html", "./*.html", "./src/**/*.js", "./node_modules/a/*.js", "./internal/view/*.{templ,html}", "!./public/*.html"`,
			css:   `@source "../*.html"; @source "../src/**/*.js"; @source "../node_modules/a/*.js"; @source "../internal/view/*.{templ,html}"; @source not "../public/*.html";`,
			templ: `"gap-2" and 3 more of its classes are not in the CSS`, js: `"max-w-4xl" and 1 more of its classes are not in the CSS`},
		{name: "code for the browser that go generate builds", more: menu + "\n-- main.go --\npackage main\n\n//go:generate go tool goweb build --out static ./internal/views\n",
			templ: `"gap-2" and 3 more of its classes are not in the CSS`},
		{name: "Tailwind's script in a comment", more: "-- admin/admin.html --\n<!-- <script src=\"https://cdn.tailwindcss.com\"></script> -->",
			templ: `"gap-2" and 3 more of its classes are not in the CSS`, js: `"max-w-4xl" and 1 more of its classes are not in the CSS`},

		// A build makes a file of them that a pattern matches
		{name: "templ's Go files", more: menu + "\n-- internal/views/home_templ.go --\n", config: `"./web/*.html", "./internal/**/*.{go, js}"`, css: `@source "../internal/**/*_templ.go";`},
		{name: "a bundler's scripts", more: "-- public/htmx.js --\n", config: `"./web/*.html", "./public/*.js"`, css: `@source "../public";`, templ: `"gap-2" and 3 more of its classes are not in the CSS`},
		{name: "a generator's pages", config: `"./web/*.html", "./public/**/*.html"`, css: `@source "../public/**/*.html";`},
		{name: "a generator's folder", config: `"./web/*.html", "./public/**"`, css: `@source "../public";`},
		{name: "a file that git ignores", more: "-- .gitignore --\n/public/\n-- public/index.html --\n", config: `"./web/*.html", "./public/**/*.html"`, css: `@source "../public/**/*.html";`},
		{name: "a list of classes", more: "-- classes.txt --\n", config: `"./web/*.html", "./classes.txt"`, css: `@source "../classes.txt";`},

		// Now nothing uses them
		{name: "no import", more: menu + "\n-- main.go --\npackage main\n\n// \"example.com/app/internal/views\"\n"},
		{name: "another package", more: menu + "\n-- main.go --\npackage main\n\nimport \"example.com/app/other/views\"\n\nconst route = \"/internal/views\""},
		{name: "no name", more: "-- web/index.html --\n<p class=\"p-4\"></p> <!-- /menu.js --> menu.json\n-- main.go --\npackage main\n"},

		// They are left out on purpose, or can have their classes from elsewhere
		{name: "left out", config: `"./web/*.html", "!./internal/**", "!./static"`, css: "@source not \"../internal\";\n@source not \"../static/*.js\";"},
		{name: "left out with a space", config: `"./web/*.html", "!./{internal, static}/**/*.{templ, js}"`, css: `@source not "../{internal, static}/**/*.{templ, js}";`},
		{name: "ignored by git", more: "-- .gitignore --\n/internal/\n/static/menu.js"},
		{name: "another stylesheet", more: "-- admin/admin.css --\n@import \"tailwindcss\";"},
		{name: "a page that loads Tailwind", more: "-- admin/admin.html --\n<script src=\"https://cdn.tailwindcss.com\"></script>"},

		// Neither is a page
		{name: "few classes", more: "-- internal/views/home.templ --\npackage views\n<p class=\"flex gap-2 mt-8\"></p>\n-- static/menu.js --\nel.className = 'max-w-4xl'"},
		{name: "many other classes", more: "-- internal/views/home.templ --\npackage views\n<p class=\"gap-2 mt-8 mb-8 a b c\"></p>\n-- static/menu.js --\nel.className = 'max-w-4xl max-w-6xl max-w-xl a b c'"},
		{name: "an email", more: menu + "\n-- internal/views/home.templ --\n\n-- internal/views/welcome_email.templ --\npackage views\n<p class=\"p-4 mt-8 gap-2 max-w-4xl\"></p>"},
		{name: "a Go file that is not built", more: menu + "\n-- internal/views/home.templ --\n\n-- internal/views/gen.go --\n//go:build ignore\n\npackage main\n\nconst someClass = \"p-4 mt-8 gap-2 max-w-4xl\""},
		{name: "a bundle", more: "-- internal/views/home.templ --\n\n-- static/menu.js --\nel.className = 'max-w-4xl max-w-6xl max-w-xl';" + strings.Repeat("f();", 1000)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			expected := func(what string) (out string) {
				if tt.templ != "" {
					line := "4:20"
					if tt.name == "one class" {
						line = "4:15"
					}
					out = "internal/views/home.templ:" + line + ": " + what + " this file, so " + tt.templ + "\n"
				}
				if tt.js != "" {
					out += "static/menu.js:1:19: " + what + " this file, so " + tt.js + "\n"
				}
				return out
			}
			if tt.config == "" {
				tt.config = `"./web/*.html"`
			}
			files := project + tt.more + "\n-- tailwind.config.js --\nmodule.exports = { content: [" + tt.config + "] }\n-- css/app.css --\n@tailwind base;\n@tailwind utilities;\n"
			o := Options{Dir: writeProject(t, files).Dir}
			got := problems(t, o, CheckOptions{}) // without a word about the stylesheet
			want(t, got, expected(`no pattern in "content" matches`))
			withInput := func(result string) {
				o.Input = filepath.Join(o.Dir, "css", "app.css")
				want(t, problems(t, o, CheckOptions{}), result)
				css, err := os.ReadFile(o.Input)
				if err != nil {
					t.Fatal(err)
				}
				o.InputCSS = string(css) // which stands for the file
				want(t, problems(t, o, CheckOptions{}), result)
			}
			withInput(got)

			files = project + tt.more + "\n-- css/app.css --\n@import \"tailwindcss\" source(none);\n@source \"../web\";\n" + tt.css
			o = Options{Dir: writeProject(t, files).Dir}
			withInput(strings.ReplaceAll(expected("no @source has"), `"./internal`, `"../internal`))
		})
	}

	// With files named, the problems in each are together, from its top
	o := Options{Dir: writeProject(t, project+"\n-- tailwind.config.js --\nmodule.exports = { content: ['./web/*.html'] }\n-- static/menu.js --\na.className = 'flx p-4 max-w-4xl max-h-40 mt-8 gap-2 w-full h-full m-4 flx'").Dir}
	res, err := Check(o, CheckOptions{Files: []string{filepath.Join(o.Dir, "static", "menu.js"), filepath.Join(o.Dir, "web", "index.html")}})
	if err != nil {
		t.Fatal(err)
	}
	var classes []string
	for _, p := range res.Problems {
		classes = append(classes, p.Class)
	}
	if got := strings.Join(classes, " "); got != "flx max-w-4xl flx" || len(res.Files) != 2 {
		t.Errorf("problems with %s in %q", got, res.Files)
	}
	// and otherwise the pages come last
	if res, err := Check(o, CheckOptions{}); err != nil || len(res.Files) != 3 || len(res.Problems) != 2 {
		t.Errorf("problems %v in %q, error %v", res.Problems, res.Files, err)
	}

	// The app does not use the stylesheet of an example
	o = Options{Dir: writeProject(t, project+"\n-- tailwind.config.js --\nmodule.exports = { content: ['./web/*.html'] }\n-- examples/app.css --\n@tailwind utilities;\n").Dir}
	o.Input = filepath.Join(o.Dir, "examples", "app.css")
	want(t, problems(t, o, CheckOptions{}), "")
}

// TestCheckOtherBuild has options that do not say which files a build scans, so
// that nobody knows what its stylesheet has.
func TestCheckOtherBuild(t *testing.T) {
	const (
		page    = "\n-- views/home.templ --\npackage views\n\ntempl Home(n int) {\n\t<p class={ \"flx\", fmt.Sprintf(\"grid-cols-%d\", n) }></p>\n}"
		config  = "\n-- tailwind.config.js --\nmodule.exports = { content: [\"./views/*.templ\", \"./web/*.html\"] }\n-- web/a.html --\n"
		without = "\n-- tailwind.config.js --\nmodule.exports = {}"
		slip    = "views/home.templ:4:14: unknown class \"flx\"; did you mean \"flex\"?\n"
		built   = "views/home.templ:4:33: \"grid-cols-*\" is put together at run time, so Tailwind does not see it; write out each class in full\n"
	)
	for _, tt := range []struct {
		name, files string
		content     []string // of the options
		named       bool     // the page is in CheckOptions.Files
		want        string
	}{
		{"the config says it", page + config, nil, false, slip + built},
		{"the config says it, with a file", page + config, nil, true, slip + built},
		{"the options say it", page + without, []string{"./views/*.templ"}, false, slip + built},
		{"nothing says it", page + without, nil, true, slip},
		{"the options say something else", page + config, []string{"./views/*.templ"}, false, slip},
	} {
		t.Run(tt.name, func(t *testing.T) {
			o := Options{Dir: writeProject(t, tt.files).Dir, Content: tt.content}
			co := CheckOptions{}
			if tt.named {
				co.Files = []string{filepath.Join(o.Dir, "views", "home.templ")}
			}
			want(t, problems(t, o, co), tt.want)
		})
	}
}

// TestCheckGenerated has a project whose build only scans the Go files that
// templ generates: the mistakes in them are in the templ files.
func TestCheckGenerated(t *testing.T) {
	const files = `
-- a.templ --
<p class="flx">
-- a_templ.go --
// Code generated by templ - DO NOT EDIT.

package a

const class = "flx"
-- b_templ.go --
// Code generated by templ - DO NOT EDIT.

package a

const class = "flx" // its templ file is gone
-- app.css --
@import "tailwindcss" source(none);
@source "./*_templ.go";
`
	for _, o := range []Options{{Content: []string{"./*_templ.go"}, Version: 3}, {Input: "app.css"}} {
		o.Dir = writeProject(t, files).Dir
		if o.Input != "" {
			o.Input = filepath.Join(o.Dir, o.Input)
		}
		want(t, problems(t, o, CheckOptions{}), "a.templ:1:11: unknown class \"flx\"; did you mean \"flex\"?\n")
	}
}
