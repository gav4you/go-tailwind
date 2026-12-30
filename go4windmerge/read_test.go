package go4windmerge_test

import (
	"testing"

	"github.com/gav4you/go4wind/go4windmerge"
)

// The stylesheets that apps serve have been through all kinds of tools, and have
// all kinds of CSS in them besides Tailwind's.
func TestStylesheets(t *testing.T) {
	for _, tt := range []struct {
		name, css string
		lists     []list
	}{
		{"minified", `.a{margin:0}.b{margin:1px}.c{margin:0;padding:0}`, []list{
			{"a b", "b"}, {"b a", "a"}, {"c b"}, {"mark b a", "mark a"},
		}},
		{"nested in each other", `@layer utilities {
			.hover\:a { &:hover { @media (hover: hover) { margin: 0; } } }
			.hover\:b { @media (hover: hover) { &:hover { margin: 1px } } }
			@media (hover: hover) { .hover\:c:hover { margin: 2px } }
			.d { :hover > & { margin: 3px } .x & { margin: 4px } }
			.e { .x & { margin: 5px } }
			.f { .y { margin: 6px } }
			.g { .y { margin: 7px } }
		}`, []list{
			{"hover:a hover:b", "hover:b"}, {"hover:b hover:c", "hover:c"}, {"hover:c hover:a", "hover:a"},
			{"d e"}, {"e d", "d"}, {"f g", "g"}, {"f e"},
		}},
		{"lists of selectors", `.a, .b { margin: 0 } .b { margin-top: 1px } :is(.c, .d), .e { margin: 1px }
			.f:not(:hover, :focus), .g:not(:hover, :focus) { margin: 1px }
			.h, .i { &:hover, &:focus { margin: 1px } }`, []list{
			{"a b", "b"}, {"b a", "a"}, {"a e", "e"}, {"f g", "g"}, {"a f"}, {"h i"},
		}},
		{"escapes", `.\32xl\:a{margin:0}.\32 xl\:b{margin:1px}.\000032xl\:c{margin:2px}.w-1\/2{width:50%}.\[\.x\]\:d{margin:3px}
			.é{margin:0}.\[content\:\'\}\'\]{content:'}'}.e{content:"\"}"}`, []list{
			{"2xl:a 2xl:b", "2xl:b"}, {"2xl:b 2xl:c", "2xl:c"}, {"2xl:c [.x]:d", "[.x]:d"}, {"w-1/2 2xl:a"},
			{"2xl:a é [content:'}'] e", "é e"},
		}},
		{"braces that aren't any", `.a::before { content: "}"; /* } .b { */ margin: 0 } .b::before { content: '{'; margin: 1px }
			/* .b { padding: 0 } */ .c { --x: {a: b; c: {d}}; margin: 0 } .d { background-image: url(data:image/svg+xml;utf8,<svg>{}</svg>); margin: 0 }
			.e { background-image: none } .f { margin: 1px }`, []list{
			{"a b", "b"}, {"b a", "a"}, {"d e"}, {"d e f", "e f"}, {"c f"},
		}},
		{"important", `.a { margin: 0 !important } .b { margin: 1px ! IMPORTANT } .c { MARGIN: 2px } .d { margin: 3px }`, []list{
			{"a b", "b"}, {"a c"}, {"c a"}, {"c d", "d"},
		}},
		{"supports", `.a { color: red; @supports (color: lab(0 0 0)) { color: lab(0 0 0) } } .b { color: blue }
			@supports (display: grid) { .supports\:c { color: red } .supports\:d { color: blue } }`, []list{
			{"a b", "b"}, {"b a", "a"}, {"supports:c b"}, {"b supports:c"}, {"supports:c supports:d", "supports:d"},
		}},
		{"prefixes", `.a { -webkit-user-select: none; -moz-user-select: none; user-select: none } .b { user-select: all }
			.c { display: -webkit-box; display: flex; -webkit-box-flex: 1; -ms-flex: 1; flex: 1 } .d { flex: 2; display: block }`, []list{
			{"a b", "b"}, {"b a", "a"}, {"c d", "d"}, {"d c", "c"},
		}},
		{"at-rules", `@charset "utf-8"; @import url("x.css;{"); @layer theme, base, utilities;
			@font-face { font-family: a; src: url(a.woff2) } @keyframes a { from { margin: 0 } 50.5% { margin: 1px } }
			@property --tw-x { syntax: "*"; inherits: false }
			@layer base { .a { margin: 0 } } @layer utilities { .b { margin: 1px } .c { margin: 2px } }
			@media print { @layer utilities { .print\:a { margin: 0 } } }`, []list{
			{"b c", "c"}, {"a b"}, {"b a"}, {"print:a b"},
		}},
		{"marks", `.group:hover .group-hover\:a { margin: 0 } .group:hover .group-hover\:b { margin: 1px }
			.peer:checked ~ .peer-checked\:a { margin: 0 } .dark .dark\:a { margin: 0 } .dark .dark\:b { margin: 1px }
			.c { margin: 2px }`, []list{
			{"group-hover:a group-hover:b", "group-hover:b"}, {"dark:a dark:b", "dark:b"}, {"peer-checked:a c"},
			{"group peer dark c"},
		}},
		{"several classes at once", `.a.b { margin: 0 } .a.c { margin: 1px } .d { margin: 2px } .x .d { margin: 3px } .x .e { margin: 4px }
			.y:not(.f, .g .h) { padding: 0 } .f { margin: 5px } .g:not(.x) { margin: 6px }`, []list{
			{"a b d"}, {"a d"}, {"d e"}, {"x e d", "x d"}, {"f a"}, {"f d", "d"}, {"g d"}, {"y f h"},
		}},
		{"with a byte order mark", "\ufeff.a{margin:0}.b{margin:1px}", []list{{"a b", "b"}, {"b a", "a"}}},
		{"other line ends", ".a {\r\n  margin: 0;\r\n}\r\n.b\r\n{\r\n  margin: 1px\r\n}\r\n", []list{{"a b", "b"}, {"b a", "a"}}},
		{"without its end", `.a { margin: 0 } .b { margin: 1px`, []list{{"a b", "b"}, {"b a", "a"}}},
		{"without the end of a string", `.a { content: "a" } .b { content: "b`, []list{{"a b", "b"}, {"b a", "a"}}},
		{"with mistakes", `.a { margin: 0; color } } .b { margin; margin: 1px; : 3px } { } @ { } . { margin: 0 } .c { margin: 2px }`, []list{
			{"a b", "b"}, {"b c", "c"}, {"c a", "a"},
		}},
	} {
		m := go4windmerge.New(tt.css)
		for _, l := range tt.lists {
			want := l[1]
			if want == "" {
				want = l[0]
			}
			if got := m.Merge(l[0]); got != want {
				t.Errorf("%s: %q became %q, want %q", tt.name, l[0], got, want)
			}
		}
	}
}
