package gotw

import (
	"os"
	"strings"
	"testing"

	"github.com/gav4you/go-tailwind/tailwind4"
)

// TestWatchTailwind4: with Tailwind 4, Watch follows the input CSS, the
// stylesheets that it imports and the files that the scanner finds. Errors about
// what is missing end when it is there.
func TestWatchTailwind4(t *testing.T) {
	p := newProject(t, map[string]string{
		"app.css":     "@import 'tailwindcss/utilities' source('./web');\n@import './css/theme';\n",
		"other.html":  "p-9",
		"web/a.templ": "p-1",
	})
	if err := os.Rename(p.path("web"), p.path("later")); err != nil {
		t.Fatal(err)
	}
	events := p.watch(NewBuilder(Options{Dir: p.dir, Input: p.path("app.css")}))
	want := func(changed, errText, classes string) string {
		t.Helper()
		e := next(t, events)
		p.check(e, changed, errText, classes)
		return e.CSS
	}
	want("", "Can't resolve './css/theme' in '"+p.dir+"'", "")
	p.write("css/theme.css", "@theme { --spacing: 1px; }\n")
	want("", "The `source(./web)` does not exist or is not a directory.", "")
	if err := os.Rename(p.path("later"), p.path("web")); err != nil {
		t.Fatal(err)
	}
	want("", "", "p-1")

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
	want("app.css", "", "p-4")
	p.write("app.css", "@import './p.css';\n@tailwind utilities;\n")
	want("app.css", "Failed to find './p.css'", "p-4")
	p.write("p.css", "@theme { --spacing: 1px; }\n")
	want("p.css", "", "p-2 p-9")
	p.write("p.css", "")
	want("p.css", "", "")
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
	want("plugins/a.js", `plugins/a.js:1:52: this "(" is not closed`, "color: red;")
	p.write("plugins/a.js", "module.exports = ({ addUtilities }) => addUtilities({ '.a': { color: 'blue' } })\n")
	want("plugins/a.js", "", "color: blue;")
	if n := len(loaded); n != 3*2 {
		t.Errorf("loaded %d modules, not both of them three times", n)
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

// The stylesheet that part.css imports is what makes it one for Tailwind 4.
func TestTailwind4HalfSaves(t *testing.T) {
	testHalfSaves(t, map[string]string{
		"input.css": "@import './part.css';\n@tailwind utilities;\n",
		"part.css":  "@import './theme.css';\n.part { color: red }\n",
		"theme.css": "@theme { --spacing: 1px; }\n",
		"a.templ":   "p-1", "b.templ": "p-2",
	}, func(p *project) Options {
		return Options{Dir: p.dir, Input: p.path("input.css")}
	})
}

// TestTailwind4Unreadable: a file that cannot be read is skipped. Watch waits for
// it first, because the program that saves it may have locked it.
func TestTailwind4Unreadable(t *testing.T) {
	const unreadable = "/proc/self/mem"
	if _, err := os.Stat(unreadable); err != nil {
		t.Skip(err)
	}
	p := newProject(t, map[string]string{"a.html": "p-1", "b.html": "p-2"})
	w := watcher{b: NewBuilder(Options{Version: 4, Dir: p.dir})}
	want := func(looks int, changed, classes string) {
		t.Helper()
		for range looks {
			if e, report, _ := w.look(); report {
				t.Fatalf("event for %s", p.names(e))
			}
		}
		e, report, _ := w.look()
		if !report {
			t.Fatal("no event")
		}
		p.check(e, changed, "", classes)
	}
	want(0, "", "p-1 p-2")
	p.remove("b.html")
	if err := os.Symlink(unreadable, p.path("b.html")); err != nil {
		t.Fatal(err)
	}
	want(maxPauses, "b.html", "p-1")
	p.write("a.html", "p-3")
	want(1, "a.html", "p-3")
}
