package tailwind4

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
	in := func(times int) string { return strings.Repeat("in-", times) + "hover:flex" }
	dashes := strings.Repeat("a-", 1_000_000) + "a"

	for name, classes := range map[string][]class{
		"compound":         {{in(16), true}, {in(17), false}, {in(100_000), false}},
		"compound, reused": {{in(17), false}, {in(16), true}, {in(1), true}},
		"stacked":          {{flex("hover:", 64), true}, {flex("hover:", 65), false}, {flex("hover:", 100_000), false}},
		"two parents":      {{flex("[&_&]:", 5), true}, {flex("[&_&]:", 20), false}, {flex("[&_&]:", 64), false}},
		"a list":           {{flex("[&,.a]:", 5), true}, {flex("[&,.a]:", 20), false}, {flex("[&,.a]:", 64), false}},
		"two selectors":    {{flex("hocus:", 2), true}, {flex("hocus:", 20), false}, {flex("hocus:", 64), false}},
		"two slots":        {{flex("both:", 2), true}, {flex("both:", 20), false}, {flex("both:", 64), false}},
		"dashes":           {{"data-" + dashes + ":flex", true}, {"bg-" + dashes, false}, {dashes + ":flex", false}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, err := Compile(`
				@import "tailwindcss/utilities";
				@custom-variant hocus (&:hover, &:focus);
				@custom-variant both { &:hover { @slot; } &:focus { @slot; } }
			`, Options{})
			if err != nil {
				t.Fatal(err)
			}
			for _, class := range classes {
				if _, err := c.Build([]string{class.name}); err != nil {
					t.Fatal(err)
				}
				if valid := !c.ds.invalid[class.name]; valid != class.valid {
					t.Fatalf("%.40s… (%d bytes): valid is %t, want %t", class.name, len(class.name), valid, class.valid)
				}
			}
		})
	}
}
