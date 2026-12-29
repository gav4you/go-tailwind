package upgrade

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// markers are classes that say something about the rules for others: in `.dark .card` the
// utility is card.
var markers = []string{"dark", "light", "group", "peer"}

// makeUtilities is migrateAtLayerUtilities. In Tailwind 3 a class in `@layer utilities` or
// `@layer components` worked with variants, and only those that a page has came out. In
// Tailwind 4 that is a `@utility`, with a rule for each class.
//
// applied are classes in other places that an `@apply` needs, which only finds utilities.
func (s *Sheet) makeUtilities(applied, plain map[string]bool) {
	if s.IsConditional {
		return // a `@utility` can only be at the top level
	}
	if s.IsUtilities {
		wrapper := tailwind.NewAtRule("layer", s.Layer)
		wrapper.HasBody = true
		nodes := slices.Clone(s.root.Nodes)
		if len(nodes) == 0 {
			return
		}
		s.root.InsertBefore(nodes[0], wrapper)
		for _, n := range nodes {
			if n.Type != tailwind.AtRuleNode || n.HasBody {
				n.Remove()
				wrapper.Append(n)
			}
		}
		if len(wrapper.Nodes) == 0 {
			wrapper.Remove() // it only imports others
		}
	}
	for _, n := range slices.Clone(s.root.Nodes) {
		switch {
		case n.Type == tailwind.AtRuleNode && n.Name == "layer" && n.HasBody && (n.Params == "utilities" || n.Params == "components"):
			s.takeUtilities(n, func(class string) bool { return !plain[class] })
		case n.Type == tailwind.AtRuleNode && n.HasBody && n.Name != "keyframes" && n.Name != "font-face" || n.Type == tailwind.RuleNode:
			if len(applied) == 0 {
				continue
			}
			list := n
			if n.Type == tailwind.RuleNode || n.Name != "layer" {
				// In a layer for a moment, because the rule itself can go
				list = tailwind.NewAtRule("layer", "")
				list.HasBody = true
				s.root.InsertBefore(n, list)
				list.Before, list.BeforeSet = n.Before, true
				n.Remove()
				list.Append(n)
			}
			s.takeUtilities(list, func(class string) bool { return applied[class] })
			if list != n && list.Parent != nil {
				for _, c := range slices.Clone(list.Nodes) {
					before := c.Before
					c.Remove()
					s.root.InsertBefore(list, c)
					c.Before, c.BeforeSet = before, true
				}
				list.Remove()
			}
		}
	}
}

// takeUtilities makes a `@utility` of each class in a layer that takes says yes to, and
// leaves the other rules where they are.
func (s *Sheet) takeUtilities(layer *tailwind.Node, takes func(class string) bool) {
	var classes []string
	eachRule(layer, func(rule *tailwind.Node) {
		if isEmpty(rule) {
			return
		}
		for _, selector := range rule.Selectors() {
			found := ClassesIn(selector)
			for _, c := range found {
				isMarker := slices.Contains(markers, c.Name) && slices.ContainsFunc(found, func(c ClassAt) bool { return !slices.Contains(markers, c.Name) })
				if !isMarker && !slices.Contains(classes, c.Name) && takes(c.Name) && tailwind4.IsUtilityName(c.Name) {
					classes = append(classes, c.Name)
				}
			}
		}
	})
	if len(classes) == 0 {
		return
	}
	at := layer
	for _, class := range classes {
		n := layer.Clone()
		keepClass(n, class)
		if known := s.utilities[class]; known != nil {
			for _, c := range slices.Clone(n.Nodes) {
				known.Append(c)
			}
			continue
		}
		n.Name, n.Params = "utility", escapeName(class)
		s.root.InsertAfter(at, n)
		n.Before, n.BeforeSet = "\n\n", true
		s.utilities[class] = n
		at = n
	}
	// What is left: rules for elements, for example
	eachRule(layer, func(rule *tailwind.Node) {
		var left []string
		for _, selector := range rule.Selectors() {
			if !slices.ContainsFunc(ClassesIn(selector), func(c ClassAt) bool { return slices.Contains(classes, c.Name) }) {
				left = append(left, selector)
			}
		}
		if len(left) == 0 {
			removeWithComments(rule)
		} else if len(left) < len(rule.Selectors()) {
			rule.SetSelectors(left)
		}
	})
	removeEmpty(layer)
	if !slices.ContainsFunc(layer.Nodes, func(n *tailwind.Node) bool { return n.Type != tailwind.CommentNode }) {
		layer.Remove()
	}
}

func escapeName(class string) string {
	return strings.NewReplacer(".", `\.`, "/", `\/`, "%", `\%`).Replace(class)
}

// eachRule visits the rules in a node, but not those inside other rules.
func eachRule(n *tailwind.Node, visit func(*tailwind.Node)) {
	for _, c := range slices.Clone(n.Nodes) {
		switch c.Type {
		case tailwind.RuleNode:
			visit(c)
		case tailwind.AtRuleNode:
			if !strings.HasSuffix(c.Name, "keyframes") {
				eachRule(c, visit)
			}
		}
	}
}

func isEmpty(n *tailwind.Node) bool {
	return !slices.ContainsFunc(n.Nodes, func(c *tailwind.Node) bool { return c.Type != tailwind.CommentNode })
}

// removeWithComments removes a rule and the comments before it, which are about it.
func removeWithComments(rule *tailwind.Node) {
	parent := rule.Parent
	for i := parent.Index(rule) - 1; i >= 0 && parent.Nodes[i].Type == tailwind.CommentNode; i-- {
		parent.Nodes[i].Remove()
	}
	rule.Remove()
}

// removeEmpty removes at-rules with nothing in them.
func removeEmpty(n *tailwind.Node) {
	for _, c := range slices.Clone(n.Nodes) {
		if c.Type == tailwind.AtRuleNode && c.HasBody {
			if removeEmpty(c); isEmpty(c) {
				c.Remove()
			}
		}
	}
}

// keepClass leaves in the copy of a layer only what is about one class, with `&` for it.
func keepClass(layer *tailwind.Node, class string) {
	eachRule(layer, func(rule *tailwind.Node) {
		var selectors []string
		for _, selector := range rule.Selectors() {
			if nested, ok := nested(strings.TrimSpace(selector), class); ok {
				selectors = append(selectors, nested)
			}
		}
		if len(selectors) == 0 || isEmpty(rule) {
			removeWithComments(rule)
			return
		}
		if len(selectors) == 1 && selectors[0] == "&" {
			// Its declarations are those of the utility itself
			nodes := slices.Clone(rule.Nodes)
			for _, c := range nodes {
				c.Remove()
				rule.Parent.InsertBefore(rule, c)
			}
			rule.Remove()
			return
		}
		rule.Selector = strings.Join(selectors, ", ")
		rule.RawText, rule.RawOf = "", ""
	})
	for _, c := range slices.Clone(layer.Nodes) {
		if c.Type == tailwind.AtRuleNode && strings.HasSuffix(c.Name, "keyframes") {
			c.Remove()
		}
	}
	removeEmpty(layer)
	// Comments at the end are about nothing here
	for len(layer.Nodes) > 0 && layer.Nodes[len(layer.Nodes)-1].Type == tailwind.CommentNode && !hasRuleBefore(layer) {
		layer.Nodes[len(layer.Nodes)-1].Remove()
	}
}

func hasRuleBefore(n *tailwind.Node) bool {
	return slices.ContainsFunc(n.Nodes, func(c *tailwind.Node) bool { return c.Type != tailwind.CommentNode })
}

// Utilities returns the rules for classes as `@utility` rules.
func Utilities(css string) string {
	s := Parse("", "@layer utilities {\n"+css+"\n}")
	s.makeUtilities(nil, nil)
	return strings.TrimSpace(s.root.String())
}
