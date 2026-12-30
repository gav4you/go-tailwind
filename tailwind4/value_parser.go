package tailwind4

import "strings"

// Port of value-parser.ts: the value of a declaration as words, functions and
// what separates them.

type valueKind uint8

const (
	wordValue valueKind = iota
	functionValue
	separatorValue
)

type valueNode struct {
	kind  valueKind
	value string // the word, the separator or the function's name
	nodes []*valueNode
}

func (n *valueNode) children() *[]*valueNode {
	if n.kind != functionValue {
		return nil
	}
	return &n.nodes
}

func (n *valueNode) isFunction(name string) bool {
	return n.kind == functionValue && n.value == name
}

func word(value string) *valueNode { return &valueNode{kind: wordValue, value: value} }

func valueToCSS(ast []*valueNode) string {
	if len(ast) == 1 && ast[0].kind != functionValue {
		return ast[0].value
	}
	var b strings.Builder
	writeValue(&b, ast)
	return b.String()
}

func writeValue(b *strings.Builder, ast []*valueNode) {
	for _, n := range ast {
		b.WriteString(n.value)
		if n.kind == functionValue {
			b.WriteByte('(')
			writeValue(b, n.nodes)
			b.WriteByte(')')
		}
	}
}

// startOfValue returns the beginning of the text of a value, without space before it:
// up to the first function, or at least 100 bytes.
func startOfValue(ast []*valueNode) string {
	text := ""
	for _, n := range ast {
		if n.kind == functionValue {
			return text + n.value + "("
		}
		if text = trimStart(text + n.value); len(text) >= 100 {
			break
		}
	}
	return text
}

func isValueSeparator(c byte) bool {
	switch c {
	case ':', ',', '=', '>', '<', '\n', ' ', '\t':
		return true
	}
	return false
}

func (f fixes) parseValue(input string) []*valueNode {
	checkNesting(input)
	input = strings.ReplaceAll(input, "\r\n", "\n")

	var ast []*valueNode
	var stack []*valueNode // the functions that are open
	add := func(n *valueNode) {
		if len(stack) > 0 {
			parent := stack[len(stack)-1]
			parent.nodes = append(parent.nodes, n)
		} else {
			ast = append(ast, n)
		}
	}

	start := -1 // where the word being read starts
	flush := func(end int) {
		if start >= 0 {
			add(word(input[start:end]))
			start = -1
		}
	}

	for i := 0; i < len(input); i++ {
		c := input[i]
		switch {
		// The next character is escaped, take both
		case c == '\\':
			if start < 0 {
				start = i
			}
			if i+1 == len(input) {
				input += "undefined" // as Tailwind does for a missing character
				i = len(input)
			}
			i++

		// A `/` is a word of its own, also without spaces around it:
		// `theme(colors.red.500/10)`
		case c == '/':
			flush(i)
			add(word("/"))

		case isValueSeparator(c):
			flush(i)
			end := i + 1
			for end < len(input) && isValueSeparator(input[end]) {
				end++
			}
			add(&valueNode{kind: separatorValue, value: input[i:end]})
			i = end - 1

		case c == '\'' || c == '"':
			if start < 0 {
				start = i
			}
			if end := skipString(input, i); end < len(input) {
				i = end
			}

		case c == '(':
			name := ""
			if start >= 0 {
				if name = input[start:i]; f.corrected {
					name = lowerFunctionName(name)
				}
				start = -1
			}
			n := &valueNode{kind: functionValue, value: name}
			add(n)
			stack = append(stack, n)

		case c == ')':
			if len(stack) == 0 {
				if f.corrected {
					flush(i) // #20783
				}
				start = -1 // nothing is open: the word is dropped
				continue
			}
			flush(i)
			stack = stack[:len(stack)-1]

		default:
			if start < 0 {
				start = i
			}
		}
	}

	// What is left goes to the top level, even in a function that is not closed
	if start >= 0 {
		ast = append(ast, word(input[start:]))
	}
	return ast
}
