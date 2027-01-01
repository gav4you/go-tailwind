package tailwind4

import "strings"

// extractUsedVariables lists the variables that the `var(…)` calls in a value
// use. Port of utils/variables.ts.
func (f fixes) extractUsedVariables(raw string) []string {
	var variables []string
	ast := f.parseValue(raw)
	walk(&ast, func(n *valueNode, _ *visit[*valueNode]) valueAction {
		if !n.isFunction("var") {
			return valueAction{}
		}
		walk(&n.nodes, func(child *valueNode, _ *visit[*valueNode]) valueAction {
			if child.kind == wordValue && strings.HasPrefix(child.value, "--") {
				variables = append(variables, child.value)
			}
			return valueAction{}
		}, nil)
		return valueAction{kind: walkSkip}
	}, nil)
	return variables
}
