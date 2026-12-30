package tailwind

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// configFixtures calls f for every project in testdata/config
// (reference/make-config-fixtures.cjs) with its directory and config file.
func configFixtures(t *testing.T, f func(t *testing.T, dir, file string)) {
	t.Helper()
	entries, err := os.ReadDir("../testdata/config")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join("../testdata/config", e.Name())
		files, _ := filepath.Glob(dir + "/tailwind.config.*")
		more, _ := filepath.Glob(dir + "/config/tailwind.config.*")
		if files = append(files, more...); len(files) != 1 {
			t.Fatalf("%s has %d config files", dir, len(files))
		}
		t.Run(e.Name(), func(t *testing.T) { f(t, dir, files[0]) })
	}
}

// TestConfigFiles reads config files as projects write them and expects what
// Tailwind's own loader and resolveConfig make of them.
func TestConfigFiles(t *testing.T) {
	defaults := jsonFile(t, "../testdata/default-resolved-config.json").lookup("theme").(*Obj)
	configFixtures(t, func(t *testing.T, dir, file string) {
		cfg, err := LoadConfigFile(file, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := jsonFile(t, filepath.Join(dir, "expected.json"))
		if got, want := toJSON(t, cfg.Theme.names), toJSON(t, want.lookup("sections")); got != want {
			t.Errorf("theme sections\ngot  %s\nwant %s", got, want)
		}
		differs := want.lookup("theme").(*Obj)
		for k, v := range cfg.Theme.All() {
			w, ok := differs.Get(k)
			if !ok {
				w, _ = defaults.Get(k)
			}
			if got, want := toJSON(t, v), toJSON(t, w); got != want {
				i := 0
				for i < min(len(got), len(want)) && got[i] == want[i] {
					i++
				}
				i = max(0, i-60)
				t.Errorf("theme.%s from byte %d\ngot  %.200s\nwant %.200s", k, i, got[min(i, len(got)):], want[min(i, len(want)):])
			}
		}
	})
}

// TestConfigAgain builds several times with one config whose plugins change its theme. Each build
// starts with the objects as the config made them.
func TestConfigAgain(t *testing.T) {
	const dir = "../testdata/config/changed-theme/"
	cfg, err := LoadConfigFile(dir+"tailwind.config.js", nil)
	if err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(dir + "index.html")
	if err != nil {
		t.Fatal(err)
	}
	var first string
	for i := range 3 {
		css, err := Build(cfg, "@tailwind components;\n@tailwind utilities;", strings.Fields(string(page)))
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

// TestConfigValues evaluates expressions, imports and exports as config files
// write them, and expects Node's values (reference/make-config-fixtures.cjs).
func TestConfigValues(t *testing.T) {
	t.Setenv("NODE_ENV", "set")
	for _, file := range []string{"values.ts", "library.js", "modules.ts", "files.js", "lodash.js", "nodes.js", "postcss.js", "bundled.js", "types.ts"} {
		name, _, _ := strings.Cut(file, ".")
		t.Run(name, func(t *testing.T) {
			got, err := ReadConfigFile("../testdata/config-values/"+file, nil)
			if err != nil {
				t.Fatal(err)
			}
			want := jsonFile(t, "../testdata/config-values/expected-"+name+".json")
			for k, v := range want.All() {
				if g, w := withoutDrive(toJSON(t, got.lookup(k))), toJSON(t, v); g != w {
					t.Errorf("%s\ngot  %s\nwant %s", k, g, w)
				}
			}
			for k, v := range got.All() {
				if !want.Has(k) && hasJSON(v) {
					t.Errorf("%s is not in Node's result", k)
				}
			}
		})
	}
}

// TestLoading builds with a plugin from every kind of package, in every kind of
// config, and expects what Tailwind finds there: the plugin, another one, or none
// (reference/make-loading-fixtures.cjs).
func TestLoading(t *testing.T) {
	text, err := os.ReadFile("../testdata/tailwind3/loading.json")
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Packages map[string]map[string]string
		Cases    []struct {
			Package, Config, Text, Error string
			Classes                      []string
		}
	}
	if err := json.Unmarshal(text, &data); err != nil {
		t.Fatal(err)
	}
	for _, c := range data.Cases {
		files := map[string]string{"/p/" + c.Config: c.Text}
		for name, text := range data.Packages[c.Package] {
			files["/p/node_modules/"+c.Package+"/"+name] = text
		}
		line, _, _ := strings.Cut(c.Text, "\n")
		t.Run(c.Config+": "+line, func(t *testing.T) {
			var classes []string
			cfg, err := LoadConfigFile("/p/"+c.Config, readFiles(files))
			if err == nil {
				css, err := BuildWith(cfg, "@tailwind utilities", []string{"right", "wrong"}, Options{})
				if err != nil {
					t.Fatal(err)
				}
				for _, class := range []string{"right", "wrong"} {
					if strings.Contains(css, "."+class) {
						classes = append(classes, class)
					}
				}
			}
			if (err != nil) != (c.Error != "") || !slices.Equal(classes, c.Classes) {
				t.Errorf("finds %s, error %v\nwant %s, error %s", classes, err, c.Classes, c.Error)
			}
		})
	}
}

// readFiles returns a function that reads from files, by their paths.
func readFiles(files map[string]string) func(string) ([]byte, error) {
	return func(path string) ([]byte, error) {
		if s, ok := files[unixPaths(path)]; ok {
			return []byte(s), nil
		}
		return nil, os.ErrNotExist
	}
}

// TestConfigOrder has what needs more than one file, or more than one config,
// and what the engine of the add-on does in another way than Node. The values
// are Node's.
func TestConfigOrder(t *testing.T) {
	files := readFiles(map[string]string{
		"/p/colors.js":  "module.exports = { red: '#f00' }",
		"/p/extend.js":  "const colors = require('./colors')\ncolors.brand = '#123'\ncolors.runs = (colors.runs || 0) + 1",
		"/p/broken.js":  "const colors = require('./colors')\ncolors.tries = (colors.tries || 0) + 1\nif (colors.tries < 3) throw new Error('try ' + colors.tries)\nmodule.exports = colors.tries",
		"/p/imports.js": "import './extend.js'\nimport './extend'\nimport colors from './colors.js'\nexport default { colors: { ...colors } }",
		"/p/requires.js": `const tries = []
for (let i = 0; i < 4; i++) {
  try { tries.push(require('./broken')) } catch (e) { tries.push(e.message) }
}
module.exports = { tries }`,
		"/p/missing.js": `let plugin
try { plugin = require('not-installed') } catch (e) { plugin = e.code }
module.exports = { plugin }`,
		"/p/spread.js": `const start = { z: 0 }
module.exports = {
  after: { ...start, a: 1, b: 2, a: 3 },
  before: { a: 1, b: 2, a: 3, ...start },
}`,
		"/p/change.js": `const colors = require('tailwindcss/colors')
const theme = require('tailwindcss/defaultTheme')
const config = require('tailwindcss/defaultConfig')
const resolved = require('tailwindcss/resolveConfig')({ theme: { spacing: { 4: '1rem' } } })
module.exports = { before: [colors.brand, theme.spacing.brand, config.theme.screens.brand, resolved.theme.spacing.brand] }
colors.brand = '#123'
delete theme.spacing[4]
theme.spacing.brand = theme.screens.brand = config.theme.screens.brand = resolved.theme.spacing.brand = '1px'
module.exports.after = [require('tailwindcss/colors').brand, require('tailwindcss/defaultTheme').spacing.brand, config.theme.screens.brand, resolved.theme.spacing.brand]
module.exports.four = [theme.spacing[4], resolved.theme.spacing[4]]`,
	})
	for _, c := range []struct{ file, want string }{
		{"imports", `{"colors":{"red":"#f00","brand":"#123","runs":1}}`},
		{"requires", `{"tries":["try 1","try 2",3,3]}`},
		{"missing", `{"plugin":"MODULE_NOT_FOUND"}`},
		{"spread", `{"after":{"z":0,"b":2,"a":3},"before":{"a":3,"b":2,"z":0}}`},
		{"change", `{"before":[null,null,null,null],"after":["#123","1px","1px","1px"],"four":[null,"1rem"]}`},
		{"change", `{"before":[null,null,null,null],"after":["#123","1px","1px","1px"],"four":[null,"1rem"]}`}, // the same once more
	} {
		got, err := ReadConfigFile("/p/"+c.file+".js", files)
		if err != nil {
			t.Errorf("%s: %v", c.file, err)
		} else if got := toJSON(t, got); got != c.want {
			t.Errorf("%s\ngot  %s\nwant %s", c.file, got, c.want)
		}
	}
}

// TestPluginConfig: Tailwind reads the config that a plugin has when it runs, with what the
// file changed in it after plugin().
func TestPluginConfig(t *testing.T) {
	const config = `const plugin = require('tailwindcss/plugin')
const cfg = { theme: { extend: { fill: { one: 'red' } } } }
const a = plugin(() => {}, cfg), b = plugin.withOptions(() => () => {}, () => cfg)
const c = b()
cfg.theme.extend.fill.two = 'blue'
`
	const want = ".fill-one {\n  fill: red\n}\n\n.fill-two {\n  fill: blue\n}"
	for _, plugins := range []string{"a", "b", "c", "a, b, c", "b({ x: 1 })"} {
		file := config + "module.exports = { plugins: [" + plugins + "] }"
		cfg, err := LoadConfigFile("/p/tailwind.config.js", readFiles(map[string]string{"/p/tailwind.config.js": file}))
		if err != nil {
			t.Fatal(err)
		}
		if css, err := Build(cfg, "@tailwind utilities", []string{"fill-one", "fill-two"}); err != nil || css != want {
			t.Errorf("%s: %v\ngot  %s\nwant %s", plugins, err, css, want)
		}
	}
	for _, export := range []string{"a", "b", "c"} {
		reader := JSReader{ReadFile: readFiles(map[string]string{"/p/plugin.js": config + "module.exports = " + export})}
		plugin, err := reader.Plugin("/p/plugin.js")
		if make, ok := plugin.(PluginWithOptions); ok && err == nil {
			plugin, err = make(nil)
		}
		if d, ok := plugin.(*PluginDef); err != nil || !ok || toJSON(t, d.Config) != `{"theme":{"extend":{"fill":{"one":"red","two":"blue"}}}}` {
			t.Errorf("Tailwind 4, %s: %v, %v", export, plugin, err)
		}
	}
}

// TestPortConfig takes plugins apart that are written in Go. They are the same objects in all
// files, which can be changed, and need their sections of the theme.
func TestPortConfig(t *testing.T) {
	const animate = "require('tailwindcss-animate')"
	for _, c := range []struct{ config, want string }{
		{animate + ".config = { theme: { extend: { fill: { own: 'red' } } } }\nmodule.exports = { plugins: [{ config: " + animate + ".config }] }", ".fill-own {\n  fill: red\n}"},
		{"module.exports = { theme: { fill: { own: " + animate + " === " + animate + " ? 'red' : 'blue' } } }", ".fill-own {\n  fill: red\n}"},
		{"module.exports = { plugins: [{ handler: " + animate + ".handler }] }", "a plugin needs theme('animationDuration'), which is not there"},
		{"module.exports = { plugins: [{ ...require('@tailwindcss/typography')(), config: {} }] }", "a plugin needs theme('typography'), which is not there"},
		{"module.exports = { theme: { padding: undefined }, plugins: [require('tailwindcss-rtl')] }", "a plugin needs theme('padding'), which is not there"},
	} {
		cfg, err := LoadConfigFile("/p/tailwind.config.js", readFiles(map[string]string{"/p/tailwind.config.js": c.config}))
		if err != nil {
			t.Fatal(err)
		}
		got, err := Build(cfg, "@tailwind utilities", []string{"fill-own"})
		if err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%s\ngot  %s\nwant %s", c.config, got, c.want)
		}
	}
}

// TestConfigFileName: a message has the path as it is from the working folder, also for a file
// whose whole path was given.
func TestConfigFileName(t *testing.T) {
	for name, src := range map[string]string{"tailwind.config.js": "module.exports = 1", "tailwind.config.json": "1"} {
		path, err := filepath.Abs(filepath.Join("config", name))
		if err != nil {
			t.Fatal(err)
		}
		read := func(string) ([]byte, error) { return []byte(src), nil }
		want := filepath.Join("config", name) + ": the config is not an object"
		if _, err := ReadConfigFile(path, read); err == nil || err.Error() != want {
			t.Errorf("ReadConfigFile says %v, want %s", err, want)
		}
		if _, err := LoadConfigFile(path, read); err == nil || err.Error() != want {
			t.Errorf("LoadConfigFile says %v, want %s", err, want)
		}
	}
}

// TestAskedFunction: a function of a plugin that is written in Go is called to find out if it is
// one of a config file. It has a theme to call then, see noTheme.
func TestAskedFunction(t *testing.T) {
	var asked, theme bool
	color, _ := colorFunc(ConfigFunc(func(a *FuncArgs) any {
		asked, theme = true, a.Theme != nil
		return a.Theme("colors", nil)
	}))
	if f := functionOf(color); f != nil || !asked || !theme {
		t.Errorf("got %v, called %v, with a theme %v", f, asked, theme)
	}
}

// TestConfigEnvironment: of the environment a config gets NODE_ENV, a few names that say
// how programs run, what is not there, and what it sets itself. Asking for more is an
// error, see TestConfigErrors.
func TestConfigEnvironment(t *testing.T) {
	t.Setenv("SECRET", "hunter2")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("NODE_ENV", "test") // so that it is as before after the test
	const src = `process.env.OWN = 1
		process.env.NODE_ENV ||= 'development'
		const { env } = process, { NODE_ENV } = env
		module.exports = { x: [env.NODE_ENV, NODE_ENV, env.OWN, typeof env, env + ''] }`
	read := func(src string) (string, error) {
		o, err := ReadConfigFile("tailwind.config.js", func(string) ([]byte, error) { return []byte(src), nil })
		if err != nil {
			return "", err
		}
		return toJSON(t, o.lookup("x")), nil
	}
	if got, err := read(src); got != `["test","test","1","object","[object Object]"]` {
		t.Errorf("got %s, %v", got, err)
	}
	os.Unsetenv("NODE_ENV")
	if got, err := read(src); got != `["development","development","1","object","[object Object]"]` {
		t.Errorf("without NODE_ENV: got %s, %v", got, err)
	}
	if got, err := read("module.exports = { x: typeof process.env.NODE_ENV }"); got != `"undefined"` {
		t.Errorf("without NODE_ENV: got %s, %v", got, err)
	}
	const others = `const { CI, NO_SUCH_VARIABLE, NO_COLOR } = process.env
		module.exports = { x: [typeof NO_SUCH_VARIABLE, process.env.NO_SUCH_VARIABLE ?? 'none', NO_COLOR, 'NO_SUCH_VARIABLE' in process.env, 'NO_COLOR' in process.env, process.env.hasOwnProperty('NODE_ENV')] }`
	if got, err := read(others); got != `["undefined","none","1",false,true,false]` {
		t.Errorf("other names: got %s, %v", got, err)
	}
	if _, err := read("module.exports = { x: { y: [process.env] } }"); err == nil || !strings.HasSuffix(err.Error(), ": all of process.env can't be a value, only process.env.NODE_ENV") {
		t.Errorf("got the error %v", err)
	}
}

// TestConfigErrors reads files that are wrong, or that need a JavaScript
// engine. The error starts with the place marked with § in the file.
func TestConfigErrors(t *testing.T) {
	t.Setenv("SECRET", "hunter2")
	const engine = " can't be read without a JavaScript engine"
	pkg := map[string]string{
		"/p/node_modules/fancy/package.json": `{"main": "lib/index.js"}`,
		"/p/node_modules/fancy/lib/index.js": "module.exports = {\n  a: [1].map(x => new Date(x)),\n}",
		"/p/broken.js":                       "module.exports = {",
		"/p/.env":                            "KEY=1",
		"/p/icon.svg":                        "<svg/>",
	}
	for _, c := range []struct{ src, want string }{
		// what needs an engine
		{"§for await (const x of /[)]/) y()", "for await" + engine},
		{"§outer: function f() {}", "a function after a label" + engine},
		{"class A<T = {}> extends §B<{}> implements C { x = /[}\"']/; static m() { return `}${1}` } }", "B is not defined"},
		{"class A { x = 1 }\nmodule.exports = { x: §new A() }", "a value that inherits from another one" + engine},
		{"class A { §static x }\nexport default {}", "such a field of a class" + engine},
		{"class A { x }\nObject§.keys(new A())\nexport default {}", "asking for the properties of an object whose class has fields without a value" + engine},
		{"class A { x }\nObject§.getOwnPropertyNames(new A())\nexport default {}", "asking for the properties of an object whose class has fields without a value" + engine},
		{"class A { x; y = 1; constructor() { this.x = 1 } }\nconst o = { ...§new A() }\nexport default {}", "asking for the properties of an object whose class has fields without a value" + engine},
		{"class A { x }\n'x' §in new A()\nexport default {}", "asking for the properties of an object whose class has fields without a value" + engine},
		{"class A { constructor() { return {} } }\nclass B extends A { x }\n'x' §in new B()\nexport default {}", "asking for the properties of an object whose class has fields without a value" + engine},
		{"class A { x() {} }\nclass B extends A { §x }\nnew B()\nexport default {}", "a field of a class in place of what is there" + engine},
		{"class A { §toString }\nnew A()\nexport default {}", "a field of a class in place of what is there" + engine},
		{"class A { §['x'] = 1 }\nnew A()\nexport default {}", "such a field of a class" + engine},
		{"class A { x = 1; §#y = 2 }\nnew A()\nexport default {}", "a class with fields and private ones" + engine},
		{"class A { get x() { return 1 } }\nclass B extends A { §x = 1 }\nnew B()\nexport default {}", "a field of a class in place of what is there" + engine},
		{"class A extends Object { x = 1; constructor() { const o = §super() } }\nnew A()\nexport default {}", "super() inside of something else, in a class with fields" + engine},
		{"class A extends §Array {}\nmodule.exports = { x: new A().length }", "a class that extends Array" + engine},
		{"class A { accessor x = 1 }\n§new A()", "a class" + engine},
		{"class A extends §1 {}", "a class can't extend this value, which is not a constructor"},
		{"class A extends Object { constructor() {} }\n§new A()", "the constructor has not called super()"},
		{"class A { constructor() { §super() } }\nnew A()", "super() is only for the constructor of a class that extends another one"},
		{"class A {}\n§A()", "a class can only be called with new"},
		{"class A { #p = 1; static p(o) { return o§.#p } }\nA.p({})", "this value has no #p"},
		{"class A { get #p() { return 1 } set(p) { this§.#p = p } }\nnew A().set(1)", "#p can't be changed"},
		{"class A { m() { super§.p = 1 } }\nnew A().m()", "changing a property of super" + engine},
		{"const a = () => 1\n§new a()", "a is not a constructor"},
		{"const o = {}\nObject§.setPrototypeOf(o, o)", "an object can't inherit from itself"},
		{"const o = Object.create(null)\no§.__proto__ = { x: 1 }", "a property with the name __proto__" + engine},
		{"§String(Object.create(null))", "an object without a function toString() has no text"},
		{"§enum Size { S, M }", "TypeScript's enum" + engine},
		{"const g = (function* () { yield 1 })()\nmodule.exports = { x: [...g§.map((x) => x)] }", ".map" + engine},
		{"const g = (function* () { yield 1 })()\nmodule.exports = { x: g§.constructor }", ".constructor" + engine},
		{"const g = (function* () { g§.next(); yield 1 })()\ng.next()", "a generator can't go on while it runs"},
		{"module.exports = { theme: { margin: { a: (§function* () {})() } } }", "a value that inherits from another one" + engine},
		{"const g = (function* () { yield 1; yield 2 })()\ng.next()\nmodule.exports = { theme: { margin: () => ({ a: g§.next() }) } }",
			"a generator that goes on after the call in which it started" + engine},
		{"function* f(i) { yield 1; yield* f(i) }\nconst all = []\nfor (let i = 0; i < 1e5; i++) { const g = f(i); g§.next(); all.push(g) }",
			"so many generators at the same time" + engine},
		{"Object('a')§.x = 1", "this assignment" + engine},
		{"module.exports = { x: new Uint8Array(2)§.fill(1) }", ".fill of a typed array" + engine},
		{"module.exports = { x: Uint8Array§.from([1]) }", "Uint8Array.from" + engine},
		{"module.exports = { x: new DataView(new ArrayBuffer(2))§.getInt8(0) }", "DataView.prototype.getInt8()" + engine},
		{"module.exports = { x: process§.binding('fs') }", "process.binding() of this" + engine},
		{"module.exports = { x: require('util').types§.isMapIterator(new Map().keys()) }", "util.types.isMapIterator() of this value" + engine},
		{"'use strict'; [§a] = [1]", "a is not defined"},
		{"module.exports = { x: Object§.create({ y: 1 }) }", "a value that inherits from another one" + engine},
		{"module.exports = { x: §new Date() }", "new Date()" + engine},
		{"module.exports = { x: JSON§.stringify({}, new Proxy(['a'], {})) }", "JSON.stringify() with a Proxy to choose values" + engine},
		{"module.exports = { x: JSON§.parse('1', (k, v, { source }) => source) }", "JSON.parse() with this function" + engine},
		{"const now = Date.now()\n§now = 1", "now is a constant"},
		{"const log = require('debug')('a')\nmodule.exports = { x: log§.enabled }", "debug.enabled" + engine},
		{"module.exports = { x: require('debug')§.humanize(1000) }", "debug.humanize()" + engine},
		{"module.exports = { x: 1n §+ 1n }", "computing with a BigInt" + engine},
		{"module.exports = { '__proto__': §{ x: 1 } }", "a value that inherits from another one" + engine},
		{"const o = JSON.parse('{\"__proto__\": 1}')\nmodule.exports = { ...§o }", "the prototype of an object (__proto__)" + engine},
		{"module.exports = { x: ['b', 'a'].sort((a, b) => a§.localeCompare(b, 'da')) }", `.localeCompare() for the language "da"` + engine},
		{"module.exports = { x: 'a'§.localeCompare('é', 'en') }", ".localeCompare() of a text with other letters than a to z" + engine},
		{"module.exports = { x: (0.5)§.toLocaleString('en', { style: 'currency', currency: 'USD' }) }", ".toLocaleString() with this style" + engine},
		{"module.exports = { x: (0.5)§.toLocaleString('de') }", `.toLocaleString() for the language "de"` + engine},
		{"module.exports = { x: new Intl.NumberFormat('en')§.format('1234567890.1234567') }", "Intl.NumberFormat.format() of a number with so many digits" + engine},
		{"module.exports = { x: new Intl.NumberFormat('en')§.formatToParts(1) }", ".formatToParts of a NumberFormat of Intl" + engine},
		{"module.exports = { x: §new Intl.NumberFormat('en', { minimumFractionDigits: 200 }) }", "minimumFractionDigits value is out of range."},
		{"module.exports = { x: §new Intl.Collator('da') }", `Intl.Collator() for the language "da"` + engine},
		{"module.exports = { x: new Intl§.Segmenter('en') }", "Intl.Segmenter" + engine},
		{"const s = 'Σ'\nmodule.exports = { x: s§.toLowerCase() }", `.toLowerCase of "Σ"` + engine},
		{"const smile = '😀'\nmodule.exports = { x: smile§.charAt(0) }", "half of a character" + engine},
		{"module.exports = { x: §'\\ud83d' }", "half of a character" + engine},
		{"module.exports = { x: { §'\\ud83d': 1 } }", "half of a character" + engine},
		{"module.exports = { x: §`${1}\\u{d83d}` }", "half of a character" + engine},
		{"module.exports = { x: String.raw§`\\ud83d` }", "half of a character" + engine},
		{"module.exports = { x: 'ab'§.match(/b/d) }", "using the regular expression /b/d" + engine},
		{"module.exports = { x: 'aab'§.replace(/(?<=(a+))b/, '$1') }", "using the regular expression /(?<=(a+))b/" + engine},
		// as deep as this it would need more than the stack that Go has
		{"module.exports = { x: ('ab'.repeat(2e6) + 'c')§.replace(/(?:(?:ab){1,900}){1,900}d/, '') }", "a config that computes for so long" + engine},
		{"module.exports = { x: process§.pid }", "process.pid" + engine},
		{"module.exports = { x: process.env§.SECRET }", "process.env.SECRET, which has a value here," + engine},
		{"import { env } from 'process'\nmodule.exports = { x: env§['SECRET'] }", "process.env.SECRET, which has a value here," + engine},
		{"const { §SECRET } = process.env", "process.env.SECRET, which has a value here," + engine},
		{"module.exports = { x: 'SECRET' §in process.env }", "process.env.SECRET, which has a value here," + engine},
		{"const { NODE_ENV, ...§rest } = process.env", "all of process.env" + engine},
		{"module.exports = { x: { ...process§.env } }", "all of process.env" + engine},
		{"module.exports = { x: Object§.assign({}, process.env) }", "all of process.env" + engine},
		{"module.exports = { x: Object§.groupBy }", "Object.groupBy" + engine},
		{"const s = Symbol()\nmodule.exports = { x: { [s]: () => 1 }[s]§.name }", ".name of this function" + engine},
		{"class A { a = () => 1 }\nexport default { x: new A().a§.name }", ".name of this function" + engine}, // the loader makes this.a = () => 1 of it
		{"module.exports = { x: (async () => 1)§.constructor }", ".constructor" + engine},
		{"module.exports = { x: {} §instanceof require('fs').Stats }", "the instanceof operator here" + engine},
		{"export default { x: `${(§() => 1)}` }", "the text of a function" + engine}, // as the loader compiles it
		{"export default { x: 1 §+ (() => 1) }", "the text of a function" + engine},
		{"export default { x: (() => 1) §< 'a' }", "the text of a function" + engine},
		{"const { log } = require('debug')\nmodule.exports = { x: `${§log}` }", "the text of this function" + engine},
		{"const p = new Proxy({}, { ownKeys: () => ['a'] })\nmodule.exports = { x: Object§.keys(p) }", "this with a Proxy that has the function ownKeys()" + engine},
		{"module.exports = { x: require('fs')§.writeFileSync('x', '') }", "fs.writeFileSync()" + engine},
		{"module.exports = { x: require('fs')§.readFileSync('/p/.env', 'utf8') }", "/p/.env, which is neither JSON nor SVG nor a stylesheet," + engine},
		{"module.exports = { x: require('fs')§.readFileSync('/p/icon.svg', 'latin1') }", "this encoding of a text" + engine},
		{"module.exports = { x: require('fs').promises§.readFile }", "fs.promises.readFile" + engine},
		{"module.exports = { x: §require('node:fs/promises') }", "Node's fs/promises module" + engine},
		{"module.exports = { x: require§.resolve('@tailwindcss/forms') }", `the place of "@tailwindcss/forms", which is missing,` + engine},
		{"module.exports = { x: import.meta§.resolve('./missing') }", `the place of "./missing", which is missing,` + engine},
		{"module.exports = { x: import.meta§.resolve('fancy/missing') }", `the place of "fancy/missing", which is missing,` + engine},
		{"module.exports = { x: import.meta§.main }", "import.meta.main" + engine},
		{"module.exports = { x: §new URL('https://x.y/z') }", "new URL() of something other than a file next to this one" + engine},
		{"module.exports = { x: new Error('a')§.stack }", "the stack of an error" + engine},
		{"Error.prepareStackTrace = (_, calls) => calls\nfor (const call of new Error()§.stack) {}", "all of the calls in a stack" + engine},
		{"const §[a] = require('lodash')([1])", "all of lodash()" + engine},
		{"module.exports = { x: §import('x').then((m) => m) }", "a dynamic import" + engine},
		{"const { a } = §import('x')['a']", "a dynamic import" + engine},
		{"const f = () => §f()\nmodule.exports = { x: f() }", "a function that keeps calling itself" + engine},
		{"const f = () => { try { §f() } catch { f() } }\nf()", "a function that keeps calling itself" + engine},
		{"class A { x = §new A() }\nnew A()", "a function that keeps calling itself" + engine},
		{"const f = async () => { if (1) §await 1 }\nf()", "await" + engine},
		{"const f = async (x) => §await\n  x\nf()", "await" + engine},
		{"const o = { async f() { const [a] = [§await -1] } }\no.f()", "await" + engine},
		{"async function f() { §for await (const x of []) f() }\nf()", "for await" + engine},
		{"const f = §async function* () { yield 1 }\nf()", "an async generator function" + engine},
		{"const o = { §async *f() { yield /a/ } }\no.f()", "an async generator function" + engine},
		{"const f = async () => 1\nf()§.then(() => {})", "Promise.prototype.then()" + engine},
		{"module.exports = { x: `${['a']§.values()}` }", "the text of this value.values()" + engine},
		{"const f = async () => 1\nmodule.exports = { x: Object§.getPrototypeOf(f) }", "the prototype of such a function" + engine},
		{"module.exports = {\n  plugins: [§require('fancy')],\n}", `the package "fancy" (new Date() at /p/node_modules/fancy/lib/index.js:2)` + engine},
		{"module.exports = { plugins: [({ postcss }) => postcss§.fromJSON([])] }", "postcss.fromJSON()" + engine},

		// what never ends, or fills the memory
		{"let s = 'x'; while (true) §s += s", "a text or list of that length" + engine},
		{"const l = [1]; while (true) l§.push(...l)", "a text or list of that length" + engine},
		{"module.exports = { x: Array§.from({ length: 1e9 }) }", "a text or list of that length" + engine},
		{"const s = 'a'.repeat(4e6)\ns§.replaceAll('a', s)", "a text or list of that length" + engine},
		{"const s = 'a '.repeat(3000)\ns§.replace(/ +/g, s)", "a text or list of that length" + engine},

		// Tailwind's own objects, which others have too
		{"const colors = require('tailwindcss/colors')\ncolors§.gray = colors.zinc", "changing a color that Tailwind's own theme uses" + engine},
		{"const colors = require('tailwindcss/colors')\n§delete colors.gray[500]", "changing this object (it is Tailwind's own, or frozen)" + engine},
		{"module.exports = { theme: { margin: ({ theme }) => { const s = theme('fontFamily.sans'); s§.push('x'); return {} } } }", ".push on a list that the config did not make" + engine},
		{"const l = [['a']]\nmodule.exports = { theme: { extend: { x: { l } } }, plugins: [() => { l[0]§.push('b') }] }", "changing a list that is in another one" + engine},
		{"const content = ['x']\nmodule.exports = { content, plugins: [() => { content§.push('y') }] }", "changing the content of the config while the plugins run" + engine},
		{"const page = { raw: 'flex' }\nmodule.exports = { content: [page], plugins: [() => { page§.raw += ' p-1' }] }", "changing the content of the config while the plugins run" + engine},
		{"const width = { a: '1px' }\nmodule.exports = { safelist: ['w-a'], theme: { width }, content: { files: [{ raw: '' }], transform: () => { width§.a = '2px'; return '' } } }", "changing the config when all plugins have run" + engine},
		{"module.exports = { theme: { margin: ({ colors }) => { colors§.red = {}; return {} } } }", "changing a color that Tailwind's own theme uses" + engine},
		{"const l = Object.freeze([1])\nl§.push(2)", "changing this object (it is Tailwind's own, or frozen)" + engine},
		{"'use strict'\nconst l = Object.freeze([1])\nl§[0] = 2", `"0" can't be changed`},

		// a try statement does not hide what Node may see differently
		{"try { §new Date() } catch {}", "new Date()" + engine},
		{"try { §require('tailwind-scrollbar')({ preferredStrategy: 'a' }) } catch {}", "tailwind-scrollbar: preferredStrategy should be 'standard' or 'pseudoelements'"},
		{"§import x from './missing'\ntry { x } catch {}", `cannot find "./missing"`},
		{"§import './missing'", `cannot find "./missing"`},
		{"const f = async () => { §throw new Error('not today') }\ntry { f() } catch {}", "not today"},
		{"const f = async ({ a: §{ b } }) => b\ntry { f({}) } catch {}", "cannot take properties of undefined"},

		// mistakes
		{"§throw new Error('not today')", "not today"},
		{"const check = (x) => { if (!x) { §throw 'x is ' + x } }\ncheck(0)", "x is 0"},
		{"module.exports = { x: []§.map() }", "map() needs a function"},
		{"module.exports = { x: JSON§.parse('{\\n  a: 1 }') }", "JSON.parse(): the text is not JSON (line 2, column 3)"},
		{"module.exports = { x: require('fs')§.readFileSync('x') }", `fs.readFileSync(): there is no "x"`},
		{"module.exports = { x: require§.resolve('x') }", `cannot find "x": it is not installed, and not one of the plugins that go4wind has (`},
		{"module.exports = { x: import.meta§.resolve('left-pad') }", `cannot find "left-pad": it is not installed`},
		{"module.exports = { x: []§.reduce((a, b) => a) }", "reduce() of an empty list needs a value to start with"},
		{"const §[a] = 1", "this value is not a list"},
		{"module.exports = { x: §colors.red }", "colors is not defined"},
		{"const a = { b: 1 }\nmodule.exports = { x: a.c§.d }", `cannot read "d" of a.c (undefined)`},
		{"const a = null\nmodule.exports = { x: a§['d'] }", `cannot read "d" of a (null)`},
		{"const a = 1\n§a = 2", "a is a constant"},
		{"'use strict'\nconst o = Object.freeze({ a: 1 })\no§.a = 2", `"a" can't be changed`},
		{"const o = Object§.defineProperty(Object.freeze({}), 'a', {})", `"a" can't be added to a frozen object`},
		{"module.exports = { x: { a = §1 } }", "unexpected = in an object"},
		{"const a = 1\nmodule.exports = { x: §a() }", "a is not a function"},
		{"const a = 1\n{\n  const b = §a\n  let a = 2\n}", "a is used before its declaration"},
		{"const a = 1, f = () => { §a = 2; let a }\nf()", "a is used before its declaration"},
		{"const f = (a = typeof §b, b = 1) => a\nf()", "b is used before its declaration"},
		{"class A extends §A {}", "A is used before its declaration"},
		{"module.exports = { x: §require('./missing') }", `cannot find "./missing"`},
		{"\n§import x from './missing'\nexport default { x }", `cannot find "./missing"`},
		{"module.exports = { plugins: [§require('left-pad')] }", `cannot find "left-pad": it is not installed, and not one of the plugins that go4wind has (`},
		{"try { §import('left-pad') } catch {}", `cannot find "left-pad": it is not installed, and not one of the plugins that go4wind has (`}, // Node ends a bit later
		{"module.exports = { plugins: [§import('./missing.js')] }", `cannot find "./missing.js"`},
		{"module.exports = { plugins: [§require('tailwindcss-rtl')({ a: true })] }", "require() is not a function"},
		{"const forms = require('@tailwindcss/forms')(), rtl = require('tailwindcss-rtl')\nmodule.exports = { content: [], plugins: [(api) => forms.handler(api), (api) => rtl§.handler({ ...api })] }", "calling tailwindcss-rtl with other functions than Tailwind's" + engine},
		{"module.exports = { plugins: [§require('tailwind-scrollbar')({ preferredStrategy: 'x' })] }", "tailwind-scrollbar: preferredStrategy should be 'standard' or 'pseudoelements'"},
		{"module.exports = { plugins: [({ addVariant }) => §addVariant('a', '&:b', { before: 'c', sort: 1 })] }", "addVariant() with the option sort is not supported"},
		{"module.exports = { plugins: [({ addVariant }) => §addVariant('a', ':b')] }", "Your custom variant `a` has an invalid format string. Make sure it's an at-rule or contains a `&` placeholder."},
		{"module.exports = { x: §'a }", "this string is not closed"},
		{"module.exports = { x: §`a${1} }", "this template string is not closed"},
		{"module.exports = { x: §/a }", "this regular expression is not closed"},
		{"/* */ §/* ", "this comment is not closed"},
		{"module.exports = { x: [1, 2 §}", `expected ",", found "}"`},
		{"module.exports = §{ x: 1", `this "{" is not closed`},
		{"module.exports = { x: §[1, 2,", `this "[" is not closed`},
		{"module.exports = require§('x', ", `this "(" is not closed`},
		{"const f = () => §{ return 1", `this "{" is not closed`},
		{"const §class = 1", `unexpected "class"`},
		{"type A = string §const a = 1", `unexpected "const"`},
		{"module.exports = { x: 1, §; }", `expected the name of a property, found ";"`},
		{"module.exports = { x: §010 }", "invalid number 010"},
		{"module.exports = { x: §10nm }", "invalid number 10nm"},
		{"module.exports = { x: '§\\u00' }", "invalid escape"},
		{"module.exports = { x: '§\\u{110000}' }", "invalid escape"},
	} {
		src := strings.Replace(c.src, "§", "", 1)
		read := func(p string) ([]byte, error) {
			p = unixPaths(p)
			if s, ok := pkg[p]; ok {
				return []byte(s), nil
			}
			if p == "/p/tailwind.config.ts" {
				return []byte(src), nil
			}
			return nil, os.ErrNotExist
		}
		cfg, err := LoadConfigFile("/p/tailwind.config.ts", read)
		if err == nil {
			_, err = Build(cfg, "@tailwind utilities;", nil)
		}
		before, _, _ := strings.Cut(c.src, "§")
		want := fmt.Sprintf("/p/tailwind.config.ts:%d:%d: %s", strings.Count(before, "\n")+1, len(before)-strings.LastIndexByte(before, '\n'), c.want)
		if err == nil || !strings.HasPrefix(unixPaths(err.Error()), want) {
			t.Errorf("%s\ngot  %v\nwant %s", c.src, err, want)
		}
	}
}

// TestConfigJSONErrors reads JSON with a mistake at the place marked with §.
func TestConfigJSONErrors(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"{ \"prefix\": §}", "invalid character '}' looking for beginning of value"},
		{"{\n  \"prefix\": \"a\",\n§}\n", "invalid character '}' looking for beginning of object key string"},
		{"{\n  §// colours\n}", "invalid character '/' looking for beginning of object key string"},
		{"{ \"content\": [\"a\" §\"b\"] }", "invalid character '\"' after array element"},
		{"{ \"prefix\": \"a§\n\" }", "invalid character '\\n' in string"},
		{"{ \"prefix\": \"a\" }\n§}", "invalid character '}' after top-level value"},
		{"{ \"prefix\": \"a§\"", "unexpected end of JSON input"},
		{"§", "unexpected end of JSON input"},
	} {
		before, after, _ := strings.Cut(c.src, "§")
		read := func(string) ([]byte, error) { return []byte(before + after), nil }
		_, err := LoadConfigFile("tailwind.config.json", read)
		want := fmt.Sprintf("tailwind.config.json:%d:%d: %s", strings.Count(before, "\n")+1, len(before)-strings.LastIndexByte(before, '\n'), c.want)
		if err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s\ngot  %v\nwant %s", c.src, err, want)
		}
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

// unixPaths writes the paths in s without the drive and the backslashes that
// they have on Windows.
func unixPaths(s string) string {
	wd, _ := os.Getwd()
	return strings.ReplaceAll(filepath.ToSlash(s), filepath.VolumeName(wd)+"/", "/")
}
