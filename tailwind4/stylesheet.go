package tailwind4

import (
	"cmp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
)

// Port of parseCss in index.ts: what the at-rules of Tailwind define.

type features uint8

const (
	usesApply features = 1 << iota
	usesImport
	usesPlugins
	usesThemeFunction
	usesUtilities
	usesVariants
	usesTheme
)

// Source is a place to find class names in, from a `@source` rule.
type Source struct {
	Base    string // the folder that the pattern starts from
	Pattern string
	Negated bool // the files are left out: `@source not "…"`
}

// Root says where to look for class names, besides the sources.
type Root struct {
	// None means that there are only the sources: `source(none)`.
	None bool
	// Base and Pattern are the folder of `source("…")`.
	Base, Pattern string
	// Place is where the stylesheet says so, or nil without Options.From.
	Place *Place
}

// stylesheet is a stylesheet whose at-rules have been read.
type stylesheet struct {
	ds        *designSystem
	ast       []*node
	utilities *node // the place for the utilities, nil when there is none
	features  features
	polyfills polyfills

	components components

	root    *Root // nil when the stylesheet does not say where to look
	sources []Source
	inline  []string // class names of `@source inline("…")`

	theme           *theme
	themeRule       *node    // the rule with the theme's variables
	themeVariants   *node    // the place for the rules with their values for variants
	passedOver      []string // variants in a `@theme` that count for nothing
	excluded        []string // class names of `@source not inline("…")`
	important       bool
	scope           string // the selector of `important: '#app'` in a config
	customUtilities []customUtility
	customVariants  orderedMap[string, *customVariant]
	warnings        []string
	open            []*Place // see OpenImports
	budget          *budget
	replaced        map[int]*tailwind.PluginDef // see usePort
	on              switches
	mistakes        mistakes
}

// customUtility is a `@utility`, or a variable of the theme that leaves some out.
type customUtility struct {
	*node
	leftOut string // the pattern, see left_out.go
}

type customVariant struct {
	register     func(ds *designSystem)
	dependencies orderedMap[string, struct{}] // the variants that it uses
	src          *Place
}

func readStylesheet(ast []*node, base string, load loaders, polyfills polyfills) *stylesheet {
	if load.budget == nil {
		load.budget = newBudget(0)
	}
	s := &stylesheet{theme: &theme{budget: load.budget, fixes: load.fixes}, polyfills: polyfills, budget: load.budget, replaced: load.replaced, mistakes: mistakes{budget: load.budget}}
	s.ast = []*node{context(contextValues{base: base, hasBase: true}, ast...)}
	use := func(f features, used bool) {
		if used {
			s.features |= f
		}
	}

	load.open = &s.open
	use(usesImport, substituteImports(&s.ast, base, load))
	if load.on != nil {
		s.on = *load.on
	}
	walk(&s.ast, s.readAtRule, nil)

	s.ds = newDesignSystem(s.theme, s.budget)
	s.ds.important, s.ds.mistakes = s.important, &s.mistakes
	if s.utilities != nil {
		s.ds.source = s.utilities.src
	}
	for _, class := range s.excluded {
		s.ds.invalid[class] = true
	}
	s.loadModules(load)
	s.registerVariants()
	for _, u := range s.customUtilities {
		if u.leftOut == "" {
			s.ds.addCSSUtility(u.node)
		} else if !s.ds.leaveOut(u.leftOut) {
			s.warnings = append(s.warnings, "`"+u.property+": initial` leaves nothing out, because no utility above it has such a name")
		}
	}
	s.addTheme()
	s.warnPassedOver()

	defer s.mistakes.end()
	use(usesVariants, s.ds.substituteVariants(&s.ast, &s.mistakes))
	use(usesThemeFunction, s.ds.substituteFunctions(&s.ast, &s.mistakes))
	use(usesApply, s.ds.substituteApply(&s.ast, &s.mistakes))

	s.placeComponents()
	// The `@tailwind utilities` prints as what is in it from now on
	if n := s.utilities; n != nil {
		n.become(context(contextValues{}, n.nodes...))
	}
	// The `@apply` rules in these had to be replaced first. A variant can bring one into a rule
	walk(&s.ast, func(n *node, _ *visit[*node]) nodeAction {
		switch {
		case n.kind != atRuleNode:
			return nodeAction{}
		case n.name == "@utility":
			return nodeAction{kind: walkReplace}
		}
		return nodeAction{kind: walkSkip}
	}, nil)

	license := "! tailwindcss v" + Version + " | MIT License | https://tailwindcss.com "
	if s.theme.corrected { // so it isn't quite Tailwind's. Package go4windmerge reads this, too
		license += "| " + corrections + ".css "
	}
	s.ast = append([]*node{comment(license)}, s.ast...)
	return s
}

// readAtRule reads one at-rule of Tailwind and removes it, unless later steps
// need it.
func (s *stylesheet) readAtRule(n *node, at *visit[*node]) nodeAction {
	if n.kind != atRuleNode {
		return nodeAction{}
	}
	defer locate(n.src)
	removed := nodeAction{kind: walkReplaceSkip}
	switch n.name {
	case "@tailwind":
		if strings.HasPrefix(n.params, "utilities") {
			return s.readTailwind(n, cssContext(at))
		}

	case "@utility":
		if cssParent(at) != nil {
			throw("`@utility` cannot be nested.")
		}
		s.readUtility(n)

	case "@source":
		if len(n.nodes) > 0 {
			throw("`@source` cannot have a body.")
		}
		if cssParent(at) != nil {
			throw("`@source` cannot be nested.")
		}
		s.readSource(n.params, cssContext(at).base)
		return removed

	case "@variant":
		// Before `@custom-variant` existed this defined variants too
		if cssParent(at) != nil || len(n.nodes) > 0 && !hasSlot(n) {
			return nodeAction{}
		}
		s.readCustomVariant(n)
		return removed

	case "@custom-variant":
		if cssParent(at) != nil {
			throw("`@custom-variant` cannot be nested.")
		}
		s.readCustomVariant(n)
		return removed

	case "@media":
		return s.readMedia(n, cssContext(at).base)

	case "@keyframes":
		// Those of the theme come at the end, so they would win against these: #20834
		if s.theme.corrected && cssParent(at) == nil && !cssContext(at).reference && hasDeclarations(n.nodes) {
			s.theme.removeKeyframes(n.params)
		}

	case "@theme":
		isReference := cssContext(at).reference
		s.readTheme(n, isReference)
		if isReference && s.theme.corrected {
			return removed // nothing in here is in the CSS: #20832
		}
		// The variables go to the place of the first one
		if s.themeRule == nil {
			s.themeRule = styleRule(":root, :host")
			s.themeRule.src = n.src
			removed.nodes = []*node{s.themeRule}
			if s.on.theme {
				s.themeVariants = context(contextValues{})
				removed.nodes = append(removed.nodes, s.themeVariants)
			}
		}
		return removed
	}
	return nodeAction{}
}

// isUnquoted reports whether a path is not a quoted string.
func isUnquoted(path string) bool {
	return path == "" || path[0] != '"' && path[0] != '\'' || path[len(path)-1] != path[0]
}

func (s *stylesheet) readTailwind(n *node, context contextValues) nodeAction {
	// Only the first one counts, and none in a `@reference`
	if s.utilities != nil || context.reference {
		return nodeAction{kind: walkReplace}
	}
	for _, param := range segment(n.params, ' ') {
		if !strings.HasPrefix(param, "source(") {
			continue
		}
		path := inner(param, len("source("))
		if path == "none" {
			s.root = &Root{None: true, Place: n.src.ofUser()}
			continue
		}
		if isUnquoted(path) {
			throw("`source(…)` paths must be quoted.")
		}
		base := context.base
		if context.hasSource {
			base = context.sourceBase
		}
		s.root = &Root{Base: base, Pattern: slice(path, 1, len(path)-1), Place: n.src.ofUser()}
	}
	s.utilities = n
	s.features |= usesUtilities
	return nodeAction{}
}

func (s *stylesheet) readUtility(n *node) {
	if len(n.nodes) == 0 {
		throw("`@utility %s` is empty. Utilities should include at least one property.", n.params)
	}
	if _, ok := cssUtilityKind(unescape(n.params)); !ok {
		problem := "Utilities should be alphanumeric and start with a lowercase letter."
		if !strings.HasSuffix(n.params, "-*") {
			if strings.HasSuffix(n.params, "*") {
				problem = "A functional utility must end in `-*`."
			} else if strings.Contains(n.params, "*") {
				problem = "The dynamic portion marked by `-*` must appear once at the end."
			}
		}
		throw("`@utility %s` defines an invalid utility name. %s", n.params, problem)
	}
	s.customUtilities = append(s.customUtilities, customUtility{node: n})
}

func (s *stylesheet) readSource(path, base string) {
	path, not := strings.CutPrefix(path, "not ")
	path, inline := strings.CutPrefix(path, "inline(")
	if inline {
		path = trim(inner(path, 0))
	}
	if isUnquoted(path) {
		throw("`@source` paths must be quoted.")
	}
	path = slice(path, 1, len(path)-1)
	if !inline {
		s.sources = append(s.sources, Source{Base: base, Pattern: path, Negated: not})
		return
	}
	classes := &s.inline
	if not {
		classes = &s.excluded
	}
	for _, pattern := range segment(path, ' ') {
		*classes = append(*classes, s.budget.expandBraces(pattern)...)
	}
}

func hasSlot(n *node) bool {
	return n.kind == atRuleNode && n.name == "@slot" || slices.ContainsFunc(n.nodes, hasSlot)
}

var validVariantName = lazyregexp.New(`^@?[a-z0-9]([a-zA-Z0-9_-]*[a-zA-Z0-9])?$`)

func (s *stylesheet) readCustomVariant(n *node) {
	params := append(segment(n.params, ' '), "")
	name, selector := params[0], params[1]
	switch {
	case !validVariantName.MatchString(name):
		throw("`@custom-variant %s` defines an invalid variant name. Variants should only contain alphanumeric, dashes, or underscore characters and start with a lowercase letter or number.", name)
	case len(n.nodes) > 0 && selector != "":
		throw("`@custom-variant %s` cannot have both a selector and a body.", name)
	case len(n.nodes) == 0 && selector == "":
		throw("`@custom-variant %s` has no selector or body.", name)
	}

	// @custom-variant hocus { &:hover { @slot; } &:focus { @slot; } }
	if len(n.nodes) > 0 {
		v := &customVariant{src: n.src, register: func(ds *designSystem) { ds.variants.fromAST(name, n.nodes, ds) }}
		walk(&n.nodes, func(child *node, _ *visit[*node]) nodeAction {
			if child.kind == atRuleNode && child.name == "@variant" {
				v.dependencies.set(child.params, struct{}{})
			}
			return nodeAction{}
		}, nil)
		s.customVariants.set(name, v)
		return
	}

	// @custom-variant hocus (&:hover, &:focus);
	list := segment(inner(selector, 1), ',')
	var selectors, atRules []string
	usesScope := false
	for _, selector := range list {
		selector = trim(selector)
		switch {
		case selector == "":
			throw("`@custom-variant %s (%s)` selector is invalid.", name, strings.Join(list, ","))
		case selector[0] == '@':
			selector = s.theme.fixes.atRuleName(selector)
			atRules = append(atRules, selector)
			usesScope = usesScope || strings.HasPrefix(selector, "@scope")
		default:
			selectors = append(selectors, selector)
		}
	}
	s.customVariants.set(name, &customVariant{src: n.src, register: func(ds *designSystem) {
		ds.variants.static(name, compoundsForSelectors(slices.Concat(selectors, atRules)), func(n *node) {
			slot := n.nodes
			if usesScope {
				slot = []*node{context(contextValues{source: "user"}, slot...)}
			}
			var nodes []*node
			if len(selectors) > 0 {
				nodes = append(nodes, styleRule(strings.Join(selectors, ", "), shared(slot)...))
			}
			for _, params := range atRules {
				nodes = append(nodes, ds.rule(params, shared(slot)...))
			}
			if usesScope {
				nodes = []*node{context(contextValues{source: "variant"}, nodes...)}
			}
			n.nodes = nodes
		})
	}})
}

// readMedia reads what can follow the path in an `@import`: that becomes a
// `@media` rule around the imported stylesheet.
func (s *stylesheet) readMedia(n *node, base string) nodeAction {
	// addToTheme adds options to the `@theme` rules in the stylesheet
	addToTheme := func(options string, other func(child *node)) {
		walk(&n.nodes, func(child *node, _ *visit[*node]) nodeAction {
			s.budget.spend(child.size())
			switch {
			case child.kind == contextNode:
			case child.kind != atRuleNode:
				other(child)
			case child.name == "@theme":
				child.params += " " + options
				return nodeAction{kind: walkSkip}
			}
			return nodeAction{}
		}, nil)
	}

	var rest []string
	for _, param := range segment(n.params, ' ') {
		switch {
		case strings.HasPrefix(param, "source("):
			walk(&n.nodes, func(child *node, _ *visit[*node]) nodeAction {
				s.budget.spend(nodeSize)
				if child.kind != atRuleNode || child.name != "@tailwind" || child.params != "utilities" {
					return nodeAction{}
				}
				child.params += " source(" + inner(param, len("source(")) + ")"
				return nodeAction{kind: walkReplaceStop, nodes: []*node{
					context(contextValues{sourceBase: base, hasSource: true}, child),
				}}
			}, nil)

		case strings.HasPrefix(param, "theme("):
			options := inner(param, len("theme("))
			addToTheme(options, func(*node) {
				if strings.Contains(options, "reference") {
					throw("Files imported with `@import \"…\" theme(reference)` must only contain `@theme` blocks.\nUse `@reference \"…\";` instead.")
				}
			})

		case strings.HasPrefix(param, "prefix("):
			addToTheme("prefix("+inner(param, len("prefix("))+")", func(*node) {})

		case param == "important":
			s.important = true

		case param == "reference":
			n.nodes = []*node{context(contextValues{reference: true}, n.nodes...)}

		default:
			rest = append(rest, param)
		}
	}
	if len(rest) == 0 {
		return nodeAction{kind: walkReplace, nodes: n.nodes}
	}
	n.params = strings.Join(rest, " ")
	return nodeAction{}
}

func (s *stylesheet) readTheme(n *node, reference bool) {
	s.features |= usesTheme

	var options themeOptions
	var variants []string
	prefix := ""
	for _, option := range segment(n.params, ' ') {
		switch {
		case option == "reference":
			options |= themeReference
		case option == "inline":
			options |= themeInline
		case option == "default":
			options |= themeDefault
		case option == "static":
			options |= themeStatic
		case strings.HasPrefix(option, "prefix(") && strings.HasSuffix(option, ")"):
			prefix = option[len("prefix(") : len(option)-1]
		case option != "":
			variants = append(variants, option)
		}
	}
	if reference {
		options |= themeReference
	}
	if prefix != "" {
		checkPrefix(prefix)
		s.theme.prefix = prefix
	}

	t := s.themeFor(variants, n)
	forVariant := func(child *node) {
		if t != s.theme {
			defer locate(child.src)
			throw("`%s` can't be in `@theme %s`, because it is for all themes.", cmp.Or(child.property, child.name), variants[0])
		}
	}

	walk(&n.nodes, func(child *node, _ *visit[*node]) nodeAction {
		switch {
		case child.kind == atRuleNode && child.name == "@keyframes":
			forVariant(child)
			s.theme.addKeyframes(child)
			return nodeAction{kind: walkSkip}
		case child.kind == commentNode:
		case child.kind == declarationNode && strings.HasPrefix(child.property, "--"):
			defer locate(child.src)
			if s.readLeftOut(child) {
				forVariant(child)
				return nodeAction{}
			}
			if strings.HasSuffix(child.property, "*") { // it goes through the whole theme
				s.budget.spend(int64(s.theme.values.len()))
			}
			key := unescape(child.property)
			t.add(key, child.value, options, child.src)
			if child.value == "initial" { // what isn't there has no value for a variant either
				for _, v := range t.variants {
					v.add(key, child.value, options, child.src)
				}
			}
		default:
			lines := strings.Split(toCSS([]*node{atRule(n.name, n.params, child)}), "\n")
			for i, line := range lines {
				marker := "> "
				if i == 0 || i >= len(lines)-2 {
					marker = "  "
				}
				lines[i] = marker + line
			}
			defer locate(child.src)
			throw("`@theme` blocks must only contain custom properties or `@keyframes`.\n\n%s", strings.Join(lines, "\n"))
		}
		return nodeAction{}
	}, nil)
}

func checkPrefix(prefix string) {
	if len(prefix) > maxPrefixLength {
		throw("The prefix \"%.20s…\" is too long.", prefix)
	}
	if prefix == "" || strings.ContainsFunc(prefix, func(r rune) bool { return r < 'a' || r > 'z' }) {
		throw(`The prefix "%s" is invalid. Prefixes must be lowercase ASCII letters (a-z) only.`, prefix)
	}
}

func (s *stylesheet) registerVariants() {
	// The order of the variants is that of the stylesheet, not the one they are
	// defined in below
	graph := &orderedMap[string, []string]{}
	for name, v := range s.customVariants.all() {
		s.ds.variants.static(name, compoundsStyleRules, func(*node) {})
		graph.set(name, v.dependencies.keys())
	}
	sorted := topologicalSort(graph, func(path []string, start string) {
		var nodes []*node
		for i, name := range path {
			next := start
			if i+1 < len(path) {
				next = path[i+1]
			}
			nodes = append(nodes, atRule("@custom-variant", name, atRule("@variant", next)))
		}
		if v, ok := s.customVariants.get(start); ok {
			defer locate(v.src)
		}
		css := strings.ReplaceAll(toCSS(nodes), ";", " { … }")
		opening := "@custom-variant " + start + " {"
		throw("Circular dependency detected in custom variants:\n\n%s", strings.Replace(css, opening, opening+" /* ← */", 1))
	})
	for _, name := range sorted {
		v, _ := s.customVariants.get(name)
		v.register(s.ds)
	}
}

// addTheme puts the variables of the theme in the place of the first `@theme`.
func (s *stylesheet) addTheme() {
	if s.features&usesTheme == 0 {
		return
	}
	// Without the corrections there is always one. See readAtRule
	if s.themeRule != nil {
		variables := context(contextValues{theme: true})
		for key, v := range s.theme.values.all() {
			if v.options&themeReference == 0 {
				n := decl(escape(s.theme.prefixKey(key)), v.value)
				n.src = v.src
				variables.nodes = append(variables.nodes, n)
			}
		}
		s.themeRule.nodes = []*node{variables}
	}
	s.addThemeVariants()

	// Not next to them: that place can be in a `@reference`
	for _, keyframes := range s.theme.keyframes {
		s.ast = append(s.ast, context(contextValues{theme: true}, atRoot(keyframes)))
	}
}
