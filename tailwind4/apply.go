package tailwind4

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Port of apply.ts: `@apply` puts the contents of utilities in a rule.

// applier finds out in what order to replace the `@apply` rules: a utility that
// others apply has to be complete before them.
type applier struct {
	ds       *designSystem
	mistakes *mistakes

	parents     orderedMap[*node, *utilityNames] // the nodes with an `@apply` in them, and what they apply
	definitions map[string][]*node               // the `@utility` rules, by name
	state       map[*node]applierState           // of the parents while they are sorted
	sorted      []*node
}

type utilityNames = orderedMap[string, struct{}]

type applierState uint8

const (
	applierBusy applierState = iota + 1
	applierDone
)

// substituteApply replaces every `@apply` in a tree. It reports whether there
// was any.
func (ds *designSystem) substituteApply(ast *[]*node, m *mistakes) bool {
	a := applier{
		ds:          ds,
		mistakes:    m,
		definitions: map[string][]*node{},
		state:       map[*node]applierState{},
	}
	root := styleRule("&", *ast...) // so that every `@apply` has a parent
	found := a.collect(root)
	for parent := range a.parents.all() {
		if !m.try(func() { a.visit(parent, nil) }) {
			a.breakCircles()
		}
	}
	changed := changedLists[*node]{}
	for _, parent := range a.sorted {
		walkShared(&parent.nodes, changed, func(n *node, _ *visit[*node]) nodeAction {
			if n.kind != atRuleNode || n.name != "@apply" {
				return nodeAction{}
			}
			return ds.apply(n, m)
		}, nil)
	}
	*ast = root.nodes
	return found
}

func isApply(n *node) bool { return n.kind == atRuleNode && n.name == "@apply" }

func utilityName(utility *node) string { return strings.TrimSuffix(utility.params, "-*") }

// addParent notes that a node has an `@apply` in it, and returns what it applies.
func (a *applier) addParent(n *node) *utilityNames {
	names, ok := a.parents.get(n)
	if !ok {
		names = &utilityNames{}
		a.parents.set(n, names)
	}
	return names
}

// collect finds the `@apply` and `@utility` rules, and what depends on what.
func (a *applier) collect(root *node) (found bool) {
	ast := []*node{root}
	walk(&ast, func(n *node, at *visit[*node]) nodeAction {
		if n.kind != atRuleNode {
			return nodeAction{}
		}
		switch n.name {
		case "@keyframes":
			walk(&n.nodes, func(child *node, _ *visit[*node]) nodeAction {
				if isApply(child) {
					defer a.mistakes.note()
					defer locate(child.src)
					throw("You cannot use `@apply` inside `@keyframes`.")
				}
				return nodeAction{}
			}, nil)
			return nodeAction{kind: walkSkip}

		case "@utility":
			name := utilityName(n)
			a.definitions[name] = append(a.definitions[name], n)
			walk(&n.nodes, func(child *node, _ *visit[*node]) nodeAction {
				if isApply(child) {
					names := a.addParent(n)
					for _, name := range a.utilitiesIn(child) {
						names.set(name, struct{}{})
					}
				}
				return nodeAction{}
			}, nil)

		case "@apply":
			found = true
			a.addParent(at.parent)
			utilities, path := a.utilitiesIn(n), at.path()
			a.ds.budget.spend(int64(len(path) * len(utilities)))
			for _, parent := range path {
				if names, ok := a.parents.get(parent); ok {
					for _, name := range utilities {
						names.set(name, struct{}{})
					}
				}
			}
		}
		return nodeAction{}
	}, nil)
	return found
}

// utilitiesIn lists the names of the utilities that an `@apply` uses.
func (a *applier) utilitiesIn(apply *node) []string {
	var names []string
	for _, class := range applyParts(apply.params) {
		for _, c := range a.ds.parse(class) {
			if c.kind != arbitraryCandidate {
				names = append(names, c.root)
			}
		}
	}
	return names
}

// visit adds a node to the sorted ones, after the utilities that it applies.
func (a *applier) visit(n *node, path []*node) {
	switch a.state[n] {
	case applierDone:
		return
	case applierBusy:
		a.throwCircular(n, path)
	}
	if len(path) > maxChain {
		defer locate(n.src)
		throw("More than %d utilities apply each other in a row", maxChain)
	}
	a.state[n] = applierBusy
	path = append(path, n)
	if names, ok := a.parents.get(n); ok {
		for name := range names.all() {
			for _, utility := range a.definitions[name] {
				a.visit(utility, path)
			}
		}
	}
	a.state[n] = applierDone
	a.sorted = append(a.sorted, n)
}

// breakCircles makes comments of the `@apply` rules in the nodes that a mistake has ended a visit in.
func (a *applier) breakCircles() {
	for n, state := range a.state {
		if state != applierBusy {
			continue
		}
		a.state[n] = applierDone
		walk(&n.nodes, func(child *node, _ *visit[*node]) nodeAction {
			if isApply(child) {
				return nodeAction{kind: walkReplaceSkip, nodes: []*node{asComment("@apply " + child.params)}}
			}
			return nodeAction{}
		}, nil)
	}
}

func (a *applier) throwCircular(n *node, path []*node) {
	next := path[(slices.Index(path, n)+1)%len(path)]
	isUtility := func(n *node) bool { return n.kind == atRuleNode && n.name == "@utility" }
	if isUtility(n) && isUtility(next) {
		walk(&n.nodes, func(child *node, _ *visit[*node]) nodeAction {
			if isApply(child) {
				for _, class := range applyParts(child.params) {
					for _, c := range a.ds.parse(class) {
						if c.kind != arbitraryCandidate && c.root == utilityName(next) {
							defer locate(child.src.word(class))
							throw("You cannot `@apply` the `%s` utility here because it creates a circular dependency.", class)
						}
					}
				}
			}
			return nodeAction{}
		}, nil)
	}
	defer locate(n.src)
	throw("Circular dependency detected:\n\n%s\nRelies on:\n\n%s", toCSS([]*node{n}), toCSS([]*node{next}))
}

// apply returns the nodes that replace an `@apply`.
func (ds *designSystem) apply(n *node, m *mistakes) nodeAction {
	defer m.note()
	defer locate(n.src)
	var classes, mixins []string
	for _, name := range applyParts(n.params) {
		if strings.HasPrefix(name, "--") {
			mixins = append(mixins, name)
		} else {
			classes = append(classes, name)
		}
	}
	switch {
	// `@apply --mixin` is CSS: https://drafts.csswg.org/css-mixins-1/#apply-rule
	case len(classes) == 0 && len(mixins) > 0:
		return nodeAction{kind: walkSkip}
	case len(mixins) > 0:
		throw("You cannot use `@apply` with both mixins and utilities. Please move `@apply %s` into a separate rule.", strings.Join(mixins, " "))
	case len(n.nodes) > 0 && len(classes) > 0:
		throw("The rule `@apply %s` must not have a body.", strings.Join(classes, " "))
	}
	// If several classes are unknown, the message names the first one. The original has
	// them as the keys of an object, where numbers come before all others.
	slices.SortStableFunc(classes, func(a, z string) int { return cmp.Compare(keyOrder(a), keyOrder(z)) })

	places := classPlaces(n)
	var nodes []*node
	var unknown []string // after a mistake
	for _, r := range ds.compileCandidates(classes, false, func(class string) {
		if m == nil || m.first == nil { // nobody asks what is wrong with a second one
			m.try(func() {
				defer locate(n.src.word(class))
				ds.throwCannotApply(class)
			})
		}
		unknown = append(unknown, class)
	}) {
		rule := ds.budget.clone([]*node{r.node})[0]
		setSource([]*node{rule}, places[r.class])
		if rule.kind == ruleNode {
			nodes = append(nodes, rule.nodes...)
		} else {
			nodes = append(nodes, rule)
		}
	}
	if len(unknown) > 0 {
		nodes = append(nodes, asComment("@apply "+strings.Join(unknown, " ")))
	}
	return nodeAction{kind: walkReplace, nodes: nodes}
}

// asComment returns the comment that takes the place of an `@apply` or a declaration with a mistake.
// So a class that has nothing else is still one.
func asComment(css string) *node {
	return comment(" " + strings.ReplaceAll(css, "*/", "* /") + " ")
}

// keyOrder is the place that a key has in a JavaScript object: a number for one that is
// an index of a list, and else math.MaxUint64, which means after these.
func keyOrder(key string) uint64 {
	if key == "" || key[0] < '0' || key[0] > '9' {
		return math.MaxUint64
	}
	n, err := strconv.ParseUint(key, 10, 32)
	if err != nil || n == math.MaxUint32 || key[0] == '0' && key != "0" {
		return math.MaxUint64
	}
	return n
}

// classPlaces returns the places of the class names in an `@apply` rule: that of the
// last one, when a name is there twice. It is nil when nobody asks for places.
func classPlaces(apply *node) map[string]*Place {
	if apply.src == nil {
		return nil
	}
	places := map[string]*Place{}
	rest, start := apply.params, apply.src.Start+len("@apply ")
	for rest != "" {
		end := strings.IndexFunc(rest, isJSSpace)
		switch end {
		case -1:
			end = len(rest)
		case 0: // the space itself
			_, end = utf8.DecodeRuneInString(rest)
		}
		p := &Place{apply.src.File, start, start + utf16Len(rest[:end])}
		places[rest[:end]] = p
		rest, start = rest[end:], p.End
	}
	return places
}

// throwCannotApply explains why a class name cannot be used with `@apply`.
func (ds *designSystem) throwCannotApply(class string) {
	if prefix := ds.theme.prefix; prefix != "" && !strings.HasPrefix(class, prefix) {
		throw("Cannot apply unprefixed utility class `%s`. Did you mean `%s:%s`?", class, prefix, class)
	}
	if ds.invalid[class] {
		throw("Cannot apply utility class `%s` because it has been explicitly disabled: https://tailwindcss.com/docs/detecting-classes-in-source-files#explicitly-excluding-classes", class)
	}

	if _, name, ok := ds.readVariants(class); ok {
		if i := ds.utilities.leavesOut(strings.Trim(name, "!")); i > 0 {
			throw("Cannot apply utility class `%s` because `%s: initial` in the theme leaves it out.", class, utilityNamespace+ds.utilities.leftOut[i-1])
		}
	}

	if parts := segment(class, ':'); len(parts) > 1 && ds.isValidClass(parts[len(parts)-1]) {
		var unknown []string
		for _, variant := range parts[:len(parts)-1] {
			if !ds.isValidClass(variant + ":[--tw-variant-check:1]") {
				unknown = append(unknown, "`"+variant+"`")
			}
		}
		switch n := len(unknown); {
		case n == 1:
			throw("Cannot apply utility class `%s` because the %s variant does not exist.", class, unknown[0])
		case n == 2:
			throw("Cannot apply utility class `%s` because the %s and %s variants do not exist.", class, unknown[0], unknown[1])
		case n > 2:
			throw("Cannot apply utility class `%s` because the %s, and %s variants do not exist.",
				class, strings.Join(unknown[:n-1], ", "), unknown[n-1])
		}
	}

	if ds.theme.values.len() == 0 {
		throw("Cannot apply unknown utility class `%s`. Are you using CSS modules or similar and missing `@reference`? https://tailwindcss.com/docs/functions-and-directives#reference-directive", class)
	}
	throw("Cannot apply unknown utility class `%s`", class)
}

// isValidClass reports whether a class name makes any CSS.
func (ds *designSystem) isValidClass(class string) bool {
	valid := true
	var nodes []*node
	for _, r := range ds.compileCandidates([]string{class}, true, func(string) { valid = false }) {
		nodes = append(nodes, r.node)
	}
	return valid && len(ds.optimizeAST(nodes, nil, 0, ds.budget)) > 0
}

// applyParts lists what an `@apply` has: utilities, and mixins such as
// `--card(red, 2rem)`, which keep the spaces in their arguments.
func applyParts(params string) (parts []string) {
	params = strings.Map(func(r rune) rune {
		if isJSSpace(r) {
			return ' '
		}
		return r
	}, params)
	for _, part := range segment(params, ' ') {
		if strings.HasPrefix(part, "--") {
			parts = append(parts, part)
			continue
		}
		parts = append(parts, strings.FieldsFunc(part, isJSSpace)...)
	}
	return parts
}
