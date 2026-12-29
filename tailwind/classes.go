package tailwind

// Questions about class names, for tools that check or complete them.
// ClassList and Variants follow getClassList and getVariants of tailwindcss
// src/lib/setupContextUtils.js (MIT).

import (
	"maps"
	"slices"
	"strings"
)

// HasClass reports whether class, with its variants, generates CSS.
func (c *Context) HasClass(class string) bool {
	return !c.notClassCache[class] && len(c.resolveMatches(class)) > 0
}

// ClassList returns every class the config and its plugins name, once: no
// variants, no arbitrary values, no opacity modifiers.
func (c *Context) ClassList() []string {
	var out []string
	seen := map[string]bool{}
	add := func(class string) {
		if !seen[class] {
			seen[class] = true
			out = append(out, class)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(c.candidateRuleMap)) {
		for _, e := range c.candidateRuleMap[id] {
			if id == notOnDemand || e.layer != "utilities" && e.layer != "components" {
				continue
			}
			if e.fn == nil {
				add(id)
				continue
			}
			var negative []string
			for key, v := range e.options.values().All() {
				if v == nil {
					continue
				}
				add(formatClass(id, key))
				if e.options.supportsNegativeValues {
					if _, ok := negateValue(v); ok {
						negative = append(negative, formatClass(id, "-"+key))
					}
				}
			}
			for _, class := range negative {
				add(class)
			}
		}
	}
	return out
}

// ClassOrder returns for each class the place of its first rule among those of all of
// them in the stylesheet, or -1 for one without CSS. Tailwind's own marks group and peer
// come first. It is getClassOrder.
func (c *Context) ClassOrder(classes []string) (order []int, err error) {
	defer catchBuildError(&err)
	marks := []string{c.prefixIdentifier("group", true), c.prefixIdentifier("peer", true)}
	places := map[string]int{}
	for i, r := range c.rulesOf(classes) {
		if _, ok := places[r.class]; !ok {
			places[r.class] = i + len(marks)
		}
	}
	order = make([]int, len(classes))
	for i, class := range classes {
		place, ok := places[class]
		if !ok {
			place = slices.Index(marks, class)
		}
		order[i] = place
	}
	return order, nil
}

// ClassRules returns the rules of classes as CSS, in the order of the stylesheet.
func (c *Context) ClassRules(classes []string) (css []string, err error) {
	defer catchBuildError(&err)
	for _, r := range c.rulesOf(classes) {
		css = append(css, r.node.String())
	}
	return css, nil
}

type ruleOfClass struct {
	sortedRule
	class string
}

// rulesOf returns the rules of classes in the order of the stylesheet.
func (c *Context) rulesOf(classes []string) []ruleOfClass {
	known := map[string]bool{}
	names := slices.DeleteFunc(sortCandidates(classes), func(class string) bool {
		was := known[class]
		known[class] = true
		return was || !c.mayMatch(class)
	})
	c.generateRules(names)
	var rules []*sortedRule
	owners := map[*sortedRule]string{}
	for _, class := range names {
		for _, r := range c.candidateRuleCache[class] {
			own := *r // because sortRules can change it
			rules = append(rules, &own)
			owners[&own] = class
		}
	}
	var sorted []ruleOfClass
	for _, r := range c.offs.sortRules(rules) {
		sorted = append(sorted, ruleOfClass{*r, owners[r]})
	}
	return sorted
}

// ClassValue returns the theme's value for a class, such as "1rem" for p-4 and
// -m-4, or "" when the class has none that is a string.
func (c *Context) ClassValue(class string) string {
	for _, mp := range c.resolveMatchedPlugins(class) {
		for _, e := range mp.plugins {
			if e.fn == nil {
				continue
			}
			if v, ok := e.options.values().Get(strings.TrimPrefix(mp.modifier, "-")); ok {
				if s, ok := v.(string); ok {
					return s
				}
			}
		}
	}
	return ""
}

// Ambiguous reports whether a class, written without variants, has no CSS because
// several utilities have this name and can take its value: duration-[1s] can be
// Tailwind's, or from tailwindcss-animate. instead has a class for each of them
// that only sets one property: [transition-duration:1s], [animation-duration:1s].
func (c *Context) Ambiguous(class string) (instead []string, ok bool) {
	if c.HasClass(class) || !c.ambiguous[class] {
		return nil, false
	}
	for _, mp := range c.resolveMatchedPlugins(class) {
		if !isArbitraryValue(mp.modifier) {
			continue
		}
		value := mp.modifier[1 : len(mp.modifier)-1]
		for _, e := range mp.plugins {
			if e.fn == nil {
				continue
			}
			rules := parseObjectStyles(e.fn(mp.modifier, false)...)
			if len(rules) != 1 || len(rules[0].Nodes) != 1 || rules[0].Selector != asClass(strings.TrimPrefix(class, c.cfg.Prefix)) {
				continue
			}
			d := rules[0].Nodes[0]
			same := "[" + d.Prop + ":" + value + "]"
			if d.Value == normalize(value, "") && !strings.HasPrefix(d.Prop, "--") && !slices.Contains(instead, same) && c.HasClass(same) {
				instead = append(instead, same)
			}
		}
	}
	return instead, true
}

// VariantInfo is a variant a class can be written with.
type VariantInfo struct {
	Name string // "hover", "aria-checked", "data"
	// Arbitrary means Name needs a value in brackets: "data" is written
	// data-[state=open]:, never data:.
	Arbitrary bool
}

// Variants returns the registered variants, in order.
func (c *Context) Variants() []VariantInfo {
	var out []VariantInfo
	seen := map[string]bool{}
	for _, name := range c.variantList {
		if seen[name] {
			continue
		}
		seen[name] = true
		o := c.variantOptions[name]
		out = append(out, VariantInfo{Name: name, Arbitrary: o.matchVariant && o.value == nil && !o.Values.Has("DEFAULT")})
	}
	return out
}
