package classcheck

import (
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
	return Tailwind3(cfg, func(class string) bool { return names[class] })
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
		text-md text-base
		font-600 font-semibold
		text-centre text-center
		bg-grey-500 bg-gray-500
		flex-column flex-col
		display-none hidden
		justify-content-between justify-between
		flex-center items-center justify-center
		focus:shadow-outline focus:ring
		shadow-xs shadow-sm
		bg-linear-to-r bg-gradient-to-r

		flex, flex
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
	})
	judgeAll(t, c, true, `
		wdie:flex wide:flex
		bg-primry bg-primary
		text-primary
	`)
	if !c.Exists("wide:bg-primary") {
		t.Error("wide:bg-primary does not exist")
	}
}

func TestVariants(t *testing.T) {
	c := newChecker(t, nil, "card")
	for class, want := range map[string]string{
		"hovr:flex":                "hovr hover:flex",
		"md:hovr:flex":             "hovr md:hover:flex",
		"hovr:card":                "hovr hover:card",
		"tablet:flex":              "tablet md:flex",
		"3xl:flex":                 "3xl 2xl:flex",
		"dara-[x]:flex":            "dara-[x] data-[x]:flex",
		"group-hovr/menu:flex":     "group-hovr/menu group-hover/menu:flex",
		"dark-hover:flex":          "dark-hover dark:hover:flex",
		"data-open:flex":           "data-open data-[open]:flex",
		"data-state-open:flex":     "data-state-open data-[state=open]:flex",
		"aria-invalid:flex":        "aria-invalid aria-[invalid=true]:flex",
		"has-checked:flex":         "has-checked has-[:checked]:flex",
		"has-data-[slot=x]:flex":   "has-data-[slot=x] has-[[data-slot=x]]:flex",
		"min-640px:flex":           "min-640px min-[640px]:flex",
		"not-last:flex":            "not-last [&:not(:last-child)]:flex",
		"[data-state=open]:flex":   "[data-state=open] data-[state=open]:flex",
		"[svg]:flex":               "[svg] [&_svg]:flex",
		"[.dark]:flex":             "[.dark] [&.dark]:flex",
		"qwertz:flex":              "qwertz ",
		"group-has-[:checked]:flx": " group-has-[:checked]:flex", // the class is wrong here, not the variant
	} {
		f := c.Judge(class)
		if got := f.Variant + " " + strings.Join(f.Suggestions, " "); got != want || !f.Likely {
			t.Errorf("%s: likely %v, variant and suggestions %q, want %q", class, f.Likely, got, want)
		}
	}
	if !c.Exists("md:hover:card") || c.Exists("md:hovr:card") {
		t.Error("a class of the project's exists with the variants that exist")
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
		hs-snap-after
		leading-icon
		to-top
		from-left
		font-inter
		container-fluid
		col-6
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
		hovr:flx! p-4.1 bg-[--x] bg-(x) grid-cols-[1fr,auto] bg-opacity-50 data-x:flx tw:flx tw_flx x:tw:p-4.3`) {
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

func TestPrefix(t *testing.T) {
	c := newChecker(t, func(cfg *tailwind.Config) { cfg.Prefix, cfg.Separator = "tw-", "_" }, "tw-group", "card")
	judgeAll(t, c, true, `
		tw-flx tw-flex
		-tw-mt-13 -tw-mt-12 -tw-mt-14 -tw-mt-[3.25rem]
		tw-p-13 tw-p-12 tw-p-14 tw-p-[3.25rem]
		tw-card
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
