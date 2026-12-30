package go4windjs_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/go4windjs"
	"github.com/gav4you/go4wind/internal/recorded"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// TestPackages builds stylesheets for Tailwind 4 with npm packages of plugins.
func TestPackages(t *testing.T) {
	cases, err := recorded.Packages("../testdata", "testdata", go4windjs.LoadModule)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) { c.Test(t) })
	}
}

// TestProjects4 builds the projects of package go4wind for Tailwind 4 that have a plugin or a
// config in JavaScript.
func TestProjects4(t *testing.T) {
	paths, _ := filepath.Glob("../testdata/tailwind4/projects/*.txtar")
	built := 0
	for _, path := range paths {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(text), ".js --\n") {
			continue
		}
		t.Run(strings.TrimSuffix(filepath.Base(path), ".txtar"), func(t *testing.T) {
			p, err := recorded.ReadProject(path, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if p.CSS == "" {
				t.Skip("Tailwind stops with an error, which package go4wind has a test for")
			}
			built++
			res, err := go4wind.Build(go4wind.Options{Dir: p.Dir, Input: p.Input, Minify: p.Minify, Optimize: p.Optimize, LoadModule: go4windjs.LoadModule})
			if err != nil {
				t.Fatal(err)
			}
			if res.CSS != p.CSS {
				t.Errorf("got:\n%s\nwant:\n%s", res.CSS, p.CSS)
			}
		})
	}
	if built == 0 {
		t.Error("no projects")
	}
}

// TestLoading builds projects for Tailwind 4 whose plugin or config imports
// other files. Tailwind loads them with Node, or with jiti if that fails.
func TestLoading(t *testing.T) {
	cases, err := recorded.Loading("../testdata", go4windjs.LoadModule)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			css, err := c.Build()
			if css != c.Want || (err != nil) != (c.Error != "") {
				t.Errorf("got %v:\n%s\nwant %s:\n%s", err, css, c.Error, c.Want)
			}
		})
	}
}

// TestInstalled: a plugin that go4wind has in Go is the one that is installed, if
// there is one.
func TestInstalled(t *testing.T) {
	const own = "export default ({ addUtilities }) => addUtilities({ '.btn': { order: 9 } })"
	for name, file := range map[string]string{"daisyui": "node_modules/daisyui/index.mjs", "./daisyui.mjs": "daisyui.mjs"} {
		folder := write(t, map[string]string{"app.css": `@plugin "` + name + `"; @tailwind utilities;`, "index.html": "btn"})
		for _, want := range []string{"--btn-color", "order: 9;"} {
			res, err := go4wind.Build(go4wind.Options{Version: 4, Dir: folder, Input: filepath.Join(folder, "app.css"), LoadModule: go4windjs.LoadModule})
			if err != nil || !strings.Contains(res.CSS, want) {
				t.Errorf("%s: %v, no %s in\n%s", name, err, want, res.CSS)
			}
			writeTo(t, folder, map[string]string{file: own, "node_modules/daisyui/package.json": `{ "main": "index.mjs" }`})
		}
	}
}

// TestPackageOfGo4wind: go4wind has lodash itself, but not as something that this engine
// can run. A config that needs no engine is read by go4wind when it is not installed, and one
// that imports a package which nothing uses.
func TestPackageOfGo4wind(t *testing.T) {
	const (
		missing = "config.js:1:18: Cannot find module 'lodash': it is not installed, and not one that go4windjs has itself"
		runs    = "config.js:1:8: Cannot find module 'left-pad': it is not installed, and not one that go4windjs has itself"
	)
	for _, c := range []struct{ config, want, err string }{
		{"const _ = require('lodash')\nmodule.exports = { theme: { spacing: _.mapKeys({ a: '1px' }, (v, k) => k + 'b') } }", "padding: 1px", ""},
		{"const _ = require('lodash')\nmodule.exports = { theme: { spacing: new Function('v', 'return v')(_.pick({ ab: '1px' }, 'ab')) } }", "", missing},
		{"import pad from 'left-pad'\nexport default { theme: { spacing: { ab: '1px' } } }", "padding: 1px", ""},
		{"import 'left-pad'\nexport default { theme: { spacing: { ab: '1px' } } }", "", runs},
	} {
		folder := write(t, map[string]string{"app.css": "@config './config.js'; @tailwind utilities;", "index.html": "p-ab", "config.js": c.config})
		for _, o := range []go4wind.Options{
			{Version: 3, ConfigPath: filepath.Join(folder, "config.js"), Content: []string{"*.html"}, ReadConfig: go4windjs.ReadConfig},
			{Version: 4, Input: filepath.Join(folder, "app.css"), LoadModule: go4windjs.LoadModule},
		} {
			o.Dir = folder
			res, err := go4wind.Build(o)
			if c.err != "" && err != nil && strings.HasSuffix(filepath.ToSlash(err.Error()), c.err) {
				continue
			}
			if err != nil || c.err != "" || !strings.Contains(res.CSS, c.want) {
				t.Errorf("Tailwind %d: %v, not %s%s with\n%s", o.Version, err, c.want, c.err, c.config)
			}
		}
	}
}

// TestLoadErrors builds stylesheets for Tailwind 4 whose plugins or configs fail,
// and expects an error that says where.
func TestLoadErrors(t *testing.T) {
	for _, c := range []struct {
		files map[string]string // the stylesheet names plugin.* or config.*
		want  string
	}{
		{map[string]string{"plugin.js": "export default ({ addUtilities }) => {\n  addUtilities({ a: missing })\n}"}, "plugin.js:2:21: ReferenceError: missing is not defined"},
		{map[string]string{"plugin.ts": "type A = string\nexport default ({ matchUtilities }) => matchUtilities({\n  a: (value: A) => { throw new Error('no ' + value) },\n}, { values: { b: 'c' } })"}, "plugin.ts:3:28: no c"},
		{map[string]string{"plugin.js": "import plugin from 'tailwindcss/plugin'\nexport default plugin.withOptions(\n  () => () => {},\n  () => { throw new TypeError('no') },\n)"}, "plugin.js:4:17: TypeError: no"},
		{map[string]string{"plugin.js": "export default ({ addVariant }) => addVariant('a b', '&:hover')"}, "plugin.js:1:36: `addVariant('a b')` defines an invalid variant name. Variants should only contain alphanumeric, dashes, or underscore characters and start with a lowercase letter or number."},
		{map[string]string{"plugin.js": "export default 5"}, "plugin.js: the file exports no plugin (module.exports = plugin(...) or export default plugin(...))"},
		{map[string]string{"config.js": "module.exports = {\n  a: 1\n  b: 2\n}"}, "config.js:3:3: Expected \"}\" but found \"b\""},
		{map[string]string{"config.mjs": "import a from './a.js'\nexport default a.b.c"}, "config.mjs:1:15: Cannot find module './a.js'"},
		{map[string]string{"config.mjs": "import a from './a.js'\nexport default a.b.c", "a.js": "module.exports = {}"}, "config.mjs:2:20: TypeError: Cannot read property 'c' of undefined"},
		{map[string]string{"config.js": "export default 5"}, "config.js: the file exports no config (module.exports = {...} or export default {...})"},
		{map[string]string{"config.js": "export default { theme: { spacing: ({ theme }) => theme('a').b } }"}, "config.js:1:62: TypeError: Cannot read property 'b' of undefined"},
		{map[string]string{"config.json": "{\n  \"theme\": 1,\n}"}, "config.json:3:1: invalid character '}' looking for beginning of object key string"},
	} {
		rule := ""
		for file := range c.files {
			if kind, _, _ := strings.Cut(file, "."); kind == "plugin" || kind == "config" {
				rule = fmt.Sprintf("@%s './%s'; @tailwind utilities; @theme {}", kind, file)
			}
		}
		folder := write(t, map[string]string{"app.css": rule, "index.html": "a-b p-1"}, c.files)
		_, err := go4wind.Build(go4wind.Options{Dir: folder, Input: filepath.Join(folder, "app.css"), LoadModule: go4windjs.LoadModule})
		got := ""
		if err != nil {
			got = filepath.ToSlash(strings.ReplaceAll(err.Error(), folder+string(filepath.Separator), ""))
		}
		if got != c.want {
			t.Errorf("%v\ngot  %s\nwant %s", c.files, got, c.want)
		}
	}
}

// TestBuilder4 edits the files behind a plugin and a config for Tailwind 4. Each
// time, it expects a Builder to give what a new build gives.
func TestBuilder4(t *testing.T) {
	const plugin = "node_modules/shades/index.js"
	folder := write(t, map[string]string{
		"app.css":    "@plugin 'shades'; @config './config.ts'; @tailwind utilities;",
		"index.html": "shade shade-dark p-one",
		"config.ts":  "import { sizes } from './sizes'\nexport default { theme: { spacing: Object.fromEntries(Object.entries(sizes)) } }",
		"sizes.ts":   "export const sizes: Record<string, string> = { one: '1px' }",
		plugin:       "module.exports = ({ matchUtilities }) => matchUtilities({ shade: (fill) => ({ fill }) }, { values: { DEFAULT: 'red' } })",
	})
	o := go4wind.Options{Dir: folder, Input: filepath.Join(folder, "app.css"), LoadModule: go4windjs.LoadModule}
	b := go4wind.NewBuilder(o)
	for _, edit := range []struct{ file, text, want string }{
		{want: "padding: 1px"},
		{"index.html", "shade shade-dark p-one p-two", "fill: red"}, // the plugin runs again
		{"sizes.ts", "export const sizes = { one: '1px', two: '2px' }", "padding: 2px"},
		{"sizes.ts", "export const sizes = {", "sizes.ts:1:23: "},
		{"sizes.ts", "export const sizes = { two: '3px' }", "padding: 3px"},
		{plugin, "module.exports = () => { throw new Error('no shades') }", "node_modules/shades/index.js:1:32: no shades"},
		{plugin, "module.exports = ({ addUtilities }) => addUtilities({ '.shade-dark': { stroke: 'red' } })", "stroke: red"},
		{"app.css", "@plugin 'shades'; @config './other.js'; @tailwind utilities;", "app.css:1:19: Can't resolve './other.js' in "},
		{"other.js", "export default { theme: { spacing: { one: '4px' } } }", "padding: 4px"},
	} {
		if edit.file != "" {
			if err := os.WriteFile(filepath.Join(folder, edit.file), []byte(edit.text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, gotErr := b.Build()
		want, wantErr := go4wind.Build(o)
		message := ""
		if gotErr != nil {
			message = filepath.ToSlash(strings.ReplaceAll(gotErr.Error(), folder+string(filepath.Separator), ""))
		}
		switch {
		case fmt.Sprint(gotErr) != fmt.Sprint(wantErr) || gotErr == nil && got.CSS != want.CSS:
			t.Errorf("%s: got %v\n%s\nwant %v\n%s", edit.want, gotErr, got.CSS, wantErr, want.CSS)
		case gotErr != nil && !strings.HasPrefix(message, edit.want), gotErr == nil && !strings.Contains(got.CSS, edit.want):
			t.Errorf("got %s\n%s\nwant %s", message, got.CSS, edit.want)
		}
	}
}

// TestBuilderLists has a plugin that lists a folder, and runs again when a file is new
// there.
func TestBuilderLists(t *testing.T) {
	const plugin = "const fs = require('fs')\nmodule.exports = ({ addUtilities }) => { for (const name of fs.readdirSync(__dirname + '/icons')) addUtilities({ [`.icon-${name}`]: { content: name } }) }"
	for name, o := range map[string]go4wind.Options{"Tailwind 3": {Version: 3, ReadConfig: go4windjs.ReadConfig}, "Tailwind 4": {Version: 4, LoadModule: go4windjs.LoadModule}} {
		t.Run(name, func(t *testing.T) {
			o.Dir = write(t, map[string]string{
				"app.css":            "@plugin './icons.js'; @tailwind utilities;",
				"index.html":         "icon-a icon-b",
				"icons.js":           plugin,
				"icons/a":            "",
				"tailwind.config.js": "module.exports = { content: ['*.html'], plugins: [require('./icons.js')] }",
			})
			if o.Version == 3 {
				writeTo(t, o.Dir, map[string]string{"app.css": "@tailwind utilities;"})
			}
			o.Input = filepath.Join(o.Dir, "app.css")
			b := go4wind.NewBuilder(o)
			for _, isThere := range []bool{false, true, false} {
				if isThere {
					writeTo(t, o.Dir, map[string]string{"icons/b": ""})
				} else if err := os.RemoveAll(filepath.Join(o.Dir, "icons", "b")); err != nil {
					t.Fatal(err)
				}
				res, err := b.Build()
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(res.CSS, ".icon-a {") || strings.Contains(res.CSS, ".icon-b {") != isThere {
					t.Errorf("with icons/b: %v, but the stylesheet is\n%s", isThere, res.CSS)
				}
			}
		})
	}
}

// TestBuilderKeeps: a plugin stays loaded while nothing has changed that it looked at,
// also when the stylesheet changes. Its function only runs again with the stylesheet.
func TestBuilderKeeps(t *testing.T) {
	const plugin = `const fs = require('fs')
let runs = 0
module.exports = ({ addUtilities }) => {
  const there = fs.existsSync(__dirname + '/late.txt') + fs.statSync(__dirname + '/text.txt').size
  addUtilities({ '.look': { order: ++runs, content: fs.readFileSync(__dirname + '/text.txt', 'utf8') + there + fs.readdirSync(__dirname + '/icons') } })
}
`
	folder := write(t, map[string]string{
		"app.css": "@plugin './plugin.js'; @tailwind utilities;", "index.html": "look", "plugin.js": plugin, "text.txt": "a", "icons/a.svg": "",
	})
	loaded := 0
	b := go4wind.NewBuilder(go4wind.Options{Dir: folder, Input: filepath.Join(folder, "app.css"), LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
		loaded++
		return go4windjs.LoadModule(r)
	}})
	for _, edit := range []struct {
		file, text   string
		loaded, runs int
		content      string
	}{
		{"index.html", "look", 1, 1, "a1a.svg"},
		{"index.html", "look p-[1px]", 1, 1, "a1a.svg"},
		{"index.html", "look p-[2px]", 1, 1, "a1a.svg"},
		{"app.css", "@plugin './plugin.js'; @tailwind utilities; .a { top: 0 }", 1, 2, "a1a.svg"},
		{"icons/a.svg", "it only has the name of this one", 1, 2, "a1a.svg"},
		{"text.txt", "b", 2, 1, "b1a.svg"},
		{"icons/b.svg", "", 3, 1, "b1a.svg,b.svg"},
		{"late.txt", "", 4, 1, "b2a.svg,b.svg"},
		{"late.txt", "it only knows that it is there", 5, 1, "b2a.svg,b.svg"},
		{"plugin.js", plugin + "// changed", 6, 1, "b2a.svg,b.svg"},
	} {
		writeTo(t, folder, map[string]string{edit.file: edit.text})
		res, err := b.Build()
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf(".look {\n  order: %d;\n  content: %s;\n}", edit.runs, edit.content)
		if !strings.Contains(res.CSS, want) || loaded != edit.loaded {
			t.Errorf("%s: loaded %d times, not %d, or no %q in\n%s", edit.file, loaded, edit.loaded, want, res.CSS)
		}
	}
}

// TestRepeatable: a plugin that asks for the time, or for something else that can change
// without a file, is loaded again for each stylesheet.
func TestRepeatable(t *testing.T) {
	folder := write(t, map[string]string{"text.txt": "a"})
	if err := os.Symlink("text.txt", filepath.Join(folder, "link.txt")); err != nil {
		t.Log(err) // Windows may not allow it
	}
	const steady, changes = true, false
	for code, want := range map[string]bool{
		"1": steady, "new Date(0)": steady, "new Date(2026, 1, 2)": steady, "Date.UTC(2026, 1)": steady, "Date.parse('2026-01-02')": steady,
		"Date.now()": changes, "new Date()": changes, "Date()": changes, "Math.random()": changes, "performance.now()": changes,
		"process.hrtime()": changes, "process.env.HOME": steady,
		"fs.existsSync('no.txt')": steady, "fs.readFileSync('text.txt')": steady, "fs.statSync('text.txt').size": steady,
		"fs.statSync('text.txt').isFile()": steady, "fs.statSync('text.txt').mtimeMs": changes, "fs.statSync('text.txt').mtime": changes,
		"fs.readdirSync('.')": steady, "fs.readdirSync('.', { withFileTypes: true })": steady, "fs.lstatSync('text.txt')": steady,
		"fs.lstatSync('link.txt').isFile()": changes, "fs.realpathSync('link.txt')": changes,
	} {
		if strings.Contains(code, "link.txt") {
			if _, err := os.Lstat(filepath.Join(folder, "link.txt")); err != nil {
				continue
			}
		}
		text := "const fs = require('fs')\nmodule.exports = () => { " + strings.NewReplacer("('text", "(__dirname + '/text", "('link", "(__dirname + '/link", "('no", "(__dirname + '/no", "('.'", "(__dirname").Replace(code) + " }"
		writeTo(t, folder, map[string]string{"plugin.js": text})
		m, err := go4windjs.LoadModule(tailwind4.ModuleRequest{Kind: tailwind4.PluginModule, ID: "./plugin.js", Base: folder})
		if err != nil {
			t.Fatal(err)
		}
		if !m.Repeatable() {
			t.Errorf("%s: it is not repeatable before it runs", code)
		}
		if _, err := tailwind4.Compile("@plugin './plugin.js';", tailwind4.Options{LoadModule: func(tailwind4.ModuleRequest) (tailwind4.Module, error) { return m, nil }}); err != nil {
			t.Errorf("%s: %v", code, err)
		}
		if got := m.Repeatable(); got != want {
			t.Errorf("%s: repeatable: %v, want %v", code, got, want)
		}
	}
}

// TestReadLater: what a function in a config or a plugin asks for when it runs is as the files
// are then, although the engine has looked at them before.
func TestReadLater(t *testing.T) {
	folder := write(t, map[string]string{
		"a.js": "require.resolve('./x.js')\nmodule.exports = { theme: { spacing: () => require('./x.js') } }",
		"b.js": "require.resolve('./x.js')\nmodule.exports = ({ addUtilities }) => addUtilities({ '.x': require('./x.js') })",
	})
	put := func(version string) {
		writeTo(t, folder, map[string]string{"x.js": "module.exports = { width: '" + version + "' }"})
	}

	put("old")
	user, err := go4windjs.ReadConfig(filepath.Join(folder, "a.js"), nil)
	if err != nil {
		t.Fatal(err)
	}
	put("new")
	config, err := tailwind.ResolveConfig(user)
	if err != nil {
		t.Fatal(err)
	}
	spacing, _ := config.Theme.Get("spacing")
	if width, _ := spacing.(*tailwind.Obj).Get("width"); width != "new" {
		t.Errorf("a config for Tailwind 3 has %v", width)
	}

	put("old")
	m, err := go4windjs.LoadModule(tailwind4.ModuleRequest{Kind: tailwind4.PluginModule, ID: "./b.js", Base: folder})
	if err != nil {
		t.Fatal(err)
	}
	put("new")
	c, err := tailwind4.Compile("@plugin './b.js'; @tailwind utilities;", tailwind4.Options{LoadModule: func(tailwind4.ModuleRequest) (tailwind4.Module, error) { return m, nil }})
	if err != nil {
		t.Fatal(err)
	}
	if css, err := c.Build([]string{"x"}); err != nil || !strings.Contains(css, "width: new;") {
		t.Errorf("a plugin for Tailwind 4 has %v in\n%s", err, css)
	}
}

// write makes a folder with these files.
func write(t *testing.T, files ...map[string]string) string {
	t.Helper()
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeTo(t, folder, files...)
	return folder
}

func writeTo(t *testing.T, folder string, files ...map[string]string) {
	t.Helper()
	for _, files := range files {
		for name, text := range files {
			name = filepath.Join(folder, name)
			if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}
