// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/background.rs,
// src/values/position.rs, src/values/image.rs and src/values/gradient.rs. The
// image-set() and -webkit-gradient() functions are in image.go.

package lightningcss

import (
	"math"
	"slices"
	"strings"
)

// ---- position ----

// posComp is PositionComponent<S>: Center, Length, or Side{side, offset}.
type posComp struct {
	Kind   uint8 // 0 center, 1 length, 2 side
	N      Num
	Side   string
	Offset *Num
}

const (
	pcCenter uint8 = iota
	pcLength
	pcSide
)

func (c posComp) isCenter() bool {
	return c.Kind == pcCenter || (c.Kind == pcLength && c.N.Kind == nPct && c.N.V == 0.5)
}

func (c posComp) isZero() bool { return c.Kind == pcLength && c.N.isZero() }

func (c posComp) ToCSS(p *Printer) {
	switch c.Kind {
	case pcCenter:
		if p.Minify {
			p.WriteString("50%")
		} else {
			p.WriteString("center")
		}
	case pcLength:
		p.WriteNum(c.N)
	case pcSide:
		p.WriteString(c.Side)
		if c.Offset != nil {
			p.WriteByte(' ')
			p.WriteNum(*c.Offset)
		}
	}
}

func parsePosComp(p *Parser, enum string) (posComp, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("center") }) == nil {
		return posComp{Kind: pcCenter}, nil
	}
	if n, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) }); err == nil {
		return posComp{Kind: pcLength, N: n}, nil
	}
	side, err := parseEnum(p, enum)
	if err != nil {
		return posComp{}, err
	}
	c := posComp{Kind: pcSide, Side: side}
	if n, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) }); err == nil {
		c.Offset = &n
	}
	return c, nil
}

func tryLP(p *Parser) *Num {
	if n, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) }); err == nil {
		return &n
	}
	return nil
}

// positionV is Position {x, y}.
type positionV struct{ X, Y posComp }

var centerPos = positionV{X: posComp{Kind: pcCenter}, Y: posComp{Kind: pcCenter}}

var pct0 = Num{Kind: nPct, V: 0}

func defaultPosition() positionV {
	return positionV{X: posComp{Kind: pcLength, N: pct0}, Y: posComp{Kind: pcLength, N: pct0}}
}

func (v positionV) isCenter() bool { return v.X.isCenter() && v.Y.isCenter() }
func (v positionV) isZero() bool   { return v.X.isZero() && v.Y.isZero() }

func parsePositionV(p *Parser) (positionV, error) {
	if x, err := TryParse(p, func(p *Parser) (posComp, error) { return parsePosComp(p, "HorizontalPositionKeyword") }); err == nil {
		switch x.Kind {
		case pcCenter:
			if y, err := TryParse(p, func(p *Parser) (posComp, error) { return parsePosComp(p, "VerticalPositionKeyword") }); err == nil {
				return positionV{X: x, Y: y}, nil
			}
			x2, err := TryParse(p, func(p *Parser) (posComp, error) { return parsePosComp(p, "HorizontalPositionKeyword") })
			if err != nil {
				x2 = posComp{Kind: pcCenter}
			}
			return positionV{X: x2, Y: posComp{Kind: pcCenter}}, nil
		case pcLength:
			if yk, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "VerticalPositionKeyword") }); err == nil {
				return positionV{X: x, Y: posComp{Kind: pcSide, Side: yk}}, nil
			}
			if y := tryLP(p); y != nil {
				return positionV{X: x, Y: posComp{Kind: pcLength, N: *y}}, nil
			}
			p.Try(func(p *Parser) error { return p.ExpectIdentMatching("center") })
			return positionV{X: x, Y: posComp{Kind: pcCenter}}, nil
		case pcSide:
			if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("center") }) == nil {
				return positionV{X: x, Y: posComp{Kind: pcCenter}}, nil
			}
			if yk, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "VerticalPositionKeyword") }); err == nil {
				return positionV{X: x, Y: posComp{Kind: pcSide, Side: yk, Offset: tryLP(p)}}, nil
			}
			lp := x.Offset
			x.Offset = nil
			if lp == nil {
				return positionV{X: x, Y: posComp{Kind: pcCenter}}, nil
			}
			return positionV{X: x, Y: posComp{Kind: pcLength, N: *lp}}, nil
		}
	}
	yk, err := parseEnum(p, "VerticalPositionKeyword")
	if err != nil {
		return positionV{}, err
	}
	type pair struct {
		ylp *Num
		x   posComp
	}
	if r, err := TryParse(p, func(p *Parser) (pair, error) {
		ylp := tryLP(p)
		if xk, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "HorizontalPositionKeyword") }); err == nil {
			return pair{ylp, posComp{Kind: pcSide, Side: xk, Offset: tryLP(p)}}, nil
		}
		if err := p.ExpectIdentMatching("center"); err != nil {
			return pair{}, err
		}
		return pair{ylp, posComp{Kind: pcCenter}}, nil
	}); err == nil {
		return positionV{X: r.x, Y: posComp{Kind: pcSide, Side: yk, Offset: r.ylp}}, nil
	}
	return positionV{X: posComp{Kind: pcCenter}, Y: posComp{Kind: pcSide, Side: yk}}, nil
}

func sideToLP(side string) Num {
	if side == "left" || side == "top" {
		return Num{Kind: nDim, V: 0, Unit: "px"}
	}
	return Num{Kind: nPct, V: 1}
}

func (v positionV) ToCSS(p *Printer) {
	x, y := v.X, v.Y
	switch {
	case x.Kind == pcSide && x.Offset != nil && x.Side != "left" && y.Kind == pcLength:
		x.ToCSS(p)
		p.WriteString(" top ")
		p.WriteNum(y.N)
	case x.Kind == pcSide && x.Offset != nil && x.Side != "left" && y.isCenter():
		x.ToCSS(p)
		p.WriteString(" center")
	case x.Kind == pcLength && y.Kind == pcSide && y.Offset != nil && y.Side != "top":
		p.WriteString("left ")
		p.WriteNum(x.N)
		p.WriteByte(' ')
		y.ToCSS(p)
	case x.isCenter() && y.isCenter():
		x.ToCSS(p)
	case x.Kind == pcLength && y.isCenter():
		p.WriteNum(x.N)
	case x.Kind == pcSide && x.Side == "left" && x.Offset != nil && y.isCenter():
		p.WriteNum(*x.Offset)
	case x.Kind == pcSide && x.Offset == nil && y.isCenter():
		p.WriteNum(sideToLP(x.Side))
	case x.isCenter() && y.Kind == pcSide && y.Offset == nil:
		y.ToCSS(p)
	case x.Kind == pcCenter && y.Kind == pcSide && y.Side == "bottom" && y.Offset != nil:
		p.WriteString("center ")
		y.ToCSS(p)
	case x.Kind == pcSide && x.Offset == nil && y.Kind == pcSide && y.Offset == nil:
		p.WriteNum(sideToLP(x.Side))
		p.WriteByte(' ')
		p.WriteNum(sideToLP(y.Side))
	default:
		zero := Num{Kind: nDim, V: 0, Unit: "px"}
		fifty := Num{Kind: nPct, V: 0.5}
		lenOf := func(c posComp, start string) *Num {
			switch {
			case c.Kind == pcSide && c.Side == start:
				if c.Offset != nil && !c.Offset.isZero() {
					return c.Offset
				}
				return &zero
			case c.Kind == pcLength && c.N.isZero():
				return &zero
			case c.Kind == pcLength:
				n := c.N
				return &n
			case c.Kind == pcCenter:
				return &fifty
			}
			return nil
		}
		xl, yl := lenOf(x, "left"), lenOf(y, "top")
		if xl != nil && yl != nil {
			p.WriteNum(*xl)
			p.WriteByte(' ')
			p.WriteNum(*yl)
		} else {
			x.ToCSS(p)
			p.WriteByte(' ')
			y.ToCSS(p)
		}
	}
}

// ---- images and gradients ----

// gradItem is GradientItem: a colour stop, or an interpolation hint. Its
// position is a LengthPercentage, or an AnglePercentage in a conic gradient.
type gradItem struct {
	Hint  bool
	Color CssColor
	Pos   *Num
}

type gradientV struct {
	Kind     string // linear, repeating-linear, radial, repeating-radial, conic, repeating-conic
	VP       VendorPrefix
	From     angleVal // conic
	Dir      lineDir
	Shape    string // radial: printed EndingShape ("" = default ellipse farthest-corner)
	Position positionV
	Items    []gradItem
}

type lineDir struct {
	Kind  uint8 // 0 angle, 1 horizontal, 2 vertical, 3 corner
	Angle angleVal
	H, V  string
}

// imageV is Image: one of these.
type imageV struct {
	None     bool
	URL      *string
	Gradient *gradientV
	Webkit   *webkitGradient // a Gradient too, upstream
	Set      *imageSet
}

func (im imageV) vendorPrefix() VendorPrefix {
	switch {
	case im.Gradient != nil:
		return im.Gradient.VP
	case im.Webkit != nil:
		return PrefixWebKit
	case im.Set != nil:
		return im.Set.VP
	}
	return 0
}

func (im imageV) hasVendorPrefix() bool {
	vp := im.vendorPrefix()
	return vp != 0 && vp != PrefixNone
}

func (im imageV) ToCSS(p *Printer) {
	switch {
	case im.URL != nil:
		p.WriteURL(*im.URL)
	case im.Gradient != nil:
		im.Gradient.ToCSS(p)
	case im.Webkit != nil:
		im.Webkit.ToCSS(p)
	case im.Set != nil:
		im.Set.ToCSS(p)
	default:
		p.WriteString("none")
	}
}

// gradientFeatures are the features of the gradient functions, both in the
// compatibility data and in the vendor prefix data.
var gradientFeatures = map[string]string{
	"linear": "LinearGradient", "repeating-linear": "RepeatingLinearGradient",
	"radial": "RadialGradient", "repeating-radial": "RepeatingRadialGradient",
	"conic": "ConicGradient", "repeating-conic": "RepeatingConicGradient",
}

func (im imageV) compatible(t Targets) bool {
	switch {
	case im.Webkit != nil:
		return t.Browsers == nil || isWebkitGradient(*t.Browsers)
	case im.Set != nil:
		return im.Set.compatible(t)
	case im.Gradient == nil:
		return true
	}
	if !t.IsCompatible(gradientFeatures[im.Gradient.Kind]) {
		return false
	}
	for _, it := range im.Gradient.Items {
		if it.Hint && !t.IsCompatible("GradientInterpolationHints") || !it.Hint && !it.Color.compatible(t) {
			return false
		}
	}
	return true
}

func (im imageV) necessaryFallbacks(t Targets) colorFallback {
	var kinds colorFallback
	if im.Gradient != nil {
		for _, it := range im.Gradient.Items {
			if !it.Hint {
				kinds |= it.Color.necessaryFallbacks(t)
			}
		}
	}
	return kinds
}

func (im imageV) fallback(kind colorFallback) Value {
	if im.Webkit != nil {
		return imageV{Webkit: im.Webkit.fallback(kind)}
	}
	if im.Gradient == nil {
		return im
	}
	g := *im.Gradient
	g.Items = slices.Clone(g.Items)
	for i := range g.Items {
		if it := &g.Items[i]; !it.Hint {
			it.Color = it.Color.fallback(kind)
		}
	}
	return imageV{Gradient: &g}
}

// canPrefix: conic gradients never had a vendor prefix.
func (g *gradientV) canPrefix() bool { return g.Kind != "conic" && g.Kind != "repeating-conic" }

// necessaryPrefixes is Image::get_necessary_prefixes.
func (im imageV) necessaryPrefixes(t Targets) VendorPrefix {
	if g := im.Gradient; g != nil && g.canPrefix() {
		return t.Prefixes(g.VP, gradientFeatures[g.Kind])
	}
	if im.Set != nil {
		return t.Prefixes(im.Set.VP, "ImageSet")
	}
	return PrefixNone
}

// prefixed is Image::get_prefixed: a gradient or an image-set() under another
// vendor prefix. The prefixed syntax counts the direction of a linear gradient
// differently.
func (im imageV) prefixed(vp VendorPrefix) imageV {
	if im.Set != nil {
		return imageV{Set: &imageSet{vp, im.Set.Options}}
	}
	if im.Gradient == nil || !im.Gradient.canPrefix() {
		return im
	}
	g := *im.Gradient
	if g.VP == PrefixNone && vp != PrefixNone {
		g.Dir = g.Dir.legacy()
	}
	g.VP = vp
	return imageV{Gradient: &g}
}

// imageLayer is a value with one image (ImageFallback): the image itself, a
// layer of background or mask, or a shorthand such as border-image.
type imageLayer interface {
	Value
	layerImage() imageV
	withImage(im imageV) Value
}

func (im imageV) layerImage() imageV         { return im }
func (im imageV) withImage(im2 imageV) Value { return im2 }

// necessaryPrefixes is the vendor prefixes for the gradients of v: only
// PrefixNone for a value without any.
func necessaryPrefixes(v Value, t Targets) VendorPrefix {
	switch v := v.(type) {
	case listVal:
		var vp VendorPrefix
		for _, x := range v {
			vp |= necessaryPrefixes(x, t)
		}
		return vp
	case imageLayer:
		return v.layerImage().necessaryPrefixes(t)
	}
	return PrefixNone
}

// withPrefix is v with its gradients under the vendor prefix vp.
func withPrefix(v Value, vp VendorPrefix) Value {
	switch v := v.(type) {
	case listVal:
		l := make(listVal, len(v))
		for i, x := range v {
			l[i] = withPrefix(x, vp)
		}
		return l
	case imageLayer:
		return v.withImage(v.layerImage().prefixed(vp))
	}
	return v
}

func parseImage(p *Parser) (imageV, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return imageV{None: true}, nil
	}
	if u, err := TryParse(p, func(p *Parser) (string, error) { return p.ExpectURL() }); err == nil {
		return imageV{URL: &u}, nil
	}
	if im, err := TryParse(p, parseGradientImage); err == nil {
		return im, nil
	}
	set, err := parseImageSet(p)
	return imageV{Set: set}, err
}

func parseGradientImage(p *Parser) (imageV, error) {
	if p.Try(func(p *Parser) error { return p.ExpectFunctionMatching("-webkit-gradient") }) == nil {
		g, err := ParseNestedBlock(p, parseWebkitGradient)
		return imageV{Webkit: g}, err
	}
	g, err := parseGradient(p)
	return imageV{Gradient: &g}, err
}

func parseGradient(p *Parser) (gradientV, error) {
	f, err := p.ExpectFunction()
	if err != nil {
		return gradientV{}, err
	}
	name := toLower(f)
	vp := PrefixNone
	for _, pre := range []struct {
		s  string
		vp VendorPrefix
	}{{"-webkit-", PrefixWebKit}, {"-moz-", PrefixMoz}, {"-o-", PrefixO}} {
		if strings.HasPrefix(name, pre.s) {
			name, vp = name[len(pre.s):], pre.vp
		}
	}
	return ParseNestedBlock(p, func(p *Parser) (gradientV, error) {
		switch name {
		case "linear-gradient", "repeating-linear-gradient":
			g := gradientV{Kind: strings.TrimSuffix(name, "-gradient"), VP: vp}
			if d, err := TryParse(p, func(p *Parser) (lineDir, error) { return parseLineDir(p, vp != PrefixNone) }); err == nil {
				if err := p.ExpectComma(); err != nil {
					return g, err
				}
				g.Dir = d
			} else {
				g.Dir = lineDir{Kind: 2, V: "bottom"}
			}
			items, err := parseGradItems(p, vtLengthPct)
			g.Items = items
			return g, err
		case "radial-gradient", "repeating-radial-gradient":
			g := gradientV{Kind: strings.TrimSuffix(name, "-gradient"), VP: vp}
			shape, shapeErr := TryParse(p, parseEndingShape)
			pos, posErr := TryParse(p, func(p *Parser) (positionV, error) {
				if err := p.ExpectIdentMatching("at"); err != nil {
					return positionV{}, err
				}
				return parsePositionV(p)
			})
			if shapeErr == nil || posErr == nil {
				if err := p.ExpectComma(); err != nil {
					return g, err
				}
			}
			if shapeErr == nil {
				g.Shape = shape
			}
			if posErr == nil {
				g.Position = pos
			} else {
				g.Position = centerPos
			}
			items, err := parseGradItems(p, vtLengthPct)
			g.Items = items
			return g, err
		case "conic-gradient", "repeating-conic-gradient":
			if vp != PrefixNone {
				return gradientV{}, errInvalidValue
			}
			g := gradientV{Kind: strings.TrimSuffix(name, "-gradient"), VP: vp}
			// Unitless zero angles are allowed here.
			from, fromErr := TryParse(p, func(p *Parser) (angleVal, error) {
				if err := p.ExpectIdentMatching("from"); err != nil {
					return angleVal{}, err
				}
				return parseAngle(p, true)
			})
			pos, posErr := TryParse(p, func(p *Parser) (positionV, error) {
				if err := p.ExpectIdentMatching("at"); err != nil {
					return positionV{}, err
				}
				return parsePositionV(p)
			})
			if fromErr == nil || posErr == nil {
				if err := p.ExpectComma(); err != nil {
					return g, err
				}
			}
			g.From = angleVal{V: 0, Unit: "deg"}
			if fromErr == nil {
				g.From = from
			}
			g.Position = centerPos
			if posErr == nil {
				g.Position = pos
			}
			items, err := parseGradItems(p, vtAnglePct)
			g.Items = items
			return g, err
		}
		return gradientV{}, errInvalidValue
	})
}

// parseEndingShape returns the printed shape ("" for the default
// ellipse farthest-corner).
func parseEndingShape(p *Parser) (string, error) {
	extent := func(p *Parser) (string, error) { return parseEnum(p, "ShapeExtent") }
	pr := func(f func(*Printer)) string {
		q := &Printer{Minify: true}
		f(q)
		return q.String()
	}
	// Ellipse
	if s, err := TryParse(p, func(p *Parser) (string, error) {
		if e, err := TryParse(p, extent); err == nil {
			if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("circle") }) == nil {
				return "", errInvalidValue
			}
			p.Try(func(p *Parser) error { return p.ExpectIdentMatching("ellipse") })
			return e, nil
		}
		if x, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) }); err == nil {
			y, err := parseNum(p, vtLengthPct)
			if err != nil {
				return "", err
			}
			p.Try(func(p *Parser) error { return p.ExpectIdentMatching("ellipse") })
			return pr(func(q *Printer) { q.WriteNum(x); q.WriteByte(' '); q.WriteNum(y) }), nil
		}
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("ellipse") }) == nil {
			if e, err := TryParse(p, extent); err == nil {
				return e, nil
			}
			if x, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) }); err == nil {
				y, err := parseNum(p, vtLengthPct)
				if err != nil {
					return "", err
				}
				return pr(func(q *Printer) { q.WriteNum(x); q.WriteByte(' '); q.WriteNum(y) }), nil
			}
			return "farthest-corner", nil
		}
		return "", errInvalidValue
	}); err == nil {
		if s == "farthest-corner" {
			return "", nil
		}
		return s, nil
	}
	// Circle
	circleExtent := func(e string) string {
		if e == "farthest-corner" {
			return "circle"
		}
		return "circle " + e
	}
	if e, err := TryParse(p, extent); err == nil {
		if err := p.ExpectIdentMatching("circle"); err != nil {
			return "", err
		}
		return circleExtent(e), nil
	}
	if l, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLength) }); err == nil {
		p.Try(func(p *Parser) error { return p.ExpectIdentMatching("circle") })
		return pr(func(q *Printer) { q.WriteNum(l) }), nil
	}
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("circle") }) == nil {
		if e, err := TryParse(p, extent); err == nil {
			return circleExtent(e), nil
		}
		if l, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLength) }); err == nil {
			return pr(func(q *Printer) { q.WriteNum(l) }), nil
		}
		return "circle", nil
	}
	return "", errInvalidValue
}

func parseLineDir(p *Parser, prefixed bool) (lineDir, error) {
	if a, err := TryParse(p, func(p *Parser) (angleVal, error) { return parseAngle(p, true) }); err == nil {
		return lineDir{Kind: 0, Angle: a}, nil
	}
	if !prefixed {
		if err := p.ExpectIdentMatching("to"); err != nil {
			return lineDir{}, err
		}
	}
	h := func(p *Parser) (string, error) { return parseEnum(p, "HorizontalPositionKeyword") }
	v := func(p *Parser) (string, error) { return parseEnum(p, "VerticalPositionKeyword") }
	if x, err := TryParse(p, h); err == nil {
		if y, err := TryParse(p, v); err == nil {
			return lineDir{Kind: 3, H: x, V: y}, nil
		}
		return lineDir{Kind: 1, H: x}, nil
	}
	y, err := v(p)
	if err != nil {
		return lineDir{}, err
	}
	if x, err := TryParse(p, h); err == nil {
		return lineDir{Kind: 3, H: x, V: y}, nil
	}
	return lineDir{Kind: 2, V: y}, nil
}

// parseGradItems is parse_items; t is the type of the positions.
func parseGradItems(p *Parser, t vt) ([]gradItem, error) {
	var items []gradItem
	seenStop := false
	position := func() *Num {
		if n, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, t) }); err == nil {
			return &n
		}
		return nil
	}
	for {
		_, err := ParseUntilBefore(p, DelimComma, func(p *Parser) (struct{}, error) {
			if seenStop {
				if hint := position(); hint != nil {
					seenStop = false
					items = append(items, gradItem{Hint: true, Pos: hint})
					return struct{}{}, nil
				}
			}
			c, err := ParseColor(p)
			if err != nil {
				return struct{}{}, err
			}
			items = append(items, gradItem{Color: c, Pos: position()})
			if second := position(); second != nil {
				items = append(items, gradItem{Color: c, Pos: second})
			}
			seenStop = true
			return struct{}{}, nil
		})
		if err != nil {
			return nil, err
		}
		tok, err := p.Next()
		if err != nil {
			break
		}
		if tok.Type != TComma {
			return nil, errUnexpected(tok)
		}
	}
	return items, nil
}

// legacy is convert_to_legacy_direction.
func (d lineDir) legacy() lineDir {
	opposite := map[string]string{"left": "right", "right": "left", "top": "bottom", "bottom": "top"}
	if d.Kind != 0 {
		d.H, d.V = opposite[d.H], opposite[d.V]
		return d
	}
	deg := mod32(abs32(450-d.Angle.toDeg()), 360)
	d.Angle = angleVal{V: float32(math.Round(float64(deg*1000))) / 1000, Unit: "deg"}
	return d
}

func (d lineDir) ToCSS(p *Printer, prefixed bool) {
	switch d.Kind {
	case 0:
		d.Angle.ToCSS(p)
	case 1:
		if p.Minify {
			if d.H == "left" {
				p.WriteString("270deg")
			} else {
				p.WriteString("90deg")
			}
			return
		}
		if !prefixed {
			p.WriteString("to ")
		}
		p.WriteString(d.H)
	case 2:
		if p.Minify {
			if d.V == "top" {
				p.WriteString("0deg")
			} else {
				p.WriteString("180deg")
			}
			return
		}
		if !prefixed {
			p.WriteString("to ")
		}
		p.WriteString(d.V)
	case 3:
		if !prefixed {
			p.WriteString("to ")
		}
		p.WriteString(d.V)
		p.WriteByte(' ')
		p.WriteString(d.H)
	}
}

func (p *Printer) writeGradItems(items []gradItem) {
	first := true
	var last *gradItem
	for i := range items {
		it := &items[i]
		if it.Hint && it.Pos.Kind == nPct && it.Pos.V == 0.5 {
			continue
		}
		if last != nil && !p.Targets.ShouldCompile("DoublePositionGradients", FeatDoublePositionGradients) {
			if !last.Hint && last.Pos != nil && !it.Hint && it.Pos != nil && last.Color.equal(it.Color) {
				p.WriteByte(' ')
				p.WriteNum(*it.Pos)
				last = nil
				continue
			}
		}
		if first {
			first = false
		} else {
			p.Delim(',', false)
		}
		if it.Hint {
			p.WriteNum(*it.Pos)
		} else {
			p.WriteColor(it.Color)
			if it.Pos != nil {
				p.WriteByte(' ')
				p.WriteNum(*it.Pos)
			}
		}
		last = it
	}
}

func (g *gradientV) ToCSS(p *Printer) {
	p.WriteString(g.VP.String())
	p.WriteString(g.Kind)
	p.WriteString("-gradient(")
	switch g.Kind {
	case "linear", "repeating-linear":
		prefixed := g.VP != PrefixNone
		angle := float32(-1)
		switch {
		case g.Dir.Kind == 2 && g.Dir.V == "bottom":
			angle = 180
		case g.Dir.Kind == 2 && g.Dir.V == "top":
			angle = 0
		case g.Dir.Kind == 0:
			angle = g.Dir.Angle.toDeg()
		}
		allPct := true
		for _, it := range g.Items {
			if it.Hint && it.Pos.Kind != nPct || !it.Hint && it.Pos != nil && it.Pos.Kind != nPct {
				allPct = false
			}
		}
		switch {
		case angle == 180:
			p.writeGradItems(g.Items)
		case angle == 0 && p.Minify && allPct:
			rev := make([]gradItem, len(g.Items))
			for i, it := range g.Items {
				r := it
				if it.Pos != nil {
					n := Num{Kind: nPct, V: 1 - it.Pos.V}
					r.Pos = &n
				}
				rev[len(g.Items)-1-i] = r
			}
			p.writeGradItems(rev)
		default:
			is180deg := g.Dir.Kind == 0 && g.Dir.Angle.Unit == "deg" && g.Dir.Angle.V == 180
			if !(g.Dir.Kind == 2 && g.Dir.V == "bottom") && !is180deg {
				g.Dir.ToCSS(p, prefixed)
				p.Delim(',', false)
			}
			p.writeGradItems(g.Items)
		}
	case "conic", "repeating-conic":
		if !g.From.isZero() {
			p.WriteString("from ")
			g.From.ToCSS(p)
			if g.Position.isCenter() {
				p.Delim(',', false)
			} else {
				p.WriteByte(' ')
			}
		}
		if !g.Position.isCenter() {
			p.WriteString("at ")
			g.Position.ToCSS(p)
			p.Delim(',', false)
		}
		p.writeGradItems(g.Items)
	default:
		if g.Shape != "" {
			p.WriteString(g.Shape)
			if g.Position.isCenter() {
				p.Delim(',', false)
			} else {
				p.WriteByte(' ')
			}
		}
		if !g.Position.isCenter() {
			p.WriteString("at ")
			g.Position.ToCSS(p)
			p.Delim(',', false)
		}
		p.writeGradItems(g.Items)
	}
	p.WriteByte(')')
}

// ---- background values ----

type bgSize struct {
	Kw   string // cover, contain, "" = explicit
	W, H lpaVal
}

func (s bgSize) ToCSS(p *Printer) {
	if s.Kw != "" {
		p.WriteString(s.Kw)
		return
	}
	s.W.ToCSS(p)
	if !s.H.Auto {
		p.WriteByte(' ')
		s.H.ToCSS(p)
	}
}

func (s bgSize) isDefault() bool { return s.Kw == "" && s.W.Auto && s.H.Auto }

func (s bgSize) compatible(t Targets) bool {
	return s.Kw != "" || s.W.compatible(t) && s.H.compatible(t)
}

func parseBgSize(p *Parser) (bgSize, error) {
	if w, err := TryParse(p, parseLPA); err == nil {
		h, err := TryParse(p, parseLPA)
		if err != nil {
			h = lpaVal{Auto: true}
		}
		return bgSize{W: w, H: h}, nil
	}
	id, err := p.ExpectIdent()
	if err != nil {
		return bgSize{}, err
	}
	switch l := toLower(id); l {
	case "cover", "contain":
		return bgSize{Kw: l}, nil
	}
	return bgSize{}, errInvalidValue
}

type bgRepeat struct{ X, Y string }

func (r bgRepeat) ToCSS(p *Printer) {
	switch {
	case r.X == "repeat" && r.Y == "no-repeat":
		p.WriteString("repeat-x")
	case r.X == "no-repeat" && r.Y == "repeat":
		p.WriteString("repeat-y")
	default:
		p.WriteString(r.X)
		if r.Y != r.X {
			p.WriteByte(' ')
			p.WriteString(r.Y)
		}
	}
}

func parseBgRepeat(p *Parser) (bgRepeat, error) {
	st := p.State()
	id, err := p.ExpectIdent()
	if err != nil {
		return bgRepeat{}, err
	}
	switch toLower(id) {
	case "repeat-x":
		return bgRepeat{"repeat", "no-repeat"}, nil
	case "repeat-y":
		return bgRepeat{"no-repeat", "repeat"}, nil
	}
	p.Reset(st)
	kw := func(p *Parser) (string, error) { return parseEnum(p, "BackgroundRepeatKeyword") }
	x, err := kw(p)
	if err != nil {
		return bgRepeat{}, err
	}
	y, err := TryParse(p, kw)
	if err != nil {
		y = x
	}
	return bgRepeat{x, y}, nil
}

type background struct {
	Image      imageV
	Color      CssColor
	Pos        positionV
	Repeat     bgRepeat
	Size       bgSize
	Attachment string
	Origin     string
	Clip       string
}

var transparentColor = CssColor{}

func isBackgroundBox(clip string) bool {
	return clip == "border-box" || clip == "padding-box" || clip == "content-box"
}

func (b background) ToCSS(p *Printer) {
	has := false
	sp := func() {
		if has {
			p.WriteByte(' ')
		}
		has = true
	}
	if !b.Color.equal(transparentColor) {
		sp()
		p.WriteColor(b.Color)
	}
	if !b.Image.None {
		sp()
		b.Image.ToCSS(p)
	}
	if !b.Pos.isZero() || !b.Size.isDefault() {
		sp()
		b.Pos.ToCSS(p)
		if !b.Size.isDefault() {
			p.Delim('/', true)
			b.Size.ToCSS(p)
		}
	}
	if b.Repeat != (bgRepeat{"repeat", "repeat"}) {
		sp()
		b.Repeat.ToCSS(p)
	}
	if b.Attachment != "scroll" {
		sp()
		p.WriteString(b.Attachment)
	}
	outputPaddingBox := b.Origin != "padding-box" || (b.Clip != "border-box" && isBackgroundBox(b.Clip))
	if outputPaddingBox {
		sp()
		p.WriteString(b.Origin)
	}
	if (outputPaddingBox && b.Clip != b.Origin) || b.Clip != "border-box" {
		sp()
		p.WriteString(b.Clip)
	}
	if !has {
		if p.Minify {
			b.Pos.ToCSS(p)
		} else {
			p.WriteString("none")
		}
	}
}

func (b background) layerImage() imageV { return b.Image }

func (b background) withImage(im imageV) Value {
	b.Image = im
	return b
}

func (b background) necessaryFallbacks(t Targets) colorFallback {
	return b.Color.necessaryFallbacks(t) | b.Image.necessaryFallbacks(t)
}

func (b background) fallback(kind colorFallback) Value {
	b.Color, b.Image = b.Color.fallback(kind), b.Image.fallback(kind).(imageV)
	return b
}

func parseBackground(p *Parser) (background, error) {
	var color *CssColor
	var pos *positionV
	var size *bgSize
	var image *imageV
	var repeat *bgRepeat
	var attachment, origin, clip string
	for {
		if color == nil {
			if c, err := TryParse(p, ParseColor); err == nil {
				color = &c
				continue
			}
		}
		if pos == nil {
			if v, err := TryParse(p, parsePositionV); err == nil {
				pos = &v
				if s, err := TryParse(p, func(p *Parser) (bgSize, error) {
					if err := p.ExpectDelim('/'); err != nil {
						return bgSize{}, err
					}
					return parseBgSize(p)
				}); err == nil {
					size = &s
				}
				continue
			}
		}
		if image == nil {
			if v, err := TryParse(p, parseImage); err == nil {
				image = &v
				continue
			}
		}
		if repeat == nil {
			if v, err := TryParse(p, parseBgRepeat); err == nil {
				repeat = &v
				continue
			}
		}
		if attachment == "" {
			if v, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "BackgroundAttachment") }); err == nil {
				attachment = v
				continue
			}
		}
		if origin == "" {
			if v, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "BackgroundOrigin") }); err == nil {
				origin = v
				continue
			}
		}
		if clip == "" {
			if v, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "BackgroundClip") }); err == nil {
				clip = v
				continue
			}
		}
		break
	}
	if clip == "" && origin != "" {
		clip = origin
	}
	b := background{Image: imageV{None: true}, Pos: defaultPosition(), Repeat: bgRepeat{"repeat", "repeat"}, Size: bgSize{W: lpaVal{Auto: true}, H: lpaVal{Auto: true}},
		Attachment: "scroll", Origin: "padding-box", Clip: "border-box"}
	if color != nil {
		b.Color = *color
	}
	if pos != nil {
		b.Pos = *pos
	}
	if size != nil {
		b.Size = *size
	}
	if image != nil {
		b.Image = *image
	}
	if repeat != nil {
		b.Repeat = *repeat
	}
	if attachment != "" {
		b.Attachment = attachment
	}
	if origin != "" {
		b.Origin = origin
	}
	if clip != "" {
		b.Clip = clip
	}
	return b, nil
}

// listVal is a comma-separated list of values (SmallVec<[T; 1]>).
type listVal []Value

func (l listVal) ToCSS(p *Printer) {
	for i, v := range l {
		if i > 0 {
			p.Delim(',', false)
		}
		v.ToCSS(p)
	}
}

func (l listVal) compatible(t Targets) bool {
	for _, v := range l {
		if !valueCompatible(v, t) {
			return false
		}
	}
	return true
}

func (l listVal) necessaryFallbacks(t Targets) colorFallback {
	var kinds colorFallback
	for _, v := range l {
		kinds |= necessaryFallbacks(v, t)
	}
	return kinds
}

func (l listVal) fallback(kind colorFallback) Value {
	out := make(listVal, len(l))
	for i, v := range l {
		out[i] = withFallback(v, kind)
	}
	return out
}

func parseList[T Value](p *Parser, f func(*Parser) (T, error)) (listVal, error) {
	items, err := ParseCommaSeparated(p, f)
	if err != nil {
		return nil, err
	}
	l := make(listVal, len(items))
	for i, v := range items {
		l[i] = v
	}
	return l, nil
}

// ---- handler ----

type backgroundHandler struct {
	color                                       *CssColor
	images                                      []imageV
	hasPrefix                                   bool
	xPos, yPos                                  []posComp
	repeats                                     []bgRepeat
	sizes                                       []bgSize
	attachments, origins                        []string
	clips                                       []string
	clipsVP                                     VendorPrefix
	hasImages, hasX, hasY, hasRepeats, hasSizes bool
	hasAttachments, hasOrigins, hasClips        bool
	decls                                       []Property
	flushed                                     uint16 // backgroundBits of the longhands declared so far
	hasAny                                      bool
}

// backgroundBits gives each background property its longhands, one bit each
// (BackgroundProperty).
var backgroundBits = map[string]uint16{
	"background-color": 1 << 0, "background-image": 1 << 1, "background-position-x": 1 << 2,
	"background-position-y": 1 << 3, "background-position": 3 << 2, "background-repeat": 1 << 4,
	"background-size": 1 << 5, "background-attachment": 1 << 6, "background-origin": 1 << 7,
	"background-clip": 1 << 8, "background": 1<<9 - 1,
}

func stringsEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func imagesEqual(a, b []imageV) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !valuesEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func (h *backgroundHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if backgroundBits[name] == 0 {
		return false
	}
	if pr.Unparsed {
		h.flush(dest, ctx)
		h.flushed |= backgroundBits[name]
		*dest = append(*dest, ctx.addUnparsedFallbacks(*pr))
		h.hasAny = true
		return true
	}
	if pr.Value == nil {
		return false
	}
	backgroundImage := func(imgs []imageV) {
		if h.hasImages && !imagesEqual(h.images, imgs) {
			for _, im := range imgs {
				if !valueCompatible(im, ctx.targets) {
					h.flush(dest, ctx)
					break
				}
			}
		}
		h.hasPrefix = false
		for _, im := range imgs {
			if im.hasVendorPrefix() {
				h.hasPrefix = true
			}
		}
		if h.hasPrefix {
			h.decls = append(h.decls, *pr)
		} else if ctx.targets.Browsers != nil {
			h.decls = nil
		}
	}
	switch name {
	case "background-color":
		c := pr.Value.(colorVal).C
		if h.color != nil && !h.color.equal(c) && !valueCompatible(pr.Value, ctx.targets) {
			h.flush(dest, ctx)
		}
		h.color = &c
	case "background-image":
		l := pr.Value.(listVal)
		imgs := make([]imageV, len(l))
		for i, v := range l {
			imgs[i] = v.(imageV)
		}
		backgroundImage(imgs)
		h.images, h.hasImages = imgs, true
	case "background-position":
		l := pr.Value.(listVal)
		h.xPos, h.yPos = nil, nil
		for _, v := range l {
			ps := v.(positionV)
			h.xPos = append(h.xPos, ps.X)
			h.yPos = append(h.yPos, ps.Y)
		}
		h.hasX, h.hasY = true, true
	case "background-position-x":
		h.xPos, h.hasX = nil, true
		for _, v := range pr.Value.(listVal) {
			h.xPos = append(h.xPos, v.(posComp))
		}
	case "background-position-y":
		h.yPos, h.hasY = nil, true
		for _, v := range pr.Value.(listVal) {
			h.yPos = append(h.yPos, v.(posComp))
		}
	case "background-repeat":
		h.repeats, h.hasRepeats = nil, true
		for _, v := range pr.Value.(listVal) {
			h.repeats = append(h.repeats, v.(bgRepeat))
		}
	case "background-size":
		h.sizes, h.hasSizes = nil, true
		for _, v := range pr.Value.(listVal) {
			h.sizes = append(h.sizes, v.(bgSize))
		}
	case "background-attachment":
		h.attachments, h.hasAttachments = kwList(pr.Value), true
	case "background-origin":
		h.origins, h.hasOrigins = kwList(pr.Value), true
	case "background-clip":
		clips := kwList(pr.Value)
		vp := pr.ID.Prefix
		if h.hasClips {
			if vp != h.clipsVP && !stringsEqual(clips, h.clips) {
				h.flush(dest, ctx)
				h.clips, h.clipsVP, h.hasClips = clips, vp, true
			} else {
				if !stringsEqual(clips, h.clips) {
					h.clips = clips
				}
				h.clipsVP |= vp
			}
		} else {
			h.clips, h.clipsVP, h.hasClips = clips, vp, true
		}
	case "background":
		l := pr.Value.(listVal)
		bgs := make([]background, len(l))
		imgs := make([]imageV, len(l))
		for i, v := range l {
			bgs[i] = v.(background)
			imgs[i] = bgs[i].Image
		}
		backgroundImage(imgs)
		c := bgs[len(bgs)-1].Color
		if h.color != nil && !h.color.equal(c) && !valueCompatible(colorVal{c}, ctx.targets) {
			h.flush(dest, ctx)
		}
		clips := make([]string, len(bgs))
		for i, b := range bgs {
			clips[i] = b.Clip
		}
		clipsVP := PrefixNone
		if h.hasClips {
			if clipsVP != h.clipsVP && !stringsEqual(h.clips, clips) {
				h.flush(dest, ctx)
			} else {
				clipsVP |= h.clipsVP
			}
		}
		h.color = &c
		h.images, h.hasImages = imgs, true
		h.xPos, h.yPos, h.repeats, h.sizes, h.attachments, h.origins = nil, nil, nil, nil, nil, nil
		for _, b := range bgs {
			h.xPos = append(h.xPos, b.Pos.X)
			h.yPos = append(h.yPos, b.Pos.Y)
			h.repeats = append(h.repeats, b.Repeat)
			h.sizes = append(h.sizes, b.Size)
			h.attachments = append(h.attachments, b.Attachment)
			h.origins = append(h.origins, b.Origin)
		}
		h.hasX, h.hasY, h.hasRepeats, h.hasSizes, h.hasAttachments, h.hasOrigins = true, true, true, true, true, true
		h.clips, h.clipsVP, h.hasClips = clips, clipsVP, true
	default:
		return false
	}
	h.hasAny = true
	return true
}

func kwList(v Value) []string {
	l := v.(listVal)
	out := make([]string, len(l))
	for i, x := range l {
		out[i] = string(x.(kwVal))
	}
	return out
}

func (h *backgroundHandler) finalize(dest *[]Property, ctx *handlerContext) {
	if h.hasPrefix && len(h.decls) > 0 {
		h.decls = h.decls[:len(h.decls)-1]
	}
	*dest = append(*dest, h.decls...)
	h.decls = nil
	h.flush(dest, ctx)
	h.flushed = 0
}

func (h *backgroundHandler) reset() {
	h.color = nil
	h.images, h.xPos, h.yPos, h.repeats, h.sizes, h.attachments, h.origins, h.clips = nil, nil, nil, nil, nil, nil, nil, nil
	h.hasImages, h.hasX, h.hasY, h.hasRepeats, h.hasSizes, h.hasAttachments, h.hasOrigins, h.hasClips = false, false, false, false, false, false, false, false
	h.clipsVP = 0
}

func (h *backgroundHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	push := func(name string, v Value) {
		pr := newProp(name, v)
		if h.flushed&backgroundBits[name] == 0 {
			pr.Value = appendFallbacks(dest, pr.ID, v, ctx.targets)
		}
		h.flushed |= backgroundBits[name]
		*dest = append(*dest, pr)
	}
	if h.color != nil && h.hasImages && h.hasX && h.hasY && h.hasRepeats && h.hasSizes && h.hasAttachments && h.hasOrigins && h.hasClips {
		n := len(h.images)
		if len(h.xPos) == n && len(h.yPos) == n && len(h.repeats) == n && len(h.sizes) == n && len(h.attachments) == n && len(h.origins) == n && len(h.clips) == n {
			clipPrefixes := h.clipsVP
			for _, c := range h.clips {
				if c == "text" {
					clipPrefixes = ctx.targets.Prefixes(h.clipsVP, "BackgroundClip")
					break
				}
			}
			bgs := make(listVal, n)
			for i := 0; i < n; i++ {
				b := background{Image: h.images[i], Pos: positionV{X: h.xPos[i], Y: h.yPos[i]}, Repeat: h.repeats[i], Size: h.sizes[i],
					Attachment: h.attachments[i], Origin: h.origins[i], Clip: h.clips[i]}
				if i == n-1 {
					b.Color = *h.color
				}
				if clipPrefixes != PrefixNone {
					b.Clip = "border-box"
				}
				bgs[i] = b
			}
			push("background", bgs)
			if clipPrefixes != PrefixNone {
				clips := make(listVal, n)
				for i, c := range h.clips {
					clips[i] = kwVal(c)
				}
				*dest = append(*dest, newPrefixedProp("background-clip", clips, clipPrefixes))
				h.flushed |= backgroundBits["background-clip"]
			}
			h.reset()
			return
		}
	}
	if h.color != nil {
		push("background-color", colorVal{*h.color})
	}
	if h.hasImages {
		l := make(listVal, len(h.images))
		for i, im := range h.images {
			l[i] = im
		}
		push("background-image", l)
	}
	if h.hasX && h.hasY && len(h.xPos) == len(h.yPos) {
		l := make(listVal, len(h.xPos))
		for i := range h.xPos {
			l[i] = positionV{X: h.xPos[i], Y: h.yPos[i]}
		}
		push("background-position", l)
	} else {
		if h.hasX {
			l := make(listVal, len(h.xPos))
			for i, v := range h.xPos {
				l[i] = v
			}
			push("background-position-x", l)
		}
		if h.hasY {
			l := make(listVal, len(h.yPos))
			for i, v := range h.yPos {
				l[i] = v
			}
			push("background-position-y", l)
		}
	}
	if h.hasRepeats {
		l := make(listVal, len(h.repeats))
		for i, v := range h.repeats {
			l[i] = v
		}
		push("background-repeat", l)
	}
	if h.hasSizes {
		l := make(listVal, len(h.sizes))
		for i, v := range h.sizes {
			l[i] = v
		}
		push("background-size", l)
	}
	kws := func(ss []string) listVal {
		l := make(listVal, len(ss))
		for i, s := range ss {
			l[i] = kwVal(s)
		}
		return l
	}
	if h.hasAttachments {
		push("background-attachment", kws(h.attachments))
	}
	if h.hasOrigins {
		push("background-origin", kws(h.origins))
	}
	if h.hasClips {
		prefixes := h.clipsVP
		for _, c := range h.clips {
			if c == "text" {
				prefixes = ctx.targets.Prefixes(h.clipsVP, "BackgroundClip")
				break
			}
		}
		*dest = append(*dest, newPrefixedProp("background-clip", kws(h.clips), prefixes))
		h.flushed |= backgroundBits["background-clip"]
	}
	h.reset()
}

func init() {
	reg("background", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseBackground) })
	reg("background-image", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseImage) })
	reg("background-position", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parsePositionV) })
	reg("background-position-x", func(p *Parser, _ PropertyID) (Value, error) {
		return parseList(p, func(p *Parser) (posComp, error) { return parsePosComp(p, "HorizontalPositionKeyword") })
	})
	reg("background-position-y", func(p *Parser, _ PropertyID) (Value, error) {
		return parseList(p, func(p *Parser) (posComp, error) { return parsePosComp(p, "VerticalPositionKeyword") })
	})
	reg("background-repeat", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseBgRepeat) })
	reg("background-size", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseBgSize) })
	enumList := func(enum string) func(p *Parser, _ PropertyID) (Value, error) {
		return func(p *Parser, _ PropertyID) (Value, error) {
			return parseList(p, func(p *Parser) (kwVal, error) {
				s, err := parseEnum(p, enum)
				return kwVal(s), err
			})
		}
	}
	reg("background-attachment", enumList("BackgroundAttachment"))
	reg("background-origin", enumList("BackgroundOrigin"))
	reg("background-clip", enumList("BackgroundClip"))
}
