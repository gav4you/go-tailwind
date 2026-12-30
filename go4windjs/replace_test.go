package go4windjs

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/internal/jsmodule"
)

// TestReplace compares text.replace() with goja's own, for random expressions and texts.
func TestReplace(t *testing.T) {
	const js = `(source, flags, text, by) => {
		let expression
		try { expression = new RegExp(source, flags) } catch { return "not valid" }
		expression.lastIndex = 3
		const twice = [text.replace(expression, by), text.replace(expression, by)]
		return JSON.stringify([twice, expression.lastIndex])
	}`
	function := func(vm *goja.Runtime) goja.Callable {
		v, err := vm.RunString(js)
		if err != nil {
			t.Fatal(err)
		}
		f, _ := goja.AssertFunction(v)
		return f
	}
	own, ours := goja.New(), newEngine4(jsmodule.FromDisk).vm
	ownReplace, replace := function(own), function(ours)

	random := rand.New(rand.NewPCG(1, 2))
	join := func(parts []string, most int) string {
		var b strings.Builder
		for range random.IntN(most + 1) {
			b.WriteString(parts[random.IntN(len(parts))])
		}
		return b.String()
	}
	patterns := strings.Split(`a|b|z|"|0|_|-|,| |/|\/|\s|\S|\d|\D|\w|\W|[|]|[^|[a-z]|[^\s"]|[\]\\]|\]|\\|\.|.|+|*|?|^|$|(|)|\n|\t|\b|\0|\x41|\u002f|\-|{|}|é|#|%`, "|")
	texts := []string{"a", "b", "z", "A", "\"", "0", "_", "-", ",", " ", "/", "]", "\\", ".", "\n", "\t", "\v", "+", "{", "#", "%", "aab", "  "}
	flags := []string{"g", "g", "g", "", "", "gs", "y", "gm", "gu"}
	quick := 0
	for range 50_000 {
		source, flag, text, by := join(patterns, 3), flags[random.IntN(len(flags))], join(texts, 12), join(texts, 2)
		switch random.IntN(20) {
		case 0:
			text += "é"
		case 1:
			by += []string{"$&", "$$", "$", "ü"}[random.IntN(4)]
		}
		if len(flag) < 2 && flag != "y" && readSimplePattern(source) != nil {
			quick++
		}
		call := func(vm *goja.Runtime, f goja.Callable) string {
			v, err := f(nil, vm.ToValue(source), vm.ToValue(flag), vm.ToValue(text), vm.ToValue(by))
			if err != nil {
				return err.Error()
			}
			return v.String()
		}
		if got, want := call(ours, replace), call(own, ownReplace); got != want {
			t.Fatalf("%q.replace(/%s/%s, %q) is %s, goja's own is %s", text, source, flag, by, got, want)
		}
	}
	if quick < 5_000 {
		t.Errorf("only %d expressions were simple ones", quick)
	}
}

func TestReadSimplePattern(t *testing.T) {
	for source, simple := range map[string]bool{
		`"`: true, `%`: true, `\s+`: true, `[^a-z0-9]+`: true, `currentColor`: true, `\/`: true, `\.`: true, `a+`: true, `[\]\\-]`: true,
		`.`: false, `a|b`: false, `^a`: false, `\bfill`: false, `ab+`: false, `(a)`: false, `\u002f`: false, `é`: false, `[é]`: false, `a?`: false,
		`[a-\d]`: false, `\s*`: false, `(?:)`: false, `a{2}`: false, `\1`: false, `[z-a]`: false, `\s\s`: false,
	} {
		if p := readSimplePattern(source); (p != nil) != simple {
			t.Errorf("/%s/ is a simple pattern: %v", source, !simple)
		}
	}
}

// What a script changes in the language counts here too.
func TestReplaceChanged(t *testing.T) {
	for js, want := range map[string]string{
		`"a b".replace(/ /g, "$&$&")`:                                                 "a  b",
		`"a b".replace(/ /g, c => c+c)`:                                               "a  b",
		`"a b".replace(" ", "-")`:                                                     "a-b",
		`"a b".replace(/ /g)`:                                                         "aundefinedb",
		`(1.5).toString().replace(/\./g, 7)`:                                          "175",
		`String.prototype.replace.call(12, /1/, "x")`:                                 "x2",
		`{ const r = / /g; r.exec = () => null; "a b".replace(r, "-") }`:              "a b",
		`{ const r = / /g; r[Symbol.replace] = () => "mine"; "a b".replace(r, "-") }`: "mine",
		`{ class R extends RegExp { [Symbol.replace]() { return "mine" } }; "a b".replace(new R(" "), "-") }`: "mine",
		`{ const r = Object.freeze(/ /g); try { "a b".replace(r, "-") } catch (e) { e.constructor.name } }`:   "TypeError",
		`{ const own = RegExp.prototype.exec; RegExp.prototype.exec = () => null; "a b".replace(/ /g, "-") }`: "a b",
		`RegExp.prototype[Symbol.replace] = () => "mine"; "a b".replace(/ /g, "-")`:                           "mine",
	} {
		vm := newEngine4(jsmodule.FromDisk).vm
		if v, err := vm.RunString(js); err != nil || v.String() != want {
			t.Errorf("%s is %v, want %s (%v)", js, v, want, err)
		}
		if v, err := goja.New().RunString(js); err != nil || v.String() != want {
			t.Errorf("with goja's own, %s is %v, want %s (%v)", js, v, want, err)
		}
	}
}
