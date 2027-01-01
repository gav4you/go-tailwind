package go4windjs

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/cssdiff"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/tailwind"
)

// TestConfigFiles builds the projects in testdata/config, and the core's, which
// need no engine, and expects what the Tailwind CLI writes for them and what
// Tailwind makes of their themes (reference/make-config-fixtures.cjs).
func TestConfigFiles(t *testing.T) {
	defaults := get(readJSON(t, "../testdata/default-resolved-config.json"), "theme").(*tailwind.Obj)
	for _, root := range []string{"testdata/config", "../testdata/config"} {
		files, _ := filepath.Glob(root + "/*/expected.css")
		if len(files) == 0 {
			t.Fatalf("no fixtures in %s", root)
		}
		for _, f := range files {
			dir := filepath.Dir(f)
			t.Run(filepath.Base(dir), func(t *testing.T) {
				o := project(t, dir)
				checkCSS(t, o, "expected.css")
				checkTheme(t, o.ConfigPath, readJSON(t, "expected.json"), defaults)
			})
		}
	}
}

// TestConfigAgain builds several times with one config whose plugins change its theme. Each build
// starts with the objects as the config made them.
func TestConfigAgain(t *testing.T) {
	const dir = "../testdata/config/changed-theme/"
	user, err := ReadConfig(dir+"tailwind.config.js", nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := tailwind.ResolveConfig(user)
	if err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(dir + "index.html")
	if err != nil {
		t.Fatal(err)
	}
	var first string
	for i := range 3 {
		css, err := tailwind.Build(cfg, "@tailwind components;\n@tailwind utilities;", strings.Fields(string(page)))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = css
		}
		if css != first || !strings.Contains(css, ".underline") {
			t.Errorf("build %d:\n%s\nthe first one:\n%s", i+1, css, first)
		}
	}
}

// TestNodeBuild: a Node build whose config runs code is told to watch the files
// that the config is made of, and gets the CSS of what they are now.
func TestNodeBuild(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir()) // as imports are resolved
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tailwind.config.js", "module.exports = { content: require('./content')(), theme: { colors: require('./colors') } }")
	write("content.js", "module.exports = () => [{ raw: ['caret', 'brand'].join('-') }]")
	write("package.json", "{}") // says what kind of module a .js file is
	in, requests, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	answers, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		go4wind.Stdio(go4wind.Options{ReadConfig: ReadConfig}, in, out)
		in.Close()
		out.Close()
	}()
	defer answers.Close()
	defer requests.Close()
	lines := bufio.NewReader(answers)
	for i, brand := range []string{"tomato", "olive", "olive", "teal"} {
		write("colors.js", "module.exports = Object.fromEntries([['brand', '"+brand+"']])")
		request, _ := json.Marshal(map[string]any{"id": i, "css": "@tailwind utilities;", "from": filepath.Join(dir, "app.css"), "dir": dir})
		if _, err := requests.Write(append(request, '\n')); err != nil {
			t.Fatal(err)
		}
		var answer struct {
			ID    int
			CSS   string
			Files []string
			Error any
		}
		if line, err := lines.ReadBytes('\n'); err != nil {
			t.Fatal(err)
		} else if err := json.Unmarshal(line, &answer); err != nil {
			t.Fatal(err)
		}
		files := []string{filepath.Join(dir, "colors.js"), filepath.Join(dir, "content.js"), filepath.Join(dir, "package.json"), filepath.Join(dir, "tailwind.config.js")}
		if answer.ID != i || !strings.Contains(answer.CSS, "caret-color: "+brand) || !slices.Equal(answer.Files, files) {
			t.Errorf("%s: answered %+v, want %v", brand, answer, files)
		}
	}
}

// TestNodeBuildAtOnce: many stylesheets that a Node build asks for at the same time
// can use the same plugin.
func TestNodeBuildAtOnce(t *testing.T) {
	dir := t.TempDir()
	plugin := `const orders = new Map()
module.exports = ({ matchUtilities }) => matchUtilities(
  { num: (value) => ({ order: orders.set(value, eval(value)).get(value) }) },
  { values: { three: '1 + 2' } },
)`
	if err := os.WriteFile(filepath.Join(dir, "plugin.js"), []byte(plugin), 0o644); err != nil {
		t.Fatal(err)
	}
	in, requests := io.Pipe()
	answers, out := io.Pipe()
	defer answers.Close()
	defer requests.Close()
	go go4wind.Stdio(go4wind.Options{LoadModule: LoadModule}, in, out)

	const n = 40
	messages := make(chan map[string]any, 3*n)
	go func() {
		enc := json.NewEncoder(requests)
		for m := range messages {
			enc.Encode(m)
		}
	}()
	defer close(messages)
	for i := range n {
		file := filepath.Join(dir, fmt.Sprintf("%d.module.css", i))
		css := fmt.Sprintf("@reference 'tailwindcss';\n@plugin './plugin.js';\n.a%d { @apply num-three }", i)
		messages <- map[string]any{"id": i, "css": css, "from": file, "dir": dir, "vite": map[string]any{"file": file}}
	}
	for lines, left := json.NewDecoder(answers), n; left > 0; {
		var got struct {
			ID    int
			CSS   string
			Error any
			Find  *struct{ Name string }
		}
		if err := lines.Decode(&got); err != nil {
			t.Fatal(err)
		}
		if got.Find != nil {
			messages <- map[string]any{"id": got.ID, "found": ""}
			continue
		}
		left--
		if want := fmt.Sprintf(".a%d {\n  order: 3;\n}", got.ID); got.Error != nil || !strings.Contains(got.CSS, want) {
			t.Errorf("error %v, want %s in\n%s", got.Error, want, got.CSS)
		}
	}
}

// project changes to a folder with a config, because Tailwind ran in it, and returns the
// options for its build.
func project(t *testing.T, dir string) go4wind.Options {
	t.Helper()
	t.Chdir(dir)
	files, _ := filepath.Glob("tailwind.config.*")
	more, _ := filepath.Glob("config/tailwind.config.*")
	if files = append(files, more...); len(files) != 1 {
		t.Fatalf("%s has %d config files", dir, len(files))
	}
	o := go4wind.Options{ReadConfig: ReadConfig, ConfigPath: files[0], Input: "input.css"}
	if _, err := os.Stat(o.Input); err != nil {
		o.Input = "../input.css"
	}
	return o
}

func checkCSS(t *testing.T, o go4wind.Options, file string) {
	t.Helper()
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	res, err := go4wind.Build(o)
	if err != nil {
		t.Fatal(err)
	}
	if res.CSS != string(want) {
		r := cssdiff.Compare(string(want), res.CSS)
		t.Errorf("differs from Tailwind's CSS: %s\n%s", r.Summary(), r.Report(5))
	}
}

// checkTheme expects the sections of the theme in the order of want, those in
// want.theme with that value and the others as they are by default.
func checkTheme(t *testing.T, file string, want, defaults *tailwind.Obj) {
	t.Helper()
	user, err := ReadConfig(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := tailwind.ResolveConfigFile(file, user)
	if err != nil {
		t.Fatal(err)
	}
	var sections []string
	for k := range cfg.Theme.All() {
		sections = append(sections, k)
	}
	same(t, "sections", toJSON(t, sections), toJSON(t, get(want, "sections")))
	differs := get(want, "theme").(*tailwind.Obj)
	for k, v := range cfg.Theme.All() {
		w, ok := differs.Get(k)
		if !ok {
			w, _ = defaults.Get(k)
		}
		same(t, "theme."+k, toJSON(t, v), toJSON(t, w))
	}
}

// TestValues runs files that export values and expects Node's
// (reference/make-config-fixtures.cjs): the functions of Node's modules, the
// language, trees of CSS that are edited, and the core's own files.
func TestValues(t *testing.T) {
	t.Setenv("GO4WIND_TEST", "set")
	t.Setenv("NODE_ENV", "set")
	for _, file := range []string{"testdata/values/node.js", "testdata/values/buffer.js", "testdata/values/language.js", "testdata/values/edits.js", "testdata/values/imports.ts", "../testdata/config-values/values.ts", "../testdata/config-values/library.js", "../testdata/config-values/files.js", "../testdata/config-values/modules.ts", "../testdata/config-values/types.ts"} {
		name := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
		t.Run(name, func(t *testing.T) {
			abs, err := filepath.Abs(file)
			if err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(filepath.Join(filepath.Dir(abs), "expected-"+name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			src, err := os.ReadFile(abs)
			if err != nil {
				t.Fatal(err)
			}
			t.Chdir(filepath.Dir(abs))
			got := map[string]string{}
			e := newEngine(jsmodule.FromDisk)
			e.run(func() {
				stringify, _ := goja.AssertFunction(e.vm.Get("JSON").ToObject(e.vm).Get("stringify"))
				exports := e.main(abs, src).(*goja.Object)
				for _, k := range exports.Keys() {
					if v := exports.Get(k); !isFunction(v) {
						got[k] = e.call(stringify, v).String()
					}
				}
			})
			// One property a line, each as JSON.stringify writes it.
			lines := strings.Split(strings.TrimSpace(string(b)), "\n")
			for _, line := range lines[1 : len(lines)-1] {
				var key string
				quoted, want, _ := strings.Cut(strings.TrimSuffix(strings.TrimSpace(line), ","), ": ")
				if err := json.Unmarshal([]byte(quoted), &key); err != nil {
					t.Fatal(err)
				}
				same(t, key, withoutDrive(got[key]), want)
				delete(got, key)
			}
			for k, v := range got {
				t.Errorf("%s is %s, but not in the file", k, v)
			}
		})
	}
}

// withoutDrive takes the drive out of s that Windows adds to /a and file:///a.
func withoutDrive(s string) string {
	wd, _ := os.Getwd()
	if drive := filepath.VolumeName(wd); drive != "" {
		s = strings.NewReplacer("/"+drive+"/", "/", drive+"/", "/").Replace(s)
	}
	return s
}

// same expects got to be want, and shows where they begin to differ.
func same(t *testing.T, what, got, want string) {
	t.Helper()
	if got == want {
		return
	}
	i := 0
	for i < min(len(got), len(want)) && got[i] == want[i] {
		i++
	}
	from := max(0, i-60)
	t.Errorf("%s from byte %d\ngot  %.300s\nwant %.300s", what, from, got[min(from, len(got)):], want[min(from, len(want)):])
}

func readJSON(t *testing.T, file string) *tailwind.Obj {
	t.Helper()
	o, err := tailwind.ReadConfigFile(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func get(o *tailwind.Obj, key string) any {
	v, _ := o.Get(key)
	return v
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestErrors builds projects whose configs or plugins fail, and expects an
// error that says where.
func TestErrors(t *testing.T) {
	const config = "tailwind.config.js"
	brackets := strings.Repeat("[", 1_000_000) + strings.Repeat("]", 1_000_000)
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"JavaScript", map[string]string{config: "const a = 1\n\n  throw new Error('no ' + a)\n"}, "tailwind.config.js:3:9: no 1"},
		{"a type error", map[string]string{config: "const theme = {}\nmodule.exports = { theme: theme.colors.red }"}, "tailwind.config.js:2:40: TypeError: Cannot read property 'red' of undefined"},
		{"not an error", map[string]string{config: "throw 'text'"}, "tailwind.config.js:1:1: text"},
		{"an ES module", map[string]string{config: "import path from 'path'\nexport default {\n  a: path.join('a'),\n  b: missing(),\n}"}, "tailwind.config.js:4:6: ReferenceError: missing is not defined"},
		{"TypeScript", map[string]string{"tailwind.config.ts": "import type { Config } from 'tailwindcss'\ninterface A {\n  a: string\n}\nconst a = (null as unknown as A).a\nexport default {} satisfies Config"}, "tailwind.config.ts:5:34: TypeError: Cannot read property 'a' of undefined"},
		{"with an operator that is compiled", map[string]string{config: "const a = 2 ** 3\nmodule.exports = {\n  a: a.b.c,\n}"}, "tailwind.config.js:3:10: TypeError: Cannot read property 'c' of undefined"},
		{"the first line", map[string]string{config: "module.exports = { a: b }"}, "tailwind.config.js:1:23: ReferenceError: b is not defined"},
		{"the first line of an ES module", map[string]string{config: "export default { a: b }"}, "tailwind.config.js:1:21: ReferenceError: b is not defined"},
		{"syntax", map[string]string{config: "module.exports = {\n  a: 1\n  b: 2\n}"}, "tailwind.config.js:3:3: Expected \"}\" but found \"b\""},
		{"a name of Node's", map[string]string{config: "const a = 1\nconst __dirname = 'a'\nmodule.exports = {}"}, "tailwind.config.js:2:7: SyntaxError: Identifier '__dirname' has already been declared"},
		{"TypeScript syntax", map[string]string{"tailwind.config.ts": "export default {\n  a: 1\n  b: 2\n}"}, "tailwind.config.ts:3:3: Expected \"}\" but found \"b\""},
		{"JSON", map[string]string{config: "module.exports = require('./tokens.json')", "tokens.json": "{ \"a\": }"}, "tailwind.config.js:1:25: tokens.json:1:8: invalid character '}' looking for beginning of value"},
		{"a function", map[string]string{config: "module.exports = () => ({})"}, "tailwind.config.js: the file exports no config (module.exports = {...} or export default {...})"},
		{"a missing file", map[string]string{config: "\nconst a = require('./tokens')"}, "tailwind.config.js:2:18: Cannot find module './tokens'"},
		{"a missing package", map[string]string{config: "import animate from 'left-pad'\nexport default { plugins: [animate] }"}, "tailwind.config.js:1:21: Cannot find module 'left-pad': it is not installed, and not one that go4windjs has itself"},
		{"a missing file after code", map[string]string{config: "const a = 1\n  import b from './b'\nexport default { b }"}, "tailwind.config.js:2:17: Cannot find module './b'"},
		{"a missing file that is passed on after code", map[string]string{config: "const a = 1\n export * from './b'\nexport default { a }"}, "tailwind.config.js:2:16: Cannot find module './b'"},
		{"after an import in code", map[string]string{config: "const a = 1\nimport {\n  c as d\n} from './b.js'; throw new Error('no ' + a + d)", "b.js": "export const c = 2"}, "tailwind.config.js:4:24: no 12"},
		{"in a package that is imported after code", map[string]string{config: "const a = 1\nimport b from 'b'\nexport default { b }", "node_modules/b/index.js": "import path from 'path'\nthrow new Error(path.join('a', 'b'))"}, "node_modules/b/index.js:2:7: a/b (called from tailwind.config.js:2:15)"},
		{"in a package", map[string]string{config: "const color = require('color')\n\nmodule.exports = { theme: { colors: { a: color('nothing') } } }", "node_modules/color/index.js": "module.exports = (s) => {\n  throw new RangeError('no colour: ' + s)\n}"}, "node_modules/color/index.js:2:9: RangeError: no colour: nothing (called from tailwind.config.js:3:47)"},
		{"a function of Node", map[string]string{config: "const { execSync } = require('child_process')\nmodule.exports = { a: execSync('ls') }"}, "tailwind.config.js:2:31: Node's child_process.execSync is not available in go4wind's JavaScript engine"},
		{"in a plugin", map[string]string{config: "module.exports = {\n  content: [{ raw: 'a' }],\n  plugins: [\n    ({ theme }) => theme('a').b,\n  ],\n}"}, "tailwind.config.js:4:31: TypeError: Cannot read property 'b' of undefined"},
		{"the plugin API", map[string]string{config: "module.exports = {\n  content: [{ raw: 'a' }],\n  plugins: [({ addUtilities }) => {\n    addUtilities('a')\n  }],\n}"}, "tailwind.config.js:4:17: addUtilities() needs an object with styles"},
		{"in a plugin's utility", map[string]string{config: "module.exports = {\n  content: [{ raw: 'a-b' }],\n  plugins: [({ matchUtilities }) => matchUtilities({\n    a: (value) => value.b.c,\n  }, { values: { b: '1' } })],\n}"}, "tailwind.config.js:4:27: TypeError: Cannot read property 'c' of undefined"},
		{"in a variant", map[string]string{config: "module.exports = {\n  content: [{ raw: 'a:flex' }],\n  plugins: [({ addVariant }) => addVariant('a', ({ modifySelectors }) => {\n    modifySelectors(({ className }) => className.b.c)\n  })],\n}"}, "tailwind.config.js:4:52: TypeError: Cannot read property 'c' of undefined"},
		{"in a section of the theme", map[string]string{config: "module.exports = {\n  theme: {\n    extend: { spacing: ({ theme }) => theme('a').b },\n  },\n}"}, "tailwind.config.js:3:50: TypeError: Cannot read property 'b' of undefined"},
		{"in a colour", map[string]string{config: "module.exports = {\n  content: [{ raw: 'bg-a' }],\n  theme: { colors: { a: ({ opacityValue }) => opacityValue.b.c } },\n}"}, "tailwind.config.js:3:62: TypeError: Cannot read property 'c' of undefined"},
		{"in a preset", map[string]string{config: "module.exports = {\n  presets: [() => { throw new Error('no preset') }],\n}"}, "tailwind.config.js:2:27: no preset"},
		{"in an extractor", map[string]string{config: "module.exports = {\n  content: { files: ['*.html'], extract: (content) => content.b.c },\n}", "a.html": "a"}, "tailwind.config.js:2:65: TypeError: Cannot read property 'c' of undefined"},
		{"no list from an extractor", map[string]string{config: "module.exports = {\n  content: { files: ['*.html'], extract: { html: () => {} } },\n}", "a.html": "a"}, "a content extractor returned undefined, not a list of class names"},
		{"in a transformer", map[string]string{config: "module.exports = {\n  content: { files: ['*.html'], transform: { html: (content) => content.b.c } },\n}", "a.html": "a"}, "tailwind.config.js:2:75: TypeError: Cannot read property 'c' of undefined"},
		{"endless recursion", map[string]string{config: "const f = () => f() + 1\nmodule.exports = { a: f() }"}, "tailwind.config.js:1:18: Maximum call stack size exceeded"},
		{"a theme in itself", map[string]string{config: "const colors = {}\ncolors.a = colors\nmodule.exports = { theme: { colors } }"}, "tailwind.config.js: the theme contains itself"},
		{"a list in itself", map[string]string{config: "const files = []\nfiles.push(files)\nmodule.exports = { content: files }"}, "tailwind.config.js: a value contains itself"},
		{"styles in themselves", map[string]string{config: "const a = {}\na['&'] = a\nmodule.exports = {\n  content: [{ raw: 'a' }],\n  plugins: [({ addUtilities }) => addUtilities({ '.a': a })],\n}"}, "tailwind.config.js:5:47: a value contains itself"},
		{"a section of the theme in itself", map[string]string{config: "const a = {}\na.a = a\nmodule.exports = { theme: { extend: { colors: () => a } } }"}, "tailwind.config.js: a value contains itself"},
		{"options of the content in themselves", map[string]string{config: "const a = {}\na.options = a\nmodule.exports = { content: a }"}, "tailwind.config.js: the content setting includes itself"},
		{"a preset in itself", map[string]string{config: "const a = {}\na.presets = [a]\nmodule.exports = a"}, "tailwind.config.js: a preset or a plugin includes itself"},
		{"a plugin in itself", map[string]string{config: "const a = { handler() {}, config: {} }\na.config.plugins = [a]\nmodule.exports = { plugins: [a] }"}, "tailwind.config.js: a preset or a plugin includes itself"},
		{"too many objects in each other", map[string]string{config: "let a = {}\nfor (let i = 0; i < 5000; i++) a = { a }\nmodule.exports = { theme: a }"}, "tailwind.config.js: a value has more than 1000 objects and lists in each other"},
		{"too many brackets", map[string]string{config: "module.exports = " + brackets}, "tailwind.config.js:1:5014: SyntaxError: Maximum nesting depth exceeded"},
		{"too many brackets in an ES module", map[string]string{config: "export default " + brackets}, "tailwind.config.js:1:5015: this is nested too deeply"},
		{"a symbol", map[string]string{config: "module.exports = { theme: { colors: { a: Symbol('a') } } }"}, "tailwind.config.js: a config can't have a value of the type symbol"},
		{"waiting", map[string]string{"tailwind.config.mjs": "const a = await import('./b.mjs')\nexport default a"}, "tailwind.config.mjs:1:11: await outside of a function can't be used, as in Tailwind's own loader"},
		{"CSS syntax", map[string]string{config: "const postcss = require('postcss')\nmodule.exports = {\n  content: [{ raw: 'a' }],\n  plugins: [({ addUtilities }) => {\n    addUtilities(postcss.parse('.a { color: red').nodes)\n  }],\n}"}, "tailwind.config.js:5:31: <css input>:1:1: Unclosed block"},
		{"a plugin in Go", map[string]string{config: "module.exports = { plugins: [require('@tailwindcss/forms')('class')] }"}, "tailwind.config.js:1:59: the options of @tailwindcss/forms are not an object"},
		{"no plugin", map[string]string{config: "module.exports = { plugins: [false, null] }"}, "tailwind.config.js: config: plugins[1] is not a plugin"},
		{"a call of a plugin that has no options", map[string]string{config: "module.exports = { plugins: [require('tailwindcss-animate')()] }"}, "tailwind.config.js:1:60: TypeError: Not a function: [object Object]"},
		{"a plugin that changes the content", map[string]string{config: "module.exports = {\n  content: [{ raw: 'a' }],\n  plugins: [({ config }) => { config('content').files.push('b.html') }],\n}"}, "changing the content of the config while the plugins run can't be done in go4windjs"},
		{"a plugin that changes the prefix", map[string]string{config: "module.exports = {\n  content: [{ raw: 'a' }],\n  plugins: [({ config }) => { config().prefix = 'tw-' }],\n}"}, "changing the setting prefix of the config while the plugins run can't be done in go4windjs"},
		{"a plugin that adds one", map[string]string{config: "module.exports = {\n  content: [{ raw: 'a' }],\n  plugins: [({ config }) => { config('plugins').push(() => {}) }],\n}"}, "changing the setting plugins of the config while the plugins run can't be done in go4windjs"},
		{"a plugin that changes a list in another one", map[string]string{config: "module.exports = {\n  content: [{ raw: 'a' }],\n  theme: { a: { b: [['1']] } },\n  plugins: [({ theme }) => { theme('a').b[0].push('2') }],\n}"}, "changing a list that is in another one can't be done in go4windjs"},
		{"a plugin of PostCSS that is used", map[string]string{config: "const css = require('tailwindcss')().Once()"}, "tailwind.config.js:1:42: tailwindcss can't run in go4windjs"},
	} {
		t.Run(c.name, func(t *testing.T) {
			inProject(t, c.files)
			_, err := go4wind.Build(go4wind.Options{ReadConfig: ReadConfig})
			if err == nil {
				t.Fatalf("no error, want %s", c.want)
			}
			if got := filepath.ToSlash(err.Error()); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

// TestBuilder edits what a config that runs code is made of. Each time, it
// expects a Builder to give what a new build gives.
func TestBuilder(t *testing.T) {
	const plugin = "node_modules/shades/index.js"
	inProject(t, map[string]string{
		"a.html":             "shade shade-dark",
		"tailwind.config.js": "module.exports = {\n  content: ['*.html'],\n  theme: { shades: Object.fromEntries(Object.entries(require('./shades'))) },\n  plugins: [require('shades')],\n}",
		"shades.js":          "module.exports = { DEFAULT: 'red' }",
		plugin:               "module.exports = ({ matchUtilities, theme }) => matchUtilities({ shade: (fill) => ({ fill }) }, { values: theme('shades') })",
	})
	o := go4wind.Options{ReadConfig: ReadConfig}
	b := go4wind.NewBuilder(o)
	for _, edit := range []struct{ file, text, want string }{
		{want: "fill: red"},
		{"shades.js", "module.exports = { dark: 'maroon' }", "fill: maroon"},
		{"shades.js", "module.exports = { dark: ", "shades.js:1:26: "},
		{"shades.js", "module.exports = { dark: 'brown' }", "fill: brown"},
		{plugin, "module.exports = () => { throw new Error('no shades') }", "node_modules/shades/index.js:1:32: no shades"},
		{plugin, "module.exports = ({ addUtilities }) => addUtilities({ '.shade': { stroke: 'red' } })", "stroke: red"},
	} {
		if edit.file != "" {
			if err := os.WriteFile(edit.file, []byte(edit.text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, gotErr := b.Build()
		want, wantErr := go4wind.Build(o)
		switch {
		case fmt.Sprint(gotErr) != fmt.Sprint(wantErr) || gotErr == nil && got.CSS != want.CSS:
			t.Errorf("%s: got %v\n%s\nwant %v\n%s", edit.want, gotErr, got.CSS, wantErr, want.CSS)
		case gotErr != nil && !strings.HasPrefix(filepath.ToSlash(gotErr.Error()), edit.want), gotErr == nil && !strings.Contains(got.CSS, edit.want):
			t.Errorf("got %v\n%s\nwant %s", gotErr, got.CSS, edit.want)
		}
	}
}

// inProject makes a directory with these files the working directory.
func inProject(t *testing.T, files map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, s := range files {
		name = filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
}

// TestLineClamp expects that the plugin @tailwindcss/line-clamp works like any
// other, except in a build like that of Tailwind's PostCSS plugin. There it is
// left out, with a warning, if Tailwind itself finds it too.
func TestLineClamp(t *testing.T) {
	const (
		config = "import lineClamp from '@tailwindcss/line-clamp'\nexport default { content: [{ raw: 'line-clamp-none' }], corePlugins: { preflight: false }, plugins: [lineClamp] }"
		plugin = "module.exports = ({ addUtilities }) => addUtilities({ '.line-clamp-none': { '-webkit-line-clamp': 'unset' } })"
		found  = "node_modules/@tailwindcss/line-clamp/index.js"
	)
	for _, c := range []struct {
		name    string
		files   map[string]string
		dropped bool
	}{
		{"next to Tailwind", map[string]string{"tailwind.config.js": config, found: plugin, "node_modules/tailwindcss/package.json": "{}"}, true},
		{"without Tailwind", map[string]string{"tailwind.config.js": config, found: plugin}, true},
		{"not installed", map[string]string{"tailwind.config.js": config}, true},
		{"out of Tailwind's sight", map[string]string{"a/tailwind.config.js": config, "a/" + found: plugin, "node_modules/tailwindcss/package.json": "{}"}, false},
	} {
		for _, pipeline := range []go4wind.Pipeline{go4wind.CLI, go4wind.PostCSS} {
			t.Run(c.name+", "+string(pipeline), func(t *testing.T) {
				inProject(t, c.files)
				o := go4wind.Options{ReadConfig: ReadConfig, Pipeline: pipeline}
				if !c.dropped {
					o.ConfigPath = "a/tailwind.config.js"
				}
				res, err := go4wind.Build(o)
				if err != nil {
					t.Fatal(err)
				}
				works := !c.dropped || pipeline == go4wind.CLI
				if warned := len(res.Warnings) > 0; warned != c.dropped || strings.Contains(res.CSS, "-webkit-line-clamp: unset") != works {
					t.Errorf("warnings %q, CSS:\n%s", res.Warnings, res.CSS)
				}
			})
		}
	}
}

// TestDaisyUI runs the daisyUI that is installed, and the one in Go where it is
// not. go4wind does the same with a migrated config.
func TestDaisyUI(t *testing.T) {
	const config = `const themes = require('daisyui/src/theming/themes')
module.exports = {
  content: [{ raw: 'btn' }],
  corePlugins: { preflight: false },
  daisyui: { themes: [{ mine: { primary: themes.dim['primary'], neutral: ['#123', '#456'].map((c) => c)[0] } }] },
  plugins: [require('daisyui')],
}
`
	installed := map[string]string{
		"node_modules/daisyui/package.json":          `{ "version": "5.0.0" }`,
		"node_modules/daisyui/index.js":              "module.exports = ({ addComponents, config }) => addComponents({ '.btn': { color: config('daisyui.themes')[0].mine.primary } })",
		"node_modules/daisyui/src/theming/themes.js": "module.exports = { dim: { primary: 'tomato' } }",
	}
	const goButton, goPrimary = "--animation-btn", "--p: 86.1335% 0.141656 139.549991"
	for _, c := range []struct {
		name  string
		files map[string]string
	}{{"not installed", nil}, {"installed", installed}} {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{"tailwind.config.js": config}
			maps.Copy(files, c.files)
			inProject(t, files)
			res, err := go4wind.Build(go4wind.Options{ReadConfig: ReadConfig})
			if err != nil {
				t.Fatal(err)
			}
			if inGo := c.files == nil; res.Warnings != nil || strings.Contains(res.CSS, goButton) != inGo || strings.Contains(res.CSS, goPrimary) != inGo || strings.Contains(res.CSS, "color: tomato") == inGo {
				t.Errorf("warnings %q, CSS:\n%s", res.Warnings, res.CSS)
			}
			m, err := Migrate("tailwind.config.js")
			if err != nil {
				t.Fatal(err)
			}
			notes := []string{"tailwind.config.js:6: daisyui 5.0.0 gives other CSS than version " + tailwind.FindPort("daisyui").Version +
				", which go4wind has itself, so it stays, and needs the package daisyui in node_modules"}
			if c.files == nil {
				notes = nil
			}
			if !strings.Contains(m.Config, "require('daisyui')") || !strings.Contains(m.Config, "'#123'") || !slices.Equal(m.Notes, notes) {
				t.Errorf("migrated to\n%s\nwith the notes %q", m.Config, m.Notes)
			}
			if err := os.WriteFile("tailwind.config.js", []byte(m.Config), 0o644); err != nil {
				t.Fatal(err)
			}
			if res, err = go4wind.Build(go4wind.Options{}); err != nil {
				t.Fatal(err)
			}
			if inGo := c.files == nil; res.Warnings != nil || strings.Contains(res.CSS, goButton) != inGo || strings.Contains(res.CSS, goPrimary) != inGo || strings.Contains(res.CSS, "color: tomato") == inGo {
				t.Errorf("in Go: warnings %q, CSS:\n%s\nconfig:\n%s", res.Warnings, res.CSS, m.Config)
			}
		})
	}
}

// TestOtherTailwind has a package that brings Tailwind 4 to a build for Tailwind
// 3. Only the files of the package get what is in that one, as in Node.
func TestOtherTailwind(t *testing.T) {
	inProject(t, map[string]string{
		"tailwind.config.js":                                       "module.exports = { content: [{ raw: 'p-a p-b' }], theme: { spacing: { a: require('new'), b: require('tailwindcss/colors').black } } }",
		"node_modules/new/index.js":                                "module.exports = require('tailwindcss/colors').black",
		"node_modules/new/node_modules/tailwindcss/package.json":   `{ "version": "4.3.5", "exports": { "./package.json": "./package.json", "./colors": "./dist/colors.js" } }`,
		"node_modules/new/node_modules/tailwindcss/dist/colors.js": "module.exports = { black: '1px' }",
	})
	for _, o := range []go4wind.Options{{ReadConfig: ReadConfig}, {}} { // with and without an engine
		res, err := go4wind.Build(o)
		if err != nil || !strings.Contains(res.CSS, "padding: 1px") || !strings.Contains(res.CSS, "padding: #000") {
			t.Errorf("got %v\n%s", err, res.CSS)
		}
	}
}

// TestCheck expects the class checker to know what a config and a plugin that
// run code add.
func TestCheck(t *testing.T) {
	inProject(t, map[string]string{
		"a.html":                      `<p class="bg-brand-dark hover:tile-2"> <p class="bg-brand-drak hover:tiel-2">`,
		"tailwind.config.js":          "module.exports = {\n  content: ['*.html'],\n  theme: { colors: { brand: Object.fromEntries(['light', 'dark'].map((shade, i) => [shade, `rgb(${i} 0 0)`])) } },\n  plugins: [require('tiles')],\n}",
		"node_modules/tiles/index.js": "module.exports = ({ addComponents }) => [1, 2, 3].forEach((n) => addComponents({ [`.tile-${n}`]: { order: n } }))",
	})
	res, err := go4wind.Check(go4wind.Options{ReadConfig: ReadConfig}, go4wind.CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := `a.html:1:50: unknown class "bg-brand-drak"; did you mean "bg-brand-dark"?
a.html:1:64: unknown class "hover:tiel-2"; did you mean "hover:tile-2"?
`
	var got strings.Builder
	for _, p := range res.Problems {
		fmt.Fprintln(&got, p)
	}
	if got.String() != want {
		t.Errorf("got\n%s\nwant\n%s", got.String(), want)
	}
}

// TestPluginWithoutFunction has things as plugins that Tailwind ignores: a
// module in place of its default export, the name of a package and plugins of
// PostCSS.
func TestPluginWithoutFunction(t *testing.T) {
	inProject(t, map[string]string{
		"tailwind.config.js": "module.exports = { content: [{ raw: 'p-1' }], plugins: [{ handler: () => {} }, { default: () => {} }, 'a', require('tailwindcss'), require('autoprefixer'), require('cssnano'), import('tailwindcss-animate')] }",
		// The package that is installed is used.
		"node_modules/cssnano/index.js": "module.exports = ({ addUtilities }) => addUtilities({ '.p-1': { color: 'red' } })",
	})
	res, err := go4wind.Build(go4wind.Options{ReadConfig: ReadConfig})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"plugins[1] in your Tailwind CSS configuration has neither a function nor a config, so it adds nothing.",
		`plugins[2] in your Tailwind CSS configuration is the text "a" and not a plugin, so it adds nothing.`,
		"One of the plugins in your Tailwind CSS configuration is a promise, for which Tailwind doesn't wait. If it comes from import(), use require() in its place.",
	}
	if !slices.Equal(res.Warnings, want) || !strings.Contains(res.CSS, ".p-1") || !strings.Contains(res.CSS, "color: red") {
		t.Errorf("warnings %q, CSS:\n%s", res.Warnings, res.CSS)
	}
}
