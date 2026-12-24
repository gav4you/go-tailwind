package tailwind

import (
	"os"
	"strings"
	"testing"
)

// TestPlugins builds with the smaller Go plugins, and expects the CSS that
// Tailwind makes with their originals (reference/make-plugin-fixtures.cjs).
func TestPlugins(t *testing.T) {
	data, err := os.ReadFile("../testdata/plugins.json")
	if err != nil {
		t.Fatal(err)
	}
	cases, err := ParseJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases.([]any) {
		c := c.(*Obj)
		t.Run(c.lookup("name").(string), func(t *testing.T) {
			cfg, err := ResolveConfig(c.lookup("config").(*Obj), c.lookup("plugins").([]any)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := BuildWith(cfg, c.lookup("css").(string), strings.Fields(c.lookup("classes").(string)), Options{PostCSS: true})
			if err != nil {
				t.Fatal(err)
			}
			if want := c.lookup("want").(string); got != want {
				t.Error(firstDiff(got, want))
			}
		})
	}
}
