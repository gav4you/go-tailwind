// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of the text-decoration part of lightningcss 1.0.0-alpha.72's
// src/properties/text.rs (TextDecorationHandler). Not ported: the
// text-emphasis half of the handler, colour fallbacks (no colour Postiz
// writes needs one for its targets) and the percentage-thickness calc()
// lowering (TextDecorationThicknessPercent is supported by the targets).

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
	line, style, color tdSlot
	thickness          Value
	hasAny             bool
}

func isTextDecorationProp(n string) bool {
	switch n {
	case "text-decoration", "text-decoration-line", "text-decoration-style", "text-decoration-color", "text-decoration-thickness":
		return true
	}
	return false
}

func (h *textHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if !isTextDecorationProp(name) {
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
			np.ID.Prefix = ctx.targets.Prefixes(vp, "TextDecoration")
		}
		*dest = append(*dest, np)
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
			*dest = append(*dest, newPrefixedProp("text-decoration", d, prefix))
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
			*dest = append(*dest, newPrefixedProp(x.n, x.s.v, ctx.targets.Prefixes(x.s.vp, x.f)))
		}
	}
	if thickness != nil {
		*dest = append(*dest, newProp("text-decoration-thickness", thickness))
	}
}

func init() {
	reg("text-decoration-line", func(p *Parser, _ PropertyID) (Value, error) { return parseTextDecorationLine(p) })
	reg("text-decoration-style", func(p *Parser, _ PropertyID) (Value, error) {
		s, err := parseEnum(p, "TextDecorationStyle")
		return kwVal(s), err
	})
	reg("text-decoration-thickness", func(p *Parser, _ PropertyID) (Value, error) { return parseTextDecorationThickness(p) })
	reg("text-decoration", func(p *Parser, _ PropertyID) (Value, error) { return parseTextDecoration(p) })
}
