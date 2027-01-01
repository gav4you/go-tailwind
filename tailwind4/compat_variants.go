package tailwind4

import (
	"math"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/tailwind"
)

// Port of compat/screens-config.ts, compat/theme-variants.ts,
// compat/dark-mode.ts and compat/container.ts: what a config changes besides
// the variables of the theme.

// applyScreens registers the `screens` of a config as variants.
func (ds *designSystem) applyScreens(screens any) {
	order := ds.variants.get("min").order
	var later []func(order int)
	for name, value := range entries(screens) {
		key := "--breakpoint-" + name
		if value, _ := ds.theme.resolveValue(name, "--breakpoint"); value != "" &&
			ds.variants.has(name) && ds.theme.options(key)&themeDefault == 0 {
			continue // the stylesheet has another value
		}
		query := mediaQuery(value)
		register := func(order int) {
			ds.variants.set(name, variantDefinition{
				kind:      staticVariant,
				order:     order,
				compounds: compoundsStyleRules,
				apply: func(n *node, _ *variant) bool {
					n.nodes = []*node{atRule("@media", query, n.nodes...)}
					return true
				},
			})
		}
		if _, isWidth := value.(string); isWidth {
			register(order)
		} else {
			later = append(later, register)
		}
	}
	if len(later) == 0 {
		return
	}

	// The others come after the widths, each in a place of its own
	for _, v := range ds.variants.byName {
		if v.order > order {
			v.order += len(later)
		}
	}
	compare := map[int]func(a, z *variant) int{}
	for at, f := range ds.variants.compareGroup {
		if at > order {
			at += len(later)
		}
		compare[at] = f
	}
	ds.variants.compareGroup = compare
	for i, register := range later {
		register(order + i + 1)
	}
}

// mediaQuery makes the media query for a screen: a width, or an object with
// `min`, `max` or `raw`, or a list of those.
func mediaQuery(screen any) string {
	list, ok := screen.([]any)
	if !ok {
		list = []any{screen}
	}
	var queries []string
	for _, screen := range list {
		switch width := screen.(type) {
		case string:
			screen = tailwind.NewObj("min", width)
		case *tailwind.Obj, []any:
		default:
			continue
		}
		if raw, ok := own(screen, "raw"); ok {
			if truthy(raw) {
				queries = append(queries, jsString(raw))
			}
			continue
		}
		query := "width"
		if max, _ := own(screen, "max"); max != nil {
			query = jsString(max) + " >= " + query
		}
		if min, _ := own(screen, "min"); min != nil {
			query += " >= " + jsString(min)
		}
		queries = append(queries, "("+query+")")
	}
	return strings.Join(queries, ", ")
}

// applyVariantValues adds the values that a config has for `aria-*`, `data-*`
// and `supports-*`.
func (ds *designSystem) applyVariantValues(theme *mergedTheme) {
	for _, name := range []string{"aria", "supports", "data"} {
		values, _ := theme.section(name)
		if o, ok := values.(*tailwind.Obj); !ok || o.Len() == 0 {
			continue
		}
		core := *ds.variants.get(name)
		ds.variants.functional(name, core.compounds, func(n *node, v *variant) bool {
			if v.value != nil && !v.value.arbitrary {
				if value, ok := own(values, v.value.value); ok {
					if value == any(tailwind.Null{}) {
						return false
					}
					arbitrary := *v
					arbitrary.value = &variantValue{arbitrary: true, value: jsString(value)}
					v = &arbitrary
				}
			}
			return core.apply(n, v)
		})
	}
}

// addDarkVariant defines `dark:` as the config says.
func (a *pluginAPI) addDarkVariant(warn func(string)) {
	mode, selector := a.config.setting("darkMode"), any(".dark")
	if list, ok := mode.([]any); ok {
		mode = nil
		if len(list) > 0 {
			mode = list[0]
		}
		if len(list) > 1 && list[1] != nil {
			selector = list[1]
		}
	}
	switch mode {
	case "selector":
		s := jsString(selector)
		a.addVariant("dark", "&:where("+s+", "+s+" *)")
	case "media":
		a.addVariant("dark", "@media (prefers-color-scheme: dark)")
	case "class":
		a.addVariant("dark", "&:is("+jsString(selector)+" *)")
	case "variant":
		if s, ok := selector.(string); ok {
			selector = []any{s}
		}
		valid := true
		list, _ := selector.([]any)
		for _, format := range list {
			switch s := jsString(format); {
			case s == ".dark":
				warn("When using `variant` for `darkMode`, you must provide a selector.\nExample: `darkMode: [\"variant\", \".your-selector &\"]`")
				valid = false
			case !strings.Contains(s, "&"):
				warn("When using `variant` for `darkMode`, your selector must contain `&`.\nExample `darkMode: [\"variant\", \".your-selector &\"]`")
				valid = false
			}
		}
		if valid && list != nil {
			a.addVariant("dark", list)
		}
	}
}

// applyContainer adds what a config says about `container` to that utility.
func (ds *designSystem) applyContainer(container any) {
	if _, ok := container.(*tailwind.Obj); !ok {
		return
	}
	if nodes := ds.containerNodes(container); len(nodes) > 0 {
		ds.utilities.static("container", func() []*node { return cloneNodes(nodes) })
	}
}

func (ds *designSystem) containerNodes(container any) []*node {
	option := func(key string) any { v, _ := own(container, key); return v }
	center, padding, screens := option("center"), option("padding"), option("screens")

	var nodes []*node
	if truthy(center) {
		nodes = append(nodes, decl("margin-inline", "auto"))
	}
	if s, ok := padding.(string); ok {
		nodes, padding = append(nodes, decl("padding-inline", s)), nil
	} else if value, _ := own(padding, "DEFAULT"); !isNullish(value) {
		nodes = append(nodes, decl("padding-inline", jsString(value)))
	}

	// Screens replace those of the theme
	var replaced *orderedMap[string, *node]
	switch screens.(type) {
	case *tailwind.Obj, []any:
		replaced = &orderedMap[string, *node]{}
		if breakpoints := ds.breakpoints(); len(breakpoints) > 0 {
			nodes = append(nodes, atRule("@media", "(width >= --theme(--breakpoint-"+breakpoints[0].name+"))", decl("max-width", "none")))
		}
		for name, value := range entries(screens) {
			switch screen := value.(type) {
			case *tailwind.Obj:
				min, ok := screen.Get("min")
				if !ok {
					continue
				}
				value = min
			case []any:
				continue
			}
			replaced.set(name, containerScreen(value))
		}
		if ds.corrected {
			replaced = sortContainerScreens(replaced)
		}
	}

	var paddings []breakpoint
	values := map[string][]*node{}
	for name, value := range entries(padding) {
		if name != "DEFAULT" {
			width, ok := ds.theme.resolveValue(name, "--breakpoint")
			if !ok && replaced != nil {
				_, ok = replaced.get(name)
			}
			if !ok {
				continue // it is for no screen
			}
			paddings = append(paddings, breakpoint{name, width})
			if !isNullish(value) {
				values[name] = []*node{decl("padding-inline", jsString(value))}
			}
		}
	}
	sortBreakpoints(paddings)
	for _, p := range paddings {
		if replaced == nil {
			nodes = append(nodes, atRule("@media", "(width >= theme(--breakpoint-"+p.name+"))", values[p.name]...))
		} else if rule, ok := replaced.get(p.name); ok {
			rule.nodes = append(rule.nodes, values[p.name]...)
		}
	}
	if replaced != nil {
		for _, rule := range replaced.all() {
			nodes = append(nodes, rule)
		}
	}
	return nodes
}

func containerScreen(value any) *node {
	width := jsString(value)
	rule := atRule("@media", "(width >= "+width+")")
	if !isNullish(value) {
		rule.nodes = append(rule.nodes, decl("max-width", width))
	}
	return rule
}

// sortContainerScreens puts the smallest one first, as Tailwind 3 does: #20872. Of two that
// match, the browser takes the last one.
func sortContainerScreens(screens *orderedMap[string, *node]) *orderedMap[string, *node] {
	names := screens.keys()
	width := func(name string) float64 {
		screen, _ := screens.get(name)
		if len(screen.nodes) == 0 {
			return math.NaN()
		}
		return parseFloatPrefix(screen.nodes[0].value)
	}
	slices.SortStableFunc(names, func(a, z string) int {
		// One that isn't a number is equal to all others
		switch a, z := width(a), width(z); {
		case a < z:
			return -1
		case a > z:
			return 1
		}
		return 0
	})
	sorted := &orderedMap[string, *node]{}
	for _, name := range names {
		screen, _ := screens.get(name)
		sorted.set(name, screen)
	}
	return sorted
}

type breakpoint struct{ name, width string }

// breakpoints returns the breakpoints of the theme, the smallest one first.
func (ds *designSystem) breakpoints() []breakpoint {
	var list []breakpoint
	for name, width := range ds.theme.namespace("--breakpoint") {
		if name == itself {
			name = "null" // as Tailwind writes it into `--theme(--breakpoint-null)`
		}
		list = append(list, breakpoint{name, width})
	}
	sortBreakpoints(list)
	return list
}

func sortBreakpoints(list []breakpoint) {
	slices.SortStableFunc(list, func(a, z breakpoint) int { return compareBreakpoints(a.width, z.width, true) })
}
