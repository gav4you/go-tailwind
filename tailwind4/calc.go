package tailwind4

import (
	"math"
	"strings"

	"github.com/gav4you/go4wind/internal/jslang"
	"github.com/gav4you/go4wind/internal/jsmath"
)

// Port of constant-fold-declaration.ts and canonicalize-calc-expressions.ts: values that
// mean the same get the same text, such as `calc(0.25rem * 4)` and `1rem`.

// dimension is a number and its unit, which is empty for a number alone.
type dimension struct {
	n    float64
	unit string
}

// dimensionOf returns the dimension that a node is, or nil when it is not one.
func dimensionOf(n *valueNode) *dimension {
	if n.kind != wordValue {
		return nil
	}
	number, unit, ok := parseDimension(n.value)
	if !ok {
		return nil
	}
	return &dimension{number, unit}
}

func (d *dimension) isNumber(n float64) bool { return d != nil && d.unit == "" && d.n == n }

func (d dimension) String() string { return numberString(d.n) + d.unit }

// foldConstants calculates what it can in a value. rem is how many pixels a `rem` has, or
// 0 when that is not known.
func (f fixes) foldConstants(input string, rem float64) string {
	ast := f.parseValue(input)
	if f.foldValue(&ast, rem, true) {
		return valueToCSS(ast)
	}
	return input
}

// foldValue does it in a tree, and reports whether it changed something. With units, all
// lengths, angles and times get the same unit where that is possible.
func (f fixes) foldValue(ast *[]*valueNode, rem float64, units bool) (folded bool) {
	replace := func(n *valueNode) valueAction {
		folded = true
		return valueAction{kind: walkReplaceSkip, nodes: []*valueNode{n}}
	}
	walk(ast, nil, func(n *valueNode, at *visit[*valueNode]) valueAction {
		inFunction := at.parent != nil
		if n.kind == wordValue && n.value != "0" {
			canonical, ok := f.canonicalDimension(n.value, rem, units)
			if !ok || canonical == n.value {
				return valueAction{}
			}
			if canonical == "0" && inFunction {
				// `calc(0px + 1rem)` is valid and `calc(0 + 1rem)` is not
				canonical, _ = f.canonicalDimension(n.value, rem, false)
			}
			return replace(word(canonical))
		}
		if !isBinary(n) {
			return valueAction{}
		}

		left, right, operator := n.nodes[0], n.nodes[4], n.nodes[2].value
		l, r := dimensionOf(left), dimensionOf(right)

		if operator == "*" {
			switch {
			case l.isNumber(0), r.isNumber(0):
				return replace(word("0"))
			case l != nil && l.n == 0 && r != nil && r.unit == "":
				return replace(word(zero(l.unit, inFunction)))
			case r != nil && r.n == 0 && l != nil && l.unit == "":
				return replace(word(zero(r.unit, inFunction)))
			case l.isNumber(1):
				return replace(right)
			case r.isNumber(1):
				return replace(left)
			}
		}
		if operator == "*" || operator == "+" {
			if result := foldNested(n, l, r); result != nil {
				return replace(result)
			}
		}
		if l == nil || r == nil {
			return valueAction{}
		}
		if result, ok := calculate(*l, operator, *r); ok {
			return replace(word(result.String()))
		}
		return valueAction{}
	})
	return folded
}

// isBinary reports whether a node is `calc(…)` or `(…)` with two operands: `calc(1 + 2)`.
func isBinary(n *valueNode) bool {
	return n.kind == functionValue && (n.value == "calc" || n.value == "") && len(n.nodes) == 5 && n.nodes[2].kind == wordValue
}

func zero(unit string, inFunction bool) string {
	if inFunction {
		return "0" + unit
	}
	return "0"
}

// foldNested puts together two numbers with something between them that is not known:
// `calc(2 * calc(3 * var(--x)))` is `calc(6 * var(--x))`. l and r are the dimensions of the
// operands of n. It returns nil when there is nothing to put together.
func foldNested(n *valueNode, l, r *dimension) *valueNode {
	constant, nested := l, n.nodes[4]
	if l == nil {
		constant, nested = r, n.nodes[0]
	}
	operator := n.nodes[2].value
	if constant == nil || l != nil && r != nil || !isBinary(nested) || nested.nodes[2].value != operator {
		return nil
	}
	known, unknown := dimensionOf(nested.nodes[0]), nested.nodes[4]
	if known == nil {
		known, unknown = dimensionOf(nested.nodes[4]), nested.nodes[0]
	} else if dimensionOf(unknown) != nil {
		return nil
	}
	if known == nil {
		return nil
	}

	combined := dimension{unit: constant.unit}
	if combined.unit == "" {
		combined.unit = known.unit
	}
	switch {
	case operator == "*" && (constant.unit == "" || known.unit == ""):
		combined.n = float64(constant.n * known.n)
	case operator == "+" && constant.unit == known.unit:
		combined.n = constant.n + known.n
	default:
		return nil
	}
	if operator == "*" && combined.String() == "1" {
		return unknown
	}
	return &valueNode{kind: functionValue, value: n.value, nodes: []*valueNode{
		word(combined.String()), n.nodes[1], n.nodes[2], n.nodes[3], unknown,
	}}
}

func calculate(l dimension, operator string, r dimension) (result dimension, ok bool) {
	result.unit = l.unit
	switch operator {
	case "*":
		if result.unit == "" {
			result.unit = r.unit
		}
		result.n = float64(l.n * r.n)
		return result, l.unit == r.unit || l.unit == "" || r.unit == ""
	case "+":
		result.n = l.n + r.n
		return result, l.unit == r.unit
	case "-":
		result.n = l.n - r.n
		return result, l.unit == r.unit
	case "/":
		if r.n == 0 || r.unit != "" {
			return result, false
		}
		result.n = l.n / r.n
		// `calc(100% / 3.5)` is easier to read than 28.571428571428573%
		return result, jsmath.Round(float64(result.n*100))/100 == result.n
	}
	return result, false
}

// canonicalDimension writes a dimension in its shortest form: `+0.0px` is `0`, or `0px`
// without units. ok is false for a value that is not a dimension, and for a `rem` when it
// is not known how many pixels it has.
func (f fixes) canonicalDimension(input string, rem float64, units bool) (string, bool) {
	n, unit, ok := parseDimension(input)
	if !ok {
		return "", false
	}
	d := dimension{n, unit}
	switch {
	case unit == "":
		return d.String(), true
	case n == 0 && f.isLength(input):
		return zero(unit, !units), true
	case !units:
		return input, true
	}
	switch strings.ToLower(unit) {
	case "in":
		d = dimension{n * 96, "px"}
	case "cm":
		d = dimension{n * 96 / 2.54, "px"}
	case "mm":
		d = dimension{n * 96 / 2.54 / 10, "px"}
	case "q":
		d = dimension{n * 96 / 2.54 / 10 / 4, "px"}
	case "pc":
		d = dimension{n * 96 / 6, "px"}
	case "pt":
		d = dimension{n * 96 / 72, "px"}
	case "rem":
		if rem == 0 {
			return "", false
		}
		d = dimension{n * rem, "px"}
	case "grad":
		d = dimension{n * 0.9, "deg"}
	case "rad":
		d = dimension{n * 180 / math.Pi, "deg"}
	case "turn":
		d = dimension{n * 360, "deg"}
	case "ms":
		d = dimension{n / 1000, "s"}
	case "khz":
		d = dimension{n * 1000, "hz"}
	}
	return d.String(), true
}

// orderOperands puts the operands of each `+` and `*` in the same order, since
// `calc(var(--x) * -1)` is `calc(-1 * var(--x))`. It reports whether it changed something.
func orderOperands(ast *[]*valueNode) (changed bool) {
	walk(ast, nil, func(n *valueNode, _ *visit[*valueNode]) valueAction {
		if !isBinary(n) || n.nodes[2].value != "*" && n.nodes[2].value != "+" || !areSwapped(n.nodes[0], n.nodes[4]) {
			return valueAction{}
		}
		changed = true
		return valueAction{kind: walkReplaceSkip, nodes: []*valueNode{{kind: functionValue, value: n.value, nodes: []*valueNode{
			n.nodes[4], n.nodes[1], n.nodes[2], n.nodes[3], n.nodes[0],
		}}}}
	})
	return changed
}

func areSwapped(left, right *valueNode) bool {
	l, r := dimensionOf(left), dimensionOf(right)
	switch {
	case l != nil && r == nil:
		return true
	case l == nil && r != nil:
		return false
	case l != nil:
		switch {
		case (l.unit == "") != (r.unit == ""):
			return l.unit == ""
		case l.n != r.n:
			return l.n > r.n
		case l.unit != r.unit:
			return compareLocale(l.unit, r.unit) > 0
		}
	}
	return compareLocale(valueToCSS([]*valueNode{left}), valueToCSS([]*valueNode{right})) > 0
}

// compareLocale is a.localeCompare(b). Where Tailwind uses it, any order will do that is
// always the same, so it is only the same as in Node for ASCII.
func compareLocale(a, b string) int {
	if order, ok := jslang.Compare(a, b, jslang.Options{}); ok {
		return order
	}
	return strings.Compare(a, b)
}
