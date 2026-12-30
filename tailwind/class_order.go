package tailwind

import "slices"

// ClassOrder returns the place of each class name in the order that Tailwind recommends,
// which is the one that their rules have in a stylesheet, or -1 for a name that is not
// Tailwind's. It goes by the config with its plugins, and knows nothing of the classes in
// your stylesheets.
//
// It is getClassOrder of setupContextUtils.js. For two arbitrary values of one property, such
// as `[color:red]` and `[color:blue]`, Tailwind goes by the one that it saw first, which can be
// in another list. Here the order is that of a build.
func (c *Context) ClassOrder(classes []string) (order []int, err error) {
	defer catchBuildError(&err) // from a plugin
	sorted := slices.Clone(classes)
	slices.SortFunc(sorted, func(a, b string) int {
		switch {
		case a == b:
			return 0
		case utf16Less(a, b):
			return -1
		}
		return 1
	})
	sorted = slices.Compact(sorted)
	c.generateRules(sorted)
	var rules []*sortedRule
	names := map[*sortedRule]string{}
	for i, class := range sorted {
		for _, r := range c.candidateRuleCache[class] {
			r = &sortedRule{sort: r.sort}
			if r.sort.arbitrary == 1 {
				r.sort.index = int64(i)
			}
			rules = append(rules, r)
			names[r] = class
		}
	}

	// These can have no rules, and are before all others that Tailwind knows
	place := map[string]int{}
	known := c.withoutRules()
	for _, r := range c.offs.sortRules(rules) {
		if _, ok := place[names[r]]; !ok {
			place[names[r]] = len(known) + len(place)
		}
	}
	order = make([]int, len(classes))
	for i, class := range classes {
		if at, ok := place[class]; ok {
			order[i] = at
		} else {
			order[i] = slices.Index(known, class)
		}
	}
	return order, nil
}

// withoutRules returns the classes that Tailwind looks for in the variants dark, group and
// peer. The setting darkMode can have another selector for the first one, and Tailwind takes it
// for the name of a class.
func (c *Context) withoutRules() []string {
	dark := "dark"
	if _, selector := c.cfg.darkMode(); selector != ".dark" {
		dark = jsString(selector)
	} else if list, ok := c.cfg.DarkMode.([]any); ok && len(list) > 1 {
		dark = ".dark"
	}
	return []string{c.cfg.Prefix + dark, c.cfg.Prefix + "group", c.cfg.Prefix + "peer"}
}
