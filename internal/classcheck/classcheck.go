// Package classcheck judges class names that Tailwind makes no CSS for: is a
// name a slip for one of Tailwind's, and which one, or is it the project's
// own?
package classcheck

import (
	"slices"
	"strings"

	"github.com/gav4you/go-tailwind/tailwind"
)

// Engine is what a Checker asks of Tailwind. *tailwind.Context is one.
type Engine interface {
	// HasClass reports whether a class, with its variants, makes CSS.
	HasClass(class string) bool
	// ClassList returns the classes there are.
	ClassList() []string
	// ClassValue returns the theme's value for a class, "1rem" for p-4, or "".
	ClassValue(class string) string
	// Variants returns the variants there are.
	Variants() []tailwind.VariantInfo
}

// Checker judges classes against one config.
type Checker struct {
	engine    Engine
	prefix    string
	separator string
	known     func(string) bool // the project's own classes

	made     map[string]bool    // HasClass, by class
	judged   map[string]Finding // Judge, by class
	classes  []string           // the class list, with the prefix
	letters  []uint64           // letterSet of each
	roots    map[string]*root
	variants []string // the variants that need no value in brackets
	probe    string   // a class that exists, to try variants on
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

// New returns a Checker for the config that e was made from. known reports
// whether a class is in one of the project's stylesheets.
func New(e Engine, prefix, separator string, known func(string) bool) *Checker {
	c := &Checker{engine: e, prefix: prefix, separator: separator, known: known, made: map[string]bool{}, judged: map[string]Finding{}, classes: e.ClassList(), roots: map[string]*root{}}
	for _, class := range c.classes {
		c.letters = append(c.letters, letterSet(class))
		if c.probe == "" && c.Has(class) {
			c.probe = class
		}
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
	for _, v := range e.Variants() {
		if !v.Arbitrary {
			c.variants = append(c.variants, v.Name)
		}
	}
	return c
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
	made, ok := c.made[class]
	if !ok {
		made = c.engine.HasClass(class)
		c.made[class] = made
	}
	return made
}

// Exists reports whether class does something: Tailwind makes CSS for it, or
// it is the project's own, with or without variants.
func (c *Checker) Exists(class string) bool {
	if c.Has(class) || c.known(class) {
		return true
	}
	variants, name := c.cut(class)
	return len(variants) > 0 && c.known(strings.TrimPrefix(name, "!")) && !slices.ContainsFunc(variants, func(v string) bool { return !c.hasVariant(v) })
}

// hasVariant reports whether v can be put in front of a class.
func (c *Checker) hasVariant(v string) bool {
	return v != "" && c.Has(v+c.separator+c.probe)
}

// Finding is what is wrong with a class.
type Finding struct {
	// Likely is set when the class was meant as Tailwind's, going by how it is
	// written. Without it, the class may well be the project's own.
	Likely bool
	// Variant is the variant that does not exist, "" when the class does not.
	Variant string
	// Suggestions are classes that exist and are close, the closest first.
	Suggestions []string
}

const (
	maxSuggestions = 3
	maxLength      = 500 // of a class that is worth a look: the time it takes grows with its square
)

// Judge says what is wrong with a class that does not exist.
func (c *Checker) Judge(class string) Finding {
	f, ok := c.judged[class]
	if !ok {
		f = c.judge(class)
		c.judged[class] = f
	}
	return f
}

func (c *Checker) judge(class string) Finding {
	if len(class) > maxLength {
		return Finding{}
	}
	if strings.HasPrefix(class, "@") { // @container and @lg:flex, which need a plugin
		return Finding{Likely: true}
	}
	if f := c.repair(class); len(f.Suggestions) > 0 {
		return f
	}
	variants, name := c.cut(class)
	bang := ""
	if strings.HasPrefix(name, "!") {
		bang, name = "!", name[1:]
	}

	// Only Tailwind reads variants and !, so a class that has them is not the
	// project's own.
	f := Finding{Likely: bang != "" || len(variants) > 0}
	exists := c.Has(name) || c.known(name)
	if exists {
		f.Suggestions = []string{name}
	} else {
		f = c.judgeName(name, f.Likely)
	}
	if bad := slices.IndexFunc(variants, func(v string) bool { return !c.hasVariant(v) }); bad >= 0 {
		fixes := c.nearVariants(variants[bad])
		f.Likely = len(fixes) > 0 && f.Likely || c.Has(name)
		if exists {
			f.Variant = variants[bad]
		}
		if len(fixes) == 0 {
			f.Suggestions = nil
			return f
		}
		variants = slices.Clone(variants)
		variants[bad] = fixes[0]
	}
	out := f.Suggestions[:0:0]
	for _, s := range f.Suggestions {
		if s = c.join(variants, bang+s); c.Exists(s) {
			out = append(out, s)
		}
	}
	f.Suggestions = out
	return f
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
