package tailwind4

import "strings"

// Limits for class names that would otherwise take all memory or never end. One
// such name in a scanned file is enough. Tailwind 4.3.5 has no limits: these are
// those on its main branch, for the version after it. Real class names stay far
// below them.
const (
	// maxStackedVariants is how many variants a class name can have. Each nests
	// its rule one level deeper.
	maxStackedVariants = 64

	// maxCompoundDepth is how many compound variants can be inside each other, as
	// the two in `group-has-checked`.
	maxCompoundDepth = 16

	// maxSelectorLength is how long the selectors of one rule can get when it is
	// taken out of the rules around it. Each `[&_&]:` makes them twice as long.
	maxSelectorLength = 1_000_000
)

// depth is how many compound variants are inside each other.
func (v *variant) depth() int {
	depth := 0
	for ; v.kind == compoundVariant; v = v.variant {
		depth++
	}
	return depth
}

// growth is how long the selectors in a node get: times the length of the
// selector around it, plus more. These are not whole numbers, because they can
// be larger than any.
type growth struct{ times, plus float64 }

// tooLong reports whether the selectors of a class name's rule get too long. It
// can take them for a bit longer than they are.
func (n *node) tooLong() bool {
	// A variant with more than one `@slot` has the same nodes in each
	return n.growth(map[*node]growth{}).plus > maxSelectorLength
}

func (n *node) growth(known map[*node]growth) growth {
	if g, ok := known[n]; ok {
		return g
	}
	var g growth
	hasDeclarations := false
	for _, child := range n.nodes {
		switch child.kind {
		case declarationNode:
			hasDeclarations = true
		case commentNode:
		default:
			inner := child.growth(known)
			g.times += inner.times
			g.plus += inner.plus
		}
	}
	if hasDeclarations {
		g.times++ // they get a rule with the selector around them
	}

	const isAround = float64(len(":is()"))
	switch n.kind {
	case ruleNode:
		var times, plus float64
		for _, selector := range segment(n.selector, ',') {
			copies := float64(max(strings.Count(selector, "&"), 1))
			times += copies
			plus += float64(len(selector)) + float64(copies*isAround)
		}
		g = growth{float64(times * g.times), float64(plus*g.times) + g.plus}
	case atRuleNode:
		copies := float64(strings.Count(n.params, "&"))
		g.times += copies
		g.plus += float64(len(n.params)) + float64(copies*isAround)
	case atRootNode:
		g.times = 0
	}
	known[n] = g
	return g
}
