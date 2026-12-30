package intellisense

import (
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

// TestThemeForDark: a color that a `@theme dark` has another value for is shown with both.
// TestFromCSSInParts: a class with other values in a part of the page is enough there too, unless a
// class for something else would win over it.
func TestFromCSSInParts(t *testing.T) {
	const theme = `@import "tailwindcss"; @custom-variant dark (&:is(.dark *)); @theme inline { --color-card: var(--card); --color-line: var(--line) }
:root { --card: #ffffff; --line: #dddddd }`
	s := system4(t, theme+` .dark { --card: #111111 } .dark .panel { --card: #222222 }`)
	only := system4(t, theme+` .dark .panel { --card: #222222 }`) // which isn't all of the dark page
	for _, x := range []struct {
		s         *System
		css, want string
	}{
		{s, ".btn { background: #ffffff } .dark .btn { background: #111111 }", ".btn: bg-card"},
		{s, ".btn { background: #ffffff } .btn:hover { background: #dddddd } .dark .btn { background: #111111 }", ".btn: bg-card hover:bg-line dark:bg-card"},
		{s, ".btn { background: #ffffff } .btn:hover { color: #dddddd } .dark .btn { background: #111111 }", ".btn: bg-card hover:text-line"},
		{s, ".btn { background: #ffffff } .dark .panel .btn { background: #222222 }", ".btn: bg-card\n.panel .btn: dark:bg-[#222222]"},
		{s, ".btn { color: #123456 } .dark .btn { color: #654321 }", ".btn: text-[#123456] dark:text-[#654321]"},
		{only, ".btn { background: #ffffff } .dark .btn { background: #222222 }", ".btn: bg-card dark:bg-[#222222]"},
	} {
		if got := strings.TrimSpace(strings.ReplaceAll(answerOf(x.s, x.css), "\t", "")); got != x.want {
			t.Errorf("%s: got\n%s\nwant\n%s", x.css, got, x.want)
		}
	}
}

func TestThemeForDark(t *testing.T) {
	const theme = `
@theme { --color-surface: #ffffff; --color-ink: oklch(25% 0 0); --color-line: var(--color-ink); --spacing: 0.25rem; --shadow-card: 0 1px 2px #0001; }
@theme dark { --color-surface: #0b0b0f; --color-ink: oklch(95% 0 0); --shadow-card: 0 1px 2px #000; }
@theme contrast-more { --color-surface: #fffffe; }`
	system := func(css string) *System {
		c, err := tailwind4.Compile(css, tailwind4.Options{})
		if err != nil {
			t.Fatal(err)
		}
		s := For4(c)
		s.Sheet = func() string { css, _ := c.Build(nil); return css }
		return s
	}
	s := system(`@import "tailwindcss"; @import "go4wind/theme.css"; @custom-variant dark (&:where(.dark, .dark *));` + theme)

	// For an AI assistant
	for class, want := range map[string]string{
		"bg-surface":  "{ background-color: var(--color-surface) /* #ffffff, #0b0b0f in .dark, #fffffe in @media (prefers-contrast: more) */; }",
		"text-ink":    "{ color: var(--color-ink) /* #222222, #eeeeee in .dark */; }",
		"text-line":   "{ color: var(--color-ink) /* #222222, #eeeeee in .dark */; }",
		"text-white":  "{ color: #fff; }",
		"shadow-card": "{ --tw-shadow: 0 1px 2px #0001; &:where(.dark, .dark *) { --tw-shadow: 0 1px 2px #000; } }",
	} {
		if got := s.Rule(class); got != want {
			t.Errorf("%s: got\n%s\nwant\n%s", class, got, want)
		}
	}

	// For an editor
	hover := func(s *System, name, language, text string) string {
		at := strings.Index(text, "¦")
		h, _ := s.Hover(NewDocument(name, language, strings.Replace(text, "¦", "", 1), &Settings{}), at)
		return h.Markdown
	}
	for class, want := range map[string]string{
		"bg-surface": "background-color: var(--color-surface) /* #ffffff, dark: #0b0b0f, contrast-more: #fffffe */;",
		"text-ink":   "color: var(--color-ink) /* oklch(25% 0 0) = #222222, dark: oklch(95% 0 0) = #eeeeee */;",
	} {
		if got := hover(s, "a.html", "html", `<p class="¦`+class+`">`); !strings.Contains(got, want) {
			t.Errorf("%s: got\n%s\nwant\n%s", class, got, want)
		}
	}
	for text, want := range map[string]string{
		"@theme ¦dark { --color-surface: black }":            "These values are only for `dark:`, so where this is on: `.dark`",
		"@theme static ¦contrast-more { --color-x: black }":  "These values are only for `contrast-more:`, so where this is on: `@media (prefers-contrast: more)`",
		`@import "./dark.css" theme(¦dark);`:                 "These values are only for `dark:`, so where this is on: `.dark`",
		"@theme ¦hover { --color-surface: black }":           "",
		"@theme ¦static dark { --color-surface: #0b0b0f; }}": "The CSS gets variables for all of these values, also for those that nothing uses.",
	} {
		if got := hover(s, "app.css", "css", text); got != want {
			t.Errorf("%s: got\n%s\nwant\n%s", text, got, want)
		}
	}
	options := func(s *System) (names []string) {
		const text = "@theme "
		found, _ := s.Suggest(NewDocument("app.css", "css", text, &Settings{}), len(text), SuggestOptions{})
		for _, item := range found.Items {
			names = append(names, item.Label)
		}
		return names
	}
	if got := options(s); !slices.Contains(got, "static") || !slices.Contains(got, "dark") || !slices.Contains(got, "print") || slices.Contains(got, "hover") {
		t.Errorf("options: %q", got)
	}
	// Without the import there is no such thing
	if got := options(system(`@import "tailwindcss";`)); slices.Contains(got, "dark") {
		t.Errorf("options without the import: %q", got)
	}
}
