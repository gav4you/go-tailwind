package merge

import (
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

func TestShorthands(t *testing.T) {
	for name, want := range map[string]string{
		"padding":            "padding-left",
		"padding-inline":     "padding-inline-end",
		"border-width":       "border-top-width",
		"border-block-color": "border-bottom-color",
		"inset":              "top",
	} {
		if !slices.Contains(shorthands[name], want) {
			t.Errorf("%s is %q, without %s", name, shorthands[name], want)
		}
	}
}

func TestMerge(t *testing.T) {
	const css = `@import "tailwindcss"; @plugin; @theme { --color-brand: #abc; --text-tiny: 0.6rem; }
@utility chip { padding: 1px; border-radius: 9px; }
@utility tone-* { --tone: --value([*]); }
@layer components { .card { padding: 1px; color: red; } }
.plain { padding: 1px; color: red; }`
	tests := []struct{ in, want string }{
		{"px-2 py-1 bg-red-500 p-3 bg-brand", "p-3 bg-brand"},
		{"p-3 px-2", "p-3 px-2"},
		{"pl-4 px-2", "px-2"},
		{"flex hidden", "hidden"},
		{"hover:bg-red-500 bg-blue-500", "hover:bg-red-500 bg-blue-500"},
		{"hover:md:p-2 md:hover:p-4", "hover:md:p-2 md:hover:p-4"},
		{"hover:p-2 hover:p-4", "hover:p-4"},
		{"translate-x-1 translate-y-2 translate-x-3", "translate-y-2 translate-x-3"},
		{"shadow-lg shadow-red-500", "shadow-lg shadow-red-500"},
		{"text-tiny text-brand", "text-tiny text-brand"},
		{"text-sm text-tiny", "text-sm text-tiny"},
		{"text-tiny text-sm", "text-sm"},
		{"p-4 chip", "chip"},
		{"w-4 h-4 size-6", "size-6"},
		{"border border-2 border-t-4", "border-2 border-t-4"},
		{"p-4! p-2", "p-4! p-2"},
		{"bg-black/50 bg-white", "bg-white"},
		{"mine p-2 mine p-4", "mine p-4"},
		{"leading-6 text-sm", "leading-6 text-sm"}, // text-sm reads its --tw-leading
		{"text-sm leading-6", "text-sm leading-6"},
		{"translate-x-1 translate-y-2", "translate-x-1 translate-y-2"},
		{"gap-x-4 gap-5", "gap-5"},
		{"p-4 card", "p-4 card"},
		{"card p-4", "card p-4"},
		{"plain p-4 text-brand", "plain p-4 text-brand"},
		{"px-8 pl-2 pr-4", "pl-2 pr-4"},
		{"px-8 pl-2", "px-8 pl-2"},
		{"ps-2 pl-4", "ps-2 pl-4"},
		{"p-2 px-8 pt-6 pb-8", "px-8 pt-6 pb-8"},
		{"text-brand text-[#abc123]", "text-[#abc123]"},
	}
	var names []string
	for _, test := range tests {
		names = append(names, strings.Fields(test.in)...)
	}
	slices.Sort(names)
	c, err := tailwind4.Compile(strings.Replace(css, " @plugin;", "", 1), tailwind4.Options{})
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.Build(slices.Compact(names))
	if err != nil {
		t.Fatal(err)
	}
	m := New(out)
	for _, test := range tests {
		if got := m.Merge(test.in); got != test.want {
			t.Errorf("%s: %s, want %s", test.in, got, test.want)
		}
	}
}

func TestSides(t *testing.T) {
	for property, want := range map[string][2]string{
		"padding-inline-start":      {"padding-left", "padding-right"},
		"padding-left":              {"padding-inline-start", "padding-inline-end"},
		"border-top-width":          {"border-block-start-width", "border-block-end-width"},
		"left":                      {"inset-inline-start", "inset-inline-end"},
		"inset-inline-end":          {"left", "right"},
		"inset-block-start":         {"top", "bottom"},
		"color":                     {"", ""},
		"border-start-start-radius": {"", ""},
	} {
		if a, b := others(property); a != want[0] || b != want[1] {
			t.Errorf("others(%q) = %q, %q", property, a, b)
		}
	}
	for property, want := range map[string]string{
		"padding-inline-start": "padding-left", "border-block-end-color": "border-bottom-color",
		"inset-inline-start": "left", "border-start-end-radius": "border-top-right-radius", "color": "color",
	} {
		if got := physical(property); got != want {
			t.Errorf("physical(%q) = %q", property, got)
		}
	}
}
