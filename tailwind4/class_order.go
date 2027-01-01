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

// ClassOrder returns the place of each class name in that order, or -1 for a name that is
// not Tailwind's.
func (c *Compiler) ClassOrder(classes []string) (order []int, err error) {
	defer catch(&err)
	position := c.ds.classOrder(classes)
	order = make([]int, len(classes))
	for i, class := range classes {
		if place, ok := position[class]; ok {
			order[i] = place
		} else {
			order[i] = -1
		}
	}
	return order, nil
}

func (ds *designSystem) classOrder(classes []string) map[string]int {
	position := map[string]int{}
	for _, r := range ds.compileCandidates(classes, true, func(string) {}) {
		if _, ok := position[r.class]; !ok {
			position[r.class] = len(position)
		}
	}
	return position
}

func (ds *designSystem) sortClasses(classes []string) []string {
	position := ds.classOrder(classes)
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

// LooksSame reports whether an element looks the same with the class names a as with b. It
// goes by all of them at once, so `mt-2 mb-2 mt-4` is the same as `mt-4 mb-2`. For names
// that are not Tailwind's it can't tell, and says that two of them are different.
func (z *Canonicalizer) LooksSame(a, b []string) bool {
	defer z.start()()
	before, after := z.byVariants(a), z.byVariants(b)
	if before.len() != after.len() {
		return false
	}
	for variants, names := range before.all() {
		others, ok := after.get(variants)
		slices.Sort(names)
		slices.Sort(others)
		if !ok || !slices.Equal(names, others) && !z.utility(strings.Join(names, " ")).sameAs(z.utility(strings.Join(others, " "))) {
			return false
		}
	}
	return true
}

// byVariants returns class names without their variants and a `!important`, by these. The
// variants are in their shortest form. Those that are not Tailwind's are under "?".
func (z *Canonicalizer) byVariants(classes []string) (groups orderedMap[string, []string]) {
	for _, class := range classes {
		utility, variants := class, "?"
		if found := z.ds.parse(class); len(found) > 0 {
			c := *found[0]
			variants = ""
			for _, v := range slices.Backward(c.variants) {
				for _, v := range z.variants(v) {
					variants += z.printVariant(v) + ":"
				}
			}
			if c.important {
				variants += "!"
			}
			c.variants, c.important = nil, false
			utility = z.ds.printCandidate(&c)
			if !z.utility(utility).valid { // it only reads as one, such as `text-nope`
				utility, variants = class, "?"
			}
		}
		names, _ := groups.get(variants)
		if !slices.Contains(names, utility) {
			groups.set(variants, append(names, utility))
		}
	}
	return groups
}
