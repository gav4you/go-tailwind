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
			config := c.lookup("config").(*Obj)
			if missing, ok := c.lookup("missing").([]any); ok {
				theme, _ := config.lookup("theme").(*Obj)
				if theme == nil {
					theme = NewObj()
				}
				for _, section := range missing {
					theme.Set(section.(string), nil)
				}
				config.Set("theme", theme)
			}
			cfg, err := ResolveConfig(config, c.lookup("plugins").([]any)...)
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

// TestPluginChangesTheme has a plugin change what it gets from the theme. The utilities
// have their colours by then, and look for other values later: this is what the original
// makes of the same plugin in JavaScript.
func TestPluginChangesTheme(t *testing.T) {
	change := func(api *PluginAPI) {
		for _, section := range []string{"backgroundColor", "textColor", "gradientColorStops"} {
			colors := api.ThemeObj(section)
			colors.lookup("red").(*Obj).Set("500", "lime")
			colors.Set("brand", "lime")
			colors.Set("late", "lime")
		}
		api.ThemeObj("padding").Set("lg", "1px")
	}
	extend := NewObj("spacing", NewObj("lg", "9px"), "colors", NewObj("brand", "blue"))
	cfg, err := ResolveConfig(NewObj("theme", NewObj("extend", extend)), change)
	if err != nil {
		t.Fatal(err)
	}
	classes := strings.Fields("bg-red-500 text-red-500 to-brand p-lg text-late")
	got, err := Build(cfg, "@tailwind utilities;\n.a { color: theme(textColor.red.500) }", classes)
	if err != nil {
		t.Fatal(err)
	}
	const want = `.bg-red-500 {
  --tw-bg-opacity: 1;
  background-color: rgb(239 68 68 / var(--tw-bg-opacity, 1))
}

.to-brand {
  --tw-gradient-to: blue var(--tw-gradient-to-position)
}

.p-lg {
  padding: 1px
}

.text-red-500 {
  --tw-text-opacity: 1;
  color: rgb(239 68 68 / var(--tw-text-opacity, 1))
}

.a {
  color: lime
}`
	if strings.TrimSpace(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
