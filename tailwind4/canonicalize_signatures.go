package tailwind4

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jssort"
)

// Port of the second half of canonicalize-candidates.ts: what class names and variants
// mean, as a text that is the same for all that mean the same.

// utilitySignature is what class names without variants mean together.
type utilitySignature struct {
	valid bool // they all make CSS

	// css is that CSS in a form of its own: with the values of the theme in place of its
	// variables, shorthands expanded, what can be calculated calculated, and sorted.
	css string

	// variables are the ones of the theme that were replaced in each declaration of css.
	// `mt-card` and `mt-4` have the same css when that is the size of a card, but they
	// don't mean the same.
	variables []string

	// properties are those that a class name sets. The names are numbers, see property.
	properties []int
}

// sameAs reports whether two class names, or lists of them, make the same CSS.
func (s *utilitySignature) sameAs(other *utilitySignature) bool {
	return s.valid && other.valid && s.css == other.css
}

// allows reports whether class names can be replaced by one with the same css: it has to
// use the same variables of the theme, where they use any.
func (s *utilitySignature) allows(replacement *utilitySignature) bool {
	for i, variables := range s.variables {
		if variables != "" && variables != replacement.variables[i] {
			return false
		}
	}
	return true
}

// property returns the number of a property.
func (z *Canonicalizer) property(name string) int {
	n, ok := z.properties[name]
	if !ok {
		n = len(z.properties)
		z.properties[name] = n
	}
	return n
}

// utility returns the signature of a class name without variants, or of several with
// spaces between them.
func (z *Canonicalizer) utility(classes string) *utilitySignature {
	classes = z.prefixed(classes)
	if s, ok := z.utilities[classes]; ok {
		return s
	}
	s := &utilitySignature{}
	z.utilities[classes] = s
	names := splitSpace(classes)
	if len(names) == 1 && len(z.ds.parse(classes)) == 0 {
		return s // as most of the names that are tried
	}
	z.try(func() {
		rules, ok := z.compile(names)
		if !ok {
			return
		}
		inlined := map[*node]string{}
		ast := z.signatureOf(rules, inlined)
		s.css = toCSS(ast)
		eachDeclaration(ast, func(n *node) {
			s.variables = append(s.variables, inlined[n])
		})
		s.valid = true

		if len(names) > 1 {
			return
		}
		// Only the first way to read a class name counts for what it can be put
		// together with
		if first := z.ds.compile(z.ds.parse(classes)[0], false); len(first) < len(rules) {
			ast = z.signatureOf(first, map[*node]string{})
		}
		eachDeclaration(ast, func(n *node) {
			if p := z.property(n.property); !slices.Contains(s.properties, p) {
				s.properties = append(s.properties, p)
			}
		})
	})
	return s
}

// compile returns the rules for class names, and false when one of them has none.
func (z *Canonicalizer) compile(classes []string) (rules []compiledRule, ok bool) {
	ok = true
	rules = z.ds.compileCandidates(classes, false, func(string) { ok = false })
	return rules, ok
}

// signatureOf puts the contents of rules in one, and gives them their own form. inlined
// gets the variables that were replaced in each declaration.
func (z *Canonicalizer) signatureOf(rules []compiledRule, inlined map[*node]string) []*node {
	root := styleRule(".x")
	for _, r := range rules {
		root.nodes = append(root.nodes, cloneNodes(r.node.nodes)...)
	}
	ast := []*node{root}
	z.normalize(&ast, inlined)
	return ast
}

func eachDeclaration(ast []*node, visit func(*node)) {
	for _, n := range ast {
		if n.kind == declarationNode {
			visit(n)
		} else {
			eachDeclaration(n.nodes, visit)
		}
	}
}

// Properties for the variables that a utility sets besides one with another name. Those
// that are not here belong to the property of the same name: `--tw-shadow` to `shadow`.
//
// `--tw-leading` is missing on purpose. `text-*` reads it, so `leading-7` also changes
// the line height of `md:text-base` on the same element, and `text-sm leading-7` is not
// `text-sm/7`.
var variableProperties = map[string]string{
	"--tw-duration": "transition-duration",
	"--tw-ease":     "transition-timing-function",
	"--tw-tracking": "letter-spacing",
}

// normalize is canonicalizeAst.
func (z *Canonicalizer) normalize(ast *[]*node, inlined map[*node]string) {
	remove := nodeAction{kind: walkReplace}
	walk(ast, func(n *node, at *visit[*node]) nodeAction {
		switch n.kind {
		case declarationNode:
			if n.property == "--tw-sort" {
				return remove
			}
			if name, ok := strings.CutPrefix(n.property, "--tw-"); ok {
				if other, ok := variableProperties[n.property]; ok {
					name = other
				}
				if slices.ContainsFunc(at.siblings(), func(other *node) bool {
					return other.kind == declarationNode && other.property == name && other.value == n.value && other.important == n.important
				}) {
					return remove
				}
			}
			if z.options.Collapse {
				if nodes := expandDeclaration(n, z.options.LogicalToPhysical); nodes != nil {
					return nodeAction{kind: walkReplace, nodes: nodes}
				}
			}
			v := z.normalizeValue(n.value)
			n.value, inlined[n] = v.value, v.inlined
		case contextNode, atRootNode:
			return nodeAction{kind: walkReplace, nodes: n.nodes}
		case commentNode:
			return remove
		case atRuleNode:
			if n.name == "@property" {
				return remove
			}
		}
		return nodeAction{}
	}, func(n *node, _ *visit[*node]) nodeAction {
		switch n.kind {
		case ruleNode, atRuleNode:
			n.nodes = sortDeclarations(n.nodes)
		case declarationNode:
			if !strings.HasPrefix(n.property, "--") {
				n.value = lowerColors(n.value)
			}
		}
		return nodeAction{}
	})
}

// sortDeclarations sorts them by their properties, and leaves out those that a later one
// overrides.
func sortDeclarations(nodes []*node) []*node {
	seen := map[string]bool{}
	var kept []*node
	for _, n := range slices.Backward(nodes) {
		if n.kind == declarationNode {
			if seen[n.property] {
				continue
			}
			seen[n.property] = true
		}
		kept = append(kept, n)
	}
	slices.Reverse(kept)
	return jssort.Sort(kept, func(a, z *node) int {
		if a.kind != declarationNode || z.kind != declarationNode {
			return 0
		}
		return compareLocale(a.property, z.property)
	})
}

// lowerColors writes the colors in a value in small letters: `#FFF` as `#fff`.
func lowerColors(value string) string {
	if !strings.Contains(value, "#") {
		return value
	}
	b := []byte(value)
	for i := 0; i < len(b); i++ {
		if b[i] != '#' {
			continue
		}
		end := i + 1
		for end < len(b) && end < i+9 && isHexDigit(int(b[end])) {
			end++
		}
		switch digits := end - i - 1; digits { // #RGB, #RGBA, #RRGGBB or #RRGGBBAA
		case 0, 1, 2:
			end = i + 1
		case 5, 7:
			end--
		}
		for j := i + 1; j < end; j++ {
			if isUpper(b[j]) {
				b[j] += 'a' - 'A'
			}
		}
		i = end - 1
	}
	return string(b)
}

// normalValue is the own form of a value, and the variables that are replaced in it, sorted.
type normalValue struct{ value, inlined string }

// normalizeValue returns the own form of a value. All of Tailwind's class names together have
// only a few of them, such as calc(var(--spacing) * 4), so it remembers each.
func (z *Canonicalizer) normalizeValue(value string) normalValue {
	if v, ok := z.values[value]; ok {
		return v
	}
	v := normalValue{value: value}
	if strings.Contains(value, "var(") {
		var inlined []string
		v.value = z.inlineVariables(value, func(variable string) { inlined = append(inlined, variable) })
		slices.SortFunc(inlined, compareUnits)
		v.inlined = strings.Join(inlined, " ")
	}
	ast := z.parseValue(v.value)
	folded := z.foldValue(&ast, z.options.Rem, true)
	if orderOperands(&ast) || folded {
		v.value = valueToCSS(ast)
	}
	v.value = z.printArbitraryValue(v.value)
	z.values[value] = v
	return v
}

// inlineVariables is resolveVariablesInValue: it puts the values of the theme in the place
// of its variables, so that `[color:var(--color-red-500)]` means the same as `text-red-500`
// and as the color itself. A variable with a fallback is replaced only when that is the
// value in the theme. One with another value for a variant is not the same as any value.
func (z *Canonicalizer) inlineVariables(value string, onInline func(variable string)) string {
	ast := z.parseValue(value)
	changed := false
	seen := map[string]bool{} // a variable can have itself in its value
	walk(&ast, func(n *valueNode, _ *visit[*valueNode]) valueAction {
		if !n.isFunction("var") || len(n.nodes) == 0 || len(n.nodes) == 2 {
			return valueAction{}
		}
		written := n.nodes[0].value
		variable := z.withoutPrefix(written)
		if !strings.HasPrefix(variable, "--") {
			return valueAction{}
		}
		value, ok := z.ds.resolveThemeValue(variable, themeInline)
		if seen[variable] || z.ds.theme.varies(variable) {
			return valueAction{}
		}
		seen[variable] = true
		if !ok || isWideKeyword(value) {
			return valueAction{}
		}
		if len(n.nodes) == 1 {
			changed = true
			n.nodes = append(n.nodes, z.parseValue(","+value)...)
		}
		if len(n.nodes) < 3 || valueToCSS(n.nodes) != written+","+value {
			return valueAction{}
		}
		changed = true
		onInline(variable)
		return valueAction{kind: walkReplace, nodes: z.parseValue(value)}
	}, nil)
	if changed {
		return valueToCSS(ast)
	}
	return value
}

// withoutPrefix takes the prefix off the name of a variable.
func (z *Canonicalizer) withoutPrefix(variable string) string {
	if prefix := z.ds.theme.prefix; prefix != "" {
		if name, ok := strings.CutPrefix(variable, "--"+prefix+"-"); ok {
			return "--" + name
		}
	}
	return variable
}

// isWideKeyword reports whether a value is one that every property takes. Variables that
// are set to one, such as `--foreground: unset`, get their value only on the page, so two
// of them are not the same.
func isWideKeyword(value string) bool {
	switch asciiLower(value) {
	case "initial", "inherit", "revert", "revert-layer", "revert-rule", "unset":
		return true
	}
	return false
}

// ---- variants ----

// variantSignature returns the CSS that a variant makes for `flex`, in a form of its own.
// It is empty for a variant that is not valid.
func (z *Canonicalizer) variantSignature(name string) string {
	if css, ok := z.variantSignatures[name]; ok {
		return css
	}
	css := ""
	z.try(func() {
		rules, ok := z.compile(splitSpace(z.prefixed(name) + ":flex"))
		if !ok {
			return
		}
		root := styleRule(".x")
		for _, r := range rules {
			root.nodes = append(root.nodes, cloneNodes(r.node.nodes)...)
		}
		ast := []*node{root}
		walk(&ast, func(n *node, _ *visit[*node]) nodeAction {
			switch n.kind {
			case contextNode: // of `@scope`
				return nodeAction{kind: walkReplace, nodes: n.nodes}
			case atRuleNode:
				// `64rem` is 1024px when the size of a `rem` is known
				n.params = z.foldConstants(n.params, z.options.Rem)
				if strings.Contains(n.params, " ") {
					n.params = trimParams(n.params, n.name != "@media" && n.name != "@container")
				}
			case ruleNode:
				n.selector = z.minimalSelector(n.selector)
			}
			return nodeAction{}
		}, nil)
		css = toCSS(ast)
	})
	z.variantSignatures[name] = css
	return css
}

// minimalSelector writes a selector without what it doesn't need.
func (f fixes) minimalSelector(selector string) string {
	ast := f.parseSelector(selector)
	changed := f.corrected // for names in capital letters
	walk(&ast, func(n *selectorNode, _ *visit[*selectorNode]) selectorAction {
		replace := func(nodes ...*selectorNode) selectorAction {
			changed = true
			return selectorAction{kind: walkReplace, nodes: nodes}
		}
		switch {
		case n.kind == listSelector, n.kind == combinatorSelector:
			changed = true // for the whitespace
		case n.kind != functionSelector || len(n.nodes) == 0:
		case n.value == ":is":
			// `:is(.foo)` is `.foo`, but `&:is(.foo, .bar)` is not `&.foo, .bar`
			if len(n.nodes) == 1 && n.nodes[0].kind != listSelector {
				return replace(n.nodes...)
			}
			if len(n.nodes) == 2 && n.nodes[0].kind == simpleSelector && n.nodes[0].value == "*" && n.nodes[1].startsWith(':') {
				return replace(n.nodes[1])
			}
		case n.value != "" && n.value[0] == ':' && n.nodes[0].startsWith(':'):
			// `:not(:first-child)` is `:not(*:first-child)`
			changed = true
			n.nodes = append([]*selectorNode{{value: "*"}}, n.nodes...)
		}
		return selectorAction{}
	}, nil)
	if changed {
		return selectorToMinimalCSS(ast)
	}
	return selector
}

// trimParams takes the whitespace out of what stands after the name of an at-rule, where
// that changes nothing: `(width >= 64rem)` is `(width>=64rem)`. Other whitespace becomes
// one space, because it can stand between two selectors, as in `@scope (.a .b)`. So can
// the one before a `:`, unless the params can't have selectors, as those of `@media`.
func trimParams(params string, canHaveSelectors bool) string {
	in := escapes{input: params}
	result := make([]byte, 0, len(params))
	pending := false // there was whitespace
	escaped := false // the last character is part of an escape, as the `+` in `.a\+ .b`

	// The result ends with a hex escape without whitespace after it
	openHexEscape := false

	for i := 0; i < len(params); i++ {
		c := in.at(i)
		if isCSSSpace(c) {
			pending = len(result) > 0
			continue
		}
		space := pending && (escaped || !strings.ContainsRune("(,:<>=+~/", rune(result[len(result)-1]))) &&
			!strings.ContainsRune("(),<>=+~/", rune(c)) &&
			!(c == ':' && (!canHaveSelectors || isCSSSpace(in.at(i+1))))
		pending = false

		// A hex escape ends with whitespace if a digit or a space comes after it
		if openHexEscape && (space || isHexDigit(c)) {
			result = append(result, ' ')
		}
		if space {
			result = append(result, ' ')
		}
		result = append(result, byte(c))
		escaped, openHexEscape = false, false

		switch {
		case c == '\'' || c == '"': // strings stay as they are
			end := min(skipString(params, i)+1, len(params))
			result = append(result, params[i+1:end]...)
			i = end - 1
		case c == '\\' && i+1 < len(params):
			escaped = true
			if !isHexDigit(in.at(i + 1)) {
				i++
				result = append(result, params[i])
				break
			}
			end := i + 1
			for end < i+7 && isHexDigit(in.at(end)) {
				end++
			}
			result = append(result, params[i+1:end]...)
			i = end - 1
			if isCSSSpace(in.at(i + 1)) {
				i++
				if in.at(i) == '\r' && in.at(i+1) == '\n' {
					i++
				}
			}
			openHexEscape = true
		}
	}
	return string(result)
}

// splitSpace is split(/\s+/): a string without words is one empty word.
func splitSpace(s string) []string {
	words := strings.FieldsFunc(s, isJSSpace)
	if len(words) == 0 {
		return []string{""}
	}
	return words
}
