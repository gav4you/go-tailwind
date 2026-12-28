package tailwind4

import (
	"slices"
	"strings"
)

// Port of getClassOrder in sort.ts, and of the sorting in the command `tailwindcss
// canonicalize`.

// SortClasses returns class names in the order that Tailwind recommends, which is the one
// that their rules have in the stylesheet, so that a class name overrides those before it.
// Names that are not Tailwind's come first.
func (c *Compiler) SortClasses(classes []string) (sorted []string, err error) {
	defer catch(&err)
	return c.ds.sortClasses(classes), nil
}

func (ds *designSystem) sortClasses(classes []string) []string {
	position := map[string]int{}
	for _, r := range ds.compileCandidates(classes, true, func(string) {}) {
		if _, ok := position[r.class]; !ok {
			position[r.class] = len(position)
		}
	}
	sorted := slices.Clone(classes)
	slices.SortStableFunc(sorted, func(a, z string) int {
		i, aIsKnown := position[a]
		j, zIsKnown := position[z]
		switch {
		case aIsKnown && zIsKnown:
			return i - j
		case aIsKnown:
			return 1
		case zIsKnown:
			return -1
		}
		return compare(a, z)
	})
	return sorted
}

// List is Classes for a class list that is one text, such as the value of a class
// attribute. The class names in the result are sorted as [Compiler.SortClasses] does it.
func (z *Canonicalizer) List(classes string) string {
	var names []string
	for _, name := range segment(trim(classes), ' ') {
		if name = trim(name); name != "" {
			names = append(names, name)
		}
	}
	names = z.Classes(names)
	defer z.start()()
	sorted := names
	if !z.try(func() { sorted = z.ds.sortClasses(names) }) {
		return strings.Join(names, " ")
	}
	return strings.Join(sorted, " ")
}
