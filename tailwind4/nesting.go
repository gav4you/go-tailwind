package tailwind4

import (
	"slices"
	"strings"
)

// Port of handleNesting in ast.ts: rules are taken out of the rules around
// them, up to the first one that has declarations.

// hoistableAtRules can go around a style rule instead of inside it.
var hoistableAtRules = map[string]bool{
	"@container":       true,
	"@layer":           true,
	"@media":           true,
	"@page":            true,
	"@scope":           true,
	"@starting-style":  true,
	"@supports":        true,
	"@view-transition": true,
}

// openRule is a style rule that the walk is in, with the selectors of the rules
// around it in its own.
type openRule struct {
	selector string
	dead     bool // it can never match anything
	src      *Place
}

type openAtRule struct {
	name, params string
	node         *node
}

// isAnonymousLayer reports whether it is a `@layer` without a name. Each one is a layer of
// its own, so two that follow each other are not the same.
func (a openAtRule) isAnonymousLayer() bool { return a.name == "@layer" && a.params == "" }

type flattener struct {
	result    []*node
	utilities *[]*node // the list in the result that has the utilities, once they are there

	rules   []openRule
	atRules []openAtRule
	sources []string // who wrote the nodes the walk is in: "variant" or "user"

	// The rules that `@scope` rules hide from what is in them
	hidden map[*node][]openRule

	hasScope map[*node]bool // nodes with a `@scope` in them
	entered  map[*node]bool // nodes whose exit has nothing to do

	// The list that declarations go to, nil when a new rule must be made first
	nodes      *[]*node
	properties map[string]bool // those of the declarations in it
	duplicates map[*[]*node]bool

	selectors map[string][]*selectorNode // parsed
	parsed    int                        // how long they are

	budget *budget
	fixes
	layers map[*node]*node // for the layers without a name in result: the one in the stylesheet
}

// endOfUtilities comes after the last rule for a class name.
var endOfUtilities = context(contextValues{})

// isInAtRules reports whether a node, which is the place for the utilities, has at most
// at-rules around it that can go around a style rule. Then Tailwind makes the rules for
// new class names alone and puts them between the others (incremental.ts).
func isInAtRules(nodes []*node, place *node) bool {
	return slices.ContainsFunc(nodes, func(n *node) bool {
		switch {
		case n == place:
			return true
		case n.kind == atRuleNode && (!hoistableAtRules[n.name] || n.name == "@scope" || strings.Contains(n.params, "color-mix(")),
			n.kind == contextNode && (n.context.theme || n.context.reference || n.context.source != ""):
			return false
		}
		return (n.kind == atRuleNode || n.kind == contextNode) && isInAtRules(n.nodes, place)
	})
}

func (f fixes) flattenNesting(ast []*node, b *budget) []*node {
	return (&flattener{
		budget:     b,
		fixes:      f,
		layers:     map[*node]*node{},
		hidden:     map[*node][]openRule{},
		hasScope:   map[*node]bool{},
		entered:    map[*node]bool{},
		properties: map[string]bool{},
		duplicates: map[*[]*node]bool{},
		selectors:  map[string][]*selectorNode{},
	}).flatten(ast)
}

func (f *flattener) flatten(ast []*node) []*node {
	f.findScopes(ast)
	walk(&ast, f.enter, f.exit)
	for list := range f.duplicates {
		removeDuplicates(list)
	}
	return f.result
}

func (f *flattener) findScopes(nodes []*node) bool {
	found := false
	for _, n := range nodes {
		if f.findScopes(n.nodes) || n.kind == atRuleNode && n.name == "@scope" {
			f.hasScope[n] = true
			found = true
		}
	}
	return found
}

// removeDuplicates removes the declarations that a later one repeats.
func removeDuplicates(list *[]*node) {
	type declaration struct {
		property, value string
		important       bool
	}
	seen := map[declaration]bool{}
	kept := make([]*node, 0, len(*list))
	for _, n := range slices.Backward(*list) {
		if n.kind == declarationNode {
			d := declaration{n.property, n.value, n.important}
			if seen[d] {
				continue
			}
			seen[d] = true
		}
		kept = append(kept, n)
	}
	slices.Reverse(kept)
	*list = kept
}

func (f *flattener) parse(selector string) []*selectorNode {
	ast, ok := f.selectors[selector]
	if !ok {
		if f.parsed += len(selector); f.parsed > maxSelectorLength { // they take much more memory
			clear(f.selectors)
			f.parsed = len(selector)
		}
		ast = f.parseSelector(selector)
		f.selectors[selector] = ast
	}
	return ast
}

// dead reports whether the walk is in a rule that can never match anything.
func (f *flattener) dead() bool { return len(f.rules) > 0 && f.rules[len(f.rules)-1].dead }

func (f *flattener) enter(n *node, _ *visit[*node]) nodeAction {
	// The node needs nothing more, neither for its children nor when it ends
	done := func() nodeAction {
		f.entered[n] = true
		return nodeAction{kind: walkSkip}
	}

	switch n.kind {
	case ruleNode:
		f.nodes = nil
		if len(f.rules) == 0 {
			f.rules = append(f.rules, openRule{selector: f.outermost(n.selector), src: n.src})
		} else {
			if n.selector == "&" {
				f.entered[n] = true // the same as its children
				return nodeAction{}
			}
			r := f.nested(n.selector)
			r.src = n.src
			f.rules = append(f.rules, r)
			if f.dead() {
				return nodeAction{} // but `:is(&, .other)` in it can match
			}
		}

		// Browsers know nesting too. A rule with declarations keeps what is in
		// it, except `@scope`, which means something else there.
		if !f.hasScope[n] && slices.ContainsFunc(n.nodes, func(n *node) bool { return n.kind == declarationNode }) {
			for _, child := range n.nodes {
				f.emit(child)
			}
			return nodeAction{kind: walkSkip}
		}

	case atRuleNode:
		f.nodes = nil
		if f.dead() {
			// An empty `@layer` can set the order of the layers
			if n.name == "@layer" && len(n.nodes) == 0 {
				rules := f.rules
				f.rules = nil
				f.emit(n)
				f.rules = rules
				return done()
			}
			if len(n.nodes) == 0 || !hoistableAtRules[n.name] {
				return done()
			}
		}
		// Nothing is left of an empty `@media`, but an empty `@layer` counts
		if !hoistableAtRules[n.name] || n.name == "@layer" && len(n.nodes) == 0 {
			f.emit(n)
			return done()
		}
		params := n.params
		if n.name == "@scope" {
			var ok bool
			if params, ok = f.scope(n); !ok {
				return done()
			}
		}
		f.atRules = append(f.atRules, openAtRule{n.name, params, n})

	case declarationNode, commentNode:
		if !f.dead() {
			f.emit(n)
		}

	case contextNode:
		if n == endOfUtilities {
			f.utilities = f.current()
			f.nodes = nil
			return done()
		}
		if n.context.source != "" {
			f.sources = append(f.sources, n.context.source)
		}
	}
	return nodeAction{}
}

// current returns the list in the result that the at-rules around the walk lead to, or
// nil when there is none yet.
func (f *flattener) current() *[]*node {
	list := &f.result
	for _, a := range f.atRules {
		if len(*list) == 0 {
			return nil
		}
		l := (*list)[len(*list)-1]
		if l.kind != atRuleNode || l.name != a.name || l.params != a.params {
			return nil
		}
		list = &l.nodes
	}
	return list
}

func (f *flattener) exit(n *node, _ *visit[*node]) nodeAction {
	if f.entered[n] {
		delete(f.entered, n)
		return nodeAction{}
	}
	switch n.kind {
	case ruleNode:
		f.nodes = nil
		f.rules = f.rules[:len(f.rules)-1]
	case atRuleNode:
		f.nodes = nil
		f.atRules = f.atRules[:len(f.atRules)-1]
		if rules, ok := f.hidden[n]; ok {
			f.rules = rules
			delete(f.hidden, n)
		}
	case contextNode:
		if n.context.source != "" {
			f.sources = f.sources[:len(f.sources)-1]
		}
	}
	return nodeAction{}
}

// outermost is the selector of a rule that is not in another one: a `&` in it
// is the root of the document, or that of a `@scope`.
func (f *flattener) outermost(selector string) string {
	inScope := slices.ContainsFunc(f.atRules, func(a openAtRule) bool { return a.name == "@scope" })
	usesRoot := strings.Contains(selector, "&")
	if !usesRoot && !(inScope && hasLeadingCombinator(selector)) {
		return selector
	}
	ast := f.parseSelector(selector)
	changed := false
	if usesRoot {
		root := ":scope"
		if inScope {
			root = ":where(:scope)"
		}
		walk(&ast, func(n *selectorNode, _ *visit[*selectorNode]) selectorAction {
			if n.kind == simpleSelector && n.value == "&" {
				n.value = root
				changed = true
			}
			return selectorAction{}
		}, nil)
	}
	if inScope && prefixRelativeSelectors(ast) {
		changed = true
	}
	if !changed {
		return selector
	}
	return selectorToCSS(ast)
}

// hasLeadingCombinator reports whether one of the selectors is relative, such as
// `> .item`.
func hasLeadingCombinator(selector string) bool {
	return slices.ContainsFunc(segment(selector, ','), func(part string) bool {
		part = trimStart(part)
		return part != "" && (part[0] == '>' || part[0] == '+' || part[0] == '~')
	})
}

// prefixRelativeSelectors writes the root of the scope in front of the relative
// selectors, because Lightning CSS drops them in a `@scope`. It reports whether there
// are any.
func prefixRelativeSelectors(ast []*selectorNode) (changed bool) {
	for _, n := range ast {
		selectors := []*selectorNode{n}
		if n.kind == listSelector {
			selectors = n.nodes
		}
		for _, s := range selectors {
			if s.kind == complexSelector && len(s.nodes) > 0 && s.nodes[0].kind == combinatorSelector {
				s.nodes = append([]*selectorNode{{value: ":where(:scope)"}}, s.nodes...)
				changed = true
			}
		}
	}
	return changed
}

// nested combines the selector of a rule with that of the rule around it, and
// leaves out those that can never match anything.
func (f *flattener) nested(selector string) openRule {
	parent := f.rules[len(f.rules)-1].selector
	var all, live []string
	for _, part := range segment(selector, ',') {
		part = f.nest(part, parent)
		all = append(all, part)
		if !canNeverMatch(f.parse(part)) {
			live = append(live, part)
		}
	}
	if len(live) == 0 {
		return openRule{selector: strings.Join(all, ", "), dead: true}
	}
	return openRule{selector: strings.Join(live, ", ")}
}

// scope prepares the contents of a `@scope` for being outside the rules around
// it, and returns its params. It returns false when nothing can be in scope.
//
// A variant's `@scope` goes around the rule: the utility is inside the scope.
//
//	.scoped\:flex { @scope (.from) { display: flex } }
//	@scope (.from) { .scoped\:flex { display: flex } }
//
// In any other one the scope is inside the rule, as in CSS:
//
//	.parent { @scope (.from) { color: red } }
//	@scope (.parent .from) { :where(:scope) { color: red } }
func (f *flattener) scope(n *node) (params string, ok bool) {
	wrapScopeDeclarations(n)

	params = n.params
	isVariant := len(f.sources) > 0 && f.sources[len(f.sources)-1] == "variant"
	hasParent := len(f.rules) > 0
	if !strings.Contains(params, "&") && (isVariant || !hasParent) {
		return params, true
	}

	parent := ":scope"
	if hasParent {
		parent = f.rules[len(f.rules)-1].selector
	}
	// @scope (.from) to (.to)
	//        ^^^^^^^           start, optional
	//                   ^^^^^  end
	ast := f.parseValue(params)
	start := ""
	usesParent, isEnd := false, false
	for _, part := range ast {
		if part.kind == wordValue && part.value == "to" {
			isEnd = true
			continue
		}
		if !part.isFunction("") {
			continue
		}
		selector := valueToCSS(part.nodes)
		switch {
		case !isEnd && !isVariant && hasParent:
			selectors := segment(selector, ',')
			for i, s := range selectors {
				selectors[i] = f.nest(trim(s), parent)
			}
			selector = strings.Join(selectors, ", ")
			usesParent = true
		case isEnd:
			// The end is relative to the start
			if strings.Contains(selector, "&") {
				selector = f.nest(selector, ":where(:scope)")
			}
		case strings.Contains(selector, "&"):
			selector = f.nest(selector, parent)
			usesParent = usesParent || hasParent
		}
		part.nodes = []*valueNode{word(selector)}
		if !isEnd {
			start = selector
		}
	}

	// The parent is in the start of the scope now, so the rules in it do not
	// need it any more: they could not match with it
	if usesParent {
		if f.dead() && canNeverMatch(f.parse(start)) {
			return "", false
		}
		f.hidden[n] = f.rules
		f.rules = nil
	}
	return valueToCSS(ast), true
}

// wrapScopeDeclarations puts the declarations of a `@scope` in a `&` rule,
// because Lightning CSS cannot read those that are not in a rule.
func wrapScopeDeclarations(scope *node) {
	queue := []*node{scope}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		var nodes []*node
		var group *node
		for _, child := range parent.nodes {
			switch child.kind {
			case declarationNode, commentNode:
				if group == nil {
					group = styleRule("&")
					nodes = append(nodes, group)
				}
				group.nodes = append(group.nodes, child)
				continue
			case contextNode:
				queue = append(queue, child)
			}
			group = nil
			nodes = append(nodes, child)
		}
		parent.nodes = nodes
	}
}

// emit adds a node to the result, in the rules that the walk is in.
func (f *flattener) emit(n *node) {
	if f.nodes != nil {
		if n.kind == declarationNode {
			if f.properties[n.property] {
				f.duplicates[f.nodes] = true
			}
			f.properties[n.property] = true
		}
		*f.nodes = append(*f.nodes, n)
		return
	}

	last := func(nodes []*node) *node {
		if len(nodes) == 0 {
			return &node{kind: commentNode}
		}
		return nodes[len(nodes)-1]
	}
	target := &f.result

	// Nothing is around it
	if len(f.rules) == 0 && len(f.atRules) == 0 {
		// `@layer foo;` twice is the same as once
		if l := last(*target); l.kind != atRuleNode || n.kind != atRuleNode ||
			len(l.nodes) > 0 || len(n.nodes) > 0 || l.name != n.name || l.params != n.params {
			*target = append(*target, n)
		}
		return
	}

	clear(f.properties)
	if n.kind == declarationNode {
		f.properties[n.property] = true
	}

	// Go into the at-rules that were made for the node before this one
	atRules := f.atRules
	for len(atRules) > 0 {
		l := last(*target)
		if l.kind != atRuleNode || l.name != atRules[0].name || l.params != atRules[0].params ||
			f.corrected && atRules[0].isAnonymousLayer() && f.layers[l] != atRules[0].node { // #20828
			break
		}
		// `@layer foo;` gets what is in the next `@layer foo`. After the utilities both go
		// into one that comes before them
		if i := len(*target) - 2; target == f.utilities && len(l.nodes) == 0 && i >= 0 {
			if b := (*target)[i]; b.kind == atRuleNode && len(b.nodes) > 0 && b.name == l.name && b.params == l.params {
				*target = (*target)[:i+1]
				l = b
			}
		}
		target = &l.nodes
		atRules = atRules[1:]
	}

	var root *node
	if len(f.rules) > 0 {
		r := f.rules[len(f.rules)-1]
		// And into the rule, when it is the same
		if l := last(*target); len(atRules) == 0 && l.kind == ruleNode && l.selector == r.selector {
			l.nodes = append(l.nodes, n)
			f.nodes = &l.nodes
			f.duplicates[f.nodes] = true
			return
		}
		root = f.rule(r.selector, n) // the original takes one that starts with an `@` for an at-rule
		root.src = r.src
		f.nodes = &root.nodes
	}
	for _, a := range slices.Backward(atRules) {
		if root == nil {
			root = atRule(a.name, a.params, n)
			f.nodes = &root.nodes
		} else {
			root = atRule(a.name, a.params, root)
		}
		root.src = a.node.src
		if f.corrected && a.isAnonymousLayer() {
			f.layers[root] = a.node
		}
	}
	if root != nil {
		*target = append(*target, root)
		return
	}

	// The at-rule exists already and there is no style rule. Tailwind loses the
	// declarations that come after this one, as in two `@page` rules in a row.
	*target = append(*target, n)
	f.nodes = &[]*node{n}
}

// nest combines a selector with that of the rule around it, as `:is()` does.
// Most selectors do not need the `:is()` itself.
func (f *flattener) nest(selector, parent string) string {
	parents := max(strings.Count(selector, "&"), 1)
	f.budget.spend(parsedSize * (int64(len(selector)) + int64(parents)*int64(len(parent))))

	outer := &selectorNode{kind: compoundSelector} // for a rule without a selector
	if ast := f.parse(parent); len(ast) > 0 {
		outer = ast[0]
	}
	isList := outer.kind == listSelector

	if strings.Contains(selector, "&") {
		ast := f.parseSelector(selector)
		changed := false
		types := typesAfter{}
		walk(&ast, func(n *selectorNode, at *visit[*selectorNode]) selectorAction {
			if n.kind == simpleSelector && n.value == "&" {
				changed = true
				if !isList && isPlainNesting(outer, at, types) {
					n.value = parent
				} else {
					n.value = ":is(" + parent + ")"
				}
			}
			return selectorAction{}
		}, func(n *selectorNode, at *visit[*selectorNode]) selectorAction {
			// `*:hover` is `:hover`, but the `*` in `*|a` is a namespace. Where a `&` was there
			// is all of the parent now, such as `* > .a`. Without that, `&.b` would match in more
			// places: #20835
			if at.index() == 0 && at.parent != nil && at.parent.kind == compoundSelector &&
				n.isUniversal() && (n.value == "*" || !f.corrected) {
				if after := at.after(); len(after) > 0 && !after[0].startsWith('|') {
					return selectorAction{kind: walkReplaceSkip}
				}
			}
			return selectorAction{}
		})
		if changed {
			return selectorToCSS(ast)
		}
	}

	if isList {
		parent = ":is(" + parent + ")"
	}
	return parent + " " + selector
}

// typesAfter is how many nodes come after the last type or `*` in the compound
// selectors that were looked at. To look for it at each `&` takes the square of their
// number.
type typesAfter map[*selectorNode]int

// has reports whether a type or a `*` comes after a node in its compound selector.
func (t typesAfter) has(at *visit[*selectorNode]) bool {
	after, ok := t[at.parent]
	if !ok {
		nodes := at.parent.nodes
		for after < len(nodes) {
			if n := nodes[len(nodes)-1-after]; n.isUniversal() || n.isType() {
				break
			}
			after++
		}
		t[at.parent] = after
	}
	return len(at.after()) > after
}

// isPlainNesting reports whether the selector of the rule around it can take
// the place of a `&` without `:is()`.
func isPlainNesting(outer *selectorNode, at *visit[*selectorNode], types typesAfter) bool {
	if at.parent == nil {
		return false
	}
	isComplex := outer.kind == complexSelector
	switch at.parent.kind {
	// `& .a` is the same as `.x > .y .a`, but `.a &` is not `.a .x > .y`: the
	// .a can be between the two
	case complexSelector:
		return at.index() == 0 || !isComplex

	case compoundSelector:
		// The same for `.a &:hover`
		if path := at.path(); isComplex && len(path) > 1 {
			if parent := path[len(path)-2]; parent.kind == complexSelector && parent.nodes[0] != at.parent {
				return false
			}
		}
		// `&div` is not valid, and should not become so
		if types.has(at) {
			return false
		}
		return at.index() == 0 || !isComplex && !outer.isUniversal() && !outer.isType()

	case functionSelector:
		return true
	}
	return false
}

// canNeverMatch reports whether all selectors have a combinator after a
// pseudo-element, which has no elements in it: `.a::before > .b`.
func canNeverMatch(ast []*selectorNode) bool {
	return len(ast) > 0 && !slices.ContainsFunc(ast, func(n *selectorNode) bool { return !n.isDead() })
}

func (n *selectorNode) isDead() bool {
	switch n.kind {
	case listSelector:
		return !slices.ContainsFunc(n.nodes, func(n *selectorNode) bool { return !n.isDead() })

	case complexSelector:
		for i, child := range n.nodes {
			if child.kind != combinatorSelector {
				if child.isDead() {
					return true
				}
				continue
			}
			if i == 0 {
				continue
			}
			previous := n.nodes[i-1]
			if previous.isStandardPseudoElement() ||
				previous.kind == compoundSelector && slices.ContainsFunc(previous.nodes, (*selectorNode).isStandardPseudoElement) {
				return true
			}
		}

	case compoundSelector:
		return slices.ContainsFunc(n.nodes, (*selectorNode).isDead)

	// These ignore the selectors that cannot match
	case functionSelector:
		return (n.value == ":is" || n.value == ":where") && canNeverMatch(n.nodes)
	}
	return false
}

// isStandardPseudoElement leaves out names such as `::ng-deep`, which other
// tools replace.
func (n *selectorNode) isStandardPseudoElement() bool {
	if !n.isPseudoElement() {
		return false
	}
	name, ok := strings.CutPrefix(asciiLower(n.value), "::")
	return !ok || strings.HasPrefix(name, "-") || standardPseudoElements[name]
}

var standardPseudoElements = map[string]bool{
	"after":                          true,
	"backdrop":                       true,
	"before":                         true,
	"checkmark":                      true,
	"column":                         true,
	"cue":                            true,
	"cue-region":                     true,
	"details-content":                true,
	"file-selector-button":           true,
	"first-letter":                   true,
	"first-line":                     true,
	"grammar-error":                  true,
	"highlight":                      true,
	"marker":                         true,
	"part":                           true,
	"picker":                         true,
	"picker-icon":                    true,
	"placeholder":                    true,
	"scroll-button":                  true,
	"scroll-marker":                  true,
	"scroll-marker-group":            true,
	"search-text":                    true,
	"selection":                      true,
	"slotted":                        true,
	"spelling-error":                 true,
	"target-text":                    true,
	"view-transition":                true,
	"view-transition-group":          true,
	"view-transition-group-children": true,
	"view-transition-image-pair":     true,
	"view-transition-new":            true,
	"view-transition-old":            true,
}
