package tailwind4

import (
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Tailwind has nothing like this. After `@import "go4wind/theme.css"` a theme can have other
// values for a variant:
//
//	@theme      { --color-surface: white; }
//	@theme dark { --color-surface: black; }
//
// They count where the classes with `dark:` do, so the project says only once what that goes
// by, also for a theme that it imports. npm's Tailwind passes over the word `dark`, so the
// last value counts there.

// themeVariant has the values of the theme for a variant.
type themeVariant struct {
	theme
	name   string // "dark", or several, as in "ocean:dark"
	src    *Place
	places []themePlace
}

// themePlace is where the values of a variant count: in the elements that a selector matches
// and all that is in them.
type themePlace struct {
	atRules []*node  // without nodes, the outer ones first
	tops    []string // selectors for these elements
	within  []string // selectors for a rule in another one: all elements that are in them
}

// themeFor returns the theme that a `@theme` with these variants adds to.
func (s *stylesheet) themeFor(variants []string, n *node) *theme {
	if len(variants) == 0 {
		return s.theme
	}
	name := strings.Join(variants, " ")
	if !s.on.theme {
		s.passedOver = append(s.passedOver, name)
		return s.theme
	}
	if len(variants) > 1 {
		throw("`@theme %s` has more than one variant. If all have to be on at once, write `@theme %s`", name, strings.Join(variants, ":"))
	}
	i := slices.IndexFunc(s.theme.variants, func(v *themeVariant) bool { return v.name == name })
	if i < 0 {
		i = len(s.theme.variants)
		s.theme.variants = append(s.theme.variants, &themeVariant{name: name, src: n.src, theme: theme{budget: s.budget, fixes: s.theme.fixes}})
	}
	return &s.theme.variants[i].theme
}

// warnPassedOver says what a variant in a `@theme` does without the import.
func (s *stylesheet) warnPassedOver() {
	slices.Sort(s.passedOver)
	for _, name := range slices.Compact(s.passedOver) {
		if !strings.Contains(name, " ") && s.ds.parseVariant(name) != nil {
			s.warnings = append(s.warnings, "Tailwind passes over the word `"+name+"` in `@theme "+name+"`, so these values are for all pages. After `@import \"go4wind/theme.css\";` they are only for `"+name+":`")
		}
	}
}

// addThemeVariants puts the values for variants behind the theme.
func (s *stylesheet) addThemeVariants() {
	t := s.theme
	if s.themeVariants == nil { // all of the theme is in a `@reference`, and corrected
		s.themeVariants = context(contextValues{})
	}
	slices.SortStableFunc(t.variants, func(a, z *themeVariant) int { return a.count() - z.count() })
	for _, v := range t.variants {
		v.places = s.ds.themePlaces(v)
		s.checkThemeVariant(v)
		own, derived := v.values.keys(), t.derived(v)
		for _, p := range v.places {
			variables := context(contextValues{theme: true})
			add := func(key string, value *themeValue) {
				if value.options&themeReference == 0 {
					n := decl(escape(t.prefixKey(key)), value.value)
					n.src = value.src
					variables.nodes = append(variables.nodes, n)
				}
			}
			for _, key := range own {
				value, _ := v.values.get(key)
				add(key, value)
			}
			if p.tops[0] != ":root" { // which has them already
				for _, key := range derived {
					value, _ := t.values.get(key)
					add(key, value)
				}
			}
			r := styleRule(strings.Join(p.tops, ", "), variables)
			r.src = v.src
			s.themeVariants.nodes = append(s.themeVariants.nodes, p.wrap(r))
		}
	}
}

// count returns how many variants have to be on.
func (v *themeVariant) count() int { return len(segment(v.name, ':')) }

// checkThemeVariant takes out what can't have another value.
func (s *stylesheet) checkThemeVariant(v *themeVariant) {
	var unknown []string
	for _, key := range v.values.keys() {
		value, _ := v.values.get(key)
		base, ok := s.theme.values.get(key)
		isDefault := value.options&themeDefault != 0
		switch {
		case !ok:
			if !isDefault {
				unknown = append(unknown, key)
			}
		case isDefault && base.options&themeDefault == 0:
			// The project has a value of its own, so the two of the package don't count
		case strings.HasPrefix(key, "--breakpoint-"):
			if value.value != base.value {
				defer locate(value.src)
				throw("`%s` can't have another value for `%s`, because variants such as `md:` don't read variables.", key, v.name)
			}
		default:
			if value.options&themeStatic != 0 {
				base.options |= themeStatic
			}
			continue
		}
		v.values.delete(key)
	}
	if len(unknown) > 0 {
		s.warnings = append(s.warnings, "The theme has a value for `"+v.name+"` and none without it, so it is left out: "+list(unknown, 3))
	}
}

// list names the first of them.
func list(names []string, most int) string {
	more := ""
	if len(names) > most {
		more = " and " + strconv.Itoa(len(names)-most) + " more"
		names = names[:most]
	}
	return "`" + strings.Join(names, "`, `") + "`" + more
}

var usedInTheme = lazyregexp.New(`--(?:theme|alpha)\(\s*(--[\w-]+)|(--spacing)\(`)

// derived returns the variables that have one with another value in theirs, as in
// `--color-text: var(--color-ink)`. The browser works them out where they are set, so an
// element that sets --color-ink has to set them again.
func (t *theme) derived(v *themeVariant) (keys []string) {
	users := map[string][]string{}
	for key, value := range t.values.all() {
		used := t.extractUsedVariables(value.value)
		for i, name := range used {
			used[i] = unescape(t.unprefixKey(name))
		}
		if strings.Contains(value.value, "--") {
			for _, m := range usedInTheme.FindAllStringSubmatch(value.value, -1) {
				used = append(used, m[1]+m[2])
			}
		}
		for _, name := range used {
			users[name] = append(users[name], key)
		}
	}
	seen := map[string]bool{}
	todo := v.values.keys()
	for i := 0; i < len(todo); i++ {
		for _, key := range users[todo[i]] {
			if !seen[key] && !v.values.has(key) {
				seen[key] = true
				todo = append(todo, key)
			}
		}
	}
	for key := range t.values.all() {
		if seen[key] {
			keys = append(keys, key)
		}
	}
	return keys
}

// varies reports whether a variable has another value for a variant.
func (t *theme) varies(key string) bool {
	return slices.ContainsFunc(t.variants, func(v *themeVariant) bool { return v.values.has(key) })
}

// wrap puts the at-rules around a node.
func (p *themePlace) wrap(n *node) *node {
	for _, r := range slices.Backward(p.atRules) {
		r := *r
		r.nodes = []*node{n}
		n = &r
	}
	return n
}

// around puts what a class has for the variant into the rules that are for it.
func (v *themeVariant) around(nodes []*node) (rules []*node) {
	for i, p := range v.places {
		if i > 0 {
			nodes = cloneNodes(nodes)
		}
		inner := nodes
		if p.within != nil {
			inner = []*node{styleRule(strings.Join(p.within, ", "), nodes...)}
		}
		for _, r := range slices.Backward(p.atRules) {
			r := *r
			r.nodes = inner
			inner = []*node{&r}
		}
		rules = append(rules, inner...)
	}
	return rules
}

// forVariant is what a class has for a variant of the theme.
type forVariant struct {
	*themeVariant
	contents
}

// compileFor returns what is different in the rules of a class with the values for a variant.
// That is only something for values that are written into a rule, such as those of a shadow.
// The other classes have the name of a variable.
func (ds *designSystem) compileFor(c *candidate) (rules []contents, others [][]forVariant) {
	t := ds.theme
	if len(t.variants) == 0 {
		return ds.utilities.compile(c), nil
	}
	t.written = map[string]bool{}
	rules = ds.utilities.compile(c)
	written := t.written
	t.written = nil
	others = make([][]forVariant, len(rules))
	for _, v := range t.variants {
		for i, other := range ds.compileWith(c, v, written) {
			if i >= len(rules) {
				break
			}
			if other.nodes = different(rules[i].nodes, other.nodes); len(other.nodes) > 0 {
				others[i] = append(others[i], forVariant{v, other})
			}
		}
	}
	return rules, others
}

// compileWith is utilities.compile with the values for a variant, if it has any of these.
func (ds *designSystem) compileWith(c *candidate, v *themeVariant, written map[string]bool) []contents {
	t, isOther := ds.theme, false
	for key := range written {
		if other, ok := v.values.get(key); ok {
			value, _ := t.values.get(key)
			defer t.values.set(key, value)
			t.values.set(key, &themeValue{value: other.value, options: value.options})
			isOther = true
		}
	}
	if !isOther {
		return nil
	}
	return ds.utilities.compile(c)
}

// different returns the declarations that are not the same, in the rules that they are in.
func different(nodes, others []*node) (all []*node) {
	if len(nodes) != len(others) {
		return others
	}
	for i, n := range nodes {
		other := others[i]
		if n.kind != other.kind || n.property != other.property || n.selector != other.selector || n.name != other.name || n.params != other.params {
			return others
		}
		switch {
		case n.kind == declarationNode && n.value != other.value:
			all = append(all, other)
		case n.kind == ruleNode || n.kind == atRuleNode:
			if inner := different(n.nodes, other.nodes); len(inner) > 0 {
				copied := *other
				copied.nodes = inner
				all = append(all, &copied)
			}
		}
	}
	return all
}

// themePlaces finds out where a variant counts. That is only clear for one that is about the
// page, as a `@media` is, or about a part of it, such as `&:where(.dark, .dark *)`.
func (ds *designSystem) themePlaces(v *themeVariant) (places []themePlace) {
	defer locate(v.src)
	slot := decl("--slot", "")
	n := styleRule("&", slot)
	parts := segment(v.name, ':')
	for _, name := range slices.Backward(parts) {
		variant := ds.parseVariant(name)
		if variant == nil {
			throw("`%s` in `@theme %s` is no variant, and no option such as `static` either.", name, v.name)
		}
		if !ds.variants.applyVariant(n, variant, 0) {
			throw("`@theme` can't have values for the variant `%s`.", name)
		}
	}
	ds.substituteFunctions(&n.nodes, nil)
	ds.substituteVariants(&n.nodes, nil)

	walk(&n.nodes, func(n *node, at *visit[*node]) nodeAction {
		if n.kind == atRootNode {
			return nodeAction{kind: walkSkip}
		}
		if n.kind != declarationNode || n.property != slot.property {
			return nodeAction{}
		}
		p, ok := ds.themePlace(at.path())
		if !ok {
			throw("`@theme` can't have values for `%s`, because that is about single elements. It takes a variant for the page or a part of it, such as `@custom-variant dark (&:where(.dark, .dark *));`", v.name)
		}
		// One rule for all that have the same at-rules
		if i := len(places) - 1; i >= 0 && slices.EqualFunc(places[i].atRules, p.atRules, func(a, z *node) bool { return a.name == z.name && a.params == z.params }) &&
			places[i].within != nil && p.within != nil {
			places[i].tops = addNew(places[i].tops, p.tops...)
			places[i].within = addNew(places[i].within, p.within...)
		} else {
			places = append(places, p)
		}
		return nodeAction{}
	}, nil)
	return places
}

func addNew(list []string, more ...string) []string {
	for _, s := range more {
		if !slices.Contains(list, s) {
			list = append(list, s)
		}
	}
	return list
}

// condition is what one part of a selector says about an element.
type condition struct {
	not  string   // it doesn't match this
	tops []string // or it is one of these
	tree bool     // or in one of them
}

// themePlace reads the rules that a variant puts around a class, the outer ones first. It
// returns false for a variant that is not about the page or a part of it.
func (ds *designSystem) themePlace(path []*node) (p themePlace, ok bool) {
	alternatives := [][]condition{nil}
	for _, n := range path {
		switch {
		case n.kind == contextNode || n.kind == ruleNode && n.selector == "&":
		case n.kind == atRuleNode && (n.name == "@media" || n.name == "@supports"):
			r := *n
			r.nodes = nil
			p.atRules = append(p.atRules, &r)
		case n.kind == ruleNode:
			var next [][]condition
			for _, selector := range selectorList(ds.parseSelector(n.selector)) {
				conditions, ok := conditionsOf(selector)
				if !ok {
					return p, false
				}
				for _, before := range alternatives {
					ds.budget.spend(nodeSize)
					next = append(next, slices.Concat(before, conditions))
				}
			}
			alternatives = next
		default:
			return p, false
		}
	}
	if slices.ContainsFunc(alternatives, func(conditions []condition) bool { return len(conditions) == 0 }) {
		p.tops = []string{":root", ":host"}
		return p, true
	}
	for _, conditions := range alternatives {
		p.tops = addNew(p.tops, topsOf(conditions)...)
		p.within = addNew(p.within, "&"+withinOf(conditions))
	}
	return p, true
}

// selectorList returns the selectors of a list.
func selectorList(ast []*selectorNode) []*selectorNode {
	if len(ast) == 1 && ast[0].kind == listSelector {
		return ast[0].nodes
	}
	return ast
}

func (n *selectorNode) isAny() bool {
	return n.kind == functionSelector && (n.value == ":is" || n.value == ":where")
}

// conditionsOf reads a selector with a `&`, such as `&:where(.dark, .dark *)` or `.dark &`.
func conditionsOf(n *selectorNode) (conditions []condition, ok bool) {
	parts := []*selectorNode{n}
	if n.kind == complexSelector {
		last := len(n.nodes) - 1
		if n.nodes[last-1].value != " " {
			return nil, false
		}
		conditions, parts = []condition{{tops: unwrap(n.nodes[:last-1]), tree: true}}, n.nodes[last:]
	}
	if parts[0].kind == compoundSelector {
		parts = parts[0].nodes
	}
	if !slices.ContainsFunc(parts, func(n *selectorNode) bool { return n.kind == simpleSelector && n.value == "&" }) {
		return nil, false
	}
	for _, part := range parts {
		more, ok := conditionsIn(part)
		if !ok {
			return nil, false
		}
		conditions = append(conditions, more...)
	}
	for _, c := range conditions {
		if strings.Contains(c.not+strings.Join(c.tops, ""), "&") {
			return nil, false
		}
	}
	return conditions, true
}

// conditionsIn reads a part that is about the element itself.
func conditionsIn(n *selectorNode) (conditions []condition, ok bool) {
	switch {
	case n.kind == simpleSelector && (n.value == "&" || n.value == "*"):
		return nil, true
	case n.kind == functionSelector && n.value == ":not":
		return []condition{{not: selectorToCSS(n.nodes)}}, isPlace(n)
	case n.kind == compoundSelector:
		for _, part := range n.nodes {
			more, ok := conditionsIn(part)
			if !ok {
				return nil, false
			}
			conditions = append(conditions, more...)
		}
		return conditions, true
	}
	if n.isAny() {
		if list := selectorList(n.nodes); len(list) == 1 && list[0].kind != complexSelector {
			return conditionsIn(list[0])
		}
	}
	var c condition
	ok = c.add(n)
	return []condition{c}, ok
}

// add adds an alternative, such as `.dark` or `.dark *`.
func (c *condition) add(n *selectorNode) bool {
	if n.isAny() {
		return !slices.ContainsFunc(selectorList(n.nodes), func(n *selectorNode) bool { return !c.add(n) })
	}
	if n.kind == complexSelector {
		last := len(n.nodes) - 1
		if n.nodes[last].value == "*" && n.nodes[last-1].value == " " {
			c.tops, c.tree = addNew(c.tops, unwrap(n.nodes[:last-1])...), true
			return true
		}
	}
	top := selectorToCSS([]*selectorNode{n})
	if strings.Contains(top, ":dir(") || strings.Contains(top, ":lang(") {
		top = ":root" + top // all elements in it match, and one of them is enough
	}
	c.tops = addNew(c.tops, top)
	return isPlace(n)
}

// isPlace reports whether a selector is about the part of a page that an element is in, and
// not about its state or its place among others.
func isPlace(n *selectorNode) bool {
	switch n.kind {
	case simpleSelector:
		return n.value == ":root" || n.value == ":host" || !strings.HasPrefix(n.value, ":")
	case functionSelector:
		switch n.value {
		case ":dir", ":lang", ":host", ":host-context":
			return true
		case ":not", ":is", ":where":
			return !slices.ContainsFunc(n.nodes, func(n *selectorNode) bool { return !isPlace(n) })
		}
		return false
	case complexSelector:
		return isPlace(n.nodes[len(n.nodes)-1])
	}
	return !slices.ContainsFunc(n.nodes, func(n *selectorNode) bool { return !isPlace(n) })
}

// unwrap takes a selector out of `:where(…)`, which would lose against `:root`.
func unwrap(nodes []*selectorNode) (all []string) {
	if len(nodes) == 1 {
		n := nodes[0]
		if n.kind == compoundSelector && len(n.nodes) == 2 && n.nodes[0].value == "*" {
			n = n.nodes[1]
		}
		if n.isAny() {
			for _, s := range selectorList(n.nodes) {
				all = append(all, unwrap([]*selectorNode{s})...)
			}
			return all
		}
		nodes = []*selectorNode{n}
	}
	return []string{selectorToCSS(nodes)}
}

// topsOf returns the selectors for the outermost elements that meet all conditions.
func topsOf(conditions []condition) (tops []string) {
	// rest is what an element that meets one of them has to meet too
	rest := func(but int) (s string) {
		for i, c := range conditions {
			switch {
			case i == but:
			case c.not != "":
				s += ":where(:not(" + c.not + "))"
			default:
				s += ":is(" + c.elements() + ")"
			}
		}
		return s
	}
	add := func(i int) {
		for _, top := range conditions[i].tops {
			tops = append(tops, top+rest(i))
		}
	}
	// An element that has to be one of them itself is the only one that can be the outermost
	if i := slices.IndexFunc(conditions, func(c condition) bool { return c.not == "" && !c.tree }); i >= 0 {
		add(i)
		return tops
	}
	for i := range conditions {
		add(i)
	}
	if tops == nil {
		return []string{":root" + rest(-1)}
	}
	return tops
}

// withinOf returns what makes `&` a selector for all elements in those, without a change in
// what the rule wins against.
func withinOf(conditions []condition) (s string) {
	for _, c := range conditions {
		if c.not != "" {
			s += ":where(:not(" + c.not + "))"
			continue
		}
		c.tree = true
		s += ":where(" + c.elements() + ")"
	}
	return s
}

// elements returns the selector for the elements that meet a condition.
func (c *condition) elements() string {
	if !c.tree {
		return strings.Join(c.tops, ", ")
	}
	var all []string
	for _, top := range c.tops {
		all = append(all, top, top+" *")
	}
	return strings.Join(all, ", ")
}
