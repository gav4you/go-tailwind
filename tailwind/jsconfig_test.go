package tailwind

import (
	"fmt"
	"os"
	"path/filepath"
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
	defaults := jsonFile(t, "../testdata/default-resolved-config.json").values["theme"].(*Obj)
	configFixtures(t, func(t *testing.T, dir, file string) {
		cfg, err := LoadConfigFile(file, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := jsonFile(t, filepath.Join(dir, "expected.json"))
		if got, want := toJSON(t, cfg.Theme.names), toJSON(t, want.values["sections"]); got != want {
			t.Errorf("theme sections\ngot  %s\nwant %s", got, want)
		}
		differs := want.values["theme"].(*Obj)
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

// TestConfigValues evaluates expressions, imports and exports as config files
// write them, and expects Node's values (reference/make-config-fixtures.cjs).
func TestConfigValues(t *testing.T) {
	t.Setenv("NODE_ENV", "set")
	for _, name := range []string{"values", "modules"} {
		t.Run(name, func(t *testing.T) {
			got, err := ReadConfigFile("../testdata/config-values/"+name+".ts", nil)
			if err != nil {
				t.Fatal(err)
			}
			want := jsonFile(t, "../testdata/config-values/expected-"+name+".json")
			for k, v := range want.All() {
				if g, w := toJSON(t, got.lookup(k)), toJSON(t, v); g != w {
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

// TestConfigEnvironment: of the environment a config gets NODE_ENV, and what it
// sets itself. Asking for more is an error, see TestConfigErrors.
func TestConfigEnvironment(t *testing.T) {
	t.Setenv("SECRET", "hunter2")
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
	if _, err := read("module.exports = { x: { y: [process.env] } }"); err == nil || !strings.HasSuffix(err.Error(), ": all of process.env can't be a value, only process.env.NODE_ENV") {
		t.Errorf("got the error %v", err)
	}
}

// TestConfigErrors reads files that are wrong, or that need a JavaScript
// engine. The error starts with the place marked with § in the file.
func TestConfigErrors(t *testing.T) {
	const engine = " can't be read without a JavaScript engine"
	pkg := map[string]string{
		"/p/node_modules/fancy/package.json": `{"main": "lib/index.js"}`,
		"/p/node_modules/fancy/lib/index.js": "module.exports = {\n  a: [1].map(x => x),\n}",
		"/p/broken.js":                       "module.exports = {",
	}
	for _, c := range []struct{ src, want string }{
		// what needs an engine
		{"§for (const x of []) {}", "a for loop" + engine},
		{"§for await (const x of /[)]/) y()", "a for loop" + engine},
		{"§while (true) {}", "a while loop" + engine},
		{"§do { x() } while (false)", "a do loop" + engine},
		{"§switch (1) { case 1: break; default: x() }", "a switch statement" + engine},
		{"§try { require('x') } catch (e) {} finally {}", "a try statement" + engine},
		{"if (true) { §throw 'x' }", "a throw statement" + engine},
		{"§class A<T = {}> extends B<{}> implements C { x = /[}\"']/; m() { return `}${1}` } }", "a class" + engine},
		{"§enum Size { S, M }", "TypeScript's enum" + engine},
		{"let n = 1; §n++", "the ++ operator" + engine},
		{"module.exports = { a: §this }", "this" + engine},
		{"let a; (§{ a } = { a: 1 })", "assigning to several variables at once" + engine},
		{"module.exports = { §get x() { return 1 } }", "a getter" + engine},
		{"module.exports = { x: §new Set([1]) }", "new Set()" + engine},
		{"module.exports = { §'__proto__': { x: 1 } }", "the prototype of an object (__proto__)" + engine},
		{"const c = {}\nc§.__proto__ = { x: 1 }", "the prototype of an object (__proto__)" + engine},
		{"module.exports = { x: [1, 2]§.map((x) => x) }", ".map" + engine},
		{"const a = [1], b = a\na§.push(2)\nmodule.exports = { x: b }", ".push" + engine},
		{"const a = [1]\na§.push(a)", ".push" + engine},
		{"let a = [1]\na = [2]\na§.push(3)", ".push" + engine},
		{"module.exports = { x: 'a b'§.split(' ') }", ".split" + engine},
		{"module.exports = { x: (1.5)§.toFixed(0) }", ".toFixed" + engine},
		{"module.exports = { x: Object§.entries({}) }", "Object.entries" + engine},
		{"module.exports = { x: §Math.max(1, 2) }", "JavaScript's Math" + engine},
		{"module.exports = { x: process§.platform }", "process.platform" + engine},
		{"module.exports = { x: process.env§.SECRET }", "process.env.SECRET" + engine},
		{"import { env } from 'process'\nmodule.exports = { x: env§['SECRET'] }", "process.env.SECRET" + engine},
		{"const { §SECRET } = process.env", "process.env.SECRET" + engine},
		{"const { NODE_ENV, ...§rest } = process.env", "all of process.env" + engine},
		{"module.exports = { x: { ...process§.env } }", "all of process.env" + engine},
		{"module.exports = { x: Object§.assign({}, process.env) }", "all of process.env" + engine},
		{"module.exports = { x: Number§.MAX_VALUE }", "Number.MAX_VALUE" + engine},
		{"module.exports = { x: (() => 1)§.name }", ".name" + engine},
		{"module.exports = { x: {}§.constructor }", ".constructor" + engine},
		{"module.exports = { x: 1 §== '1' }", "comparing different kinds of values with ==" + engine},
		{"module.exports = { x: 5 §| 2 }", "the | operator here" + engine},
		{"module.exports = { x: §~5 }", "the ~ operator" + engine},
		{"module.exports = { x: String.raw§`a` }", "a tagged template" + engine},
		{"module.exports = { x: /a/§.test('a') }", "using a regular expression" + engine},
		{"module.exports = { x: `${(§() => 1)}` }", "the text of a function" + engine},
		{"module.exports = { x: §require('fs').readFileSync('x') }", "Node's fs module" + engine},
		{"module.exports = { x: §require('node:fs/promises') }", "Node's fs/promises module" + engine},
		{"module.exports = { x: require§.resolve('x') }", "require.resolve" + engine},
		{"module.exports = { x: import.meta§.dirname }", "import.meta.dirname" + engine},
		{"module.exports = { x: §import('x') }", "a dynamic import" + engine},
		{"const f = () => §f()\nmodule.exports = { x: f() }", "a function that keeps calling itself" + engine},
		{"const f = §async () => 1\nmodule.exports = { x: f() }", "an async function" + engine},
		{"module.exports = {\n  plugins: [§require('fancy')],\n}", `the package "fancy" (.map at /p/node_modules/fancy/lib/index.js:2)` + engine},
		{"module.exports = { content: { extract: §(s) => [] } }", "content.extract" + engine},
		{"module.exports = { content: { transform: { md: §(s) => s } } }", "content.transform" + engine},
		{"module.exports = { purge: { options: { defaultExtractor: §(s) => [] } } }", "purge.options.defaultExtractor" + engine},
		{"module.exports = { content: { options: { extractors: [{ extractor: §(s) => [], extensions: ['pug'] }] } } }", "content.options.extractors" + engine},
		{"module.exports = { plugins: [({ postcss }) => postcss§.rule()] }", "postcss.rule()" + engine},

		// mistakes
		{"module.exports = { x: §colors.red }", "colors is not defined"},
		{"return\nexport const §content = []", "content is not defined"},
		{"const a = { b: 1 }\nmodule.exports = { x: a.c§.d }", `cannot read "d" of a.c (undefined)`},
		{"const a = null\nmodule.exports = { x: a§['d'] }", `cannot read "d" of a (null)`},
		{"const a = 1\n§a = 2", "a is a constant"},
		{"const a = 1\nmodule.exports = { x: §a() }", "a is not a function"},
		{"module.exports = { x: §require('./missing') }", `cannot find "./missing"`},
		{"\n§import x from './missing'\nexport default { x }", `cannot find "./missing"`},
		{"module.exports = { plugins: [§require('left-pad')] }", `cannot find "left-pad": it is not installed, and not one of the plugins that go4wind has (`},
		{"module.exports = { plugins: [§require('tailwindcss-rtl')({ a: true })] }", "tailwindcss-rtl: the options of this plugin are not supported in Go: a"},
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
		{"module.exports = { x: 1, §; }", `expected the name of a property, found ";"`},
		{"module.exports = { x: §010 }", "invalid number 010"},
		{"module.exports = { x: §10n }", "invalid number 10n"},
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

// unixPaths writes the paths in s without the drive and the backslashes that
// they have on Windows.
func unixPaths(s string) string {
	wd, _ := os.Getwd()
	return strings.ReplaceAll(filepath.ToSlash(s), filepath.VolumeName(wd)+"/", "/")
}
