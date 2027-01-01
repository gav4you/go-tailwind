package tailwind4

import (
	"cmp"
	"math"
	"slices"
)

// Port of compile.ts: from class names to sorted rules.

// compiledRule is a rule and what it is sorted by.
type compiledRule struct {
	node       *node
	variants   []int // the order of its variants, the last one first
	properties []int // the order of its properties, the first one first
	count      int   // the number of its declarations
	class      string

	isComponent bool // see components
	isImportant bool // the class name ends in `!`
}

// compileCandidates makes the rules for class names, in the order they belong
// in a stylesheet. It calls onInvalid for the ones that make none.
func (ds *designSystem) compileCandidates(classes []string, respectImportant bool, onInvalid func(string)) []compiledRule {
	var valid []string
	seen := map[string]bool{}
	for _, class := range classes {
		if ds.invalid[class] || len(ds.parse(class)) == 0 {
			onInvalid(class)
		} else if !seen[class] {
			seen[class] = true
			valid = append(valid, class)
		}
	}

	// The order of variants depends on all of them, so everything is parsed first
	var order map[*variant]int
	if len(valid) > 1 {
		order = ds.variantOrder()
	}

	var rules []compiledRule
	for _, class := range valid {
		found := false
		for _, c := range ds.parse(class) {
			compiled := ds.compile(c, respectImportant)
			if len(compiled) == 0 {
				continue
			}
			found = true

			variants := make([]int, len(c.variants))
			for i, v := range c.variants {
				variants[i] = order[v]
			}
			slices.SortFunc(variants, func(a, z int) int { return cmp.Compare(z, a) })
			variants = slices.Compact(variants)
			for _, r := range compiled {
				r.variants = variants
				r.class = class
				rules = append(rules, r)
			}
		}
		if !found {
			onInvalid(class)
		}
	}

	slices.SortStableFunc(rules, compareRules)
	return rules
}

func compareRules(a, z compiledRule) int {
	if a.isComponent != z.isComponent {
		if a.isComponent {
			return -1
		}
		return 1
	}
	if order := slices.Compare(a.variants, z.variants); order != 0 {
		return order
	}

	// The first property that is not the same decides. No property comes last.
	i := 0
	for i < len(a.properties) && i < len(z.properties) && a.properties[i] == z.properties[i] {
		i++
	}
	switch aEnds, zEnds := i == len(a.properties), i == len(z.properties); {
	case aEnds && !zEnds:
		return 1
	case zEnds && !aEnds:
		return -1
	case !aEnds:
		return cmp.Compare(a.properties[i], z.properties[i])
	}
	if a.count != z.count {
		return z.count - a.count // the most declarations first
	}
	return compare(a.class, z.class)
}

// compile makes the rules of one reading of a class name. The same rules are
// returned every time.
func (ds *designSystem) compile(c *candidate, respectImportant bool) []compiledRule {
	key := compiledKey{c, respectImportant}
	rules, ok := ds.compiled[key]
	if !ok {
		rules = ds.compileCandidate(c, respectImportant)
		ds.compiled[key] = rules
	}
	return rules
}

func (ds *designSystem) compileCandidate(c *candidate, respectImportant bool) (rules []compiledRule) {
	all, others := ds.compileFor(c)
	for i, contents := range all {
		properties, count := ds.propertySort(contents.nodes)
		n := ds.makeRule(c, contents, respectImportant)
		if n == nil {
			return nil
		}
		if others != nil {
			for _, v := range others[i] {
				if r := ds.makeRule(c, v.contents, respectImportant); r != nil {
					n.nodes = append(n.nodes, v.around(r.nodes)...)
				}
			}
		}
		rules = append(rules, compiledRule{node: n, properties: properties, count: count, isComponent: contents.isComponent, isImportant: c.important})
	}

	// The class name can call functions with arguments that are not valid, such
	// as `text-[theme(--nope)]`. It is not a mistake in the stylesheet then.
	nodes := make([]*node, len(rules))
	for i, r := range rules {
		nodes[i] = r.node
	}
	var m *mistakes
	if ds.own[c.root] && ds.mistakes != nil && ds.mistakes.first != nil {
		m = ds.mistakes // it can be in the `@utility`, and is known already
	}
	var err error
	func() {
		defer catch(&err)
		ds.substituteFunctions(&nodes, m)
		ds.substituteVariants(&nodes, m)
	}()
	if err != nil {
		if ds.budget.isSpent() {
			panic(thrown{err: err})
		}
		return nil
	}
	for _, r := range rules {
		addSource([]*node{r.node}, ds.source)
	}
	return rules
}

// makeRule makes the rule of a candidate, with its variants in it. It returns nil when it is
// not valid.
func (ds *designSystem) makeRule(c *candidate, contents contents, respectImportant bool) *node {
	nodes := contents.nodes
	size := treeSize(nodes, math.MaxInt64)
	ds.budget.spend(max(size-maxUtilitySize, 0))
	if c.important || ds.important && respectImportant && !contents.isComponent {
		applyImportant(nodes)
	}
	n := styleRule("."+escape(c.raw), nodes...)
	// One variant only makes too much when it is a long one, such as `[&,&,&,…]`
	isLimited := len(c.variants) > 1 || len(c.variants) == 1 && len(c.raw) > maxShortClass
	most := ds.budget.left() + size
	if isLimited {
		most = maxClassSize + maxCopies*(size+int64(len(c.raw)))
	}
	made := size
	for _, v := range c.variants {
		if !ds.variants.applyVariant(n, v, 0) {
			return nil
		}
		if made = treeSize(n.nodes, most); isLimited && made > most {
			return nil
		}
	}
	ds.budget.spend(n.size() + made - size) // what the variants add
	if isLimited && !n.checkSelectors(len(c.raw)) {
		return nil
	}
	return n
}

// applyImportant makes every declaration `!important`, except those that go to
// the top level of the stylesheet, such as `@property`.
func applyImportant(nodes []*node) {
	for _, n := range nodes {
		switch n.kind {
		case declarationNode:
			n.important = true
		case ruleNode, atRuleNode:
			applyImportant(n.nodes)
		}
	}
}

// propertySort returns the order of the properties that are set, and how many
// declarations there are. `--tw-sort` names the property to use instead of
// those that come after it.
func (f fixes) propertySort(nodes []*node) (order []int, count int) {
	places := propertyOrder
	if f.corrected {
		places = correctedOrder()
	}
	queue := slices.Clone(nodes)
	sorted := false
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		switch n.kind {
		case declarationNode:
			count++
			if sorted {
				continue
			}
			property := n.property
			if property == "--tw-sort" {
				if _, sorted = places[n.value]; sorted {
					property = n.value
				}
			}
			if i, ok := places[property]; ok {
				order = append(order, i)
			}
		case ruleNode, atRuleNode:
			queue = append(queue, n.nodes...)
		}
	}
	slices.Sort(order)
	return slices.Compact(order), count
}
