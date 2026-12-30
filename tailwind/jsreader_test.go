package tailwind

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
			"/p/names.mjs":    "export const a = 1",
		})}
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
