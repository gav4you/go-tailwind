package tailwind4

import (
	"slices"
	"strings"
)

// Tailwind has nothing like this. After `@import "go4wind/theme.css"` a theme can leave
// utilities out, in the way that it leaves out colors:
//
//	@theme {
//		--utility-container: initial;
//		--utility-float-*: initial;
//	}
//
// These are the ones that are there already: Tailwind's own, those of plugins, and those that
// the stylesheet defines above it. A `@utility container { … }` below it counts, so a project
// can have its own under a name that Tailwind uses.

const utilityNamespace = "--utility-"

// readLeftOut reads a variable of the theme. It reports whether it is one of these.
func (s *stylesheet) readLeftOut(n *node) bool {
	pattern, ok := strings.CutPrefix(unescape(n.property), utilityNamespace)
	if !ok || !s.on.theme {
		return false
	}
	switch {
	case n.value != "initial":
		throw("`%s` can only be `initial`, which leaves utilities out.", n.property)
	case pattern == "" || len(segment(pattern, ':')) > 1:
		throw("`%s` has to end in the name of a utility, without variants.", n.property)
	}
	s.customUtilities = append(s.customUtilities, customUtility{n, pattern})
	return true
}

// leaveOut leaves the utilities out that fit a pattern. It reports whether there are any.
func (ds *designSystem) leaveOut(pattern string) (found bool) {
	found = ds.isFor(pattern)
	ds.utilities.leftOut = append(ds.utilities.leftOut, pattern)
	return found
}

// isFor reports whether there can be a class name that fits a pattern.
func (ds *designSystem) isFor(pattern string) bool {
	start, _, isOpen := strings.Cut(pattern, "*")
	if !isOpen {
		// Not with parse, which remembers what a later `@utility` can change
		return slices.ContainsFunc(ds.parseCandidate(ds.withPrefix(pattern)), func(c *candidate) bool { return len(ds.utilities.compile(c)) > 0 })
	}
	u := ds.utilities
	for name := range fixedUtilities() {
		if fitsName(pattern, name) {
			return true
		}
	}
	for name := range u.byName[staticUtility] {
		if fitsName(pattern, name) {
			return true
		}
	}
	for name := range u.byName[functionalUtility] {
		if name += "-"; strings.HasPrefix(start, name) || strings.HasPrefix(name, start) {
			return true
		}
	}
	return false
}

// withPrefix returns a class name with the prefix that the stylesheet sets.
func (ds *designSystem) withPrefix(class string) string {
	if ds.theme.prefix == "" {
		return class
	}
	return ds.theme.prefix + ":" + class
}

// fitsName reports whether a name fits a pattern, where a `*` stands for any text.
func fitsName(pattern, name string) bool {
	start, rest, isOpen := strings.Cut(pattern, "*")
	name, ok := strings.CutPrefix(name, start)
	if !ok || !isOpen {
		return ok && name == ""
	}
	for {
		var next string
		if next, rest, isOpen = strings.Cut(rest, "*"); !isOpen {
			return strings.HasSuffix(name, next)
		}
		i := strings.Index(name, next)
		if i < 0 {
			return false
		}
		name = name[i+len(next):]
	}
}

// leavesOut returns the last pattern that a class name fits, as how many there are up to it.
// 0 means that it fits none. The name is without its variants. `m-*` is for `-m-4` too, and
// `bg-red-500` for `bg-red-500/50`.
func (u *utilities) leavesOut(name string) int {
	if len(u.leftOut) == 0 || strings.HasPrefix(name, "[") { // `[color:red]` is no utility
		return 0
	}
	names := []string{name}
	if base := segment(name, '/')[0]; base != name {
		names = append(names, base)
	}
	for _, name := range names {
		if bare, ok := strings.CutPrefix(name, "-"); ok {
			names = append(names, bare)
		}
	}
	for i, p := range slices.Backward(u.leftOut) {
		if slices.ContainsFunc(names, func(name string) bool { return fitsName(p, name) }) {
			return i + 1
		}
	}
	return 0
}

// name returns a class name without its variants and the `!`.
func (c *candidate) name() string {
	parts := segment(c.raw, ':')
	return strings.Trim(parts[len(parts)-1], "!")
}

// LeftOut returns what in the theme is the reason why a class name makes no CSS, such as
// "--utility-float-*".
func (c *Compiler) LeftOut(class string) (variable string, ok bool) {
	u := c.ds.utilities
	if len(u.leftOut) == 0 || c.HasClass(class) {
		return "", false
	}
	_, name, ok := c.ds.readVariants(class)
	if !ok {
		return "", false
	}
	i := u.leavesOut(strings.Trim(name, "!"))
	if i == 0 {
		return "", false
	}
	return utilityNamespace + u.leftOut[i-1], true
}
