package tailwind

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// ---- postcss-merge-rules ----

// mergeRules joins a rule with the one before it if both have the same
// declarations or the same selector. If they share only some declarations, it
// moves these to a rule for both, if that is shorter.
func (m *cssnano) mergeRules(root *Node) {
	var last *Node
	root.walkLive(func(n *Node) bool {
		if n.Type == RuleNode {
			last = m.mergeRule(last, n)
		}
		return true
	})
}

// mergeRule returns the rule that the next one can be joined with.
func (m *cssnano) mergeRule(last, rule *Node) *Node {
	if last == nil || last == rule || !m.canMerge(rule, last, m.browserSupport) {
		return rule
	}
	putBehind(last, rule)
	decls := declsOf(last)
	if slices.EqualFunc(declsOf(rule), decls, sameDecl) {
		rule.Selector = last.Selector + "," + rule.Selector
		last.Remove()
		return rule
	}
	if last.Selector == rule.Selector {
		rule.Each(func(n *Node, _ int) bool {
			if n.Type == DeclNode && indexOfDecl(decls, n) >= 0 {
				n.Remove()
			} else {
				last.Append(n)
			}
			return true
		})
		rule.Remove()
		return last
	}
	return m.mergePartly(last, rule)
}

// putBehind moves a rule to where another one is, if that is in another block,
// such as one of the same @media.
func putBehind(first, second *Node) {
	if to, from := first.Up(), second.Up(); to != nil && from != nil && to != from {
		second.Remove()
		to.Append(second)
	}
}

func declsOf(rule *Node) (list []*Node) {
	for _, n := range rule.Nodes {
		if n.Type == DeclNode {
			list = append(list, n)
		}
	}
	return list
}

func sameDecl(a, b *Node) bool {
	return a.Prop == b.Prop && a.Value == b.Value && a.importance() == b.importance()
}

func indexOfDecl(list []*Node, d *Node) int {
	return slices.IndexFunc(list, func(o *Node) bool { return sameDecl(o, d) })
}

// sharedDecls are the declarations of a that b has too.
func sharedDecls(a, b *Node) []*Node {
	others := declsOf(b)
	return slices.DeleteFunc(declsOf(a), func(d *Node) bool { return indexOfDecl(others, d) < 0 })
}

// sameParents reports whether two rules are in blocks of the same kind, all the
// way up.
func sameParents(a, b *Node) bool {
	for a, b = a.Up(), b.Up(); a != b; a, b = a.Up(), b.Up() {
		if a == nil || b == nil || a.Type != b.Type ||
			a.Type == AtRuleNode && (a.Params != b.Params || !strings.EqualFold(a.Name, b.Name)) {
			return false
		}
	}
	return true
}

var (
	vendorRe        = lazyregexp.New(`-(?:ah|apple|atsc|epub|hp|khtml|moz|ms|o|rim|ro|tc|wap|webkit|xv)-`)
	msPlaceholderRe = lazyregexp.New(`(?i)-ms-input-placeholder`)
)

// canMerge reports whether two rules can have one list of selectors. A browser
// skips a rule with a selector that it doesn't know.
func (m *cssnano) canMerge(a, b *Node, browsers *browserSupport) bool {
	hasBlock := func(n *Node) bool { return n.Type == RuleNode || n.Type == AtRuleNode }
	if !sameParents(a, b) || slices.ContainsFunc(a.Nodes, hasBlock) || slices.ContainsFunc(b.Nodes, hasBlock) {
		return false
	}
	if a.Parent != nil && a.Parent.Type == AtRuleNode && strings.Contains(a.Parent.Name, "keyframes") {
		return false
	}
	of, others := a.selectors(m.postcss), b.selectors(m.postcss)
	for _, selector := range slices.Concat(of, others) {
		if strings.HasSuffix(selector, ":") || strings.Contains(selector, ":host") || !browsers.knowSelector(selector) {
			return false
		}
	}
	vendors := func(selectors []string) string {
		found := make([]string, len(selectors))
		for i, selector := range selectors {
			found[i] = vendorRe.FindString(selector)
		}
		return strings.Join(found, ",")
	}
	va, vb := vendors(of), vendors(others)
	return !strings.Contains(va+vb, "-") ||
		va == vb && !(slices.ContainsFunc(of, msPlaceholderRe.MatchString) && slices.ContainsFunc(others, msPlaceholderRe.MatchString))
}

var simpleSelectorRe = lazyregexp.New(`^#?[\-._a-zA-Z0-9 ]+$`)

// knowSelector reports whether all the browsers know what is in a selector.
func (b *browserSupport) knowSelector(selector string) bool {
	if simpleSelectorRe.MatchString(selector) {
		return true
	}
	known, ok := b.selectors[selector]
	if !ok {
		root, isSelector := spParse(selector)
		known = isSelector
		if known {
			root.walk(func(n *spNode) bool {
				known = b.knowNode(n)
				return known
			})
		}
		b.selectors[selector] = known
	}
	return known
}

func (b *browserSupport) knowNode(n *spNode) bool {
	known := true
	switch n.kind {
	case spPseudo:
		if feature := b.Pseudos[n.value]; feature != "" {
			return b.supports(feature)
		}
		return vendorRe.MatchString(n.value)
	case spCombinator:
		if strings.Contains(n.value, "~") {
			known = b.supports("css-sel3")
		}
		if strings.ContainsAny(n.value, ">+") {
			known = b.supports("css-sel2")
		}
	case spAttribute:
		switch n.attr.operator {
		case "", "=", "~=", "|=":
			if n.attr.operator == "" || n.value != "" {
				known = b.supports("css-sel2")
			}
		case "^=", "$=", "*=":
			if n.value != "" {
				known = b.supports("css-sel3")
			}
		}
		if n.attr.insensitive {
			known = b.supports("css-case-insensitive")
		}
	}
	return known
}

// splitProp splits a property such as border-top-width into the first word and
// the others. A custom property has no first word.
func splitProp(prop string) (base string, rest []string) {
	words := strings.Split(prop, "-")
	switch {
	case strings.HasPrefix(prop, "--"):
		return "", []string{prop}
	case !strings.HasPrefix(prop, "-"):
		return words[0], words[1:]
	case len(words) < 3:
		return "", nil
	}
	return words[2], words[3:]
}

// canConflict reports whether two properties may set the same thing, so that
// their order matters.
func canConflict(a, b string) bool {
	if a == b {
		return true
	}
	baseA, restA := splitProp(a)
	baseB, restB := splitProp(b)
	switch {
	case baseA == "" && baseB == "":
		return true
	case baseA != baseB && baseA != "place" && baseB != "place":
		return false
	case len(restA) != len(restB):
		return true
	case baseA == "border" && slices.ContainsFunc(slices.Concat(restA, restB), func(word string) bool {
		return word == "image" || word == "width" || word == "color" || word == "style"
	}):
		return true
	}
	return slices.Equal(restA, restB)
}

// conflicts are the declarations in the list that can conflict with d.
func conflicts(list []*Node, d *Node) (found []*Node) {
	for _, o := range list {
		if canConflict(o.Prop, d.Prop) {
			found = append(found, o)
		}
	}
	return found
}

func (m *cssnano) mergePartly(first, second *Node) *Node {
	shared := sharedDecls(first, second)
	if len(shared) == 0 {
		return second
	}

	// The second rule may have more in common with the one after it.
	next := second.nextNode()
	if next == nil {
		if parent := second.Parent.nextNode(); parent != nil && len(parent.Nodes) > 0 {
			next = parent.Nodes[0]
		}
	}
	if next != nil && next.Type == RuleNode && m.canMerge(second, next, m.projectSupport) {
		if more := sharedDecls(second, next); len(more) > len(shared) {
			putBehind(second, next)
			first, second, shared = second, next, more
		}
	}

	// What comes after a declaration in the first rule and can override it
	// has to move with it.
	decls, all := declsOf(first), shared
	shared = nil
	for i, d := range all {
		later := conflicts(decls[indexOfDecl(decls, d)+1:], d)
		if len(later) == 0 || slices.EqualFunc(later, conflicts(all[i+1:], d), sameDecl) {
			shared = append(shared, d)
		}
	}
	// Nor can one before it in the second rule stay there.
	decls, all = declsOf(second), shared
	shared = nil
	for _, d := range all {
		i := slices.IndexFunc(decls, func(o *Node) bool { return canConflict(o.Prop, d.Prop) })
		if i < 0 || !sameDecl(decls[i], d) {
			continue
		}
		prop := strings.ToLower(d.Prop)
		if prop != "direction" && prop != "unicode-bidi" && slices.ContainsFunc(decls, func(o *Node) bool { return strings.ToLower(o.Prop) == "all" }) {
			continue
		}
		decls = slices.Delete(decls, i, i+1)
		shared = append(shared, d)
	}
	if len(shared) == 0 {
		return second
	}

	both := second.Clone()
	both.Selector, both.Nodes = first.Selector+","+second.Selector, nil
	second.Parent.InsertBefore(second, both)
	newFirst, newSecond := first.Clone(), second.Clone()
	stay := map[*Node]*Node{}
	newFirst.eachDecl(func(d *Node) {
		if indexOfDecl(shared, d) < 0 {
			return
		}
		if d.orphan { // PostCSS leaves it where it is, so that it is in both rules
			stay[d] = d.Clone()
			d.orphan = false
			d = stay[d]
		}
		both.Append(d)
	})
	newSecond.eachDecl(func(d *Node) {
		if indexOfDecl(shared, d) >= 0 {
			d.Remove()
		}
	})
	size := func(rules ...*Node) (n int) {
		for _, rule := range rules {
			if len(rule.Nodes) > 0 {
				n += utf16Len(rule.String())
			}
		}
		return n
	}
	for d, moved := range stay { // which has the space of the one in the new rule
		d.Before, d.BeforeSet = (&stringifier{}).rawStr(moved, "before", ""), true
	}
	merged := size(newFirst, both, newSecond)
	for d, moved := range stay {
		d.Before, d.BeforeSet = moved.Before, moved.BeforeSet
	}
	if merged >= size(first, second) {
		both.Remove()
		return second
	}
	first.replaceWith(newFirst)
	second.replaceWith(newSecond)
	for _, rule := range []*Node{newFirst, both, newSecond} {
		if len(rule.Nodes) == 0 {
			rule.Remove()
		}
	}
	if newSecond.Parent == nil {
		return both
	}
	return newSecond
}

// nextNode is the node after n in the same block.
func (n *Node) nextNode() *Node {
	parent := n.Up()
	if parent == nil {
		return nil
	}
	if i := parent.Index(n) + 1; i < len(parent.Nodes) {
		return parent.Nodes[i]
	}
	return nil
}

func (n *Node) replaceWith(by *Node) {
	n.Parent.InsertBefore(n, by)
	n.Remove()
}
