package tailwind4

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
)

// Port of compat/plugin-api.ts: the functions that a plugin is called with.

// pluginAPI is what the functions of a plugin work on.
type pluginAPI struct {
	ds        *designSystem
	ast       *[]*node // the stylesheet
	config    *resolvedConfig
	features  *features
	reference bool   // the plugin is from a `@reference`: it adds no CSS of its own
	src       *Place // the rule in the stylesheet that the plugin is from
}

// functions returns the API by the names that it has in JavaScript.
func (a *pluginAPI) functions() *tailwind.Obj {
	api := tailwind.NewObj()
	add := func(name string, f func(args arguments) any) {
		api.Set(name, tailwind.JSFunc(func(args ...any) any {
			// To JavaScript an error is an exception
			defer func() {
				switch r := recover().(type) {
				case nil:
				case thrown:
					panic(&tailwind.BuildError{Msg: r.err.Error(), Catchable: r.catchable})
				default:
					panic(r)
				}
			}()
			return f(args)
		}))
	}
	add("addBase", func(args arguments) any { a.addBase(args.at(0)); return nil })
	add("addVariant", func(args arguments) any { a.addVariant(jsString(args.at(0)), args.at(1)); return nil })
	add("matchVariant", func(args arguments) any {
		a.matchVariant(jsString(args.at(0)), args.at(1), args.at(2))
		return nil
	})
	for _, name := range []string{"addUtilities", "addComponents"} {
		isComponent := name == "addComponents" && a.ds.corrected
		add(name, func(args arguments) any { a.addUtilities(args.at(0), isComponent); return nil })
	}
	for _, name := range []string{"matchUtilities", "matchComponents"} {
		isComponent := name == "matchComponents" && a.ds.corrected
		add(name, func(args arguments) any { a.matchUtilities(args.at(0), args.at(1), isComponent); return nil })
	}
	add("theme", func(args arguments) any { return a.ds.legacy.get(jsString(args.at(0)), args.at(1)) })
	add("prefix", func(args arguments) any { return args.at(0) })
	add("config", func(args arguments) any {
		config := a.config.values()
		if !truthy(args.at(0)) {
			return config
		}
		value := any(config)
		for _, key := range keyPath(jsString(args.at(0))) {
			if value, _ = own(value, key); value == nil {
				return args.at(1)
			}
		}
		if isNullish(value) {
			return args.at(1)
		}
		return value
	})
	return api
}

// arguments are those of a call from JavaScript.
type arguments []any

func (a arguments) at(i int) any {
	if i < len(a) {
		return a[i]
	}
	return nil
}

func (a *pluginAPI) addBase(css any) {
	if a.reference {
		return
	}
	nodes := a.css(css)
	if a.ds.substituteFunctions(&nodes, nil) {
		*a.features |= usesThemeFunction
	}
	a.addRule(atRule("@layer", "base", nodes...))
}

// addRule adds a rule to the stylesheet.
func (a *pluginAPI) addRule(n *node) {
	setSource([]*node{n}, a.src)
	*a.ast = append(*a.ast, n)
}

// ---- utilities ----

var validUtilityName = lazyregexp.New(`^[a-z@][a-zA-Z0-9/%._-]*$`)

func (a *pluginAPI) addUtilities(utilities any, isComponent bool) {
	list, ok := utilities.([]any)
	if !ok {
		list = []any{utilities}
	}

	classes := orderedMap[string, []*node]{}
	for _, utilities := range list {
		for names, css := range entries(a.ds.budget.letters(utilities)) {
			for _, name := range segment(names, ',') {
				name = trim(name)
				if strings.HasPrefix(name, "@keyframes ") {
					if !a.reference {
						a.addRule(a.ds.rule(name, a.css(css)...))
					}
					continue
				}
				found := false
				a.ds.eachClass(name, func(class, selector string) {
					found = true
					nodes := a.css(css)
					if selector != "&" {
						nodes = []*node{a.ds.rule(selector, nodes...)}
					}
					others, _ := classes.get(class)
					classes.set(class, append(others, nodes...))
				})
				if !found {
					throwToPlugin("`addUtilities({ '%s' : … })` defines an invalid utility selector. Utilities must be a single class name and start with a lowercase letter, eg. `.scrollbar-none`.", name)
				}
			}
		}
	}

	for class, nodes := range classes.all() {
		// All class names in the selectors have the prefix of the theme
		if prefix := a.ds.theme.prefix; prefix != "" {
			a.ds.replaceClasses(nodes, func(class string) string { return "." + prefix + `\:` + class[1:] })
		}
		a.ds.utilities.add(class, staticUtility, utility{isComponent: isComponent, compile: func(c *candidate) []*node {
			return a.finish(cloneNodes(nodes), class, c)
		}})
	}
}

// eachClass calls found for each class name in a selector that can be a utility,
// with the selector that has `&` in its place.
func (f fixes) eachClass(name string, found func(class, selector string)) {
	ast := f.parseSelector(name)
	walk(&ast, func(n *selectorNode, _ *visit[*selectorNode]) selectorAction {
		if n.startsWith('.') && validUtilityName.MatchString(n.value[1:]) {
			class := n.value
			n.value = "&"
			found(class[1:], selectorToCSS(ast))
			n.value = class
			return selectorAction{}
		}
		if n.kind == functionSelector {
			switch n.value {
			// A class in `:nth-child(… of <selector>)` is a condition, not one
			// that is defined
			case ":not", ":nth-child", ":nth-last-child":
				return selectorAction{kind: walkSkip}
			}
		}
		return selectorAction{}
	}, nil)
}

// replaceClasses changes the class names in the selectors of all rules. They
// have their dot.
func (f fixes) replaceClasses(nodes []*node, replace func(class string) string) {
	walk(&nodes, func(n *node, _ *visit[*node]) nodeAction {
		if n.kind == ruleNode {
			ast := f.parseSelector(n.selector)
			walk(&ast, func(n *selectorNode, _ *visit[*selectorNode]) selectorAction {
				if n.startsWith('.') {
					n.value = replace(n.value)
				}
				return selectorAction{}
			}, nil)
			n.selector = selectorToCSS(ast)
		}
		return nodeAction{}
	}, nil)
}

// finish completes what a utility makes: where its selectors have the name of
// the utility they get that of the class.
func (a *pluginAPI) finish(nodes []*node, name string, c *candidate) []*node {
	a.ds.replaceClasses(nodes, func(class string) string {
		if class == "."+name {
			return "." + escape(c.raw)
		}
		return class
	})
	if a.ds.applying++; a.ds.applying > 100 {
		throw("Maximum call stack size exceeded: the utility `%s` applies itself", c.raw)
	}
	defer func() { a.ds.applying-- }()
	if a.ds.substituteApply(&nodes, nil) {
		*a.features |= usesApply
	}
	if nodes == nil {
		nodes = []*node{} // the class is known, but there is nothing in it
	}
	return nodes
}

// pluginOptions are those of matchUtilities() or matchVariant(). A plugin can change them later:
// Tailwind looks at them for each class.
type pluginOptions struct {
	from    any
	budget  *budget
	letters map[string]any // what budget.letters returned for a text
}

func (a *pluginAPI) options(from any) *pluginOptions {
	return &pluginOptions{from: from, budget: a.ds.budget, letters: map[string]any{}}
}

func (o *pluginOptions) get(key string) any { v, _ := own(o.from, key); return orNil(v) }

// values returns an option that has values by their names.
func (o *pluginOptions) values(key string) any {
	v := o.get(key)
	s, isText := v.(string)
	if !isText {
		return v
	}
	if o.letters[s] == nil {
		o.letters[s] = o.budget.letters(s)
	}
	return o.letters[s]
}

func (a *pluginAPI) matchUtilities(utilities, from any, isComponent bool) {
	options := a.options(from)
	types := []string{"any"}
	switch t := options.get("type").(type) {
	case string:
		if t != "" {
			types = []string{t}
		}
	case []any:
		types = make([]string, len(t))
		for i, name := range t {
			types[i] = jsString(name)
		}
	default:
		if truthy(t) { // not a name, so no arbitrary value is of this type
			types = []string{jsString(t)}
		}
	}
	for name, f := range entries(a.ds.budget.letters(utilities)) {
		if !validUtilityName.MatchString(name) {
			throwToPlugin("`matchUtilities({ '%s' : … })` defines an invalid utility name. Utilities should be alphanumeric and start with a lowercase letter, eg. `scrollbar`.", name)
		}
		m := matchedUtility{types, options, a.ds.fixes}
		add := func(prefix string) {
			a.ds.utilities.add(prefix+name, functionalUtility, utility{types: types, isOwn: true, isComponent: isComponent, compile: func(c *candidate) []*node {
				value, modifier, ok := m.resolve(c)
				switch {
				case !ok && c.value != nil && c.value.arbitrary && value != nil && len(types) > 0:
					return nothing // with an empty list of types, the next utility gets to try it
				case !ok:
					return nil
				case prefix != "":
					value = "calc(" + jsString(value) + " * -1)"
				}
				return a.finish(a.css(call(f, value, tailwind.NewObj("modifier", modifier))), name, c)
			}})
		}
		negative := truthy(options.get("supportsNegativeValues"))
		if negative {
			add("-")
		}
		add("")
		a.ds.utilities.suggest(name, func() []suggestion {
			var all []suggestion
			var modifiers []string // none for `any`
			if values, ok := options.get("modifiers").(*tailwind.Obj); ok {
				for name := range entries(values) {
					modifiers = append(modifiers, name)
				}
			}
			for value := range entries(options.values("values")) {
				switch value {
				case "__BARE_VALUE__", cssValues:
				case "DEFAULT":
					all = append(all, suggestion{"", negative, modifiers})
				default:
					all = append(all, suggestion{value, negative, modifiers})
				}
			}
			return all
		})
	}
}

// matchedUtility is how matchUtilities() reads the values of class names.
type matchedUtility struct {
	types   []string
	options *pluginOptions
	fixes
}

// resolve returns the value and the modifier for a class name. A value that is
// returned with ok false is one with a modifier that is not valid.
func (m *matchedUtility) resolve(c *candidate) (value, modifier any, ok bool) {
	// The type of the value has to be one of those that the utility takes
	if v := c.value; v != nil && v.arbitrary && len(m.types) > 0 && !slices.Contains(m.types, "any") {
		if v.dataType != "" {
			if !slices.Contains(m.types, v.dataType) {
				return nil, nil, false
			}
		} else if m.inferDataType(v.value, m.types...) == "" {
			return nil, nil, false
		}
	}

	isColor := slices.Contains(m.types, "color")
	ignoreModifier := false
	values := m.options.values("values")
	switch v := c.value; {
	case v == nil:
		value, _ = valueOf(values, "DEFAULT", isColor)
		value = orNull(value)
	case v.arbitrary:
		value = v.value
	default:
		if v.fraction != "" {
			value, ignoreModifier = valueOf(values, v.fraction, isColor)
		}
		if !ignoreModifier {
			if value, ok = valueOf(values, v.value, isColor); ok {
				break
			}
			bare, _ := own(values, "__BARE_VALUE__")
			if !truthy(bare) {
				return nil, nil, false
			}
			fraction := any(tailwind.Null{})
			if v.fraction != "" {
				fraction = v.fraction
			}
			value = orNull(call(bare, tailwind.NewObj("kind", "named", "value", v.value, "fraction", fraction)))
			ignoreModifier = v.fraction != "" && strings.Contains(jsString(value), "/")
		}
	}
	if value == any(tailwind.Null{}) { // with undefined as a value, Tailwind goes on
		return nil, nil, false
	}

	modifier = tailwind.Null{}
	if c.modifier != nil {
		if m.options.get("modifiers") == "any" || c.modifier.arbitrary {
			modifier = c.modifier.value
		} else if known, ok := own(m.options.values("modifiers"), c.modifier.value); ok {
			modifier = known
		} else if n := toNumber(c.modifier.value); isColor && n == n && (n <= 100 || !m.corrected) { // #20609
			modifier = c.modifier.value + "%"
		}
		if modifier == any(tailwind.Null{}) && !ignoreModifier {
			return value, nil, false
		}
	}
	if isColor && modifier != any(tailwind.Null{}) {
		value = m.withAlpha(jsString(value), jsString(modifier))
	}
	return value, modifier, true
}

// valueOf finds a value of a utility by its name.
func valueOf(values any, name string, isColor bool) (any, bool) {
	if value, ok := own(values, name); ok {
		return value, true
	}
	// Tailwind 3 had these for all colors
	if isColor {
		switch name {
		case "inherit", "transparent":
			return name, true
		case "current":
			return "currentcolor", true
		}
	}
	return nil, false
}

// ---- variants ----

func (a *pluginAPI) addVariant(name string, variant any) {
	if !validVariantName.MatchString(name) {
		throwToPlugin("`addVariant('%s')` defines an invalid variant name. Variants should only contain alphanumeric, dashes, or underscore characters and start with a lowercase letter or number.", name)
	}
	if css, ok := variant.(*tailwind.Obj); ok {
		if !hasMerge(css) {
			a.ds.variants.fromAST(name, a.css(css), a.ds)
		}
		return
	}
	switch variant.(type) {
	case string, []any, tailwind.Null:
	default: // Tailwind 4 has no functions as variants, and says nothing
		return
	}
	selectors := variantSelectors(variant)
	if slices.ContainsFunc(selectors, isMerge) {
		return
	}
	for i, selector := range selectors {
		selectors[i] = a.ds.atRuleName(selector)
	}
	a.ds.variants.static(name, compoundsForSelectors(selectors), func(n *node) {
		n.nodes = a.variantNodes(selectors, n.nodes)
	})
}

// isMerge reports whether a selector is one of Tailwind 3 for `group-*` and
// `peer-*`. Those variants work without it now.
func isMerge(selector string) bool { return strings.Contains(selector, ":merge(") }

func hasMerge(css any) bool {
	if _, ok := css.(string); ok {
		return false
	}
	for key, value := range entries(css) {
		if isMerge(key) || hasMerge(value) {
			return true
		}
	}
	return false
}

// variantSelectors reads what a plugin gives for a variant: a selector, or a
// list of them.
func variantSelectors(v any) []string {
	if s, ok := v.(string); ok {
		return []string{s}
	}
	list, ok := v.([]any)
	if !ok {
		throw("A plugin defines a variant with something that is not a selector: %s", jsString(v))
	}
	selectors := make([]string, len(list))
	for i, v := range list {
		if selectors[i], ok = v.(string); !ok {
			throw("A plugin defines a variant with something that is not a selector: %s", jsString(v))
		}
	}
	return selectors
}

// variantNodes puts nodes inside the rules of a variant.
func (a *pluginAPI) variantNodes(selectors []string, nodes []*node) []*node {
	var out []*node
	for _, selector := range selectors {
		if strings.HasSuffix(trim(selector), "}") {
			body := a.ds.parseCSS(strings.Replace(selector, "}", "{@slot}}", 1))
			if strings.Contains(selector, "@scope") {
				a.ds.substituteSlots(&body, []*node{context(contextValues{source: "user"}, shared(nodes)...)})
				body = []*node{context(contextValues{source: "variant"}, body...)}
			} else {
				a.ds.substituteSlots(&body, nodes)
			}
			out = append(out, body...)
			continue
		}
		n := a.ds.rule(selector, shared(nodes)...)
		if n.kind == atRuleNode && n.name == "@scope" {
			n.nodes = []*node{context(contextValues{source: "user"}, n.nodes...)}
			n = context(contextValues{source: "variant"}, n)
		}
		out = append(out, n)
	}
	return out
}

func (a *pluginAPI) matchVariant(name string, f, from any) {
	apply := func(n *node, value any, m *modifier) bool {
		n.nodes = a.variantNodes(variantSelectors(call(f, value, variantExtra(m))), n.nodes)
		return true
	}
	if isMergeVariant(f) {
		return
	}

	options := a.options(from)
	namesNow := func() (names []string) {
		for name := range entries(options.values("values")) {
			names = append(names, name)
		}
		return names
	}
	names := namesNow()

	// value is what a variant is sorted by
	value := func(v *variant) (name string, value any) {
		name = "DEFAULT"
		if v.value != nil {
			name = v.value.value
		}
		if value, _ = own(options.values("values"), name); isNullish(value) {
			value = name
		}
		return name, value
	}
	compare := func(a, z *variant) int {
		if a.kind != functionalVariant || z.kind != functionalVariant {
			return 0
		}
		aName, aValue := value(a)
		zName, zValue := value(z)
		if sort, ok := options.get("sort").(tailwind.JSFunc); ok {
			extra := func(value any, m *modifier) *tailwind.Obj {
				o := variantExtra(m)
				o.Set("value", value)
				return o
			}
			result := call(sort, extra(aValue, a.modifier), extra(zValue, z.modifier))
			order, isNumber := number(result)
			if !isNumber {
				order = anyNumber(result)
			}
			switch {
			case order < 0:
				return -1
			case order > 0:
				return 1
			case order == 0 && isNumber:
				return 0
			}
			return notComparable
		}
		// Values that are not in the list come last
		position := func(name string) int {
			if i := slices.Index(names, name); i >= 0 {
				return i
			}
			return len(names)
		}
		if order := position(aName) - position(zName); order != 0 {
			return order
		}
		if isLess(aValue, zValue) {
			return -1
		}
		return 1
	}

	a.ds.variants.group(compare, func() {
		a.ds.variants.functional(name, compoundsStyleRules, func(n *node, v *variant) bool {
			if v.value == nil {
				if given, _ := options.get("values").(string); given != "" {
					throw("Cannot use 'in' operator to search for 'DEFAULT' in %s", given)
				}
				value, ok := own(options.values("values"), "DEFAULT")
				return ok && apply(n, value, v.modifier)
			}
			if v.value.arbitrary {
				return apply(n, v.value.value, v.modifier)
			}
			value, _ := own(options.values("values"), v.value.value)
			_, ok := value.(string)
			return ok && apply(n, value, v.modifier)
		})
	})
	a.ds.variants.suggested[name] = func() []string {
		return slices.DeleteFunc(namesNow(), func(name string) bool { return name == "DEFAULT" })
	}
}

func variantExtra(m *modifier) *tailwind.Obj {
	if m == nil {
		return tailwind.NewObj("modifier", tailwind.Null{})
	}
	return tailwind.NewObj("modifier", m.value)
}

// isMergeVariant finds out whether the function of a variant makes selectors of
// Tailwind 3, by calling it.
func isMergeVariant(f any) (merge bool) {
	defer func() { _ = recover() }() // the value may not be one that it takes
	return slices.ContainsFunc(variantSelectors(call(f, "a", variantExtra(nil))), isMerge)
}

// isLess is `a < z`.
func isLess(a, z any) bool {
	aText, aIsText := a.(string)
	zText, zIsText := z.(string)
	if aIsText && zIsText {
		return compareUnits(aText, zText) < 0
	}
	return toNumber(jsString(a)) < toNumber(jsString(z))
}

// ---- CSS in JavaScript ----

// css returns the nodes for what a plugin adds.
func (a *pluginAPI) css(rules any) []*node {
	nodes := a.ds.cssInJS(a.ds.budget, rules)
	a.ds.budget.spendTree(nodes)
	return nodes
}

var upperLetter = lazyregexp.New(`[A-Z]`)

// propertyName is the name that CSS has for a property such as `backgroundColor`.
func propertyName(name string) string {
	if strings.HasPrefix(name, "--") {
		return name
	}
	return strings.ToLower(upperLetter.ReplaceAllString(name, "-$0"))
}

// cssInJS is objectToAst: the nodes for `{ '.btn': { color: 'red' } }`.
func (f fixes) cssInJS(b *budget, rules any) []*node {
	list, ok := rules.([]any)
	if !ok {
		list = []any{rules}
	}
	nodes := []*node{}
	for _, rules := range list {
		if isNullish(rules) {
			throw("Cannot convert undefined or null to object")
		}
		for name, value := range entries(b.letters(rules)) {
			switch value := value.(type) {
			case nil, tailwind.Null:
			case []any:
				for _, item := range value {
					if s, ok := item.(string); ok {
						property := name
						if f.corrected {
							property = propertyName(name) // #20830
						}
						nodes = append(nodes, decl(property, s))
					} else {
						nodes = append(nodes, f.rule(name, f.cssInJS(b, item)...))
					}
				}
			case *tailwind.Obj:
				nodes = append(nodes, f.rule(name, f.cssInJS(b, value)...))
			default:
				if value == false {
					continue
				}
				if value == "@slot" && !strings.HasPrefix(name, "--") {
					nodes = append(nodes, f.rule(name, atRule("@slot", "")))
					continue
				}
				nodes = append(nodes, decl(propertyName(name), jsString(value)))
			}
		}
	}
	return nodes
}
