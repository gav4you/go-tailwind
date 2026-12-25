package go4wind

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

// TestInstalledPlugin has a plugin in a project that go4wind has in Go too. The project gets
// its own one if that is another version, and the port if that one can't be used.
func TestInstalledPlugin(t *testing.T) {
	const (
		reads  = "module.exports = plugin.withOptions(({ strategy }) => ({ addUtilities }) => addUtilities({ '.mine': { order: strategy } }))"
		own    = "order: class"
		port   = ".form-input"
		engine = "Intl.NumberFormat can't be read without a JavaScript engine"
	)
	for _, c := range []struct {
		name, version, plugin string
		why                   string // it is the port
		whyInCSS              string // for @plugin, if that is something else
	}{
		{"another version", "0.5.2", reads, "", ""},
		{"no version", "", reads, "", ""},
		{"the same version", "0.5.11", "module.exports = plugin(() => new Intl.NumberFormat())", "", ""},
		{"needs an engine", "0.5.2", "new Intl.NumberFormat()", engine, ""},
		{"needs an engine for its options", "0.5.2", "module.exports = plugin.withOptions(() => new Intl.NumberFormat())", engine, ""},
		{"needs an engine when it runs", "0.5.2", "module.exports = plugin.withOptions(() => () => new Intl.NumberFormat())", engine, ""},
		{"needs an engine for the theme", "0.5.2", "module.exports = plugin.withOptions(() => () => {}, () => ({ theme: { extend: { spacing: () => new Intl.NumberFormat() } } }))", engine, ""},
		{"a mistake", "0.5.2", "module.exports = plugin.withOptions(() => () => missing)", "missing is not defined", ""},
		{"a mistake for the API", "0.5.2", "module.exports = plugin.withOptions(() => ({ addVariant }) => addVariant('a b', 'mine'))", "a b", ""},
		{"throws", "0.5.2", "module.exports = plugin.withOptions(() => () => { throw new Error('too old') })", "too old", ""},
		{"no JavaScript", "0.5.2", "module.exports = }", `unexpected "}"`, ""},
		{"no options", "0.1.0", "module.exports = plugin(() => {})", "is not a function", "does not accept options"},
		{"no plugin", "0.5.2", "", "is not a function", "the file exports no plugin"},
	} {
		dir := writeProject(t, "\n-- node_modules/@tailwindcss/forms/package.json --\n"+fmt.Sprintf(`{ "version": %q }`, c.version)+
			"\n-- node_modules/@tailwindcss/forms/index.js --\nconst plugin = require('tailwindcss/plugin')\n"+c.plugin+
			"\n-- my.config.js --\nmodule.exports = { plugins: [require('@tailwindcss/forms')({ strategy: 'class' })] }"+
			"\n-- plugin.css --\n@plugin '@tailwindcss/forms' { strategy: class; } @tailwind utilities;"+
			"\n-- config.css --\n@config './my.config.js'; @tailwind utilities;").Dir
		for name, o := range map[string]Options{
			"Tailwind 3": {ConfigPath: filepath.Join(dir, "my.config.js"), InputCSS: "@tailwind components; @tailwind utilities;"},
			"@plugin":    {Version: 4, Input: filepath.Join(dir, "plugin.css")},
			"@config":    {Version: 4, Input: filepath.Join(dir, "config.css")},
		} {
			t.Run(c.name+", "+name, func(t *testing.T) {
				o.Dir, o.Candidates = dir, []string{"mine", "form-input"}
				res, err := Build(o)
				if err != nil {
					t.Fatal(err)
				}
				isPort := c.version == "0.5.11" || c.why != ""
				if strings.Contains(res.CSS, port) != isPort || strings.Contains(res.CSS, own) == isPort || strings.Contains(res.CSS, "[type='text']") {
					t.Errorf("CSS:\n%s", res.CSS)
				}
				var want []string
				if c.why != "" {
					why := c.why
					if name == "@plugin" && c.whyInCSS != "" {
						why = c.whyInCSS
					}
					want = []string{"go4wind can't use the @tailwindcss/forms " + c.version + " of this project: ", why, ". So it uses its own port of 0.5.11, and some styles can differ."}
					if c.why == engine {
						want = append(want, " The add-on go4windjs runs the plugin itself.")
					}
				}
				said := strings.Join(res.Warnings, "\n")
				for _, part := range want {
					if !strings.Contains(said, part) {
						t.Errorf("the warnings are %q, want %q", res.Warnings, part)
					}
				}
				if len(res.Warnings) > 1 || c.why == "" && said != "" {
					t.Errorf("the warnings are %q, want %q", res.Warnings, want)
				}
			})
		}
	}
}

// TestInstalledPluginTwice: the port takes the place of a plugin that can't be used wherever
// the config has it, and the others stay.
func TestInstalledPluginTwice(t *testing.T) {
	o := writeProject(t, `
-- node_modules/@tailwindcss/forms/package.json --
{ "version": "0.5.2" }
-- node_modules/@tailwindcss/forms/index.js --
module.exports = require('tailwindcss/plugin').withOptions(() => ({ theme }) => { if (theme('spacing.mine')) new Intl.NumberFormat() })
-- node_modules/tailwindcss-animate/package.json --
{ "version": "0.9.0" }
-- node_modules/tailwindcss-animate/index.js --
module.exports = ({ addUtilities, theme }) => addUtilities({ '.mine': { top: theme('spacing.mine') } })
-- mine.js --
module.exports = { content: ['./*.html'], plugins: [require('@tailwindcss/forms')({ strategy: 'class' })], theme: { extend: { spacing: { mine: '7px' } } } }
-- tailwind.config.js --
const forms = require('@tailwindcss/forms')
module.exports = { presets: [() => require('./mine')], corePlugins: { preflight: false }, plugins: [forms({ strategy: 'base' }), require('tailwindcss-animate'), forms] }
-- a.html --
mine form-input
`)
	res, err := Build(Options{Dir: o.Dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"[type='text']", ".form-input", ".mine {\n  top: 7px"} {
		if !strings.Contains(res.CSS, part) {
			t.Errorf("%q is not in\n%s", part, res.CSS)
		}
	}
	if len(res.Warnings) != 1 {
		t.Errorf("warnings %q", res.Warnings)
	}
}

// TestInstalledThemes: configs take a theme from the daisyUI that the project has.
func TestInstalledThemes(t *testing.T) {
	const files = `
-- tailwind.config.js --
module.exports = { theme: { extend: { colors: { mine: require('daisyui/src/theming/themes')['light']['primary'] } } } }`
	for _, c := range []struct{ version, want string }{{"", "color: oklch(49.12% 0.3096 275.75"}, {"4.12.24", "color: oklch(49.12% 0.3096 275.75"}, {"4.1.0", "color: var(--old)"}} {
		all := files
		if c.version != "" {
			all += "\n-- node_modules/daisyui/package.json --\n" + fmt.Sprintf(`{ "version": %q }`, c.version) +
				"\n-- node_modules/daisyui/src/theming/themes.js --\nmodule.exports = { light: { primary: 'var(--old)' } }"
		}
		res, err := Build(Options{Dir: writeProject(t, all).Dir, InputCSS: "@tailwind utilities;", Candidates: []string{"text-mine"}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(res.CSS, c.want) || res.Warnings != nil {
			t.Errorf("daisyUI %s: warnings %q, CSS:\n%s", c.version, res.Warnings, res.CSS)
		}
	}
}

// TestStdioInstalledPlugin: the stylesheets of a Node build share the plugin of the project
// too, and a program with a JavaScript engine loads it only once. Vite is not asked for a
// file, because the plugin has to keep its name: there is a port for that.
func TestStdioInstalledPlugin(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{
		"node_modules/@tailwindcss/forms/package.json": `{ "version": "0.5.2" }`,
		"node_modules/@tailwindcss/forms/index.js":     "let n = 0; module.exports = ({ addUtilities }) => addUtilities({ '.mine': { order: ++n } })",
		"app.css": "@plugin '@tailwindcss/forms'; @theme { --color-mine: red }",
	})
	var requests []stdioRequest
	for i := range 8 {
		name := p.path(fmt.Sprintf("%d.css", i))
		requests = append(requests, stdioRequest{CSS: "@reference './app.css'; .a { @apply mine }", From: name, Dir: p.dir, Vite: &viteRequest{File: name, Environment: "client"}},
			stdioRequest{Tree: treeOf(t, "@reference './app.css'; .a { @apply mine }", name), From: name, Dir: p.dir})
	}
	loaded := 0
	withEngine := Options{LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
		loaded++
		return tailwind4.LoadModule(r)
	}}
	for name, o := range map[string]Options{"go4wind": {}, "engine": withEngine} {
		seen := map[string]bool{}
		for _, got := range startStdio(t, o).askAtOnce(requests, func(q fileQuestion) string {
			if q.Kind == "js" {
				t.Errorf("%s: Vite is asked for %s", name, q.Name)
			}
			return ""
		}) {
			seen[got.CSS+asJSON(got.Tree)] = true
			if got.Error != nil || len(got.Warnings) > 0 {
				t.Errorf("%s: %+v, warnings %q", name, got.Error, got.Warnings)
			}
		}
		if len(seen) != len(requests) { // because n is another one each time
			t.Errorf("%s: %d different answers, want %d: %v", name, len(seen), len(requests), seen)
		}
	}
	if loaded != 1 {
		t.Errorf("the plugin was loaded %d times", loaded)
	}
}
