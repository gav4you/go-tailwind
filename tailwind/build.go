package tailwind

// Ports of expandTailwindAtRules.js (layer assembly), evaluateTailwindFunctions.js,
// collapseAdjacentRules.js and collapseDuplicateDeclarations.js.

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/around"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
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
	// Browsers are browserslist queries, such as "chrome >= 60". The browsers count
	// for Autoprefixer and Minify, besides those of the config.
	Browsers []string
	// PostCSS runs Tailwind as a PostCSS plugin (postcss([tailwindcss])),
	// as a bundler such as Next.js does with a postcss.config, instead of
	// the Tailwind CLI: no postcss-import step and no formatNodes, so the
	// output keeps the input's raws and postcss infers the rest.
	PostCSS bool
	// PostCSSVersion is the version of PostCSS that runs Tailwind, such as "8.4.49", if it
	// isn't the newest. They differ in the spaces around some rules, in a few things that
	// are rare in CSS, such as url( a.png ), and in how they take mistakes.
	PostCSSVersion string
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
	// Minify makes the stylesheet small with a port of cssnano, as the Tailwind
	// CLI does for --minify. It is for the browsers of the browserslist config,
	// like Autoprefixer. If From is no file, it is for those that the CLI takes
	// then: a config in Tailwind's own package says which.
	Minify bool
	// Around, when set, are other plugins for PostCSS, for the command go4wind. They run before
	// Autoprefixer and Minify.
	Around *around.Plugins[*Node]
	// Tree, when set, gets the finished stylesheet before it is printed.
	Tree func(root *Node)
}

// NoUtilities is what [Options.Warn] receives when a stylesheet with `@tailwind
// utilities` gets no utilities, in Tailwind's own words.
const NoUtilities = "No utility classes were detected in your source files. If this is unexpected, double-check the `content` option in your Tailwind CSS configuration."

// BuildWith is [Build] with CLI options.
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
	postcss := c.postcss()
	from := c.opts.From
	if from != "" {
		from = absPath(from)
	}
	var root *Node
	other := c.opts.Around
	if other != nil && other.All != nil {
		root = c.around(func(from string, uses func(string)) (around.Sheet[*Node], error) {
			return other.All(inputCSS, from, uses, func(sheet around.Sheet[*Node]) (out around.Sheet[*Node], err error) {
				defer catchBuildError(&err)
				root := fromSheet(sheet)
				c = c.process(root, candidates)
				return toSheet(root), nil
			})
		})
	} else {
		root = postcss.parse(inputCSS, from)
		c = c.process(root, candidates)
		if other != nil {
			root = c.around(func(from string, uses func(string)) (around.Sheet[*Node], error) {
				return other.After(toSheet(root), from, uses)
			})
		}
	}
	if c.opts.Autoprefixer && (other == nil || !other.Prefixes) {
		if c.opts.PostCSS {
			fail("go4wind: autoprefixer is only supported in the CLI pipeline")
		}
		c.autoprefix(root)
	}
	if c.opts.Minify && (other == nil || !other.Minifies) {
		c.minify(root)
	}
	if c.opts.Tree != nil {
		c.opts.Tree(root)
	}
	return root.write(&stringifier{postcss: postcss}), nil
}

// process does what the plugin tailwindcss does, with what its command has right before and
// after it. It returns the Context that it was done with.
func (c *Context) process(root *Node, candidates []string) *Context {
	c.prepare(root)
	c = c.withPlugins(collectLayerPlugins(root))
	c.expandTailwind(root, candidates)
	partitionApplyRules(root)
	c.expandApply(root)
	c.evaluateFunctions(root)
	c.substituteScreens(root)
	c.resolveDefaults(root)
	collapseAdjacentRules(root)
	collapseDuplicateDeclarations(root)
	if !c.opts.PostCSS && !c.opts.Minify {
		formatNodes(root)
	}
	return c
}

// around runs other plugins for PostCSS.
func (c *Context) around(run func(from string, uses func(file string)) (around.Sheet[*Node], error)) *Node {
	from := c.opts.From
	if info, err := os.Stat(from); err == nil && info.IsDir() {
		from = "" // there is no file
	}
	read := c.opts.ReadFile
	if read == nil {
		read = jsmodule.FromDisk
	}
	sheet, err := run(from, func(file string) { _, _ = read(file) }) // so that a change in it counts
	if known := (*BuildError)(nil); errors.As(err, &known) {
		panic(known)
	}
	if err != nil {
		panic(&BuildError{Msg: err.Error()})
	}
	return fromSheet(sheet)
}

// fromSheet notes in the nodes where they come from.
func fromSheet(sheet around.Sheet[*Node]) *Node {
	sources := map[string]*cssSource{}
	for n, s := range sheet.Sources {
		src := sources[s.File]
		if src == nil {
			src = &cssSource{file: s.File, css: s.CSS}
			sources[s.File] = src
		}
		n.src, n.pos = src, min(s.Offset, len(s.CSS))
	}
	if sheet.Root.src == nil {
		sheet.Root.src = &cssSource{}
	}
	return sheet.Root
}

func toSheet(root *Node) around.Sheet[*Node] {
	sources := map[*Node]around.Source{}
	note := func(n *Node) {
		from := n
		if n.src == nil && n.from != nil {
			from = n.from
		}
		if from.src != nil {
			sources[n] = around.Source{File: from.src.file, CSS: from.src.css, Offset: from.pos}
		}
	}
	note(root)
	root.Walk(func(n *Node) bool { note(n); return true })
	return around.Sheet[*Node]{Root: root, Sources: sources}
}

// read returns the input stylesheet as it is before the plugins get it, with what it imports
// in place.
func (c *Context) read(inputCSS string) *Node {
	from := c.opts.From
	if from != "" {
		from = absPath(from)
	}
	root := c.postcss().parse(inputCSS, from)
	c.prepare(root)
	return root
}

// prepare puts in place what the stylesheet imports, and does the rest that comes before the
// plugins get it.
func (c *Context) prepare(root *Node) {
	postcss := c.postcss()
	root.src.input = true
	root.overwrites = postcss.before(5, 19)
	c.warnOpen(root)
	switch {
	case c.opts.Around != nil && c.opts.Around.All != nil: // another plugin does it, or nobody
	case !c.opts.PostCSS:
		c.inlineImportsCLI(root)
	case c.opts.InlineImports:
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
		root.write(&stringifier{postcss: postcss})
	}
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
		if c.mayMatch(cd) && !set[cd] {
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
			if cl.tw == nil {
				cl.tw = &nodeMeta{}
			}
			cl.tw.Layer = layer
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
		if v.tw != nil {
			pl = v.tw.ParentLayer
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
		root.Append(cloneAll(variantNodes, "variants", root)...)
	}
	if layerNodes["utilities"] != nil && len(byLayer["utilities"]) == 0 &&
		!slices.ContainsFunc(variantNodes, func(v *Node) bool { return v.tw != nil && v.tw.ParentLayer == "utilities" }) {
		c.warn(NoUtilities)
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

var quoteTrimRe = lazyregexp.New(`^['"]+|['"]+$`)

// resolveFunctions puts the values of theme() and screen() in their place.
func (c *Context) resolveFunctions(n *Node, input string) string {
	if !strings.Contains(input, "theme(") && !strings.Contains(input, "screen(") {
		return input
	}
	nodes := vpParseMath(input, func(string) bool { return true })
	var walk func(nodes []*vpNode)
	walk = func(nodes []*vpNode) {
		for _, v := range nodes {
			c.resolveCall(n, v)
			if v.typ == "function" {
				walk(v.nodes)
			}
		}
	}
	walk(nodes)
	return vpStringify(nodes)
}

// resolveCall makes a word of v when it is a call of theme() or screen(). An
// argument can be one too.
func (c *Context) resolveCall(n *Node, v *vpNode) {
	if v.typ != "function" || v.value != "theme" && v.value != "screen" {
		return
	}
	args := []string{""}
	for _, a := range v.nodes {
		c.resolveCall(n, a)
		if a.typ == "div" && a.value == "," {
			args = append(args, "")
		} else {
			args[len(args)-1] += vpStringifyNode(a)
		}
	}
	if v.value == "theme" {
		v.value = c.themeFn(n, args)
	} else {
		v.value = c.screenFn(n, args[0])
	}
	v.typ = "word"
}

var themeAlphaRe = lazyregexp.New(jsRe(`^([^\s]+)(?:\s*/\s*([^/\s]+))$`))

func (c *Context) themeFn(n *Node, args []string) string {
	path := quoteTrimRe.ReplaceAllString(args[0], "")
	var defaults []any
	for _, d := range args[1:] {
		defaults = append(defaults, d)
	}
	try := func(p string, alpha any) (any, bool) {
		parts := toPath(quoteTrimRe.ReplaceAllString(p, "")) // 'colors.red' / 50%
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
		return c.postcss().transformThemeValue(parts[0], v, ColorOptions{OpacityValue: alpha}), true
	}
	value, ok := try(path, nil)
	var alpha any
	if !ok {
		if m := themeAlphaRe.FindStringSubmatch(path); m != nil && !dotInsideLaterBracket(path, len(m[1])-1) {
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
	for _, s := range normalizeScreens(c.cfg.Theme.lookup("screens")) {
		if s.name == name {
			return buildMediaQuery([]*screen{s})
		}
	}
	n.fail("The '%s' screen does not exist in your theme.", name)
	return ""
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

var wsRunRe = lazyregexp.New(jsRe(`\s+`))

func normWS(s string) string {
	for i := range len(s) {
		if c := s[i]; c >= 0x80 || '\t' <= c && c <= '\r' || c == ' ' && i > 0 && s[i-1] == ' ' {
			return wsRunRe.ReplaceAllString(s, " ")
		}
	}
	return s
}

var unitRe = lazyregexp.New(jsRe(`^-?\d*.?\d+([\w%]+)?$`))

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
