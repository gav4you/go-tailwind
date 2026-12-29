package tailwind4

import (
	"encoding/json"
	"slices"
)

// Port of the parts of design-system.ts, sort.ts and intellisense.ts that other programs
// call: plugins for ESLint and Prettier, editors, and those that make CSS by themselves.
// In JavaScript they get objects, so the types here have the same fields as those.

// Features has a bit for each thing of Tailwind that the stylesheet uses, with the same
// numbers as `Features` in the npm package.
func (c *Compiler) Features() int { return int(c.features) }

// ClassOrder returns for each class name its place in the order that Tailwind recommends,
// or -1 for one that is not Tailwind's. It is getClassOrder.
func (c *Compiler) ClassOrder(classes []string) (order []int, err error) {
	defer catch(&err)
	position := map[string]int{}
	for _, r := range c.ds.compileCandidates(classes, true, func(string) {}) {
		if _, ok := position[r.class]; !ok {
			position[r.class] = len(position)
		}
	}
	order = make([]int, len(classes))
	for i, class := range classes {
		if at, ok := position[class]; ok {
			order[i] = at
		} else {
			order[i] = -1
		}
	}
	return order, nil
}

// ClassCSS returns the rules for each class name by itself, or "" for one that is not
// Tailwind's. It is candidatesToCss.
func (c *Compiler) ClassCSS(classes []string) (css []string, err error) {
	defer catch(&err)
	css = make([]string, len(classes))
	for i, class := range classes {
		valid := true
		var nodes []*node
		for _, r := range c.ds.compileCandidates([]string{class}, true, func(string) { valid = false }) {
			nodes = append(nodes, r.node)
		}
		if valid {
			css[i] = toCSS(c.ds.optimizeAST(nodes, 0, &budget{max: 2 * c.ds.budget.max}))
		}
	}
	return css, nil
}

// ThemeValue returns the value of a variable of the theme, such as `--color-red-500` or
// `--color-red-500 / 50%`, or of a path like `colors.red.500`. If a variable isn't inline it is `var(…)`, unless the theme says
// otherwise. It is resolveThemeValue.
func (c *Compiler) ThemeValue(path string, inline bool) (value string, ok bool, err error) {
	defer catch(&err)
	var options themeOptions
	if inline {
		options = themeInline
	}
	value, ok = c.ds.resolveThemeValue(path, options)
	return value, ok, nil
}

// ThemeEntry is a variable of the theme.
type ThemeEntry struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	Options int    `json:"options"` // the same bits as `ThemeOptions`
}

// Theme returns the variables of the theme.
func (c *Compiler) Theme() []ThemeEntry {
	var all []ThemeEntry
	for name, v := range c.ds.theme.values.all() {
		all = append(all, ThemeEntry{name, v.value, int(v.options)})
	}
	return all
}

// Keyframes returns the `@keyframes` of the theme, as objects for JavaScript.
func (c *Compiler) Keyframes() []map[string]any { return nodeObjects(c.ds.theme.keyframes) }

// ThemeNames returns the names in some namespaces of the theme, such as `red-500` in
// `--color`. It is keysInNamespaces.
func (c *Compiler) ThemeNames(namespaces []string) []string {
	names := []string{}
	for _, namespace := range namespaces {
		names = append(names, c.ds.theme.keys(namespace)...)
	}
	return names
}

// ThemeNamespace returns the names in a namespace with their values. The name of a value that
// the namespace has itself is nil. It is namespace.
func (c *Compiler) ThemeNamespace(namespace string) [][2]any {
	list := [][2]any{}
	for name, value := range c.ds.theme.namespace(namespace) {
		if name == itself {
			list = append(list, [2]any{nil, value})
		} else {
			list = append(list, [2]any{name, value})
		}
	}
	return list
}

// ResolvedTheme is what a class name gets from the theme.
type ResolvedTheme struct {
	CSS    string            `json:"css"`   // `var(--color-red-500)`, or the value if it is inline
	Value  string            `json:"value"` // the value itself
	Nested map[string]string `json:"nested"`
}

// ResolveTheme finds a name in the first of the namespaces that has it, or without a name the
// first of them that is a variable. nested are the ends of variables that belong to it, such as
// `--line-height`. It is resolveWith.
func (c *Compiler) ResolveTheme(name *string, namespaces []string, inline bool, nested []string) *ResolvedTheme {
	t := c.ds.theme
	key, v := t.findKey(namespaces)
	if name != nil {
		key, v = t.findValue(*name, namespaces)
	}
	if v == nil {
		return nil
	}
	var options themeOptions
	if inline {
		options = themeInline
	}
	r := &ResolvedTheme{Value: v.value, Nested: map[string]string{}}
	r.CSS, _ = t.print(key, v, options)
	for _, end := range nested {
		if css, ok := t.resolveKey(0, key+end); ok {
			r.Nested[end] = css
		}
	}
	return r
}

// ClassEntry is a class name to offer, with the modifiers that it takes.
type ClassEntry struct {
	Name      string
	Modifiers []string
}

// ClassEntries is ClassList with the modifiers, as `50` in `bg-red-500/50`. It is getClassList.
func (c *Compiler) ClassEntries() []ClassEntry {
	classes := c.suggestedClasses()
	entries := make([]ClassEntry, len(classes))
	for i, class := range classes {
		entries[i] = ClassEntry{class.name, class.modifiers}
	}
	return entries
}

// VariantEntry is a variant with the values to offer for it.
type VariantEntry struct {
	Name        string   `json:"name"`
	IsArbitrary bool     `json:"isArbitrary"` // it takes a value in brackets
	Values      []string `json:"values"`
	HasDash     bool     `json:"hasDash"` // there is a dash between the name and a value
}

// VariantEntries returns the variants. It is getVariants, where each one has the function
// selectors too, which is VariantSelectors.
func (c *Compiler) VariantEntries() []VariantEntry {
	vs := c.ds.variants
	var all []VariantEntry
	for _, name := range vs.names {
		if vs.get(name).kind == arbitraryVariant {
			continue
		}
		all = append(all, VariantEntry{
			Name:        name,
			IsArbitrary: vs.get(name).kind != staticVariant,
			Values:      append([]string{}, vs.suggestedValues(name)...),
			HasDash:     name != "@",
		})
	}
	return all
}

// VariantSelectors returns the selectors and conditions that a variant puts around a rule,
// as in `@media (hover: hover) { &:hover }`. It returns none if the variant can't have
// this value or modifier. Both can be "".
func (c *Compiler) VariantSelectors(name, value, modifier string) (selectors []string, err error) {
	defer catch(&err)
	if value != "" && name != "@" {
		name += "-"
	}
	name += value
	if modifier != "" {
		name += "/" + modifier
	}
	v := c.ds.parseVariant(name)
	if v == nil {
		return nil, nil
	}
	n := styleRule(".__placeholder__")
	if !c.ds.variants.applyVariant(n, v, 0) {
		return nil, nil
	}
	var visit func(nodes, path []*node)
	visit = func(nodes, path []*node) {
		for _, n := range nodes {
			if n.kind != ruleNode && n.kind != atRuleNode {
				continue
			}
			path := append(slices.Clip(path), n)
			if len(n.nodes) > 0 {
				visit(n.nodes, path)
				continue
			}
			selectors = append(selectors, nestedSelector(path))
		}
	}
	visit(n.nodes, nil)
	return selectors, nil
}

// nestedSelector writes the rules around a place as one selector, conditions first.
func nestedSelector(path []*node) string {
	var conditions, rules []string
	for _, n := range path {
		switch {
		case n.kind == atRuleNode:
			conditions = append(conditions, n.name+" "+n.params)
		case n.selector != "&":
			rules = append(rules, n.selector)
		}
	}
	selector := ""
	for _, part := range slices.Backward(append(conditions, rules...)) {
		if selector != "" {
			part += " { " + selector + " }"
		}
		selector = part
	}
	return selector
}

// object is an object for JavaScript.
type object = map[string]any

// ParseClass returns the ways to read a class name, as objects for JavaScript with the
// fields of `Candidate`. It is parseCandidate.
func (c *Compiler) ParseClass(class string) (candidates []map[string]any, err error) {
	defer catch(&err)
	for _, candidate := range c.ds.parse(class) {
		candidates = append(candidates, candidateObject(candidate))
	}
	return candidates, nil
}

// ParseVariant returns the object for a variant, or nil if there is no such variant. It is
// parseVariant.
func (c *Compiler) ParseVariant(name string) (variant map[string]any, err error) {
	defer catch(&err)
	if v := c.ds.parseVariant(name); v != nil {
		variant = variantObject(v)
	}
	return variant, nil
}

// OrderedVariant is a variant and its place in the order of variants. Those that count as
// equal for the order of rules have the same place.
type OrderedVariant struct {
	Variant map[string]any `json:"variant"`
	Order   int            `json:"order"`
}

// VariantOrder returns all variants that were parsed so far. It is getVariantOrder.
func (c *Compiler) VariantOrder() (variants []OrderedVariant, err error) {
	defer catch(&err)
	for v, order := range c.ds.variantOrder() {
		variants = append(variants, OrderedVariant{variantObject(v), order})
	}
	slices.SortFunc(variants, func(a, b OrderedVariant) int { return a.Order - b.Order })
	return variants, nil
}

// PrintClass writes a candidate as a class name. It is printCandidate, with the object as JSON.
func (c *Compiler) PrintClass(candidate []byte) (class string, err error) {
	defer catch(&err)
	read, err := readCandidate(candidate)
	if err != nil {
		return "", err
	}
	return c.ds.printCandidate(read), nil
}

// PrintVariant writes a variant as it is in a class name. It is printVariant, with the
// object as JSON.
func (c *Compiler) PrintVariant(variant []byte) (name string, err error) {
	defer catch(&err)
	var v jsonVariant
	if err := json.Unmarshal(variant, &v); err != nil {
		return "", err
	}
	return printVariant(v.variant()), nil
}

// ClassTree is ClassCSS with the rules as objects for JavaScript. It is candidatesToAst.
func (c *Compiler) ClassTree(classes []string) (trees [][]map[string]any, err error) {
	defer catch(&err)
	for _, class := range classes {
		valid := true
		var nodes []*node
		for _, r := range c.ds.compileCandidates([]string{class}, true, func(string) { valid = false }) {
			nodes = append(nodes, r.node)
		}
		if !valid {
			nodes = nil
		}
		trees = append(trees, nodeObjects(c.ds.optimizeAST(nodes, 0, &budget{max: 2 * c.ds.budget.max})))
	}
	return trees, nil
}

// CompileNodes is Compile for a stylesheet that is a list of objects for JavaScript, as
// JSON. It is compileAst.
func CompileNodes(nodes []byte, o Options) (c *Compiler, err error) {
	defer catch(&err)
	var read []jsonNode
	if err := json.Unmarshal(nodes, &read); err != nil {
		return nil, err
	}
	return o.compile(func() []*node { return nodesOf(read) }, string(nodes)), nil
}

// Nodes returns what Build returned last as objects for JavaScript. There are none if the
// Compiler [Compiler.IsEmpty].
func (c *Compiler) Nodes() []map[string]any { return nodeObjects(c.tree) }

// RebaseURLs changes the relative addresses in url(…) and image-set(…) of a value, which
// start from one folder, so that they start from another.
func RebaseURLs(value, from, to string) string {
	return rebaseValue(value, func(url string) string { return rebase(url, from, to) })
}

// jsonNode is a node of a stylesheet, as Tailwind has it.
type jsonNode struct {
	Kind, Selector, Name, Params, Property string
	Value                                  *string
	Important                              bool
	Nodes                                  []jsonNode
}

func nodesOf(nodes []jsonNode) []*node {
	var tree []*node
	for _, n := range nodes {
		switch n.Kind {
		case "rule":
			tree = append(tree, styleRule(n.Selector, nodesOf(n.Nodes)...))
		case "at-rule":
			tree = append(tree, atRule(n.Name, n.Params, nodesOf(n.Nodes)...))
		case "declaration":
			if n.Value != nil {
				made := decl(n.Property, *n.Value)
				made.important = n.Important
				tree = append(tree, made)
			}
		case "comment":
			if n.Value != nil {
				tree = append(tree, comment(*n.Value))
			}
		default:
			throw("There is no `%s` in a stylesheet", n.Kind)
		}
	}
	return tree
}

// CompiledRule is a rule for a candidate, with what its place in the stylesheet depends on.
type CompiledRule struct {
	Node         map[string]any `json:"node"`
	PropertySort struct {
		Order []int `json:"order"`
		Count int   `json:"count"`
	} `json:"propertySort"`
}

// CompileCandidate returns the rules for a candidate, which is an object as JSON. It is
// compileAstNodes.
func (c *Compiler) CompileCandidate(candidate []byte, respectImportant bool) (rules []CompiledRule, err error) {
	defer catch(&err)
	read, err := readCandidate(candidate)
	if err != nil {
		return nil, err
	}
	for _, r := range c.ds.compile(read, respectImportant) {
		rule := CompiledRule{Node: nodeObjects([]*node{r.node})[0]}
		rule.PropertySort.Order, rule.PropertySort.Count = append([]int{}, r.properties...), r.count
		rules = append(rules, rule)
	}
	return rules, nil
}

var (
	candidateKinds = []string{arbitraryCandidate: "arbitrary", staticCandidate: "static", functionalCandidate: "functional"}
	variantKinds   = []string{arbitraryVariant: "arbitrary", staticVariant: "static", functionalVariant: "functional", compoundVariant: "compound"}
)

func candidateObject(c *candidate) object {
	variants := make([]object, len(c.variants))
	for i, v := range c.variants {
		variants[i] = variantObject(v)
	}
	o := object{"kind": candidateKinds[c.kind], "variants": variants, "important": c.important, "raw": c.raw}
	switch c.kind {
	case staticCandidate:
		o["root"] = c.root
	case arbitraryCandidate:
		o["property"], o["value"], o["modifier"] = c.property, c.arbitrary, modifierObject(c.modifier)
	case functionalCandidate:
		o["root"], o["value"], o["modifier"] = c.root, nil, modifierObject(c.modifier)
		switch v := c.value; {
		case v == nil:
		case v.arbitrary:
			o["value"] = object{"kind": "arbitrary", "dataType": nullIfEmpty(v.dataType), "value": v.value}
		default:
			o["value"] = object{"kind": "named", "value": v.value, "fraction": nullIfEmpty(v.fraction)}
		}
	}
	return o
}

func variantObject(v *variant) object {
	o := object{"kind": variantKinds[v.kind]}
	if v.kind != arbitraryVariant {
		o["root"] = v.root
	}
	switch v.kind {
	case arbitraryVariant:
		o["selector"], o["relative"] = v.selector, v.relative
	case functionalVariant:
		o["value"], o["modifier"] = nil, modifierObject(v.modifier)
		if v.value != nil {
			o["value"] = partObject(v.value.arbitrary, v.value.value)
		}
	case compoundVariant:
		o["modifier"], o["variant"] = modifierObject(v.modifier), variantObject(v.variant)
	}
	return o
}

func modifierObject(m *modifier) any {
	if m == nil {
		return nil
	}
	return partObject(m.arbitrary, m.value)
}

func partObject(arbitrary bool, value string) object {
	if arbitrary {
		return object{"kind": "arbitrary", "value": value}
	}
	return object{"kind": "named", "value": value}
}

func nullIfEmpty(text string) any {
	if text == "" {
		return nil
	}
	return text
}

// nodeObjects returns nodes as the objects that Tailwind has for them.
func nodeObjects(nodes []*node) []object {
	list := make([]object, len(nodes))
	for i, n := range nodes {
		o := object{}
		switch n.kind {
		case ruleNode:
			o["kind"], o["selector"], o["nodes"] = "rule", n.selector, nodeObjects(n.nodes)
		case atRuleNode:
			o["kind"], o["name"], o["params"], o["nodes"] = "at-rule", n.name, n.params, nodeObjects(n.nodes)
		case declarationNode:
			o["kind"], o["property"], o["value"], o["important"] = "declaration", n.property, n.value, n.important
		case commentNode:
			o["kind"], o["value"] = "comment", n.value
		case atRootNode:
			o["kind"], o["nodes"] = "at-root", nodeObjects(n.nodes)
		default:
			o["kind"], o["context"], o["nodes"] = "context", object{}, nodeObjects(n.nodes)
		}
		list[i] = o
	}
	return list
}

// jsonPart is a value or a modifier.
type jsonPart struct{ Kind, Value, DataType, Fraction string }

type jsonVariant struct {
	Kind, Root, Selector string
	Relative             bool
	Value, Modifier      *jsonPart
	Variant              *jsonVariant
}

func (p *jsonPart) modifier() *modifier {
	if p == nil {
		return nil
	}
	return &modifier{p.Kind == "arbitrary", p.Value}
}

func (v *jsonVariant) variant() *variant {
	if v == nil {
		throw("There is a variant missing")
	}
	out := &variant{root: v.Root, selector: v.Selector, relative: v.Relative, modifier: v.Modifier.modifier()}
	out.kind = variantKind(max(0, slices.Index(variantKinds, v.Kind)))
	if v.Value != nil {
		out.value = &variantValue{v.Value.Kind == "arbitrary", v.Value.Value}
	}
	if out.kind == compoundVariant {
		out.variant = v.Variant.variant()
	}
	return out
}

func readCandidate(text []byte) (*candidate, error) {
	var o struct {
		Kind, Root, Property, Raw string
		Value                     json.RawMessage
		Modifier                  *jsonPart
		Variants                  []*jsonVariant
		Important                 bool
	}
	if err := json.Unmarshal(text, &o); err != nil {
		return nil, err
	}
	c := &candidate{root: o.Root, property: o.Property, raw: o.Raw, important: o.Important, modifier: o.Modifier.modifier()}
	c.kind = candidateKind(max(0, slices.Index(candidateKinds, o.Kind)))
	for _, v := range o.Variants {
		c.variants = append(c.variants, v.variant())
	}
	switch c.kind {
	case arbitraryCandidate:
		return c, json.Unmarshal(o.Value, &c.arbitrary)
	case functionalCandidate:
		var value *jsonPart
		if len(o.Value) > 0 {
			if err := json.Unmarshal(o.Value, &value); err != nil {
				return nil, err
			}
		}
		if value != nil {
			c.value = &candidateValue{value.Kind == "arbitrary", value.Value, value.DataType, value.Fraction}
		}
	}
	return c, nil
}
