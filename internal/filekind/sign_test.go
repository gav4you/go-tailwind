package filekind

import (
	"slices"
	"strings"
	"testing"
)

// TestFindSign: what counts in a stylesheet is only what the engines read as a
// rule, also when it is not finished yet.
func TestFindSign(t *testing.T) {
	for css, want := range map[string]string{
		"@tailwind components;":                         "@tailwind components",
		"@tailwind utilities;":                          "",
		"@tailwind":                                     "",
		"@tailwind ;base":                               "",
		"@tailwind/**/screens":                          "@tailwind screens",
		"@tailwind utilities source(none);":             "@tailwind utilities source(",
		`@import "tailwindcss/utilities" prefix( tw );`: `@import "tailwindcss/utilities" prefix(`,
		"@import 'tailwindcss/utilities';":              "",
		"@import 'tailwindcss/utilities' layer(a);":     `@import "tailwindcss/utilities" layer(`,
		"@import 'tailwindcss/utilities.css' layer;":    `@import "tailwindcss/utilities" layer`,
		"@import 'tailwindcss/utilities' important;":    `@import "tailwindcss/utilities" important`,
		"@import 'a' layer(tailwindcss/utilities);":     "",
		"@import 'tailwindcss/utilities'; layer(a);":    "",
		"@tailwind utilities layer(a);":                 "",
		".a { b: source(c); d: prefix(e) }":             "",
		"@import 'a'; .a { b: source(c) }":              "",
		"@import/* a */'tailwindcss/index.css'":         `@import "tailwindcss/index"`,
		`@import "tailwindcss/nothing";`:                "",
		`@import "tailwindcss-animate";`:                "",
		`@import "go4wind/extra.css" layer(a);`:         `@import "go4wind/extra"`,
		`@import "go4wind-more";`:                       "",
		`@import url("tailwindcss");`:                   "",
		`@import url(tailwindcss);`:                     "",

		"@layer base {}":                         "@layer base without @tailwind base",
		"@layer/**/components;":                  "@layer components without @tailwind components",
		"@media print { @layer utilities }":      "@layer utilities without @tailwind utilities",
		"@layer\nbase":                           "@layer base without @tailwind base",
		"@layer base, components;":               "",
		"@layer base.a {}":                       "",
		"@layer Base {} @layer {} @layer":        "",
		"@import 'a' layer( base ) print;":       "layer(base) without @tailwind base",
		"@import 'a' layer(base.a);":             "",
		"@import '//a.b/c.css' layer(base);":     "",
		"@import 'a'; .a { b: layer(base) }":     "",
		"@layer base {} @tailwind utilities;":    "",
		"@layer base {} @import url( 'a' );":     "",
		"@layer base {} @import url( //a.b/c );": "@layer base without @tailwind base",

		"@variants hover { a {} }":                      "",
		"@variant hover { a {} }":                       "@variant",
		"@media (width >= --theme(--breakpoint-md)) {":  "--theme(",
		"a { margin: calc(--spacing(4) * 2) }":          "--spacing(",
		"a { color: --alpha(red / 50%) }":               "--alpha(",
		"a { --spacing: 1px; margin: var(--spacing) }":  "",
		"a { margin: x--spacing(4) }":                   "",
		"a { b: theme(colors.red.500) }":                "",
		"@config './a.js'; @apply flex; @layer page {}": "",
		"@themes {} @theme-a {} @mytheme {} @THEME {}":  "",
		"@theme{":                    "@theme",
		"\ufeff@theme {":             "@theme",
		"@media screen{@theme{":      "@theme",
		".é@theme":                   "@theme",
		"/* @theme */":               "",
		"/* @theme":                  "",
		"/*/ @theme */ @plugin 'a';": "@plugin",
		"/* a */@theme/* b */":       "@theme",
		`a { content: "@theme" }`:    "",
		`a { content: "it's @theme" } b { c: '"@theme' }`: "",
		`a { content: "\"@theme" }`:                       "",
		"a { content: \"\\\n@theme\" }":                   "",
		"a { content: \"b }\n@theme {}":                   "@theme",
		`.\@theme { a: b }`:                               "",
		"a { b: url(//c/@theme/*.png) }":                  "",
		"a { b: url( 'c)@theme' ) }":                      "",
		`a { b: url("c)@theme") }`:                        "",
		"a { b: url(c)/* @theme */ }":                     "",
		"a { b: url(c) } @theme {":                        "@theme",
		"a { b: url(c \n@theme":                           "@theme",
		`a { content: "`:                                  "",
		`\`:                                               "",
		"@":                                               "",
		"url(":                                            "",
		"@import":                                         "",
		"@import '":                                       "",
		"@import 'tailwindcss":                            `@import "tailwindcss"`,
		"@import 'tailwindcs';\n@custom-variant a (&:b);": "@custom-variant",
	} {
		got, _ := FindSign(css)
		if got.Kind == Either || got.Kind == Uses {
			got.Text = ""
		}
		if got.Text != want {
			t.Errorf("%q: %q, want %q", css, got.Text, want)
		}
	}
	for _, c := range "09azAZ_-éÀ" { // a name goes on with these, and À ends with the byte 0x80
		if got, _ := FindSign("a { margin: " + string(c) + "--spacing(4) }"); got.Text != "" {
			t.Errorf("%c--spacing(4) is %q", c, got.Text)
		}
	}
	css := `@import "a"; @import url("b"); /* @import "c"; */ @import 'd.css' screen; @media x { @import "e" } @theme {} @theme {}`
	best, imports := FindSign(css)
	if best.At != strings.Index(css, "@theme") {
		t.Errorf("the sign is at %d", best.At)
	}
	if want := []string{"a", "d.css", "e"}; !slices.Equal(imports, want) {
		t.Errorf("imports %q, want %q", imports, want)
	}
}

// TestHasRules3: a stylesheet that is not for Tailwind can say so in a comment.
func TestHasRules3(t *testing.T) {
	for css, want := range map[string]bool{
		"@tailwind utilities;":                           true,
		"@media print { @tailwind/**/base }":             true,
		`a { content: "/*" } @tailwind utilities; /* */`: true,
		"a { b: url(//c/*.png) } @tailwind utilities;":   true,
		"@import 'tailwindcss/base';":                    true,
		`@import/* a */"tailwindcss/utilities"`:          true,
		`@import "tailwindcss/screens"; a {}`:            true,
		"a { b: \"c\nd\" } @tailwind utilities;":         true,
		`a { b: "\"" } @tailwind utilities;`:             true,
		"a { b: \"c\n@tailwind utilities;\" }":           false,
		"/* no @tailwind utilities; */ a {}":             false,
		`a { content: "@tailwind utilities;" }`:          false,
		`a { content: "@tailwind utilities; }`:           false,
		`/* @import "tailwindcss/base"; */`:              false,
		`@import "./tailwindcss/base";`:                  false,
		`@import "tailwindcss/preflight";`:               false,
		"@tailwinds utilities;":                          false,
		"a {}":                                           false,
		"":                                               false,
	} {
		if got := HasRules3(css); got != want {
			t.Errorf("%q: %v", css, got)
		}
	}
}
