package tailwind

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/jsread"
)

// TestCuloriInGo: the functions of culori that are in Go give the same results to the last
// bit (reference/make-daisyui-fixtures.cjs), and leave to its file what they don't know.
func TestCuloriInGo(t *testing.T) {
	fixtures := jsonFile(t, "../testdata/culori.json")
	if sum := fixtures.lookup("file"); sum != culoriFile {
		t.Errorf("daisyUI loads the file %v, not %s", sum, culoriFile)
	}
	// In place of the file, which is large: its functions say when they are called
	const file = `var oklch = () => 'own', interpolate = () => () => 'own'
function toGamut() { return () => 'own' }
function contrast() { return 'own' }
module.exports = { oklch, interpolate, toGamut, contrast }`
	r := &jsRun{modules: map[string]*jsModule{}}
	m := r.load("culori.cjs", "culori.cjs", []byte(file), true)
	if m.isCulori([]byte(file)) {
		t.Error("another file is taken for that of culori")
	}
	m.culoriInGo()
	call := func(f any, args ...any) any { return m.call(&jsread.Call{Fn: &jsread.Ident{Name: "f"}}, f, args) }
	exported := func(name string) any { return m.exports.lookup(name) }
	m.exports = m.exported().(*Obj)

	inGo := map[string]int{}
	check := func(name string, got, want, about any) {
		t.Helper()
		switch s := exactly(got); s {
		case "own":
		case want:
			inGo[name]++
		default:
			t.Errorf("%s of %v: %s, want %v", name, about, s, want)
		}
	}
	for _, c := range fixtures.lookup("calls").([]any) {
		c := c.([]any)
		a, b, at := c[0], c[1], c[2]
		check("oklch", call(exported("oklch"), a), c[3], a)
		check("toGamut", call(call(exported("toGamut"), "oklch"), a), c[3], a)
		check("wcagContrast", call(exported("contrast"), a, b), c[4], c[:2])
		check("interpolate", call(call(exported("interpolate"), &jsList{items: []any{a, b}}, "oklch"), at), c[5], c[:3])
	}
	if inGo["oklch"] < 100 || inGo["toGamut"] < 100 || inGo["wcagContrast"] < 100 || inGo["interpolate"] < 70 {
		t.Errorf("only %v of 200 are from Go", inGo)
	}
	for _, other := range []any{
		call(exported("oklch")), call(exported("oklch"), NewObj("mode", "rgb")), call(call(exported("toGamut"), "rgb"), "red"), call(call(exported("toGamut")), "red"),
		call(exported("contrast"), "red"), call(call(exported("interpolate"), &jsList{items: []any{"red", "blue"}}), 0.5), call(call(exported("interpolate"), &jsList{items: []any{"red"}}, "oklch"), 0.5),
	} {
		if other != "own" {
			t.Errorf("Go knows other arguments: %v", other)
		}
	}
}

// exactly writes a value like the script.
func exactly(v any) string {
	switch v := v.(type) {
	case float64:
		return strconv.FormatUint(math.Float64bits(v), 16)
	case *Obj:
		var parts []string
		for k, v := range v.All() {
			parts = append(parts, k+"="+exactly(v))
		}
		return strings.Join(parts, " ")
	}
	return fmt.Sprint(v)
}
