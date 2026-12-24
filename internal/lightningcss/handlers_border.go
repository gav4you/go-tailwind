// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/border.rs,
// border_radius.rs and outline.rs. The border-image sub-handler is in
// handlers_border_image.go.

package lightningcss

import "strings"

// ---- values ----

var currentColorVal = colorVal{CssColor{Kind: colorCurrent}}

// genericBorder is GenericBorder<S, P>: width, style, colour.
type genericBorder struct {
	W, S, C      Value
	defaultStyle string
}

func (b genericBorder) ToCSS(p *Printer) {
	isDefW := valuesEqual(b.W, kwVal("medium"))
	isDefS := valuesEqual(b.S, kwVal(b.defaultStyle))
	isDefC := valuesEqual(b.C, currentColorVal)
	if isDefW && isDefS && isDefC {
		b.S.ToCSS(p)
		return
	}
	space := false
	if !isDefW {
		b.W.ToCSS(p)
		space = true
	}
	if !isDefS {
		if space {
			p.WriteByte(' ')
		}
		b.S.ToCSS(p)
		space = true
	}
	if !isDefC {
		if space {
			p.WriteByte(' ')
		}
		b.C.ToCSS(p)
	}
}

func (b genericBorder) compatible(t Targets) bool {
	return valueCompatible(b.W, t) && valueCompatible(b.C, t)
}

func (b genericBorder) necessaryFallbacks(t Targets) colorFallback {
	return necessaryFallbacks(b.C, t)
}

func (b genericBorder) fallback(kind colorFallback) Value {
	b.C = withFallback(b.C, kind)
	return b
}

func parseBorderSideWidth(p *Parser) (Value, error) {
	if k, err := TryParse(p, func(p *Parser) (string, error) { return expectOneOf(p, "thin", "medium", "thick") }); err == nil {
		return kwVal(k), nil
	}
	n, err := parseNum(p, vtLength)
	return numVal{N: n}, err
}

func parseLineStyle(p *Parser) (Value, error) {
	s, err := parseEnum(p, "LineStyle")
	return kwVal(s), err
}

func parseOutlineStyle(p *Parser) (Value, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("auto") }) == nil {
		return kwVal("auto"), nil
	}
	return parseLineStyle(p)
}

func parseColorValue(p *Parser) (Value, error) {
	c, err := ParseColor(p)
	return colorVal{c}, err
}

func parseGenericBorder(p *Parser, style func(*Parser) (Value, error)) (genericBorder, error) {
	var w, s, c Value
	any := false
	for {
		if w == nil {
			if v, err := TryParse(p, parseBorderSideWidth); err == nil {
				w, any = v, true
			}
		}
		if s == nil {
			if v, err := TryParse(p, style); err == nil {
				s, any = v, true
				continue
			}
		}
		if c == nil {
			if v, err := TryParse(p, parseColorValue); err == nil {
				c, any = v, true
				continue
			}
		}
		break
	}
	if !any {
		return genericBorder{}, errInvalidValue
	}
	b := genericBorder{W: w, S: s, C: c, defaultStyle: "none"}
	if b.W == nil {
		b.W = kwVal("medium")
	}
	if b.S == nil {
		b.S = kwVal("none")
	}
	if b.C == nil {
		b.C = currentColorVal
	}
	return b, nil
}

// ---- border handler ----

type borderShort struct{ W, S, C Value }

func (b *borderShort) setBorder(g genericBorder) { b.W, b.S, b.C = g.W, g.S, g.C }
func (b *borderShort) valid() bool               { return b.W != nil && b.S != nil && b.C != nil }
func (b *borderShort) reset()                    { *b = borderShort{} }
func (b *borderShort) toBorder() genericBorder {
	return genericBorder{W: b.W, S: b.S, C: b.C, defaultStyle: "none"}
}

func (b *borderShort) field(k byte) *Value {
	switch k {
	case 'w':
		return &b.W
	case 's':
		return &b.S
	}
	return &b.C
}

func eqOpt(a, b Value) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return valuesEqual(a, b)
}

func shortEq(a, b *borderShort) bool { return eqOpt(a.W, b.W) && eqOpt(a.S, b.S) && eqOpt(a.C, b.C) }

var borderPhysical = [4]string{"top", "bottom", "left", "right"}
var borderLogical = [4]string{"block-start", "block-end", "inline-start", "inline-end"}

// borderBits gives each border property its longhands, one bit each
// (BorderProperty). The shorthands for all four sides hold only the physical
// ones, as upstream.
var borderBits = func() map[string]uint32 {
	bits := map[string]uint32{}
	for i, key := range []string{"color", "width", "style"} {
		add := func(side int, names ...string) {
			for _, n := range names {
				bits[n] |= 1 << (8*i + side)
				bits[n+"-"+key] |= 1 << (8*i + side)
			}
		}
		for j, side := range borderPhysical {
			add(j, "border", "border-"+side)
		}
		for j, side := range borderLogical {
			axis, _, _ := strings.Cut(side, "-")
			add(len(borderPhysical)+j, "border-"+axis, "border-"+side)
		}
	}
	return bits
}()

type borderHandler struct {
	sides   map[string]*borderShort
	cat     lastCategory
	image   borderImageHandler
	radius  borderRadiusHandler
	flushed uint32 // borderBits of the longhands declared so far
	hasAny  bool
}

func (h *borderHandler) side(n string) *borderShort {
	if h.sides == nil {
		h.sides = map[string]*borderShort{}
		for _, s := range append(borderPhysical[:], borderLogical[:]...) {
			h.sides[s] = &borderShort{}
		}
	}
	return h.sides[n]
}

var borderKeys = map[string]byte{"width": 'w', "style": 's', "color": 'c'}

func isLogicalSide(s string) bool {
	return strings.HasPrefix(s, "block") || strings.HasPrefix(s, "inline")
}

func (h *borderHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if !strings.HasPrefix(name, "border") || strings.HasSuffix(name, "radius") || strings.HasPrefix(name, "border-image") ||
		name == "border-collapse" || name == "border-spacing" {
		if h.image.willFlush(pr) {
			h.flush(dest, ctx)
		}
		return h.image.handle(pr, dest, ctx) || h.radius.handle(pr, dest, ctx)
	}
	if pr.Unparsed {
		h.flush(dest, ctx)
		h.flushed |= borderBits[name]
		*dest = append(*dest, ctx.addUnparsedFallbacks(*pr))
		return true
	}
	if pr.Value == nil {
		return false
	}
	catOf := func(side string) category {
		if isLogicalSide(side) {
			return catLogical
		}
		return catPhysical
	}
	property := func(side string, key byte, v Value) {
		c := catOf(side)
		if c != h.cat.category {
			h.flush(dest, ctx)
		}
		f := h.side(side).field(key)
		if *f != nil && !valuesEqual(*f, v) && ctx.targets.Browsers != nil && !valueCompatible(v, ctx.targets) {
			h.flush(dest, ctx)
		}
		*h.side(side).field(key) = v
		h.cat.change(c)
		h.hasAny = true
	}
	setBorder := func(side string, g genericBorder) {
		c := catOf(side)
		if c != h.cat.category {
			h.flush(dest, ctx)
		}
		h.side(side).setBorder(g)
		h.cat.change(c)
		h.hasAny = true
	}
	rest := strings.TrimPrefix(name, "border")
	rest = strings.TrimPrefix(rest, "-")
	// rest: "", "width"/"style"/"color", "<side>", "<side>-<key>", "block"/"inline" [-key]
	if rest == "" {
		g := pr.Value.(genericBorder)
		for _, s := range borderPhysical {
			h.side(s).setBorder(g)
		}
		for _, s := range borderLogical {
			h.side(s).reset()
		}
		// Setting the border property resets border-image.
		h.image.reset()
		h.hasAny = true
		return true
	}
	if k, ok := borderKeys[rest]; ok {
		r := pr.Value.(rectVal)
		property("top", k, r[0])
		property("right", k, r[1])
		property("bottom", k, r[2])
		property("left", k, r[3])
		for _, s := range borderLogical {
			*h.side(s).field(k) = nil
		}
		h.hasAny = true
		return true
	}
	side, key := rest, ""
	if i := strings.LastIndexByte(rest, '-'); i >= 0 {
		if _, ok := borderKeys[rest[i+1:]]; ok {
			side, key = rest[:i], rest[i+1:]
		}
	}
	switch side {
	case "block", "inline":
		if key == "" {
			g := pr.Value.(genericBorder)
			setBorder(side+"-start", g)
			setBorder(side+"-end", g)
		} else {
			v := pr.Value.(pairVal)
			property(side+"-start", borderKeys[key], v[0])
			property(side+"-end", borderKeys[key], v[1])
		}
		return true
	}
	if h.side(side) == nil {
		return false
	}
	if key == "" {
		setBorder(side, pr.Value.(genericBorder))
	} else {
		property(side, borderKeys[key], pr.Value)
	}
	return true
}

func (h *borderHandler) finalize(dest *[]Property, ctx *handlerContext) {
	h.flush(dest, ctx)
	h.flushed = 0
	h.image.finalize(dest, ctx)
	h.radius.finalize(dest, ctx)
}

func (h *borderHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	logicalSupported := !ctx.targets.ShouldCompileLogical("LogicalBorders")
	logicalShorthandSupported := !ctx.targets.ShouldCompileLogical("LogicalBorderShorthand")
	if !logicalSupported {
		panic("lightningcss: logical border lowering is not ported")
	}
	prop := func(name string, v Value) {
		pr := newProp(name, v)
		if bits := borderBits[name]; h.flushed&bits != bits {
			pr.Value = appendFallbacks(dest, pr.ID, v, ctx.targets)
			h.flushed |= bits
		}
		*dest = append(*dest, pr)
	}
	h.flushCategory(borderPhysical, false, prop, logicalSupported, logicalShorthandSupported)
	h.flushCategory(borderLogical, true, prop, logicalSupported, logicalShorthandSupported)
	for _, s := range append(borderPhysical[:], borderLogical[:]...) {
		h.side(s).reset()
	}
}

func (h *borderHandler) flushCategory(names [4]string, isLogical bool, prop func(string, Value), logicalSupported, logicalShorthandSupported bool) {
	bs, be, is, ie := h.side(names[0]), h.side(names[1]), h.side(names[2]), h.side(names[3])
	sideName := func(s *borderShort) string {
		switch s {
		case bs:
			return names[0]
		case be:
			return names[1]
		case is:
			return names[2]
		}
		return names[3]
	}
	keyName := map[byte]string{'w': "width", 's': "style", 'c': "color"}
	shorthand := func(k byte) {
		a, b, c, d := bs.field(k), be.field(k), is.field(k), ie.field(k)
		if *a == nil || *b == nil || *c == nil || *d == nil {
			return
		}
		if !isLogical || (eqOpt(*a, *b) && eqOpt(*b, *c) && eqOpt(*c, *d)) {
			r := rectVal{*a, *d, *b, *c}
			*a, *b, *c, *d = nil, nil, nil, nil
			prop("border-"+keyName[k], r)
		}
	}
	logicalShorthand := func(k byte, start, end *borderShort, base string) {
		a, b := start.field(k), end.field(k)
		if *a != nil && *b != nil {
			prop("border-"+base+"-"+keyName[k], pairVal{*a, *b})
			*a, *b = nil, nil
		}
	}
	if bs.valid() && be.valid() && is.valid() && ie.valid() {
		topEqBottom := shortEq(bs, be)
		leftEqRight := shortEq(is, ie)
		topEqLeft := shortEq(bs, is)
		topEqRight := shortEq(bs, ie)
		bottomEqLeft := shortEq(be, is)
		bottomEqRight := shortEq(be, ie)
		isEq := func(k byte) bool {
			return eqOpt(*bs.field(k), *be.field(k)) && eqOpt(*is.field(k), *ie.field(k)) && eqOpt(*is.field(k), *bs.field(k))
		}
		propDiff := func(border *borderShort, fallback func(), borderFallback bool) {
			switch {
			case !isLogical && isEq('c') && isEq('s'):
				prop("border", border.toBorder())
				shorthand('w')
			case !isLogical && isEq('w') && isEq('s'):
				prop("border", border.toBorder())
				shorthand('c')
			case !isLogical && isEq('w') && isEq('c'):
				prop("border", border.toBorder())
				shorthand('s')
			default:
				if borderFallback {
					prop("border", border.toBorder())
				}
				fallback()
			}
		}
		sideDiff := func(border, other *borderShort) {
			n := "border-" + sideName(other)
			eqW, eqS, eqC := eqOpt(border.W, other.W), eqOpt(border.S, other.S), eqOpt(border.C, other.C)
			switch {
			case eqW && eqS:
				prop(n+"-color", other.C)
			case eqW && eqC:
				prop(n+"-style", other.S)
			case eqS && eqC:
				prop(n+"-width", other.W)
			default:
				prop(n, other.toBorder())
			}
		}
		switch {
		case topEqBottom && topEqLeft && topEqRight:
			prop("border", bs.toBorder())
		case topEqBottom && topEqLeft:
			prop("border", bs.toBorder())
			sideDiff(bs, ie)
		case topEqBottom && topEqRight:
			prop("border", bs.toBorder())
			sideDiff(bs, is)
		case leftEqRight && bottomEqLeft:
			prop("border", is.toBorder())
			sideDiff(is, bs)
		case leftEqRight && topEqLeft:
			prop("border", is.toBorder())
			sideDiff(is, be)
		case topEqBottom:
			propDiff(bs, func() {
				handled := false
				if isLogical {
					diff := 0
					if !eqOpt(is.W, bs.W) || !eqOpt(ie.W, bs.W) {
						diff++
					}
					if !eqOpt(is.S, bs.S) || !eqOpt(ie.S, bs.S) {
						diff++
					}
					if !eqOpt(is.C, bs.C) || !eqOpt(ie.C, bs.C) {
						diff++
					}
					if diff == 1 {
						switch {
						case !eqOpt(is.W, bs.W):
							prop("border-inline-width", pairVal{is.W, ie.W})
							handled = true
						case !eqOpt(is.S, bs.S):
							prop("border-inline-style", pairVal{is.S, ie.S})
							handled = true
						case !eqOpt(is.C, bs.C):
							prop("border-inline-color", pairVal{is.C, ie.C})
							handled = true
						}
					} else if diff > 1 && shortEq(is, ie) {
						prop("border-inline", is.toBorder())
						handled = true
					}
				}
				if !handled {
					sideDiff(bs, is)
					sideDiff(bs, ie)
				}
			}, true)
		case leftEqRight:
			propDiff(is, func() {
				sideDiff(is, bs)
				sideDiff(is, be)
			}, true)
		case bottomEqRight:
			propDiff(be, func() {
				sideDiff(be, bs)
				sideDiff(be, is)
			}, true)
		default:
			propDiff(bs, func() {
				prop("border-"+names[0], bs.toBorder())
				prop("border-"+names[1], be.toBorder())
				prop("border-"+names[2], is.toBorder())
				prop("border-"+names[3], ie.toBorder())
			}, false)
		}
		return
	}
	shorthand('s')
	shorthand('w')
	shorthand('c')
	side := func(s *borderShort) {
		n := "border-" + sideName(s)
		if s.valid() {
			prop(n, s.toBorder())
			return
		}
		if s.S != nil {
			prop(n+"-style", s.S)
		}
		if s.W != nil {
			prop(n+"-width", s.W)
		}
		if s.C != nil {
			prop(n+"-color", s.C)
		}
	}
	if isLogical && shortEq(bs, be) && bs.valid() {
		if logicalShorthandSupported {
			prop("border-block", bs.toBorder())
		} else {
			prop("border-block-start", bs.toBorder())
			prop("border-block-end", bs.toBorder())
		}
	} else {
		if isLogical && logicalShorthandSupported && !bs.valid() && !be.valid() {
			logicalShorthand('s', bs, be, "block")
			logicalShorthand('w', bs, be, "block")
			logicalShorthand('c', bs, be, "block")
		}
		side(bs)
		side(be)
	}
	if isLogical && shortEq(is, ie) && is.valid() {
		if logicalShorthandSupported {
			prop("border-inline", is.toBorder())
		} else {
			prop("border-inline-start", is.toBorder())
			prop("border-inline-end", is.toBorder())
		}
	} else {
		if isLogical && !is.valid() && !ie.valid() {
			if logicalShorthandSupported {
				logicalShorthand('s', is, ie, "inline")
				logicalShorthand('w', is, ie, "inline")
				logicalShorthand('c', is, ie, "inline")
			} else {
				for _, k := range []byte{'s', 'w', 'c'} {
					a, b := is.field(k), ie.field(k)
					if *a != nil && eqOpt(*a, *b) {
						prop("border-left-"+keyName[k], *a)
						prop("border-right-"+keyName[k], *b)
						*a, *b = nil, nil
					}
				}
			}
		}
		side(is)
		side(ie)
	}
}

// ---- border-radius ----

type radiusVal [4]pairVal // top-left, top-right, bottom-right, bottom-left

func (r radiusVal) ToCSS(p *Printer) {
	w := rectVal{r[0][0], r[1][0], r[2][0], r[3][0]}
	h := rectVal{r[0][1], r[1][1], r[2][1], r[3][1]}
	w.ToCSS(p)
	if !valuesEqual(w, h) {
		p.Delim('/', true)
		h.ToCSS(p)
	}
}

func (r radiusVal) compatible(t Targets) bool {
	for _, x := range r {
		if !x.compatible(t) {
			return false
		}
	}
	return true
}

func parseLPValue(p *Parser) (Value, error) {
	n, err := parseNum(p, vtLengthPct)
	return numVal{N: n}, err
}

func parseSize2D(p *Parser) (pairVal, error) {
	a, err := parseLPValue(p)
	if err != nil {
		return pairVal{}, err
	}
	b, err := TryParse(p, parseLPValue)
	if err != nil {
		b = a
	}
	return pairVal{a, b}, nil
}

func parseBorderRadius(p *Parser) (radiusVal, error) {
	w, err := parseRect(p, parseLPValue)
	if err != nil {
		return radiusVal{}, err
	}
	h := w
	if p.Try(func(p *Parser) error { return p.ExpectDelim('/') }) == nil {
		if h, err = parseRect(p, parseLPValue); err != nil {
			return radiusVal{}, err
		}
	}
	return radiusVal{{w[0], h[0]}, {w[1], h[1]}, {w[2], h[2]}, {w[3], h[3]}}, nil
}

var radiusCorners = []string{"border-top-left-radius", "border-top-right-radius", "border-bottom-right-radius", "border-bottom-left-radius"}
var radiusFeature = map[string]string{"border-top-left-radius": "BorderTopLeftRadius", "border-top-right-radius": "BorderTopRightRadius",
	"border-bottom-right-radius": "BorderBottomRightRadius", "border-bottom-left-radius": "BorderBottomLeftRadius"}
var logicalRadius = []string{"border-start-start-radius", "border-start-end-radius", "border-end-end-radius", "border-end-start-radius"}

type borderRadiusHandler struct {
	corners map[string]*flexSlot
	logical map[string]*Property
	cat     category
	hasAny  bool
}

func (h *borderRadiusHandler) init() {
	if h.corners == nil {
		h.corners = map[string]*flexSlot{}
		for _, c := range radiusCorners {
			h.corners[c] = &flexSlot{}
		}
		h.logical = map[string]*Property{}
	}
}

func (h *borderRadiusHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	h.init()
	isLogical := false
	for _, n := range logicalRadius {
		if n == name {
			isLogical = true
		}
	}
	_, isCorner := h.corners[name]
	if !isLogical && !isCorner && name != "border-radius" {
		return false
	}
	logicalProperty := func() {
		if h.cat != catLogical {
			h.flush(dest, ctx)
		}
		np := *pr
		h.logical[name] = &np
		h.cat = catLogical
		h.hasAny = true
	}
	if isLogical {
		logicalProperty()
		return true
	}
	if pr.Unparsed {
		h.flush(dest, ctx)
		np := *pr
		if np.ID.Info != nil && np.ID.Info.Prefixed {
			vp := np.ID.Prefix
			if vp == 0 {
				vp = PrefixNone
			}
			np.ID.Prefix = ctx.targets.Prefixes(vp, "BorderRadius")
		}
		*dest = append(*dest, np)
		return true
	}
	if pr.Value == nil {
		return false
	}
	vp := pr.ID.Prefix
	maybeFlush := func(c string, v Value) {
		s := h.corners[c]
		if s.set && !valuesEqual(s.v, v) && !s.vp.Contains(vp) {
			h.flush(dest, ctx)
		}
		if h.corners[c].set && ctx.targets.Browsers != nil && !valueCompatible(v, ctx.targets) {
			h.flush(dest, ctx)
		}
	}
	property := func(c string, v Value) {
		if h.cat != catPhysical {
			h.flush(dest, ctx)
		}
		maybeFlush(c, v)
		if s := h.corners[c]; s.set {
			s.v = v
			s.vp |= vp
		} else {
			*s = flexSlot{v, vp, true}
			h.hasAny = true
		}
		h.cat = catPhysical
	}
	if name == "border-radius" {
		h.logical = map[string]*Property{}
		r := pr.Value.(radiusVal)
		for i, c := range radiusCorners {
			maybeFlush(c, r[i])
		}
		for i, c := range radiusCorners {
			property(c, r[i])
		}
		return true
	}
	property(name, pr.Value)
	return true
}

func (h *borderRadiusHandler) finalize(dest *[]Property, ctx *handlerContext) { h.flush(dest, ctx) }

func (h *borderRadiusHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	h.init()
	c := map[string]flexSlot{}
	for _, n := range radiusCorners {
		c[n] = *h.corners[n]
		*h.corners[n] = flexSlot{}
	}
	logical := h.logical
	h.logical = map[string]*Property{}
	tl, tr, br, bl := c[radiusCorners[0]], c[radiusCorners[1]], c[radiusCorners[2]], c[radiusCorners[3]]
	if tl.set && tr.set && br.set && bl.set {
		if inter := tl.vp & tr.vp & br.vp & bl.vp; inter != 0 {
			prefix := ctx.targets.Prefixes(inter, "BorderRadius")
			*dest = append(*dest, newPrefixedProp("border-radius",
				radiusVal{tl.v.(pairVal), tr.v.(pairVal), br.v.(pairVal), bl.v.(pairVal)}, prefix))
			for _, n := range radiusCorners {
				s := c[n]
				s.vp &^= inter
				c[n] = s
			}
		}
	}
	for _, n := range radiusCorners {
		if s := c[n]; s.set && s.vp != 0 {
			*dest = append(*dest, newPrefixedProp(n, s.v, ctx.targets.Prefixes(s.vp, radiusFeature[n])))
		}
	}
	if ctx.targets.ShouldCompileLogical("LogicalBorderRadius") {
		if len(logical) > 0 {
			panic("lightningcss: logical border-radius lowering is not ported")
		}
	}
	for _, n := range logicalRadius {
		if pr := logical[n]; pr != nil {
			*dest = append(*dest, *pr)
		}
	}
}

// ---- outline (shorthand_handler!) ----

type outlineHandler struct {
	vals    map[string]Value
	flushed uint8 // outlineBits of the longhands declared so far
	hasAny  bool
}

var outlineLonghands = []string{"outline-width", "outline-style", "outline-color"}

// outlineBits gives each outline property its longhands, one bit each.
var outlineBits = map[string]uint8{"outline-width": 1, "outline-style": 2, "outline-color": 4, "outline": 7}

func (h *outlineHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if outlineBits[name] == 0 {
		return false
	}
	if h.vals == nil {
		h.vals = map[string]Value{}
	}
	if pr.Unparsed {
		h.flush(dest, ctx)
		h.flushed |= outlineBits[name]
		*dest = append(*dest, ctx.addUnparsedFallbacks(*pr))
		return true
	}
	if pr.Value == nil {
		return false
	}
	check := func(n string, v Value) {
		if _, ok := h.vals[n]; ok && ctx.targets.Browsers != nil && !valueCompatible(v, ctx.targets) {
			h.flush(dest, ctx)
		}
	}
	if name == "outline" {
		g := pr.Value.(genericBorder)
		vals := []Value{g.W, g.S, g.C}
		for i, n := range outlineLonghands {
			check(n, vals[i])
		}
		for i, n := range outlineLonghands {
			h.vals[n] = vals[i]
		}
	} else {
		check(name, pr.Value)
		h.vals[name] = pr.Value
	}
	h.hasAny = true
	return true
}

func (h *outlineHandler) finalize(dest *[]Property, ctx *handlerContext) {
	h.flush(dest, ctx)
	h.flushed = 0
}

func (h *outlineHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	push := func(name string, v Value) {
		pr := newProp(name, v)
		if h.flushed&outlineBits[name] == 0 {
			pr.Value = appendFallbacks(dest, pr.ID, v, ctx.targets)
		}
		h.flushed |= outlineBits[name]
		*dest = append(*dest, pr)
	}
	vals := h.vals
	h.vals = map[string]Value{}
	w, okW := vals["outline-width"]
	s, okS := vals["outline-style"]
	c, okC := vals["outline-color"]
	if okW && okS && okC {
		push("outline", genericBorder{W: w, S: s, C: c, defaultStyle: "none"})
		return
	}
	for _, n := range outlineLonghands {
		if v, ok := vals[n]; ok {
			push(n, v)
		}
	}
}

func init() {
	wrap := func(f func(*Parser) (Value, error)) func(p *Parser, _ PropertyID) (Value, error) {
		return func(p *Parser, _ PropertyID) (Value, error) { return f(p) }
	}
	sides := append(borderPhysical[:], borderLogical[:]...)
	var widths, styles []string
	for _, s := range sides {
		widths = append(widths, "border-"+s+"-width")
		styles = append(styles, "border-"+s+"-style")
	}
	reg(strings.Join(widths, " ")+" outline-width", wrap(parseBorderSideWidth))
	reg(strings.Join(styles, " "), wrap(parseLineStyle))
	reg("outline-style", wrap(parseOutlineStyle))
	borderShorthand := func(p *Parser, _ PropertyID) (Value, error) { return parseGenericBorder(p, parseLineStyle) }
	var shorts []string
	for _, s := range sides {
		shorts = append(shorts, "border-"+s)
	}
	reg("border border-block border-inline "+strings.Join(shorts, " "), borderShorthand)
	reg("outline", func(p *Parser, _ PropertyID) (Value, error) { return parseGenericBorder(p, parseOutlineStyle) })
	rect := func(f func(*Parser) (Value, error)) func(p *Parser, _ PropertyID) (Value, error) {
		return func(p *Parser, _ PropertyID) (Value, error) { return parseRect(p, f) }
	}
	reg("border-width", rect(parseBorderSideWidth))
	reg("border-style", rect(parseLineStyle))
	reg("border-color", rect(parseColorValue))
	pair := func(f func(*Parser) (Value, error)) func(p *Parser, _ PropertyID) (Value, error) {
		return func(p *Parser, _ PropertyID) (Value, error) {
			a, err := f(p)
			if err != nil {
				return nil, err
			}
			b, err := TryParse(p, f)
			if err != nil {
				b = a
			}
			return pairVal{a, b}, nil
		}
	}
	reg("border-block-width border-inline-width", pair(parseBorderSideWidth))
	reg("border-block-style border-inline-style", pair(parseLineStyle))
	reg("border-block-color border-inline-color", pair(parseColorValue))
	reg("border-radius", func(p *Parser, _ PropertyID) (Value, error) { return parseBorderRadius(p) })
	reg(strings.Join(radiusCorners, " ")+" "+strings.Join(logicalRadius, " "), func(p *Parser, _ PropertyID) (Value, error) { return parseSize2D(p) })
}
