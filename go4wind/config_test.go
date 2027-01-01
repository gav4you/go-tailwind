package go4wind

import (
	"cmp"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/cssdiff"
	"github.com/gav4you/go4wind/tailwind"
)

// TestConfigFiles builds the projects in testdata/config from their own
// tailwind.config.js or .ts, and expects what the Tailwind CLI writes for them
// (reference/make-config-fixtures.cjs).
func TestConfigFiles(t *testing.T) {
	dirs, _ := filepath.Glob("../testdata/config/*/expected.css")
	if len(dirs) == 0 {
		t.Fatal("no fixtures")
	}
	for _, f := range dirs {
		dir := filepath.Dir(f)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			want, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir) // as Tailwind ran
			o := Options{Input: "input.css"}
			if _, err := os.Stat(o.Input); err != nil {
				o.Input = "../input.css"
			}
			if more, _ := filepath.Glob("config/tailwind.config.*"); len(more) > 0 {
				o.ConfigPath = more[0]
			}
			res, err := Build(o)
			if err != nil {
				t.Fatal(err)
			}
			if res.CSS != string(want) {
				r := cssdiff.Compare(string(want), res.CSS)
				t.Errorf("differs from Tailwind's CSS: %s\n%s", r.Summary(), r.Report(5))
			}
		})
	}
}

// TestPluginWarnings has a plugin that writes on the console when it has no icon for a
// name. If it returns nothing then, the build ends with Tailwind 4. With Tailwind 3 the
// plugin runs only once, and is asked only once for a name.
func TestPluginWarnings(t *testing.T) {
	const config = `module.exports = { content: ["*.html"], plugins: [({ matchComponents }) => {
  console.log("Thank you!")
  console.warn("Old option:", null, 5, {})
  matchComponents({ icon: name => {
    if (name === "home") return { width: "1em" }
    if (name === "none") console.error("No icon:", new Error(name))
    else console.warn("No icon:", new (class extends TypeError {})(name), new Error())
    return name === "none" ? undefined : {}
  }})
}] }`
	const old = "Old option: null 5 object, "
	for version, project := range map[int]struct{ css, second, third string }{
		3: {"@tailwind components;", "No icon: hose Error", "No icon: none"},
		4: {"@import 'tailwindcss/utilities';\n@config './tailwind.config.js';", old + "No icon: hose Error", "Cannot convert undefined or null to object. The plugin says: No icon: none"},
	} {
		p := newProject(t, map[string]string{"tailwind.config.js": config, "app.css": project.css})
		b := NewBuilder(Options{Version: version, Dir: p.dir, Input: p.path("app.css")})
		for _, step := range []struct{ page, want string }{
			{"icon-[home] icon-[hom] hover:icon-[hom]", old + "No icon: hom Error"},
			{"icon-[home] icon-[hose]", project.second},
			{"icon-[home] icon-[none]", project.third},
		} {
			p.write("a.html", step.page)
			var got string
			if res, err := b.Build(); err != nil {
				got = err.Error()
			} else {
				got = strings.Join(res.Warnings, ", ")
			}
			if got != step.want {
				t.Errorf("Tailwind %d, %s:\ngot  %s\nwant %s", version, step.page, got, step.want)
			}
		}
		p.write("a.html", "icon-[home]")
		p.write("app.css", project.css+"\n.x { top: 0 }")
		if res, err := b.Build(); err != nil || strings.Join(res.Warnings, ", ")+", " != old {
			t.Errorf("Tailwind %d, a new stylesheet: %q, %v", version, res.Warnings, err)
		}
	}
}

// TestLineClamp expects that the plugin @tailwindcss/line-clamp is left out
// where Tailwind runs as a PostCSS plugin. TestConfigFiles has what the command
// makes of it.
func TestLineClamp(t *testing.T) {
	for _, pipeline := range []Pipeline{PostCSS, Next} {
		var css [2]string
		for i, plugins := range []string{"", "plugins: [require('@tailwindcss/line-clamp')]"} {
			dir := t.TempDir()
			for name, text := range map[string]string{
				"tailwind.config.js": "module.exports = { content: ['./index.html'], " + plugins + " }",
				"index.html":         `<p class="line-clamp-2 line-clamp-[7] line-clamp-none">`,
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			res, err := Build(Options{Dir: dir, Pipeline: pipeline})
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Warnings) != i {
				t.Errorf("%s: warnings %q", pipeline, res.Warnings)
			}
			css[i] = res.CSS
		}
		if css[0] != css[1] || !strings.Contains(css[0], `.line-clamp-\[7\]`) {
			t.Errorf("%s: the CSS is not the same without the plugin:\n%s", pipeline, css[1])
		}
	}
}

// TestAllFiles: without a config Tailwind 3 finds class names where Tailwind 4
// does, but not in stylesheets, nor in files that are no text.
func TestAllFiles(t *testing.T) {
	p := newProject(t, map[string]string{
		"input.css": "@tailwind utilities;", "a.html": "p-1", "web/b.js": "p-2", ".gitignore": "c.html\n", "c.html": "p-3",
		"node_modules/d/d.js": "p-4", "static/app.css": ".p-5 {}", "web/more.pcss": "a { @apply p-6 }", "server": "p-7\x00", "e.png": "p-8",
	})
	b := NewBuilder(Options{Dir: p.dir, Input: p.path("input.css")})
	check := func(classes, warnings string) {
		t.Helper()
		res, err := b.Build()
		p.check(Event{Result: res, Err: err}, "", "", classes)
		if got := strings.ReplaceAll(strings.Join(res.Warnings, "\n"), filepath.ToSlash(p.dir)+"/", ""); got != warnings {
			t.Errorf("warnings %q, want %q", got, warnings)
		}
	}
	check("p-1 p-2", "")
	const unused = "/tailwind.config.js is not used, because it is not in the project's own folder. The option -config can name it, or ConfigPath in Go"
	p.write("web/tailwind.config.js", "module.exports = { content: ['./a.html'] }")
	check("p-1 p-2", "web"+unused)
	for _, dir := range []string{"a", "b", "c", "d"} {
		p.write(dir+"/tailwind.config.js", "module.exports = {}")
	}
	check("p-1 p-2", "a"+unused+"\nb"+unused+"\nc"+unused+"\n2 more configs in other folders are not used either")
	for _, dir := range []string{"a", "b", "c", "d"} {
		p.remove(dir + "/tailwind.config.js")
	}
	p.write("tailwind.config.js", "module.exports = { content: ['./c.html'] }")
	check("p-3", "")
	p.write("tailwind.config.js", "module.exports = {}")
	check("", noContent)
	p.remove("tailwind.config.js")
	p.remove("web/tailwind.config.js")
	p.write("input.css", "@import 'tailwindcss';")
	check("p-1 p-2 p-6 p-7", "") // as Tailwind 4 has it
	p.write("input.css", "@tailwind utilities;")
	check("p-1 p-2", "")
}

// TestConfigSources gives Build its config in the other ways it takes one.
func TestConfigSources(t *testing.T) {
	const js = `module.exports = { content: ['./index.html'], theme: { extend: { spacing: { js: '1px' } } } }`
	const ts = `export default { content: ['./index.html'], theme: { extend: { spacing: { ts: '2px' } } } }`
	const html = `<p class="p-js p-ts p-go p-cwd p-1 prose"></p>`
	const noContent = "The `content` option in your Tailwind CSS configuration is missing or empty. Configure your content sources or your generated CSS will be missing styles."
	goConfig := tailwind.NewObj("content", []any{"./index.html"},
		"theme", tailwind.NewObj("extend", tailwind.NewObj("spacing", tailwind.NewObj("go", "3px"))))
	for _, c := range []struct {
		name     string
		files    map[string]string
		options  Options
		want     []string // classes with a rule
		warnings []string
	}{
		{"a file in Dir", map[string]string{"tailwind.config.js": js}, Options{}, []string{"p-1", "p-js"}, nil},
		{"the first of two files", map[string]string{"tailwind.config.ts": ts, "tailwind.config.js": js}, Options{}, []string{"p-1", "p-js"}, nil},
		{"TypeScript", map[string]string{"tailwind.config.ts": ts}, Options{}, []string{"p-1", "p-ts"}, nil},
		{"JSON", map[string]string{"tailwind.config.json": `{ "content": ["./index.html"], "safelist": ["p-2", { "pattern": "^p-[34]$" }] }`}, Options{}, []string{"p-1", "p-2", "p-3", "p-4"}, nil},
		{"no file", nil, Options{Content: []string{"*.html"}}, []string{"p-1"}, nil},
		{"no file and no content", nil, Options{Version: 3}, []string{"p-1"}, nil}, // see TestAllFiles
		{"an empty list of content", nil, Options{Content: []string{}}, nil, []string{noContent}},
		{"a file without content", map[string]string{"tailwind.config.js": "module.exports = {}"}, Options{}, nil, []string{noContent}},
		{"a value without content", nil, Options{Config: tailwind.NewObj()}, nil, []string{noContent}},
		{"a value", map[string]string{"tailwind.config.js": js}, Options{Config: goConfig}, []string{"p-1", "p-go"}, nil},
		{"plugins", map[string]string{"tailwind.config.js": js}, Options{Plugins: []string{"@tailwindcss/typography"}}, []string{"p-1", "p-js", "prose"}, nil},
		{"candidates", nil, Options{Candidates: []string{"p-2", "p-js"}}, []string{"p-2"}, nil},
		{"a class that two plugins have", nil, Options{Plugins: []string{"tailwindcss-animate"}, Candidates: []string{"p-2", "duration-[1s]"}}, []string{"p-2"},
			[]string{"The class `duration-[1s]` is ambiguous and matches multiple utilities, so it has no CSS. If this is content and not a class, replace it with `duration-&lsqb;1s&rsqb;` to silence this warning."}},
		{"a plugin without a function", map[string]string{"tailwind.config.js": strings.Replace(js, "theme", "plugins: [{ config: {} }, {}], theme", 1)}, Options{}, []string{"p-1", "p-js"},
			[]string{"plugins[1] in your Tailwind CSS configuration has neither a function nor a config, so it adds nothing."}},
		{"darkMode and experimental", map[string]string{"tailwind.config.js": strings.Replace(js, "theme", "darkMode: false, experimental: { optimizeUniversalDefaults: true, generalizedModifiers: false }, theme", 1)}, Options{}, []string{"p-1", "p-js"},
			[]string{
				"The `darkMode` option in your Tailwind CSS configuration is set to `false`, which now behaves the same as `media`. Change `darkMode` to `media` or remove it entirely.",
				"You have enabled experimental features: optimizeUniversalDefaults. Experimental features in Tailwind CSS are not covered by semver, may introduce breaking changes, and can change at any time.",
			}},
		{"selectors for darkMode", map[string]string{"tailwind.config.js": strings.Replace(js, "theme", "darkMode: ['variant', ['.dark', '.night', '.black &']], theme", 1)}, Options{}, []string{"p-1", "p-js"},
			[]string{
				"When using `variant` for `darkMode`, you must provide a selector. Example: `darkMode: [\"variant\", \".your-selector &\"]`",
				"When using `variant` for `darkMode`, your selector must contain `&`. Example `darkMode: [\"variant\", \".your-selector &\"]`",
			}},
		{"names as plugins", map[string]string{"tailwind.config.js": strings.Replace(js, "theme", "plugins: ['a', '@tailwindcss/typography', ['b'], require('autoprefixer')], theme", 1)}, Options{}, []string{"p-1", "p-js"},
			[]string{
				`plugins[0] in your Tailwind CSS configuration is the text "a" and not a plugin, so it adds nothing.`,
				`plugins[1] in your Tailwind CSS configuration is the text "@tailwindcss/typography" and not a plugin, so it adds nothing. The plugin itself is require("@tailwindcss/typography").`,
				"plugins[2] in your Tailwind CSS configuration has neither a function nor a config, so it adds nothing.",
			}},
		{"a plugin from import()", map[string]string{"tailwind.config.js": strings.Replace(js, "theme", "plugins: [import('@tailwindcss/typography')], theme", 1)}, Options{}, []string{"p-1", "p-js"},
			[]string{"One of the plugins in your Tailwind CSS configuration is a promise, for which Tailwind doesn't wait. If it comes from import(), use require() in its place."}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, s := range c.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(html), 0o644); err != nil {
				t.Fatal(err)
			}
			c.options.Dir = dir
			c.options.Pipeline = PostCSS
			res, err := Build(c.options)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, m := range regexp.MustCompile(`(?m)^\.([\w-]+) \{`).FindAllStringSubmatch(res.CSS, -1) {
				if !slices.Contains(got, m[1]) {
					got = append(got, m[1])
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, c.want) {
				t.Errorf("classes %q, want %q", got, c.want)
			}
			if !slices.Equal(res.Warnings, c.warnings) {
				t.Errorf("warnings %q, want %q", res.Warnings, c.warnings)
			}
		})
	}
}

// TestNoInput builds without an input file. The command of Tailwind 3 writes no
// new line at the end then.
func TestNoInput(t *testing.T) {
	for pipeline, want := range map[Pipeline]string{
		"":      "\n.p-1 {\n  padding: 0.25rem;\n}",
		CLI:     "\n.p-1 {\n  padding: 0.25rem;\n}",
		PostCSS: "\n.p-1 {\n  padding: 0.25rem;\n}\n",
	} {
		res, err := Build(Options{Version: 3, Pipeline: pipeline, Candidates: []string{"p-1"}})
		if err != nil {
			t.Fatal(err)
		}
		if end := res.CSS[max(0, len(res.CSS)-len(want)):]; end != want {
			t.Errorf("%q: the CSS ends in %q, want %q", pipeline, end, want)
		}
	}
}

// TestPluginVersion: there is a warning when the package.json of a project asks for another
// version of a plugin than Go has, and the plugin is not installed.
func TestPluginVersion(t *testing.T) {
	const (
		config  = "module.exports = { content: [{ raw: 'btn' }], plugins: [require('@tailwindcss/forms'), require('daisyui')], daisyui: { themes: ['none'] } }"
		noTheme = `daisyUI has no theme "none", so it is left out.`
	)
	other := func(name, has, uses string) string {
		return "This project has " + name + " " + has + ", but go4wind uses its own port of " + uses + ", so some styles can differ. It uses the plugin itself if that is installed."
	}
	for _, c := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"unknown", nil, nil},
		{"the same major version", map[string]string{"package.json": `{ "devDependencies": { "daisyui": "^4.0.0", "@tailwindcss/forms": "~0.5" } }`}, nil},
		{"no number", map[string]string{"package.json": `{ "dependencies": { "daisyui": "latest", "@tailwindcss/forms": "workspace:*" } }`}, nil},
		{"asked for", map[string]string{"package.json": `{ "dependencies": { "daisyui": "^3.9.4", "@tailwindcss/forms": "^0.4.1" } }`},
			[]string{other("@tailwindcss/forms", "^0.4.1", "0.5.11"), other("daisyui", "^3.9.4", "4.12.24")}},
		{"installed, the same", map[string]string{"node_modules/daisyui/package.json": `{ "version": "4.12.24" }`, "package.json": `{ "dependencies": { "daisyui": ">=3" } }`}, nil},
	} {
		dir := t.TempDir()
		c.files = maps.Clone(c.files)
		if c.files == nil {
			c.files = map[string]string{}
		}
		c.files["tailwind.config.js"] = config
		for name, s := range c.files {
			name = filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		res, err := Build(Options{Dir: dir})
		if err != nil {
			t.Fatal(err)
		}
		if want := append(c.want, noTheme); !slices.Equal(res.Warnings, want) {
			t.Errorf("%s:\ngot  %q\nwant %q", c.name, res.Warnings, want)
		}
	}
}

// TestFlowbite builds a project that has Flowbite's plugin, and its scripts in
// the content, with and without the package.
func TestFlowbite(t *testing.T) {
	const (
		config = "module.exports = { content: ['./index.html', './node_modules/flowbite/**/*.js'], corePlugins: { preflight: false }, plugins: [require('flowbite/plugin')] }"
		other  = "This project has flowbite ^3.1.2, but go4wind uses its own port of 2.5.2, so some styles can differ. It uses the plugin itself if that is installed."
	)
	for _, c := range []struct {
		name        string
		files       map[string]string
		has, hasNot string
		warnings    []string
	}{
		{"not installed", nil, ".tooltip-arrow .bg-gray-900\\/50", ".mine", nil},
		{"another version, not installed", map[string]string{"package.json": `{ "devDependencies": { "flowbite": "^3.1.2" } }`}, ".tooltip-arrow .bg-gray-900\\/50", ".mine", []string{other}},
		{"installed", map[string]string{
			"package.json":                       `{ "devDependencies": { "flowbite": "^3.1.2" } }`,
			"node_modules/flowbite/package.json": `{ "version": "3.1.2" }`,
			"node_modules/flowbite/plugin.js":    "module.exports = require('tailwindcss/plugin').withOptions(() => ({ addUtilities }) => addUtilities({ '.mine': { zoom: 1 } }))",
			"node_modules/flowbite/lib/a.js":     "el.className = 'mine p-7'",
		}, ".mine .p-7", ".tooltip-arrow .bg-gray-900\\/50", nil},
	} {
		dir := t.TempDir()
		files := map[string]string{"tailwind.config.js": config, "index.html": `<p class="p-1">`}
		maps.Copy(files, c.files)
		for name, s := range files {
			name = filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		res, err := Build(Options{Dir: dir})
		if err != nil {
			t.Fatal(err)
		}
		for i, classes := range []string{c.has + " .p-1", c.hasNot} {
			for _, class := range strings.Fields(classes) {
				if strings.Contains(res.CSS, class) != (i == 0) {
					t.Errorf("%s: %s is in the CSS: %v", c.name, class, i != 0)
				}
			}
		}
		if !slices.Equal(res.Warnings, c.warnings) {
			t.Errorf("%s: warnings %q, want %q", c.name, res.Warnings, c.warnings)
		}
	}
}

// TestWrongPlugin: these entries of plugins are errors.
func TestWrongPlugin(t *testing.T) {
	for config, want := range map[string]string{
		`{ "plugins": ["a"] }`:                           `config: plugin "a" is not available in Go (available: `,
		`{ "plugins": [[]] }`:                            "config: plugins[0] is not a plugin",
		`{ "plugins": [1] }`:                             "config: plugins[0] is not a plugin",
		`{ "plugins": [["@tailwindcss/forms", "a"]] }`:   `config: the options of plugin "@tailwindcss/forms" are not an object`,
		"module.exports = { plugins: [false, null] }":    "config: plugins[1] is not a plugin",
		"module.exports = { plugins: [{}, undefined] }":  "config: plugins[1] is not a plugin",
		"module.exports = { plugins: require('path') }":  "config: plugins is not a list",
		"module.exports = { plugins: 'tailwind-forms' }": "config: plugins is not a list",
	} {
		file := filepath.Join(t.TempDir(), "tailwind.config.js")
		if strings.HasPrefix(config, "{") {
			file += "on"
		}
		if err := os.WriteFile(file, []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := Build(Options{ConfigPath: file})
		if err == nil || !strings.HasPrefix(err.Error(), filepath.ToSlash(file)+": "+want) && !strings.HasPrefix(err.Error(), file+": "+want) {
			t.Errorf("%s\ngot  %v\nwant %s", config, err, want)
		}
	}
}

// TestUnusedPackage: a config can do without a package that nothing in it uses, although Tailwind
// stops when it is not installed. One that is only there to run is another thing.
func TestUnusedPackage(t *testing.T) {
	const config = "export default { content: ['*.html'], theme: { extend: { spacing: { ab: '1px' } } } }"
	for _, c := range []struct{ line, err string }{
		{"import pad from 'left-pad'", ""},
		{"import { type Options, pad as p } from 'left-pad'", ""},
		{"import * as pad from 'left-pad'; import './more.mjs'", ""},
		{"import 'left-pad'", ":1:1: cannot find \"left-pad\""},
		{"export { pad } from 'left-pad'", ":1:1: cannot find \"left-pad\""},
	} {
		p := newProject(t, map[string]string{
			"config.mjs": c.line + "\n" + config, "more.mjs": "import pad from 'left-pad'\nimport 'node:path'", "index.html": "p-ab",
			"app.css": "@config './config.mjs'; @tailwind utilities; @theme {}",
		})
		for _, o := range []Options{{Version: 3, ConfigPath: p.path("config.mjs")}, {Version: 4, Input: p.path("app.css")}} {
			o.Dir = p.dir
			res, err := Build(o)
			switch {
			case c.err != "" && (err == nil || !strings.Contains(err.Error(), "config.mjs"+c.err)):
				t.Errorf("Tailwind %d: %v for %s, want %s", o.Version, err, c.line, c.err)
			case c.err == "" && (err != nil || !strings.Contains(res.CSS, "padding: 1px")):
				t.Errorf("Tailwind %d: %v for %s, not the class", o.Version, err, c.line)
			}
		}
	}
}

// TestPluginError: an error from a plugin in the config names its place, and
// says whether a JavaScript engine would help.
func TestPluginError(t *testing.T) {
	config := func(plugin string) Options {
		file := filepath.Join(t.TempDir(), "tailwind.config.js")
		if err := os.WriteFile(file, []byte("module.exports = {\n  content: [{ raw: 'a-1' }],\n  plugins: ["+plugin+"],\n}"), 0o644); err != nil {
			t.Fatal(err)
		}
		return Options{ConfigPath: file}
	}
	for plugin, want := range map[string]string{
		"({ addVariant }) => addVariant('a', ':b')":                                                   "tailwind.config.js:3:33: Your custom variant `a` has an invalid format string.",
		"({ addUtilities }) => addUtilities({ '.a': { color: [() => 'red'] } })":                      "tailwind.config.js:3:35: a plugin has a function where Tailwind needs a plain value",
		"({ addUtilities }) => addUtilities({ '.a': { color: (async () => 'red')() } })":              "tailwind.config.js:3:35: the config or a plugin has a promise where Tailwind needs a plain value",
		"({ addUtilities }) => addUtilities(eval('({})'))":                                            "tailwind.config.js:3:48: eval() can't be read without a JavaScript engine",
		"({ matchUtilities }) => matchUtilities({ a: (v) => v.normalize() }, { values: { 1: 'x' } })": "tailwind.config.js:3:65: String.prototype.normalize() can't be read without a JavaScript engine",
	} {
		_, err := Build(config(plugin))
		if err == nil || !strings.HasPrefix(filepath.Base(err.Error()), want) {
			t.Errorf("%s\ngot  %v\nwant %s", plugin, err, want)
		}
		var needsEngine *tailwind.UnsupportedError
		if errors.As(err, &needsEngine) != strings.Contains(want, "engine") {
			t.Errorf("%s: the error is a %T", plugin, err)
		}
	}
}

// TestConfigJSON builds a project from the same config as JSON.
func TestConfigJSON(t *testing.T) {
	const config = `{
		"content": ["./index.html"],
		"theme": {
			"typography": {
				"DEFAULT": { "css": { "color": "red", "a": { "color": "blue", "&:hover": { "color": "green" } }, "ul > li::marker": { "color": "red" } } },
				"wide": { "css": { "maxWidth": "90ch" } }
			}
		},
		"corePlugins": { "preflight": false },
		"plugins": [["@tailwindcss/typography", { "className": "wysiwyg", "target": "legacy" }], ["@tailwindcss/forms", { "strategy": "base" }]]
	}`
	dir := "../testdata/config/typography-legacy"
	want, err := os.ReadFile(dir + "/expected.css")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "tailwind.json")
	if err := os.WriteFile(file, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Build(Options{ConfigPath: file, Dir: dir, Input: dir + "/input.css"})
	if err != nil {
		t.Fatal(err)
	}
	if res.CSS != string(want) {
		t.Errorf("differs from the CSS of the JavaScript config\n%s", cssdiff.Compare(string(want), res.CSS).Report(5))
	}
}

// TestConfigRelative builds from another directory with a config whose globs
// are relative to its own, which has the characters of globs in its name.
func TestConfigRelative(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "app (new) [1] {a,b}")
	for name, s := range map[string]string{
		"tailwind.config.js": `module.exports = { content: { relative: true, files: ['./src/**/*.html', '!./src/old/*'] } }`,
		"src/index.html":     `<p class="p-1">`,
		"src/old/index.html": `<p class="p-2">`,
	} {
		name = filepath.Join(app, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Build(Options{Dir: root, ConfigPath: filepath.Join(app, "tailwind.config.js"), Pipeline: PostCSS})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.CSS, ".p-1 {") || strings.Contains(res.CSS, ".p-2 {") {
		t.Errorf("want the class of src/index.html alone, got\n%s", res.CSS)
	}
}

// TestContentFuncs finds class names with the content.transform and
// content.extract functions of a config written in Go.
func TestContentFuncs(t *testing.T) {
	dir := t.TempDir()
	for name, s := range map[string]string{
		"a.md":   "`p-1` p-2",         // extract takes what is in backticks
		"b.html": "p-3 {{ p-4 }} p-5", // transform removes {{ }}
		"c.txt":  "p-6",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	code := regexp.MustCompile("`([^`]*)`")
	config := tailwind.NewObj("content", tailwind.NewObj(
		"files", []any{"./*"},
		"extract", tailwind.NewObj("md", func(line string) (classes []string) {
			for _, m := range code.FindAllStringSubmatch(line, -1) {
				classes = append(classes, m[1])
			}
			return classes
		}),
		"transform", tailwind.NewObj("html", func(content string) string {
			return regexp.MustCompile(`{{.*?}}`).ReplaceAllString(content, "")
		}),
	))
	res, err := Build(Options{Dir: dir, Config: config, Pipeline: PostCSS})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range regexp.MustCompile(`(?m)^\.(p-\d) \{`).FindAllStringSubmatch(res.CSS, -1) {
		got = append(got, m[1])
	}
	if want := []string{"p-1", "p-3", "p-5", "p-6"}; !slices.Equal(got, want) {
		t.Errorf("classes %q, want %q", got, want)
	}
}

// TestContentFuncsFile does so with functions in a config file.
func TestContentFuncsFile(t *testing.T) {
	pages := map[string]string{
		"a.html": "<p class='p-1 p-2'>\n\n",
		"b.json": `{"list": ["p-3", "p-4"]}` + "\n",
		"c.txt":  "p-5",
	}
	names := regexp.MustCompile(`(?m)^\.(p-\d) \{`)
	for _, tt := range [][2]string{
		{"content: { files, extract: (line) => line.match(/p-[135]/g) || [] }", "p-1 p-3 p-5"},
		// An empty line is in the other files too.
		{"content: { files, extract: { json: (line) => JSON.parse(line).list } }", "p-1 p-2 p-3 p-4 p-5"},
		{"content: { files, extract: { json: (line) => line ? JSON.parse(line).list : null } }", "p-1 p-2 p-3 p-4 p-5"},
		{"content: { files, transform: { html: (text) => text.replace('p-1', ''), DEFAULT: () => 'p-6' } }", "p-2 p-6"},
		{"content: { files, extract: undefined, transform: { html: null } }", "p-1 p-2 p-3 p-4 p-5"},
		{"content: { files, extract: function* (line) { for (const [name] of line.matchAll(/p-[135]/g)) yield name } }", "p-1 p-3 p-5"},
		{"content: { files, extract: { html: (line) => new Set(line.match(/p-2/)).values() } }", "p-2 p-3 p-4 p-5"},
		// As with Tailwind 2.
		{"purge: { content: files, options: { defaultExtractor: () => ['p-7'] } }", "p-7"},
		{"purge: { content: files, options: { extractors: [{ extensions: ['html', 'txt'], extractor: () => ['p-8'] }] } }", "p-3 p-4 p-8"},

		{"content: { files, extract: { txt: () => null } }", "config: a function of content.extract does not return a list of class names"},
		{"content: { files, extract: { txt: () => [5] } }", "config: a function of content.extract returns a value of the type number, not a text"},
		{"content: { files, extract: { txt: function* () { yield 'p-1'; null.x } } }", "tailwind.config.js:2:86: cannot read \"x\" of this value (null)"},
		{"content: { files, transform: () => {} }", "config: a function of content.transform returns a value of the type undefined, not a text"},
		{"content: { files, transform: () => { throw new Error('no') } }", "tailwind.config.js:2:57: no"},
		{"content: { files, transform: { txt: () => fetch('/') } }", "tailwind.config.js:2:62: JavaScript's fetch can't be read without a JavaScript engine"},
	} {
		dir, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		write := func(name, text string) {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for name, text := range pages {
			write(name, text)
		}
		write("tailwind.config.js", "const files = ['./*.{html,json,txt}']\nmodule.exports = { "+tt[0]+" }\n")
		var got string
		if res, err := Build(Options{Dir: dir, Pipeline: PostCSS}); err != nil {
			got = strings.TrimPrefix(err.Error(), dir+string(filepath.Separator))
		} else {
			var found []string
			for _, m := range names.FindAllStringSubmatch(res.CSS, -1) {
				found = append(found, m[1])
			}
			got = strings.Join(found, " ")
		}
		if got != tt[1] {
			t.Errorf("%s:\ngot  %s\nwant %s", tt[0], got, tt[1])
		}
	}
}

// TestPluginsRunOnce: a class that a plugin names by how often it ran is always the first one,
// whatever a command asks, because all parts of an answer share what the plugins added.
func TestPluginsRunOnce(t *testing.T) {
	const (
		config = `let runs = 0
module.exports = { content: ["*.html"], plugins: [({ addUtilities }) => { runs++; addUtilities({ [".ran-" + runs]: { top: "7px" } }) }] }`
		css  = "@tailwind utilities; @layer utilities { .own { @apply ran-1 } }"
		page = `<p class="ran-2 p-1 ran-1 own">`
	)
	p := newProject(t, map[string]string{"tailwind.config.js": config, "app.css": css, "a.html": page})
	o := Options{Dir: p.dir, Input: p.path("app.css")}
	want(t, problems(t, o, CheckOptions{}), "a.html:1:11: unknown class \"ran-2\"; did you mean \"ran-1\"?\n")

	s, err := NewSorter(o)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Text("a.html", page); err != nil || got != `<p class="ran-2 own p-1 ran-1">` {
		t.Errorf("sorted: %s, %v", got, err)
	}

	server := newMCPServer(Options{Dir: p.dir}, CheckOptions{})
	type question struct{ tool, arguments, want string }
	ask := func(questions ...question) {
		t.Helper()
		for _, asked := range questions {
			answer, err := askServer(t, server, asked.tool, asked.arguments)
			if err != nil || !strings.HasPrefix(answer, asked.want) {
				t.Errorf("%s: %v\n%s", asked.tool, err, answer)
			}
		}
	}
	ask(
		question{"explain_classes", `{"classes": ["ran-1", "ran-2", "own"]}`, "ran-1 { top: 7px; }\nran-2: there is no such class; did you mean \"ran-1\"?\nown { top: 7px; }"},
		question{"check_files", `{}`, `a.html:1:11: unknown class "ran-2"; did you mean "ran-1"?`},
		question{"find_classes", `{"query": "ran"}`, "ran-1 { top: 7px; }\n"},
	)
	for i, name := range []string{"walked", "swam"} {
		p.write("tailwind.config.js", strings.ReplaceAll(config, "ran-", name+"-"))
		p.write("app.css", strings.ReplaceAll(css, "ran-", name+"-"))
		p.write("a.html", strings.ReplaceAll(page, "ran-", name+"-"))
		questions := []question{
			{"explain_classes", `{"classes": ["` + name + `-1"]}`, name + "-1 { top: 7px; }\n"},
			{"check_files", `{}`, `a.html:1:11: unknown class "` + name + `-2"; did you mean "` + name + `-1"?`},
		}
		if i == 1 {
			slices.Reverse(questions)
		}
		ask(questions...)
	}
	runs := 0
	o = Options{Dir: p.dir, Input: p.path("app.css"), Config: tailwind.NewObj(
		"content", []any{"*.html"},
		"plugins", []any{tailwind.Plugin(func(*tailwind.PluginAPI) { runs++ })},
	)}
	p.write("app.css", "@tailwind utilities; @layer utilities { .own { @apply p-1 flex } }")
	p.write("a.html", `<p class="p-1 own flex"><script>let a = twMerge("p-1 flex p-2")</script>`)
	b, server := NewBuilder(o), newMCPServer(o, CheckOptions{})
	for name, step := range map[string]func() error{
		"Check": func() error { _, err := Check(o, CheckOptions{}); return err },
		"Sort":  func() error { _, err := Sort(o, SortOptions{}); return err },
		"Build": func() error {
			for _, css := range []string{"@tailwind utilities;", ".x { @apply m-1 }", "@tailwind utilities; @layer utilities { .y { top: 0 } }"} {
				p.write("app.css", css)
				if _, err := b.Build(); err != nil {
					return err
				}
			}
			return nil
		},
		"the server": func() error {
			server.instructions(false)
			ask(
				question{"check_files", `{}`, "No mistakes in 1 file"},
				question{"check_files", `{"files": ["a.html"]}`, "No mistakes in 1 file"},
				question{"explain_classes", `{"classes": ["p-1"]}`, "p-1 {"},
				question{"find_classes", `{"query": "padding: 4px"}`, "p-1\n"},
				question{"show_theme", `{}`, "The project has Tailwind CSS 3"},
			)
			return nil
		},
	} {
		runs = 0
		if err := step(); err != nil || runs != 1 {
			t.Errorf("%s: the plugin ran %d times, %v", name, runs, err)
		}
	}
}

// TestShareConfig: of two Builders that share a config, each hears of a change to it.
func TestShareConfig(t *testing.T) {
	const config = "module.exports = { content: ['*.html'], prefix: 'a-' }"
	p := newProject(t, map[string]string{"tailwind.config.js": config})
	prefix := func(b *Builder) string {
		t.Helper()
		if err := cmp.Or(b.loadVersion(), b.loadInput()); err != nil {
			t.Fatal(err)
		}
		if _, err := b.loadConfig(); err != nil {
			t.Fatal(err)
		}
		return b.cfg.Prefix
	}
	first := NewBuilder(Options{Dir: p.dir})
	prefix(first)
	second, third := NewBuilder(first.o), NewBuilder(first.o)
	if err := cmp.Or(second.loadVersion(), third.loadVersion()); err != nil {
		t.Fatal(err)
	}
	if second.shareConfig(first); second.cfg != first.cfg {
		t.Error("it is not shared")
	}
	p.write("tailwind.config.js", strings.Replace(config, "a-", "b-", 1))
	if third.shareConfig(first); third.cfg != nil {
		t.Error("an old config is shared")
	}
	for _, b := range []*Builder{second, first, third} {
		if got := prefix(b); got != "b-" {
			t.Errorf("the prefix is %s", got)
		}
	}
}
