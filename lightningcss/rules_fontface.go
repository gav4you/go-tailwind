// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/rules/font_face.rs (the
// @font-face rule and its descriptors) and src/rules/import.rs (@import),
// with cssparser 0.37.0's src/unicode_range.rs.

package lightningcss

import (
	"fmt"
	"strings"
)

// FontFaceRule is @font-face: its descriptors in order, not minified.
type FontFaceRule struct {
	Props []descriptor
}

func (*FontFaceRule) isRule() {}

// descriptor is a declaration of @font-face or @font-palette-values
// (FontFaceProperty, FontPaletteValuesProperty): typed, or Custom (name and
// tokens) when its value does not parse.
type descriptor struct {
	Name   string
	Value  Value     // typed
	Tokens TokenList // Custom
}

// fontFaceSrc is Source: url(...) [format()] [tech()] or local(family).
type fontFaceSrc struct {
	Local  *fontFamily
	URL    string
	Format *string
	Tech   []string
}

type fontFaceSrcList []fontFaceSrc

func (l fontFaceSrcList) ToCSS(p *Printer) {
	for i, s := range l {
		if i > 0 {
			p.Delim(',', false)
		}
		if s.Local != nil {
			p.WriteString("local(")
			s.Local.ToCSS(p)
			p.WriteByte(')')
			continue
		}
		p.WriteURL(s.URL)
		if s.Format != nil {
			p.Whitespace()
			p.WriteString("format(")
			// Keywords are written as strings: browser support for them is limited.
			serializeString(&p.Builder, *s.Format)
			p.WriteByte(')')
		}
		if len(s.Tech) > 0 {
			p.Whitespace()
			p.WriteString("tech(")
			for j, t := range s.Tech {
				if j > 0 {
					p.Delim(',', false)
				}
				p.WriteString(t)
			}
			p.WriteByte(')')
		}
	}
}

var fontFormats = map[string]bool{"woff": true, "woff2": true, "truetype": true, "opentype": true,
	"embedded-opentype": true, "collection": true, "svg": true}

var fontTechs = map[string]bool{"features-opentype": true, "features-aat": true, "features-graphite": true,
	"color-colrv0": true, "color-colrv1": true, "color-svg": true, "color-sbix": true, "color-cbdt": true,
	"variations": true, "palettes": true, "incremental": true}

func parseFontFaceSrc(p *Parser) (fontFaceSrc, error) {
	if u, err := TryParse(p, func(p *Parser) (string, error) { return p.ExpectURL() }); err == nil {
		s := fontFaceSrc{URL: u}
		if p.Try(func(p *Parser) error { return p.ExpectFunctionMatching("format") }) == nil {
			f, err := ParseNestedBlock(p, func(p *Parser) (string, error) {
				v, err := p.ExpectIdentOrString()
				if err != nil {
					return "", err
				}
				if l := strings.ToLower(v); fontFormats[l] {
					return l, nil
				}
				return v, nil
			})
			if err != nil {
				return s, err
			}
			s.Format = &f
		}
		if p.Try(func(p *Parser) error { return p.ExpectFunctionMatching("tech") }) == nil {
			t, err := ParseNestedBlock(p, func(p *Parser) ([]string, error) {
				return ParseCommaSeparated(p, func(p *Parser) (string, error) {
					v, err := p.ExpectIdent()
					if err != nil {
						return "", err
					}
					if l := strings.ToLower(v); fontTechs[l] {
						return l, nil
					}
					return "", errInvalidValue
				})
			})
			if err != nil {
				return s, err
			}
			s.Tech = t
		}
		return s, nil
	}
	if err := p.ExpectFunctionMatching("local"); err != nil {
		return fontFaceSrc{}, err
	}
	f, err := ParseNestedBlock(p, parseFontFamily)
	return fontFaceSrc{Local: &f}, err
}

// descPair is Size2D<T>: two values, the second printed only if different.
type descPair[T comparable] struct {
	A, B T
	to   func(T, *Printer)
}

func (s descPair[T]) ToCSS(p *Printer) {
	s.to(s.A, p)
	if s.B != s.A {
		p.WriteByte(' ')
		s.to(s.B, p)
	}
}

func parsePair[T comparable](p *Parser, f func(*Parser) (T, error), to func(T, *Printer)) (descPair[T], error) {
	a, err := f(p)
	if err != nil {
		return descPair[T]{}, err
	}
	b, err := TryParse(p, f)
	if err != nil {
		b = a
	}
	return descPair[T]{A: a, B: b, to: to}, nil
}

// fontFaceStyle is the descriptor's FontStyle: oblique takes two angles.
type fontFaceStyle struct {
	Kw   string
	A, B angleVal
}

func (s fontFaceStyle) ToCSS(p *Printer) {
	p.WriteString(s.Kw)
	if s.Kw == "oblique" && !(s.A.isDefaultOblique() && s.B.isDefaultOblique()) {
		p.WriteByte(' ')
		s.A.ToCSS(p)
		if s.B != s.A {
			p.WriteByte(' ')
			s.B.ToCSS(p)
		}
	}
}

func parseFontFaceStyle(p *Parser) (fontFaceStyle, error) {
	st, err := parseFontStyle(p)
	if err != nil {
		return fontFaceStyle{}, err
	}
	if st.Kw != "oblique" {
		return fontFaceStyle{Kw: st.Kw}, nil
	}
	b, err := TryParse(p, func(p *Parser) (angleVal, error) { return parseAngle(p, false) })
	if err != nil {
		b = *st.Angle
	}
	return fontFaceStyle{Kw: "oblique", A: *st.Angle, B: b}, nil
}

// unicodeRange is UnicodeRange (cssparser's, printed by lightningcss with
// question marks where it can).
type unicodeRange struct{ Start, End uint32 }

type unicodeRangeList []unicodeRange

func (l unicodeRangeList) ToCSS(p *Printer) {
	for i, r := range l {
		if i > 0 {
			p.Delim(',', false)
		}
		r.ToCSS(p)
	}
}

func (r unicodeRange) ToCSS(p *Printer) {
	if r.Start != r.End {
		shift := uint(24)
		mask := uint32(0xf) << shift
		for shift > 0 {
			if r.Start&mask != r.End&mask {
				break
			}
			mask >>= 4
			shift -= 4
		}
		shift += 4
		rem := uint32(1)<<shift - 1
		if r.Start&rem == 0 && r.End&rem == rem {
			if start := (r.Start &^ rem) >> shift; start != 0 {
				fmt.Fprintf(&p.Builder, "U+%X", start)
			} else {
				p.WriteString("U+")
			}
			for ; shift > 0; shift -= 4 {
				p.WriteByte('?')
			}
			return
		}
	}
	fmt.Fprintf(&p.Builder, "U+%X", r.Start)
	if r.End != r.Start {
		fmt.Fprintf(&p.Builder, "-%X", r.End)
	}
}

// parseUnicodeRange is cssparser's UnicodeRange::parse: the tokens after
// u are taken back as text and read as +hex[?...][-hex].
func parseUnicodeRange(p *Parser) (unicodeRange, error) {
	if err := p.ExpectIdentMatching("u"); err != nil {
		return unicodeRange{}, err
	}
	after := p.Position()
	questionMarks := func() {
		for {
			st := p.State()
			if t, err := p.NextIncludingWhitespace(); err != nil || t.Type != TDelim || t.Delim != '?' {
				p.Reset(st)
				return
			}
		}
	}
	t, err := p.NextIncludingWhitespace()
	if err != nil {
		return unicodeRange{}, err
	}
	switch {
	case t.Type == TDelim && t.Delim == '+':
		t2, err := p.NextIncludingWhitespace()
		if err != nil || !(t2.Type == TIdent || (t2.Type == TDelim && t2.Delim == '?')) {
			return unicodeRange{}, errInvalidValue
		}
		questionMarks()
	case t.Type == TDimension:
		questionMarks()
	case t.Type == TNumber:
		st := p.State()
		t2, err := p.NextIncludingWhitespace()
		switch {
		case err == nil && t2.Type == TDelim && t2.Delim == '?':
			questionMarks()
		case err == nil && (t2.Type == TDimension || t2.Type == TNumber):
		default:
			p.Reset(st)
		}
	default:
		return unicodeRange{}, errUnexpected(t)
	}
	r, ok := parseConcatenatedRange(p.SliceFrom(after))
	if !ok || r.End > 0x10FFFF || r.Start > r.End {
		return unicodeRange{}, errInvalidValue
	}
	return r, nil
}

func parseConcatenatedRange(text string) (unicodeRange, bool) {
	if !strings.HasPrefix(text, "+") {
		return unicodeRange{}, false
	}
	text = text[1:]
	hex := func() (uint32, int, bool) {
		var v uint32
		n := 0
		for len(text) > 0 {
			c := text[0]
			var d uint32
			switch {
			case c >= '0' && c <= '9':
				d = uint32(c - '0')
			case c >= 'a' && c <= 'f':
				d = uint32(c-'a') + 10
			case c >= 'A' && c <= 'F':
				d = uint32(c-'A') + 10
			default:
				return v, n, true
			}
			if n == 6 {
				return 0, 0, false
			}
			v = v*16 + d
			n++
			text = text[1:]
		}
		return v, n, true
	}
	first, digits, ok := hex()
	if !ok {
		return unicodeRange{}, false
	}
	q := 0
	for len(text) > 0 && text[0] == '?' {
		q++
		text = text[1:]
	}
	if c := digits + q; c == 0 || c > 6 {
		return unicodeRange{}, false
	}
	if q > 0 {
		if text == "" {
			return unicodeRange{Start: first << (q * 4), End: (first+1)<<(q*4) - 1}, true
		}
		return unicodeRange{}, false
	}
	if text == "" {
		return unicodeRange{Start: first, End: first}, true
	}
	if text[0] == '-' {
		text = text[1:]
		second, n, ok := hex()
		if ok && n > 0 && text == "" {
			return unicodeRange{Start: first, End: second}, true
		}
	}
	return unicodeRange{}, false
}

// parseDescriptors is RuleBodyParser over a block of descriptors:
// declarations only; one that does not parse is dropped.
func parseDescriptors(p *Parser, parseValue func(name string, p *Parser) (descriptor, error)) []descriptor {
	var props []descriptor
	for {
		p.SkipWhitespace()
		tok, err := p.NextIncludingWhitespaceAndComments()
		if err != nil {
			return props
		}
		switch tok.Type {
		case TWhiteSpace, TSemicolon, TComment:
			continue
		case TIdent:
			name := tok.Value
			prop, err := ParseUntilAfter(p, DelimSemicolon, func(p *Parser) (descriptor, error) {
				if err := p.ExpectColon(); err != nil {
					return descriptor{}, err
				}
				return ParseEntirely(p, func(p *Parser) (descriptor, error) { return parseValue(name, p) })
			})
			if err == nil {
				props = append(props, prop)
			}
		default:
			ParseUntilAfter(p, DelimSemicolon, func(*Parser) (struct{}, error) { return struct{}{}, nil })
		}
	}
}

// parseFontFaceValue is FontFaceDeclarationParser's parse_value.
func parseFontFaceValue(name string, p *Parser) (descriptor, error) {
	st := p.State()
	typed := func(f func(*Parser) (Value, error)) (descriptor, bool) {
		v, err := f(p)
		if err == nil && p.IsExhausted() {
			return descriptor{Name: strings.ToLower(name), Value: v}, true
		}
		return descriptor{}, false
	}
	var prop descriptor
	ok := false
	switch strings.ToLower(name) {
	case "src":
		if l, err := TryParse(p, func(p *Parser) ([]fontFaceSrc, error) { return ParseCommaSeparated(p, parseFontFaceSrc) }); err == nil {
			prop, ok = descriptor{Name: "src", Value: fontFaceSrcList(l)}, true
		}
	case "font-family":
		prop, ok = typed(func(p *Parser) (Value, error) { return parseFontFamily(p) })
	case "font-weight":
		prop, ok = typed(func(p *Parser) (Value, error) {
			return parsePair(p, parseFontWeight, func(w fontWeight, p *Printer) { w.ToCSS(p) })
		})
	case "font-style":
		prop, ok = typed(func(p *Parser) (Value, error) { return parseFontFaceStyle(p) })
	case "font-stretch":
		prop, ok = typed(func(p *Parser) (Value, error) {
			return parsePair(p, parseFontStretch, func(s fontStretch, p *Printer) { s.ToCSS(p) })
		})
	case "unicode-range":
		prop, ok = typed(func(p *Parser) (Value, error) {
			l, err := ParseCommaSeparated(p, parseUnicodeRange)
			return unicodeRangeList(l), err
		})
	}
	if ok {
		return prop, nil
	}
	p.Reset(st)
	return parseCustomDescriptor(name, p)
}

// parseCustomDescriptor is CustomProperty::parse: the tokens up to ! or ;.
func parseCustomDescriptor(name string, p *Parser) (descriptor, error) {
	toks, err := ParseUntilBefore(p, DelimBang|DelimSemicolon, ParseTokenList)
	return descriptor{Name: name, Tokens: toks}, err
}

// writeDescriptors writes the block of @font-face or @font-palette-values.
func (p *Printer) writeDescriptors(props []descriptor) {
	p.Whitespace()
	p.WriteByte('{')
	p.Indent()
	for i, pr := range props {
		p.Newline()
		p.WriteString(pr.Name)
		p.Delim(':', false)
		if pr.Value != nil {
			pr.Value.ToCSS(p)
		} else {
			p.WriteTokenList(pr.Tokens, true)
		}
		if i != len(props)-1 || !p.Minify {
			p.WriteByte(';')
		}
	}
	p.Dedent()
	p.Newline()
	p.WriteByte('}')
}

// ImportRule is @import: the url, an optional layer (anonymous when
// LayerName is nil), supports() condition and media list.
type ImportRule struct {
	URL      string
	HasLayer bool
	Layer    []string
	Supports *SupportsCondition
	Media    MediaList
}

func (*ImportRule) isRule() {}

func parseImportPrelude(p *Parser) (*ImportRule, error) {
	u, err := p.ExpectURLOrString()
	if err != nil {
		return nil, err
	}
	r := &ImportRule{URL: u}
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("layer") }) == nil {
		r.HasLayer = true
	} else if p.Try(func(p *Parser) error { return p.ExpectFunctionMatching("layer") }) == nil {
		n, err := ParseNestedBlock(p, parseLayerName)
		if err != nil {
			return nil, err
		}
		r.HasLayer, r.Layer = true, n
	}
	if p.Try(func(p *Parser) error { return p.ExpectFunctionMatching("supports") }) == nil {
		c, err := ParseNestedBlock(p, func(p *Parser) (*SupportsCondition, error) {
			if c, err := TryParse(p, parseSupportsCondition); err == nil {
				return c, nil
			}
			return parseSupportsDeclaration(p)
		})
		if err != nil {
			return nil, err
		}
		r.Supports = c
	}
	if !p.IsExhausted() {
		m, err := parseMediaList(p)
		if err != nil {
			return nil, err
		}
		r.Media = m
	}
	return r, nil
}

// parseSupportsDeclaration is SupportsCondition::parse_declaration.
func parseSupportsDeclaration(p *Parser) (*SupportsCondition, error) {
	name, err := p.ExpectIdent()
	if err != nil {
		return nil, err
	}
	if err := p.ExpectColon(); err != nil {
		return nil, err
	}
	p.SkipWhitespace()
	start := p.Position()
	if err := p.ExpectNoErrorToken(); err != nil {
		return nil, err
	}
	return &SupportsCondition{Kind: scDecl, ID: propertyIDFromName(name), Raw: p.SliceFrom(start)}, nil
}

func (p *Printer) writeImport(r *ImportRule) {
	p.WriteString("@import ")
	serializeString(&p.Builder, r.URL)
	if r.HasLayer {
		p.WriteString(" layer")
		if r.Layer != nil {
			p.WriteByte('(')
			p.writeLayerName(r.Layer)
			p.WriteByte(')')
		}
	}
	if r.Supports != nil {
		p.WriteString(" supports")
		if r.Supports.Kind == scDecl {
			r.Supports.toCSS(p)
		} else {
			p.WriteByte('(')
			r.Supports.toCSS(p)
			p.WriteByte(')')
		}
	}
	if len(r.Media) > 0 {
		p.WriteByte(' ')
		p.writeMediaList(r.Media)
	}
	p.WriteByte(';')
}
