package classcheck

import (
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
)

// TestFits has names with a ? for the parts that are filled in at run time.
func TestFits(t *testing.T) {
	with := func(prefix string) *Checker { return newChecker(t, func(c *tailwind.Config) { c.Prefix = prefix }) }
	for _, tt := range []struct {
		c     *Checker
		names string
		fit   bool
	}{
		{newChecker(t, nil), "bg-?-500 grid-cols-? hover:bg-?-500 hover:!bg-?-500 sm:mt-? sm:-mt-? sm:text-? w-[?px] w-[?] bg-[?] -mt-[?px] mt-[calc(?-1px)]", true},
		{newChecker(t, nil), "mt-? text-? group-? card-? bg-?-501 btn-[?] ?-4 ? p? p-?4 p-4? hovr:bg-?-500 ?:bg-red-500 bg-?-500!", false},
		{newChecker4(t, defaults4), "bg-?-500 hover:bg-?-500 hover:bg-?-500! !bg-?-500 grid-cols-[?]", true},
		{newChecker4(t, defaults4), "text-? card-? bg-?-501 hovr:bg-?-500 !bg-?-500!", false},
		{with("tw-"), "tw-bg-?-500 hover:tw-bg-?-500 hover:-tw-mt-?", true},
		{with("tw-"), "bg-?-500 hover:bg-?-500 tw-text-?", false},
		{newChecker4(t, `@import "tailwindcss" prefix(tw);`), "tw:bg-?-500 tw:hover:bg-?-500", true},
		{newChecker4(t, `@import "tailwindcss" prefix(tw);`), "bg-?-500 hover:bg-?-500 hover:tw:bg-?-500", false},
	} {
		for _, name := range strings.Fields(tt.names) {
			class, ok := tt.c.Fits(strings.ReplaceAll(name, "?", Unknown))
			if ok != tt.fit {
				t.Errorf("%s: %v, %q", name, ok, class)
			}
			if ok && (!tt.c.Exists(class) || !Pattern(strings.ReplaceAll(name, "?", Unknown)).MatchString(class)) {
				t.Errorf("%s: cannot be %s", name, class)
			}
		}
	}
}

func TestCanBeName(t *testing.T) {
	for class, want := range map[string]bool{
		"tab-1": true, "row-2": true, "order-12": true, "col-3": true, "tab-one": false, "col-span-3": false, "p-4": false, "hover:tab-1": false,
	} {
		if got := newChecker(t, nil).CanBeName(class); got != want {
			t.Errorf("%s: %v", class, got)
		}
	}
	if c := newChecker(t, func(c *tailwind.Config) { c.Prefix = "tw-" }); !c.CanBeName("tw-order-1") {
		t.Error("tw-order-1: false")
	}
	if c := newChecker4(t, `@import "tailwindcss" prefix(tw);`); !c.CanBeName("tw:order-1") {
		t.Error("tw:order-1: false")
	}
}
