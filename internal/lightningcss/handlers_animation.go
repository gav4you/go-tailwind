// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/animation.rs,
// with animation-range, animation-range-start and animation-range-end.

package lightningcss

import (
	"slices"
	"strings"
)

type animName struct {
	Kind string // none, ident, string
	S    string
}

func (n animName) ToCSS(p *Printer) {
	switch n.Kind {
	case "none":
		p.WriteString("none")
	case "ident":
		p.WriteIdent(n.S)
	default:
		switch toLower(n.S) {
		case "none", "initial", "inherit", "unset", "default", "revert", "revert-layer":
			serializeString(&p.Builder, n.S)
		default:
			p.WriteIdent(n.S)
		}
	}
}

func parseAnimName(p *Parser) (animName, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return animName{Kind: "none"}, nil
	}
	if id, err := TryParse(p, func(p *Parser) (string, error) {
		id, err := p.ExpectIdent()
		if err != nil {
			return "", err
		}
		switch toLower(id) {
		case "initial", "inherit", "unset", "default", "revert", "revert-layer":
			return "", errInvalidValue
		}
		return id, nil
	}); err == nil {
		return animName{Kind: "ident", S: id}, nil
	}
	s, err := p.ExpectString()
	return animName{Kind: "string", S: s}, err
}

func parseIterationCount(p *Parser) (Value, error) {
	if n, err := TryParse(p, parseCSSNumber); err == nil {
		return n, nil
	}
	if err := p.ExpectIdentMatching("infinite"); err != nil {
		return nil, err
	}
	return kwVal("infinite"), nil
}

// parseTimeline is AnimationTimeline::parse.
func parseTimeline(p *Parser) (Value, error) {
	tok, err := p.Next()
	if err != nil {
		return nil, err
	}
	name := toLower(tok.Value)
	switch {
	case tok.Type == TIdent && (name == "auto" || name == "none"):
		return kwVal(name), nil
	case tok.Type == TIdent && strings.HasPrefix(name, "--"):
		return identVal(tok.Value), nil
	case tok.Type == TFunction && name == "scroll":
		return ParseNestedBlock(p, parseScrollTimeline)
	case tok.Type == TFunction && name == "view":
		return ParseNestedBlock(p, parseViewTimeline)
	}
	return nil, errUnexpected(tok)
}

// scrollTimeline is ScrollTimeline.
type scrollTimeline struct{ Scroller, Axis string }

func parseScrollTimeline(p *Parser) (Value, error) {
	scroller, axis := parseEitherOrder(p, enumParser("Scroller"), enumParser("ScrollAxis"))
	return scrollTimeline{valueOr(scroller, "nearest"), valueOr(axis, "block")}, nil
}

func (v scrollTimeline) ToCSS(p *Printer) {
	p.WriteString("scroll(")
	if v.Scroller != "nearest" {
		p.WriteString(v.Scroller)
		if v.Axis != "block" {
			p.WriteByte(' ')
		}
	}
	if v.Axis != "block" {
		p.WriteString(v.Axis)
	}
	p.WriteByte(')')
}

// viewTimeline is ViewTimeline.
type viewTimeline struct {
	Axis  string
	Inset pairVal
}

func parseViewTimeline(p *Parser) (Value, error) {
	axis, inset := parseEitherOrder(p, enumParser("ScrollAxis"), func(p *Parser) (pairVal, error) {
		start, err := parseLPA(p)
		if err != nil {
			return pairVal{}, err
		}
		end, err := TryParse(p, parseLPA)
		if err != nil {
			end = start
		}
		return pairVal{start, end}, nil
	})
	return viewTimeline{valueOr(axis, "block"), valueOr(inset, pairVal{lpaVal{Auto: true}, lpaVal{Auto: true}})}, nil
}

func (v viewTimeline) ToCSS(p *Printer) {
	auto := lpaVal{Auto: true}
	hasInset := v.Inset != pairVal{auto, auto}
	p.WriteString("view(")
	if v.Axis != "block" {
		p.WriteString(v.Axis)
		if hasInset {
			p.WriteByte(' ')
		}
	}
	if hasInset {
		v.Inset.ToCSS(p)
	}
	p.WriteByte(')')
}

type animationVal struct {
	Name                           animName
	Dur, Delay                     timeVal
	Easing                         easingVal
	Count                          Value
	Direction, PlayState, FillMode string
	Timeline                       Value
}

func (a animationVal) ToCSS(p *Printer) {
	if a.Name.Kind != "none" {
		name := a.Name.S
		if !a.Dur.isZero() || !a.Delay.isZero() {
			a.Dur.ToCSS(p)
			p.WriteByte(' ')
		}
		switch name {
		case "linear", "ease", "ease-in", "ease-out", "ease-in-out", "step-start", "step-end":
			a.Easing.ToCSS(p)
			p.WriteByte(' ')
		default:
			if !a.Easing.isEase() {
				a.Easing.ToCSS(p)
				p.WriteByte(' ')
			}
		}
		if !a.Delay.isZero() {
			a.Delay.ToCSS(p)
			p.WriteByte(' ')
		}
		if !valuesEqual(a.Count, numberVal(1)) || name == "infinite" {
			a.Count.ToCSS(p)
			p.WriteByte(' ')
		}
		if a.Direction != "normal" || isEnum("AnimationDirection", keywordIn(name)) {
			p.WriteString(a.Direction)
			p.WriteByte(' ')
		}
		if a.FillMode != "none" || (!equalFold(name, "none") && isEnum("AnimationFillMode", keywordIn(name))) {
			p.WriteString(a.FillMode)
			p.WriteByte(' ')
		}
		if a.PlayState != "running" || isEnum("AnimationPlayState", keywordIn(name)) {
			p.WriteString(a.PlayState)
			p.WriteByte(' ')
		}
	}
	a.Name.ToCSS(p)
	if a.Name.Kind != "none" && !valuesEqual(a.Timeline, kwVal("auto")) {
		p.WriteByte(' ')
		a.Timeline.ToCSS(p)
	}
}

func parseAnimation(p *Parser) (animationVal, error) {
	a := animationVal{Name: animName{Kind: "none"}, Dur: timeVal{0, "s"}, Delay: timeVal{0, "s"}, Easing: easingVal{Kind: "ease"},
		Count: numberVal(1), Direction: "normal", PlayState: "running", FillMode: "none", Timeline: kwVal("auto")}
	var hasDur, hasEasing, hasDelay, hasCount, hasDir, hasFill, hasPlay, hasName, hasTimeline bool
	for {
		if !hasDur {
			if v, err := TryParse(p, parseTime); err == nil {
				a.Dur, hasDur = v, true
				continue
			}
		}
		if !hasEasing {
			if v, err := TryParse(p, parseEasing); err == nil {
				a.Easing, hasEasing = v, true
				continue
			}
		}
		if !hasDelay {
			if v, err := TryParse(p, parseTime); err == nil {
				a.Delay, hasDelay = v, true
				continue
			}
		}
		if !hasCount {
			if v, err := TryParse(p, parseIterationCount); err == nil {
				a.Count, hasCount = v, true
				continue
			}
		}
		if !hasDir {
			if v, err := TryParse(p, enumParser("AnimationDirection")); err == nil {
				a.Direction, hasDir = v, true
				continue
			}
		}
		if !hasFill {
			if v, err := TryParse(p, enumParser("AnimationFillMode")); err == nil {
				a.FillMode, hasFill = v, true
				continue
			}
		}
		if !hasPlay {
			if v, err := TryParse(p, enumParser("AnimationPlayState")); err == nil {
				a.PlayState, hasPlay = v, true
				continue
			}
		}
		if !hasName {
			if v, err := TryParse(p, parseAnimName); err == nil {
				a.Name, hasName = v, true
				continue
			}
		}
		if !hasTimeline {
			if v, err := TryParse(p, parseTimeline); err == nil {
				a.Timeline, hasTimeline = v, true
				continue
			}
		}
		break
	}
	return a, nil
}

// ---- handler ----

var animSlots = []string{"animation-name", "animation-duration", "animation-timing-function", "animation-iteration-count",
	"animation-direction", "animation-play-state", "animation-delay", "animation-fill-mode"}

var animFeature = map[string]string{"animation-name": "AnimationName", "animation-duration": "AnimationDuration",
	"animation-timing-function": "AnimationTimingFunction", "animation-iteration-count": "AnimationIterationCount",
	"animation-direction": "AnimationDirection", "animation-play-state": "AnimationPlayState",
	"animation-delay": "AnimationDelay", "animation-fill-mode": "AnimationFillMode"}

type animSlot struct {
	v   listVal
	vp  VendorPrefix
	set bool
}

type animationHandler struct {
	s                      map[string]*animSlot
	timelines              listVal
	hasTL                  bool
	rangeStarts, rangeEnds listVal
	hasStarts, hasEnds     bool
	hasAny                 bool
}

func (h *animationHandler) slot(n string) *animSlot {
	if h.s == nil {
		h.s = map[string]*animSlot{}
		for _, k := range animSlots {
			h.s[k] = &animSlot{}
		}
	}
	return h.s[n]
}

func (h *animationHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if name != "animation" && !strings.HasPrefix(name, "animation-") {
		return false
	}
	if pr.Unparsed {
		np := *pr
		if name == "animation" {
			np.Tokens = slices.Clone(np.Tokens)
			for i, t := range np.Tokens {
				if t.Kind == tovToken && t.Tok.Type == TQuotedString {
					np.Tokens[i] = TokenOrValue{Kind: tovAnimationName, Name: t.Tok.Value}
				}
			}
			h.rangeStarts, h.rangeEnds, h.hasStarts, h.hasEnds = nil, nil, false, false
		}
		h.flush(dest, ctx)
		if np.ID.Info != nil && np.ID.Info.Prefixed {
			vp := np.ID.Prefix
			if vp == 0 {
				vp = PrefixNone
			}
			np.ID.Prefix = ctx.targets.Prefixes(vp, "Animation")
		}
		*dest = append(*dest, np)
		return true
	}
	if pr.Value == nil {
		return false
	}
	vp := pr.ID.Prefix
	maybeFlush := func(n string, v listVal) {
		if s := h.slot(n); s.set && !valuesEqual(s.v, v) && !s.vp.Contains(vp) {
			h.flush(dest, ctx)
		}
	}
	property := func(n string, v listVal) {
		maybeFlush(n, v)
		if s := h.slot(n); s.set {
			s.v = v
			s.vp |= vp
		} else {
			*s = animSlot{v, vp, true}
			h.hasAny = true
		}
	}
	if h.slot(name) != nil {
		property(name, pr.Value.(listVal))
		return true
	}
	switch name {
	case "animation-timeline":
		h.timelines, h.hasTL, h.hasAny = pr.Value.(listVal), true, true
		return true
	case "animation-range-start":
		h.rangeStarts, h.hasStarts, h.hasAny = pr.Value.(listVal), true, true
		return true
	case "animation-range-end":
		h.rangeEnds, h.hasEnds, h.hasAny = pr.Value.(listVal), true, true
		return true
	case "animation-range":
		var st, en listVal
		for _, x := range pr.Value.(listVal) {
			r := x.(animRangeVal)
			st = append(st, r.Start)
			en = append(en, r.End)
		}
		h.rangeStarts, h.rangeEnds, h.hasStarts, h.hasEnds, h.hasAny = st, en, true, true, true
		return true
	case "animation":
		l := pr.Value.(listVal)
		lists := map[string]listVal{}
		var tl listVal
		for _, x := range l {
			a := x.(animationVal)
			lists["animation-name"] = append(lists["animation-name"], a.Name)
			lists["animation-duration"] = append(lists["animation-duration"], a.Dur)
			lists["animation-timing-function"] = append(lists["animation-timing-function"], a.Easing)
			lists["animation-iteration-count"] = append(lists["animation-iteration-count"], a.Count)
			lists["animation-direction"] = append(lists["animation-direction"], kwVal(a.Direction))
			lists["animation-play-state"] = append(lists["animation-play-state"], kwVal(a.PlayState))
			lists["animation-delay"] = append(lists["animation-delay"], a.Delay)
			lists["animation-fill-mode"] = append(lists["animation-fill-mode"], kwVal(a.FillMode))
			tl = append(tl, a.Timeline)
		}
		for _, n := range animSlots {
			maybeFlush(n, lists[n])
		}
		h.timelines, h.hasTL = tl, true
		for _, n := range animSlots {
			property(n, lists[n])
		}
		// The animation shorthand resets animation-range.
		h.rangeStarts, h.rangeEnds, h.hasStarts, h.hasEnds = nil, nil, false, false
		return true
	}
	return false
}

func (h *animationHandler) finalize(dest *[]Property, ctx *handlerContext) { h.flush(dest, ctx) }

func (h *animationHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	s := map[string]animSlot{}
	for _, n := range animSlots {
		s[n] = *h.slot(n)
		*h.slot(n) = animSlot{}
	}
	tl, hasTL := h.timelines, h.hasTL
	h.timelines, h.hasTL = nil, false
	starts, ends, hasStarts, hasEnds := h.rangeStarts, h.rangeEnds, h.hasStarts, h.hasEnds
	h.rangeStarts, h.rangeEnds, h.hasStarts, h.hasEnds = nil, nil, false, false
	all := true
	for _, n := range animSlots {
		if !s[n].set {
			all = false
		}
	}
	if all {
		names := s["animation-name"].v
		n := len(names)
		inter := VendorPrefix(0xff)
		for _, k := range animSlots {
			inter &= s[k].vp
		}
		timelines := tl
		if !hasTL {
			if !inter.Contains(PrefixNone) {
				timelines = nil
				for i := 0; i < n; i++ {
					timelines = append(timelines, kwVal("auto"))
				}
			} else {
				timelines = listVal{}
			}
		}
		lensOK := len(timelines) == n
		for _, k := range animSlots {
			if len(s[k].v) != n {
				lensOK = false
			}
		}
		if inter != 0 && lensOK {
			var timelineProp *Property
			anyNonAuto := false
			for _, t := range timelines {
				if !valuesEqual(t, kwVal("auto")) {
					anyNonAuto = true
				}
			}
			if anyNonAuto && (inter != PrefixNone || !ctx.targets.IsCompatible("AnimationTimelineShorthand")) {
				pp := newProp("animation-timeline", timelines)
				timelineProp = &pp
			}
			var anims listVal
			for i := 0; i < n; i++ {
				a := animationVal{
					Name: names[i].(animName), Dur: s["animation-duration"].v[i].(timeVal),
					Easing: s["animation-timing-function"].v[i].(easingVal), Count: s["animation-iteration-count"].v[i],
					Direction: string(s["animation-direction"].v[i].(kwVal)), PlayState: string(s["animation-play-state"].v[i].(kwVal)),
					Delay: s["animation-delay"].v[i].(timeVal), FillMode: string(s["animation-fill-mode"].v[i].(kwVal)),
					Timeline: timelines[i],
				}
				if timelineProp != nil {
					a.Timeline = kwVal("auto")
				}
				anims = append(anims, a)
			}
			*dest = append(*dest, newPrefixedProp("animation", anims, ctx.targets.Prefixes(inter, "Animation")))
			for _, k := range animSlots {
				// Upstream empties the list, even if another prefix still needs it.
				s[k] = animSlot{vp: s[k].vp &^ inter, set: true}
			}
			if timelineProp != nil {
				*dest = append(*dest, *timelineProp)
			}
			hasTL = false
		}
	}
	for _, k := range animSlots {
		if x := s[k]; x.set && x.vp != 0 {
			*dest = append(*dest, newPrefixedProp(k, x.v, ctx.targets.Prefixes(x.vp, animFeature[k])))
		}
	}
	if hasTL {
		*dest = append(*dest, newProp("animation-timeline", tl))
	}
	if hasStarts && hasEnds && len(starts) == len(ends) {
		var l listVal
		for i := range starts {
			l = append(l, animRangeVal{starts[i].(animAttachRange), ends[i].(animAttachRange)})
		}
		*dest = append(*dest, newProp("animation-range", l))
		return
	}
	if hasStarts {
		*dest = append(*dest, newProp("animation-range-start", starts))
	}
	if hasEnds {
		*dest = append(*dest, newProp("animation-range-end", ends))
	}
}

// ---- animation-range ----

// animAttachRange is AnimationAttachmentRange: normal, a
// <length-percentage>, or a timeline range name with an offset. Def is the
// default offset (0% for a start, 100% for an end), omitted when printing.
type animAttachRange struct {
	Kind   string // normal, lp, name
	LP     Num
	Name   string
	Offset Num
	Def    float32
}

func (r animAttachRange) ToCSS(p *Printer) {
	switch r.Kind {
	case "normal":
		p.WriteString("normal")
	case "lp":
		p.WriteNum(r.LP)
	default:
		p.WriteString(r.Name)
		if !(r.Offset.Kind == nPct && r.Offset.V == r.Def) {
			p.WriteByte(' ')
			p.WriteNum(r.Offset)
		}
	}
}

func (r animAttachRange) withDef(d float32) animAttachRange { r.Def = d; return r }

func parseAnimAttachRange(p *Parser, def float32) (animAttachRange, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("normal") }) == nil {
		return animAttachRange{Kind: "normal", Def: def}, nil
	}
	lp := func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) }
	if n, err := TryParse(p, lp); err == nil {
		return animAttachRange{Kind: "lp", LP: n, Def: def}, nil
	}
	name, err := parseEnum(p, "TimelineRangeName")
	if err != nil {
		return animAttachRange{}, err
	}
	off, err := TryParse(p, lp)
	if err != nil {
		off = Num{Kind: nPct, V: def}
	}
	return animAttachRange{Kind: "name", Name: name, Offset: off, Def: def}, nil
}

type animRangeVal struct{ Start, End animAttachRange }

func (v animRangeVal) ToCSS(p *Printer) {
	v.Start.ToCSS(p)
	var omit bool
	if v.Start.Kind == "name" && v.End.Kind == "name" {
		omit = v.Start.Name == v.End.Name && v.End.Offset.Kind == nPct && v.End.Offset.V == 1
	} else {
		omit = v.End.Kind == "normal"
	}
	if !omit {
		p.WriteByte(' ')
		v.End.ToCSS(p)
	}
}

func parseAnimRange(p *Parser) (animRangeVal, error) {
	start, err := parseAnimAttachRange(p, 0)
	if err != nil {
		return animRangeVal{}, err
	}
	end, err := TryParse(p, func(p *Parser) (animAttachRange, error) { return parseAnimAttachRange(p, 0) })
	if err == nil {
		end = end.withDef(1)
	} else if start.Kind == "name" {
		end = animAttachRange{Kind: "name", Name: start.Name, Offset: Num{Kind: nPct, V: 1}, Def: 1}
	} else {
		end = animAttachRange{Kind: "normal", Def: 1}
	}
	return animRangeVal{start, end}, nil
}

func init() {
	reg("animation-range-start", func(p *Parser, _ PropertyID) (Value, error) {
		l, err := ParseCommaSeparated(p, func(p *Parser) (Value, error) { return parseAnimAttachRange(p, 0) })
		return listVal(l), err
	})
	reg("animation-range-end", func(p *Parser, _ PropertyID) (Value, error) {
		l, err := ParseCommaSeparated(p, func(p *Parser) (Value, error) { return parseAnimAttachRange(p, 1) })
		return listVal(l), err
	})
	reg("animation-range", func(p *Parser, _ PropertyID) (Value, error) {
		l, err := ParseCommaSeparated(p, func(p *Parser) (Value, error) { return parseAnimRange(p) })
		return listVal(l), err
	})
}

func init() {
	enumList := func(e string) func(p *Parser, _ PropertyID) (Value, error) {
		return func(p *Parser, _ PropertyID) (Value, error) {
			return parseList(p, func(p *Parser) (kwVal, error) {
				s, err := parseEnum(p, e)
				return kwVal(s), err
			})
		}
	}
	reg("animation-name", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseAnimName) })
	reg("animation-duration animation-delay", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseTime) })
	reg("animation-timing-function", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseEasing) })
	reg("animation-iteration-count", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseIterationCount) })
	reg("animation-direction", enumList("AnimationDirection"))
	reg("animation-play-state", enumList("AnimationPlayState"))
	reg("animation-fill-mode", enumList("AnimationFillMode"))
	reg("animation-composition", enumList("AnimationComposition"))
	reg("animation-timeline", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseTimeline) })
	reg("animation", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseAnimation) })
}
