package classcheck

import (
	"math"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
)

func newChecker(t *testing.T, change func(*tailwind.Config), known ...string) *Checker {
	t.Helper()
	cfg, err := tailwind.LoadResolvedConfigFile("../../testdata/default-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(cfg)
	}
	names := map[string]bool{}
	for _, name := range known {
		names[name] = true
	}
	return Tailwind3(cfg, tailwind.NewContext(cfg), func(class string) bool { return names[class] })
}

// judgeAll judges the first word of each line, which has to be found to be
// Tailwind's or not, with the other words as suggestions.
func judgeAll(t *testing.T, c *Checker, likely bool, lines string) {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSpace(lines), "\n") {
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		class, want := words[0], strings.Join(words[1:], " ")
		if c.Exists(class) {
			t.Errorf("%s exists", class)
			continue
		}
		f := c.Judge(class)
		if got := strings.Join(f.Suggestions, " "); f.Likely != likely || got != want {
			t.Errorf("%s: likely %v, suggestions %q; want %v, %q", class, f.Likely, got, likely, want)
		}
		for _, s := range f.Suggestions {
			if !c.Exists(s) {
				t.Errorf("%s: the suggestion %s does not exist", class, s)
			}
		}
	}
}

func TestMistakes(t *testing.T) {
	c := newChecker(t, nil, "card")
	judgeAll(t, c, true, `
		flx flex
		felx flex
		roundd rounded
		itmes-center items-center
		item-center items-center
		justify-beetwen justify-between
		bg-gren-500 bg-green-500
		gb-red-500 bg-red-500
		hover:flx hover:flex
		!flx !flex
		-mt-13 -mt-12 -mt-14 -mt-[3.25rem]
		overflow-x-hide overflow-x-hidden
		inline-blok inline-block
		max-w-scren-lg max-w-screen-lg
		text-smm text-sm
		font-old font-bold
		items-star items-start
		break-word break-words
		text-2l text-2xl
		mx-w-sm max-w-sm
		max--sm max-w-sm
		list-image-one list-image-none

		mb-22 mb-20 mb-24 mb-[5.5rem]
		w-30 w-28 w-32 w-[7.5rem]
		w-1/7 w-1/6 w-1/12 w-[14.285714%]
		h-100 h-full h-96 h-[25rem]
		z-100 z-50 z-[100]
		border-3 border-2 border-4 border-[3px]
		border-1 border border-0 border-2
		opacity-33 opacity-35 opacity-30 opacity-[0.33]
		duration-250 duration-200 duration-300 duration-[250ms]
		scale-102 scale-100 scale-105 scale-[1.02]
		leading-1.5 leading-3 leading-[1.5]
		text-10xl text-9xl
		grid-cols-13 grid-cols-12
		bg-red-500/33 bg-red-500/35 bg-red-500/30 bg-red-500/[0.33]
		text-gray-550 text-gray-500 text-gray-600
		bg-red-500/33.3 bg-red-500/35 bg-red-500/30 bg-red-500/[0.333]
		-p-4 p-4
		tetx-[0.9em] text-[0.9em]
		bg-blacl/[.06] bg-black/[.06]

		bg-red bg-red-500
		bg-primary
		bg-light
		text-muted-foreground
		border-brand-600
		bg-toolbar

		text-bold font-bold
		text-underline underline
		font-italic italic
		text-md text-base
		font-600 font-semibold
		text-centre text-center
		bg-grey-500 bg-gray-500
		flex-column flex-col
		display-none hidden
		justify-content-between justify-between
		overflow-none overflow-hidden
		underline-none no-underline
		leading-tighter leading-tight
		list-reset list-none
		origin-top-center origin-top
		border-box box-border
		content-box box-content
		grid-span-2 col-span-2
		w-max-content w-max
		md:h-min-content md:h-min
		flex-center items-center justify-center
		focus:shadow-outline focus:ring
		shadow-xs shadow-sm
		bg-linear-to-r bg-gradient-to-r
		easing-[ease] ease-[ease]
		inset-r-0 right-0
		inset-top-1/2 top-1/2
		border-l-none border-l-0
		border-px border
		rounded-0 rounded-none
		rounded-tl-0 rounded-tl-none
		overflow-scroll-y overflow-y-scroll
		overscroll-hidden overscroll-none
		decoration-none no-underline
		flex-self-center self-center justify-self-center
		resize-v resize-y
		ew-resize cursor-ew-resize
		opacity-1 opacity-100
		font-inherit [font:inherit]
		whitespace-wrap whitespace-normal
		text-wrap-balance text-balance
		overscroll-behavior-y-contain overscroll-y-contain
		will-change-opacity will-change-[opacity]
		scale-x-1 scale-x-100

		min-w-sm min-w-[24rem]
		min-w-1/2 min-w-[50%]
		md:min-h-2/3 md:min-h-[66.666667%]
		min-w-screen min-w-[100vw]
		max-w-screen max-w-[100vw]
		max-h-5xl max-h-[64rem] max-w-5xl
		w-lg w-[32rem] max-w-lg
		py-1/2 py-0.5 py-[50%]
		pt-1/3 pt-[33.333333%]
		flex-0 flex-none flex-[0]
		flex-2 flex-[2]
		grow-3 grow-[3]
		stroke-3 stroke-2 stroke-[3]
		grow-1 grow
		flex-shrink-1 flex-shrink
		p-auto m-auto
		w-240 w-[240px] w-[60rem]
		max-w-1200 max-w-[1200px]
		max-w-128 max-w-96 max-w-lg
		w-11/13 w-10/12 w-11/12 w-[84.615385%]
		py-2s py-2
		duration-2s duration-[2s]
		dark:black dark:text-black dark:bg-black dark:border-black
		hover:zinc-300/50 hover:text-zinc-300/50 hover:bg-zinc-300/50 hover:border-zinc-300/50

		flex, flex
		card, card
		hover:flex: hover:flex
		hover::flex hover:flex
		hover::card hover:card
		mt4 mt-4
		items_center items-center
		hover-bg-red-500 hover:bg-red-500
		bg-red-500:hover hover:bg-red-500
		flex! !flex
		!hover:flex hover:!flex
		w-100px w-[100px]
		w-[100px w-[100px]
		w-[calc(100%-2rem) w-[calc(100%-2rem)]
		w-[calc(100%-2rem] w-[calc(100%-2rem)]
		w-[calc(100%-2rem))] w-[calc(100%-2rem)]
		bg-[url(/a.png] bg-[url(/a.png)]
		grid-cols-[repeat(2,minmax(0,1fr)] grid-cols-[repeat(2,minmax(0,1fr))]
		grid-cols-[[a]_1fr_[b] grid-cols-[[a]_1fr_[b]]
		bg-[#fff]/[0.5 bg-[#fff]/[0.5]
		w-[[10px] w-[10px]
		w-[10px) w-[10px]
		text-[#fff]] text-[#fff]
		text-#fff] text-[#fff]
		h-calc(100%-2rem) h-[calc(100%-2rem)]
		bg-(--brand) bg-[--brand]
		text-#fff text-[#fff]
		content[''] content-['']
		aspect-16/9 aspect-[16/9]

		hover:btn
		@container
		@lg:flex
	`)
}

// TestConfig has names that only the config makes right or wrong.
func TestConfig(t *testing.T) {
	c := newChecker(t, func(cfg *tailwind.Config) {
		set := func(section, key, value string) {
			v, _ := cfg.Theme.Get(section)
			v.(*tailwind.Obj).Set(key, value)
		}
		set("screens", "wide", "1800px")
		set("backgroundColor", "primary", "#123456")
		set("borderRadius", "1", "2px")
	})
	judgeAll(t, c, true, `
		wdie:flex wide:flex
		bg-primry bg-primary
		text-primary
		border-1 border border-0 border-2
		border-t-1 border-t border-t-0 border-t-2
	`)
	if !c.Exists("wide:bg-primary") {
		t.Error("wide:bg-primary does not exist")
	}
}

// reasons judges the first word of each line, which has to be found to lack the
// rest of the line. "-" stands for nothing that is known.
func reasons(t *testing.T, c *Checker, lines string) {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSpace(lines), "\n") {
		class, want, _ := strings.Cut(strings.TrimSpace(line), " ")
		if class == "" {
			continue
		}
		if c.Exists(class) {
			t.Errorf("%s exists", class)
			continue
		}
		f := c.Judge(class)
		got := f.Lacks + f.Plugin
		if got == "" {
			got = "-"
		}
		if f.Variant != "" {
			got = f.Variant + " of " + got
			if f.Plugin != "" && !f.Likely {
				t.Errorf("%s has a plugin's variant and is not likely", class)
			}
		}
		if len(f.Suggestions) > 0 {
			got += ", or " + strings.Join(f.Suggestions, " ")
		}
		if got != want {
			t.Errorf("%s: lacks %s, want %s", class, got, want)
		}
	}
}

// TestDefault has a theme with sizes, corners and shadows of its own in place of
// Tailwind's.
func TestDefault(t *testing.T) {
	const three, four = `module.exports = { theme: {
		fontSize: { body: '1rem' }, borderRadius: { box: '2px' }, boxShadow: { box: '0 0 1px red' }, fontFamily: { ui: ['Inter'] }, zIndex: { 1: 1 }, colors: { brand: '#0a7' },
	}, prefix: 'PREFIX' }`, `@theme { --text-*: initial; --radius-*: initial; --radius: initial; --shadow-*: initial; --shadow: initial; --font-*: initial; }`
	load := func(prefix string) *Checker {
		read := func(string) ([]byte, error) { return []byte(strings.ReplaceAll(three, "PREFIX", prefix)), nil }
		cfg, err := tailwind.LoadConfigFile("tailwind.config.js", read)
		if err != nil {
			t.Fatal(err)
		}
		return Tailwind3(cfg, tailwind.NewContext(cfg), func(string) bool { return false })
	}
	checkers := map[string]*Checker{
		"3":             load(""),
		"3 with prefix": load("tw-"),
		"4":             newChecker4(t, `@import "tailwindcss";`+four),
		"4 with prefix": newChecker4(t, `@import "tailwindcss" prefix(tw);`+four),
	}
	for name, c := range checkers {
		for _, tt := range []struct {
			class     string
			likely    bool
			isDefault bool
		}{
			{"text-lg", true, true},
			{"md:text-lg", true, true},
			{"text-lg/7", true, true},
			{"rounded-t-md", true, true},
			{"font-mono", true, true},
			{"shadow", false, true},
			{"rounded", false, true},
			{"text-huge", false, false},
			{"card-lg", false, false},
			{"btn", false, false},
			{"text-lgg", false, false},
		} {
			class := tt.class
			switch {
			case name == "3 with prefix":
				variant, bare, ok := strings.Cut(class, ":")
				if !ok {
					variant, bare = "", variant
				} else {
					variant += ":"
				}
				class = variant + "tw-" + bare
			case name == "4 with prefix":
				class = "tw:" + class
			}
			if c.Exists(class) {
				t.Errorf("Tailwind %s: %s exists", name, class)
			}
			likely := tt.likely || strings.HasSuffix(name, "prefix") // only Tailwind's have it
			if f := c.Judge(class); f.Likely != likely || f.Default != tt.isDefault {
				t.Errorf("Tailwind %s: %s is likely %v, default %v; want %v, %v", name, class, f.Likely, f.Default, likely, tt.isDefault)
			}
		}
	}
	if f := checkers["3 with prefix"].Judge("tw-z-10"); !f.Default || strings.Join(f.Suggestions, " ") != "tw-z-1" {
		t.Errorf("tw-z-10: default %v, suggestions %q", f.Default, f.Suggestions)
	}
	if checkers["3"].Judge("-text-lg").Default || checkers["4"].Judge("-text-lg").Default {
		t.Error("-text-lg is no class of the default theme")
	}
	for class, want := range map[string]string{"z-10": "z-1", "text-xs/6": "", "-z-10": "-z-1", "text-black": `color "black"`, "bg-black/50": `color "black"`} {
		if f := checkers["3"].Judge(class); !f.Default || f.Lacks+strings.Join(f.Suggestions, " ") != want {
			t.Errorf("%s: default %v, lacks %s, suggestions %q; want %s", class, f.Default, f.Lacks, f.Suggestions, want)
		}
	}
	if f := checkers["3"].Judge("animate-in"); f.Default || f.Plugin == "" {
		t.Errorf("animate-in: default %v, plugin %q", f.Default, f.Plugin)
	}
}

// TestReasons3 has classes that only need a colour in the theme, or a plugin.
func TestReasons3(t *testing.T) {
	set := func(cfg *tailwind.Config, section, key, value string) {
		v, _ := cfg.Theme.Get(section)
		v.(*tailwind.Obj).Set(key, value)
	}
	c := newChecker(t, func(cfg *tailwind.Config) {
		for _, section := range strings.Fields("backgroundColor borderColor divideColor fill gradientColorStops ringColor textColor") {
			set(cfg, section, "brand", "#123456")
			set(cfg, section, "brand-dark", "#123456")
		}
		for _, section := range strings.Fields("backgroundColor textColor borderColor ringColor gradientColorStops fill") {
			set(cfg, section, "only-"+section, "#123456")
		}
	}, "card")
	reasons(t, c, `
		bg-muted color "muted"
		text-muted-foreground color "muted-foreground"
		dark:hover:bg-muted/50 color "muted"
		border-t-surface-100 color "surface-100"
		ring-offset-background color "background"
		divide-border color "border"
		from-bg-dark color "bg-dark"
		bg-base color "base"
		bg-tahiti-500 color "tahiti-500"
		bg-card color "card"
		border-lavender color "lavender"
		bg-lavender color or image "lavender"
		bg-grid color or image "grid"
		text-heading color or size "heading"
		shadow-primary-2 shadow or color "primary-2"
		animate-fade-in animation "fade-in"
		font-heading font "heading"
		bg-soft-blue color "soft-blue"
		bg-border color "border"
		bg-chart-1 color "chart-1"
		bg-input color "input"
		bg-popover color "popover"
		bg-ring color "ring"
		bg-sidebar color "sidebar"

		text-brand-600 color "brand-600", or text-brand
		hover:bg-brand-600/50 color "brand-600", or hover:bg-brand/50
		text-gray-500-500 color "gray-500-500", or text-gray-500
		text-brand-light color "brand-light"
		text-lg-500 color "lg-500"
		text-only-fill-500 color "only-fill-500"

		caret-only-backgroundColor -
		caret-only-textColor -
		caret-only-borderColor -
		caret-only-ringColor -
		caret-only-gradientColorStops -
		caret-only-fill -
		-bg-muted -
		bg-muted[50%] -
		bg-lg -
		animate-lg -
		bg-200 -
		text-none -
		text-500 -
		bg-blend-brand -
		divide-x-brand -, or divide-brand
		rounded-badge -
		btn-primary -
		text-md -, or text-base
		bg-blakc -, or bg-black

		animate-in tailwindcss-animate
		data-[state=open]:slide-in-from-top-[48%] tailwindcss-animate
		animate-out tailwindcss-animate
		zoom-in-95 tailwindcss-animate
		spin-in-180 tailwindcss-animate
		fill-mode-forwards tailwindcss-animate
		direction-alternate tailwindcss-animate
		repeat-infinite tailwindcss-animate
		running tailwindcss-animate
		paused tailwindcss-animate
		fade-in-33 -
		-fade-in-50 -
		prose/50 -
		prose @tailwindcss/typography
		dark:prose-invert @tailwindcss/typography
		prose-headings:underline prose-headings of @tailwindcss/typography
		dark:prose-a:card prose-a of @tailwindcss/typography
		prose-headings:bg-muted color "muted"
		prose-dark -
		aspect-w-16 @tailwindcss/aspect-ratio
		aspect-none @tailwindcss/aspect-ratio
		aspect-w-17 -
		form-input @tailwindcss/forms
		md:form-multiselect @tailwindcss/forms
		form-group -
		@container @tailwindcss/container-queries
		@container/main @tailwindcss/container-queries
		@lg:flex @lg of @tailwindcss/container-queries
		md:@lg:flex @lg of @tailwindcss/container-queries
		@lg:flx -
		prose-a:flx -
		@lgg:flex @lgg of -
	`)

	// With a prefix
	reasons(t, newChecker(t, func(cfg *tailwind.Config) { cfg.Prefix, cfg.Separator = "tw-", "_" }), `
		tw-bg-muted color "muted"
		hover_tw-bg-red-500-500 color "red-500-500", or hover_tw-bg-red-500
		tw-animate-in tailwindcss-animate
		prose-headings_tw-flex prose-headings of @tailwindcss/typography
		@lg_tw-flex @lg of @tailwindcss/container-queries
		tw-@container @tailwindcss/container-queries
	`)

	// The plugins are loaded, and what is missing is something else.
	with := func(options *tailwind.Obj, plugins ...any) *Checker {
		cfg, err := tailwind.ResolveConfig(options, plugins...)
		if err != nil {
			t.Fatal(err)
		}
		return Tailwind3(cfg, tailwind.NewContext(cfg), func(string) bool { return false })
	}
	few := tailwind.NewObj("theme", tailwind.NewObj("aspectRatio", tailwind.NewObj("1", "1"), "opacity", tailwind.NewObj("0", "0")))
	reasons(t, with(few, "tailwindcss-animate", "@tailwindcss/aspect-ratio", "@tailwindcss/container-queries"), `
		fade-in-50 -, or fade-in-0
		aspect-w-16 -, or aspect-w-1
		@containr -
	`)
	few.Set("prefix", "tw-")
	reasons(t, with(few, "tailwindcss-animate"), "tw-fade-in-50 -, or tw-fade-in-0")
	reasons(t, with(nil, []any{"@tailwindcss/typography", tailwind.NewObj("className", "article")}), `
		prose -
		prose-lg -
	`)

	// The theme has nothing of Tailwind's own.
	own := tailwind.NewObj("theme", tailwind.NewObj("colors", tailwind.NewObj(), "fontSize", tailwind.NewObj(), "animation", tailwind.NewObj()))
	reasons(t, with(own), `
		bg-red-500 color "red-500"
		bg-transparent color "transparent"
		bg-current color "current"
		text-base -
		animate-none animation "none"
	`)
}

func TestVariants(t *testing.T) {
	c := newChecker(t, nil, "card")
	for class, want := range map[string]string{
		"hovr:flex":                   "hovr hover:flex",
		"md:hovr:flex":                "hovr md:hover:flex",
		"hovr:card":                   "hovr hover:card",
		"tablet:flex":                 "tablet md:flex",
		"3xl:flex":                    "3xl ",
		"xs:flex":                     "xs ",
		"max-3xl:flex":                "max-3xl ",
		"xlg:flex":                    "xlg lg:flex xl:flex",
		"supports-backdrop-blur:flex": "supports-backdrop-blur supports-[backdrop-filter]:flex",
		"dara-[x]:flex":               "dara-[x] data-[x]:flex",
		"group-hovr/menu:flex":        "group-hovr/menu group-hover/menu:flex",
		"dark-hover:flex":             "dark-hover dark:hover:flex",
		"data-open:flex":              "data-open data-[open]:flex",
		"data-state-open:flex":        "data-state-open data-[state=open]:flex",
		"aria-invalid:flex":           "aria-invalid aria-[invalid=true]:flex",
		"has-checked:flex":            "has-checked has-[:checked]:flex",
		"has-data-[slot=x]:flex":      "has-data-[slot=x] has-[[data-slot=x]]:flex",
		"min-640px:flex":              "min-640px min-[640px]:flex",
		"not-last:flex":               "not-last [&:not(:last-child)]:flex",
		"[data-state=open]:flex":      "[data-state=open] data-[state=open]:flex",
		"[svg]:flex":                  "[svg] [&_svg]:flex",
		"[.dark]:flex":                "[.dark] [&.dark]:flex",
		"qwertz:flex":                 "qwertz ",
		"group-has-[:checked]:flx":    " group-has-[:checked]:flex", // the class is wrong here, not the variant
	} {
		f := c.Judge(class)
		if got := f.Variant + " " + strings.Join(f.Suggestions, " "); got != want || !f.Likely {
			t.Errorf("%s: likely %v, variant and suggestions %q, want %q", class, f.Likely, got, want)
		}
	}
	mixed := newChecker(t, func(cfg *tailwind.Config) { // screens in more than one unit
		v, _ := cfg.Theme.Get("screens")
		v.(*tailwind.Obj).Set("wide", "100rem")
	})
	if f := mixed.Judge("max-lg:flex"); mixed.Exists("max-lg:flex") || f.Lacks != "" {
		t.Errorf("max-lg:flex: lacks %s", f.Lacks)
	}
	if !c.Exists("md:hover:card") || c.Exists("md:hovr:card") {
		t.Error("a class of the project's exists with the variants that exist")
	}
}

// TestDistance has an example of each slip. Two dashes too many are as far as a
// name may be from the shortest classes.
func TestDistance(t *testing.T) {
	for _, tt := range []struct {
		typed, class string
		want         float64
	}{
		{"flex", "flex", 0},
		{"flexx", "flex", 0.7},        // typed twice
		{"flx", "flex", 0.8},          // left out
		{"felx", "flex", 0.8},         // swapped
		{"flexy", "flex", 0.9},        // one too many
		{"flrx", "flex", 0.9},         // the key next to it
		{"qbsolute", "absolute", 0.9}, // the key above it, which is the first one of all
		{"flax", "flex", 1},           // another letter
		{"flqx", "flex", 1},           // the same with the first key, which isn't next to e
		{"flexpcol", "flex-col", 1},   // a letter for a dash, which has no neighbours here
		{"under-line", "underline", 0.5},
		{"p--x-4", "px-4", 1},
		{"maxwsm", "max-w-sm", 1},
		{"p---x", "px", 2}, // over the limit
	} {
		if d := Distance(tt.typed, tt.class, 1); math.Abs(d-tt.want) > 1e-9 {
			t.Errorf("%s is %v from %s, want %v", tt.typed, d, tt.class, tt.want)
		}
	}
}

// TestOwnNames has names that projects give their own classes, and the names
// of other frameworks. They may well not be Tailwind's.
func TestOwnNames(t *testing.T) {
	c := newChecker(t, nil)
	judgeAll(t, c, false, `
		btn
		btn-primary
		card-title
		concerts
		content
		image
		tablet
		online
		outlined
		collapsed
		select-item
		order-list
		table-striped
		text-input
		row-header
		top-bar
		js-toggle
		ping
		flax flex
		table-cells
		column-3 columns-3
		test-start text-start
		gp-4 gap-4 p-4
		text-enter text-center
		pl-c1 pl-1
		h-main h-min
		h-in h-min
		text-l text-lg text-xl
		text-stat text-start
		list-one list-none
		select-one select-none
		box-order box-border
		selectall select-all
		display-container
		ovrflw-hiden
		hs-snap-after
		leading-icon
		to-top
		from-left
		font-inter
		container-fluid
		col-6 col-span-6
		col-md-6 md:col-span-6
		s-8 size-8
		g-4 gap-4
		gy-4 gap-y-4
		mw-100 max-w-full
		mv-4 my-4
		ph-4 px-4
		ph-house
		d-20
		black
		zinc-300
		h1
		Flex
		grid__item
		is-active
		lucide-arrow-down
		main_nav

		d-flex flex
		d-md-none md:hidden
		flex-md-row md:flex-row
		center text-center
		print-block print:block
		duration duration-500
		from-10 from-10%
		fs-6 text-base
		fas
	`)
	judgeAll(t, newChecker(t, nil, "issues", "kind", "host"), false, `
		open-issues
		active_issues
		open-collapse open:collapse
		kind:
		:host
		std::vector
	`)
	for name := range ordinary {
		if f := c.Judge(name); !c.Exists(name) && f.Likely {
			t.Errorf("%s is taken for %q", name, f.Suggestions)
		}
	}
}

// FuzzJudge looks for names that make Judge panic, or suggest what is not
// there.
func FuzzJudge(f *testing.F) {
	for _, name := range strings.Fields(`flx hover: : - -- ! !! / /50 [ ] [] -[] a-[ x:[y bg- bg-red-500/ bg-red-500/[ w-1/0 p-1e9 @ é ü-4 "flex" flex:hover
		hovr:flx! p-4.1 bg-[--x] bg-(x) grid-cols-[1fr,auto] bg-opacity-50 [color:red]/50 [--x:1]/[ data-x:flx tw:flx tw_flx x:tw:p-4.3`) {
		f.Add(name)
	}
	f.Add("")
	checkers, names := map[string]*Checker{}, 0
	f.Fuzz(func(t *testing.T, name string) {
		// New ones now and then, because they remember every name
		if names++; names%10000 == 1 {
			checkers["default"] = newChecker(t, nil, "card", "x")
			checkers["prefix"] = newChecker(t, func(cfg *tailwind.Config) { cfg.Prefix, cfg.Separator = "tw-", "_" }, "card", "x")
			checkers["version 4"] = newChecker4(t, defaults4, "card", "x")
			checkers["version 4 with a prefix"] = newChecker4(t, `@import "tailwindcss" prefix(tw);`, "card", "x")
		}
		for config, c := range checkers {
			if c.Exists(name) {
				continue
			}
			for _, s := range c.Judge(name, "bg-black", "tw:bg-black").Suggestions {
				if !c.Exists(s) {
					t.Errorf("%s: the suggestion %q for %q does not exist", config, s, name)
				}
			}
		}
	})
}

// TestPropertySlash has properties in brackets with something after them, which Tailwind 4
// takes for an opacity and Tailwind 3 for no class at all. go4wind check stopped at each.
func TestPropertySlash(t *testing.T) {
	const reason = "has no CSS, because Tailwind 3 takes no / after a property in brackets"
	judge := func(c *Checker, class, reason, want string) {
		t.Helper()
		if c.Exists(class) {
			t.Errorf("%s exists", class)
			return
		}
		f := c.Judge(class)
		if got := strings.Join(f.Suggestions, " "); !f.Likely || f.Reason != reason || got != want {
			t.Errorf("%s: likely %v, reason %q, suggestions %q; want %q, %q", class, f.Likely, f.Reason, got, reason, want)
		}
	}
	c := newChecker(t, nil)
	for _, class := range strings.Fields("[color:red] [a:0] [--x:1] [mask-type:luminance] hover:[color:red] ![color:red] md:hover:![a:0] [&>p]:[color:red]") {
		for _, after := range strings.Fields("/ /0 /50 /foo /[x] /[50%]") {
			judge(c, class+after, reason, class)
		}
	}
	judge(c, "[color:red]/50/50", "", "")
	judge(c, "[a:}]/50", "", "")
	judge(newChecker(t, func(cfg *tailwind.Config) { cfg.Prefix, cfg.Separator = "tw-", "_" }), "hover_[color:red]/50", reason, "hover_[color:red]")

	c = newChecker4(t, defaults4)
	if !c.Exists("[color:red]/50") {
		t.Error("[color:red]/50 is a class of Tailwind 4")
	}
	judge(c, "[color:red]/foo", "", "[color:red]")
}

func TestPrefix(t *testing.T) {
	c := newChecker(t, func(cfg *tailwind.Config) { cfg.Prefix, cfg.Separator = "tw-", "_" }, "tw-group", "card")
	judgeAll(t, c, true, `
		tw-flx tw-flex
		-tw-mt-13 -tw-mt-12 -tw-mt-14 -tw-mt-[3.25rem]
		tw-p-13 tw-p-12 tw-p-14 tw-p-[3.25rem]
		tw-card card
		hover_tw-card hover_card
		-tw-card
		!flex !tw-flex
		hover_tw-flx hover_tw-flex
		hovr_tw-flex hover_tw-flex
		hover_flex hover_tw-flex
		hover_-tw-mt-13 hover_-tw-mt-12 hover_-tw-mt-14 hover_-tw-mt-[3.25rem]
	`)
	// Without the prefix, a class is another stylesheet's.
	judgeAll(t, c, false, `
		flex tw-flex
		p-4 tw-p-4
		group tw-group
		mb-22
		bg-primary
		flx
	`)
	if !c.Exists("hover_card") {
		t.Error("hover_card does not exist")
	}
}
