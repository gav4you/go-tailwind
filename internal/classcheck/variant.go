package classcheck

import (
	"math"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

var variantRenames = renames(`
	xs max-sm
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
`)

// nearVariants returns the variants that v can have been meant as.
func (c *Checker) nearVariants(v string) []string {
	for _, r := range variantRenames {
		if r.from == v && c.hasVariant(r.to) {
			return []string{r.to}
		}
	}
	if inner, ok := strings.CutPrefix(v, "["); ok {
		if fixed := withElement(inner); !strings.Contains(v, "&") && c.hasVariant(fixed) {
			return []string{fixed}
		}
		return nil
	}
	if fixed := strings.ToLower(strings.ReplaceAll(v, "_", "-")); fixed != v && c.hasVariant(fixed) {
		return []string{fixed}
	}
	if kind, n := parseValue(v); kind == size { // 3xl
		best, least := "", math.Inf(1)
		for _, name := range c.variants {
			if kind, m := parseValue(name); kind == size && math.Abs(m-n) < least && c.hasVariant(name) {
				best, least = name, math.Abs(m-n)
			}
		}
		if best != "" {
			return []string{best}
		}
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
		if d > limit || !c.hasVariant(name+rest) {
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
		if c.hasVariant(name) && c.hasVariant(value) { // dark-hover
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
		if s := name + "-[" + value + "]"; c.hasVariant(s) {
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
				if !slices.Contains(c.open, name) && c.hasVariant(name+"-word") {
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
