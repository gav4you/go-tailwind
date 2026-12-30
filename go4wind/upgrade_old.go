package go4wind

import (
	"strings"

	"github.com/gav4you/go4wind/internal/look"
	"github.com/gav4you/go4wind/internal/upgrade"
	"github.com/gav4you/go4wind/tailwind"
)

// oldClasses knows what Tailwind 3 makes of a class name.
type oldClasses struct {
	cfg     *tailwind.Config
	builder *tailwind.Builder
	rules   map[string][]*tailwind.Node // by class
	order   map[[2]string]int
}

func newOldClasses(cfg *tailwind.Config) *oldClasses {
	alone := *cfg
	alone.Safelist, alone.SafelistPatterns, alone.Blocklist = nil, nil, nil
	return &oldClasses{
		cfg:     cfg,
		builder: tailwind.NewBuilder(&alone, "@tailwind components; @tailwind utilities;", tailwind.Options{}),
		rules:   map[string][]*tailwind.Node{},
		order:   map[[2]string]int{},
	}
}

// build returns the rules for class names, or nil for names that have none.
func (o *oldClasses) build(classes ...string) *tailwind.Node {
	css, err := o.builder.Build(classes)
	if err != nil {
		return tailwind.ParseCSS("")
	}
	return tailwind.ParseCSS(css)
}

// of returns the rules for a class.
func (o *oldClasses) of(class string) []*tailwind.Node {
	rules, ok := o.rules[class]
	if !ok {
		o.build(class).WalkRules(func(n *tailwind.Node) {
			if upgrade.HasClass(n.Selector, class) {
				rules = append(rules, n)
			}
		})
		o.rules[class] = rules
	}
	return rules
}

func (o *oldClasses) has(class string) bool { return len(o.of(class)) > 0 }

// sets returns the value that a class gives to a property, or "".
func (o *oldClasses) sets(class, property string) string {
	for _, rule := range o.of(class) {
		for _, d := range rule.Nodes {
			if d.Type == tailwind.DeclNode && d.Prop == property {
				return d.Value
			}
		}
	}
	return ""
}

// gives returns the value that a class gives to a property of the element that has it, and not to
// one of its children as `space-y-4` does.
func (o *oldClasses) gives(class, property string) string {
	for _, rule := range o.of(class) {
		if !strings.ContainsAny(strings.TrimSpace(rule.Selector), " >~+") {
			for _, d := range rule.Nodes {
				if d.Type == tailwind.DeclNode && d.Prop == property {
					return d.Value
				}
			}
		}
	}
	return ""
}

// compare says which of two variants wins where a class with each of them sets the same: it is
// negative when that is b, because its selector counts more or its rules come later.
func (o *oldClasses) compare(a, b string) int {
	if a == b {
		return 0
	}
	key := [2]string{a, b}
	order, ok := o.order[key]
	if !ok {
		names := []string{o.withVariants(a), o.withVariants(b)}
		order = look.New(o.build(names...).String()).Weighs(names[0], names[1])
		o.order[key] = order
	}
	return order
}

func (o *oldClasses) withVariants(variants string) string {
	if variants != "" {
		variants += o.cfg.Separator
	}
	return variants + o.cfg.Prefix + "flex"
}

// elements are what changes class names that only change together.
func (u *upgrader) elements(c *upgradeConfig) []upgrade.Element {
	if u.uo.likeTailwind {
		return nil
	}
	if c.opacity == nil {
		order := map[[2]string]int{}
		c.opacity = &upgrade.Opacity{
			Prefix:    c.cfg.Prefix,
			Separator: c.cfg.Separator,
			Sets:      func(class, variable string) bool { return c.old.sets(class, variable) == "1" },
			Colors:    func(class, property string) bool { return c.old.sets(class, property) != "" },
			Order3:    c.old.compare,
			Order4: func(a, b string) int {
				if a == b {
					return 0
				}
				key := [2]string{a, b}
				if _, ok := order[key]; !ok {
					names := []string{c.names.Class(c.old.withVariants(a)), c.names.Class(c.old.withVariants(b))}
					order[key] = look.New(c.names.CSS(names...)).Weighs(names[0], names[1])
				}
				return order[key]
			},
		}
	}
	elements := []upgrade.Element{
		c.opacity,
		&upgrade.Leading{Separator: c.cfg.Separator, Sets: c.old.sets, Order: c.old.compare, Theme: c.names.Theme},
		&upgrade.Outline{Separator: c.cfg.Separator, Sets: c.old.sets},
	}
	if c.daisyUI != nil {
		elements = append([]upgrade.Element{c.daisyUI}, elements...)
	}
	return elements
}

// ownApplied returns the class names that an `@apply` has, and that the project has rules for
// outside of a layer for utilities.
func (u *upgrader) ownApplied(c *upgradeConfig) map[string]bool {
	applied, ruled := map[string]bool{}, map[string]bool{}
	for _, s := range u.order {
		s.Applied(applied)
		s.Classes(ruled)
	}
	for name := range applied {
		if !ruled[name] || c.old.has(name) {
			delete(applied, name)
		}
	}
	return applied
}
