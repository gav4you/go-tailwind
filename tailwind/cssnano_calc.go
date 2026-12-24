package tailwind

import (
	"math"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// ---- postcss-calc ----

// reduceCalc works out what it can of each calc(). A value with one that it
// can't read stays as it is.
func (m *cssnano) reduceCalc(root *Node) {
	root.eachDecl(func(d *Node) {
		if strings.Contains(strings.ToLower(d.Value), "calc") {
			d.Value = reducedCalc(d.Value)
		}
	})
}

func reducedCalc(value string) string {
	top := vpParse(value)
	failed := false
	vpWalk(top, func(n *vpNode, _ int) bool {
		if failed || n.typ != "function" || !strings.Contains(strings.ToLower(n.value), "calc") {
			return !failed
		}
		p := calcParser{rest: vpStringify(n.nodes)}
		p.next()
		sum := p.sum(1)
		if p.kind != calcEnd || p.failed {
			failed = true
			return false
		}
		sum = p.reduce(sum)
		var b strings.Builder
		switch sum.write(&b); sum.kind {
		case calcOperation, calcFunction:
			n.value += "(" + b.String() + ")"
		case calcParentheses:
			n.value += b.String()
		default:
			n.value = b.String()
		}
		n.typ = "word"
		failed = p.failed
		return false
	})
	if failed {
		return value
	}
	return vpStringify(top)
}

// calcNode is a part of an expression.
type calcNode struct {
	kind        byte // one of those below
	value       float64
	unit        string // as it is written
	class       string // of a calcValue: only values of one class can be added
	text        string // of a calcFunction
	op          byte   // of a calcOperation
	left, right *calcNode
}

const (
	calcEnd         = 0
	calcValue       = 'v' // a number, also with a unit
	calcUnknown     = 'u' // a number with a unit that the original doesn't know
	calcFunction    = 'f'
	calcParentheses = 'p' // around left
	calcOperation   = 'o'
	calcCalc        = 'c' // only a token, as are the operators and parentheses
)

// calcUnits are the units that can be converted, with how many of them make an
// inch, a turn, a second, a kilohertz or, the wrong way round, one dpi.
var calcUnits = map[string]struct {
	class string
	size  float64
}{
	"px": {"length", 96}, "cm": {"length", 2.54}, "mm": {"length", 25.4}, "q": {"length", 101.6}, "in": {"length", 1}, "pt": {"length", 72}, "pc": {"length", 6},
	"deg": {"angle", 360}, "grad": {"angle", 400}, "rad": {"angle", 2 * math.Pi}, "turn": {"angle", 1},
	"s": {"time", 1}, "ms": {"time", 1000},
	"hz": {"frequency", 1000}, "khz": {"frequency", 1},
	"dpi": {"resolution", 1}, "dpcm": {"resolution", 2.54}, "dppx": {"resolution", 96},
}

const calcNumber = `((?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)(?:[eE][+-][0-9]+)?)`

var (
	calcNameRe     = lazyregexp.New(`^(?i:(?:-(?:webkit|moz)-)?calc\b)`)
	calcFunctionRe = lazyregexp.New(jsRe(`^(?i:[a-z][0-9\-a-z]*\s*\((?:"(?:\\[^\n\r\x{2028}\x{2029}]|[^"\\])*"|'(?:\\[^\n\r\x{2028}\x{2029}]|[^'\\])*'|\([^)]*\)|[^()]*)*\))`))
	calcUnitRe     = lazyregexp.New(`^` + calcNumber + `(?:(?i:(em|ex|ch|rem|vw|vh|vmin|vmax|cm|mm|q|in|pt|pc|px|deg|grad|rad|turn|s|ms|hz|khz|dpi|dpcm|dppx)\b)|(%))`)
	calcNumberRe   = lazyregexp.New(`^` + calcNumber + `\b`)
	calcUnknownRe  = lazyregexp.New(`^` + calcNumber + `-?(?:[a-zA-Z_\x{a0}-\x{ff}]|\\[0-9A-Fa-f]{1,6}(?:\r\n|[\t\n\f\r ])?|\\[^0-9\n\f\rA-Fa-f])(?:[\w\-\x{a0}-\x{ff}]|\\[0-9A-Fa-f]{1,6}(?:\r\n|[\t\n\f\r ])?|\\[^0-9\n\f\rA-Fa-f])*\b`)
)

// maxCalcTokens is how long an expression can be. The original stops at about
// 10,000 operands, for want of stack, and leaves the value as it is.
const maxCalcTokens = 20_000

type calcParser struct {
	rest   string
	tokens int
	failed bool
	// The next token.
	kind byte
	node *calcNode // of a value or a function
}

func (p *calcParser) fail() { p.kind, p.failed = calcEnd, true }

func (p *calcParser) next() {
	p.rest = strings.TrimLeftFunc(p.rest, isJSSpaceRune)
	if p.kind, p.node = calcEnd, nil; p.rest == "" || p.failed {
		return
	}
	if p.tokens++; p.tokens > maxCalcTokens {
		p.fail()
		return
	}
	token := func(kind byte, size int) string {
		text := p.rest[:size]
		p.kind, p.rest = kind, p.rest[size:]
		return text
	}
	switch c := p.rest[0]; {
	case calcNameRe.MatchString(p.rest):
		token(calcCalc, len(calcNameRe.FindString(p.rest)))
	case c == '+' || c == '-' || c == '*' || c == '/' || c == '(' || c == ')':
		token(c, 1)
	case c == '.' || isDigit(c):
		n := &calcNode{kind: calcValue}
		size := 0
		if m := calcUnitRe.FindStringSubmatch(p.rest); m != nil {
			size = len(m[0])
			if n.unit = m[2] + m[3]; calcUnits[strings.ToLower(n.unit)].class != "" {
				n.class = calcUnits[strings.ToLower(n.unit)].class
			} else {
				n.unit = strings.ToLower(n.unit)
				n.class = n.unit
			}
		} else if m := calcNumberRe.FindString(p.rest); m != "" {
			size = len(m)
		} else {
			m := calcUnknownRe.FindString(p.rest)
			size, n.kind = len(m), calcUnknown
			if n.unit = m[len(strings.TrimRightFunc(m, isLetterRune)):]; n.unit == "" {
				p.fail()
				return
			}
		}
		n.value = jsmath.ParseFloat(token(calcValue, size))
		p.node = n
	default:
		if m := calcFunctionRe.FindString(p.rest); m != "" {
			p.node = &calcNode{kind: calcFunction, text: token(calcFunction, len(m))}
		} else {
			p.fail()
		}
	}
}

func isLetterRune(r rune) bool { return 'a' <= r|0x20 && r|0x20 <= 'z' }

func isSum(op byte) bool { return op == '+' || op == '-' }

// sum reads operands with operators of a level between them: 1 for sums, 2 for
// products.
func (p *calcParser) sum(level int) *calcNode {
	left := p.operand()
	for !p.failed {
		op := p.kind
		at := 2
		switch op {
		case '+', '-':
			at = 1
		case '*', '/':
		default:
			return left
		}
		if at < level {
			return left
		}
		p.next()
		left = &calcNode{kind: calcOperation, op: op, left: left, right: p.sum(at + 1)}
	}
	return left
}

func (p *calcParser) operand() *calcNode {
	n := &calcNode{kind: calcParentheses}
	switch p.kind {
	case calcCalc, '(':
		calc := p.kind == calcCalc
		if calc {
			if p.next(); p.kind != '(' {
				p.fail()
				return n
			}
		}
		p.next()
		if n.left = p.sum(1); p.kind != ')' {
			p.fail()
			return n
		}
		if calc {
			n = n.left
		}
	case calcValue, calcFunction:
		n = p.node
	case '+', '-':
		sign := 1.0
		signs := 0
		for ; isSum(p.kind); p.next() {
			if signs++; p.kind == '-' {
				sign = -sign
			}
		}
		if p.kind != calcValue || p.node.unit == "" && signs > 1 {
			p.fail()
			return n
		}
		n = p.node
		n.value *= sign
	default:
		p.fail()
		return n
	}
	p.next()
	return n
}

// calcItem is an operand of a sum.
type calcItem struct {
	node  *calcNode
	minus bool
}

// collect adds the operands of a sum to items, in which there is only one value
// of each class.
func (p *calcParser) collect(minus bool, n *calcNode, items []calcItem) []calcItem {
	switch {
	case n.kind == calcValue:
		i := slices.IndexFunc(items, func(item calcItem) bool { return item.node.kind == calcValue && item.node.class == n.class })
		if i < 0 {
			if n.value < 0 {
				n.value, minus = -n.value, !minus
			}
			return append(items, calcItem{n, minus})
		}
		if n.value == 0 {
			return items
		}
		sum, value := &items[i], n.value
		if to := calcUnits[strings.ToLower(sum.node.unit)]; to.class != "" {
			value = roundTo(to.size/calcUnits[strings.ToLower(n.unit)].size*value, 1e5)
		}
		if sum.minus {
			sum.node.value = -sum.node.value
		}
		if minus {
			value = -value
		}
		sum.node.value += value
		if sum.minus = sum.node.value < 0; sum.minus {
			sum.node.value = -sum.node.value
		}
	case n.kind == calcOperation && isSum(n.op):
		return p.collect(minus != (n.op == '-'), n.right, p.collect(minus, n.left, items))
	case n.kind == calcOperation:
		if n = p.reduce(n); n.kind == calcOperation && !isSum(n.op) {
			return append(items, calcItem{n, minus})
		}
		return p.collect(minus, n, items)
	case n.kind == calcParentheses:
		return p.collect(minus, n.left, items)
	default:
		return append(items, calcItem{n, minus})
	}
	return items
}

func (p *calcParser) reduce(n *calcNode) *calcNode {
	switch {
	case n.kind == calcOperation && isSum(n.op):
		all := p.collect(false, n, nil)
		isZero := func(item calcItem) bool { return item.node.kind == calcValue && item.node.value == 0 }
		items := slices.DeleteFunc(slices.Clone(all), isZero)
		if len(items) == 0 || items[0].minus && items[0].node.kind != calcValue {
			// Something has to stand in front of the minus.
			if i := slices.IndexFunc(all, isZero); i >= 0 {
				items = slices.Insert(items, 0, all[i])
			}
		}
		if first := &items[0]; first.minus && first.node.kind == calcValue {
			first.node.value, first.minus = -first.node.value, false
		}
		sum := items[0].node
		for _, item := range items[1:] {
			op := byte('+')
			if item.minus {
				op = '-'
			}
			sum = &calcNode{kind: calcOperation, op: op, left: sum, right: item.node}
		}
		return sum
	case n.kind == calcOperation:
		n.left, n.right = p.reduce(n.left), p.reduce(n.right)
		isNumber := func(n *calcNode) bool { return n.kind == calcValue && n.unit == "" }
		switch {
		case n.op == '*' && isNumber(n.right):
			return n.left.times(n.right.value, '*')
		case n.op == '*' && isNumber(n.left):
			return n.right.times(n.left.value, '*')
		case n.op == '/' && n.right.kind == calcValue:
			if !isNumber(n.right) || n.right.value == 0 {
				p.failed = true
				return n
			}
			return n.left.times(n.right.value, '/')
		}
	case n.kind == calcParentheses:
		in := n.left
		if in.kind != calcFunction && (in.kind != calcOperation || in.left.kind != calcFunction && in.right.kind != calcFunction) {
			return p.reduce(in)
		}
	}
	return n
}

// times multiplies or divides n by a number.
func (n *calcNode) times(by float64, op byte) *calcNode {
	switch {
	case n.kind == calcValue && op == '*':
		n.value *= by
	case n.kind == calcValue:
		n.value /= by
	case n.kind == calcOperation && isSum(n.op):
		return &calcNode{kind: calcOperation, op: n.op, left: n.left.times(by, op), right: n.right.times(by, op)}
	default:
		return &calcNode{kind: calcOperation, op: op, left: n, right: &calcNode{kind: calcValue, value: by}}
	}
	return n
}

func (n *calcNode) write(b *strings.Builder) {
	switch n.kind {
	case calcFunction:
		b.WriteString(n.text)
	case calcParentheses:
		b.WriteByte('(')
		n.left.write(b)
		b.WriteByte(')')
	case calcOperation:
		side := func(c *calcNode) {
			if c.kind == calcOperation && isSum(c.op) && !isSum(n.op) {
				c = &calcNode{kind: calcParentheses, left: c}
			}
			c.write(b)
		}
		side(n.left)
		if isSum(n.op) {
			b.WriteString(" " + string(n.op) + " ")
		} else {
			b.WriteByte(n.op)
		}
		side(n.right)
	default:
		b.WriteString(jsmath.Format(roundTo(n.value, 1e5)) + n.unit)
	}
}
