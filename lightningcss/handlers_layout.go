// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/display.rs,
// position.rs and overflow.rs (values and handlers).

package lightningcss

import "strings"

// displayVal is Display: a DisplayKeyword (Kw set) or a DisplayPair.
type displayVal struct {
	Kw       string
	Outside  string // block, inline, run-in
	Inside   string // flow, flow-root, table, flex, box, grid, ruby
	InsideVP VendorPrefix
	ListItem bool
}

func (d displayVal) ToCSS(p *Printer) {
	if d.Kw != "" {
		p.WriteString(d.Kw)
		return
	}
	if d.Outside == "inline" && !d.ListItem {
		switch d.Inside {
		case "flow-root":
			p.WriteString("inline-block")
			return
		case "table":
			p.WriteString("inline-table")
			return
		case "flex":
			p.WriteString(d.InsideVP.String())
			if d.InsideVP == PrefixMs {
				p.WriteString("inline-flexbox")
			} else {
				p.WriteString("inline-flex")
			}
			return
		case "box":
			p.WriteString(d.InsideVP.String())
			p.WriteString("inline-box")
			return
		case "grid":
			p.WriteString("inline-grid")
			return
		}
	}
	defOutside := "block"
	if d.Inside == "ruby" {
		defOutside = "inline"
	}
	needsSpace := false
	if d.Outside != defOutside || (d.Inside == "flow" && !d.ListItem) {
		p.WriteString(d.Outside)
		needsSpace = true
	}
	if d.Inside != "flow" {
		if needsSpace {
			p.WriteByte(' ')
		}
		p.writeDisplayInside(d.Inside, d.InsideVP)
		needsSpace = true
	}
	if d.ListItem {
		if needsSpace {
			p.WriteByte(' ')
		}
		p.WriteString("list-item")
	}
}

func (p *Printer) writeDisplayInside(inside string, vp VendorPrefix) {
	switch inside {
	case "flex":
		p.WriteString(vp.String())
		if vp == PrefixMs {
			p.WriteString("flexbox")
		} else {
			p.WriteString("flex")
		}
	case "box":
		p.WriteString(vp.String())
		p.WriteString("box")
	default:
		p.WriteString(inside)
	}
}

func parseDisplayInside(p *Parser) (string, VendorPrefix, error) {
	id, err := p.ExpectIdent()
	if err != nil {
		return "", 0, err
	}
	switch strings.ToLower(id) {
	case "flow", "flow-root", "table", "grid", "ruby":
		return strings.ToLower(id), 0, nil
	case "flex":
		return "flex", PrefixNone, nil
	case "-webkit-flex":
		return "flex", PrefixWebKit, nil
	case "-ms-flexbox":
		return "flex", PrefixMs, nil
	case "-webkit-box":
		return "box", PrefixWebKit, nil
	case "-moz-box":
		return "box", PrefixMoz, nil
	}
	return "", 0, errInvalidValue
}

func parseDisplay(p *Parser) (displayVal, error) {
	if kw, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "DisplayKeyword") }); err == nil {
		return displayVal{Kw: kw}, nil
	}
	listItem := false
	outside, inside := "", ""
	var vp VendorPrefix
	for {
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("list-item") }) == nil {
			listItem = true
			continue
		}
		if outside == "" {
			if o, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "DisplayOutside") }); err == nil {
				outside = o
				continue
			}
		}
		if inside == "" {
			type iv struct {
				s  string
				vp VendorPrefix
			}
			if i, err := TryParse(p, func(p *Parser) (iv, error) {
				s, vp, err := parseDisplayInside(p)
				return iv{s, vp}, err
			}); err == nil {
				inside, vp = i.s, i.vp
				continue
			}
		}
		break
	}
	if listItem || inside != "" || outside != "" {
		if inside == "" {
			inside = "flow"
		}
		if outside == "" {
			outside = "block"
			if inside == "ruby" {
				outside = "inline"
			}
		}
		if listItem && inside != "flow" && inside != "flow-root" {
			return displayVal{}, errInvalidValue
		}
		return displayVal{Outside: outside, Inside: inside, InsideVP: vp, ListItem: listItem}, nil
	}
	id, err := p.ExpectIdent()
	if err != nil {
		return displayVal{}, err
	}
	in := func(inside string, vp VendorPrefix) (displayVal, error) {
		return displayVal{Outside: "inline", Inside: inside, InsideVP: vp}, nil
	}
	switch strings.ToLower(id) {
	case "inline-block":
		return in("flow-root", 0)
	case "inline-table":
		return in("table", 0)
	case "inline-flex":
		return in("flex", PrefixNone)
	case "-webkit-inline-flex":
		return in("flex", PrefixWebKit)
	case "-ms-inline-flexbox":
		return in("flex", PrefixMs)
	case "-webkit-inline-box":
		return in("box", PrefixWebKit)
	case "-moz-inline-box":
		return in("box", PrefixMoz)
	case "inline-grid":
		return in("grid", 0)
	}
	return displayVal{}, errInvalidValue
}

func insideEquivalent(a, b displayVal) bool {
	fb := func(s string) bool { return s == "flex" || s == "box" }
	if fb(a.Inside) && fb(b.Inside) {
		return true
	}
	return a.Inside == b.Inside && a.InsideVP == b.InsideVP
}

type displayHandler struct {
	decls   []Property
	display *displayVal
}

func (h *displayHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	if pr.typed("display") {
		nv := pr.Value.(displayVal)
		if h.display != nil && h.display.Kw == "" && nv.Kw == "" {
			cur := *h.display
			sameInside := cur.Inside == nv.Inside && cur.InsideVP == nv.InsideVP
			if cur.Outside == nv.Outside && cur.ListItem == nv.ListItem && !sameInside && insideEquivalent(cur, nv) {
				newIsFlex := nv.Inside == "flex" && nv.InsideVP == PrefixNone
				curIsFlex := cur.Inside == "flex" && cur.InsideVP == PrefixNone
				if ctx.targets.Browsers != nil && newIsFlex {
					h.decls = nil
				} else if ctx.targets.Browsers == nil || !curIsFlex {
					h.decls = append(h.decls, newProp("display", cur))
				}
			}
		}
		h.display = &nv
		return true
	}
	if pr.unparsedOf("display") {
		h.finalize(dest, ctx)
		*dest = append(*dest, *pr)
		return true
	}
	return false
}

func (h *displayHandler) finalize(dest *[]Property, ctx *handlerContext) {
	if h.display == nil {
		return
	}
	*dest = append(*dest, h.decls...)
	h.decls = nil
	d := *h.display
	h.display = nil
	if d.Kw == "" && d.Inside == "flex" && d.InsideVP == PrefixNone {
		prefixes := ctx.targets.Prefixes(PrefixNone, "DisplayFlex")
		pair := func(inside string, vp VendorPrefix) {
			*dest = append(*dest, newProp("display", displayVal{Outside: d.Outside, Inside: inside, InsideVP: vp}))
		}
		if ctx.targets.Browsers != nil && isFlex2009(*ctx.targets.Browsers) {
			if prefixes.Contains(PrefixWebKit) {
				pair("box", PrefixWebKit)
			}
			if prefixes.Contains(PrefixMoz) {
				pair("box", PrefixMoz)
			}
		}
		if prefixes.Contains(PrefixWebKit) {
			pair("flex", PrefixWebKit)
		}
		if prefixes.Contains(PrefixMs) {
			pair("flex", PrefixMs)
		}
	}
	*dest = append(*dest, newProp("display", d))
}

// positionVal is Position.
type positionVal struct {
	Kw string
	VP VendorPrefix // sticky
}

func (v positionVal) ToCSS(p *Printer) {
	if v.Kw == "sticky" {
		p.WriteString(v.VP.String())
	}
	p.WriteString(v.Kw)
}

func parsePosition(p *Parser) (positionVal, error) {
	id, err := p.ExpectIdent()
	if err != nil {
		return positionVal{}, err
	}
	switch l := strings.ToLower(id); l {
	case "static", "relative", "absolute", "fixed":
		return positionVal{Kw: l}, nil
	case "sticky":
		return positionVal{Kw: "sticky", VP: PrefixNone}, nil
	case "-webkit-sticky":
		return positionVal{Kw: "sticky", VP: PrefixWebKit}, nil
	}
	return positionVal{}, errInvalidValue
}

type positionHandler struct{ pos *positionVal }

func (h *positionHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	if !pr.typed("position") {
		return false
	}
	nv := pr.Value.(positionVal)
	if h.pos != nil && h.pos.Kw == "sticky" && nv.Kw == "sticky" {
		h.pos.VP |= nv.VP
	} else {
		h.pos = &nv
	}
	return true
}

func (h *positionHandler) finalize(dest *[]Property, ctx *handlerContext) {
	if h.pos == nil {
		return
	}
	pos := *h.pos
	h.pos = nil
	if pos.Kw == "sticky" {
		prefix := ctx.targets.Prefixes(pos.VP, "Sticky")
		if prefix.Contains(PrefixWebKit) {
			*dest = append(*dest, newProp("position", positionVal{Kw: "sticky", VP: PrefixWebKit}))
		}
		if prefix.Contains(PrefixNone) {
			*dest = append(*dest, newProp("position", positionVal{Kw: "sticky", VP: PrefixNone}))
		}
		return
	}
	*dest = append(*dest, newProp("position", pos))
}

type overflowHandler struct{ x, y string }

func (h *overflowHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	switch {
	case pr.typed("overflow-x"):
		h.x = string(pr.Value.(kwVal))
	case pr.typed("overflow-y"):
		h.y = string(pr.Value.(kwVal))
	case pr.typed("overflow"):
		v := pr.Value.(pairVal)
		h.x, h.y = string(v[0].(kwVal)), string(v[1].(kwVal))
	case pr.unparsedOf("overflow-x", "overflow-y", "overflow"):
		h.finalize(dest, ctx)
		*dest = append(*dest, *pr)
	default:
		return false
	}
	return true
}

func (h *overflowHandler) finalize(dest *[]Property, ctx *handlerContext) {
	if h.x == "" && h.y == "" {
		return
	}
	x, y := h.x, h.y
	h.x, h.y = "", ""
	if x != "" && y != "" && (x == y || ctx.targets.IsCompatible("OverflowShorthand")) {
		*dest = append(*dest, newProp("overflow", pairVal{kwVal(x), kwVal(y)}))
		return
	}
	if x != "" {
		*dest = append(*dest, newProp("overflow-x", kwVal(x)))
	}
	if y != "" {
		*dest = append(*dest, newProp("overflow-y", kwVal(y)))
	}
}

// intVal is CSSInteger.
type intVal int32

func (v intVal) ToCSS(p *Printer) { p.WriteInteger(int32(v)) }

func parseInteger(p *Parser) (intVal, error) {
	i, err := p.ExpectInteger()
	return intVal(i), err
}

func init() {
	reg("display", func(p *Parser, _ PropertyID) (Value, error) { return parseDisplay(p) })
	reg("position", func(p *Parser, _ PropertyID) (Value, error) { return parsePosition(p) })
	ok := func(p *Parser) (Value, error) {
		s, err := parseEnum(p, "OverflowKeyword")
		return kwVal(s), err
	}
	reg("overflow-x overflow-y", func(p *Parser, _ PropertyID) (Value, error) { return ok(p) })
	reg("overflow", func(p *Parser, _ PropertyID) (Value, error) {
		x, err := ok(p)
		if err != nil {
			return nil, err
		}
		y, err := TryParse(p, ok)
		if err != nil {
			y = x
		}
		return pairVal{x, y}, nil
	})
	reg("z-index", func(p *Parser, _ PropertyID) (Value, error) {
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("auto") }) == nil {
			return kwVal("auto"), nil
		}
		return parseInteger(p)
	})
}
