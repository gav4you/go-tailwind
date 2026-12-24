package tailwind

import (
	"slices"
	"strings"
)

// resolveDefaults writes the values that utilities such as shadow need from the
// start, for every element, or with experimental.optimizeUniversalDefaults for
// those that have such a utility (resolveDefaultsAtRules.js).
func (c *Context) resolveDefaults(root *Node) {
	var universals []*Node // @defaults NAME { ... }, from the base layer
	users := map[string][]*Node{}
	root.WalkAtRules(func(n *Node) {
		if n.Name != "defaults" {
			return
		}
		if len(n.Nodes) > 0 {
			universals = append(universals, n)
			return
		}
		if !slices.Contains(users[n.Params], n.Parent) {
			users[n.Params] = append(users[n.Params], n.Parent)
		}
		n.Remove()
	})
	if c.cfg.flagEnabled("optimizeUniversalDefaults") {
		for _, u := range universals {
			for _, selectors := range defaultsSelectors(users[u.Params]) {
				rule := NewRule(strings.Join(selectors, ", "))
				rule.comeFrom(u)
				for _, n := range u.Nodes {
					rule.Append(n.Clone())
				}
				u.Parent.InsertBefore(u, rule)
			}
			u.Remove()
		}
		return
	}
	if len(universals) == 0 {
		return
	}
	rule := NewRule("*, ::before, ::after")
	rule.comeFrom(universals[0])
	for i, u := range universals {
		nodes := u.Nodes
		for _, n := range nodes {
			n.Parent = nil
		}
		u.Nodes = nil
		rule.Append(nodes...)
		if i == 0 {
			u.Parent.InsertBefore(u, rule)
		}
		u.Remove()
	}
	backdrop := rule.Clone()
	backdrop.Selector = "::backdrop"
	rule.Parent.InsertAfter(rule, backdrop)
}

// defaultsSelectors returns the selectors of the elements that the rules are
// for, in groups that each become a rule: a browser that does not know a vendor
// prefix or :has drops the whole rule, so those selectors are on their own.
func defaultsSelectors(rules []*Node) [][]string {
	var groups [][]string
	index := map[string]int{}
	seen := map[string]bool{}
	for _, rule := range rules {
		for _, s := range elementSelectors(rule.Selector) {
			if seen[s] {
				continue
			}
			seen[s] = true
			group := ""
			if strings.Contains(s, ":-") || strings.Contains(s, ":has") {
				group = s
			}
			i, ok := index[group]
			if !ok {
				i = len(groups)
				index[group] = i
				groups = append(groups, nil)
			}
			groups[i] = append(groups[i], s)
		}
	}
	return groups
}

// elementSelectors reduces each selector of a list to a short one for the same
// elements, or more of them: `.group:hover .shadow:focus` to `.shadow`
// (minimumImpactSelector).
func elementSelectors(list string) []string {
	var out []string
	for _, s := range parseSelector(list).sels {
		nodes := s.nodes
		if i := lastIndexFunc(nodes, func(n *selNode) bool { return n.kind == selCombinator && n.value == " " }); i >= 0 {
			nodes = nodes[i+1:]
		}
		// Without the pseudo-classes, but with the pseudo-elements.
		nodes = slices.DeleteFunc(slices.Clone(nodes), func(n *selNode) bool {
			if n.kind != selPseudo || n.parens || strings.HasPrefix(n.value, "::") {
				return false
			}
			switch n.value {
			case ":before", ":after", ":first-line", ":first-letter":
				return false
			}
			return true
		})
		var b strings.Builder
		if i := lastIndexFunc(nodes, func(n *selNode) bool {
			return n.kind == selTag || n.kind == selClass || n.kind == selID || n.kind == selAttr
		}); i >= 0 {
			if best := nodes[i]; best.kind == selID {
				b.WriteString("[id=" + unesc(best.value[1:]) + "]") // of a lower specificity
			} else {
				b.WriteString(best.String())
			}
			nodes = nodes[i+1:]
			if i := lastIndexFunc(nodes, func(n *selNode) bool { return n.kind == selCombinator && n.value == ">" }); i >= 0 {
				nodes = append(nodes[:i+1:i+1], &selNode{kind: selUniversal, value: "*"})
			}
		}
		for _, n := range nodes {
			b.WriteString(n.String())
		}
		out = append(out, jsTrim(b.String()))
	}
	return out
}

// lastIndexFunc returns the index of the last element that ok is true for, or -1.
func lastIndexFunc[E any](list []E, ok func(E) bool) int {
	for i := len(list) - 1; i >= 0; i-- {
		if ok(list[i]) {
			return i
		}
	}
	return -1
}
