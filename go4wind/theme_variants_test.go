package go4wind

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

// TestThemeVariantInBrowser: in Chrome, the values of a `@theme dark` count for the same elements
// as the classes with dark:, in random pages, for all that dark: can go by and with two themes at
// once. It runs only when CHROME names a browser.
func TestThemeVariantInBrowser(t *testing.T) {
	if os.Getenv("CHROME") == "" {
		t.Skip("there is no browser in CHROME")
	}
	const (
		ocean  = "@custom-variant ocean (&:where(.ocean, .ocean *));"
		values = `{ --color-surface: %[1]s; --text-shadow-card: 0 0 1px %[1]s; }`
	)
	for name, tt := range map[string]struct {
		css    string
		marks  string // on elements of the page
		onPage string // on the page itself
	}{
		"system":              {"", ".dark", ".dark"},
		"class":               {"@custom-variant dark (&:where(.dark, .dark *));", ".dark .light", ".dark .light"},
		"class of shadcn":     {"@custom-variant dark (&:is(.dark *));", ".x", ".dark .light"}, // it isn't for the element with the class
		"class of version 3":  {"@custom-variant dark (.dark &);", ".x", ".dark .light"},
		"attribute":           {"@custom-variant dark (&:where([data-theme=dark], [data-theme=dark] *));", "=dark =light", "=dark =light"},
		"class, else system":  {"@custom-variant dark { &:where(.dark, .dark *) { @slot } @media (prefers-color-scheme: dark) { &:where(:not(.light, .light *)) { @slot } } }", ".dark", ".dark .light"},
		"class for system":    {"@custom-variant dark { &:where(.dark, .dark *) { @slot } @media (prefers-color-scheme: dark) { &:where(.auto, .auto *) { @slot } } }", ".dark .auto", ".dark .auto .light"},
		"with another theme":  {"@custom-variant dark (&:where(.dark, .dark *));" + ocean, ".dark .ocean", ".dark .ocean"},
		"system with another": {ocean, ".ocean", ".ocean"},
	} {
		hasOcean := strings.Contains(tt.css, "ocean")
		css := `@import "tailwindcss"; @import "go4wind/theme.css";` + tt.css + "@theme { --color-line: var(--color-surface); }" +
			"@theme " + fmt.Sprintf(values, "rgb(1 1 1)") + "@theme dark " + fmt.Sprintf(values, "rgb(2 2 2)")
		classes := "bg-surface outline-line text-shadow-card before:text-shadow-card text-[rgb(1_1_1)] dark:text-[rgb(2_2_2)]"
		if hasOcean {
			css += "@theme ocean:dark " + fmt.Sprintf(values, "rgb(4 4 4)") + "@theme ocean " + fmt.Sprintf(values, "rgb(3 3 3)")
			classes += " ocean:text-[rgb(3_3_3)] ocean:dark:text-[rgb(4_4_4)]"
		}
		c, err := tailwind4.Compile(css, tailwind4.Options{})
		if err != nil {
			t.Fatal(name, err)
		}
		if css, err = c.Build(strings.Fields(classes)); err != nil {
			t.Fatal(name, err)
		}
		r := rand.New(rand.NewPCG(1, 2))
		mark := func(marks string) (class, attribute string) {
			all := strings.Fields(marks)
			for range r.IntN(3) {
				switch m := all[r.IntN(len(all))]; m[0] {
				case '.':
					class += " " + m[1:]
				default:
					attribute = ` data-theme="` + m[1:] + `"`
				}
			}
			return class, attribute
		}
		var element func(depth int) string
		element = func(depth int) string {
			inner := "text"
			for range r.IntN(3) {
				if depth < 5 {
					inner += element(depth + 1)
				}
			}
			class, attribute := mark(tt.marks)
			return `<div class="` + classes + class + `"` + attribute + ">" + inner + "</div>"
		}
		var pages []string
		for range 300 {
			class, attribute := mark(tt.onPage)
			pages = append(pages, `<html class="`+class+`"`+attribute+`><body>`+element(0)+element(0))
		}
		for _, isDark := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, dark %v", name, isDark), func(t *testing.T) {
				t.Parallel()
				wrong := 0
				for i, answer := range (question{CSS: css, Width: 800, Look: "themes", Groups: [][]string{pages}, isDark: isDark}).ask(t)[0] {
					if answer != "" {
						if wrong++; wrong == 1 {
							t.Errorf("%s\n%s\n%s", answer, strings.ReplaceAll(pages[i], classes, ""), css[strings.Index(css, "@layer theme {"):strings.Index(css, "@layer base {")])
						}
					}
				}
				if wrong > 0 {
					t.Errorf("%d of %d pages", wrong, len(pages))
				}
			})
		}
	}
}
