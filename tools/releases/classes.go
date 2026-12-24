package main

import (
	"cmp"
	"slices"
	"strings"

	"github.com/gav4you/go-tailwind/internal/recorded"
)

// A group is a set of class names in a list that are not the same as Tailwind's
// and look alike.
type group struct {
	Like string // such as "bg-…" or "…-[1px]", or empty for the rest
	// Count of the Of class names that look like this are not the same. Some of
	// them can be in a group before this one too.
	Count, Of int
	Example   recorded.Difference
}

// groupClasses says what the class names of a list that differ have in common:
// a change in Tailwind is often about one utility, or one kind of value. It also
// counts them.
func groupClasses(classes []string, differences []recorded.Difference) (count int, groups []group) {
	const most = 25
	first := map[string]recorded.Difference{} // of each class name
	var differ []string
	rest := group{}
	for _, d := range differences {
		if d.Class == "" { // a rule that is not for one of the class names
			rest.Example = d
			rest.Count++
			continue
		}
		if _, ok := first[d.Class]; !ok {
			first[d.Class] = d
			differ = append(differ, d.Class)
		}
	}
	count = rest.Count + len(differ)

	countLooks := func(classes []string) map[string]int {
		n := map[string]int{}
		for _, c := range classes {
			for _, look := range looks(c) {
				n[look]++
			}
		}
		return n
	}
	all, differing := countLooks(classes), countLooks(differ)
	// Each time, the look that says most about what is left
	for len(differ) > 0 && len(groups) < most {
		left := countLooks(differ)
		best := ""
		better := func(look string) int {
			// The change is about the look when it has most of them
			about := func(look string) int {
				if 2*differing[look] >= all[look] {
					return 1
				}
				return 0
			}
			return cmp.Or(about(look)-about(best), left[look]-left[best], len(look)-len(best), strings.Compare(best, look))
		}
		for look := range left {
			if best == "" || better(look) > 0 {
				best = look
			}
		}
		if left[best] < 2 {
			break
		}
		g := group{Like: best, Count: differing[best], Of: all[best]}
		differ = slices.DeleteFunc(differ, func(c string) bool {
			if !slices.Contains(looks(c), best) {
				return false
			}
			if g.Example.Class == "" || len(c) < len(g.Example.Class) {
				g.Example = first[c]
			}
			return true
		})
		groups = append(groups, g)
	}
	if len(differ) > 0 {
		rest.Count += len(differ)
		rest.Example = first[differ[0]]
	}
	if rest.Count > 0 {
		rest.Of = rest.Count
		groups = append(groups, rest)
	}
	return count, groups
}

// looks returns the ways in which other class names can be like this one.
func looks(class string) (out []string) {
	parts := splitOutside(class, ':')
	utility := parts[len(parts)-1]
	for _, variant := range parts[:len(parts)-1] {
		out = append(out, variant+":…")
		if name, value := splitValue(variant); value != "" {
			out = append(out, name+"-…:…", "…-"+value+":…")
		}
	}
	bare := strings.TrimPrefix(strings.TrimPrefix(utility, "!"), "-")
	if utility != bare {
		out = append(out, strings.TrimSuffix(utility, bare)+"…")
	}
	if with := splitOutside(bare, '/'); len(with) > 1 {
		out = append(out, "…/"+with[len(with)-1])
		bare = strings.Join(with[:len(with)-1], "/")
	}
	if property, _, ok := strings.Cut(bare, ":"); ok && bare[0] == '[' {
		return append(out, property+":…]")
	}
	if name, value := splitValue(bare); value != "" {
		return append(out, name+"-…", "…-"+value)
	}
	return append(out, bare)
}

// splitValue splits a utility or a variant into its name and its value, which is
// in brackets or comes after the last dash.
func splitValue(s string) (name, value string) {
	at := strings.LastIndexByte(s, '-')
	for _, open := range []string{"-[", "-("} {
		if i := strings.Index(s, open); i >= 0 {
			at = i
			break
		}
	}
	if at <= 0 {
		return s, ""
	}
	return s[:at], s[at+1:]
}

// splitOutside splits at a character, but not inside brackets.
func splitOutside(s string, at byte) (parts []string) {
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\':
			i++
		case c == '[' || c == '(' || c == '{':
			depth++
		case c == ']' || c == ')' || c == '}':
			depth--
		case c == at && depth == 0:
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}
