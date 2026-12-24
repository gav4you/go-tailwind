// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/contain.rs
// (container-name, container-type, the container shorthand and
// ContainerHandler), the caret shorthand of src/properties/ui.rs, the
// view-transition-* values of src/properties/transition.rs and font-palette
// (DashedIdentReference, src/values/ident.rs).

package lightningcss

import "strings"

// containerNames is ContainerNameList: none or container names.
type containerNames []string

func (l containerNames) ToCSS(p *Printer) {
	if len(l) == 0 {
		p.WriteString("none")
		return
	}
	for i, n := range l {
		if i > 0 {
			p.WriteByte(' ')
		}
		p.WriteIdent(n)
	}
}

// parseContainerName is ContainerName::parse: a custom ident other than
// none, and, not, or.
func parseContainerName(p *Parser) (string, error) {
	id, err := parseCustomIdentStr(p)
	if err != nil {
		return "", err
	}
	switch toLower(id) {
	case "none", "and", "not", "or":
		return "", errInvalidValue
	}
	return id, nil
}

func parseContainerNames(p *Parser) (containerNames, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return containerNames{}, nil
	}
	var l containerNames
	for {
		n, err := TryParse(p, parseContainerName)
		if err != nil {
			break
		}
		l = append(l, n)
	}
	if len(l) == 0 {
		return nil, errInvalidValue
	}
	return l, nil
}

type containerVal struct {
	Name containerNames
	Type string
}

func (v containerVal) ToCSS(p *Printer) {
	v.Name.ToCSS(p)
	if v.Type != "normal" {
		p.Delim('/', true)
		p.WriteString(v.Type)
	}
}

func parseContainer(p *Parser) (containerVal, error) {
	n, err := parseContainerNames(p)
	if err != nil {
		return containerVal{}, err
	}
	v := containerVal{Name: n, Type: "normal"}
	if p.Try(func(p *Parser) error { return p.ExpectDelim('/') }) == nil {
		t, err := parseEnum(p, "ContainerType")
		if err != nil {
			return v, err
		}
		v.Type = t
	}
	return v, nil
}

// containerHandler is shorthand_handler!(ContainerHandler -> Container).
// No container value has a compatibility condition, so it never flushes
// early.
type containerHandler struct {
	name   containerNames
	typ    string
	hasN   bool
	hasAny bool
}

func (h *containerHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	switch pr.propName() {
	case "container", "container-name", "container-type":
	default:
		return false
	}
	if pr.Unparsed {
		h.flush(dest)
		*dest = append(*dest, ctx.addUnparsedFallbacks(*pr))
		return true
	}
	if pr.Value == nil {
		return false
	}
	switch v := pr.Value.(type) {
	case containerVal:
		h.name, h.hasN, h.typ = v.Name, true, v.Type
	case containerNames:
		h.name, h.hasN = v, true
	case kwVal:
		h.typ = string(v)
	}
	h.hasAny = true
	return true
}

func (h *containerHandler) finalize(dest *[]Property, ctx *handlerContext) { h.flush(dest) }

func (h *containerHandler) flush(dest *[]Property) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	name, hasN, typ := h.name, h.hasN, h.typ
	h.name, h.hasN, h.typ = nil, false, ""
	if hasN && typ != "" {
		*dest = append(*dest, newProp("container", containerVal{name, typ}))
		return
	}
	if hasN {
		*dest = append(*dest, newProp("container-name", name))
	}
	if typ != "" {
		*dest = append(*dest, newProp("container-type", kwVal(typ)))
	}
}

// caretVal is Caret (shorthand_property!): color (ColorOrAuto) and shape,
// each printed unless it is its default (auto).
type caretVal struct{ Color, Shape Value }

func (v caretVal) ToCSS(p *Printer) {
	sp := false
	if !valuesEqual(v.Color, kwVal("auto")) {
		v.Color.ToCSS(p)
		sp = true
	}
	if !valuesEqual(v.Shape, kwVal("auto")) {
		if sp {
			p.WriteByte(' ')
		}
		v.Shape.ToCSS(p)
		sp = true
	}
	if !sp {
		v.Color.ToCSS(p)
	}
}

func (v caretVal) compatible(t Targets) bool { return valueCompatible(v.Color, t) }

func (v caretVal) necessaryFallbacks(t Targets) colorFallback { return necessaryFallbacks(v.Color, t) }

func (v caretVal) fallback(kind colorFallback) Value {
	return caretVal{Color: withFallback(v.Color, kind), Shape: v.Shape}
}

func parseColorOrAuto(p *Parser) (Value, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("auto") }) == nil {
		return kwVal("auto"), nil
	}
	c, err := ParseColor(p)
	return colorVal{c}, err
}

func parseCaret(p *Parser) (caretVal, error) {
	var color, shape Value
	for {
		if color == nil {
			if c, err := TryParse(p, parseColorOrAuto); err == nil {
				color = c
				continue
			}
		}
		if shape == nil {
			if s, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "CaretShape") }); err == nil {
				shape = kwVal(s)
				continue
			}
		}
		break
	}
	if color == nil {
		color = kwVal("auto")
	}
	if shape == nil {
		shape = kwVal("auto")
	}
	return caretVal{color, shape}, nil
}

// identOrKw is a derive(Parse) enum of keywords and a CustomIdent: the
// keywords are tried first.
func parseKeywordsOrCustomIdent(p *Parser, kws ...string) (Value, error) {
	if k, err := TryParse(p, func(p *Parser) (string, error) { return expectOneOf(p, kws...) }); err == nil {
		return kwVal(k), nil
	}
	id, err := parseCustomIdentStr(p)
	return identVal(id), err
}

// noneOrIdents is NoneOrCustomIdentList.
type noneOrIdents struct {
	None bool
	L    []string
}

func (v noneOrIdents) ToCSS(p *Printer) {
	if v.None {
		p.WriteString("none")
		return
	}
	for i, s := range v.L {
		if i > 0 {
			p.WriteByte(' ')
		}
		p.WriteIdent(s)
	}
}

func parseNoneOrIdents(p *Parser) (noneOrIdents, error) {
	var v noneOrIdents
	for {
		id, err := TryParse(p, parseCustomIdentStr)
		if err != nil {
			return v, nil
		}
		if id == "none" {
			if len(v.L) == 0 {
				return noneOrIdents{None: true}, nil
			}
			return v, errInvalidValue
		}
		v.L = append(v.L, id)
	}
}

// dashedIdentVal is a DashedIdent(Reference).
type dashedIdentVal string

func (v dashedIdentVal) ToCSS(p *Printer) { p.WriteDashedIdent(string(v)) }

// parseDashedIdent is DashedIdent::parse.
func parseDashedIdent(p *Parser) (string, error) {
	id, err := p.ExpectIdent()
	if err == nil && !strings.HasPrefix(id, "--") {
		err = errInvalidValue
	}
	return id, err
}

func init() {
	reg("container-name", func(p *Parser, _ PropertyID) (Value, error) { return parseContainerNames(p) })
	reg("container-type", func(p *Parser, _ PropertyID) (Value, error) {
		s, err := parseEnum(p, "ContainerType")
		return kwVal(s), err
	})
	reg("container", func(p *Parser, _ PropertyID) (Value, error) { return parseContainer(p) })
	reg("caret", func(p *Parser, _ PropertyID) (Value, error) { return parseCaret(p) })
	reg("view-transition-name", func(p *Parser, _ PropertyID) (Value, error) {
		return parseKeywordsOrCustomIdent(p, "none", "auto")
	})
	reg("view-transition-group", func(p *Parser, _ PropertyID) (Value, error) {
		return parseKeywordsOrCustomIdent(p, "normal", "contain", "nearest")
	})
	reg("view-transition-class", func(p *Parser, _ PropertyID) (Value, error) { return parseNoneOrIdents(p) })
	reg("font-palette", func(p *Parser, _ PropertyID) (Value, error) {
		id, err := parseDashedIdent(p)
		return dashedIdentVal(id), err
	})
}
