package tailwind4

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

const forFixes = `@import "go4wind/fixes.css";`

// small is a stylesheet for a test, with the only files that it can name.
type small struct {
	css, classes string
	sheet        string // is in "./m.css"
	module       string // is in "./m.js"
}

// build returns the CSS, or the text of the error.
func (s small) build(o Options) string {
	o.LoadStylesheet = func(id, base string) (Stylesheet, error) {
		if id != "./m.css" {
			return Stylesheet{}, fs.ErrNotExist
		}
		return Stylesheet{Content: s.sheet}, nil
	}
	o.LoadModule = func(r ModuleRequest) (Module, error) {
		r.ReadFile = func(name string) ([]byte, error) {
			if filepath.Base(name) != "m.js" {
				return nil, fs.ErrNotExist
			}
			return []byte("module.exports = " + s.module), nil
		}
		return readModule("m.js", r)
	}
	c, err := Compile(s.css, o)
	if err != nil {
		return err.Error()
	}
	css, err := c.Build(strings.Fields(s.classes))
	if err != nil {
		return err.Error()
	}
	return css
}

// TestFixes has a small stylesheet for each of Tailwind's mistakes that the import corrects.
// The number is that of the pull request for Tailwind, or of the report when there is none. The
// CSS, or the error, has the first text without the import and the second one with it.
func TestFixes(t *testing.T) {
	const red = "@theme { --color-red: #f00; } "
	const utilities = "@tailwind utilities; "
	const withModule = `@import "tailwindcss/utilities" layer(utilities); @config "./m.js"; `
	const base = `@import "tailwindcss/preflight";`
	for _, test := range []struct {
		number        int
		sheet         small
		without, with string
	}{
		// Colors, shadows and gradients
		{20886, small{css: utilities, classes: "shadow-[#0004_0_4px_8px]"},
			"--tw-shadow-color: #0004;",
			"--tw-shadow: var(--tw-shadow-color, #0004) 0 4px 8px;"},
		{20875, small{css: utilities, classes: "shadow-[0_0_round(5px,2px)_var(--c)]"},
			"--tw-shadow: 0 0 round(5px, 2px) var(--c);",
			"--tw-shadow: 0 0 round(5px, 2px) var(--tw-shadow-color, var(--c));"},
		{20861, small{css: utilities, classes: "from-[45deg]"},
			"--tw-gradient-from: 45deg;",
			"--tw-gradient-from-position: 45deg;"},
		{20859, small{css: "@theme { --spacing: 4px; }" + utilities, classes: "mask-conic-from-4"},
			"--tw-mask-conic-from-position: calc(var(--spacing) * 4);", ""},
		{20445, small{css: "@theme { --drop-shadow: 0 1px 2px red; }" + utilities, classes: "drop-shadow/50"},
			"--tw-drop-shadow: drop-shadow(var(--drop-shadow));",
			"--tw-drop-shadow: var(--tw-drop-shadow-size);"},
		{20609, small{css: red + utilities, classes: "bg-red/150"}, "150%", ""},
		{20606, small{css: "@theme prefix(tw) { --color-red: #f00; }" + utilities, classes: "tw:text-red/50"},
			"  color: var(--tw-color-red);",
			"  color: color-mix(in srgb, #f00 50%, transparent);"},
		{20735, small{css: `@theme { --color-a\.b: #f00; }` + utilities, classes: "text-a.b/50"},
			`  color: var(--color-a\.b);`,
			"  color: color-mix(in srgb, #f00 50%, transparent);"},
		{20788, small{css: red + utilities, classes: "bg-red/[0.07]"}, "var(--color-red) 7.000000000000001%", "var(--color-red) 7%"},
		{20784, small{css: utilities, classes: "bg-inherit/50"}, "color-mix(in oklab, inherit 50%, transparent)", ""},
		{20784, small{css: utilities, classes: "text-[unset]/50"}, "color-mix(in oklab, unset 50%, transparent)", ""},
		{20789, small{css: utilities, classes: "bg-[linear-gradient(red,blue),_url(/a.png)]"},
			"background-color: linear-gradient(red,blue), url(/a.png);",
			"background-image: linear-gradient(red,blue), url(/a.png);"},

		// The theme
		{20887, small{css: red + ".a { color: VAR(--color-red); }"}, "", "--color-red: #f00;"},
		{20394, small{css: "@theme { --spacing-none: 9px; }" + utilities, classes: "leading-none"},
			"line-height: var(--spacing-none);", "line-height: 1;"},
		{20394, small{css: "@theme { --spacing-md: 8px; --container-md: 28rem; }" + utilities, classes: "max-w-md"},
			"max-width: var(--spacing-md);", "max-width: var(--container-md);"},
		{20832, small{css: `@reference "./m.css"; @theme { --color-b: #08c; } .a { @apply bg-b; }`, sheet: red}, "", "--color-b: #08c;"},
		{20829, small{css: "@layer theme { @theme { --color-b: red; } .notice { color: red; } }"}, "", ".notice {"},
		{20834, small{css: "@theme { --animate-spin: spin 1s; @keyframes spin { to { rotate: 1turn; } } } @keyframes spin { to { opacity: 0; } }" + utilities, classes: "animate-spin"},
			"rotate: 1turn;", ""},
		{20598, small{css: "@theme { @keyframes fade { to { opacity: 0; } } } .a { animation-name: fade; }"}, "", "@keyframes fade {"},
		{20604, small{css: `@theme { --width-1\/2: 9px; } .a { width: theme(width.1/2); }`}, "color-mix(in oklab, 0.25rem 200%, transparent)", "width: 9px;"},
		{18102, small{css: "@theme { --text-stroke-red: red; } @utility text-stroke-* { --own: --value(--text-stroke-*); }" + utilities, classes: "text-stroke-red"},
			"font-size: var(--text-stroke-red);", ""},

		// Order, layers and selectors
		{15045, small{css: withModule, classes: "btn", module: "{ plugins: [({ addComponents }) => addComponents({ '.btn': { padding: '1rem' } })] }"},
			"@layer utilities {\n  .btn {", "@layer components {\n  .btn {"},
		{16531, small{css: utilities, classes: "hover:flex"}, "@media (hover: hover) {", "@media (hover: hover) or (device-width >= 1200px) {"},
		{20555, small{css: "@theme { --spacing: 1px; }" + utilities, classes: "w-1 inline-2"}, "width: var(--spacing);\n}\n.inline-2 {", "* 2);\n}\n.w-1 {"},
		{20833, small{css: red + "@utility btn { border: 1px solid; padding: 1px 2px; }" + utilities, classes: "btn border-red"}, "var(--color-red);\n}\n.btn {", "2px;\n}\n.border-red {"},
		{20828, small{css: "@layer { .a { color: red; } } @layer { .b { color: red; } }" + utilities}, "  }\n  .b {", "  }\n}\n@layer {\n  .b {"},
		{20835, small{css: "* > .item { &.active { color: red; } }" + utilities}, "\n.active {", "* > .item.active {"},
		{20827, small{css: "@custom-variant hocus { @variant hover { @slot; } @variant focus { @slot; } }" + utilities, classes: "group-hocus:flex"}, "", ":focus .group-hocus\\:flex"},
		{20827, small{css: "@custom-variant hocus { @variant hover { @slot; } @variant focus { @slot; } }" + utilities, classes: "peer-hocus:flex"}, "", ":focus ~ .peer-hocus\\:flex"},
		{20664, small{css: "@custom-variant tablet (@media (min-width: 1px) and (max-width: 9px));" + utilities, classes: "not-tablet:flex"},
			"@media not (min-width: 1px) and (max-width: 9px) {", "@media not ((min-width: 1px) and (max-width: 9px)) {"},
		{20732, small{css: `@import "./m.css" layer layer(a);`, sheet: ".a { color: red; }"}, "@layer a {", "An `@import` can only have one `layer(…)`"},
		{20732, small{css: `@import "./m.css" supports(gap: 1px) supports(top: 1px);`}, `@import "./m.css"`, "An `@import` can only have one `supports(…)`"},
		{20732, small{css: `@import "./m.css" supports() layer(a);`, sheet: ".a { color: red; }"}, "@layer a {", "`layer(…)` in an `@import` should come before any other functions or conditions"},

		// Reading CSS and class names
		{20853, small{css: utilities, classes: "w-[calc(2*var(--col_width))]"}, "calc(2 * var(--col width))", "calc(2 * var(--col_width))"},
		{20783, small{css: ".a { --x: foo)bar --alpha(red / 50%); }"}, "--x: bar color-mix(", "--x: foobar color-mix("},
		{20766, small{css: utilities, classes: "w-[{]"}, "width: {;", ""},
		{20738, small{css: "@THEME { --color-red: #f00; }" + utilities, classes: "bg-red"}, "@THEME {", "background-color: var(--color-red);"},
		{20738, small{css: utilities, classes: "border-[2PX]"}, "border-color: 2PX;", "border-width: 2px;"},
		{20738, small{css: ".a { :IS(&) .b { color: red; } }" + utilities}, ":IS(&)", ":is(.a) .b {"},
		{20630, small{css: ".a {\r  color: --alpha(red / 50%);\r}\r.b,\r.c { color: red; }"}, "Invalid declaration", ".b, .c {"},

		// Configs and plugins in JavaScript
		{19254, small{css: withModule, classes: "bg-lv-1", module: "{ theme: { extend: { colors: { lv: { 1: { DEFAULT: '#111', dark: '#112' } } } } } }"}, "", "background-color: #111;"},
		{20825, small{css: withModule, classes: "divide-x", module: "{ theme: { extend: { borderWidth: { DEFAULT: '7px' } } } }"}, "calc(1px * var(--tw-divide-x-reverse))", "calc(7px * var(--tw-divide-x-reverse))"},
		{20825, small{css: withModule, classes: "ring", module: "{ theme: { extend: { ringColor: { DEFAULT: '#f00' } } } }"}, "var(--tw-ring-color, currentcolor)", "var(--tw-ring-color, #f00)"},
		{20825, small{css: withModule, classes: "transition", module: "{ theme: { extend: { transitionDuration: { DEFAULT: '7s' } } } }"}, "transition-duration: var(--tw-duration, 0s)", "transition-duration: var(--tw-duration, 7s)"},
		{20872, small{css: withModule, classes: "container", module: "{ theme: { container: { screens: { lg: '900px', sm: '600px' } } } }"}, "max-width: 900px;\n    }\n  }\n  @media", "max-width: 600px;\n    }\n  }\n  @media"},
		{20830, small{css: withModule, classes: "a", module: "{ plugins: [({ addUtilities }) => addUtilities({ '.a': { backgroundImage: ['none', 'url(a.png)'] } })] }"}, "backgroundImage: none;", "background-image: none;"},
		{20826, small{css: `@import "tailwindcss/utilities" source(none); @config "./m.js";`, classes: "flex", module: "{ important: '#app' }"}, "\n.flex {", "#app .flex {"},

		// Base styles
		{15864, small{css: base}, "  box-sizing: border-box;\n  margin: 0;", "video, xmp), ::after, ::before, ::backdrop, ::file-selector-button {\n  margin: 0;"},
		{17945, small{css: base}, "", "[popover], dialog {\n  margin: auto;"},
		{20521, small{css: base}, "", "clip-path: inherit;"},
		{17646, small{css: base}, "  border-radius: 0;\n  background-color: transparent;", "  appearance: button;\n  background-color: transparent;"},

		// Crashes and unclear errors. The others of these are corrected without the import
		{20797, small{css: utilities + ".a { color: red; } /* .b { color: red; }"}, "* .b {", "Unterminated comment"},
	} {
		without, with := test.sheet, test.sheet
		with.css = forFixes + with.css
		got, fixed := without.build(Options{}), with.build(Options{})
		if !strings.Contains(got, test.without) || test.without != "" && strings.Contains(fixed, test.without) {
			t.Errorf("#%d: %q is not only there without the import:\n%s\n%s", test.number, test.without, got, difference(fixed, got))
		}
		if !strings.Contains(fixed, test.with) || test.with != "" && strings.Contains(got, test.with) {
			t.Errorf("#%d: %q is not only there with the import:\n%s\n%s", test.number, test.with, fixed, difference(fixed, got))
		}
		if test.without+test.with == "" {
			t.Errorf("#%d: %s", test.number, difference(fixed, got))
		}
	}
}

// TestFixesImport has the ways to write the import.
func TestFixesImport(t *testing.T) {
	const css, corrected = `@import "tailwindcss/utilities"; .a { @apply hover:flex }`, "@media (hover: hover) or (device-width >= 1200px)"
	for _, line := range []string{
		`@import "go4wind/fixes.css";`,
		`@import "go4wind/fixes";`,
		`@import 'go4wind/fixes.css' layer(a);`,
		`@import "go4wind/fixes.css" supports(display: grid) screen;`,
		`@import "go4wind/fixes.css" prefix(tw);`,
		`@import "go4wind/fixes.css" theme(static) source(none);`,
		`@reference "go4wind/fixes.css";`,
		`@IMPORT "go4wind/fixes.css";`,
		`@media screen { @import "go4wind/fixes.css"; }`,
		`@import "./m.css";`,
		`@reference "./m.css";`,
		`@\69mport "go4wind/fixes.css"; @import "./m.css";`,
	} {
		for _, all := range []string{line + css, css + line} {
			if out := (small{css: all, sheet: forFixes}).build(Options{}); !strings.Contains(out, corrected) {
				t.Errorf("%s: it corrects nothing\n%s", all, out)
			}
		}
	}
	for _, line := range []string{
		`/* @import "go4wind/fixes.css"; */`,
		`@import url("go4wind/fixes.css");`,
		`.b { content: '@import "go4wind/fixes.css";' }`,
		`@import "https://go.dev/go4wind/fixes.css";`,
		`@layer go4wind\/fixes;`,
	} {
		if out := (small{css: line + css}).build(Options{}); !strings.Contains(out, "@media (hover: hover) {") || strings.Contains(out, "device-width") {
			t.Errorf("%s: it is no import of the corrections\n%s", line, out)
		}
	}
	// Without a mistake in it, a stylesheet is only read once more
	if out := (small{css: `@import "go4wind/fixes.css"; @import "./gone.css";`}).build(Options{}); !strings.Contains(out, "file does not exist") {
		t.Errorf("a file that isn't there: %s", out)
	}
}

// TestFixesComponents: the components of plugins are in the layer for components, when there is
// one that loses against the utilities.
func TestFixesComponents(t *testing.T) {
	const module = `{ plugins: [({ addComponents, matchComponents, addUtilities }) => {
		addComponents({ '.btn': { padding: '1px' }, '.card': { margin: '1px' } })
		matchComponents({ box: (value) => ({ padding: value }) }, { values: { a: '2px' } })
		addUtilities({ '.tool': { padding: '3px' } })
	}] }`
	const names = "btn flex tool box-a md:btn"
	// outline says which rule is in which layer
	var outline func(nodes []*TreeNode) string
	outline = func(nodes []*TreeNode) string {
		var parts []string
		for _, n := range nodes {
			switch {
			case n.Type == "rule":
				parts = append(parts, n.Selector)
			case n.Name == "layer" && n.Nodes == nil:
				parts = append(parts, n.Params+";")
			case n.Type == "atrule":
				parts = append(parts, n.Params+"{"+outline(n.Nodes)+"}")
			}
		}
		return strings.Join(parts, " ")
	}
	for _, test := range []struct{ css, classes, want string }{
		{`@layer theme, base, components, utilities; @import "tailwindcss/utilities" layer(utilities);`, names,
			`theme, base, components, utilities; components{.box-a .btn (width >= 48rem){.md\:btn}} utilities{.flex .tool}`},
		{`@import "tailwindcss/utilities" layer(utilities);`, "flex", `utilities{.flex}`},
		{`@tailwind utilities;`, "btn flex tool", `.btn .flex .tool`},
		// Here components would win against utilities
		{`@layer utilities, components; @import "tailwindcss/utilities" layer(utilities);`, "btn flex tool",
			`utilities, components; utilities{.btn .flex .tool}`},
		{`@layer utilities {} @layer components {} @import "tailwindcss/utilities" layer(utilities);`, "btn flex",
			`utilities; components; utilities{.btn .flex}`},
		{`@import "tailwindcss/utilities" layer(tw.utilities);`, "btn flex", `tw.components{.btn} tw.utilities{.flex}`},
		{`@import "tailwindcss/utilities" layer(all);`, "btn flex", `all{.btn .flex}`},
		{`@layer a { @layer utilities { @tailwind utilities; } }`, "btn flex", `a{components{.btn} utilities{.flex}}`},
		{`@media print { @layer utilities { @tailwind utilities; } }`, "btn flex", `print{components{.btn} utilities{.flex}}`},
		// Of two that are important the one in the first layer wins, so that has to be the utility
		{`@import "tailwindcss/utilities" layer(utilities);`, "btn btn! flex", `components{.btn} utilities{.btn\! .flex}`},
		{`@import "tailwindcss/utilities" layer(utilities) important;`, "btn card! flex!", `components{.btn} utilities{.card\! .flex\!}`},
	} {
		s := small{css: forFixes + `@theme reference { --breakpoint-md: 48rem; }` + test.css + `@config "./m.js";`, classes: test.classes, module: module}
		css := s.build(Options{})
		nodes, err := ParseNodes(css)
		if err != nil {
			t.Fatalf("%s: %v, %s", test.css, err, css)
		}
		if got := outline(nodes); got != test.want {
			t.Errorf("%s with %s\n got %s\nwant %s", test.css, test.classes, got, test.want)
		}
		if strings.Contains(test.want, "components{.btn}") && strings.Contains(css, "padding: 1px !important;\n  }\n}\n@layer utilities") {
			t.Errorf("%s: a component is important\n%s", test.css, css)
		}
	}

	// With @apply they come first, too
	for apply, want := range map[string]string{"tool btn flex": "padding: 1px;\n  display: flex;\n  padding: 3px;", "btn! tool": "padding: 1px !important;\n  padding: 3px;"} {
		s := small{css: forFixes + `@import "tailwindcss/utilities" layer(utilities); .a { @apply ` + apply + `; } @config "./m.js";`, module: module}
		if css := s.build(Options{}); !strings.Contains(css, ".a {\n  "+want+"\n}") {
			t.Errorf("@apply %s is not %s, but\n%s", apply, want, css)
		}
	}
}

// TestFixesBaseStyles: what baseStyles looks for is in both stylesheets of Tailwind that have the
// base styles, once in each.
func TestFixesBaseStyles(t *testing.T) {
	for _, id := range []string{"tailwindcss", "tailwindcss/preflight"} {
		css, _, _ := fixes{}.builtIn(id)
		corrected, _, _ := fixes{true}.builtIn(id)
		count := func(css, part string) int { // it can be indented
			return strings.Count(css, part) + strings.Count(css, strings.ReplaceAll(part, "\n", "\n  "))
		}
		for _, fix := range baseFixes {
			if n := count(css, fix[0]); n != 1 {
				t.Errorf("%s has %d times\n%s", id, n, fix[0])
			}
			if n := count(corrected, fix[1]); n != 1 && fix[1] != "" {
				t.Errorf("the corrected %s has %d times\n%s", id, n, fix[1])
			}
		}
	}
	for _, id := range []string{"tailwindcss/theme", "tailwindcss/utilities"} {
		css, _, _ := fixes{}.builtIn(id)
		if corrected, _, _ := (fixes{true}).builtIn(id); corrected != css {
			t.Errorf("%s has changed", id)
		}
	}
}

// TestFixesRecorded compares with Tailwind after its mistakes were corrected there as well, see
// reference/tailwind4/fixes.mjs.
func TestFixesRecorded(t *testing.T) {
	var data struct {
		Files                           map[string][]recorded // the stylesheets of Tailwind's own tests
		Stylesheets                     []recorded
		Canonical                       []canonicalLists
		ClassOrder                      []orderedLists
		Classes, ClassLists, ThemePaths []string // hashes of what is in the recordings of these names
	}
	readRecorded(t, "../testdata/tailwind4/fixes.json.gz", &data)
	hash := func(text string) string {
		sum := sha256.Sum256([]byte(text))
		return hex.EncodeToString(sum[:])
	}
	same := func(t *testing.T, got, want string) {
		t.Helper()
		if hash(got) != want {
			t.Errorf("not the same. This is how to see the difference: reference/tailwind4/fixes.mjs")
		}
	}

	check := func(name string, all []recorded) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for i, r := range all {
				if !r.JS {
					r.fixes = fixes{true}
					t.Run(fmt.Sprintf("%d %s", i, r.Test), r.check)
				}
			}
		})
	}
	for name, all := range data.Files {
		check(name, all)
	}
	check("stylesheets", data.Stylesheets)

	for i, r := range data.Canonical {
		t.Run(fmt.Sprint("canonical ", i), func(t *testing.T) {
			t.Parallel()
			r.check(t, forFixes+r.CSS)
		})
	}
	t.Run("class order", func(t *testing.T) {
		t.Parallel()
		for _, r := range data.ClassOrder {
			r.check(t, forFixes+r.CSS)
		}
	})

	var classes recordedClasses
	readRecorded(t, "../testdata/tailwind4/classes.json.gz", &classes)
	for i, list := range classes.Lists {
		t.Run(list.Name, func(t *testing.T) {
			t.Parallel()
			same(t, build(t, forFixes+`@import "tailwindcss";`, list.Classes), data.Classes[i])
		})
	}
	var suggested struct{ Lists []recorded }
	readRecorded(t, "../testdata/tailwind4/class-lists.json.gz", &suggested)
	for i, r := range suggested.Lists {
		t.Run(fmt.Sprint("class list ", i), func(t *testing.T) {
			t.Parallel()
			r.fixes = fixes{true}
			c, err := r.compile("")
			if err != nil {
				t.Fatal(err)
			}
			prefix := ""
			if c.Prefix() != "" {
				prefix = c.Prefix() + ":"
			}
			var empty []string
			for _, class := range c.ClassList() {
				if !c.HasClass(prefix + class) {
					empty = append(empty, class)
				}
			}
			var all []string
			for _, names := range [][]string{c.ClassList(), empty, c.Variants()} {
				all = append(all, strings.Join(names, "\n"))
			}
			same(t, strings.Join(all, "\n\n"), data.ClassLists[i])
		})
	}
	var paths themePaths
	readRecorded(t, "../testdata/tailwind4/theme-paths.json.gz", &paths)
	for i, r := range paths.Results {
		t.Run(fmt.Sprint("theme paths ", i), func(t *testing.T) {
			t.Parallel()
			same(t, build(t, forFixes+paths.lookUp(r.Theme), nil), data.ThemePaths[i])
		})
	}
}
