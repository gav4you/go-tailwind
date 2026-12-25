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
