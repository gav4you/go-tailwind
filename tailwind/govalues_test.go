package tailwind

import (
	"html/template"
	"strings"
	"testing"
	"time"
)

// TestGoValues writes configs with the types that come to mind in Go, and expects
// what the values of an Obj give.
func TestGoValues(t *testing.T) {
	type list = []any
	obj := NewObj
	extend := func(kv ...any) *Obj { return obj("theme", obj("extend", obj(kv...))) }
	utilities := func(styles any) *Obj {
		return obj("plugins", list{Plugin(func(api *PluginAPI) { api.AddUtilities(styles, nil) })})
	}
	bars := func(modifiers any) *Obj {
		return obj("plugins", list{Plugin(func(api *PluginAPI) {
			fn := func(value, modifier any) []*Obj { return []*Obj{obj("width", value, "height", modifier)} }
			api.MatchUtilities([]NamedUtility{{Name: "bar", Fn: fn}}, MatchOptions{Values: obj("x", 1.0), Modifiers: modifiers})
		})})
	}
	for title, c := range map[string]struct {
		config, same *Obj
		classes, css string // what to build, and a part of the result
	}{
		"list": {
			extend("fontFamily", obj("x", []string{"Inter", "serif"})),
			extend("fontFamily", obj("x", list{"Inter", "serif"})),
			"font-x", "font-family: Inter, serif",
		},
		"array": {
			extend("fontFamily", obj("x", [2]string{"Inter", "serif"})),
			extend("fontFamily", obj("x", list{"Inter", "serif"})),
			"font-x", "font-family: Inter, serif",
		},
		"map": {
			extend("colors", map[string]string{"brand": "red"}),
			extend("colors", obj("brand", "red")),
			"text-brand", "rgb(255 0 0 /",
		},
		"map with numbers as keys": {
			extend("colors", map[string]any{"brand": map[int]string{100: "red", 50: "blue"}}),
			extend("colors", obj("brand", obj("50", "blue", "100", "red"))),
			"text-brand-100 text-brand-50", "rgb(255 0 0 /",
		},
		"type with a name": {
			extend("colors", map[string]template.CSS{"brand": "red"}),
			extend("colors", obj("brand", "red")),
			"text-brand", "rgb(255 0 0 /",
		},
		"text of a type": {
			extend("transitionDuration", map[string]time.Duration{"x": 1500 * time.Millisecond}),
			extend("transitionDuration", obj("x", "1.5s")),
			"duration-x", "transition-duration: 1.5s",
		},
		"maps in a map, sorted": {
			obj("theme", map[string]any{"screens": map[string]any{"b": "20px", "a": "10px"}, "extend": map[string]any{"zIndex": map[string]int{"x": 7}}}),
			obj("theme", obj("extend", obj("zIndex", obj("x", 7.0)), "screens", obj("a", "10px", "b", "20px"))),
			"container z-x", "max-width: 20px",
		},
		"map in a list": {
			extend("fontSize", obj("x", list{"1rem", map[string]any{"lineHeight": 2}})),
			extend("fontSize", obj("x", list{"1rem", obj("lineHeight", 2.0)})),
			"text-x", "line-height: 2",
		},
		"function without a type": {
			extend("zIndex", func(a *FuncArgs) any { return map[string]any{"x": a.Theme("opacity.50", nil)} }),
			extend("zIndex", ConfigFunc(func(a *FuncArgs) any { return obj("x", a.Theme("opacity.50", nil)) })),
			"z-x", "z-index: 0.5",
		},
		"breakpoints": {
			extend("width", Breakpoints(map[string]string{"x": "640px"})),
			extend("width", obj("screen-x", "640px")),
			"w-screen-x", "width: 640px",
		},
		"negative values": {
			extend("zIndex", Negative(map[string]int{"x": 7})),
			extend("zIndex", obj("-x", "-7")),
			"-z-x", "z-index: -7",
		},
		"color as a function": {
			extend("colors", map[string]any{"brand": func(o ColorOptions) (any, error) { return "rgb(1 2 3 / " + o.OpacityValue.(string) + ")", nil }}),
			extend("colors", obj("brand", ColorFunc(func(o ColorOptions) (any, error) { return "rgb(1 2 3 / " + o.OpacityValue.(string) + ")", nil }))),
			"text-brand/50", "rgb(1 2 3 / 0.5)",
		},
		"safelist": {
			obj("safelist", []string{"p-4"}),
			obj("safelist", list{"p-4"}),
			"", ".p-4",
		},
		"blocklist": {
			obj("blocklist", []string{"p-4"}),
			obj("blocklist", list{"p-4"}),
			"p-4 m-4", ".m-4",
		},
		"dark mode": {
			obj("darkMode", []string{"class", ".night"}),
			obj("darkMode", list{"class", ".night"}),
			"dark:p-4", ".night",
		},
		"core plugins": {
			obj("corePlugins", []string{"margin"}),
			obj("corePlugins", list{"margin"}),
			"p-4 m-4", ".m-4",
		},
		"core plugins that are off": {
			obj("corePlugins", map[string]bool{"padding": false}),
			obj("corePlugins", obj("padding", false)),
			"p-4 m-4", ".m-4",
		},
		"presets": {
			obj("presets", []*Obj{extend("zIndex", obj("x", "7"))}),
			obj("presets", list{extend("zIndex", obj("x", "7"))}),
			"z-x p-4", "z-index: 7",
		},
		"names of plugins": {
			obj("plugins", []string{"@tailwindcss/typography"}),
			obj("plugins", list{"@tailwindcss/typography"}),
			"prose", "max-width: 65ch",
		},
		"options of a plugin": {
			obj("plugins", [][]any{{"@tailwindcss/typography", map[string]string{"className": "text"}}}),
			obj("plugins", list{list{"@tailwindcss/typography", obj("className", "text")}}),
			"text", "max-width: 65ch",
		},
		"list of plugins": {
			obj("plugins", []Plugin{func(api *PluginAPI) { api.AddUtilities(obj(".x", obj("top", 0)), nil) }}),
			utilities(obj(".x", obj("top", 0.0))),
			"x", "top: 0",
		},
		"styles of a plugin": {
			utilities(map[string]any{".x": map[string]int{"width": 4}}),
			utilities(obj(".x", obj("width", 4.0))),
			"x", "width: 4px",
		},
		"list of styles": {
			utilities([]map[string]any{{".x": map[string]int64{"width": 4}}, {".y": map[string]float32{"zoom": 1.1}}}),
			utilities([]*Obj{obj(".x", obj("width", 4.0)), obj(".y", obj("zoom", 1.1))}),
			"x y", "zoom: 1.1",
		},
		"modifiers": {
			bars(map[string]uint{"y": 2}),
			bars(obj("y", 2.0)),
			"bar-x/y", "height: 2px",
		},
	} {
		t.Run(title, func(t *testing.T) {
			build := func(o *Obj) string {
				cfg, err := ResolveConfig(o)
				if err != nil {
					t.Fatal(err)
				}
				css, err := Build(cfg, "@tailwind components; @tailwind utilities;", strings.Fields(c.classes))
				if err != nil {
					t.Fatal(err)
				}
				return css + "\n" + strings.Join(cfg.Warnings, "\n")
			}
			got, want := build(c.config), build(c.same)
			if got != want || !strings.Contains(got, c.css) {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// TestGoValuesStay has what NewObj and Set must not change.
func TestGoValuesStay(t *testing.T) {
	given := []any{"a", 1}
	kept, _ := NewObj("x", given).Get("x")
	if given[1] != 1 || kept.([]any)[1] != 1.0 {
		t.Errorf("the list is %v, and the object has %v", given, kept)
	}
	same := []any{"a", 1.0}
	kept, _ = NewObj("x", same).Get("x")
	if same[0] = "b"; kept.([]any)[0] != "b" {
		t.Error("a list with the right values was copied")
	}
	// Without a limit this would take as many steps as there are atoms in the world.
	loop := make([]any, 2)
	loop[0], loop[1] = loop, loop
	NewObj("x", loop)
}
