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

	parsed         map[string][]*candidate
	parsedVariants orderedMap[string, *variant] // nil when not valid
	compounds      int                          // how many compound variants the one that is read is in
	tooDeep        bool                         // it is in too many
	compiled       map[compiledKey][]compiledRule
	order          map[*variant]int
	orderSize      int // how many variants there were when order was made
	tracked        map[string]bool
}

type compiledKey struct {
	candidate        *candidate
	respectImportant bool
}

func newDesignSystem(t *theme, b *budget) *designSystem {
	return &designSystem{
		theme:     t,
		budget:    b,
		utilities: newUtilities(t),
		variants:  newVariants(t),
		invalid:   map[string]bool{},
		parsed:    map[string][]*candidate{},
		compiled:  map[compiledKey][]compiledRule{},
		tracked:   map[string]bool{},
	}
}

// parse lists the ways to read a class name. It returns the same candidates
// every time.
func (ds *designSystem) parse(class string) []*candidate {
	candidates, ok := ds.parsed[class]
	if !ok {
		ds.budget.allow(class)
		candidates = ds.parseCandidate(class)
		ds.parsed[class] = candidates
	}
	return candidates
}

// variantOrder numbers all variants that were parsed. Variants that are equal
// for the order of rules have the same number.
func (ds *designSystem) variantOrder() map[*variant]int {
	if ds.order != nil && ds.orderSize == ds.parsedVariants.len() {
		return ds.order
	}

	var sorted []*variant
	for _, v := range ds.parsedVariants.all() {
		if v != nil {
			sorted = append(sorted, v)
		}
	}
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
	ds.order, ds.orderSize = order, ds.parsedVariants.len()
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
		return withAlpha(value, opacity), true
	}
	return value, ok
}

// trackUsedVariables marks the theme variables that a value uses.
func (ds *designSystem) trackUsedVariables(value string) {
	if ds.tracked[value] {
		return
	}
	ds.tracked[value] = true
	for _, variable := range extractUsedVariables(value) {
		ds.theme.markUsed(variable)
	}
}
