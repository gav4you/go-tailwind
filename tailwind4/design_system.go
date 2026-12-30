package tailwind4

import (
	"slices"
	"strings"
)

// Port of design-system.ts.

// designSystem is what a stylesheet defines: its theme, utilities and variants.
// It remembers what it made for each class name.
type designSystem struct {
	theme     *theme
	utilities *utilities
	variants  *variants
	legacy    *themeFunction  // for paths of Tailwind 3, such as `colors.red.500`; nil until there is one
	important bool            // make every utility `!important`
	invalid   map[string]bool // class names that make nothing
	applying  int             // how deep the utilities of plugins are in others
	using     int             // how deep the variants of the stylesheet are in others
	source    *Place          // the `@tailwind utilities`, which is where rules for class names come from
	budget    *budget         // for the stylesheet and all class names
	own       map[string]bool // the names of the `@utility` rules, without -*
	mistakes  *mistakes       // in the stylesheet, or nil while it doesn't matter
	fixes

	parsed         map[string][]*candidate
	keepsFew       bool // see once
	parsedVariants orderedMap[string, parsedVariant]
	oldVariants    map[string]parsedVariant // of class names that were forgotten
	compounds      int                      // how many compound variants the one that is read is in
	tooDeep        bool                     // it is in too many
	inner          string                   // parsedVariant.inner of the last one
	compiled       map[compiledKey][]compiledRule
	order          map[*variant]int // nil when there is a new variant
	lastOrder      map[*variant]int
	ordered        []*variant // the variants in lastOrder, as they were parsed
	tracked        map[string][]*themeValue
}

// parsedVariant is what the text of a variant means.
type parsedVariant struct {
	*variant        // nil when it is not valid
	inner    string // the text of the variant that was read for it, or ""
}

type compiledKey struct {
	candidate        *candidate
	respectImportant bool
}

func newDesignSystem(t *theme, b *budget) *designSystem {
	ds := &designSystem{
		theme:     t,
		budget:    b,
		fixes:     t.fixes,
		utilities: newUtilities(t),
		variants:  newVariants(t),
		invalid:   map[string]bool{},
		own:       map[string]bool{},
	}
	ds.dropClasses()
	return ds
}

// parse lists the ways to read a class name. It returns the same candidates
// every time.
func (ds *designSystem) parse(class string) []*candidate {
	candidates, ok := ds.parsed[class]
	if !ok {
		if ds.keepsFew && len(ds.parsed) > 1000 {
			clear(ds.parsed)
			clear(ds.compiled)
		}
		candidates = ds.longestOwn(ds.parseCandidate(class))
		if len(candidates) > 0 {
			ds.budget.allow(class)
		}
		ds.parsed[class] = candidates
	} else if ds.oldVariants != nil && strings.Contains(class, ":") {
		ds.readVariants(class) // variantOrder has to know them
	}
	return candidates
}

// longestOwn leaves out what a class name also means when a utility of the project or of a
// plugin has more of it as its name: with `@utility text-stroke-*` and `--text-stroke-red`,
// `text-stroke-red` is a font size too, called `stroke-red`: #18102. The candidates come
// with the longest name first.
func (ds *designSystem) longestOwn(candidates []*candidate) []*candidate {
	if !ds.corrected || len(candidates) < 2 {
		return candidates
	}
	for i, c := range candidates {
		if c.kind != functionalCandidate {
			continue
		}
		for _, u := range ds.utilities.byName[functionalUtility][c.root] {
			if !u.isOwn {
				continue
			}
			if nodes := u.compile(c); nodes != nil && !slices.Equal(nodes, nothing) {
				return candidates[:i+1]
			}
		}
	}
	return candidates
}

// once calls a function that looks at very many class names, such as the more than 20,000 that
// Tailwind suggests. What those are made of takes 100 MB, and nobody asks for most of it again, so
// it isn't kept.
func (ds *designSystem) once(f func()) {
	parsed, compiled := ds.parsed, ds.compiled
	ds.parsed, ds.compiled, ds.keepsFew = map[string][]*candidate{}, map[compiledKey][]compiledRule{}, true
	defer func() { ds.parsed, ds.compiled, ds.keepsFew = parsed, compiled, false }()
	f()
}

// variantOrder numbers all variants that were parsed. Variants that are equal
// for the order of rules have the same number.
func (ds *designSystem) variantOrder() map[*variant]int {
	if ds.order != nil {
		return ds.order
	}

	var variants []*variant
	for _, v := range ds.parsedVariants.all() {
		if v.variant != nil {
			variants = append(variants, v.variant)
		}
	}
	if ds.lastOrder != nil && slices.Equal(variants, ds.ordered) {
		ds.order = ds.lastOrder
		return ds.order
	}
	sorted := slices.Clone(variants)
	slices.SortStableFunc(sorted, func(a, z *variant) int {
		if order := ds.variants.compare(a, z); order != notComparable {
			return order
		}
		return 0
	})

	ds.budget.spend(int64(10 * len(sorted))) // each `@apply` can have a new one

	order := make(map[*variant]int, len(sorted))
	n := 0
	for i, v := range sorted {
		if i > 0 && ds.variants.compare(sorted[i-1], v) != 0 {
			n++
		}
		order[v] = n
	}
	ds.order, ds.lastOrder, ds.ordered = order, order, variants
	return order
}

// resolveThemeValue finds the value for `--theme(--color-red-500 / 50%)`.
func (ds *designSystem) resolveThemeValue(path string, options themeOptions) (string, bool) {
	if !strings.HasPrefix(path, "--") {
		if ds.legacy == nil {
			ds.useConfigs(nil, nil)
		}
		return ds.legacy.resolve(path)
	}
	opacity := ""
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		path, opacity = trim(path[:i]), trim(path[i+1:])
	}
	value, ok := ds.theme.resolveKey(options, path)
	if opacity != "" && value != "" {
		return ds.withAlpha(value, opacity), true
	}
	return value, ok
}

// trackUsedVariables marks the theme variables that a value uses.
func (ds *designSystem) trackUsedVariables(value string) {
	variables, ok := ds.tracked[value]
	if !ok {
		for _, name := range ds.extractUsedVariables(value) {
			if v := ds.theme.used(name); v != nil {
				variables = append(variables, v)
			}
		}
		ds.tracked[value] = variables
	}
	for _, v := range variables {
		v.options |= themeUsed
	}
}

// dropClasses removes all that it remembers of class names.
func (ds *designSystem) dropClasses() {
	ds.parsed, ds.compiled = map[string][]*candidate{}, map[compiledKey][]compiledRule{}
	ds.tracked, ds.oldVariants = map[string][]*themeValue{}, nil
}

// forget makes the design system one that hasn't seen the class names of any build yet,
// where it had read that many variants and these names made nothing. It still knows what it
// made for each name.
func (ds *designSystem) forget(variants int, invalid map[string]bool) {
	if ds.oldVariants == nil {
		ds.oldVariants = map[string]parsedVariant{}
	}
	for _, e := range ds.parsedVariants.truncate(variants) {
		ds.oldVariants[e.key] = e.value
	}
	ds.invalid, ds.order = invalid, nil
	for _, v := range ds.theme.values.all() {
		v.options &^= themeUsed
	}
}
