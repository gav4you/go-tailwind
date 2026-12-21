// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/transform.rs.
// Matrix decomposition is not ported: upstream disables it in
// TransformList::to_css (issue #288), so it never affects output.

package lightningcss

import "strings"

// transformFn is one Transform. Lengths/percentages are Num; Ns holds
// numbers (scale factors, rotate3d axis, matrix entries).
type transformFn struct {
	Name string // canonical lower-case name: translate, translatex, ..., matrix3d
	L    []Num
	Ns   []float32
	A    []angleVal
}

func lpZero(n Num) bool { return n.isZero() }

func writeAngleUZ(p *Printer, a angleVal) {
	if a.isZero() {
		p.WriteNumber(0)
	} else {
		a.ToCSS(p)
	}
}

func (t transformFn) ToCSS(p *Printer) {
	m := p.Minify
	open := func(s string) { p.WriteString(s); p.WriteByte('(') }
	nums := func(ns []float32) {
		for i, n := range ns {
			if i > 0 {
				p.Delim(',', false)
			}
			p.WriteNumber(n)
		}
	}
	switch t.Name {
	case "translate":
		x, y := t.L[0], t.L[1]
		if m && lpZero(x) && !lpZero(y) {
			open("translateY")
			p.WriteNum(y)
		} else {
			open("translate")
			p.WriteNum(x)
			if !lpZero(y) {
				p.Delim(',', false)
				p.WriteNum(y)
			}
		}
	case "translatex":
		if m {
			open("translate")
		} else {
			open("translateX")
		}
		p.WriteNum(t.L[0])
	case "translatey":
		open("translateY")
		p.WriteNum(t.L[0])
	case "translatez":
		open("translateZ")
		p.WriteNum(t.L[0])
	case "translate3d":
		x, y, z := t.L[0], t.L[1], t.L[2]
		switch {
		case m && !lpZero(x) && lpZero(y) && lpZero(z):
			open("translate")
			p.WriteNum(x)
		case m && lpZero(x) && !lpZero(y) && lpZero(z):
			open("translateY")
			p.WriteNum(y)
		case m && lpZero(x) && lpZero(y) && !lpZero(z):
			open("translateZ")
			p.WriteNum(z)
		case m && lpZero(z):
			open("translate")
			p.WriteNum(x)
			p.Delim(',', false)
			p.WriteNum(y)
		default:
			open("translate3d")
			p.WriteNum(x)
			p.Delim(',', false)
			p.WriteNum(y)
			p.Delim(',', false)
			p.WriteNum(z)
		}
	case "scale":
		x, y := t.Ns[0], t.Ns[1]
		switch {
		case m && x == 1 && y != 1:
			open("scaleY")
			p.WriteNumber(y)
		case m && x != 1 && y == 1:
			open("scaleX")
			p.WriteNumber(x)
		default:
			open("scale")
			p.WriteNumber(x)
			if y != x {
				p.Delim(',', false)
				p.WriteNumber(y)
			}
		}
	case "scalex":
		open("scaleX")
		p.WriteNumber(t.Ns[0])
	case "scaley":
		open("scaleY")
		p.WriteNumber(t.Ns[0])
	case "scalez":
		open("scaleZ")
		p.WriteNumber(t.Ns[0])
	case "scale3d":
		x, y, z := t.Ns[0], t.Ns[1], t.Ns[2]
		switch {
		case m && z == 1 && x == y:
			open("scale")
			p.WriteNumber(x)
		case m && x != 1 && y == 1 && z == 1:
			open("scaleX")
			p.WriteNumber(x)
		case m && x == 1 && y != 1 && z == 1:
			open("scaleY")
			p.WriteNumber(y)
		case m && x == 1 && y == 1 && z != 1:
			open("scaleZ")
			p.WriteNumber(z)
		case m && z == 1:
			open("scale")
			nums([]float32{x, y})
		default:
			open("scale3d")
			nums([]float32{x, y, z})
		}
	case "rotate":
		open("rotate")
		writeAngleUZ(p, t.A[0])
	case "rotatex":
		open("rotateX")
		writeAngleUZ(p, t.A[0])
	case "rotatey":
		open("rotateY")
		writeAngleUZ(p, t.A[0])
	case "rotatez":
		if m {
			open("rotate")
		} else {
			open("rotateZ")
		}
		writeAngleUZ(p, t.A[0])
	case "rotate3d":
		x, y, z := t.Ns[0], t.Ns[1], t.Ns[2]
		switch {
		case m && x == 1 && y == 0 && z == 0:
			open("rotateX")
		case m && x == 0 && y == 1 && z == 0:
			open("rotateY")
		case m && x == 0 && y == 0 && z == 1:
			open("rotate")
		default:
			open("rotate3d")
			nums([]float32{x, y, z})
			p.Delim(',', false)
		}
		writeAngleUZ(p, t.A[0])
	case "skew":
		x, y := t.A[0], t.A[1]
		if m && x.isZero() && !y.isZero() {
			open("skewY")
			writeAngleUZ(p, y)
		} else {
			open("skew")
			x.ToCSS(p)
			if !y.isZero() {
				p.Delim(',', false)
				writeAngleUZ(p, y)
			}
		}
	case "skewx":
		if m {
			open("skew")
		} else {
			open("skewX")
		}
		writeAngleUZ(p, t.A[0])
	case "skewy":
		open("skewY")
		writeAngleUZ(p, t.A[0])
	case "perspective":
		open("perspective")
		p.WriteNum(t.L[0])
	case "matrix", "matrix3d":
		open(t.Name)
		nums(t.Ns)
	}
	p.WriteByte(')')
}

func parseNumberF(p *Parser) (float32, error) {
	n, err := parseCSSNumber(p)
	return float32(n), err
}

// convertPercentageToNumber: NumberOrPercentage with percentages as fractions.
func convertPercentageToNumber(p *Parser) (float32, error) {
	v, err := parseNOP(p)
	return v.V, err
}

func parseTransformFn(p *Parser) (transformFn, error) {
	f, err := p.ExpectFunction()
	if err != nil {
		return transformFn{}, err
	}
	name := strings.ToLower(f)
	return ParseNestedBlock(p, func(p *Parser) (transformFn, error) {
		t := transformFn{Name: name}
		lp := func() (Num, error) { return parseNum(p, vtLengthPct) }
		length := func() (Num, error) { return parseNum(p, vtLength) }
		angle := func() (angleVal, error) { return parseAngle(p, true) }
		comma := func() bool { return p.Try(func(p *Parser) error { return p.ExpectComma() }) == nil }
		seq := func(n int, f func() (float32, error)) error {
			for i := 0; i < n; i++ {
				if i > 0 {
					if err := p.ExpectComma(); err != nil {
						return err
					}
				}
				v, err := f()
				if err != nil {
					return err
				}
				t.Ns = append(t.Ns, v)
			}
			return nil
		}
		numF := func() (float32, error) { return parseNumberF(p) }
		pctF := func() (float32, error) { return convertPercentageToNumber(p) }
		switch name {
		case "matrix":
			return t, seq(6, numF)
		case "matrix3d":
			return t, seq(16, numF)
		case "translate":
			x, err := lp()
			if err != nil {
				return t, err
			}
			y := Num{Kind: nDim, V: 0, Unit: "px"}
			if comma() {
				if y, err = lp(); err != nil {
					return t, err
				}
			}
			t.L = []Num{x, y}
			return t, nil
		case "translatex", "translatey":
			x, err := lp()
			t.L = []Num{x}
			return t, err
		case "translatez", "perspective":
			z, err := length()
			t.L = []Num{z}
			return t, err
		case "translate3d":
			x, err := lp()
			if err != nil {
				return t, err
			}
			if err := p.ExpectComma(); err != nil {
				return t, err
			}
			y, err := lp()
			if err != nil {
				return t, err
			}
			if err := p.ExpectComma(); err != nil {
				return t, err
			}
			z, err := length()
			t.L = []Num{x, y, z}
			return t, err
		case "scale":
			x, err := pctF()
			if err != nil {
				return t, err
			}
			y := x
			if comma() {
				if y, err = pctF(); err != nil {
					return t, err
				}
			}
			t.Ns = []float32{x, y}
			return t, nil
		case "scalex", "scaley", "scalez":
			return t, seq(1, pctF)
		case "scale3d":
			return t, seq(3, pctF)
		case "rotate", "rotatex", "rotatey", "rotatez", "skewx", "skewy":
			a, err := angle()
			t.A = []angleVal{a}
			return t, err
		case "rotate3d":
			if err := seq(3, numF); err != nil {
				return t, err
			}
			if err := p.ExpectComma(); err != nil {
				return t, err
			}
			a, err := angle()
			t.A = []angleVal{a}
			return t, err
		case "skew":
			x, err := angle()
			if err != nil {
				return t, err
			}
			y := angleVal{V: 0, Unit: "deg"}
			if comma() {
				if y, err = angle(); err != nil {
					return t, err
				}
			}
			t.A = []angleVal{x, y}
			return t, nil
		}
		return t, errInvalidValue
	})
}

type transformList []transformFn

func (l transformList) ToCSS(p *Printer) {
	if len(l) == 0 {
		p.WriteString("none")
		return
	}
	for i, t := range l {
		if i > 0 {
			p.Whitespace()
		}
		t.ToCSS(p)
	}
}

func parseTransformList(p *Parser) (transformList, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return transformList{}, nil
	}
	p.SkipWhitespace()
	first, err := parseTransformFn(p)
	if err != nil {
		return nil, err
	}
	l := transformList{first}
	for {
		p.SkipWhitespace()
		t, err := TryParse(p, parseTransformFn)
		if err != nil {
			return l, nil
		}
		l = append(l, t)
	}
}

// ---- translate / rotate / scale properties ----

type translateVal struct {
	None    bool
	X, Y, Z Num
}

func (v translateVal) ToCSS(p *Printer) {
	if v.None {
		p.WriteString("none")
		return
	}
	p.WriteNum(v.X)
	if !v.Y.isZero() || !v.Z.isZero() {
		p.WriteByte(' ')
		p.WriteNum(v.Y)
		if !v.Z.isZero() {
			p.WriteByte(' ')
			p.WriteNum(v.Z)
		}
	}
}

func (v translateVal) toTransform() transformFn {
	if v.None {
		return transformFn{Name: "translate3d", L: []Num{zeroPx, zeroPx, zeroPx}}
	}
	return transformFn{Name: "translate3d", L: []Num{v.X, v.Y, v.Z}}
}

func parseTranslateVal(p *Parser) (translateVal, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return translateVal{None: true}, nil
	}
	x, err := parseNum(p, vtLengthPct)
	if err != nil {
		return translateVal{}, err
	}
	v := translateVal{X: x, Y: zeroPx, Z: zeroPx}
	if y, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) }); err == nil {
		v.Y = y
		if z, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLength) }); err == nil {
			v.Z = z
		}
	}
	return v, nil
}

type rotateVal struct {
	None    bool
	X, Y, Z float32
	A       angleVal
}

func (v rotateVal) ToCSS(p *Printer) {
	if v.None {
		p.WriteString("none")
		return
	}
	neg := func(c float32) angleVal {
		if c < 0 {
			return angleVal{V: -v.A.V, Unit: v.A.Unit}
		}
		return v.A
	}
	switch {
	case v.Y == 0 && v.Z == 0 && v.X != 0:
		p.WriteString("x ")
		neg(v.X).ToCSS(p)
	case v.X == 0 && v.Z == 0 && v.Y != 0:
		p.WriteString("y ")
		neg(v.Y).ToCSS(p)
	case v.X == 0 && v.Y == 0 && v.Z != 0:
		neg(v.Z).ToCSS(p)
	default:
		p.WriteNumber(v.X)
		p.WriteByte(' ')
		p.WriteNumber(v.Y)
		p.WriteByte(' ')
		p.WriteNumber(v.Z)
		p.WriteByte(' ')
		v.A.ToCSS(p)
	}
}

func (v rotateVal) toTransform() transformFn {
	if v.None {
		return transformFn{Name: "rotate3d", Ns: []float32{0, 0, 1}, A: []angleVal{{0, "deg"}}}
	}
	return transformFn{Name: "rotate3d", Ns: []float32{v.X, v.Y, v.Z}, A: []angleVal{v.A}}
}

func parseRotateVal(p *Parser) (rotateVal, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return rotateVal{None: true}, nil
	}
	a, aerr := TryParse(p, func(p *Parser) (angleVal, error) { return parseAngle(p, false) })
	type xyz [3]float32
	axis, err := TryParse(p, func(p *Parser) (xyz, error) {
		w, err := expectOneOf(p, "x", "y", "z")
		switch w {
		case "x":
			return xyz{1, 0, 0}, err
		case "y":
			return xyz{0, 1, 0}, err
		}
		return xyz{0, 0, 1}, err
	})
	if err != nil {
		axis, err = TryParse(p, func(p *Parser) (xyz, error) {
			var r xyz
			for i := range r {
				n, err := parseNumberF(p)
				if err != nil {
					return r, err
				}
				r[i] = n
			}
			return r, nil
		})
		if err != nil {
			axis = xyz{0, 0, 1}
		}
	}
	if aerr != nil {
		if a, aerr = parseAngle(p, false); aerr != nil {
			return rotateVal{}, aerr
		}
	}
	return rotateVal{X: axis[0], Y: axis[1], Z: axis[2], A: a}, nil
}

type scaleVal struct {
	None    bool
	X, Y, Z float32
}

func (v scaleVal) ToCSS(p *Printer) {
	if v.None {
		p.WriteString("none")
		return
	}
	p.WriteNumber(v.X)
	if v.Y != v.X || v.Z != 1 {
		p.WriteByte(' ')
		p.WriteNumber(v.Y)
		if v.Z != 1 {
			p.WriteByte(' ')
			p.WriteNumber(v.Z)
		}
	}
}

func (v scaleVal) toTransform() transformFn {
	if v.None {
		return transformFn{Name: "scale3d", Ns: []float32{1, 1, 1}}
	}
	return transformFn{Name: "scale3d", Ns: []float32{v.X, v.Y, v.Z}}
}

func parseScaleVal(p *Parser) (scaleVal, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return scaleVal{None: true}, nil
	}
	x, err := convertPercentageToNumber(p)
	if err != nil {
		return scaleVal{}, err
	}
	v := scaleVal{X: x, Y: x, Z: 1}
	if y, err := TryParse(p, convertPercentageToNumber); err == nil {
		v.Y = y
		if z, err := TryParse(p, convertPercentageToNumber); err == nil {
			v.Z = z
		}
	}
	return v, nil
}

// ---- handler ----

type transformHandler struct {
	transform             transformList
	vp                    VendorPrefix
	hasTransform          bool
	translate, rotate, sc Value
	hasAny                bool
}

func (h *transformHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	switch name {
	case "transform", "translate", "rotate", "scale":
	default:
		return false
	}
	if pr.Unparsed {
		h.flush(dest, ctx)
		np := *pr
		if name == "transform" {
			vp := np.ID.Prefix
			if vp == 0 {
				vp = PrefixNone
			}
			np.ID.Prefix = ctx.targets.Prefixes(vp, "Transform")
		}
		*dest = append(*dest, np)
		return true
	}
	if pr.Value == nil {
		return false
	}
	individual := func(slot *Value, t transformFn) {
		if h.hasTransform {
			h.transform = append(append(transformList(nil), h.transform...), t)
		} else {
			*slot = pr.Value
			h.hasAny = true
		}
	}
	switch name {
	case "transform":
		v := pr.Value.(transformList)
		vp := pr.ID.Prefix
		if h.hasTransform && !valuesEqual(h.transform, v) && !h.vp.Contains(vp) {
			h.flush(dest, ctx)
		}
		if h.hasTransform {
			h.transform = v
			h.vp |= vp
		} else {
			h.transform, h.vp, h.hasTransform = v, vp, true
			h.hasAny = true
		}
		h.translate, h.rotate, h.sc = nil, nil, nil
	case "translate":
		individual(&h.translate, pr.Value.(translateVal).toTransform())
	case "rotate":
		individual(&h.rotate, pr.Value.(rotateVal).toTransform())
	case "scale":
		individual(&h.sc, pr.Value.(scaleVal).toTransform())
	}
	return true
}

func (h *transformHandler) finalize(dest *[]Property, ctx *handlerContext) { h.flush(dest, ctx) }

func (h *transformHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	if h.hasTransform {
		*dest = append(*dest, newPrefixedProp("transform", h.transform, ctx.targets.Prefixes(h.vp, "Transform")))
	}
	for _, x := range []struct {
		n string
		v Value
	}{{"translate", h.translate}, {"rotate", h.rotate}, {"scale", h.sc}} {
		if x.v != nil {
			*dest = append(*dest, newProp(x.n, x.v))
		}
	}
	h.transform, h.vp, h.hasTransform = nil, 0, false
	h.translate, h.rotate, h.sc = nil, nil, nil
}

func init() {
	reg("transform", func(p *Parser, _ PropertyID) (Value, error) { return parseTransformList(p) })
	reg("translate", func(p *Parser, _ PropertyID) (Value, error) { return parseTranslateVal(p) })
	reg("rotate", func(p *Parser, _ PropertyID) (Value, error) { return parseRotateVal(p) })
	reg("scale", func(p *Parser, _ PropertyID) (Value, error) { return parseScaleVal(p) })
	reg("transform-origin perspective-origin", func(p *Parser, _ PropertyID) (Value, error) { return parsePositionV(p) })
	reg("perspective", func(p *Parser, _ PropertyID) (Value, error) {
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
			return kwVal("none"), nil
		}
		n, err := parseNum(p, vtLength)
		return numVal{N: n}, err
	})
}
