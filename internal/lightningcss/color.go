// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of CssColor of lightningcss 1.0.0-alpha.72 (src/values/color.rs):
// parsing (hex, names, system colours, rgb(), hsl(), hwb(), lab(), lch(),
// oklab(), oklch(), color(), relative colours, alpha(), color-mix() and
// light-dark()), printing, and the fallbacks for browsers that lack the
// syntax a colour was written in. The rules for the components are
// cssparser 0.37.0's and cssparser-color 0.5.0's.

package lightningcss

import (
	"fmt"
	"math"
	"math/bits"
)

type colorKind uint8

const (
	colorRGBA      colorKind = iota // 8 bits a channel: hex, names, rgb(), hsl(), hwb()
	colorCurrent                    // currentcolor
	colorSystem                     // a system colour keyword
	colorInSpace                    // the other spaces, and rgb(), hsl(), hwb() with a none
	colorLightDark                  // light-dark()
)

// CssColor is a CSS colour. Compare two with equal: == does not compile.
type CssColor struct {
	_           [0]func()
	Kind        colorKind
	R, G, B, A  uint8      // colorRGBA
	System      string     // colorSystem
	Space       spaceColor // colorInSpace
	Light, Dark *CssColor  // colorLightDark
}

func lightDark(light, dark CssColor) CssColor {
	return CssColor{Kind: colorLightDark, Light: &light, Dark: &dark}
}

// equal is the crate's PartialEq: a missing component is not equal to
// anything, itself included.
func (c CssColor) equal(o CssColor) bool {
	if c.Kind != o.Kind {
		return false
	}
	switch c.Kind {
	case colorRGBA:
		return c.R == o.R && c.G == o.G && c.B == o.B && c.A == o.A
	case colorSystem:
		return c.System == o.System
	case colorInSpace:
		return c.Space == o.Space
	case colorLightDark:
		return c.Light.equal(*o.Light) && c.Dark.equal(*o.Dark)
	}
	return true
}

// ---- 8-bit colours ----

// clampByte is clamp_floor_256_f32; NaN becomes 0.
func clampByte(v float32) uint8 {
	if isNaN32(v) {
		return 0
	}
	return uint8(clamp32(round32(v), 0, 255))
}

func clampUnitF32(v float32) uint8 { return clampByte(v * 255) }

func rgbaFromFloats(r, g, b, a float32) CssColor {
	return CssColor{R: clampUnitF32(r), G: clampUnitF32(g), B: clampUnitF32(b), A: clampUnitF32(a)}
}

// rgba rounds a colour to 8 bits a channel, mapping it into the sRGB gamut
// first.
func (c spaceColor) rgba() CssColor {
	if c.Space == spaceRGB {
		c = c.resolve()
		return CssColor{R: clampByte(c.C[0]), G: clampByte(c.C[1]), B: clampByte(c.C[2]), A: clampUnitF32(c.Alpha)}
	}
	c = c.to(spaceSRGB).resolve()
	return rgbaFromFloats(c.C[0], c.C[1], c.C[2], c.Alpha)
}

// css is the CssColor of a computed colour: srgb, rgb, hsl and hwb are
// stored in 8 bits a channel.
func (c spaceColor) css() CssColor {
	switch c.Space {
	case spaceRGB, spaceHSL, spaceHWB, spaceSRGB:
		return c.rgba()
	}
	return CssColor{Kind: colorInSpace, Space: c}
}

// in converts c to a colour space. ok is false for the colours that have no
// components: currentcolor, system colours and light-dark().
func (c CssColor) in(t colorSpace) (v spaceColor, ok bool) {
	switch c.Kind {
	case colorRGBA:
		v = spaceColor{spaceRGB, [3]float32{float32(c.R), float32(c.G), float32(c.B)}, float32(c.A) / 255}
	case colorInSpace:
		v = c.Space
	default:
		return v, false
	}
	return v.to(t), true
}

// withAlpha replaces the alpha of a colour. An 8-bit colour becomes a float
// one, so that later computations see the exact alpha.
func (c CssColor) withAlpha(alpha float32) CssColor {
	if c.Kind == colorRGBA {
		c.Space, _ = c.in(spaceRGB)
		c.Kind = colorInSpace
	}
	c.Space.Alpha = alpha
	return c
}

func parseHashColor(v string) (CssColor, bool) {
	hex := func(c byte) (uint8, bool) {
		switch {
		case c >= '0' && c <= '9':
			return c - '0', true
		case c >= 'a' && c <= 'f':
			return c - 'a' + 10, true
		case c >= 'A' && c <= 'F':
			return c - 'A' + 10, true
		}
		return 0, false
	}
	n := len(v)
	if n != 3 && n != 4 && n != 6 && n != 8 {
		return CssColor{}, false
	}
	d := make([]uint8, n)
	for i := 0; i < n; i++ {
		x, ok := hex(v[i])
		if !ok {
			return CssColor{}, false
		}
		d[i] = x
	}
	switch n {
	case 8:
		return CssColor{R: d[0]*16 + d[1], G: d[2]*16 + d[3], B: d[4]*16 + d[5], A: clampUnitF32(float32(d[6]*16+d[7]) / 255)}, true
	case 6:
		return CssColor{R: d[0]*16 + d[1], G: d[2]*16 + d[3], B: d[4]*16 + d[5], A: 255}, true
	case 4:
		return CssColor{R: d[0] * 17, G: d[1] * 17, B: d[2] * 17, A: clampUnitF32(float32(d[3]*17) / 255)}, true
	}
	return CssColor{R: d[0] * 17, G: d[1] * 17, B: d[2] * 17, A: 255}, true
}

// ---- parsing ----

// ParseColor is CssColor::parse.
func ParseColor(p *Parser) (CssColor, error) {
	tok, err := p.Next()
	if err != nil {
		return CssColor{}, err
	}
	switch tok.Type {
	case THash, TIDHash:
		if c, ok := parseHashColor(tok.Value); ok {
			return c, nil
		}
	case TIdent:
		l := toLower(tok.Value)
		switch l {
		case "currentcolor":
			return CssColor{Kind: colorCurrent}, nil
		case "transparent":
			return CssColor{}, nil
		}
		if rgb, ok := enumsFile().NamedColors[l]; ok {
			return CssColor{R: rgb[0], G: rgb[1], B: rgb[2], A: 255}, nil
		}
		if l := keywordIn(tok.Value); enumTable()["SystemColor"][l] {
			return CssColor{Kind: colorSystem, System: l}, nil
		}
	case TFunction:
		if f, ok := colorFunctions[toLower(tok.Value)]; ok {
			return ParseNestedBlock(p, f)
		}
	}
	return CssColor{}, errUnexpected(tok)
}

// colorFunctions are the functions parse_color_function reads; each entry
// reads the arguments.
var colorFunctions map[string]func(*Parser) (CssColor, error)

func init() {
	rgb := func(p *Parser) (CssColor, error) {
		return parseRelativeColor(p, &componentParser{allowNone: true}, spaceRGB, lightDark, parseRGBFunction)
	}
	hueFunction := func(space colorSpace, allowLegacy bool) func(*Parser) (CssColor, error) {
		return func(p *Parser) (CssColor, error) {
			return parseRelativeColor(p, &componentParser{allowNone: true}, space, lightDark, func(p *Parser, cp *componentParser) (CssColor, error) {
				c, legacy, err := cp.hueComponents(p, allowLegacy)
				if err != nil {
					return CssColor{}, err
				}
				alpha, err := cp.alpha(p, legacy)
				return cp.color(spaceColor{space, c, alpha}), err
			})
		}
	}
	// lab(), lch() and their ok versions: 100% is lBasis or cBasis.
	labFunction := func(space colorSpace, lBasis, cBasis float32) func(*Parser) (CssColor, error) {
		return func(p *Parser) (CssColor, error) {
			return parseRelativeColor(p, &componentParser{allowNone: true, likeBrowsers: p.t.all.likeBrowsers}, space, lightDark, func(p *Parser, cp *componentParser) (CssColor, error) {
				c, err := cp.labComponents(p, space, lBasis, cBasis)
				if err != nil {
					return CssColor{}, err
				}
				alpha, err := cp.alpha(p, false)
				return CssColor{Kind: colorInSpace, Space: spaceColor{space, c, alpha}}, err
			})
		}
	}
	colorFunctions = map[string]func(*Parser) (CssColor, error){
		"rgb":        rgb,
		"rgba":       rgb,
		"hsl":        hueFunction(spaceHSL, true),
		"hsla":       hueFunction(spaceHSL, true),
		"hwb":        hueFunction(spaceHWB, false),
		"lab":        labFunction(spaceLAB, 100, 125),
		"oklab":      labFunction(spaceOKLAB, 1, 0.4),
		"lch":        labFunction(spaceLCH, 100, 150),
		"oklch":      labFunction(spaceOKLCH, 1, 0.4),
		"color":      parsePredefinedColor,
		"alpha":      parseAlphaFunction,
		"color-mix":  parseColorMix,
		"light-dark": parseLightDark,
	}
}

func parseLightDark(p *Parser) (CssColor, error) {
	light, err := ParseColor(p)
	if err != nil {
		return CssColor{}, err
	}
	if err := p.ExpectComma(); err != nil {
		return CssColor{}, err
	}
	dark, err := ParseColor(p)
	if err != nil {
		return CssColor{}, err
	}
	// Inside another light-dark() only one side can apply.
	if light.Kind == colorLightDark {
		light = *light.Light
	}
	if dark.Kind == colorLightDark {
		dark = *dark.Dark
	}
	if light.equal(dark) {
		return light, nil
	}
	return lightDark(light, dark), nil
}

// componentColor is the colour of rgb(), hsl() and hwb(): 8 bits a channel
// unless a component is missing.
func componentColor(c spaceColor) CssColor {
	if isNaN32(c.C[0]) || isNaN32(c.C[1]) || isNaN32(c.C[2]) || isNaN32(c.Alpha) {
		return CssColor{Kind: colorInSpace, Space: c}
	}
	return c.rgba()
}

func parseRGBFunction(p *Parser, cp *componentParser) (CssColor, error) {
	c, legacy, err := cp.rgbComponents(p)
	if err != nil {
		return CssColor{}, err
	}
	alpha, err := cp.alpha(p, legacy)
	return cp.color(spaceColor{spaceRGB, c, alpha}), err
}

// predefinedSpaces are the names color() takes.
var predefinedSpaces = map[string]colorSpace{
	"srgb":         spaceSRGB,
	"srgb-linear":  spaceSRGBLinear,
	"display-p3":   spaceDisplayP3,
	"a98-rgb":      spaceA98,
	"prophoto-rgb": spaceProPhoto,
	"rec2020":      spaceRec2020,
	"xyz-d50":      spaceXYZd50,
	"xyz":          spaceXYZd65,
	"xyz-d65":      spaceXYZd65,
}

// parsePredefinedColor reads the arguments of color(). Components outside
// the gamut are kept: the browser maps them for the device.
func parsePredefinedColor(p *Parser) (CssColor, error) {
	var from *CssColor
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("from") }) == nil {
		c, err := ParseColor(p)
		if err != nil {
			return CssColor{}, err
		}
		from = &c
	}
	name, err := p.ExpectIdent()
	if err != nil {
		return CssColor{}, err
	}
	space, ok := predefinedSpaces[toLower(name)]
	if !ok {
		return CssColor{}, errInvalidValue
	}
	components := func(p *Parser, cp *componentParser) (CssColor, error) {
		c := spaceColor{Space: space}
		for i := range c.C {
			v, err := cp.component(p, 1)
			if err != nil {
				return CssColor{}, err
			}
			c.C[i] = v
		}
		c.Alpha, err = cp.alpha(p, false)
		return CssColor{Kind: colorInSpace, Space: c}, err
	}
	if from == nil {
		return components(p, &componentParser{allowNone: true})
	}
	return distribute(p, *from, lightDark, func(p *Parser, from CssColor) (CssColor, error) {
		origin, ok := from.in(space)
		if !ok {
			return CssColor{}, errInvalidValue
		}
		origin = origin.resolveMissing()
		return components(p, &componentParser{allowNone: true, from: &origin, likeBrowsers: p.t.all.likeBrowsers})
	})
}

// parseAlphaFunction reads the arguments of alpha(from <color> / <alpha>).
func parseAlphaFunction(p *Parser) (CssColor, error) {
	if err := p.ExpectIdentMatching("from"); err != nil {
		return CssColor{}, err
	}
	from, err := ParseColor(p)
	if err != nil {
		return CssColor{}, err
	}
	return distribute(p, from, lightDark, func(p *Parser, from CssColor) (CssColor, error) {
		if from.Kind != colorRGBA && from.Kind != colorInSpace {
			return CssColor{}, errInvalidValue
		}
		alpha := from.Space.Alpha
		if from.Kind == colorRGBA {
			alpha = float32(from.A) / 255
		}
		if p.Try(func(p *Parser) error { return p.ExpectDelim('/') }) == nil {
			// Only the alpha keyword names a channel here.
			cp := &componentParser{allowNone: true, from: &spaceColor{Space: spaceNone, Alpha: alpha}}
			v, err := cp.component(p, 1)
			if err != nil {
				return CssColor{}, err
			}
			alpha = clamp32(v, 0, 1)
		}
		return from.withAlpha(alpha), nil
	})
}

// distribute reads the rest of a relative colour once for each side of a
// light-dark() origin colour, or once for any other colour.
func distribute[T any](p *Parser, from CssColor, lightDark func(light, dark T) T, parse func(*Parser, CssColor) (T, error)) (T, error) {
	if from.Kind != colorLightDark {
		return parse(p, from)
	}
	start := p.State()
	light, err := distribute(p, *from.Light, lightDark, parse)
	if err != nil {
		return light, err
	}
	p.Reset(start)
	dark, err := distribute(p, *from.Dark, lightDark, parse)
	if err != nil {
		return dark, err
	}
	return lightDark(light, dark), nil
}

// parseRelativeColor is ComponentParser::parse_relative: it reads an optional
// origin colour (from <color>), converts it to the function's space, and
// calls parse for the components.
func parseRelativeColor[T any](p *Parser, cp *componentParser, space colorSpace, lightDark func(light, dark T) T, parse func(*Parser, *componentParser) (T, error)) (T, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("from") }) != nil {
		return parse(p, cp)
	}
	from, err := ParseColor(p)
	if err != nil {
		var zero T
		return zero, err
	}
	return distribute(p, from, lightDark, func(p *Parser, from CssColor) (T, error) {
		in := CssColor.in
		if p.t.all.likeBrowsers {
			in = CssColor.unbounded
		}
		origin, ok := in(from, space)
		if !ok {
			var zero T
			return zero, errInvalidValue
		}
		if p.t.all.likeBrowsers {
			origin = origin.resolveMissing()
		} else {
			origin = origin.resolve()
		}
		return parse(p, &componentParser{allowNone: cp.allowNone, from: &origin, likeBrowsers: p.t.all.likeBrowsers})
	})
}

// componentParser is ComponentParser: it reads the components of a colour
// function.
type componentParser struct {
	allowNone bool
	// from is the origin colour of a relative colour, in the function's
	// space: its channels can be used as keywords.
	from         *spaceColor
	likeBrowsers bool // see PlainColor
}

// channels are the channel keywords of each colour space.
var channels = map[colorSpace][3]string{
	spaceRGB:        {"r", "g", "b"},
	spaceHSL:        {"h", "s", "l"},
	spaceHWB:        {"h", "w", "b"},
	spaceLAB:        {"l", "a", "b"},
	spaceLCH:        {"l", "c", "h"},
	spaceOKLAB:      {"l", "a", "b"},
	spaceOKLCH:      {"l", "c", "h"},
	spaceSRGB:       {"r", "g", "b"},
	spaceSRGBLinear: {"r", "g", "b"},
	spaceDisplayP3:  {"r", "g", "b"},
	spaceA98:        {"r", "g", "b"},
	spaceProPhoto:   {"r", "g", "b"},
	spaceRec2020:    {"r", "g", "b"},
	spaceXYZd50:     {"x", "y", "z"},
	spaceXYZd65:     {"x", "y", "z"},
}

// channel is RelativeComponentParser::get_ident: the origin colour's channel
// that a keyword names. The hue is an angle, the others are numbers.
func (cp *componentParser) channel(ident string, allowAngle bool) *Calc {
	for i, name := range channels[cp.from.Space] {
		if !equalFold(ident, name) {
			continue
		}
		if i != cp.from.Space.hueIndex() || cp.likeBrowsers {
			return &Calc{Kind: cNumber, N: cp.from.C[i]}
		}
		if allowAngle {
			return &Calc{Kind: cValue, Val: &Num{Kind: nDim, V: cp.from.C[i], Unit: "deg"}}
		}
	}
	if equalFold(ident, "alpha") {
		return &Calc{Kind: cNumber, N: cp.from.Alpha}
	}
	return nil
}

// relative reads a channel keyword, or a math function that may use them.
// t is the type the function may also have: an angle or a percentage.
func (cp *componentParser) relative(p *Parser, t vt) (*Calc, error) {
	channel := func(ident string) *Calc { return cp.channel(ident, t == vtAngle) }
	if c, err := TryParse(p, func(p *Parser) (*Calc, error) {
		id, err := p.ExpectIdent()
		if err != nil {
			return nil, err
		}
		if c := channel(id); c != nil {
			return c, nil
		}
		return nil, errInvalidValue
	}); err == nil {
		return c, nil
	}
	c, err := calcParser{t: t, keyword: channel}.function(p)
	if err == nil && c.Kind != cValue && c.Kind != cNumber {
		err = errInvalidValue
	}
	return c, err
}

func (cp *componentParser) none(p *Parser) (float32, error) {
	if !cp.allowNone {
		return 0, errInvalidValue
	}
	return float32(math.NaN()), p.ExpectIdentMatching("none")
}

// numberOrPercentage reads one component. A missing one is the number NaN.
func (cp *componentParser) numberOrPercentage(p *Parser) (nopVal, error) {
	if cp.from != nil {
		if c, err := TryParse(p, func(p *Parser) (*Calc, error) { return cp.relative(p, vtPercentage) }); err == nil {
			if c.Kind == cValue {
				return nopVal{V: c.Val.V, Pct: true}, nil
			}
			return nopVal{V: c.N}, nil
		}
	}
	if v, err := TryParse(p, parseCSSNumber); err == nil {
		return nopVal{V: float32(v)}, nil
	}
	if n, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtPercentage) }); err == nil {
		return nopVal{V: n.V, Pct: true}, nil
	}
	v, err := cp.none(p)
	return nopVal{V: v}, err
}

// component reads one component as a number; 100% is basis.
func (cp *componentParser) component(p *Parser, basis float32) (float32, error) {
	v, err := cp.numberOrPercentage(p)
	if v.Pct {
		v.V *= basis
	}
	return v.V, err
}

// hue reads an angle or a number, in degrees.
func (cp *componentParser) hue(p *Parser) (float32, error) {
	if cp.from != nil {
		if c, err := TryParse(p, func(p *Parser) (*Calc, error) { return cp.relative(p, vtAngle) }); err == nil {
			if c.Kind == cValue {
				return angleVal{V: c.Val.V, Unit: c.Val.Unit}.toDeg(), nil
			}
			return c.N, nil
		}
	}
	if a, err := TryParse(p, func(p *Parser) (angleVal, error) { return parseAngle(p, false) }); err == nil {
		return a.toDeg(), nil
	}
	if v, err := TryParse(p, parseCSSNumber); err == nil {
		return float32(v), nil
	}
	return cp.none(p)
}

// alpha reads the optional alpha of a colour function: "/ alpha", or
// ", alpha" in the legacy syntax.
func (cp *componentParser) alpha(p *Parser, legacy bool) (float32, error) {
	usual := float32(1)
	if cp.likeBrowsers && cp.from != nil {
		usual = cp.from.Alpha
	}
	if legacy {
		if p.IsExhausted() {
			return 1, nil
		}
		if err := p.ExpectComma(); err != nil {
			return 0, err
		}
	} else if p.Try(func(p *Parser) error { return p.ExpectDelim('/') }) != nil {
		return usual, nil
	}
	v, err := cp.component(p, 1)
	return clamp32(v, 0, 1), err
}

// legacySyntax reads the comma of the legacy syntax, which neither relative
// colours nor none can use.
func (cp *componentParser) legacySyntax(p *Parser, first float32) bool {
	return cp.from == nil && !isNaN32(first) && p.Try(func(p *Parser) error { return p.ExpectComma() }) == nil
}

// rgbComponents is parse_rgb_components: r, g and b from 0 to 255.
func (cp *componentParser) rgbComponents(p *Parser) (c [3]float32, legacy bool, err error) {
	var pct bool
	for i := range c {
		if legacy && i == 2 {
			if err := p.ExpectComma(); err != nil {
				return c, legacy, err
			}
		}
		v, err := cp.numberOrPercentage(p)
		if err != nil {
			return c, legacy, err
		}
		if i == 0 {
			pct = v.Pct
			legacy = cp.legacySyntax(p, v.V)
		} else if legacy && (v.Pct != pct || isNaN32(v.V)) {
			// The legacy syntax takes three numbers or three percentages.
			return c, legacy, errInvalidValue
		}
		if v.Pct {
			v.V *= 255
		}
		if cp.isUnbounded() {
			c[i] = v.V
		} else {
			c[i] = clamp32(round32(v.V), 0, 255)
		}
	}
	return c, legacy, nil
}

// hueComponents is parse_hsl_hwb_components: a hue and two percentages.
func (cp *componentParser) hueComponents(p *Parser, allowLegacy bool) (c [3]float32, legacy bool, err error) {
	if c[0], err = cp.hue(p); err != nil {
		return c, false, err
	}
	legacy = allowLegacy && cp.legacySyntax(p, c[0])
	for i := 1; i < 3; i++ {
		if legacy && i == 2 {
			if err := p.ExpectComma(); err != nil {
				return c, legacy, err
			}
		}
		v, err := cp.component(p, 100)
		if err != nil {
			return c, legacy, err
		}
		if c[i] = clamp32(v, 0, 100); cp.isUnbounded() {
			c[i] = v
		}
	}
	if legacy && (isNaN32(c[1]) || isNaN32(c[2])) {
		return c, legacy, errInvalidValue
	}
	return c, legacy, nil
}

// labComponents reads the components of lab(), lch(), oklab() and oklch().
func (cp *componentParser) labComponents(p *Parser, space colorSpace, lBasis, cBasis float32) (c [3]float32, err error) {
	hue := space.hueIndex()
	if cp.from != nil && hue >= 0 {
		// A relative hue is normalized.
		h := mod32(cp.from.C[hue], 360)
		if h < 0 {
			h += 360
		}
		cp.from.C[hue] = h
	}
	if c[0], err = cp.component(p, lBasis); err != nil {
		return c, err
	}
	most := float32(math.MaxFloat32)
	if cp.likeBrowsers {
		most = lBasis
	}
	c[0] = clamp32(c[0], 0, most)
	if c[1], err = cp.component(p, cBasis); err != nil {
		return c, err
	}
	if hue >= 0 {
		c[1] = clamp32(c[1], 0, math.MaxFloat32)
		c[2], err = cp.hue(p)
		return c, err
	}
	c[2], err = cp.component(p, cBasis)
	return c, err
}

// hslToRGB is cssparser-color's hsl_to_rgb.
func hslToRGB(hue, saturation, lightness float32) (float32, float32, float32) {
	hueToRGB := func(m1, m2, h3 float32) float32 {
		if h3 < 0 {
			h3 += 3
		}
		if h3 > 3 {
			h3 -= 3
		}
		switch {
		case h3*2 < 1:
			return m1 + float32((m2-m1)*h3)*2
		case h3*2 < 3:
			return m2
		case h3 < 2:
			return m1 + float32((m2-m1)*(2-h3))*2
		}
		return m1
	}
	var m2 float32
	if lightness <= 0.5 {
		m2 = lightness * (saturation + 1)
	} else {
		m2 = lightness + saturation - float32(lightness*saturation)
	}
	m1 := lightness*2 - m2
	h3 := float32(hue * 3)
	return hueToRGB(m1, m2, h3+1), hueToRGB(m1, m2, h3), hueToRGB(m1, m2, h3-1)
}

// ---- color-mix() ----

// mixSpaces are the spaces color-mix() can interpolate in.
var mixSpaces = map[string]colorSpace{
	"srgb":        spaceSRGB,
	"srgb-linear": spaceSRGBLinear,
	"lab":         spaceLAB,
	"oklab":       spaceOKLAB,
	"xyz":         spaceXYZd65,
	"xyz-d50":     spaceXYZd50,
	"xyz-d65":     spaceXYZd65,
	"hsl":         spaceHSL,
	"hwb":         spaceHWB,
	"lch":         spaceLCH,
	"oklch":       spaceOKLCH,
}

var hueMethods = map[string]hueMethod{
	"shorter":    hueShorter,
	"longer":     hueLonger,
	"increasing": hueIncreasing,
	"decreasing": hueDecreasing,
	"specified":  hueSpecified,
}

// parseColorMix reads the arguments of color-mix() and mixes the colours.
func parseColorMix(p *Parser) (CssColor, error) {
	if err := p.ExpectIdentMatching("in"); err != nil {
		return CssColor{}, err
	}
	id, err := p.ExpectIdent()
	if err != nil {
		return CssColor{}, err
	}
	space, ok := mixSpaces[toLower(id)]
	if !ok {
		return CssColor{}, errInvalidValue
	}
	method := hueShorter
	if space.hueIndex() >= 0 {
		if m, err := TryParse(p, func(p *Parser) (hueMethod, error) {
			id, err := p.ExpectIdent()
			if err != nil {
				return 0, err
			}
			m, ok := hueMethods[toLower(id)]
			if !ok {
				return 0, errInvalidValue
			}
			return m, nil
		}); err == nil {
			method = m
			if err := p.ExpectIdentMatching("hue"); err != nil {
				return CssColor{}, err
			}
		}
	}
	// A side is a colour with an optional percentage before or after it.
	percentage := func(p *Parser) (float32, error) { return p.ExpectPercentage() }
	var sides [2]CssColor
	var parts [2]float32
	var given [2]bool
	for i := range sides {
		if err := p.ExpectComma(); err != nil {
			return CssColor{}, err
		}
		part, partErr := TryParse(p, percentage)
		if sides[i], err = ParseColor(p); err != nil {
			return CssColor{}, err
		}
		if partErr != nil {
			part, partErr = TryParse(p, percentage)
		}
		parts[i], given[i] = part, partErr == nil
	}
	switch {
	case !given[0] && !given[1]:
		parts = [2]float32{0.5, 0.5}
	case !given[0]:
		parts[0] = 1 - parts[1]
	case !given[1]:
		parts[1] = 1 - parts[0]
	}
	if parts[0]+parts[1] == 0 {
		return CssColor{}, errInvalidValue
	}
	mix := mixColors
	if p.t.all.likeBrowsers {
		mix = mixLikeBrowsers
	}
	mixed, ok := sides[0].mix(sides[1], parts[0], parts[1], space, method, mix)
	if !ok {
		return CssColor{}, errInvalidValue
	}
	return mixed, nil
}

// mix is CssColor::interpolate: the part p1 of c and the part p2 of o, mixed
// in the space t. ok is false for currentcolor and system colours.
func (c CssColor) mix(o CssColor, p1, p2 float32, t colorSpace, method hueMethod, mix func(a, b spaceColor, p1, p2 float32, t colorSpace, method hueMethod) CssColor) (mixed CssColor, ok bool) {
	if c.Kind == colorLightDark || o.Kind == colorLightDark {
		sides := func(c CssColor) (light, dark CssColor) {
			if c.Kind == colorLightDark {
				return *c.Light, *c.Dark
			}
			return c, c
		}
		cl, cd := sides(c)
		ol, od := sides(o)
		light, ok1 := cl.mix(ol, p1, p2, t, method, mix)
		dark, ok2 := cd.mix(od, p1, p2, t, method, mix)
		return lightDark(light, dark), ok1 && ok2
	}
	// The space a colour was written in; the 8-bit colours count as srgb.
	space := func(c CssColor) (v spaceColor, ok bool) {
		if c.Kind == colorRGBA || c.Kind == colorInSpace && c.Space.Space == spaceRGB {
			return c.in(spaceSRGB)
		}
		return c.Space, c.Kind == colorInSpace
	}
	a, ok1 := space(c)
	b, ok2 := space(o)
	if !ok1 || !ok2 {
		return CssColor{}, false
	}
	return mix(a, b, p1, p2, t, method), true
}

// ---- printing ----

func compactHex(v uint32) uint32 { return ((v & 0x0FF00000) >> 12) | ((v & 0x00000FF0) >> 4) }

func expandHex(v uint32) uint32 {
	return ((v & 0xF000) << 16) | ((v & 0xFF00) << 12) | ((v & 0x0FF0) << 8) | ((v & 0x00FF) << 4) | (v & 0x000F)
}

// WriteColor is CssColor::to_css.
func (p *Printer) WriteColor(c CssColor) {
	switch c.Kind {
	case colorCurrent:
		p.WriteString("currentColor")
	case colorSystem:
		p.WriteString(c.System)
	case colorInSpace:
		p.writeSpaceColor(c.Space)
	case colorLightDark:
		if p.Targets.ShouldCompile("LightDark", FeatLightDark) {
			p.WriteString("var(--lightningcss-light")
			p.Delim(',', false)
			p.WriteColor(*c.Light)
			p.WriteByte(')')
			p.Whitespace()
			p.WriteString("var(--lightningcss-dark")
			p.Delim(',', false)
			p.WriteColor(*c.Dark)
			p.WriteByte(')')
			return
		}
		p.WriteString("light-dark(")
		p.WriteColor(*c.Light)
		p.Delim(',', false)
		p.WriteColor(*c.Dark)
		p.WriteByte(')')
	default:
		p.writeRGBA(c)
	}
}

func (p *Printer) writeRGBA(c CssColor) {
	if c.A == 255 {
		hex := uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
		if name, ok := shortColorNames()[hex]; ok {
			p.WriteString(name)
			return
		}
		compact := compactHex(hex)
		if hex == expandHex(compact) {
			fmt.Fprintf(&p.Builder, "#%03x", compact)
		} else {
			fmt.Fprintf(&p.Builder, "#%06x", hex)
		}
		return
	}
	if p.Targets.ShouldCompile("HexAlphaColors", FeatHexAlphaColors) {
		if p.Minify && c.R == 0 && c.G == 0 && c.B == 0 && c.A == 0 {
			p.WriteString("transparent")
			return
		}
		fmt.Fprintf(&p.Builder, "rgba(%d", c.R)
		p.Delim(',', false)
		fmt.Fprintf(&p.Builder, "%d", c.G)
		p.Delim(',', false)
		fmt.Fprintf(&p.Builder, "%d", c.B)
		p.Delim(',', false)
		alpha := float32(c.A) / 255
		rounded := round32(alpha*100) / 100
		if uint8(clamp32(round32(rounded*255), 0, 255)) != c.A {
			rounded = round32(alpha*1000) / 1000
		}
		p.WriteNumber(rounded)
		p.WriteByte(')')
		return
	}
	hex := uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A)
	compact := compactHex(hex)
	if hex == expandHex(compact) {
		fmt.Fprintf(&p.Builder, "#%04x", compact)
	} else {
		fmt.Fprintf(&p.Builder, "#%08x", hex)
	}
}

// spaceNames are the names colours are printed with. xyz is shorter than
// xyz-d65 and works in more browsers.
var spaceNames = map[colorSpace]string{
	spaceLAB:        "lab(",
	spaceLCH:        "lch(",
	spaceOKLAB:      "oklab(",
	spaceOKLCH:      "oklch(",
	spaceSRGB:       "color(srgb ",
	spaceSRGBLinear: "color(srgb-linear ",
	spaceDisplayP3:  "color(display-p3 ",
	spaceA98:        "color(a98-rgb ",
	spaceProPhoto:   "color(prophoto-rgb ",
	spaceRec2020:    "color(rec2020 ",
	spaceXYZd50:     "color(xyz-d50 ",
	spaceXYZd65:     "color(xyz ",
}

func (p *Printer) writeSpaceColor(c spaceColor) {
	name, ok := spaceNames[c.Space]
	if !ok {
		p.writeRGBA(c.to(spaceRGB).rgba())
		return
	}
	p.WriteString(name)
	component := func(v float32, percentage bool) {
		switch {
		case isNaN32(v):
			p.WriteString("none")
		case percentage:
			p.WritePercentage(v)
		default:
			p.WriteNumber(v)
		}
	}
	switch c.Space {
	case spaceLAB, spaceLCH:
		component(c.C[0]/100, true)
	case spaceOKLAB, spaceOKLCH:
		component(c.C[0], true)
	default:
		component(c.C[0], false)
	}
	p.WriteByte(' ')
	component(c.C[1], false)
	p.WriteByte(' ')
	component(c.C[2], false)
	if isNaN32(c.Alpha) || abs32(c.Alpha-1) > epsilon32 {
		p.Delim('/', true)
		component(c.Alpha, false)
	}
	p.WriteByte(')')
}

// ---- fallbacks ----

// colorFallback is ColorFallbackKind: the colour syntaxes, from the oldest
// to the newest, that a value can be repeated in for browsers that lack the
// one it was written in.
type colorFallback uint8

const (
	fallbackRGB colorFallback = 1 << iota
	fallbackP3
	fallbackLAB
	fallbackOKLAB
)

// lowest is the oldest syntax of the set.
func (f colorFallback) lowest() colorFallback { return f & -f }

// highest is the newest syntax of the set.
func (f colorFallback) highest() colorFallback {
	if f == 0 {
		return 0
	}
	return 1 << (bits.Len8(uint8(f)) - 1)
}

// forRuleCopies splits the syntaxes that the token lists of @keyframes or
// @font-palette-values need: the oldest one goes in the rule, and each newer
// one in a copy of the rule. A copy in lab() is always there, because the
// oldest syntax replaces the original colour.
func (f colorFallback) forRuleCopies() (oldest colorFallback, newer []colorFallback) {
	if f == 0 {
		return 0, nil
	}
	oldest = f.lowest()
	if f&^oldest&fallbackP3 != 0 {
		newer = append(newer, fallbackP3)
	}
	if f&^oldest&fallbackLAB != 0 || oldest != fallbackLAB {
		newer = append(newer, fallbackLAB)
	}
	return oldest, newer
}

// possibleFallbacks is get_possible_fallbacks: the syntaxes the targets need
// c in, the one that replaces the original included. It is empty when they
// all support the original.
func (c CssColor) possibleFallbacks(t Targets) colorFallback {
	var f colorFallback
	switch c.Kind {
	case colorLightDark:
		return c.Light.possibleFallbacks(t) | c.Dark.possibleFallbacks(t)
	case colorInSpace:
		switch c.Space.Space {
		case spaceRGB, spaceHSL, spaceHWB:
		case spaceLAB, spaceLCH:
			if t.ShouldCompile("LabColors", FeatLabColors) {
				f = fallbackLAB | fallbackP3 | fallbackRGB
			}
		case spaceOKLAB, spaceOKLCH:
			if t.ShouldCompile("OklabColors", FeatOklabColors) {
				f = fallbackOKLAB | fallbackLAB | fallbackP3 | fallbackRGB
			}
		case spaceDisplayP3:
			if t.ShouldCompile("P3Colors", FeatP3Colors) {
				f = fallbackP3 | fallbackRGB
				break
			}
			fallthrough
		default:
			if t.ShouldCompile("ColorFunction", FeatColorFunction) {
				f = fallbackLAB | fallbackP3 | fallbackRGB
			}
		}
	}
	if f&fallbackLAB != 0 {
		if !t.ShouldCompile("LabColors", FeatLabColors) {
			f &^= fallbackP3 | fallbackRGB
		} else if t.isPartiallyCompatible("LabColors") {
			// No browser supports lab() and not display-p3.
			f &^= fallbackP3
		}
	}
	if f&fallbackP3 != 0 {
		if !t.ShouldCompile("P3Colors", FeatP3Colors) {
			f &^= fallbackRGB
		} else if f.highest() != fallbackP3 && !t.isPartiallyCompatible("P3Colors") {
			f &^= fallbackP3
		}
	}
	return f
}

// space is the colour space a fallback is written in.
func (f colorFallback) space() colorSpace {
	switch f {
	case fallbackRGB:
		return spaceSRGB
	case fallbackP3:
		return spaceDisplayP3
	}
	return spaceLAB
}

// supportsCondition is supports_condition: the @supports test for a browser
// that knows the syntax.
func (f colorFallback) supportsCondition() *SupportsCondition {
	value := "lab(0% 0 0)"
	if f == fallbackP3 {
		value = "color(display-p3 0 0 0)"
	}
	return supportsDeclaration(propertyIDFromName("color"), NewParser(value))
}

// necessaryFallbacks is get_necessary_fallbacks: the syntaxes to add before
// the declaration, whose own value takes the newest one.
func (c CssColor) necessaryFallbacks(t Targets) colorFallback {
	f := c.possibleFallbacks(t)
	return f &^ f.highest()
}

// convert is to_rgb, to_p3 or to_lab. A side of light-dark() that has no
// components (currentcolor, a system colour) stays as it is; ok is then
// false.
func (c CssColor) convert(kind colorFallback) (converted CssColor, ok bool) {
	if c.Kind == colorLightDark {
		light, ok1 := c.Light.convert(kind)
		dark, ok2 := c.Dark.convert(kind)
		return lightDark(light, dark), ok1 && ok2
	}
	if c.Kind == colorRGBA && kind == fallbackRGB {
		return c, true
	}
	v, ok := c.in(kind.space())
	if !ok {
		return c, false
	}
	return v.css(), true
}

// fallback is get_fallback: c in an older syntax. The 8-bit colours work
// everywhere and stay as they are.
func (c CssColor) fallback(kind colorFallback) CssColor {
	if c.Kind != colorRGBA {
		c, _ = c.convert(kind)
	}
	return c
}

// compatible reports whether every target supports the syntax of c.
func (c CssColor) compatible(t Targets) bool {
	switch c.Kind {
	case colorSystem:
		switch c.System {
		case "accentcolor", "accentcolortext":
			return t.IsCompatible("AccentSystemColor")
		}
	case colorLightDark:
		return t.IsCompatible("LightDark") && c.Light.compatible(t) && c.Dark.compatible(t)
	case colorInSpace:
		switch c.Space.Space {
		case spaceRGB, spaceHSL, spaceHWB:
		case spaceLAB, spaceLCH:
			return t.IsCompatible("LabColors")
		case spaceOKLAB, spaceOKLCH:
			return t.IsCompatible("OklabColors")
		case spaceDisplayP3:
			return t.IsCompatible("P3Colors")
		default:
			return t.IsCompatible("ColorFunction")
		}
	}
	return true
}

// features are the compile features that c uses.
func (c CssColor) features() Features {
	switch c.Kind {
	case colorLightDark:
		return FeatLightDark | c.Light.features() | c.Dark.features()
	case colorInSpace:
		switch c.Space.Space {
		case spaceRGB, spaceHSL, spaceHWB:
			return FeatSpaceSeparatedColorNotation
		case spaceLAB, spaceLCH:
			return FeatLabColors
		case spaceOKLAB, spaceOKLCH:
			return FeatOklabColors
		case spaceDisplayP3:
			return FeatColorFunction | FeatP3Colors
		}
		return FeatColorFunction
	}
	return 0
}

// SRGB returns red, green, blue and alpha, from 0 to 1. A colour that sRGB doesn't have is below 0
// or above 1 somewhere. ok is false for one that goes by something else: currentcolor,
// light-dark() and the colours of the system.
func (c CssColor) SRGB() (rgba [4]float64, ok bool) {
	v, ok := c.in(spaceSRGB)
	if !ok {
		return rgba, false
	}
	v = v.resolveMissing()
	for i, one := range append(v.C[:], v.Alpha) {
		rgba[i] = float64(one)
	}
	return rgba, true
}
