// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/list.rs
// (ListStyle and the shorthand_handler! ListStyleHandler). Not ported:
// image fallbacks (Postiz's list-style images need none).

package lightningcss

import "strings"

var predefinedCounterStyles = func() map[string]string {
	m := map[string]string{}
	for _, id := range strings.Fields("Decimal DecimalLeadingZero ArabicIndic Armenian UpperArmenian LowerArmenian " +
		"Bengali Cambodian Khmer CjkDecimal Devanagari Georgian Gujarati Gurmukhi Hebrew Kannada Lao Malayalam " +
		"Mongolian Myanmar Oriya Persian LowerRoman UpperRoman Tamil Telugu Thai Tibetan LowerAlpha LowerLatin " +
		"UpperAlpha UpperLatin LowerGreek Hiragana HiraganaIroha Katakana KatakanaIroha Disc Circle Square " +
		"DisclosureOpen DisclosureClosed CjkEarthlyBranch CjkHeavenlyStem JapaneseInformal JapaneseFormal " +
		"KoreanHangulFormal KoreanHanjaInformal KoreanHanjaFormal SimpChineseInformal SimpChineseFormal " +
		"TradChineseInformal TradChineseFormal EthiopicNumeric") {
		var b strings.Builder
		for i, r := range id {
			if r >= 'A' && r <= 'Z' {
				if i > 0 {
					b.WriteByte('-')
				}
				r += 'a' - 'A'
			}
			b.WriteRune(r)
		}
		m[b.String()] = id
	}
	return m
}()

// listStyleTypeVal is ListStyleType: none | <string> | <counter-style>.
// symbols() is not ported.
type listStyleTypeVal struct {
	Kind string // none, string, predefined, name
	S    string
}

func (v listStyleTypeVal) ToCSS(p *Printer) {
	switch v.Kind {
	case "none":
		p.WriteString("none")
	case "string":
		serializeString(&p.Builder, v.S)
	default:
		p.WriteIdent(v.S)
	}
}

func (v listStyleTypeVal) compatible(t Targets) bool {
	switch v.Kind {
	case "predefined":
		return t.IsCompatible(predefinedCounterStyles[v.S] + "ListStyleType")
	case "string":
		return t.IsCompatible("StringListStyleType")
	}
	return true
}

func parseListStyleType(p *Parser) (listStyleTypeVal, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return listStyleTypeVal{Kind: "none"}, nil
	}
	if s, err := TryParse(p, func(p *Parser) (string, error) { return p.ExpectString() }); err == nil {
		return listStyleTypeVal{Kind: "string", S: s}, nil
	}
	id, err := p.ExpectIdent()
	if err != nil {
		return listStyleTypeVal{}, err
	}
	l := strings.ToLower(id)
	if _, ok := predefinedCounterStyles[l]; ok {
		return listStyleTypeVal{Kind: "predefined", S: l}, nil
	}
	switch l {
	case "initial", "inherit", "unset", "default", "revert", "revert-layer":
		return listStyleTypeVal{}, errInvalidValue
	}
	return listStyleTypeVal{Kind: "name", S: id}, nil
}

var defaultListStyleType = listStyleTypeVal{Kind: "predefined", S: "disc"}

type listStyleVal struct {
	Position string
	Image    imageV
	Type     listStyleTypeVal
}

func (v listStyleVal) ToCSS(p *Printer) {
	sp := false
	if v.Position != "outside" {
		p.WriteString(v.Position)
		sp = true
	}
	if !v.Image.None {
		if sp {
			p.WriteByte(' ')
		}
		v.Image.ToCSS(p)
		sp = true
	}
	if v.Type != defaultListStyleType {
		if sp {
			p.WriteByte(' ')
		}
		v.Type.ToCSS(p)
		sp = true
	}
	if !sp {
		p.WriteString(v.Position)
	}
}

func parseListStyle(p *Parser) (listStyleVal, error) {
	var pos *string
	var img *imageV
	var typ *listStyleTypeVal
	nones := 0
	for {
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
			nones++
			if nones > 2 {
				return listStyleVal{}, errInvalidValue
			}
			continue
		}
		if img == nil {
			if v, err := TryParse(p, parseImage); err == nil {
				img = &v
				continue
			}
		}
		if pos == nil {
			if v, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "ListStylePosition") }); err == nil {
				pos = &v
				continue
			}
		}
		if typ == nil {
			if v, err := TryParse(p, parseListStyleType); err == nil {
				typ = &v
				continue
			}
		}
		break
	}
	r := listStyleVal{Position: "outside", Image: imageV{None: true}, Type: defaultListStyleType}
	if pos != nil {
		r.Position = *pos
	}
	switch {
	case (nones == 1 || nones == 2) && img == nil && typ == nil:
		r.Type = listStyleTypeVal{Kind: "none"}
	case nones == 1 && img != nil && typ == nil:
		r.Image, r.Type = *img, listStyleTypeVal{Kind: "none"}
	case nones == 1 && img == nil && typ != nil:
		r.Type = *typ
	case nones == 0:
		if img != nil {
			r.Image = *img
		}
		if typ != nil {
			r.Type = *typ
		}
	default:
		return r, errInvalidValue
	}
	return r, nil
}

type listHandler struct {
	image, typ, position Value
	hasAny               bool
}

func (h *listHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	switch name {
	case "list-style", "list-style-image", "list-style-type", "list-style-position":
	default:
		return false
	}
	if pr.Unparsed {
		h.flush(dest, ctx)
		*dest = append(*dest, *pr)
		return true
	}
	if pr.Value == nil {
		return false
	}
	set := func(slot *Value, v Value) {
		if *slot != nil && ctx.targets.Browsers != nil && !valueCompatible(v, ctx.targets) {
			h.flush(dest, ctx)
		}
	}
	switch name {
	case "list-style":
		v := pr.Value.(listStyleVal)
		set(&h.image, v.Image)
		set(&h.typ, v.Type)
		set(&h.position, kwVal(v.Position))
		h.image, h.typ, h.position = v.Image, v.Type, kwVal(v.Position)
	case "list-style-image":
		set(&h.image, pr.Value)
		h.image = pr.Value
	case "list-style-type":
		set(&h.typ, pr.Value)
		h.typ = pr.Value
	case "list-style-position":
		set(&h.position, pr.Value)
		h.position = pr.Value
	}
	h.hasAny = true
	return true
}

func (h *listHandler) finalize(dest *[]Property, ctx *handlerContext) { h.flush(dest, ctx) }

func (h *listHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	image, typ, position := h.image, h.typ, h.position
	h.image, h.typ, h.position = nil, nil, nil
	if image != nil && typ != nil && position != nil {
		*dest = append(*dest, newProp("list-style", listStyleVal{
			Position: string(position.(kwVal)), Image: image.(imageV), Type: typ.(listStyleTypeVal)}))
		return
	}
	for _, x := range []struct {
		n string
		v Value
	}{{"list-style-image", image}, {"list-style-type", typ}, {"list-style-position", position}} {
		if x.v != nil {
			*dest = append(*dest, newProp(x.n, x.v))
		}
	}
}

func init() {
	reg("list-style", func(p *Parser, _ PropertyID) (Value, error) { return parseListStyle(p) })
	reg("list-style-type", func(p *Parser, _ PropertyID) (Value, error) { return parseListStyleType(p) })
	reg("list-style-image", func(p *Parser, _ PropertyID) (Value, error) { return parseImage(p) })
	reg("list-style-position", func(p *Parser, _ PropertyID) (Value, error) {
		s, err := parseEnum(p, "ListStylePosition")
		return kwVal(s), err
	})
}
