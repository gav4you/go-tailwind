package tailwind4

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// Port of collapseCandidates in canonicalize-candidates.ts: one class name in the place of
// several, `m-2` for `mx-2 my-2`.

// collapse puts class names together that have the same variants, and that are both
// `!important` or not.
func (z *Canonicalizer) collapse(classes []string) []string {
	type key struct{ variants, important string }
	var groups orderedMap[key, []string]
	var variants orderedMap[string, []key] // the groups with these variants
	for _, class := range classes {
		parts := segment(class, ':')
		utility := parts[len(parts)-1]
		k := key{variants: class[:len(class)-len(utility)]}
		if strings.HasSuffix(utility, "!") {
			k.important, utility = "!", utility[:len(utility)-1]
		}
		if !groups.has(k) {
			keys, _ := variants.get(k.variants)
			variants.set(k.variants, append(keys, k))
		}
		group, _ := groups.get(k)
		if name := z.prefixed(utility); !slices.Contains(group, name) {
			groups.set(k, append(group, name))
		}
	}

	var result orderedMap[string, struct{}]
	for _, keys := range variants.all() {
		for _, k := range keys {
			group, _ := groups.get(k)
			for _, class := range z.collapseGroup(group) {
				result.set(k.variants+z.unprefixed(class)+k.important, struct{}{})
			}
		}
	}
	return result.keys()
}

// replacement is a class name that can take the place of others.
type replacement struct {
	class     string
	signature *utilitySignature
	places    []int // of the class names in the group that set nothing but what it sets
}

// collapseGroup does it for class names without variants.
func (z *Canonicalizer) collapseGroup(classes []string) []string {
	if len(classes) <= maxCombined {
		return z.collapseFew(classes)
	}
	// For so many Tailwind tries more ways than anybody can wait for, so this can be better: two
	// names can't become one that hides a third
	classes = z.withoutHidden(classes)
	few := z.collapseFew(classes)
	if !z.utility(strings.Join(classes, " ")).sameAs(z.utility(strings.Join(few, " "))) {
		return classes
	}
	return few
}

func (z *Canonicalizer) collapseFew(classes []string) []string {
	if len(classes) < 2 {
		return classes
	}
	replacements := z.replacements(classes)

	// Class names that one replacement can take the place of are linked. The others can't
	// be put together: `mt-1 text-red-500`.
	linked := make([]map[int]bool, len(classes))
	done := map[string]bool{}
	for _, r := range replacements {
		if key := numbersText(r.places); done[key] {
			continue
		} else {
			done[key] = true
		}
		for _, i := range r.places {
			if linked[i] == nil {
				linked[i] = map[int]bool{}
			}
			for _, j := range r.places {
				linked[i][j] = true
			}
		}
	}
	var groups orderedMap[string, []int]
	var places []int // of the ones that are linked
	for i := range classes {
		if linked[i] == nil {
			continue
		}
		places = append(places, i)
	}
	if len(places) == 0 {
		return classes
	}
	// In the order in which the original finds the links
	var order []int
	for _, i := range places {
		for _, j := range append([]int{i}, places...) {
			if linked[i][j] && j >= i && !slices.Contains(order, j) {
				order = append(order, j)
			}
		}
	}
	for _, i := range order {
		var group []int
		for _, j := range places {
			if linked[i][j] {
				group = append(group, j)
			}
		}
		groups.set(numbersText(group), group)
	}

	position := z.classOrder(classes, places)
	var result orderedMap[string, struct{}]
	for _, class := range classes {
		result.set(class, struct{}{})
	}
	dropped := make([]bool, len(classes))
	for _, group := range groups.all() {
		for _, combination := range combinations(group, replacements, func(i int) []int { return z.utility(classes[i]).properties }) {
			if slices.ContainsFunc(combination, func(i int) bool { return dropped[i] }) {
				continue
			}
			found, ok := z.replacementFor(classes, combination, replacements, position)
			if !ok {
				continue
			}
			result.set(found, struct{}{})
			for _, i := range combination {
				if classes[i] != found {
					dropped[i] = true
				}
			}
		}
	}
	for i, class := range classes {
		if dropped[i] {
			result.delete(class)
		}
	}
	return result.keys()
}

// withoutHidden leaves out the names that a later one in the CSS hides: of `p-1 p-2 p-3` only
// `p-3` counts. Nobody writes that many for one element, but there are lists with all the names
// that some script uses, and all the ways to put those together are too many.
func (z *Canonicalizer) withoutHidden(classes []string) []string {
	places := make([]int, len(classes))
	for i := range places {
		places[i] = i
	}
	position := z.classOrder(classes, places)
	last := map[string]int{} // of those that set the same properties
	keyOf := func(i int) string { return numbersText(slices.Sorted(slices.Values(z.utility(classes[i]).properties))) }
	for i := range classes {
		key := keyOf(i)
		if n, ok := last[key]; !ok || position[i] > position[n] {
			last[key] = i
		}
	}
	var kept []string
	for i, class := range classes {
		n := last[keyOf(i)]
		if n != i {
			hiding := z.utility(classes[n])
			together := z.utility(strings.Join(slices.Sorted(slices.Values([]string{class, classes[n]})), " "))
			if together.sameAs(hiding) && together.allows(hiding) {
				continue
			}
		}
		kept = append(kept, class)
	}
	return kept
}

// numbersText returns a text that only the same numbers have.
func numbersText(numbers []int) string {
	var b strings.Builder
	for _, n := range numbers {
		b.WriteString(strconv.Itoa(n))
		b.WriteByte(',')
	}
	return b.String()
}

// replacementFor finds a class name that means the same as several others together.
func (z *Canonicalizer) replacementFor(classes []string, combination []int, replacements []replacement, position []int) (string, bool) {
	var names []string
	for _, i := range combination {
		names = append(names, classes[i])
	}
	slices.Sort(names)
	together := z.utility(strings.Join(names, " "))
	if !together.valid {
		return "", false
	}
	fits := func(s *utilitySignature) bool { return together.sameAs(s) && together.allows(s) }

	// One of them can already mean what they do together. The last one in the CSS goes
	// first, because a name from the theme can mean the same only until the page sets its
	// variable to something else.
	own := slices.Clone(combination)
	slices.SortStableFunc(own, func(i, j int) int { return cmp.Compare(position[j], position[i]) })
	for _, i := range own {
		if fits(z.utility(classes[i])) {
			return classes[i], true
		}
	}
	for _, r := range replacements {
		if fits(r.signature) && containsAll(r.places, combination) {
			return r.class, true
		}
	}
	return "", false
}

// containsAll reports whether a sorted list has all the numbers of another one.
func containsAll(list, numbers []int) bool {
	i := 0
	for _, n := range numbers {
		for i < len(list) && list[i] < n {
			i++
		}
		if i == len(list) || list[i] != n {
			return false
		}
	}
	return true
}

// replacements lists the class names that can take the place of two or more others: they
// set all the properties of each of these, and nothing that none of these sets.
func (z *Canonicalizer) replacements(classes []string) []replacement {
	known := z.allKnown()
	signatures := make([]*utilitySignature, len(classes))
	for i, class := range classes {
		signatures[i] = z.utility(class)
	}

	// Besides the known ones there are those with the same value: `my-[5px]` for `mt-[5px]`
	var others []replacement
	seen := map[string]bool{}
	add := func(class string) {
		if class = z.prefixed(class); !seen[class] {
			seen[class] = true
			others = append(others, replacement{class: class, signature: z.utility(class)})
		}
	}
	for _, class := range classes {
		add(class)
	}
	z.eachTextSize(signatures, add)
	for _, class := range classes {
		for _, class := range z.withSameValue(class) {
			add(class)
		}
	}

	setsAll := func(s, other *utilitySignature) bool {
		for _, p := range other.properties {
			if !slices.Contains(s.properties, p) {
				return false
			}
		}
		return true
	}
	places := map[int][]int{} // by the number of the known class name
	for i, s := range signatures {
		if len(s.properties) == 0 {
			continue
		}
		rarest := known.byProperty[s.properties[0]]
		for _, p := range s.properties[1:] {
			if names := known.byProperty[p]; len(names) < len(rarest) {
				rarest = names
			}
		}
		for _, n := range rarest {
			if setsAll(known.signatures[n], s) {
				places[n] = append(places[n], i)
			}
		}
		for n := range others {
			if setsAll(others[n].signature, s) {
				others[n].places = append(others[n].places, i)
			}
		}
	}

	var all []replacement
	keep := func(r replacement) {
		if len(r.places) < 2 {
			return
		}
		for _, p := range r.signature.properties {
			if !slices.ContainsFunc(r.places, func(i int) bool { return slices.Contains(signatures[i].properties, p) }) {
				return
			}
		}
		all = append(all, r)
	}
	numbers := make([]int, 0, len(places))
	isKnown := map[string]bool{}
	for n := range places {
		numbers = append(numbers, n)
	}
	slices.Sort(numbers)
	for _, n := range numbers {
		isKnown[known.names[n]] = true
		keep(replacement{known.names[n], known.signatures[n], places[n]})
	}
	for _, r := range others {
		if !isKnown[r.class] {
			keep(r)
		}
	}
	return all
}

// withSameValue lists the class names of other utilities that have the value and the
// modifier of this one.
func (z *Canonicalizer) withSameValue(class string) []string {
	if classes, ok := z.siblings[class]; ok {
		return classes
	}
	var classes []string
	properties := z.utility(class).properties
	for _, c := range z.parse(class) {
		if c.kind != functionalCandidate || c.value == nil || len(properties) == 0 {
			continue
		}
		other := c.clone()
		for _, root := range z.ds.utilities.functionalNames() {
			if root == c.root {
				continue
			}
			other.root = root
			name := z.ds.printCandidate(other)
			if slices.ContainsFunc(z.utility(name).properties, func(p int) bool { return slices.Contains(properties, p) }) {
				classes = append(classes, name)
			}
		}
		break
	}
	z.siblings[class] = classes
	return classes
}

// eachTextSize calls add for the sizes of text with a line height in the group, so that
// `text-sm [line-height:28px]` can be `text-sm/7`. `leading-7` sets a variable too, which
// `text-sm/7` does not.
func (z *Canonicalizer) eachTextSize(signatures []*utilitySignature, add func(string)) {
	lineHeight, fontSize := z.property("line-height"), z.property("font-size")
	valuesOf := func(property int, name string) (values []string) {
		for _, s := range signatures {
			if slices.Contains(s.properties, property) {
				for _, value := range s.valuesOf(name) {
					if !slices.Contains(values, value) {
						values = append(values, value)
					}
				}
			}
		}
		return values
	}

	var modifiers []string
	for _, value := range valuesOf(lineHeight, "line-height") {
		times, ok := z.timesSpacing(value)
		if !ok {
			continue
		}
		m := "/" + numberString(times)
		if !isValidSpacingMultiplier(m[1:]) {
			m = "/[" + value + "]"
		}
		modifiers = append(modifiers, m)
	}
	if len(modifiers) == 0 {
		return
	}
	sizes := z.ds.theme.names("--text")
	if len(sizes) == 0 {
		return
	}
	for _, m := range modifiers {
		for _, size := range sizes {
			add("text-" + size + m)
		}
	}
	for _, size := range valuesOf(fontSize, "font-size") {
		for _, m := range modifiers {
			add("text-[" + size + "]" + m)
		}
	}
}

// valuesOf returns the values of a property in a signature.
func (s *utilitySignature) valuesOf(property string) (values []string) {
	for line := range strings.Lines(s.css) {
		if value, ok := strings.CutPrefix(strings.TrimLeft(line, " "), property+": "); ok {
			values = append(values, strings.TrimSuffix(strings.TrimSuffix(value, ";\n"), " !important"))
		}
	}
	return values
}

// classOrder returns the positions of the class names in the CSS, by their numbers. Those
// without a place in it have -1.
func (z *Canonicalizer) classOrder(classes []string, places []int) []int {
	position := make([]int, len(classes))
	for i := range position {
		position[i] = -1
	}
	order := func(places []int) bool {
		names := make([]string, len(places))
		for n, i := range places {
			names[n] = classes[i]
		}
		return z.try(func() {
			next := 0
			for _, r := range z.ds.compileCandidates(names, true, func(string) {}) {
				if i := slices.Index(classes, r.class); position[i] < 0 {
					position[i] = next
					next++
				}
			}
		})
	}
	if !order(places) { // a plugin can throw for some of them
		order(slices.DeleteFunc(slices.Clone(places), func(i int) bool { return !order([]int{i}) }))
	}
	return position
}

// Limits for the ways to put class names together. Each one more doubles their number,
// and a `@utility` for a component can set as many properties as a class list has names.
const (
	maxCombined = 12 // of which all combinations are tried
	maxSpare    = 10 // of those that set nothing that the others don't set
)

// combinations lists the ways to put together two or more of the class names in a group
// that a replacement can take the place of, the largest first.
func combinations(group []int, replacements []replacement, properties func(i int) []int) [][]int {
	var all [][]int
	seen := map[string]bool{}
	add := func(places []int) {
		if key := numbersText(places); !seen[key] {
			seen[key] = true
			all = append(all, places)
		}
	}
	isInGroup := map[int]bool{}
	for _, i := range group {
		isInGroup[i] = true
	}
	done := map[string]bool{}
	for _, r := range replacements {
		places := slices.DeleteFunc(slices.Clone(r.places), func(i int) bool { return !isInGroup[i] })
		key := numbersText(places)
		if len(places) > maxCombined {
			key += " " + numbersText(slices.Sorted(slices.Values(r.signature.properties)))
		}
		if len(places) < 2 || done[key] {
			continue
		}
		done[key] = true
		if len(places) <= maxCombined {
			for mask := range 1 << len(places) {
				var some []int
				for bit, i := range places {
					if mask>>bit&1 != 0 {
						some = append(some, i)
					}
				}
				if len(some) >= 2 {
					add(some)
				}
			}
			continue
		}
		covers(places, r.signature.properties, properties, add)
	}

	// As numbers in base 2, those with the same length count up
	slices.SortFunc(all, func(a, b []int) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		for i, n := range slices.Backward(a) {
			if n != b[i] {
				return n - b[i]
			}
		}
		return 0
	})
	return all
}

// covers calls add for the combinations that together set all the properties of a
// replacement: others can't mean the same as it does. properties are those of the class
// names in the group.
func covers(places []int, needed []int, properties func(i int) []int, add func([]int)) {
	setBy := map[int][]int{}
	for _, i := range places {
		for _, p := range properties(i) {
			setBy[p] = append(setBy[p], i)
		}
	}
	var spare []int // each property that they set is set by another one too
	for _, i := range places {
		if !slices.ContainsFunc(needed, func(p int) bool { return len(setBy[p]) == 1 && setBy[p][0] == i }) {
			spare = append(spare, i)
		}
	}
	// Leaving out all but a few of too many takes too long
	if len(spare) > maxSpare {
		spare = spare[:maxSpare]
	}
	for mask := range 1 << len(spare) {
		isOut := func(i int) bool { bit := slices.Index(spare, i); return bit >= 0 && mask>>bit&1 != 0 }
		some := slices.DeleteFunc(slices.Clone(places), isOut)
		if !slices.ContainsFunc(needed, func(p int) bool { return !slices.ContainsFunc(setBy[p], func(i int) bool { return !isOut(i) }) }) {
			add(some)
		}
	}
}
