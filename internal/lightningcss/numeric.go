// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's numeric values: values/calc.rs,
// length.rs, percentage.rs, angle.rs and time.rs. One Go type, Num, stands
// for Length, LengthPercentage (DimensionPercentage<LengthValue>),
// Percentage, CSSNumber, Angle, Time and AnglePercentage; the value type (vt)
// given to the parser says which one it is.

package lightningcss

import "math"

type vt uint8

const (
	vtLength    vt = iota // Length: LengthValue | Calc<Length>
	vtLengthPct           // LengthPercentage
	vtNumber              // CSSNumber (Calc<f32>)
	vtPercentage
	vtAngle
	vtTime
	vtAnglePct // AnglePercentage
)

// holdsCalc reports whether a value of type t can be an expression that is
// computed in the browser.
func (t vt) holdsCalc() bool { return t == vtLength || t == vtLengthPct || t == vtAnglePct }

type numKind uint8

const (
	nDim numKind = iota // a value with a unit, or a number for vtNumber
	nPct
	nCalc
)

// Num is a length, percentage, angle, time or number.
type Num struct {
	Kind numKind
	V    float32
	Unit string // in lower case
	Calc *Calc
}

type calcKind uint8

const (
	cValue calcKind = iota
	cNumber
	cSum
	cProduct
	cFunction // MathFunction::Calc
	// The other MathFunctions, with their arguments in Args.
	cMin
	cMax
	cClamp // min, center, max
	cRound // value, interval; the strategy is in Strategy
	cRem
	cMod
	cAbs
	cSign
	cHypot
)

// Calc is Calc<V>, with MathFunction<V> flattened into it.
type Calc struct {
	Kind     calcKind
	Val      *Num
	N        float32
	A, B     *Calc
	Args     []*Calc
	Strategy string // RoundingStrategy: nearest, up, down, to-zero
}

// isMathFn reports a MathFunction other than calc().
func (c *Calc) isMathFn() bool { return c.Kind >= cMin }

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

// isAngleUnit reports a unit of Angle.
func isAngleUnit(unit string) bool {
	return unit == "deg" || unit == "grad" || unit == "rad" || unit == "turn"
}

const (
	radPerDeg = pi32 / 180
	degPerRad = 180 / pi32
)

// toDegrees is Angle::to_degrees.
func toDegrees(a Num) float32 {
	switch a.Unit {
	case "rad":
		return a.V * degPerRad
	case "grad":
		return a.V * 180 / 200
	case "turn":
		return a.V * 360
	}
	return a.V
}

// toRadians is Angle::to_radians.
func toRadians(a Num) float32 {
	if a.Unit == "rad" {
		return a.V
	}
	return toDegrees(a) * radPerDeg
}

// numSign is the crate's Sign for f32: zero and NaN are their own sign.
func numSign(v float32) float32 {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return v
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
		u := toLower(tok.Unit)
		if lengthUnits()[u] {
			return Num{Kind: nDim, V: tok.Num, Unit: u}, nil
		}
	case TNumber:
		return Num{Kind: nDim, V: tok.Num, Unit: "px"}, nil
	}
	return Num{}, errUnexpected(tok)
}

// parseUnitValue reads a dimension with a unit of the given kind.
func parseUnitValue(p *Parser, kind dimKind) (Num, error) {
	tok, err := p.Next()
	if err != nil {
		return Num{}, err
	}
	if tok.Type == TDimension {
		if k, u := classifyDimension(tok.Unit); k == kind {
			return Num{Kind: nDim, V: tok.Num, Unit: u}, nil
		}
	}
	return Num{}, errUnexpected(tok)
}

// parseNum parses a value of type t: a math function or a literal. A type
// that cannot hold an expression takes only the functions that compute to
// one value.
func parseNum(p *Parser, t vt) (Num, error) {
	if c, err := TryParse(p, func(p *Parser) (*Calc, error) { return parseCalc(p, t) }); err == nil {
		switch {
		case c.Kind == cValue:
			return *c.Val, nil
		case t == vtNumber && c.Kind == cNumber:
			return Num{Kind: nDim, V: c.N}, nil
		case !t.holdsCalc():
			// Upstream panics here for a percentage.
			return Num{}, errInvalidValue
		}
		return Num{Kind: nCalc, Calc: c}, nil
	}
	switch t {
	case vtLength:
		return parseLengthValue(p)
	case vtLengthPct, vtAnglePct:
		if v, err := TryParse(p, func(p *Parser) (Num, error) {
			if t == vtAnglePct {
				return parseUnitValue(p, dimAngle)
			}
			return parseLengthValue(p)
		}); err == nil {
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
	case vtAngle:
		return parseUnitValue(p, dimAngle)
	case vtTime:
		return parseUnitValue(p, dimTime)
	}
	return Num{}, errInvalidValue
}

// parseCalc is Calc::parse: a math function for a value of type t.
func parseCalc(p *Parser, t vt) (*Calc, error) { return calcParser{t: t}.function(p) }

// calcParser is Calc::parse_with: it reads math functions for a value of
// type t. keyword, when set, gives the value of the keywords an expression
// may use, such as the channels of a relative colour; it returns nil for
// other words.
type calcParser struct {
	t       vt
	keyword func(name string) *Calc
}

// as is the parser of a function whose arguments have another type than its
// result. Keywords with a value of the wrong type are not recognized.
func (c calcParser) as(t vt) calcParser {
	if c.keyword == nil || t == c.t {
		return calcParser{t: t, keyword: c.keyword}
	}
	return calcParser{t: t, keyword: func(name string) *Calc {
		v := c.keyword(name)
		if v == nil || v.Kind == cNumber || t == vtAngle && v.Kind == cValue && isAngleUnit(v.Val.Unit) {
			return v
		}
		return nil
	}}
}

func (c calcParser) function(p *Parser) (*Calc, error) {
	name, err := p.ExpectFunction()
	if err != nil {
		return nil, err
	}
	return c.arguments(p, name)
}

// arguments reads what is between the brackets of a math function.
func (c calcParser) arguments(p *Parser, name string) (*Calc, error) {
	read, ok := mathFunctions[toLower(name)]
	if !ok {
		return nil, errInvalidValue
	}
	return ParseNestedBlock(p, func(p *Parser) (*Calc, error) { return read(c, p) })
}

// mathFunctions read the arguments of each math function. A function whose
// arguments are known becomes its value.
var mathFunctions map[string]func(c calcParser, p *Parser) (*Calc, error)

func init() {
	sin := func(v float64) float32 { return float32(math.Sin(v)) }
	cos := func(v float64) float32 { return float32(math.Cos(v)) }
	tan := func(v float64) float32 { return float32(math.Tan(v)) }
	asin := func(v float64) float32 { return float32(math.Asin(v)) }
	acos := func(v float64) float32 { return float32(math.Acos(v)) }
	atan := func(v float64) float32 { return float32(math.Atan(v)) }
	mathFunctions = map[string]func(c calcParser, p *Parser) (*Calc, error){
		"calc":  calcParser.calc,
		"min":   func(c calcParser, p *Parser) (*Calc, error) { return c.minMax(p, cMin, -1) },
		"max":   func(c calcParser, p *Parser) (*Calc, error) { return c.minMax(p, cMax, 1) },
		"clamp": calcParser.clamp,
		"round": calcParser.round,
		"rem":   func(c calcParser, p *Parser) (*Calc, error) { return c.binary(p, &Calc{Kind: cRem}, mod32) },
		"mod": func(c calcParser, p *Parser) (*Calc, error) {
			return c.binary(p, &Calc{Kind: cMod}, func(a, b float32) float32 { return mod32(mod32(a, b)+b, b) })
		},
		"sin":   func(c calcParser, p *Parser) (*Calc, error) { return c.trig(p, sin) },
		"cos":   func(c calcParser, p *Parser) (*Calc, error) { return c.trig(p, cos) },
		"tan":   func(c calcParser, p *Parser) (*Calc, error) { return c.trig(p, tan) },
		"asin":  func(c calcParser, p *Parser) (*Calc, error) { return c.inverseTrig(p, asin) },
		"acos":  func(c calcParser, p *Parser) (*Calc, error) { return c.inverseTrig(p, acos) },
		"atan":  func(c calcParser, p *Parser) (*Calc, error) { return c.inverseTrig(p, atan) },
		"atan2": calcParser.atan2,
		"pow":   calcParser.pow,
		"log":   calcParser.log,
		"sqrt":  func(c calcParser, p *Parser) (*Calc, error) { return c.numeric(p, sqrt32) },
		"exp": func(c calcParser, p *Parser) (*Calc, error) {
			return c.numeric(p, func(v float32) float32 { return float32(math.Exp(float64(v))) })
		},
		"hypot": calcParser.hypot,
		"abs":   calcParser.abs,
		"sign":  calcParser.sign,
	}
}

func (c calcParser) calc(p *Parser) (*Calc, error) {
	v, err := c.sum(p)
	if err != nil || v.Kind == cValue || v.Kind == cNumber {
		return v, err
	}
	return &Calc{Kind: cFunction, A: v}, nil
}

func (c calcParser) minMax(p *Parser, kind calcKind, want int) (*Calc, error) {
	args, err := ParseCommaSeparated(p, c.sum)
	if err != nil {
		return nil, err
	}
	reduced := reduceCalcArgs(args, want)
	if len(reduced) == 1 {
		return reduced[0], nil
	}
	return &Calc{Kind: kind, Args: reduced}, nil
}

func (c calcParser) clamp(p *Parser) (*Calc, error) {
	min, center, err := c.pair(p)
	if err != nil {
		return nil, err
	}
	if err := p.ExpectComma(); err != nil {
		return nil, err
	}
	max, err := c.sum(p)
	if err != nil {
		return nil, err
	}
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
}

// pair reads two arguments and the comma between them.
func (c calcParser) pair(p *Parser) (a, b *Calc, err error) {
	if a, err = c.sum(p); err != nil {
		return nil, nil, err
	}
	if err = p.ExpectComma(); err != nil {
		return nil, nil, err
	}
	b, err = c.sum(p)
	return a, b, err
}

func (c calcParser) round(p *Parser) (*Calc, error) {
	f := &Calc{Kind: cRound, Strategy: "nearest"}
	if s, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "RoundingStrategy") }); err == nil {
		f.Strategy = s
		if err := p.ExpectComma(); err != nil {
			return nil, err
		}
	}
	return c.binary(p, f, func(v, to float32) float32 {
		q := float64(v / to)
		switch f.Strategy {
		case "down":
			q = math.Floor(q)
		case "up":
			q = math.Ceil(q)
		case "to-zero":
			q = math.Trunc(q)
		default:
			q = math.Round(q)
		}
		return float32(q) * to
	})
}

// binary is parse_math_fn: it computes op of two arguments, or keeps the
// function f with them.
func (c calcParser) binary(p *Parser, f *Calc, op func(a, b float32) float32) (*Calc, error) {
	a, b, err := c.pair(p)
	if err != nil {
		return nil, err
	}
	if v, ok := applyOp(a, b, op); ok {
		return v, nil
	}
	f.Args = []*Calc{a, b}
	return f, nil
}

// trig reads the argument of sin(), cos() and tan(): an angle, or a number
// of radians.
func (c calcParser) trig(p *Parser, f func(float64) float32) (*Calc, error) {
	v, err := c.as(vtAngle).sum(p)
	if err != nil {
		return nil, err
	}
	switch v.Kind {
	case cValue:
		return &Calc{Kind: cNumber, N: f(float64(toRadians(*v.Val)))}, nil
	case cNumber:
		return &Calc{Kind: cNumber, N: f(float64(v.N))}, nil
	}
	return nil, errInvalidValue
}

func (c calcParser) inverseTrig(p *Parser, f func(float64) float32) (*Calc, error) {
	v, err := c.as(vtAngle).sum(p)
	if err != nil {
		return nil, err
	}
	if v.Kind != cNumber {
		return nil, errInvalidValue
	}
	rad := f(float64(v.N))
	if isNaN32(rad) {
		return &Calc{Kind: cNumber, N: rad}, nil
	}
	return c.radians(rad)
}

// radians is an angle as a value of the parser's type, if it can be one.
func (c calcParser) radians(v float32) (*Calc, error) {
	if c.t != vtAngle && c.t != vtAnglePct {
		return nil, errInvalidValue
	}
	return Num{Kind: nDim, V: v, Unit: "rad"}.toCalc(), nil
}

// atan2 takes two arguments of any one type, even one the result could not
// have. Arguments that cannot be computed are an error: the property then
// stays as it was written.
func (c calcParser) atan2(p *Parser) (*Calc, error) {
	compute := func(c calcParser) func(p *Parser) (float32, error) {
		return func(p *Parser) (float32, error) {
			a, b, err := c.pair(p)
			if err != nil {
				return 0, err
			}
			v, ok := applyOp(a, b, func(a, b float32) float32 { return float32(math.Atan2(float64(a), float64(b))) })
			if !ok {
				return 0, errInvalidValue
			}
			if v.Kind == cValue {
				return v.Val.V, nil
			}
			return v.N, nil
		}
	}
	for _, t := range []vt{vtLength, vtPercentage, vtAngle, vtTime} {
		if v, err := TryParse(p, compute(calcParser{t: t})); err == nil {
			return c.radians(v)
		}
	}
	v, err := compute(c.as(vtNumber))(p)
	if err != nil {
		return nil, err
	}
	return c.radians(v)
}

// number is parse_numeric: an argument that must be a number.
func (c calcParser) number(p *Parser) (float32, error) {
	v, err := c.as(vtNumber).sum(p)
	if err != nil {
		return 0, err
	}
	if v.Kind != cNumber {
		return 0, errInvalidValue
	}
	return v.N, nil
}

func (c calcParser) numeric(p *Parser, f func(float32) float32) (*Calc, error) {
	v, err := c.number(p)
	return &Calc{Kind: cNumber, N: f(v)}, err
}

func (c calcParser) pow(p *Parser) (*Calc, error) {
	a, err := c.number(p)
	if err != nil {
		return nil, err
	}
	if err := p.ExpectComma(); err != nil {
		return nil, err
	}
	b, err := c.number(p)
	return &Calc{Kind: cNumber, N: pow32(a, b)}, err
}

func (c calcParser) log(p *Parser) (*Calc, error) {
	ln := func(v float32) float32 { return float32(math.Log(float64(v))) }
	v, err := c.number(p)
	if err != nil {
		return nil, err
	}
	n := ln(v)
	if p.Try(func(p *Parser) error { return p.ExpectComma() }) == nil {
		base, err := c.number(p)
		if err != nil {
			return nil, err
		}
		n /= ln(base)
	}
	return &Calc{Kind: cNumber, N: n}, nil
}

func (c calcParser) hypot(p *Parser) (*Calc, error) {
	args, err := ParseCommaSeparated(p, c.sum)
	if err != nil {
		return nil, err
	}
	f := &Calc{Kind: cHypot, Args: args}
	switch len(args) {
	case 1:
		return args[0], nil
	case 2:
		if v, ok := applyOp(args[0], args[1], func(a, b float32) float32 {
			return float32(math.Hypot(float64(a), float64(b)))
		}); ok {
			return v, nil
		}
		return f, nil
	}
	sum, ok := applyMap(args[0], func(v float32) float32 { return v * v })
	for _, a := range args[1:] {
		if ok {
			sum, ok = applyOp(sum, a, func(a, b float32) float32 { return a + float32(b*b) })
		}
	}
	if !ok {
		return f, nil
	}
	v, _ := applyMap(sum, sqrt32)
	return v, nil
}

func (c calcParser) abs(p *Parser) (*Calc, error) {
	v, err := c.sum(p)
	if err != nil {
		return nil, err
	}
	if v, ok := applyMap(v, abs32); ok {
		return v, nil
	}
	return &Calc{Kind: cAbs, Args: []*Calc{v}}, nil
}

func (c calcParser) sign(p *Parser) (*Calc, error) {
	v, err := c.sum(p)
	if err != nil {
		return nil, err
	}
	switch s, ok := applyMap(v, numSign); {
	case !ok:
		return &Calc{Kind: cSign, Args: []*Calc{v}}, nil
	case s.Kind == cValue:
		return &Calc{Kind: cNumber, N: s.Val.V}, nil
	default:
		return s, nil
	}
}

func (c calcParser) sum(p *Parser) (*Calc, error) {
	cur, err := c.product(p)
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
			if p.t.terms++; p.t.terms > maxTerms {
				panic(tooMuch{tooLong, p.t.pos})
			}
			next, err := c.product(p)
			if err != nil {
				return nil, err
			}
			if op.Delim == '-' {
				next = next.mul(-1)
			}
			cur, err = cur.add(next, c.t)
			if err != nil {
				return nil, err
			}
			continue
		}
		return nil, errUnexpected(op)
	}
	return cur, nil
}

func (c calcParser) product(p *Parser) (*Calc, error) {
	node, err := c.value(p)
	if err != nil {
		return nil, err
	}
	for {
		start := p.State()
		tok, err := p.Next()
		if err == nil && tok.Type == TDelim && tok.Delim == '*' {
			rhs, err := c.value(p)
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
			rhs, err := c.value(p)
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

func (c calcParser) value(p *Parser) (*Calc, error) {
	if name, err := TryParse(p, (*Parser).ExpectFunction); err == nil {
		// Upstream does not pass the keywords on to a nested function.
		v, err := calcParser{t: c.t}.arguments(p, name)
		if err != nil {
			// Upstream then tries the other values, which are no functions. That
			// reads this one again, and each one in it twice as often.
			return nil, errInvalidValue
		}
		if v.Kind == cFunction {
			return v.A, nil
		}
		return v, nil
	}
	if p.Try(func(p *Parser) error { return p.ExpectParenthesisBlock() }) == nil {
		return ParseNestedBlock(p, c.sum)
	}
	if n, err := TryParse(p, func(p *Parser) (float32, error) { return p.ExpectNumber() }); err == nil {
		return &Calc{Kind: cNumber, N: n}, nil
	}
	if id, err := TryParse(p, func(p *Parser) (string, error) { return p.ExpectIdent() }); err == nil {
		switch toLower(id) {
		case "e":
			return &Calc{Kind: cNumber, N: math.E}, nil
		case "pi":
			return &Calc{Kind: cNumber, N: math.Pi}, nil
		case "infinity":
			return &Calc{Kind: cNumber, N: float32(math.Inf(1))}, nil
		case "-infinity":
			return &Calc{Kind: cNumber, N: float32(math.Inf(-1))}, nil
		case "nan":
			return &Calc{Kind: cNumber, N: float32(math.NaN())}, nil
		}
		if c.keyword != nil {
			if v := c.keyword(id); v != nil {
				return v, nil
			}
		}
		return nil, errInvalidValue
	}
	if c.t == vtNumber {
		return nil, errInvalidValue
	}
	v, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, c.t) })
	if err != nil {
		return nil, err
	}
	return v.toCalc(), nil
}

// commonUnit brings two literals of the same type to one unit. r has that
// unit and no value yet. ok is false when the units cannot be converted.
func commonUnit(a, b Num) (x, y float32, r Num, ok bool) {
	switch {
	case a.Kind == nPct && b.Kind == nPct:
		return a.V, b.V, Num{Kind: nPct}, true
	case a.Kind != nDim || b.Kind != nDim:
		return 0, 0, Num{}, false
	case a.Unit == b.Unit:
		return a.V, b.V, Num{Kind: nDim, Unit: a.Unit}, true
	case isAngleUnit(a.Unit) && isAngleUnit(b.Unit):
		return toDegrees(a), toDegrees(b), Num{Kind: nDim, Unit: "deg"}, true
	case a.Unit == "s" && b.Unit == "ms":
		return a.V, b.V / 1000, Num{Kind: nDim, Unit: "s"}, true
	case a.Unit == "ms" && b.Unit == "s":
		return a.V, b.V * 1000, Num{Kind: nDim, Unit: "ms"}, true
	}
	x, ok1 := lengthToPx(a.V, a.Unit)
	y, ok2 := lengthToPx(b.V, b.Unit)
	return x, y, Num{Kind: nDim, Unit: "px"}, ok1 && ok2
}

// applyOp is Calc::apply_op: op of two literals or two numbers.
func applyOp(a, b *Calc, op func(a, b float32) float32) (*Calc, bool) {
	switch {
	case a.Kind == cValue && b.Kind == cValue:
		x, y, r, ok := commonUnit(*a.Val, *b.Val)
		if !ok {
			return nil, false
		}
		r.V = op(x, y)
		return r.toCalc(), true
	case a.Kind == cNumber && b.Kind == cNumber:
		return &Calc{Kind: cNumber, N: op(a.N, b.N)}, true
	}
	return nil, false
}

// applyMap is Calc::apply_map: f of a literal or a number. A percentage has
// to be resolved first, because what it is a percentage of may be negative.
func applyMap(c *Calc, f func(float32) float32) (*Calc, bool) {
	switch {
	case c.Kind == cValue && c.Val.Kind == nDim:
		v := *c.Val
		v.V = f(v.V)
		return v.toCalc(), true
	case c.Kind == cNumber:
		return &Calc{Kind: cNumber, N: f(c.N)}, true
	}
	return nil, false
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

// numCmp is partial_cmp of two values of the same type. Their units have to
// be comparable.
func numCmp(a, b Num) (int, bool) {
	if a.Unit == "s" && b.Unit == "ms" {
		// Times are compared in milliseconds.
		return floatCmp(a.V*1000, b.V)
	}
	x, y, _, ok := commonUnit(a, b)
	if !ok {
		return 0, false
	}
	return floatCmp(x, y)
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

// tryAddLeaf is try_add for two lengths, angles or percentages. The sum of
// two angles is in degrees.
func tryAddLeaf(a, b Num) (Num, bool) {
	if a.Kind == nDim && b.Kind == nDim && isAngleUnit(a.Unit) && isAngleUnit(b.Unit) {
		return Num{Kind: nDim, V: toDegrees(a) + toDegrees(b), Unit: "deg"}, true
	}
	x, y, r, ok := commonUnit(a, b)
	r.V = x + y
	return r, ok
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
	}
	return &Calc{Kind: cProduct, N: f, A: c}
}

// add is Calc::add for values of type t.
func (c *Calc) add(o *Calc, t vt) (*Calc, error) {
	numOf := func(x *Calc) Num {
		if x.Kind == cValue {
			return *x.Val
		}
		return Num{Kind: nCalc, Calc: x}
	}
	switch {
	case c.Kind == cValue && o.Kind == cValue && !t.holdsCalc():
		// Two values of these types always add up to one.
		v, _ := applyOp(c, o, func(a, b float32) float32 { return a + b })
		return v, nil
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
	case !t.holdsCalc():
		return nil, errInvalidValue
	case c.Kind == cSum && o.Kind == cSum:
		if sum, ok := addRecursive(numOf(c), numOf(o)); ok {
			return sum.toCalc(), nil
		}
		// Version 1.33.0 never ends here. The versions after it add one part
		// after the other.
		sum, _ := c.add(o.A, t)
		return sum.add(o.B, t)
	}
	// (Value, b), (a, Value): V::try_from(calc) then add.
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
	case cRound:
		a, ok1 := c.Args[0].trySign()
		b, ok2 := c.Args[1].trySign()
		if ok1 && ok2 && a == b {
			return a, true
		}
	case cAbs:
		return 1, true
	case cSign:
		return c.Args[0].trySign()
	}
	return 0, false
}

func (c *Calc) isSignNegative() bool {
	s, ok := c.trySign()
	return ok && signNeg(s)
}

// ---- printing ----

// WriteNum prints a number, length, percentage or angle, or a math function
// of them.
func (p *Printer) WriteNum(n Num) {
	switch n.Kind {
	case nDim:
		if n.Unit == "" {
			p.WriteNumber(n.V)
			return
		}
		if isAngleUnit(n.Unit) {
			p.WriteAngle(n.V, n.Unit)
			return
		}
		if !p.inCalc && n.V == 0 {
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
	default:
		p.writeMathFn(c)
	}
	p.inCalc = was
}

// mathFnNames are the names of the MathFunctions other than calc().
var mathFnNames = map[calcKind]string{
	cMin: "min", cMax: "max", cClamp: "clamp", cRound: "round", cRem: "rem",
	cMod: "mod", cAbs: "abs", cSign: "sign", cHypot: "hypot",
}

func (p *Printer) writeMathFn(c *Calc) {
	if c.Kind == cClamp && p.Targets.ShouldCompile("ClampFunction", FeatClampFunction) {
		// Browsers without clamp() get max(min, min(center, max)).
		p.WriteString("max(")
		p.writeCalc(c.Args[0])
		p.Delim(',', false)
		p.WriteString("min(")
		p.writeCalc(c.Args[1])
		p.Delim(',', false)
		p.writeCalc(c.Args[2])
		p.WriteString("))")
		return
	}
	p.WriteString(mathFnNames[c.Kind])
	p.WriteByte('(')
	if c.Kind == cRound && c.Strategy != "nearest" {
		p.WriteString(c.Strategy)
		p.Delim(',', false)
	}
	for i, a := range c.Args {
		if i > 0 {
			p.Delim(',', false)
		}
		p.writeCalc(a)
	}
	p.WriteByte(')')
}
