package intellisense

import (
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// System is what an editor asks about the Tailwind of a project, of version 3 or 4. It must
// not be used by more than one goroutine at a time.
type System struct {
	Version   int
	Values    Values
	Separator string // ":" between two variants, or what the config for Tailwind 3 has
	// Prefix is what the class names of the project start with: "tw:" with Tailwind 4 and
	// "tw-" with Tailwind 3.
	Prefix string
	Indent string // for the CSS that an editor shows

	// CSS returns the rules for a class name as it is in a page, or nil.
	CSS func(class string) []*tailwind4.TreeNode
	// Sheet returns the stylesheet of the project as a build without class names makes it. It is
	// nil where nobody needs to know what the variables in it are.
	Sheet func() string
	// Used returns in how many files of the project a class is. Its name has neither variants nor
	// the prefix of Tailwind 4. It is nil where nobody has counted them.
	Used func(name string) int

	three *tailwind.Editor
	four  *tailwind4.Editor

	excludes func(class string) bool // nil if the project excludes none

	classes  []Class
	variants []Variant
	own      map[string]string // see SetOwn

	// What was asked for already
	knownVariants map[string]bool
	colors        map[string]string // see colorOf
	all           []name            // see names
	listed        map[string]bool   // the classes in all
	rankings      [AfterOthers + 1]*ranking
	values        []themeValue // see themeValues
	gone          map[string][]string
	sheet         []*tailwind4.TreeNode // see built
	outside       map[string][]themed   // see setOutside
	inThemes      map[string][]themed   // see themes
	inTheme       map[string]bool       // see themeName
	entries       []entry               // see everyName
	meanings      map[string]*meaning   // of Tailwind's classes, which SetOwn does not change
	inlined       map[string]string     // see expand; only while withSets asks about all classes
	hexes         map[string]withHexes  // see comparable; the same
	roots         map[string][]string
	settings      map[pagePart]map[setting][]*entry // see setIn
	table         *variantTable                     // see knownFrom

	// shorter returns the shortest form of a variant: nth-3 for [&:nth-child(3)]. It is nil for
	// Tailwind 3.
	shorter func(variant string) string
}

// For3 returns the System of a config and a stylesheet for Tailwind 3.
func For3(cfg *tailwind.Config, e *tailwind.Editor) *System {
	var excludes func(class string) bool
	if len(cfg.Blocklist) > 0 {
		excludes = func(class string) bool { return slices.Contains(cfg.Blocklist, class) }
	}
	return &System{
		excludes: excludes,
		Version:  3, Values: Values{Pixels: true, Root: 16}, Separator: cfg.Separator, Prefix: cfg.Prefix, Indent: "  ", three: e,
		CSS: func(class string) []*tailwind4.TreeNode {
			if root := e.CSS(class); root != nil {
				return nodes3(root.Nodes)
			}
			return nil
		},
	}
}

// For4 returns the System of a stylesheet for Tailwind 4.
func For4(c *tailwind4.Compiler) *System {
	e := c.Editor()
	prefix := c.Prefix()
	if prefix != "" {
		prefix += ":"
	}
	var z *tailwind4.Canonicalizer
	return &System{
		Version: 4, Values: Values{Variable: e.Variable, Others: othersIn(e.ThemeParts()), Pixels: true, Root: 16}, Separator: ":", Prefix: prefix, Indent: "  ", four: e, CSS: e.CSS, excludes: e.Excludes,
		shorter: func(variant string) string {
			if z == nil {
				z = c.Canonicalizer(tailwind4.CanonicalizeOptions{})
			}
			return z.Variant(variant)
		},
	}
}

// othersIn returns the function for Values.Others.
func othersIn(parts []tailwind4.ThemePart) func(name string) []OtherValue {
	if len(parts) == 0 {
		return nil
	}
	return func(name string) (others []OtherValue) {
		for _, part := range parts {
			if value, ok := part.Values[name]; ok && (len(others) == 0 || others[len(others)-1].Variant != part.Variant) {
				others = append(others, OtherValue{part.Variant, value})
			}
		}
		return others
	}
}

// nodes3 returns the nodes of Tailwind 3 as those of Tailwind 4, without their places.
func nodes3(nodes []*tailwind.Node) []*tailwind4.TreeNode {
	var out []*tailwind4.TreeNode
	for _, n := range nodes {
		switch n.Type {
		case tailwind.RuleNode:
			out = append(out, &tailwind4.TreeNode{Type: "rule", Selector: n.Selector, Nodes: nodes3(n.Nodes)})
		case tailwind.AtRuleNode:
			out = append(out, &tailwind4.TreeNode{Type: "atrule", Name: n.Name, Params: n.Params, Nodes: nodes3(n.Nodes)})
		case tailwind.DeclNode:
			out = append(out, &tailwind4.TreeNode{Type: "decl", Prop: n.Prop, Value: n.Value, Important: n.Important})
		}
	}
	return out
}

// Color returns the color that a class name stands for.
func (s *System) Color(class string) (color ClassColor, ok bool) {
	if s.Version == 4 && Colorless(strings.TrimPrefix(class, s.Prefix)) {
		return color, false
	}
	return s.Values.ColorOf(s.declarations(s.CSS(class)))
}

func (s *System) declarations(nodes []*tailwind4.TreeNode) []Declaration {
	if s.Version == 4 {
		return Declarations(nodes)
	}
	var all []Declaration
	for _, n := range nodes {
		if n.Type == "decl" {
			all = append(all, Declaration{n.Prop, n.Value})
		}
		all = append(all, s.declarations(n.Nodes)...)
	}
	return all
}

// Rules returns the nodes without what is only there to set variables up.
func (s *System) Rules(nodes []*tailwind4.TreeNode) []*tailwind4.TreeNode {
	return slices.DeleteFunc(slices.Clone(nodes), func(n *tailwind4.TreeNode) bool {
		return s.Version == 4 && n.Type == "atrule" && n.Name == "property"
	})
}

// Detail returns what a class does in one line: its declarations, or how many rules it has.
func (s *System) Detail(nodes []*tailwind4.TreeNode) string {
	rules := 0
	if s.Version == 3 {
		rules = countRules(nodes)
	} else {
		for _, n := range nodes {
			if n.Type == "rule" {
				rules++
			}
		}
	}
	switch {
	case rules == 0:
		return ""
	case rules > 1:
		return strconv.Itoa(rules) + " rules"
	case s.Version == 4:
		return s.Values.Line(Declarations(nodes))
	}
	parts := make([]string, 0, 4)
	for _, d := range s.declarations(nodes) {
		parts = append(parts, d.Property+": "+s.Values.Inlined(d.Value)+";")
	}
	return strings.Join(parts, " ")
}

func countRules(nodes []*tailwind4.TreeNode) (n int) {
	for _, node := range nodes {
		if node.Type == "rule" {
			n++
		}
		n += countRules(node.Nodes)
	}
	return n
}

// Class is a class name to suggest, without variants and the prefix of Tailwind 4.
type Class struct {
	Name      string
	Modifiers []string // what can follow it after a slash
}

// Classes returns the class names to suggest.
func (s *System) Classes() []Class {
	if s.classes == nil && s.three != nil {
		for _, c := range s.three.Classes() {
			s.classes = append(s.classes, Class(c))
		}
	} else if s.classes == nil {
		for _, c := range s.four.Classes() {
			s.classes = append(s.classes, Class(c))
		}
	}
	return s.classes
}

// Variant is one to suggest.
type Variant struct {
	Name  string // without a value: hover, or group for group-hover
	Value string // "" for none
	// Written is how it is in a class name, without the separator. It is group-[] for one
	// that takes any value in brackets.
	Written   string
	Arbitrary bool
}

// Variants returns the variants to suggest, in their order.
func (s *System) Variants() []Variant {
	if s.variants != nil {
		return s.variants
	}
	add := func(v Variant) { s.variants = append(s.variants, v) }
	if s.three != nil {
		for _, info := range s.three.ShownVariants() {
			if info.Arbitrary {
				add(Variant{info.Name, "", info.With("[]"), true})
			} else {
				add(Variant{info.Name, "", info.Name, false})
			}
			for _, value := range info.Values {
				add(Variant{info.Name, value, info.With(value), false})
			}
		}
		return s.variants
	}
	for _, info := range s.four.Variants() {
		if info.Arbitrary {
			add(Variant{info.Name, "", info.With("[]"), true})
		}
		if len(s.four.Selectors(info.Name)) > 0 {
			add(Variant{info.Name, "", info.Name, false})
		}
		for _, value := range info.Values {
			add(Variant{info.Name, value, info.With(value), false})
		}
	}
	return s.variants
}

// rawSelectors returns what a variant puts around a class.
func (s *System) rawSelectors(v Variant) []string {
	switch {
	case v.Arbitrary:
		return nil
	case s.three != nil:
		return s.three.Selectors(v.Written)
	}
	return s.four.Selectors(v.Written)
}

// Selectors is rawSelectors with the pixels of its sizes.
func (s *System) Selectors(v Variant) (selectors []string) {
	selectors = slices.Clone(s.rawSelectors(v))
	for i, selector := range selectors {
		selectors[i] = s.Values.AnnotatedSelector(selector)
	}
	return selectors
}
