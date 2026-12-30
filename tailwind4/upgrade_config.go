package tailwind4

import (
	"cmp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
)

// Port of codemods/config/migrate-js-config.ts in packages/@tailwindcss-upgrade: a config
// for Tailwind 3 as rules in a stylesheet for Tailwind 4.

// UpgradedConfig is what a config for Tailwind 3 is in a stylesheet for Tailwind 4. Each
// part is CSS, and empty when the config has nothing for it.
type UpgradedConfig struct {
	Variants  string // `@custom-variant`
	Theme     string // `@theme`
	Utilities string // `@utility`, for a container that is not the default one
	// Gradients have an `@utility` each. They are not in the theme.
	Gradients []UpgradedGradient
	// Left are the settings that the stylesheet can't have, such as `theme.typography`.
	Left []string
}

var alphaValue = lazyregexp.New(`\s*/\s*<alpha-value>`)

// upgradedSections are those of the theme that Tailwind 3 has itself, and that of the plugin
// for container queries, which is a part of Tailwind 4. Other sections are for plugins.
var upgradedSections = strings.Fields(`accentColor animation aria aspectRatio backdropBlur
	backdropBrightness backdropContrast backdropGrayscale backdropHueRotate backdropInvert backdropOpacity
	backdropSaturate backdropSepia backgroundColor backgroundImage backgroundOpacity backgroundPosition
	backgroundSize blur borderColor borderOpacity borderRadius borderSpacing borderWidth boxShadow
	boxShadowColor brightness caretColor colors columns container containers content contrast cursor data
	divideColor divideOpacity divideWidth dropShadow fill flex flexBasis flexGrow flexShrink fontFamily
	fontSize fontWeight gap gradientColorStops gradientColorStopPositions grayscale gridAutoColumns
	gridAutoRows gridColumn gridColumnEnd gridColumnStart gridRow gridRowEnd gridRowStart
	gridTemplateColumns gridTemplateRows height hueRotate inset invert keyframes letterSpacing lineHeight
	listStyleImage listStyleType margin lineClamp maxHeight maxWidth minHeight minWidth objectPosition
	opacity order outlineColor outlineOffset outlineWidth padding placeholderColor placeholderOpacity
	ringColor ringOffsetColor ringOffsetWidth ringOpacity ringWidth rotate saturate scale screens
	scrollMargin scrollPadding sepia skew size space spacing stroke strokeWidth supports
	textDecorationColor textDecorationThickness textColor textIndent textOpacity textUnderlineOffset
	transformOrigin transitionDelay transitionDuration transitionProperty transitionTimingFunction
	translate willChange width zIndex`)

// Config turns the theme and the dark mode of a config into CSS. Its plugins and its content
// are not a part of that. The Upgrader has to have the same config in `@config`.
func (u *Upgrader) Config(config *tailwind.Obj) (result *UpgradedConfig, err error) {
	defer catch(&err)
	result = &UpgradedConfig{}

	var variants []*node
	addVariant := func(name string, nodes ...*node) {
		variants = append(variants, atRule("@custom-variant", name, nodes...))
	}
	if mode, ok := config.Get("darkMode"); ok {
		var warnings []string
		switch dark := darkSelectors(orNil(mode), func(text string) { warnings = append(warnings, text) }).(type) {
		case string:
			addVariant("dark (" + u.withPrefix(dark) + ")")
		case []any:
			var nodes []*node
			for _, selector := range dark {
				nodes = append(nodes, inVariant(u.withPrefix(jsString(selector))))
			}
			if len(dark) == 1 && nodes[0].nodes[0].name == "@slot" {
				addVariant("dark (" + u.withPrefix(jsString(dark[0])) + ")")
			} else if len(dark) > 0 {
				addVariant("dark", nodes...)
			}
		}
	}

	given, _ := config.Get("theme")
	if o, ok := given.(*tailwind.Obj); ok {
		sections := func(v any) {
			for name := range entries(v) {
				if name != "extend" && !slices.Contains(upgradedSections, name) && !slices.Contains(result.Left, "theme."+name) {
					result.Left = append(result.Left, "theme."+name)
				}
			}
		}
		sections(o)
		extend, _ := o.Get("extend")
		sections(extend)
	}

	// The theme of the config alone, since its plugins have their own in their place
	alone := tailwind.NewObj()
	for name, value := range config.All() {
		if name != "plugins" && name != "content" {
			alone.Set(name, value)
		}
	}
	merged := resolveConfig(u.ds.theme, nil, configFile{config: alone}).theme
	theme := deepMerge(merged.object())
	u.screens = map[string]string{}
	drop := func(name string) any {
		section, _ := theme.Get(name)
		theme.Delete(name)
		return orNil(section)
	}
	resets := map[string]bool{}
	for _, name := range merged.replaced {
		resets[name] = true
	}
	if !resets["spacing"] {
		u.dropMultiples(theme)
	}

	var keyframes []*node
	for name, steps := range entries(drop("keyframes")) {
		keyframes = append(keyframes, atRule("@keyframes", name, fixes{}.cssInJS(u.ds.budget, steps)...))
	}
	if container := drop("container"); container != nil {
		if nodes := u.ds.containerNodes(container); len(nodes) > 0 {
			result.Utilities = toCSS([]*node{atRule("@utility", "container", nodes...)})
		}
	}
	result.Gradients = u.gradients(theme)
	for name, value := range entries(drop("aria")) {
		if text, isTrue := strings.CutPrefix(jsString(value), name+"="); !isTrue || strings.Trim(text, `"'`) != "true" {
			addVariant("aria-" + name + " (&[aria-" + jsString(value) + "])")
		}
	}
	for name, value := range entries(drop("data")) {
		if jsString(value) != name {
			addVariant("data-" + name + " (&[data-" + jsString(value) + "])")
		}
	}
	for name, value := range entries(drop("supports")) {
		if !isVariableTest(name, jsString(value)) {
			addVariant("supports-"+name, atRule("@supports", "("+jsString(value)+")", atRule("@slot", "")))
		}
	}
	if screens, ok := theme.Get("screens"); ok {
		widths := tailwind.NewObj()
		var others []*node
		for name, value := range entries(screens) {
			if width, ok := onlyMinimum(value); ok {
				widths.Set(name, width)
			} else if query := mediaQuery(value); query != "" {
				u.screens[name] = query
				others = append(others, decl("--breakpoint-"+escape(name), "initial"))
				addVariant(name, atRule("@media", query, atRule("@slot", "")))
			}
		}
		theme.Set("screens", widths)
		if !resets["screens"] {
			keyframes = append(others, keyframes...)
		}
	}

	result.Theme = u.themeCSS(theme, resets, keyframes)
	result.Variants = toCSS(variants)
	return result, nil
}

// withPrefix gives the classes in the selector for the dark mode the prefix of the config, as
// Tailwind 3 does: a page with the prefix `tw-` is dark in an element with `class="tw-dark"`.
func (u *Upgrader) withPrefix(selector string) string {
	if u.options.Prefix == "" || u.options.LikeTailwind || strings.HasPrefix(selector, "@media (") {
		return selector
	}
	return classInSelector.ReplaceAllStringFunc(selector, func(part string) string {
		if part[0] != '.' {
			return part // [data-mode="a.b"]
		}
		return "." + u.options.Prefix + part[1:]
	})
}

var classInSelector = lazyregexp.New(`\[[^\]]*\]|\.[a-zA-Z_][\w-]*`)

// inVariant returns a rule for a selector or an at-rule such as `@media print { & }` of a
// variant, with `@slot` in it.
func inVariant(selector string) *node {
	outer := styleRule(selector, atRule("@slot", ""))
	if !strings.HasPrefix(selector, "@") {
		return outer
	}
	before, inner, hasBlock := strings.Cut(strings.TrimSuffix(trim(selector), "}"), "{")
	if n := (fixes{}).rule(trim(before), atRule("@slot", "")); !hasBlock || trim(inner) == "" || trim(inner) == "&" {
		return n
	}
	return fixes{}.rule(trim(before), inVariant(trim(inner)))
}

// onlyMinimum returns the width of a screen that is one: `640px` or `{ min: '640px' }`.
func onlyMinimum(screen any) (any, bool) {
	switch screen := screen.(type) {
	case string:
		return screen, true
	case *tailwind.Obj:
		if min, ok := screen.Get("min"); ok && screen.Len() == 1 {
			return min, true
		}
	}
	return nil, false
}

// isVariableTest reports whether a condition such as `(gap: var(--x))` is what `supports-gap`
// tests without a config.
func isVariableTest(name, value string) bool {
	ast := fixes{}.parseValue(value)
	if len(ast) == 1 && ast[0].isFunction("") {
		ast = ast[0].nodes
	}
	return len(ast) == 3 && ast[0].kind == wordValue && ast[0].value == name && ast[2].isFunction("var")
}

// dropMultiples is removeUnnecessarySpacingKeys: a value in `spacing` that `--spacing` gives
// by itself is not needed.
func (u *Upgrader) dropMultiples(theme *tailwind.Obj) {
	scale, _ := u.ds.theme.get("--spacing")
	size, unit, ok := splitNumber(scale)
	spacing, _ := theme.Get("spacing")
	if !ok || unit == "" {
		return
	}
	multiples := map[string]any{}
	for key, value := range entries(spacing) {
		multiples[key] = value
	}
	for key, value := range multiples {
		s, _ := value.(string)
		n, itsUnit, ok := splitNumber(s)
		if ok && itsUnit == unit && isValidSpacingMultiplier(key) && n == toNumber(key)*size {
			spacing.(*tailwind.Obj).Delete(key)
			u.ds.theme.clearNamespace(escape("--spacing-"+strings.ReplaceAll(key, ".", "_")), 0)
		}
	}
}

var numberAndUnit = lazyregexp.New(`^([0-9.]+)(.*)$`)

func splitNumber(value string) (n float64, unit string, ok bool) {
	m := numberAndUnit.FindStringSubmatch(value)
	if m == nil {
		return 0, "", false
	}
	return parseFloatPrefix(m[1]), m[2], true
}

// themeCSS writes the theme as `@theme`. rules come after its variables.
func (u *Upgrader) themeCSS(theme *tailwind.Obj, resets map[string]bool, rules []*node) string {
	var sections [][]string
	var inline, taken []string
	last, isDone := "", map[string]bool{}
	add := func(section, line string) {
		if len(sections) == 0 || section != last {
			sections = append(sections, nil)
			last = section
		}
		sections[len(sections)-1] = append(sections[len(sections)-1], line)
	}
	reset := func(section, name string) {
		if resets[name] && !isDone[name] {
			isDone[name] = true
			if namespace, ok := (fixes{}).variableName([]string{name}); ok && namespace != "" {
				add(section, escape("--"+namespace)+"-*: initial;")
			}
		}
	}
	eachThemeValue(theme, nil, func(keys []string, value any) {
		text, isString := value.(string)
		n, isNumber := number(value)
		switch {
		case isNumber:
			text = numberString(n)
		case isString:
			text = strings.Replace(alphaValue.ReplaceAllString(text, ""), "<alpha-value>", "1", 1)
			n = parseFloatPrefix(text)
		default:
			return
		}
		if keys[0] == "opacity" {
			if n >= 0 && n <= 1 {
				text = numberString(n*100) + "%"
			}
			if len(keys) > 1 && keys[1] == strings.TrimSuffix(text, "%") && isValidOpacityValue(keys[1]) {
				return
			}
		}
		name, ok := fixes{}.variableName(keys)
		if !ok || name == "border-color" { // which only the base styles of Tailwind 3 have
			return
		}
		section := sectionOf(keys)
		if !strings.HasPrefix(name, "default-") {
			reset(section, keys[0])
		}
		line := "  " + escape("--"+name) + ": " + text + ";\n"
		switch {
		case u.options.LikeTailwind:
		case u.isTaken("--" + name):
			taken = append(taken, line)
			return
		// See isLate. And drop-shadow() has a single shadow in it: Tailwind 4 writes one for each
		// only when it knows the value, and not for a variable
		case strings.Contains(text, "var("), keys[0] == "dropShadow" && len(segment(text, ',')) > 1:
			inline = append(inline, line)
			return
		}
		add(section, escape("--"+name)+": "+text+";")
		if height := "--" + name + "--line-height"; !u.options.LikeTailwind && keys[0] == "fontSize" && len(keys) == 2 && !resets["fontSize"] && !hasLineHeight(theme, keys[1]) {
			if _, ok := u.own.resolveKey(0, height); ok {
				add(section, escape(height)+": initial;")
			}
		}
	})
	var parts []string
	if len(inline) > 0 {
		parts = append(parts, "@theme inline {\n"+strings.Join(inline, "")+"}\n")
	}
	if len(taken) > 0 { // without `reference`, the stylesheet would have a second value for it
		parts = append(parts, "@theme inline reference {\n"+strings.Join(taken, "")+"}\n")
	}
	inlined := strings.Join(parts, "\n")
	if len(sections) == 0 && len(rules) == 0 {
		return inlined
	}

	var b strings.Builder
	b.WriteString("@theme {\n")
	for i, lines := range sections {
		if i > 0 {
			b.WriteString("\n")
		}
		for _, line := range lines {
			b.WriteString("  " + line + "\n")
		}
	}
	for i, n := range rules {
		if b.Len() > len("@theme {\n") && (i == 0 || n.kind != declarationNode) {
			b.WriteString("\n")
		}
		for line := range strings.Lines(toCSS([]*node{n})) {
			b.WriteString("  " + line)
		}
	}
	b.WriteString("}\n")
	if inlined != "" {
		b.WriteString("\n" + inlined)
	}
	return b.String()
}

// hasLineHeight reports whether a size for text comes with a line height.
func hasLineHeight(theme *tailwind.Obj, size string) bool {
	sizes, _ := theme.Get("fontSize")
	o, _ := sizes.(*tailwind.Obj)
	if o == nil {
		return false
	}
	value, _ := o.Get(size)
	list, _ := value.([]any)
	return len(list) > 1
}

// sectionOf is createSectionKey: variables of the same section stand together.
func sectionOf(keys []string) string {
	end := len(keys) - 1
	for i := range end {
		if strings.HasPrefix(keys[i+1], "-") {
			end = i
			break
		}
	}
	return strings.Join(keys[:max(end, 0)], "-")
}

// NewPrefix returns the prefix that Tailwind 4 can have for one of Tailwind 3: `tw` for `tw-`.
func NewPrefix(prefix string) string {
	return cmp.Or(prefixLetters.FindString(strings.ToLower(prefix)), "tw")
}

var prefixLetters = lazyregexp.New(`[a-z]+`)

// Value replaces `theme(…)` in a value by the variable of the theme, as Tailwind 4 recommends
// it: `var(--color-red-500)` for `theme('colors.red.500')`. In the condition of a rule such as
// `@media` a variable doesn't work, so there it is `--theme(--breakpoint-md)`.
func (u *Upgrader) Value(value string, isCondition bool) string {
	if !strings.Contains(value, "theme(") {
		return value
	}
	converted := value
	u.z.try(func() {
		if isCondition {
			converted = fixes{}.replaceTheme(fixes{}.parseValue(value), u.z.themeCall)
		} else {
			converted, _ = u.z.convertTheme(value, false)
		}
	})
	return converted
}

// Screen returns the condition for a media query that a screen of the config stands for, or ""
// when there is no such screen. It is only for after [Upgrader.Config].
func (u *Upgrader) Screen(name string) string {
	if query := u.screens[name]; query != "" {
		return query
	}
	if u.Variable("screens."+name) == "" {
		return ""
	}
	return "(width >= theme(--breakpoint-" + name + "))"
}

// Variable returns the variable of the theme for a path such as `borderColor.DEFAULT`, or ""
// when the theme has none.
func (u *Upgrader) Variable(path string) string {
	name := u.z.variableFor(path)
	if name != "" && u.isTaken(name) {
		return "" // it is one of the project
	}
	return name
}

// Theme returns the value of a variable in the theme, or "".
func (u *Upgrader) Theme(variable string) string {
	value, _ := u.ds.theme.resolveKeyValue(variable)
	return value
}

// IsInline reports whether a variable is only a name for a value: one from a config or a plugin
// is in no rule of the CSS.
func (u *Upgrader) IsInline(variable string) bool {
	_, v := u.ds.theme.findKey([]string{variable})
	return v != nil && v.options&themeInline != 0
}

// WithPrefix returns the name that a variable of the theme has in the CSS: `--tw-color-red-500`
// for `--color-red-500` in a project with the prefix `tw`.
func (u *Upgrader) WithPrefix(variable string) string { return u.ds.theme.prefixKey(variable) }

// IsUtilityName reports whether a class can be the name of a `@utility`.
func IsUtilityName(class string) bool {
	kind, ok := cssUtilityKind(class)
	return ok && kind == staticUtility
}

// IsVariantName reports whether a variant can have the name in a `@custom-variant`.
func IsVariantName(name string) bool { return validVariantName.MatchString(name) }
