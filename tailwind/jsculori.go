package tailwind

// The functions of the package culori that daisyUI 4 calls for each colour of its themes.
// Read from its own file they take a second, for the hundreds of colours that there are.
// The file is loaded like any other, and does all that the functions here don't know: other
// arguments, colours with an alpha, and mistakes.

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"path/filepath"

	"github.com/gav4you/go4wind/internal/culori"
)

// culoriFile is the SHA-256 of bundled/culori.cjs in culori 3.3.0, the last version that
// daisyUI 4 can have. It loads it as culori/require.
const culoriFile = "4a942b4f5ba1d322627917bf45de121da2697b20d822b8893c109c1a8c75ec8c"

// isCulori reports whether the file m is that one. src is its text.
func (m *jsModule) isCulori(src []byte) bool {
	if filepath.Base(m.path) != "culori.cjs" {
		return false
	}
	sum := sha256.Sum256(src)
	return hex.EncodeToString(sum[:]) == culoriFile
}

// culoriInGo gives the functions of that file to the package culori.
func (m *jsModule) culoriInGo() {
	set := func(name string, f func(c *jsCall) (any, bool)) *jsFunc {
		own := m.scope.get(name).value.(*jsFunc)
		own.inGo = f
		return own
	}

	oklch := set("oklch", func(c *jsCall) (any, bool) {
		color, ok := culoriArgument(c.arg(0))
		if !ok {
			return nil, false
		}
		lch := color.OKLCH()
		return culoriObject(lch), culoriIsFinite(lch)
	})
	// This brings a colour into the gamut of OKLCH. That has none, so nothing changes.
	set("toGamut", func(c *jsCall) (any, bool) { return oklch, len(c.args) == 1 && c.args[0] == "oklch" })
	set("contrast", func(c *jsCall) (any, bool) {
		a, ok := culoriArgument(c.arg(0))
		b, ok2 := culoriArgument(c.arg(1))
		contrast := culori.Contrast(a.Luminance(), b.Luminance())
		return contrast, ok && ok2 && isFinite(contrast)
	})
	var interpolate *jsFunc
	interpolate = set("interpolate", func(c *jsCall) (any, bool) {
		colors, _ := listOf(c.arg(0))
		if len(colors) != 2 || len(c.args) != 2 || c.args[1] != "oklch" {
			return nil, false
		}
		from, ok := culoriArgument(colors[0])
		to, ok2 := culoriArgument(colors[1])
		a, b := from.OKLCH(), to.OKLCH()
		return &jsNative{partly: true, call: func(at *jsCall) any {
			if t, _ := at.arg(0).(float64); 0 < t && t <= 1 {
				return culoriObject(a.Toward(b, t))
			}
			own := *interpolate
			own.inGo = nil
			return c.m.call(at.at, c.m.call(c.at, &own, []any{&jsList{items: colors}, "oklch"}), at.args)
		}}, ok && ok2 && culoriIsFinite(a) && culoriIsFinite(b)
	})
}

// culoriArgument reads a colour that culori gets. ok is false if culori itself has to look
// at it: it is no text, not valid, or has an alpha or "none".
func culoriArgument(v any) (c culori.Color, ok bool) {
	s, isText := v.(string)
	if isText {
		c, ok = culori.Parse3(s)
	}
	return c, ok && !c.HasAlpha && c.Ch[0] == c.Ch[0] && c.Ch[1] == c.Ch[1] && c.Ch[2] == c.Ch[2]
}

// culoriObject is an OKLCH colour as culori has it.
func culoriObject(c culori.Channels) *Obj {
	o := ownObj("mode", "oklch", "l", c[0], "c", c[1])
	if c[2] == c[2] {
		o.Set("h", c[2])
	}
	return o
}

// culoriIsFinite is for an OKLCH colour, whose hue can be missing. culori counts with larger
// numbers too, and then a channel that is NaN is not the same as a missing one.
func culoriIsFinite(c culori.Channels) bool {
	return isFinite(c[0]) && isFinite(c[1]) && !math.IsInf(c[2], 0)
}

func isFinite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
