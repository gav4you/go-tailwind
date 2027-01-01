package tailwind4

import (
	"maps"
	"slices"
	"strings"
)

// Port of intellisense.ts and of what design-system.ts has for editors.

// Editor says what an editor shows about a stylesheet: the CSS of each class name, the
// names to suggest and the variables of the theme. What it looks up does not change what
// the Compiler builds. It must not be used by more than one goroutine at a time, nor while
// its Compiler is used.
type Editor struct {
	ds       *designSystem
	compiler *Compiler
}

// Editor returns what answers the questions of an editor.
func (c *Compiler) Editor() *Editor { return &Editor{c.ds, c} }

// try calls a function that can throw, and says whether it did not. It can make as much
// CSS as a build, each time.
func (e *Editor) try(f func()) bool {
	made := e.ds.budget.made
	e.ds.budget.max += maxCSS
	defer func() {
		e.ds.budget.max -= maxCSS
		e.ds.budget.made = made
	}()
	var err error
	func() {
		defer catch(&err)
		f()
	}()
	return err == nil
}

// Once calls a function that asks for the CSS of very many class names, such as all those that
// Classes returns. The Editor does not keep what it finds out about them, which is a lot.
func (e *Editor) Once(f func()) { e.ds.once(f) }

// CSS returns the rules for a class name, with its variants and the prefix. It returns
// nil for a name that is not Tailwind's or that the stylesheet excludes.
func (e *Editor) CSS(class string) (rules []*TreeNode) {
	e.try(func() {
		if e.ds.invalid[class] {
			return
		}
		valid := true
		var ast []*node
		for _, r := range e.ds.compileCandidates([]string{class}, true, func(string) { valid = false }) {
			ast = append(ast, r.node)
		}
		if valid {
			rules = treeOf(e.ds.optimizeAST(ast, nil, withoutTracking, e.ds.budget), nil)
		}
	})
	return rules
}

// ClassInfo is a class name to suggest, without variants and the prefix.
type ClassInfo struct {
	Name string
	// Modifiers are what can follow it after a slash, such as 50 in bg-red-500/50.
	Modifiers []string
}

// Excludes reports whether the stylesheet or a config excludes a class, as with
// @source not inline("p-4"). The names that a build has found nothing for are others.
func (e *Editor) Excludes(class string) bool { return e.compiler.start.invalid[class] }

// Classes returns the class names to suggest, as in [Compiler.ClassList].
func (e *Editor) Classes() []ClassInfo {
	suggested := e.compiler.suggestedClasses()
	classes := make([]ClassInfo, len(suggested))
	for i, class := range suggested {
		classes[i] = ClassInfo{class.name, class.modifiers}
	}
	return classes
}

// Roots returns the names of the utilities that take a value, such as p for p-4 and tab for
// @utility tab-*, sorted.
func (e *Editor) Roots() []string {
	u := e.ds.utilities
	roots := slices.Sorted(maps.Keys(u.byName[functionalUtility]))
	return slices.DeleteFunc(roots, func(name string) bool {
		i := u.leavesOut(name + "-")
		return i > 0 && !slices.ContainsFunc(u.byName[functionalUtility][name], func(u utility) bool { return u.after >= i })
	})
}

// VariantInfo is a variant to suggest.
type VariantInfo struct {
	Name string
	// Values are those to suggest after it and a hyphen, but without a hyphen after "@".
	Values []string
	// Arbitrary says that it takes a value in brackets too, as in data-[state=open].
	Arbitrary bool
}

// With is the variant with one of its values.
func (v VariantInfo) With(value string) string {
	if v.Name == "@" {
		return "@" + value
	}
	return v.Name + "-" + value
}

// Variants returns the variants to suggest, in their order in the CSS.
func (e *Editor) Variants() []VariantInfo {
	vs := e.ds.variants
	all := make([]VariantInfo, len(vs.names))
	for i, name := range vs.names {
		all[i] = VariantInfo{name, vs.suggestedValues(name), vs.get(name).kind != staticVariant}
	}
	return all
}

// Selectors returns the selectors and rules that a variant puts around a class, as
// Tailwind 3 wrote them: "&:hover" and "@media (hover: hover)" for not-hover, but
// "@media (hover: hover) { &:hover }" for hover. It returns nil for one that does not
// exist.
func (e *Editor) Selectors(variant string) (selectors []string) {
	e.try(func() {
		v := e.ds.parseVariant(variant)
		n := styleRule(".__placeholder__")
		if v == nil || !e.ds.variants.applyVariant(n, v, 0) {
			return
		}
		isRule := func(n *node) bool { return n.kind == ruleNode || n.kind == atRuleNode }
		walk(&n.nodes, nil, func(n *node, at *visit[*node]) nodeAction {
			if n.kind == atRootNode {
				return nodeAction{kind: walkSkip} // the @property of a variable that before: sets
			}
			if !isRule(n) || slices.ContainsFunc(n.nodes, isRule) {
				return nodeAction{}
			}
			var around, inside []string
			for _, n := range append(at.path(), n) {
				switch {
				case n.kind == atRuleNode:
					around = append(around, n.name+" "+n.params)
				case n.kind == ruleNode && n.selector != "&":
					inside = append(inside, n.selector)
				}
			}
			selector := ""
			for i, s := range slices.Backward(append(around, inside...)) {
				if selector == "" {
					selector = s
				} else {
					selector = s + " { " + selector + " }"
				}
				e.ds.budget.spend(int64(len(selector) + i))
			}
			selectors = append(selectors, selector)
			return nodeAction{}
		})
	})
	return selectors
}

// Variable returns the value of a variable of the theme, which can have the prefix.
func (e *Editor) Variable(name string) (value string, ok bool) {
	t := e.ds.theme
	if t.prefix != "" && strings.HasPrefix(name, "--"+t.prefix) {
		name = t.unprefixKey(name)
	}
	return e.ThemeValue(strings.ReplaceAll(name, `\.`, "."))
}

// ThemeValue returns what --theme() or theme() gives for a path, such as
// "--color-red-500", "--color-red-500 / 50%" or "colors.red.500".
func (e *Editor) ThemeValue(path string) (value string, ok bool) {
	e.try(func() { value, ok = e.ds.resolveThemeValue(path, themeInline) })
	return value, ok
}

// WithoutFunctions returns a value with what --alpha(), --spacing() and theme() stand for in it.
func (e *Editor) WithoutFunctions(value string) string {
	if callsFunction(value) {
		e.try(func() { value = e.ds.substituteFunctionsInValue(value, false) })
	}
	return value
}

// VariableName returns the variable that a path of Tailwind 3's theme stands for:
// "--color-red-500" for "colors.red.500". It is "" if there can be none.
func (e *Editor) VariableName(path string) string {
	name, ok := e.ds.variableName(keyPath(path))
	if !ok {
		return ""
	}
	return "--" + name
}

// Variable is a variable of the theme.
type Variable struct {
	Name, Value string
	Place       *Place // where it is defined; nil for one from a config
}

// Variables returns the variables of the theme, without the prefix, in the order in which
// they are defined.
func (e *Editor) Variables() []Variable {
	var all []Variable
	for name, v := range e.ds.theme.values.all() {
		all = append(all, Variable{name, v.value, v.src})
	}
	return all
}

// ThemeVariants returns the variants without a value that a `@theme` can have values for, such as
// dark, or nil if the stylesheet doesn't turn that on. They are in their order in the CSS.
func (e *Editor) ThemeVariants() (names []string) {
	if !e.compiler.on.theme {
		return nil
	}
	for _, name := range e.ds.variants.names {
		if e.ds.variants.get(name).kind == staticVariant && e.try(func() { e.ds.themePlaces(&themeVariant{name: name}) }) {
			names = append(names, name)
		}
	}
	return names
}

// ThemePart is a part of the page, or a state of it, in which the theme has other values: what
// `@theme dark` is for.
type ThemePart struct {
	Variant  string            // as the stylesheet has it, such as "dark"
	Media    string            // the at-rules, such as "@media (prefers-color-scheme: dark)", or ""
	Selector string            // of the outermost elements in it, or "" for all of the page
	Values   map[string]string // by the name of the variable, with the prefix
}

// ThemeParts returns the parts for which the theme has other values, in the order in which they
// count.
func (e *Editor) ThemeParts() (parts []ThemePart) {
	t := e.ds.theme
	for _, v := range t.variants {
		values := map[string]string{}
		for key, value := range v.values.all() {
			values[t.prefixKey(key)] = e.WithoutFunctions(value.value)
		}
		for _, p := range v.places {
			part := ThemePart{Variant: v.name, Selector: strings.Join(p.tops, ", "), Values: values}
			if p.within == nil {
				part.Selector = ""
			}
			for _, r := range p.atRules {
				part.Media = strings.TrimSpace(part.Media + " " + r.name + " " + r.params)
			}
			parts = append(parts, part)
		}
	}
	return parts
}

// ParseNodes returns the rules and declarations of a stylesheet as they are written, without
// their places.
func ParseNodes(css string) (nodes []*TreeNode, err error) {
	defer catch(&err)
	return treeOf(fixes{}.parseCSS(css), nil), nil
}

// ExpandBraces returns what a pattern with braces stands for, such as the names in
// @source inline("p-{1..3}"). It returns nil for one that is not balanced or stands for too
// much.
func ExpandBraces(pattern string) (all []string) {
	var err error
	defer catch(&err)
	return newBudget(0).expand(pattern, true)
}
