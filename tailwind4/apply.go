package tailwind4

import (
	"slices"
	"strings"
)

// Port of apply.ts: `@apply` puts the contents of utilities in a rule.

// applier finds out in what order to replace the `@apply` rules: a utility that
// others apply has to be complete before them.
type applier struct {
	ds *designSystem

	parents      []*node                // the nodes with an `@apply` in them
	dependencies map[*node][]string     // the utilities that a parent applies
	definitions  map[string][]*node     // the `@utility` rules, by name
	state        map[*node]applierState // of the parents while they are sorted
	sorted       []*node
}

type applierState uint8

const (
	applierBusy applierState = iota + 1
	applierDone
)

// substituteApply replaces every `@apply` in a tree. It reports whether there
// was any.
func (ds *designSystem) substituteApply(ast *[]*node) bool {
	a := applier{
		ds:           ds,
		dependencies: map[*node][]string{},
		definitions:  map[string][]*node{},
		state:        map[*node]applierState{},
	}
	root := styleRule("&", *ast...) // so that every `@apply` has a parent
	found := a.collect(root)
	for _, parent := range slices.Clone(a.parents) {
		a.visit(parent, nil)
	}
	for _, parent := range a.sorted {
		walk(&parent.nodes, func(n *node, _ *visit[*node]) nodeAction {
			if n.kind != atRuleNode || n.name != "@apply" {
				return nodeAction{}
			}
			return ds.apply(n)
		}, nil)
	}
	*ast = root.nodes
	return found
}

func isApply(n *node) bool { return n.kind == atRuleNode && n.name == "@apply" }

func utilityName(utility *node) string { return strings.TrimSuffix(utility.params, "-*") }

func (a *applier) addParent(n *node) {
	if !slices.Contains(a.parents, n) {
		a.parents = append(a.parents, n)
	}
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
					a.addParent(n)
					a.dependencies[n] = append(a.dependencies[n], a.utilitiesIn(child)...)
				}
				return nodeAction{}
			}, nil)

		case "@apply":
			found = true
			a.addParent(at.parent)
			utilities := a.utilitiesIn(n)
			for _, parent := range at.path() {
				if slices.Contains(a.parents, parent) {
					a.dependencies[parent] = append(a.dependencies[parent], utilities...)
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
	for _, class := range splitSpace(apply.params) {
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
	a.state[n] = applierBusy
	path = append(path, n)
	for _, name := range a.dependencies[n] {
		for _, utility := range a.definitions[name] {
			a.visit(utility, path)
		}
	}
	a.state[n] = applierDone
	a.sorted = append(a.sorted, n)
}

func (a *applier) throwCircular(n *node, path []*node) {
	next := path[(slices.Index(path, n)+1)%len(path)]
	isUtility := func(n *node) bool { return n.kind == atRuleNode && n.name == "@utility" }
	if isUtility(n) && isUtility(next) {
		walk(&n.nodes, func(child *node, _ *visit[*node]) nodeAction {
			if isApply(child) {
				for _, class := range splitSpace(child.params) {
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
func (ds *designSystem) apply(n *node) nodeAction {
	defer locate(n.src)
	var classes, mixins []string
	for _, name := range splitSpace(n.params) {
		if strings.HasPrefix(name, "--") {
			mixins = append(mixins, name)
		} else {
			classes = append(classes, name)
		}
	}
	switch {
	// `@apply --mixin` is CSS: https://drafts.csswg.org/css-mixins-1/#apply-rule
	case len(classes) == 0:
		return nodeAction{kind: walkSkip}
	case len(mixins) > 0:
		throw("You cannot use `@apply` with both mixins and utilities. Please move `@apply %s` into a separate rule.", strings.Join(mixins, " "))
	case len(n.nodes) > 0:
		throw("The rule `@apply %s` must not have a body.", strings.Join(classes, " "))
	}

	var nodes []*node
	for _, r := range ds.compileCandidates(classes, false, func(class string) {
		defer locate(n.src.word(class))
		ds.throwCannotApply(class)
	}) {
		rule := r.node.clone()
		setSource([]*node{rule}, classSource(n, r.class))
		if rule.kind == ruleNode {
			nodes = append(nodes, rule.nodes...)
		} else {
			nodes = append(nodes, rule)
		}
	}
	return nodeAction{kind: walkReplace, nodes: nodes}
}

// classSource returns the place of a class name in an `@apply` rule: that of the
// last one, when the name is there twice.
func classSource(apply *node, class string) *Place {
	if apply.src == nil {
		return nil
	}
	found := 0
	for rest := apply.params; rest != ""; {
		rest = strings.TrimLeftFunc(rest, isJSSpace)
		end := strings.IndexFunc(rest, isJSSpace)
		if end < 0 {
			end = len(rest)
		}
		if rest[:end] == class {
			found = len(apply.params) - len(rest)
		}
		rest = rest[end:]
	}
	start := apply.src.Start + utf16Len("@apply "+apply.params[:found])
	return &Place{apply.src.File, start, start + utf16Len(class)}
}

// throwCannotApply explains why a class name cannot be used with `@apply`.
func (ds *designSystem) throwCannotApply(class string) {
	if prefix := ds.theme.prefix; prefix != "" && !strings.HasPrefix(class, prefix) {
		throw("Cannot apply unprefixed utility class `%s`. Did you mean `%s:%s`?", class, prefix, class)
	}
	if ds.invalid[class] {
		throw("Cannot apply utility class `%s` because it has been explicitly disabled: https://tailwindcss.com/docs/detecting-classes-in-source-files#explicitly-excluding-classes", class)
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
	nodes := ds.compileCandidates([]string{class}, true, func(string) { valid = false })
	return valid && len(nodes) > 0
}

// splitSpace is split(/\s+/): a string without words is one empty word.
func splitSpace(s string) []string {
	words := strings.FieldsFunc(s, isJSSpace)
	if len(words) == 0 {
		return []string{""}
	}
	return words
}
