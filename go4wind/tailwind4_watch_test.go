package go4wind

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/tailwind4"
)

// TestWatchTailwind4: with Tailwind 4, Watch follows the input CSS, the
// stylesheets that it imports and the files that the scanner finds. Errors about
// what is missing end when it is there.
func TestWatchTailwind4(t *testing.T) {
	p := newProject(t, map[string]string{
		"app.css":         "@import 'tailwindcss/utilities' source('./web');\n@import './css/theme';\n",
		"other.html":      "p-9",
		"later/a.templ":   "p-1",
		"other/theme.css": "@theme { --spacing: 1px; }\n",
	})
	comes := func(folder, name string) { // all at once, with what is in it
		t.Helper()
		if err := os.Rename(p.path(folder), p.path(name)); err != nil {
			t.Fatal(err)
		}
	}
	events := p.watch(NewBuilder(Options{Dir: p.dir, Input: p.path("app.css")}))
	want := func(changed, errText, classes string) string {
		t.Helper()
		e := next(t, events)
		p.check(e, changed, errText, classes)
		return e.CSS
	}
	want("", "Can't resolve './css/theme' in '"+p.dir+"'", "")
	comes("other", "css")
	want("", "The `source(./web)` does not exist or is not a directory.", "")
	comes("later", "web")
	want("", "", "p-1")

	p.saved["web/a.templ"], p.saved["css/theme.css"] = p.saved["later/a.templ"], p.saved["other/theme.css"]
	p.write("web/a.templ", "p-2") // the class from before must go
	want("web/a.templ", "", "p-2")
	p.write("web/new/b.vue", `<p class="p-3">`)
	want("web/new/b.vue", "", "p-2 p-3")
	p.write("css/theme.css", "@theme { --spacing: 2px; }\n")
	if css := want("css/theme.css", "", "p-2 p-3"); !strings.Contains(css, "--spacing: 2px;") {
		t.Errorf("the theme is still the old one in\n%s", css)
	}
	p.write("web/.gitignore", "new/\n")
	want("web/new/b.vue", "", "p-2")

	p.write("app.css", "@import 'tailwindcss';\n.x { @apply nope; }\n")
	want("app.css", "Cannot apply unknown utility class `nope`", "p-2")
	p.write("app.css", "@tailwind utilities;\n.p-4 { color: red }\n") // for Tailwind 3
	want("app.css", "", "p-2 p-4 p-9")
	p.write("app.css", "@import './p.css';\n@tailwind utilities;\n")
	want("app.css", "Failed to find './p.css'", "p-2 p-4 p-9")
	p.write("p.css", "@theme { --spacing: 1px; }\n")
	want("p.css", "", "p-2 p-9")
	p.write("p.css", "")
	if css := want("p.css", "", "p-2 p-9"); !strings.Contains(css, "padding: 0.5rem") {
		t.Errorf("this is not Tailwind 3:\n%s", css)
	}
	p.write("app.css", "@import 'tailwindcss';\n")
	want("app.css", "", "p-2 p-9")
	p.write("other.html", "p-9")
	quiet(t, events)
}

// TestWatchTailwind4Modules: Watch follows the plugins and the config that the
// stylesheet names, and the files that these require. It loads them again only
// when one of these files changes.
func TestWatchTailwind4Modules(t *testing.T) {
	p := newProject(t, map[string]string{
		"app.css":         "@import 'tailwindcss/utilities';\n@plugin './plugins/a';\n@config './config/tailwind.js';\n",
		"page.html":       "p-one",
		"config/sizes.js": "module.exports = { one: '1px' }\n",
	})
	loaded := make(chan string, 100)
	events := p.watch(NewBuilder(Options{Dir: p.dir, Input: p.path("app.css"), LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
		loaded <- r.ID
		return tailwind4.LoadModule(r)
	}}))
	want := func(changed, errText, css string) {
		t.Helper()
		e := next(t, events)
		p.check(e, changed, errText, "")
		if !strings.Contains(e.CSS, css) {
			t.Errorf("no %q in\n%s", css, e.CSS)
		}
	}
	want("", "Can't resolve './config/tailwind.js' in '"+p.dir+"'", "")
	p.write("config/tailwind.js", "module.exports = { theme: { spacing: require('./sizes') } }\n")
	want("", "Can't resolve './plugins/a' in '"+p.dir+"'", "")
	p.write("plugins/a.js", "module.exports = ({ addUtilities }) => addUtilities({ '.a': { color: 'red' } })\n")
	want("", "", "padding: 1px;")

	for len(loaded) > 0 {
		<-loaded
	}
	p.write("page.html", "p-one a")
	want("page.html", "", "color: red;")
	if len(loaded) > 0 {
		t.Errorf("loaded %s again", <-loaded)
	}
	p.write("config/sizes.js", "module.exports = { one: '2px' }\n")
	want("config/sizes.js", "", "padding: 2px;")
	p.write("plugins/a.js", "module.exports = ({ addUtilities }) => addUtilities({ '.a': { color: 'blue' } }\n")
	want("plugins/a.js", `a.js:1:52: this "(" is not closed`, "color: red;")
	p.write("plugins/a.js", "module.exports = ({ addUtilities }) => addUtilities({ '.a': { color: 'blue' } })\n")
	want("plugins/a.js", "", "color: blue;")
	if n := len(loaded); n != 3*2 {
		t.Errorf("loaded %d modules, not both of them three times", n)
	}
	quiet(t, events)
}

// TestWatchNames: a name in the stylesheet can lead to another file while Watch runs, for
// example after an update of a package. The files from before may still be there.
func TestWatchNames(t *testing.T) {
	const plugin = "module.exports = ({ addUtilities }) => addUtilities({ '.own': { color: '%s' } })\n"
	p := newProject(t, map[string]string{
		"app.css":                  "@import 'pkg';\n@import 'tailwindcss/utilities' source('./web');\n@plugin './own';\n",
		"web/page.html":            "p-pkg own",
		"own/index.js":             fmt.Sprintf(plugin, "red"),
		"store/pkg@1/package.json": `{ "style": "a.css" }`,
		"store/pkg@1/a.css":        "@theme { --spacing-pkg: 1px; }\n",
		"store/pkg@1/b.css":        "@theme { --spacing-pkg: 2px; }\n",
		"store/pkg@2/index.css":    "@theme { --spacing-pkg: 3px; }\n",
		"node_modules/x/x.css":     "",
	})
	rename := func(from, to string) {
		t.Helper()
		if err := os.Rename(p.path(from), p.path(to)); err != nil {
			t.Fatal(err)
		}
	}
	install := func(version string) error { // as pnpm does it
		from, to := p.path("node_modules/new"), p.path("node_modules/pkg")
		if err := os.Symlink(p.path("store/pkg@"+version), from); err != nil {
			return err
		}
		if os.Rename(from, to) == nil {
			return nil
		}
		os.Remove(to) // Windows puts no folder in the place of another one
		return os.Rename(from, to)
	}
	pkg, noLinks := "store/pkg@1", install("1")
	if noLinks != nil {
		pkg = "node_modules/pkg"
		rename("store/pkg@1", pkg)
	}

	o := Options{Dir: p.dir, Input: p.path("app.css")}
	events := p.watch(NewBuilder(o))
	want := func(changed, errText, css string) {
		t.Helper()
		e := next(t, events)
		if got := p.names(e); slices.Contains(strings.Split(changed, " or "), got) {
			changed = got
		}
		p.check(e, changed, errText, "")
		if !strings.Contains(e.CSS, css) {
			t.Errorf("no %q in\n%s", css, e.CSS)
		}
		if clean, err := Build(o); (err == nil) != (e.Err == nil) || err == nil && !reflect.DeepEqual(clean, e.Result) {
			t.Errorf("%v, and not the same as from a new build:\n%+v\nwant\n%+v", err, e.Result, clean)
		}
	}
	want("", "", "--spacing-pkg: 1px;")
	p.write(pkg+"/package.json", `{ "style": "b.css" }`)
	want(pkg+"/b.css or "+pkg+"/a.css", "", "--spacing-pkg: 2px;") // this if package.json was read half written
	p.write("own.js", fmt.Sprintf(plugin, "blue"))                 // comes before the folder with that name
	want("own.js", "", "color: blue;")
	rename("web", "pages")
	want("web", "The `source(./web)` does not exist or is not a directory.", "")
	rename("pages", "web")
	want("", "", "color: blue;")
	if noLinks == nil {
		if err := install("2"); err != nil {
			t.Fatal(err)
		}
		want("store/pkg@2/index.css", "", "--spacing-pkg: 3px;")
	}
	quiet(t, events)
}

// What Tailwind says about a config is in the result of each build.
func TestTailwind4Warnings(t *testing.T) {
	p := newProject(t, map[string]string{
		"app.css":            "@import 'tailwindcss';\n@config './tailwind.config.js';\n",
		"tailwind.config.js": "module.exports = { darkMode: ['variant', '.night'] }\n",
	})
	b := NewBuilder(Options{Dir: p.dir, Input: p.path("app.css")})
	for _, class := range []string{"p-1", "p-2"} {
		p.write("page.html", class)
		res, err := b.Build()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(res.CSS, "."+class) || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "your selector must contain `&`") {
			t.Errorf("%s: warnings %q", class, res.Warnings)
		}
	}
}

// TestLateImports: there is a warning for each `@import` that browsers pass over.
func TestLateImports(t *testing.T) {
	const tailwind, font = "@import 'tailwindcss';\n", "@import url('https://example.com/a.css');\n"
	p := newProject(t, map[string]string{"page.html": "p-1", "fonts.css": "@layer a, b;\n" + font})
	for _, test := range []struct{ css, late string }{
		{font + font + tailwind, ""},
		{"/* fonts */\n@charset 'utf-8';\n@layer a, b;\n" + font + tailwind, ""},
		{"@import './fonts.css';\n" + tailwind, ""},
		{"@media print {}\n" + font + tailwind, ""}, // the first rule is empty, so it isn't in the CSS
		{tailwind + font, "app.css:2:1"},
		{font + tailwind + font + "@import url('b.css');\n", "app.css:3:1 app.css:4:1"},
		{tailwind + "@import './fonts.css';\n", "fonts.css:2:1"},
		{".a { top: 0 }\n" + font + tailwind, "app.css:2:1"},
		{"@layer base {\n  " + font + "}\n" + tailwind, "app.css:2:3"},
	} {
		p.write("app.css", test.css)
		for _, minify := range []bool{false, true} {
			res, err := Build(Options{Version: 4, Dir: p.dir, Input: p.path("app.css"), Minify: minify})
			if err != nil {
				t.Fatal(err)
			}
			var late []string
			for _, w := range res.Warnings {
				place, ok := strings.CutSuffix(w, ": browsers pass over this @import, because other rules come before it. Move it to the top of the input CSS")
				if !ok {
					t.Errorf("%s: warning %q", test.css, w)
				}
				late = append(late, strings.TrimPrefix(filepath.ToSlash(place), filepath.ToSlash(p.dir)+"/"))
			}
			if got := strings.Join(late, " "); got != test.late {
				t.Errorf("minify %t: %s\nlate %q, want %q", minify, test.css, got, test.late)
			}
		}
	}
}

// TestOpenImports: there is a warning for each `@import` and `@reference` without its
// semicolon, also in a stylesheet that is imported, and the check has it too.
func TestOpenImports(t *testing.T) {
	const font = "@import url('https://example.com/a.css')"
	p := newProject(t, map[string]string{"page.html": "p-1", "@b/page.html": "p-1", "theme.css": "@import 'tailwindcss/theme'\n@theme { --spacing: 1px }\n", "empty.css": ""})
	for _, test := range []struct{ css, open string }{
		{"@import 'tailwindcss';\n.a { top: 0 }", ""},
		{"@import 'tailwindcss'", ""},
		{"@import 'tailwindcss' /* @theme */\n\tlayer(a) source('./@b') screen and (width >= 9px);\n" + font + ";", ""},
		{"@import 'tailwindcss'\n.a { top: 0 }", "app.css:1:1"},
		{"/* ü */ @import 'tailwindcss'\n@theme { --spacing: 1px }", "app.css:1:9"},
		{"@import 'tailwindcss'\n\n@plugin './plugin.js';", "app.css:1:1"},
		{"@import 'tailwindcss' prefix(tw)\n@import './theme.css';", "app.css:1:1"},
		{font + "\n@import './empty.css'\n@import 'tailwindcss';", "app.css:1:1"},
		{"@import './empty.css'\n@theme { --spacing: 1px }\n@import 'tailwindcss' @source './views';", "app.css:1:1 app.css:3:1"},
		{"@import './theme.css';\n@import 'tailwindcss/utilities';\n", "theme.css:1:1"},
		{"@import 'tailwindcss';\n@reference './theme.css'\n.a { @apply p-1 }", "app.css:2:1 theme.css:1:1"},
	} {
		p.write("app.css", test.css)
		o := Options{Version: 4, Dir: p.dir, Input: p.path("app.css")}
		built, err := Build(o)
		if err != nil {
			t.Fatal(test.css, err)
		}
		checked, err := Check(o, CheckOptions{})
		if err != nil {
			t.Fatal(test.css, err)
		}
		for by, warnings := range map[string][]string{"build": built.Warnings, "check": checked.Remarks} {
			var open []string
			for _, w := range warnings {
				if place, ok := strings.CutSuffix(w, ": a semicolon is missing at the end of this rule, so browsers pass over all that it imports and over the rule after it"); ok {
					open = append(open, strings.TrimPrefix(filepath.ToSlash(place), filepath.ToSlash(p.dir)+"/"))
				}
			}
			if got := strings.Join(open, " "); got != test.open {
				t.Errorf("%s: %s\nopen %q, want %q in %q", by, test.css, got, test.open, warnings)
			}
		}
	}
}

// TestMinify edits a stylesheet that is minified. An error in that step says what
// is wrong, and ends when the mistake is gone.
func TestMinify(t *testing.T) {
	p := newProject(t, map[string]string{"page.html": "p-1"})
	b := NewBuilder(Options{Version: 4, Dir: p.dir, Input: p.path("app.css"), Minify: true})
	const small = "/*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */\n.p-1{padding:var(--spacing)}:root,:host{--spacing:1px}"
	const css = "@import 'tailwindcss/utilities';\n@theme { --spacing: 1px; }\n"
	for _, edit := range []struct{ css, want, err string }{
		{css + "@media (--wide) { .a { top: 0 } }", "", "go4wind: Custom media query --wide is not defined, in \"@media (--wide) {\""},
		{css, small, ""},
		{css + "@custom-media --wide (width >= 9px); .a { @media (--wide) { top: 0 } }", small + "@media (min-width:9px){.a{top:0}}", ""},
		{css + ".a { @media (--wide) { top: 0 } }", small + "@media (min-width:9px){.a{top:0}}", "go4wind: Custom media query --wide is not defined, in \"@media (--wide) {\""},
		{css + "@custom-media --wide (width >= 9px); .a { @media (--wide) { top: 0 } }", small + "@media (min-width:9px){.a{top:0}}", ""},
		{css, small, ""},
	} {
		p.write("app.css", edit.css)
		res, err := b.Build()
		message := ""
		if err != nil {
			message = err.Error()
		}
		if message != edit.err || res.CSS != edit.want {
			t.Errorf("%s\ngot  %s\n%s\nwant %s\n%s", edit.css, message, res.CSS, edit.err, edit.want)
		}
	}
}

// looks returns a function that checks the event that comes after some looks
// without one. There is no regular search meanwhile.
func (p *project) looks(w *watcher) (want func(without int, changed, classes string)) {
	return func(without int, changed, classes string) {
		p.t.Helper()
		for range without {
			if e, report, _ := w.look(); report {
				p.t.Fatalf("event for %q", p.names(e))
			}
		}
		e, report, _ := w.look()
		if !report {
			p.t.Fatal("no event")
		}
		p.check(e, changed, "", classes)
	}
}

// TestWatchIgnoreFiles: Watch sees at once that an ignore file is new, says
// something else, or is gone. It can be in any folder that has content, or
// above the project. Tailwind 3 has no config here, so it goes by them too.
func TestWatchIgnoreFiles(t *testing.T) {
	for _, version := range []int{3, 4} {
		for _, file := range []string{
			"app/.gitignore", "app/b/.gitignore", ".gitignore", "app/.ignore", "app/b/.ignore", ".ignore", ".git/info/exclude",
		} {
			t.Run(fmt.Sprintf("%d %s", version, file), func(t *testing.T) {
				p := newProject(t, map[string]string{
					".git/HEAD": "", "app/a.html": "p-1", "app/b/b.html": "p-2", "app/b/c/c.html": "p-3",
				})
				self := "" // whether the file is content too, as Tailwind has it
				if strings.HasSuffix(file, "/.ignore") {
					self = file + " "
				}
				want := p.looks(&watcher{b: NewBuilder(Options{Version: version, Dir: p.path("app")})})
				want(0, "", "p-1 p-2 p-3")
				for range 2 { // the second time the file is not new
					// Watch searches twice before it takes a file away that is still there.
					p.write(file, "c/\n")
					want(2, self+"app/b/c/c.html", "p-1 p-2")
					p.write(file, "b.html\n")
					want(2, self+"app/b/b.html app/b/c/c.html", "p-1 p-3")
					p.remove(file)
					want(1, self+"app/b/b.html", "p-1 p-2 p-3")
				}
			})
		}
	}
}

// TestWatchIgnoredFile: Watch does not search because of a file that is ignored,
// however often it comes back, but it does once the file is not ignored.
func TestWatchIgnoredFile(t *testing.T) {
	p := newProject(t, map[string]string{"a.html": "p-1", "b.html": "p-2", ".gitignore": "b.html\n"})
	w := &watcher{b: NewBuilder(Options{Version: 4, Dir: p.dir})}
	want := p.looks(w)
	want(0, "", "p-1")
	for i := range 3 {
		p.remove("b.html")
		w.look()
		w.next = time.Time{}
		w.search()
		searched := w.b.found
		p.write("b.html", "p-2")
		if _, report, _ := w.look(); report || w.b.found != searched {
			t.Errorf("time %d: event %v, searched %v", i, report, w.b.found != searched)
		}
	}
	p.remove("b.html")
	p.write(".gitignore", "c.html\n")
	p.write("a.html", "p-3")
	want(1, "a.html", "p-3")
	p.write("b.html", "p-2")
	want(1, "b.html", "p-2 p-3")
}

// The stylesheet that part.css imports is what makes it one for Tailwind 4.
func TestTailwind4HalfSaves(t *testing.T) {
	testHalfSaves(t, map[string]string{
		"input.css": "@import './part.css';\n@tailwind utilities;\n",
		"part.css":  "@import './theme.css';\n.part { color: red }\n",
		"theme.css": "@theme { --spacing: 1px; }\n",
		"a.templ":   "p-1", "b.templ": "p-2",
		".gitignore": "ignored.html\n", "ignored.html": "p-9",
	}, func(p *project) Options {
		return Options{Dir: p.dir, Input: p.path("input.css")}
	})
}

// TestUnreadable: with all files as content, one that cannot be read is skipped.
// Watch waits for it first, because the program that saves it may have locked it.
func TestUnreadable(t *testing.T) {
	if !hasUnreadable() {
		t.Skip("everything can be read here")
	}
	defer func() { stat = statFile }()
	stat = func(path string) entry {
		e := statFile(path)
		if e.size == 0 {
			e.size = 1 // Watch would wait for an empty file anyway
		}
		return e
	}
	for _, version := range []int{3, 4} {
		p := newProject(t, map[string]string{"a.html": "p-1", "b.html": "p-2", "c.html": "p-3", ".gitignore": "c.html"})
		lock := func(name string) {
			t.Helper()
			p.remove(name)
			if err := os.Symlink(unreadable, p.path(name)); err != nil {
				t.Fatal(err)
			}
		}
		want := p.looks(&watcher{b: NewBuilder(Options{Version: version, Dir: p.dir})})
		want(0, "", "p-1 p-2")
		lock("b.html")
		want(maxPauses, "b.html", "p-1")
		p.write("a.html", "p-4")
		want(1, "a.html", "p-4")

		// Without the ignore file more files are content.
		lock(".gitignore")
		want(maxPauses, "c.html", "p-3 p-4")
		p.remove(".gitignore")
		p.write(".gitignore", "a.html")
		want(2, "a.html", "p-3")
	}
}
