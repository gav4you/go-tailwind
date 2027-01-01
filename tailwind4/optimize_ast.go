package tailwind4

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of optimizeAst in ast.ts: the last changes to the tree before it is
// printed. Theme variables and keyframes that are not used are removed, and
// browsers that do not know `@property` or `color-mix()` get fallbacks.

type polyfills uint8

const (
	atPropertyPolyfill polyfills = 1 << iota
	colorMixPolyfill
	forShadowRoot // the first one is for all browsers

	// withoutTracking is for CSS that is only shown: the variables of the theme in it do
	// not count as used.
	withoutTracking
)

// declarationsIn are declarations by the list that holds them, in the order
// they were found.
type declarationsIn = orderedMap[*[]*node, []*node]

func addDeclaration(m *declarationsIn, list *[]*node, n *node) {
	known, _ := m.get(list)
	m.set(list, append(known, n))
}

type optimizer struct {
	ds        *designSystem
	utilities *node
	polyfills polyfills
	budget    *budget

	atRoots        []*node
	seenProperties map[string]bool // names of `@property`
	themeVariables declarationsIn
	colorMixes     declarationsIn

	themeKeyframes []*node // those defined in `@theme`, which may not be used
	usedKeyframes  map[string]bool

	// The variables that use a variable, by its name
	dependents map[string]*orderedMap[string, struct{}]

	// Fallbacks for `@property`: of those that are inherited, and the others
	inherited, notInherited []*node
}

// optimizeAST returns another tree. utilities is the place for them, or nil.
func (ds *designSystem) optimizeAST(ast []*node, utilities *node, p polyfills, b *budget) []*node {
	o := optimizer{
		ds:             ds,
		utilities:      utilities,
		polyfills:      p,
		budget:         b,
		seenProperties: map[string]bool{},
		usedKeyframes:  map[string]bool{},
		dependents:     map[string]*orderedMap[string, struct{}]{},
	}
	root := atRoot()
	for _, n := range ast {
		o.transform(n, &root.nodes, contextValues{}, 0)
	}
	o.removeUnusedVariables(root)
	o.removeUnusedKeyframes()

	// A new list: declarations outside any rule get no fallbacks
	root = atRoot(slices.Concat(root.nodes, o.atRoots)...)
	for list, declarations := range o.colorMixes.all() {
		// A variant with two `@slot` puts the same declaration in the list twice.
		// Tailwind makes the fallback for the first one only.
		done := map[*node]bool{}
		for _, n := range declarations {
			if !done[n] {
				done[n] = true
				o.addColorMixFallback(list, n)
			}
		}
	}
	o.addPropertyFallbacks(root)
	return ds.flattenNesting(root.nodes, b)
}

// transform adds what is left of a node to the new list of its parent.
func (o *optimizer) transform(n *node, parent *[]*node, context contextValues, depth int) {
	o.budget.spend(n.size())

	// The children of a node, in a copy of it
	transformed := func(context contextValues, depth int) *node {
		c := *n
		c.nodes = nil
		for _, child := range n.nodes {
			o.transform(child, &c.nodes, context, depth)
		}
		return &c
	}

	switch n.kind {
	case declarationNode:
		o.transformDeclaration(n, parent, context)

	case commentNode:
		*parent = append(*parent, n)

	case ruleNode:
		if c := transformed(context, depth+1); len(c.nodes) > 0 {
			*parent = append(*parent, c)
		}

	case atRuleNode:
		if n.name == "@property" && depth == 0 {
			if o.seenProperties[n.params] {
				return
			}
			o.seenProperties[n.params] = true
			o.collectPropertyFallback(n)
			*parent = append(*parent, transformed(context, depth+1))
			return
		}

		if n.name == "@keyframes" {
			context.keyframes = true
		} else if n.name == "@supports" && strings.Contains(n.params, "color-mix(") {
			context.supportsColorMix = true
		}
		c := transformed(context, depth+1)
		if n.name == "@keyframes" && context.theme {
			o.themeKeyframes = append(o.themeKeyframes, c)
		}
		switch n.name {
		case "@layer", "@charset", "@custom-media", "@namespace", "@import", "@apply":
		default:
			if len(c.nodes) == 0 {
				return
			}
		}
		*parent = append(*parent, c)

	case atRootNode:
		for _, child := range n.nodes {
			o.transform(child, &o.atRoots, context, 0)
		}

	case contextNode:
		context = context.with(*n.context)
		switch {
		case n.context.reference:
		case n.context.source != "":
			// flattenNesting needs to know where the variants are
			if c := transformed(context, depth); len(c.nodes) > 0 {
				*parent = append(*parent, c)
			}
		default:
			before := len(*parent)
			for _, child := range n.nodes {
				o.transform(child, parent, context, depth)
			}
			if n == o.utilities && len(*parent) > before {
				*parent = append(*parent, endOfUtilities)
			}
		}
	}
}

func (o *optimizer) transformDeclaration(n *node, parent *[]*node, context contextValues) {
	if n.property == "--tw-sort" {
		return
	}
	isThemeVariable := context.theme && strings.HasPrefix(n.property, "--")
	if isThemeVariable {
		// `--theme(…)` can make a variable `initial`, which means that it does
		// not exist
		if n.value == "initial" {
			return
		}
		if !context.keyframes {
			addDeclaration(&o.themeVariables, parent, n)
		}
	}

	if o.ds.hasVariable(n.value) {
		// A variable that is used by one that is not used is not used either
		if isThemeVariable {
			for _, used := range o.ds.extractUsedVariables(n.value) {
				if o.dependents[used] == nil {
					o.dependents[used] = &orderedMap[string, struct{}]{}
				}
				o.dependents[used].set(n.property, struct{}{})
			}
		} else if o.polyfills&withoutTracking == 0 {
			o.ds.trackUsedVariables(n.value)
		}
	}
	if n.property == "animation" || n.property == "animation-name" && o.ds.corrected { // #20598
		o.useKeyframes(n.value)
	}
	if o.polyfills&colorMixPolyfill != 0 && !context.supportsColorMix && !context.keyframes &&
		strings.Contains(n.value, "color-mix(") {
		addDeclaration(&o.colorMixes, parent, n)
	}
	*parent = append(*parent, n)
}

// useKeyframes marks the names in the value of `animation`. The other words in
// it do no harm.
func (o *optimizer) useKeyframes(value string) {
	for _, name := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || isJSSpace(r) }) {
		o.usedKeyframes[name] = true
	}
}

// removeUnusedKeyframes removes the animations of the theme that nothing uses.
func (o *optimizer) removeUnusedKeyframes() {
	for _, keyframes := range o.themeKeyframes {
		if o.usedKeyframes[keyframes.params] {
			continue
		}
		// Empty ones are gone already. Tailwind removes the last node then.
		o.budget.spend(int64(len(o.atRoots)))
		i := slices.Index(o.atRoots, keyframes)
		if i < 0 {
			i = len(o.atRoots) - 1
		}
		if i >= 0 {
			o.atRoots = slices.Delete(o.atRoots, i, i+1)
		}
	}
}

// removeUnusedVariables removes the theme variables that nothing uses, and the
// rule that is empty without them.
func (o *optimizer) removeUnusedVariables(root *node) {
	animations := o.ds.theme.prefixKey("--animate-")
	for list, declarations := range o.themeVariables.all() {
		unused := map[*node]bool{}
		for _, n := range declarations {
			if !o.isVariableUsed(n.property) {
				unused[n] = true
			} else if strings.HasPrefix(n.property, animations) {
				o.useKeyframes(n.value)
			}
		}
		if len(unused) > 0 {
			*list = slices.DeleteFunc(*list, func(n *node) bool { return unused[n] })
			if len(*list) == 0 {
				o.removeEmptyRule(root, list)
			}
		}
	}
}

// isVariableUsed reports whether something uses a theme variable, or one of those
// that use it. One that is found in two ways counts as used, as in Tailwind.
func (o *optimizer) isVariableUsed(variable string) bool {
	seen := map[string]bool{}
	todo := []string{variable}
	for len(todo) > 0 {
		variable, todo = todo[len(todo)-1], todo[:len(todo)-1]
		if seen[variable] || o.ds.theme.options(variable)&(themeStatic|themeUsed) != 0 {
			return true
		}
		seen[variable] = true
		o.budget.spend(stepSize)
		if dependents := o.dependents[variable]; dependents != nil {
			todo = append(todo, dependents.keys()...)
		}
	}
	return false
}

// removeEmptyRule removes the rule with an empty list of children, and the
// at-rules around it. Tailwind does not look at what else is in those, so that is lost
// without the corrections: #20829. It can also be the values for variants.
func (o *optimizer) removeEmptyRule(root *node, list *[]*node) {
	var path []*node
	walk(&root.nodes, func(n *node, at *visit[*node]) nodeAction {
		o.budget.spend(stepSize)
		if n.kind == ruleNode && &n.nodes == list {
			path = append([]*node{root}, append(at.path(), n)...)
			return nodeAction{kind: walkStop}
		}
		return nodeAction{}
	}, nil)
	for len(path) > 1 {
		n, parent := path[len(path)-1], path[len(path)-2]
		path = path[:len(path)-1]
		if parent.kind != atRootNode && parent.kind != atRuleNode {
			return
		}
		splice(&parent.nodes, slices.Index(parent.nodes, n), 1)
		if (o.ds.corrected || len(o.ds.theme.variants) > 0) && len(parent.nodes) > 0 {
			return
		}
	}
}

// collectPropertyFallback makes the declaration that replaces a `@property` in
// a browser that does not know it.
func (o *optimizer) collectPropertyFallback(n *node) {
	if o.polyfills&atPropertyPolyfill == 0 {
		return
	}
	fallback := decl(n.params, "initial")
	fallback.src = n.src
	inherits := false
	for _, child := range n.nodes {
		if child.kind == declarationNode {
			switch child.property {
			case "initial-value":
				fallback.value = child.value
			case "inherits":
				inherits = child.value == "true"
			}
		}
	}
	if inherits {
		o.inherited = append(o.inherited, fallback)
	} else {
		o.notInherited = append(o.notInherited, fallback)
	}
}

// noPropertySupport tells the browsers without `@property` from the others, by
// features that they got at about the same time.
const noPropertySupport = "((-webkit-hyphens: none) and (not (margin-trim: block))) or ((-moz-orient: inline) and (not (color:rgb(from red r g b))))"

func (o *optimizer) addPropertyFallbacks(root *node) {
	var fallbacks []*node
	add := func(selector string, declarations []*node) {
		if len(declarations) > 0 {
			n := styleRule(selector, declarations...)
			n.src = declarations[0].src
			fallbacks = append(fallbacks, n)
		}
	}
	elements := "*, ::before, ::after, ::backdrop"
	isForShadowRoot := o.polyfills&forShadowRoot != 0
	if isForShadowRoot {
		elements = ":host, " + elements // `*` is not for the element that has the shadow root
	}
	add(":root, :host", o.inherited)
	add(elements, o.notInherited)
	if len(fallbacks) == 0 {
		return
	}
	if !isForShadowRoot {
		supports := atRule("@supports", noPropertySupport, fallbacks...)
		supports.src = fallbacks[0].src
		fallbacks = []*node{supports}
	}

	// The layer comes first, but after the imports: Lightning CSS moves those
	// otherwise
	first := slices.IndexFunc(root.nodes, func(n *node) bool {
		return n.kind != commentNode && (n.kind != atRuleNode || n.name != "@charset" && n.name != "@import")
	})
	if first < 0 {
		first = len(root.nodes)
	}
	order, layer := atRule("@layer", "properties"), atRule("@layer", "properties", fallbacks...)
	order.src, layer.src = fallbacks[0].src, fallbacks[0].src
	splice(&root.nodes, first, 0, order)
	root.nodes = append(root.nodes, layer)
}

// addColorMixFallback puts a declaration that uses `color-mix()` in a
// `@supports` rule, after one that does without when the colors are known.
func (o *optimizer) addColorMixFallback(list *[]*node, n *node) {
	o.budget.spend(int64(len(*list)))
	i := slices.Index(*list, n)
	if i < 0 {
		return
	}
	ast := o.ds.parseValue(n.value)
	mix := colorMix{comments: strings.Contains(n.value, "/*")}
	walk(&ast, func(fn *valueNode, _ *visit[*valueNode]) valueAction {
		if !fn.isFunction("color-mix") {
			return valueAction{}
		}
		return o.replaceColorMix(fn, &mix)
	}, nil)
	if !mix.needed {
		return
	}
	fallback := *n
	fallback.value = valueToCSS(ast)
	supports := atRule("@supports", "(color: color-mix(in lab, red, red))", n)
	supports.src = n.src
	splice(list, i, 1, &fallback, supports)
}

// colorMix is what replaceColorMix knows of a declaration.
type colorMix struct {
	comments bool // whether it has comments
	needed   bool // whether it needs a fallback
	steps    int  // how many parts of it were looked at
}

var cssComment = lazyregexp.New(`(?s)/\*.*?\*/`)

// replaceColorMix changes a `color-mix()` to one that Lightning CSS can
// compute, with the colors of the theme in it, or else to its first color.
func (o *optimizer) replaceColorMix(fn *valueNode, mix *colorMix) valueAction {
	// Custom properties keep their comments, and a comment can have a `,`
	if mix.comments {
		args := valueToCSS(fn.nodes)
		o.budget.spend(int64(len(args)))
		if strings.Contains(args, "/*") {
			fn.nodes = o.ds.parseValue(cssComment.ReplaceAllString(args, " "))
		}
	}
	// Without `in oklab` Lightning CSS does not compute it
	args := startOfValue(fn.nodes)
	if len(args) < 3 || !strings.EqualFold(args[:2], "in") || trimStart(args[2:]) == args[2:] {
		return valueAction{}
	}

	unknown := false // whether there are colors without a value
	walk(&fn.nodes, func(n *valueNode, _ *visit[*valueNode]) valueAction {
		// Each looks at all that is in it. When they are nested, that takes the square
		// of the depth.
		if mix.steps++; mix.steps > 1000 {
			o.budget.spend(stepSize)
		}
		if n.kind == wordValue && asciiLower(n.value) == "currentcolor" {
			unknown, mix.needed = true, true
			return valueAction{}
		}
		// Follow the variables until there is a color
		color := ""
		seen := map[string]bool{}
		for n != nil {
			if !n.isFunction("var") || len(n.nodes) == 0 || n.nodes[0].kind != wordValue {
				return valueAction{}
			}
			variable := n.nodes[0].value
			if seen[variable] {
				unknown = true
				return valueAction{}
			}
			seen[variable] = true
			mix.needed = true
			if o.ds.corrected {
				// The names in the theme have no prefix (#20606) and no escapes (#20735)
				if !strings.HasPrefix(variable, o.ds.theme.prefixKey("--")) {
					unknown = true
					return valueAction{}
				}
				variable = unescape(o.ds.theme.unprefixKey(variable))
			}
			color, _ = o.ds.theme.resolveKeyValue(variable)
			o.budget.spend(nodeSize + int64(len(color)))
			if color == "" || asciiLower(color) == "currentcolor" {
				unknown = true
				return valueAction{}
			}
			n = nil
			if strings.HasPrefix(color, "var(") {
				n = o.budget.parseValue(o.ds.fixes, color)[0]
			}
		}
		mix.comments = mix.comments || strings.Contains(color, "/*")
		return valueAction{kind: walkReplace, nodes: []*valueNode{word(color)}}
	}, nil)

	if unknown {
		comma := slices.IndexFunc(fn.nodes, func(n *valueNode) bool {
			return n.kind == separatorValue && strings.Contains(n.value, ",")
		})
		if comma < 0 || comma+1 >= len(fn.nodes) {
			return valueAction{}
		}
		return valueAction{kind: walkReplace, nodes: fn.nodes[comma+1 : comma+2]}
	}

	// The result has to be a color that older browsers know, so not `oklab()`
	if mix.needed {
		in := slices.IndexFunc(fn.nodes, func(n *valueNode) bool { return n.kind != separatorValue })
		if i := in + 2; i < len(fn.nodes) && fn.nodes[i].kind == wordValue {
			switch space := fn.nodes[i]; space.value {
			case "oklab", "oklch", "lab", "lch":
				space.value = "srgb"
			}
		}
	}
	return valueAction{}
}
