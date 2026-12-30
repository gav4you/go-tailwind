package go4wind

import (
	"errors"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
)

// TestVersion chooses the version for one project after another. A project is
// its files, with the input CSS in app.css.
func TestVersion(t *testing.T) {
	type files map[string]string
	css := func(text string) files { return files{"app.css": text} }
	const loads3, loads4 = "@tailwind base;", `@import "tailwindcss";`
	for _, test := range []struct {
		files   files
		options Options
		want    string // the version and the reason, and "missing" if a file that is not there could change them
	}{
		{css(loads4), Options{}, `4, app.css has @import "tailwindcss"`},
		{css("@import\n'tailwindcss/theme.css' layer(theme);"), Options{}, `4, app.css has @import "tailwindcss/theme"`},
		{css("@tailwind utilities; @theme { --color-a: red }"), Options{}, "4, app.css has @theme"},
		{css("@import 'tailwindcss/utilities' layer(utilities);"), Options{}, `4, app.css has @import "tailwindcss/utilities" layer()`},
		{css("@import 'tailwindcss/base' layer(a); @import 'tailwindcss/utilities' layer(b);"), Options{}, `3, app.css has @import "tailwindcss/base"`},
		{css(loads3), Options{}, "3, app.css has @tailwind base"},
		{css(`@import "tailwindcss/base"; @import "tailwindcss/utilities";`), Options{}, `3, app.css has @import "tailwindcss/base"`},
		{css("@tailwind utilities;"), Options{}, "3, nothing in app.css is only for Tailwind 4"},
		{css(`@tailwind utilities; @import "go4wind/fixes.css";`), Options{}, `4, app.css has @import "go4wind/fixes"`},
		{css(`@tailwind base; @import "go4wind/fixes.css";`), Options{}, "3, app.css has @tailwind base"},
		{css("a { b: theme(colors.red.500) }"), Options{}, "3, nothing in app.css is only for Tailwind 4"},
		{css(""), Options{}, `3, app.css has no @import "tailwindcss" and nothing else of Tailwind`},
		{css("/* @tailwind base; */ @import 'https://a.b/c.css'; a { color: red }"), Options{}, `3, app.css has no @import "tailwindcss" and nothing else of Tailwind`},
		{files{"app.css": "@import './a.css';", "a.css": "a { color: red }"}, Options{}, `3, app.css has no @import "tailwindcss" and nothing else of Tailwind`},
		{files{"app.css": "@import './a.css';", "a.css": "a { @apply flex }"}, Options{}, "3, nothing in app.css is only for Tailwind 4"},

		// Projects on Tailwind 3 have some of what only Tailwind 4 knows, and
		// those on Tailwind 4 may still have rules of Tailwind 3.
		{css(loads3 + "@custom-variant dark (&:where(.dark, .dark *));"), Options{}, "3, app.css has @tailwind base"},
		{css(loads4 + loads3), Options{}, `4, app.css has @import "tailwindcss"`},

		// Tailwind 3 stops at a layer of its own when there is no rule for it.
		{css("@layer theme, base; @layer components { a {} }"), Options{}, "4, app.css has @layer components without @tailwind components"},
		{files{"app.css": `@import "./a.css" layer(base);`, "a.css": "a {}"}, Options{}, "4, app.css has layer(base) without @tailwind base"},
		{files{"app.css": `@import "./a.css";`, "a.css": "@layer utilities;"}, Options{}, "4, a.css has @layer utilities without @tailwind utilities"},
		{css(`@import url("https://a.b/c.css"); @layer base {}`), Options{}, "4, app.css has @layer base without @tailwind base"},
		{css(`@import "./b.css"; @layer base {}`), Options{}, "4, app.css has @layer base without @tailwind base, missing"},
		// The rule can be in an import, and with the utilities it was forgotten.
		{files{"app.css": `@import "./a.css"; @layer base {}`, "a.css": loads3}, Options{}, "3, a.css has @tailwind base"},
		{files{"app.css": `@import url("a.css"); @layer base {}`, "a.css": loads3}, Options{}, "3, nothing in app.css is only for Tailwind 4"},
		{files{"app.css": `@import "./a.css"; @layer base {}`, "a.css": "@tailwind utilities;"}, Options{}, "3, nothing in app.css is only for Tailwind 4"},
		{css("@import 'tailwindcss/utilities'; @layer base {}"), Options{}, "3, nothing in app.css is only for Tailwind 4"},
		{css("@layer base {}"), Options{Content: TemplContent}, "3, nothing in app.css is only for Tailwind 4"},

		// The stylesheet counts, not what else is there.
		{files{"app.css": loads4, "tailwind.config.js": "", "package.json": `{"tailwindcss": "3"}`}, Options{}, `4, app.css has @import "tailwindcss"`},
		{files{"app.css": loads3, "package.json": `{"tailwindcss": "4"}`}, Options{}, "3, app.css has @tailwind base"},
		{css(loads4), Options{Content: TemplContent}, `4, app.css has @import "tailwindcss"`},

		// But where it says nothing, a package.json that asks only for Tailwind 4 does.
		{files{"app.css": "@tailwind utilities;", "package.json": `{"tailwindcss": "^4.1"}`}, Options{}, "4, package.json asks for Tailwind 4"},
		{files{"app.css": "a { color: red }", "package.json": `{"@tailwindcss/cli": "latest"}`}, Options{}, "4, package.json asks for Tailwind 4"},
		{files{"app.css": "@tailwind utilities;", "package.json": `{"tailwindcss": "^3.4"}`}, Options{}, "3, nothing in app.css is only for Tailwind 4"},
		{files{"app.css": "@tailwind utilities;", "package.json": `{"tailwindcss": "^3.4", "@tailwindcss/postcss": "^4"}`}, Options{}, "3, nothing in app.css is only for Tailwind 4"},
		{files{"app.css": "@tailwind utilities;", "package.json": `{"tailwindcss": "^4.1"}`}, Options{Content: TemplContent}, "3, nothing in app.css is only for Tailwind 4"},
		{files{"app.css": `@import "./b.css";`, "package.json": `{"tailwindcss": "^4.1"}`}, Options{}, "4, package.json asks for Tailwind 4, missing"},
		{files{"app.css": "@tailwind utilities;", "package.json": "{}", "web/package.json": `{"tailwindcss": "4"}`}, Options{Frontend: []string{"web"}}, "4, web/package.json asks for Tailwind 4"},
		{files{"app.css": "@tailwind utilities;", "package.json": `{"tailwindcss": "3"}`, "web/package.json": `{"tailwindcss": "4"}`}, Options{Frontend: []string{"web"}}, "3, nothing in app.css is only for Tailwind 4"},

		// Imports count, those in node_modules too, but not when the stylesheet
		// itself says enough.
		{files{"app.css": `@import "./css/a.css";`, "css/a.css": `@import "./b";`, "css/b.css": loads4}, Options{}, `4, css/b.css has @import "tailwindcss"`},
		{files{"app.css": `@import "ui"; @tailwind utilities;`, "node_modules/ui/index.css": "@theme {}"}, Options{}, "4, node_modules/ui/index.css has @theme"},
		{css(`@import "tw-animate-css"; @tailwind utilities;`), Options{}, "4, tw-animate-css/tw-animate.css has @theme"},
		{files{"app.css": `@import "tw-animate-css"; @tailwind utilities;`, "node_modules/tw-animate-css/index.css": "a {}"}, Options{}, "3, nothing in app.css is only for Tailwind 4"},
		{files{"app.css": `@import "./a.css"; @theme {}`, "a.css": loads3}, Options{}, "3, a.css has @tailwind base"},
		{files{"app.css": `@import "./a.css";` + loads3, "a.css": loads4}, Options{}, "3, app.css has @tailwind base"},
		{files{"app.css": `@import "./a.css"; @import "./b.css";`, "a.css": "@import './a.css'; @theme {}", "b.css": "@utility a {}"}, Options{}, "4, a.css has @theme"},
		{css(`@import "https://a.b/c.css"; @import "tailwindcss/utilities";`), Options{}, "3, nothing in app.css is only for Tailwind 4"},
		{css(`@import "./b.css";`), Options{}, "3, nothing in app.css is only for Tailwind 4, missing"},
		{files{"app.css": `@import "./a.css";`, "a.css": `@import "./b.css";`}, Options{}, "3, nothing in app.css is only for Tailwind 4, missing"},
		{css(`@import "./b.css"; @theme {}`), Options{}, "4, app.css has @theme"},

		// Without a stylesheet
		{nil, Options{}, "4, there is no input CSS and no tailwind.config file"},
		{files{"tailwind.config.ts": "", "package.json": `{"tailwindcss": "4"}`}, Options{}, "3, there is tailwind.config.ts"},
		{files{"package.json": `{"devDependencies": { "tailwindcss" : "^3.4.17" }}`}, Options{}, "3, package.json asks for Tailwind 3"},
		{files{"package.json": `{"dependencies": {"tailwindcss": "~2.2", "a": "4"}}`}, Options{}, "3, package.json asks for Tailwind 3"},
		{files{"package.json": `{"dependencies": {"tailwindcss": "^4.1.3", "a": "3"}}`}, Options{}, "4, there is no input CSS and no tailwind.config file"},
		{files{"package.json": `{"dependencies": {"tailwindcss": "latest", "tailwindcss-a": "3"}}`}, Options{}, "4, there is no input CSS and no tailwind.config file"},
		{files{"package.json": `{"dependencies": {"tailwindcss": "^12.0"}}`}, Options{}, "4, there is no input CSS and no tailwind.config file"},
		{files{"web/tailwind.config.js": ""}, Options{}, "4, there is no input CSS and no tailwind.config file"},
		{files{"web/tailwind.config.js": ""}, Options{Frontend: []string{"web"}}, "3, there is web/tailwind.config.js"},
		{files{"web/package.json": `{"tailwindcss": "3"}`}, Options{Frontend: []string{"web"}}, "3, web/package.json asks for Tailwind 3"},
		{nil, Options{Content: TemplContent}, "3, there are options that are only for Tailwind 3"},
		{nil, Options{Config: tailwind.NewObj()}, "3, there are options that are only for Tailwind 3"},
		{nil, Options{Pipeline: Next}, "3, there is no input CSS, and the pipeline is next"},
		{css(loads4), Options{Pipeline: Next}, `4, app.css has @import "tailwindcss"`},
		{css("@layer base {}"), Options{Pipeline: PostCSS}, "4, app.css has @layer base without @tailwind base"},

		// A stylesheet as a text, which can stand for a file
		{nil, Options{InputCSS: loads4}, `4, input.css has @import "tailwindcss"`},
		{nil, Options{InputCSS: loads3}, "3, input.css has @tailwind base"},
		{nil, Options{InputCSS: " "}, `3, input.css has no @import "tailwindcss" and nothing else of Tailwind`},
		{files{"a.css": loads4}, Options{InputCSS: "@import './a.css';"}, `4, a.css has @import "tailwindcss"`},
		{css(loads3), Options{InputCSS: loads4}, `4, app.css has @import "tailwindcss"`},

		{css(loads4), Options{Version: 3}, "3, "},
		{css(loads3), Options{Version: 4}, "4, "},
	} {
		p := newProject(t, test.files)
		test.options.Dir = p.dir
		if _, ok := test.files["app.css"]; ok {
			test.options.Input = p.path("app.css")
		}
		version, reason, missing, err := test.options.version(&versionFiles{deps: deps{}})
		if err != nil {
			t.Errorf("%v: %v", test.files, err)
		}
		got := string(rune('0'+version)) + ", " + filepath.ToSlash(strings.ReplaceAll(reason, p.dir+string(filepath.Separator), ""))
		if missing {
			got += ", missing"
		}
		if got != test.want {
			t.Errorf("%v with %+v:\n%s, want\n%s", test.files, test.options, got, test.want)
		}
		if strings.Contains(got, "without") && !missing { // so only Tailwind 4 can build it
			for v := 3; v <= 4; v++ {
				test.options.Version = v
				if _, err := Build(test.options); (err != nil) != (v == 3) {
					t.Errorf("%v with Tailwind %d: %v", test.files, v, err)
				}
			}
		}
	}
	if _, _, _, err := (Options{Input: "missing.css"}).version(&versionFiles{deps: deps{}}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("without a file: %v", err)
	}
}

// TestOtherVersion expects a warning when the version is a guess and a page has
// Tailwind 3's script for the browser.
func TestOtherVersion(t *testing.T) {
	const script = `<script src="https://cdn.tailwindcss.com?plugins=forms"></script>`
	p := newProject(t, map[string]string{"README.md": script, "a.html": "p-1", "b.templ": script, "c.html": script, "app.css": "@import 'tailwindcss';"})
	b := NewBuilder(Options{Dir: p.dir})
	check := func(b *Builder, version int, page string) {
		t.Helper()
		var want []string
		if page != "" {
			want = []string{filepath.ToSlash(p.path(page)) + " loads Tailwind 3 in the browser, but this stylesheet is for Tailwind 4. The option -tailwind 3 makes one for Tailwind 3, or Version in Go"}
		}
		res, err := b.Build()
		if err != nil || res.Version != version || !slices.Equal(res.Warnings, want) {
			t.Errorf("Tailwind %d, error %v, warnings %q, want %q", res.Version, err, res.Warnings, want)
		}
	}
	check(b, 4, "b.templ")
	p.write("b.templ", `<link rel="stylesheet" href="app.css">`)
	check(b, 4, "c.html")
	p.remove("c.html")
	check(b, 4, "")
	p.write("c.html", script)
	check(b, 4, "c.html")
	check(NewBuilder(Options{Dir: p.dir, Version: 4}), 4, "")
	check(NewBuilder(Options{Dir: p.dir, Version: 3}), 3, "")
	check(NewBuilder(Options{Dir: p.dir, Input: p.path("app.css")}), 4, "")
}

// TestWatchVersion: the version changes over with the project while Watch runs,
// and each event says which one it is.
func TestWatchVersion(t *testing.T) {
	p := newProject(t, map[string]string{"a.html": "p-1"})
	events := p.watch(NewBuilder(Options{Dir: p.dir}))
	want := func(changed, errText, classes string, version int, reason string, warnings ...string) {
		t.Helper()
		e := next(t, events)
		p.check(e, changed, errText, classes)
		short := func(text string) string {
			return filepath.ToSlash(strings.ReplaceAll(text, p.dir+string(filepath.Separator), ""))
		}
		if e.Version != version || short(e.VersionReason) != reason {
			t.Fatalf("version %d, %s, want %d, %s", e.Version, short(e.VersionReason), version, reason)
		}
		if got := short(strings.Join(e.Warnings, "|")); got != strings.Join(warnings, "|") {
			t.Fatalf("warnings %s, want %s", got, warnings)
		}
	}
	const nothing = "there is no input CSS and no tailwind.config file"
	want("", "", "p-1", 4, nothing)
	p.write("tailwind.config.json", `{"content": ["./*.html"], "theme": {"spacing": {"1": "4px"}}}`)
	want("tailwind.config.json", "", "p-1", 3, "there is tailwind.config.json")
	p.write("a.html", "p-1 p-2") // the theme has no 2
	want("a.html", "", "p-1", 3, "there is tailwind.config.json")
	p.remove("tailwind.config.json")
	want("tailwind.config.json", "", "p-1 p-2", 4, nothing)
}

// TestWatchVersionOfInput does so for a project that moves from Tailwind 3 to 4.
func TestWatchVersionOfInput(t *testing.T) {
	p := newProject(t, map[string]string{
		"a.html":               "p-1 p-2",
		"app.css":              "@tailwind base;\n@tailwind utilities;\n",
		"tailwind.config.json": `{"content": ["./*.html"], "theme": {"spacing": {"1": "4px"}}}`,
	})
	events := p.watch(NewBuilder(Options{Dir: p.dir, Input: p.path("app.css")}))
	want := func(changed, errText, classes string, version int, reason string, warnings ...string) {
		t.Helper()
		e := next(t, events)
		p.check(e, changed, errText, classes)
		if e.Version != version || e.VersionReason != p.path("app.css")+" has "+reason {
			t.Fatalf("version %d, %s", e.Version, e.VersionReason)
		}
		if got := strings.Join(e.Warnings, "|"); got != strings.Join(warnings, "|") {
			t.Fatalf("warnings %s, want %s", got, warnings)
		}
	}
	want("", "", "p-1", 3, "@tailwind base")
	p.write("app.css", "@import 'tailwindcs';\n@theme { --spacing: 1px; }\n")
	want("app.css", "Can't resolve 'tailwindcs'", "p-1", 4, "@theme")
	p.write("app.css", "@import 'tailwindcss';\n@theme { --spacing: 1px; }\n")
	unused := p.path("tailwind.config.json") + " is not used, because Tailwind 4 needs @config in the input CSS for that. If your pages look right, delete it"
	want("app.css", "", "p-1 p-2", 4, `@import "tailwindcss"`, unused)
	p.remove("tailwind.config.json")
	want("tailwind.config.json", "", "p-1 p-2", 4, `@import "tailwindcss"`)
	p.write("tailwind.config.json", "{")
	want("tailwind.config.json", "", "p-1 p-2", 4, `@import "tailwindcss"`, unused)
	p.write("tailwind.config.json", "{}")
	want("tailwind.config.json", "", "p-1 p-2", 4, `@import "tailwindcss"`, unused)
	p.write("app.css", "@import 'tailwindcss';\n@config './tailwind.config.json';\n@theme { --spacing: 1px; }\n")
	want("app.css", "", "p-1 p-2", 4, `@import "tailwindcss"`)
}

// TestWatchVersionOfImport: when an import leads to a new file, that file is what changed. A
// package.json isn't, which can tell the version only from then on and isn't there.
func TestWatchVersionOfImport(t *testing.T) {
	p := newProject(t, map[string]string{
		"app.css": "@import './gone';\n@import './theme';\n", "theme.css": "@theme { --spacing: 1px; }\n",
	})
	events := p.watch(NewBuilder(Options{Dir: p.dir, Input: p.path("app.css")}))
	p.check(next(t, events), "", "./gone", "")
	p.write("theme", ".b { top: 0 }\n") // comes before theme.css
	p.check(next(t, events), "theme", "./gone", "")
}

// TestVersionOfImport: an import that leads to another file can change the version.
func TestVersionOfImport(t *testing.T) {
	p := newProject(t, map[string]string{
		"app.css": "@import './theme';\n@tailwind utilities;\n", "theme.css": ".a { top: 0 }\n", "a.html": "p-1",
		"tailwind.config.js": "module.exports = { content: ['./*.html'] }\n",
	})
	o := Options{Dir: p.dir, Input: p.path("app.css")}
	b := NewBuilder(o)
	check := func(version int) {
		t.Helper()
		got, err := b.Build()
		if want, _ := Build(o); err != nil || got.Version != version || !reflect.DeepEqual(got, want) {
			t.Errorf("Tailwind %d, %v\n%+v\nwant\n%+v", version, err, got, want)
		}
	}
	check(3)
	p.write("theme", "@theme { --spacing: 1px; }\n") // comes before theme.css
	check(4)
	p.remove("theme")
	check(3)
	p.write("theme", ".b { top: 0 }\n")
	check(3)
}

// TestVersionOfSheet: many stylesheets in a Node build have no sign of a version, or
// one of Tailwind 3 where Tailwind 4 is installed. Then the packages of the project
// count.
func TestVersionOfSheet(t *testing.T) {
	type files map[string]string
	installed := func(version string) files {
		return files{"node_modules/tailwindcss/package.json": `{ "name": "tailwindcss", "version": "` + version + `" }`}
	}
	for _, test := range []struct {
		css     string
		files   files
		options Options
		want    int
	}{
		{`@import "tailwindcss";`, files{"package.json": `{"tailwindcss": "3"}`, "tailwind.config.js": ""}, Options{}, 4},
		{"@tailwind base;", files{"package.json": `{"tailwindcss": "4"}`, "tailwind.config.js": ""}, Options{}, 4},
		{"@tailwind base;", files{"package.json": `{"@tailwindcss/vite": "4", "tailwindcss": "3"}`}, Options{}, 3},
		{"@tailwind base;", installed("4.3.5"), Options{}, 3},
		{"@tailwind base;", files{"package.json": `{"tailwindcss": "4"}`}, Options{ConfigPath: "a.js"}, 3},
		{`@reference "./app.css"; .a { @apply p-1 }`, files{"package.json": `{"tailwindcss": "3"}`}, Options{}, 4},
		{`@import "./b.css";`, files{"src/b.css": "@theme {}", "package.json": `{"tailwindcss": "3"}`}, Options{}, 4},
		{"@import './b.css';", nil, Options{}, 4},

		{".a { @apply p-1 }", files{"package.json": `{"devDependencies": { "tailwindcss" : "^3.4.17" }}`}, Options{}, 3},
		{".a { @apply p-1 }", files{"package.json": `{"devDependencies": { "tailwindcss" : "~4.1" }}`, "tailwind.config.js": ""}, Options{}, 4},
		{"@tailwind utilities;", files{"package.json": `{"devDependencies": { "@tailwindcss/postcss": "latest" }}`, "tailwind.config.js": ""}, Options{}, 4},
		{"@tailwind utilities;", files{"package.json": `{"devDependencies": { "@tailwindcss/turbopack": "latest" }}`, "tailwind.config.js": ""}, Options{}, 4},
		{"@tailwind utilities;", files{"package.json": `{"tailwindcss": "10.0.0"}`}, Options{}, 4},
		{"@tailwind utilities;", files{"package.json": `{"tailwindcss": "2"}`, "node_modules/tailwindcss/package.json": `{"version": "4.0.0"}`}, Options{}, 3},
		{"", installed("3.4.19"), Options{}, 3},
		{"", installed("4.0.0-beta.1"), Options{}, 4},
		{"", files{"package.json": `{"tailwindcss": "latest"}`, "../node_modules/tailwindcss/package.json": `{"version":"3.0.0"}`}, Options{}, 3},
		{"", files{"package.json": `{"peerDependencies": {"tailwindcss": ">=3"}, "devDependencies": {"tailwindcss": "^4"}}`, "../node_modules/tailwindcss/package.json": `{"version":"4.0.0"}`}, Options{}, 4},
		{"", files{"tailwind.config.ts": ""}, Options{}, 3},
		{"@config './a.js'; @tailwind utilities;", nil, Options{}, 3},
		{"@tailwind utilities;", nil, Options{}, 4},
		{"", nil, Options{}, 4},
		{"@layer components { .a {} }", files{"package.json": `{"tailwindcss": "3"}`}, Options{}, 3},
		{"@layer components { .a {} }", files{"tailwind.config.js": ""}, Options{}, 4},

		{`@import "tailwindcss";`, nil, Options{Version: 3}, 3},
		{"@tailwind base;", nil, Options{Version: 4}, 4},
		{`@import "tailwindcss";`, nil, Options{ConfigPath: "a.js"}, 3},
		{`@import "tailwindcss";`, nil, Options{Config: tailwind.NewObj()}, 3},
	} {
		p := newProject(t, nil)
		for name, text := range test.files {
			p.write("app/"+name, text)
		}
		test.options.Dir = p.path("app")
		if got := test.options.versionOfSheet(test.css, p.path("app/src/app.css")); got != test.want {
			t.Errorf("%q in %q: %d, want %d", test.css, test.files, got, test.want)
		}
	}
}
