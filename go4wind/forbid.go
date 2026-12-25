package go4wind

import (
	"regexp"
	"slices"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// rule is a pattern of CheckOptions.Forbid, or one of Ignore that makes an
// exception to those.
type rule struct {
	pattern  string
	variants []*regexp.Regexp // dark in dark:*
	name     *regexp.Regexp
}

func (c *checker) rules(patterns []string) []rule {
	var out []rule
	for _, p := range patterns {
		variants, names := c.Parts(p)
		r := rule{pattern: p, name: matching(names[0])}
		for _, v := range variants {
			r.variants = append(r.variants, matching(v))
		}
		out = append(out, r)
	}
	return out
}

// isFor reports whether a class with these parts is one of the pattern's. It can
// have more variants than that names.
func (r rule) isFor(variants, names []string) bool {
	for _, v := range r.variants {
		if !slices.ContainsFunc(variants, v.MatchString) {
			return false
		}
	}
	return slices.ContainsFunc(names, r.name.MatchString)
}

// forbidden returns the pattern that forbids a class. ok is false when none does.
func (c *checker) forbidden(class string) (pattern string, ok bool) {
	if len(c.forbid) == 0 {
		return "", false
	}
	variants, names := c.Parts(class)
	i := slices.IndexFunc(c.forbid, func(r rule) bool { return r.isFor(variants, names) })
	if i < 0 || c.isIgnored(class) {
		return "", false
	}
	return c.forbid[i].pattern, true
}

// isIgnored reports whether CheckOptions.Ignore has a pattern for a class.
func (c *checker) isIgnored(class string) bool {
	if len(c.allow) == 0 {
		return false
	}
	variants, names := c.Parts(class)
	return slices.ContainsFunc(c.allow, func(r rule) bool { return r.isFor(variants, names) })
}

// atBracketRe matches the classes that start with a bracket, [color:red] and
// [&_svg]:flex.
var atBracketRe = lazyregexp.New(`^!?\[(?:[\w-]+:|.*\]:[-!\[a-z*@])`)

// isCode reports whether a word is a piece of code with brackets and no class:
// [size, in :class="[size, color]", or the selector [data-side='left'].
func isCode(word string) bool {
	return regexpRe.MatchString(word) || bracketRe.MatchString(word) && !atBracketRe.MatchString(word)
}
