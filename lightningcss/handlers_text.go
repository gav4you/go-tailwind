// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of the text-decoration and text-emphasis parts of lightningcss
// 1.0.0-alpha.72's src/properties/text.rs (TextDecorationHandler).

package lightningcss

import "strings"

const (
	tdUnderline = 1 << iota
	tdOverline
	tdLineThrough
	tdBlink
	tdSpellingError
	tdGrammarError
)

type textDecorationLine uint8

func (l textDecorationLine) ToCSS(p *Printer) {
	switch {
	case l == 0:
		p.WriteString("none")
		return
	case l&tdSpellingError != 0:
		p.WriteString("spelling-error")
		return
	case l&tdGrammarError != 0:
		p.WriteString("grammar-error")
		return
	}
	sp := false
	for _, x := range []struct {
		f textDecorationLine
		s string
	}{{tdUnderline, "underline"}, {tdOverline, "overline"}, {tdLineThrough, "line-through"}, {tdBlink, "blink"}} {
		if l&x.f != 0 {
			if sp {
				p.WriteByte(' ')
			}
			p.WriteString(x.s)
			sp = true
		}
	}
}

func parseTextDecorationLine(p *Parser) (textDecorationLine, error) {
	var v textDecorationLine
	any := false
	for {
		f, err := TryParse(p, func(p *Parser) (textDecorationLine, error) {
			id, err := p.ExpectIdent()
			if err != nil {
				return 0, err
			}
			switch strings.ToLower(id) {
			case "none":
				if v == 0 {
					return 0, nil
				}
			case "underline":
				return tdUnderline, nil
			case "overline":
				return tdOverline, nil
			case "line-through":
				return tdLineThrough, nil
			case "blink":
				return tdBlink, nil
			case "spelling-error":
				if v == 0 {
					return tdSpellingError, nil
				}
			case "grammar-error":
				if v == 0 {
					return tdGrammarError, nil
				}
			}
			return 0, errInvalidValue
		})
		if err != nil {
			break
		}
		v |= f
		any = true
	}
	if !any {
		return 0, errInvalidValue
	}
	return v, nil
}

// emProductCalc is calc(Calc::Product(p, 1em)) as calc.rs prints it.
type emProductCalc float32

func (c emProductCalc) ToCSS(p *Printer) {
	num := float32(c)
	p.WriteString("calc(")
	if num < 1 && num > -1 {
		p.WriteString("1em")
		p.Delim('/', true)
		p.WriteNumber(1 / num)
	} else {
		p.WriteNumber(num)
		p.Delim('*', true)
		p.WriteString("1em")
	}
	p.WriteByte(')')
}

// textDecorationThickness: auto | from-font | <length-percentage>.
func parseTextDecorationThickness(p *Parser) (Value, error) {
	if w, err := TryParse(p, func(p *Parser) (string, error) { return expectOneOf(p, "auto", "from-font") }); err == nil {
		return kwVal(w), nil
	}
	n, err := parseNum(p, vtLengthPct)
	return numVal{N: n}, err
}

type textDecorationVal struct {
	Line      textDecorationLine
	Thickness Value
	Style     string
	Color     CssColor
}

func (d textDecorationVal) ToCSS(p *Printer) {
	d.Line.ToCSS(p)
	if d.Line == 0 {
		return
	}
	if !valuesEqual(d.Thickness, kwVal("auto")) {
		p.WriteByte(' ')
		d.Thickness.ToCSS(p)
	}
	if d.Style != "solid" {
		p.WriteByte(' ')
		p.WriteString(d.Style)
	}
	if d.Color.Kind != colorCurrent {
		p.WriteByte(' ')
		p.WriteColor(d.Color)
	}
}

func (d textDecorationVal) necessaryFallbacks(t Targets) colorFallback {
	return d.Color.necessaryFallbacks(t)
}

func (d textDecorationVal) fallback(kind colorFallback) Value {
	d.Color = d.Color.fallback(kind)
	return d
}

func parseTextDecoration(p *Parser) (textDecorationVal, error) {
	d := textDecorationVal{Thickness: kwVal("auto"), Style: "solid", Color: CssColor{Kind: colorCurrent}}
	var hasLine, hasThick, hasStyle, hasColor bool
	for {
		if !hasLine {
			if v, err := TryParse(p, parseTextDecorationLine); err == nil {
				d.Line, hasLine = v, true
				continue
			}
		}
		if !hasThick {
			if v, err := TryParse(p, parseTextDecorationThickness); err == nil {
				d.Thickness, hasThick = v, true
				continue
			}
		}
		if !hasStyle {
			if v, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "TextDecorationStyle") }); err == nil {
				d.Style, hasStyle = v, true
				continue
			}
		}
		if !hasColor {
			if v, err := TryParse(p, ParseColor); err == nil {
				d.Color, hasColor = v, true
				continue
			}
		}
		break
	}
	return d, nil
}

// ---- handler ----

type tdSlot struct {
	v   Value
	vp  VendorPrefix
	set bool
}

type textHandler struct {
	line, style, color      tdSlot
	thickness               Value
	emStyle, emColor, emPos tdSlot
	hasAny                  bool
}

func isTextDecorationProp(n string) bool {
	switch n {
	case "text-decoration", "text-decoration-line", "text-decoration-style", "text-decoration-color", "text-decoration-thickness":
		return true
	}
	return false
}

func isTextEmphasisProp(n string) bool {
	switch n {
	case "text-emphasis", "text-emphasis-style", "text-emphasis-color", "text-emphasis-position":
		return true
	}
	return false
}

func (h *textHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if !isTextDecorationProp(name) && !isTextEmphasisProp(name) {
		return false
	}
	if pr.Unparsed {
		h.finalize(dest, ctx)
		np := *pr
		if np.ID.Info != nil && np.ID.Info.Prefixed {
			vp := np.ID.Prefix
			if vp == 0 {
				vp = PrefixNone
			}
			feature := "TextDecoration"
			if isTextEmphasisProp(name) {
				feature = "TextEmphasis"
			}
			np.ID.Prefix = ctx.targets.Prefixes(vp, feature)
		}
		*dest = append(*dest, ctx.addUnparsedFallbacks(np))
		return true
	}
	if pr.Value == nil {
		return false
	}
	vp := pr.ID.Prefix
	maybeFlush := func(s *tdSlot, v Value) {
		if s.set && !valuesEqual(s.v, v) && !s.vp.Contains(vp) {
			h.finalize(dest, ctx)
		}
	}
	property := func(s *tdSlot, v Value) {
		maybeFlush(s, v)
		if s.set {
			s.v = v
			s.vp |= vp
		} else {
			*s = tdSlot{v, vp, true}
			h.hasAny = true
		}
	}
	switch name {
	case "text-decoration-line":
		property(&h.line, pr.Value)
	case "text-decoration-style":
		property(&h.style, pr.Value)
	case "text-decoration-color":
		property(&h.color, pr.Value)
	case "text-decoration-thickness":
		h.thickness, h.hasAny = pr.Value, true
	case "text-decoration":
		d := pr.Value.(textDecorationVal)
		lv, sv, cv := Value(d.Line), Value(kwVal(d.Style)), Value(colorVal{d.Color})
		maybeFlush(&h.line, lv)
		maybeFlush(&h.style, sv)
		maybeFlush(&h.color, cv)
		property(&h.line, lv)
		h.thickness = d.Thickness
		property(&h.style, sv)
		property(&h.color, cv)
	case "text-emphasis-style":
		property(&h.emStyle, pr.Value)
	case "text-emphasis-color":
		property(&h.emColor, pr.Value)
	case "text-emphasis-position":
		property(&h.emPos, pr.Value)
	case "text-emphasis":
		e := pr.Value.(textEmphasisVal)
		maybeFlush(&h.emStyle, e.Style)
		maybeFlush(&h.emColor, e.Color)
		property(&h.emStyle, e.Style)
		property(&h.emColor, e.Color)
	}
	return true
}

func (h *textHandler) finalize(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	line, style, color, thickness := h.line, h.style, h.color, h.thickness
	h.line, h.style, h.color, h.thickness = tdSlot{}, tdSlot{}, tdSlot{}, nil
	emStyle, emColor, emPos := h.emStyle, h.emColor, h.emPos
	h.emStyle, h.emColor, h.emPos = tdSlot{}, tdSlot{}, tdSlot{}
	push := func(name string, v Value, prefix VendorPrefix) {
		pr := newPrefixedProp(name, v, prefix)
		// Browsers with the prefixed property know no newer colours.
		if prefix.Contains(PrefixNone) {
			pr.Value = appendFallbacks(dest, pr.ID, v, ctx.targets)
		}
		*dest = append(*dest, pr)
	}
	if line.set && thickness != nil && style.set && color.set {
		// Upstream uses the union here (line_vp | style_vp | color_vp).
		inter := line.vp | style.vp | color.vp
		if inter != 0 {
			prefix := inter
			supportsThickness := ctx.targets.IsCompatible("TextDecorationThicknessShorthand")
			d := textDecorationVal{Line: line.v.(textDecorationLine), Thickness: kwVal("auto"),
				Style: string(style.v.(kwVal)), Color: color.v.(colorVal).C}
			if supportsThickness {
				d.Thickness = thickness
			}
			if prefix.Contains(PrefixNone) && (d.Style != "solid" || d.Color.Kind != colorCurrent) {
				prefix = ctx.targets.Prefixes(PrefixNone, "TextDecoration")
			}
			push("text-decoration", d, prefix)
			line.vp &^= inter
			style.vp &^= inter
			color.vp &^= inter
			if supportsThickness || valuesEqual(thickness, kwVal("auto")) {
				thickness = nil
			}
		}
	}
	for _, x := range []struct {
		n, f string
		s    tdSlot
	}{{"text-decoration-line", "TextDecorationLine", line}, {"text-decoration-style", "TextDecorationStyle", style},
		{"text-decoration-color", "TextDecorationColor", color}} {
		if x.s.set && x.s.vp != 0 {
			push(x.n, x.s.v, ctx.targets.Prefixes(x.s.vp, x.f))
		}
	}
	if thickness != nil {
		// Percentages in text-decoration-thickness are based on 1em; when
		// the targets lack them, they become calc(<p> * 1em).
		if n, ok := thickness.(numVal); ok && n.N.Kind == nPct && ctx.targets.ShouldCompile("TextDecorationThicknessPercent", FeatTextDecorationThicknessPercent) {
			thickness = emProductCalc(n.N.V)
		}
		*dest = append(*dest, newProp("text-decoration-thickness", thickness))
	}
	if emStyle.set && emColor.set {
		if inter := emStyle.vp | emColor.vp; inter != 0 {
			push("text-emphasis", textEmphasisVal{emStyle.v, emColor.v}, ctx.targets.Prefixes(inter, "TextEmphasis"))
			emStyle.vp &^= inter
			emColor.vp &^= inter
		}
	}
	if emStyle.set && emStyle.vp != 0 {
		push("text-emphasis-style", emStyle.v, ctx.targets.Prefixes(emStyle.vp, "TextEmphasisStyle"))
	}
	if emColor.set && emColor.vp != 0 {
		push("text-emphasis-color", emColor.v, ctx.targets.Prefixes(emColor.vp, "TextEmphasisColor"))
	}
	if emPos.set && emPos.vp != 0 {
		prefix := ctx.targets.Prefixes(emPos.vp, "TextEmphasisPosition")
		// The prefixed version does not support the horizontal keyword.
		if emPos.v.(textEmphasisPos).Horizontal != "right" {
			prefix = PrefixNone
		}
		push("text-emphasis-position", emPos.v, prefix)
	}
}

// ---- text-emphasis ----

// textEmphasisStyle is TextEmphasisStyle: none, a string, or a fill mode
// and an optional shape.
type textEmphasisStyle struct {
	Kind        string // none, string, keyword
	S           string
	Fill, Shape string
}

func (v textEmphasisStyle) ToCSS(p *Printer) {
	switch v.Kind {
	case "none":
		p.WriteString("none")
	case "string":
		serializeString(&p.Builder, v.S)
	default:
		sp := false
		if v.Fill != "filled" || v.Shape == "" {
			p.WriteString(v.Fill)
			sp = true
		}
		if v.Shape != "" {
			if sp {
				p.WriteByte(' ')
			}
			p.WriteString(v.Shape)
		}
	}
}

func parseTextEmphasisStyle(p *Parser) (textEmphasisStyle, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return textEmphasisStyle{Kind: "none"}, nil
	}
	if s, err := TryParse(p, func(p *Parser) (string, error) { return p.ExpectString() }); err == nil {
		return textEmphasisStyle{Kind: "string", S: s}, nil
	}
	shape := func() string {
		s, _ := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "TextEmphasisShape") })
		return s
	}
	sh := shape()
	fill, _ := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "TextEmphasisFillMode") })
	if sh == "" {
		sh = shape()
	}
	if sh == "" && fill == "" {
		return textEmphasisStyle{}, errInvalidValue
	}
	if fill == "" {
		fill = "filled"
	}
	return textEmphasisStyle{Kind: "keyword", Fill: fill, Shape: sh}, nil
}

// textEmphasisVal is the text-emphasis shorthand.
type textEmphasisVal struct{ Style, Color Value }

func (v textEmphasisVal) ToCSS(p *Printer) {
	v.Style.ToCSS(p)
	if v.Style.(textEmphasisStyle).Kind != "none" && v.Color.(colorVal).C.Kind != colorCurrent {
		p.WriteByte(' ')
		v.Color.ToCSS(p)
	}
}

func (v textEmphasisVal) necessaryFallbacks(t Targets) colorFallback {
	return necessaryFallbacks(v.Color, t)
}

func (v textEmphasisVal) fallback(kind colorFallback) Value {
	v.Color = withFallback(v.Color, kind)
	return v
}

func parseTextEmphasis(p *Parser) (textEmphasisVal, error) {
	var style, color Value
	for {
		if style == nil {
			if s, err := TryParse(p, parseTextEmphasisStyle); err == nil {
				style = s
				continue
			}
		}
		if color == nil {
			if c, err := TryParse(p, ParseColor); err == nil {
				color = colorVal{c}
				continue
			}
		}
		break
	}
	if style == nil {
		style = textEmphasisStyle{Kind: "none"}
	}
	if color == nil {
		color = colorVal{CssColor{Kind: colorCurrent}}
	}
	return textEmphasisVal{style, color}, nil
}

// textEmphasisPos is TextEmphasisPosition.
type textEmphasisPos struct{ Vertical, Horizontal string }

func (v textEmphasisPos) ToCSS(p *Printer) {
	p.WriteString(v.Vertical)
	if v.Horizontal != "right" {
		p.WriteByte(' ')
		p.WriteString(v.Horizontal)
	}
}

func parseTextEmphasisPos(p *Parser) (textEmphasisPos, error) {
	vert := func(p *Parser) (string, error) { return parseEnum(p, "TextEmphasisPositionVertical") }
	horiz := func(p *Parser) (string, error) { return parseEnum(p, "TextEmphasisPositionHorizontal") }
	if h, err := TryParse(p, horiz); err == nil {
		v, err := vert(p)
		return textEmphasisPos{v, h}, err
	}
	v, err := vert(p)
	if err != nil {
		return textEmphasisPos{}, err
	}
	h, err := TryParse(p, horiz)
	if err != nil {
		h = "right"
	}
	return textEmphasisPos{v, h}, nil
}

func init() {
	reg("text-decoration-line", func(p *Parser, _ PropertyID) (Value, error) { return parseTextDecorationLine(p) })
	reg("text-decoration-style", func(p *Parser, _ PropertyID) (Value, error) {
		s, err := parseEnum(p, "TextDecorationStyle")
		return kwVal(s), err
	})
	reg("text-decoration-thickness", func(p *Parser, _ PropertyID) (Value, error) { return parseTextDecorationThickness(p) })
	reg("text-decoration", func(p *Parser, _ PropertyID) (Value, error) { return parseTextDecoration(p) })
	reg("text-emphasis-style", func(p *Parser, _ PropertyID) (Value, error) { return parseTextEmphasisStyle(p) })
	reg("text-emphasis", func(p *Parser, _ PropertyID) (Value, error) { return parseTextEmphasis(p) })
	reg("text-emphasis-position", func(p *Parser, _ PropertyID) (Value, error) { return parseTextEmphasisPos(p) })
}
