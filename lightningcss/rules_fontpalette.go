// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/rules/font_palette_values.rs
// (the @font-palette-values rule).

package lightningcss

import (
	"strings"
)

// FontPaletteValuesRule is @font-palette-values: its descriptors in order.
type FontPaletteValuesRule struct {
	Name  string
	Props []descriptor
}

func (*FontPaletteValuesRule) isRule() {}

// overrideColor is OverrideColors: a colour of the palette, by its index,
// and the colour that replaces it.
type overrideColor struct {
	Index uint16
	Color CssColor
}

type overrideColorList []overrideColor

func (l overrideColorList) ToCSS(p *Printer) {
	for i, o := range l {
		if i > 0 {
			p.Delim(',', false)
		}
		p.WriteInteger(int32(o.Index))
		p.WriteByte(' ')
		p.WriteColor(o.Color)
	}
}

func (l overrideColorList) necessaryFallbacks(t Targets) colorFallback {
	var f colorFallback
	for _, o := range l {
		f |= o.Color.necessaryFallbacks(t)
	}
	return f
}

func (l overrideColorList) fallback(kind colorFallback) overrideColorList {
	r := make(overrideColorList, len(l))
	for i, o := range l {
		r[i] = overrideColor{o.Index, o.Color.fallback(kind)}
	}
	return r
}

// parsePaletteIndex is a CSSInteger that is not negative. Upstream keeps
// the low 16 bits.
func parsePaletteIndex(p *Parser) (uint16, error) {
	i, err := p.ExpectInteger()
	if err == nil && i < 0 {
		err = errInvalidValue
	}
	return uint16(i), err
}

func parseOverrideColor(p *Parser) (overrideColor, error) {
	i, err := parsePaletteIndex(p)
	if err != nil {
		return overrideColor{}, err
	}
	c, err := ParseColor(p)
	if err == nil && c.Kind == colorCurrent {
		err = errInvalidValue
	}
	return overrideColor{i, c}, err
}

// parseBasePalette is BasePalette::parse.
func parseBasePalette(p *Parser) (Value, error) {
	st := p.State()
	if i, err := p.ExpectInteger(); err == nil {
		if i < 0 {
			return nil, errInvalidValue
		}
		return intVal(uint16(i)), nil
	}
	p.Reset(st)
	id, err := p.ExpectIdent()
	if err != nil {
		return nil, err
	}
	switch id = strings.ToLower(id); id {
	case "light", "dark":
		return kwVal(id), nil
	}
	return nil, errInvalidValue
}

// parseFontPaletteValue is FontPaletteValuesDeclarationParser's parse_value.
func parseFontPaletteValue(name string, p *Parser) (descriptor, error) {
	st := p.State()
	lower := strings.ToLower(name)
	var v Value
	var err error
	switch lower {
	case "font-family":
		var f fontFamily
		f, err = parseFontFamily(p)
		if err == nil && f.Generic != "" {
			return descriptor{}, errInvalidValue
		}
		v = f
	case "base-palette":
		v, err = parseBasePalette(p)
	case "override-colors":
		var l []overrideColor
		l, err = ParseCommaSeparated(p, parseOverrideColor)
		v = overrideColorList(l)
	default:
		return descriptor{}, errInvalidValue
	}
	if err == nil {
		return descriptor{Name: lower, Value: v}, nil
	}
	p.Reset(st)
	return parseCustomDescriptor(name, p)
}

// minify is FontPaletteValuesRule::minify: it declares override-colors
// again for each older colour syntax the targets need.
func (r *FontPaletteValuesRule) minify(t Targets) {
	var props []descriptor
	for _, pr := range r.Props {
		if l, ok := pr.Value.(overrideColorList); ok {
			f := l.necessaryFallbacks(t)
			for _, kind := range [...]colorFallback{fallbackRGB, fallbackP3} {
				if f&kind != 0 {
					props = append(props, descriptor{Name: pr.Name, Value: l.fallback(kind)})
				}
			}
			if f&fallbackLAB != 0 {
				// Every property takes lab() here, but upstream writes
				// display-p3 for this descriptor.
				pr.Value = l.fallback(fallbackP3)
			}
		}
		props = append(props, pr)
	}
	r.Props = props
}

// lowerColors is FontPaletteValuesRule::get_fallbacks: it puts the colours
// of the values that did not parse in the oldest syntax the targets need,
// and returns a copy of the rule for each newer one, in an @supports rule.
func (r *FontPaletteValuesRule) lowerColors(t Targets) []Rule {
	var f colorFallback
	for _, pr := range r.Props {
		f |= pr.Tokens.necessaryFallbacks(t)
	}
	low, newer := f.forRuleCopies()
	var rules []Rule
	for _, kind := range newer {
		c := &FontPaletteValuesRule{Name: r.Name, Props: r.withColors(kind)}
		rules = append(rules, &SupportsRule{Condition: kind.supportsCondition(), Rules: []Rule{c}})
	}
	if low != 0 {
		r.Props = r.withColors(low)
	}
	return rules
}

// withColors returns the descriptors with the colours that lowerColors
// handles in one syntax.
func (r *FontPaletteValuesRule) withColors(kind colorFallback) []descriptor {
	props := append([]descriptor(nil), r.Props...)
	for i := range props {
		props[i].Tokens = props[i].Tokens.fallback(kind)
	}
	return props
}
