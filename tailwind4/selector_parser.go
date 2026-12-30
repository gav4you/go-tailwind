package tailwind4

import (
	"strings"
)

// Port of selector-parser.ts.

type selectorKind uint8

const (
	simpleSelector     selectorKind = iota // `.foo`, `[bar]`, `&`
	combinatorSelector                     // ` `, `>`, `+`, `~`
	complexSelector                        // selectors with combinators between them
	compoundSelector                       // simple selectors next to each other
	functionSelector                       // `:not(…)`
	listSelector                           // `.foo, .bar`
	valueSelector                          // what a function holds when it is not a selector
)

type selectorNode struct {
	kind  selectorKind
	value string
	nodes []*selectorNode
}

func (n *selectorNode) children() *[]*selectorNode {
	switch n.kind {
	case complexSelector, compoundSelector, functionSelector, listSelector:
		return &n.nodes
	}
	return nil
}

func (n *selectorNode) startsWith(c byte) bool {
	return n.kind == simpleSelector && n.value != "" && n.value[0] == c
}

func (n *selectorNode) isUniversal() bool { return n.startsWith('*') }

func (n *selectorNode) isPseudoElement() bool {
	if n.kind != simpleSelector && n.kind != functionSelector {
		return false
	}
	if strings.HasPrefix(n.value, "::") {
		return true
	}
	// Browsers still take these with one colon
	switch asciiLower(n.value) {
	case ":before", ":after", ":first-line", ":first-letter":
		return true
	}
	return false
}

func (n *selectorNode) isType() bool {
	if n.kind != simpleSelector {
		return false
	}
	if n.value == "" {
		return true
	}
	return !strings.ContainsRune("*&.#:[", rune(n.value[0]))
}

func selectorToCSS(ast []*selectorNode) string {
	var b strings.Builder
	writeSelector(&b, ast, false)
	return b.String()
}

// selectorToMinimalCSS writes a selector without whitespace that it does not need.
func selectorToMinimalCSS(ast []*selectorNode) string {
	var b strings.Builder
	writeSelector(&b, ast, true)
	return b.String()
}

func writeSelector(b *strings.Builder, ast []*selectorNode, minify bool) {
	for _, n := range ast {
		switch n.kind {
		case simpleSelector, valueSelector:
			b.WriteString(n.value)
		case combinatorSelector:
			if minify || n.value == " " {
				b.WriteString(n.value)
			} else {
				b.WriteByte(' ')
				b.WriteString(n.value)
				b.WriteByte(' ')
			}
		case functionSelector:
			b.WriteString(n.value)
			b.WriteByte('(')
			writeSelector(b, n.nodes, minify)
			b.WriteByte(')')
		case complexSelector, compoundSelector:
			writeSelector(b, n.nodes, minify)
		case listSelector:
			for i := range n.nodes {
				if i > 0 && minify {
					b.WriteByte(',')
				} else if i > 0 {
					b.WriteString(", ")
				}
				writeSelector(b, n.nodes[i:i+1], minify)
			}
		}
	}
}

func isCombinator(c byte) bool {
	switch c {
	case '>', '\n', ' ', '+', '\t', '~':
		return true
	}
	return false
}

// selectorParser holds the list that is being filled.
type selectorParser struct {
	target        *[]*selectorNode
	list          *selectorNode // the selector list target belongs to, if any
	hasCombinator bool
}

// current is what target holds, as one node.
func (p *selectorParser) current() *selectorNode {
	nodes := *p.target
	switch {
	case len(nodes) == 1:
		return nodes[0]
	case p.hasCombinator:
		return &selectorNode{kind: complexSelector, nodes: nodes}
	}
	return &selectorNode{kind: compoundSelector, nodes: nodes}
}

// append adds a node; next to another selector it makes a compound selector.
func (p *selectorParser) append(n *selectorNode) {
	nodes := *p.target
	if len(nodes) > 0 {
		switch last := nodes[len(nodes)-1]; last.kind {
		case compoundSelector:
			last.nodes = append(last.nodes, n)
			return
		case listSelector, combinatorSelector:
		default:
			nodes[len(nodes)-1] = &selectorNode{kind: compoundSelector, nodes: []*selectorNode{last, n}}
			return
		}
	}
	*p.target = append(nodes, n)
}

// next ends one selector of a list and starts another.
func (p *selectorParser) next() {
	if p.list != nil {
		p.list.nodes = append(p.list.nodes, p.current())
	} else {
		p.list = &selectorNode{kind: listSelector, nodes: []*selectorNode{p.current()}}
		*p.target = []*selectorNode{p.list}
	}
	p.target = new([]*selectorNode)
	p.hasCombinator = false
}

// finish ends the selector or the list.
func (p *selectorParser) finish() {
	if p.list != nil {
		p.list.nodes = append(p.list.nodes, p.current())
	} else if p.hasCombinator {
		*p.target = []*selectorNode{{kind: complexSelector, nodes: *p.target}}
	}
}

func (f fixes) parseSelector(input string) []*selectorNode {
	checkNesting(input)
	input = strings.ReplaceAll(input, "\r\n", "\n")

	var ast []*selectorNode
	p := selectorParser{target: &ast}
	var stack []selectorParser // what was being filled outside the open functions

	start := -1 // where the selector being read starts
	// read returns it. The names in it are the project's own, unless it starts with a `:`
	read := func(end int) string {
		selector := input[start:end]
		if start = -1; f.corrected && selector[0] == ':' {
			return lowerPseudoName(selector)
		}
		return selector
	}
	flush := func(end int) {
		if start >= 0 {
			p.append(&selectorNode{value: read(end)})
		}
	}

	for i := 0; i < len(input); i++ {
		c := input[i]
		switch {
		case c == ',':
			flush(i)
			for i+1 < len(input) && (input[i+1] == '\n' || input[i+1] == ' ' || input[i+1] == '\t') {
				i++
			}
			p.next()

		case isCombinator(c):
			flush(i)
			end := i + 1
			for end < len(input) && isCombinator(input[end]) {
				end++
			}
			value := trim(input[i:end])
			i = end - 1
			if value == "" {
				// Whitespace around a selector is not a combinator
				if len(*p.target) == 0 || end >= len(input) || input[end] == ',' {
					continue
				}
				value = " "
			}
			*p.target = append(*p.target, &selectorNode{kind: combinatorSelector, value: value})
			p.hasCombinator = true

		case c == '(':
			n := &selectorNode{kind: functionSelector}
			if start >= 0 {
				n.value = read(i)
			}
			p.append(n)

			switch n.value {
			case ":not", ":where", ":has", ":is", ":-moz-any", ":-webkit-any":
				stack = append(stack, p)
				p = selectorParser{target: &n.nodes}
				continue
			}

			// What the other functions hold is not a selector
			end := i
			for j, depth := i+1, 0; j < len(input); j++ {
				if input[j] == '(' {
					depth++
				} else if input[j] == ')' {
					if depth == 0 {
						end = j
						break
					}
					depth--
				}
			}
			contents := slice(input, i+1, end)
			i = end

			// But `:nth-child(2n + 1 of .foo, .bar)` holds both
			of := strings.Index(contents, "of ")
			if f.corrected && strings.HasPrefix(n.value, ":nth-") {
				contents, of = lowerNth(contents)
			}
			if of >= 0 && (n.value == ":nth-child" || n.value == ":nth-last-child") {
				n.nodes = append([]*selectorNode{{kind: valueSelector, value: contents[:of+3]}},
					f.parseSelector(contents[of+3:])...)
				continue
			}
			n.nodes = []*selectorNode{{kind: valueSelector, value: contents}}

		case c == ')':
			flush(i)
			p.finish()
			if len(stack) > 0 {
				p = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
			} else {
				p = selectorParser{target: &ast}
			}

		case c == '.' || c == ':' || c == '#':
			if c != ':' || start < 0 || input[start:i] != ":" { // not the second one of `::`
				flush(i)
				start = i
			}
			if f.corrected && c == ':' {
				i = nameEnd(input, i+1) - 1
			}

		case c == '[':
			flush(i)
			end := i
			for j, depth := i+1, 0; j < len(input); j++ {
				if input[j] == '[' {
					depth++
				} else if input[j] == ']' {
					if depth == 0 {
						end = j
						break
					}
					depth--
				}
			}
			p.append(&selectorNode{value: input[i : end+1]})
			i = end

		case c == '\'' || c == '"':
			if start < 0 {
				start = i
			}
			if end := skipString(input, i); end < len(input) {
				i = end
			}

		case c == '&' || c == '*':
			flush(i)
			p.append(&selectorNode{value: input[i : i+1]})

		case c == '\\':
			if start < 0 {
				start = i
			}
			if i+1 == len(input) {
				input += "undefined" // as Tailwind does for a missing character
				i = len(input)
			}
			i++

		default:
			if start < 0 {
				start = i
			}
		}
	}

	flush(len(input))
	p.finish()
	return ast
}
