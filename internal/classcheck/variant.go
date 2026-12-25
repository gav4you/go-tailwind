package classcheck

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

var variantRenames = renames(`
	mobile sm
	phone sm
	small sm
	tablet md
	medium md
	desktop lg
	laptop lg
	large lg
	hovered hover
	focused focus
	pressed active
	nth-child odd
	not-first [&:not(:first-child)]
	not-last [&:not(:last-child)]
	not-hover [&:not(:hover)]
	not-focus [&:not(:focus)]
	not-checked [&:not(:checked)]
	not-disabled [&:not(:disabled)]
	not-empty [&:not(:empty)]
	night dark
	dark-mode dark
	supports-backdrop-blur supports-[backdrop-filter]
`)

var breakpointRe = lazyregexp.New(`^(?:max-|min-)?(\d*x[sl]|sm|md|lg)$`)

// lacksBreakpoint returns what the theme would have to have for a variant that
// does not exist: `breakpoint "3xl"` for 3xl and max-3xl. Another breakpoint in
// its place would be a guess, and hidden xs:block is the opposite of hidden
// max-sm:block.
func (c *Checker) lacksBreakpoint(v string) string {
	if m := breakpointRe.FindStringSubmatch(v); m != nil && !c.IsVariant(m[1]) { // Tailwind 3 has no max-lg with some screens
		return `breakpoint "` + m[1] + `"`
	}
	return ""
}

// nearVariants returns the variants that v can have been meant as.
func (c *Checker) nearVariants(v string) []string {
	for _, r := range variantRenames {
		if r.from == v && c.IsVariant(r.to) {
			return []string{r.to}
		}
	}
	if inner, ok := strings.CutPrefix(v, "["); ok {
		if fixed := withElement(inner); !strings.Contains(v, "&") && c.IsVariant(fixed) {
			return []string{fixed}
		}
		return nil
	}
	if fixed := strings.ToLower(strings.ReplaceAll(v, "_", "-")); fixed != v && c.IsVariant(fixed) {
		return []string{fixed}
	}
	typed, rest := v, "" // data and -[state=open], or group-hover and /menu
	if i := strings.IndexAny(v, "[(/"); i > 0 {
		if v[i-1] == '-' {
			i--
		}
		typed, rest = v[:i], v[i:]
	}
	limit := 1.0
	if len(typed) >= 6 {
		limit = 2
	}
	var out []string
	compareTo := func(typed, name, rest string) {
		d := Distance(typed, name, limit)
		if d > limit || !c.IsVariant(name+rest) {
			return
		}
		if d < limit {
			limit, out = d, nil
		}
		if len(out) < maxSuggestions && !slices.Contains(out, name+rest) {
			out = append(out, name+rest)
		}
	}
	for _, name := range c.variants {
		compareTo(typed, name, rest)
		if i := strings.LastIndexByte(name, '-'); i > 0 && strings.HasPrefix(rest, "-") {
			compareTo(typed, name[:i], rest) // min of min-sm
		}
	}
	for i := range typed {
		if typed[i] != '-' {
			continue
		}
		for _, name := range c.openVariants() { // dta-open
			if Distance(typed[:i], name, 1) <= 1 {
				compareTo(typed[:i], name, typed[i:]+rest)
			}
		}
	}
	if len(out) > 0 {
		return out
	}
	for i := 1; i < len(v)-1; i++ {
		if v[i] != '-' {
			continue
		}
		name, value := v[:i], v[i+1:]
		if c.IsVariant(name) && c.IsVariant(value) { // dark-hover
			return []string{name + c.separator + value}
		}
		if strings.HasPrefix(value, "[") {
			continue
		}
		switch name[strings.LastIndexByte(name, '-')+1:] {
		case "data": // data-open, data-state-open
			value = stateRe.ReplaceAllString(value, "$1=")
		case "aria":
			value += "=true"
		case "has": // has-checked, has-data-open, has-data-[state=open]
			if strings.HasPrefix(value, "data-") || strings.HasPrefix(value, "aria-") {
				value = "[" + strings.NewReplacer("[", "", "]", "").Replace(value) + "]"
			} else {
				value = ":" + value
			}
		case "min", "max": // min-768
			if numberRe.MatchString(value) {
				value += "px"
			}
		case "supports":
		default:
			continue
		}
		if s := name + "-[" + value + "]"; c.IsVariant(s) {
			return []string{s}
		}
	}
	return nil
}

// openVariants returns the variants that take any word, as data and aria do in
// Tailwind 4: data-open.
func (c *Checker) openVariants() []string {
	if c.open == nil {
		c.open = []string{}
		for _, name := range c.variants {
			for ; name != ""; name = name[:max(0, strings.LastIndexByte(name, '-'))] {
				if !slices.Contains(c.open, name) && c.IsVariant(name+"-word") {
					c.open = append(c.open, name)
				}
			}
		}
	}
	return c.open
}

var stateRe = lazyregexp.New(`^(state|side|orientation|align)-`)

// withElement completes a selector in brackets that does not say where the
// element itself is, as Tailwind 3 wants: [.dark] is [&.dark], [svg] is
// [&_svg].
func withElement(inner string) string {
	switch {
	case strings.HasPrefix(inner, "data-"), strings.HasPrefix(inner, "aria-"):
		return inner[:5] + "[" + inner[5:] // [data-state=open]
	case inner != "" && (inner[0] == '*' || inner[0] >= 'a' && inner[0] <= 'z'):
		return "[&_" + inner
	}
	return "[&" + inner
}
