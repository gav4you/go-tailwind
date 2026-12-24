// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/list.rs
// (ListStyle and the shorthand_handler! ListStyleHandler).

package lightningcss

import "sync"

// predefinedCounterStyles: keyword -> variant name (counter_styles!, data/enums.json).
var predefinedCounterStyles = sync.OnceValue(func() map[string]string {
	m := map[string]string{}
	ids := enumList("PredefinedCounterStyleIds")
	for i, k := range enumList("PredefinedCounterStyle") {
		m[k] = ids[i]
	}
	return m
})

// listStyleTypeVal is ListStyleType: none | <string> | <counter-style>.
type listStyleTypeVal struct {
	Kind    string // none, string, predefined, name, symbols
	S       string
	Symbols *symbolsVal
}

// symbolsVal is CounterStyle::Symbols: strings and images.
type symbolsVal struct {
	System  string
	Symbols []Value
}

func parseSymbols(p *Parser) (*symbolsVal, error) {
	system, err := TryParse(p, enumParser("SymbolsType"))
	if err != nil {
		system = "symbolic"
	}
	v := &symbolsVal{System: system}
	for {
		s, err := TryParse(p, func(p *Parser) (Value, error) {
			if s, err := TryParse(p, (*Parser).ExpectString); err == nil {
				return stringVal(s), nil
			}
			return parseImage(p)
		})
		if err != nil {
			return v, nil
		}
		v.Symbols = append(v.Symbols, s)
	}
}

func (v *symbolsVal) ToCSS(p *Printer) {
	p.WriteString("symbols(")
	sep := ""
	if v.System != "symbolic" {
		p.WriteString(v.System)
		sep = " "
	}
	for _, s := range v.Symbols {
		p.WriteString(sep)
		s.ToCSS(p)
		sep = " "
	}
	p.WriteByte(')')
}

func (v listStyleTypeVal) ToCSS(p *Printer) {
	switch v.Kind {
	case "none":
		p.WriteString("none")
	case "string":
		serializeString(&p.Builder, v.S)
	case "symbols":
		v.Symbols.ToCSS(p)
	default:
		p.WriteIdent(v.S)
	}
}

func (v listStyleTypeVal) compatible(t Targets) bool {
	switch v.Kind {
	case "predefined":
		return t.IsCompatible(predefinedCounterStyles()[v.S] + "ListStyleType")
	case "string":
		return t.IsCompatible("StringListStyleType")
	case "symbols":
		return t.IsCompatible("SymbolsListStyleType")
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
	if p.Try(func(p *Parser) error { return p.ExpectFunctionMatching("symbols") }) == nil {
		s, err := ParseNestedBlock(p, parseSymbols)
		return listStyleTypeVal{Kind: "symbols", Symbols: s}, err
	}
	id, err := p.ExpectIdent()
	if err != nil {
		return listStyleTypeVal{}, err
	}
	l := toLower(id)
	if _, ok := predefinedCounterStyles()[l]; ok {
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

func (v listStyleVal) layerImage() imageV { return v.Image }

func (v listStyleVal) withImage(im imageV) Value {
	v.Image = im
	return v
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
	flushed              uint8 // listStyleBits of the longhands declared so far
	hasAny               bool
}

// listStyleBits gives each list-style property its longhands, one bit each.
var listStyleBits = map[string]uint8{"list-style-image": 1, "list-style-type": 2, "list-style-position": 4, "list-style": 7}

func (h *listHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if listStyleBits[name] == 0 {
		return false
	}
	if pr.Unparsed {
		h.flush(dest, ctx)
		h.flushed |= listStyleBits[name]
		*dest = append(*dest, ctx.addUnparsedFallbacks(*pr))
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

func (h *listHandler) finalize(dest *[]Property, ctx *handlerContext) {
	h.flush(dest, ctx)
	h.flushed = 0
}

func (h *listHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	push := func(name string, v Value) {
		pr := newProp(name, v)
		if h.flushed&listStyleBits[name] == 0 {
			pr.Value = appendFallbacks(dest, pr.ID, v, ctx.targets)
		}
		h.flushed |= listStyleBits[name]
		*dest = append(*dest, pr)
	}
	image, typ, position := h.image, h.typ, h.position
	h.image, h.typ, h.position = nil, nil, nil
	if image != nil && typ != nil && position != nil {
		push("list-style", listStyleVal{
			Position: string(position.(kwVal)), Image: image.(imageV), Type: typ.(listStyleTypeVal)})
		return
	}
	for _, x := range []struct {
		n string
		v Value
	}{{"list-style-image", image}, {"list-style-type", typ}, {"list-style-position", position}} {
		if x.v != nil {
			push(x.n, x.v)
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
