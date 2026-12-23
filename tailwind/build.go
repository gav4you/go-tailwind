package tailwind

// Ports of expandTailwindAtRules.js (layer assembly), evaluateTailwindFunctions.js,
// resolveDefaultsAtRules.js, collapseAdjacentRules.js and collapseDuplicateDeclarations.js.

import (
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
	// Tailwind CLI does unless --no-autoprefixer is given.
	Autoprefixer bool
	// PostCSS runs Tailwind as a PostCSS plugin (postcss([tailwindcss])),
	// as a bundler such as Next.js does with a postcss.config, instead of
	// the Tailwind CLI: no postcss-import step and no formatNodes, so the
	// output keeps the input's raws and postcss infers the rest.
	PostCSS bool
	// Warn is called with each thing Tailwind would warn about while it
	// builds. nil ignores them.
	Warn func(msg string)
}

// BuildWith is Build with CLI options.
func BuildWith(cfg *Config, inputCSS string, candidates []string, opts Options) (out string, err error) {
	defer catchBuildError(&err)
	ctx := NewContext(cfg)
	ctx.opts = opts
	return ctx.Build(inputCSS, candidates)
}

func (c *Context) warn(msg string) {
	if c.opts.Warn != nil {
		c.opts.Warn(msg)
	}
}

// Build runs the pipeline on this context (processTailwindFeatures order).
func (c *Context) Build(inputCSS string, candidates []string) (out string, err error) {
	defer catchBuildError(&err)
	inputCSS = strings.ReplaceAll(inputCSS, "\r\n", "\n")
	root := ParseCSS(inputCSS)
	root.WalkAtRules(func(n *Node) {
		if n.Name == "layer" && len(n.Nodes) > 0 {
			switch n.Params {
			case "base", "components", "utilities", "variants":
				fail("go-tailwind: @layer %s blocks in the input CSS are not supported yet", n.Params)
			}
		}
	})
	if !c.opts.PostCSS {
		postcssImport(root)
	}
	partitionApplyRules(root)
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

	// A rule with several classes (".card .title") is found once for each of
	// them that is used. It is the same node each time, and written once.
	byLayer := map[string][]*Node{}
	type placed struct {
		layer string
		node  *Node
	}
	done := map[placed]bool{}
	for _, r := range sorted {
		if p := (placed{r.sort.layer, r.node}); !done[p] {
			done[p] = true
			byLayer[p.layer] = append(byLayer[p.layer], p.node)
		}
	}
	cloneAll := func(nodes []*Node, layer string) []*Node {
		out := make([]*Node, len(nodes))
		for i, n := range nodes {
			cl := n.Clone()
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
		n.Parent.InsertBefore(n, cloneAll(nodes, "base")...)
		n.Remove()
	}
	if n := layerNodes["components"]; n != nil {
		n.Parent.InsertBefore(n, cloneAll(byLayer["components"], "components")...)
		n.Remove()
	}
	if n := layerNodes["utilities"]; n != nil {
		n.Parent.InsertBefore(n, cloneAll(byLayer["utilities"], "utilities")...)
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
		n.Parent.InsertBefore(n, cloneAll(variantNodes, "variants")...)
		n.Remove()
	} else if len(variantNodes) > 0 {
		root.Append(cloneAll(variantNodes, "variants")...)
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
			b.WriteString(c.screenFn(args[0]))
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

func (c *Context) screenFn(name string) string {
	name = quoteTrimRe.ReplaceAllString(name, "")
	for _, s := range normalizeScreens(c.cfg.Theme.M["screens"]) {
		if s.name == name {
			return buildMediaQuery([]*screen{s})
		}
	}
	fail("The '%s' screen does not exist in your theme.", name)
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
		same := false
		if n.Type == current.Type {
			if n.Type == RuleNode {
				same = normWS(n.Selector) == normWS(current.Selector)
			} else {
				same = n.Name == current.Name && normWS(n.Params) == normWS(current.Params)
			}
		}
		if n.Type == AtRuleNode && n.Name == "font-face" {
			current = n
		} else if same {
			if n.HasBody || len(n.Nodes) > 0 {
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

// postcssImport is the part of postcss-import (MIT, bundled in tailwindcss's
// peers) that the CLI's default pipeline applies to a sheet without @import:
// each top-level @media statement has its params split at top-level commas
// with postcss-value-parser and joined again with ", ". @import is refused.
func postcssImport(root *Node) {
	for _, n := range root.Nodes {
		if n.Type != AtRuleNode {
			continue
		}
		switch n.Name {
		case "import":
			fail("go-tailwind: @import is not supported; inline the imported CSS first")
		case "media":
			var list []string
			item := ""
			for _, v := range vpParse(n.Params) {
				if v.typ == "div" && v.value == "," {
					list = append(list, item)
					item = ""
					continue
				}
				item += vpStringifyNode(v)
			}
			list = append(list, item)
			n.Params = strings.Join(list, ", ")
		}
	}
}
