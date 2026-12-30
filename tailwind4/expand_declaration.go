package tailwind4

// Port of expand-declaration.ts: shorthand properties as the ones that they stand for.

// The sides that a value with 1 to 4 parts is for, as the part that each side gets: top,
// right, bottom and left.
var quadParts = [][]int{{0, 0, 0, 0}, {0, 1, 0, 1}, {0, 1, 2, 1}, {0, 1, 2, 3}}

// The same for a value with 1 or 2 parts.
var pairParts = [][]int{{0, 0}, {0, 1}}

func sidesOf(prefix, suffix string) []string {
	return []string{prefix + "top" + suffix, prefix + "right" + suffix, prefix + "bottom" + suffix, prefix + "left" + suffix}
}

// shorthands take several values, one for each property or for some of them.
var shorthands = map[string][]string{
	"inset":               sidesOf("", ""),
	"margin":              sidesOf("margin-", ""),
	"padding":             sidesOf("padding-", ""),
	"scroll-margin":       sidesOf("scroll-margin-", ""),
	"scroll-padding":      sidesOf("scroll-padding-", ""),
	"border-width":        sidesOf("border-", "-width"),
	"border-style":        sidesOf("border-", "-style"),
	"border-color":        sidesOf("border-", "-color"),
	"gap":                 {"row-gap", "column-gap"},
	"overflow":            {"overflow-x", "overflow-y"},
	"overscroll-behavior": {"overscroll-behavior-x", "overscroll-behavior-y"},
}

// logicalShorthands are those for the start and the end of a line or a block, as the
// sides that these are in English.
var logicalShorthands = map[string][]string{
	"inset-block":           {"top", "bottom"},
	"inset-inline":          {"left", "right"},
	"margin-block":          {"margin-top", "margin-bottom"},
	"margin-inline":         {"margin-left", "margin-right"},
	"padding-block":         {"padding-top", "padding-bottom"},
	"padding-inline":        {"padding-left", "padding-right"},
	"scroll-margin-block":   {"scroll-margin-top", "scroll-margin-bottom"},
	"scroll-margin-inline":  {"scroll-margin-left", "scroll-margin-right"},
	"scroll-padding-block":  {"scroll-padding-top", "scroll-padding-bottom"},
	"scroll-padding-inline": {"scroll-padding-left", "scroll-padding-right"},
}

// logicalPairs are those whose whole value is for both sides.
var logicalPairs = map[string][]string{
	"border-block":        {"border-bottom", "border-top"},
	"border-block-color":  {"border-bottom-color", "border-top-color"},
	"border-block-style":  {"border-bottom-style", "border-top-style"},
	"border-block-width":  {"border-bottom-width", "border-top-width"},
	"border-inline":       {"border-left", "border-right"},
	"border-inline-color": {"border-left-color", "border-right-color"},
	"border-inline-style": {"border-left-style", "border-right-style"},
	"border-inline-width": {"border-left-width", "border-right-width"},
}

// expandDeclaration returns the declarations that a shorthand stands for, or nil when it
// is not one. physical says whether the start of a line counts as its left side.
func expandDeclaration(n *node, physical bool) []*node {
	if physical {
		if properties, ok := logicalShorthands[n.property]; ok {
			return expandParts(n, properties)
		}
		if properties, ok := logicalPairs[n.property]; ok {
			var nodes []*node
			for _, property := range properties {
				nodes = append(nodes, &node{kind: declarationNode, property: property, value: n.value, important: n.important})
			}
			return nodes
		}
	}
	if properties, ok := shorthands[n.property]; ok {
		return expandParts(n, properties)
	}
	return nil
}

func expandParts(n *node, properties []string) []*node {
	parts := quadParts
	if len(properties) == 2 {
		parts = pairParts
	}
	values := segment(n.value, ' ')
	if len(values) > len(parts) {
		return nil
	}
	nodes := make([]*node, len(properties))
	for i, property := range properties {
		nodes[i] = &node{
			kind: declarationNode, property: property, important: n.important,
			value: values[parts[len(values)-1][i]],
		}
	}
	return nodes
}
