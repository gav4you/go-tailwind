package tailwind4

import (
	"cmp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
)

// Port of the class names part of Tailwind's upgrade tool, codemods/template in
// packages/@tailwindcss-upgrade. It finds the name that a class name of Tailwind 3 has in
// Tailwind 4.

// UpgradeOptions are the options of [NewUpgrader].
type UpgradeOptions struct {
	// Prefix is that of the config for Tailwind 3, such as `tw-`. The stylesheet has the new
	// one, `prefix(tw)`.
	Prefix string
	// Respell also changes class names that look the same in both versions to the way that
	// Tailwind 4 recommends, as Tailwind's own tool does it: `rounded` to `rounded-sm` and
	// `h-[18rem]` to `h-72`.
	Respell bool
	// NewLook takes what Tailwind 4 draws in another way on purpose, such as gradients whose
	// colors are mixed in OKLab.
	NewLook bool
	// LikeTailwind leaves out what Tailwind's own tool does not do.
	LikeTailwind bool
	// SetsVariable reports whether the project gives a custom property a value outside its
	// theme. In Tailwind 4, `rounded` is `var(--radius, 0.25rem)`. It can be nil.
	SetsVariable func(name string) bool
}

// Upgrader finds the names of Tailwind 4 for class names of Tailwind 3. It must not be used
// by more than one goroutine at a time.
type Upgrader struct {
	z       *Canonicalizer
	ds      *designSystem
	options UpgradeOptions
	own     *theme            // Tailwind's, without that of the project
	old     map[string]string // the variables for the theme of Tailwind 3
	names   map[string]string
	screens map[string]string // the queries of those that are no plain width
}

// NewUpgrader returns an Upgrader for a stylesheet for Tailwind 4 that has the theme of the
// project, for example with its old config in `@config`.
func NewUpgrader(css string, options Options, u UpgradeOptions) (*Upgrader, error) {
	c, err := Compile(css, options)
	if err != nil {
		return nil, err
	}
	own, err := Compile(`@import "tailwindcss";`, Options{})
	if err != nil {
		return nil, err
	}
	ds := c.ds
	// The old names have to be known. Tailwind's tool adds them also when they are, and then
	// `grow-1` has only one other name, `grow`, and no `flex-grow`.
	ds.utilities.unlisted = map[string]bool{}
	for name := range legacyNames {
		if u.Respell || !ds.utilities.has(name, staticUtility) {
			ds.utilities.unlisted[name] = ds.utilities.has(name, functionalUtility)
			ds.utilities.static(name, func() []*node { return nil })
		}
	}
	if ds.theme.prefix != "" {
		// `group` and `peer` have the prefix too
		for _, name := range []string{"group", "peer"} {
			ds.utilities.add(name, functionalUtility, utility{compile: func(c *candidate) []*node {
				nodes := []*node{decl("--phantom-class", name)}
				if c.modifier != nil {
					nodes = append(nodes, decl("--phantom-modifier", c.modifier.value))
				}
				return nodes
			}})
		}
	}
	up := &Upgrader{
		z:       c.Canonicalizer(CanonicalizeOptions{}),
		ds:      ds,
		options: u,
		own:     own.ds.theme,
		old:     oldValues(),
		names:   map[string]string{},
	}
	up.z.isTaken = func(name string) bool { return up.isTaken(name) || up.isLate(name) }
	return up, nil
}

// Class returns the name that a class name has in Tailwind 4, which can be the same.
func (u *Upgrader) Class(name string) string {
	upgraded, ok := u.names[name]
	if !ok {
		defer u.z.start()()
		if !u.z.try(func() { upgraded = u.upgrade(name) }) {
			upgraded = name
		}
		upgraded = u.ownGradient(upgraded)
		if more := u.lostSize(upgraded); more != "" {
			upgraded += " " + more
		}
		u.names[name] = upgraded
	}
	return upgraded
}

// CSS returns the stylesheet with the rules for class names.
func (u *Upgrader) CSS(names ...string) string {
	css, err := u.z.compiler.Build(names)
	if err != nil {
		return ""
	}
	return css
}

// Has reports whether there is such a class name in Tailwind 4.
func (u *Upgrader) Has(name string) bool {
	defer u.z.start()()
	return u.z.utility(name).valid
}

// lostSize returns what a class such as `text-base` needs beside it in a project that has a
// color with the name `base` too. Tailwind 3 set the size and the color then, and Tailwind 4 sets
// only the color.
func (u *Upgrader) lostSize(name string) string {
	theme := u.ds.theme
	if u.options.LikeTailwind || !strings.Contains(name, "text-") {
		return ""
	}
	for _, c := range u.ds.parse(name) {
		if c.kind != functionalCandidate || c.root != "text" || c.value == nil || c.value.arbitrary || c.modifier != nil {
			continue
		}
		size := "--text-" + c.value.value
		if _, ok := theme.resolveKey(0, size); !ok {
			continue
		}
		if _, ok := theme.resolve(c.value.value, "--text-color", "--color"); !ok {
			continue
		}
		text := "text-(length:" + theme.prefixKey(size) + ")"
		if _, ok := theme.resolveKey(0, size+"--line-height"); ok {
			text += "/(" + theme.prefixKey(size) + "--line-height)"
		}
		for _, found := range u.ds.parse(prefixOf(u.ds) + text) {
			sized := found.clone()
			sized.variants, sized.important = c.variants, c.important
			return u.ds.printCandidate(sized)
		}
	}
	return ""
}

func (u *Upgrader) upgrade(old string) string {
	name := old
	for _, step := range []func(*Upgrader, string) string{
		(*Upgrader).fillBrackets,
		(*Upgrader).movePrefix,
		(*Upgrader).print,
		(*Upgrader).renameLegacy,
		(*Upgrader).useKebabCase,
		(*Upgrader).renameSizes,
		(*Upgrader).renameCorners,
		(*Upgrader).keepGradient,
		(*Upgrader).keepShadow,
		(*Upgrader).useScreens,
		(*Upgrader).orderVariants,
		(*Upgrader).addVar,
		(*Upgrader).replaceCommas,
		(*Upgrader).replaceEmptyGroup,
	} {
		name = step(u, name)
	}
	if u.options.Respell {
		name = u.z.class(name)
	}
	if name == old {
		return old
	}
	// `duration` can be read, because there is `duration-150`, but it is not a class name
	now := u.z.utility(name)
	if !now.valid {
		return old
	}
	if before := u.z.utility(old); !u.options.Respell && before.valid && u.withFallbacks(before.css) == u.withFallbacks(now.css) {
		return old
	}
	return name
}

var plainFallback = lazyregexp.New(`var\((--[a-zA-Z0-9-]+),([^(),]*)\)`)

// withFallbacks takes the fallback for each variable that the project doesn't have.
func (u *Upgrader) withFallbacks(css string) string {
	return plainFallback.ReplaceAllStringFunc(css, func(text string) string {
		m := plainFallback.FindStringSubmatch(text)
		if strings.HasPrefix(m[1], "--tw-") || u.options.SetsVariable != nil && u.options.SetsVariable(m[1]) {
			return text
		}
		return m[2]
	})
}

// fillBrackets is migrateEmptyArbitraryValues: `group-[]:flex` is `group-[&]:flex`.
func (u *Upgrader) fillBrackets(name string) string {
	if !strings.Contains(name, "[]") || len(u.ds.parse(name)) > 0 {
		return name
	}
	return strings.NewReplacer("-[]:", "-[&]:", "-[]/", "-[&]/").Replace(name)
}

// movePrefix is migratePrefix: `hover:-tw-mt-4` is `tw:hover:-mt-4`.
func (u *Upgrader) movePrefix(name string) string {
	prefix := u.ds.theme.prefix
	if prefix == "" || u.options.Prefix == "" {
		return name
	}
	i := strings.LastIndexByte(name, ':')
	if parts := segment(name, ':'); len(parts) > 0 {
		i = len(name) - len(parts[len(parts)-1]) - 1
	}
	variants, base := name[:i+1], name[i+1:]
	base, important := strings.CutSuffix(base, "!")
	if !important {
		base, important = strings.CutPrefix(base, "!")
	}
	base, negative := strings.CutPrefix(base, "-")
	if !strings.HasPrefix(base, "[") {
		var ok bool
		if base, ok = strings.CutPrefix(base, u.options.Prefix); !ok {
			return name
		}
	}
	if negative {
		base = "-" + base
	}
	if important {
		base += "!"
	}
	// The name without a prefix is not one of the stylesheet, so it must not be kept
	u.ds.theme.prefix = ""
	candidates := u.ds.parseCandidate(variants + base)
	u.ds.theme.prefix = prefix
	if len(candidates) == 0 {
		return name
	}
	return u.ds.printCandidate(candidates[0])
}

// print is migrateCanonicalizeCandidate: `!flex` is `flex!`.
func (u *Upgrader) print(name string) string {
	for _, c := range u.ds.parse(name) {
		if printed := u.ds.printCandidate(c); printed != name {
			return printed
		}
	}
	return name
}

// legacyNames are static utilities that Tailwind 4 doesn't have, or that it calls something
// else.
var legacyNames = map[string]string{
	"overflow-ellipsis": "text-ellipsis",

	"flex-grow":     "grow",
	"flex-grow-0":   "grow-0",
	"flex-shrink":   "shrink",
	"flex-shrink-0": "shrink-0",

	"decoration-clone": "box-decoration-clone",
	"decoration-slice": "box-decoration-slice",

	// There is an outline-none in Tailwind 4, but it is `outline-style: none`
	"outline-none": "outline-hidden",

	// From 4.1 on
	"bg-left-top":         "bg-top-left",
	"bg-left-bottom":      "bg-bottom-left",
	"bg-right-top":        "bg-top-right",
	"bg-right-bottom":     "bg-bottom-right",
	"object-left-top":     "object-top-left",
	"object-left-bottom":  "object-bottom-left",
	"object-right-top":    "object-top-right",
	"object-right-bottom": "object-bottom-right",
}

// renameLegacy is migrateSimpleLegacyClasses.
func (u *Upgrader) renameLegacy(name string) string {
	for _, c := range u.ds.parse(name) {
		if to := legacyNames[c.root]; c.kind == staticCandidate && to != "" {
			c = c.clone()
			c.root = to
			return u.ds.printCandidate(c)
		}
	}
	return name
}

// useKebabCase is migrateCamelcaseInNamedValue. A key such as superRed in the theme is
// `--color-super-red` in the stylesheet.
func (u *Upgrader) useKebabCase(name string) string {
	for _, c := range u.ds.parse(name) {
		if c.kind != functionalCandidate {
			continue
		}
		c = c.clone()
		changed := false
		if c.value != nil && !c.value.arbitrary && strings.ContainsFunc(c.value.value, isUpperRune) {
			c.value.value = kebabWords(c.value.value)
			changed = true
		}
		if c.modifier != nil && !c.modifier.arbitrary && strings.ContainsFunc(c.modifier.value, isUpperRune) {
			c.modifier.value = kebabWords(c.modifier.value)
			changed = true
		}
		if changed {
			return u.ds.printCandidate(c)
		}
	}
	return name
}

func isUpperRune(r rune) bool { return r >= 'A' && r <= 'Z' }

func kebabWords(name string) string {
	var b strings.Builder
	for _, r := range name {
		if isUpperRune(r) {
			b.WriteByte('-')
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}

// newSize is what a utility is called whose size has another name, and the variables in
// the theme with the two sizes.
type newSize struct{ name, from, to string }

var newSizes = map[string]newSize{
	"shadow":    {"shadow-sm", "--shadow", "--shadow-sm"},
	"shadow-sm": {"shadow-xs", "--shadow-sm", "--shadow-xs"},
	"shadow-xs": {"shadow-2xs", "--shadow-xs", "--shadow-2xs"},

	"inset-shadow":    {name: "inset-shadow-sm"},
	"inset-shadow-sm": {name: "inset-shadow-xs"},
	"inset-shadow-xs": {name: "inset-shadow-2xs"},

	"drop-shadow":    {"drop-shadow-sm", "--drop-shadow", "--drop-shadow-sm"},
	"drop-shadow-sm": {"drop-shadow-xs", "--drop-shadow-sm", "--drop-shadow-xs"},

	"rounded":    {"rounded-sm", "--radius", "--radius-sm"},
	"rounded-sm": {"rounded-xs", "--radius-sm", "--radius-xs"},

	"blur":    {"blur-sm", "--blur", "--blur-sm"},
	"blur-sm": {"blur-xs", "--blur-sm", "--blur-xs"},

	"backdrop-blur":    {"backdrop-blur-sm", "--backdrop-blur", "--backdrop-blur-sm"},
	"backdrop-blur-sm": {"backdrop-blur-xs", "--backdrop-blur-sm", "--backdrop-blur-xs"},

	"ring":    {"ring-3", "--default-ring-width", "--ring-width-3"},
	"outline": {name: "outline-solid"},
}

// renameSizes is migrateLegacyClasses. A size that the project has set itself keeps its name.
func (u *Upgrader) renameSizes(name string) string {
	for _, c := range u.ds.parse(name) {
		base := c.clone()
		base.variants, base.important = nil, false
		size, ok := newSizes[strings.TrimPrefix(u.ds.printCandidate(base), prefixOf(u.ds))]
		if !ok || size.from != "" && !u.hasOwnSizes(size) {
			continue
		}
		if value, ok := u.own.resolveKey(themeInline, size.from); ok && !u.options.Respell && isSameText(value, u.old[size.from]) {
			continue // it is as it was
		}
		found := u.ds.parse(prefixOf(u.ds) + size.name)
		if len(found) == 0 {
			continue
		}
		renamed := found[0].clone()
		renamed.variants, renamed.important = c.variants, c.important
		return u.ds.printCandidate(renamed)
	}
	return name
}

// renameCorners does the same for single corners, which Tailwind's tool forgets.
func (u *Upgrader) renameCorners(name string) string {
	return u.rename(name, func(base string) string {
		m := cornerSize.FindStringSubmatch(base)
		if m == nil || !u.hasOwnSizes(newSizes["rounded"+m[2]]) {
			return ""
		}
		if m[2] == "" && !u.options.Respell {
			return ""
		}
		return m[1] + strings.TrimPrefix(newSizes["rounded"+m[2]].name, "rounded")
	})
}

var cornerSize = lazyregexp.New(`^(rounded-(?:[trblse]|tl|tr|br|bl|ss|se|ee|es))(-sm)?$`)

// keepGradient has a gradient mix its colors in sRGB, as all gradients did in Tailwind 3.
func (u *Upgrader) keepGradient(name string) string {
	if u.options.NewLook {
		return name
	}
	return u.rename(name, func(base string) string {
		if direction, ok := strings.CutPrefix(base, "bg-gradient-to-"); ok && !strings.Contains(direction, "/") {
			return "bg-linear-to-" + direction + "/srgb"
		}
		return ""
	})
}

// keepShadow marks a shadow whose color comes first, which Tailwind 4 takes for a color.
func (u *Upgrader) keepShadow(name string) string {
	return u.rename(name, func(base string) string {
		value, ok := strings.CutPrefix(base, "shadow-[")
		color, rest, _ := strings.Cut(value, ")")
		if ok && !strings.HasPrefix(value, "shadow:") && strings.Contains(color, "(") && strings.Contains(rest, "_") && !strings.ContainsAny(color[:strings.IndexByte(color, '(')], "_,:") {
			return "shadow-[shadow:" + value
		}
		return ""
	})
}

// rename gives the utility in a class name another name, which is "" when it keeps its own.
// base is without variants, prefix and !important.
func (u *Upgrader) rename(name string, to func(base string) string) string {
	if u.options.LikeTailwind {
		return name
	}
	for _, c := range u.ds.parse(name) {
		base := c.clone()
		base.variants, base.important = nil, false
		now := to(strings.TrimPrefix(u.ds.printCandidate(base), prefixOf(u.ds)))
		if now == "" {
			continue
		}
		for _, found := range u.ds.parse(prefixOf(u.ds) + now) {
			renamed := found.clone()
			renamed.variants, renamed.important = c.variants, c.important
			return u.ds.printCandidate(renamed)
		}
	}
	return name
}

// oldValues returns the theme of Tailwind 3 by the names of its variables in Tailwind 4.
func oldValues() map[string]string {
	values := map[string]string{}
	config, err := tailwind.ResolveConfig(tailwind.NewObj())
	if err != nil {
		return values
	}
	eachThemeValue(config.Theme, nil, func(keys []string, value any) {
		if name, ok := (fixes{}).variableName(keys); ok {
			values["--"+name] = jsString(value)
		}
	})
	return values
}

func isSameText(a, b string) bool {
	plain := func(text string) string {
		return strings.ReplaceAll(strings.Join(strings.Fields(text), " "), "'", `"`)
	}
	return plain(a) == plain(b)
}

// OldValue is a variable of the theme that is something else in Tailwind 4, or that is Taken:
// the project has a variable with the name already.
type OldValue struct {
	Name, Old, Now string
	Taken          bool
}

// OldValues lists the variables that are not in the config of the project, and that Tailwind 4
// has another value for: colors, some shadows and a font. It also lists those that are taken.
func (u *Upgrader) OldValues() (values []OldValue) {
	renamed := map[string]string{} // from the new names of sizes
	for _, size := range newSizes {
		if size.from != "" {
			renamed[size.to] = size.from
		}
	}
	for _, name := range u.own.values.keys() {
		old, isOld := u.old[cmp.Or(renamed[name], name)]
		own, isOwn := u.own.resolveKey(themeInline, name)
		now, isNow := u.ds.theme.resolveKey(themeInline, name)
		if !isOwn || !isNow || now != own {
			continue
		}
		if u.isTaken(name) {
			values = append(values, OldValue{name, cmp.Or(old, own), own, true})
			continue
		}
		if !isOld || isSameText(old, own) {
			continue
		}
		if n, unit, isLength := splitNumber(old); isLength && unit == "px" { // 640px is 40rem
			if m, other, _ := splitNumber(own); other == "rem" && n == 16*m {
				continue
			}
		}
		values = append(values, OldValue{name, old, own, false})
	}
	return values
}

// isTaken reports whether the project has a variable with the name of one of the theme, which
// would count in its place.
func (u *Upgrader) isTaken(name string) bool {
	return !u.options.LikeTailwind && u.options.SetsVariable != nil && u.options.SetsVariable(u.ds.theme.prefixKey(name))
}

// isLate reports whether a variable of the theme names another one, as `hsl(var(--background))`
// does. A variable for the whole page has the value that this one has there, and not the one that
// it has in a part with `class="dark"`. So classes get the text of the value, as in Tailwind 3.
func (u *Upgrader) isLate(name string) bool {
	value, _ := u.ds.theme.get(name)
	return !u.options.LikeTailwind && strings.Contains(value, "var(")
}

func prefixOf(ds *designSystem) string {
	if ds.theme.prefix == "" {
		return ""
	}
	return ds.theme.prefix + ":"
}

// hasOwnSizes reports whether both sizes are those that Tailwind has.
func (u *Upgrader) hasOwnSizes(size newSize) bool {
	for _, key := range []string{size.from, size.to} {
		value, ok := u.ds.theme.resolveKey(themeInline, key)
		own, isOwn := u.own.resolveKey(themeInline, key)
		if ok != isOwn || value != own {
			return false
		}
	}
	return true
}

// useScreens is migrateMaxWidthScreen: `max-w-screen-md` is `max-w-[theme(screens.md)]`,
// and that is `max-w-(--breakpoint-md)`.
func (u *Upgrader) useScreens(name string) string {
	for _, c := range u.ds.parse(name) {
		if c.kind != functionalCandidate || c.root != "max-w" || c.value == nil {
			continue
		}
		if screen, ok := strings.CutPrefix(c.value.value, "screen-"); ok {
			path := "screens." + screen
			c = c.clone()
			c.value = &candidateValue{arbitrary: true, value: cmp.Or(u.z.themeVariable(path, ""), "theme("+path+")")}
			return u.ds.printCandidate(c)
		}
	}
	return name
}

// orderVariants is migrateVariantOrder. Tailwind 3 applied variants from the right to the
// left, and Tailwind 4 does it from the left to the right.
func (u *Upgrader) orderVariants(name string) string {
	for _, c := range u.ds.parse(name) {
		if len(c.variants) < 2 {
			continue
		}
		var atRules, regular, pseudo []*variant
		hasCombinator := false
		for _, v := range c.variants {
			switch rules := u.rulesOf(v); {
			case v.kind == staticVariant && v.root == "dark" || !slices.ContainsFunc(rules, func(n *node) bool { return n.kind != atRuleNode }):
				atRules = append(atRules, v)
			case slices.ContainsFunc(rules, endsSelector):
				pseudo = append(pseudo, v)
			default:
				regular = append(regular, v)
				hasCombinator = hasCombinator || slices.ContainsFunc(rules, func(n *node) bool {
					// Tailwind's tool forgets the button of a file field, which can have the mouse
					// over it without all of the field
					isPart := !u.options.LikeTailwind && strings.Contains(n.selector, "::file-selector-button")
					return n.kind == ruleNode && (isPart || strings.ContainsAny(n.selector, " >+~"))
				})
			}
		}
		if hasCombinator {
			slices.Reverse(regular)
		}
		ordered := slices.Concat(pseudo, regular, atRules)
		if slices.Equal(ordered, c.variants) {
			continue
		}
		c = c.clone()
		c.variants = ordered
		return u.ds.printCandidate(c)
	}
	return name
}

// rulesOf returns the rules that a variant puts around a declaration.
func (u *Upgrader) rulesOf(v *variant) (rules []*node) {
	n := styleRule(".x", decl("color", "red"))
	if !u.ds.variants.applyVariant(n, v, 0) {
		return nil
	}
	nodes := []*node{n}
	u.ds.substituteFunctions(&nodes, nil)
	u.ds.substituteVariants(&nodes, nil)
	walk(&n.nodes, func(n *node, _ *visit[*node]) nodeAction {
		if n.kind != declarationNode {
			rules = append(rules, n)
		}
		return nodeAction{}
	}, nil)
	return rules
}

// endsSelector reports whether a rule is for a pseudo-element with nothing after it.
func endsSelector(n *node) bool {
	return n.kind == ruleNode && slices.ContainsFunc([]string{"::after", "::backdrop", "::before", "::first-letter", "::first-line", "::marker", "::placeholder", "::selection"},
		func(name string) bool { return strings.Contains(n.selector, name) })
}

// addVar is migrateAutomaticVarInjection: `bg-[--brand]` is `bg-(--brand)`.
func (u *Upgrader) addVar(name string) string {
	for _, c := range u.ds.parse(name) {
		c = c.clone()
		changed := false
		add := func(value *string, c *candidate) {
			if with := withVar(*value); with != *value && !u.takesNames(c, *value) {
				*value = with
				changed = true
			}
		}
		if c.modifier != nil && c.modifier.arbitrary {
			add(&c.modifier.value, c)
		}
		for _, v := range c.variants {
			eachVariant(v, func(inner, _ *variant) bool {
				if inner.kind == functionalVariant && inner.value != nil && inner.value.arbitrary {
					add(&inner.value.value, &candidate{kind: arbitraryCandidate, property: "color", arbitrary: "red", variants: []*variant{inner}, raw: "candidate"})
				}
				return true
			})
		}
		if value := c.arbitraryValue(); value != nil {
			add(value, c)
		}
		if changed {
			return u.ds.printCandidate(c)
		}
	}
	return name
}

func withVar(value string) string {
	if strings.HasPrefix(value, " --") { // which kept it from getting one
		return value[1:]
	}
	if !strings.HasPrefix(value, "--") || strings.Contains(value, "(") && (fixes{}).parseValue(value)[0].kind == functionValue {
		return value
	}
	return "var(" + value + ")"
}

// namedProperties have names that start with two dashes as their values, so Tailwind 3 did
// not take these for variables.
var namedProperties = []string{
	"scroll-timeline-name", "timeline-scope", "view-timeline-name", "font-palette", "anchor-name", "anchor-scope", "position-anchor", "position-try-options",
	"scroll-timeline", "animation-timeline", "view-timeline", "position-try",
}

func (u *Upgrader) takesNames(c *candidate, value string) (found bool) {
	for _, r := range u.ds.compileCandidate(c, true) {
		eachDeclaration([]*node{r.node}, func(n *node) {
			found = found || n.value == value && slices.Contains(namedProperties, n.property)
		})
	}
	return found
}

// replaceCommas is migrateLegacyArbitraryValues: `grid-cols-[auto,1fr]` is
// `grid-cols-[auto_1fr]`.
func (u *Upgrader) replaceCommas(name string) string {
	for _, c := range u.ds.parse(name) {
		if c.kind != functionalCandidate || c.value == nil || !c.value.arbitrary || c.root != "grid-cols" && c.root != "grid-rows" && c.root != "object" {
			return name
		}
		c = c.clone()
		c.value.value = strings.Join(segment(c.value.value, ','), " ")
		return u.ds.printCandidate(c)
	}
	return name
}

// replaceEmptyGroup is migrateModernizeArbitraryValues: `group-[&]:flex` is
// `in-[.group]:flex`.
func (u *Upgrader) replaceEmptyGroup(name string) string {
	for _, c := range u.ds.parse(name) {
		c = c.clone()
		changed := false
		for _, v := range c.variants {
			eachVariant(v, func(v, _ *variant) bool {
				if v.kind != compoundVariant {
					return true
				}
				if v.modifier != nil && (v.root == "has" || v.root == "not" || v.root == "in") && (v.variant.kind == functionalVariant || v.variant.kind == compoundVariant) {
					v.variant.modifier, v.modifier = v.modifier, nil
				}
				if v.root != "group" || v.variant.kind != arbitraryVariant || v.variant.selector != "&" || v.modifier != nil && v.modifier.arbitrary {
					return true
				}
				class := "group"
				if u.ds.theme.prefix != "" {
					class = u.ds.theme.prefix + `\:group`
				}
				if v.modifier != nil {
					class += `\/` + v.modifier.value
				}
				if around := u.ds.parseVariant("in-[." + class + "]"); around != nil {
					*v = *around.clone()
					changed = true
				}
				return false
			})
		}
		if changed {
			return u.ds.printCandidate(c)
		}
		return name
	}
	return name
}

// IsUnmistakable reports whether a word has the form of a class name so clearly that it is
// one wherever it stands, such as `hover:flex` or `items-center`. A word such as `outline` can
// be anything.
func (u *Upgrader) IsUnmistakable(name string) bool {
	candidates := u.ds.parse(name)
	if len(candidates) == 0 {
		return false
	}
	c := candidates[0]
	return len(c.variants) > 0 || c.kind == arbitraryCandidate || strings.Contains(c.root, "-") ||
		c.kind == functionalCandidate && (c.value != nil || c.modifier != nil)
}
