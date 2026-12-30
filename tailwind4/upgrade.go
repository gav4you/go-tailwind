package tailwind4

import (
	"strings"
	"sync"

	"github.com/gav4you/go4wind/tailwind"
)

// Port of the changes that Tailwind's upgrade tool makes to class names and to `theme(…)`
// (packages/@tailwindcss-upgrade/src/codemods/template). internal/upgrade has the rest of
// that tool. What go4wind does in another way on purpose is marked with "Not so in
// Tailwind's tool".

// UpgradeOptions are the options of [Compiler.Upgrader].
type UpgradeOptions struct {
	// From3 says that the class names are those of Tailwind 3. Otherwise they are already
	// for version 4, and only get their newest form.
	From3 bool

	// Prefix is the one that the config for version 3 has, such as "tw-". The stylesheet
	// has the new one.
	Prefix string

	// Config is the config of the project, or nil. The stylesheet names it too.
	Config *tailwind.Obj
}

// Upgrader changes class names and `theme(…)` so that they mean in this version of Tailwind
// what they meant in an older one. It is what `go4wind upgrade` uses. It must not be used by
// more than one goroutine at a time.
type Upgrader struct {
	ds      *designSystem
	z       *Canonicalizer
	options UpgradeOptions
	config  *mergedTheme      // what the config itself says, or nil
	renamed map[string]string // classes that Tailwind 4 has another name for
	classes map[string]string // results of Class
}

// Upgrader returns what changes class names for the stylesheet. It makes the Compiler know
// the names that only older versions have, so that one can't be used for builds any more.
func (c *Compiler) Upgrader(o UpgradeOptions) *Upgrader {
	u := &Upgrader{
		ds:      c.ds,
		z:       c.Canonicalizer(CanonicalizeOptions{}),
		options: o,
		renamed: map[string]string{
			"overflow-ellipsis":   "text-ellipsis",
			"flex-grow":           "grow",
			"flex-grow-0":         "grow-0",
			"flex-shrink":         "shrink",
			"flex-shrink-0":       "shrink-0",
			"decoration-clone":    "box-decoration-clone",
			"decoration-slice":    "box-decoration-slice",
			"bg-left-top":         "bg-top-left",
			"bg-left-bottom":      "bg-bottom-left",
			"bg-right-top":        "bg-top-right",
			"bg-right-bottom":     "bg-bottom-right",
			"object-left-top":     "object-top-left",
			"object-left-bottom":  "object-bottom-left",
			"object-right-top":    "object-top-right",
			"object-right-bottom": "object-bottom-right",
		},
		classes: map[string]string{},
	}
	if o.Config != nil {
		u.config = resolveConfig(plainDesignSystem().theme, nil, configFile{config: o.Config}).theme
	}
	if o.From3 {
		// Version 4 has a class of this name too, which does something else
		u.renamed["outline-none"] = "outline-hidden"
	}
	for old := range u.renamed {
		u.ds.utilities.static(old, func() []*node { return nil })
	}
	if u.movesPrefix() {
		// These make nothing by themselves, so Tailwind doesn't know them. With a prefix
		// they still get the new one
		for _, name := range []string{"group", "peer"} {
			u.ds.utilities.typed(name, func(c *candidate) []*node {
				nodes := []*node{decl("--phantom-class", name)}
				if c.modifier != nil {
					nodes = append(nodes, decl("--phantom-modifier", c.modifier.value))
				}
				return nodes
			})
		}
	}
	return u
}

// movesPrefix reports whether class names have a prefix that is written in another way in
// version 4: `tw-flex` is `tw:flex`.
func (u *Upgrader) movesPrefix() bool {
	return u.options.From3 && u.options.Prefix != "" && u.ds.theme.prefix != ""
}

// classSteps are DEFAULT_MIGRATIONS of the tool, in the same order.
var classSteps = []func(*Upgrader, string) string{
	(*Upgrader).fillBrackets,
	(*Upgrader).movePrefix,
	(*Upgrader).rewrite,
	(*Upgrader).rename,
	(*Upgrader).useKebabCase,
	(*Upgrader).renameSize,
	(*Upgrader).useScreen,
	(*Upgrader).orderVariants, // before those that change variants
	(*Upgrader).addVar,
	(*Upgrader).splitColumns,
	(*Upgrader).useIn,
}

// Class returns what to write for a class name. That is the name itself when it doesn't
// need to change, and when Tailwind doesn't know it.
func (u *Upgrader) Class(name string) string {
	now, ok := u.classes[name]
	if !ok {
		defer u.z.start()()
		if !u.z.try(func() { now = u.upgrade(name) }) {
			now = name
		}
		u.classes[name] = now
	}
	return now
}

func (u *Upgrader) upgrade(name string) string {
	now := name
	for _, step := range classSteps {
		now = step(u, now)
	}
	now = u.z.class(now)
	// `duration` can be read as a class name, because `duration-100` is one
	if !u.z.utility(now).valid {
		return name
	}
	return now
}

// IsPlainWord reports whether a class name can also be a word of another language, such as
// `flex`, `border` or `blur`. known says whether Tailwind can read it as a class name at all.
func (u *Upgrader) IsPlainWord(name string) (plain, known bool) {
	candidates := u.ds.parse(name)
	if len(candidates) == 0 {
		return true, false
	}
	c := candidates[0]
	switch {
	case len(c.variants) > 0 || c.kind == arbitraryCandidate:
		return false, true
	case strings.Contains(c.root, "-"):
		return false, true
	case c.kind == functionalCandidate && (c.value != nil || c.modifier != nil):
		return false, true
	}
	return true, true
}

// fillBrackets is migrateEmptyArbitraryValues: `group-[]:flex` becomes `group-[&]:flex`,
// which can be read.
func (u *Upgrader) fillBrackets(name string) string {
	if !strings.Contains(name, "-[]") || len(u.ds.parse(name)) > 0 {
		return name
	}
	return strings.ReplaceAll(strings.ReplaceAll(name, "-[]:", "-[&]:"), "-[]/", "-[&]/")
}

// movePrefix is migratePrefix: `hover:tw-flex` becomes `tw:hover:flex`.
func (u *Upgrader) movePrefix(name string) string {
	if !u.movesPrefix() {
		return name
	}
	parts := segment(name, ':')
	base := parts[len(parts)-1]
	start := len(name) - len(base)

	important, negative := "", ""
	if strings.HasSuffix(base, "!") {
		important, base = "!", base[:len(base)-1]
	} else if strings.HasPrefix(base, "!") {
		important, base = "!", base[1:]
	}
	if strings.HasPrefix(base, "-") {
		negative, base = "-", base[1:]
	}
	if !strings.HasPrefix(base, "[") {
		var ok bool
		if base, ok = strings.CutPrefix(base, u.options.Prefix); !ok {
			return name
		}
	}

	prefix := u.ds.theme.prefix
	u.ds.theme.prefix = ""
	defer func() { u.ds.theme.prefix = prefix }()
	candidates := u.ds.parseCandidate(name[:start] + negative + base + important)
	u.ds.theme.prefix = prefix
	if len(candidates) == 0 {
		return name
	}
	return u.ds.printCandidate(candidates[0])
}

// rewrite is migrateCanonicalizeCandidate. It writes a name as Tailwind 4 does: `!flex` is
// `flex!`, and `[color:_red_]` is `[color:red]`.
func (u *Upgrader) rewrite(name string) string {
	for _, c := range u.ds.parse(name) {
		if text := u.ds.printCandidate(c); text != name {
			return text
		}
	}
	return name
}

// rename is migrateSimpleLegacyClasses.
func (u *Upgrader) rename(name string) string {
	for _, c := range u.ds.parse(name) {
		if now, ok := u.renamed[c.root]; ok && c.kind == staticCandidate {
			c := *c
			c.root = now
			return u.ds.printCandidate(&c)
		}
	}
	return name
}

// useKebabCase is migrateCamelcaseInNamedValue: a config becomes variables in which
// `superRed` is `super-red`.
func (u *Upgrader) useKebabCase(name string) string {
	if !u.options.From3 {
		return name
	}
	for _, c := range u.ds.parse(name) {
		if c.kind != functionalCandidate {
			continue
		}
		c = c.clone()
		value, modifier := "", ""
		if c.value != nil && !c.value.arbitrary {
			value = c.value.value
			c.value.value = kebabCase(value)
		}
		if c.modifier != nil && !c.modifier.arbitrary {
			modifier = c.modifier.value
			c.modifier.value = kebabCase(modifier)
		}
		if value != "" && c.value.value != value || modifier != "" && c.modifier.value != modifier {
			return u.ds.printCandidate(c)
		}
	}
	return name
}

// newSizes are the classes for which version 4 has a smaller size than version 3, or none,
// so that they need another name to look the same.
var newSizes = map[string]string{
	"shadow":    "shadow-sm",
	"shadow-sm": "shadow-xs",
	"shadow-xs": "shadow-2xs",

	"inset-shadow":    "inset-shadow-sm",
	"inset-shadow-sm": "inset-shadow-xs",
	"inset-shadow-xs": "inset-shadow-2xs",

	"drop-shadow":    "drop-shadow-sm",
	"drop-shadow-sm": "drop-shadow-xs",

	"rounded":    "rounded-sm",
	"rounded-sm": "rounded-xs",

	"blur":    "blur-sm",
	"blur-sm": "blur-xs",

	"backdrop-blur":    "backdrop-blur-sm",
	"backdrop-blur-sm": "backdrop-blur-xs",

	"ring": "ring-3",

	"outline": "outline-solid",
}

// sizeKeys are the variables of the theme that these classes read.
var sizeKeys = map[string]string{
	"shadow":     "--shadow",
	"shadow-sm":  "--shadow-sm",
	"shadow-xs":  "--shadow-xs",
	"shadow-2xs": "--shadow-2xs",

	"drop-shadow":    "--drop-shadow",
	"drop-shadow-sm": "--drop-shadow-sm",
	"drop-shadow-xs": "--drop-shadow-xs",

	"rounded":    "--radius",
	"rounded-sm": "--radius-sm",
	"rounded-xs": "--radius-xs",

	"blur":    "--blur",
	"blur-sm": "--blur-sm",
	"blur-xs": "--blur-xs",

	"backdrop-blur":    "--backdrop-blur",
	"backdrop-blur-sm": "--backdrop-blur-sm",
	"backdrop-blur-xs": "--backdrop-blur-xs",

	"ring":   "--default-ring-width",
	"ring-3": "--ring-width-3",
}

// plainDesignSystem is what `@import "tailwindcss"` alone defines. Only its theme is read.
var plainDesignSystem = sync.OnceValue(func() *designSystem {
	c, err := Compile(`@import "tailwindcss";`, Options{})
	if err != nil {
		panic(err)
	}
	return c.ds
})

// renameSize is migrateLegacyClasses: `shadow` was in version 3 what `shadow-sm` is in 4. A
// class stays as it is when the project has a value of its own for the old or the new name.
func (u *Upgrader) renameSize(name string) string {
	if !u.options.From3 {
		return name
	}
	for _, c := range u.ds.parse(name) {
		base := *c
		base.variants, base.important = nil, false
		old := u.ds.printCandidate(&base)
		now, ok := newSizes[old]
		if !ok {
			continue
		}
		candidates := u.ds.parse(now)
		if len(candidates) == 0 || !u.hasPlainSizes(sizeKeys[old], sizeKeys[now]) {
			continue
		}
		renamed := *candidates[0]
		renamed.variants, renamed.important = c.variants, c.important
		return u.ds.printCandidate(&renamed)
	}
	return name
}

// hasPlainSizes reports whether the theme has Tailwind's own values for two variables.
func (u *Upgrader) hasPlainSizes(old, now string) bool {
	if old == "" || now == "" {
		return true
	}
	for _, key := range []string{old, now} {
		value, ok := u.ds.resolveThemeValue(key, themeInline)
		plain, isPlain := plainDesignSystem().resolveThemeValue(key, themeInline)
		if value != plain || ok != isPlain {
			return false
		}
	}
	return true
}

// useScreen is migrateMaxWidthScreen. Version 4 has no `max-w-screen-md` any more. What
// comes out of this is `max-w-(--breakpoint-md)` in the end.
func (u *Upgrader) useScreen(name string) string {
	for _, c := range u.ds.parse(name) {
		if c.kind != functionalCandidate || c.root != "max-w" || c.value == nil {
			continue
		}
		if screen, ok := strings.CutPrefix(c.value.value, "screen-"); ok {
			c = c.clone()
			c.value.value = "[theme(screens." + screen + ")]"
			return u.ds.printCandidate(c)
		}
	}
	return name
}

// orderVariants is migrateVariantOrder. Version 3 applies the variants from right to left
// and version 4 from left to right, which matters for those with a combinator: `*:first:p-0`
// of version 3 is `first:*:p-0` in version 4.
func (u *Upgrader) orderVariants(name string) string {
	if !u.options.From3 {
		return name
	}
	for _, c := range u.ds.parse(name) {
		if len(c.variants) <= 1 {
			continue
		}
		var atRules, elements, others []*variant
		isOrdered := false // whether the order of the others matters
		for _, v := range c.variants {
			effect := u.effectOf(v)
			switch {
			case effect.isAtRule:
				atRules = append(atRules, v)
			case effect.isElement:
				elements = append(elements, v)
			default:
				others = append(others, v)
				isOrdered = isOrdered || effect.hasCombinator
			}
		}
		if isOrdered {
			for i, j := 0, len(others)-1; i < j; i, j = i+1, j-1 {
				others[i], others[j] = others[j], others[i]
			}
		}
		order := append(append(elements, others...), atRules...)
		for i, v := range order {
			if v != c.variants[i] {
				c := *c
				c.variants = order
				return u.ds.printCandidate(&c)
			}
		}
	}
	return name
}

// variantEffect is what a variant puts around the declarations of a class.
type variantEffect struct {
	isAtRule      bool // nothing but at-rules, as `md` does
	isElement     bool // a pseudo-element, which has to come last in a selector
	hasCombinator bool
}

func (u *Upgrader) effectOf(v *variant) (e variantEffect) {
	e.isAtRule = true
	for _, r := range u.ds.compileCandidate(redWith(v), true) {
		e.add([]*node{r.node})
	}
	if v.kind == staticVariant && v.root == "dark" {
		e.isAtRule = true
	}
	return e
}

// redWith is a class with the variant that makes everything red.
func redWith(v *variant) *candidate {
	return &candidate{property: "color", arbitrary: "red", variants: []*variant{v}, raw: "candidate"}
}

func (e *variantEffect) add(nodes []*node) {
	for _, n := range nodes {
		switch {
		case n.kind == ruleNode && n.selector != ".candidate":
			e.isAtRule = false
			e.hasCombinator = e.hasCombinator || strings.ContainsAny(n.selector, " >+~")
			for _, element := range []string{
				"::after", "::backdrop", "::before", "::first-letter",
				"::first-line", "::marker", "::placeholder", "::selection",
			} {
				e.isElement = e.isElement || strings.Contains(n.selector, element)
			}
		case n.kind != ruleNode && n.kind != atRuleNode && !(n.kind == declarationNode && n.property == "color" && n.value == "red"):
			e.isAtRule = false
		}
		e.add(n.nodes)
	}
}

// addVar is migrateAutomaticVarInjection. Version 3 took `bg-[--x]` for `bg-[var(--x)]`.
func (u *Upgrader) addVar(name string) string {
	if !strings.Contains(name, "--") {
		return name
	}
	for _, c := range u.ds.parse(name) {
		c, changed := c.clone(), false
		add := func(c *candidate, value *string) {
			if text := withVar(*value); text != *value && !u.takesName(c, *value) {
				*value, changed = text, true
			}
		}
		if c.modifier != nil && c.modifier.arbitrary {
			add(c, &c.modifier.value)
		}
		for _, v := range c.variants {
			for ; v != nil; v = v.variant {
				if v.kind == functionalVariant && v.value != nil && v.value.arbitrary {
					add(redWith(v), &v.value.value)
				}
			}
		}
		if value := c.arbitraryValue(); value != nil {
			add(c, value)
		}
		if changed {
			return u.ds.printCandidate(c)
		}
	}
	return name
}

// withVar puts a variable in `var(…)`. With a space before it version 3 left it alone, and
// version 4 doesn't need that space.
func withVar(value string) string {
	if strings.HasPrefix(value, " --") {
		return value[1:]
	}
	if !strings.HasPrefix(value, "--") {
		return value
	}
	// `--theme(…)` is a function, unlike `--x,theme(…)`
	if strings.Contains(value, "(") && parseValue(value)[0].kind == functionValue {
		return value
	}
	return "var(" + value + ")"
}

// namedByVariables are the properties whose value is a name that starts with two dashes.
var namedByVariables = map[string]bool{
	"scroll-timeline-name": true,
	"timeline-scope":       true,
	"view-timeline-name":   true,
	"font-palette":         true,
	"anchor-name":          true,
	"anchor-scope":         true,
	"position-anchor":      true,
	"position-try-options": true,
	"scroll-timeline":      true,
	"animation-timeline":   true,
	"view-timeline":        true,
	"position-try":         true,
}

// takesName reports whether a class sets one of these properties to a value.
func (u *Upgrader) takesName(c *candidate, value string) (found bool) {
	for _, r := range u.ds.compileCandidate(c, true) {
		eachDeclaration([]*node{r.node}, func(n *node) {
			found = found || namedByVariables[n.property] && n.value == value
		})
	}
	return found
}

// splitColumns is migrateLegacyArbitraryValues: `grid-cols-[auto,1fr]` has a space in
// version 4.
func (u *Upgrader) splitColumns(name string) string {
	candidates := u.ds.parse(name)
	if len(candidates) == 0 {
		return name
	}
	c := candidates[0]
	if c.kind != functionalCandidate || c.value == nil || !c.value.arbitrary ||
		c.root != "grid-cols" && c.root != "grid-rows" && c.root != "object" {
		return name
	}
	c = c.clone()
	c.value.value = strings.Join(segment(c.value.value, ','), " ")
	return u.ds.printCandidate(c)
}

// useIn is migrateModernizeArbitraryValues: what is in an element with the class `group` is
// `in-[.group]:flex`, and was `group-[]:flex`.
func (u *Upgrader) useIn(name string) string {
	candidates := u.ds.parse(name)
	if len(candidates) == 0 {
		return name
	}
	c, changed := candidates[0].clone(), false
	for _, v := range c.variants {
		eachVariant(v, func(v, _ *variant) bool {
			if v.kind != compoundVariant || v.root != "group" || v.variant.kind != arbitraryVariant || v.variant.selector != "&" {
				return true
			}
			group := ""
			if u.ds.theme.prefix != "" {
				group = u.ds.theme.prefix + `\:`
			}
			group += "group"
			if v.modifier != nil {
				if v.modifier.arbitrary {
					return true
				}
				group += `\/` + v.modifier.value
			}
			if in := u.ds.parseVariant("in-[." + group + "]"); in != nil {
				*v, changed = *in.clone(), true
			}
			return true
		})
	}
	if !changed {
		return name
	}
	return u.ds.printCandidate(c)
}

// ---- theme(…) in stylesheets ----

// Value replaces each `theme(…)` in the value of a declaration by the variable that has the
// same value: `theme(colors.red.500)` is `var(--color-red-500)`.
func (u *Upgrader) Value(value string) string { return u.replaceTheme(value, false) }

// Params does this in what an at-rule such as @media has before its braces. No variable can
// be there, so it is `--theme(--breakpoint-md)` and not `var(--breakpoint-md)`.
func (u *Upgrader) Params(params string) string { return u.replaceTheme(params, true) }

// replaceTheme is createConverter with prettyPrint.
func (u *Upgrader) replaceTheme(value string, inParams bool) string {
	if !strings.Contains(value, "theme(") {
		return value
	}
	ast := parseValue(value)
	uses, modifiers := themeUses(ast)
	switch {
	case inParams || modifiers > 1:
		return replaceTheme(ast, u.themeCall)
	case uses == 0:
		return value
	}
	return replaceTheme(ast, func(path, fallback string) string {
		if modifiers > 0 {
			if len(segment(path, '/')) > 2 {
				return ""
			}
			if text := u.themeVariable(path, fallback); text != "" {
				return text
			}
			return u.themeCall(path, fallback)
		}
		return u.themeVariable(path, fallback)
	})
}

// themeVariable returns `var(--color-red-500)` for `colors.red.500`, or "".
func (u *Upgrader) themeVariable(path, fallback string) string {
	return u.z.themeVariable(path, fallback)
}

// themeCall returns `--theme(--color-red-500 / 50%)` for `colors.red.500/50%`, or "".
func (u *Upgrader) themeCall(path, fallback string) string {
	parts := segment(path, '/')
	for i, part := range parts {
		parts[i] = trim(part)
	}
	if parts[0] = u.z.variableFor(parts[0]); parts[0] == "" {
		return ""
	}
	parts[0] = u.ds.theme.prefixKey(parts[0])
	return "--theme(" + withFallback(strings.Join(parts, " / "), fallback) + ")"
}

// ---- what a stylesheet asks about the config ----

// MediaQuery returns what `@media screen(md)` and `@screen md` are in version 4, or "" when
// there is no such screen.
func (u *Upgrader) MediaQuery(screen string) string {
	value := u.setting("screens", screen)
	_, isWidth := value.(string)
	if _, ok := u.ds.resolveThemeValue("--breakpoint-"+screen, themeInline); ok || isWidth {
		return "(width >= theme(--breakpoint-" + screen + "))"
	}
	if !truthy(value) {
		return ""
	}
	return mediaQuery(value)
}

// setting is a value in the theme of the project's config, without what Tailwind has itself.
func (u *Upgrader) setting(section, key string) any {
	if u.config == nil {
		return nil
	}
	values, _ := u.config.section(section)
	value, _ := own(values, key)
	return value
}

// BorderColor returns the color that a border has in version 3 when no class says another
// one. ok is false when that is the color of the text, as it is in version 4.
func (u *Upgrader) BorderColor() (color string, ok bool) {
	value, _ := u.setting("borderColor", "DEFAULT").(string)
	if value == "currentcolor" {
		return "", false
	}
	if _, ok := u.ds.theme.get("--border-color"); !ok || value == "" {
		value = "var(--color-gray-200, currentcolor)"
	}
	return value, true
}

// ---- for internal/upgrade ----

// Segment splits a text at a character, but not in brackets and strings.
func Segment(text string, separator byte) []string { return segment(text, separator) }

// ImportPath returns what the first word of an `@import` names, unless that is a `url(…)`.
func ImportPath(word string) (path string, ok bool) {
	i := parseImport(parseValue(word))
	if i == nil {
		return "", false
	}
	return i.uri, true
}

// IsUtilityName reports whether `@utility` can define a class with this name.
func IsUtilityName(name string) bool {
	_, ok := cssUtilityKind(name)
	return ok
}
