package tailwind

// Ports of expandTailwindAtRules.js (layer assembly), evaluateTailwindFunctions.js,
// resolveDefaultsAtRules.js, collapseAdjacentRules.js and collapseDuplicateDeclarations.js.

import (
	"fmt"
	"regexp"
	"strings"
)

// Build processes an input stylesheet (with @tailwind directives) using the
// given candidates and returns the CSS text as the Tailwind CLI writes it.
// Errors are the ones Tailwind throws (unknown @apply class, ...).
func Build(cfg *Config, inputCSS string, candidates []string) (string, error) {
	return BuildWith(cfg, inputCSS, candidates, Options{})
}

// Options choose the pipeline around Tailwind.
type Options struct {
	// Autoprefixer runs the autoprefixer pass after formatting, like the
	// Tailwind CLI does unless --no-autoprefixer is given. The prefixes are for
	// the browsers of the project's browserslist config, see From.
	Autoprefixer bool
	// PostCSS runs Tailwind as a PostCSS plugin (postcss([tailwindcss])),
	// as a bundler such as Next.js does with a postcss.config, instead of
	// the Tailwind CLI: no postcss-import step and no formatNodes, so the
	// output keeps the input's raws and postcss infers the rest.
	PostCSS bool
	// InlineImports runs postcss-import before Tailwind in the PostCSS
	// pipeline, like postcss([postcssImport, tailwindcss]). Without it only
	// @import "tailwindcss/base" and its siblings are read, and Warn hears of
	// other local @imports. The Tailwind CLI always inlines.
	InlineImports bool
	// From is the path of the input stylesheet. Its @imports are relative to
	// its directory, or to the working directory when From is empty. From there
	// up, Autoprefixer looks for a browserslist config: a .browserslistrc or
	// browserslist file, or that key in a package.json. From can also be the
	// directory itself, for a stylesheet that isn't in a file.
	From string
	// ReadFile, when set, is called instead of os.ReadFile for the files that
	// @imports name and for browserslist configs. It gets the absolute path of
	// each place an @import could mean, package.json files included, in order
	// until it reads one, so a caller can watch them all. fs.ErrNotExist means
	// that there is no such file; any other error stops the build.
	ReadFile func(path string) ([]byte, error)
	// Warn, when set, receives what Tailwind would warn about while it builds,
	// and problems in the CSS that do not stop the build, as
	// "file:line:column: message".
	Warn func(message string)
	// Bundled says that @imports are left for a bundler to read, so that there
	// is no warning about them.
	Bundled bool
	// Tree, when set, gets the finished stylesheet before it is printed.
	Tree func(root *Node)
}

// BuildWith is Build with CLI options.
func BuildWith(cfg *Config, inputCSS string, candidates []string, opts Options) (out string, err error) {
	ctx := &Context{cfg: cfg, opts: opts}
	return ctx.Build(inputCSS, candidates)
}

func (c *Context) warn(msg string) {
	if c.opts.Warn != nil {
		c.opts.Warn(msg)
	}
}

// warnAt is warn for something about a node of the input CSS.
func (c *Context) warnAt(n *Node, format string, a ...any) {
	c.warn(n.where() + ": " + fmt.Sprintf(format, a...))
}

// Build runs the pipeline on this context (processTailwindFeatures order).
// Up to withPlugins only the config and the options are used of it.
func (c *Context) Build(inputCSS string, candidates []string) (out string, err error) {
	defer catchBuildError(&err)
	from := c.opts.From
	if from != "" {
		from = absPath(from)
	}
	root := parseCSSFile(inputCSS, from)
	root.src.input = true
	if !c.opts.PostCSS {
		c.inlineImportsCLI(root)
	} else if c.opts.InlineImports {
		c.inlineImports(root)
	}
	removeAtConfig(root)
	c.normalizeTailwindDirectives(root)
	c.warnImports(root)
	partitionApplyRules(root)
	if c.opts.PostCSS && c.opts.InlineImports {
		// The plugin prints the sheet here to see if it changed
		// (hasContentChanged). postcss remembers the raws it infers then for
		// nodes without their own, which are those postcss-import made.
		Format(root)
	}
	c = c.withPlugins(collectLayerPlugins(root))
	c.expandTailwind(root, candidates)
	partitionApplyRules(root)
	c.expandApply(root)
	c.evaluateFunctions(root)
	c.substituteScreens(root)
	resolveDefaults(root)
	collapseAdjacentRules(root)
	collapseDuplicateDeclarations(root)
	if !c.opts.PostCSS {
		formatNodes(root)
	}
	if c.opts.Autoprefixer {
		if c.opts.PostCSS {
			fail("go-tailwind: autoprefixer is only supported in the CLI pipeline")
		}
		c.autoprefix(root)
	}
	if c.opts.Tree != nil {
		c.opts.Tree(root)
	}
	return Format(root), nil
}

// expandTailwind replaces the @tailwind directives with the generated layers
// (expandTailwindAtRules.js).
func (c *Context) expandTailwind(root *Node, candidates []string) {

	layerNodes := map[string]*Node{}
	root.WalkAtRules(func(n *Node) {
		if n.Name == "tailwind" {
			switch n.Params {
			case "base", "components", "utilities", "variants":
				layerNodes[n.Params] = n
			}
		}
	})
	if len(layerNodes) == 0 {
		return
	}

	set := map[string]bool{notOnDemand: true}
	all := []string{notOnDemand}
	for _, cd := range candidates {
		if !set[cd] {
			set[cd] = true
			all = append(all, cd)
		}
	}
	for _, s := range c.configCandidates() {
		if !set[s] {
			set[s] = true
			all = append(all, s)
		}
	}
	c.generateRules(sortCandidates(all))
	sorted := c.offs.sortRules(c.ruleCache)

	// Each layer is a Set in buildStylesheet: a rule that several candidates
	// match (`.a, .b {}`) is emitted once, where it sorts first.
	type layerRule struct {
		layer string
		node  *Node
	}
	seen := map[layerRule]bool{}
	byLayer := map[string][]*Node{}
	for _, r := range sorted {
		k := layerRule{r.sort.layer, r.node}
		if seen[k] {
			continue
		}
		seen[k] = true
		byLayer[k.layer] = append(byLayer[k.layer], k.node)
	}
	cloneAll := func(nodes []*Node, layer string, place *Node) []*Node {
		out := make([]*Node, len(nodes))
		for i, n := range nodes {
			cl := n.Clone()
			cl.takePlace(place)
			if cl.TW == nil {
				cl.TW = &nodeMeta{}
			}
			cl.TW.Layer = layer
			out[i] = cl
		}
		return out
	}
	if n := layerNodes["base"]; n != nil {
		nodes := append(append([]*Node{}, byLayer["defaults"]...), byLayer["base"]...)
		n.Parent.InsertBefore(n, cloneAll(nodes, "base", n)...)
		n.Remove()
	}
	if n := layerNodes["components"]; n != nil {
		n.Parent.InsertBefore(n, cloneAll(byLayer["components"], "components", n)...)
		n.Remove()
	}
	if n := layerNodes["utilities"]; n != nil {
		n.Parent.InsertBefore(n, cloneAll(byLayer["utilities"], "utilities", n)...)
		n.Remove()
	}
	var variantNodes []*Node
	for _, v := range byLayer["variants"] {
		pl := ""
		if v.TW != nil {
			pl = v.TW.ParentLayer
		}
		if pl == "components" && layerNodes["components"] == nil {
			continue
		}
		if pl == "utilities" && layerNodes["utilities"] == nil {
			continue
		}
		variantNodes = append(variantNodes, v)
	}
	if n := layerNodes["variants"]; n != nil {
		n.Parent.InsertBefore(n, cloneAll(variantNodes, "variants", n)...)
		n.Remove()
	} else if len(variantNodes) > 0 {
		root.Append(cloneAll(variantNodes, "variants", &Node{})...)
	}
	root.WalkAtRules(func(n *Node) {
		if n.Name == "layer" {
			switch n.Params {
			case "base", "components", "utilities", "variants":
				n.Remove()
			}
		}
	})
}

// ---- theme() / screen() ----

func (c *Context) evaluateFunctions(root *Node) {
	root.Walk(func(n *Node) bool {
		switch n.Type {
		case DeclNode:
			n.Value = c.resolveFunctions(n, n.Value)
		case AtRuleNode:
			n.Params = c.resolveFunctions(n, n.Params)
		}
		return true
	})
}

var quoteTrimRe = regexp.MustCompile(`^['"]+|['"]+$`)

func (c *Context) resolveFunctions(n *Node, input string) string {
	if !strings.Contains(input, "theme(") && !strings.Contains(input, "screen(") {
		return input
	}
	var b strings.Builder
	i := 0
	for i < len(input) {
		fn := ""
		if strings.HasPrefix(input[i:], "theme(") && (i == 0 || !isIdentChar(input[i-1])) {
			fn = "theme"
		} else if strings.HasPrefix(input[i:], "screen(") && (i == 0 || !isIdentChar(input[i-1])) {
			fn = "screen"
		}
		if fn == "" {
			b.WriteByte(input[i])
			i++
			continue
		}
		start := i + len(fn) + 1
		depth := 1
		j := start
		var q byte
		for j < len(input) && depth > 0 {
			ch := input[j]
			if q != 0 {
				if ch == '\\' {
					j++
				} else if ch == q {
					q = 0
				}
			} else if ch == '"' || ch == '\'' {
				q = ch
			} else if ch == '(' {
				depth++
			} else if ch == ')' {
				depth--
				if depth == 0 {
					break
				}
			}
			j++
		}
		inner := c.resolveFunctions(n, input[start:j])
		var args []string
		for _, a := range splitAtTopLevelOnly(inner, ",") {
			args = append(args, strings.TrimSpace(a))
		}
		if fn == "theme" {
			b.WriteString(c.themeFn(n, args))
		} else {
			b.WriteString(c.screenFn(n, args[0]))
		}
		i = j + 1
	}
	return b.String()
}

func isIdentChar(ch byte) bool {
	return ch == '-' || ch == '_' || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
}

var themeAlphaRe = regexp.MustCompile(`^(\S+)(?:\s*/\s*([^/\s]+))$`)

func (c *Context) themeFn(n *Node, args []string) string {
	path := quoteTrimRe.ReplaceAllString(args[0], "")
	var defaults []any
	for _, d := range args[1:] {
		defaults = append(defaults, d)
	}
	try := func(p string, alpha any) (any, bool) {
		parts := toPath(p)
		v, ok := lookupPath(c.cfg.Theme, parts)
		if !ok || v == nil {
			if len(defaults) == 0 {
				return nil, false
			}
			v = defaults
		}
		if !isThemeValue(v) {
			return nil, false
		}
		return transformThemeValue(parts[0], v, ColorOptions{OpacityValue: alpha}), true
	}
	value, ok := try(path, nil)
	var alpha any
	if !ok {
		if m := themeAlphaRe.FindStringSubmatch(path); m != nil && !dotInsideLaterBracket(m[1], len(m[1])-1) {
			if v, ok2 := try(m[1], m[2]); ok2 {
				value, ok, alpha = v, true, m[2]
			}
		}
	}
	if !ok {
		c.badThemePath(n, path)
		return ""
	}
	mc := parseColorFormat(value)
	_, isFn := mc.(ColorFunc)
	if alpha != nil || isFn {
		if alpha == nil {
			alpha = float64(1)
		}
		value = withAlphaValue(mc, alpha, mc)
	}
	return jsString(value)
}

func (c *Context) screenFn(n *Node, name string) string {
	name = quoteTrimRe.ReplaceAllString(name, "")
	for _, s := range normalizeScreens(c.cfg.Theme.M["screens"]) {
		if s.name == name {
			return buildMediaQuery([]*screen{s})
		}
	}
	n.fail("The '%s' screen does not exist in your theme.", name)
	return ""
}

// ---- @defaults ----

func resolveDefaults(root *Node) {
	var universals []*Node
	root.WalkAtRules(func(n *Node) {
		if n.Name != "defaults" {
			return
		}
		if len(n.Nodes) > 0 {
			universals = append(universals, n)
			return
		}
		n.Remove()
	})
	if len(universals) == 0 {
		return
	}
	u := NewRule("*, ::before, ::after")
	u.comeFrom(universals[0])
	for i, un := range universals {
		nodes := append([]*Node{}, un.Nodes...)
		for _, x := range nodes {
			x.Parent = nil
		}
		un.Nodes = nil
		u.Append(nodes...)
		if i == 0 {
			un.Parent.InsertBefore(un, u)
		}
		un.Remove()
	}
	bd := u.Clone()
	bd.Selector = "::backdrop"
	u.Parent.InsertAfter(u, bd)
}

// ---- collapse ----

func collapseAdjacentRules(root *Node) {
	var current *Node
	for _, n := range append([]*Node{}, root.Nodes...) {
		if n.Type != RuleNode && n.Type != AtRuleNode {
			current = nil
			continue
		}
		if current == nil {
			current = n
			continue
		}
		same := n.Name == current.Name && normWS(n.Params) == normWS(current.Params)
		if n.Type == RuleNode {
			// A rule that lost all its selectors (`!x` leaves none of .y) also
			// joins an at-rule: Tailwind compares it with the at-rule's selector.
			same = normWS(n.Selector) == normWS(current.Selector)
		}
		if n.Type == AtRuleNode && n.Name == "font-face" {
			current = n
		} else if same {
			if n.Type == RuleNode || n.HasBody || len(n.Nodes) > 0 {
				kids := append([]*Node{}, n.Nodes...)
				for _, k := range kids {
					k.Parent = nil
				}
				n.Nodes = nil
				current.Append(kids...)
			}
			n.Remove()
		} else {
			current = n
		}
	}
	for _, n := range root.Nodes {
		if n.Type == AtRuleNode {
			collapseAdjacentRules(n)
		}
	}
}

var wsRunRe = regexp.MustCompile(`\s+`)

func normWS(s string) string { return wsRunRe.ReplaceAllString(s, " ") }

var unitRe = regexp.MustCompile(`^-?\d*.?\d+([\w%]+)?$`)

func collapseDuplicateDeclarations(root *Node) {
	root.WalkRules(func(rule *Node) {
		seen := map[string]*Node{}
		droppable := map[*Node]bool{}
		var dropOrder []*Node
		byProp := map[string][]*Node{}
		var propOrder []string
		for _, d := range rule.Nodes {
			if d.Type != DeclNode {
				continue
			}
			if prev, ok := seen[d.Prop]; ok {
				if prev.Value == d.Value {
					if !droppable[prev] {
						droppable[prev] = true
						dropOrder = append(dropOrder, prev)
					}
					seen[d.Prop] = d
					continue
				}
				if _, ok := byProp[d.Prop]; !ok {
					propOrder = append(propOrder, d.Prop)
				}
				byProp[d.Prop] = appendUnique(byProp[d.Prop], prev)
				byProp[d.Prop] = appendUnique(byProp[d.Prop], d)
			}
			seen[d.Prop] = d
		}
		for _, d := range dropOrder {
			d.Remove()
		}
		for _, p := range propOrder {
			byUnit := map[string][]*Node{}
			var unitOrder []string
			for _, d := range byProp[p] {
				m := unitRe.FindStringSubmatch(d.Value)
				if m == nil {
					continue
				}
				unit := m[1]
				if unit == "" {
					unit = "\x00unitless"
				}
				if _, ok := byUnit[unit]; !ok {
					unitOrder = append(unitOrder, unit)
				}
				byUnit[unit] = append(byUnit[unit], d)
			}
			for _, u := range unitOrder {
				ds := byUnit[u]
				for _, d := range ds[:len(ds)-1] {
					d.Remove()
				}
			}
		}
	})
}

func appendUnique(list []*Node, n *Node) []*Node {
	for _, x := range list {
		if x == n {
			return list
		}
	}
	return append(list, n)
}
