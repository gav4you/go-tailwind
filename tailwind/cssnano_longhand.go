package tailwind

import (
	"cmp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// ---- postcss-merge-longhand ----

// mergeLonghand uses as few declarations as it can for the sides of a box, for
// borders and for columns. It first splits each shorthand, and then joins what
// belongs together.
func (m *cssnano) mergeLonghand(root *Node) {
	l := &longhands{cssnano: m, hacks: map[*Node]bool{}}
	root.walkLive(func(n *Node) bool {
		if n.Type != RuleNode {
			return true
		}
		l.rule = n
		if l.has("border") {
			l.splitBorders()
			l.joinBorders()
		}
		if l.has("column") {
			l.splitColumns()
			l.joinColumns()
		}
		for _, box := range []string{"margin", "padding"} {
			if l.has(box) {
				l.splitBox(box)
				l.joinSides(withSides(box, ""), box)
				l.tidy(append(withSides(box, ""), box), isPartOf(box), false)
			}
		}
		return true
	})
}

// longhands works on one rule at a time.
type longhands struct {
	*cssnano
	rule  *Node
	hacks map[*Node]bool // see isHack
}

// has reports whether the rule can have a property that starts with a word.
func (l *longhands) has(word string) bool {
	return slices.ContainsFunc(l.rule.Nodes, func(n *Node) bool {
		return n.Type == RuleNode || n.Type == AtRuleNode || len(n.Prop) >= len(word) && strings.EqualFold(n.Prop[:len(word)], word)
	})
}

// walk calls f for the declarations of some properties, also those in nested
// rules, until it returns false.
func (l *longhands) walk(isOne func(prop string) bool, f func(d *Node) bool) {
	l.rule.walkLive(func(n *Node) bool { return n.Type != DeclNode || !isOne(n.Prop) || f(n) })
}

// named are the declarations of some properties in the rule itself.
func (l *longhands) named(props []string) (list []*Node) {
	for _, n := range l.rule.Nodes {
		if n.Type == DeclNode && slices.Contains(props, strings.ToLower(n.Prop)) {
			list = append(list, n)
		}
	}
	return list
}

// with is a copy of a declaration with another property and value.
func (l *longhands) with(d *Node, prop, value string) *Node {
	c := d.Clone()
	if c.Prop, c.Value = prop, value; l.hacks[d] {
		l.hacks[c] = true
	}
	return c
}

// add puts such a copy behind the declaration.
func (l *longhands) add(d *Node, prop, value string) *Node {
	c := l.with(d, prop, value)
	d.Parent.InsertAfter(d, c)
	return c
}

func removeAll(list []*Node) {
	for _, n := range list {
		n.Remove()
	}
}

func without(list []*Node, others ...*Node) []*Node {
	return slices.DeleteFunc(slices.Clone(list), func(n *Node) bool { return slices.Contains(others, n) })
}

func joinedValues(list []*Node) string {
	values := make([]string, len(list))
	for i, d := range list {
		values[i] = d.Value
	}
	return strings.Join(values, " ")
}

var (
	varRe          = lazyregexp.New(jsRe(`(?i:var\s*\(\s*--)`))
	bangRe         = lazyregexp.New(`!\w`)
	vendorPrefixRe = lazyregexp.New(`^-\w+-`)
)

func hasVar(value string) bool { return varRe.MatchString(value) }

// isHack reports whether a declaration is written for old versions of Internet
// Explorer (stylehacks), so that other browsers don't read it. One that was a
// hack stays one, as do its copies.
func (l *longhands) isHack(d *Node) bool {
	const signs = "!$&*)=%+,./`]#~?:|"
	if l.hacks[d] {
		return true
	}
	bang := bangRe.FindStringIndex(d.Value)
	if bang != nil && bang[0] > 0 ||
		d.Prop != "" && strings.IndexByte(signs, d.Prop[0]) >= 0 ||
		strings.ContainsAny(d.Before, signs+"_") ||
		strings.HasPrefix(d.Prop, "-") && !strings.HasPrefix(d.Prop, "--") && !vendorPrefixRe.MatchString(d.Prop) ||
		len(d.Value) > 2 && strings.Index(d.Value, `\9`) == len(d.Value)-2 {
		l.hacks[d] = true
	}
	return l.hacks[d]
}

func (l *longhands) anyHack(list []*Node) bool { return slices.ContainsFunc(list, l.isHack) }

var wideKeywords = []string{"inherit", "initial", "unset", "revert"}

// canSplit reports whether the parts of a shorthand are known.
func (l *longhands) canSplit(d *Node) bool {
	return d.Value != "" && !slices.Contains(wideKeywords, strings.ToLower(d.Value)) && !l.isHack(d)
}

// canJoin reports whether some declarations can be one. With vars it matters
// that all of them have var() or none.
func canJoin(list []*Node, vars bool) bool {
	var values []string
	withVar, important := 0, 0
	for _, d := range list {
		if value := strings.ToLower(d.Value); !slices.Contains(values, value) {
			values = append(values, value)
		}
		if hasVar(d.Value) {
			withVar++
		}
		if d.Important {
			important++
		}
	}
	return !(len(values) > 1 && slices.ContainsFunc(values, func(v string) bool { return slices.Contains(wideKeywords, v) })) &&
		!(vars && withVar > 0 && withVar < len(list)) &&
		(important == 0 || important == len(list))
}

// lastOf finds the last declaration of each property. It is nil if there is
// one without.
func lastOf(list []*Node, props []string) (found []*Node) {
	for _, prop := range props {
		for i := len(list) - 1; i >= 0; i-- {
			if strings.ToLower(list[i].Prop) == prop {
				found = append(found, list[i])
				break
			}
		}
	}
	for _, prop := range props {
		if !slices.ContainsFunc(found, func(d *Node) bool { return strings.Contains(strings.ToLower(d.Prop), prop) }) {
			return nil
		}
	}
	return found
}

// join goes through the declarations of some properties from the last one on. It
// calls f with the last of each property, and with the last of them all, if
// none is missing and there is nothing between them that they would override. f
// reports whether something else stands for them now.
func (l *longhands) join(props []string, f func(found []*Node, last *Node) bool) {
	for list := l.named(props); len(list) > 0; {
		last := list[len(list)-1]
		found := lastOf(slices.DeleteFunc(slices.Clone(list), func(d *Node) bool { return d.importance() != last.importance() }), props)
		if found != nil && !l.inTheWay(found) && f(found, last) {
			list = without(list, found...)
		}
		list = without(list, last)
	}
}

func (l *longhands) inTheWay(found []*Node) bool {
	first, last := len(l.rule.Nodes), -1
	for _, d := range found {
		i := l.rule.Index(d)
		first, last = min(first, i), max(last, i)
	}
	for i := first + 1; i < last; i++ {
		b := l.rule.Nodes[i]
		if b.Type == DeclNode && slices.ContainsFunc(found, func(a *Node) bool { return isPartOfSame(a, b) }) {
			return true
		}
	}
	return false
}

// isPartOfSame reports whether each word of b's property is in that of a.
func isPartOfSame(a, b *Node) bool {
	if a.importance() != b.importance() || a.Prop == b.Prop {
		return false
	}
	words, others := strings.Split(a.Prop, "-"), strings.Split(b.Prop, "-")
	return words[0] == others[0] && !slices.ContainsFunc(others, func(w string) bool { return !slices.Contains(words, w) })
}

// tidy takes out the declarations that a later one overrides. isPart says of a
// declaration whether the last one sets all that it does.
func (l *longhands) tidy(props []string, isPart func(d, last *Node) bool, isBorder bool) {
	for list := l.named(props); len(list) > 0; {
		last := list[len(list)-1]
		list = without(list, last)
		if l.isHack(last) {
			continue
		}
		overridden := func(is func(d *Node) bool) (found []*Node) {
			for _, d := range list {
				if d.importance() == last.importance() && is(d) && !l.isHack(d) {
					found = append(found, d)
				}
			}
			return found
		}
		parts := overridden(func(d *Node) bool { return isPart(d, last) })
		removeAll(parts)
		list = without(list, parts...)
		same := overridden(func(d *Node) bool {
			// A browser without var() takes the one before it.
			return d.Prop == last.Prop && (hasVar(d.Value) || !hasVar(last.Value))
		})
		if isBorder && newColorRe.MatchString(l.borderColor(last)) {
			// Nor does each browser know this colour.
			for i := len(same) - 1; i >= 0; i-- {
				if !newColorRe.MatchString(l.borderColor(same[i])) {
					same = slices.Delete(same, i, i+1)
					break
				}
			}
		}
		removeAll(same)
		list = without(list, same...)
	}
}

func isPartOf(shorthand string) func(d, last *Node) bool {
	return func(d, last *Node) bool { return last.Prop == shorthand && d.Prop != shorthand }
}

// ---- the sides of a box ----

var sideNames = []string{"top", "right", "bottom", "left"}

// withSides are the properties for the four sides, such as margin-top or
// border-top-width.
func withSides(box, part string) (props []string) {
	for _, side := range sideNames {
		props = append(props, box+"-"+side+part)
	}
	return props
}

// fourSides are the values for the sides from those in a shorthand.
func fourSides(words []string) (sides [4]string) {
	copy(sides[:], words)
	sides[3] = cmp.Or(sides[3], sides[1], sides[0])
	sides[1] = cmp.Or(sides[1], sides[0])
	sides[2] = cmp.Or(sides[2], sides[0])
	return sides
}

func shortSides(words []string) string {
	sides := fourSides(words)
	n := 4
	if sides[3] == sides[1] {
		if n = 3; sides[2] == sides[0] {
			if n = 2; sides[0] == sides[1] {
				n = 1
			}
		}
	}
	return strings.Join(sides[:n], " ")
}

func (l *longhands) splitBox(box string) {
	props := withSides(box, "")
	l.walk(func(prop string) bool { return strings.EqualFold(prop, box) }, func(d *Node) bool {
		if hasVar(d.Value) || !l.canSplit(d) {
			return true
		}
		for i, value := range fourSides(listSpace(d.Value)) {
			l.add(d, props[i], value)
		}
		d.Remove()
		return true
	})
}

// joinSides writes the properties of the four sides as one.
func (l *longhands) joinSides(props []string, shorthand string) {
	l.join(props, func(found []*Node, last *Node) bool {
		if !canJoin(found, true) || l.anyHack(found) {
			return false
		}
		l.add(last, shorthand, shortSides(listSpace(joinedValues(found))))
		removeAll(found)
		return true
	})
}

// ---- columns ----

var columnProps = []string{"column-width", "column-count"}

func (l *longhands) splitColumns() {
	l.walk(func(prop string) bool { return strings.EqualFold(prop, "columns") }, func(d *Node) bool {
		words := listSpace(d.Value)
		if hasVar(d.Value) || !l.canSplit(d) || len(words) > 2 {
			return true
		}
		if len(words) == 1 {
			words = append(words, "auto")
		}
		for i, word := range words {
			prop := columnProps[1]
			if strings.ToLower(word) == "auto" {
				prop = columnProps[i]
			} else if _, unit, ok := vpUnit(word); ok && unit != "" {
				prop = columnProps[0]
			}
			l.add(d, prop, word)
		}
		d.Remove()
		return true
	})
}

func (l *longhands) joinColumns() {
	l.join(columnProps, func(found []*Node, last *Node) bool {
		if !canJoin(found, true) || l.anyHack(found) {
			return false
		}
		value := joinedValues(found)
		switch width, count := found[0].Value, found[1].Value; {
		case strings.ToLower(width) == "auto":
			value = count
		case strings.ToLower(count) == "auto":
			value = width
		case strings.ToLower(width) == "inherit" && strings.ToLower(count) == "inherit":
			value = "inherit"
		}
		l.add(last, "columns", value)
		removeAll(found)
		return true
	})
	l.tidy(append([]string{"columns"}, columnProps...), isPartOf("columns"), false)
}

// ---- borders ----

var (
	borderParts   = [3]string{"width", "style", "color"}
	defaultBorder = [3]string{"medium", "none", "currentcolor"}
	borderSides   = withSides("border", "") // border-top and so on
	partsOfBorder = withParts("border")     // border-width and so on

	// borderLevels says how much of a border each property sets: 0 for all of
	// it, 1 for a side or a part, 2 for a part of one side.
	borderLevels = func() map[string]int {
		levels := map[string]int{"border": 0}
		for _, side := range borderSides {
			levels[side] = 1
			for _, prop := range withParts(side) {
				levels[prop] = 2
			}
		}
		for _, prop := range partsOfBorder {
			levels[prop] = 1
		}
		return levels
	}()

	borderStyles = []string{"none", "hidden", "dotted", "dashed", "solid", "double", "groove", "ridge", "inset", "outset"}

	noBorderRe    = lazyregexp.New(jsRe(`^(?i:\s*(?:none|medium)(?:\s+none(?:\s+(?:none|currentcolor))?)?\s*)$`))
	borderWidthRe = lazyregexp.New(`^(?:(?i:thin|medium|thick)|(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)\w*)$`)
	borderColorRe = lazyregexp.New(`rgba?\(|hsla?\(|#[0-9a-z]{3}`)
	customNameRe  = lazyregexp.New(`--(?:[\w\-]|[^\x00-\x7f])+`)
	newColorRe    = lazyregexp.New(`(?i:hsla|rgba|color|hwb|lab|lch|oklab|oklch)\(`)
)

func withParts(border string) []string {
	return []string{border + "-width", border + "-style", border + "-color"}
}

// lowerCase leaves the names of custom properties as they are.
func lowerCase(value string) string {
	var b strings.Builder
	end := 0
	for _, at := range customNameRe.FindAllStringIndex(value, -1) {
		b.WriteString(strings.ToLower(value[end:at[0]]) + value[at[0]:at[1]])
		end = at[1]
	}
	return b.String() + strings.ToLower(value[end:])
}

// parseBorder finds the width, the style and the color in a value. Those that
// are missing are empty. It takes what it doesn't know, such as var(), for the
// one that is missing.
func (l *longhands) parseBorder(value string) (parts [3]string) {
	if noBorderRe.MatchString(value) {
		return defaultBorder
	}
	words := listSpace(value)
	isStyle := func(word string) bool { return slices.Contains(borderStyles, strings.ToLower(word)) }
	if len(words) > 1 && isStyle(words[1]) && strings.ToLower(words[0]) == "none" {
		parts[0] = "0"
	}
	var unknown []string
	for _, word := range words {
		if i := l.borderPart(word); i >= 0 {
			parts[i] = lowerCase(word)
		} else {
			unknown = append(unknown, word)
		}
	}
	for i := range parts {
		if n := len(unknown); n > 0 && parts[i] == "" && parts[(i+1)%3] != "" && parts[(i+2)%3] != "" {
			parts[i], unknown = unknown[n-1], unknown[:n-1]
		}
	}
	return parts
}

// borderPart says which part of a border a word is, or -1.
func (l *longhands) borderPart(word string) int {
	lower := strings.ToLower(word)
	_, isName := l.ColorNames[lower]
	switch {
	case slices.Contains(borderStyles, lower):
		return 1
	case borderWidthRe.MatchString(word):
		return 0
	case isName, lower == "transparent", lower == "currentcolor", borderColorRe.MatchString(lower):
		return 2
	}
	return -1
}

// isBorder reports whether at least two of the parts are what they should be.
func (l *longhands) isBorder(parts [3]string) bool {
	valid := 0
	for i, part := range parts {
		if part != "" && l.isBorderPart(part, i) {
			valid++
		}
	}
	return valid > 1
}

func (l *longhands) isBorderPart(word string, i int) bool { return l.borderPart(word) == i }

func fullBorder(parts [3]string) string {
	for i := range parts {
		parts[i] = cmp.Or(parts[i], defaultBorder[i])
	}
	return strings.Join(parts[:], " ")
}

// shortBorder leaves out what a border has without it.
func (l *longhands) shortBorder(value string) string {
	parts := l.parseBorder(value)
	if !l.isBorder(parts) {
		return shortSides(listSpace(value))
	}
	short := ""
	for i := 2; i >= 0; i-- {
		part := strings.ToLower(parts[i])
		if part != "" && (part != defaultBorder[i] || i > 0 && strings.ToLower(parts[i-1]) == part) {
			short = parts[i] + " " + short
		}
	}
	return shortSides(listSpace(cmp.Or(jsTrim(short), "none")))
}

// borderColor is the color that a property of a border sets.
func (l *longhands) borderColor(d *Node) string {
	if strings.HasSuffix(d.Prop, "color") {
		return d.Value
	}
	return cmp.Or(l.parseBorder(d.Value)[2], defaultBorder[2])
}

func (l *longhands) splitBorders() {
	l.walk(func(prop string) bool { return len(prop) >= 6 && strings.EqualFold(prop[:6], "border") }, func(d *Node) bool {
		if !l.canSplit(d) {
			return true
		}
		prop := strings.ToLower(d.Prop)
		if prop == "border" || slices.Contains(borderSides, prop) {
			parts := l.parseBorder(d.Value)
			if !l.isBorder(parts) {
				return true
			}
			if prop == "border" {
				for _, side := range borderSides {
					l.add(d, side, d.Value) // which is split next
				}
			} else {
				for i, name := range withParts(prop) {
					l.add(d, name, cmp.Or(parts[i], defaultBorder[i]))
				}
			}
			d.Remove()
		} else if i := slices.Index(partsOfBorder, prop); i >= 0 {
			if hasVar(d.Value) {
				d.Prop = prop
				return true
			}
			names := withSides("border", "-"+borderParts[i])
			for side, value := range fourSides(listSpace(d.Value)) {
				l.add(d, names[side], value)
			}
			d.Remove()
		}
		return true
	})
}

// mostlySame reports whether three sides that touch each other are the same.
func mostlySame(sides [4]string) bool {
	return sides[1] == sides[2] && (sides[0] == sides[1] || sides[2] == sides[3]) ||
		sides[3] == sides[0] && (sides[2] == sides[3] || sides[0] == sides[1])
}

// commonAndOther are the two values that such sides have. hasOther is false if
// all are the same. The original also forgets one that is empty, unless it is the
// one at the top.
func commonAndOther(sides [4]string) (common, other string, hasOther bool) {
	values := uniqStrings(sides[:])
	if len(values) == 1 {
		return values[0], "", false
	}
	if slices.Index(sides[1:], values[0]) < 0 {
		return values[1], values[0], values[1] != ""
	}
	return values[0], values[1], values[1] != ""
}

func (l *longhands) joinBorders() {
	insert := func(before, last *Node, prop, value string) { l.rule.InsertBefore(before, l.with(last, prop, value)) }

	// border-top-width, border-top-style and border-top-color are border-top.
	for _, side := range borderSides {
		l.join(withParts(side), func(found []*Node, last *Node) bool {
			if !canJoin(found, false) || l.anyHack(found) {
				return false
			}
			l.add(last, side, joinedValues(found))
			removeAll(found)
			return true
		})
	}

	// border-top-width, border-right-width and so on are border-width.
	for i, part := range borderParts {
		l.joinSides(withSides("border", "-"+part), partsOfBorder[i])
	}

	// border-top, border-right and so on are border-width, border-style and
	// border-color.
	l.join(borderSides, func(found []*Node, last *Node) bool {
		var parts [3][4]string
		for i, d := range found {
			side := l.parseBorder(d.Value)
			if l.isHack(d) || hasVar(d.Value) || !l.isBorder(side) {
				return false
			}
			for j, value := range side {
				parts[j][i] = cmp.Or(value, defaultBorder[j])
			}
		}
		for i, values := range parts {
			l.add(last, partsOfBorder[i], shortSides(values[:]))
		}
		removeAll(found)
		return true
	})

	// These are border, and one side if that is not as the others.
	sidesOf := func(found []*Node) (sides [4]string) {
		var values [3][4]string
		for i, d := range found {
			values[i] = fourSides(listSpace(d.Value))
		}
		for i := range sides {
			sides[i] = values[0][i] + " " + values[1][i] + " " + values[2][i]
		}
		return sides
	}
	l.join(partsOfBorder, func(found []*Node, last *Node) bool {
		sides := sidesOf(found)
		if l.anyHack(found) || slices.ContainsFunc(sides[:], hasVar) {
			return false
		}
		if mostlySame(sides) && canJoin(found, false) {
			common, other, hasOther := commonAndOther(sides)
			border := l.add(last, "border", common)
			if hasOther {
				l.rule.InsertAfter(border, l.with(last, borderSides[slices.Index(sides[:], other)], other))
			}
			removeAll(found)
			return true
		}
		if len(uniqStrings(sides[:])) == 1 {
			insert(found[2], last, "border", joinedValues(found[:2]))
			removeAll(found[:2])
			return true
		}
		return false
	})

	// If there is no border at some sides, they are border and those sides.
	l.join(partsOfBorder, func(found []*Node, last *Node) bool {
		none := strings.Join(defaultBorder[:], " ")
		sides := sidesOf(found)
		values := uniqStrings(sides[:])
		if l.anyHack(found) || len(values) < 2 || len(values) > 3 || !slices.Contains(values, none) {
			return false
		}
		count := func(value string) (n int) {
			for _, side := range sides {
				if side == value {
					n++
				}
			}
			return n
		}
		slices.SortStableFunc(values, func(a, b string) int { return count(b) - count(a) })
		common := values[0]
		if len(values) == 2 && common == none {
			common = values[1]
		}
		insert(last, last, "border", common)
		for i, side := range sides {
			if side != common {
				insert(last, last, borderSides[i], side)
			}
		}
		removeAll(found)
		return true
	})

	// border-top, border-right and so on are border, and one side.
	l.join(borderSides, func(found []*Node, last *Node) bool {
		var sides [4]string
		for i, d := range found {
			sides[i] = d.Value
			if parts := l.parseBorder(d.Value); l.isBorder(parts) {
				sides[i] = fullBorder(parts)
			}
		}
		if l.anyHack(found) || !mostlySame(sides) {
			return false
		}
		common, other, hasOther := commonAndOther(sides)
		insert(last, last, "border", l.shortBorder(common))
		if hasOther {
			insert(last, last, borderSides[slices.Index(sides[:], other)], l.shortBorder(other))
		}
		removeAll(found)
		return true
	})

	for _, side := range append(slices.Clone(borderSides), "border") {
		for i := range borderParts {
			l.takeOutVar(side, i)
		}
	}
	l.joinWithSide()

	// The side after border can be written in a shorter way.
	l.walk(func(prop string) bool { return prop == "border" }, func(d *Node) bool {
		after := d.Parent.Nodes[d.Parent.Index(d)+1:]
		if len(after) == 0 || after[0].Type != DeclNode {
			return false
		}
		if side := slices.Index(borderSides, after[0].Prop); side >= 0 {
			l.shortenSide(d, after[0], side)
		}
		return true
	})

	isBorder := func(prop string) bool {
		prop = strings.ToLower(prop)
		return prop == "border" || slices.Contains(borderSides, prop)
	}
	l.walk(isBorder, func(d *Node) bool {
		l.takeOutPart(d)
		return true
	})
	l.walk(isBorder, func(d *Node) bool {
		d.Value = l.shortBorder(d.Value)
		return true
	})
	l.walk(func(prop string) bool { return strings.EqualFold(prop, "border-spacing") }, func(d *Node) bool {
		if words := listSpace(d.Value); len(words) > 1 && words[0] == words[1] {
			d.Value = strings.Join(words[1:], " ")
		}
		return true
	})

	var all []string
	for prop := range borderLevels {
		all = append(all, prop)
	}
	l.tidy(all, func(d, last *Node) bool {
		prop := strings.ToLower(d.Prop)
		return borderLevels[prop] > borderLevels[strings.ToLower(last.Prop)] && !hasVar(last.Value) &&
			(strings.Contains(prop, last.Prop) || strings.HasSuffix(prop, last.Prop[strings.LastIndexByte(last.Prop, '-')+1:]))
	}, true)
}

// takeOutVar turns "border-color: red; border: 1px solid var(--a)" around into
// "border: 1px solid red; border-color: var(--a)", for one part of a side or of
// the whole border.
func (l *longhands) takeOutVar(border string, i int) {
	name := withParts(border)[i]
	l.join([]string{border, name}, func(found []*Node, last *Node) bool {
		if last.Prop != border {
			return false
		}
		parts, part := l.parseBorder(last.Value), found[1]
		if !l.isBorder(parts) || !hasVar(parts[i]) || hasVar(part.Value) || !canJoin(found, false) || l.anyHack(found) {
			return false
		}
		l.add(last, name, parts[i])
		parts[i] = part.Value
		last.Value = shortSides(parts[:])
		part.Remove()
		return true
	})
}

// joinWithSide joins a part of three sides with that of the fourth, which has a
// shorthand of its own behind them.
func (l *longhands) joinWithSide() {
	for list := l.named(borderSides); len(list) > 0; {
		last := list[len(list)-1]
		for i, part := range borderParts {
			names := slices.DeleteFunc(withSides("border", "-"+part), func(name string) bool { return name == last.Prop+"-"+part })
			before := l.rule.Nodes[:l.rule.Index(last)]
			for j := len(before) - 1; j >= 0; j-- {
				if before[j].Type == DeclNode && strings.ToLower(before[j].Prop) == "border" {
					before = before[j:]
					break
				}
			}
			var parts []*Node
			for _, n := range before {
				if n.Type == DeclNode && slices.Contains(names, n.Prop) && n.importance() == last.importance() {
					parts = append(parts, n)
				}
			}
			found := lastOf(parts, names)
			if found == nil || l.anyHack(found) {
				continue
			}
			words := listSpace(last.Value)
			word := ""
			if i < len(words) {
				word = words[i]
			}
			var values [4]string
			for j, d := range found {
				values[j] = d.Value
			}
			value := values[0]
			if values[0] != values[1] || values[1] != values[2] {
				// The original puts the fourth side in place of another one.
				if side := slices.Index(borderSides, last.Prop); side >= 0 {
					values[side] = word
				}
				value = shortSides(listSpace(strings.Join(values[:], " ")))
			}
			at := parts[len(parts)-1]
			if word != "" && value == word {
				at = last
				last.Value = strings.Join(slices.Delete(words, i, i+1), " ")
			}
			l.add(at, partsOfBorder[i], value)
			list = without(list, found...)
			removeAll(found)
		}
		list = without(list, last)
	}
}

// shortenSide works on a border and the side behind it that differ in one part
// only. That part can be enough for the side, or the border can go without it.
func (l *longhands) shortenSide(border, next *Node, side int) {
	parts, others := l.parseBorder(border.Value), l.parseBorder(next.Value)
	if !l.isBorder(parts) || !l.isBorder(others) || !canJoin([]*Node{border, next}, true) || l.isHack(border) || l.isHack(next) {
		return
	}
	at := -1
	for i := range parts {
		if parts[i] != others[i] {
			if at >= 0 {
				return
			}
			at = i
		}
	}
	if at < 0 || parts[at] == "" || others[at] == "" {
		return
	}
	partOfSide, partOfBorder := next.Prop+"-"+borderParts[at], partsOfBorder[at]
	sides := fourSides(listSpace(parts[at]))
	sides[side] = others[at]
	allSides := shortSides(sides[:])
	rest := strings.Join(slices.Delete(parts[:], at, at+1), " ")
	now := utf16Len(l.shortBorder(border.Value) + next.Prop + next.Value)
	withPart := utf16Len(border.Value + partOfSide + l.shortBorder(others[at]))
	withRest := utf16Len(rest + partOfBorder + allSides)
	if withPart < withRest && withPart < now {
		next.Prop, next.Value = partOfSide, others[at]
	} else if withRest < withPart && withRest < now {
		border.Value = rest
		next.Prop, next.Value = partOfBorder, allSides
	}
}

// takeOutPart joins a part of a border or of a side with the same part of three
// sides.
func (l *longhands) takeOutPart(d *Node) {
	parts := l.parseBorder(d.Value)
	if !l.isBorder(parts) {
		return
	}
	side := slices.Index(borderSides, d.Prop)
	if side < 0 {
		side = 3 // as in the original
	}
	for i, part := range borderParts {
		names := slices.Delete(withSides("border", "-"+part), side, side+1)
		l.join(append([]string{d.Prop}, names...), func(found []*Node, _ *Node) bool {
			if !slices.Contains(found, d) || parts[i] == "" {
				return false
			}
			others := without(found, d)
			if slices.ContainsFunc(others, func(o *Node) bool { return strings.ToLower(o.Value) != strings.ToLower(parts[i]) }) {
				return false
			}
			removeAll(others)
			l.add(d, partsOfBorder[i], parts[i])
			parts[i] = ""
			return false
		})
		d.Value = strings.Join(parts[:], " ")
	}
}
