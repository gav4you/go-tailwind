package tailwind4

import (
	"maps"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of intellisense.ts: the class names and variants that there are, for
// tools that check or complete them. The names are without the prefix that a
// stylesheet can set.

// Prefix returns the prefix that the stylesheet sets, "tw" for tw:flex, or "".
func (c *Compiler) Prefix() string { return c.ds.theme.prefix }

// Corrected reports whether the stylesheet has `@import "go4wind/fixes.css"`, so that the known
// mistakes of Tailwind are corrected in its CSS.
func (c *Compiler) Corrected() bool { return c.ds.corrected }

// HasClass reports whether a class name, with its variants and the prefix, is
// one that Tailwind makes CSS for. It says so too for those that the stylesheet
// excludes with `@source not inline(…)`.
func (c *Compiler) HasClass(class string) bool {
	has, err := false, error(nil)
	func() {
		defer catch(&err)
		has = slices.ContainsFunc(c.ds.parse(class), func(candidate *candidate) bool {
			return slices.ContainsFunc(c.ds.compile(candidate, true), func(r compiledRule) bool {
				return r.count > 0 || c.mistakes.first != nil && len(r.node.nodes) > 0 // one with the mistake
			})
		})
	}()
	return has && err == nil
}

// IsWord reports whether a name is only a word, so that Build does nothing with it: no
// utility has a name that it could begin with. In the files of a project, 19 of 20 names
// are words.
func (c *Compiler) IsWord(name string) bool {
	// A variable of the theme is in the CSS when it is used, and the order of rules can
	// depend on every variant, also on that of a name which is no class
	if _, ok := c.ds.usedVariable(name); ok || strings.Contains(name, ":") {
		return false
	}
	return !c.ds.utilities.mayHave(name) || len(c.ds.parse(name)) == 0
}

// HasSameWords reports whether IsWord always says the same for two stylesheets, because
// their utilities have the same names.
func (c *Compiler) HasSameWords(other *Compiler) bool {
	if c.ds.theme.prefix != other.ds.theme.prefix || c.ds.fixes != other.ds.fixes {
		return false
	}
	for kind, utilities := range c.ds.utilities.byName {
		if !maps.EqualFunc(utilities, other.ds.utilities.byName[kind], func(_, _ []utility) bool { return true }) {
			return false
		}
	}
	return true
}

// ClassList returns the class names that Tailwind suggests in editors: those
// without variants, modifiers and brackets. Of the numbers and fractions that a
// class name can have, it has only the common ones.
func (c *Compiler) ClassList() []string {
	classes := c.suggestedClasses()
	names := make([]string, len(classes))
	for i, class := range classes {
		names[i] = class.name
	}
	return names
}

// suggestedClass is a class name to offer.
type suggestedClass struct {
	name, utility string
	fraction      bool
	modifiers     []string // those that it takes
}

// suggestedClasses is getClassList. Nobody may change what it returns.
func (c *Compiler) suggestedClasses() []*suggestedClass {
	if c.suggested == nil {
		c.suggested = c.classesToSuggest()
	}
	return c.suggested
}

func (c *Compiler) classesToSuggest() []*suggestedClass {
	classes := map[string]*suggestedClass{}
	add := func(name, utility string, fraction bool, modifiers []string) {
		if c.ds.utilities.leavesOut(name) > 0 && !c.HasClass(c.ds.withPrefix(name)) {
			return
		}
		class := classes[name]
		if class == nil {
			class = &suggestedClass{name: name}
			classes[name] = class
		}
		class.utility = utility
		class.fraction = class.fraction || fraction
		for _, m := range modifiers {
			if !slices.Contains(class.modifiers, m) {
				class.modifiers = append(class.modifiers, m)
			}
		}
	}

	u := c.ds.utilities
	static := append(slices.Collect(maps.Keys(fixedUtilities())), slices.Collect(maps.Keys(u.byName[staticUtility]))...)
	for _, name := range static {
		if !slices.Contains(suggestions()["deprecated"], name) && !u.unlisted[name] {
			add(name, name, false, nil)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(u.byName[functionalUtility])) {
		for _, s := range u.suggested(name) {
			class, fraction := s.class(name), suggestedFraction.MatchString(s.value)
			add(class, name, fraction, s.modifiers)
			if s.negative {
				add("-"+class, "-"+name, fraction, s.modifiers)
			}
		}
	}

	// The fractions of a utility come after its other class names
	var groups [][]*suggestedClass
	last := map[string]int{} // the last group of a utility
	fractions := map[string][]*suggestedClass{}
	utility := ""
	for _, class := range slices.SortedFunc(maps.Values(classes), func(a, z *suggestedClass) int { return compare(a.name, z.name) }) {
		if groups == nil || class.utility != utility {
			utility = class.utility
			last[utility] = len(groups)
			groups = append(groups, nil)
		}
		if class.fraction {
			fractions[utility] = append(fractions[utility], class)
		} else {
			groups[last[utility]] = append(groups[last[utility]], class)
		}
	}
	for utility, classes := range fractions {
		groups[last[utility]] = append(groups[last[utility]], classes...)
	}
	return slices.Concat(groups...)
}

var suggestedFraction = lazyregexp.New(`^\d+/\d+$`)

// Variants returns the variants that Tailwind suggests in editors, such as
// `hover`, `group-hover` and `@max-lg`. Those without a value to suggest are in
// it by their names, which can be of no use without one: `data`. Of `@max-*` and
// the like it has the values of a config too, which Tailwind leaves out.
func (c *Compiler) Variants() []string {
	vs := c.ds.variants
	var all []string
	for _, name := range vs.names {
		values := vs.suggestedValues(name)
		if len(values) == 0 {
			all = append(all, name)
		}
		dash := "-"
		if name == "@" {
			dash = ""
		}
		for _, value := range values {
			all = append(all, name+dash+value)
		}
	}
	return all
}

// suggestedValues returns what is offered for a variant with a value.
func (vs *variants) suggestedValues(name string) []string {
	named := func(namespace string) []string {
		var names []string
		for name := range vs.theme.namespace(namespace) {
			if name != itself && name != "" {
				names = append(names, name)
			}
		}
		return names
	}
	suggested := vs.suggested[name]
	switch {
	case suggested != nil:
		return suggested()
	case vs.get(name).kind == compoundVariant:
		with := vs.get(name).compoundsWith
		return slices.DeleteFunc(slices.Clone(vs.names), func(name string) bool { return vs.compoundsOf(name)&with == 0 })
	case name == "aria":
		return strings.Fields("busy checked disabled expanded hidden pressed readonly required selected")
	case name == "min" || name == "max":
		return named("--breakpoint")
	case name == "@" || name == "@min" || name == "@max":
		return named("--container")
	}
	return nil
}
