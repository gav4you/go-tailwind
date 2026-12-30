package tailwind4

import (
	"math"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of variants.ts: the conditions in front of a class name, such as
// `hover:` and `md:`.

// compounds says which rules a variant makes, or can be applied to: `group-*`
// works with `hover`, which makes a style rule, but not with `md`.
type compounds uint8

const (
	compoundsAtRules compounds = 1 << iota
	compoundsStyleRules
	compoundsNever compounds = 0
)

// variantDefinition is a variant that class names can use.
type variantDefinition struct {
	kind  variantKind
	order int
	// apply puts the contents of a rule inside the variant's own rules. It
	// returns false when the variant is not valid.
	apply         func(n *node, v *variant) bool
	compoundsWith compounds // compound variants: what they can be applied to
	compounds     compounds // what the variant makes
	// findCompounds works that out for a variant that is made of others. It is not nil until
	// somebody asks, because the others can come later: see compoundsOf.
	findCompounds func() compounds
}

type variants struct {
	fixes
	theme   *theme
	byName  map[string]*variantDefinition
	names   []string // in the order of their definitions
	longest int      // the length of the longest name

	suggested map[string]func() []string // the values that plugins have for their variants

	// Variants of a group have the same order and compare with a function of
	// their own.
	compareGroup map[int]func(a, z *variant) int
	groupOrder   int // 0 outside a group
	lastOrder    int
}

func (vs *variants) has(name string) bool               { return vs.byName[name] != nil }
func (vs *variants) get(name string) *variantDefinition { return vs.byName[name] }

func (vs *variants) nextOrder() int {
	if vs.groupOrder != 0 {
		return vs.groupOrder
	}
	return vs.lastOrder + 1
}

func (vs *variants) set(name string, d variantDefinition) {
	if existing := vs.byName[name]; existing != nil {
		existing.kind, existing.apply, existing.compounds = d.kind, d.apply, d.compounds
		existing.findCompounds = nil
		return
	}
	if d.order == 0 {
		vs.lastOrder = vs.nextOrder()
		d.order = vs.lastOrder
	}
	vs.byName[name] = &d
	vs.longest = max(vs.longest, len(name))
	vs.names = append(vs.names, name)
}

func (vs *variants) static(name string, compounds compounds, apply func(n *node)) {
	vs.set(name, variantDefinition{
		kind:      staticVariant,
		compounds: compounds,
		apply: func(n *node, _ *variant) bool {
			apply(n)
			return true
		},
	})
}

func (vs *variants) functional(name string, compounds compounds, apply func(n *node, v *variant) bool) {
	vs.set(name, variantDefinition{kind: functionalVariant, compounds: compounds, apply: apply})
}

func (vs *variants) compound(name string, with compounds, apply func(n *node, v *variant) bool) {
	vs.set(name, variantDefinition{
		kind: compoundVariant, compounds: compoundsStyleRules, compoundsWith: with, apply: apply,
	})
}

func (vs *variants) group(compare func(a, z *variant) int, register func()) {
	vs.groupOrder = vs.nextOrder()
	vs.compareGroup[vs.groupOrder] = compare
	register()
	vs.groupOrder = 0
}

// fromAST registers a variant that a stylesheet defines with `@custom-variant`
// and a body.
func (vs *variants) fromAST(name string, ast []*node, ds *designSystem) {
	var selectors []string
	usesVariant, usesScope := false, false
	walk(&ast, func(n *node, _ *visit[*node]) nodeAction {
		switch {
		case n.kind == ruleNode:
			selectors = append(selectors, n.selector)
		case n.kind == atRuleNode && n.name == "@variant":
			usesVariant = true
		case n.kind == atRuleNode && n.name != "@slot":
			usesScope = usesScope || n.name == "@scope"
			selectors = append(selectors, n.name+" "+n.params)
		}
		return nodeAction{}
	}, nil)

	vs.static(name, compoundsForSelectors(selectors), func(n *node) {
		body := ds.budget.clone(ast)
		if usesVariant {
			// Tailwind finds a circle before, but not in `@variant hover:name`
			if ds.using++; ds.using > maxChain {
				throw("`@custom-variant %s` uses itself, or more than %d others in a row", name, maxChain)
			}
			defer func() { ds.using-- }()
			ds.substituteVariants(&body, nil)
		}
		if usesScope {
			ds.substituteSlots(&body, []*node{context(contextValues{source: "user"}, n.nodes...)})
			n.nodes = []*node{context(contextValues{source: "variant"}, body...)}
		} else {
			ds.substituteSlots(&body, n.nodes)
			n.nodes = body
		}
	})
	if vs.corrected && usesVariant && len(selectors) == 0 {
		vs.get(name).findCompounds = func() compounds { return ds.compoundsForBody(ast) }
	}
}

// compoundsForBody works out what a custom variant makes that has only other variants in its
// body, as in `@custom-variant hocus { @variant hover, focus { @slot; } }`: #20827.
func (ds *designSystem) compoundsForBody(ast []*node) (c compounds) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case thrown:
			c = compoundsNever // its first use says what is wrong with it
		default:
			panic(r)
		}
	}()
	body := ds.budget.clone(ast)
	ds.substituteVariants(&body, nil)
	var selectors []string
	walk(&body, func(n *node, _ *visit[*node]) nodeAction {
		switch {
		case n.kind == ruleNode:
			selectors = append(selectors, n.selector)
		case n.kind == atRuleNode && n.name != "@slot":
			selectors = append(selectors, n.name+" "+n.params)
		}
		return nodeAction{}
	}, nil)
	return compoundsForSelectors(selectors)
}

// compoundsOf says what a variant makes.
func (vs *variants) compoundsOf(name string) compounds {
	d := vs.get(name)
	if find := d.findCompounds; find != nil {
		d.findCompounds = nil // it can ask for itself
		d.compounds = find()
	}
	return d.compounds
}

// compoundsWith reports whether a compound variant can be applied to another
// variant.
func (vs *variants) compoundsWith(parent string, child *variant) bool {
	var makes compounds
	if child.kind == arbitraryVariant {
		makes = compoundsForSelectors([]string{child.selector})
	} else {
		makes = vs.compoundsOf(child.root)
	}
	return vs.get(parent).compoundsWith&makes != 0
}

func compoundsForSelectors(selectors []string) compounds {
	c := compoundsNever
	for _, selector := range selectors {
		switch {
		case strings.HasPrefix(selector, "@"):
			// Only conditional at-rules can compound
			if !strings.HasPrefix(selector, "@media") &&
				!strings.HasPrefix(selector, "@supports") &&
				!strings.HasPrefix(selector, "@container") {
				return compoundsNever
			}
			c |= compoundsAtRules
		case strings.Contains(selector, "::"):
			return compoundsNever
		default:
			c |= compoundsStyleRules
		}
	}
	return c
}

// notComparable is what compare returns when the function of a plugin returns
// something like `false` or nothing, in place of a number. Such variants are
// neither the same nor in an order.
const notComparable = math.MinInt

// compare orders variants. A nil variant is one that is not valid.
func (vs *variants) compare(a, z *variant) int {
	switch {
	case a == z:
		return 0
	case a == nil:
		return -1
	case z == nil:
		return 1
	case a.kind == arbitraryVariant && z.kind == arbitraryVariant:
		return compareDistinct(a.selector, z.selector)
	case a.kind == arbitraryVariant:
		return 1
	case z.kind == arbitraryVariant:
		return -1
	}

	order := vs.get(a.root).order
	if difference := order - vs.get(z.root).order; difference != 0 {
		return difference
	}

	if a.kind == compoundVariant && z.kind == compoundVariant {
		if order := vs.compare(a.variant, z.variant); order != 0 {
			return order
		}
		switch {
		case a.modifier != nil && z.modifier != nil:
			return compareDistinct(a.modifier.value, z.modifier.value)
		case a.modifier != nil:
			return 1
		case z.modifier != nil:
			return -1
		}
		return 0
	}

	if compare := vs.compareGroup[order]; compare != nil {
		return compare(a, z)
	}
	if a.root != z.root {
		return compareDistinct(a.root, z.root)
	}

	// Both are functional now. Arbitrary values come after named ones.
	switch {
	case a.value == nil:
		return -1
	case z.value == nil:
		return 1
	case a.value.arbitrary && !z.value.arbitrary:
		return 1
	case !a.value.arbitrary && z.value.arbitrary:
		return -1
	}
	return compareDistinct(a.value.value, z.value.value)
}

// compareDistinct orders two strings that are different. When they are the same
// after all, the second one comes first, whichever that is, as in Tailwind.
func compareDistinct(a, z string) int {
	if a != z && compareUnits(a, z) < 0 {
		return -1
	}
	return 1
}

// applyVariant puts the contents of a rule inside a variant. It returns false
// when the variant cannot be applied.
func (vs *variants) applyVariant(n *node, v *variant, depth int) bool {
	if v.kind == arbitraryVariant {
		// `[>img]:flex` is not valid, but `has-[>img]:flex` is
		if v.relative && depth == 0 {
			return false
		}
		child := vs.rule(v.selector, n.nodes...)
		// The variant decides where its `@scope` goes, but not where one in
		// the contents goes
		if child.kind == atRuleNode && child.name == "@scope" {
			child.nodes = []*node{context(contextValues{source: "user"}, child.nodes...)}
			child = context(contextValues{source: "variant"}, child)
		}
		n.nodes = []*node{child}
		return true
	}

	apply := vs.get(v.root).apply
	if v.kind != compoundVariant {
		return apply(n, v)
	}

	// Compound variants change the rules of the variant they are applied to,
	// so that one is applied to a node of its own first.
	isolated := atRule("@slot", "")
	if !vs.applyVariant(isolated, v.variant, depth+1) {
		return false
	}
	// Several rules are alternatives. The opposite of that would be nesting,
	// which `not-*` cannot make.
	if v.root == "not" && len(isolated.nodes) > 1 {
		return false
	}
	for _, child := range isolated.nodes {
		if child.kind != ruleNode && child.kind != atRuleNode || !apply(child, v) {
			return false
		}
	}
	walk(&isolated.nodes, func(child *node, _ *visit[*node]) nodeAction {
		if (child.kind == ruleNode || child.kind == atRuleNode) && len(child.nodes) == 0 {
			child.nodes = shared(n.nodes)
			return nodeAction{kind: walkSkip}
		}
		return nodeAction{}
	}, nil)
	n.nodes = isolated.nodes
	return true
}

func newVariants(t *theme) *variants {
	vs := &variants{
		fixes:        t.fixes,
		theme:        t,
		byName:       map[string]*variantDefinition{},
		suggested:    map[string]func() []string{},
		compareGroup: map[int]func(a, z *variant) int{},
	}

	// simple registers a variant that only needs selectors or at-rules.
	simple := func(name string, selectors ...string) {
		vs.static(name, compoundsForSelectors(selectors), func(n *node) {
			nodes := make([]*node, len(selectors))
			for i, selector := range selectors {
				nodes[i] = vs.rule(selector, shared(n.nodes)...)
			}
			n.nodes = nodes
		})
	}
	// value registers a variant with a required value and no modifier.
	value := func(name string, compounds compounds, make func(v *variantValue) *node) {
		vs.functional(name, compounds, func(n *node, v *variant) bool {
			if v.value == nil || v.modifier != nil {
				return false
			}
			r := make(v.value)
			if r == nil {
				return false
			}
			r.nodes = n.nodes
			n.nodes = []*node{r}
			return true
		})
	}

	simple("*", ":is(& > *)")
	simple("**", ":is(& *)")
	vs.get("*").compounds = compoundsNever
	vs.get("**").compounds = compoundsNever

	vs.compound("not", compoundsStyleRules|compoundsAtRules, vs.applyNot)
	for _, relation := range [][2]string{{"group", " "}, {"peer", " ~ "}} {
		name, combinator := relation[0], relation[1]
		vs.compound(name, compoundsStyleRules, func(n *node, v *variant) bool {
			marker := vs.marker(name, v.modifier)
			return !isRelative(v.variant) && mapSelector(n, func(selector string) string {
				if strings.Count(selector, "&")*len(marker) > maxSelectorLength {
					return ""
				}
				selector = strings.ReplaceAll(selector, "&", marker)
				if len(segment(selector, ',')) > 1 {
					selector = ":is(" + selector + ")"
				}
				return ":is(" + selector + combinator + "&)"
			})
		})
	}

	simple("first-letter", "&::first-letter")
	simple("first-line", "&::first-line")
	simple("marker", "& *::marker", "&::marker", "& *::-webkit-details-marker", "&::-webkit-details-marker")
	simple("selection", "& *::selection", "&::selection")
	simple("file", "&::file-selector-button")
	simple("placeholder", "&::placeholder")
	simple("backdrop", "&::backdrop")
	simple("details-content", "&::details-content")
	for _, name := range []string{"before", "after"} {
		vs.static(name, compoundsNever, func(n *node) {
			nodes := append([]*node{
				atRoot(atRule("@property", "--tw-content",
					decl("syntax", `"*"`), decl("initial-value", `""`), decl("inherits", "false"))),
				decl("content", "var(--tw-content)"),
			}, n.nodes...)
			n.nodes = []*node{styleRule("&::"+name, nodes...)}
		})
	}

	// Positional
	simple("first", "&:first-child")
	simple("last", "&:last-child")
	simple("only", "&:only-child")
	simple("odd", "&:nth-child(odd)")
	simple("even", "&:nth-child(even)")
	simple("first-of-type", "&:first-of-type")
	simple("last-of-type", "&:last-of-type")
	simple("only-of-type", "&:only-of-type")

	// State
	simple("visited", "&:visited")
	simple("target", "&:target")
	simple("open", "&:is([open], :popover-open, :open)")

	// Forms and content
	for _, name := range []string{
		"default", "checked", "indeterminate", "placeholder-shown", "autofill", "optional", "required", "valid",
		"invalid", "user-valid", "user-invalid", "in-range", "out-of-range", "read-only", "empty", "focus-within",
	} {
		simple(name, "&:"+name)
	}

	// Interactive
	vs.static("hover", compoundsStyleRules, func(n *node) {
		n.nodes = []*node{styleRule("&:hover", atRule("@media", vs.hasMouse(), n.nodes...))}
	})
	for _, name := range []string{"focus", "focus-visible", "active", "enabled", "disabled"} {
		simple(name, "&:"+name)
	}
	simple("inert", "&:is([inert], [inert] *)")

	vs.compound("in", compoundsStyleRules, func(n *node, v *variant) bool {
		return v.modifier == nil && mapSelector(n, func(selector string) string {
			return ":where(" + strings.ReplaceAll(selector, "&", "*") + ") &"
		})
	})
	vs.compound("has", compoundsStyleRules, func(n *node, v *variant) bool {
		return v.modifier == nil && mapSelector(n, func(selector string) string {
			return "&:has(" + strings.ReplaceAll(selector, "&", "*") + ")"
		})
	})

	attribute := func(selector string) *node {
		if parseAttributeSelector(selector) == nil {
			return nil
		}
		return styleRule("&" + selector)
	}
	value("aria", compoundsStyleRules, func(v *variantValue) *node {
		if v.arbitrary {
			return attribute("[aria-" + quoteAttributeValue(v.value) + "]")
		}
		return attribute("[aria-" + v.value + `="true"]`)
	})
	value("data", compoundsStyleRules, func(v *variantValue) *node {
		return attribute("[data-" + quoteAttributeValue(v.value) + "]")
	})
	for _, nth := range [][2]string{
		{"nth", "nth-child"},
		{"nth-last", "nth-last-child"},
		{"nth-of-type", "nth-of-type"},
		{"nth-last-of-type", "nth-last-of-type"},
	} {
		value(nth[0], compoundsStyleRules, func(v *variantValue) *node {
			if !v.arbitrary && !isPositiveInteger(v.value) {
				return nil
			}
			return styleRule("&:" + nth[1] + "(" + v.value + ")")
		})
	}
	value("supports", compoundsAtRules, func(v *variantValue) *node {
		return atRule("@supports", vs.supportsQuery(v.value))
	})

	simple("motion-safe", "@media (prefers-reduced-motion: no-preference)")
	simple("motion-reduce", "@media (prefers-reduced-motion: reduce)")
	simple("contrast-more", "@media (prefers-contrast: more)")
	simple("contrast-less", "@media (prefers-contrast: less)")

	vs.breakpoints()
	vs.containerQueries()

	simple("portrait", "@media (orientation: portrait)")
	simple("landscape", "@media (orientation: landscape)")
	simple("ltr", `&:where(:dir(ltr), [dir="ltr"], [dir="ltr"] *)`)
	simple("rtl", `&:where(:dir(rtl), [dir="rtl"], [dir="rtl"] *)`)
	simple("dark", "@media (prefers-color-scheme: dark)")
	simple("starting", "@starting-style")
	simple("print", "@media print")
	simple("forced-colors", "@media (forced-colors: active)")
	simple("inverted-colors", "@media (inverted-colors: inverted)")
	for _, name := range []string{"pointer", "any-pointer"} {
		for _, accuracy := range []string{"none", "coarse", "fine"} {
			simple(name+"-"+accuracy, "@media ("+name+": "+accuracy+")")
		}
	}
	simple("noscript", "@media (scripting: none)")
	return vs
}

// breakpoints registers `max-*`, `min-*` and the breakpoints of the theme.
func (vs *variants) breakpoints() {
	resolve := memoize(func(v *variant) (value string, ok bool) {
		switch {
		case v.kind == staticVariant:
			return vs.theme.resolveValue(v.root, "--breakpoint")
		case v.kind != functionalVariant || v.value == nil || v.modifier != nil:
			return "", false
		case v.value.arbitrary:
			value = v.value.value
		default:
			value, _ = vs.theme.resolveValue(v.value.value, "--breakpoint")
		}
		return value, value != "" && !strings.Contains(value, "var(")
	})
	register := func(name, operator string) {
		vs.functional(name, compoundsAtRules, func(n *node, v *variant) bool {
			value, ok := resolve(v)
			if !ok {
				return false
			}
			n.nodes = []*node{atRule("@media", "(width "+operator+" "+value+")", n.nodes...)}
			return true
		})
	}

	vs.group(compareBy(resolve, false), func() { register("max", "<") })
	vs.group(compareBy(resolve, true), func() {
		for name, value := range vs.theme.namespace("--breakpoint") {
			if name != itself {
				vs.static(name, compoundsAtRules, func(n *node) {
					n.nodes = []*node{atRule("@media", "(width >= "+value+")", n.nodes...)}
				})
			}
		}
		register("min", ">=")
	})
}

// containerQueries registers `@max-*`, `@min-*` and `@*`.
func (vs *variants) containerQueries() {
	resolve := memoize(func(v *variant) (value string, ok bool) {
		if v.kind != functionalVariant || v.value == nil {
			return "", false
		}
		value = v.value.value
		if !v.value.arbitrary {
			value, _ = vs.theme.resolveValue(value, "--container")
		}
		return value, value != "" && !strings.Contains(value, "var(")
	})
	register := func(name, operator string) {
		vs.functional(name, compoundsAtRules, func(n *node, v *variant) bool {
			value, ok := resolve(v)
			if !ok {
				return false
			}
			query := "(width " + operator + " " + value + ")"
			if v.modifier != nil {
				query = v.modifier.value + " " + query
			}
			n.nodes = []*node{atRule("@container", query, n.nodes...)}
			return true
		})
	}

	vs.group(compareBy(resolve, false), func() { register("@max", "<") })
	vs.group(compareBy(resolve, true), func() {
		register("@", ">=")
		register("@min", ">=")
	})
}

func memoize(f func(*variant) (string, bool)) func(*variant) (string, bool) {
	type result struct {
		value string
		ok    bool
	}
	known := map[*variant]result{}
	return func(v *variant) (string, bool) {
		r, ok := known[v]
		if !ok {
			r.value, r.ok = f(v)
			known[v] = r
		}
		return r.value, r.ok
	}
}

// compareBy orders variants by the widths they stand for. Those without one are
// not valid, so their order does not matter.
func compareBy(resolve func(*variant) (string, bool), ascending bool) func(a, z *variant) int {
	return func(a, z *variant) int {
		first := 1
		if ascending {
			first = -1
		}
		aValue, ok := resolve(a)
		if !ok {
			return first
		}
		zValue, ok := resolve(z)
		if !ok {
			return -first
		}
		return compareBreakpoints(aValue, zValue, ascending)
	}
}

func isRelative(v *variant) bool { return v.kind == arbitraryVariant && v.relative }

// marker is the selector for the element that a `group-*` or `peer-*` variant
// looks at. The modifier is its name.
func (vs *variants) marker(class string, name *modifier) string {
	if vs.theme.prefix != "" {
		class = vs.theme.prefix + `\:` + class
	}
	if name != nil {
		class += `\/` + name.value
	}
	return ":where(." + class + ")"
}

// mapSelector changes the selector of a variant's rule, for a compound variant.
// It returns false when there is none, when it gets empty, or when style rules are
// nested: a compound variant cannot express those.
func mapSelector(n *node, change func(selector string) string) bool {
	changed := false
	root := []*node{n}
	walk(&root, func(n *node, at *visit[*node]) nodeAction {
		if n.kind != ruleNode {
			return nodeAction{}
		}
		for _, parent := range at.path() {
			if parent.kind == ruleNode {
				changed = false
				return nodeAction{kind: walkStop}
			}
		}
		n.selector = change(n.selector)
		changed = n.selector != ""
		if !changed {
			return nodeAction{kind: walkStop}
		}
		return nodeAction{}
	}, nil)
	return changed
}

// hasMouse is the condition of `hover:`. Without it the styles stay on a phone after a tap.
// Chromium says about some Windows computers that they have no mouse, although they do: #16531.
// They have a wider screen than any phone or iPad.
func (f fixes) hasMouse() string {
	const condition = "(hover: hover)"
	if f.corrected {
		return condition + " or (device-width >= 1200px)"
	}
	return condition
}

// applyNot negates the rules of a variant, for `not-*`.
func (f fixes) applyNot(n *node, v *variant) bool {
	if isRelative(v.variant) || v.modifier != nil {
		return false
	}

	applied := false
	original := *n // n changes while its old contents are walked
	root := []*node{&original}
	walk(&root, func(leaf *node, at *visit[*node]) nodeAction {
		if leaf.kind != ruleNode && leaf.kind != atRuleNode || len(leaf.nodes) > 0 {
			return nodeAction{}
		}
		stop := nodeAction{kind: walkStop}

		path := append(at.path(), leaf)
		path[0] = n
		var atRules, styleRules []*node
		for _, n := range path {
			switch n.kind {
			case atRuleNode:
				atRules = append(atRules, n)
			case ruleNode:
				styleRules = append(styleRules, n)
			}
		}
		// The opposite of nested rules is not nesting their opposites
		if len(atRules) > 1 || len(styleRules) > 1 {
			return stop
		}

		var rules []*node
		for _, n := range styleRules {
			selector, ok := negateSelector(n.selector)
			if !ok {
				applied = false
				return stop
			}
			rules = append(rules, styleRule(selector))
		}
		for _, n := range atRules {
			negated := f.negateAtRule(n)
			if negated == nil {
				applied = false
				return stop
			}
			rules = append(rules, negated)
		}
		n.become(styleRule("&", rules...))
		applied = true
		return nodeAction{kind: walkSkip}
	}, nil)

	if n.kind == ruleNode && n.selector == "&" && len(n.nodes) == 1 {
		n.become(n.nodes[0])
	}
	return applied
}

func negateSelector(selector string) (string, bool) {
	if strings.Contains(selector, "::") {
		return "", false
	}
	selectors := segment(strings.ReplaceAll(selector, "&", "*"), ',')
	return "&:not(" + strings.Join(selectors, ", ") + ")", true
}

func (f fixes) negateAtRule(n *node) *node {
	switch n.name {
	case "@media", "@supports", "@container":
	default:
		return nil
	}
	// `@media screen, print` would need `not screen and not print`
	if len(segment(n.params, ',')) > 1 {
		return nil
	}
	if n.name == "@container" {
		return atRule(n.name, f.negateContainerQuery(n.params))
	}
	condition := trim(n.params)
	parts := segment(condition, ' ')
	switch {
	case parts[0] == "not":
		return atRule(n.name, strings.Join(parts[1:], " "))
	case !f.corrected || n.name != "@media":
	case parts[0] == "only": // that can't be next to a `not`
		return atRule(n.name, "not "+strings.Join(parts[1:], " "))
	case mediaType.MatchString(parts[0]): // in front of one, `not` is for all that comes after it
		return atRule(n.name, "not "+condition)
	}
	return atRule(n.name, "not "+f.asOne(condition))
}

var mediaType = lazyregexp.New(`^[a-zA-Z-]+$`)

// asOne puts conditions between brackets that `and` or `or` combine. A `not` is only for the
// one after it: #20664.
func (f fixes) asOne(condition string) string {
	if condition = trim(condition); f.corrected && len(segment(condition, ' ')) > 1 {
		return "(" + condition + ")"
	}
	return condition
}

func (f fixes) negateContainerQuery(query string) string {
	ast := f.parseValue(trim(query))
	is := func(i int, kind valueKind) bool { return i < len(ast) && ast[i].kind == kind }
	switch {
	// (width > 1px)
	case is(0, functionValue):
		if f.corrected {
			query = f.asOne(query)
		}
		return "not " + query

	// not (width > 1px)
	case is(0, wordValue) && ast[0].value == "not" && is(2, functionValue):
		return valueToCSS(ast[2:])

	// name not (width > 1px)
	case is(0, wordValue) && is(2, wordValue) && ast[2].value == "not" && is(4, functionValue):
		return valueToCSS(slices.Delete(ast, 2, 4))

	// name (width > 1px)
	case is(0, wordValue) && ast[0].value != "not" && is(2, functionValue):
		if f.corrected {
			return valueToCSS(ast[:2]) + "not " + f.asOne(valueToCSS(ast[2:]))
		}
		return valueToCSS(slices.Insert(ast, 1, &valueNode{kind: separatorValue, value: " "}, word("not")))
	}
	return "not " + query
}

// supportsQuery is the condition of a `supports-[…]` variant.
func (f fixes) supportsQuery(value string) string {
	// `selector(…)`, `not(…)` and the like are complete
	name := strings.TrimLeftFunc(value, func(r rune) bool {
		return r < 0x80 && (isIdentByte(byte(r)) || r == '-')
	})
	if strings.HasPrefix(trimStart(name), "(") {
		// Chrome needs the spaces in `(condition1) or (condition2)`
		changed := false
		ast := f.parseValue(value)
		walk(&ast, func(n *valueNode, _ *visit[*valueNode]) valueAction {
			if n.kind == functionValue {
				switch n.value {
				case "selector":
					return valueAction{kind: walkSkip}
				case "and", "or", "not":
					changed = true
					n.value = " " + n.value + " "
				}
			}
			return valueAction{}
		}, nil)
		if changed {
			return valueToCSS(ast)
		}
		return value
	}

	// `supports-[display]` is `@supports (display: var(--tw))`
	if !strings.Contains(value, ":") {
		value += ": var(--tw)"
	}
	if value[0] != '(' || value[len(value)-1] != ')' {
		value = "(" + value + ")"
	}
	return value
}

// quoteAttributeValue puts the value of an attribute selector in quotes:
// `foo=bar i` becomes `foo="bar" i`.
func quoteAttributeValue(input string) string {
	if !strings.Contains(input, "=") {
		return input
	}
	parts := segment(input, '=')
	attribute, value := parts[0], trim(strings.Join(parts[1:], "="))
	if strings.HasPrefix(value, "'") || strings.HasPrefix(value, `"`) {
		return input
	}
	if n := len(value); n > 1 && value[n-2] == ' ' && strings.IndexByte("iIsS", value[n-1]) >= 0 {
		return attribute + `="` + value[:n-2] + `" ` + value[n-1:]
	}
	return attribute + `="` + value + `"`
}

// substituteSlots puts nodes in the place of every `@slot`.
func (ds *designSystem) substituteSlots(ast *[]*node, nodes []*node) {
	walk(ast, func(n *node, _ *visit[*node]) nodeAction {
		if n.kind == atRuleNode {
			switch n.name {
			case "@slot":
				ds.budget.spend(int64(nodeSize * len(nodes)))
				return nodeAction{kind: walkReplaceSkip, nodes: nodes}
			case "@keyframes", "@property":
				n.become(atRoot(atRule(n.name, n.params, n.nodes...)))
				return nodeAction{kind: walkSkip}
			}
		}
		return nodeAction{}
	}, nil)
}

// substituteVariants replaces every `@variant` with the rules of that variant.
// It reports whether there was any.
func (ds *designSystem) substituteVariants(ast *[]*node, m *mistakes) bool {
	found := false
	walkShared(ast, changedLists[*node]{}, func(n *node, _ *visit[*node]) nodeAction {
		// A variant can put its nodes in more than one place. They are replaced only
		// once, but the walk goes through all of these places.
		ds.budget.spend(stepSize)
		if n.kind != atRuleNode || n.name != "@variant" {
			return nodeAction{}
		}
		defer m.note()
		defer locate(n.src)
		found = true

		var nodes []*node
		alternatives := segment(n.params, ',')
		for i, alternative := range alternatives {
			r := styleRule("&", n.nodes...)
			if i < len(alternatives)-1 {
				r.nodes = ds.budget.clone(n.nodes)
			}
			for _, name := range slices.Backward(segment(alternative, ':')) {
				name = trim(name)
				if name == "" {
					throw("Cannot use `@variant` with empty variant")
				}
				v := ds.parseVariant(name)
				if v == nil {
					throw("Cannot use `@variant` with unknown variant: %s", name)
				}
				if !ds.variants.applyVariant(r, v, 0) {
					throw("Cannot use `@variant` with variant: %s", name)
				}
			}
			nodes = append(nodes, r.nodes...)
		}
		ds.budget.spendTree(nodes)
		return nodeAction{kind: walkReplace, nodes: nodes}
	}, nil)
	return found
}
