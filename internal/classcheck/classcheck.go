// Package classcheck judges class names that Tailwind makes no CSS for: is a
// name a slip for one of Tailwind's, and which one, or is it the project's
// own?
package classcheck

import (
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// Checker judges classes against one config of Tailwind 3 or one stylesheet of
// Tailwind 4.
type Checker struct {
	version   int
	lead      string // in front of the variants of every class: Tailwind 4's prefix, "tw:"
	prefix    string // in front of the name of every class: Tailwind 3's prefix, "tw-"
	separator string // between the two: ":"

	hasClass   func(class string) bool                        // does a class, with its variants, make CSS?
	classValue func(class string) string                      // the theme's value for a class, "1rem" for p-4, or ""
	ambiguous  func(class string) (instead []string, ok bool) // has it no CSS because several utilities have this name?
	known      func(class string) bool                        // is it one of the project's own?
	leftOut    func(class string) (variable string, ok bool)  // does the theme leave it out?
	variants   []string                                       // all there are
	corrected  bool                                           // are Tailwind's known mistakes corrected?

	// The classes in all of these are without the lead
	list    func() []string // the class list, which takes a while
	classes []string        // the same, once it is needed
	letters []uint64        // letterSet of each
	roots   map[string]*root
	open    []string                           // openVariants
	made    map[string]bool                    // has, by class
	judged  map[string]Finding                 // Judge, by class
	plugins map[string]func(class string) bool // withPlugin, by name
}

// root is the part of a class before its value: p in p-4, bg-red in
// bg-red-500.
type root struct {
	numbers, sizes, fractions []value // in order
}

type value struct {
	text string
	n    float64
}

// Tailwind3 returns a Checker for a config of Tailwind 3 and its Context, which nobody else can
// use then. known reports whether a class is one of the project's own.
func Tailwind3(cfg *tailwind.Config, ctx *tailwind.Context, known func(class string) bool) *Checker {
	c := &Checker{version: 3, prefix: cfg.Prefix, separator: cfg.Separator, made: map[string]bool{},
		hasClass: ctx.HasClass, classValue: ctx.ClassValue, ambiguous: ctx.Ambiguous, known: known, list: ctx.ClassList,
		leftOut: func(string) (string, bool) { return "", false }}
	for _, v := range ctx.Variants() {
		c.variants = append(c.variants, v.Name)
	}
	return c
}

// Tailwind4 returns a Checker for a stylesheet of Tailwind 4.
func Tailwind4(compiled *tailwind4.Compiler, known func(class string) bool) *Checker {
	c := &Checker{version: 4, separator: ":", made: map[string]bool{},
		hasClass: compiled.HasClass, classValue: func(string) string { return "" }, known: known, list: compiled.ClassList, variants: compiled.Variants(), leftOut: compiled.LeftOut,
		corrected: compiled.Corrected(),
		ambiguous: func(string) ([]string, bool) { return nil, false }} // a class has the CSS of all plugins there
	if prefix := compiled.Prefix(); prefix != "" {
		c.lead = prefix + c.separator
	}
	return c
}

// prepare gets the class list, which only a class that does not exist needs.
func (c *Checker) prepare() {
	if c.roots != nil {
		return
	}
	c.roots, c.judged, c.plugins = map[string]*root{}, map[string]Finding{}, map[string]func(string) bool{}
	c.classes = c.list()
	if c.version == 4 {
		for _, class := range c.unlisted() {
			if c.has(class) {
				c.classes = append(c.classes, class)
			}
		}
	}
	for _, class := range c.classes {
		c.letters = append(c.letters, letterSet(class))
		for i := 1; i < len(class); i++ {
			if class[i] == '-' {
				c.addValue(class[:i], class[i+1:])
			}
		}
	}
	for _, r := range c.roots {
		for _, vs := range []*[]value{&r.numbers, &r.sizes, &r.fractions} {
			slices.SortStableFunc(*vs, func(a, b value) int { return compare(a.n, b.n) })
		}
	}
}

func compare(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func (c *Checker) addValue(name, text string) {
	r := c.roots[name]
	if r == nil {
		r = &root{}
		c.roots[name] = r
	}
	kind, n := parseValue(text)
	if vs := r.values(kind); vs != nil {
		*vs = append(*vs, value{text, n})
	}
}

func (r *root) values(kind valueKind) *[]value {
	switch kind {
	case number:
		return &r.numbers
	case size:
		return &r.sizes
	case fraction:
		return &r.fractions
	}
	return nil
}

// Has reports whether Tailwind makes CSS for class.
func (c *Checker) Has(class string) bool {
	class, ok := strings.CutPrefix(class, c.lead)
	return ok && c.has(class)
}

// has is Has for a class without the lead, as all that follows.
func (c *Checker) has(class string) bool {
	made, ok := c.made[class]
	if !ok {
		made = c.hasClass(c.lead + class)
		c.made[class] = made
	}
	return made
}

// Exists reports whether class does something: Tailwind makes CSS for it that
// browsers can use, or it is the project's own.
func (c *Checker) Exists(class string) bool {
	if name, ok := strings.CutPrefix(class, c.lead); ok && (c.has(name) && c.outdated(name) == "" || c.isOwn(name)) {
		return true
	}
	return c.known(class)
}

func (c *Checker) exists(class string) bool { return c.Exists(c.lead + class) }

// isOwn reports whether class is one of the project's own with variants or !.
// Tailwind 3 makes those for the classes in its layers, but Tailwind 4 does not.
func (c *Checker) isOwn(class string) bool {
	if c.version == 4 {
		return false
	}
	variants, name := c.cut(class)
	return c.known(strings.TrimPrefix(name, "!")) && !slices.ContainsFunc(variants, func(v string) bool { return !c.IsVariant(v) })
}

// IsVariant reports whether v can be put in front of a class, as hover and
// data-[side=left] can. It tries v on a class that every config has.
func (c *Checker) IsVariant(v string) bool {
	return v != "" && c.has(v+anyClass(c.separator))
}

// IsFamily reports whether there are classes that start with name and a dash.
func (c *Checker) IsFamily(name string) bool {
	c.prepare()
	return c.roots[name] != nil
}

// Lists reports whether re matches a class of Tailwind's.
func (c *Checker) Lists(re *regexp.Regexp) bool {
	c.prepare()
	return slices.ContainsFunc(c.classes, re.MatchString)
}

func anyClass(separator string) string { return separator + "[color:red]" }

// WithVariants returns a class with each of the variants. Their CSS has the
// classes in it that variants look for: dark, group.
func (c *Checker) WithVariants() []string {
	out := make([]string, len(c.variants))
	for i, v := range c.variants {
		out[i] = c.lead + v + anyClass(c.separator)
	}
	return out
}

// Finding is what is wrong with a class.
type Finding struct {
	// Likely is set when the class was meant as Tailwind's, going by how it is
	// written. Without it, the class may well be the project's own.
	Likely bool
	// Slip is set when it is so few letters away from the first suggestion that
	// it can be nothing else.
	Slip bool
	// Variant is the variant that does not exist, "" when the class does not.
	Variant string
	// Reason says why a class does nothing that is not simply unknown.
	Reason string
	// Lacks is what the theme would have to have for an unknown class: `color
	// "muted"`. Plugin is the plugin that has the class, or its variant, and that
	// is not loaded. Both are "" when they are not the reason.
	Lacks, Plugin string
	// Config is a config that has the class, but that Tailwind 4 does not read.
	Config string
	// Default is set for an unknown class that Tailwind has without a config.
	Default bool
	// Suggestions are classes that exist and are close, the closest first.
	Suggestions []string
	// Cause is what the finding can have in common with others.
	Cause Cause
}

const (
	maxSuggestions = 3
	maxLength      = 500 // of a class that is worth a look: the time it takes grows with its square
)

// Row stands for the element that a class is written in: a row of a table.
const Row = "<tr>"

// Judge says what is wrong with a class that does not exist. others are the
// classes that it is written with, and Row.
func (c *Checker) Judge(class string, others ...string) Finding {
	if variable, ok := c.leftOut(class); ok {
		line := variable + ": initial"
		return Finding{Likely: true, Reason: `has no CSS, because "` + line + `" in the theme leaves it out`, Cause: Cause{Kind: LeftOut, Name: line}}
	}
	c.prepare()
	if f, ok := c.opacity(class, others); ok {
		return c.withCause(class, f)
	}
	if f, ok := c.daisyUI(class, others); ok {
		return c.withCause(class, f)
	}
	f, ok := c.judged[class]
	if !ok {
		if name, ok := strings.CutPrefix(class, c.lead); len(class) > maxLength {
			// It is not known
		} else if !ok {
			f = c.withoutLead(class)
		} else if c.lead != "" && c.known(name) { // tw:btn: the project's own classes have none
			f = Finding{Likely: true, Suggestions: []string{name}}
		} else {
			f = c.judge(name)
			f.Suggestions = c.withLead(f.Suggestions...)
		}
		f = c.withCause(class, f)
		c.judged[class] = f
	}
	return f
}

func (c *Checker) withLead(classes ...string) []string {
	out := slices.Clone(classes)
	for i := range out {
		out[i] = c.lead + out[i]
	}
	return out
}

// withoutLead judges a class that is written without Tailwind 4's prefix, or
// with it in another place: tw:hover:flex as hover:flex, hover:tw:flex or, as
// with Tailwind 3, hover:tw-flex.
func (c *Checker) withoutLead(class string) Finding {
	variants, name := c.cut(class)
	f := Finding{Likely: len(variants) > 0 || strings.Contains(name, "!")}
	prefix := strings.TrimSuffix(c.lead, c.separator)
	if i := slices.Index(variants, prefix); i >= 0 {
		variants, f.Likely = slices.Delete(variants, i, i+1), true
	}
	before, bare, after := c.cutImportant(name)
	sign, bare := cutSign(bare)
	bare, dashed := strings.CutPrefix(bare, prefix+"-")
	if len(variants) > 0 && !c.IsVariant(variants[0]) {
		variants = variants[1:] // the prefix itself is a slip
	}
	if class = c.join(variants, before+sign+bare+after); c.exists(class) {
		f.Suggestions = c.withLead(class)
		f.Likely = f.Likely || dashed // tw-card can be the project's own
	}
	return f
}

// Parts returns the variants of a class, and its name in the ways that a pattern can
// have it: as it is written, and without the !, Tailwind's prefix and the minus.
func (c *Checker) Parts(class string) (variants, names []string) {
	variants, name := c.cut(class)
	_, bare, _ := c.cutImportant(name)
	sign, unprefixed, _ := c.unprefix(bare)
	return variants, []string{name, bare, sign + unprefixed, unprefixed}
}

// cutImportant takes the ! from a class. It is in front of it, or with Tailwind
// 4 behind it.
func (c *Checker) cutImportant(name string) (before, bare, after string) {
	if bare, ok := strings.CutPrefix(name, "!"); ok {
		return "!", bare, ""
	}
	if bare, ok := strings.CutSuffix(name, "!"); ok && c.version == 4 {
		return "", bare, "!"
	}
	return "", name, ""
}

func cutSign(name string) (sign, bare string) {
	if strings.HasPrefix(name, "-") {
		return "-", name[1:]
	}
	return "", name
}

func (c *Checker) judge(class string) Finding {
	if fixed := c.outdated(class); fixed != "" && c.has(class) {
		return Finding{Likely: true, Reason: "does nothing in Tailwind 4", Suggestions: []string{fixed}, Cause: Cause{Kind: Outdated, What: "Tailwind"}}
	}
	if c.version == 3 && strings.HasPrefix(class, "@") { // @container and @lg:flex, which need a plugin
		f := Finding{Likely: true}
		if variant, name, ok := strings.Cut(class, c.separator); !ok {
			f.Plugin = c.plugin(class)
		} else if c.exists(name) {
			f.Variant, f.Plugin = variant, c.variantPlugin(variant)
		}
		return f
	}
	if f := c.repair(class); len(f.Suggestions) > 0 {
		return f
	}
	variants, name := c.cut(class)
	if kept := slices.DeleteFunc(slices.Clone(variants), func(v string) bool { return v == "" }); len(kept) < len(variants) {
		if s := c.join(kept, name); c.has(s) || len(kept) > 0 && c.exists(s) {
			return Finding{Likely: true, Suggestions: []string{s}} // hover::flex
		}
		return Finding{} // :host, std::vector
	}
	before, name, after := c.cutImportant(name)

	// Only Tailwind reads its prefix, variants and !, so a class that has them is
	// not the project's own.
	f := Finding{Likely: c.lead != "" || before+after != "" || len(variants) > 0}
	exists := c.has(name) || c.known(name)
	if exists {
		f.Suggestions = []string{name}
	} else if instead, ok := c.ambiguous(name); ok {
		f = Finding{Likely: true, Reason: "has no CSS, because several utilities have this name", Suggestions: instead}
	} else if property, _ := cutModifier(name); c.version == 3 && property != name && property[0] == '[' && c.has(property) {
		f = Finding{Likely: true, Reason: "has no CSS, because Tailwind 3 takes no / after a property in brackets", Suggestions: []string{property}}
	} else {
		f = c.judgeName(name, f.Likely)
	}
	if bad := slices.IndexFunc(variants, func(v string) bool { return !c.IsVariant(v) }); bad >= 0 {
		fixes, plugin, lacks := c.nearVariants(variants[bad]), c.variantPlugin(variants[bad]), c.lacksBreakpoint(variants[bad])
		if plugin != "" || lacks != "" {
			fixes = nil
		}
		f.Likely = (len(fixes) > 0 || plugin != "" || lacks != "") && f.Likely || c.has(name)
		if exists {
			f.Variant, f.Plugin, f.Lacks = variants[bad], plugin, lacks
		}
		names := f.Suggestions
		f.Suggestions = nil
		for _, fix := range fixes {
			if !exists && Distance(variants[bad], fix, 1) > 1 {
				continue // openai:gpt-5 is not open:pt-5
			}
			variants := slices.Clone(variants)
			variants[bad] = fix
			f.Suggestions = append(f.Suggestions, c.together(variants, before, names, after)...)
		}
		f.Suggestions = f.Suggestions[:min(len(f.Suggestions), maxSuggestions)]
		if !exists && len(f.Suggestions) == 0 && f.Lacks+f.Plugin == "" {
			f.Likely = false // nothing of it is Tailwind's: openai:gpt-5
		}
		return f
	}
	if exists && !c.has(name) {
		f.Reason = `does nothing, because "` + name + `" is not a @utility`
		f.Cause = Cause{Kind: NotUtility, Name: name}
	}
	f.Suggestions = c.together(variants, before, f.Suggestions, after)
	return f
}

// together returns those of the names that exist with the variants and the !.
func (c *Checker) together(variants []string, before string, names []string, after string) []string {
	out := names[:0:0]
	for _, s := range names {
		if s = c.join(variants, before+s+after); c.exists(s) {
			out = append(out, s)
		}
	}
	return out
}

// cut splits a class at the separators that are not in brackets.
func (c *Checker) cut(class string) (variants []string, name string) {
	depth, start := 0, 0
	for i := 0; i < len(class); i++ {
		switch class[i] {
		case '[', '(':
			depth++
			continue
		case ']', ')':
			depth--
			continue
		}
		if depth <= 0 && strings.HasPrefix(class[i:], c.separator) {
			variants = append(variants, class[start:i])
			i += len(c.separator) - 1
			start = i + 1
		}
	}
	return variants, class[start:]
}
