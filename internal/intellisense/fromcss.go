package intellisense

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/culori"
	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
)

// This file finds the classes that do the same as some CSS.

// declaration is one that somebody asks for.
type declaration struct {
	property, value string // as it is written
	sets            settings
	written         []string // the values of sets as they are written
}

func (s *System) declaration(property, value string) declaration {
	d := declaration{property: property, value: value}
	d.sets, d.written = s.expand(property, value)
	return d
}

// setBy returns the classes that do something, among other things.
func (s *System) setBy(set setting) []*entry { return s.setIn(pagePart{}, set) }

// setIn returns the classes that do something in a part of the page.
func (s *System) setIn(part pagePart, set setting) []*entry {
	all := s.withSets()
	known := s.settings[part]
	if known == nil {
		known = map[setting][]*entry{}
		for i := range all {
			k := &all[i]
			for _, set := range k.sets {
				known[set] = append(known[set], k)
			}
			if k.usual == nil {
				continue
			}
			for _, set := range s.doneIn(part, k) {
				if !slices.Contains(k.sets, set) {
					known[set] = append(known[set], k)
				}
			}
		}
		if s.settings == nil {
			s.settings = map[pagePart]map[setting][]*entry{}
		}
		s.settings[part] = known
	}
	return known[set]
}

// doneIn returns what a class does in a part of the page.
func (s *System) doneIn(part pagePart, k *entry) settings {
	switch {
	case k.usual == nil: // the same everywhere
		return k.sets
	case part == pagePart{}:
		return k.usual
	}
	does, ok := k.inParts[part]
	if !ok {
		all, there := s.settingsIn(part, s.nested(s.written(k.name)))
		if does = there; does == nil {
			does = all
		}
		if k.inParts == nil {
			k.inParts = map[pagePart]settings{}
		}
		k.inParts[part] = does
	}
	return does
}

// chooser looks for the classes that do what somebody wants of an element in one state.
type chooser struct {
	*System
	wanted  map[string]string // by property
	before  map[string]string // what else an element has on all sides, where one side is different
	height  string            // line-height as it is written, if wanted has it in pixels
	missing map[string]bool   // the properties that no class sets yet
	classes []chosen
	// isOnOther says that no class has the background that is wanted
	isOnOther bool
	surroundings
	note func(string)
}

// chosen is a class, and which of the settings it is there for.
type chosen struct {
	Found
	sets settings
	in   func(part pagePart) settings // what it does in a part of the page
}

func (c *chooser) setBy(set setting) []*entry { return c.setIn(c.part, set) }

func (c *chooser) take(f Found, sets settings, in func(part pagePart) settings) {
	c.classes = append(c.classes, chosen{f, sets, in})
	for _, set := range sets {
		if value, ok := c.before[set.property]; !ok || value != set.value || c.wanted[set.property] == value {
			delete(c.missing, set.property)
		}
	}
}

// lacks reports whether a part of a declaration is still missing.
func (c *chooser) lacks(d declaration) bool {
	return slices.ContainsFunc(d.sets, func(set setting) bool { return c.missing[set.property] })
}

// covers says how much of what is missing a class does, or 0 if it does something else. One for
// all sides may do something else on a side for which a class is still missing: p-4 pl-8.
func (c *chooser) covers(sets settings) (n int) {
	others := 0
	for _, set := range sets {
		isMissing := c.missing[set.property]
		switch c.wanted[set.property] {
		case set.value:
			if isMissing {
				n++
			}
		case "":
			return 0
		default:
			if !isMissing || c.before[set.property] != set.value {
				return 0
			}
			others++
		}
	}
	if n <= others { // px-8 py-4 says more than p-4 px-8
		return 0
	}
	return n
}

// best returns the classes that do the most of what is missing, the best one first, and what they
// do. Those that go by the theme of a page count as they are in the part of it that this is about.
func (c *chooser) best() (best []*entry, does settings) {
	most := 0
	seen := map[*entry]bool{}
	for _, property := range sortedKeys(c.missing) {
		for _, k := range c.setBy(setting{property, c.wanted[property]}) {
			if seen[k] {
				continue
			}
			seen[k] = true
			for _, sets := range []settings{k.sets, c.doneIn(c.part, k)} {
				n := c.covers(sets)
				if n == 0 || c.missing["background-color"] && !c.isOnOther && sets[0].property == "color" { // which goes by what is behind it
					continue
				}
				switch isSame := slices.Equal(sets, does); {
				case n > most, n == most && !isSame && c.isBetter(k, best[0], sets[0].property):
					best, does, most = []*entry{k}, sets, n
				case n == most && isSame:
					best = append(best, k)
				}
				break
			}
		}
	}
	if len(best) > 0 {
		slices.SortStableFunc(best, c.compare(does[0].property))
	}
	return best, does
}

// compare sorts classes for a property, the best one first.
func (c *chooser) compare(property string) func(a, b *entry) int {
	return func(a, b *entry) int {
		if c.isBetter(a, b, property) {
			return -1
		} else if c.isBetter(b, a, property) {
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	}
}

// known returns what a class does in the parts of the page.
func (c *chooser) known(k *entry) func(part pagePart) settings {
	return func(part pagePart) settings { return c.doneIn(part, k) }
}

// made is known for a class with a value of its own.
func (c *chooser) made(name string) func(part pagePart) settings {
	return func(part pagePart) settings {
		all, there := c.settingsIn(part, c.nested(name))
		if there != nil {
			return there
		}
		return all
	}
}

// isRightThere reports whether a class does what is wanted in the other parts of the page too.
func (c *chooser) isRightThere(sets settings, in func(part pagePart) settings) bool {
	return !slices.ContainsFunc(c.there, func(there inPart) bool {
		does := in(there.part)
		return slices.ContainsFunc(sets, func(set setting) bool {
			if there.apart[set.property] {
				return false
			}
			wanted, ok := there.wanted[set.property]
			if !ok {
				if wanted = c.wanted[set.property]; wanted == set.value {
					return false
				}
			}
			at := does.at(set.property)
			return at < 0 || does[at].value != wanted
		})
	})
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// isBetter reports whether a class is to be preferred to another one. What the project uses most
// says more than any name.
func (c *chooser) isBetter(k, other *entry, property string) bool {
	if k.isExtra != other.isExtra {
		return other.isExtra
	}
	if isRight := c.isRightThere(k.sets, c.known(k)); isRight != c.isRightThere(other.sets, c.known(other)) {
		return isRight
	}
	if isNegative := strings.HasPrefix(k.Name, "-"); isNegative != strings.HasPrefix(other.Name, "-") { // both are 0
		return !isNegative
	}
	used := func(k *entry) int {
		if c.Used == nil {
			return 0
		}
		return c.Used(k.Name)
	}
	rank, otherRank := c.rank(k, property), c.rank(other, property)
	switch {
	case (rank == notMeant) != (otherRank == notMeant):
		return otherRank == notMeant
	case (rank == belongs) != (otherRank == belongs):
		return rank == belongs
	}
	return cmp.Or(used(k)-used(other), rank-otherRank, cmp.Compare(k.score, other.score)) > 0
}

const (
	notMeant = 0 // the rank of a class with the name of a color for something else
	belongs  = 5 // and with that of the text on what is behind it
)

// rank says how good the name of a class is for a property. A project has names for its colors,
// fonts and corners so that they are used, but one for 16px need not be meant for each gap of 16px.
func (c *chooser) rank(k *entry, property string) int {
	const spacing, tailwinds, named, meant = 1, 2, 3, 4
	if k.ownValue == "" {
		return tailwinds
	}
	value := k.ownValue
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(word string) bool { return strings.Contains(value, word) })
	}
	switch property {
	case "color", "fill", "stroke", "caret-color", "text-decoration-color":
		switch on := c.on; { // as shadcn, daisyUI and Material name them
		case on != "" && slices.Contains([]string{on + "-foreground", on + "-content", on + "-text", "on-" + on}, value):
			return belongs
		case slices.Contains([]string{"foreground", "muted-foreground", "base-content", "on-surface", "on-background", "text"}, value), strings.HasPrefix(value, "text-"):
			return meant
		case has("foreground", "content", "on-", "background", "base-", "card", "popover", "surface"): // text on another color, or no text
			return notMeant
		}
		return named
	case "font-family", "font-size", "font-weight", "letter-spacing", "line-height", "box-shadow":
		return named
	}
	switch isLine := strings.HasPrefix(property, "border-") || strings.HasPrefix(property, "outline-") || strings.HasPrefix(property, "ring-"); {
	case strings.HasSuffix(property, "-radius"):
		return named
	case isLine && strings.HasSuffix(property, "-color"):
		if has("border", "outline", "input", "ring") {
			return meant
		}
		return named
	case strings.HasSuffix(property, "-color"): // of the background
		if has("foreground", "content", "border", "outline", "text", "input", "ring") || strings.HasPrefix(value, "on-") {
			return notMeant
		}
		return meant
	}
	return spacing
}

// classesFor returns the classes for some declarations. note is told what is not quite the same.
func (s *System) classesFor(asked []declaration, around surroundings, note func(string)) *chooser {
	c := &chooser{System: s, wanted: map[string]string{}, before: map[string]string{}, missing: map[string]bool{}, surroundings: around, note: note}
	asked = withLines(s.withoutPrefixes(asked))
	last := map[string]int{}
	for i, d := range asked {
		for _, set := range d.sets {
			if value := c.wanted[set.property]; value != "" && isBoxed(set.property) {
				c.before[set.property] = value
			}
			c.wanted[set.property] = set.value // what is set again further down is not wanted
			c.missing[set.property] = true
			last[set.property] = i
		}
	}
	c.oneOther()
	for i := range asked {
		d := &asked[i]
		sets, written := settings(nil), []string(nil)
		for k, set := range d.sets {
			if last[set.property] == i && d.sets[k:].at(set.property) == 0 {
				sets, written = append(sets, set), append(written, d.written[k])
			}
		}
		d.sets, d.written = sets, written
	}
	if size := c.wanted["font-size"]; size != "" && c.wanted["line-height"] != "" {
		c.height = c.wanted["line-height"]
		c.wanted["line-height"] = heightOf(c.height, size)
	}
	c.useNames()
	c.textWithHeight()
	for len(c.missing) > 0 {
		best, does := c.best()
		if len(best) == 0 && c.missing["background-color"] && !c.isOnOther {
			c.isOnOther = true
			continue
		}
		if len(best) == 0 {
			break
		}
		f := s.found(best[0])
		const most = 6
		isRight := c.isRightThere(best[0].sets, c.known(best[0]))
		for _, k := range best[1:] {
			if !k.isExtra && len(f.Same) < most && c.isRightThere(k.sets, c.known(k)) == isRight {
				f.Same = append(f.Same, s.written(k.name))
			}
		}
		if does[0].property == "background-color" {
			c.on = best[0].ownValue
		}
		c.take(f, does, c.known(best[0]))
	}
	if c.missing["font-size"] && c.missing["line-height"] {
		c.wanted["line-height"] = c.height
		if best, does := c.best(); len(best) > 0 {
			c.take(s.found(best[0]), does, c.known(best[0]))
		}
	}
	for _, d := range asked {
		for c.lacks(d) {
			f, sets := c.madeFor(d)
			if f.Name == "" { // all of it in one class then
				c.classes = slices.DeleteFunc(c.classes, func(k chosen) bool {
					return !slices.ContainsFunc(k.sets, func(set setting) bool { return d.sets.at(set.property) < 0 })
				})
				f, sets = Found{Name: cmp.Or(c.wholeFor(d), s.arbitrary(d))}, d.sets
				if f.Name == "" {
					note("no class can do " + d.property + ": " + d.value)
					for _, set := range sets {
						delete(c.missing, set.property)
					}
					break
				}
				f.Rule = s.Rule(f.Name)
			}
			f.Near = c.near(d.sets, len(asked) == 1)
			c.take(f, sets, c.made(f.Name))
		}
	}
	// In the order of what was asked for
	place := func(k chosen) int {
		return slices.IndexFunc(asked, func(d declaration) bool {
			return slices.ContainsFunc(d.sets, func(set setting) bool { return k.sets.at(set.property) >= 0 })
		})
	}
	slices.SortStableFunc(c.classes, func(a, b chosen) int { return cmp.Or(place(a)-place(b), len(a.Name)-len(b.Name)) })
	return c
}

// oneOther takes note of what three sides or corners have, if only the fourth one is different:
// m-0 mb-4 says the same as mt-0 mx-0 mb-4.
func (c *chooser) oneOther() {
	for _, pattern := range append(slices.Collect(maps.Values(boxes)), "border-*-radius") {
		names := sides
		if pattern == "border-*-radius" {
			names = corners
		}
		with := map[string][]string{}
		for _, name := range names {
			property := strings.Replace(pattern, "*", name, 1)
			with[c.wanted[property]] = append(with[c.wanted[property]], property)
		}
		if len(with) != 2 || with[""] != nil {
			continue
		}
		for value, properties := range with {
			for other, one := range with {
				if len(properties) == 3 && other != value {
					c.before[one[0]] = value
				}
			}
		}
	}
}

// withLines leaves out that a line is solid, as all are with Tailwind if no class says something
// else. If there is one only on some sides, the others have none because it is 0 wide.
func withLines(asked []declaration) []declaration {
	last, isWide := map[string]string{}, map[string]bool{} // the style of each side, and if it has a width
	for _, d := range asked {
		for _, set := range d.sets {
			switch side, what := borderOf(set.property); what {
			case "style":
				last[side] = set.value
			case "width":
				isWide[side] = true
			}
		}
	}
	hasNone, hasLine := false, false
	for _, style := range last {
		hasNone, hasLine = hasNone || style == "none", hasLine || style != "none"
	}
	isMixed := hasNone && hasLine
	now := map[string]string{}
	for i := range asked {
		d := &asked[i]
		sets, written := settings(nil), []string(nil)
		for k, set := range d.sets {
			value := d.written[k]
			if side, what := borderOf(set.property); what == "style" {
				switch {
				case set.value == "none" && isMixed:
					set, value = setting{"border-" + side + "-width", "0"}, "0"
				case set.value == "solid" && isWide[side] && cmp.Or(now[side], "solid") == "solid":
					continue
				default:
					now[side] = set.value
				}
			}
			sets, written = append(sets, set), append(written, value)
		}
		d.sets, d.written = sets, written
	}
	return asked
}

// borderOf returns top and width for border-top-width.
func borderOf(property string) (side, what string) {
	if rest, ok := strings.CutPrefix(property, "border-"); ok {
		if side, what, _ = strings.Cut(rest, "-"); slices.Contains(sides[:], side) && (what == "width" || what == "color" || what == "style") {
			return side, what
		}
	}
	return "", ""
}

// isBoxed reports whether a property is about one side or corner of an element. The class for one
// of them comes after those for several in Tailwind's order, so that it wins.
func isBoxed(property string) bool {
	return slices.ContainsFunc(sides[:], func(side string) bool {
		return property == side || strings.Contains(property, "-"+side) // also border-top-left-radius
	})
}

// withoutPrefixes leaves out the declarations for older browsers, such as -webkit-user-select next to
// user-select, and takes a class that sets the property without the prefix.
func (s *System) withoutPrefixes(asked []declaration) (all []declaration) {
	for _, d := range asked {
		if isPrefixed(d.property) {
			property := withoutPrefix(d.property)
			if slices.ContainsFunc(asked, func(other declaration) bool { return strings.EqualFold(other.property, property) }) {
				continue
			}
			isNamed := func(sets settings) bool {
				return !slices.ContainsFunc(sets, func(set setting) bool { return len(s.setBy(set)) == 0 })
			}
			if other := s.declaration(property, d.value); !isNamed(d.sets) && isNamed(other.sets) {
				d = other
			}
		}
		all = append(all, d)
	}
	return all
}

var columnsRe = lazyregexp.New(`^repeat\((\d+),1fr\)$`)

// useNames wants what Tailwind has a name for in place of what is nearly the same, and says so.
func (c *chooser) useNames() {
	if properties := c.wanted["transition-property"]; properties != "" {
		if len(c.setBy(setting{"transition-property", properties})) == 0 {
			c.useTransition(properties)
		}
		// The ones that all these classes have
		for _, property := range []string{"transition-duration", "transition-timing-function"} {
			if value := c.wanted[property]; value == c.usualTransition(property) || value == "ease" {
				delete(c.missing, property)
			}
		}
	}
	if easing := c.wanted["transition-timing-function"]; strings.HasPrefix(easing, "ease-") {
		if nodes := c.nested(c.Prefix + easing); len(nodes) > 0 {
			if sets, _ := c.settingsOf(nodes); len(sets) == 1 && sets[0].property == "transition-timing-function" && sets[0].value != easing {
				c.wanted[sets[0].property] = sets[0].value
				c.note(easing + " is " + strings.ReplaceAll(sets[0].value, ",", ", ") + " in Tailwind, which is not quite the same as in CSS")
			}
		}
	}
	if isRound := !slices.ContainsFunc(corners[:], func(corner string) bool { return c.wanted["border-"+corner+"-radius"] != "50%" }); isRound {
		for _, corner := range corners {
			c.wanted["border-"+corner+"-radius"] = "9999px"
		}
		c.note("rounded-full is round at its ends, and 50% is an ellipse. They are the same for an element that is as wide as high")
	}
	for _, property := range []string{"grid-template-columns", "grid-template-rows"} {
		if m := columnsRe.FindStringSubmatch(c.wanted[property]); m != nil {
			if same := "repeat(" + m[1] + ",minmax(0,1fr))"; len(c.setBy(setting{property, same})) > 0 {
				c.wanted[property] = same
				c.note("Tailwind has repeat(" + m[1] + ", minmax(0, 1fr)) for repeat(" + m[1] + ", 1fr), where nothing in a column makes it wider than the others")
			}
		}
	}
	if c.Version == 3 {
		return
	}
	for _, property := range sortedKeys(c.missing) {
		color := c.wanted[property]
		if len(color) < len("#rrggbb") || color[0] != '#' || len(c.setBy(setting{property, color})) > 0 {
			continue
		}
		name := olderColors()[color[:7]]
		if name == "" || c.Values.Variable == nil {
			continue
		}
		value, _ := c.Values.Variable("--color-" + name)
		is, ok := ReadColor(value)
		if ok && is.Hex() != color[:7] && len(c.setBy(setting{property, is.Hex()})) > 0 {
			c.wanted[property] = is.Hex() + color[7:]
			c.note(name + " is " + color[:7] + " in Tailwind 3 and " + is.Hex() + " in this project")
		}
	}
}

// useTransition takes the class with the fewest properties that has all of those wanted, such as
// transition-colors for background-color.
func (c *chooser) useTransition(properties string) {
	wanted, best, fewest := strings.Split(properties, ","), "", math.MaxInt
	for _, k := range c.withSets() {
		if len(k.sets) != 1 || k.sets[0].property != "transition-property" || k.isExtra {
			continue
		}
		has := strings.Split(k.sets[0].value, ",")
		hasAll := !slices.ContainsFunc(wanted, func(property string) bool { return !slices.Contains(has, property) })
		if hasAll && len(has) < fewest {
			best, fewest = k.sets[0].value, len(has)
		}
	}
	if best != "" {
		c.wanted["transition-property"] = best
	}
}

// usualTransition returns how long all transitions take, or how they go, if no class says so.
func (c *chooser) usualTransition(property string) string {
	name := "transition"
	if c.isApart() || c.Version == 3 {
		name = c.Prefix + name
	}
	for _, n := range c.nested(name) {
		if n.Type == "decl" && n.Prop == property {
			value := replaceVariables(n.Value, true, func(r reference) (string, bool) { return r.fallback, r.hasFallback })
			if sets, _ := c.expand(property, value); len(sets) == 1 {
				return sets[0].value
			}
		}
	}
	return ""
}

// olderColors returns the names of Tailwind 3's colors by what they are. Tailwind 4 has the same
// names for slightly different ones.
var olderColors = sync.OnceValue(func() map[string]string {
	names := map[string]string{}
	palette := tailwind.Colors()
	for _, name := range tailwindColors {
		shades, _ := palette.Get(name)
		if shades, ok := shades.(*tailwind.Obj); ok {
			for shade, color := range shades.All() {
				if color, ok := color.(string); ok {
					names[strings.ToLower(color)] = name + "-" + shade
				}
			}
		}
	}
	return names
})

// tailwindColors are the colors that have shades.
var tailwindColors = []string{
	"slate", "zinc", "neutral", "stone", "gray", "red", "orange", "amber", "yellow", "lime", "green", "emerald", "teal",
	"cyan", "sky", "blue", "indigo", "violet", "purple", "fuchsia", "pink", "rose",
}

// textWithHeight takes a class such as text-sm/6 for a size whose own class has another height of a
// line.
func (c *chooser) textWithHeight() {
	size, height := setting{"font-size", c.wanted["font-size"]}, c.wanted["line-height"]
	if !c.missing["font-size"] || !c.missing["line-height"] {
		return
	}
	var best *entry
	for _, k := range c.setBy(size) {
		if c.covers(k.sets) == 2 {
			return
		}
		if len(k.sets) == 2 && k.sets[0] == size && !k.isExtra && (best == nil || c.isBetter(k, best, size.property)) {
			best = k
		}
	}
	if best == nil {
		return
	}
	var names []string
	for _, k := range c.setBy(setting{"line-height", c.height}) {
		if rootOf(k.Name) == c.leading() && len(k.sets) == 1 {
			names = append(names, k.Name[len(c.leading())+1:])
		}
	}
	if pixels, err := strconv.ParseFloat(strings.TrimSuffix(height, "px"), 64); err == nil && height == c.height {
		names = append(names, jsmath.Format(pixels/4))
	}
	for _, name := range append(names, "["+c.height+"]") {
		name = c.written(best.name) + "/" + name
		nodes := c.nested(name)
		if does, _ := c.settingsOf(nodes); c.covers(does) == 2 {
			c.take(Found{Name: name, Rule: c.shown().oneLine(nodes)}, does, c.made(name))
			return
		}
	}
}

// leading is what the classes for the height of a line start with.
func (c *chooser) leading() string {
	if c.Version == 3 {
		return c.Prefix + "leading"
	}
	return "leading"
}

// wholeFor returns the class with all of a value that has several parts, such as
// bg-[linear-gradient(135deg,#000,#fff)], or "".
func (c *chooser) wholeFor(d declaration) string {
	var names []string
	if root := map[string]string{"background": "bg", "background-image": "bg", "transform": "transform"}[d.property]; root != "" {
		names = []string{root + "-[" + inBracketsShort(d.value) + "]", root + "-[" + inBrackets(d.value) + "]"}
	}
	if isIdentifier(d.value) {
		names = append(names, d.property+"-"+d.value) // filter-none
	}
	for _, name := range names {
		if c.isApart() || c.Version == 3 {
			name = c.Prefix + name
		}
		if does, _ := c.settingsOf(c.nested(name)); slices.Equal(does, d.sets) {
			return name
		}
	}
	return ""
}

// arbitrary returns the class for any declaration, such as [padding:17px], or "".
func (s *System) arbitrary(d declaration) string {
	class := "[" + d.property + ":" + inBrackets(d.value) + "]"
	if s.isApart() {
		class = s.Prefix + class
	}
	if len(s.CSS(class)) == 0 {
		return ""
	}
	return class
}

// inBrackets writes a value as it is in a class name.
func inBrackets(value string) string {
	value = strings.ReplaceAll(oneSpaced(strings.TrimSpace(value)), "_", `\_`)
	if !strings.Contains(value, "'") { // a class name is between the others in a page
		value = strings.ReplaceAll(value, `"`, "'")
	}
	return strings.ReplaceAll(strings.ReplaceAll(value, ", ", ","), " ", "_")
}

var operatorRe = lazyregexp.New(`_([+*/-])_`)

// inBracketsShort is inBrackets without the spaces in calc(), which Tailwind writes itself.
func inBracketsShort(value string) string {
	value = inBrackets(value)
	if name, start := functionName(value); start > 0 && slices.Contains([]string{"calc", "min", "max", "clamp"}, name) {
		return replaceAll(operatorRe, value, func(m []string) string { return m[1] })
	}
	return value
}

// madeFor returns the class with a value of its own, such as p-4.5 or p-[17px], that does the most
// of a declaration.
func (c *chooser) madeFor(d declaration) (best Found, sets settings) {
	most, isRight := 0, false
	seen := map[[2]string]bool{}
	for i, set := range d.sets {
		if !c.missing[set.property] {
			continue
		}
		set.value = c.wanted[set.property]
		for _, root := range c.rootsFor(set.property) {
			if seen[[2]string{root, set.value}] {
				continue
			}
			seen[[2]string{root, set.value}] = true
			for _, name := range c.madeUp(root, set, d.written[i]) {
				if c.isApart() {
					name = c.Prefix + name
				}
				nodes := c.nested(name)
				does, there := c.settingsIn(c.part, nodes)
				n := c.covers(does)
				if n == 0 {
					does, n = there, c.covers(there)
				}
				if n == 0 {
					continue
				}
				isRightToo := c.isRightThere(does, c.made(name))
				if n > most || n == most && isRightToo && !isRight {
					best, sets, most, isRight = Found{Name: name, Rule: c.shown().oneLine(nodes)}, does, n, isRightToo
				}
				if isRightToo {
					break
				}
			}
		}
	}
	return best, sets
}

// rootsFor returns what the classes that set a property start with, the ones used most first.
func (s *System) rootsFor(property string) []string {
	if s.roots == nil {
		s.roots = map[string][]string{}
		scores := map[string]map[string]float32{}
		for _, k := range s.withSets() {
			root := rootOf(k.Name)
			if root == "" || k.kind != AClass {
				continue
			}
			for _, set := range k.sets {
				if scores[set.property] == nil {
					scores[set.property] = map[string]float32{}
				}
				if _, ok := scores[set.property][root]; !ok {
					s.roots[set.property] = append(s.roots[set.property], root)
				}
				scores[set.property][root] += k.score
			}
		}
		for property, roots := range s.roots {
			slices.SortStableFunc(roots, func(a, b string) int { return cmp.Compare(scores[property][b], scores[property][a]) })
		}
	}
	return s.roots[property]
}

// kindsOf are what a value can be called where it does not say what it is: bg-[position:10px_20px].
var kindsOf = map[string]string{
	"font-size": "length", "color": "color", "font-family": "family-name", "font-weight": "weight", "stroke": "color", "stroke-width": "length",
	"background-size": "length", "background-position": "position", "background-image": "image", "background-color": "color",
	"gradient-from": "color", "gradient-via": "color", "gradient-to": "color", "text-decoration-thickness": "length",
}

func kindOf(property string) string {
	if kind := kindsOf[property]; kind != "" {
		return kind
	}
	switch {
	case strings.HasSuffix(property, "-color"):
		return "color"
	case strings.HasSuffix(property, "-width"), property == "outline-offset":
		return "length"
	}
	return ""
}

// madeUp returns the names that a class can have for a value, the best first. written is how
// somebody wrote it.
func (c *chooser) madeUp(root string, set setting, written string) (names []string) {
	value := set.value
	if n, unit, ok := size(value); ok && unit == "px" {
		if steps := n / 4; float64(steps*4) == math.Trunc(steps*4) {
			if steps < 0 {
				names = append(names, "-"+root+"-"+jsmath.Format(-steps))
			} else {
				names = append(names, root+"-"+jsmath.Format(steps))
			}
		}
	}
	number := strings.TrimRight(value, "%abcdefghijklmnopqrstuvwxyz")
	if _, err := strconv.ParseUint(strings.TrimPrefix(number, "-"), 10, 32); err == nil {
		if rest, isNegative := strings.CutPrefix(number, "-"); isNegative {
			names = append(names, "-"+root+"-"+rest)
		} else {
			names = append(names, root+"-"+number)
		}
	}
	if len(value) == len("#rrggbbaa") && value[0] == '#' { // black/50
		alpha, err := strconv.ParseUint(value[7:], 16, 8)
		of := slices.DeleteFunc(slices.Clone(c.setBy(setting{set.property, value[:7]})), func(k *entry) bool { return err != nil || rootOf(k.Name) != root })
		slices.SortStableFunc(of, c.compare(set.property))
		for _, k := range of {
			names = append(names, k.Name+"/"+strconv.Itoa(int(math.Round(float64(alpha)/255*100))))
		}
	}
	if set.property == "gradient" { // which Tailwind 4 mixes in another way, unless the class says how
		direction := strings.Fields(value)
		if len(direction) > 1 {
			short := ""
			for _, side := range direction[1:] {
				short += side[:1]
			}
			return append(names, "bg-linear-to-"+short+"/srgb")
		}
		return append(names, "bg-linear-"+strings.TrimSuffix(value, "deg")+"/srgb")
	}
	written = hexed(written, true)
	if color, ok := ReadColor(written); ok && !color.HasAlpha { // #333 is as short as it gets
		if hex := color.Hex(); len(written) > len(hex) {
			written = hex
		}
	}
	kind := kindOf(set.property)
	if variable, ok := strings.CutPrefix(written, "var(--"); ok && c.Version == 4 && strings.IndexAny(variable, "(,") < 0 {
		names = append(names, root+"-(--"+variable, root+"-("+kind+":--"+variable)
	}
	short, long := inBracketsShort(written), inBrackets(written)
	names = append(names, root+"-["+short+"]")
	if long != short {
		names = append(names, root+"-["+long+"]")
	}
	if kind != "" {
		names = append(names, root+"-["+kind+":"+short+"]")
	}
	return names
}

// near returns classes that do nearly the same: the ones that do a little more, and those with the
// nearest sizes or colors. For one of several declarations it is at most one, which is really near.
func (c *chooser) near(sets settings, isAlone bool) (near []Found) {
	type other struct {
		*entry
		far float64
	}
	var more, nearest []other
	all := c.withSets()
	for i := range all {
		k := &all[i]
		does := c.doneIn(c.part, k)
		if len(does) < len(sets) || k.kind != AClass {
			continue
		}
		far, isMore := 0.0, true
		for _, set := range sets {
			at := does.at(set.property)
			if at < 0 {
				far = math.Inf(1)
				break
			}
			if does[at].value != set.value {
				isMore = false
				far = max(far, distanceOf(does[at].value, set.value))
			}
		}
		switch {
		case math.IsInf(far, 1):
		case isMore:
			more = append(more, other{k, 0})
		case len(does) == len(sets):
			nearest = append(nearest, other{k, far})
		}
	}
	slices.SortStableFunc(more, func(a, b other) int { return cmp.Compare(b.score, a.score) })
	slices.SortStableFunc(nearest, func(a, b other) int { return cmp.Or(cmp.Compare(a.far, b.far), cmp.Compare(b.score, a.score)) })
	for _, list := range [][]other{more, nearest} {
		slices.SortStableFunc(list, func(a, b other) int {
			if a.isExtra != b.isExtra {
				return map[bool]int{true: 1, false: -1}[a.isExtra]
			}
			return 0
		})
	}
	if !isAlone {
		const nearlySame = 0.15 // of a size
		for _, o := range append(more, nearest...) {
			if n, _, ok := size(sets[0].value); !o.isExtra && (o.far == 0 || ok && o.far <= math.Abs(n)*nearlySame || !ok && o.far < 0.05) {
				return []Found{c.found(o.entry)}
			}
		}
		return nil
	}
	const most = 4
	for _, list := range [][]other{more, nearest} {
		for _, o := range list[:min(len(list), most)] {
			near = append(near, c.found(o.entry))
		}
	}
	return near
}

// distanceOf says how far two values are from each other: infinitely for those that can't be
// compared.
func distanceOf(a, b string) float64 {
	if x, unit, ok := size(a); ok {
		if y, unitB, ok := size(b); ok && unit == unitB {
			return math.Abs(x - y)
		}
	}
	x, okX := ReadColor(a)
	y, okY := ReadColor(b)
	if !okX || !okY || x.HasAlpha != y.HasAlpha {
		return math.Inf(1)
	}
	lab := func(c culori.Color) (l, a, b float64) {
		ch := c.OKLCH()
		if ch[1] > 0 { // otherwise it has no hue
			b, a = math.Sincos(ch[2] / 180 * math.Pi)
		}
		return ch[0], float64(ch[1] * a), float64(ch[1] * b)
	}
	l, m, n := lab(x)
	o, p, q := lab(y)
	return math.Hypot(l-o, math.Hypot(m-p, n-q))
}
