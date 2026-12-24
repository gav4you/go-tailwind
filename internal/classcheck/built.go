package classcheck

import (
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// counted are the roots that a project can also number things of its own with:
// tab-1, row-2.
var counted = set(`col order row tab`)

var countedRe = lazyregexp.New(`^([a-z]+)-\d+$`)

// CanBeName reports whether a class that Tailwind has can as well be a name
// that a project gives to something, such as tab-1.
func (c *Checker) CanBeName(class string) bool {
	_, bare, _ := c.unprefix(strings.TrimPrefix(class, c.lead))
	m := countedRe.FindStringSubmatch(bare)
	return m != nil && counted[m[1]]
}

// Unknown stands for the parts of a name that are only known at run time.
const Unknown = "\x00"

// samples are values that a class with brackets can have.
var samples = [...]string{"1", "1px", "50%", "red"}

// Fits reports whether a name with Unknown in it can only be meant as a class of
// Tailwind's, whatever stands there: bg-?-500 or grid-cols-?, but not text-?,
// which can be a name of the project's own, and not p-4?. class is one that it
// can be.
func (c *Checker) Fits(name string) (class string, ok bool) {
	for i := range len(name) {
		if name[i:i+1] == Unknown && (i == 0 || strings.IndexByte("-:/[(,_#", name[i-1]) < 0) {
			return "", false
		}
	}
	name, ok = strings.CutPrefix(name, c.lead)
	variants, name := c.cut(name)
	if !ok || slices.ContainsFunc(variants, func(v string) bool { return !c.IsVariant(v) }) {
		return "", false
	}
	before, name, after := c.cutImportant(name)
	if strings.Contains(name, "[") {
		for _, s := range samples {
			if class = strings.ReplaceAll(name, Unknown, s); c.has(class) {
				return c.lead + c.join(variants, before+class+after), true
			}
		}
		return "", false
	}
	c.prepare()
	re, class := Pattern(name), ""
	for _, listed := range c.classes {
		if !re.MatchString(listed) {
			continue
		}
		if _, bare, _ := c.unprefix(listed); len(variants) == 0 && !looksLikeTailwind(bare) {
			return "", false
		}
		class = listed
	}
	if class == "" {
		return "", false
	}
	return c.lead + c.join(variants, before+class+after), true
}

// Pattern matches the classes that a name with Unknown in it can be.
func Pattern(name string) *regexp.Regexp {
	return regexp.MustCompile("^" + strings.ReplaceAll(regexp.QuoteMeta(name), Unknown, `\S+`) + "$")
}
