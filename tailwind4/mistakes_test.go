package tailwind4

import (
	"strings"
	"testing"
)

// TestAfterMistakes: with a mistake in one rule, Compile returns the error that Tailwind stops at,
// and a Compiler that knows all else.
func TestAfterMistakes(t *testing.T) {
	t.Parallel()
	const flexx = "Cannot apply unknown utility class `flexx`"
	for _, tt := range []struct{ sheet, err, has, hasNot, css string }{
		{
			"@utility tab { @apply flexx flex; } .a { @apply tab; top: 0; } .b { @apply blokc; } .c { @apply */flexx; }", flexx, "tab hover:tab text-navy", "flexx a hover:a",
			".tab { display: flex; /* @apply flexx */ } .a { display: flex; /* @apply flexx */ top: 0; } .b { /* @apply blokc */ } .c { /* @apply * /flexx */ }",
		},
		{
			"@utility tab { color: theme(colors.none); }", "Could not resolve value for theme function: `theme(colors.none)`.", "tab hover:tab text-navy", "",
			".tab { color: theme(colors.none); }",
		},
		{
			"@media (width > theme(screens.none)) { .a { @apply text-navy; } }", "Could not resolve value for theme function: `theme(screens.none)`.", "text-navy", "",
			"@media (width > theme(screens.none)) { .a { color: var(--color-navy); } }",
		},
		{
			"@utility tab { @apply flexx; } @utility tab-* { @apply flexx; width: --value(integer); }", flexx, "tab hover:tab tab-3 hover:tab-3", "tab-x hover:tab-x",
			".tab { /* @apply flexx */ }",
		},
		{
			"@utility tab { @variant nope { top: 0; } } .a { @variant nope { @apply tab; } }", "Cannot use `@variant` with unknown variant: nope", "tab hover:tab", "nope:tab",
			".tab { @variant nope { top: 0; } } .a { @variant nope { @variant nope { top: 0; } } }",
		},
		{ // a circle, and what uses it
			"@utility one { @apply two; } @utility two { @apply one; } @utility box { @apply one; top: 0; }", "You cannot `@apply` the `two` utility here because it creates a circular dependency.", "one two box", "",
			".box { /* @apply two */ top: 0; }",
		},
		{
			"@keyframes a { to { @apply flex; } } .a { @apply text-navy; }", "You cannot use `@apply` inside `@keyframes`.", "text-navy", "",
			"@keyframes a { to { @apply flex; } } .a { color: var(--color-navy); }",
		},
		{ // declarations that somebody writes just now
			"@utility tab { col } @utility box { col; top: 0; } .a { --b; @apply text-navy; --c }", "Invalid declaration: `col`", "tab hover:tab box text-navy", "a hover:a",
			".box { /* col */ top: 0; } .tab { /* col */ } .a { /* --b */ color: var(--color-navy); /* --c */ }",
		},
		{"@theme { --color-new: red; --col } .a { color: theme(colors.new); @apply flexx }", "Invalid custom property, expected a value", "text-new text-navy", "", ".a { color: red; /* @apply flexx */ }"},
		// With the corrections of Tailwind's mistakes
		{
			`@import "go4wind/fixes.css"; @utility tab { @apply flexx; border: 0; } @custom-variant new { @variant nope { @slot; } } .a { @apply hover:text-navy; }`, flexx, "tab hover:tab text-navy", "flexx group-new:tab",
			".tab { /* @apply flexx */ border: 0; } @media (hover: hover) or (device-width >= 1200px) { .a:hover { color: var(--color-navy); } }",
		},
		{ // a comment that somebody writes just now
			`@import "go4wind/fixes.css"; @utility tab { top: 0; } /* now .a { @apply text-navy; }`, "Unterminated comment", "tab hover:tab text-navy", "",
			".tab { top: 0; } * now .a { color: var(--color-navy); }",
		},
		// The first mistake is the one to know about, also if a later one stops all
		{".a { @apply flexx; } .b { color: theme(colors.none); }", "Could not resolve value for theme function", "text-navy", "", ""},
		{".a { @apply flexx; } @theme { color: red; }", "`@theme` blocks must only contain custom properties", "", "", ""},
		{"@theme { color: red; } .a { col }", "Invalid declaration: `col`", "", "", ""},
		{"@theme { --width-a: var(--width-b); --width-b: var(--width-a); } .a { width: theme(width.none); height: theme(width.a); }", "Could not resolve value for theme function: `theme(width.none)`", "", "", ""},
	} {
		c, err := Compile("@theme { --color-navy: navy; --spacing: 1px; } @tailwind utilities; "+tt.sheet, Options{})
		if err == nil || !strings.HasPrefix(err.Error(), tt.err) {
			t.Errorf("%s: the error is %v, want %s", tt.sheet, err, tt.err)
		}
		if tt.has == "" && c == nil {
			continue
		} else if c == nil {
			t.Errorf("%s: nothing", tt.sheet)
			continue
		}
		for _, class := range strings.Fields(tt.has) {
			if !c.HasClass(class) {
				t.Errorf("%s: no %s", tt.sheet, class)
			}
		}
		for _, class := range strings.Fields(tt.hasNot) {
			if c.HasClass(class) {
				t.Errorf("%s: it has %s", tt.sheet, class)
			}
		}
		css, err := c.Build(strings.Fields("tab box"))
		if got := strings.Join(strings.Fields(css), " "); err != nil || !strings.HasSuffix(got, tt.css) {
			t.Errorf("%s: got\n%s %v\nwant\n%s", tt.sheet, got, err, tt.css)
		}
	}
}
