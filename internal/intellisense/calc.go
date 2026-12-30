package intellisense

import (
	"math"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Evaluate works out what is inside calc(), such as "0.25rem * 4", and says whether that
// is a single value. It does what @csstools/css-calc does with precision: 6, except for
// random().
func Evaluate(expression string) (value string, ok bool) {
	c := calc{tokens: tokenize(expression)}
	q, ok := c.sum()
	if !ok || len(c.tokens) > 0 || math.IsNaN(q.n) || math.IsInf(q.n, 0) {
		return "", false
	}
	return q.String(), true
}

// quantity is a number with its unit: "", "%", "px" or any other.
type quantity struct {
	n    float64
	unit string
}

func (q quantity) String() string {
	switch {
	case q.n == 0 && math.Signbit(q.n):
		return "-0" + q.unit
	case q.n != math.Trunc(q.n):
		return jsmath.Format(jsmath.Fixed(q.n, 6)) + q.unit
	}
	return jsmath.Format(q.n) + q.unit
}

// sizes are the units that can be converted into each other, in the first one of each.
var sizes = map[string]struct {
	size float64
	kind string
}{
	"px": {1, "length"}, "in": {96, "length"}, "cm": {96 / 2.54, "length"}, "mm": {96 / 25.4, "length"},
	"q": {96 / 25.4 / 4, "length"}, "pc": {16, "length"}, "pt": {96.0 / 72, "length"},
	"deg": {1, "angle"}, "grad": {0.9, "angle"}, "rad": {180 / math.Pi, "angle"}, "turn": {360, "angle"},
	"s": {1, "time"}, "ms": {0.001, "time"}, "hz": {1, "frequency"}, "khz": {1000, "frequency"},
}

// in converts q to a unit. ok is false if that is not possible.
func (q quantity) in(unit string) (converted quantity, ok bool) {
	from, to := strings.ToLower(q.unit), strings.ToLower(unit)
	if from == to {
		return quantity{q.n, unit}, true
	}
	a, b := sizes[from], sizes[to]
	if a.kind == "" || a.kind != b.kind {
		return q, false
	}
	n := float64(q.n*a.size) / b.size
	switch { // the same as with the sizes, but rounded as css-calc does
	case from == "rad":
		n = 180 * q.n / math.Pi / b.size
	case to == "rad":
		n = float64(q.n*a.size) / 180 * math.Pi
	}
	return quantity{n, unit}, true
}

// radians is the angle, for which a number without a unit is in radians.
func (q quantity) radians() (float64, bool) {
	if q.unit == "" {
		return q.n, true
	}
	q, ok := q.in("rad")
	return q.n, ok
}

// token is a number, a name with the ( after it if it is a function, or a sign.
type token struct {
	text     string
	quantity quantity
	isNumber bool
}

var tokenRe = lazyregexp.New(`^(?:(?s:/\*.*?\*/)|\s)*` +
	`(?:([+-]?(?:\d+(?:\.\d+)?|\.\d+)(?:[eE][+-]?\d+)?)(%|--[\w-]*|-?[a-zA-Z_][\w-]*)?|((?:--[\w-]*|-?[a-zA-Z_][\w-]*)\(?)|([-+*/(),]))`)

// tokenize returns the tokens of an expression, or an empty one at the end if there is
// something else in it.
func tokenize(s string) (tokens []token) {
	for strings.TrimSpace(s) != "" {
		m := tokenRe.FindStringSubmatch(s)
		if m == nil {
			return append(tokens, token{})
		}
		s = s[len(m[0]):]
		if m[1] != "" {
			tokens = append(tokens, token{isNumber: true, quantity: quantity{jsmath.Number(m[1]), m[2]}})
		} else {
			tokens = append(tokens, token{text: strings.ToLower(m[3] + m[4])})
		}
	}
	return tokens
}

type calc struct {
	tokens []token
	depth  int
}

// skip takes the next token if it is this one. In CSS, all that is open ends with the text.
func (c *calc) skip(text string) bool {
	if len(c.tokens) == 0 {
		return text == ")"
	}
	if c.tokens[0].isNumber || c.tokens[0].text != text {
		return false
	}
	c.tokens = c.tokens[1:]
	return true
}

func (c *calc) sum() (q quantity, ok bool) {
	if c.depth++; c.depth > 100 {
		return q, false
	}
	defer func() { c.depth-- }()
	q, ok = c.product()
	for ok {
		minus := c.skip("-")
		if !minus && !c.skip("+") {
			break
		}
		var r quantity
		if r, ok = c.product(); ok {
			if r, ok = r.in(q.unit); minus {
				r.n = -r.n
			}
			q.n += r.n
		}
	}
	return q, ok
}

func (c *calc) product() (q quantity, ok bool) {
	q, ok = c.value()
	for ok {
		over := c.skip("/")
		if !over && !c.skip("*") {
			break
		}
		var r quantity
		if r, ok = c.value(); !ok {
			break
		}
		switch {
		case over:
			q.n, ok = q.n/r.n, r.unit == ""
		case r.unit == "":
			q.n = float64(q.n * r.n)
		default:
			q, ok = quantity{float64(q.n * r.n), r.unit}, q.unit == ""
		}
	}
	return q, ok
}

func (c *calc) value() (q quantity, ok bool) {
	if len(c.tokens) == 0 {
		return q, false
	}
	t := c.tokens[0]
	c.tokens = c.tokens[1:]
	if t.isNumber {
		return t.quantity, true
	}
	switch t.text {
	case "e":
		return quantity{n: math.E}, true
	case "pi":
		return quantity{n: math.Pi}, true
	case "infinity":
		return quantity{n: math.Inf(1)}, true
	case "-infinity":
		return quantity{n: math.Inf(-1)}, true
	case "nan":
		return quantity{n: math.NaN()}, true
	case "(", "calc(":
		q, ok = c.sum()
		return q, ok && c.skip(")")
	}
	name, isFunction := strings.CutSuffix(t.text, "(")
	if !isFunction {
		return q, false
	}

	// The first argument of these two can be a word
	strategy, limits := "nearest", [2]bool{true, true}
	if name == "round" {
		for _, s := range []string{"nearest", "up", "down", "to-zero"} {
			if c.skip(s) {
				strategy = s
				c.skip(",")
				break
			}
		}
	}
	var args []quantity
	for {
		if name == "clamp" && len(args) != 1 && c.skip("none") {
			limits[min(len(args)/2, 1)] = false
			args = append(args, quantity{})
		} else {
			arg, ok := c.sum()
			if !ok {
				return q, false
			}
			args = append(args, arg)
		}
		if c.skip(")") {
			break
		}
		if !c.skip(",") {
			return q, false
		}
	}
	return function(name, strategy, limits, args)
}

// function is what a function of CSS gives for its arguments.
func function(name, strategy string, limits [2]bool, args []quantity) (q quantity, ok bool) {
	first := args[0]
	if name == "clamp" && len(args) == 3 && !limits[0] {
		first = args[1]
	}
	// The other arguments in the unit of the first one
	n := make([]float64, len(args))
	for i, arg := range args {
		if name == "clamp" && i != 1 && len(args) == 3 && !limits[i/2] {
			continue
		}
		converted, ok := arg.in(first.unit)
		if !ok {
			return q, false
		}
		n[i] = converted.n
	}
	same := func(n float64) (quantity, bool) { return quantity{n, first.unit}, true }
	number := func(n float64, takes int) (quantity, bool) {
		return quantity{n: n}, first.unit == "" && len(args) == takes
	}
	angle := func(n float64) (quantity, bool) { return quantity{n, "rad"}, first.unit == "" && len(args) == 1 }

	// What a percentage is of is not known, so it can be negative
	switch name {
	case "abs", "sign", "min", "max", "clamp", "hypot", "round":
		if first.unit == "%" {
			return q, false
		}
	}
	switch name {
	case "min", "max", "hypot":
		result := n[0]
		for _, v := range n[1:] {
			switch name {
			case "min":
				result = min(result, v)
			case "max":
				result = max(result, v)
			}
		}
		if name == "hypot" {
			result = jsmath.Hypot(n...)
		}
		return same(result)
	case "clamp":
		if len(n) != 3 {
			return q, false
		}
		result := n[1]
		if limits[1] {
			result = min(result, n[2])
		}
		if limits[0] {
			result = max(result, n[0])
		}
		return same(result)
	case "round":
		if len(n) == 1 && first.unit == "" {
			n = append(n, 1)
		}
		if len(n) != 2 {
			return q, false
		}
		return same(round(strategy, n[0], n[1]))
	case "log":
		if len(n) == 2 {
			return number(jsmath.Log(n[0])/jsmath.Log(n[1]), 2)
		}
		return number(jsmath.Log(n[0]), 1)
	case "mod", "rem":
		if len(n) != 2 {
			return q, false
		}
		result := math.Mod(n[0], n[1])
		if name == "mod" && !math.IsInf(n[1], 0) {
			result = math.Mod(result+n[1], n[1])
		}
		return same(result)
	case "pow":
		if len(n) != 2 {
			return q, false
		}
		return number(jsmath.Pow(n[0], n[1]), 2)
	case "atan2":
		if len(n) != 2 {
			return q, false
		}
		return quantity{jsmath.Atan2(n[0], n[1]), "rad"}, first.unit != "%"
	}
	if len(n) != 1 {
		return q, false
	}
	switch name {
	case "abs":
		return same(math.Abs(n[0]))
	case "sign":
		if n[0] > 0 || n[0] < 0 {
			n[0] = math.Copysign(1, n[0])
		}
		return quantity{n: n[0]}, true
	case "exp":
		return number(jsmath.Exp(n[0]), 1)
	case "sqrt":
		return number(math.Sqrt(n[0]), 1)
	case "acos":
		return angle(jsmath.Acos(n[0]))
	case "asin":
		return angle(jsmath.Asin(n[0]))
	case "atan":
		return angle(jsmath.Atan(n[0]))
	case "sin", "cos", "tan":
		v, ok := first.radians()
		if !ok {
			return q, false
		}
		switch name {
		case "sin":
			v = jsmath.Sin(v)
		case "cos":
			v = jsmath.Cos(v)
		default:
			degrees, _ := quantity{v, "rad"}.in("deg")
			if first.unit != "" {
				degrees, _ = first.in("deg")
			}
			if math.Mod(degrees.n, 90) == 0 && math.Mod(degrees.n, 180) != 0 {
				return quantity{n: math.Copysign(math.Inf(1), degrees.n)}, true
			}
			v = jsmath.Tan(v)
		}
		return quantity{n: v}, true
	}
	return q, false
}

// round is the function of CSS for a number and what it is a multiple of afterwards.
func round(strategy string, n, step float64) float64 {
	switch {
	case step == 0 || math.IsInf(n, 0) && math.IsInf(step, 0):
		return math.NaN()
	case math.IsInf(n, 0):
		return n
	case math.IsInf(step, 0):
		switch {
		case strategy == "up" && n > 0:
			return math.Inf(1)
		case strategy == "down" && n < 0:
			return math.Inf(-1)
		}
		return math.Copysign(0, n)
	}
	times := n / step
	down, up := float64(math.Floor(times)*step), float64(math.Ceil(times)*step)
	switch strategy {
	case "down":
		return down
	case "up":
		return up
	case "to-zero":
		return float64(math.Trunc(times) * step)
	}
	if down > up {
		down, up = up, down
	}
	if math.Abs(n-down) < math.Abs(n-up) {
		return down
	}
	return up
}
