// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of value types of lightningcss 1.0.0-alpha.72 that no handler
// combines (PM decision 10a): from src/properties/text.rs (TextTransform,
// Spacing, TextIndent, TextSizeAdjust), font.rs (VerticalAlign), svg.rs
// (stroke and marker values, the rendering keywords), transform.rs
// (TransformBox), flex.rs (box-flex-group) and the Size2D<Length> of
// border-spacing.

package lightningcss

import "strings"

// textTransformVal is TextTransform: a case keyword and the full-width /
// full-size-kana flags.
type textTransformVal struct {
	Case                    string
	FullWidth, FullSizeKana bool
}

func (v textTransformVal) ToCSS(p *Printer) {
	sp := false
	if v.Case != "none" || (!v.FullWidth && !v.FullSizeKana) {
		p.WriteString(v.Case)
		sp = true
	}
	if v.FullWidth {
		if sp {
			p.WriteByte(' ')
		}
		p.WriteString("full-width")
		sp = true
	}
	if v.FullSizeKana {
		if sp {
			p.WriteByte(' ')
		}
		p.WriteString("full-size-kana")
	}
}

func parseTextTransform(p *Parser) (textTransformVal, error) {
	v := textTransformVal{}
	haveCase := false
	for {
		if !haveCase {
			if c, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "TextTransformCase") }); err == nil {
				v.Case, haveCase = c, true
				if c == "none" {
					v.FullWidth, v.FullSizeKana = false, false
					break
				}
				continue
			}
		}
		o, err := TryParse(p, func(p *Parser) (string, error) {
			id, err := p.ExpectIdent()
			if err != nil {
				return "", err
			}
			switch l := strings.ToLower(id); l {
			case "full-width", "full-size-kana":
				return l, nil
			}
			return "", errInvalidValue
		})
		if err != nil {
			break
		}
		if o == "full-width" {
			v.FullWidth = true
		} else {
			v.FullSizeKana = true
		}
	}
	if !haveCase {
		v.Case = "none"
	}
	return v, nil
}

// textIndentVal is TextIndent.
type textIndentVal struct {
	V                Num
	Hanging, EachLin bool
}

func (v textIndentVal) ToCSS(p *Printer) {
	p.WriteNum(v.V)
	if v.Hanging {
		p.WriteString(" hanging")
	}
	if v.EachLin {
		p.WriteString(" each-line")
	}
}

func (v textIndentVal) compatible(t Targets) bool { return numCompatible(v.V, t) }

func parseTextIndent(p *Parser) (textIndentVal, error) {
	var v textIndentVal
	have := false
	for {
		if !have {
			if n, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) }); err == nil {
				v.V, have = n, true
				continue
			}
		}
		if !v.Hanging && p.Try(func(p *Parser) error { return p.ExpectIdentMatching("hanging") }) == nil {
			v.Hanging = true
			continue
		}
		if !v.EachLin && p.Try(func(p *Parser) error { return p.ExpectIdentMatching("each-line") }) == nil {
			v.EachLin = true
			continue
		}
		break
	}
	if !have {
		return v, errInvalidValue
	}
	return v, nil
}

// strokeDasharray is StrokeDasharray: none, or lengths printed unitless
// when in px.
type strokeDasharray struct {
	None bool
	V    []Num
}

func (v strokeDasharray) ToCSS(p *Printer) {
	if v.None {
		p.WriteString("none")
		return
	}
	for i, n := range v.V {
		if i > 0 {
			p.WriteByte(' ')
		}
		if n.Kind == nDim && n.Unit == "px" {
			p.WriteNumber(n.V)
		} else {
			p.WriteNum(n)
		}
	}
}

func (v strokeDasharray) compatible(t Targets) bool {
	for _, n := range v.V {
		if !numCompatible(n, t) {
			return false
		}
	}
	return true
}

func parseStrokeDasharray(p *Parser) (strokeDasharray, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return strokeDasharray{None: true}, nil
	}
	lp := func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) }
	p.SkipWhitespace()
	first, err := lp(p)
	if err != nil {
		return strokeDasharray{}, err
	}
	v := strokeDasharray{V: []Num{first}}
	for {
		p.SkipWhitespace()
		comma := p.Try(func(p *Parser) error { return p.ExpectComma() }) == nil
		if n, err := TryParse(p, lp); err == nil {
			v.V = append(v.V, n)
		} else if comma {
			return v, errInvalidValue
		} else {
			break
		}
	}
	return v, nil
}

// urlOrNone is Marker (and other none | <url> values).
type urlOrNone struct {
	None bool
	URL  string
}

func (v urlOrNone) ToCSS(p *Printer) {
	if v.None {
		p.WriteString("none")
		return
	}
	p.WriteURL(v.URL)
}

func parseURLOrNone(p *Parser) (urlOrNone, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return urlOrNone{None: true}, nil
	}
	u, err := p.ExpectURL()
	return urlOrNone{URL: u}, err
}

func init() {
	reg("text-transform", func(p *Parser, _ PropertyID) (Value, error) { return parseTextTransform(p) })
	// Spacing: normal | <length>.
	reg("letter-spacing word-spacing", func(p *Parser, _ PropertyID) (Value, error) {
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("normal") }) == nil {
			return kwVal("normal"), nil
		}
		n, err := parseNum(p, vtLength)
		return numVal{N: n}, err
	})
	reg("text-indent", func(p *Parser, _ PropertyID) (Value, error) { return parseTextIndent(p) })
	// TextSizeAdjust: auto | none | <percentage>.
	reg("text-size-adjust", func(p *Parser, _ PropertyID) (Value, error) {
		if k, err := TryParse(p, func(p *Parser) (string, error) {
			id, err := p.ExpectIdent()
			if err != nil {
				return "", err
			}
			if l := strings.ToLower(id); l == "auto" || l == "none" {
				return l, nil
			}
			return "", errInvalidValue
		}); err == nil {
			return kwVal(k), nil
		}
		n, err := parseNum(p, vtPercentage)
		return numVal{N: n}, err
	})
	// VerticalAlign: a keyword or a <length-percentage>.
	reg("vertical-align", func(p *Parser, _ PropertyID) (Value, error) {
		if k, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "VerticalAlignKeyword") }); err == nil {
			return kwVal(k), nil
		}
		return parseLPValue(p)
	})
	// Size2D<Length>.
	reg("border-spacing", func(p *Parser, _ PropertyID) (Value, error) {
		l := func(p *Parser) (Value, error) {
			n, err := parseNum(p, vtLength)
			return numVal{N: n}, err
		}
		a, err := l(p)
		if err != nil {
			return nil, err
		}
		b, err := TryParse(p, l)
		if err != nil {
			b = a
		}
		return pairVal{a, b}, nil
	})
	reg("stroke-width stroke-dashoffset", func(p *Parser, _ PropertyID) (Value, error) { return parseLPValue(p) })
	reg("stroke-miterlimit", func(p *Parser, _ PropertyID) (Value, error) { return parseCSSNumber(p) })
	reg("stroke-dasharray", func(p *Parser, _ PropertyID) (Value, error) { return parseStrokeDasharray(p) })
	reg("marker marker-start marker-mid marker-end", func(p *Parser, _ PropertyID) (Value, error) { return parseURLOrNone(p) })
	reg("box-flex-group", func(p *Parser, _ PropertyID) (Value, error) { return parseInteger(p) })
	for name, enum := range map[string]string{
		"color-interpolation": "ColorInterpolation", "color-interpolation-filters": "ColorInterpolation",
		"color-rendering": "ColorRendering", "shape-rendering": "ShapeRendering", "text-rendering": "TextRendering",
		"image-rendering": "ImageRendering", "marker-side": "MarkerSide", "mask-type": "MaskType",
		"transform-box": "TransformBox", "mask-border-mode": "MaskBorderMode",
	} {
		enum := enum
		reg(name, func(p *Parser, _ PropertyID) (Value, error) {
			s, err := parseEnum(p, enum)
			return kwVal(s), err
		})
	}
}
