package go4wind

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

// TestApplyReasons: after the message of Tailwind about a class in @apply comes what
// that class needs.
func TestApplyReasons(t *testing.T) {
	t.Parallel()
	const (
		theme3  = "module.exports = { theme: { fontSize: { body: '1rem' }, extend: { colors: { accent: { 500: 'red' } } } } }"
		utility = "In Tailwind 4 `@apply` only takes utilities: write "
	)
	files := map[string]string{
		"css/parts.css":             ".card { top: 0 }",
		"css/both.css":              ".card { top: 0 }\n.a { @apply card }",
		"node_modules/ui/style.css": ".ui-card { top: 0 }",
	}
	for _, tt := range []struct {
		version            int
		class, css, reason string
	}{
		// The theme lacks something
		{4, "bg-brand", "", "The theme has no color `brand`: add `--color-brand` to `@theme`"},
		{3, "bg-brand", "", "The theme has no color `brand`: add it to `theme.extend.colors`"},
		{4, "hover:border-border/50", "", "The theme has no color `border`: add `--color-border` to `@theme`"},
		{3, "hover:border-border/50", "", "The theme has no color `border`: add it to `theme.extend.colors`"},
		{4, "bg-hero", "", "The theme has no color or image `hero`: add `--color-hero` or `--background-image-hero` to `@theme`"},
		{3, "bg-hero", "", "The theme has no color or image `hero`: add it to `theme.extend.colors` or `theme.extend.backgroundImage`"},
		{4, "text-title", "", "The theme has no color or size `title`: add `--color-title` or `--text-title` to `@theme`"},
		{3, "text-title", "", "The theme has no color or size `title`: add it to `theme.extend.colors` or `theme.extend.fontSize`"},
		{4, "shadow-card", "", "The theme has no shadow or color `card`: add `--shadow-card` or `--color-card` to `@theme`"},
		{3, "shadow-card", "", "The theme has no shadow or color `card`: add it to `theme.extend.boxShadow` or `theme.extend.colors`"},
		{4, "font-heading", "", "The theme has no font `heading`: add `--font-heading` to `@theme`"},
		{3, "font-heading", "", "The theme has no font `heading`: add it to `theme.extend.fontFamily`"},
		{4, "animate-fade-in", "", "The theme has no animation `fade-in`: add `--animate-fade-in` to `@theme`"},
		{3, "animate-fade-in", "", "The theme has no animation `fade-in`: add it to `theme.extend.animation`"},
		{4, "xs:flex", "", "The theme has no breakpoint `xs`: add `--breakpoint-xs` to `@theme`"},
		{3, "xs:flex", "", "The theme has no breakpoint `xs`: add it to `theme.extend.screens`"},

		// It is for something else
		{4, "bg-blu-500", "", "Did you mean `bg-blue-500`?"},
		{3, "bg-blu-500", "", "Did you mean `bg-blue-500`?"},
		{3, "[color:red]/50", "", "It has no CSS, because Tailwind 3 takes no / after a property in brackets. Did you mean `[color:red]`?"},
		{4, "text-accent-50", "@theme { --color-accent-500: red }", "Did you mean `text-accent-500`?"},
		{3, "text-accent-50", "", "Did you mean `text-accent-500`?"},
		{4, "tab-smm", "@utility tab-sm { top: 0 }", "Did you mean `tab-sm`?"},
		{4, "bg-gray-150", "", "Did you mean `bg-gray-100` or `bg-gray-200`?"},
		{4, "hovr:flex", "", "Did you mean `hover:flex`?"},
		{4, "bg-opacity-50", "", "It is not in Tailwind 4, where opacities are written as in `bg-black/50`"},
		{4, "bg-opacity-50", "@utility tab { @apply bg-black bg-opacity-50 }", "It is not in Tailwind 4. Did you mean `bg-black/50`?"},
		{4, "text-black-50", "", "The theme has no color `black-50`: add `--color-black-50` to `@theme`. Did you mean `text-black`?"},
		{4, "animate-in", "", "It is in a plugin: add `@plugin \"tailwindcss-animate\";`"},
		{3, "animate-in", "", "It is in a plugin: add `require(\"tailwindcss-animate\")` to `plugins`"},
		{4, "text-lg", "@theme { --text-*: initial }", "Only Tailwind's default theme has it"},
		{3, "text-lg", "", "Only Tailwind's default theme has it"},
		{4, "input-bordered", "@plugin 'daisyui';", "It is not in daisyUI 5, where `input` has a border without it"},
		{4, "tabs-boxed", "@plugin 'daisyui';", "It is not in daisyUI 5. Did you mean `tabs-box`?"},
		{4, "online", "@plugin 'daisyui'; @utility tab { @apply avatar online }", "It is not in daisyUI 5. Did you mean `avatar-online`?"},
		{4, "group", "", "It has no CSS of its own, so it has to be in the page: `class=\"group\"`"},
		{4, "peer/name", "", "It has no CSS of its own, so it has to be in the page: `class=\"peer/name\"`"},

		// It is one of the stylesheet's own
		{4, "btn", ".btn { top: 0 }", utility + "`.btn { … }` as `@utility btn { … }`"},
		{4, "md:btn!", "@layer components { .btn { @apply flex } }", utility + "`.btn { … }` as `@utility btn { … }`"},
		{4, "bg-brand", ".bg-brand { top: 0 }", utility + "`.bg-brand { … }` as `@utility bg-brand { … }`"},
		{4, "card", "@import './parts.css';", utility + "`.card { … }` in css/parts.css as `@utility card { … }`"},
		{4, "card", "@import './both.css';", utility + "`.card { … }` as `@utility card { … }`"},
		{4, "ui-card", "@import 'ui/style.css';", "In Tailwind 4 `@apply` only takes utilities, and `.ui-card { … }` in node_modules/ui/style.css is none"},

		// Tailwind 3 took it for all of them
		{4, "!important", "/* 🎉🎉🎉🎉🎉🎉🎉🎉🎉🎉🎉🎉 */ .c { @apply m-1; } @utility tab { @apply p-4 hover:!flex  m-2! !important; top: 0 }", "In Tailwind 4 each class has a `!` of its own: write `@apply p-4! hover:!flex m-2!`"},
		{4, "!important", "@utility tab { @apply flex !important }", "In Tailwind 4 each class has a `!` of its own: write `@apply flex!`"},

		// Nothing is known
		{4, "nothing", "", ""},
		{3, "nothing", "", ""},
		{4, "Btn", ".Btn { top: 0 }", ""}, // @utility takes no such name
	} {
		all := map[string]string{"css/app.css": "@tailwind utilities; " + tt.css + " .a { @apply " + tt.class + "; }", "tailwind.config.js": theme3}
		says := "The `" + tt.class + "` class does not exist. If `" + tt.class + "` is a custom class, make sure it is defined within a `@layer` directive."
		if tt.version == 4 {
			all = map[string]string{"css/app.css": "@import 'tailwindcss'; " + tt.css + " .a { @apply " + tt.class + "; }"}
			says = "Cannot apply unknown utility class `" + tt.class + "`"
			if variant, _, _ := strings.Cut(tt.class, ":"); variant == "hovr" || variant == "xs" {
				says = "Cannot apply utility class `" + tt.class + "` because the `" + variant + "` variant does not exist"
			}
			if tt.reason != "" {
				says += "."
			}
		}
		for name, text := range files {
			all[name] = text
		}
		p := newProject(t, all)
		_, err := Build(Options{Dir: p.dir, Input: p.path("css/app.css"), Candidates: []string{"flex"}})
		got := strings.ReplaceAll(filepath.ToSlash(fmt.Sprint(err)), filepath.ToSlash(p.dir)+"/", "")
		_, got, _ = strings.Cut(got, ".css:")
		got = regexp.MustCompile(`^\d+:\d+: `).ReplaceAllString(got, "")
		if want := strings.TrimSuffix(says+" "+tt.reason, " "); got != want {
			t.Errorf("Tailwind %d, %s\ngot  %s\nwant %s", tt.version, all["css/app.css"], got, want)
		}
	}
}

// withoutReason is an error of Tailwind 3 without what a class in @apply needs, which
// only go4wind says.
func withoutReason(err error) string {
	return regexp.MustCompile("(within a `@layer` directive\\.) .*").ReplaceAllString(err.Error(), "$1")
}

// TestMissingPlugins: with Tailwind 4 too, the message about a plugin that isn't
// there names those that need no file.
func TestMissingPlugins(t *testing.T) {
	names := ", and not one of the plugins that go4wind has (" + strings.Join(tailwind4.PluginNames(), ", ") + ")"
	p := newProject(t, map[string]string{
		"own.js":             "const x = require('chroma-js')\nmodule.exports = x",
		"local.js":           "module.exports = require('./chroma-js')",
		"tailwind.config.js": "module.exports = {\n  plugins: [require('daisy-ui')] }",
	})
	for css, want := range map[string]string{
		"@plugin 'daisy-ui';":              "css/app.css:2:1: Can't resolve 'daisy-ui' in 'css': it is not installed" + names,
		"@plugin './none.js';":             "css/app.css:2:1: Can't resolve './none.js' in 'css'",
		"@config './none.js';":             "css/app.css:2:1: Can't resolve './none.js' in 'css'",
		"@config 'none';":                  "css/app.css:2:1: Can't resolve 'none' in 'css'",
		"@plugin '../own.js';":             "own.js:1:11: cannot find \"chroma-js\": it is not installed" + names,
		"@plugin '../local.js';":           "local.js:1:18: cannot find \"./chroma-js\"",
		"@config '../tailwind.config.js';": "tailwind.config.js:2:13: cannot find \"daisy-ui\": it is not installed" + names,
	} {
		p.write("css/app.css", "@import 'tailwindcss';\n"+css)
		_, err := Build(Options{Dir: p.dir, Input: p.path("css/app.css")})
		got := strings.ReplaceAll(filepath.ToSlash(fmt.Sprint(err)), filepath.ToSlash(p.dir)+"/", "")
		if got != want {
			t.Errorf("%s\ngot  %s\nwant %s", css, got, want)
		}
	}

	// An app can have a function of its own for them
	p.write("css/app.css", "@import 'tailwindcss';\n@plugin 'daisy-ui';")
	own := func(tailwind4.ModuleRequest) (tailwind4.Module, error) {
		return tailwind4.Module{}, errors.New("no such plugin")
	}
	if _, err := Build(Options{Dir: p.dir, Input: p.path("css/app.css"), LoadModule: own}); err == nil || !strings.HasSuffix(err.Error(), "no such plugin") {
		t.Errorf("with LoadModule: %v", err)
	}
}

// TestNodeBuildErrors: a Node build gets Tailwind's own words.
func TestNodeBuildErrors(t *testing.T) {
	p := newProject(t, map[string]string{"own.js": "module.exports = require('chroma-js')", "tailwind.config.js": "module.exports = {}"})
	b := startStdio(t, Options{})
	check := func(req stdioRequest, want string) {
		t.Helper()
		req.From, req.Dir = p.path("app.css"), p.dir
		got := b.askWith(req, func(fileQuestion) string { return "" })
		if got.Error == nil || got.Error.Reason != want {
			t.Errorf("got  %s\nwant %s", asJSON(got.Error), want)
		}
	}
	for css, want := range map[string]string{
		".a { @apply bg-brand; }": "Cannot apply unknown utility class `bg-brand`",
		".a { @apply btn; }":      "Cannot apply unknown utility class `btn`",
		"@plugin 'daisy-ui';":     "Can't resolve 'daisy-ui' in '" + p.dir + "'",
		"@import 'ui/theme.css';": "Can't resolve 'ui/theme.css' in '" + p.dir + "'",
		"@plugin './own.js';":     p.path("own.js") + ":1:18: cannot find \"chroma-js\": it is not installed",
	} {
		css = "@import 'tailwindcss';\n.btn { top: 0 }\n" + css
		check(stdioRequest{Tree: treeOf(t, css, p.path("app.css"))}, want)
		check(stdioRequest{CSS: css, Vite: &viteRequest{File: p.path("app.css"), Environment: "client"}}, want)
	}
	check(stdioRequest{CSS: "@tailwind utilities; .a { @apply bg-brand }"}, "The `bg-brand` class does not exist. If `bg-brand` is a custom class, make sure it is defined within a `@layer` directive.")
}
