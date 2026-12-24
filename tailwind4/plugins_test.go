package tailwind4

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
)

// TestPlugins compares the official plugins with those of npm.
func TestPlugins(t *testing.T) {
	var data struct{ Cases []recorded }
	readRecorded(t, "../testdata/tailwind4/plugins.json.gz", &data)
	for _, r := range data.Cases {
		t.Run(r.Test, r.check)
	}
}

// TestRegisterPlugin uses a plugin that is written in Go. The result is that of
// the same plugin in JavaScript.
func TestRegisterPlugin(t *testing.T) {
	RegisterPlugin("test-bars", func(options *tailwind.Obj) (*tailwind.PluginDef, error) {
		return &tailwind.PluginDef{Handler: func(api *tailwind.PluginAPI) {
			width, ok := options.Get("width")
			if !ok {
				width = "1px"
			}
			api.AddUtilities(tailwind.NewObj(".bars", tailwind.NewObj("borderWidth", width)), nil)
			api.MatchUtilities([]tailwind.NamedUtility{{Name: "bar", Fn: func(value, modifier any) []*tailwind.Obj {
				return []*tailwind.Obj{tailwind.NewObj("--bar", value, "--modifier", modifier)}
			}}}, tailwind.MatchOptions{Values: tailwind.NewObj("one", "1"), Modifiers: "any"})
			api.AddVariant("barred", "&.barred")
		}}, nil
	})
	defer delete(plugins, "test-bars")

	c, err := Compile(`@plugin "test-bars" { width: 2px; } @tailwind utilities;`, Options{LoadModule: LoadModule})
	if err != nil {
		t.Fatal(err)
	}
	css, err := c.Build([]string{"barred:bars", "bar-one/x", "bar-[2]", "bar-two"})
	want := `/*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */
.bar-one\/x {
  --bar: 1;
  --modifier: x;
}
.bar-\[2\] {
  --bar: 2;
}
.barred\:bars.barred {
  border-width: 2px;
}
`
	if err != nil || css != want {
		t.Errorf("%v\n%s", err, difference(css, want))
	}
}

// TestGoValues has plugins with the types that come to mind in Go, and expects what
// the values of a tailwind.Obj give.
func TestGoValues(t *testing.T) {
	type list = []any
	obj := tailwind.NewObj
	section := func(section any) *tailwind.PluginDef {
		return &tailwind.PluginDef{Config: obj("theme", obj("extend", obj("fontFamily", section)))}
	}
	styles := func(styles any) *tailwind.PluginDef {
		return &tailwind.PluginDef{Handler: func(api *tailwind.PluginAPI) { api.AddUtilities(styles, nil) }}
	}
	for title, c := range map[string]struct {
		plugin, same *tailwind.PluginDef
		class, css   string // what to build, and a part of the result
	}{
		"list": {
			section(obj("x", []string{"Inter", "serif"})),
			section(obj("x", list{"Inter", "serif"})),
			"font-x", "font-family: Inter, serif;",
		},
		"map": {
			section(map[string][]string{"x": {"Inter", "serif"}}),
			section(obj("x", list{"Inter", "serif"})),
			"font-x", "font-family: Inter, serif;",
		},
		"function without a type": {
			section(func(*tailwind.FuncArgs) any { return map[string]string{"x": "serif"} }),
			section(tailwind.ConfigFunc(func(*tailwind.FuncArgs) any { return obj("x", "serif") })),
			"font-x", "font-family: serif;",
		},
		"styles": {
			styles(map[string]any{".x": map[string]int{"width": 4}}),
			styles(obj(".x", obj("width", 4.0))),
			"x", "width: 4;",
		},
		"list of styles": {
			styles([]map[string]any{{".x": map[string]int{"width": 4}}}),
			styles([]*tailwind.Obj{obj(".x", obj("width", 4.0))}),
			"x", "width: 4;",
		},
	} {
		t.Run(title, func(t *testing.T) {
			build := func(plugin *tailwind.PluginDef) string {
				load := func(ModuleRequest) (Module, error) { return Module{Plugin: plugin}, nil }
				compiler, err := Compile(`@plugin "x"; @tailwind utilities;`, Options{LoadModule: load})
				if err != nil {
					t.Fatal(err)
				}
				css, err := compiler.Build([]string{c.class})
				if err != nil {
					t.Fatal(err)
				}
				return css
			}
			got, want := build(c.plugin), build(c.same)
			if got != want || !strings.Contains(got, c.css) {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// TestDaisyUI compares daisyUI with that of npm.
func TestDaisyUI(t *testing.T) {
	var data struct{ Cases []recorded }
	readRecorded(t, "../testdata/tailwind4/daisyui.json.gz", &data)
	for _, r := range data.Cases {
		t.Run(r.Test, r.check)
	}
}

// TestDaisyUIOptions has the options that daisyUI fails on, with another message.
func TestDaisyUIOptions(t *testing.T) {
	for options, want := range map[string]string{
		"themes: true":         "The option `themes` of daisyUI has true where the name of a theme has to be",
		"themes: light, dark,": "The option `themes` of daisyUI has 0 where the name of a theme has to be",
		"include: true":        "The option `include` of daisyUI has to be a list of its parts, not true",
		"exclude: 1":           "The option `exclude` of daisyUI has to be a list of its parts, not 1",
	} {
		_, err := Compile(`@plugin "daisyui" { `+options+`; }`, Options{LoadModule: LoadModule})
		if err == nil || err.Error() != want {
			t.Errorf("%s: %v, want %s", options, err, want)
		}
	}
}

// TestDaisyUIFile builds with the files that daisyUI has for projects without
// Node.
func TestDaisyUIFile(t *testing.T) {
	const (
		license = "/** 🌼\n *  @license MIT\n *  daisyUI bundle\n *  https://daisyui.com/\n */\n\n"
		plugin  = license + "// packages/daisyui/index.js\nvar version = \"%s\";\nvar daisyui_default = plugin.withOptions(() => {});\n"
		theme   = license + "// packages/daisyui/theme/index.js\nvar theme_default = plugin.withOptions(() => {});\n"
		css     = `@plugin "./%s" { themes: false; include: button; } @plugin "./%s" { name: mine; --color-primary: red; } @tailwind utilities;`
	)
	folder := t.TempDir()
	for name, content := range map[string]string{
		"daisyui.mjs":       fmt.Sprintf(plugin, daisyUIVersion),
		"old/daisyui.js":    fmt.Sprintf(plugin, "5.0.43"),
		"daisyui-theme.mjs": theme,
		"own/daisyui.mjs":   "module.exports = 1",
	} {
		path := filepath.Join(folder, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	build := func(css string) (string, []string) {
		c, err := Compile(css, Options{Base: folder, LoadModule: LoadModule})
		if err != nil {
			return err.Error(), nil
		}
		out, err := c.Build([]string{"btn"})
		if err != nil {
			t.Fatal(err)
		}
		return out, c.Warnings()
	}
	want, _ := build(strings.ReplaceAll(fmt.Sprintf(css, "daisyui", "daisyui/theme"), "./", ""))
	if !strings.Contains(want, `[data-theme="mine"]`) || !strings.Contains(want, ".btn {") {
		t.Fatalf("daisyUI is not in this:\n%s", want)
	}
	for _, c := range []struct {
		plugin, theme string
		warnings      []string
	}{
		{"daisyui.mjs", "daisyui-theme.mjs", nil},
		{"old/daisyui.js", "daisyui-theme.mjs", []string{"./old/daisyui.js is daisyUI 5.0.43, but go4wind uses its own port of 5.8.3, so some styles can differ."}},
		{"no/daisyui.mjs", "no/daisyui-theme.js", []string{
			"There is no ./no/daisyui.mjs. go4wind uses its own port of daisyUI 5.8.3 instead.",
			"There is no ./no/daisyui-theme.js. go4wind uses its own port of daisyUI 5.8.3 instead.",
		}},
	} {
		got, warnings := build(fmt.Sprintf(css, c.plugin, c.theme))
		if got != want {
			t.Errorf("%s: %s", c.plugin, difference(got, want))
		}
		if !slices.Equal(warnings, c.warnings) {
			t.Errorf("%s: warnings %q, want %q", c.plugin, warnings, c.warnings)
		}
	}
	if got, _ := build(`@plugin "./own/daisyui.mjs";`); !strings.Contains(got, "the file exports no plugin") {
		t.Errorf("a file of another kind gives %s", got)
	}
}
