package tailwind4

import (
	_ "embed"
	"slices"
	"strings"
	"sync"
)

// Port of utilities.ts: what each class name makes. This file has the registry
// and the kinds of utilities, core_utilities.go registers Tailwind's own, and
// css_utility.go those that a stylesheet adds with `@utility`.

type utilityKind uint8

const (
	staticUtility     utilityKind = iota // `underline`
	functionalUtility                    // `bg-red-500`
)

// compileFunc makes the contents of a class name's rule. It returns nil when
// the class name is not one that Tailwind knows.
type compileFunc func(c *candidate) []*node

// nothing is what a utility makes of a value that it takes but that is not
// valid. No other utility gets to try that value.
var nothing = []*node{nil}

type utility struct {
	compile compileFunc
	types   []string // the types of arbitrary values that a plugin's utility takes
	after   int      // how many patterns of utilities.leftOut were there before it

	isOwn       bool // it takes values and is not Tailwind's, but the project's or a plugin's
	isComponent bool // a plugin adds it as a component, see components
}

// contents are what is in the rule of a class name.
type contents struct {
	nodes       []*node
	isComponent bool
}

// isFallback reports whether a utility only gets the values that no other one
// takes: one that takes any value, besides its own.
func (u *utility) isFallback() bool { return len(u.types) > 1 && slices.Contains(u.types, "any") }

type utilities struct {
	fixes
	theme  *theme
	byName [2]map[string][]utility // by kind
	names  []string                // of the functional ones, in the order in which they were added

	longest int // the length of the longest name

	leftOut []string // the patterns of `--utility-…: initial`

	suggestions map[string][]func() []suggestion // besides those of Tailwind's own
}

//go:embed fixed_utilities.css
var fixedUtilitiesCSS string

// fixedUtilities are the utilities that always make the same declarations.
var fixedUtilities = sync.OnceValue(func() map[string][]*node {
	fixed := map[string][]*node{}
	for _, n := range (fixes{}).parseCSS(fixedUtilitiesCSS) {
		fixed[n.selector[1:]] = n.nodes
	}
	return fixed
})

func (u *utilities) has(name string, kind utilityKind) bool {
	if kind == staticUtility {
		if _, ok := fixedUtilities()[name]; ok {
			return true
		}
	}
	return len(u.byName[kind][name]) > 0
}

// mayHave reports whether one of the utilities can be the one of a class name without
// variants. If not, parseCandidate finds none either, but that takes ten times as long.
func (u *utilities) mayHave(name string) bool {
	if name == "" || strings.ContainsAny(name, "![]()@") || u.has(name, staticUtility) {
		return true
	}
	name, _, _ = strings.Cut(name, "/")
	if u.has(name, functionalUtility) {
		return true
	}
	for i := strings.LastIndexByte(slice(name, 0, u.longest+1), '-'); i > 0; i = strings.LastIndexByte(name[:i], '-') {
		if u.has(name[:i], functionalUtility) {
			return true
		}
	}
	return false
}

// functionalNames lists the utilities with a value in the order in which Tailwind defines
// its own, and then those of plugins and stylesheets.
func (u *utilities) functionalNames() []string {
	own := functionalOrder()
	names := slices.Clone(u.names)
	slices.SortStableFunc(names, func(a, z string) int {
		i, isOwn := own[a]
		j, isOwnToo := own[z]
		switch {
		case isOwn && isOwnToo:
			return i - j
		case isOwn:
			return -1
		case isOwnToo:
			return 1
		}
		return 0
	})
	return names
}

// compile makes the contents of the rules of a candidate: one for each utility
// of that name that knows the value.
func (u *utilities) compile(c *candidate) []contents {
	if c.kind == arbitraryCandidate {
		// The modifier of an arbitrary property is an opacity
		value, ok := u.theme.asColor(c.arbitrary, c.modifier)
		if !ok {
			return nil
		}
		return []contents{{nodes: []*node{decl(c.property, value)}}}
	}

	leftOut := 0
	if len(u.leftOut) > 0 {
		leftOut = u.leavesOut(c.name())
	}
	kind := functionalUtility
	var rules []contents
	if c.kind == staticCandidate {
		kind = staticUtility
		if nodes, ok := fixedUtilities()[c.root]; ok && leftOut == 0 {
			rules = append(rules, contents{nodes: cloneNodes(nodes)})
		}
	}
	for _, fallback := range []bool{false, true} {
		for _, u := range u.byName[kind][c.root] {
			if u.isFallback() != fallback || u.after < leftOut {
				continue
			}
			nodes := u.compile(c)
			if len(nodes) == 1 && nodes[0] == nil {
				return rules
			}
			if nodes != nil {
				rules = append(rules, contents{nodes, u.isComponent})
			}
		}
		if len(rules) > 0 {
			break
		}
	}
	return rules
}

func (u *utilities) add(name string, kind utilityKind, new utility) {
	if u.byName[kind] == nil {
		u.byName[kind] = map[string][]utility{}
	}
	if kind == functionalUtility && u.byName[kind][name] == nil {
		u.names = append(u.names, name)
	}
	new.after = len(u.leftOut)
	u.byName[kind][name] = append(u.byName[kind][name], new)
	u.longest = max(u.longest, len(name))
}

// static registers a utility without a value. Its name is known also when it makes
// nothing, as a `@utility` does that has only the second `@tailwind utilities`.
func (u *utilities) static(name string, nodes func() []*node) {
	u.add(name, staticUtility, utility{compile: func(*candidate) []*node { return orEmpty(nodes()) }})
}

// orEmpty returns a list that is not nil, which means that a class name does not fit.
func orEmpty(nodes []*node) []*node {
	if nodes == nil {
		return []*node{}
	}
	return nodes
}

type (
	keys   = []string           // namespaces of the theme
	named  = map[string][]*node // what fixed values make
	handle = func(value string) []*node
)

// description describes a functional utility: how the value in its class name
// becomes a CSS value, and what that makes.
type description struct {
	keys      keys // the namespaces to find the value in
	negative  bool // `-z-10` is `z-10`, negated
	fractions bool // `w-1/2` is 50%

	// unnamed is the value when the class name has none, as in `grow`. By
	// default the theme gives it: `--radius` for `rounded`.
	unnamed string
	// required means that there must be a value in the class name.
	required bool

	// bare converts a value that the theme does not have, such as the `10` in
	// `z-10`. negativeBare does so for `-z-10`, instead of negating the value
	// that bare returns.
	bare         func(v *candidateValue) (string, bool)
	negativeBare func(v *candidateValue) (string, bool)

	named  named
	handle handle
}

// functional registers a utility with a value.
func (u *utilities) functional(name string, d description) {
	if d.negative {
		u.typed("-"+name, func(c *candidate) []*node { return d.compile(u, c, true) })
	}
	u.typed(name, func(c *candidate) []*node { return d.compile(u, c, false) })
}

// functionalLater registers a utility with a value whose description has values of the
// theme in it. Tailwind reads these before a config can change them, so without the
// corrections it can't: #20825.
func (u *utilities) functionalLater(name string, describe func() description) {
	if !u.corrected {
		u.functional(name, describe())
		return
	}
	u.typed(name, func(c *candidate) []*node {
		d := describe()
		return d.compile(u, c, false)
	})
}

func (d *description) compile(u *utilities, c *candidate, negative bool) []*node {
	t := u.theme
	var value string
	var ok bool
	switch v := c.value; {
	case v == nil:
		if c.modifier != nil || d.required {
			return nil
		}
		if value, ok = d.unnamed, d.unnamed != ""; !ok {
			value, ok = t.resolveKey(0, d.keys...)
		}

	case v.arbitrary:
		if c.modifier != nil {
			return nil
		}
		value, ok = v.value, true

	default:
		name := v.value
		if v.fraction != "" {
			name = v.fraction
		}
		keys := d.keys
		if u.corrected && d.hasOwnMeaning(u, c, negative) {
			keys = slices.DeleteFunc(slices.Clone(keys), func(key string) bool { return key == "--spacing" })
		}
		value, ok = t.resolve(name, keys...)

		// Only a fraction uses the modifier. `w-4/foo` is not `w-4`.
		if ok && c.modifier != nil && v.fraction == "" {
			return nil
		}
		if !ok && d.fractions && v.fraction != "" {
			parts := segment(v.fraction, '/')
			if !isPositiveInteger(parts[0]) || !isPositiveInteger(parts[1]) {
				return nil
			}
			value, ok = "calc("+parts[0]+" / "+parts[1]+" * 100%)", true
		}
		if !ok && negative && d.negativeBare != nil {
			value, ok = d.negativeBare(v)
			if c.modifier != nil && !strings.Contains(value, "/") {
				return nil
			}
			if ok {
				return d.handle(value)
			}
		}
		if !ok && d.bare != nil {
			value, ok = d.bare(v)
			if c.modifier != nil && !strings.Contains(value, "/") {
				return nil
			}
		}
		if !ok && !negative && c.modifier == nil {
			return cloneNodes(d.named[v.value])
		}
	}

	if !ok {
		return nil
	}
	if negative {
		value = addWhitespaceAroundMathOperators("calc(" + value + " * -1)")
	}
	return d.handle(value)
}

// hasOwnMeaning reports whether a name such as `none` in `leading-none` stands for a value by
// itself. A key such as `--spacing-none` is there for many utilities and doesn't mean this one,
// but takes the place of its value in Tailwind: #20394, which corrects it for `leading-none`.
// The same goes for `max-w-none` and `w-full`. `px` is a part of the spacing scale.
func (d *description) hasOwnMeaning(u *utilities, c *candidate, negative bool) bool {
	name := c.value.value
	if c.value.fraction != "" || c.modifier != nil || name == "px" {
		return false
	}
	return !negative && d.named[name] != nil || u.has(c.root+"-"+name, staticUtility)
}

// spacing registers a utility whose bare values are multiples of `--spacing`.
func (u *utilities) spacing(name string, d description) {
	if d.negative {
		u.static("-"+name+"-px", func() []*node { return d.handle("-1px") })
	}
	u.static(name+"-px", func() []*node { return d.handle("1px") })

	d.required = true
	d.bare = u.multipleOfSpacing
	d.negativeBare = func(v *candidateValue) (string, bool) {
		if _, ok := u.multipleOfSpacing(v); !ok {
			return "", false
		}
		return "--spacing(-" + v.value + ")", true
	}
	u.functional(name, d)
}

func (u *utilities) multipleOfSpacing(v *candidateValue) (string, bool) {
	if !u.hasSpacing() || !isValidSpacingMultiplier(v.value) {
		return "", false
	}
	return "--spacing(" + v.value + ")", true
}

func (u *utilities) hasSpacing() bool {
	value, _ := u.theme.resolveKey(0, "--spacing")
	return value != ""
}

// themeOr is a value of the theme, or another when the theme does not have it.
func (u *utilities) themeOr(key, other string) string {
	if value, ok := u.theme.get(key); ok {
		return value
	}
	return other
}

// color registers a utility whose value is a color and whose modifier is an
// opacity.
func (u *utilities) color(name string, keys keys, handle handle) {
	u.typed(name, func(c *candidate) []*node {
		if c.value == nil {
			return nil
		}
		value, ok := "", false
		if c.value.arbitrary {
			value, ok = u.theme.asColor(c.value.value, c.modifier)
		} else {
			value, ok = u.themeColor(c, keys...)
		}
		if !ok {
			return nil
		}
		return handle(value)
	})
}

// typed registers a utility that decides by itself what its value is.
func (u *utilities) typed(name string, compile compileFunc) {
	u.add(name, functionalUtility, utility{compile: compile})
}

// set makes declarations that give the properties the value.
func set(properties ...string) handle {
	return func(value string) []*node {
		nodes := make([]*node, len(properties))
		for i, property := range properties {
			nodes[i] = decl(property, value)
		}
		return nodes
	}
}

// integer converts bare integers: `10` in `z-10`, or in `delay-10` with a unit.
func integer(unit string) func(*candidateValue) (string, bool) {
	return func(v *candidateValue) (string, bool) {
		return v.value + unit, isPositiveInteger(v.value)
	}
}

// opacity converts bare opacities: `50` in `opacity-50`.
func opacity(v *candidateValue) (string, bool) {
	return v.value + "%", isValidOpacityValue(v.value)
}

// property registers a custom property that is not inherited, with an initial
// value and a syntax when they are given.
func property(name string, options ...string) *node {
	syntax := "*"
	if len(options) > 1 {
		syntax = options[1]
	}
	n := atRule("@property", name, decl("syntax", `"`+syntax+`"`), decl("inherits", "false"))
	if len(options) > 0 {
		n.nodes = append(n.nodes, decl("initial-value", options[0]))
	}
	return n
}

// withAlpha gives a color an opacity.
func (f fixes) withAlpha(color, alpha string) string {
	alpha = f.alpha(alpha)
	if alpha == "100%" {
		return color
	}
	return "color-mix(in oklab, " + color + " " + alpha + ", transparent)"
}

// replaceAlpha replaces the opacity of a color.
func (f fixes) replaceAlpha(color, alpha string) string {
	return "oklab(from " + color + " l a b / " + f.alpha(alpha) + ")"
}

// alpha converts a number to a percentage: `0.5` to `50%`. Other values, such
// as `var(--x)`, stay as they are.
func (f fixes) alpha(alpha string) string {
	if n := toNumber(alpha); n == n {
		return f.percentage(n)
	}
	return alpha
}

// asColor applies a modifier, which is an opacity, to a color. It returns false
// when the modifier is not a valid opacity.
func (t *theme) asColor(color string, m *modifier) (string, bool) {
	if m == nil {
		return color, true
	}
	if t.corrected && isWideKeyword(color) {
		return "", false // `inherit` can't be in a color-mix(): #20784
	}
	if m.arbitrary {
		return t.withAlpha(color, m.value), true
	}
	if alpha, _ := t.resolve(m.value, "--opacity"); alpha != "" {
		return t.withAlpha(color, alpha), true
	}
	if !t.isOpacity(m.value) {
		return "", false
	}
	return t.withAlpha(color, m.value+"%"), true
}

// isOpacity reports whether a modifier is an opacity such as 50. Browsers drop a color-mix()
// with more than 100%: #20609.
func (f fixes) isOpacity(value string) bool {
	return isValidOpacityValue(value) && !(f.corrected && toNumber(value) > 100)
}

// themeColor finds the color that a class name names, with its opacity.
func (u *utilities) themeColor(c *candidate, keys ...string) (string, bool) {
	var color string
	switch name := c.value.value; name {
	case "inherit":
		if c.modifier != nil { // it can't go into `color-mix()`
			return "", false
		}
		color = name
	case "transparent":
		color = name
	case "current":
		color = "currentcolor"
	default:
		color, _ = u.theme.resolve(name, keys...)
	}
	if color == "" {
		return "", false
	}
	return u.theme.asColor(color, c.modifier)
}

// typeOf is the data type of an arbitrary value: the one it is marked with, as
// in `bg-[length:var(--x)]`, or the first of the types that it looks like.
func (v *candidateValue) typeOf(f fixes, types ...string) string {
	if v.dataType != "" {
		return v.dataType
	}
	return f.inferDataType(v.value, types...)
}
