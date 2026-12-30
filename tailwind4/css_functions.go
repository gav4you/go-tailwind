package tailwind4

import "strings"

// Port of css-functions.ts: the functions that Tailwind adds to CSS.

var cssFunctions = map[string]func(ds *designSystem, inAtRule bool, value string, rest []string) string{
	"--alpha":   (*designSystem).alphaFunction,
	"--spacing": (*designSystem).spacingFunction,
	"--theme":   (*designSystem).themeFunction,
	"theme":     (*designSystem).legacyThemeFunction,
}

func callsFunction(value string) bool {
	return strings.Contains(value, "theme(") || // also in `--theme(`
		strings.Contains(value, "--spacing(") ||
		strings.Contains(value, "--alpha(")
}

// substituteFunctions replaces the functions in a tree by their results. It
// reports whether there were any.
func (ds *designSystem) substituteFunctions(ast *[]*node, m *mistakes) (found bool) {
	walk(ast, func(n *node, _ *visit[*node]) nodeAction {
		switch n.kind {
		case declarationNode:
			if callsFunction(n.value) {
				defer m.note()
				defer locate(n.src)
				found = true
				n.value = ds.substituteFunctionsInValue(n.value, false)
			}
		case atRuleNode:
			switch n.name {
			case "@media", "@custom-media", "@container", "@supports":
				if callsFunction(n.params) {
					defer m.note()
					defer locate(n.src)
					found = true
					n.params = ds.substituteFunctionsInValue(n.params, true)
				}
			}
		}
		return nodeAction{}
	}, nil)
	return found
}

func (ds *designSystem) substituteFunctionsInValue(value string, inAtRule bool) string {
	return ds.substituteNestedFunctions(value, inAtRule, 0)
}

func (ds *designSystem) substituteNestedFunctions(value string, inAtRule bool, depth int) string {
	ast := ds.budget.parseValue(ds.fixes, value)
	walk(&ast, func(n *valueNode, _ *visit[*valueNode]) valueAction {
		if n.kind != functionValue {
			return valueAction{}
		}
		function, ok := cssFunctions[n.value]
		if !ok {
			return valueAction{}
		}
		if depth == 1000 { // Tailwind itself never stops here
			throw("Cannot resolve `%s`, because it refers to itself in the theme.", valueToCSS([]*valueNode{n}))
		}
		args := segment(trim(valueToCSS(n.nodes)), ',')
		for i, arg := range args {
			args[i] = trim(arg)
		}
		result := function(ds, inAtRule, args[0], args[1:])
		if callsFunction(result) {
			result = ds.substituteNestedFunctions(result, inAtRule, depth+1)
		}
		return valueAction{kind: walkReplaceSkip, nodes: ds.budget.parseValue(ds.fixes, result)}
	}, nil)
	return valueToCSS(ast)
}

func (ds *designSystem) alphaFunction(_ bool, value string, rest []string) string {
	parts := append(segment(value, '/'), "")
	color, alpha := trim(parts[0]), trim(parts[1])

	if color == "" || alpha == "" || len(rest) > 0 {
		problem := "requires a color and an alpha value"
		if color != "" && alpha != "" {
			problem = "only accepts one argument"
		}
		if color == "" {
			color = "var(--my-color)"
		}
		if alpha == "" {
			alpha = "50%"
		}
		throw("The --alpha(…) function %s, e.g.: `--alpha(%s / %s)`", problem, color, alpha)
	}
	return ds.withAlpha(color, alpha)
}

func (ds *designSystem) spacingFunction(_ bool, value string, rest []string) string {
	if value == "" {
		throw("The --spacing(…) function requires an argument, but received none.")
	}
	if len(rest) > 0 {
		throw("The --spacing(…) function only accepts a single argument, but received %d.", len(rest)+1)
	}
	multiplier, _ := ds.theme.resolveKey(0, "--spacing")
	if multiplier == "" {
		throw("The --spacing(…) function requires that the `--spacing` theme variable exists, but it was not found.")
	}

	// A length needs its unit, also when it is zero
	if n, _, ok := parseDimension(value); ok {
		switch n {
		case 0:
			return "0px"
		case 1:
			return multiplier
		}
	}
	return "calc(" + multiplier + " * " + value + ")"
}

func (ds *designSystem) themeFunction(inAtRule bool, path string, rest []string) string {
	if !strings.HasPrefix(path, "--") {
		throw("The --theme(…) function can only be used with CSS variables from your theme.")
	}

	// At-rules cannot use CSS variables, so they get the value
	path, inline := strings.CutSuffix(path, " inline")
	var options themeOptions
	if inline || inAtRule {
		options = themeInline
	}

	fallback := strings.Join(rest, ", ")
	value, _ := ds.resolveThemeValue(path, options)
	switch {
	case value == "" && len(rest) > 0:
		return fallback
	case value == "":
		throw("Could not resolve value for theme function: `theme(%s)`. Consider checking if the variable name is correct or provide a fallback value to silence this error.", path)
	case len(rest) == 0, fallback == "initial":
		return value
	case value == "initial":
		return fallback
	}

	// The theme's value can itself refer to a variable that may not exist: that
	// is the one that needs the fallback
	if strings.HasPrefix(value, "var(") || strings.HasPrefix(value, "theme(") || strings.HasPrefix(value, "--theme(") {
		ast := ds.parseValue(value)
		ds.injectFallback(&ast, fallback)
		return valueToCSS(ast)
	}
	return value
}

// injectFallback adds a fallback to each reference to a variable that has none,
// or that has the fallback `initial`.
func (ds *designSystem) injectFallback(ast *[]*valueNode, fallback string) {
	walk(ast, func(n *valueNode, _ *visit[*valueNode]) valueAction {
		if !n.isFunction("var") && !n.isFunction("theme") && !n.isFunction("--theme") {
			return valueAction{}
		}
		ds.budget.spend(int64(len(fallback)))
		if len(n.nodes) == 1 {
			n.nodes = append(n.nodes, word(", "+fallback))
		} else if len(n.nodes) > 1 {
			if last := n.nodes[len(n.nodes)-1]; last.kind == wordValue && last.value == "initial" {
				last.value = fallback
			}
		}
		return valueAction{}
	}, nil)
}

func (ds *designSystem) legacyThemeFunction(_ bool, path string, rest []string) string {
	path = unquote(path)
	value, _ := ds.resolveThemeValue(path, themeInline)
	if value != "" {
		return value
	}
	if len(rest) == 0 {
		throw("Could not resolve value for theme function: `theme(%s)`. Consider checking if the path is correct or provide a fallback value to silence this error.", path)
	}
	return strings.Join(rest, ", ")
}

// unquote returns what is in a quoted string. Other values stay as they are.
func unquote(value string) string {
	if value == "" || value[0] != '\'' && value[0] != '"' {
		return value
	}
	var b strings.Builder
	quote := value[0]
	for i := 1; i < len(value)-1; i++ {
		if next := value[i+1]; value[i] == '\\' && (next == quote || next == '\\') {
			i++
		}
		b.WriteByte(value[i])
	}
	return b.String()
}
