package tailwind4

import (
	"fmt"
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
	defer delete(registered, "test-bars")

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

// TestNoValue has a config with null for a value that tailwindcss-rtl takes from the theme.
// npm's Tailwind makes no CSS for its class, and none with undefined in it.
func TestNoValue(t *testing.T) {
	load := func(r ModuleRequest) (Module, error) {
		if r.Kind == ConfigModule {
			space := tailwind.NewObj("none", tailwind.Null{}, "some", "3px")
			return Module{Config: tailwind.NewObj("theme", tailwind.NewObj("extend", tailwind.NewObj("space", space)))}, nil
		}
		return LoadModule(r)
	}
	c, err := Compile(`@config "./tailwind.config.js"; @plugin "tailwindcss-rtl"; @tailwind utilities;`, Options{LoadModule: load})
	if err != nil {
		t.Fatal(err)
	}
	css, err := c.Build([]string{"space-s-none", "space-s-some"})
	if err != nil || strings.Contains(css, "none") || !strings.Contains(css, "calc(3px * var(--tw-space-s-reverse))") {
		t.Errorf("%v\n%s", err, css)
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

// TestPackageStylesheets compares what is made of the stylesheets of other packages
// with npm.
func TestPackageStylesheets(t *testing.T) {
	var data struct{ Cases []recorded }
	readRecorded(t, "../testdata/tailwind4/packages.json.gz", &data)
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
// Node. The port stands for the file of its own version, and for all that can't be read.
func TestDaisyUIFile(t *testing.T) {
	const (
		license = "/** 🌼\n *  @license MIT\n *  daisyUI bundle\n *  https://daisyui.com/\n */\n\n"
		plugin  = license + "// packages/daisyui/index.js\nvar version = \"%s\";\n"
		theme   = license + "// packages/daisyui/theme/index.js\n"
		broken  = "export default plugin.withOptions(() => {});\n"
		works   = "const make = (options) => ({ handler: ({ addUtilities }) => addUtilities({ '.btn': { content: `%s${options.name ?? ''}` } }) })\n" +
			"make.__isOptionsFunction = true\nexport default make\n"
		css     = `@plugin "./%s" { themes: false; include: button; } @plugin "./%s" { name: mine; --color-primary: red; } @tailwind utilities;`
		without = " is not defined. So it uses its own port of 5.8.3, and some styles can differ."
	)
	folder, err := filepath.EvalSymlinks(t.TempDir()) // messages have it like this
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"daisyui.mjs":           fmt.Sprintf(plugin, daisyUIVersion) + broken,
		"old/daisyui.js":        fmt.Sprintf(plugin, "5.0.43") + fmt.Sprintf(works, "the old one"),
		"old/daisyui-theme.mjs": theme + fmt.Sprintf(works, "the theme "),
		"broken/daisyui.js":     fmt.Sprintf(plugin, "5.0.43") + broken,
		"daisyui-theme.mjs":     theme + broken,
		"own/daisyui.mjs":       "module.exports = 1",
	} {
		write(t, folder, name, content)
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
	port, _ := build(strings.ReplaceAll(fmt.Sprintf(css, "daisyui", "daisyui/theme"), "./", ""))
	if !strings.Contains(port, `[data-theme="mine"]`) || !strings.Contains(port, ".btn {") {
		t.Fatalf("daisyUI is not in this:\n%s", port)
	}
	for _, c := range []struct {
		plugin, theme string
		warnings      []string // or what is in the CSS of files that can be read
	}{
		{"daisyui.mjs", "daisyui-theme.mjs", []string{"go4wind can't use ./daisyui-theme.mjs: daisyui-theme.mjs:8:16: plugin" + without}},
		{"broken/daisyui.js", "daisyui-theme.mjs", []string{
			"go4wind can't use ./broken/daisyui.js (daisyUI 5.0.43): broken/daisyui.js:9:16: plugin" + without,
			"go4wind can't use ./daisyui-theme.mjs: daisyui-theme.mjs:8:16: plugin" + without,
		}},
		{"no/daisyui.mjs", "no/daisyui-theme.js", []string{
			"There is no ./no/daisyui.mjs. go4wind uses its own port of daisyUI 5.8.3 instead.",
			"There is no ./no/daisyui-theme.js. go4wind uses its own port of daisyUI 5.8.3 instead.",
		}},
	} {
		got, warnings := build(fmt.Sprintf(css, c.plugin, c.theme))
		if got != port {
			t.Errorf("%s: %s", c.plugin, difference(got, port))
		}
		for i := range warnings {
			warnings[i] = strings.ReplaceAll(filepath.ToSlash(warnings[i]), filepath.ToSlash(folder)+"/", "")
		}
		if !slices.Equal(warnings, c.warnings) {
			t.Errorf("%s: warnings %q, want %q", c.plugin, warnings, c.warnings)
		}
	}
	got, warnings := build(fmt.Sprintf(css, "old/daisyui.js", "old/daisyui-theme.mjs"))
	if strings.Contains(got, "--color-primary") || !strings.Contains(got, "content: the old one;") || !strings.Contains(got, "content: the theme mine;") || warnings != nil {
		t.Errorf("another version gives the warnings %q and\n%s", warnings, got)
	}
	if got, _ := build(`@plugin "./own/daisyui.mjs";`); !strings.Contains(got, "the file exports no plugin") {
		t.Errorf("a file of another kind gives %s", got)
	}
}

// TestRegisteredPort: a plugin that a program registers is the one also for a project that
// has the package from npm, or that would get a port.
func TestRegisteredPort(t *testing.T) {
	folder := t.TempDir()
	write(t, folder, "node_modules/tailwindcss-animate/package.json", `{ "version": "0.1.0" }`)
	write(t, folder, "node_modules/tailwindcss-animate/index.js", "module.exports = ({ addUtilities }) => addUtilities({ '.of': { content: 'the project' } })")
	write(t, folder, "tailwind.config.js", "module.exports = { plugins: [require('tailwindcss-animate')] }")
	check := func(want string) {
		t.Helper()
		for _, css := range []string{"@plugin 'tailwindcss-animate';", "@config './tailwind.config.js';"} {
			c, err := Compile(css+"@tailwind utilities;", Options{Base: folder, LoadModule: LoadModule})
			if err != nil {
				t.Fatal(err)
			}
			if got, err := c.Build([]string{"of"}); err != nil || !strings.Contains(got, "content: "+want) || c.Warnings() != nil {
				t.Errorf("%s: %v, warnings %q, want %s in\n%s", css, err, c.Warnings(), want, got)
			}
		}
	}
	check("the project")
	RegisterPlugin("tailwindcss-animate", func(*tailwind.Obj) (*tailwind.PluginDef, error) {
		return &tailwind.PluginDef{Handler: func(api *tailwind.PluginAPI) {
			api.AddUtilities(tailwind.NewObj(".of", tailwind.NewObj("content", "the program")), nil)
		}}, nil
	})
	defer delete(registered, "tailwindcss-animate")
	check("the program")
}
