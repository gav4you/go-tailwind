package classcheck

import (
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

const defaults4 = `@import "tailwindcss";`

func newChecker4(t *testing.T, css string, known ...string) *Checker {
	t.Helper()
	compiled, err := tailwind4.Compile(css, tailwind4.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return Tailwind4(compiled, func(class string) bool { return slices.Contains(known, class) })
}

func TestMistakes4(t *testing.T) {
	c := newChecker4(t, defaults4, "card")
	judgeAll(t, c, true, `
		flx flex
		itmes-center items-center
		gb-red-500 bg-red-500
		hover:flx hover:flex
		flx! flex!
		!flx !flex
		max-w-scren-lg max-w-screen-lg
		text-shadow-lgg text-shadow-lg
		inset-rng-2 inset-ring-2
		outline-hiden outline-hidden
		bg-linear-to-rr bg-linear-to-r
		bg-linear-t bg-linear-to-t
		perspective-distnt perspective-distant
		@containr @container

		p-4.1 p-4 p-4.25
		-mt-13.3 -mt-13.25 -mt-13.5
		z-1.5 z-1 z-2
		z-1.1 z-1
		border-1.5 border-1 border-2
		rotate-13.5 rotate-13 rotate-14
		opacity-33.3 opacity-33.25 opacity-33.5
		bg-red-500/33.3 bg-red-500/33.25 bg-red-500/33.5 bg-red-500/[0.333]
		text-sm/6.3 text-sm/6.25 text-sm/6.5
		from-33.5% from-[33.5%]
		text-10xl text-9xl
		shadow-3xl shadow-2xl
		text-gray-550 text-gray-500 text-gray-600
		bg-red bg-red-500
		bg-primary
		text-muted-foreground
		animate-accordion-down

		text-bold font-bold
		text-md text-base
		bg-grey-500 bg-gray-500
		flex-column flex-col
		blur-0 blur-none
		backdrop-blur-0 backdrop-blur-none
		-order-first order-first
		max-h-4xl max-h-(--container-4xl) max-w-4xl
		border-x-none border-x-0
		border-px border
		inset-l-4 left-4
		max-w-sceen max-w-screen
		size-sm size-(--container-sm) max-w-sm

		mt4 mt-4
		w-100px w-[100px]
		w-[100px w-[100px]
		h-calc(100%-2rem) h-[calc(100%-2rem)]
		bg-(brand) bg-(--brand)
		bg-{--brand} bg-(--brand)
		text-#fff text-[#fff]
		content[''] content-['']
		!hover:flex hover:flex!
		hover::flex hover:flex
		:flex flex
		bg-red-500:hover hover:bg-red-500
	`)
	// What only Tailwind 4 has, and what it still has of Tailwind 3
	for _, class := range strings.Fields(`mb-22 p-4.25 w-1/7 z-100 border-3 duration-250 grid-cols-13 bg-red-500/33 max-w-screen-lg text-sm/tight
		bg-(--brand) aspect-16/9 @container @container/main @lg:flex @max-lg:flex data-open:flex data-qwertz:flex aria-invalid:flex
		has-checked:flex not-hover:flex in-hover:flex nth-3:flex **:data-[slot=x]:flex [.dark]:flex hover:!flex hover:flex! starting:flex
		bg-gradient-to-r flex-shrink-0 flex-grow overflow-ellipsis break-words order-first start-2 -end-4 rounded transition-[--x] card`) {
		if !c.Exists(class) {
			t.Errorf("%s does not exist", class)
		}
	}
}

// TestReasons has classes that say why they do nothing: with a class of the
// same kind next to them, what to write instead of an old opacity is known.
func TestReasons(t *testing.T) {
	const (
		nothing = `does nothing in Tailwind 4`
		plain   = `does nothing, because "card" is not a @utility`
		gone    = `is not in Tailwind 4`
		written = `is not in Tailwind 4, where opacities are written as in `
	)
	c := newChecker4(t, defaults4+"@utility tag { color: red }", "card", "tag")
	for _, tt := range []struct{ classes, reason, suggestions string }{
		{"bg-[--brand]", nothing, "bg-(--brand)"},
		{"hover:w-[--width]!", nothing, "hover:w-(--width)!"},
		{"fill-[--x]/50", nothing, "fill-(--x)/50"},
		{"grid-cols-[1fr,auto]", nothing, "grid-cols-[1fr_auto]"},
		{"md:grid-cols-[1fr,minmax(0,2fr)]", nothing, "md:grid-cols-[1fr_minmax(0,2fr)]"},
		{"object-[50%,50%]", nothing, "object-[50%_50%]"},

		{"hover:card", plain, ""},
		{"!card", plain, ""},
		{"card!", plain, ""},

		{"bg-opacity-50", written + `"bg-black/50"`, ""},
		{"bg-opacity-50 p-4 bg-black text-white", gone, "bg-black/50"},
		{"hover:bg-opacity-50 bg-black", gone, "hover:bg-black/50"},
		{"dark:bg-opacity-50 bg-white dark:bg-gray-800", gone, "dark:bg-gray-800/50"},
		{"bg-opacity-50 bg-black/30", written + `"bg-black/50"`, ""},
		{"border-opacity-[0.3] border-2 border-red-500", gone, "border-red-500/[0.3]"},
		{"divide-opacity-20! divide-x divide-gray-200", gone, "divide-gray-200/20!"},
		{"text-opacity-75 text-lg", written + `"text-black/50"`, ""},
	} {
		classes := strings.Fields(tt.classes)
		if c.Exists(classes[0]) {
			t.Errorf("%s exists", classes[0])
		}
		f := c.Judge(classes[0], classes[1:]...)
		if got := strings.Join(f.Suggestions, " "); f.Reason != tt.reason || got != tt.suggestions || !f.Likely {
			t.Errorf("%s: likely %v, reason %q, suggestions %q; want %q, %q", tt.classes, f.Likely, f.Reason, got, tt.reason, tt.suggestions)
		}
	}
	for _, class := range []string{"tag", "hover:tag", "tag!"} { // a @utility takes them
		if !c.Exists(class) {
			t.Errorf("%s does not exist", class)
		}
	}
}

// TestReasons4 is TestReasons3 for Tailwind 4.
func TestReasons4(t *testing.T) {
	compiled, err := tailwind4.Compile(defaults4+`@theme { --color-brand: red; --background-color-surface-300: red; }
		@plugin "@tailwindcss/typography" { className: article; }`, tailwind4.Options{LoadModule: tailwind4.LoadModule})
	if err != nil {
		t.Fatal(err)
	}
	c := Tailwind4(compiled, func(string) bool { return false })
	reasons(t, c, `
		bg-muted color "muted"
		dark:hover:bg-muted/50! color "muted"
		aria-invalid:ring-destructive/20 color "destructive"
		bg-grid color or image "grid"
		data-[state=open]:animate-accordion-down animation "accordion-down"
		text-brand-600 color "brand-600", or text-brand
		text-surface-300 -
		mask-x-from-brnd -, or mask-x-from-brand
		animate-in tailwindcss-animate
		data-open:fade-in-0 tailwindcss-animate
		aspect-h-9 @tailwindcss/aspect-ratio
		prose-lg -
		prose-headings:flex prose-headings of -
	`)
	reasons(t, newChecker4(t, `@import "tailwindcss" prefix(tw); @theme { --color-*: initial; }`), `
		tw:text-white color "white"
		tw:hover:bg-gray-100/50 color "gray-100"
		tw:prose @tailwindcss/typography
		tw:prose-headings:flex prose-headings of @tailwindcss/typography
	`)
}

// TestCorrected4: a class that has no CSS because a mistake of Tailwind is corrected is not one
// that only the default theme has.
func TestCorrected4(t *testing.T) {
	const corrected = defaults4 + `@import "go4wind/fixes.css";`
	classes := map[string]string{ // with what is said about each
		"bg-red-500/150":             "has no CSS, because an opacity can't be more than 100: ",
		"hover:bg-red-500/101!":      "has no CSS, because an opacity can't be more than 100: ",
		"text-[unset]/50":            ": text-[unset]",
		"mask-conic-from-4":          ": mask-conic-from-4%",
		"text-stroke-brand":          ": ",
		"text-lg/150 bg-red-500/100": "",
	}
	const theme = `@theme { --text-stroke-brand: red; } @utility text-stroke-* { -webkit-text-stroke-color: --value(--text-stroke-*); }`
	for _, css := range []string{defaults4 + theme, corrected + theme} {
		c := newChecker4(t, css)
		for list, want := range classes {
			for _, class := range strings.Fields(list) {
				f, ok := c.Judge(class), c.Exists(class)
				if strings.HasPrefix(css, corrected) && want != "" && class != "text-stroke-brand" {
					if got := f.Reason + ": " + strings.Join(f.Suggestions, " "); ok || f.Default || !f.Likely || got != want {
						t.Errorf("%s: exists %v, default %v, likely %v, %q, want %q", class, ok, f.Default, f.Likely, got, want)
					}
				} else if !ok {
					t.Errorf("%s does not exist", class)
				}
			}
		}
	}
	if f := newChecker4(t, corrected+"@theme { --text-*: initial; }").Judge("text-lg"); !f.Default {
		t.Error("the default theme has text-lg")
	}
}

func TestVariants4(t *testing.T) {
	c := newChecker4(t, defaults4+"@custom-variant hocus (&:hover, &:focus);")
	for class, want := range map[string]string{
		"hovr:flex":            "hovr hover:flex",
		"md:hovr:flex":         "hovr md:hover:flex",
		"dark-hover:flex":      "dark-hover dark:hover:flex",
		"tablet:flex":          "tablet md:flex",
		"xs:flex":              "xs ",
		"3xl:flex":             "3xl ",
		"hoccus:flex":          "hoccus hocus:flex",
		"startng:flex":         "startng starting:flex",
		"@lgg:flex":            "@lgg @lg:flex",
		"min-640px:flex":       "min-640px min-[640px]:flex",
		"has-chekced:flex":     "has-chekced has-checked:flex",
		"dta-open:flex":        "dta-open data-open:flex",
		"dxta-open:flex":       "dxta-open data-open:flex",
		"group-hovr/menu:flex": "group-hovr/menu group-hover/menu:flex",
		"qwertz:flex":          "qwertz ",
	} {
		f := c.Judge(class)
		if got := f.Variant + " " + strings.Join(f.Suggestions, " "); got != want || !f.Likely || c.Exists(class) {
			t.Errorf("%s: likely %v, variant and suggestions %q, want %q", class, f.Likely, got, want)
		}
	}
}

// TestOwnNames4 is TestOwnNames for Tailwind 4.
func TestOwnNames4(t *testing.T) {
	c := newChecker4(t, defaults4+"@theme { --color-error: red; --color-heading: red; } @utility tab { color: red; }")
	judgeAll(t, c, false, `
		tag tab
		form-error from-error
		text-pending text-heading
		btn-primary
		card-title
		content
		image
		js-toggle
		block-main block-min
		min-vw-100 min-w-100
		hs-snap-after
		leading-icon
		font-inter
		container-fluid
		gradient
		columns
		duration duration-500
		from-33 from-33%
		lucide-arrow-down
		openai:gpt-5
		d-8841
		size-screen
		d-flex flex
		col-md-6 md:col-span-6
		center text-center
	`)
	judgeAll(t, newChecker4(t, defaults4+"@utility fab { color: red; }", "issues", "kind", "host"), false, `
		open-issues
		active_issues
		open-collapse open:collapse
		kind:
		:host
		fas
	`)
	for name := range ordinary {
		if f := c.Judge(name); !c.Exists(name) && f.Likely {
			t.Errorf("%s is taken for %q", name, f.Suggestions)
		}
	}
}

func TestPrefix4(t *testing.T) {
	c := newChecker4(t, `@import "tailwindcss" prefix(tw); @theme { --color-brand: red; }`, "tw:group", "card")
	judgeAll(t, c, true, `
		tw:flx tw:flex
		tw:hovr:flex tw:hover:flex
		tw:hover:flx tw:hover:flex
		hover:tw:flex tw:hover:flex
		tw:bg-brnd tw:bg-brand
		tw:p-4.1 tw:p-4 tw:p-4.25
		tw:flx! tw:flex!
		tw-flex tw:flex
		tw:card card
		tw:hover:card
		hover:flex tw:hover:flex
	`)
	// Without the prefix, a class is another stylesheet's.
	judgeAll(t, c, false, `
		flex tw:flex
		group tw:group
		bg-brand tw:bg-brand
		flx
		tw-calendar-grid
		tw-flx
	`)
	for _, class := range []string{"tw:flex", "tw:hover:bg-brand/50", "tw:group", "card"} {
		if !c.Exists(class) {
			t.Errorf("%s does not exist", class)
		}
	}
}
