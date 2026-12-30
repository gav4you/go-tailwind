package classfind

import (
	"slices"
	"strings"
	"testing"
)

func TestStyled(t *testing.T) {
	tests := []struct{ name, file, src, want string }{
		{"css", "a.css", ".btn, a.link:hover > .icon:not(.off) { color: red } #id { top: .5rem }", "btn link icon off"},
		{"escapes", "a.css", `.sm\:p-1\.5{} .\32xl\:w-1\/2{} .\32 xl\:flex{} .bg-\[\#fff\]{}`, "sm:p-1.5 2xl:w-1/2 2xl:flex bg-[#fff]"},
		{"an escaped &", "a.css", `.\[\&_p\]\:mt-4 p {} .a, .b { .\[\&\>li\]\:flex > &-c {} }`, "[&_p]:mt-4 a b [&>li]:flex a-c b-c"},
		{"in at-rules", "a.css", "@layer components { .btn { @apply p-2; } }\n@media (min-width: 1.5rem) { .wide { width: 1.5em } }", "btn wide"},
		{"comments and strings", "a.css", `/* .old {} */ .a::after { content: ".b { }" } .c{}`, "a c"},
		{"attributes", "a.css", `[class^="icon-"], [class*=" col-"], [class~=lead], :not([class~="not-prose"] *) {}`, "lead not-prose icon-* *col-*"},
		{"scss", "a.scss", "// .old {}\n.btn, .tag { &-primary { x: y } &__icon, &.on { .dot { x: y } } @media print { &--big { x: y } } }", "btn tag btn-primary tag-primary btn__icon on tag__icon dot btn--big tag--big"},
		{"scss names filled in", "a.scss", ".col-#{$n} { x: y } .g-#{$n} { x: y } .#{$name}-#{$n} { x: y } .m-#{$side}-auto { width: #{$w}; }", "col-* m-*-auto"},
		{"parts of names", "a.css", `[class^="a-"], [class*="_"], .b[class$=box] { x: y }`, "b *box"},
		{"less", "a.less", ".row-@{n} { .mixin(); .cell; }", "row-*"},
		{"sass", "a.sass", ".menu\n  .item\n    color: red", "menu item"},
		{"variants and scopes", "a.css", "@custom-variant dark (&:where(.dark, .dark *));\n@scope (.card) to (.content) { img { x: y } }\n@import url(a.css);", "dark card content"},
		{"built by Tailwind", "a.css", `/*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */ .a svg:not([class*='size-']) { x: y }`, "a"},
		{"no spaces", "a.css", `@import "a.css";.a{color:red;.b{x:y}}.c{}`, "a b c"},
		{"unfinished", "a.css", ".a { .b { .c", "a b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := Styled(tt.file, tt.src)
			if got := strings.Join(slices.Concat(s.Classes, s.Patterns, s.Parts), " "); got != tt.want {
				t.Errorf("Styled(%s)\n got %s\nwant %s", tt.src, got, tt.want)
			}
		})
	}
	got := Styled("a.css", `@import "./a.css"; @import url(b.css) screen; @use 'c'; .x{}`).Imports
	if strings.Join(got, " ") != "./a.css b.css c" {
		t.Errorf("imports: %q", got)
	}
}

func TestInlineStyles(t *testing.T) {
	got := InlineStyles("<style>.a{}</style><p class=\"b\"><style type=\"text/css\">\n.c { .d {} }\n</style>").Classes
	if strings.Join(got, " ") != "a c d" {
		t.Errorf("got %q", got)
	}
	for start, want := range map[string]int{"": 1, "/*! tailwindcss v3.4.19 | MIT License | https://tailwindcss.com*/": 0} {
		if got := InlineStyles("<style>" + start + "[class^=icon-]{}</style>").Parts; len(got) != want {
			t.Errorf("after %q: got %q", start, got)
		}
	}
}

func TestSelected(t *testing.T) {
	got := Selected("el.closest('.menu-item'); $(\"ul > li.on.big, #a .x\"); fetch(url).then(f)\nfind(`.row`) hx-target=\".list\"; f('', '.last')")
	if strings.Join(got, " ") != "menu-item on big x row list last" {
		t.Errorf("got %q", got)
	}
}
