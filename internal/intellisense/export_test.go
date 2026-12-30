package intellisense

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// plainOf returns the values of a theme as lines, without those of Tailwind's own theme that every
// stylesheet has.
func plainOf(s *System, own map[string]bool) string {
	var b strings.Builder
	for _, v := range s.PlainValues() {
		if own[v.Variable()] {
			continue
		}
		if v.Theme != "" {
			b.WriteString(v.Theme + " ")
		}
		fmt.Fprintf(&b, "%s: %s\n", v.Variable(), v.Value)
	}
	return b.String()
}

func system4(t *testing.T, css string) *System {
	t.Helper()
	c, err := tailwind4.Compile(css, tailwind4.Options{Base: t.TempDir(), LoadStylesheet: tailwind4.LoadFile, LoadModule: tailwind4.LoadModule})
	if err != nil {
		t.Fatal(err)
	}
	s := For4(c)
	s.Sheet = func() string {
		css, err := c.Build(nil)
		if err != nil {
			t.Fatal(err)
		}
		return css
	}
	return s
}

func TestPlainValues(t *testing.T) {
	const theme = "--color-ink: oklch(0.43 0.19 279);"
	for _, tt := range []struct{ name, css, want string }{
		{"colors", `@theme { --color-a: white; --color-b: hsl(0 0% 100% / 50%); --color-c: oklch(0.43 0.19 279); --color-d: transparent; --color-e: currentColor; --color-f: color-mix(in oklab, #3f3cbb 90%, black); }`,
			"--color-a: #ffffff\n--color-b: #ffffff80\n--color-c: #4135b3\n--color-d: transparent\n--color-e: currentColor\n--color-f: #3533a2\n"},
		{"made of others", "@theme {" + theme + "--color-a: var(--color-ink); --color-b: --alpha(var(--color-a) / 20%); --color-c: oklch(from var(--color-ink) l c h / 50%); --color-d: oklch(from --alpha(#f00 / 50%) l c h); }",
			"--color-ink: #4135b3\n--color-a: #4135b3\n--color-b: #4135b333\n--color-c: #4135b380\n--color-d: #ff000080\n"},
		{"sizes", "@theme { --spacing: 0.25rem; --spacing-a: --spacing(4.5); --spacing-b: 1.125em; --text-sm: 0.875rem; --text-sm--line-height: calc(1.25 / 0.875); --width-page: min(100% - 2rem, 60rem); --radius-x: 3px; }",
			"--spacing: 4px\n--spacing-a: 18px\n--spacing-b: 1.125em\n--text-sm: 14px\n--text-sm--line-height: 1.428571\n--width-page: min(100% - 32px, 960px)\n--radius-x: 3px\n"},
		{"breakpoints as a browser is asked about them", "@theme { --breakpoint-md: 48rem; --breakpoint-xs: 20em; }", "--breakpoint-md: 48rem\n--breakpoint-xs: 20em\n"},
		{"shadows", `@theme { --shadow-a: 0 1px 0.25rem 0 rgb(0 0 0 / 0.1), inset 0 0 1px var(--color-a); --color-a: oklch(1 0 0); --drop-shadow-a: 0 calc(1rem / 4) hsl(0 0% 0%); }`,
			"--shadow-a: 0 1px 4px 0 #0000001a, inset 0 0 1px #ffffff\n--color-a: #ffffff\n--drop-shadow-a: 0 4px #000000\n"},
		{"texts", `@theme { --font-a: "Inter (rgb)", sans-serif; --ease-a: cubic-bezier(0.4, 0, 1, 1); --animate-a: spin 1s linear infinite; --content-a: "a  b"; }`,
			"--font-a: \"Inter (rgb)\", sans-serif\n--ease-a: cubic-bezier(0.4, 0, 1, 1)\n--animate-a: spin 1s linear infinite\n--content-a: \"a  b\"\n"},
		{"what stands for nothing", "@theme { --font-a: initial; --font-b: --theme(--font-c, initial); --color-a: var(--nowhere); }", "--color-a: var(--nowhere)\n"},
		{"a prefix", `@theme prefix(tw) { --color-a: white; --color-b: var(--tw-color-a); }`, "--color-a: #ffffff\n--color-b: #ffffff\n"},
		{"a circle", `@theme { --color-a: var(--color-b); --color-b: var(--color-a); }`, "--color-a: var(--color-a)\n--color-b: var(--color-b)\n"},

		{"dark in the theme", themeSwitch + `@theme { --color-a: white; --color-b: var(--color-a); --color-c: red; --shadow-a: 0 0 1px var(--color-a); } @theme dark { --color-a: black; --color-c: red; }`,
			"--color-a: #ffffff\n--color-b: #ffffff\n--color-c: #ff0000\n--shadow-a: 0 0 1px white\ndark --color-a: #000000\ndark --color-b: #000000\ndark --shadow-a: 0 0 1px black\n"},
		{"several of them", themeSwitch + `@custom-variant dark (&:where(.dark, .dark *)); @custom-variant ocean (&:where([data-theme=ocean], [data-theme=ocean] *));
			@theme { --color-a: white; --color-b: #111; } @theme ocean:dark { --color-a: navy; } @theme ocean { --color-b: teal; --color-a: aqua; } @theme dark { --color-a: --alpha(black / 50%); }`,
			"--color-a: #ffffff\n--color-b: #111111\nocean --color-a: #00ffff\nocean --color-b: #008080\ndark --color-a: #00000080\nocean:dark --color-a: #000080\n"},
		{"by a class or the system", themeSwitch + `@custom-variant dark { &:where(.dark, .dark *) { @slot; } @media (prefers-color-scheme: dark) { &:where(.auto, .auto *) { @slot; } } }
			@theme { --color-a: white; } @theme dark { --color-a: black; }`, "--color-a: #ffffff\ndark --color-a: #000000\n"},
		{"as in shadcn/ui", `@theme inline { --color-a: var(--a); --radius-sm: calc(var(--radius) * 0.6); } :root { --a: oklch(1 0 0); --radius: 0.625rem; } .dark { --a: oklch(1 0 0 / 10%); --other: 1; }`,
			"--color-a: #ffffff\n--radius-sm: 6px\ndark --color-a: #ffffff1a\n"},
		{"only in themes", `@theme inline { --color-a: var(--a); --color-b: var(--b, #abc); } .light { --a: white; } .dark { --a: black; --b: red; }`,
			"--color-a: var(--a)\n--color-b: #aabbcc\nlight --color-a: #ffffff\ndark --color-a: #000000\ndark --color-b: #ff0000\n"},
		{"light-dark()", `@theme { --color-a: light-dark(white, rgb(0 0 0 / 50%)); --color-b: --alpha(var(--color-a) / 50%); --color-c: light-dark(var(--c), var(--c)); --shadow-a: 0 0 1px light-dark(var(--color-a), red), 0 0 light-dark(#111, #222); }
			:root { --c: light-dark(#333, #444); } .dark { --c: #555; }`,
			"--color-a: #ffffff\n--color-b: #ffffff80\n--color-c: #333333\n--shadow-a: 0 0 1px white, 0 0 #111\ndark --color-a: #00000080\ndark --color-b: #00000040\ndark --color-c: #555555\ndark --shadow-a: 0 0 1px red, 0 0 #222\n"},
		{"other rules for themes", `@theme { --color-a: var(--a, red); } @media (prefers-color-scheme: dark) { :root:not(.light) { --a: black; } } [data-theme="blue sky"] { --a: blue; } html[data-theme="sea"] { --a: teal; } .card .title { --a: gray; } .theme-x { --a: lime; }`,
			"--color-a: #ff0000\ndark --color-a: #000000\nsea --color-a: #008080\ntheme-x --color-a: #00ff00\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := plainOf(system4(t, tt.css+"@tailwind utilities;"), nil); got != tt.want {
				t.Errorf("%s\ngot\n%s\nwant\n%s", tt.css, got, tt.want)
			}
		})
	}
}

const themeSwitch = `@import "go4wind/theme.css";`

func TestPlainValues3(t *testing.T) {
	config := `module.exports = { darkMode: "class", theme: {
		screens: { sm: "640px", wide: { min: "1000px", max: "1200px" } },
		extend: {
			colors: { brand: { DEFAULT: "#3f3cbb", 500: "hsl(var(--brand))" }, border: "rgb(var(--border) / <alpha-value>)" },
			fontFamily: { brand: ["Inter", "sans-serif"] },
			fontSize: { huge: ["4rem", { lineHeight: "1.1", letterSpacing: "-0.02em", fontWeight: "700" }], small: ["0.5rem", "1rem"] },
			spacing: { "1.5x": "1.1rem" }, borderWidth: { hair: "0.5px" }, boxShadow: { two: ["0 0 1px red", "0 0 1rem rgb(0 0 0 / 0.5)"] },
		},
	} }`
	css := ":root { --brand: 241 50% 48%; --border: 1 2 3 } .dark { --border: 4 5 6 }"
	system := func(config string) *System {
		cfg, err := tailwind.LoadConfigFile("tailwind.config.js", func(string) ([]byte, error) { return []byte(config), nil })
		if err != nil {
			t.Fatal(err)
		}
		e, err := tailwind.NewEditor(cfg, "@tailwind utilities;", tailwind.Options{})
		if err != nil {
			t.Fatal(err)
		}
		s := For3(cfg, e)
		s.Sheet = func() string { return css }
		return s
	}
	own := map[string]bool{}
	for _, v := range system("module.exports = {}").PlainValues() {
		own[v.Variable()] = true
	}
	for name, want := range map[string]bool{"--color-red-500": true, "--breakpoint-md": true, "--spacing-4": true, "--text-sm": true, "--text-sm--line-height": true, "--grid-column-start-1": false, "--background-color-red-500": false} {
		if own[name] != want {
			t.Errorf("Tailwind's own values have %s: %v", name, own[name])
		}
	}
	want := `--breakpoint-wide-min: 1000px
--breakpoint-wide-max: 1200px
--border-width-hair: 0.5px
--shadow-two: 0 0 1px red, 0 0 16px #00000080
--color-brand-500: #3f3db8
--color-brand: #3f3cbb
--color-border: #010203
--font-brand: Inter, sans-serif
--text-huge: 64px
--text-huge--line-height: 1.1
--text-huge--letter-spacing: -0.02em
--text-huge--font-weight: 700
--text-small: 8px, 16px
--spacing-1.5x: 17.6px
dark --color-border: #040506
`
	if got := plainOf(system(config), own); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
