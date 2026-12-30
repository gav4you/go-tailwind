package tailwind4

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of the first half of canonicalize-candidates.ts: the shortest and most modern way
// to write class names. canonicalize_signatures.go says which ones mean the same, and
// canonicalize_collapse.go puts several of them together.

// CanonicalizeOptions are the options of [Compiler.Canonicalizer].
type CanonicalizeOptions struct {
	// Rem is how many pixels a `rem` has on the page, usually 16. With it `mt-[16px]` is
	// `mt-4`. Without it, 0, only `mt-[1rem]` is, because people can choose another size
	// in their browser.
	Rem float64

	// Collapse puts class names together: `mt-2 mr-2 mb-2 ml-2` is `m-2`.
	Collapse bool

	// LogicalToPhysical takes the start of a line for its left side, so that `ml-2 mr-2`
	// is `mx-2`. They are the same in all languages that are written in lines.
	LogicalToPhysical bool
}

// Canonicalizer writes class names in the shortest and most modern way that means the same
// with a stylesheet. The first one takes about as long as a build with all of Tailwind's
// class names, and those after it take much less. It must not be used by more than one
// goroutine at a time, nor while its Compiler is used.
type Canonicalizer struct {
	ds       *designSystem
	compiler *Compiler
	options  CanonicalizeOptions
	compiled map[compiledKey][]compiledRule // those of ds have the values of an inline theme
	fixes

	canonical         map[string]string // results, by class name
	canonicalVariants map[string][]*variant

	utilities         map[string]*utilitySignature
	properties        map[string]int // their numbers
	values            map[string]normalValue
	variantSignatures map[string]string

	known         *knownUtilities
	knownVariants map[string][]string // by their signatures
	siblings      map[string][]string // see withSameValue
	roots         []string            // the utilities with a value
	spacing       *dimension          // nil when the theme has none that is known

	isTaken func(name string) bool // the project has a variable with the name, for something else
}

// Canonicalizer returns what writes class names in their shortest form. What it finds out
// does not change what the Compiler builds.
func (c *Compiler) Canonicalizer(o CanonicalizeOptions) *Canonicalizer {
	z := &Canonicalizer{
		ds:                c.ds,
		compiler:          c,
		fixes:             c.ds.fixes,
		options:           o,
		compiled:          map[compiledKey][]compiledRule{},
		canonical:         map[string]string{},
		canonicalVariants: map[string][]*variant{},
		utilities:         map[string]*utilitySignature{},
		properties:        map[string]int{},
		values:            map[string]normalValue{},
		variantSignatures: map[string]string{},
		siblings:          map[string][]string{},
	}
	if value, ok := c.ds.theme.resolveKeyValue("--spacing"); ok {
		z.spacing = dimensionOf(word(z.foldConstants(value, o.Rem)))
	}
	return z
}

// Classes returns class names in their shortest form, in the same order as far as that is
// possible, and each one only once. Names that are not Tailwind's stay as they are.
func (z *Canonicalizer) Classes(classes []string) []string {
	defer z.start()()
	var result orderedMap[string, struct{}]
	for _, class := range classes {
		result.set(z.class(class), struct{}{})
	}
	if !z.options.Collapse || result.len() < 2 {
		return result.keys()
	}
	return z.collapse(result.keys())
}

// Canonical returns one class name in its shortest form.
func (z *Canonicalizer) Canonical(class string) string {
	defer z.start()()
	return z.class(class)
}

// Variant returns a variant in its shortest form, such as nth-3 for [&:nth-child(3)]. It can be
// two: *:data-open for [&>[data-open]].
func (z *Canonicalizer) Variant(variant string) string {
	defer z.start()()
	short := variant
	z.try(func() {
		v := z.ds.parseVariant(variant)
		if v == nil {
			return
		}
		var names []string
		for _, v := range z.variants(v) {
			names = append(names, z.printVariant(v))
		}
		short = strings.Join(names, ":")
	})
	return short
}

// start makes the design system one that keeps the variables of an inline theme:
// `max-w-(--breakpoint-md)` is not `max-w-3xl`, although both are 48rem. It returns the
// function that changes it back.
func (z *Canonicalizer) start() (stop func()) {
	ds := z.ds
	compiled, made := ds.compiled, ds.budget.made
	ds.compiled, ds.theme.keepsVariables = z.compiled, true
	ds.budget.max += maxCSS
	return func() {
		ds.compiled, ds.theme.keepsVariables = compiled, false
		ds.budget.max -= maxCSS
		ds.budget.made = made
	}
}

// try calls a function that can throw, and says whether it did not. What it makes doesn't
// count for the CSS that the stylesheet can still make.
func (z *Canonicalizer) try(f func()) bool {
	made := z.ds.budget.made
	defer func() { z.ds.budget.made = made }()
	var err error
	func() {
		defer catch(&err)
		f()
	}()
	return err == nil
}

// prefixed adds the prefix to a class name or to several, unless it is there.
func (z *Canonicalizer) prefixed(class string) string {
	prefix := z.ds.theme.prefix
	if prefix == "" || strings.HasPrefix(class, prefix+":") {
		return class
	}
	return prefix + ":" + class
}

func (z *Canonicalizer) unprefixed(class string) string {
	if prefix := z.ds.theme.prefix; prefix != "" {
		return strings.TrimPrefix(class, prefix+":")
	}
	return class
}

func (z *Canonicalizer) parse(class string) []*candidate { return z.ds.parse(z.prefixed(class)) }

func (z *Canonicalizer) signature(c *candidate) *utilitySignature {
	return z.utility(z.ds.printCandidate(c))
}

func (z *Canonicalizer) isSame(a, b *candidate) bool {
	return z.signature(a).sameAs(z.signature(b))
}

// class returns the shortest form of one class name.
func (z *Canonicalizer) class(class string) string {
	short, ok := z.canonical[class]
	if !ok {
		if !z.try(func() { short = z.shorten(class) }) {
			short = class
		}
		z.canonical[class] = short
	}
	return short
}

func (z *Canonicalizer) shorten(class string) string {
	// Before anything else, because `bg-[u\72l('a.png')]` is maybe not a class name
	if plain := normalizeEscapes(class); plain != class && len(z.ds.parse(plain)) > 0 {
		return z.class(plain)
	}
	candidates := z.ds.parse(class)
	if len(candidates) == 0 {
		return class
	}

	// The variants and the utility have nothing to do with each other
	if c := candidates[0]; c.important || len(c.variants) > 0 {
		var b strings.Builder
		b.WriteString(z.prefixed(""))
		for _, v := range slices.Backward(c.variants) {
			for _, v := range z.variants(v) {
				b.WriteString(z.printVariant(v) + ":")
			}
		}
		utility := *c
		utility.variants, utility.important = nil, false
		b.WriteString(z.unprefixed(z.class(z.ds.printCandidate(&utility))))
		if c.important {
			b.WriteString("!")
		}
		return b.String()
	}

	for _, c := range candidates {
		if short := z.ds.printCandidate(z.shortenUtility(c.clone())); short != class {
			return short
		}
	}
	return class
}

func (z *Canonicalizer) shortenUtility(c *candidate) *candidate {
	for _, step := range []func(*Canonicalizer, *candidate) *candidate{
		renameGradient,
		(*Canonicalizer).useVariables,
		(*Canonicalizer).useSpacingFunction,
		(*Canonicalizer).simplifyCalc,
		(*Canonicalizer).replaceArbitrary,
		(*Canonicalizer).replaceBare,
		(*Canonicalizer).replaceDeprecated,
		(*Canonicalizer).dropDataType,
		(*Canonicalizer).unwrapValue,
		(*Canonicalizer).shortenModifier,
	} {
		c = step(z, c)
	}
	return c
}

// ---- utilities ----

// renameGradient makes `bg-linear-to-r` of `bg-gradient-to-r`.
func renameGradient(_ *Canonicalizer, c *candidate) *candidate {
	if direction, ok := strings.CutPrefix(c.root, "bg-gradient-to-"); ok && c.kind == staticCandidate {
		switch direction {
		case "t", "tr", "r", "br", "b", "bl", "l", "tl":
			c.root = "bg-linear-to-" + direction
		}
	}
	return c
}

// arbitraryValue returns where the value in the brackets of a candidate is, or nil when
// there is none.
func (c *candidate) arbitraryValue() *string {
	switch {
	case c.kind == arbitraryCandidate:
		return &c.arbitrary
	case c.kind == functionalCandidate && c.value != nil && c.value.arbitrary:
		return &c.value.value
	}
	return nil
}

// useVariables is themeToVarUtility: `theme(colors.red.500/50%)` is the variable
// `--color-red-500` with the modifier 50.
func (z *Canonicalizer) useVariables(c *candidate) *candidate {
	if value := c.arbitraryValue(); value != nil {
		if text, m := z.convertTheme(*value, c.modifier == nil); text != *value {
			*value = text
			if m != nil {
				c.modifier = m
			}
		}
	}
	return c
}

var (
	percentageModifier = lazyregexp.New(`^\d+%$`)
	fractionModifier   = lazyregexp.New(`^0?\.\d+$`)
)

// convertTheme replaces each `theme(…)` in a value by the variable, and returns the
// modifier that the only one of them had, when there is room for it in the class name.
func (z *Canonicalizer) convertTheme(value string, hasRoom bool) (string, *modifier) {
	if !strings.Contains(value, "theme(") {
		return value, nil
	}
	ast := z.parseValue(value)
	uses, modifiers := 0, 0
	walk(&ast, func(n *valueNode, _ *visit[*valueNode]) valueAction {
		if n.isFunction("theme") {
			uses++
			for _, arg := range n.nodes {
				if arg.kind == separatorValue && strings.Contains(arg.value, ",") {
					break // the fallback
				}
				if arg.kind == wordValue && arg.value == "/" {
					modifiers++
					break
				}
			}
		}
		return valueAction{}
	}, nil)

	switch {
	case uses == 0:
		return value, nil
	case modifiers == 0:
		return z.replaceTheme(ast, z.themeVariable), nil
	case modifiers > 1: // there is room for only one
		return z.replaceTheme(ast, z.themeCall), nil
	}

	var m *modifier
	isAll := len(ast) == 1 // not one of the colors in a shadow
	text := z.replaceTheme(ast, func(path, fallback string) string {
		parts := segment(path, '/')
		if len(parts) > 2 {
			return ""
		}
		if isAll && len(parts) == 2 && hasRoom {
			path = trim(parts[0])
			switch opacity := trim(parts[1]); {
			case percentageModifier.MatchString(opacity):
				m = z.opacityModifier(toNumber(opacity[:len(opacity)-1]))
			case fractionModifier.MatchString(opacity):
				m = z.opacityModifier(roundedPercentage(opacity))
			default:
				m = &modifier{arbitrary: true, value: opacity}
			}
		}
		if text := z.themeVariable(path, fallback); text != "" {
			return text
		}
		return z.themeCall(path, fallback)
	})
	return text, m
}

// roundedPercentage returns a number as a percentage, without the noise in the last
// digits: .29 * 100 is 28.999999999999996.
func roundedPercentage(n string) float64 { return jsmath.Fixed(float64(toNumber(n)*100), 10) }

// opacityModifier returns the modifier for an opacity. `/50` reads `--opacity-50` first,
// which can be another one.
func (z *Canonicalizer) opacityModifier(percentage float64) *modifier {
	text := numberString(percentage)
	if percentage == float64(int(percentage)) {
		opacity, ok := z.ds.theme.resolveValue(text, "--opacity")
		if !ok {
			return &modifier{value: text}
		}
		if n, isPercentage := strings.CutSuffix(opacity, "%"); isPercentage && toNumber(n) == percentage ||
			!isPercentage && roundedPercentage(opacity) == percentage {
			return &modifier{value: text}
		}
	}
	return &modifier{arbitrary: true, value: text + "%"}
}

// variableFor returns the variable of a path in the theme, or "" when there is none.
func (z *Canonicalizer) variableFor(path string) string {
	name, ok := z.variableName(keyPath(path))
	if value, _ := z.ds.theme.get("--" + name); !ok || value == "" {
		return ""
	}
	return "--" + name
}

func withFallback(value, fallback string) string {
	if fallback == "" {
		return value
	}
	return value + ", " + fallback
}

// themeVariable returns `var(--color-red-500)` for `colors.red.500`, or "" when the theme
// does not have it.
func (z *Canonicalizer) themeVariable(path, fallback string) string {
	if variable := z.variableFor(path); variable != "" {
		if z.isTaken != nil && z.isTaken(variable) {
			return "--theme(" + withFallback(variable, fallback) + ")"
		}
		return "var(" + withFallback(z.ds.theme.prefixKey(variable), fallback) + ")"
	}
	keys := keyPath(path)
	if spacing, _ := z.ds.theme.get("--spacing"); spacing != "" && len(keys) > 1 && keys[0] == "spacing" && isValidSpacingMultiplier(keys[1]) {
		return "--spacing(" + keys[1] + ")"
	}
	return ""
}

// themeCall returns `--theme(--color-red-500/50%)` for `colors.red.500/50%`, or "".
func (z *Canonicalizer) themeCall(path, fallback string) string {
	parts := segment(path, '/')
	for i, part := range parts {
		parts[i] = trim(part)
	}
	if parts[0] = z.variableFor(parts[0]); parts[0] == "" {
		return ""
	}
	return "--theme(" + withFallback(strings.Join(parts, "/"), fallback) + ")"
}

// replaceTheme replaces each `theme(…)` in a value by what a function returns for its path
// and its fallback, unless that is "".
func (f fixes) replaceTheme(ast []*valueNode, by func(path, fallback string) string) string {
	walk(&ast, func(n *valueNode, at *visit[*valueNode]) valueAction {
		if !n.isFunction("theme") {
			return valueAction{}
		}
		args := n.nodes
		if len(args) > 0 && args[0].kind == separatorValue && trim(args[0].value) == "" {
			args = args[1:]
		}
		if len(args) == 0 || args[0].kind != wordValue {
			return valueAction{}
		}
		end := slices.IndexFunc(args, func(arg *valueNode) bool { return strings.Contains(arg.value, ",") })
		fallback := ""
		if end < 0 {
			end = len(args)
		} else {
			fallback = valueToCSS(args[end+1:])
		}
		text := by(unquote(valueToCSS(args[:end])), fallback)
		if text == "" {
			return valueAction{}
		}

		// `100dvh-theme(spacing.2)` is `100dvh-(--spacing(2))`
		for _, before := range slices.Backward(at.siblings()[:at.index()]) {
			value := trim(before.value)
			if before.kind == separatorValue && value == "" {
				continue
			}
			if len(value) == 1 && strings.Contains("-+*/", value) {
				text = "(" + text + ")"
			}
			break
		}
		return valueAction{kind: walkReplace, nodes: f.parseValue(text)}
	}, nil)
	return valueToCSS(ast)
}

// useSpacingFunction is calcToSpacingFunction: `calc(var(--spacing) * 2)` is `--spacing(2)`.
func (z *Canonicalizer) useSpacingFunction(c *candidate) *candidate {
	value, spacing := c.arbitraryValue(), z.ds.theme.prefixKey("--spacing")
	if value == nil || !strings.Contains(*value, spacing) {
		return c
	}
	ast := z.parseValue(*value)
	walk(&ast, func(n *valueNode, _ *visit[*valueNode]) valueAction {
		if n.value != "calc" || !isBinary(n) || n.nodes[2].value != "*" {
			return valueAction{}
		}
		if variable := n.nodes[0]; !variable.isFunction("var") || len(variable.nodes) != 1 || variable.nodes[0].value != spacing {
			return valueAction{}
		}
		return valueAction{kind: walkReplace, nodes: z.parseValue("--spacing(" + valueToCSS(n.nodes[4:]) + ")")}
	}, nil)
	*value = valueToCSS(ast)
	return c
}

// simplifyCalc is optimizeArbitraryValueExpressions: it calculates what a `calc(…)` comes
// to, and puts a minus sign where it is easier to read: `-mt-[-1px]` is `mt-[1px]`, and
// `mt-[calc(var(--x)*-1)]` is `-mt-(--x)`.
func (z *Canonicalizer) simplifyCalc(c *candidate) *candidate {
	if c.kind != functionalCandidate || c.value == nil || !c.value.arbitrary {
		return c
	}
	ast := z.parseValue(c.value.value)
	isCall := func(name string) bool { return len(ast) == 1 && ast[0].isFunction(name) }

	// replace takes another root and value, if they mean the same
	replace := func(root string, value []*valueNode) {
		other := c.clone()
		other.root, other.value.value = root, valueToCSS(value)
		if z.isSame(c, other) {
			c, ast = other, value
		}
	}

	if isCall("calc") {
		if folded := z.parseValue(c.value.value); z.foldValue(&folded, 0, false) {
			replace(c.root, folded)
		}
	}
	if positive, ok := strings.CutPrefix(c.root, "-"); ok {
		if isCall("var") {
			return c
		}
		if negated := z.parseValue("calc(" + c.value.value + " * -1)"); z.foldValue(&negated, 0, false) {
			replace(positive, negated)
		}
	}
	if isCall("calc") && isBinary(ast[0]) && ast[0].nodes[2].value == "*" {
		args := ast[0].nodes
		isSpace := func(n *valueNode) bool { return n.kind == separatorValue && n.value == " " }
		isMinus := func(n *valueNode) bool { return n.kind == wordValue && n.value == "-1" }
		switch {
		case !isSpace(args[1]) || !isSpace(args[3]):
		case isMinus(args[4]):
			replace("-"+c.root, args[:1])
		case isMinus(args[0]):
			replace("-"+c.root, args[4:])
		}
	}
	return c
}

// replaceArbitrary is arbitraryUtilities: it finds a utility for an arbitrary property or
// value, `mt-4` for `[margin-top:1rem]` and for `mt-[1rem]`.
func (z *Canonicalizer) replaceArbitrary(c *candidate) *candidate {
	value := c.arbitraryValue()
	if value == nil || !z.signature(c).valid {
		return c
	}
	found := c
	z.tryUtilities(c, true, func(other *candidate) bool {
		if z.isSame(c, other) && z.usesVariablesOf(other, *value) {
			found = other
			return false
		}
		return true
	})
	return found
}

// replaceBare is bareValueUtilities: it finds a name in the theme for a value without
// brackets, `rounded-full` for a `rounded-…` that means the same.
func (z *Canonicalizer) replaceBare(c *candidate) *candidate {
	if c.kind != functionalCandidate || c.value == nil || c.value.arbitrary || z.known == nil && z.isSuggested(c) || !z.signature(c).valid {
		return c
	}
	found := c
	z.tryUtilities(c, false, func(other *candidate) bool {
		if z.isSame(c, other) {
			found = other
			return false
		}
		return true
	})
	return found
}

// isSuggested reports whether a name is one of those that Tailwind suggests in editors, but not
// for a negative value. No other name that means the same can take its place, so nobody has to
// find out what all the others mean, which takes long.
func (z *Canonicalizer) isSuggested(c *candidate) bool {
	name := z.unprefixed(z.ds.printCandidate(c))
	return name[0] != '-' && slices.ContainsFunc(z.parse(name), func(c *candidate) bool {
		if c.kind == staticCandidate {
			return !slices.Contains(suggestions()["deprecated"], name)
		}
		return c.kind == functionalCandidate && slices.ContainsFunc(z.ds.utilities.suggested(c.root), func(s suggestion) bool {
			return s.class(c.root) == name
		})
	})
}

// tryUtilities calls try for each candidate that can mean the same as another one, the
// best ones first, until it returns false. withRoots says whether it goes through all
// utilities with a value when no known class name means the same.
func (z *Canonicalizer) tryUtilities(c *candidate, withRoots bool, try func(*candidate) bool) (goesOn bool) {
	each := func(class string) bool {
		for _, other := range z.parse(class) {
			if !try(other) {
				return false
			}
		}
		return true
	}

	names := z.knownFor(z.signature(c))
	switch {
	case len(names) == 1:
		return each(names[0])
	case len(names) > 1:
		// The only one that is not negative, if there is such a one
		positive := slices.DeleteFunc(slices.Clone(names), func(name string) bool { return name[0] == '-' })
		return len(positive) != 1 || each(positive[0])
	}

	// Of the modifiers that are numbers, the known class names have none
	if c.modifier != nil {
		plain := *c
		plain.modifier = nil
		if z.signature(&plain).valid && !z.tryUtilities(&plain, withRoots, func(other *candidate) bool {
			other = other.clone()
			other.modifier = c.modifier
			return try(other)
		}) {
			return false
		}
	}
	if !withRoots {
		return true
	}

	value := *c.arbitraryValue()
	times, hasTimes := z.timesSpacing(value)
	if hasTimes && z.options.Rem != 0 && c.kind == functionalCandidate && isValidSpacingMultiplier(numberString(times)) && z.isReasonable(times) {
		other := c.clone()
		other.value = &candidateValue{value: numberString(times)}
		if !try(other) {
			return false
		}
	}

	sign := ""
	if times < 0 {
		sign, times = "-", -times
	}
	hasTimes = hasTimes && isValidSpacingMultiplier(numberString(times)) && z.isReasonable(times)
	modifiers := []string{""}
	if c.modifier != nil {
		modifiers = append(modifiers, z.printModifier(c.modifier))
	}
	for _, root := range z.functionalRoots() {
		root = sign + root
		if !each(root + "-" + value) {
			return false
		}
		if hasTimes {
			for _, m := range modifiers {
				if !each(root + "-" + numberString(times) + m) {
					return false
				}
			}
		}
		for _, m := range modifiers {
			if !each(root + "-[" + value + "]" + m) {
				return false
			}
		}
	}
	return true
}

// functionalRoots lists the utilities with a value in the order in which Tailwind tries
// them: those for negative values last.
func (z *Canonicalizer) functionalRoots() []string {
	if z.roots == nil {
		z.roots = z.ds.utilities.functionalNames()
		slices.SortStableFunc(z.roots, func(a, b string) int {
			switch aIsNegative, bIsNegative := a[0] == '-', b[0] == '-'; {
			case aIsNegative == bIsNegative:
				return 0
			case bIsNegative:
				return -1
			}
			return 1
		})
	}
	return z.roots
}

// timesSpacing returns how many times `--spacing` a value is.
func (z *Canonicalizer) timesSpacing(value string) (times float64, ok bool) {
	if z.spacing == nil || z.spacing.n == 0 {
		return 0, false
	}
	d := dimensionOf(word(z.foldConstants(value, z.options.Rem)))
	if d == nil || d.unit != z.spacing.unit {
		return 0, false
	}
	return d.n / z.spacing.n, true
}

// isReasonable reports whether a number is easier to read than the value that it stands
// for: `left-1.5` is, `left-24999.75` is not. The limit is the largest breakpoint.
func (z *Canonicalizer) isReasonable(times float64) bool {
	const most = 1536 // in pixels
	switch size := float64(times * z.spacing.n); z.spacing.unit {
	case "px":
		return size <= most
	case "rem":
		return size <= most/16
	}
	return false
}

// usesVariablesOf is allVariablesAreUsed: it reports whether a class name uses all the
// variables in a value, and sets none of them. If it does not, it would no longer change
// where the page sets the variable to something else.
func (z *Canonicalizer) usesVariablesOf(c *candidate, value string) bool {
	if !strings.Contains(value, "var(--") {
		return true
	}
	var nodes []*node
	for _, c := range z.parse(z.ds.printCandidate(c)) {
		for _, r := range z.ds.compile(c, false) {
			nodes = append(nodes, r.node)
		}
	}
	ast := z.parseValue(value)
	all := true
	walk(&ast, func(n *valueNode, _ *visit[*valueNode]) valueAction {
		if !n.isFunction("var") || len(n.nodes) == 0 {
			return valueAction{}
		}
		variable := n.nodes[0].value
		isUsed, isSet := false, false
		eachDeclaration(nodes, func(n *node) {
			isUsed = isUsed || strings.Contains(n.value, "var("+variable+")") || strings.Contains(n.value, "var("+variable+",")
			isSet = isSet || n.property == variable
		})
		if !isUsed || isSet {
			all = false
			return valueAction{kind: walkStop}
		}
		return valueAction{}
	}, nil)
	return all
}

var deprecatedUtilities = map[string]string{
	"order-none":        "order-0",
	"break-words":       "wrap-break-word",
	"overflow-ellipsis": "text-ellipsis",
}

var deprecatedInset = lazyregexp.New(`^(-)?(start|end)-(.*?)$`)

func (z *Canonicalizer) replaceDeprecated(c *candidate) *candidate {
	class := z.unprefixed(z.ds.printCandidate(c))
	replacement, ok := deprecatedUtilities[class]
	if m := deprecatedInset.FindStringSubmatch(class); !ok && m != nil {
		replacement, ok = m[1]+"inset-"+m[2][:1]+"-"+m[3], true
	}
	if ok && z.signature(c).sameAs(z.utility(replacement)) {
		return z.parse(replacement)[0].clone()
	}
	return c
}

// dropDataType makes `bg-[red]` of `bg-[color:red]`.
func (z *Canonicalizer) dropDataType(c *candidate) *candidate {
	if c.kind == functionalCandidate && c.value != nil && c.value.arbitrary && c.value.dataType != "" {
		plain := c.clone()
		plain.value.dataType = ""
		if z.isSame(c, plain) {
			return plain
		}
	}
	return c
}

var numberOrFraction = lazyregexp.New(`(\d+/\d+)|(\d+\.?\d+)`)

// unwrapValue is arbitraryValueToBareValueUtility: it takes the brackets off a value that
// can be written without them, `grid-cols-[subgrid]`, `opacity-[50%]` or `delay-[20ms]`.
func (z *Canonicalizer) unwrapValue(c *candidate) *candidate {
	if c.kind != functionalCandidate || c.value == nil || !c.value.arbitrary || !z.signature(c).valid {
		return c
	}
	seen := map[string]bool{}
	var try func(value string) *candidate
	try = func(value string) *candidate {
		if seen[value] {
			return nil
		}
		seen[value] = true
		values := []string{value}
		if n, ok := strings.CutSuffix(value, "%"); ok && isValidSpacingMultiplier(n) {
			values = append(values, n)
		}
		for _, value := range values {
			plain := c.clone()
			plain.value = &candidateValue{value: value}
			if z.isSame(c, plain) {
				return plain
			}
		}
		var numbers []string
		for _, at := range numberOrFraction.FindAllStringIndex(value, -1) {
			numbers = append(numbers, value[at[0]:at[1]])
		}
		slices.SortStableFunc(numbers, func(a, b string) int { return len(a) - len(b) })
		for _, n := range numbers {
			if found := try(n); found != nil {
				return found
			}
		}
		return nil
	}
	if found := try(c.value.value); found != nil {
		return found
	}
	return c
}

// shortenModifier makes `/25` of `/[25%]` and of `/[0.25]`, and nothing of `/100`.
func (z *Canonicalizer) shortenModifier(c *candidate) *candidate {
	if c.modifier == nil {
		return c
	}
	value := c.modifier.value
	number := value
	if n, ok := strings.CutSuffix(value, "%"); ok {
		number = n
		if strings.Contains(n, ".") {
			number = numberString(toNumber(n))
		}
	}
	for _, m := range []*modifier{nil, {value: number}, {value: numberString(float64(parseFloatPrefix(value) * 100))}} {
		plain := *c
		plain.modifier = m
		if z.isSame(c, &plain) {
			return &plain
		}
	}
	return c
}

// ---- known class names ----

// knownUtilities are the class names that Tailwind suggests in editors, and what each one
// means.
type knownUtilities struct {
	names       []string
	signatures  []*utilitySignature // of the names
	bySignature map[string][]string
	byProperty  map[int][]int // the numbers of the names that set a property
}

func (z *Canonicalizer) knownFor(s *utilitySignature) []string {
	return z.allKnown().bySignature[s.css]
}

func (z *Canonicalizer) allKnown() *knownUtilities {
	if z.known != nil {
		return z.known
	}
	k := &knownUtilities{bySignature: map[string][]string{}, byProperty: map[int][]int{}}
	z.known = k

	add := func(name string) {
		s := z.utility(name)
		if !s.valid {
			return
		}
		// `mt-0` is better than `-mt-0`
		if name[0] == '-' && strings.HasSuffix(name, "-0") && s.sameAs(z.utility(name[1:])) {
			return
		}
		for _, p := range s.properties {
			k.byProperty[p] = append(k.byProperty[p], len(k.names))
		}
		k.names = append(k.names, z.prefixed(name))
		k.signatures = append(k.signatures, s)
		k.bySignature[s.css] = append(k.bySignature[s.css], name)
	}
	z.ds.once(func() {
		for _, class := range z.compiler.suggestedClasses() {
			add(class.name)
			for _, m := range class.modifiers {
				// Numbers can be calculated, and with them it would be 10 times as many
				if !isValidSpacingMultiplier(m) {
					add(class.name + "/" + m)
				}
			}
		}
	})
	return k
}

// ---- variants ----

// variants returns the best way to write a variant, which can be two: `[&>[data-a]]` is
// `*:data-a`.
func (z *Canonicalizer) variants(v *variant) []*variant {
	name := z.printVariant(v)
	if found, ok := z.canonicalVariants[name]; ok {
		return found
	}
	found := []*variant{v}
	for _, step := range []func(*Canonicalizer, *variant) []*variant{
		(*Canonicalizer).useThemeFunction,
		unwrapVariantValue,
		(*Canonicalizer).modernizeVariant,
		(*Canonicalizer).replaceVariant,
	} {
		var next []*variant
		for _, v := range found {
			next = append(next, step(z, v.clone())...)
		}
		found = next
	}
	z.canonicalVariants[name] = found
	return found
}

// eachVariant calls visit for a variant and for the one inside it, and so on. visit gets
// the compound variant around it, or nil, and can change them. When it returns false, that
// was the last one.
func eachVariant(v *variant, visit func(v, parent *variant) bool) {
	var parent *variant
	for visit(v, parent) && v.kind == compoundVariant {
		v, parent = v.variant, v
	}
}

// useThemeFunction is themeToVarVariant: `theme(screens.md)` is `--theme(--breakpoint-md)`,
// because `var(…)` does not work in `@media`.
func (z *Canonicalizer) useThemeFunction(v *variant) []*variant {
	eachVariant(v, func(v, _ *variant) bool {
		value := &v.selector
		if v.kind == functionalVariant && v.value != nil && v.value.arbitrary {
			value = &v.value.value
		}
		if strings.Contains(*value, "theme(") {
			*value = z.replaceTheme(z.parseValue(*value), z.themeCall)
		}
		return true
	})
	return []*variant{v}
}

var supportsProperty = lazyregexp.New(`(?i)^[a-z-][a-z0-9-]*$`)

// unwrapVariantValue is arbitraryValueToBareValueVariant: `data-[selected]` is
// `data-selected`, `aria-[selected="true"]` is `aria-selected` and `supports-[gap]` is
// `supports-gap`.
func unwrapVariantValue(_ *Canonicalizer, v *variant) []*variant {
	eachVariant(v, func(v, _ *variant) bool {
		if v.kind != functionalVariant || v.value == nil || !v.value.arbitrary {
			return true
		}
		value := v.value.value
		switch v.root {
		case "data":
			if !strings.Contains(value, "=") {
				v.value = &variantValue{value: value}
			}
		case "aria":
			if !strings.HasSuffix(value, "=true") && !strings.HasSuffix(value, `="true"`) && !strings.HasSuffix(value, "='true'") {
				break
			}
			name, _, _ := strings.Cut(value, "=")
			if name == "" || !strings.Contains("~|^$*", name[len(name)-1:]) {
				v.value = &variantValue{value: name}
			}
		case "supports":
			if supportsProperty.MatchString(value) {
				v.value = &variantValue{value: value}
			}
		}
		return true
	})
	return []*variant{v}
}

// replaceVariant is arbitraryVariants: it finds a variant for an arbitrary one, `focus`
// for `[&:focus]`.
func (z *Canonicalizer) replaceVariant(v *variant) []*variant {
	eachVariant(v, func(v, parent *variant) bool {
		if v.kind == compoundVariant {
			return true
		}
		name := z.printVariant(v)
		signature := z.variantSignature(name)
		if signature == "" {
			return true
		}
		// `min-lg` and `lg` are the same, and both are fine
		names := z.allKnownVariants()[signature]
		if len(names) == 0 || slices.Contains(names, name) {
			return true
		}
		if found := z.ds.parseVariant(names[0]); found != nil && (parent == nil || z.ds.variants.compoundsWith(parent.root, found)) {
			*v = *found.clone()
		}
		return true
	})
	return []*variant{v}
}

func (z *Canonicalizer) allKnownVariants() map[string][]string {
	if z.knownVariants != nil {
		return z.knownVariants
	}
	z.knownVariants = map[string][]string{}
	add := func(name string) {
		if signature := z.variantSignature(name); signature != "" {
			z.knownVariants[signature] = append(z.knownVariants[signature], name)
		}
	}
	vs := z.ds.variants
	for _, name := range vs.names {
		switch vs.get(name).kind {
		case staticVariant:
			add(name)
		case functionalVariant:
			dash := "-"
			if name == "@" {
				dash = ""
			}
			for _, value := range vs.suggestedValues(name) {
				add(name + dash + value)
			}
		}
	}
	return z.knownVariants
}

// modernizeVariant is modernizeArbitraryValuesVariant: it finds the variant for a selector
// or a condition in brackets, `has-checked` for `[&:has(:checked)]`.
func (z *Canonicalizer) modernizeVariant(v *variant) []*variant {
	result := []*variant{v}
	eachVariant(v, func(v, parent *variant) bool {
		// `has-focus/name` has its modifier inside
		if v.kind == compoundVariant && v.modifier != nil && (v.root == "has" || v.root == "not" || v.root == "in") &&
			(v.variant.kind == functionalVariant || v.variant.kind == compoundVariant) {
			v.variant.modifier, v.modifier = v.modifier, nil
		}
		if v.kind == arbitraryVariant && !v.relative {
			if around := z.modernizeSelector(v, parent == nil); around != nil {
				result = []*variant{around, v}
				return false
			}
		}
		return true
	})
	return result
}

// isAttribute reports whether a selector is one such as `[data-foo]`.
func (n *selectorNode) isAttribute() bool {
	return n.kind == simpleSelector && strings.HasPrefix(n.value, "[") && strings.HasSuffix(n.value, "]")
}

func (n *selectorNode) is(kind selectorKind, value string) bool {
	return n.kind == kind && n.value == value
}

// modernizeSelector does it for a selector or a condition, and returns the variant that
// has to come first, if there is one. isOutermost says that the variant is not inside
// another one, such as `group-`.
func (z *Canonicalizer) modernizeSelector(v *variant, isOutermost bool) (around *variant) {
	replace := func(name string) bool {
		found := z.ds.parseVariant(name)
		if found != nil {
			*v = *found.clone()
		}
		return found != nil
	}

	ast := z.parseSelector(v.selector)
	if len(ast) == 0 || len(ast) == 1 && ast[0].kind == listSelector {
		return nil
	}
	if len(ast) == 1 && ast[0].kind == complexSelector {
		ast = ast[0].nodes
	}

	if isOutermost {
		isPair := len(ast) == 3 && ast[1].kind == combinatorSelector
		switch {
		case isPair && ast[0].is(simpleSelector, "&") && ast[1].value == ">" && ast[2].is(simpleSelector, "*"):
			replace("*")
			return nil
		case isPair && ast[0].is(simpleSelector, "&") && ast[1].value == " " && ast[2].is(simpleSelector, "*"):
			replace("**")
			return nil

		// `[&:has(…)]`
		case len(ast) == 1 && ast[0].kind == compoundSelector && len(ast[0].nodes) == 2 && ast[0].nodes[0].is(simpleSelector, "&") &&
			ast[0].nodes[1].is(functionSelector, ":has") && len(ast[0].nodes[1].nodes) == 1 && ast[0].nodes[1].nodes[0].kind == simpleSelector:
			replace("has-[" + selectorToMinimalCSS(ast[0].nodes[1].nodes) + "]")
			return nil

		// `[[data-visible]_&]` is `in-[[data-visible]]`, which becomes `in-data-visible`
		case isPair && ast[0].kind == simpleSelector && ast[1].value == " " && ast[2].is(simpleSelector, "&") && ast[0].value != "&":
			replace("in-[" + selectorToMinimalCSS(ast[:1]) + "]")
			return nil

		// `[@media_not_(scripting:none)]` is `not-[@media_(scripting:none)]`
		case ast[0].is(simpleSelector, "@media") || ast[0].is(simpleSelector, "@supports"):
			if text, ok := z.withoutNot(selectorToMinimalCSS(ast)); ok {
				if found := z.ds.parseVariant("not-[" + text + "]"); found == nil {
					return nil
				} else if s := z.variantSignature(z.printVariant(v)); s != "" && s == z.variantSignature(z.printVariant(found)) {
					*v = *found.clone()
					return nil
				}
			}

		// `[&>[data-visible]]` is `*:data-visible`, and `[&_[data-visible]]` is `**:…`
		case isPair && ast[0].is(simpleSelector, "&") && (ast[1].value == ">" || ast[1].value == " ") &&
			(ast[2].startsWith(':') || ast[2].isAttribute()):
			name := "*"
			if ast[1].value == " " {
				name = "**"
			}
			ast, around = ast[2:], z.ds.parseVariant(name)
		}
	}

	// `&[data-foo]` is `[data-foo]`
	walk(&ast, func(n *selectorNode, _ *visit[*selectorNode]) selectorAction {
		switch {
		case n.is(simpleSelector, "&"):
			return selectorAction{kind: walkReplace}
		case n.kind == functionSelector:
			return selectorAction{kind: walkSkip}
		}
		return selectorAction{}
	}, func(n *selectorNode, _ *visit[*selectorNode]) selectorAction {
		if n.kind == compoundSelector && len(n.nodes) == 1 {
			return selectorAction{kind: walkReplaceSkip, nodes: n.nodes}
		}
		return selectorAction{}
	})
	if len(ast) != 1 {
		return nil
	}
	target := ast[0]
	if target.is(functionSelector, ":is") {
		if len(target.nodes) != 1 || target.nodes[0].kind == listSelector ||
			target.nodes[0].kind == simpleSelector && !target.nodes[0].isAttribute() {
			return nil
		}
		target = target.nodes[0]
	}

	switch {
	case target.startsWith(':') || target.kind == functionSelector && strings.HasPrefix(target.value, ":"):
		name, stops := z.pseudoVariant(v, target)
		switch {
		case stops:
			return nil
		case name != "":
			if !replace(name) {
				return nil
			}
		case around == nil:
			return nil
		default:
			// A pseudo-element can't be inside `&:is(…)`, so it needs the `&`
			selector := target.value
			if target.isPseudoElement() {
				selector = "&" + selector
			}
			*v = variant{kind: arbitraryVariant, selector: selector}
		}
	case target.isAttribute():
		if s := parseAttributeSelector(target.value); s != nil {
			*v = s.variant(target.value)
		} else {
			return nil
		}
	}
	return around
}

// withoutNot takes the `not` out of a condition. ok is false when there is none.
func (f fixes) withoutNot(params string) (text string, ok bool) {
	ast := f.parseValue(params)
	walk(&ast, func(n *valueNode, _ *visit[*valueNode]) valueAction {
		if n.kind == wordValue && n.value == "not" {
			ok = true
			return valueAction{kind: walkReplace}
		}
		return valueAction{}
	}, nil)
	ast = f.parseValue(valueToCSS(ast))
	walk(&ast, func(n *valueNode, _ *visit[*valueNode]) valueAction {
		if n.kind == separatorValue && trim(n.value) == "" {
			n.value = " "
		}
		return valueAction{}
	}, nil)
	return valueToCSS(ast), ok
}

// variant returns the variant for an attribute selector.
func (s *attributeSelector) variant(selector string) variant {
	condition := func(name string) *variantValue {
		text := name + s.operator + s.quote + s.value + s.quote
		if s.sensitivity != "" {
			text += " " + s.sensitivity
		}
		return &variantValue{arbitrary: true, value: text}
	}
	if name, ok := strings.CutPrefix(s.attribute, "data-"); ok {
		value := &variantValue{value: name}
		if s.operator != "" {
			value = condition(name)
		}
		return variant{kind: functionalVariant, root: "data", value: value}
	}
	if name, ok := strings.CutPrefix(s.attribute, "aria-"); ok {
		var value *variantValue
		switch {
		case s.operator == "":
			value = &variantValue{arbitrary: true, value: name}
		case s.operator == "=" && s.value == "true" && s.sensitivity == "":
			value = &variantValue{value: name}
		default:
			value = condition(name)
		}
		return variant{kind: functionalVariant, root: "aria", value: value}
	}
	return variant{kind: arbitraryVariant, selector: selector}
}

// nthVariants are the variants for the positions among siblings.
var nthVariants = map[string]string{
	":nth-child":        "nth",
	":nth-last-child":   "nth-last",
	":nth-of-type":      "nth-of-type",
	":nth-last-of-type": "nth-last-of-type",
}

// pseudoVariant returns the variant for a pseudo-class, or "" when there is none. stops
// means that the variant has to stay as it is.
func (z *Canonicalizer) pseudoVariant(v *variant, target *selectorNode) (name string, stops bool) {
	not := ""
	if target.is(functionSelector, ":not") {
		if len(target.nodes) != 1 {
			return "", true
		}
		target = target.nodes[0]
		if target.kind != simpleSelector && target.kind != functionSelector || !strings.HasPrefix(target.value, ":") {
			return "", true
		}
		not = "not-"
	}

	if nth, ok := nthVariants[target.value]; ok && target.kind == functionSelector && len(target.nodes) == 1 {
		arg := target.nodes[0]
		isNumber := arg.kind == valueSelector && isPositiveInteger(arg.value)
		switch {
		case nth == "nth" && arg.kind == valueSelector && (arg.value == "odd" || arg.value == "even"):
			if (arg.value == "odd") == (not == "") {
				return "odd", false
			}
			return "even", false
		case isNumber:
			return not + nth + "-" + arg.value, false
		}
		return not + nth + "-[" + selectorToMinimalCSS(target.nodes) + "]", false
	}

	if not != "" {
		if s := z.variantSignature(z.printVariant(v)); s != "" && s == z.variantSignature("not-["+target.value+"]") {
			return "not-[&" + target.value + "]", false
		}
	}
	return "", false
}
