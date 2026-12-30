package tailwind

// Ports of tailwindcss 3 (MIT) src/lib/partitionApplyAtRules.js,
// src/lib/expandApplyAtRules.js, src/lib/substituteScreenAtRules.js and
// src/util/applyImportantSelector.js.

import (
	"fmt"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// BuildError is an error Tailwind would throw while processing the CSS.
type BuildError struct {
	Msg string
	// Catchable is set for what Tailwind itself throws in a function for plugins. A plugin
	// in JavaScript can catch that.
	Catchable bool
	reason    string // Msg without the place it begins with
	at        *Node  // that place
}

func (e *BuildError) Error() string { return e.Msg }

// Place splits the message into the reason and where that is in the input
// stylesheet ([Node.SourceOffset]), which is 0 for the stylesheet as a whole. offset is
// -1 if it isn't there, and reason the whole message.
func (e *BuildError) Place() (reason string, offset int) {
	if e.at != nil {
		if offset = e.at.SourceOffset(); offset >= 0 {
			return e.reason, offset
		}
		if e.at.comesFromRoot() {
			return e.reason, 0
		}
	}
	return e.Msg, -1
}

func fail(format string, a ...any) { panic(&BuildError{Msg: fmt.Sprintf(format, a...)}) }

// throws runs fn and reports whether it failed, as Tailwind does where it has a
// catch that leaves a class out.
func throws(fn func()) (threw bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, threw = r.(*BuildError); !threw {
				panic(r)
			}
		}
	}()
	fn()
	return false
}

// readSelector runs fn, which reads the selector of n. If that has a mistake and n
// is in a stylesheet, the error says where, which Tailwind doesn't.
func (n *Node) readSelector(fn func()) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(*BuildError); ok && e.at == nil && (n.src != nil || n.from != nil) {
				n.fail("%s", e.Msg)
			}
			panic(r)
		}
	}()
	fn()
}

// partitionApplyRules splits rules that mix @apply with other nodes so each
// @apply sits alone in a copy of its rule.
func partitionApplyRules(root *Node) {
	var parents []*Node
	seen := map[*Node]bool{}
	root.WalkAtRules(func(n *Node) {
		if n.Name == "apply" && n.Parent != nil && !seen[n.Parent] {
			seen[n.Parent] = true
			parents = append(parents, n.Parent)
		}
	})
	for _, rule := range parents {
		if rule.Parent == nil {
			continue
		}
		var groups [][]*Node
		var last []*Node
		for _, n := range rule.Nodes {
			if n.Type == AtRuleNode && n.Name == "apply" {
				if len(last) > 0 {
					groups = append(groups, last)
					last = nil
				}
				groups = append(groups, []*Node{n})
			} else {
				last = append(last, n)
			}
		}
		if len(last) > 0 {
			groups = append(groups, last)
		}
		if len(groups) == 1 {
			continue
		}
		for gi := len(groups) - 1; gi >= 0; gi-- {
			clone := shallowCloneNode(rule)
			for _, n := range groups[gi] {
				if n.Parent != nil {
					n.Parent.RemoveChild(n)
				}
			}
			clone.Append(groups[gi]...)
			rule.Parent.InsertAfter(rule, clone)
		}
		rule.Remove()
	}
}

func shallowCloneNode(n *Node) *Node {
	kids := n.Nodes
	n.Nodes = nil
	c := n.Clone()
	n.Nodes = kids
	return c
}

type applyEntry struct {
	sort      ruleOffset
	important bool
	node      *Node
}

// extractClasses returns the classes in a node's rule selectors, flat and
// grouped by the selector that directly contains them.
func extractClasses(node *Node) ([]string, [][]string) {
	var order []string
	groups := map[string][]string{}
	has := map[string]map[string]bool{}
	visit := func(r *Node) {
		r.readSelector(func() {
			parseSelector(r.Selector).walk(func(n *selNode) bool {
				if n.kind != selClass {
					return true
				}
				key := n.parent.String()
				if _, ok := groups[key]; !ok {
					order = append(order, key)
					groups[key] = nil
					has[key] = map[string]bool{}
				}
				if !has[key][n.value] {
					has[key][n.value] = true
					groups[key] = append(groups[key], n.value)
				}
				return true
			})
		})
	}
	if node.Type == RuleNode {
		visit(node)
	}
	node.WalkRules(visit)
	var flat []string
	var gs [][]string
	for _, k := range order {
		gs = append(gs, groups[k])
		flat = append(flat, groups[k]...)
	}
	return flat, gs
}

func extractBaseCandidates(cands []string, sep string) []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range cands {
		parts := strings.Split(c, sep)
		b := parts[len(parts)-1]
		if !seen[b] {
			seen[b] = true
			out = append(out, b)
		}
	}
	return out
}

func hasLayer(n *Node) bool {
	for p := n; p != nil; p = p.Parent {
		if p.tw != nil && p.tw.Layer != "" {
			return true
		}
	}
	return false
}

// nestedClone wraps the rule in copies of its ancestors, without its siblings.
// The rule is no copy, as in Tailwind: @apply changes it, if it has some in
// nested rules, and those who apply it later get it that way.
// In Tailwind the at-rules inside another one get no parent there, so postcss
// works out the spacing inside them without the rest of the sheet.
func nestedClone(rule *Node) *Node {
	node := rule
	for p := rule.Parent; p != nil && p.Type != RootNode; p = p.Parent {
		c := shallowCloneNode(p)
		if node == rule {
			c.Nodes = []*Node{rule} // whose parent stays p
		} else {
			c.Append(node)
			node.orphan = node.Type == AtRuleNode
		}
		node = c
	}
	return node
}

var applySplitRe = lazyregexp.New(jsRe(`\s+`))

func extractApplyCandidates(params string) ([]string, bool) {
	c := strings.FieldsFunc(params, isJSSpaceRune)
	if params == "" || jsTrim(params) != params {
		c = applySplitRe.Split(params, -1) // with empty texts at the ends
	}
	if len(c) > 0 && c[len(c)-1] == "!important" {
		return c[:len(c)-1], true
	}
	return c, false
}

func (c *Context) expandApply(root *Node) {
	var local map[string][]applyEntry
	localCache := func() map[string][]applyEntry {
		if local != nil {
			return local
		}
		local = map[string][]applyEntry{}
		root.WalkRules(func(rule *Node) {
			if hasLayer(rule) {
				return
			}
			container := nestedClone(rule)
			sort := c.offs.create("user")
			classes, _ := extractClasses(rule)
			for _, cl := range classes {
				local[cl] = append(local[cl], applyEntry{sort: sort, node: container})
			}
		})
		return local
	}
	c.processApply(root, localCache, map[*Node]*applyStep{})
}

// applyStep is one @apply on the way to a rule that expandApply inserted.
type applyStep struct {
	node *Node // the applied rule
	up   *applyStep
}

// times is how often node was applied on the way to the rule.
func (s *applyStep) times(node *Node) int {
	n := 0
	for ; s != nil; s = s.up {
		if s.node == node {
			n++
		}
	}
	return n
}

func (c *Context) applyCacheFor(cand string) ([]applyEntry, bool) {
	if c.applyClassCache == nil {
		c.applyClassCache = map[string][]applyEntry{}
	}
	if e, ok := c.applyClassCache[cand]; ok {
		return e, true
	}
	if c.notClassCache[cand] {
		return nil, false
	}
	var matches []*match
	if m, ok := c.classMatches[cand]; ok {
		matches = m
	} else {
		matches = c.matchesOf(cand)
		if len(matches) == 0 {
			c.notClassCache[cand] = true
			return nil, false
		}
	}
	var entries []applyEntry
	for _, m := range matches {
		entries = append(entries, applyEntry{sort: m.sort, important: m.important, node: m.node.Clone()})
	}
	c.applyClassCache[cand] = entries
	return entries, true
}

// processApply expands the @apply rules of root, and then those of the rules it
// inserted. steps has the way to each of these.
func (c *Context) processApply(root *Node, localCache func() map[string][]applyEntry, steps map[*Node]*applyStep) {
	var applies []*Node
	root.WalkAtRules(func(n *Node) {
		if n.Name == "apply" {
			applies = append(applies, n)
		}
	})
	if len(applies) == 0 {
		return
	}
	lookup := func(cand string) ([]applyEntry, bool) {
		l, lok := localCache()[cand]
		g, gok := c.applyCacheFor(cand)
		return append(append([]applyEntry{}, l...), g...), lok || gok
	}
	type applyCand struct {
		cand      string
		important bool
		rules     []applyEntry
	}
	var parentOrder []*Node
	perParent := map[*Node][]applyCand{}
	lastApply := map[*Node]*Node{}
	for _, apply := range applies {
		parent := apply.Parent
		lastApply[parent] = apply
		if _, ok := perParent[parent]; !ok {
			parentOrder = append(parentOrder, parent)
			perParent[parent] = nil
		}
		cands, important := extractApplyCandidates(apply.Params)
		if parent.Type == AtRuleNode {
			if parent.Name == "screen" {
				var withScreen []string
				for _, cd := range cands {
					withScreen = append(withScreen, parent.Params+":"+cd)
				}
				apply.fail("@apply is not supported within nested at-rules like @screen. We suggest you write this as @apply %s instead.", strings.Join(withScreen, " "))
			}
			apply.fail("@apply is not supported within nested at-rules like @%s. You can fix this by un-nesting @%s.", parent.Name, parent.Name)
		}
		for _, cd := range cands {
			if cd == c.cfg.Prefix+"group" || cd == c.cfg.Prefix+"peer" {
				apply.fail("@apply should not be used with the '%s' utility", cd)
			}
			rules, ok := lookup(cd)
			if !ok {
				apply.fail("The `%s` class does not exist. If `%s` is a custom class, make sure it is defined within a `@layer` directive.", cd, cd)
			}
			for _, r := range rules {
				if r.node.Type == AtRuleNode {
					continue
				}
				nested := false
				r.node.WalkRules(func(*Node) { nested = true })
				if nested {
					apply.fail("The `%s` class cannot be used with `@apply` because `@apply` does not currently support nested CSS.\nRewrite the selector without nesting or configure the `tailwindcss/nesting` plugin:\nhttps://tailwindcss.com/docs/using-with-preprocessors#nesting", cd)
				}
			}
			perParent[parent] = append(perParent[parent], applyCand{cd, important, rules})
		}
		if parent.Type == RootNode { // Tailwind itself crashes at it
			apply.fail("`@apply` has to be inside a rule, as in `.card { @apply flex }`")
		}
	}
	sep := c.cfg.Separator
	importantSel, _ := c.cfg.Important.(string)
	for _, parent := range parentOrder {
		apply := lastApply[parent]
		var way *applyStep
		for p := parent; p != nil && way == nil; p = p.Parent {
			way = steps[p]
		}
		var siblings []*sortedRule
		var parentClasses []string // once they are needed
		hasRead := false
		for _, ac := range perParent[parent] {
			potential := append([]string{ac.cand}, extractBaseCandidates([]string{ac.cand}, sep)...)
			for _, entry := range ac.rules {
				if !hasRead {
					parentClasses, _ = extractClasses(parent)
					hasRead = true
				}
				_, nodeGroups := extractClasses(entry.node)
				var nodeClasses []string
				for _, g := range nodeGroups {
					for _, cl := range g {
						if containsStr(potential, cl) {
							nodeClasses = append(nodeClasses, g...)
							break
						}
					}
				}
				nodeClasses = append(nodeClasses, extractBaseCandidates(nodeClasses, sep)...)
				for _, pc := range parentClasses {
					if containsStr(nodeClasses, pc) {
						entry.node.fail(circularApply, ac.cand)
					}
				}
				// Tailwind misses some circles, as their classes leave the
				// selector on the way, and never ends on them. A second time
				// around shows each class of the circle to the check above.
				if way.times(entry.node) > 1 {
					entry.node.fail(circularApply, ac.cand)
				}
				box := &Node{Type: RootNode}
				box.Append(entry.node.Clone())
				canRewrite := !(entry.node.Type == AtRuleNode && entry.node.Name == "keyframes")
				if canRewrite {
					var rules []*Node
					box.WalkRules(func(r *Node) { rules = append(rules, r) })
					for _, rule := range rules {
						cls, _ := extractClasses(rule)
						if !containsStr(cls, ac.cand) {
							rule.Remove()
							continue
						}
						isGenerated := parent.tw != nil
						parentSelector := parent.Selector
						if isGenerated && importantSel != "" && strings.HasPrefix(parent.Selector, importantSel) {
							parentSelector = parent.Selector[len(importantSel):]
						}
						if parentSelector == "" {
							parentSelector = parent.Selector
						}
						rule.Selector = replaceApplySelector(parentSelector, rule.Selector, ac.cand)
						if importantSel != "" && parentSelector != parent.Selector {
							rule.Selector = applyImportantSelector(rule.Selector, importantSel)
						}
						imp := entry.important || ac.important
						rule.WalkDecls(func(d *Node) { d.Important, d.ImportantSet = imp, true })
						ast := parseSelector(rule.Selector)
						for _, s := range ast.sels {
							movePseudos(s)
						}
						rule.Selector = ast.String()
					}
				}
				if len(box.Nodes) == 0 {
					continue
				}
				// Like JS, the node stays in its temporary root until parent.after()
				// moves it, so Root#normalize gives it the parent's before raw.
				n := box.Nodes[0]
				n.comeFrom(apply)
				steps[n] = &applyStep{node: entry.node, up: way}
				siblings = append(siblings, &sortedRule{sort: entry.sort, node: n})
			}
		}
		sorted := c.offs.sortRules(siblings)
		var nodes []*Node
		for _, s := range sorted {
			nodes = append(nodes, s.node)
		}
		if parent.Parent != nil {
			parent.Parent.InsertAfter(parent, nodes...)
		}
	}
	for _, apply := range applies {
		p := apply.Parent
		if p == nil {
			continue
		}
		if len(p.Nodes) > 1 {
			apply.Remove()
		} else {
			p.Remove()
		}
	}
	c.processApply(root, localCache, steps)
}

const circularApply = "You cannot `@apply` the `%s` utility here because it creates a circular dependency."

// replaceApplySelector puts the parent selector in place of the candidate
// class in the utility's selectors (expandApplyAtRules replaceSelector).
func replaceApplySelector(selector, utilitySelectors, candidate string) string {
	list := parseSelector(selector)
	utils := parseSelector(utilitySelectors)
	candAst := parseSelector("." + escapeClassName(candidate))
	candValue := candAst.sels[0].nodes[0].value
	var out []*selSel
	for _, sel := range list.sels {
		var replaced []*selSel
		for _, us := range utils.sels {
			us = us.clone()
			hasReplaced := false
			var visit func(s *selSel)
			visit = func(s *selSel) {
				for _, n := range append([]*selNode{}, s.nodes...) {
					if n.kind == selClass && n.value == candValue && !hasReplaced {
						var clones []*selNode
						for _, x := range sel.nodes {
							clones = append(clones, x.clone())
						}
						n.replaceWith(clones...)
						hasReplaced = true
						if s == us {
							replaced = append(replaced, us)
						} else if !containsSel(replaced, us) {
							replaced = append(replaced, us)
						}
						continue
					}
					for _, a := range n.args {
						visit(a)
					}
				}
			}
			visit(us)
		}
		for _, rs := range replaced {
			var groups [][]*selNode
			var combs []*selNode
			cur := []*selNode{}
			for _, n := range rs.nodes {
				if n.kind == selCombinator {
					groups = append(groups, cur)
					combs = append(combs, n)
					cur = []*selNode{}
				} else {
					cur = append(cur, n)
				}
			}
			groups = append(groups, cur)
			var nodes []*selNode
			for i, g := range groups {
				nodes = append(nodes, resortSelector(g)...)
				if i < len(combs) {
					nodes = append(nodes, combs[i])
				}
			}
			rs.nodes = nodes
		}
		out = append(out, replaced...)
	}
	list.sels = out
	return list.String()
}

func containsSel(list []*selSel, s *selSel) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// applyImportantSelector is util/applyImportantSelector.js.
func applyImportantSelector(selector, important string) string {
	ast := parseSelector(selector)
	for _, s := range ast.sels {
		wrap := false
		for _, n := range s.nodes {
			if n.kind == selCombinator {
				wrap = true
			}
		}
		if wrap {
			s.nodes = []*selNode{{kind: selPseudo, value: ":is", parens: true, args: []*selSel{s.clone()}}}
		}
		movePseudos(s)
	}
	return important + " " + ast.String()
}

// substituteScreenAtRules turns `@screen md` into the screen's @media query.
func (c *Context) substituteScreens(root *Node) {
	screens := normalizeScreens(c.cfg.Theme.lookup("screens"))
	root.WalkAtRules(func(n *Node) {
		if n.Name != "screen" {
			return
		}
		name := n.Params
		for _, s := range screens {
			if s.name == name {
				n.Name = "media"
				n.Params = buildMediaQuery([]*screen{s})
				return
			}
		}
		n.fail("No `%s` screen found.", name)
	})
}
