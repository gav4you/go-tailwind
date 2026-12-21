// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/values/easing.rs,
// src/values/time.rs (parsing) and src/properties/transition.rs. Logical
// property expansion in transition-property is not ported: the targets
// support logical properties.

package lightningcss

import (
	"strconv"
	"strings"
)

// ---- time ----

type timeVal struct {
	V    float32
	Unit string // "s" or "ms"
}

func (t timeVal) ToCSS(p *Printer) { p.WriteTime(t.V, t.Unit) }
func (t timeVal) isZero() bool     { return t.V == 0 }

func parseTime(p *Parser) (timeVal, error) {
	tok, err := p.Next()
	if err != nil {
		return timeVal{}, err
	}
	if tok.Type == TDimension {
		switch u := strings.ToLower(tok.Unit); u {
		case "s", "ms":
			return timeVal{V: tok.Num, Unit: u}, nil
		}
	}
	return timeVal{}, errUnexpected(tok)
}

// ---- easing ----

type easingVal struct {
	Kind           string // linear, ease, ease-in, ease-out, ease-in-out, cubic-bezier, steps
	X1, Y1, X2, Y2 float32
	Count          int32
	Pos            string // start, end, jump-none, jump-both
}

func (e easingVal) isCubic(x1, y1, x2, y2 float32) bool {
	return e.Kind == "cubic-bezier" && e.X1 == x1 && e.Y1 == y1 && e.X2 == x2 && e.Y2 == y2
}

func (e easingVal) isEase() bool { return e.Kind == "ease" || e.isCubic(0.25, 0.1, 0.25, 1) }

func (e easingVal) ToCSS(p *Printer) {
	switch {
	case e.Kind != "cubic-bezier" && e.Kind != "steps":
		p.WriteString(e.Kind)
	case e.isEase():
		p.WriteString("ease")
	case e.isCubic(0.42, 0, 1, 1):
		p.WriteString("ease-in")
	case e.isCubic(0, 0, 0.58, 1):
		p.WriteString("ease-out")
	case e.isCubic(0.42, 0, 0.58, 1):
		p.WriteString("ease-in-out")
	case e.Kind == "cubic-bezier":
		p.WriteString("cubic-bezier(")
		p.WriteNumber(e.X1)
		p.Delim(',', false)
		p.WriteNumber(e.Y1)
		p.Delim(',', false)
		p.WriteNumber(e.X2)
		p.Delim(',', false)
		p.WriteNumber(e.Y2)
		p.WriteByte(')')
	case e.Count == 1 && e.Pos == "start":
		p.WriteString("step-start")
	case e.Count == 1 && e.Pos == "end":
		p.WriteString("step-end")
	default:
		p.WriteString("steps(")
		p.WriteString(strconv.Itoa(int(e.Count)))
		p.Delim(',', false)
		p.WriteString(e.Pos)
		p.WriteByte(')')
	}
}

func parseEasing(p *Parser) (easingVal, error) {
	if id, err := TryParse(p, func(p *Parser) (string, error) { return p.ExpectIdent() }); err == nil {
		switch l := strings.ToLower(id); l {
		case "linear", "ease", "ease-in", "ease-out", "ease-in-out":
			return easingVal{Kind: l}, nil
		case "step-start":
			return easingVal{Kind: "steps", Count: 1, Pos: "start"}, nil
		case "step-end":
			return easingVal{Kind: "steps", Count: 1, Pos: "end"}, nil
		}
		return easingVal{}, errInvalidValue
	}
	f, err := p.ExpectFunction()
	if err != nil {
		return easingVal{}, err
	}
	name := strings.ToLower(f)
	return ParseNestedBlock(p, func(p *Parser) (easingVal, error) {
		switch name {
		case "cubic-bezier":
			var xs [4]float32
			for i := range xs {
				if i > 0 {
					if err := p.ExpectComma(); err != nil {
						return easingVal{}, err
					}
				}
				n, err := parseCSSNumber(p)
				if err != nil {
					return easingVal{}, err
				}
				xs[i] = float32(n)
			}
			return easingVal{Kind: "cubic-bezier", X1: xs[0], Y1: xs[1], X2: xs[2], Y2: xs[3]}, nil
		case "steps":
			n, err := parseInteger(p)
			if err != nil {
				return easingVal{}, err
			}
			pos, err := TryParse(p, func(p *Parser) (string, error) {
				if err := p.ExpectComma(); err != nil {
					return "", err
				}
				w, err := expectOneOf(p, "start", "end", "jump-start", "jump-end", "jump-none", "jump-both")
				return strings.TrimPrefix(w, "jump-"), err
			})
			if err != nil {
				pos = "end"
			}
			if pos == "none" || pos == "both" {
				pos = "jump-" + pos
			}
			return easingVal{Kind: "steps", Count: int32(n), Pos: pos}, nil
		}
		return easingVal{}, errInvalidValue
	})
}

// ---- property ids ----

// propIdVal is a PropertyId value (transition-property). Printing writes
// one entry per prefix.
type propIdVal struct{ ID PropertyID }

func (v propIdVal) prefix() VendorPrefix {
	if v.ID.Info != nil && v.ID.Info.Prefixed {
		return v.ID.Prefix
	}
	return 0
}

func (v propIdVal) withPrefix(vp VendorPrefix) propIdVal {
	if v.ID.Info != nil && v.ID.Info.Prefixed {
		v.ID.Prefix = vp
	}
	return v
}

func (v propIdVal) ToCSS(p *Printer) {
	name := v.ID.name()
	first := true
	v.prefix().OrNone().each(func(q VendorPrefix) {
		if !first {
			p.Delim(',', false)
		}
		first = false
		p.WriteString(q.String())
		p.WriteString(name)
	})
}

// setPrefixesForTargets is PropertyId::set_prefixes_for_targets.
func (v *propIdVal) setPrefixesForTargets(t Targets) {
	if v.ID.Info != nil && v.ID.Info.Prefixed && v.ID.Info.Unprefixed {
		v.ID.Prefix = t.Prefixes(v.ID.Prefix, v.ID.Info.Variant)
	}
}

func parsePropertyIdVal(p *Parser) (propIdVal, error) {
	id, err := p.ExpectIdent()
	if err != nil {
		return propIdVal{}, err
	}
	pid := propertyIDFromName(id)
	if pid.Info == nil && !pid.All {
		rest := strings.ToLower(id)
		for _, pre := range []string{"-webkit-", "-moz-", "-o-", "-ms-"} {
			if strings.HasPrefix(rest, pre) {
				rest = rest[len(pre):]
				break
			}
		}
		if rest == "all" {
			pid = PropertyID{All: true}
		}
	}
	return propIdVal{pid}, nil
}

func mergeProperties(ids []propIdVal) []propIdVal {
	var out []propIdVal
	for _, x := range ids {
		found := false
		for i := range out {
			if valuesEqual(out[i].withPrefix(0), x.withPrefix(0)) && out[i].ID.Info == x.ID.Info {
				out[i] = out[i].withPrefix(out[i].prefix() | x.prefix())
				found = true
				break
			}
		}
		if !found {
			out = append(out, x)
		}
	}
	return out
}

// ---- transition ----

type transitionVal struct {
	Prop       propIdVal
	Dur, Delay timeVal
	Easing     easingVal
}

func (t transitionVal) ToCSS(p *Printer) {
	t.Prop.ToCSS(p)
	if !t.Dur.isZero() || !t.Delay.isZero() {
		p.WriteByte(' ')
		t.Dur.ToCSS(p)
	}
	if !t.Easing.isEase() {
		p.WriteByte(' ')
		t.Easing.ToCSS(p)
	}
	if !t.Delay.isZero() {
		p.WriteByte(' ')
		t.Delay.ToCSS(p)
	}
}

func parseTransition(p *Parser) (transitionVal, error) {
	var prop *propIdVal
	var dur, delay *timeVal
	var easing *easingVal
	for {
		if dur == nil {
			if v, err := TryParse(p, parseTime); err == nil {
				dur = &v
				continue
			}
		}
		if easing == nil {
			if v, err := TryParse(p, parseEasing); err == nil {
				easing = &v
				continue
			}
		}
		if delay == nil {
			if v, err := TryParse(p, parseTime); err == nil {
				delay = &v
				continue
			}
		}
		if prop == nil {
			if v, err := TryParse(p, parsePropertyIdVal); err == nil {
				prop = &v
				continue
			}
		}
		break
	}
	t := transitionVal{Prop: propIdVal{PropertyID{All: true}}, Dur: timeVal{0, "s"}, Delay: timeVal{0, "s"}, Easing: easingVal{Kind: "ease"}}
	if prop != nil {
		t.Prop = *prop
	}
	if dur != nil {
		t.Dur = *dur
	}
	if delay != nil {
		t.Delay = *delay
	}
	if easing != nil {
		t.Easing = *easing
	}
	return t, nil
}

type transitionHandler struct {
	props                  []propIdVal
	durs, delays           []timeVal
	easings                []easingVal
	pVP, dVP, lVP, eVP     VendorPrefix
	hasP, hasD, hasL, hasE bool
	hasAny                 bool
}

var transitionProps = map[string]bool{"transition-property": true, "transition-duration": true, "transition-delay": true,
	"transition-timing-function": true, "transition": true}

func (h *transitionHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if !transitionProps[name] {
		return false
	}
	if pr.Unparsed {
		h.flush(dest, ctx)
		np := *pr
		vp := np.ID.Prefix
		if vp == 0 {
			vp = PrefixNone
		}
		np.ID.Prefix = ctx.targets.Prefixes(vp, "Transition")
		*dest = append(*dest, np)
		return true
	}
	if pr.Value == nil {
		return false
	}
	vp := pr.ID.Prefix
	type slot struct {
		set    *bool
		pre    *VendorPrefix
		eq     func() bool
		assign func()
		feat   string
	}
	maybeFlush := func(s slot) {
		if *s.set && !s.eq() && !s.pre.Contains(vp) {
			h.flush(dest, ctx)
		}
	}
	property := func(s slot) {
		maybeFlush(s)
		if *s.set {
			s.assign()
			*s.pre = ctx.targets.Prefixes(*s.pre|vp, s.feat)
		} else {
			s.assign()
			*s.pre = ctx.targets.Prefixes(vp, s.feat)
			*s.set = true
			h.hasAny = true
		}
	}
	var props []propIdVal
	var durs, delays []timeVal
	var easings []easingVal
	switch name {
	case "transition-property":
		for _, v := range pr.Value.(listVal) {
			props = append(props, v.(propIdVal))
		}
		props = mergeProperties(props)
	case "transition-duration":
		for _, v := range pr.Value.(listVal) {
			durs = append(durs, v.(timeVal))
		}
	case "transition-delay":
		for _, v := range pr.Value.(listVal) {
			delays = append(delays, v.(timeVal))
		}
	case "transition-timing-function":
		for _, v := range pr.Value.(listVal) {
			easings = append(easings, v.(easingVal))
		}
	case "transition":
		var raw []propIdVal
		for _, v := range pr.Value.(listVal) {
			t := v.(transitionVal)
			raw = append(raw, t.Prop)
			durs = append(durs, t.Dur)
			delays = append(delays, t.Delay)
			easings = append(easings, t.Easing)
		}
		props = mergeProperties(raw)
	}
	pSlot := slot{&h.hasP, &h.pVP, func() bool { return valuesEqual(propList(h.props), propList(props)) }, func() { h.props = props }, "TransitionProperty"}
	dSlot := slot{&h.hasD, &h.dVP, func() bool { return valuesEqual(timeList(h.durs), timeList(durs)) }, func() { h.durs = durs }, "TransitionDuration"}
	lSlot := slot{&h.hasL, &h.lVP, func() bool { return valuesEqual(timeList(h.delays), timeList(delays)) }, func() { h.delays = delays }, "TransitionDelay"}
	eSlot := slot{&h.hasE, &h.eVP, func() bool { return valuesEqual(easingList(h.easings), easingList(easings)) }, func() { h.easings = easings }, "TransitionTimingFunction"}
	switch name {
	case "transition-property":
		property(pSlot)
	case "transition-duration":
		property(dSlot)
	case "transition-delay":
		property(lSlot)
	case "transition-timing-function":
		property(eSlot)
	case "transition":
		maybeFlush(pSlot)
		maybeFlush(dSlot)
		maybeFlush(lSlot)
		maybeFlush(eSlot)
		property(pSlot)
		property(dSlot)
		property(lSlot)
		property(eSlot)
	}
	return true
}

func propList(l []propIdVal) listVal {
	out := make(listVal, len(l))
	for i, v := range l {
		out[i] = v
	}
	return out
}

func timeList(l []timeVal) listVal {
	out := make(listVal, len(l))
	for i, v := range l {
		out[i] = v
	}
	return out
}

func easingList(l []easingVal) listVal {
	out := make(listVal, len(l))
	for i, v := range l {
		out[i] = v
	}
	return out
}

func (h *transitionHandler) finalize(dest *[]Property, ctx *handlerContext) { h.flush(dest, ctx) }

func (h *transitionHandler) reset() {
	h.props, h.durs, h.delays, h.easings = nil, nil, nil, nil
	h.hasP, h.hasD, h.hasL, h.hasE = false, false, false, false
	h.pVP, h.dVP, h.lVP, h.eVP = 0, 0, 0, 0
}

func (h *transitionHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	if h.hasP {
		// expand_properties: no logical expansion for these targets.
		var props []propIdVal
		webkitMask := ctx.targets.Prefixes(PrefixNone, "MaskBorder").Contains(PrefixWebKit)
		for _, pid := range h.props {
			pid.setPrefixesForTargets(ctx.targets)
			// Mask properties use different vendor-prefixed names.
			if wk := webkitMaskPropertyID(pid.ID.name()); wk != "" && webkitMask {
				w := propIdVal{PropertyID{Info: propTable[wk], Prefix: PrefixNone}}
				props = append(props, w.withPrefix(PrefixWebKit))
			}
			props = append(props, pid)
		}
		h.props = props
	}
	if h.hasP && h.hasD && h.hasL && h.hasE {
		if inter := h.pVP & h.dVP & h.lVP & h.eVP; inter != 0 {
			var ts listVal
			cyc := func(n, i int) int { return i % n }
			for i, pid := range h.props {
				t := transitionVal{Prop: pid, Dur: timeVal{0, "s"}, Delay: timeVal{0, "s"}, Easing: easingVal{Kind: "ease"}}
				if len(h.durs) > 0 {
					t.Dur = h.durs[cyc(len(h.durs), i)]
				}
				if len(h.delays) > 0 {
					t.Delay = h.delays[cyc(len(h.delays), i)]
				}
				if len(h.easings) > 0 {
					t.Easing = h.easings[cyc(len(h.easings), i)]
				}
				pid.prefix().OrNone().each(func(q VendorPrefix) {
					tt := t
					tt.Prop = pid.withPrefix(q)
					ts = append(ts, tt)
				})
			}
			*dest = append(*dest, newPrefixedProp("transition", ts, inter))
			h.pVP &^= inter
			h.dVP &^= inter
			h.lVP &^= inter
			h.eVP &^= inter
		}
	}
	if h.hasP && h.pVP != 0 {
		*dest = append(*dest, newPrefixedProp("transition-property", propList(h.props), h.pVP))
	}
	if h.hasD && h.dVP != 0 {
		*dest = append(*dest, newPrefixedProp("transition-duration", timeList(h.durs), h.dVP))
	}
	if h.hasL && h.lVP != 0 {
		*dest = append(*dest, newPrefixedProp("transition-delay", timeList(h.delays), h.lVP))
	}
	if h.hasE && h.eVP != 0 {
		*dest = append(*dest, newPrefixedProp("transition-timing-function", easingList(h.easings), h.eVP))
	}
	h.reset()
}

func init() {
	reg("transition-property", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parsePropertyIdVal) })
	reg("transition-duration transition-delay", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseTime) })
	reg("transition-timing-function", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseEasing) })
	reg("transition", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseTransition) })
}
