package tailwind4

import (
	"slices"
	"strings"
)

// Tailwind 4 takes what a plugin adds with addComponents() for utilities. So a rule of the
// project in `@layer components` can't change such a component, and all utilities that it uses
// can be sorted before it. With the corrections components are in the layer of that name, as in
// version 3: issue 15045.

// components is the place for the rules of components.
type components struct {
	place *node  // prints as what is in it. nil without the corrections, and without utilities
	layer string // what `@layer` they go into, or "" for the one that the utilities are in
}

// set puts the rules of the components that are used in their place.
func (c *components) set(rules []*node, src *Place) {
	if c.place == nil {
		return
	}
	if c.layer != "" && len(rules) > 0 { // an empty layer would be in the CSS
		layer := atRule("@layer", c.layer, rules...)
		layer.src = src
		rules = []*node{layer}
	}
	c.place.nodes = rules
}

// placeComponents makes the place for components: right in front of `@layer utilities`, in a
// `@layer components`. Where layers would put them in another order, they are next to the
// utilities.
func (s *stylesheet) placeComponents() {
	if !s.theme.corrected || s.utilities == nil {
		return
	}
	var parents []*node
	walk(&s.ast, func(n *node, at *visit[*node]) nodeAction {
		if n != s.utilities {
			return nodeAction{}
		}
		parents = at.path()
		return nodeAction{kind: walkStop}
	}, nil)
	// parent is the innermost one that is a rule
	parent := func() (i int) {
		for i = len(parents) - 1; i >= 0 && parents[i].kind == contextNode; {
			i--
		}
		return i
	}

	before := s.utilities
	if i := parent(); i >= 0 && s.scope != "" && parents[i].kind == ruleNode && parents[i].selector == s.scope {
		before, parents = parents[i], parents[:i] // `important: '#app'` is for utilities only
	}
	if i := parent(); i >= 0 && isLayer(parents[i]) {
		if name, ok := s.layerOfComponents(parents[i], layerPath(parents[:i])); ok {
			s.components.layer = name
			before, parents = parents[i], parents[:i]
		}
	}

	s.components.place = context(contextValues{})
	list := &s.ast
	if len(parents) > 0 {
		list = &parents[len(parents)-1].nodes
	}
	*list = slices.Insert(slices.Clone(*list), slices.Index(*list, before), s.components.place)
}

func isLayer(n *node) bool { return n.kind == atRuleNode && n.name == "@layer" }

// layerPath returns the name of the layer that these rules are in, such as "a.b.".
func layerPath(parents []*node) (path string) {
	for _, n := range parents {
		if isLayer(n) {
			path += n.params + "."
		}
	}
	return path
}

// layerOfComponents returns the name for a `@layer` next to that of the utilities, which is in
// another one or not. It returns false when utilities would not win against what is in there.
func (s *stylesheet) layerOfComponents(utilities *node, path string) (name string, ok bool) {
	name, ok = strings.CutSuffix(utilities.params, "utilities")
	if !ok || name != "" && !strings.HasSuffix(name, ".") {
		return "", false
	}
	name += "components"

	// The first time that a name is there decides about the order of layers
	var layers []string
	walk(&s.ast, func(n *node, at *visit[*node]) nodeAction {
		switch {
		case n == utilities:
			return nodeAction{kind: walkStop}
		case isLayer(n):
			outer := layerPath(at.path())
			for _, name := range segment(n.params, ',') {
				layers = append(layers, outer+trim(name))
			}
		}
		return nodeAction{}
	}, nil)
	place := func(name string) int {
		return slices.IndexFunc(layers, func(layer string) bool {
			return layer == path+name || strings.HasPrefix(layer, path+name+".")
		})
	}
	first := place(utilities.params)
	return name, first < 0 || place(name) >= 0 && place(name) < first
}
