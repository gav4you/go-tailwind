package upgrade

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// Port of codemods/css: the changes that a stylesheet needs. sheet.change does all of them,
// one after the other, and buckets.go then brings the result in order.

// options are what the changes to a stylesheet need to know about the project.
type options struct {
	from3 bool                // the project has Tailwind 3
	u     *tailwind4.Upgrader // nil for a sheet that no config belongs to
	// hasConfig says that u comes from a config and not from the CSS of the project.
	hasConfig bool
	config    string     // the path of the config
	prefix    string     // the one for version 4, such as "tw"
	css       *configCSS // what the config is in CSS, nil if it stays as it is

	exists func(path string) bool

	// asTheTool makes the mistakes of Tailwind's upgrade tool too, to compare both.
	asTheTool bool
}

// configCSS is a config for version 3 written as CSS.
type configCSS struct {
	css     string // the theme and the variants
	sources []tailwind4.Source
	plugins []plugin
}

// plugin is one that the config names.
type plugin struct {
	path    string // as the config has it
	base    string // the folder that the path is relative to
	options []option
}

type option struct {
	name  string
	value any // a string, a number, true, false, [tailwind.Null] or a list of those
}

// change makes a stylesheet one for version 4. Port of migrateContents.
func (s *sheet) change(o options) error {
	s.nameFiles(o)
	s.changeApply(o)
	s.changeScreens(o)
	s.changeVariants(o)
	if err := s.makeUtilities(o); err != nil {
		return err
	}
	s.addLayers()
	s.importTailwind(o)
	s.addConfig(o)
	s.keepBorders(o)
	s.changeTheme(o)
	if o.asTheTool {
		// The tool prints the stylesheet here. From then on PostCSS remembers the spaces that
		// it found, also when what they come from is no longer the first
		tailwind.Format(s.root)
	}
	return nil
}

// nameFiles is migrateImport: `@import "a"` is `@import "./a.css"` if there is this file.
func (s *sheet) nameFiles(o options) {
	if s.file == "" {
		return
	}
	each(s.root, "import", func(n *tailwind.Node) {
		words := tailwind4.Segment(n.Params, ' ')
		path, ok := tailwind4.ImportPath(words[0])
		if !ok {
			return
		}
		isRelative, isCSS := strings.HasPrefix(path, "."), strings.HasSuffix(path, ".css")
		if isRelative && isCSS {
			return
		}
		if !isCSS {
			path += ".css"
		}
		if !o.exists(resolvePath(filepath.Dir(s.file), path)) {
			return
		}
		if !isRelative {
			path = "./" + path
		}
		words[0] = "'" + path + "'"
		n.Params = strings.Join(words, " ")
	})
}

// resolvePath is path.resolve of Node.
func resolvePath(folder, path string) string {
	path = filepath.FromSlash(path)
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(folder, path)
}

// changeApply is migrateAtApply: the class names behind `@apply`.
func (s *sheet) changeApply(o options) {
	if o.u == nil {
		return
	}
	each(s.root, "apply", func(n *tailwind.Node) {
		words := splitSpace(n.Params)
		last := words[len(words)-1]
		important := last == "!important" || last == "#{!important}" // the second is of Sass
		if important {
			words = words[:len(words)-1]
		}
		for i, word := range words {
			if trim(word) == "" {
				continue
			}
			if parts := tailwind4.Segment(word, ':'); important {
				if name := parts[len(parts)-1]; !strings.HasPrefix(name, "!") && !strings.HasSuffix(name, "!") {
					word += "!"
				}
			}
			words[i] = o.u.Class(word)
		}
		n.Params = trim(strings.Join(words, ""))
	})
}

// splitSpace is text.split(/(\s+)/): the words of a text, and what is between them.
func splitSpace(text string) []string {
	parts, start, inSpace := []string{}, 0, false
	for i, r := range text {
		if space := jsmath.IsSpace(r); space != inSpace {
			parts = append(parts, text[start:i])
			start, inSpace = i, space
		}
	}
	parts = append(parts, text[start:])
	if inSpace {
		parts = append(parts, "")
	}
	return parts
}

func trim(text string) string { return strings.TrimFunc(text, jsmath.IsSpace) }

var screenCall = lazyregexp.New(`screen\(([^)]+)\)`)

// changeScreens is migrateMediaScreen: `@screen md` and `@media screen(md)`.
func (s *sheet) changeScreens(o options) {
	if !o.hasConfig {
		return
	}
	each(s.root, "screen", func(n *tailwind.Node) {
		n.Name, n.Params = "media", "screen("+n.Params+")"
	})
	each(s.root, "media", func(n *tailwind.Node) {
		if screen := screenCall.FindStringSubmatch(n.Params); screen != nil {
			n.Params = cmp.Or(o.u.MediaQuery(screen[1]), n.Params)
		}
	})
}

// changeVariants is migrateVariantsDirective. `@variants hover` makes utilities of the
// classes in it. Since Tailwind 3 they work with all variants, and not only with `hover:`.
func (s *sheet) changeVariants(o options) {
	each(s.root, "variants", func(n *tailwind.Node) { n.Name, n.Params = "layer", "utilities" })
}

// ---- @layer utilities and @layer components ----

// makeUtilities is migrateAtLayerUtilities: classes in these layers become `@utility`.
func (s *sheet) makeUtilities(o options) (err error) {
	inLayer := slices.ContainsFunc(s.layers(), isUtilityLayer)
	if inLayer {
		layer := tailwind.NewAtRule("layer", "utilities")
		layer.Append(slices.Clone(s.root.Nodes)...)
		s.root.Append(layer)
	}

	// In version 4 classes in these layers are nothing special
	if o.from3 {
		walkAtRules(s.root, "layer", func(n *tailwind.Node) bool {
			if isUtilityLayer(n.Params) {
				err = utilitiesOf(n, o)
			}
			return err == nil
		})
		if err != nil {
			return err
		}
	}

	// The same class can be in several layers
	first := map[string]*tailwind.Node{}
	each(s.root, "utility", func(n *tailwind.Node) {
		if other := first[n.Params]; other != nil {
			other.Append(slices.Clone(n.Nodes)...)
			n.Remove()
		} else {
			first[n.Params] = n
		}
	})

	if inLayer {
		s.root.Each(func(n *tailwind.Node, _ int) bool {
			if isAtRule(n, "layer") && n.Params == "utilities" {
				replace(n, n.Nodes...)
			}
			return true
		})
	}
	return nil
}

var blankLine = lazyregexp.New(`\n[\s\x{0b}\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]*\n`)

// utilitiesOf puts an `@utility` for each class in a layer in place of it, and leaves in the
// layer what is not about classes.
//
// The tool copies the whole layer for each class and takes out what the class is not in. In
// a layer with thousands of classes that takes minutes. Here a copy has what is needed from
// the start.
func utilitiesOf(layer *tailwind.Node, o options) error {
	rest := layer.Clone()
	splitSelectors(layer)

	// The classes that a rule has, of those that can be an `@utility`
	classes := map[*tailwind.Node][]string{}
	var names []string
	known := map[string]bool{}
	var unreadable error
	walkInto(layer, func(n *tailwind.Node) bool {
		if n.Type != tailwind.RuleNode {
			return true
		}
		found, ok := tailwind.SelectorClasses(n.Selector)
		if o.asTheTool {
			if !ok {
				unreadable = fmt.Errorf("the selector %q can't be read", n.Selector)
			}
		} else {
			found = slices.DeleteFunc(found, func(name string) bool { return !tailwind4.IsUtilityName(name) })
		}
		classes[n] = found
		if !isEmptyRule(n) {
			for _, name := range found {
				if !known[name] {
					known[name] = true
					names = append(names, name)
				}
			}
		}
		return false
	})
	if unreadable != nil {
		return unreadable
	}

	var utilities []*tailwind.Node
	comments := map[int]bool{} // that come along with a class
	for _, name := range names {
		utility, _ := onlyWith(layer, name, classes, o)
		cleanUp(utility, true)
		if len(utility.Nodes) == 0 {
			continue
		}
		utility.Name, utility.Params = "utility", name
		utility.Before, utility.BeforeSet = utility.Before+"\n\n", true
		utilities = append(utilities, utility)
		walk(utility, func(n *tailwind.Node) bool {
			if n.Type == tailwind.CommentNode {
				_, start, _ := n.Source()
				comments[start] = true
			}
			return true
		})
	}

	// The tool loses `h1` here if a rule is for `h1, .title`, and rules in other rules
	isDone := func(selector string) bool {
		found, _ := tailwind.SelectorClasses(selector)
		return slices.ContainsFunc(found, func(name string) bool { return known[name] })
	}
	walkInto(rest, func(n *tailwind.Node) bool {
		if n.Type != tailwind.RuleNode {
			return true
		}
		selectors := []string{n.Selector}
		if !o.asTheTool {
			selectors = tailwind4.Segment(n.Selector, ',')
		}
		if left := slices.DeleteFunc(slices.Clone(selectors), isDone); len(left) == 0 {
			n.Remove()
		} else if len(left) < len(selectors) {
			n.Selector = trim(strings.Join(left, ","))
		}
		return o.asTheTool
	})
	walkDeep(rest, func(n *tailwind.Node) {
		if n.Type == tailwind.CommentNode {
			if _, start, _ := n.Source(); comments[start] {
				n.Remove()
			}
		}
	})
	cleanUp(rest, false)
	if rest.HasBody && len(rest.Nodes) == 0 {
		replace(layer, utilities...)
		return nil
	}
	if len(rest.Nodes) > 0 {
		first := rest.Nodes[0]
		first.Before = blankLine.ReplaceAllString(first.Before, "\n")
	}
	replace(layer, append([]*tailwind.Node{rest}, utilities...)...)
	return nil
}

// splitSelectors makes a rule for each selector in a list.
func splitSelectors(layer *tailwind.Node) {
	walkInto(layer, func(n *tailwind.Node) bool {
		if n.Type != tailwind.RuleNode {
			return true
		}
		if selectors := tailwind4.Segment(n.Selector, ','); len(selectors) > 1 {
			rules := make([]*tailwind.Node, len(selectors))
			for i, selector := range selectors {
				rules[i] = n.Clone()
				rules[i].Selector = selector
			}
			replace(n, rules...)
		}
		return false
	})
}

// isEmptyRule reports whether there is nothing in a rule, or only comments.
func isEmptyRule(n *tailwind.Node) bool {
	return !slices.ContainsFunc(n.Nodes, func(c *tailwind.Node) bool { return c.Type != tailwind.CommentNode })
}

// onlyWith copies an at-rule with the rules that have a class, for which `&` is in them then.
// has says whether there is such a rule.
//
// The tool also copies at-rules that are not about the class, such as `@font-face`.
func onlyWith(n *tailwind.Node, class string, classes map[*tailwind.Node][]string, o options) (c *tailwind.Node, has bool) {
	empty := *n
	empty.Nodes = nil
	c = empty.Clone()

	isComment := func(n *tailwind.Node) bool { return n.Type == tailwind.CommentNode }
	add := func(nodes []*tailwind.Node) {
		for _, n := range nodes {
			n.Parent = c
		}
		c.Nodes = append(c.Nodes, nodes...)
	}
	// A comment belongs to the rule behind it, or to the last one if there is none
	var waiting []*tailwind.Node
	lastHas := true
	for _, child := range n.Nodes {
		switch child.Type {
		case tailwind.CommentNode:
			waiting = append(waiting, child.Clone())
		case tailwind.RuleNode:
			lastHas = slices.Contains(classes[child], class)
			if !lastHas {
				waiting = slices.DeleteFunc(waiting, isComment)
				continue
			}
			rule := child.Clone()
			rule.Selector, _ = tailwind.NestSelector(child.Selector, class, o.asTheTool)
			add(append(waiting, rule))
			waiting, has = nil, true
		case tailwind.AtRuleNode:
			if len(child.Nodes) == 0 {
				continue
			}
			inner, innerHas := onlyWith(child, class, classes, o)
			if has = has || innerHas; innerHas || o.asTheTool {
				waiting = append(waiting, inner)
			} else {
				waiting = slices.DeleteFunc(waiting, isComment)
			}
		default:
			if o.asTheTool {
				waiting = append(waiting, child.Clone())
			}
		}
	}
	if !lastHas {
		waiting = slices.DeleteFunc(waiting, isComment)
	}
	add(waiting)
	return c, has
}

// cleanUp takes away at-rules in which nothing is left, and in an `@utility` also such rules
// and those with nothing but `&` for a selector.
func cleanUp(n *tailwind.Node, isUtility bool) {
	walkDeep(n, func(n *tailwind.Node) {
		switch {
		case n.Type == tailwind.AtRuleNode && n.HasBody && len(n.Nodes) == 0,
			n.Type == tailwind.RuleNode && isUtility && len(n.Nodes) == 0:
			n.Remove()
		case n.Type == tailwind.RuleNode && n.Selector == "&":
			for parent := n.Up(); parent != nil; parent = parent.Up() {
				if parent.Type == tailwind.RuleNode {
					return
				}
			}
			replace(n, n.Nodes...)
		}
	})
}

// ---- @tailwind ----

var tailwindLayers = []string{"base", "components", "utilities"}

// layerOf returns the layer of an `@tailwind` or of an `@import` such as
// "tailwindcss/base", or "".
func layerOf(n *tailwind.Node, alone bool) string {
	for _, layer := range tailwindLayers {
		if isAtRule(n, "tailwind") && n.Params == layer || isAtRule(n, "import") && names(n.Params, "tailwindcss/"+layer, alone) {
			return layer
		}
	}
	return ""
}

// names reports whether the params of an `@import` begin with a file in quotes. alone means
// that nothing is behind it.
func names(params, file string, alone bool) bool {
	isQuote := func(text string) bool { return strings.HasPrefix(text, `"`) || strings.HasPrefix(text, "'") }
	if !isQuote(params) {
		return false
	}
	rest, ok := strings.CutPrefix(params[1:], file)
	return ok && isQuote(rest) && (!alone || len(rest) == 1)
}

// addLayers is migrateMissingLayers: CSS between the directives of version 3 has the place
// of the one before it. In version 4 all is behind the one `@import`, so it needs a layer.
func (s *sheet) addLayers() {
	type part struct {
		layer string
		nodes []*tailwind.Node
	}
	var parts []part
	var nodes []*tailwind.Node // since the last directive
	first, last := "", ""
	end := func() {
		if len(nodes) > 0 {
			parts = append(parts, part{last, nodes})
			nodes = nil
		}
	}
	s.root.Each(func(n *tailwind.Node, _ int) bool {
		if n.Type == tailwind.AtRuleNode {
			switch n.Name {
			case "config", "source", "theme", "utility", "custom-variant", "variant", "layer":
				end()
				return true
			}
			if layer := layerOf(n, false); layer != "" {
				end()
				first, last = cmp.Or(first, layer), layer
				return true
			}
			if n.Name == "import" {
				end()
				parts = append(parts, part{last, []*tailwind.Node{n}})
				return true
			}
		}
		// These can stay in front of the directives
		if last == "" && (n.Type == tailwind.CommentNode || n.Type == tailwind.AtRuleNode && (!n.HasBody || n.Name == "charset")) {
			return true
		}
		nodes = append(nodes, n)
		return true
	})

	for _, p := range parts {
		layer := cmp.Or(p.layer, first)
		if layer == "" || !slices.ContainsFunc(p.nodes, func(n *tailwind.Node) bool { return n.Type != tailwind.CommentNode }) {
			continue
		}
		if !slices.ContainsFunc(p.nodes, func(n *tailwind.Node) bool { return !isAtRule(n, "import") }) {
			for _, n := range p.nodes {
				if !strings.Contains(n.Params, "layer(") {
					words := tailwind4.Segment(n.Params, ' ')
					n.Params = strings.Join(slices.Insert(words, 1, "layer("+layer+")"), " ")
					mark(n).addedLayer = true
				}
			}
			continue
		}
		for _, n := range p.nodes[1:] {
			n.Remove()
		}
		at := tailwind.NewAtRule("layer", layer)
		for _, n := range p.nodes {
			at.Append(n.Clone())
		}
		mark(at).pretty = true
		replace(p.nodes[0], at)
	}
}

// importTailwind is migrateTailwindDirectives: `@import 'tailwindcss'` takes the place of
// `@tailwind base`, `@tailwind components` and `@tailwind utilities`.
func (s *sheet) importTailwind(o options) {
	prefix := ""
	if o.prefix != "" {
		prefix = " prefix(" + o.prefix + ")"
	}
	var base, utilities *tailwind.Node
	var directives []*tailwind.Node // these two, as they come
	var order []string
	each(s.root, "", func(n *tailwind.Node) {
		if n.Name == "import" && names(n.Params, "tailwindcss/tailwind.css", true) {
			n.Params = strings.Replace(n.Params, "tailwindcss/tailwind.css", "tailwindcss", 1)
		}
		if n.Name == "import" && names(n.Params, "tailwindcss", false) {
			n.Params += prefix
			return
		}
		switch layer := layerOf(n, true); {
		case layer == "base" || layer == "utilities":
			order = append(order, layer)
			directives = append(directives, n)
			if layer == "base" {
				base = n
			} else {
				utilities = n
			}
		case layer == "components", n.Name == "tailwind" && (n.Params == "screens" || n.Params == "variants"):
			n.Remove()
		case n.Name == "responsive": // of version 2, and version 3 leaves it out
			for _, c := range n.Nodes {
				mark(c).pretty = true
			}
			replace(n, n.Nodes...)
		}
	})

	add := func(params string) {
		target := importPlace(directives[0])
		target.Up().InsertBefore(target, statement("import", params))
	}
	switch {
	case base != nil && utilities != nil:
		add("'tailwindcss'" + prefix)
		base.Remove()
		utilities.Remove()
	case utilities != nil:
		add("'tailwindcss/utilities' layer(utilities)")
		utilities.Remove()
	case base != nil:
		add("'tailwindcss/theme' layer(theme)" + prefix)
		add("'tailwindcss/preflight' layer(base)")
		base.Remove()
	}

	// The layers have another order than in Tailwind
	if at := slices.Index(order, "utilities"); at >= 0 && slices.Contains(order[at:], "base") {
		layers := []string{"theme", "base", "components", "utilities"}
		slices.SortStableFunc(layers, func(a, z string) int { return slices.Index(order, a) - slices.Index(order, z) })
		s.root.Prepend(statement("layer", strings.Join(layers, ", ")))
	}
}

// importPlace is findTargetNode: where an `@import` can be instead of a directive. There can
// be only other imports, `@charset`, `@layer a, b;` and comments in front of it.
func importPlace(directive *tailwind.Node) *tailwind.Node {
	place := directive
	for n := before(directive); n != nil; n = before(n) {
		switch n.Type {
		case tailwind.RuleNode:
			place = n
		case tailwind.AtRuleNode:
			if n.Name != "charset" && n.Name != "import" && (n.Name != "layer" || n.HasBody) {
				place = n
			}
		}
	}
	return place
}

// ---- the config ----

// addConfig is migrateConfig: the config in CSS, in place of `@config`.
func (s *sheet) addConfig(o options) {
	if !s.isRoot || o.config == "" || s.file == "" || slices.Contains(s.hasConfig, o.config) {
		return
	}
	s.hasConfig = append(s.hasConfig, o.config)
	if o.css == nil {
		return
	}
	each(s.root, "config", (*tailwind.Node).Remove)

	var b strings.Builder
	b.WriteString("\n\n\n@tw-bucket source {")
	for _, source := range o.css.sources {
		fmt.Fprintf(&b, "@source '%s';\n", s.pathTo(resolvePath(source.Base, source.Pattern)))
	}
	b.WriteString("}\n\n@tw-bucket plugin {\n")
	for _, p := range o.css.plugins {
		path := p.path
		if strings.HasPrefix(path, ".") {
			path = s.pathTo(resolvePath(p.base, path))
		}
		fmt.Fprintf(&b, "@plugin '%s'", path)
		if p.options == nil {
			b.WriteString(";\n")
			continue
		}
		b.WriteString(" {\n")
		for _, option := range p.options {
			fmt.Fprintf(&b, "  %s: %s;\n", option.name, cssValue(option.value))
		}
		b.WriteString("}\n")
	}
	b.WriteString("}\n" + o.css.css)
	s.addCSS(b.String())
}

// addCSS puts CSS at the end of the sheet.
func (s *sheet) addCSS(css string) {
	at := tailwind.NewAtRule("", "")
	at.Append(slices.Clone(tailwind.ParseCSS(css).Nodes)...)
	s.root.Append(slices.Clone(at.Nodes)...)
}

// pathTo returns the path of a file from the stylesheet on.
func (s *sheet) pathTo(path string) string {
	relative, err := filepath.Rel(filepath.Dir(s.file), path)
	if err != nil {
		relative = path // on another drive
	}
	relative = filepath.ToSlash(relative)
	if !strings.HasPrefix(relative, ".") {
		relative = "./" + relative
	}
	return relative
}

// cssValue writes an option of a plugin.
func cssValue(value any) string {
	switch value := value.(type) {
	case tailwind.Null:
		return "null"
	case string:
		return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(value) + "'"
	case float64:
		return jsmath.Format(value)
	case []any:
		texts := make([]string, len(value))
		for i, v := range value {
			texts[i] = cssValue(v)
		}
		return strings.Join(texts, ", ")
	}
	return fmt.Sprint(value)
}

const borderNote = `
@tw-bucket compatibility {
/*
  The default border color has changed to ` + "`currentcolor`" + ` in Tailwind CSS v4,
  so we've added these compatibility styles to make sure everything still
  looks the same as it did with Tailwind CSS v3.

  If we ever want to remove these styles, we need to add an explicit border
  color utility to any element that depends on these defaults.
*/
@layer base {
  *,
  ::after,
  ::before,
  ::backdrop,
  ::file-selector-button {
    border-color: theme(borderColor.DEFAULT);
  }
}


}
`

var tailwindImport = lazyregexp.New(`['"]tailwindcss(/preflight)?['"]`)

// keepBorders is migratePreflight: a border without a color is gray in version 3 and has the
// color of the text in version 4.
func (s *sheet) keepBorders(o options) {
	if !o.from3 || walkAtRules(s.root, "import", func(n *tailwind.Node) bool { return !tailwindImport.MatchString(n.Params) }) {
		return
	}
	compatibility := tailwind.ParseCSS("\n@tw-bucket compatibility {\n\n}\n")
	color, ok := "var(--color-gray-200, currentcolor)", true
	if o.hasConfig {
		color, ok = o.u.BorderColor()
	}
	if ok {
		compatibility = tailwind.ParseCSS(borderNote)
		walk(compatibility, func(n *tailwind.Node) bool {
			if n.Type == tailwind.DeclNode {
				n.Value = color
			}
			return true
		})
	}

	// What the theme of the config became has the color too
	each(s.root, "theme", func(n *tailwind.Node) {
		walk(n, func(n *tailwind.Node) bool {
			if n.Type == tailwind.DeclNode && n.Prop == "--border-color" {
				n.Remove()
			}
			return true
		})
		if n.HasBody && len(n.Nodes) == 0 {
			n.Remove()
		}
	})
	s.root.Append(slices.Clone(compatibility.Nodes)...)
}

// changeTheme is migrateThemeToVar: `theme(…)` becomes a variable.
func (s *sheet) changeTheme(o options) {
	if o.u == nil {
		return
	}
	walk(s.root, func(n *tailwind.Node) bool {
		if n.Type == tailwind.DeclNode {
			n.Value = o.u.Value(n.Value)
		}
		return true
	})
	each(s.root, "", func(n *tailwind.Node) {
		switch n.Name {
		case "media", "custom-media", "container", "supports":
			n.Params = o.u.Params(n.Params)
		}
	})
}
