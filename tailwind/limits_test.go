package tailwind

import (
	"strings"
	"testing"
)

// TestLimits builds class names that take all memory, or never end, without the
// limits.
func TestLimits(t *testing.T) {
	type class struct {
		name  string
		valid bool
	}
	flex := func(variant string, times int) string { return strings.Repeat(variant, times) + "flex" }
	nested := func(times int) string {
		return "[&_&" + strings.Repeat("{&_&", times) + strings.Repeat("}", times) + "]:flex"
	}
	cfg, err := ResolveConfig(NewObj("plugins", []any{"@tailwindcss/typography"}))
	if err != nil {
		t.Fatal(err)
	}
	for name, classes := range map[string][]class{
		"stacked":         {{flex("hover:", 64), true}, {flex("hover:", 65), false}, {flex("hover:", 100_000), false}},
		"two parents":     {{flex("[&_&]:", 5), true}, {flex("[&_&]:", 20), false}, {flex("[&_&]:", 64), false}},
		"nested parents":  {{nested(4), true}, {nested(20), false}, {nested(10_000), false}},
		"two groups":      {{flex("group-[&_&]:", 3), true}, {flex("group-[&_&]:", 20), false}},
		"two rules":       {{flex("marker:", 5), true}, {flex("marker:", 20), false}, {flex("marker:", 64), false}},
		"rules of others": {{flex("max-md:", 64), true}, {strings.Repeat("max-md:", 3) + "marker:flex", true}, {strings.Repeat("max-md:", 10) + "marker:flex", false}},
		"many rules":      {{"max-md:prose", true}, {"max-md:marker:prose", true}, {"max-md:max-lg:prose", false}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := NewContext(cfg)
			for _, class := range classes {
				if valid := c.HasClass(class.name); valid != class.valid {
					t.Errorf("%.40s… (%d bytes): valid is %t, want %t", class.name, len(class.name), valid, class.valid)
				}
			}
		})
	}
}
