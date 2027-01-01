package lightningcss

import (
	"math"
	"strings"
)

// PlainColor returns a color without the functions that work one out, such as color-mix() or
// oklch(from #3f3cbb l c h / 50%): as #rrggbb, or in the notation of its color space. ok is false for
// what is no color, or one that only a browser knows, such as currentcolor.
//
// It is the color that a browser shows. Lightning CSS, which the rest of this package does the same
// as, works some of them out in another way. It follows an older draft for a color that is mixed
// with black, brings each one into what sRGB has before it goes on with it, and forgets the alpha
// of the color that another one is made from.
func PlainColor(value string) (plain string, ok bool) {
	parser := NewParser(value)
	parser.t.all.likeBrowsers = true
	c, err := ParseEntirely(parser, ParseColor)
	if err != nil || c.Kind != colorRGBA && c.Kind != colorInSpace {
		return "", false
	}
	p := &Printer{}
	p.WriteColor(c)
	return p.String(), true
}

// isUnbounded says that r, g and b can be less than 0 and more than 255, because they come from
// another color.
func (cp *componentParser) isUnbounded() bool { return cp.likeBrowsers && cp.from != nil }

// color is componentColor for a color that may be made from another one.
func (cp *componentParser) color(c spaceColor) CssColor {
	if cp.isUnbounded() {
		return CssColor{Kind: colorInSpace, Space: c.unbounded(spaceSRGB)}
	}
	return componentColor(c)
}

// parts are what the three numbers of a color space say. Two that say the same go together: a hue
// that is none stays that when the color gets into another space.
var parts = map[colorSpace]string{
	spaceHSL: "hcl", spaceHWB: "h--", spaceLAB: "lAB", spaceOKLAB: "lAB", spaceLCH: "lch", spaceOKLCH: "lch",
	spaceSRGB: "rgb", spaceSRGBLinear: "rgb", spaceDisplayP3: "rgb", spaceA98: "rgb", spaceProPhoto: "rgb", spaceRec2020: "rgb",
	spaceXYZd50: "rgb", spaceXYZd65: "rgb",
}

// mixLikeBrowsers is mixColors as in https://drafts.csswg.org/css-color-5/#color-mix-result.
func mixLikeBrowsers(a, b spaceColor, p1, p2 float32, t colorSpace, method hueMethod) CssColor {
	nan := float32(math.NaN())
	convert := func(c spaceColor) spaceColor {
		if c.Space == t {
			return c
		}
		is := c.unbounded(t)
		// A gray has no hue
		var isGray bool
		switch t {
		case spaceHSL:
			isGray = is.C[1] < 0.001
		case spaceHWB:
			isGray = is.C[1]+is.C[2] > 99.999
		case spaceLCH:
			isGray = is.C[1] < 0.0015
		case spaceOKLCH:
			isGray = is.C[1] < 0.000004
		}
		if isGray {
			is.C[t.hueIndex()] = nan
		}
		for i, part := range parts[c.Space] {
			if at := strings.IndexRune(parts[t], part); at >= 0 && part != '-' && isNaN32(c.C[i]) {
				is.C[at] = nan
			}
		}
		if isNaN32(c.Alpha) {
			is.Alpha = nan
		}
		return is
	}
	a, b = convert(a), convert(b)
	a.fillMissing(b)
	b.fillMissing(a)
	if hue := t.hueIndex(); method == hueLonger && a.C[hue] == b.C[hue] { // once around
		b.C[hue] += 360
		method = hueSpecified
	}
	mixed := interpolate(a, b, p1, p2, t, method)
	if t == spaceHSL || t == spaceHWB {
		mixed = mixed.unbounded(spaceSRGB)
	}
	return CssColor{Kind: colorInSpace, Space: mixed}
}

// unbounded is in with that of spaceColor.
func (c CssColor) unbounded(t colorSpace) (v spaceColor, ok bool) {
	if c.Kind == colorInSpace {
		return c.Space.unbounded(t), true
	}
	return c.in(t)
}

// unbounded is to for the colors that sRGB doesn't have too, which hsl() and hwb() can hold as well.
func (c spaceColor) unbounded(t colorSpace) spaceColor {
	if c.Space == t || t != spaceHSL && t != spaceHWB {
		return c.to(t)
	}
	c = c.to(spaceSRGB).resolveMissing()
	if t == spaceHWB {
		return spaceColor{t, srgbToHWB(c.C), c.Alpha}
	}
	v := srgbToHSL(c.C)
	if v[1] < 0 {
		v[0], v[1] = mod32(v[0]+180, 360), -v[1]
	}
	return spaceColor{t, v, c.Alpha}
}
