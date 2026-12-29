package go4wind

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/look"
	"github.com/gav4you/go4wind/internal/upgrade"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file is about plugins that Tailwind 4 can't run, or that it passes over a part of without
// a word: it has no functions as variants. What the project uses of them goes into the
// stylesheet, as Tailwind 3 has made it.

// replaceLost writes the variants and classes of such plugins into the stylesheet.
func (u *upgrader) replaceLost(c *upgradeConfig) {
	if len(listOf(c.user, "plugins")) == 0 || c.before == "" || u.uo.likeTailwind {
		return
	}
	var variants, classes []string
	alone, old := newOldClasses(c.alone), c.old
	if c.others != nil {
		old = newOldClasses(c.others)
	}
	for name := range ruledClasses(c.before) {
		lead, plain := upgrade.CutVariants(name, c.cfg.Separator)
		for lead != "" {
			var variant string
			variant, lead = upgrade.CutFirstVariant(lead, c.cfg.Separator)
			if !slices.Contains(variants, variant) && tailwind4.IsVariantName(variant) && alone.whereOf(variant) != c.old.whereOf(variant) {
				variants = append(variants, variant)
			}
		}
		if !slices.Contains(classes, plain) && old.has(plain) && !alone.has(plain) && !c.names.Has(c.names.Class(plain)) {
			classes = append(classes, plain)
		}
	}
	slices.Sort(variants)
	slices.Sort(classes)
	for _, name := range variants {
		now := c.names.Class(c.old.with(name))
		if c.old.whereOf(name) == look.New(c.names.CSS(now)).Where(now) {
			continue
		}
		if rule := c.old.variant(name); rule != "" {
			c.rules.Variants = append(c.rules.Variants, rule)
		}
	}
	if len(classes) > 0 {
		if css := upgrade.Utilities(old.build(classes...).String()); css != "" {
			c.rules.Utilities = append(c.rules.Utilities, "/* What a plugin for Tailwind 3 did, which Tailwind 4 can't run */\n"+css)
		}
	}
}

// whereOf returns for which elements a variant is, or "" when there is none of that name.
func (o *oldClasses) whereOf(variant string) string {
	class := o.with(variant)
	return look.New(o.build(class).String()).Where(class)
}

// with returns a class with a variant.
func (o *oldClasses) with(variant string) string {
	return variant + o.cfg.Separator + o.cfg.Prefix + "flex"
}

// variant returns the rule for a variant in the stylesheet, by what Tailwind 3 makes of a class
// with it, or "" for one that doesn't work so.
func (o *oldClasses) variant(name string) string {
	class := o.with(name)
	var b strings.Builder
	var simple []string
	isSimple := true
	for _, rule := range o.of(class) {
		var selectors []string
		for _, selector := range rule.Selectors() {
			for _, at := range slices.Backward(upgrade.ClassesIn(selector)) {
				if at.Name == class {
					selector = selector[:at.Start] + "&" + selector[at.End:]
				}
			}
			selectors = append(selectors, strings.TrimSpace(selector))
		}
		text := strings.Join(selectors, ", ")
		simple = append(simple, text)
		text = text + " { @slot; }"
		if len(selectors) == 1 && selectors[0] == "&" {
			text = "@slot;"
		}
		for p := rule.Parent; p != nil && p.Type == tailwind.AtRuleNode; p = p.Parent {
			text = "@" + p.Name + " " + p.Params + " { " + text + " }"
			isSimple = false
		}
		b.WriteString("  " + text + "\n")
	}
	switch {
	case len(simple) == 0:
		return ""
	case isSimple:
		return "@custom-variant " + name + " (" + strings.Join(simple, ", ") + ");"
	}
	return "@custom-variant " + name + " {\n" + b.String() + "}"
}
