// Package upgrade changes a project from Tailwind 3 to Tailwind 4: its config, its
// stylesheets and the class names in its files. It is a port of packages/@tailwindcss-upgrade
// where that does what it should, and NOTES.md in the root says where it doesn't.
package upgrade

import (
	"cmp"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// Names finds the new name for a class name, and for `theme(…)` in a value.
type Names interface {
	Class(name string) string
	Value(value string, isCondition bool) string
	Variable(path string) string
	// Screen returns the condition of a media query for a screen, or "".
	Screen(name string) string
	// Gradient takes the position out of the gradients in a value that have the colors of
	// classes. It returns "" when there are none.
	Gradient(value string) (position, image string)
}

// Rules are what a stylesheet gets besides its own rules.
type Rules struct {
	Prefix string // the new one, such as "tw", or ""
	// Config is what the config is in the stylesheet. When it can't be moved, it is nil, and
	// ConfigFile the path for `@config`.
	Config     *tailwind4.UpgradedConfig
	ConfigFile string
	Sources    []string // what `@source` has, with quotes
	Plugins    []string // whole rules
	// Compatible are rules that keep the look of version 3 where version 4 has another
	// default.
	Compatible []string
	// Inlined are the parameters of `@source` rules that the stylesheet needs even if it
	// loads the config.
	Inlined []string
	// Variants are more variants for the config.
	Variants []string
	// Utilities are rules for classes that a plugin had.
	Utilities []string
	// Theme are more lines for `@theme`.
	Theme []string
	// Applied are the class names of the project that an `@apply` needs, although they are
	// in no layer for utilities.
	Applied map[string]bool
	// Plain are classes that stay rules in their layer, because they would lose against others
	// as a `@utility`, which Tailwind sorts by what it does.
	Plain map[string]bool
	// IsLate reports whether a rule in the base layer, by one of its selectors, would lose
	// against those of a plugin, which come last in it.
	IsLate func(selector string) bool
	// Elements changes the classes of an `@apply` that only change together. What it has to
	// say goes to Note.
	Elements []Element
	Note     func(message string)
	// NoPreflight says that the config turns the base styles off.
	NoPreflight bool
	// HasTheme says that another stylesheet for the same page loads the theme.
	HasTheme  bool
	Important bool
	// ImportantIn is the selector that every utility stands behind, such as `#app`.
	ImportantIn string
	// Quote is `'` or `"`.
	Quote string
}

// Sheet is a stylesheet that can be changed.
type Sheet struct {
	File string // absolute
	Text string // as it was
	root *tailwind.Node

	// Layer is the one that all of the sheet is in, because an `@import` says so or because
	// the import stands behind the rule for that layer. IsUtilities says that its classes are
	// utilities because of that.
	Layer       string
	IsUtilities bool
	// IsConditional says that an import has a condition, such as `print`. Then nothing in the
	// sheet can be at the top level.
	IsConditional bool

	utilities map[string]*tailwind.Node // the `@utility` rules, by name
	buckets   map[bucket][]*tailwind.Node
	indent    string
}

// Parse reads a stylesheet.
func Parse(file, text string) *Sheet {
	root := tailwind.ParseCSS(text)
	return &Sheet{File: file, Text: text, root: root, utilities: map[string]*tailwind.Node{}, buckets: map[bucket][]*tailwind.Node{}, indent: indentOf(text)}
}

var indented = regexp.MustCompile(`(?m)^(\t|  +)\S`)

func indentOf(text string) string {
	if m := indented.FindStringSubmatch(text); m != nil && (m[1] == "\t" || len(m[1]) <= 8) {
		return m[1]
	}
	return "  "
}

// ---- which rules a sheet has ----

// Imports calls visit for each `@import`, with what it names.
func (s *Sheet) Imports(visit func(rule *tailwind.Node, name string)) {
	s.root.WalkAtRules(func(n *tailwind.Node) {
		if n.Name == "import" {
			if m := importName.FindStringSubmatch(n.Params); m != nil {
				visit(n, m[1]+m[2]+m[3])
			}
		}
	})
}

var importName = lazyregexp.New(`^\s*(?:url\(\s*)?(?:"([^"]*)"|'([^']*)'|([^\s"')]+)\s*\))`)

// Import is an `@import` of another file of the project.
type Import struct {
	Rule *tailwind.Node
	File string // absolute
	// Layer is the one that its rules are in: because the import says so, or because of the
	// rule for a layer that stands before it.
	Layer      string
	IsExplicit bool
	// IsConditional says that it has a condition, such as `print`.
	IsConditional bool
}

// LocalImports returns the imports of files that are next to the sheet.
func (s *Sheet) LocalImports() (all []Import) {
	last, first := s.layers()
	for _, n := range s.root.Nodes {
		if layer := loadedLayer(n); layer != "" {
			last = layer
			continue
		}
		if n.Type != tailwind.AtRuleNode || n.Name != "import" || !s.exists(nameOf(n)) {
			continue
		}
		i := Import{Rule: n, File: s.path(nameOf(n)), Layer: cmp.Or(last, first)}
		for _, part := range SplitList(strings.TrimSpace(n.Params), ' ')[1:] {
			if layer, ok := strings.CutPrefix(part, "layer("); ok {
				i.Layer, i.IsExplicit = strings.TrimSpace(strings.TrimSuffix(layer, ")")), true
			} else if part != "" {
				i.IsConditional = true
			}
		}
		all = append(all, i)
	}
	return all
}

// DropLayer takes `layer(…)` away from an import.
func (i *Import) DropLayer() {
	i.Rule.Params = strings.TrimSpace(layerCall.ReplaceAllString(i.Rule.Params, ""))
}

var layerCall = lazyregexp.New(`\s*\blayer\([^)]*\)`)

// Loads reports whether the sheet has the rule for a layer of Tailwind: base, components or
// utilities. All are in `@import "tailwindcss"`.
func (s *Sheet) Loads(layer string) bool {
	loads := false
	s.root.WalkAtRules(func(n *tailwind.Node) { loads = loads || loadedLayer(n) == layer || isWhole(n) })
	return loads
}

// isWhole reports whether a rule loads all of Tailwind.
func isWhole(n *tailwind.Node) bool {
	return n.Name == "import" && wholeImport.MatchString(n.Params)
}

var wholeImport = lazyregexp.New(`^["']tailwindcss(/tailwind(\.css)?)?["']`)

// layers returns the layer that the sheet starts in, and the first one that it loads itself.
func (s *Sheet) layers() (last, first string) {
	if first = s.firstLayer(); first != "" {
		return "", first
	}
	return s.Layer, ""
}

func (s *Sheet) firstLayer() string {
	for _, n := range s.root.Nodes {
		if layer := loadedLayer(n); layer != "" {
			return layer
		}
	}
	return ""
}

// ConfigFile returns the file that `@config` names, or "".
func (s *Sheet) ConfigFile() (file string) {
	s.root.WalkAtRules(func(n *tailwind.Node) {
		if n.Name == "config" && file == "" {
			file = filepath.Join(filepath.Dir(s.File), filepath.FromSlash(strings.Trim(strings.TrimSpace(n.Params), `"'`)))
		}
	})
	return file
}

// NeedsReference reports whether the sheet has rules that need the theme or class names of
// another one.
func (s *Sheet) NeedsReference() bool {
	return !s.root.Walk(func(n *tailwind.Node) bool {
		switch n.Type {
		case tailwind.DeclNode:
			return !strings.Contains(n.Value, "theme(")
		case tailwind.AtRuleNode:
			return !slices.Contains([]string{"apply", "screen", "variants", "responsive"}, n.Name) && !strings.Contains(n.Params, "theme(") && !(n.Name == "media" && screenCall.MatchString(n.Params))
		}
		return true
	})
}

// QuoteOf returns the quote that the strings in a stylesheet have, `"` if there are none.
func (s *Sheet) QuoteOf() string {
	if i := strings.IndexAny(s.Text, `"'`); i >= 0 {
		return s.Text[i : i+1]
	}
	return `"`
}

// LoadsTailwind reports whether the sheet has a rule that loads Tailwind.
func (s *Sheet) LoadsTailwind() bool {
	loads := false
	s.root.WalkAtRules(func(n *tailwind.Node) {
		loads = loads || n.Name == "tailwind" || n.Name == "import" && tailwindImport.MatchString(n.Params)
	})
	return loads
}

var tailwindImport = lazyregexp.New(`^["']tailwindcss(/[^"']*)?["']`)

// Applied adds the class names that the sheet has in `@apply`.
func (s *Sheet) Applied(names map[string]bool) {
	s.root.WalkAtRules(func(n *tailwind.Node) {
		if n.Name == "apply" {
			for _, name := range strings.Fields(n.Params) {
				parts := SplitList(name, ':')
				names[strings.Trim(parts[len(parts)-1], "!")] = true
			}
		}
	})
}

// Classes adds the class names that the sheet has rules for.
func (s *Sheet) Classes(names map[string]bool) {
	s.root.WalkRules(func(n *tailwind.Node) {
		for _, c := range ClassesIn(n.Selector) {
			names[c.Name] = true
		}
	})
}

// Variables adds the values that the sheet gives to custom properties.
func (s *Sheet) Variables(values map[string][]string) {
	s.root.WalkDecls(func(n *tailwind.Node) {
		if strings.HasPrefix(n.Prop, "--") && !slices.Contains(values[n.Prop], n.Value) {
			values[n.Prop] = append(values[n.Prop], n.Value)
		}
	})
}

// Sizes calls visit for each rule that sets the size of the text, and says whether it sets the
// height of the lines too.
func (s *Sheet) Sizes(visit func(hasHeight bool)) {
	s.root.WalkDecls(func(n *tailwind.Node) {
		if n.Prop == "font-size" {
			visit(slices.ContainsFunc(n.Parent.Nodes, func(n *tailwind.Node) bool {
				return n.Prop == "line-height" || n.Name == "apply" && strings.Contains(n.Params, "leading-")
			}))
		}
	})
}

// Applying calls visit for the selector of each rule with an `@apply`, and the classes in that.
func (s *Sheet) Applying(visit func(selector string, classes []string)) {
	s.root.WalkAtRules(func(n *tailwind.Node) {
		if n.Name != "apply" {
			return
		}
		for p := n.Parent; p != nil; p = p.Parent {
			if p.Type == tailwind.RuleNode {
				for _, selector := range p.Selectors() {
					visit(selector, strings.Fields(n.Params))
				}
				break
			}
		}
	})
}

// ---- the changes ----

// Upgrade changes the sheet, and returns its new text. isRoot says that it is the one that
// gets the config.
func (s *Sheet) Upgrade(names Names, r Rules, isRoot bool) string {
	s.fixImports()
	s.upgradeApply(names, r)
	s.replaceScreens(names)
	s.placeGradients(names)
	s.makeUtilities(r.Applied, r.Plain)
	s.addLayers()
	if r.IsLate != nil {
		s.moveLate(r.IsLate)
	}
	s.replaceDirectives(r)
	s.orderLayers()
	s.sort()
	if isRoot {
		s.addConfig(r)
	}
	for _, css := range r.Compatible {
		s.add(compatibleBucket, css)
	}
	s.replaceTheme(names)
	return s.String()
}

// fixImports is migrateImport: an import of a file next to the sheet needs a `./` and its
// extension.
func (s *Sheet) fixImports() {
	s.Imports(func(n *tailwind.Node, name string) {
		if s.exists(name) && !(strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".css")) {
			fixed := name
			if !strings.HasSuffix(fixed, ".css") {
				fixed += ".css"
			}
			if !strings.HasPrefix(fixed, ".") {
				fixed = "./" + fixed
			}
			n.Params = strings.Replace(n.Params, name, fixed, 1)
		}
	})
}

// path returns the file that an import can name.
func (s *Sheet) path(name string) string {
	if !strings.HasSuffix(name, ".css") {
		name += ".css"
	}
	return filepath.Join(filepath.Dir(s.File), filepath.FromSlash(name))
}

func (s *Sheet) exists(name string) bool {
	return !strings.Contains(name, "://") && !strings.HasPrefix(name, "/") && isFile(s.path(name))
}

// upgradeApply is migrateAtApply.
func (s *Sheet) upgradeApply(names Names, r Rules) {
	s.root.WalkAtRules(func(n *tailwind.Node) {
		if n.Name != "apply" {
			return
		}
		words, gaps := spaces.Split(strings.TrimSpace(n.Params), -1), spaces.FindAllStringSubmatch(strings.TrimSpace(n.Params), -1)
		important := false
		if last := words[len(words)-1]; last == "!important" || last == "#{!important}" {
			important, words = true, words[:len(words)-1]
		}
		classes := make([]*Class, len(words))
		for i, word := range words {
			classes[i] = &Class{Name: word}
		}
		for _, e := range r.Elements {
			e.Upgrade(classes, func(_ *Class, message string) { r.Note(message) })
		}
		for _, c := range classes {
			if len(r.Elements) > 0 && !c.Changed && oldOpacity.MatchString(c.Name) {
				c.Replace("") // Tailwind 4 stops at a class that it doesn't know
			}
		}
		var b strings.Builder
		for i, c := range classes {
			for j, word := range strings.Fields(cmpNew(c)) {
				if j > 0 {
					b.WriteString(" ")
				} else if b.Len() > 0 {
					b.WriteString(gaps[i-1][0])
				}
				parts := SplitList(word, ':')
				if last := parts[len(parts)-1]; important && !strings.HasPrefix(last, "!") && !strings.HasSuffix(last, "!") {
					word += "!"
				}
				b.WriteString(names.Class(word))
			}
		}
		if n.Params = strings.TrimSpace(b.String()); n.Params == "" {
			n.Remove()
		}
	})
}

var oldOpacity = lazyregexp.New(`(?:^|[:!-])(?:bg|text|border|divide|ring|placeholder)-opacity-[^:]+$`)

var spaces = lazyregexp.New(`\s+`)

var screenCall = lazyregexp.New(`screen\(([^)]+)\)`)

// replaceScreens is migrateMediaScreen.
func (s *Sheet) replaceScreens(names Names) {
	s.root.WalkAtRules(func(n *tailwind.Node) {
		switch n.Name {
		case "screen":
			n.Name, n.Params = "media", "screen("+strings.TrimSpace(n.Params)+")"
		case "variants": // which made its rules utilities
			n.Name, n.Params = "layer", "utilities"
		}
		if m := screenCall.FindStringSubmatch(n.Params); n.Name == "media" && m != nil {
			screen := strings.Trim(m[1], `"' `)
			if query := names.Screen(screen); query != "" {
				n.Params = strings.Replace(n.Params, m[0], query, 1)
			}
		}
	})
}

// placeGradients gives gradients with the colors of classes a variable for their position.
func (s *Sheet) placeGradients(names Names) {
	s.root.WalkDecls(func(n *tailwind.Node) {
		if strings.HasPrefix(n.Prop, "--") || !strings.Contains(n.Value, "var(--tw-gradient-stops)") {
			return
		}
		if position, image := names.Gradient(n.Value); position != "" && !slices.ContainsFunc(n.Parent.Nodes, func(n *tailwind.Node) bool { return n.Prop == "--tw-gradient-stops" }) {
			n.Value = image
			n.Parent.InsertBefore(n, &tailwind.Node{Type: tailwind.DeclNode, Prop: "--tw-gradient-position", Value: position})
		}
	})
}

// replaceTheme is migrateThemeToVar.
func (s *Sheet) replaceTheme(names Names) {
	for _, nodes := range s.buckets {
		for _, n := range nodes {
			replaceThemeIn(n, names)
		}
	}
}

func replaceThemeIn(n *tailwind.Node, names Names) {
	switch {
	case n.Type == tailwind.DeclNode:
		n.Value = names.Value(n.Value, false)
	case n.Type == tailwind.AtRuleNode && slices.Contains([]string{"media", "custom-media", "container", "supports"}, n.Name):
		n.Params = names.Value(n.Params, true)
	}
	for _, c := range n.Nodes {
		replaceThemeIn(c, names)
	}
}

// moveLate takes rules from the base layer to the one for components.
func (s *Sheet) moveLate(isLate func(selector string) bool) {
	for _, layer := range slices.Clone(s.root.Nodes) {
		if layer.Type != tailwind.AtRuleNode || layer.Name != "layer" || strings.TrimSpace(layer.Params) != "base" {
			continue
		}
		wrapper := tailwind.NewAtRule("layer", "components")
		wrapper.HasBody = true
		var comments []*tailwind.Node
		for _, n := range slices.Clone(layer.Nodes) {
			if n.Type == tailwind.CommentNode {
				comments = append(comments, n)
				continue
			}
			hasLate := false
			n.Walk(func(n *tailwind.Node) bool { // n can be an `@media`
				hasLate = hasLate || n.Type == tailwind.RuleNode && slices.ContainsFunc(n.Selectors(), isLate)
				return !hasLate
			})
			if hasLate || n.Type == tailwind.RuleNode && slices.ContainsFunc(n.Selectors(), isLate) {
				for _, n := range append(comments, n) {
					n.Remove()
					wrapper.Append(n)
				}
			}
			comments = nil
		}
		if len(wrapper.Nodes) == 0 {
			continue
		}
		wrapper.Before, wrapper.BeforeSet = "\n\n", true
		if len(layer.Nodes) == 0 {
			s.root.InsertBefore(layer, wrapper)
			layer.Remove()
			continue
		}
		if i := s.root.Index(layer); i+1 < len(s.root.Nodes) {
			s.root.InsertBefore(s.root.Nodes[i+1], wrapper)
		} else {
			s.root.Append(wrapper)
		}
	}
}

// addLayers is migrateMissingLayers: rules in no layer would win against all that are in one.
// In Tailwind 3 their place decided, so they go into the layer of the rule before them.
func (s *Sheet) addLayers() {
	last, first := s.layers()
	var group []*tailwind.Node
	finish := func() {
		nodes := group
		group = nil
		layer := last
		if layer == "" {
			layer = first
		}
		if layer == "" || !slices.ContainsFunc(nodes, func(n *tailwind.Node) bool { return n.Type != tailwind.CommentNode }) {
			return
		}
		wrapper := tailwind.NewAtRule("layer", layer)
		wrapper.HasBody = true
		s.root.InsertBefore(nodes[0], wrapper)
		wrapper.Before, wrapper.BeforeSet = nodes[0].Before, true
		for _, n := range nodes {
			n.Remove()
			wrapper.Append(n)
		}
	}
	for _, n := range slices.Clone(s.root.Nodes) {
		if n.Type == tailwind.AtRuleNode {
			if layer := loadedLayer(n); layer != "" {
				finish()
				last = layer
				continue
			}
			switch n.Name {
			case "config", "source", "theme", "utility", "custom-variant", "variant", "plugin", "layer", "tailwind":
				finish()
				continue
			case "import":
				finish()
				layer := last
				if layer == "" {
					layer = first
				}
				if layer != "" && !strings.Contains(n.Params, "layer") && !s.exists(nameOf(n)) {
					parts := SplitList(strings.TrimSpace(n.Params), ' ')
					n.Params = strings.Join(slices.Insert(parts, 1, "layer("+layer+")"), " ")
				}
				continue
			}
		}
		if last == "" && len(group) == 0 && (n.Type == tailwind.CommentNode || n.Type == tailwind.AtRuleNode && !n.HasBody) {
			continue // a licence, `@charset`, `@layer a, b;`
		}
		group = append(group, n)
	}
	finish()
}

func nameOf(n *tailwind.Node) string {
	if m := importName.FindStringSubmatch(n.Params); m != nil {
		return m[1] + m[2] + m[3]
	}
	return ""
}

// loadedLayer returns the layer whose rules `@tailwind` or `@import "tailwindcss/…"` loads.
func loadedLayer(n *tailwind.Node) string {
	if n.Type != tailwind.AtRuleNode || n.Name != "tailwind" && n.Name != "import" {
		return ""
	}
	name, isTailwind := strings.CutPrefix(strings.Trim(strings.TrimSpace(n.Params), `"'`), "tailwindcss/")
	if n.Name == "import" && !isTailwind {
		return ""
	}
	switch name = strings.TrimSuffix(name, ".css"); name {
	case "base", "components", "utilities":
		return name
	}
	return ""
}

// replaceDirectives is migrateTailwindDirectives.
func (s *Sheet) replaceDirectives(r Rules) {
	q := r.Quote
	quoted := func(name string) string { return q + name + q }
	prefix := ""
	if r.Prefix != "" {
		prefix = " prefix(" + r.Prefix + ")"
	}
	important := ""
	if r.Important {
		important = " important"
	}
	var base, utilities *tailwind.Node
	var ordered []*tailwind.Node
	var order []string
	s.root.WalkAtRules(func(n *tailwind.Node) {
		if n.Name != "import" && n.Name != "tailwind" && n.Name != "responsive" {
			return
		}
		switch params := strings.Trim(strings.TrimSpace(n.Params), `"'`); {
		case n.Name == "responsive":
			for _, c := range slices.Clone(n.Nodes) {
				n.Parent.InsertBefore(n, c)
			}
			n.Remove()
		case isWhole(n):
			// What it has already, such as `source(none)`, is for version 4
			rest := strings.TrimRight(wholeImport.ReplaceAllString(n.Params, ""), " ")
			for _, option := range []string{prefix, important} {
				if name, _, _ := strings.Cut(strings.TrimSpace(option), "("); !strings.Contains(rest, name) {
					rest += option
				}
			}
			n.Params = quoted("tailwindcss") + rest
		case loadedLayer(n) == "base":
			order, ordered, base = append(order, "base"), append(ordered, n), n
		case loadedLayer(n) == "utilities":
			order, ordered, utilities = append(order, "utilities"), append(ordered, n), n
		case loadedLayer(n) == "components", n.Name == "tailwind" && (params == "screens" || params == "variants"):
			n.Remove()
		}
	})
	var lines []string
	theme := func() {
		if !r.HasTheme {
			lines = append(lines, quoted("tailwindcss/theme")+" layer(theme)"+prefix)
		}
	}
	within := ""
	if utilities != nil {
		within = r.ImportantIn
	}
	switch {
	case within != "":
		theme()
		if base != nil && !r.NoPreflight {
			lines = append(lines, quoted("tailwindcss/preflight")+" layer(base)")
		}
		s.add(utilityBucket, "/* The setting important of Tailwind 3 */\n@layer utilities {\n  "+within+" {\n    @tailwind utilities;\n  }\n}")
	case base != nil && utilities != nil && !r.NoPreflight:
		lines = []string{quoted("tailwindcss") + prefix + important}
	case utilities != nil:
		theme()
		lines = append(lines, quoted("tailwindcss/utilities")+" layer(utilities)"+important)
	case base != nil:
		theme()
		if !r.NoPreflight {
			lines = append(lines, quoted("tailwindcss/preflight")+" layer(base)")
		}
	}
	if len(ordered) == 0 {
		return
	}
	target := importPlace(ordered[0])
	for _, line := range lines {
		target.Parent.InsertBefore(target, statement("import", line))
	}
	for _, n := range ordered {
		n.Remove()
	}
	// Another order than Tailwind's
	if i, j := slices.Index(order, "utilities"), slices.Index(order, "base"); i >= 0 && j > i {
		s.prepend(statement("layer", "theme, components, utilities, base"))
	} else if len(lines) > 1 || within != "" {
		s.prepend(statement("layer", "theme, base, components, utilities"))
	}
}

// orderLayers names the layers before an import that is in one of them: an `@import url(…)
// layer(base)` before Tailwind would make base the first layer, and values of the theme would count
// in place of those that the project gives to `:root`.
func (s *Sheet) orderLayers() {
	isLayered := false
	for _, n := range s.root.Nodes {
		switch {
		case n.Type != tailwind.AtRuleNode:
		case n.Name == "layer":
			return // it has an order
		case n.Name == "import" && isWhole(n):
			if isLayered {
				s.prepend(statement("layer", "theme, base, components, utilities"))
			}
			return
		case n.Name == "import" && layerCall.MatchString(n.Params):
			isLayered = true
		}
	}
}

// prepend puts a rule at the start, where only `@charset` can stand before it.
func (s *Sheet) prepend(n *tailwind.Node) {
	if len(s.root.Nodes) > 1 && s.root.Nodes[0].Name == "charset" {
		s.root.InsertBefore(s.root.Nodes[1], n)
		return
	}
	s.root.Prepend(n)
}

// importPlace is findTargetNode: an `@import` can't come after other rules.
func importPlace(n *tailwind.Node) *tailwind.Node {
	target := n
	nodes := n.Parent.Nodes
	for _, before := range slices.Backward(nodes[:n.Parent.Index(n)]) {
		switch {
		case before.Type == tailwind.RuleNode:
			target = before
		case before.Type != tailwind.AtRuleNode, before.Name == "charset", before.Name == "import", before.Name == "layer" && !before.HasBody:
		default:
			target = before
		}
	}
	return target
}

// statement returns a rule that ends with a semicolon.
func statement(name, params string) *tailwind.Node {
	n := tailwind.NewAtRule(name, params)
	n.HasBody = false
	return n
}
