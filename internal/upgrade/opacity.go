package upgrade

import (
	"cmp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Opacity replaces `bg-black bg-opacity-50` by `bg-black/50`: Tailwind 4 has no classes such
// as bg-opacity-50, so without this the colour would not be transparent any more. Tailwind's
// own tool leaves them there and says nothing.
type Opacity struct {
	Prefix, Separator string
	// Sets reports whether a class of Tailwind 3 sets a variable such as `--tw-bg-opacity`
	// to 1, which every color does that takes an opacity.
	Sets func(class, variable string) bool
	// Colors reports whether a class of Tailwind 3 gives a value to the property that the
	// variable is for, such as background-color.
	Colors func(class, property string) bool
	// Order3 and Order4 compare how late the rules for two variants come, such as `hover` and
	// `dark`, in each version.
	Order3, Order4 func(a, b string) int
}

var opacityName = lazyregexp.New(`^(bg|text|border|divide|ring|placeholder)-opacity-(.+)$`)

// opacityProperties are what the color of each group is for.
var opacityProperties = map[string]string{
	"bg": "background-color", "text": "color", "border": "border-color", "divide": "border-color",
	"ring": "--tw-ring-color", "placeholder": "color",
}

type shade struct {
	*Class
	variants string   // with the separator at the end
	needs    []string // the variants, and the branch
	base     string   // without variants and `!`
	bang     bool
	value    string // of an opacity
	takes    bool   // whether an opacity changes the color
}

func (o *Opacity) split(c *Class) shade {
	s := shade{Class: c}
	s.variants, s.base = CutVariants(cmpNew(c), o.Separator)
	if s.base, s.bang = strings.CutPrefix(s.base, "!"); s.bang {
		s.base = strings.TrimPrefix(s.base, "!")
	}
	for rest := s.variants; rest != ""; {
		first, after := rest, ""
		if i := variantEnd(rest, o.Separator); i > 0 {
			first, after = rest[:i], rest[i+len(o.Separator):]
		}
		s.needs = append(s.needs, first)
		rest = after
	}
	if c.Branch != 0 {
		s.needs = append(s.needs, branchName(c.Branch))
	}
	return s
}

// cmpNew is the name that a class has by now.
func cmpNew(c *Class) string {
	if c.Changed {
		return c.New
	}
	return c.Name
}

func branchName(branch int) string { return "branch " + string(rune(branch)) }

func variantEnd(text, separator string) int {
	first, _ := cutFirstVariant(text, separator)
	return first
}

// CutFirstVariant cuts the first of the variants at the start of a class.
func CutFirstVariant(text, separator string) (variant, rest string) {
	at, ok := cutFirstVariant(text, separator)
	if !ok {
		return text, ""
	}
	return text[:at], text[at+len(separator):]
}

// cutFirstVariant returns where the first separator is that is not in brackets.
func cutFirstVariant(text, separator string) (at int, ok bool) {
	depth := 0
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '[' || c == '(':
			depth++
		case c == ']' || c == ')':
			depth--
		case depth == 0 && strings.HasPrefix(text[i:], separator):
			return i, true
		}
	}
	return 0, false
}

// Upgrade is for [Element].
func (o *Opacity) Upgrade(classes []*Class, note func(c *Class, message string)) {
	var groups []string
	for _, c := range classes {
		if s := o.split(c); !strings.Contains(cmpNew(c), " ") {
			if name, ok := strings.CutPrefix(s.base, o.Prefix); ok {
				if m := opacityName.FindStringSubmatch(name); m != nil && !slices.Contains(groups, m[1]) {
					groups = append(groups, m[1])
				}
			}
		}
	}
	for _, group := range groups {
		o.group(group, classes, note)
	}
}

func (o *Opacity) group(group string, classes []*Class, note func(c *Class, message string)) {
	variable := "--tw-" + group + "-opacity"
	var colors, opacities []shade
	for _, c := range classes {
		if strings.Contains(cmpNew(c), " ") || c.Changed && c.New == "" {
			continue
		}
		s := o.split(c)
		name, ok := strings.CutPrefix(s.base, o.Prefix)
		if m := opacityName.FindStringSubmatch(name); ok && m != nil {
			if m[1] == group {
				s.value = m[2]
				opacities = append(opacities, s)
			}
			continue
		}
		if o.Sets(cmpNew(c), variable) {
			s.takes = true
			colors = append(colors, s)
		} else if o.Colors(cmpNew(c), opacityProperties[group]) && strings.HasPrefix(name, group+"-") {
			colors = append(colors, s)
		}
	}
	if !slices.ContainsFunc(colors, func(s shade) bool { return s.takes }) {
		for _, s := range opacities {
			if len(colors) > 0 {
				s.Replace("") // it had no effect on these
			} else {
				note(s.Class, "Tailwind 4 has no "+s.Name+". Add /"+s.value+" to the class for the color, which is not here")
			}
		}
		return
	}

	// What the element looks like for each set of variants that can be on
	states := [][]string{{}}
	for _, s := range slices.Concat(colors, opacities) {
		for _, state := range slices.Clone(states) {
			if both := union(state, s.needs); !slices.ContainsFunc(states, func(other []string) bool { return slices.Equal(other, both) }) {
				states = append(states, both)
			}
		}
		if len(states) > 200 {
			break
		}
	}
	slices.SortStableFunc(states, func(a, b []string) int { return len(a) - len(b) })
	possible := states[:0]
	for _, state := range states {
		branches := 0
		for _, need := range state {
			if strings.HasPrefix(need, "branch ") {
				branches++
			}
		}
		if branches < 2 {
			possible = append(possible, state)
		}
	}
	states = possible

	type look struct {
		color   int // -1 for none
		opacity string
	}
	last := func(list []shade, state []string, order func(a, b string) int) int {
		found := -1
		for i, s := range list {
			if isSubset(s.needs, state) && (found < 0 || o.compare(list[found], s, order) <= 0) {
				found = i
			}
		}
		return found
	}
	before := func(state []string) look {
		color := last(colors, state, o.Order3)
		if color < 0 || !colors[color].takes {
			return look{color, ""}
		}
		// The last one that sets the variable wins, and in the same place an opacity does
		setter := -1
		for i, c := range colors {
			if c.takes && isSubset(c.needs, state) && (setter < 0 || o.compare(colors[setter], c, o.Order3) <= 0) {
				setter = i
			}
		}
		opacity := last(opacities, state, o.Order3)
		if opacity < 0 || o.compare(opacities[opacity], colors[setter], o.Order3) < 0 {
			return look{color, ""}
		}
		return look{color, opacities[opacity].value}
	}

	type now struct {
		shade
		look
	}
	var after []now
	for i, c := range colors {
		l := look{i, ""}
		if own := before(c.needs); own.color == i {
			l = own
		}
		after = append(after, now{c, l})
	}
	extra := map[*Class][]string{}
	current := func(state []string) look {
		found := -1
		for i, n := range after {
			if isSubset(n.needs, state) && (found < 0 || o.compare(after[found].shade, n.shade, o.Order4) <= 0) {
				found = i
			}
		}
		if found < 0 {
			return look{-1, ""}
		}
		return after[found].look
	}
	same := func(a, b look) bool {
		return a == b || a.color >= 0 && b.color >= 0 && a.opacity == b.opacity && colors[a.color].base == colors[b.color].base
	}
	isClean := true
	for _, state := range states {
		want := before(state)
		if want.color < 0 || same(want, current(state)) {
			continue
		}
		// One more class for this state, in the place of an opacity that is on in it
		i := last(opacities, state, o.Order3)
		if i < 0 {
			isClean = false
			break
		}
		at := opacities[i]
		var variants []string
		for _, need := range state {
			if !strings.HasPrefix(need, "branch ") {
				variants = append(variants, need)
			} else if at.Branch == 0 || need != branchName(at.Branch) {
				isClean = false
			}
		}
		s := shade{Class: at.Class, base: colors[want.color].base, bang: colors[want.color].bang, needs: state}
		for _, v := range variants {
			s.variants += v + o.Separator
		}
		after = append(after, now{s, want})
		extra[at.Class] = append(extra[at.Class], o.name(s, want.opacity))
		if !isClean {
			break
		}
	}
	for _, state := range states {
		if want := before(state); want.color >= 0 && !same(want, current(state)) {
			isClean = false
		}
	}
	if !isClean {
		for _, s := range opacities {
			note(s.Class, "Tailwind 4 has no "+s.Name+". Which color it is for depends on more than one condition, so /"+s.value+" has to go there by hand")
		}
		return
	}
	for i, c := range colors {
		if l := after[i].look; l.opacity != "" {
			c.Replace(o.name(c, l.opacity))
		}
	}
	for _, s := range opacities {
		s.Replace(strings.Join(extra[s.Class], " "))
	}
}

func (o *Opacity) name(s shade, opacity string) string {
	bang := ""
	if s.bang {
		bang = "!"
	}
	if opacity != "" && opacity != "100" {
		opacity = "/" + opacity
	} else {
		opacity = ""
	}
	return s.variants + bang + s.base + opacity
}

// compare says which of two classes has its rule later.
func (o *Opacity) compare(a, b shade, order func(a, b string) int) int {
	if a.bang != b.bang {
		return cmp.Compare(boolInt(a.bang), boolInt(b.bang))
	}
	return order(strings.TrimSuffix(a.variants, o.Separator), strings.TrimSuffix(b.variants, o.Separator))
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// union returns the words of both lists, those of the first one first.
func union(a, b []string) []string {
	all := slices.Clone(a)
	for _, s := range b {
		if !slices.Contains(all, s) {
			all = append(all, s)
		}
	}
	return all
}

func isSubset(a, b []string) bool {
	return !slices.ContainsFunc(a, func(s string) bool { return !slices.Contains(b, s) })
}
