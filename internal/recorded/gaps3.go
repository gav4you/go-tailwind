package recorded

// gaps3 has the tests of Tailwind 3 that package tailwind, or gotwjs for a
// config that needs a JavaScript engine, is known to give another result for,
// with the reason. TestRecorded fails when one of them passes, so the list
// stays true.
var gaps3 = func() map[string]string {
	gaps := map[string]string{}
	for why, tests := range map[string][]string{
		"experimental.optimizeUniversalDefaults is ignored": {
			"apply: rules with vendor prefixes are still separate when optimizing defaults rules",
			"experimental: experimental universal selector improvements (box-shadow)",
			"experimental: experimental universal selector improvements (pseudo hover)",
			"experimental: experimental universal selector improvements (multiple classes: group)",
			"experimental: experimental universal selector improvements (child selectors: divide-y)",
			"experimental: experimental universal selector improvements (hover:divide-y)",
			"experimental: experimental universal selector improvements (#app important)",
			"resolve-defaults-at-rules: legacy pseudo-element syntax is supported",
			"resolve-defaults-at-rules: selectors are reduced to the lowest possible specificity",
			"resolve-defaults-at-rules: apply to rule in base layer puts defaults first with optimizeUniversalDefaults",
			"resolve-defaults-at-rules: optimize universal defaults groups :has separately",
		},
		"theme.container.screens is ignored when it is a list": {
			"containerPlugin: screens can be passed explicitly",
			"containerPlugin: screens are ordered ascending by min-width",
			"containerPlugin: setting all options at once",
			"containerPlugin: container can use variants",
		},
		"the extractors of Tailwind 2's purge option are ignored": {
			"custom-extractors: legacy > defaultExtractor",
			"custom-extractors: legacy > extractors array",
			"normalize-config: should normalize extractors $config #2",
			"normalize-config: should normalize extractors $config #3",
		},
		"the error message for nested CSS lacks Tailwind's advice": {
			"apply: applying classes with nested CSS should result in an error",
			"apply: applying user defined classes with nested CSS should result in an error",
		},
		"a function in darkMode is ignored": {
			"dark-mode: should support fn selectors for the dark mode variant",
		},
		"the default null of a variant that a plugin adds is ignored": {
			"match-variants: should be possible to use `null` as a DEFAULT value",
		},
		"theme() cannot read quotes that end before the opacity": {
			"evaluateTailwindFunctions: Theme functions with alpha with quotes value around color only",
		},
		"values that are only braces, as in w-[{}], are ignored": {
			"arbitrary-values: arbitrary values",
		},
		"gotwjs: the postcss that a plugin gets has no rule()": {
			"custom-plugins: plugins can create utilities with raw PostCSS nodes",
			"custom-plugins: plugins can create utilities with mixed object styles and PostCSS nodes",
			"custom-plugins: plugins can add base styles with raw PostCSS nodes",
			"custom-plugins: plugins can create components with raw PostCSS nodes",
			"custom-plugins: plugins can create components with mixed object styles and raw PostCSS nodes",
		},
		"gotwjs: addVariant() cannot take options": {
			"kitchen-sink: it works",
		},
		"gotwjs: a panic when one of a variant's functions changes the container": {
			"parallel-variants: a function that returns parallel variants can modify the container",
		},
		"gotwjs: the extractors of Tailwind 2's purge option are ignored": {
			`normalize-config: should still be possible to use the "old" v2 config`,
		},
	} {
		for _, test := range tests {
			gaps[test] = why
		}
	}
	return gaps
}()
