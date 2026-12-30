package tailwind4

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestLimits builds class names that take all memory, or never end, without the
// limits.
func TestLimits(t *testing.T) {
	type class struct {
		name  string
		valid bool
	}
	flex := func(variant string, times int) string { return strings.Repeat(variant, times) + "flex" }
	in := func(times int) string { return strings.Repeat("in-", times) + "hover:flex" }
	dashes := strings.Repeat("a-", 1_000_000) + "a"
	calc := func(times int) string {
		return "w-[" + strings.Repeat("calc(1px+", times) + "1px" + strings.Repeat(")", times) + "]"
	}
	not := func(times int) string {
		return "[&:not(" + strings.Repeat(":not(", times) + "a" + strings.Repeat(")", times) + ")]:flex"
	}

	for name, classes := range map[string][]class{
		"compound":         {{in(16), true}, {in(17), false}, {in(100_000), false}},
		"compound, reused": {{in(17), false}, {in(16), true}, {in(1), true}},
		"stacked":          {{flex("hover:", 64), true}, {flex("hover:", 65), false}, {flex("hover:", 100_000), false}},
		"two parents":      {{flex("[&_&]:", 5), true}, {flex("[&_&]:", 20), false}, {flex("[&_&]:", 64), false}},
		"a list":           {{flex("[&,.a]:", 5), true}, {flex("[&,.a]:", 20), false}, {flex("[&,.a]:", 64), false}},
		"two selectors":    {{flex("hocus:", 2), true}, {flex("hocus:", 20), false}, {flex("hocus:", 64), false}},
		"two slots":        {{flex("both:", 2), true}, {flex("both:", 20), false}, {flex("both:", 64), false}},
		"dashes":           {{"data-" + dashes + ":flex", true}, {"bg-" + dashes, false}, {dashes + ":flex", false}},
		"nested value":     {{calc(99), true}, {calc(101), false}, {calc(100_000), false}},
		"nested selector":  {{not(90), true}, {not(101), false}, {not(100_000), false}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, err := Compile(`
				@import "tailwindcss/utilities";
				@custom-variant hocus (&:hover, &:focus);
				@custom-variant both { &:hover { @slot; } &:focus { @slot; } }
			`, Options{})
			if err != nil {
				t.Fatal(err)
			}
			for _, class := range classes {
				if _, err := c.Build([]string{class.name}); err != nil {
					t.Fatal(err)
				}
				if valid := !c.ds.invalid[class.name]; valid != class.valid {
					t.Fatalf("%.40s… (%d bytes): valid is %t, want %t", class.name, len(class.name), valid, class.valid)
				}
			}
		})
	}
}

// TestNesting builds stylesheets with so many brackets inside each other that
// following them fills the stack, which ends a Go program.
func TestNesting(t *testing.T) {
	for _, c := range []struct{ css, open, inside, close string }{
		{"%s", ".a { ", "color: red", "}"},
		{"%s", "@media print { ", ".a { color: red }", "}"},
		{"%s", "@layer b { ", ".a { color: red }", "}"},
		{"%s", "@unknown { ", ".a { color: red }", "}"},
		{".a { %s }", "&:hover { ", "color: red", "}"},
		{".a { %s }", "@variant hover { ", "color: red", "}"},
		{".a { %s }", "@at-root { ", "color: red", "}"},
		{".a { %s }", "@supports (top: 0) { ", "@apply flex;", "}"},
		{"%s { color: red }", ":is(", ".a", ")"},
		{"%s { color: red }", ":not(.b, ", ".a", ")"},
		{".a { &:has(%s) { color: red } }", ":is(", ".a", ")"},
		{".a { width: %s }", "calc(1px + ", "1px", ")"},
		{".a { width: %s }", "var(--b, ", "1px", ")"},
		{".a { width: %s }", "--theme(--b, ", "1px", ")"},
		{".a { width: %s }", "theme(b, ", "1px", ")"},
		{".a { color: %s }", "color-mix(in oklab, red, ", "blue", ")"},
		{".a { --b: %s }", "{", "a", "}"},
		{".a { --b: %s }", "[", "a", "]"},
		{"@media %s { .a { color: red } }", "(", "width > 1px", ")"},
		{"@supports %s { .a { color: red } }", "not (", "top: 0", ")"},
		{"@container %s { .a { color: red } }", "(", "width > 1px", ")"},
		{"@keyframes b { to { width: %s } }", "calc(1px + ", "1px", ")"},
		{"@property --b { syntax: '*'; inherits: false; initial-value: %s }", "(", "a", ")"},
		{"@theme static { --color-b: %s; }", "var(--b, ", "red", ")"},
		{"@theme inline { --color-b: %s; } .a { color: --theme(--color-b) }", "var(--b, ", "red", ")"},
		{"@theme { --animate-b: b; @keyframes b { %s } } .a { @apply animate-b; }", "to { ", "top: 0", "}"},
		{"@utility b { %s } .a { @apply b; }", "&:hover { ", "color: red", "}"},
		{"@utility b-* { width: %s; } .a { @apply b-1; }", "calc(1px * ", "--value(integer)", ")"},
		{"@custom-variant b (&:not(%s)); .a { @apply b:flex; }", ":not(", ".a", ")"},
		{"@custom-variant b { %s } .a { @apply b:flex; }", "&:hover { ", "@slot;", "}"},
		{`@source inline("%s");`, "{a,", "b", "}"},
		{`@import "tailwindcss/theme" supports(%s);`, "(", "top: 0", ")"},
		{`@media theme(static) { %s }`, "@media print { ", ".a { color: red }", "}"},
	} {
		t.Run(strings.ReplaceAll(c.css, "%s", c.open), func(t *testing.T) {
			t.Parallel()
			for _, test := range []struct {
				times  int
				closed bool
				want   string
			}{
				{100, true, ""}, {1100, true, tooDeep}, {200_000, true, tooDeep}, {200_000, false, tooDeep},
			} {
				nested := strings.Repeat(c.open, test.times)
				if test.closed {
					nested += c.inside + strings.Repeat(c.close, test.times)
				}
				css := "@tailwind utilities; " + strings.Replace(c.css, "%s", nested, 1)
				if got := buildError(css); !strings.Contains(got, test.want) || test.want == "" && got != "" {
					t.Errorf("%d levels, closed %t: got the error %.200q, want %q", test.times, test.closed, got, test.want)
				}
			}
		})
	}
}

// buildError compiles a stylesheet with the limit for one that others wrote, and
// returns what went wrong, or "".
func buildError(css string, classes ...string) string {
	c, err := Compile(css, Options{MaxCSS: 10_000_000, LoadModule: LoadModule})
	if err == nil {
		_, err = c.Build(append(classes, "flex"))
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// TestTooLarge builds stylesheets that a few lines, or a few of 100 KB, make so
// large that all memory is not enough. N in a repeated part is a number that counts
// up, and M is the one before.
func TestTooLarge(t *testing.T) {
	repeat := func(times int, part string) string {
		var b strings.Builder
		for i := range times {
			b.WriteString(strings.NewReplacer("N", fmt.Sprint(i+1), "M", fmt.Sprint(i)).Replace(part))
		}
		return b.String()
	}
	for name, c := range map[string][2]string{
		"utilities": {"@utility u0 { color: red }" + repeat(40, "@utility uN { &:hover { @apply uM; } &:focus { @apply uM; } }")},
		"variants":  {"@custom-variant v0 (&:hover);" + repeat(40, "@custom-variant vN { @variant vM { @slot; } @variant vM { @slot; } }"), "v40:flex"},
		"variants in a rule": {"@custom-variant v0 (&:hover);" + repeat(40, "@custom-variant vN { @variant vM { @slot; } @variant vM { @slot; } }") +
			".a { @variant v40 { color: red } }"},
		"theme":                {"@theme inline { --a0: x; " + repeat(40, "--aN: --theme(--aM) --theme(--aM); ") + "} .a { b: --theme(--a40) }"},
		"theme with itself":    {"@theme { --a: " + repeat(10_000, "b ") + "theme(--a, c); } .a { b: theme(--a) }"},
		"spacing with itself":  {"@theme reference { --spacing: " + repeat(10_000, "b ") + "--spacing(2); } .a { b: --spacing(2) }"},
		"fallbacks":            {"@theme inline { --a: var(--b)" + repeat(3000, ", var(--b)") + "; } .a { b: --theme(--a, " + repeat(20_000, "c ") + ") }"},
		"alternatives":         {".a { " + strings.Repeat("@variant hover, focus { ", 40) + "color: red" + strings.Repeat("}", 40) + "}"},
		"two places":           {".a { " + strings.Repeat("@variant not-hover { b { ", 40) + "color: red" + strings.Repeat("}}", 40) + "}"},
		"stacked":              {"@custom-variant b { &:hover { @slot; } &:focus { @slot; } } .a { @variant " + strings.Repeat("b:", 60) + "b { color: red } }"},
		"slots in a row":       {"@custom-variant b { @slot; @slot; } .a { @variant " + strings.Repeat("b:", 60) + "b { color: red } }"},
		"slots":                {"@custom-variant b {" + repeat(3000, "&:hover { @slot; }") + "} @utility c {" + repeat(3000, "aN: b;") + "}", "b:c"},
		"range":                {`@source inline("{1..1000000000}");`},
		"braces":               {`@source inline("` + strings.Repeat("{a,b}", 40) + `");`},
		"imports":              {repeat(3000, `@import "tailwindcss";`)},
		"imports in media":     {repeat(3000, `@import "tailwindcss/preflight" layer(aN);`)},
		"theme options":        {"@media " + strings.Repeat("theme(static) ", 5000) + "{" + strings.Repeat("@theme {}", 5000) + "}"},
		"plugins":              {repeat(3000, `@plugin "@tailwindcss/typography";`)},
		"values":               {"@utility b-* {" + repeat(3000, "aN: --value(integer);") + "}", repeat(3000, "b-N ")},
		"values, invalid":      {"@utility b-* {" + repeat(3000, "aN: --value(integer);") + "}", repeat(3000, "b-xN ")},
		"long value":           {"@utility b-* { a: " + repeat(3000, "--value([*]) ") + "}", "b-[" + repeat(20_000, "a_") + "]"},
		"chain of variables":   {"@theme {" + repeat(4000, "--aM: var(--aN); ") + "}"},
		"selectors":            {".a" + repeat(5000, ", .aN") + "{" + repeat(3000, "&:hover { b: c }") + "}"},
		"selectors in a scope": {".a" + repeat(5000, ", .aN") + "{ @scope (&" + repeat(5000, ", &N") + ") { c { d: e } } }"},
		"media":                {repeat(900, "@media print {") + repeat(10_000, ".aN { b: c }") + strings.Repeat("}", 900)},
		"mixed colors":         {".a { color: " + strings.Repeat("color-mix(in lab, ", 900) + "red" + strings.Repeat(")", 900) + " }"},
		"parts of the theme":   {"@theme {" + repeat(3000, "--a-N: b; ") + "} .a {" + repeat(3000, "aN: theme(a, b); ") + "}"},
		"parts of a config":    {"@theme {" + repeat(3000, "--color-N: b; ") + "} .a {" + repeat(3000, "aN: theme(fill, b); ") + "}"},
		"plugin options":       {`@plugin "@tailwindcss/typography" {` + repeat(100_000, "N: a;") + "}"},
		"shadows":              {"@theme { --shadow-b: 0 0 red" + strings.Repeat(", 0 0 red", 3000) + "; }", repeat(3000, "shadow-b/N ")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := buildError("@tailwind utilities; "+c[0], strings.Fields(c[1])...)
			if !strings.Contains(got, tooLarge) {
				t.Errorf("got the error %.200q, want %q", got, tooLarge)
			}
		})
	}
}

// TestLongTexts has what took the square of its length, up to minutes for these.
func TestLongTexts(t *testing.T) {
	took := func(t *testing.T, start, repeat, end, want string) time.Duration {
		var css strings.Builder
		css.WriteString("@tailwind utilities; " + start)
		for i := 0; css.Len() < 300_000; i++ {
			css.WriteString(strings.ReplaceAll(repeat, "N", strconv.Itoa(i)))
		}
		css.WriteString(end)
		begin := time.Now()
		if got := buildError(css.String()); (got == "") != (want == "") || !strings.HasSuffix(got, want) {
			t.Errorf("got the error %.200q, want %q", got, want)
		}
		return time.Since(begin)
	}
	ordinary := took(t, "", ".a { b: c }", "", "") // to know how fast the machine is
	for _, c := range []struct{ start, repeat, end, want string }{
		{"a { ", "&:b", " { c: d } }", ""},
		{"a { b: theme(a", ".a", ", c) }", ""},
		{"@theme default { --color", "-a", ": b } a { b: theme(colors, c) }", ""},
		{"a { @apply ", "N:", "flex }", "variants do not exist."},
	} {
		t.Run(c.repeat, func(t *testing.T) {
			if d := took(t, c.start, c.repeat, c.end, c.want); d > 20*ordinary {
				t.Errorf("took %v, and an ordinary stylesheet %v", d, ordinary)
			}
		})
	}
}

// TestChains has utilities, variants and variables that use each other in a row, or
// themselves in ways that Tailwind does not find before.
func TestChains(t *testing.T) {
	chain := func(times int, part, end string) string {
		var b strings.Builder
		for i := range times {
			b.WriteString(strings.NewReplacer("N", fmt.Sprint(i+1), "M", fmt.Sprint(i)).Replace(part))
		}
		return b.String() + strings.ReplaceAll(end, "N", fmt.Sprint(times))
	}
	const usedInARow, inARow = "is used by more than 1000 others in a row", "uses itself, or more than 1000 others in a row"
	for _, c := range []struct{ name, part, end, class, want string }{
		{"utilities", "@utility uM { @apply uN; }", "@utility uN { color: red }", "u0", "More than 1000 utilities"},
		{"variants", "@custom-variant vM { @variant vN { @slot; } }", "@custom-variant vN (&:hover);", "v0:flex", usedInARow},
		{"variants in a stack", "@custom-variant vM { @variant dark:vN { @slot; } }", "@custom-variant vN (&:hover);", "v0:flex", inARow},
		{"theme", "@theme inline { --aM: --theme(--aN); }", "@theme { --aN: red; } .a { b: --theme(--a0) }", "", "refers to itself"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			for times, want := range map[int]string{100: "", 1100: c.want, 20_000: c.want} {
				css := "@tailwind utilities; " + chain(times, c.part, c.end)
				if got := buildError(css, c.class); !strings.Contains(got, want) || want == "" && got != "" {
					t.Errorf("%d in a row: got the error %.200q, want %q", times, got, want)
				}
			}
		})
	}
	for _, body := range []string{
		"@variant a { @slot; }",
		"@variant hover:a { @slot; }",
		"@variant hover, a { @slot; }",
		"@variant not-a { &:hover { @slot; } }",
		"@variant group-a { &:hover { @slot; } }",
		"@variant dark:b { @slot; }",
	} {
		css := "@tailwind utilities; @custom-variant b { @variant dark:a { @slot; } } @custom-variant a { " + body + " }"
		if got := buildError(css, "a:flex"); !strings.Contains(got, "uses itself") && !strings.Contains(got, "Circular dependency") {
			t.Errorf("%s: got the error %.200q", body, got)
		}
	}
}

// TestEndlessImports: each stylesheet imports two others, from a folder that is new
// each time.
func TestEndlessImports(t *testing.T) {
	const css = `@import "a"; @import "b";`
	load := func(id, base string) (Stylesheet, error) {
		return Stylesheet{Content: css, Base: base + "/" + id}, nil
	}
	_, err := Compile(css, Options{MaxCSS: 1_000_000, LoadStylesheet: load})
	if err == nil || !strings.HasPrefix(err.Error(), "Exceeded maximum recursion depth") {
		t.Errorf("error %v", err)
	}
}
