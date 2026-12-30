package tailwind

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/jsread"
)

// TestStepLimit: a file that computes for too long is an error, but the plugin
// that it has can run as often as Watch needs it.
func TestStepLimit(t *testing.T) {
	defer func(max int) { maxSteps = max }(maxSteps)
	maxSteps = 1000
	path := filepath.Join(t.TempDir(), "a.js")
	read := func(text string) (*PluginDef, error) {
		text = "const work = () => " + strings.Repeat("1 + ", 200) + "0\n" + text
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		reader := JSReader{Module: func(string) (any, bool) { return nil, false }}
		plugin, err := reader.Plugin(path)
		d, _ := plugin.(*PluginDef)
		return d, err
	}

	for _, endless := range []string{
		"module.exports = () => [work(), work(), work(), work()]\nmodule.exports()",
		"for (;;) ;",
		"while (true) {}",
		"do ; while (true)",
		"const list = [1]\nfor (const x of list) list.push(x)",
		"const seen = new Set([1])\nfor (const x of seen) { seen.delete(x); seen.add(x) }",
		"try { for (;;) ; } catch {} finally { module.exports = {} }",
		"for (;;) { try { null.x } catch { continue } }",
		"Array.from({ length: 2000 })",
		"'a'.repeat(100000)",
		"module.exports = /^(a+)+$/.test('" + strings.Repeat("a", 30) + "b')",
		"module.exports = /^" + strings.Repeat("(a|a)", 30) + "$/.test('" + strings.Repeat("a", 30) + "b')",
	} {
		if _, err := read(endless); err == nil || !strings.Contains(err.Error(), "a config that computes for so long") {
			t.Errorf("%s\nerror: %v", endless, err)
		}
	}
	plugin, err := read("module.exports = ({ addBase }) => addBase({ a: { width: work() } })")
	if err != nil {
		t.Fatal(err)
	}
	for range 10 {
		var base any
		plugin.Handler(NewPluginAPI(NewObj("addBase", JSFunc(func(args ...any) any {
			base = args[0]
			return nil
		})), nil, nil))
		if a, _ := base.(*Obj).lookup("a").(*Obj); a.lookup("width") != 200.0 {
			t.Fatalf("addBase got %v", base)
		}
	}
}

// TestExportsTogether: all that a file exports is another object in Node and in jiti, so what
// they would make another text or list of is an error, and not one that a try statement catches.
// So is an export that has another value than at the import, which Node keeps.
func TestExportsTogether(t *testing.T) {
	for _, c := range []struct{ config, want string }{
		{"const m = require('./both.cjs')\nmodule.exports = { x: String(m) }", "the text of String()"},
		{"const m = require('./both.cjs')\nmodule.exports = { x: { [m]: 1 } }", "the text of m"},
		{"import * as m from './names.mjs'\nexport default { x: `${m}` }", "the text of m"},
		{"import * as m from './names.mjs'\nexport default { x: m instanceof Object }", "instanceof with all that a file exports"},
		{"import * as m from './list.cjs'\nlet x\ntry { x = [...m] } catch { x = 'none' }\nexport default { x }", `everything that "./list.cjs" exports, together,`},
		{"const m = require('./function.cjs')\nmodule.exports = { x: m + '' }", "the text of a function"},
		{"import m from './function.cjs'\nexport default { x: Object.getOwnPropertyNames(m).join() }", "length,name,arguments,caller,prototype"},
		{"const m = require('./object.cjs')\nmodule.exports = { x: [m.a, m.default.a, m.__esModule, m.b].join() }", "1,1,true,"},
		{"import { a, more } from './more.cjs'\nmore()\nexport default { x: a }", `the export "a", which changes after the import,`},
		{"import { n, f, empty, five } from './more.cjs'\nexport default { x: [n, typeof f, empty.length, five].join() }", "NaN,function,0,5"},
	} {
		name := "/p/tailwind.config.mjs"
		first := "import './empty'\n" // which Node has no file for, so jiti runs this one
		if strings.HasPrefix(c.config, "const") {
			name, first = "/p/tailwind.config.cjs", "require('./empty')\n"
		}
		reader := JSReader{ReadFile: readFiles(map[string]string{
			name:              first + c.config,
			"/p/empty.mjs":    "",
			"/p/both.cjs":     "module.exports = { a: 1, default: { a: 2 } }",
			"/p/list.cjs":     "module.exports = [1, 2]",
			"/p/function.cjs": "module.exports = function (a) { return a }",
			"/p/object.cjs":   "module.exports = { a: 1 }",
			"/p/more.cjs": "const { f, empty } = require('tailwindcss/defaultTheme')\n" +
				"module.exports = { a: 1, n: NaN, f, empty, get five() { return 5 }, more() { module.exports.a = 2 } }",
			"/p/names.mjs": "export const a = 1",
		}), Module: func(name string) (any, bool) {
			return NewObj("f", ConfigFunc(func(*FuncArgs) any { return nil }), "empty", []any{}), name == "tailwindcss/defaultTheme"
		}}
		got := ""
		if config, err := reader.Config(name); err != nil {
			got = err.Error()
		} else {
			got = jsToString(config.lookup("x"))
		}
		if got != c.want && !strings.HasSuffix(got, ": "+c.want+" can't be read without a JavaScript engine") {
			t.Errorf("%s\ngot  %s\nwant %s", c.config, got, c.want)
		}
	}
}

// TestYieldInTry: a generator that goes on after a yield in a try statement is in that statement
// again. There a mistake that only some versions of Node make can't be told from the others.
func TestYieldInTry(t *testing.T) {
	for _, c := range []struct{ generator, want string }{
		{"try { yield 1; require('fs'); yield 3 } catch { yield 2 }", "require, for which the versions of Node differ,"},
		{"try { try { yield 1 } catch {} require('fs'); yield 3 } catch { yield 2 }", "require, for which the versions of Node differ,"},
		{"try { yield 1 } catch {} require('fs'); yield 3", "3"},
		{"yield 1; require('fs'); yield 3", "3"},
	} {
		reader := JSReader{ReadFile: readFiles(map[string]string{
			"/p/tailwind.config.js": "function* g() { " + c.generator + " }\nconst it = g()\ntry { it.next() } catch {}\nexport default { x: it.next().value }",
		})}
		got := ""
		if config, err := reader.Config("/p/tailwind.config.js"); err != nil {
			got = err.Error()
		} else {
			got = jsToString(config.lookup("x"))
		}
		if got != c.want && !strings.HasSuffix(got, ": "+c.want+" can't be read without a JavaScript engine") {
			t.Errorf("%s\ngot  %s\nwant %s", c.generator, got, c.want)
		}
	}
}

// TestManyFiles: Node can't run any of these files, because of what the last one has. So
// Tailwind's loader lets Node try each of them, and then runs it itself. What came of a try
// must hold for the next file that imports the same one. If not, each file more takes twice as
// long, and there are plugins with hundreds of them.
func TestManyFiles(t *testing.T) {
	load := func(last string, n int) (steps int) {
		t.Helper()
		files := map[string]string{
			"/p/config.mjs": "import { y } from './0.mjs'\nexport default { y: () => y }",
			"/p/empty.mjs":  "export default 1",
			"/p/names.cjs":  "exports.a = 1",
		}
		for i := range n {
			imports := fmt.Sprintf("import { y as next } from './%d.mjs'\nexport const y = next", i+1)
			if i == n-1 {
				imports = last
			}
			for f := range 10 { // a step each whenever the file is loaded
				imports += fmt.Sprintf("\nfunction f%d() {}", f)
			}
			files[fmt.Sprintf("/p/%d.mjs", i)] = fmt.Sprintf("import './work%d.mjs'\n", i) + imports
			files[fmt.Sprintf("/p/work%d.mjs", i)] = "for (let i = 0; i < 20; i++) ;"
		}
		reader := &JSReader{ReadFile: readFiles(files)}
		r, _, err := reader.load("/p/config.mjs", func(*jsRun, any) bool { return true })
		if err != nil {
			t.Fatal(last, ": ", err)
		}
		return r.steps
	}
	for _, c := range []struct {
		last string
		each int // the steps for one file: work takes 100 of them, and the functions take 10
	}{
		{"import e from './empty'\nexport const y = e", 120}, // Node wants the extension
		{"import { a } from './empty.mjs'\nexport const y = typeof a", 120},
		{"import { a } from './names.cjs'\nexport const y = a", 120}, // which depends on the version of Node
		{"export const y = typeof require('./names.cjs')", 250},      // no ES module has that in Node, but it runs the others first
		{"export const y = WebAssembly.compile()", 120},              // which a config can have if it doesn't use y
	} {
		if steps := load(c.last, 12); steps > 12*c.each {
			t.Errorf("%s\n%d steps for each of 12 files, and not %d", c.last, steps/12, c.each)
		}
	}
}

// TestReadLater: what a function in a config or a plugin asks for when it runs is as the files
// are then, although the reader has looked at them before.
func TestReadLater(t *testing.T) {
	files := map[string]string{
		"/p/a.js": "require.resolve('./x.js')\nmodule.exports = { theme: { spacing: () => require('./x.js') } }",
		"/p/b.js": "require.resolve('./x.js')\nmodule.exports = ({ addBase }) => addBase(require('./x.js'))",
	}
	put := func(version string) { files["/p/x.js"] = "module.exports = { a: '" + version + "' }" }
	want := func(name string, v any) {
		t.Helper()
		if o, _ := v.(*Obj); o == nil || o.lookup("a") != "new" {
			t.Errorf("%s has %v", name, v)
		}
	}

	put("old")
	user, err := ReadConfigFile("/p/a.js", readFiles(files))
	if err != nil {
		t.Fatal(err)
	}
	put("new")
	config, err := ResolveConfig(user)
	if err != nil {
		t.Fatal(err)
	}
	want("a config for Tailwind 3", config.Theme.lookup("spacing"))

	put("old")
	plugin, err := (&JSReader{ReadFile: readFiles(files)}).Plugin("/p/b.js")
	if err != nil {
		t.Fatal(err)
	}
	put("new")
	var base any
	plugin.(*PluginDef).Handler(NewPluginAPI(NewObj("addBase", JSFunc(func(args ...any) any {
		base = args[0]
		return nil
	})), nil, nil))
	want("a plugin for Tailwind 4", base)
}

// TestStop: why a file has stopped is noted if the next file that imports it gets the same.
func TestStop(t *testing.T) {
	inNode := jsStop{"/p/a.mjs", true, true}
	for name, c := range map[string]struct {
		file  jsStop
		why   any
		tries int
		again bool
	}{
		"needs an engine":                 {file: inNode, why: &UnsupportedError{What: "x"}, again: true},
		"needs one, in a try statement":   {file: inNode, why: &UnsupportedError{What: "x"}, tries: 1},
		"throws an error":                 {file: inNode, why: &posError{msg: "x"}, again: true},
		"throws one, in a try statement":  {file: inNode, why: &posError{msg: "x"}, tries: 1, again: true},
		"throws one when jiti runs it":    {file: jsStop{"/p/a.mjs", false, true}, why: &posError{msg: "x"}},
		"throws one, and is no ES module": {file: jsStop{"/p/a.cjs", true, true}, why: &posError{msg: "x"}},
		"depends on the version of Node":  {file: inNode, why: needsLoader{}},
		"has a mistake in its syntax":     {file: inNode, why: &jsread.Error{Msg: "x"}},
	} {
		stops := func(r *jsRun, file jsStop) (why any) {
			defer func() { why = recover() }()
			r.stopAgain(file)
			return nil
		}
		r := &jsRun{tries: c.tries}
		if why := stops(r, c.file); why != nil {
			t.Errorf("a file that %s stops before it runs: %v", name, why)
		}
		if why := r.stop(c.file, c.why); why != c.why {
			t.Errorf("a file that %s stops with %v", name, why)
		}
		if e, ok := c.why.(*posError); ok {
			e.final = true // by a file that imports this one
		}
		why := stops(r, c.file)
		if (why != nil) != c.again || why != nil && fmt.Sprintf("%T", why) != fmt.Sprintf("%T", c.why) {
			t.Errorf("a file that %s stops again: %v", name, why)
		}
		if e, ok := why.(*posError); ok && (e.msg != "x" || e.final) {
			t.Errorf("a file that %s stops with another error: %+v", name, e)
		}
		if other := (jsStop{c.file.file, !c.file.native, true}); stops(r, other) != nil {
			t.Errorf("a file that %s stops when something else runs it", name)
		}
	}
}
