// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of value types of lightningcss 1.0.0-alpha.72 (src/values/:
// color.rs, length.rs, angle.rs, time.rs, resolution.rs, percentage.rs) and
// the colour parsing of cssparser 0.37.0 / cssparser-color 0.5.0. Only the
// colour syntaxes Tailwind and its plugins write are parsed (hex, names,
// transparent, currentcolor, rgb(), rgba(), hsl(), hsla()); others stay
// tokens.

package lightningcss

import (
	"fmt"
	"math"
	"strings"
)

// ---- numbers ----

func round32(v float32) float32 { return float32(math.Round(float64(v))) }

func fract32(v float32) float32 { return v - float32(math.Trunc(float64(v))) }

func clamp32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// WritePercentage is Percentage::to_css (v is the unit value: 0.5 = 50%).
func (p *Printer) WritePercentage(v float32) {
	x := v * 100
	t := Token{Type: TPercentage, Num: v, HasSign: v < 0}
	if fract32(x) == 0 {
		t.HasInt, t.IntValue = true, f32ToI32(x)
	}
	if v != 0 && v < 0.01 && v > -0.01 {
		var s strings.Builder
		writeToken(&s, t)
		str := s.String()
		if v < 0 {
			p.WriteByte('-')
			p.WriteString(strings.TrimPrefix(str, "-0"))
		} else {
			p.WriteString(strings.TrimLeft(str, "0"))
		}
		return
	}
	writeToken(&p.Builder, t)
}

// ---- dimensions ----

var lengthUnits = map[string]bool{}

func init() {
	for _, u := range strings.Fields("px in cm mm q pt pc em rem ex rex ch rch cap rcap ic ric lh rlh vw lvw svw dvw cqw vh lvh svh dvh cqh vi svi lvi dvi cqi vb svb lvb dvb cqb vmin svmin lvmin dvmin cqmin vmax svmax lvmax dvmax cqmax") {
		lengthUnits[u] = true
	}
}

// dimKind classifies a dimension token the way TokenList::parse_into does.
type dimKind uint8

const (
	dimOther dimKind = iota
	dimLength
	dimAngle
	dimTime
	dimResolution
)

func classifyDimension(unit string) (dimKind, string) {
	u := strings.ToLower(unit)
	switch {
	case lengthUnits[u]:
		return dimLength, u
	case u == "deg" || u == "grad" || u == "turn" || u == "rad":
		return dimAngle, u
	case u == "s" || u == "ms":
		return dimTime, u
	case u == "dpi" || u == "dpcm" || u == "dppx" || u == "x":
		if u == "x" {
			u = "dppx"
		}
		return dimResolution, u
	}
	return dimOther, unit
}

// WriteAngle is Angle::to_css.
func (p *Printer) WriteAngle(v float32, unit string) {
	if unit == "rad" {
		deg := v * 180 / math.Pi
		if fract32(round32(deg*100000)) == 0 {
			v, unit = deg, "deg"
		}
	}
	if v == 0 {
		v = 0
	}
	p.WriteDimension(v, unit)
}

// WriteTime is Time::to_css.
func (p *Printer) WriteTime(v float32, unit string) {
	if unit == "s" {
		if v > 0 && v < 0.1 {
			p.WriteNumber(v * 1000)
			p.WriteString("ms")
		} else {
			p.WriteNumber(v)
			p.WriteString("s")
		}
		return
	}
	if v == 0 || v >= 100 {
		p.WriteNumber(v / 1000)
		p.WriteString("s")
	} else {
		p.WriteNumber(v)
		p.WriteString("ms")
	}
}

// WriteResolution is Resolution::to_css.
func (p *Printer) WriteResolution(v float32, unit string) {
	if unit == "dppx" && p.Targets.IsCompatible("XResolutionUnit") {
		unit = "x"
	}
	p.WriteDimension(v, unit)
}

// ---- colours ----

type colorKind uint8

const (
	colorRGBA colorKind = iota
	colorCurrent
	colorSystem
)

// systemColors are SystemColor's keywords (#[css(case = lower)]).
var systemColors = map[string]bool{}

func init() {
	for _, c := range strings.Fields("AccentColor AccentColorText ActiveText ButtonBorder ButtonFace ButtonText Canvas CanvasText Field FieldText GrayText Highlight HighlightText LinkText Mark MarkText SelectedItem SelectedItemText VisitedText ActiveBorder ActiveCaption AppWorkspace Background ButtonHighlight ButtonShadow CaptionText InactiveBorder InactiveCaption InactiveCaptionText InfoBackground InfoText Menu MenuText Scrollbar ThreeDDarkShadow ThreeDFace ThreeDHighlight ThreeDLightShadow ThreeDShadow Window WindowFrame WindowText") {
		systemColors[strings.ToLower(c)] = true
	}
}

// CssColor is the subset of lightningcss's CssColor that Tailwind needs.
type CssColor struct {
	Kind       colorKind
	R, G, B, A uint8
	System     string
}

func clampUnitF32(v float32) uint8 {
	return uint8(clamp32(round32(v*255), 0, 255))
}

func rgbaFromFloats(r, g, b, a float32) CssColor {
	return CssColor{R: clampUnitF32(r), G: clampUnitF32(g), B: clampUnitF32(b), A: clampUnitF32(a)}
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

// ParseColor is CssColor::parse for the supported syntaxes.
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
		l := strings.ToLower(tok.Value)
		switch l {
		case "currentcolor":
			return CssColor{Kind: colorCurrent}, nil
		case "transparent":
			return CssColor{}, nil
		}
		if rgb, ok := namedColors[l]; ok {
			return CssColor{R: rgb[0], G: rgb[1], B: rgb[2], A: 255}, nil
		}
		if systemColors[l] {
			return CssColor{Kind: colorSystem, System: l}, nil
		}
	case TFunction:
		switch strings.ToLower(tok.Value) {
		case "rgb", "rgba":
			return ParseNestedBlock(p, parseRGBFunction)
		case "hsl", "hsla":
			return ParseNestedBlock(p, parseHSLFunction)
		}
	}
	return CssColor{}, errUnexpected(tok)
}

// numOrPct reads a number or percentage component (no calc(), no none).
func numOrPct(p *Parser) (v float32, isPct bool, err error) {
	tok, err := p.Next()
	if err != nil {
		return 0, false, err
	}
	switch tok.Type {
	case TNumber:
		return tok.Num, false, nil
	case TPercentage:
		return tok.Num, true, nil
	}
	return 0, false, errUnexpected(tok)
}

func parseRGBComponents(p *Parser) (r, g, b float32, legacy bool, err error) {
	red, pct, err := numOrPct(p)
	if err != nil {
		return
	}
	legacy = p.Try(func(p *Parser) error { return p.ExpectComma() }) == nil
	comp := func(v float32, isPct bool) float32 {
		if isPct {
			return clamp32(round32(v*255), 0, 255)
		}
		return clamp32(round32(v), 0, 255)
	}
	if legacy {
		r = comp(red, pct)
		var gv, bv float32
		var gp, bp bool
		if gv, gp, err = numOrPct(p); err != nil || gp != pct {
			return 0, 0, 0, false, errInvalidValue
		}
		if err = p.ExpectComma(); err != nil {
			return
		}
		if bv, bp, err = numOrPct(p); err != nil || bp != pct {
			return 0, 0, 0, false, errInvalidValue
		}
		return r, comp(gv, gp), comp(bv, bp), true, nil
	}
	r = comp(red, pct)
	gv, gp, err := numOrPct(p)
	if err != nil {
		return
	}
	bv, bp, err := numOrPct(p)
	if err != nil {
		return
	}
	return r, comp(gv, gp), comp(bv, bp), false, nil
}

func parseAlpha(p *Parser, legacy bool) (float32, error) {
	if legacy {
		if p.IsExhausted() {
			return 1, nil
		}
		if err := p.ExpectComma(); err != nil {
			return 0, err
		}
	} else if p.Try(func(p *Parser) error { return p.ExpectDelim('/') }) != nil {
		return 1, nil
	}
	v, _, err := numOrPct(p)
	if err != nil {
		return 0, err
	}
	return clamp32(v, 0, 1), nil
}

func parseRGBFunction(p *Parser) (CssColor, error) {
	r, g, b, legacy, err := parseRGBComponents(p)
	if err != nil {
		return CssColor{}, err
	}
	a, err := parseAlpha(p, legacy)
	if err != nil {
		return CssColor{}, err
	}
	if legacy {
		return CssColor{R: uint8(r), G: uint8(g), B: uint8(b), A: clampUnitF32(a)}, nil
	}
	return rgbaFromFloats(r/255, g/255, b/255, a), nil
}

// angleOrNumber reads a hue: a number or an angle, in degrees.
func angleOrNumber(p *Parser) (float32, error) {
	tok, err := p.Next()
	if err != nil {
		return 0, err
	}
	switch tok.Type {
	case TNumber:
		return tok.Num, nil
	case TDimension:
		switch strings.ToLower(tok.Unit) {
		case "deg":
			return tok.Num, nil
		case "grad":
			return tok.Num * 180 / 200, nil
		case "turn":
			return tok.Num * 360, nil
		case "rad":
			return tok.Num * 180 / math.Pi, nil
		}
	}
	return 0, errUnexpected(tok)
}

func parseHSLComponents(p *Parser, allowLegacy bool) (h, s, l float32, legacy bool, err error) {
	if h, err = angleOrNumber(p); err != nil {
		return
	}
	legacy = allowLegacy && p.Try(func(p *Parser) error { return p.ExpectComma() }) == nil
	pctBasis := func() (float32, error) {
		v, isPct, err := numOrPct(p)
		if err != nil {
			return 0, err
		}
		if isPct {
			v *= 100
		}
		return clamp32(v, 0, 100), nil
	}
	if s, err = pctBasis(); err != nil {
		return
	}
	if legacy {
		if err = p.ExpectComma(); err != nil {
			return
		}
	}
	l, err = pctBasis()
	return
}

func parseHSLFunction(p *Parser) (CssColor, error) {
	h, s, l, legacy, err := parseHSLComponents(p, true)
	if err != nil {
		return CssColor{}, err
	}
	a, err := parseAlpha(p, legacy)
	if err != nil {
		return CssColor{}, err
	}
	return hslToRGBA(h, s, l, a), nil
}

func hslToRGBA(h, s, l, a float32) CssColor {
	hue := (h - 360*float32(math.Floor(float64(h/360)))) / 360
	r, g, b := hslToRGB(hue, s/100, l/100)
	return rgbaFromFloats(r, g, b, a)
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
			return m1 + (m2-m1)*h3*2
		case h3*2 < 3:
			return m2
		case h3 < 2:
			return m1 + (m2-m1)*(2-h3)*2
		}
		return m1
	}
	var m2 float32
	if lightness <= 0.5 {
		m2 = lightness * (saturation + 1)
	} else {
		m2 = lightness + saturation - lightness*saturation
	}
	m1 := lightness*2 - m2
	h3 := hue * 3
	return hueToRGB(m1, m2, h3+1), hueToRGB(m1, m2, h3), hueToRGB(m1, m2, h3-1)
}

func compactHex(v uint32) uint32 { return ((v & 0x0FF00000) >> 12) | ((v & 0x00000FF0) >> 4) }

func expandHex(v uint32) uint32 {
	return ((v & 0xF000) << 16) | ((v & 0xFF00) << 12) | ((v & 0x0FF0) << 8) | ((v & 0x00FF) << 4) | (v & 0x000F)
}

// WriteColor is CssColor::to_css.
func (p *Printer) WriteColor(c CssColor) {
	if c.Kind == colorCurrent {
		p.WriteString("currentColor")
		return
	}
	if c.Kind == colorSystem {
		p.WriteString(c.System)
		return
	}
	if c.A == 255 {
		hex := uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
		if name, ok := shortColorNames[hex]; ok {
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
