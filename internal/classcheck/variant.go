package classcheck

import (
	"regexp"
	"slices"
	"strings"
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
	limit := 1.0
	if len(v) >= 6 {
		limit = 2
	}
	var out []string
	for _, name := range c.variants {
		d := Distance(v, name, limit)
		if d > limit || !c.hasVariant(name) {
			continue
		}
		if d < limit {
			limit, out = d, nil
		}
		if len(out) < maxSuggestions && !slices.Contains(out, name) {
			out = append(out, name)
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

var stateRe = regexp.MustCompile(`^(state|side|orientation|align)-`)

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
