// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's numeric values: values/calc.rs
// (calc() only: Postiz's sheet uses no other math function), length.rs and
// percentage.rs. One Go type, Num, stands for Length, LengthPercentage
// (DimensionPercentage<LengthValue>), Percentage and CSSNumber; the value
// type (vt) given to the parser says which one it is.

package lightningcss

import (
	"math"
	"strings"
)

type vt uint8

const (
	vtLength    vt = iota // Length: LengthValue | Calc<Length>
	vtLengthPct           // LengthPercentage
	vtNumber              // CSSNumber (Calc<f32>)
	vtPercentage
)

type numKind uint8

const (
	nDim numKind = iota // a length value (Unit set), or a number for vtNumber
	nPct
	nCalc
)

// Num is a Length, LengthPercentage, Percentage or number.
type Num struct {
	Kind numKind
	V    float32
	Unit string // lower-case length unit
	Calc *Calc
}

type calcKind uint8

const (
	cValue calcKind = iota
	cNumber
	cSum
	cProduct
	cFunction // MathFunction::Calc
	cMin      // MathFunction::Min (Args)
	cMax      // MathFunction::Max (Args)
	cClamp    // MathFunction::Clamp (Args: min, center, max)
)

// Calc is Calc<V>; MathFunction is only Calc(c) here.
type Calc struct {
	Kind calcKind
	Val  *Num
	N    float32
	A, B *Calc
	Args []*Calc
}

// isMathFn reports a MathFunction other than calc().
func (c *Calc) isMathFn() bool { return c.Kind == cMin || c.Kind == cMax || c.Kind == cClamp }

const (
	pxPerIn = float32(96.0)
	pxPerCm = pxPerIn / 2.54
	pxPerMm = pxPerCm / 10.0
	pxPerQ  = pxPerCm / 40.0
	pxPerPt = pxPerIn / 72.0
	pxPerPc = pxPerIn / 6.0
)

func lengthToPx(v float32, unit string) (float32, bool) {
	switch unit {
	case "px":
		return v, true
	case "in":
		return v * pxPerIn, true
	case "cm":
		return v * pxPerCm, true
	case "mm":
		return v * pxPerMm, true
	case "q":
		return v * pxPerQ, true
	case "pt":
		return v * pxPerPt, true
	case "pc":
		return v * pxPerPc, true
	}
	return 0, false
}

func numSign(v float32) float32 {
	if v == 0 {
		if math.Signbit(float64(v)) {
			return float32(math.Copysign(0, -1))
		}
		return 0
	}
	if v < 0 {
		return -1
	}
	return 1
}

func signNeg(s float32) bool { return math.Signbit(float64(s)) }

// ---- parsing ----

// parseLengthValue is LengthValue::parse.
func parseLengthValue(p *Parser) (Num, error) {
	tok, err := p.Next()
	if err != nil {
		return Num{}, err
	}
	switch tok.Type {
	case TDimension:
		u := strings.ToLower(tok.Unit)
		if lengthUnits[u] {
			return Num{Kind: nDim, V: tok.Num, Unit: u}, nil
		}
	case TNumber:
		return Num{Kind: nDim, V: tok.Num, Unit: "px"}, nil
	}
	return Num{}, errUnexpected(tok)
}

// parseNum parses a value of type t (Length::parse, LengthPercentage::parse,
// Percentage::parse, or a number with calc()).
func parseNum(p *Parser, t vt) (Num, error) {
	if c, err := TryParse(p, func(p *Parser) (*Calc, error) { return parseCalc(p, t) }); err == nil {
		if c.Kind == cValue {
			return *c.Val, nil
		}
		if t == vtNumber && c.Kind == cNumber {
			return Num{Kind: nDim, V: c.N}, nil
		}
		if t == vtPercentage {
			return Num{}, errInvalidValue
		}
		return Num{Kind: nCalc, Calc: c}, nil
	}
	switch t {
	case vtLength:
		return parseLengthValue(p)
	case vtLengthPct:
		if v, err := TryParse(p, parseLengthValue); err == nil {
			return v, nil
		}
		if v, err := TryParse(p, func(p *Parser) (float32, error) { return p.ExpectPercentage() }); err == nil {
			return Num{Kind: nPct, V: v}, nil
		}
		tok, _ := p.Next()
		return Num{}, errUnexpected(tok)
	case vtPercentage:
		v, err := p.ExpectPercentage()
		return Num{Kind: nPct, V: v}, err
	case vtNumber:
		v, err := p.ExpectNumber()
		return Num{Kind: nDim, V: v}, err
	}
	return Num{}, errInvalidValue
}

// parseCalc is Calc::parse_with: calc(), min(), max() and clamp() (the
// other math functions are not ported).
func parseCalc(p *Parser, t vt) (*Calc, error) {
	f, err := p.ExpectFunction()
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(f) {
	case "calc":
	case "min", "max":
		args, err := ParseNestedBlock(p, func(p *Parser) ([]*Calc, error) {
			return ParseCommaSeparated(p, func(p *Parser) (*Calc, error) { return parseCalcSum(p, t) })
		})
		if err != nil {
			return nil, err
		}
		kind, want := cMin, -1
		if strings.EqualFold(f, "max") {
			kind, want = cMax, 1
		}
		reduced := reduceCalcArgs(args, want)
		if len(reduced) == 1 {
			return reduced[0], nil
		}
		return &Calc{Kind: kind, Args: reduced}, nil
	case "clamp":
		args, err := ParseNestedBlock(p, func(p *Parser) ([]*Calc, error) {
			a, err := parseCalcSum(p, t)
			if err != nil {
				return nil, err
			}
			if err := p.ExpectComma(); err != nil {
				return nil, err
			}
			b, err := parseCalcSum(p, t)
			if err != nil {
				return nil, err
			}
			if err := p.ExpectComma(); err != nil {
				return nil, err
			}
			c, err := parseCalcSum(p, t)
			if err != nil {
				return nil, err
			}
			return []*Calc{a, b, c}, nil
		})
		if err != nil {
			return nil, err
		}
		min, center, max := args[0], args[1], args[2]
		// The minimum wins over the maximum if they are in the wrong order.
		cmp, ok := calcCmp(center, max)
		if ok {
			if cmp > 0 {
				center = max
			}
			max = nil
			if cmp2, ok2 := calcCmp(center, min); ok2 {
				if cmp2 < 0 {
					center = min
				}
				min = nil
			}
		}
		switch {
		case min == nil && max == nil:
			return center, nil
		case max == nil:
			return &Calc{Kind: cMax, Args: []*Calc{min, center}}, nil
		case min == nil:
			return &Calc{Kind: cMin, Args: []*Calc{center, max}}, nil
		}
		return &Calc{Kind: cClamp, Args: []*Calc{min, center, max}}, nil
	default:
		return nil, errInvalidValue
	}
	c, err := ParseNestedBlock(p, func(p *Parser) (*Calc, error) { return parseCalcSum(p, t) })
	if err != nil {
		return nil, err
	}
	if c.Kind == cValue || c.Kind == cNumber {
		return c, nil
	}
	return &Calc{Kind: cFunction, A: c}, nil
}

func parseCalcSum(p *Parser, t vt) (*Calc, error) {
	cur, err := parseCalcProduct(p, t)
	if err != nil {
		return nil, err
	}
	for {
		start := p.State()
		tok, err := p.NextIncludingWhitespace()
		if err != nil || tok.Type != TWhiteSpace {
			p.Reset(start)
			break
		}
		if p.IsExhausted() {
			break
		}
		op, err := p.Next()
		if err != nil {
			return nil, err
		}
		if op.Type == TDelim && (op.Delim == '+' || op.Delim == '-') {
			next, err := parseCalcProduct(p, t)
			if err != nil {
				return nil, err
			}
			if op.Delim == '-' {
				next = next.mul(-1)
			}
			cur, err = cur.add(next, t)
			if err != nil {
				return nil, err
			}
			continue
		}
		return nil, errUnexpected(op)
	}
	return cur, nil
}

func parseCalcProduct(p *Parser, t vt) (*Calc, error) {
	node, err := parseCalcValue(p, t)
	if err != nil {
		return nil, err
	}
	for {
		start := p.State()
		tok, err := p.Next()
		if err == nil && tok.Type == TDelim && tok.Delim == '*' {
			rhs, err := parseCalcValue(p, t)
			if err != nil {
				return nil, err
			}
			switch {
			case rhs.Kind == cNumber:
				node = node.mul(rhs.N)
			case node.Kind == cNumber:
				n := node.N
				node = rhs.mul(n)
			default:
				return nil, errUnexpected(tok)
			}
			continue
		}
		if err == nil && tok.Type == TDelim && tok.Delim == '/' {
			rhs, err := parseCalcValue(p, t)
			if err != nil {
				return nil, err
			}
			if rhs.Kind == cNumber && rhs.N != 0 {
				node = node.mul(1 / rhs.N)
				continue
			}
			return nil, errInvalidValue
		}
		p.Reset(start)
		break
	}
	return node, nil
}

func parseCalcValue(p *Parser, t vt) (*Calc, error) {
	if c, err := TryParse(p, func(p *Parser) (*Calc, error) { return parseCalc(p, t) }); err == nil {
		if c.Kind == cFunction {
			return c.A, nil
		}
		return c, nil
	}
	if p.Try(func(p *Parser) error { return p.ExpectParenthesisBlock() }) == nil {
		return ParseNestedBlock(p, func(p *Parser) (*Calc, error) { return parseCalcSum(p, t) })
	}
	if n, err := TryParse(p, func(p *Parser) (float32, error) { return p.ExpectNumber() }); err == nil {
		return &Calc{Kind: cNumber, N: n}, nil
	}
	if c, err := TryParse(p, func(p *Parser) (float32, error) {
		id, err := p.ExpectIdent()
		if err != nil {
			return 0, err
		}
		switch strings.ToLower(id) {
		case "e":
			return math.E, nil
		case "pi":
			return math.Pi, nil
		case "infinity":
			return float32(math.Inf(1)), nil
		case "-infinity":
			return float32(math.Inf(-1)), nil
		case "nan":
			return float32(math.NaN()), nil
		}
		return 0, errInvalidValue
	}); err == nil {
		return &Calc{Kind: cNumber, N: c}, nil
	}
	st := p.State()
	if tok, err := p.Next(); err == nil && tok.Type == TIdent {
		return nil, errUnexpected(tok)
	}
	p.Reset(st)
	if t == vtNumber {
		return nil, errInvalidValue
	}
	v, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, t) })
	if err != nil {
		return nil, err
	}
	return v.toCalc(), nil
}

// calcCmp is partial_cmp between two Calc::Value or two Calc::Number.
func calcCmp(a, b *Calc) (int, bool) {
	if a == nil || b == nil {
		return 0, false
	}
	switch {
	case a.Kind == cValue && b.Kind == cValue:
		return numCmp(*a.Val, *b.Val)
	case a.Kind == cNumber && b.Kind == cNumber:
		return floatCmp(a.N, b.N)
	}
	return 0, false
}

func floatCmp(a, b float32) (int, bool) {
	switch {
	case a < b:
		return -1, true
	case a > b:
		return 1, true
	case a == b:
		return 0, true
	}
	return 0, false // NaN
}

// numCmp is partial_cmp of LengthValue (same unit, or both absolute) and of
// DimensionPercentage (dimension with dimension, percentage with percentage).
func numCmp(a, b Num) (int, bool) {
	switch {
	case a.Kind == nDim && b.Kind == nDim:
		if a.Unit == b.Unit {
			return floatCmp(a.V, b.V)
		}
		x, ok1 := lengthToPx(a.V, a.Unit)
		y, ok2 := lengthToPx(b.V, b.Unit)
		if ok1 && ok2 {
			return floatCmp(x, y)
		}
	case a.Kind == nPct && b.Kind == nPct:
		return floatCmp(a.V, b.V)
	}
	return 0, false
}

// reduceCalcArgs is Calc::reduce_args: comparable arguments of min()/max()
// are combined, keeping the one that wins (want -1 for min, 1 for max).
func reduceCalcArgs(args []*Calc, want int) []*Calc {
	var reduced []*Calc
	for _, arg := range args {
		found, replace := false, -1
		if arg.Kind == cValue || arg.Kind == cNumber {
			for i, b := range reduced {
				if b.Kind != arg.Kind {
					continue
				}
				if ord, ok := calcCmp(arg, b); ok {
					found = true
					if ord == want {
						replace = i
					}
					break
				}
			}
		}
		switch {
		case !found:
			reduced = append(reduced, arg)
		case replace >= 0:
			reduced[replace] = arg
		}
	}
	return reduced
}

// ---- arithmetic ----

func (n Num) toCalc() *Calc {
	if n.Kind == nCalc {
		return n.Calc
	}
	v := n
	return &Calc{Kind: cValue, Val: &v}
}

func calcToNum(c *Calc) Num { return Num{Kind: nCalc, Calc: c} }

func (n Num) mul(f float32) Num {
	switch n.Kind {
	case nCalc:
		return Num{Kind: nCalc, Calc: n.Calc.mul(f)}
	}
	n.V *= f
	return n
}

func (n Num) isZero() bool { return n.Kind != nCalc && n.V == 0 }

func (n Num) trySign() (float32, bool) {
	if n.Kind == nCalc {
		return n.Calc.trySign()
	}
	return numSign(n.V), true
}

func (n Num) isSignNegative() bool {
	s, ok := n.trySign()
	return ok && signNeg(s)
}

func (n Num) isSignPositive() bool {
	s, ok := n.trySign()
	return ok && !signNeg(s)
}

// tryAdd is LengthValue::try_add for dimensions and Percentage addition.
func tryAddLeaf(a, b Num) (Num, bool) {
	switch {
	case a.Kind == nDim && b.Kind == nDim:
		if a.Unit == b.Unit {
			return Num{Kind: nDim, V: a.V + b.V, Unit: a.Unit}, true
		}
		x, ok1 := lengthToPx(a.V, a.Unit)
		y, ok2 := lengthToPx(b.V, b.Unit)
		if ok1 && ok2 {
			return Num{Kind: nDim, V: x + y, Unit: "px"}, true
		}
	case a.Kind == nPct && b.Kind == nPct:
		return Num{Kind: nPct, V: a.V + b.V}, true
	}
	return Num{}, false
}

// addRecursive is Length::try_add / DimensionPercentage::add_recursive.
func addRecursive(a, b Num) (Num, bool) {
	switch {
	case a.Kind != nCalc && b.Kind != nCalc:
		return tryAddLeaf(a, b)
	case a.Kind == nCalc:
		switch a.Calc.Kind {
		case cValue:
			return addRecursive(*a.Calc.Val, b)
		case cSum:
			if r, ok := addRecursive(calcToNum(a.Calc.A), b); ok {
				return addNum(r, calcToNum(a.Calc.B)), true
			}
			if r, ok := addRecursive(calcToNum(a.Calc.B), b); ok {
				return addNum(calcToNum(a.Calc.A), r), true
			}
		}
		return Num{}, false
	default:
		switch b.Calc.Kind {
		case cValue:
			return addRecursive(a, *b.Calc.Val)
		case cSum:
			if r, ok := addRecursive(a, calcToNum(b.Calc.A)); ok {
				return addNum(r, calcToNum(b.Calc.B)), true
			}
			if r, ok := addRecursive(a, calcToNum(b.Calc.B)); ok {
				return addNum(calcToNum(b.Calc.A), r), true
			}
		}
		return Num{}, false
	}
}

// addInternal is AddInternal::add.
func addInternal(a, b Num) Num {
	if r, ok := addRecursive(a, b); ok {
		return r
	}
	return addNum(a, b)
}

// addNum is Length::add / DimensionPercentage::add (the private one).
func addNum(a, b Num) Num {
	if a.isZero() {
		return b
	}
	if b.isZero() {
		return a
	}
	if a.isSignNegative() && b.isSignPositive() {
		a, b = b, a
	}
	switch {
	case a.Kind == nCalc && b.Kind == nCalc:
		c, _ := a.Calc.add(b.Calc, vtLengthPct)
		return Num{Kind: nCalc, Calc: c}
	case a.Kind == nCalc:
		if a.Calc.Kind == cValue {
			return addInternal(*a.Calc.Val, b)
		}
		return Num{Kind: nCalc, Calc: &Calc{Kind: cSum, A: a.Calc, B: b.toCalc()}}
	case b.Kind == nCalc:
		if b.Calc.Kind == cValue {
			return addInternal(a, *b.Calc.Val)
		}
		return Num{Kind: nCalc, Calc: &Calc{Kind: cSum, A: a.toCalc(), B: b.Calc}}
	}
	return Num{Kind: nCalc, Calc: &Calc{Kind: cSum, A: a.toCalc(), B: b.toCalc()}}
}

// numAdd is the public Add for Length / DimensionPercentage (unwrap_calc,
// add, re-wrap in calc()).
func numAdd(a, b Num) Num {
	unwrap := func(n Num) Num {
		if n.Kind == nCalc && n.Calc.Kind == cFunction {
			return Num{Kind: nCalc, Calc: n.Calc.A}
		}
		return n
	}
	res := addInternal(unwrap(a), unwrap(b))
	if res.Kind == nCalc {
		switch res.Calc.Kind {
		case cValue:
			return *res.Calc.Val
		case cFunction:
			return res
		}
		return Num{Kind: nCalc, Calc: &Calc{Kind: cFunction, A: res.Calc}}
	}
	return res
}

func (c *Calc) mul(f float32) *Calc {
	if f == 1 {
		return c
	}
	switch c.Kind {
	case cValue:
		v := c.Val.mul(f)
		return &Calc{Kind: cValue, Val: &v}
	case cNumber:
		return &Calc{Kind: cNumber, N: c.N * f}
	case cSum:
		return &Calc{Kind: cSum, A: c.A.mul(f), B: c.B.mul(f)}
	case cProduct:
		n := c.N * f
		if n == 1 {
			return c.A
		}
		return &Calc{Kind: cProduct, N: n, A: c.A}
	case cFunction:
		return &Calc{Kind: cFunction, A: c.A.mul(f)}
	case cMin, cMax, cClamp:
		return &Calc{Kind: cProduct, N: f, A: c}
	}
	return c
}

// add is Calc::add.
func (c *Calc) add(o *Calc, t vt) (*Calc, error) {
	numOf := func(x *Calc) Num {
		if x.Kind == cValue {
			return *x.Val
		}
		return Num{Kind: nCalc, Calc: x}
	}
	switch {
	case c.Kind == cValue && o.Kind == cValue:
		return addInternal(*c.Val, *o.Val).toCalc(), nil
	case c.Kind == cNumber && o.Kind == cNumber:
		return &Calc{Kind: cNumber, N: c.N + o.N}, nil
	case c.Kind == cSum && o.Kind == cNumber:
		if c.A.Kind == cNumber {
			return &Calc{Kind: cSum, A: &Calc{Kind: cNumber, N: c.A.N + o.N}, B: c.B}, nil
		}
		if c.B.Kind == cNumber {
			return &Calc{Kind: cSum, A: c.A, B: &Calc{Kind: cNumber, N: c.B.N + o.N}}, nil
		}
		return &Calc{Kind: cSum, A: c, B: o}, nil
	case c.Kind == cNumber && o.Kind == cSum:
		if o.A.Kind == cNumber {
			return &Calc{Kind: cSum, A: &Calc{Kind: cNumber, N: c.N + o.A.N}, B: o.B}, nil
		}
		if o.B.Kind == cNumber {
			return &Calc{Kind: cSum, A: &Calc{Kind: cNumber, N: c.N + o.B.N}, B: o.A}, nil
		}
		return &Calc{Kind: cSum, A: c, B: o}, nil
	case c.Kind == cNumber || o.Kind == cNumber || c.Kind == cProduct || o.Kind == cProduct:
		return &Calc{Kind: cSum, A: c, B: o}, nil
	case c.Kind == cFunction || o.Kind == cFunction || c.isMathFn() || o.isMathFn():
		return &Calc{Kind: cSum, A: c, B: o}, nil
	case t == vtNumber:
		return nil, errInvalidValue
	}
	// (Value, b), (a, Value), (Sum, Sum): V::try_from(calc) then add.
	return addInternal(numOf(c), numOf(o)).toCalc(), nil
}

func (c *Calc) trySign() (float32, bool) {
	switch c.Kind {
	case cNumber:
		return numSign(c.N), true
	case cValue:
		return c.Val.trySign()
	case cProduct:
		s, ok := c.A.trySign()
		if !ok {
			return 0, false
		}
		return s * numSign(c.N), true
	case cFunction:
		return c.A.trySign()
	case cMin, cMax:
		sign, ok := c.Args[0].trySign()
		if !ok {
			return 0, false
		}
		for _, v := range c.Args[1:] {
			if s, ok := v.trySign(); !ok || s != sign {
				return 0, false
			}
		}
		return sign, true
	case cClamp:
		a, ok1 := c.Args[0].trySign()
		b, ok2 := c.Args[1].trySign()
		d, ok3 := c.Args[2].trySign()
		if ok1 && ok2 && ok3 && a == b && b == d {
			return a, true
		}
	}
	return 0, false
}

func (c *Calc) isSignNegative() bool {
	s, ok := c.trySign()
	return ok && signNeg(s)
}

// ---- printing ----

// WriteNum prints a Length, LengthPercentage or Percentage.
func (p *Printer) WriteNum(n Num) {
	switch n.Kind {
	case nDim:
		if n.Unit == "" {
			p.WriteNumber(n.V)
			return
		}
		if !p.inCalc && n.V == 0 && !p.key {
			p.WriteByte('0')
			return
		}
		p.WriteDimension(n.V, n.Unit)
	case nPct:
		p.WritePercentage(n.V)
	case nCalc:
		p.writeCalc(n.Calc)
	}
}

func (p *Printer) writeCalc(c *Calc) {
	was := p.inCalc
	p.inCalc = true
	switch c.Kind {
	case cValue:
		p.WriteNum(*c.Val)
	case cNumber:
		p.WriteNumber(c.N)
	case cSum:
		p.writeCalc(c.A)
		if c.B.isSignNegative() {
			p.WriteString(" - ")
			p.writeCalc(c.B.mul(-1))
		} else {
			p.WriteString(" + ")
			p.writeCalc(c.B)
		}
	case cProduct:
		if float32(math.Abs(float64(c.N))) < 1 {
			p.writeCalc(c.A)
			p.Delim('/', true)
			p.WriteNumber(1 / c.N)
		} else {
			p.WriteNumber(c.N)
			p.Delim('*', true)
			p.writeCalc(c.A)
		}
	case cFunction:
		p.WriteString("calc(")
		p.writeCalc(c.A)
		p.WriteByte(')')
	case cMin, cMax:
		if c.Kind == cMin {
			p.WriteString("min(")
		} else {
			p.WriteString("max(")
		}
		for i, a := range c.Args {
			if i > 0 {
				p.Delim(',', false)
			}
			p.writeCalc(a)
		}
		p.WriteByte(')')
	case cClamp:
		// If clamp() is unsupported by the targets, print max(min, min(center, max)).
		if !p.Targets.IsCompatible("ClampFunction") {
			p.WriteString("max(")
			p.writeCalc(c.Args[0])
			p.Delim(',', false)
			p.WriteString("min(")
			p.writeCalc(c.Args[1])
			p.Delim(',', false)
			p.writeCalc(c.Args[2])
			p.WriteString("))")
			break
		}
		p.WriteString("clamp(")
		for i, a := range c.Args {
			if i > 0 {
				p.Delim(',', false)
			}
			p.writeCalc(a)
		}
		p.WriteByte(')')
	}
	p.inCalc = was
}
