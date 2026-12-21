// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/flex.rs.

package lightningcss

type flexFlow struct{ Dir, Wrap string }

func (f flexFlow) ToCSS(p *Printer) {
	space := false
	if f.Dir != "row" || f.Wrap == "nowrap" {
		p.WriteString(f.Dir)
		space = true
	}
	if f.Wrap != "nowrap" {
		if space {
			p.WriteByte(' ')
		}
		p.WriteString(f.Wrap)
	}
}

func parseFlexFlow(p *Parser) (flexFlow, error) {
	var dir, wrap string
	for {
		if dir == "" {
			if v, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "FlexDirection") }); err == nil {
				dir = v
				continue
			}
		}
		if wrap == "" {
			if v, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "FlexWrap") }); err == nil {
				wrap = v
				continue
			}
		}
		break
	}
	if dir == "" {
		dir = "row"
	}
	if wrap == "" {
		wrap = "nowrap"
	}
	return flexFlow{dir, wrap}, nil
}

type flexShorthand struct {
	Grow, Shrink float32
	Basis        lpaVal
}

func (f flexShorthand) ToCSS(p *Printer) {
	if f.Grow == 0 && f.Shrink == 0 && f.Basis.Auto {
		p.WriteString("none")
		return
	}
	const (
		nonZero = iota
		zeroLength
		zeroPct
	)
	kind := nonZero
	if !f.Basis.Auto && f.Basis.N.Kind == nDim && f.Basis.N.V == 0 {
		kind = zeroLength
	} else if !f.Basis.Auto && f.Basis.N.Kind == nPct && f.Basis.N.V == 0 {
		kind = zeroPct
	}
	if f.Grow != 1 || f.Shrink != 1 || kind != nonZero {
		p.WriteNumber(f.Grow)
		if f.Shrink != 1 || kind == zeroLength {
			p.WriteByte(' ')
			p.WriteNumber(f.Shrink)
		}
	}
	if kind != zeroPct {
		if f.Grow != 1 || f.Shrink != 1 || kind == zeroLength {
			p.WriteByte(' ')
		}
		f.Basis.ToCSS(p)
	}
}

func parseFlexShorthand(p *Parser) (flexShorthand, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return flexShorthand{0, 0, lpaVal{Auto: true}}, nil
	}
	var grow, shrink *float32
	var basis *lpaVal
	for {
		if grow == nil {
			if v, err := TryParse(p, parseCSSNumber); err == nil {
				g := float32(v)
				grow = &g
				if s, err := TryParse(p, parseCSSNumber); err == nil {
					sf := float32(s)
					shrink = &sf
				}
				continue
			}
		}
		if basis == nil {
			if v, err := TryParse(p, parseLPA); err == nil {
				basis = &v
				continue
			}
		}
		break
	}
	f := flexShorthand{1, 1, lpaVal{N: Num{Kind: nPct, V: 0}}}
	if grow != nil {
		f.Grow = *grow
	}
	if shrink != nil {
		f.Shrink = *shrink
	}
	if basis != nil {
		f.Basis = *basis
	}
	return f, nil
}

// flexSlot is one Option<(T, VendorPrefix)> field of FlexHandler.
type flexSlot struct {
	v   Value
	vp  VendorPrefix
	set bool
}

var flexSlotNames = []string{"flex-direction", "box-orient", "box-direction", "flex-wrap", "box-lines", "flex-grow", "box-flex",
	"flex-positive", "flex-shrink", "flex-negative", "flex-basis", "flex-preferred-size", "order", "box-ordinal-group", "flex-order"}

var flexProps = func() map[string]bool {
	m := map[string]bool{"flex-flow": true, "flex": true}
	for _, n := range flexSlotNames {
		m[n] = true
	}
	return m
}()

type flexHandler struct {
	s      map[string]*flexSlot
	hasAny bool
}

func (h *flexHandler) slot(n string) *flexSlot {
	if h.s == nil {
		h.s = map[string]*flexSlot{}
		for _, k := range flexSlotNames {
			h.s[k] = &flexSlot{}
		}
	}
	return h.s[n]
}

func (h *flexHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if !flexProps[name] {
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
	vp := pr.ID.Prefix
	maybeFlush := func(n string, v Value) {
		if s := h.slot(n); s.set && !valuesEqual(s.v, v) && !s.vp.Contains(vp) {
			h.flush(dest, ctx)
		}
	}
	property := func(n string, v Value) {
		maybeFlush(n, v)
		if s := h.slot(n); s.set {
			s.v = v
			s.vp |= vp
		} else {
			*s = flexSlot{v, vp, true}
			h.hasAny = true
		}
	}
	clear := func(ns ...string) {
		if ctx.targets.Browsers != nil {
			for _, n := range ns {
				*h.slot(n) = flexSlot{}
			}
		}
	}
	switch name {
	case "flex-direction":
		clear("box-direction", "box-orient")
		property(name, pr.Value)
	case "flex-wrap":
		clear("box-lines")
		property(name, pr.Value)
	case "flex-flow":
		clear("box-direction", "box-orient")
		f := pr.Value.(flexFlow)
		property("flex-direction", kwVal(f.Dir))
		property("flex-wrap", kwVal(f.Wrap))
	case "flex-grow":
		clear("box-flex", "flex-positive")
		property(name, pr.Value)
	case "flex-shrink":
		clear("flex-negative")
		property(name, pr.Value)
	case "flex-basis":
		clear("flex-preferred-size")
		property(name, pr.Value)
	case "flex":
		clear("box-flex", "flex-positive", "flex-negative", "flex-preferred-size")
		f := pr.Value.(flexShorthand)
		maybeFlush("flex-grow", numberVal(f.Grow))
		maybeFlush("flex-shrink", numberVal(f.Shrink))
		maybeFlush("flex-basis", f.Basis)
		property("flex-grow", numberVal(f.Grow))
		property("flex-shrink", numberVal(f.Shrink))
		property("flex-basis", f.Basis)
	case "order":
		clear("box-ordinal-group", "flex-order")
		property(name, pr.Value)
	default:
		property(name, pr.Value)
	}
	return true
}

func (h *flexHandler) finalize(dest *[]Property, ctx *handlerContext) { h.flush(dest, ctx) }

// flex2009 converts a standard value to its 2009 (box-*) equivalent.
func flex2009(name string, v Value) (string, Value, bool) {
	switch name {
	case "flex-wrap":
		switch v.(kwVal) {
		case "nowrap":
			return "box-lines", kwVal("single"), true
		case "wrap":
			return "box-lines", kwVal("multiple"), true
		}
	case "order":
		return "box-ordinal-group", v, true
	}
	return "", nil, false
}

var flex2012 = map[string]string{"flex-grow": "flex-positive", "flex-shrink": "flex-negative", "flex-basis": "flex-preferred-size", "order": "flex-order"}

var flexFeature = map[string]string{"flex-direction": "FlexDirection", "flex-wrap": "FlexWrap", "flex-grow": "FlexGrow",
	"flex-shrink": "FlexShrink", "flex-basis": "FlexBasis", "order": "Order"}

func (h *flexHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	take := func(n string) flexSlot {
		s := h.slot(n)
		v := *s
		*s = flexSlot{}
		return v
	}
	s := map[string]flexSlot{}
	for _, n := range flexSlotNames {
		s[n] = take(n)
	}
	push := func(n string, v Value, vp VendorPrefix) { *dest = append(*dest, newPrefixedProp(n, v, vp)) }
	for _, n := range []string{"box-orient", "box-direction", "box-ordinal-group", "box-flex", "box-lines", "flex-positive",
		"flex-negative", "flex-preferred-size", "flex-order"} {
		if x := s[n]; x.set && x.vp != 0 {
			push(n, x.v, x.vp)
		}
	}
	prefixes2009 := func(feature string) VendorPrefix {
		var out VendorPrefix
		if ctx.targets.Browsers == nil {
			return 0
		}
		if isFlex2009(*ctx.targets.Browsers) {
			out |= PrefixWebKit
		}
		if ctx.targets.Prefixes(PrefixNone, feature).Contains(PrefixMoz) {
			out |= PrefixMoz
		}
		return out
	}
	if d := s["flex-direction"]; d.set {
		if p9 := prefixes2009("FlexDirection"); p9 != 0 {
			dir := string(d.v.(kwVal))
			orient, bdir := "horizontal", "normal"
			if dir == "column" || dir == "column-reverse" {
				orient = "vertical"
			}
			if dir == "row-reverse" || dir == "column-reverse" {
				bdir = "reverse"
			}
			push("box-orient", kwVal(orient), p9)
			push("box-direction", kwVal(bdir), p9)
		}
	}
	single := func(n string) {
		x := s[n]
		if !x.set || x.vp == 0 {
			return
		}
		prefix := ctx.targets.Prefixes(x.vp, flexFeature[n])
		if prefix.Contains(PrefixNone) && ctx.targets.Browsers != nil {
			var p9 VendorPrefix
			if isFlex2009(*ctx.targets.Browsers) {
				p9 |= PrefixWebKit
			}
			if prefix.Contains(PrefixMoz) {
				p9 |= PrefixMoz
			}
			if p9 != 0 && (n == "flex-wrap" || n == "order") {
				if ln, lv, ok := flex2009(n, x.v); ok {
					push(ln, lv, p9)
				}
			}
		}
		if l2012, ok := flex2012[n]; ok && prefix.Contains(PrefixMs) {
			push(l2012, x.v, PrefixMs)
			prefix &^= PrefixMs
		}
		prefix &^= PrefixMoz
		push(n, x.v, prefix)
	}
	if d, w := s["flex-direction"], s["flex-wrap"]; d.set && w.set {
		if inter := d.vp & w.vp; inter != 0 {
			prefix := ctx.targets.Prefixes(inter, "FlexFlow") &^ PrefixMoz
			push("flex-flow", flexFlow{string(d.v.(kwVal)), string(w.v.(kwVal))}, prefix)
			d.vp &^= inter
			w.vp &^= inter
			s["flex-direction"], s["flex-wrap"] = d, w
		}
	}
	single("flex-direction")
	single("flex-wrap")
	if g := s["flex-grow"]; g.set {
		if p9 := prefixes2009("FlexGrow"); p9 != 0 {
			push("box-flex", g.v, p9)
		}
	}
	if g, sh, b := s["flex-grow"], s["flex-shrink"], s["flex-basis"]; g.set && sh.set && b.set {
		if inter := g.vp & sh.vp & b.vp; inter != 0 {
			prefix := ctx.targets.Prefixes(inter, "Flex") &^ PrefixMoz
			push("flex", flexShorthand{float32(g.v.(numberVal)), float32(sh.v.(numberVal)), b.v.(lpaVal)}, prefix)
			g.vp &^= inter
			sh.vp &^= inter
			b.vp &^= inter
			s["flex-grow"], s["flex-shrink"], s["flex-basis"] = g, sh, b
		}
	}
	single("flex-grow")
	single("flex-shrink")
	single("flex-basis")
	single("order")
}

func init() {
	enum := func(e string) func(p *Parser, _ PropertyID) (Value, error) {
		return func(p *Parser, _ PropertyID) (Value, error) {
			s, err := parseEnum(p, e)
			return kwVal(s), err
		}
	}
	reg("flex-direction", enum("FlexDirection"))
	reg("flex-wrap", enum("FlexWrap"))
	reg("box-orient", enum("BoxOrient"))
	reg("box-direction", enum("BoxDirection"))
	reg("box-lines", enum("BoxLines"))
	reg("flex-flow", func(p *Parser, _ PropertyID) (Value, error) { return parseFlexFlow(p) })
	reg("flex", func(p *Parser, _ PropertyID) (Value, error) { return parseFlexShorthand(p) })
	reg("flex-basis flex-preferred-size", func(p *Parser, _ PropertyID) (Value, error) { return parseLPA(p) })
	reg("box-flex flex-positive flex-negative", func(p *Parser, _ PropertyID) (Value, error) { return parseCSSNumber(p) })
	reg("box-ordinal-group flex-order", func(p *Parser, _ PropertyID) (Value, error) { return parseInteger(p) })
}
