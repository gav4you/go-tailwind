package tailwind

import "slices"

// What `go4wind upgrade` asks about selectors. The rest of it is in internal/upgrade, but the
// parser is here.

// SelectorClasses returns the names of the classes in a selector, each once. Those in
// `:not(…)` are not in it: an element has the others. ok is false for a selector that can't
// be read.
func SelectorClasses(selector string) (classes []string, ok bool) {
	root, ok := spParse(selector)
	if !ok {
		return nil, false
	}
	root.eachPart(func(parts *spNode, i, _ int) {
		if c := parts.nodes[i]; c.kind == spClass && !slices.Contains(classes, c.value) {
			classes = append(classes, c.value)
		}
	})
	return classes, true
}

// NestSelector writes `&` in place of a class, for a rule that comes into what the class
// does: `.card.open > h2` is `&.open > h2` in `@utility card`. ok is false when the class is
// not in the selector, or only in `:not(…)`, and when the selector can't be read.
//
// Tailwind's upgrade tool makes two mistakes here, which it also makes with asTheTool. Of
// ` .card.open` it makes `& .card` for `open`, which is something else, and of `h2.open` it
// makes `&h2`, which browsers don't take for a selector.
func NestSelector(selector, class string, asTheTool bool) (nested string, ok bool) {
	root, readable := spParse(selector)
	if !readable {
		return "", false
	}
	root.eachPart(func(parts *spNode, i, start int) {
		if c := parts.nodes[i]; c.kind != spClass || c.value != class {
			return
		}
		ok = true
		and := &spNode{kind: spNesting, value: "&", parent: parts}
		first := parts.nodes[start]
		parts.nodes = slices.Delete(parts.nodes, i, i+1)
		if i > start && !asTheTool {
			if first.kind == spTag || first.kind == spUniversal {
				start++
			} else {
				and.before, first.before = first.before, ""
			}
		}
		parts.nodes = slices.Insert(parts.nodes, start, and)
	})
	return root.String(), ok
}

// eachPart calls f for the parts of a selector, with the place of the part in its list, and
// that of the first one that is for the same element. f can change the list up to the part.
func (n *spNode) eachPart(f func(parts *spNode, i, start int)) {
	start := 0
	for i := 0; i < len(n.nodes); i++ {
		c := n.nodes[i]
		switch {
		case c.kind == spCombinator:
			start = i + 1
		case c.kind == spPseudo && c.value == ":not":
		default:
			f(n, i, start)
			if len(c.nodes) > 0 {
				c.eachPart(f)
			}
		}
	}
}
