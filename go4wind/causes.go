package go4wind

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/classcheck"
)

const (
	manyProblems = 20 // more than somebody reads one by one
	commonPart   = 5  // a cause of a fifth of them is worth a remark
	mostCauses   = 3
	mostNames    = 6
)

// commonCauses says what most of many problems have in common. Components that were
// copied without their theme can have hundreds of them, and a few colours in the
// stylesheet are all it takes.
func (c *checker) commonCauses(problems int) []string {
	if problems <= manyProblems {
		return nil
	}
	type counted struct {
		classcheck.Cause
		n int
	}
	count := func(all []counted, cause classcheck.Cause, n int) []counted {
		i := slices.IndexFunc(all, func(c counted) bool { return c.Cause == cause })
		if i < 0 {
			i, all = len(all), append(all, counted{cause, 0})
		}
		all[i].n += n
		return all
	}
	most := func(all []counted) []counted {
		slices.SortStableFunc(all, func(a, b counted) int { return b.n - a.n })
		return all
	}

	// Colours that the theme lacks go into it together, whatever their names are.
	// Two wrong classes have nothing in common.
	var names, groups []counted
	for _, cause := range c.causes {
		if cause.Kind != classcheck.NoCause {
			names = count(names, cause, 1)
		}
	}
	group := func(cause classcheck.Cause) classcheck.Cause {
		if cause.Kind != classcheck.Wrong && cause.Kind != classcheck.NotLoaded && cause.Kind != classcheck.NotRead {
			cause.Name = ""
		}
		return cause
	}
	for _, name := range most(names) {
		groups = count(groups, group(name.Cause), name.n)
	}

	var out []string
	for _, g := range most(groups) {
		if g.n*commonPart < problems || len(out) == mostCauses {
			break
		}
		var of []string
		for _, name := range names {
			if group(name.Cause) == g.Cause {
				of = append(of, `"`+name.Name+`"`)
			}
		}
		how := fmt.Sprintf("%d of the %d problems have", g.n, problems)
		if g.n == problems {
			how = fmt.Sprintf("all %d problems have", problems)
		}
		out = append(out, how+" one cause: "+c.explain(g.Cause, of))
	}
	return out
}

// explain says what is wrong with some classes, or with what they need. names are
// in quotes.
func (c *checker) explain(cause classcheck.Cause, names []string) string {
	s, is := "", "is"
	if len(names) > 1 {
		s, is = "s", "are"
	}
	list := join(names, mostNames)
	switch cause.Kind {
	case classcheck.ThemeLacks:
		where := ""
		if c.plugins != "" {
			where = " in " + display(c.plugins)
		}
		return "the theme" + where + " lacks the " + cause.What + s + " " + list
	case classcheck.NotLoaded:
		if c.plugins != "" {
			return display(c.plugins) + " doesn't load the plugin " + cause.Name
		}
		return "the plugin " + cause.Name + " is not loaded"
	case classcheck.NotRead:
		return "Tailwind 4 doesn't read " + cause.Name
	case classcheck.Outdated:
		return list + " " + is + " from an older version of " + cause.What
	case classcheck.NotUtility:
		return list + " " + is + " no @utility, and only those work with variants"
	case classcheck.NoAlpha:
		return "the color" + s + " " + list + " " + is + " written without <alpha-value>"
	case classcheck.LeftOut:
		return "the theme leaves the classes out, with " + list
	}
	return "there is no " + cause.What + " " + list
}

// join lists names in a sentence, and says how many more there are.
func join(names []string, most int) string {
	n := len(names)
	switch {
	case n == 1:
		return names[0]
	case n > most+1:
		return strings.Join(names[:most], ", ") + fmt.Sprintf(" and %d more", n-most)
	}
	return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
}
