// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/box_shadow.rs.

package lightningcss

import "slices"

type boxShadow struct {
	Color              CssColor
	X, Y, Blur, Spread Num
	Inset              bool
}

type boxShadowList []boxShadow

func (l boxShadowList) ToCSS(p *Printer) {
	for i, s := range l {
		if i > 0 {
			p.Delim(',', false)
		}
		if s.Inset {
			p.WriteString("inset ")
		}
		p.WriteNum(s.X)
		p.WriteByte(' ')
		p.WriteNum(s.Y)
		if !numEqual(s.Blur, zeroPx) || !numEqual(s.Spread, zeroPx) {
			p.WriteByte(' ')
			p.WriteNum(s.Blur)
			if !numEqual(s.Spread, zeroPx) {
				p.WriteByte(' ')
				p.WriteNum(s.Spread)
			}
		}
		if s.Color.Kind != colorCurrent {
			p.WriteByte(' ')
			p.WriteColor(s.Color)
		}
	}
}

func (l boxShadowList) compatible(t Targets) bool {
	for _, s := range l {
		if !valueCompatible(colorVal{s.Color}, t) {
			return false
		}
		for _, n := range []Num{s.X, s.Y, s.Blur, s.Spread} {
			if !numCompatible(n, t) {
				return false
			}
		}
	}
	return true
}

func (l boxShadowList) necessaryFallbacks(t Targets) colorFallback {
	var kinds colorFallback
	for _, s := range l {
		kinds |= s.Color.necessaryFallbacks(t)
	}
	return kinds
}

// fallback converts the 8-bit colours of the list too, as upstream does, and
// leaves currentcolor and the system colours.
func (l boxShadowList) fallback(kind colorFallback) Value {
	out := slices.Clone(l)
	for i := range out {
		if c, ok := out[i].Color.convert(kind); ok {
			out[i].Color = c
		}
	}
	return out
}

func parseBoxShadow(p *Parser) (boxShadow, error) {
	var color *CssColor
	var lengths []Num
	inset := false
	for {
		if !inset && p.Try(func(p *Parser) error { return p.ExpectIdentMatching("inset") }) == nil {
			inset = true
			continue
		}
		if lengths == nil {
			if l, err := TryParse(p, func(p *Parser) ([]Num, error) { return parseShadowLengths(p, 4) }); err == nil {
				lengths = l
				continue
			}
		}
		if color == nil {
			if c, err := TryParse(p, ParseColor); err == nil {
				color = &c
				continue
			}
		}
		break
	}
	if lengths == nil {
		return boxShadow{}, errInvalidValue
	}
	s := boxShadow{Color: CssColor{Kind: colorCurrent}, X: lengths[0], Y: lengths[1], Blur: lengths[2], Spread: lengths[3], Inset: inset}
	if color != nil {
		s.Color = *color
	}
	return s, nil
}

type boxShadowHandler struct {
	shadows  boxShadowList
	prefixes VendorPrefix
	has      bool
	flushed  bool
}

func (h *boxShadowHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	if pr.propName() != "box-shadow" {
		return false
	}
	if pr.Unparsed {
		h.flush(dest, ctx)
		*dest = append(*dest, ctx.addUnparsedFallbacks(*pr))
		h.flushed = true
		return true
	}
	if pr.Value == nil {
		return false
	}
	v := pr.Value.(boxShadowList)
	if h.has && ctx.targets.Browsers != nil && !v.compatible(ctx.targets) {
		h.flush(dest, ctx)
	}
	if h.has {
		if !valuesEqual(h.shadows, v) && !h.prefixes.Contains(pr.ID.Prefix) {
			h.flush(dest, ctx)
			h.shadows, h.prefixes, h.has = v, pr.ID.Prefix, true
		} else {
			h.shadows = v
			h.prefixes |= pr.ID.Prefix
		}
	} else {
		h.shadows, h.prefixes, h.has = v, pr.ID.Prefix, true
	}
	return true
}

func (h *boxShadowHandler) finalize(dest *[]Property, ctx *handlerContext) {
	h.flush(dest, ctx)
	h.flushed = false
}

func (h *boxShadowHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.has {
		return
	}
	shadows, prefixes := Value(h.shadows), h.prefixes
	h.has = false
	h.shadows = nil
	push := func(v Value, vp VendorPrefix) {
		*dest = append(*dest, newPrefixedProp("box-shadow", v, vp))
	}
	if !h.flushed {
		prefixes = ctx.targets.Prefixes(prefixes, "BoxShadow")
		kinds := necessaryFallbacks(shadows, ctx.targets)
		if kinds&fallbackRGB != 0 {
			push(withFallback(shadows, fallbackRGB), prefixes)
			if !prefixes.Contains(PrefixNone) {
				// The prefixed property takes only the RGB colours.
				return
			}
			prefixes = PrefixNone
		}
		if kinds&fallbackP3 != 0 {
			push(withFallback(shadows, fallbackP3), PrefixNone)
		}
		if kinds&fallbackLAB != 0 {
			shadows, prefixes = withFallback(shadows, fallbackLAB), PrefixNone
		}
	}
	push(shadows, prefixes)
	h.flushed = true
}

func init() {
	reg("box-shadow", func(p *Parser, _ PropertyID) (Value, error) {
		l, err := ParseCommaSeparated(p, parseBoxShadow)
		return boxShadowList(l), err
	})
}
