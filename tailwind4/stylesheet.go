package tailwind4

import (
	"regexp"
	"slices"
	"strings"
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
}

// stylesheet is a stylesheet whose at-rules have been read.
type stylesheet struct {
	ds        *designSystem
	ast       []*node
	utilities *node // the place for the utilities, nil when there is none
	features  features
	polyfills polyfills

	root    *Root // nil when the stylesheet does not say where to look
	sources []Source
	inline  []string // class names of `@source inline("…")`

	theme           *theme
	themeRule       *node    // the rule with the theme's variables
	excluded        []string // class names of `@source not inline("…")`
	important       bool
	customUtilities []*node
	customVariants  orderedMap[string, *customVariant]
}

type customVariant struct {
	register     func(ds *designSystem)
	dependencies []string // the variants that it uses
}

// Sources returns the places that the stylesheet names to find class names in.
func (s *stylesheet) Sources() []Source { return slices.Clone(s.sources) }

// Root returns the folder that the stylesheet names to find class names in. It
// returns nil when the stylesheet names none.
func (s *stylesheet) Root() *Root {
	if s.root == nil {
		return nil
	}
	root := *s.root
	return &root
}

func readStylesheet(css, base string, load loadStylesheet, polyfills polyfills) *stylesheet {
	s := &stylesheet{theme: &theme{}, polyfills: polyfills}
	s.ast = []*node{context(contextValues{base: base, hasBase: true}, parseCSS(css)...)}
	use := func(f features, used bool) {
		if used {
			s.features |= f
		}
	}

	use(usesImport, substituteImports(&s.ast, base, load, 0))
	walk(&s.ast, s.readAtRule, nil)

	s.ds = newDesignSystem(s.theme)
	s.ds.important = s.important
	for _, class := range s.excluded {
		s.ds.invalid[class] = true
	}
	rejectPlugins(&s.ast)
	s.registerVariants()
	for _, n := range s.customUtilities {
		s.ds.addCSSUtility(n)
	}
	s.addTheme()

	use(usesVariants, s.ds.substituteVariants(&s.ast))
	use(usesThemeFunction, s.ds.substituteFunctions(&s.ast))
	use(usesApply, s.ds.substituteApply(&s.ast))

	// The `@tailwind utilities` prints as what is in it from now on
	if n := s.utilities; n != nil {
		*n = *context(contextValues{}, n.nodes...)
	}
	// The `@apply` rules in these had to be replaced first
	walk(&s.ast, func(n *node, _ *visit[*node]) nodeAction {
		switch {
		case n.kind != atRuleNode:
			return nodeAction{}
		case n.name == "@utility":
			return nodeAction{kind: walkReplace}
		}
		return nodeAction{kind: walkSkip} // they are never nested
	}, nil)

	license := comment("! tailwindcss v" + Version + " | MIT License | https://tailwindcss.com ")
	s.ast = append([]*node{license}, s.ast...)
	return s
}

// readAtRule reads one at-rule of Tailwind and removes it, unless later steps
// need it.
func (s *stylesheet) readAtRule(n *node, at *visit[*node]) nodeAction {
	if n.kind != atRuleNode {
		return nodeAction{}
	}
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

	case "@theme":
		s.readTheme(n, cssContext(at).reference)
		// The variables go to the place of the first one
		if s.themeRule == nil {
			s.themeRule = styleRule(":root, :host")
			removed.nodes = []*node{s.themeRule}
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
		path, ok := strings.CutPrefix(param, "source(")
		if !ok {
			continue
		}
		path = slice(path, 0, len(path)-1)
		if path == "none" {
			s.root = &Root{None: true}
			continue
		}
		if isUnquoted(path) {
			throw("`source(…)` paths must be quoted.")
		}
		base := context.base
		if context.hasSource {
			base = context.sourceBase
		}
		s.root = &Root{Base: base, Pattern: slice(path, 1, len(path)-1)}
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
	s.customUtilities = append(s.customUtilities, n)
}

func (s *stylesheet) readSource(path, base string) {
	path, not := strings.CutPrefix(path, "not ")
	path, inline := strings.CutPrefix(path, "inline(")
	if inline {
		path = trim(slice(path, 0, len(path)-1))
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
		*classes = append(*classes, expandBraces(pattern)...)
	}
}

func hasSlot(n *node) bool {
	return n.kind == atRuleNode && n.name == "@slot" || slices.ContainsFunc(n.nodes, hasSlot)
}

var validVariantName = regexp.MustCompile(`^@?[a-z0-9]([a-zA-Z0-9_-]*[a-zA-Z0-9])?$`)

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
		v := &customVariant{register: func(ds *designSystem) { ds.variants.fromAST(name, n.nodes, ds) }}
		walk(&n.nodes, func(child *node, _ *visit[*node]) nodeAction {
			if child.kind == atRuleNode && child.name == "@variant" && !slices.Contains(v.dependencies, child.params) {
				v.dependencies = append(v.dependencies, child.params)
			}
			return nodeAction{}
		}, nil)
		s.customVariants.set(name, v)
		return
	}

	// @custom-variant hocus (&:hover, &:focus);
	list := segment(slice(selector, 1, len(selector)-1), ',')
	var selectors, atRules []string
	usesScope := false
	for _, selector := range list {
		selector = trim(selector)
		switch {
		case selector == "":
			throw("`@custom-variant %s (%s)` selector is invalid.", name, strings.Join(list, ","))
		case selector[0] == '@':
			atRules = append(atRules, selector)
			usesScope = usesScope || strings.HasPrefix(selector, "@scope")
		default:
			selectors = append(selectors, selector)
		}
	}
	s.customVariants.set(name, &customVariant{register: func(ds *designSystem) {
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
				nodes = append(nodes, rule(params, shared(slot)...))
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
				if child.kind != atRuleNode || child.name != "@tailwind" || child.params != "utilities" {
					return nodeAction{}
				}
				child.params += " source(" + slice(param, 7, len(param)-1) + ")"
				return nodeAction{kind: walkReplaceStop, nodes: []*node{
					context(contextValues{sourceBase: base, hasSource: true}, child),
				}}
			}, nil)

		case strings.HasPrefix(param, "theme("):
			options := slice(param, 6, len(param)-1)
			addToTheme(options, func(*node) {
				if strings.Contains(options, "reference") {
					throw("Files imported with `@import \"…\" theme(reference)` must only contain `@theme` blocks.\nUse `@reference \"…\";` instead.")
				}
			})

		case strings.HasPrefix(param, "prefix("):
			addToTheme("prefix("+slice(param, 7, len(param)-1)+")", func(*node) {})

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
		}
	}
	if reference {
		options |= themeReference
	}
	if prefix != "" {
		if strings.ContainsFunc(prefix, func(r rune) bool { return r < 'a' || r > 'z' }) {
			throw(`The prefix "%s" is invalid. Prefixes must be lowercase ASCII letters (a-z) only.`, prefix)
		}
		s.theme.prefix = prefix
	}

	walk(&n.nodes, func(child *node, _ *visit[*node]) nodeAction {
		switch {
		case child.kind == atRuleNode && child.name == "@keyframes":
			s.theme.addKeyframes(child)
			return nodeAction{kind: walkSkip}
		case child.kind == commentNode:
		case child.kind == declarationNode && strings.HasPrefix(child.property, "--"):
			s.theme.add(unescape(child.property), child.value, options)
		default:
			lines := strings.Split(toCSS([]*node{atRule(n.name, n.params, child)}), "\n")
			for i, line := range lines {
				marker := "> "
				if i == 0 || i >= len(lines)-2 {
					marker = "  "
				}
				lines[i] = marker + line
			}
			throw("`@theme` blocks must only contain custom properties or `@keyframes`.\n\n%s", strings.Join(lines, "\n"))
		}
		return nodeAction{}
	}, nil)
}

// rejectPlugins returns an error for the at-rules that load JavaScript.
func rejectPlugins(ast *[]*node) {
	var first *node
	walk(ast, func(n *node, at *visit[*node]) nodeAction {
		if n.kind != atRuleNode || n.name != "@plugin" && n.name != "@config" {
			return nodeAction{}
		}
		if n.name == "@config" && len(n.nodes) > 0 {
			throw("`@config` cannot have a body.")
		}
		if cssParent(at) != nil {
			throw("`%s` cannot be nested.", n.name)
		}
		if n.name == "@plugin" {
			checkPlugin(n)
		}
		if first == nil {
			first = n
		}
		return nodeAction{}
	}, nil)
	if first != nil {
		throw("`%s %s` is not supported: it loads JavaScript.", first.name, first.params)
	}
}

// checkPlugin returns an error for an `@plugin` that is not written well.
func checkPlugin(n *node) {
	if len(n.params) <= 2 {
		throw("`@plugin` must have a path.")
	}
	for _, option := range n.nodes {
		css := toCSS([]*node{option})
		if option.kind != declarationNode {
			throw("Unexpected `@plugin` option:\n\n%s\n\n`@plugin` options must be a flat list of declarations.", css)
		}
		for _, value := range segment(option.value, ',') {
			if value = trim(value); strings.HasPrefix(value, "{") && strings.HasSuffix(value, "}") {
				throw("Unexpected `@plugin` option: Value of declaration `%s` is not supported.\n\nUsing an object as a plugin option is currently only supported in JavaScript configuration files.", trim(css))
			}
		}
	}
}

func (s *stylesheet) registerVariants() {
	// The order of the variants is that of the stylesheet, not the one they are
	// defined in below
	graph := &orderedMap[string, []string]{}
	for name, v := range s.customVariants.all() {
		s.ds.variants.static(name, compoundsStyleRules, func(*node) {})
		graph.set(name, v.dependencies)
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
	if s.themeRule == nil {
		return
	}
	variables := context(contextValues{theme: true})
	for key, v := range s.theme.values.all() {
		if v.options&themeReference == 0 {
			variables.nodes = append(variables.nodes, decl(escape(s.theme.prefixKey(key)), v.value))
		}
	}
	s.themeRule.nodes = []*node{variables}

	// Not next to them: that place can be in a `@reference`
	for _, keyframes := range s.theme.keyframes {
		s.ast = append(s.ast, context(contextValues{theme: true}, atRoot(keyframes)))
	}
}
