package tailwind4

import (
	"slices"
	"strings"
)

// Port of the functions in candidate.ts that copy a candidate and write it as a class
// name again.

func (m *modifier) clone() *modifier {
	if m == nil {
		return nil
	}
	c := *m
	return &c
}

func (c *candidate) clone() *candidate {
	copied := *c
	if c.value != nil {
		value := *c.value
		copied.value = &value
	}
	copied.modifier = c.modifier.clone()
	copied.variants = make([]*variant, len(c.variants))
	for i, v := range c.variants {
		copied.variants[i] = v.clone()
	}
	return &copied
}

func (v *variant) clone() *variant {
	copied := *v
	if v.value != nil {
		value := *v.value
		copied.value = &value
	}
	copied.modifier = v.modifier.clone()
	if v.variant != nil {
		copied.variant = v.variant.clone()
	}
	return &copied
}

// printCandidate writes a candidate as a class name, with the prefix.
func (ds *designSystem) printCandidate(c *candidate) string {
	var b strings.Builder
	if ds.theme.prefix != "" {
		b.WriteString(ds.theme.prefix)
		b.WriteByte(':')
	}
	for _, v := range slices.Backward(c.variants) {
		b.WriteString(ds.printVariant(v))
		b.WriteByte(':')
	}

	switch c.kind {
	case staticCandidate:
		b.WriteString(c.root)
	case functionalCandidate:
		b.WriteString(c.root)
		switch {
		case c.value == nil:
		case c.value.arbitrary:
			hint := c.value.dataType
			if hint != "" {
				hint += ":"
			}
			b.WriteByte('-')
			b.WriteString(ds.printBrackets(hint, c.value.value))
		default:
			b.WriteByte('-')
			b.WriteString(c.value.value)
		}
		b.WriteString(ds.printModifier(c.modifier))
	case arbitraryCandidate:
		b.WriteString("[" + c.property + ":" + ds.printArbitraryValue(c.arbitrary) + "]")
		b.WriteString(ds.printModifier(c.modifier))
	}

	if c.important {
		b.WriteByte('!')
	}
	return b.String()
}

func (f fixes) printModifier(m *modifier) string {
	switch {
	case m == nil:
		return ""
	case m.arbitrary:
		return "/" + f.printBrackets("", m.value)
	}
	return "/" + m.value
}

func (f fixes) printVariant(v *variant) string {
	switch v.kind {
	case staticVariant:
		return v.root
	case arbitraryVariant:
		return "[" + f.printArbitraryValue(f.simplifyArbitraryVariant(v.selector)) + "]"
	case compoundVariant:
		return v.root + "-" + f.printVariant(v.variant) + f.printModifier(v.modifier)
	}
	text := v.root
	if v.value != nil {
		if v.root != "@" { // `@lg`, not `@-lg`
			text += "-"
		}
		if v.value.arbitrary {
			text += f.printBrackets("", v.value.value)
		} else {
			text += v.value.value
		}
	}
	return text + f.printModifier(v.modifier)
}

// printBrackets writes an arbitrary value with its brackets: `[1px]`, or `(--x)` for a
// variable. hint is what comes first in them, such as `color:`.
func (f fixes) printBrackets(hint, value string) string {
	if f.isVariable(value) {
		return "(" + hint + f.printArbitraryValue(value[len("var("):len(value)-1]) + ")"
	}
	return "[" + hint + f.printArbitraryValue(value) + "]"
}

// isVariable reports whether a value is one `var(…)` and nothing else.
func (f fixes) isVariable(value string) bool {
	if !strings.HasPrefix(value, "var(") {
		return false
	}
	ast := f.parseValue(value)
	return len(ast) == 1 && ast[0].isFunction("var")
}

// isValueSymbol reports whether a word is a combinator or a math operator.
func isValueSymbol(text string) bool {
	return len(text) == 1 && strings.Contains("~>+-*/", text)
}

// printArbitraryValue writes a value as it can stand between brackets: without
// whitespace that it does not need, and with underscores for the rest.
func (f fixes) printArbitraryValue(input string) string {
	if !strings.ContainsAny(input, "_ \t\n\r(),:=<>/\\") {
		return input
	}
	ast := f.parseValue(input)
	drop := map[*valueNode]bool{}
	isSpace := func(n *valueNode) bool { return n.kind == separatorValue && n.value == " " }

	walk(&ast, func(n *valueNode, at *visit[*valueNode]) valueAction {
		switch {
		// Operators, such as those in `calc(…)`
		case n.kind == wordValue && isValueSymbol(n.value):
			siblings, i := at.siblings(), at.index()
			if i < 1 || !isSpace(siblings[i-1]) || i+1 >= len(siblings) || !isSpace(siblings[i+1]) ||
				i > 1 && isValueSymbol(siblings[i-2].value) || i+2 < len(siblings) && isValueSymbol(siblings[i+2].value) {
				break
			}
			drop[siblings[i-1]], drop[siblings[i+1]] = true, true

		// Whitespace at the start and at the end
		case n.kind == separatorValue && trim(n.value) == "" && len(at.siblings()) > 1:
			if siblings := at.siblings(); siblings[0] == n || siblings[len(siblings)-1] == n {
				drop[n] = true
			}

		case n.kind == separatorValue && trim(n.value) == ",":
			n.value = ","

		// `100%---spacing(2)` is hard to read, so it is `100%-(--spacing(2))`
		case n.kind == functionValue && strings.HasPrefix(n.value, "--"):
			siblings, i := at.siblings(), at.index()
			if i == 0 || siblings[i-1].kind == separatorValue && siblings[i-1].value == "," ||
				i > 1 && !isValueSymbol(siblings[i-2].value) {
				break
			}
			return valueAction{kind: walkReplaceSkip, nodes: []*valueNode{{kind: functionValue, nodes: []*valueNode{n}}}}
		}
		return valueAction{}
	}, nil)

	if len(drop) > 0 {
		dropValues(&ast, drop)
	}
	encodeUnderscores(ast)
	return valueToCSS(ast)
}

func dropValues(ast *[]*valueNode, drop map[*valueNode]bool) {
	*ast = slices.DeleteFunc(*ast, func(n *valueNode) bool { return drop[n] })
	for _, n := range *ast {
		if n.kind == functionValue {
			dropValues(&n.nodes, drop)
		}
	}
}

var encodedSpaces = strings.NewReplacer("_", `\_`, " ", "_")

// encodeUnderscores is the opposite of decodeUnderscores.
func encodeUnderscores(ast []*valueNode) {
	for _, n := range ast {
		// The names of variables keep their underscores
		if n.kind != wordValue || !strings.HasPrefix(n.value, "--") {
			n.value = encodedSpaces.Replace(n.value)
		}
		// Underscores inside `url()` stay
		if n.kind == functionValue && n.value != "url" && !strings.HasSuffix(n.value, "_url") {
			encodeUnderscores(n.nodes)
		}
	}
}

// simplifyArbitraryVariant takes off the `&:is(…)` that parsing adds.
func (f fixes) simplifyArbitraryVariant(selector string) string {
	if !strings.HasPrefix(selector, "&:is(") {
		return selector
	}
	if ast := f.parseValue(selector); len(ast) == 3 {
		return valueToCSS(ast[2].nodes)
	}
	return selector
}
