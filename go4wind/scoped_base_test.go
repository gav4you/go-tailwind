package go4wind

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

// TestScopedBaseInBrowser: base styles for a part of the page do there what Tailwind's own do in
// the `@scope` of Chrome, for each property of all elements on random pages, and nothing elsewhere.
// Needs CHROME, as TestInBrowser does.
func TestScopedBaseInBrowser(t *testing.T) {
	if os.Getenv("CHROME") == "" {
		t.Skip("there is no browser in CHROME")
	}
	build := func(css string) string {
		c, err := tailwind4.Compile(css, tailwind4.Options{})
		if err != nil {
			t.Fatal(err, css)
		}
		if css, err = c.Build(strings.Fields("p-2 border text-lg")); err != nil {
			t.Fatal(err)
		}
		return css
	}
	// In a browser's own scope no selector is for what begins it, unless that says so
	inScope := func(fixes string) string {
		base := build(fixes + `@import "tailwindcss/theme.css" theme(reference); @import "tailwindcss/preflight.css";`)
		return regexp.MustCompile(`@?[^{};@]+\{`).ReplaceAllStringFunc(base, func(rule string) string {
			if rule[0] == '@' {
				return rule
			}
			var all []string
			depth := 0
			for _, selector := range strings.FieldsFunc(strings.TrimSuffix(rule, "{"), func(r rune) bool {
				depth += strings.Count("(", string(r)) - strings.Count(")", string(r))
				return r == ',' && depth == 0
			}) {
				selector = strings.TrimSpace(selector)
				element, pseudo, _ := strings.Cut(selector, "::")
				if pseudo != "" {
					pseudo = "::" + pseudo
				}
				all = append(all, selector, ":where(:scope):is("+cmp.Or(element, "*")+")"+pseudo)
			}
			return strings.Join(all, ", ") + " {"
		})
	}
	const (
		withoutBase = `@layer theme, base, components, utilities; @import "tailwindcss/theme.css" layer(theme); @import "tailwindcss/utilities.css" layer(utilities);`
		ofPage      = "line-height: 1.5; -webkit-text-size-adjust: 100%; tab-size: 4; font-family: --theme(--default-font-family); font-feature-settings: normal; font-variation-settings: normal; -webkit-tap-highlight-color: transparent;"
	)
	for scope, tt := range map[string]struct {
		browser string // the same in a form that the browser knows
		starts  string // marks for elements with which a part begins or ends
		ends    string
	}{
		"(.app)":                                {"(.app)", ".app", ""},
		"(.app) to (.raw)":                      {"(.app) to (.raw)", ".app", ".raw"},
		"to (.raw)":                             {"(:root) to (.raw)", "", ".raw"},
		"(:root, .app) to (.raw)":               {"(:root, .app) to (.raw)", ".app", ".raw"},
		"(.app, [data-app]) to (.raw, .x *)":    {"(.app, [data-app]) to (.raw, .x *)", ".app =app", ".raw .x"},
		"(.app) to (:scope > .raw)":             {"(.app) to (:scope > .raw)", ".app", ".raw"},
		"(.app) to (> .raw)":                    {"(.app) to (:scope > .raw)", ".app", ".raw"},
		"(section > .app, :is(.x, .y)) to (hr)": {"(section > .app, :is(.x, .y)) to (hr)", ".app .x .y", ""},
		"(section .app) to (.raw > *)":          {"(section .app) to (.raw > *)", ".app", ".raw"},
		"(.app) to (:scope > .raw > *)":         {"(.app) to (:scope > .raw > *)", ".app", ".raw"},
		"to (:scope > * > .raw)":                {"(:root) to (:scope > * > .raw)", "", ".raw"},
		"(.app) to (.raw), corrected":           {"(.app) to (.raw)", ".app", ".raw"},
		"(:root, .app) to (.raw), corrected":    {"(:root, .app) to (.raw)", ".app", ".raw"},
	} {
		t.Run(scope, func(t *testing.T) {
			t.Parallel()
			fixes := ""
			if known, ok := strings.CutSuffix(scope, ", corrected"); ok {
				scope, fixes = known, `@import "go4wind/fixes.css";`
			}
			css := build(fixes + fmt.Sprintf(`@import "tailwindcss"; @scope %s { @import "go4wind/preflight.css"; }`, scope))
			own := build(fixes+withoutBase+fmt.Sprintf(`@layer base { @scope %s { %s } }`, tt.browser, inScope(fixes))) +
				build(fmt.Sprintf(`@import "tailwindcss/theme.css" layer(theme) reference; @layer base { :where([data-first]) { %s } }`, ofPage)) +
				fmt.Sprintf(`@property --is-in { syntax: "*"; inherits: false } @scope %s { :scope, * { --is-in: yes } }`, tt.browser)

			r := rand.New(rand.NewPCG(1, 2))
			pick := func(list string) string {
				all := strings.Fields(list)
				return all[r.IntN(len(all))]
			}
			// A part can be in what is no part, and that in one. No end is in there again
			var element func(depth, level int) string
			element = func(depth, level int) string {
				attributes, class := "", ""
				if marks := tt.starts + " " + tt.ends; r.IntN(3) == 0 {
					m := pick(marks)
					switch isEnd := strings.Contains(tt.ends, m); {
					case isEnd && level == 3:
						m = "."
					case isEnd == (level%2 == 1) && tt.ends != "":
						level++
					}
					if m[0] == '=' {
						attributes += " data-" + m[1:] + `="" `
					} else {
						class += m[1:]
					}
				}
				if r.IntN(3) == 0 {
					class += " " + pick("p-2 border text-lg")
				}
				tag := pick("div div div section section p span a b strong small sub sup code pre kbd h1 h2 ul ol li menu table td button select option textarea input img svg video hr progress summary details dialog abbr fieldset legend")
				switch tag {
				case "hr":
					class, attributes = "", ""
				case "input":
					class = strings.TrimPrefix(class, "x") // Chrome counts its placeholder as something in it
					attributes += pick(`type="button" type="date" type="search" type="file" placeholder="p"`)
				case "abbr":
					attributes += ` title="x"`
				case "select":
					attributes += pick(`size="3" multiple="" x=""`)
				}
				if r.IntN(20) == 0 {
					attributes += ` hidden=""`
				}
				inner := "text"
				for range r.IntN(4) {
					if depth < 6 {
						inner += element(depth+1, level)
					}
				}
				return fmt.Sprintf(`<%s class="%s" %s>%s</%[1]s>`, tag, class, attributes, inner)
			}
			level := 0
			if strings.HasPrefix(tt.browser, "(:root") {
				level = 1
			}
			pages := []string{own}
			for range 30 {
				pages = append(pages, `<html xmlns="http://www.w3.org/1999/xhtml"><body>`+element(0, level)+element(0, level)+element(0, level)+"</body></html>")
			}
			wrong := 0
			for i, answer := range (question{CSS: css, Width: 800, Look: "parts", Groups: [][]string{pages}}).ask(t)[0] {
				if answer != "" {
					if wrong++; wrong == 1 {
						t.Errorf("%s\n%s", answer, pages[i])
					}
				}
			}
			if wrong > 0 {
				t.Errorf("%d of %d pages are different", wrong, len(pages)-1)
			}
		})
	}
}
