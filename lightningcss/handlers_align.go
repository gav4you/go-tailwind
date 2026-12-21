// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/align.rs.
//
// Every alignment value prints as its canonical keyword sequence ("safe
// center", "last baseline", "legacy left"), so values are kept as that
// normalised string (kwVal) and compared as strings.

package lightningcss

import "strings"

type alignKind uint8

const (
	akAlignContent alignKind = iota
	akJustifyContent
	akAlignSelf
	akJustifySelf
	akAlignItems
	akJustifyItems
)

func expectOneOf(p *Parser, words ...string) (string, error) {
	id, err := p.ExpectIdent()
	if err != nil {
		return "", err
	}
	l := strings.ToLower(id)
	for _, w := range words {
		if l == w {
			return l, nil
		}
	}
	return "", errInvalidValue
}

func parseBaselinePosition(p *Parser) (string, error) {
	w, err := expectOneOf(p, "baseline", "first", "last")
	if err != nil {
		return "", err
	}
	switch w {
	case "first":
		return "baseline", p.ExpectIdentMatching("baseline")
	case "last":
		return "last baseline", p.ExpectIdentMatching("baseline")
	}
	return "baseline", nil
}

func parseLegacyJustify(p *Parser) (string, error) {
	w, err := expectOneOf(p, "legacy", "left", "right", "center")
	if err != nil {
		return "", err
	}
	if w == "legacy" {
		x, err := expectOneOf(p, "left", "right", "center")
		return "legacy " + x, err
	}
	return "legacy " + w, p.ExpectIdentMatching("legacy")
}

func parseAlignValue(p *Parser, k alignKind) (kwVal, error) {
	var units []string
	switch k {
	case akAlignContent, akJustifyContent:
		units = []string{"normal"}
	case akAlignSelf, akJustifySelf:
		units = []string{"auto", "normal", "stretch"}
	default:
		units = []string{"normal", "stretch"}
	}
	if w, err := TryParse(p, func(p *Parser) (string, error) { return expectOneOf(p, units...) }); err == nil {
		return kwVal(w), nil
	}
	if k != akJustifyContent {
		if b, err := TryParse(p, parseBaselinePosition); err == nil {
			return kwVal(b), nil
		}
	}
	if k == akJustifyItems {
		if b, err := TryParse(p, parseLegacyJustify); err == nil {
			return kwVal(b), nil
		}
	}
	content := k == akAlignContent || k == akJustifyContent
	if content {
		if d, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "ContentDistribution") }); err == nil {
			return kwVal(d), nil
		}
	}
	overflow, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "OverflowPosition") })
	if err != nil {
		overflow = ""
	}
	pre := ""
	if overflow != "" {
		pre = overflow + " "
	}
	posEnum := "SelfPosition"
	if content {
		posEnum = "ContentPosition"
	}
	if v, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, posEnum) }); err == nil {
		return kwVal(pre + v), nil
	}
	if k == akJustifyContent || k == akJustifySelf || k == akJustifyItems {
		w, err := expectOneOf(p, "left", "right")
		return kwVal(pre + w), err
	}
	return "", errInvalidValue
}

// placeVal is PlaceContent / PlaceSelf / PlaceItems.
type placeVal struct {
	Kind           string // content, self, items
	Align, Justify kwVal
}

func (v placeVal) ToCSS(p *Printer) {
	p.WriteString(string(v.Align))
	equal := false
	switch v.Kind {
	case "content":
		equal = v.Align == v.Justify
	default:
		switch v.Justify {
		case "auto":
			equal = v.Kind == "self"
		case "normal", "stretch":
			equal = v.Align == "normal"
		default:
			equal = v.Align == v.Justify && v.Align != "auto" && v.Align != "stretch" && v.Align != "normal"
		}
	}
	if !equal {
		p.WriteByte(' ')
		p.WriteString(string(v.Justify))
	}
}

func parsePlace(p *Parser, kind string) (placeVal, error) {
	ak, jk := akAlignContent, akJustifyContent
	switch kind {
	case "self":
		ak, jk = akAlignSelf, akJustifySelf
	case "items":
		ak, jk = akAlignItems, akJustifyItems
	}
	a, err := parseAlignValue(p, ak)
	if err != nil {
		return placeVal{}, err
	}
	j, err := TryParse(p, func(p *Parser) (kwVal, error) { return parseAlignValue(p, jk) })
	if err != nil {
		j = a
		if kind == "content" && strings.HasSuffix(string(a), "baseline") {
			j = "start"
		}
	}
	return placeVal{kind, a, j}, nil
}

// ---- 2009 / 2012 conversions (FromStandard) ----

func alignFromStandard(target string, v kwVal) (kwVal, bool) {
	s := string(v)
	pos := map[string]string{"start": "start", "flex-start": "start", "end": "end", "flex-end": "end", "center": "center"}
	if r, ok := pos[s]; ok {
		return kwVal(r), true
	}
	switch target {
	case "box-align", "flex-align":
		if s == "stretch" {
			return "stretch", true
		}
	case "box-pack":
		if s == "space-between" {
			return "justify", true
		}
	case "flex-pack":
		switch s {
		case "space-between":
			return "justify", true
		case "space-around":
			return "distribute", true
		}
	case "flex-item-align":
		if s == "auto" || s == "stretch" {
			return v, true
		}
	case "flex-line-pack":
		switch s {
		case "space-between":
			return "justify", true
		case "space-around":
			return "distribute", true
		case "stretch":
			return "stretch", true
		}
	}
	return "", false
}

// ---- handler ----

type alignSlot struct {
	v   Value
	vp  VendorPrefix
	set bool
}

var alignSlotNames = []string{"align-content", "flex-line-pack", "justify-content", "box-pack", "flex-pack", "align-self",
	"flex-item-align", "justify-self", "align-items", "box-align", "flex-align", "justify-items", "row-gap", "column-gap"}

var alignProps = func() map[string]bool {
	m := map[string]bool{"place-content": true, "place-self": true, "place-items": true, "gap": true}
	for _, n := range alignSlotNames {
		m[n] = true
	}
	return m
}()

type alignHandler struct {
	s      map[string]*alignSlot
	hasAny bool
}

func (h *alignHandler) slot(n string) *alignSlot {
	if h.s == nil {
		h.s = map[string]*alignSlot{}
		for _, k := range alignSlotNames {
			h.s[k] = &alignSlot{}
		}
	}
	return h.s[n]
}

func (h *alignHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if !alignProps[name] {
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
	maybeFlush := func(n string, v Value, vp VendorPrefix) {
		if s := h.slot(n); s.set && !valuesEqual(s.v, v) && !s.vp.Contains(vp) {
			h.flush(dest, ctx)
		}
	}
	property := func(n string, v Value, vp VendorPrefix) {
		maybeFlush(n, v, vp)
		if s := h.slot(n); s.set {
			s.v = v
			s.vp |= vp
		} else {
			*s = alignSlot{v, vp, true}
			h.hasAny = true
		}
	}
	plain := func(n string, v Value) {
		*h.slot(n) = alignSlot{v: v, set: true}
		h.hasAny = true
	}
	clear := func(ns ...string) {
		for _, n := range ns {
			*h.slot(n) = alignSlot{}
		}
	}
	vp := pr.ID.Prefix
	switch name {
	case "align-content":
		clear("flex-line-pack")
		property(name, pr.Value, vp)
	case "justify-content":
		clear("box-pack", "flex-pack")
		property(name, pr.Value, vp)
	case "place-content":
		clear("flex-line-pack", "box-pack", "flex-pack")
		v := pr.Value.(placeVal)
		maybeFlush("align-content", v.Align, PrefixNone)
		maybeFlush("justify-content", v.Justify, PrefixNone)
		property("align-content", v.Align, PrefixNone)
		property("justify-content", v.Justify, PrefixNone)
	case "align-self":
		clear("flex-item-align")
		property(name, pr.Value, vp)
	case "justify-self", "justify-items", "row-gap", "column-gap":
		plain(name, pr.Value)
	case "place-self":
		clear("flex-item-align")
		v := pr.Value.(placeVal)
		property("align-self", v.Align, PrefixNone)
		plain("justify-self", v.Justify)
	case "align-items":
		clear("box-align", "flex-align")
		property(name, pr.Value, vp)
	case "place-items":
		clear("box-align", "flex-align")
		v := pr.Value.(placeVal)
		property("align-items", v.Align, PrefixNone)
		plain("justify-items", v.Justify)
	case "gap":
		v := pr.Value.(pairVal)
		plain("row-gap", v[0])
		plain("column-gap", v[1])
	default:
		property(name, pr.Value, vp)
	}
	return true
}

func (h *alignHandler) finalize(dest *[]Property, ctx *handlerContext) { h.flush(dest, ctx) }

var alignFeature = map[string]string{"align-content": "AlignContent", "justify-content": "JustifyContent",
	"align-self": "AlignSelf", "align-items": "AlignItems"}

func (h *alignHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	s := map[string]alignSlot{}
	for _, n := range alignSlotNames {
		s[n] = *h.slot(n)
		*h.slot(n) = alignSlot{}
	}
	push := func(n string, v Value, vp VendorPrefix) { *dest = append(*dest, newPrefixedProp(n, v, vp)) }
	prefixes := func(n string) VendorPrefix {
		return ctx.targets.Prefixes(PrefixNone, alignFeature[n]) &^ (PrefixMoz | PrefixMs)
	}
	standard := func(n string) {
		x := s[n]
		if !x.set {
			return
		}
		prefix := x.vp
		if prefix.Contains(PrefixNone) {
			prefix = prefixes(n)
		}
		push(n, x.v, prefix)
	}
	legacy := func(n, p2009, p2012 string) {
		x := s[n]
		if !x.set {
			return
		}
		prefix := ctx.targets.Prefixes(x.vp, alignFeature[n])
		if prefix.Contains(PrefixNone) && p2009 != "" && ctx.targets.Browsers != nil {
			var p9 VendorPrefix
			if isFlex2009(*ctx.targets.Browsers) {
				p9 |= PrefixWebKit
			}
			if prefix.Contains(PrefixMoz) {
				p9 |= PrefixMoz
			}
			if p9 != 0 {
				if v, ok := alignFromStandard(p2009, x.v.(kwVal)); ok {
					push(p2009, v, p9)
				}
			}
		}
		if prefix.Contains(PrefixMs) {
			if v, ok := alignFromStandard(p2012, x.v.(kwVal)); ok {
				push(p2012, v, PrefixMs)
			}
		}
	}
	shorthand := func(kind, alignN, justifyN string, justifyPrefixed bool) {
		a, j := s[alignN], s[justifyN]
		if !a.set || !j.set {
			return
		}
		inter := a.vp
		if justifyPrefixed {
			inter &= j.vp
		}
		if !inter.Contains(PrefixNone) {
			return
		}
		if ap := prefixes(alignN) &^ PrefixNone; ap != 0 {
			push(alignN, a.v, ap)
		}
		if justifyPrefixed {
			if jp := prefixes(justifyN) &^ PrefixNone; jp != 0 {
				push(justifyN, j.v, jp)
			}
		}
		*dest = append(*dest, newProp("place-"+kind, placeVal{kind, a.v.(kwVal), j.v.(kwVal)}))
		s[alignN], s[justifyN] = alignSlot{}, alignSlot{}
	}
	for _, n := range []string{"box-align", "box-pack", "flex-pack", "flex-align", "flex-item-align", "flex-line-pack"} {
		if x := s[n]; x.set {
			push(n, x.v, x.vp)
		}
	}
	legacy("align-content", "", "flex-line-pack")
	legacy("justify-content", "box-pack", "flex-pack")
	if ctx.targets.IsCompatible("PlaceContent") {
		shorthand("content", "align-content", "justify-content", true)
	}
	standard("align-content")
	standard("justify-content")
	legacy("align-self", "", "flex-item-align")
	if ctx.targets.IsCompatible("PlaceSelf") {
		shorthand("self", "align-self", "justify-self", false)
	}
	standard("align-self")
	if x := s["justify-self"]; x.set {
		push("justify-self", x.v, PrefixNone)
	}
	legacy("align-items", "box-align", "flex-align")
	if ctx.targets.IsCompatible("PlaceItems") {
		shorthand("items", "align-items", "justify-items", false)
	}
	standard("align-items")
	if x := s["justify-items"]; x.set {
		push("justify-items", x.v, PrefixNone)
	}
	r, c := s["row-gap"], s["column-gap"]
	if r.set && c.set {
		*dest = append(*dest, newProp("gap", gapPair{r.v, c.v}))
	} else {
		if r.set {
			push("row-gap", r.v, PrefixNone)
		}
		if c.set {
			push("column-gap", c.v, PrefixNone)
		}
	}
}

// gapPair is Gap {row, column}: the column is omitted when equal.
type gapPair [2]Value

func (g gapPair) ToCSS(p *Printer) {
	g[0].ToCSS(p)
	if !valuesEqual(g[0], g[1]) {
		p.WriteByte(' ')
		g[1].ToCSS(p)
	}
}

func parseGapValue(p *Parser) (Value, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("normal") }) == nil {
		return kwVal("normal"), nil
	}
	n, err := parseNum(p, vtLengthPct)
	return numVal{N: n}, err
}

func init() {
	alignReg := func(names string, k alignKind) {
		reg(names, func(p *Parser, _ PropertyID) (Value, error) { return parseAlignValue(p, k) })
	}
	alignReg("align-content", akAlignContent)
	alignReg("justify-content", akJustifyContent)
	alignReg("align-self", akAlignSelf)
	alignReg("justify-self", akJustifySelf)
	alignReg("align-items", akAlignItems)
	alignReg("justify-items", akJustifyItems)
	for _, k := range []string{"content", "self", "items"} {
		k := k
		reg("place-"+k, func(p *Parser, _ PropertyID) (Value, error) { return parsePlace(p, k) })
	}
	enum := func(e string) func(p *Parser, _ PropertyID) (Value, error) {
		return func(p *Parser, _ PropertyID) (Value, error) {
			s, err := parseEnum(p, e)
			return kwVal(s), err
		}
	}
	reg("box-align flex-align", enum("BoxAlign"))
	reg("box-pack", enum("BoxPack"))
	reg("flex-pack", enum("FlexPack"))
	reg("flex-item-align", enum("FlexItemAlign"))
	reg("flex-line-pack", enum("FlexLinePack"))
	reg("row-gap column-gap", func(p *Parser, _ PropertyID) (Value, error) { return parseGapValue(p) })
	reg("gap", func(p *Parser, _ PropertyID) (Value, error) {
		r, err := parseGapValue(p)
		if err != nil {
			return nil, err
		}
		c, err := TryParse(p, parseGapValue)
		if err != nil {
			c = r
		}
		return pairVal{r, c}, nil
	})
}
