package intellisense

import (
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

// TestRule: the CSS of a class in one line, without what only matters to others or to older
// browsers.
func TestRule(t *testing.T) {
	three, four := systems(t)
	for _, x := range []struct{ class, with3, with4 string }{
		{class: "p-4", with3: "{ padding: 1rem /* 16px */; }"},
		{class: "nope"},
		{
			class: "bg-red-500/50",
			with3: "{ background-color: rgb(239 68 68 / 0.5); }",
			with4: "{ background-color: color-mix(in oklab, oklch(63.7% 0.237 25.331) 50%, transparent); }",
		},
		{
			class: "hover:p-4",
			with3: "{ &:hover { padding: 1rem /* 16px */; } }",
			with4: "{ @media (hover: hover) { &:hover { padding: 1rem /* 16px */; } } }",
		},
		{
			class: "text-white",
			with3: "{ color: #ffffff; }",
			with4: "{ color: #fff; }",
		},
		{
			class: "from-red-500",
			with3: "{ --tw-gradient-from: #ef4444 var(--tw-gradient-from-position); --tw-gradient-to: rgb(239 68 68 / 0) var(--tw-gradient-to-position); }",
			with4: "{ --tw-gradient-from: oklch(63.7% 0.237 25.331) /* #fb2c36 */; }",
		},
		{
			class: "translate-x-2",
			with3: "{ --tw-translate-x: 0.5rem /* 8px */; }",
		},
		{
			class: "before:content-['a_b']",
			with3: "{ &::before { --tw-content: 'a b'; content: var(--tw-content); } }",
		},
	} {
		if x.with4 == "" {
			x.with4 = x.with3
		}
		if got3, got4 := three.Rule(x.class), four.Rule(x.class); got3 != x.with3 || got4 != x.with4 {
			t.Errorf("%s: got\n%s\n%s\nwant\n%s\n%s", x.class, got3, got4, x.with3, x.with4)
		}
	}
}

func TestEndOfName(t *testing.T) {
	for selector, want := range map[string]string{
		`btn:hover`:        `btn`,
		`w-1\/2>a`:         `w-1\/2`,
		`a\40 b.c`:         `a\40 b`,
		`\00003a x y`:      `\00003a x`,
		`\0000e9 b c`:      `\0000e9 b`,
		`größe-1 b`:        `größe-1`,
		`p-\[1px\]::after`: `p-\[1px\]`,
		`a\`:               `a\`,
	} {
		if got := selector[:endOfName(selector, 0)]; got != want {
			t.Errorf("%s: got %s, want %s", selector, got, want)
		}
	}
}

// TestOwnRule: the same for a class in a stylesheet that Tailwind does not build.
func TestOwnRule(t *testing.T) {
	_, s := systems(t)
	for _, x := range []struct{ css, want string }{
		{`.btn { @apply flex; gap: 1rem !important; }`, `{ @apply flex; gap: 1rem /* 16px */ !important; }`},
		{`.other { color: red; }`, ``},
		{`.btn-x, .btn\2c x { color: red; }`, ``},
		{`.btn, .other { color: red; }`, `{ color: red; }`},
		{`.other, .btn:hover, a.btn { color: red; }`, `{ &:hover, a& { color: red; } }`},
		{`.card .btn { color: red; } .btn { color: blue; }`, `{ .card & { color: red; } color: blue; }`},
		{`:is(.btn, .other) > a { color: red; }`, `{ :is(&, .other) > a { color: red; } }`},
		{`@media print { .btn { &:focus { color: red; } .icon { color: blue; } } }`, `{ @media print { &:focus { color: red; } .icon { color: blue; } } }`},
		{`.btn { background: url("a  b.png"),   none; }`, `{ background: url("a  b.png"), none; }`},
	} {
		nodes, err := tailwind4.ParseNodes(x.css)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.OwnRule("btn", func() []*tailwind4.TreeNode { return rulesFor("btn", nodes) }); got != x.want {
			t.Errorf("%s: got\n%s\nwant\n%s", x.css, got, x.want)
		}
	}
}
