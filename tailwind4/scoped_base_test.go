package tailwind4

import (
	"strings"
	"testing"
)

// TestScopedBase says for each kind of scope what the selectors of Tailwind's base styles get.
// TestScopedBaseInBrowser in ../go4wind compares them with what Chrome makes of the scope.
func TestScopedBase(t *testing.T) {
	const page = `html, :host`
	for _, tt := range []struct{ scope, in, root string }{
		{`(.app)`, `:where(.app, .app *)`, `:where(.app:not(.app *))`},
		{`( .app )`, `:where(.app, .app *)`, `:where(.app:not(.app *))`},
		{`(#my-widget)`, `:where(#my-widget, #my-widget *)`, `:where(#my-widget:not(#my-widget *))`},
		{`([data-ui="a, (b"])`, `:where([data-ui="a, (b"], [data-ui="a, (b"] *)`, `:where([data-ui="a, (b"]:not([data-ui="a, (b"] *))`},
		{`(.app, .twp)`, `:where(:is(.app, .twp), :is(.app, .twp) *)`, `:where(:is(.app, .twp):not(:is(.app, .twp) *))`},
		{`(.app) to (.raw)`,
			`:where(.app, .app *):where(:not(.app .raw, .app .raw *), .app .raw .app, .app .raw .app *)`,
			`:where(.app:not(.app *), .app .raw .app:not(.app .raw .app *))`},
		{`(.app)to(.raw,.cms)`,
			`:where(.app, .app *):where(:not(.app :is(.raw, .cms), .app :is(.raw, .cms) *), .app :is(.raw, .cms) .app, .app :is(.raw, .cms) .app *)`,
			`:where(.app:not(.app *), .app :is(.raw, .cms) .app:not(.app :is(.raw, .cms) .app *))`},
		{`(main .app) to (.raw)`,
			`:where(main .app, main .app *):where(:not(main .app .raw, main .app .raw *), main .app .raw :is(main .app), main .app .raw :is(main .app) *)`,
			`:where(main .app:not(main .app *), main .app .raw :is(main .app):not(main .app .raw :is(main .app) *))`},
		// What is in .content, but not that itself
		{`(.app) to (.content > *)`,
			`:where(.app, .app *):where(:not(.app .content > *, .app .content > * *), .app .content > * .app, .app .content > * .app *, .app .content > *:is(.app), .app .content > *:is(.app) *)`,
			`:where(.app:not(.app *), .app .content > * .app:not(:is(.app .content > * .app, .app .content > *:is(.app)) *))`},

		// The whole page but for a part of it
		{`to (.raw)`, `:where(:not(.raw, .raw *))`, page},
		{`(:root) to (.raw)`, `:where(:not(.raw, .raw *))`, page},
		{`(html) to (> body > .raw)`, `:where(:not(:root > body > .raw, :root > body > .raw *))`, page},
		{`to (:scope .raw, .cms)`, `:where(:not(:root .raw, :root .raw *, .cms, .cms *))`, page},
		{`(:root, .twp) to (.no-twp)`,
			`:where(:not(.no-twp, .no-twp *), .no-twp .twp, .no-twp .twp *)`,
			`html, :where(.no-twp .twp:not(.no-twp .twp *)), :host`},
	} {
		css := build(t, `@import "tailwindcss"; @scope `+tt.scope+` { @import "go4wind/preflight.css"; }`, nil)
		for _, want := range []string{
			"  hr" + tt.in + " {\n",
			"  " + tt.root + " {\n    line-height: 1.5;",
			"  " + tt.in + ", " + tt.in + "::after, " + tt.in + "::before, " + tt.in + "::backdrop, " + tt.in + "::file-selector-button {\n    box-sizing: border-box;",
			"  button" + tt.in + ", input:where([type='button'], [type='reset'], [type='submit'])" + tt.in + ", " + tt.in + "::file-selector-button {\n",
		} {
			if !strings.Contains(css, want) {
				t.Errorf("%s: there is no\n%s\nin\n%s", tt.scope, want, css)
			}
		}
	}
}

// TestScopedBaseChangesNothingElse: but for the selectors, the CSS is the one of the whole page,
// with all of Tailwind's classes too.
func TestScopedBaseChangesNothingElse(t *testing.T) {
	const scoped = `@scope (.app) { @import "go4wind/preflight.css"; }`
	// The base styles are where the import is now. `@import "tailwindcss"` has them with other quotes
	split := func(css string) (base, rest string) {
		before, after, _ := strings.Cut(css, "@layer base {\n")
		base, after, _ = strings.Cut(after, "\n}\n")
		return strings.ReplaceAll(base, `'`, `"`), before + after
	}
	check := func(name, scoped, page string) {
		t.Helper()
		base, rest := split(scoped)
		want, wantRest := split(page)
		base = strings.Replace(base, "  :where(.app, .app *), ", "  *, ", 1)
		base = strings.Replace(base, "  :where(.app:not(.app *)) {", "  html, :host {", 1)
		if all := strings.ReplaceAll(base, ":where(.app, .app *)", ""); all != want || all == base {
			t.Errorf("%s: %s", name, difference(all, want))
		}
		if rest != wantRest || strings.Contains(rest, "@layer base {") {
			t.Errorf("%s: %s", name, difference(rest, wantRest))
		}
	}
	var data recordedClasses
	readRecorded(t, "../testdata/tailwind4/classes.json.gz", &data)
	for _, list := range data.Lists {
		check(list.Name, build(t, `@import "tailwindcss";`+scoped, list.Classes), list.CSS)
	}

	// In pieces, with options, and in a file of its own
	load := func(string, string) (Stylesheet, error) { return Stylesheet{Content: `@import "tailwindcss";`}, nil }
	for _, css := range []string{
		`@layer theme, base, components, utilities; @import "tailwindcss/theme.css" layer(theme); @import "tailwindcss/preflight.css" layer(base); @import "tailwindcss/utilities.css" layer(utilities);`,
		`@import "tailwindcss" prefix(tw); @theme { --default-font-family: Inter; }`,
		`@import "tailwindcss" theme(static) important;`,
		`@import "./own.css";`,
		`@import "tailwindcss"; @import "go4wind/fixes.css";`,
	} {
		var built [2]string
		for i, css := range []string{css + scoped, css} {
			c, err := Compile(css, Options{LoadStylesheet: load})
			if err != nil {
				t.Fatal(css, err)
			}
			if built[i], err = c.Build([]string{"p-4", "tw:p-4"}); err != nil {
				t.Fatal(css, err)
			}
		}
		check(css, built[0], built[1])
	}
}

// TestScopedBaseForms writes the import in other ways, and other things next to it.
func TestScopedBaseForms(t *testing.T) {
	want := build(t, `@import "tailwindcss"; @scope (.app) { @import "go4wind/preflight.css"; }`, nil)
	for _, line := range []string{
		`@scope (.app) { @import 'go4wind/preflight'; }`,
		`@scope (.app) { @reference "go4wind/preflight.css"; }`,
		`@scope (.app) { @import "go4wind/preflight.css" layer(base); }`,
	} {
		if got := build(t, `@import "tailwindcss";`+line, nil); got != want {
			t.Errorf("%s\n%s", line, difference(got, want))
		}
	}
	for _, tt := range []struct{ line, has, not string }{
		{`@scope (.app) { @import "go4wind/preflight.css" layer(reset); }`, "@layer reset {\n  :where(.app, .app *), ", "@layer base"},
		{`@scope (.app) { @import "go4wind/preflight.css" supports(display: grid); }`, "@supports (display: grid) {\n  @layer base {\n    :where(.app, .app *), ", ""},
		{`@scope (.app) { @import "go4wind/preflight.css"; h1 { color: red; } }`, "}\n@scope (.app) {\n  h1 {\n    color: red;\n  }\n}\n", "@import"},
		{`@media screen { @scope (.app) { @import "go4wind/preflight.css"; } }`, "@media screen {\n  @layer base {\n    :where(.app, .app *), ", ""},
		{`@scope (.a) { @import "go4wind/preflight.css"; } @scope (.b) { @import "go4wind/preflight.css"; }`, "  hr:where(.b, .b *) {", "  hr {"},
		// Tailwind's own file does what the browser says, here as with npm's Tailwind
		{`@scope (.app) { @import "tailwindcss/preflight.css"; }`, "@scope (.app) {\n  *, ::after,", ":where(.app"},
	} {
		css := build(t, `@import "tailwindcss";`+tt.line, nil)
		if !strings.Contains(css, tt.has) || tt.not != "" && strings.Contains(css, tt.not) {
			t.Errorf("%s\n%s", tt.line, css)
		}
	}
}

func TestScopedBaseMistakes(t *testing.T) {
	const forms = " has to say for which part of the page the base styles are, as in `@scope (.app) { … }`, `@scope (.app) to (.other) { … }` or `@scope to (.other) { … }`"
	for css, want := range map[string]string{
		`@import "go4wind/preflight.css";`:                                "`go4wind/preflight.css` has to be in a `@scope` that says for which part of the page it is, as in `@scope (.app) { @import \"go4wind/preflight.css\"; }`",
		`@media print { @import "go4wind/preflight.css"; }`:               "`go4wind/preflight.css` has to be in a `@scope` that says for which part of the page it is, as in `@scope (.app) { @import \"go4wind/preflight.css\"; }`",
		`@scope { @import "go4wind/preflight.css"; }`:                     "`@scope`" + forms,
		`@scope .app { @import "go4wind/preflight.css"; }`:                "`@scope .app`" + forms,
		`@scope () { @import "go4wind/preflight.css"; }`:                  "`@scope ()`" + forms,
		`@scope (.app) to { @import "go4wind/preflight.css"; }`:           "`@scope (.app) to`" + forms,
		`@scope (.app) to () { @import "go4wind/preflight.css"; }`:        "`@scope (.app) to ()`" + forms,
		`@scope (.app) until (.raw) { @import "go4wind/preflight.css"; }`: "`@scope (.app) until (.raw)`" + forms,
		`@scope (.app::before) { @import "go4wind/preflight.css"; }`:      "`@scope (.app::before)`" + forms,
		`@scope (& .app) { @import "go4wind/preflight.css"; }`:            "`@scope (& .app)`" + forms,
	} {
		_, err := Compile(css, Options{})
		if err == nil || err.Error() != want {
			t.Errorf("%s\n%v, not\n%s", css, err, want)
		}
	}
}
