package tailwind4

import (
	"fmt"
	"strings"
	"testing"
)

// themed builds a stylesheet with nothing in it but a theme and the classes. It returns the
// CSS without the variables of the classes. The corrections of Tailwind's mistakes don't change it.
func themed(t *testing.T, css, classes string) string {
	t.Helper()
	outs := [2]string{themeSwitch, themeSwitch + forFixes}
	for i, start := range outs {
		_, out, _ := strings.Cut(build(t, start+css+"@tailwind utilities;", strings.Fields(classes)), "*/\n")
		outs[i], _, _ = strings.Cut(strings.TrimPrefix(out, "@layer properties;\n"), "@property")
	}
	if with := strings.ReplaceAll(outs[1], " or (device-width >= 1200px)", ""); with != outs[0] {
		t.Errorf("%s with the corrections:\n%s\nwithout them:\n%s", css, with, outs[0])
	}
	return outs[0]
}

const (
	light     = "@theme { --color-surface: white; --color-ink: #111; }\n"
	darkClass = "@custom-variant dark (&:where(.dark, .dark *));\n"
	dark      = "@theme dark { --color-surface: black; }\n"
)

// TestThemeVariant: the values for a variant count where its classes do, whatever that goes by.
func TestThemeVariant(t *testing.T) {
	for _, tt := range []struct{ name, variant, theme, want string }{
		{"the system", "", "dark", `
@media (prefers-color-scheme: dark) {
  :root, :host {
    --color-surface: black;
  }
}`},
		{"a class, as in Tailwind's documentation", darkClass, "dark", `
.dark {
  --color-surface: black;
}`},
		{"a class, as in shadcn/ui", "@custom-variant dark (&:is(.dark *));", "dark", `
.dark {
  --color-surface: black;
}`},
		{"a class, as in version 3", "@custom-variant dark (.dark &);", "dark", `
.dark {
  --color-surface: black;
}`},
		{"a class on one element", "@custom-variant dark (html.dark &);", "dark", `
html.dark {
  --color-surface: black;
}`},
		{"an attribute", "@custom-variant dark (&:where([data-theme=dark], [data-theme=dark] *));", "dark", `
[data-theme=dark] {
  --color-surface: black;
}`},
		{"one of several", "@custom-variant dark (&:is([data-theme=dark] *, [data-theme=night] *), .dark &, .dark&);", "dark", `
[data-theme=dark], [data-theme=night], .dark {
  --color-surface: black;
}`},
		{"what a page says, or else the system", `@custom-variant dark {
			&:where([data-theme=dark], [data-theme=dark] *) { @slot; }
			@media (prefers-color-scheme: dark) { &:where(:not([data-theme=light], [data-theme=light] *)) { @slot; } }
		}`, "dark", `
[data-theme=dark] {
  --color-surface: black;
}
@media (prefers-color-scheme: dark) {
  :root:where(:not([data-theme=light], [data-theme=light] *)) {
    --color-surface: black;
  }
}`},
		{"the system, where a page leaves it to that", `@custom-variant dark {
			&:where(.dark, .dark *) { @slot; }
			@media (prefers-color-scheme: dark) { &:where(.auto, .auto *) { @slot; } }
		}`, "dark", `
.dark {
  --color-surface: black;
}
@media (prefers-color-scheme: dark) {
  .auto {
    --color-surface: black;
  }
}`},
		{"but not in a part", "@custom-variant dark (&:where(.dark, .dark *):not(.light *));", "dark", `
.dark:where(:not(.light *)) {
  --color-surface: black;
}`},
		{"a checkbox", "@custom-variant dark (:root:has(#dark:checked) &);", "dark", `
:root:has(#dark:checked) {
  --color-surface: black;
}`},
		{"a variant of its own name", "@custom-variant ocean (&:where(.ocean, .ocean *));", "ocean", `
.ocean {
  --color-surface: black;
}`},
		{"no name at all", "", "data-[theme=ocean]", `
[data-theme="ocean"] {
  --color-surface: black;
}`},
		{"an element around it", "", "in-data-[theme=ocean]", `
[data-theme="ocean"] {
  --color-surface: black;
}`},
		{"a selector", "", "[.ocean_&]", `
.ocean {
  --color-surface: black;
}`},
		{"two at once", darkClass + "@custom-variant ocean (&:where(.ocean, .ocean *));", "ocean:dark", `
.ocean:is(.dark, .dark *), .dark:is(.ocean, .ocean *) {
  --color-surface: black;
}`},
		{"two at once, of which the element has to be one", darkClass, "dark:data-[theme=ocean]", `
[data-theme="ocean"]:is(.dark, .dark *) {
  --color-surface: black;
}`},
		{"two at once, one of the system", "@custom-variant ocean (&:where(.ocean, .ocean *));", "ocean:dark", `
@media (prefers-color-scheme: dark) {
  .ocean {
    --color-surface: black;
  }
}`},
		{"not another one", darkClass, "not-dark", `
:root:where(:not(*:where(.dark, .dark *))) {
  --color-surface: black;
}`},
		{"more contrast", "", "contrast-more", `
@media (prefers-contrast: more) {
  :root, :host {
    --color-surface: black;
  }
}`},
		{"a wide window", "", "md", `
@media (width >= 48rem) {
  :root, :host {
    --color-surface: black;
  }
}`},
		{"a language from right to left", "", "rtl", `
:root:dir(rtl), [dir="rtl"] {
  --color-surface: black;
}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			css := "@theme { --breakpoint-md: 48rem; }" + tt.variant + light + strings.ReplaceAll(dark, "dark", tt.theme)
			want := `:root, :host {
  --color-surface: white;
}` + tt.want + `
.bg-surface {
  background-color: var(--color-surface);
}
`
			if got := themed(t, css, "bg-surface"); got != want {
				t.Errorf("%s\n%s", css, difference(got, want))
			}
		})
	}
}

// TestThemeVariantValues: what a `@theme dark` can say.
func TestThemeVariantValues(t *testing.T) {
	for _, tt := range []struct{ name, css, classes, want string }{
		{"only what is used", light + "@theme dark { --color-surface: black; --color-ink: #eee; }", "text-ink", `
:root, :host {
  --color-ink: #111;
}
.dark {
  --color-ink: #eee;
}
.text-ink {
  color: var(--color-ink);
}
`},
		{"nothing is used", light + dark, "flex", `
.flex {
  display: flex;
}
`},
		{"used in the stylesheet", light + dark + "@theme dark { --color-ink: var(--color-surface) } p { color: var(--color-ink) }", "", `
:root, :host {
  --color-surface: white;
  --color-ink: #111;
}
.dark {
  --color-surface: black;
  --color-ink: var(--color-surface);
}
p {
  color: var(--color-ink);
}
`},
		{"all of them", light + "@theme static dark { --color-surface: black }", "flex", `
:root, :host {
  --color-surface: white;
}
.dark {
  --color-surface: black;
}
.flex {
  display: flex;
}
`},
		// The rule for two at once is behind those for one, wherever it is
		{"in this order", light + "@theme ocean:dark { --color-surface: navy } @theme ocean { --color-surface: teal } @theme dark { --color-surface: black }", "bg-surface", `
:root, :host {
  --color-surface: white;
}
.ocean {
  --color-surface: teal;
}
.dark {
  --color-surface: black;
}
.ocean:is(.dark, .dark *), .dark:is(.ocean, .ocean *) {
  --color-surface: navy;
}
.bg-surface {
  background-color: var(--color-surface);
}
`},
		// --color-line is worked out where it is set, so a dark part of a page needs it again
		{"a variable with another one in it", "@theme { --color-ink: #111; --color-line: --alpha(var(--color-ink) / 20%); --color-edge: var(--color-line); }" +
			"@theme dark { --color-ink: #eee; }", "border-edge", `
:root, :host {
  --color-ink: #111;
  --color-line: color-mix(in srgb, #111 20%, transparent);
  @supports (color: color-mix(in lab, red, red)) {
    --color-line: color-mix(in oklab, var(--color-ink) 20%, transparent);
  }
  --color-edge: var(--color-line);
}
.dark {
  --color-ink: #eee;
  --color-line: color-mix(in srgb, #111 20%, transparent);
  @supports (color: color-mix(in lab, red, red)) {
    --color-line: color-mix(in oklab, var(--color-ink) 20%, transparent);
  }
  --color-edge: var(--color-line);
}
.border-edge {
  border-color: var(--color-edge);
}
`},
		// Under the shadow is a color that is a little transparent, so the class says it again for the
		// night, and only for what the variant is for
		{"for all but one part of the page", "@custom-variant night { @media (prefers-color-scheme: dark) { &:where(:not([data-theme=light], [data-theme=light] *)) { @slot; } } }" +
			"@theme { --text-shadow-sm: 0 1px 1px #0002; } @theme night { --text-shadow-sm: 0 1px 1px #000; }", "text-shadow-sm", `
.text-shadow-sm {
  text-shadow: 0 1px 1px var(--tw-text-shadow-color, #0002);
  @media (prefers-color-scheme: dark) {
    &:where(:not([data-theme=light], [data-theme=light] *)) {
      text-shadow: 0 1px 1px var(--tw-text-shadow-color, #000);
    }
  }
}
`},
		{"before the theme that it is for", "@theme dark { --color-surface: black; }" + light, "bg-surface", `
:root, :host {
  --color-surface: white;
}
.dark {
  --color-surface: black;
}
.bg-surface {
  background-color: var(--color-surface);
}
`},
		{"taken back", light + dark + "@theme dark { --color-surface: initial }", "bg-surface", `
:root, :host {
  --color-surface: white;
}
.bg-surface {
  background-color: var(--color-surface);
}
`},
		{"a color that is taken out", light + dark + "@theme { --color-*: initial; --color-surface: gray; }", "bg-surface", `
:root, :host {
  --color-surface: gray;
}
.bg-surface {
  background-color: var(--color-surface);
}
`},
		// A package can bring both, and the project one that is for both
		{"a value of the project", "@theme default { --color-surface: white; --color-ink: #111; } @theme default dark { --color-surface: black; --color-ink: #eee; }" +
			"@theme { --color-ink: teal; }", "bg-surface text-ink", `
:root, :host {
  --color-surface: white;
  --color-ink: teal;
}
.dark {
  --color-surface: black;
}
.bg-surface {
  background-color: var(--color-surface);
}
.text-ink {
  color: var(--color-ink);
}
`},
		{"a value of the project for dark", "@theme default dark { --color-surface: black; } @theme default { --color-surface: white; }" +
			"@theme dark { --color-surface: navy; } @theme default dark { --color-surface: black; }", "bg-surface", `
:root, :host {
  --color-surface: white;
}
.dark {
  --color-surface: navy;
}
.bg-surface {
  background-color: var(--color-surface);
}
`},
		// Classes that have the value and not the variable
		{"inline", "@theme inline { --color-surface: white; }" + dark, "bg-surface hover:bg-surface!", `
.bg-surface {
  background-color: white;
  &:where(.dark, .dark *) {
    background-color: black;
  }
}
@media (hover: hover) {
  .hover\:bg-surface\!:hover {
    background-color: white !important;
  }
  .hover\:bg-surface\!:where(.dark, .dark *):hover {
    background-color: black !important;
  }
}
`},
		{"a shadow", "@theme { --text-shadow-sm: 0 1px 1px #0002; } @theme dark { --text-shadow-sm: 0 1px 1px #000; } @theme ocean:dark { --text-shadow-sm: 0 1px 1px navy; }",
			"text-shadow-sm before:text-shadow-sm", `
.text-shadow-sm {
  text-shadow: 0 1px 1px var(--tw-text-shadow-color, #0002);
  &:where(.dark, .dark *) {
    text-shadow: 0 1px 1px var(--tw-text-shadow-color, #000);
  }
  &:where(.ocean, .ocean *):where(.dark, .dark *) {
    text-shadow: 0 1px 1px var(--tw-text-shadow-color, navy);
  }
}
.before\:text-shadow-sm::before {
  content: var(--tw-content);
  text-shadow: 0 1px 1px var(--tw-text-shadow-color, #0002);
}
.before\:text-shadow-sm:where(.dark, .dark *)::before {
  content: var(--tw-content);
  text-shadow: 0 1px 1px var(--tw-text-shadow-color, #000);
}
.before\:text-shadow-sm:where(.ocean, .ocean *):where(.dark, .dark *)::before {
  content: var(--tw-content);
  text-shadow: 0 1px 1px var(--tw-text-shadow-color, navy);
}
`},
		{"@apply", "@theme { --text-shadow-sm: 0 1px 1px #0002; } @theme dark { --text-shadow-sm: 0 1px 1px #000; } p { @apply text-shadow-sm; }", "", `
p {
  text-shadow: 0 1px 1px var(--tw-text-shadow-color, #0002);
  &:where(.dark, .dark *) {
    text-shadow: 0 1px 1px var(--tw-text-shadow-color, #000);
  }
}
`},
		{"a prefix", "@theme prefix(tw) { --color-surface: white; }" + dark, "tw:bg-surface", `
:root, :host {
  --tw-color-surface: white;
}
.dark {
  --tw-color-surface: black;
}
.tw\:bg-surface {
  background-color: var(--tw-color-surface);
}
`},
		{"an animation", "@theme { --animate-pop: pop 1s; @keyframes pop { to { scale: 1 } } @keyframes calm { to { opacity: 1 } } } @theme dark { --animate-pop: calm 2s; }", "animate-pop", `
:root, :host {
  --animate-pop: pop 1s;
}
.dark {
  --animate-pop: calm 2s;
}
.animate-pop {
  animation: var(--animate-pop);
}
@keyframes pop {
  to {
    scale: 1;
  }
}
@keyframes calm {
  to {
    opacity: 1;
  }
}
`},
		{"a breakpoint that is the same", "@theme { --breakpoint-md: 48rem; --color-surface: white; } @theme dark { --breakpoint-md: 48rem; --color-surface: black }", "md:bg-surface", `
:root, :host {
  --color-surface: white;
}
.dark {
  --color-surface: black;
}
@media (width >= 48rem) {
  .md\:bg-surface {
    background-color: var(--color-surface);
  }
}
`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := themed(t, darkClass+"@custom-variant ocean (&:where(.ocean, .ocean *));"+tt.css, tt.classes)
			if want := tt.want[1:]; got != want {
				t.Errorf("%s\n%s\n\n%s", tt.css, difference(got, want), got)
			}
		})
	}
}

// TestThemeVariantMistakes: what says that it can't work.
func TestThemeVariantMistakes(t *testing.T) {
	for _, tt := range []struct{ css, want string }{
		{"@theme darl { --color-surface: black; }", "`darl` in `@theme darl` is no variant, and no option such as `static` either."},
		{"@theme dark:darl { --color-surface: black; }", "`darl` in `@theme dark:darl` is no variant, and no option such as `static` either."},
		{"@theme static ocean dark { --color-surface: black; }", "`@theme ocean dark` has more than one variant. If all have to be on at once, write `@theme ocean:dark`"},
		{"@theme dark { @keyframes pop { to { scale: 1 } } }", "`@keyframes` can't be in `@theme dark`, because it is for all themes."},
		{"@theme dark { --utility-float-*: initial; }", "`--utility-float-*` can't be in `@theme dark`, because it is for all themes."},
		{"@theme { --breakpoint-md: 48rem } @theme dark { --breakpoint-md: 50rem; }", "`--breakpoint-md` can't have another value for `dark`, because variants such as `md:` don't read variables."},
		{"@theme dark { color: red; }", "`@theme` blocks must only contain custom properties or `@keyframes`."},
		{"@theme [@container] { --color-surface: black; }", about("[@container]")},
		{"@theme starting { --color-surface: black; }", about("starting")},
		{"@theme hover { --color-surface: black; }", about("hover")},
		{"@theme first { --color-surface: black; }", about("first")},
		{"@theme before { --color-surface: black; }", about("before")},
		{"@theme * { --color-surface: black; }", about("*")},
		{"@theme has-[.dark] { --color-surface: black; }", about("has-[.dark]")},
		{"@theme [.dark>&] { --color-surface: black; }", about("[.dark>&]")},
		{"@theme [&_p] { --color-surface: black; }", about("[&_p]")},
		{"@theme not-hover { --color-surface: black; }", about("not-hover")},
	} {
		_, err := Compile(themeSwitch+light+tt.css+"@tailwind utilities;", Options{})
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%s\ngot  %v\nwant %s", tt.css, err, tt.want)
		}
	}
}

func about(variant string) string {
	return "`@theme` can't have values for `" + variant + "`, because that is about single elements. It takes a variant for the page or a part of it, such as `@custom-variant dark (&:where(.dark, .dark *));`"
}

func TestThemeVariantWarnings(t *testing.T) {
	const passedOver = "Tailwind passes over the word `dark` in `@theme dark`, so these values are for all pages. After `@import \"go4wind/theme.css\";` they are only for `dark:`"
	for _, tt := range []struct{ css, want string }{
		{themeSwitch + light + dark, ""},
		{light + dark + dark, passedOver},
		{light + "@theme something { --color-surface: black }", ""},
		{themeSwitch + light + "@theme dark { --color-surfaces: black }", "The theme has a value for `dark` and none without it, so it is left out: `--color-surfaces`"},
		{themeSwitch + light + "@theme dark { --a: 1; --b: 1; --c: 1; --d: 1; --e: 1 }", "The theme has a value for `dark` and none without it, so it is left out: `--a`, `--b`, `--c` and 2 more"},
		{themeSwitch + light + "@theme default dark { --color-surfaces: black }", ""}, // a package's, for a color that the project has taken out
	} {
		c, err := Compile(tt.css+"@tailwind utilities;", Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(c.Warnings(), "\n"); got != tt.want {
			t.Errorf("%s\ngot  %s\nwant %s", tt.css, got, tt.want)
		}
	}
}

// TestThemeVariantFiles: a file with a theme can be for a variant too, and an `@reference`
// brings the values without their variables.
func TestThemeVariantFiles(t *testing.T) {
	files := map[string]string{
		"light.css": "@theme { --color-surface: white; --text-shadow-sm: 0 0 1px silver; }",
		"dark.css":  "@theme { --color-surface: black; --text-shadow-sm: 0 0 1px black; }",
		"app.css":   themeSwitch + darkClass + `@import "./light.css"; @import "./dark.css" theme(dark);`,
	}
	load := func(id, base string) (Stylesheet, error) {
		css, ok := files[strings.TrimPrefix(id, "./")]
		if !ok {
			return Stylesheet{}, fmt.Errorf("there is no %s", id)
		}
		return Stylesheet{Path: id, Base: base, Content: css}, nil
	}
	const (
		variables = `:root, :host {
  --color-surface: white;
}
.dark {
  --color-surface: black;
}
`
		classes = `.bg-surface {
  background-color: var(--color-surface);
}
.text-shadow-sm {
  text-shadow: 0 0 1px var(--tw-text-shadow-color, silver);
  &:where(.dark, .dark *) {
    text-shadow: 0 0 1px var(--tw-text-shadow-color, black);
  }
}
`
	)
	reference := strings.Replace(classes, "surface)", "surface, white)", 1) // for a page without the stylesheet, as npm's does
	for _, tt := range []struct{ css, want string }{
		{files["app.css"] + "@tailwind utilities;", variables + classes},
		{`@reference "./app.css"; @tailwind utilities;`, reference},
		{`@reference "./app.css"; .bg-surface { @apply bg-surface; } .text-shadow-sm { @apply text-shadow-sm; }`, reference},
		{forFixes + `@reference "./app.css"; .bg-surface { @apply bg-surface; } .text-shadow-sm { @apply text-shadow-sm; }`, reference},
	} {
		c, err := Compile(tt.css, Options{LoadStylesheet: load})
		if err != nil {
			t.Fatal(tt.css, err)
		}
		got, err := c.Build([]string{"bg-surface", "text-shadow-sm"})
		if err != nil {
			t.Fatal(tt.css, err)
		}
		if _, after, ok := strings.Cut(got, "*/\n"); ok {
			got = after
		}
		got, _, _ = strings.Cut(strings.TrimPrefix(got, "@layer properties;\n"), "@property")
		if got != tt.want {
			t.Errorf("%s\n%s", tt.css, difference(got, tt.want))
		}
	}
}

// TestThemeVariantAgain: a Compiler that builds again and again writes the same each time, and
// one that is asked for other classes has the variables of these.
func TestThemeVariantAgain(t *testing.T) {
	css := themeSwitch + darkClass + light + "@theme dark { --color-surface: black; --color-ink: #eee; } @theme { --text-shadow-sm: 0 0 1px silver; } @theme dark { --text-shadow-sm: 0 0 1px black; } @tailwind utilities;"
	fresh := func(classes ...string) string { return build(t, css, classes) }
	c := compiled(t, css)
	var all []string
	for _, classes := range [][]string{{"flex"}, {"bg-surface"}, {"bg-surface", "flex"}, {"text-ink"}, {"text-shadow-sm"}, {"flex"}} {
		if got, err := c.BuildOnly(classes); err != nil || got != fresh(classes...) {
			t.Errorf("BuildOnly(%q): %v, %s", classes, err, difference(got, fresh(classes...)))
		}
	}
	for _, class := range strings.Fields("flex bg-surface flex text-ink text-shadow-sm flex") {
		all = append(all, class)
		if got, err := c.Build([]string{class}); err != nil || got != fresh(append(all, "flex")...) {
			t.Errorf("Build(%q): %v, %s", class, err, difference(got, fresh(append(all, "flex")...)))
		}
	}
}

// TestThemeVariantShorter: a class with a value that a variable has only for light isn't
// shortened to the class with that variable.
func TestThemeVariantShorter(t *testing.T) {
	const theme = "@theme { --color-surface: #fffffe; --color-ink: #111; }"
	for _, tt := range []struct{ css, class, want string }{
		{themeSwitch + theme, "bg-[#fffffe]", "bg-surface"},
		{themeSwitch + theme + dark, "bg-[#fffffe]", "bg-[#fffffe]"},
		{themeSwitch + theme + dark, "bg-[var(--color-surface)]", "bg-surface"},
		{themeSwitch + theme + dark, "bg-[#111]", "bg-ink"},
	} {
		z := compiled(t, tt.css+"@tailwind utilities;").Canonicalizer(CanonicalizeOptions{})
		if got := z.Canonical(tt.class); got != tt.want {
			t.Errorf("%s: %s becomes %s, want %s", tt.css, tt.class, got, tt.want)
		}
	}
}
