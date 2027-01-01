package tailwind4

import (
	"cmp"
	"iter"
	"slices"
	"strings"
	"unicode/utf16"
)

// Limits for what would otherwise take all memory, never end or fill the stack,
// which ends a Go program. A few lines of a stylesheet or one class name in a
// scanned file are enough for that. Real ones stay far below.

const (
	// maxNesting is how deep blocks and brackets can be inside each other in a
	// stylesheet, a value or a selector. The minifier has the same limit.
	maxNesting = 1000

	// maxTreeDepth is how deep the nodes of a tree can be inside each other, after
	// variants and utilities are in their places.
	maxTreeDepth = 2 * maxNesting

	// maxChain is how many custom variants or utilities can use each other in a row.
	maxChain = 1000

	// The CSS can be maxCSS long and maxGrowth times the length of the stylesheets
	// and class names more. Real ones make less than a tenth of that.
	maxCSS    = 100_000_000
	maxGrowth = 100

	// nodeSize is what each node counts besides its text, and parsedSize how many
	// times a text counts that is parsed once more, such as the value of a function:
	// about the memory that they take.
	nodeSize   = 100
	parsedSize = 10

	// stepSize is what a step counts that makes nothing, and pluginSize what each
	// `@plugin` counts, and running it once more, besides what it adds: about the time
	// that they take.
	stepSize   = 50
	pluginSize = 100_000

	// maxUtilitySize is how much of what a utility makes without variants does not
	// count. Those of Tailwind make less.
	maxUtilitySize = 20_000

	// maxPrefixLength is how long the prefix of the theme can be, which all variables
	// and class names get.
	maxPrefixLength = 100
)

// tooDeep says what is wrong with more than maxNesting brackets.
const tooDeep = "Brackets are nested more than 1000 levels deep"

// isTooDeep reports whether more than most brackets are inside each other in a value
// or a selector.
func isTooDeep(text string, most int) bool { return len(text) > most && nesting(text) > most }

// nesting returns how many brackets are inside each other.
func nesting(text string) (deepest int) {
	depth := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '\'', '"':
			if end := skipString(text, i); end < len(text) {
				i = end
			}
		case '(', '[', '{':
			depth++
			deepest = max(deepest, depth)
		case ')', ']', '}':
			depth = max(depth-1, 0)
		}
	}
	return deepest
}

// checkNesting throws when a value or a selector is nested too deep.
func checkNesting(text string) {
	if isTooDeep(text, maxNesting) {
		throw(tooDeep)
	}
}

// tooLarge says what is wrong with more CSS than the budget has.
const tooLarge = "The CSS gets too large: something in the stylesheet or in a class name repeats itself too many times"

// budget limits how much CSS is made. A few lines are enough to make a lot, when each
// one makes twice as much as the line before.
type budget struct{ max, made int64 }

func newBudget(most int) *budget { return &budget{max: int64(cmp.Or(most, maxCSS))} }

// allow makes the budget larger, for a stylesheet or a class name. Class names are
// so short that each counts as a few letters more.
func (b *budget) allow(text string) { b.max += (int64(len(text)) + 10) * maxGrowth }

// spend throws when there is too much CSS, with n more bytes.
func (b *budget) spend(n int64) {
	b.made += n
	if b.isSpent() {
		throw(tooLarge)
	}
}

func (b *budget) isSpent() bool { return b.made > b.max }

// left is how much CSS can still be made.
func (b *budget) left() int64 { return b.max - b.made }

// spendTree does it for nodes and everything in them.
func (b *budget) spendTree(nodes []*node) { b.spend(treeSize(nodes, b.left())) }

// clone copies nodes and everything in them.
func (b *budget) clone(nodes []*node) []*node {
	b.spendTree(nodes)
	return cloneNodes(nodes)
}

// letters is a text as the list of its letters: JavaScript sees that where a plugin has a
// text instead of an object. It returns other values as they are.
func (b *budget) letters(v any) any {
	s, ok := v.(string)
	if !ok {
		return v
	}
	b.spend(nodeSize * int64(len(s)))
	units := utf16.Encode([]rune(s))
	list := make([]any, len(units))
	for i, u := range units {
		list[i] = string(rune(u))
	}
	return list
}

// parseValue reads what a function in a value is replaced by.
func (b *budget) parseValue(f fixes, text string) []*valueNode {
	b.spend(nodeSize + parsedSize*int64(len(text)))
	return f.parseValue(text)
}

// size is what a node counts, without those in it.
func (n *node) size() int64 {
	return nodeSize + int64(len(n.selector)+len(n.name)+len(n.params)+len(n.property)+len(n.value))
}

// objectSize is what it counts to make an object of entries, besides others that it
// has: about the time that it takes. Numbers come before all other keys, so each one
// moves those.
func objectSize[V any](entries iter.Seq2[string, V], others int) int64 {
	size, all, numbers := 10*others, others, 0
	for key := range entries {
		size += 10 + len(key)/4
		all++
		if _, inner, ok := strings.Cut(key, "--"); ok { // it gets an object of its own
			size += 40
			key = inner
		}
		if strings.Trim(key, "0123456789") == "" || strings.Contains(key, `\`) {
			numbers++
		}
	}
	return int64(size) + int64(numbers)*int64(all)/40
}

// treeSize is what nodes count with everything in them. Those that are in more than
// one place count each time. It stops counting after most.
func treeSize(nodes []*node, most int64) int64 {
	size := int64(0)
	for _, n := range nodes {
		size += n.size()
		if len(n.nodes) > 0 && size <= most {
			size += treeSize(n.nodes, most-size)
		}
		if size > most {
			break
		}
	}
	return size
}

// Limits for class names. Tailwind 4.3.5 has none: these are those on its main
// branch, for the version after it.
const (
	// maxStackedVariants is how many variants a class name can have. Each nests
	// its rule one level deeper.
	maxStackedVariants = 64

	// maxCompoundDepth is how many compound variants can be inside each other, as
	// the two in `group-has-checked`.
	maxCompoundDepth = 16

	// maxSelectorLength is how long the selectors of one rule can get when it is
	// taken out of the rules around it, and 10 times the length of the class name more.
	// Each `[&_&]:` makes them twice as long.
	maxSelectorLength = 1_000_000

	// maxClassSize is how large the rule of one class name can get with its variants,
	// and maxCopies times the length of the name and the size without variants more.
	// Each `hocus:` makes it twice as large, when that is `&:hover` and `&:focus`.
	maxClassSize = 1_000_000
	maxCopies    = 100

	// maxClassNesting is how deep brackets can be inside each other in one value or
	// variant of a class name, and maxRuleNesting in the rule that the variants make.
	// The scanner finds no class name with more than 32.
	maxClassNesting = 100
	maxRuleNesting  = maxNesting / 2

	// maxShortClass is how long a class name with one variant can be before that is
	// limited too, and maxOpacityLength how long the opacity of a shadow, which every
	// shadow in the value repeats.
	maxShortClass    = 1000
	maxOpacityLength = 1000
)

// isTooNested reports whether selectors have more than most brackets inside each
// other when they are taken out of the rules around them.
func (n *node) isTooNested(most int) bool {
	if n.kind == ruleNode {
		most -= nesting(n.selector) + 1 // for the `:is()` around it
	}
	return most < 0 || slices.ContainsFunc(n.nodes, func(n *node) bool { return n.isTooNested(most) })
}

// depth is how many compound variants are inside each other.
func (v *variant) depth() int {
	depth := 0
	for ; v.kind == compoundVariant; v = v.variant {
		depth++
	}
	return depth
}

// checkSelectors reports whether the selectors that the variants make for a class
// name are not too long and not nested too deep. length is that of the name. It goes
// through nodes that are in more than one place each time, so treeSize comes first.
func (n *node) checkSelectors(length int) bool {
	long := n.growth().plus
	return long <= maxRuleNesting || // which has room for half as many brackets
		long <= float64(maxSelectorLength+10*length) && !n.isTooNested(maxRuleNesting)
}

// growth is how long the selectors in a node get: times the length of the
// selector around it, plus more. These are not whole numbers, because they can
// be larger than any.
type growth struct{ times, plus float64 }

// growth can take the selectors for a bit longer than they are.
func (n *node) growth() growth {
	var g growth
	hasDeclarations := false
	for _, child := range n.nodes {
		switch child.kind {
		case declarationNode:
			hasDeclarations = true
		case commentNode:
		default:
			inner := child.growth()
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
	return g
}
