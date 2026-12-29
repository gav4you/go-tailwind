package look

import (
	"slices"
	"strings"
	"testing"
)

// classes reads class names, each of which can have its plain name after a |.
func classes(text string) (all []Class) {
	for _, word := range strings.Fields(text) {
		name, plain, ok := strings.Cut(word, "|")
		if !ok {
			plain = name
		}
		all = append(all, Class{name, plain})
	}
	return all
}

// describe lists differences as "property: old (class) -> new (class)".
func describe(all []Difference) (lines []string) {
	for _, d := range all {
		lines = append(lines, d.Property+": "+d.Old.Text+" ("+d.Old.By+") -> "+d.New.Text+" ("+d.New.By+")")
	}
	return lines
}

// Both stylesheets say the same, each in the way of its version of Tailwind.
func TestSameLook(t *testing.T) {
	for _, c := range []struct{ name, old, new, classes string }{
		{"logical properties and sums", `.px-4{padding-left:1rem;padding-right:1rem}`, `:root{--spacing:.25rem}.px-4{padding-inline:calc(var(--spacing) * 4)}`, "px-4"},
		{"colors", `.a{--tw-bg-opacity:1;background-color:rgb(255 0 0 / var(--tw-bg-opacity, 1))}`, `@layer theme{:root{--color-a:#f00}}@layer utilities{.a{background-color:var(--color-a)}}`, "a"},
		{"a color with an opacity", `.a{color:rgb(255 0 0 / 0.5)}`, `.a{color:#ff000080;@supports (color: color-mix(in lab, red, red)){color:color-mix(in oklab, #f00 50%, transparent)}}`, "a"},
		{"a color that nobody knows", `.a{color:hsl(var(--x) / 0.5)}`, `.a{color:color-mix(in oklab, hsl(var(--x)) 50%, transparent)}`, "a"},
		{"a color with all of its opacity", `.a{color:var(--x)}`, `.a{color:color-mix(in srgb, var(--x) calc(1 * 100%), transparent)}`, "a"},
		{
			"shadows", `*{--tw-ring-offset-shadow:0 0 #0000;--tw-ring-shadow:0 0 #0000}.s{--tw-shadow:0 1px 2px 0 rgb(0 0 0 / 0.05);box-shadow:var(--tw-ring-offset-shadow, 0 0 #0000), var(--tw-ring-shadow, 0 0 #0000), var(--tw-shadow)}`,
			`@property --tw-inset-shadow{syntax:"*";inherits:false;initial-value:0 0 #0000}.s{--tw-shadow:0 1px 2px 0 var(--tw-shadow-color, rgb(0 0 0 / 0.05));box-shadow:var(--tw-inset-shadow), var(--tw-shadow)}`, "s",
		},
		{"transforms", `.a{--tw-translate-x:50%;transform:translate(var(--tw-translate-x), 0) rotate(0) skewX(0) scaleX(1) scaleY(1)}`, `.a{--tw-translate-x:calc(1/2 * 100%);translate:var(--tw-translate-x) 0}`, "a"},
		{"scale", `.a{transform:translate(0,0) scaleX(.5) scaleY(.5)}`, `.a{scale:50% 50%}`, "a"},
		{
			"a gradient", `.g{background-image:linear-gradient(to right, var(--tw-gradient-stops))}.from{--tw-gradient-from:#f00 0%;--tw-gradient-stops:var(--tw-gradient-from), #00f 100%}`,
			`.g{--tw-gradient-position:to right in srgb;background-image:linear-gradient(var(--tw-gradient-stops))}.from{--tw-gradient-from:#f00;--tw-gradient-stops:var(--tw-gradient-position), var(--tw-gradient-from) 0%, #00f 100%}`, "g from",
		},
		{"a line that is no CSS", `.a{color:red}`, ".a {\n  aria-label^=\"a: b\";\n  color: red;\n}", "a"},
		{"a color with an opacity in a shadow", `.a{box-shadow:0 1px 2px 0 rgb(var(--ink) / 0.3), 0 0 0 2px rgb(var(--ink) / 1)}`, `.a{box-shadow:0 1px 2px 0 color-mix(in oklab, rgb(var(--ink)) 30%, transparent), 0 0 0 2px rgb(var(--ink))}`, "a"},
		{"a gradient to nothing", `.a{background-image:linear-gradient(to left, rgb(var(--ink)), rgb(var(--ink) / 0))}`, `.a{background-image:linear-gradient(to left, rgb(var(--ink)), transparent)}`, "a"},
		{"gradients in a list", `.a{background:url(a.png), linear-gradient(45deg, red, blue) no-repeat}`, `.a{background:url(a.png), linear-gradient(45deg in srgb, #f00 0%, #00f 100%) no-repeat}`, "a"},
		{"a gradient that can't be seen", `.a{color:red}`, `.a{color:red;background-image:linear-gradient(to right, transparent, transparent)}`, "a"},
		{"space between, on the other side", `.s > :not([hidden]) ~ :not([hidden]){--tw-space-y-reverse:0;margin-top:calc(1rem * calc(1 - var(--tw-space-y-reverse)));margin-bottom:calc(1rem * var(--tw-space-y-reverse))}`, `.s{:where(& > :not(:last-child)){--tw-space-y-reverse:0;margin-block-start:calc(1rem * var(--tw-space-y-reverse));margin-block-end:calc(1rem * calc(1 - var(--tw-space-y-reverse)))}}`, "s"},
		{"the same in a rule for elements", `.m h1 > :not([hidden]) ~ :not([hidden]){margin-top:1rem;margin-bottom:0}`, `.m{& h1{:where(& > :not(:last-child)){margin-block-start:0;margin-block-end:1rem}}}`, "m"},
		{"the same in a rule for two classes", `.m .n > :not([hidden]) ~ :not([hidden]){margin-top:1rem;margin-bottom:0}`, `.m{& .n{:where(& > :not(:last-child)){margin-block-start:0;margin-block-end:1rem}}}`, ""},
		{"dark mode", `.dark\:a:is(.dark *){color:red}`, `.dark\:a{&:is(.dark *){color:red}}`, "dark:a"},
		{"group", `.group:hover .group-hover\:a{color:red}`, `.group-hover\:a{&:is(:where(.group):hover *){color:red}}`, "group-hover:a"},
		{"peer", `.peer:checked ~ .peer-checked\:a{color:red}`, `.peer-checked\:a{&:is(:where(.peer):checked ~ *){color:red}}`, "peer-checked:a"},
		{"another order of states", `.a:hover:focus{color:red}[type="date"]:focus:is(.dark *){color:red}`, `.a{&:focus{&:hover{color:red}}}:is(.dark *)[type="date"]:focus{color:red}`, "a"},
		{"an element with a class", `div.a{color:red}`, `.a{&div{color:red}}`, "a"},
		{"a group and a peer", `.peer:checked ~ .group .peer-x\:a{color:red}`, `.peer-x\:a{&:is(:where(.peer):checked ~ .group *){color:red}}`, "peer-x:a"},
		{"two states of a peer", `.peer[data-a="b"][data-c="d"] ~ .peer-x\:a{color:red}`, `.peer-x\:a{&:is(:where(.peer)[data-a="b"] ~ *){&:is(:where(.peer)[data-c="d"] ~ *){color:red}}}`, "peer-x:a"},
		{"two states of a peer in one another", `.peer[data-a="b"][data-c="d"] ~ .peer-x\:a{color:red}`, `:is(:where(.peer)[data-c="d"] ~ :is(:where(.peer)[data-a="b"] ~ .peer-x\:a)){color:red}`, "peer-x:a"},
		{"several elements in dark mode", `[type="date"]:focus:is(.dark *), select:focus:is(.dark *){color:red}`, `[type="date"], select{&:is(.dark *){&:focus{color:red}}}`, "dark"},
		{"between two widths", `@media (min-width: 1rem) and (max-width: 2rem){.a{color:red}}`, `.a{@media (2rem >= width >= 1rem){color:red}}`, "a"},
		{"right to left", `.a:is([dir="rtl"], [dir="rtl"] *){color:red}`, `.a{&:where(:dir(rtl), [dir="rtl"], [dir="rtl"] *){color:red}}`, "a"},
		{"any element", `.a *::selection{color:red}`, `.a ::selection{color:red}`, "a"},
		{"dark mode of something in it", `.dark\:a :is(:where(p)):is(.dark *){color:red}`, `.dark\:a{&:is(.dark *){& :is(:where(p)){color:red}}}`, "dark:a"},
		{"a width in another order", `@media (max-width: 768px){.a{color:red}}@media (min-width: 9px){.b{color:red}}`, `@media (768px >= width){.a{color:red}}@media (9px<=width){.b{color:red}}`, "a b"},
		{"widths", `@media (min-width: 768px){.md\:a{color:red}}`, `@media (width >= 48rem){.md\:a{color:red}}`, "md:a"},
		{"a width that only one of them names", `.c{width:100%}@media (min-width: 640px){.c{max-width:640px}}@media (min-width: 768px){.c{max-width:640px}}`, `.c{width:100%}@media (width >= 40rem){.c{max-width:40rem}}`, "c"},
		{"layers", `:root .a, .a{color:blue}.b{color:red !important}`, `@layer base, utilities;@layer utilities{.b{color:red}}@layer base{:root .a, .a{color:blue}}`, "a b"},
		{"important", `.a{color:red !important}.b{color:blue}`, `@layer utilities{.a{color:red !important}}.b{color:blue}`, "a b"},
		{"an outline that is none", `.a{outline:2px solid transparent;outline-offset:2px}`, `.a{outline-style:none;@media (forced-colors: active){outline:2px solid transparent;outline-offset:2px}}`, "a"},
		{"clipped", `.sr{clip:rect(0, 0, 0, 0)}`, `.sr{clip-path:inset(50%)}`, "sr"},
		{"a shadow that a state takes a part of from the element", `.a{box-shadow:none}.a:focus{box-shadow:0 0 0 1px red, 0 0 #0000}`, `.a{--tw-s:0 0 #0000;box-shadow:none;&:focus{box-shadow:0 0 0 1px red, var(--tw-s)}}`, "a"},
		{"filters", `.a{--tw-blur:blur(8px);filter:var(--tw-blur) var(--tw-brightness)}*{--tw-brightness: }`, `.a{--tw-blur:blur(8px);filter:var(--tw-blur,) var(--tw-brightness,)}`, "a"},
		{"a shadow of nothing", `.a{filter:drop-shadow(0 0 #0000)}`, `.a{color:inherit;color:inherit}.a{--tw-x:1}`, "b"},
		{"vendor prefixes", `.a{-webkit-user-select:none;user-select:none}`, `.a{-webkit-user-select:none;user-select:none}`, "a"},
		{"a border with a color for each side", `.a{border-color:red}`, `.a{border-top-color:red;border-right-color:red;border-bottom-color:red;border-left-color:red}`, "a"},
		{"corners", `.a{border-top-left-radius:4px;border-top-right-radius:4px}`, `.a{border-start-start-radius:4px;border-start-end-radius:4px}`, "a"},
		{"the sides of a box", `.a{margin:1px 2px;padding-inline:1px 2px;padding-block:3px;inset:0;border-block-width:1px}`, `.a{margin-block:1px;margin-inline:2px;padding-left:1px;padding-right:2px;padding-top:3px;padding-bottom:3px;top:0;right:0;bottom:0;left:0;border-top-width:1px;border-bottom-width:1px}`, "a"},
		{"gaps, overflows and breaks", `.a{gap:1px 2px;overflow:hidden;word-wrap:break-word}`, `.a{row-gap:1px;column-gap:2px;overflow-x:hidden;overflow-y:hidden;overflow-wrap:break-word}`, "a"},
		{"what a transition is for", `.a{transition-property:color, transform, transform}`, `.a{transition-property:transform, translate, scale, rotate, color, --tw-gradient-from}`, "a"},
		{"filters in percent", `.a{filter:brightness(0.5) grayscale(100%)}`, `.a{filter:brightness(50%) grayscale(100%)}`, "a"},
		{"a row or a grid", `.a{justify-items:flex-start}`, `.a{justify-items:start}`, "a"},
		{"transforms in three directions", `.a{transform:translate3d(1px, 2px, 0) rotate(45deg) skewX(3deg) scale(2)}`, `.a{translate:1px 2px;rotate:45deg;scale:2;transform:skewX(3deg)}`, "a"},
		{"a window that is less wide", `@media not all and (min-width: 768px){.a{color:red}}`, `.a{@media (width < 48rem){color:red}}`, "a"},
		{"pixels and rem", `.a{max-width:1024px}`, `.a{max-width:64rem}`, "a"},
		{"a variable that names itself", `.a{color:var(--c, red)}.dark{--c:blue}`, `@layer theme{:root{--c:var(--c, red)}}.a{color:var(--c, red)}.dark{--c:blue}`, "a"},
		{"a variable that the project has too", `.a{color:var(--c)}:root{--c:red}`, `@layer theme{:root{--c:blue}}@layer utilities{.a{color:var(--c)}}:root{--c:red}`, "a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			old, now := New(c.old), New(c.new)
			if got := describe(Compare(old.Of(classes(c.classes)...), now.Of(classes(c.classes)...))); len(got) > 0 {
				t.Errorf("%s", strings.Join(got, "\n"))
			}
			for _, where := range old.Rules() {
				if got := describe(Compare(old.Rule(where), now.Rule(where))); len(got) > 0 {
					t.Errorf("%s: %s", where, strings.Join(got, "\n"))
				}
			}
		})
	}
}

func TestOtherLook(t *testing.T) {
	for _, c := range []struct {
		name, old, new, classes string
		want                    []string
	}{
		{"a value", `.a{color:red}`, `.a{color:blue}`, "a", []string{"color: red (a) -> #00f (a)"}},
		{"nothing before", ``, `.a{width:1rem}`, "a", []string{"width:  () -> 1rem (a)"}},
		{"nothing now", `.a{width:1rem}`, ``, "a", []string{"width: 1rem (a) ->  ()"}},
		{"another class wins", `.a{color:red}.b{color:blue}`, `.b{color:blue}.a{color:red}`, "a b", []string{"color: #00f (b) -> red (a)"}},
		{"a state", `.a:hover{color:red}`, `@media (hover: hover){.a:hover{color:red}}`, "a", []string{"&:hover | color: red (a) ->  ()", "@media (hover: hover) | &:hover | color:  () -> red (a)"}},
		{"an opacity", `.a{color:#ff000080}`, `.a{color:#ff0000}`, "a", []string{"color: #ff000080 (a) -> red (a)"}},
		{"a transform", `.a{transform:translateX(1px) rotate(3deg)}`, `.a{translate:1px 0}`, "a", []string{"rotate: 3deg (a) ->  ()"}},
		{"from a width on", `@media (min-width: 640px){.a{max-width:1px}}@media (min-width: 768px){.a{max-width:2px}}`, `@media (min-width: 640px){.a{max-width:1px}}`, "a", []string{"@media (width >= 768px) | max-width: 2px (a) -> 1px (a)"}},
		{"a class with variants", `.a{color:red}.md\:a{color:red}`, `.a{color:blue}.md\:a{color:blue}`, "md:a|a", []string{"color: red (md:a) -> #00f (md:a)"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := describe(Compare(New(c.old).Of(classes(c.classes)...), New(c.new).Of(classes(c.classes)...)))
			if !slices.Equal(got, c.want) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

func TestSheet(t *testing.T) {
	s := New(`:root{--a:1px}.a{color:red}.v{--tw-x:1}.w{--tw-x:1;color:red}.a .b{color:red}h1{width:var(--a)}`)
	if !s.Has("a") || s.Has("b") || s.Has("c") {
		t.Error("Has")
	}
	if got := s.Sets("v"); !slices.Equal(got, []string{"--tw-x"}) {
		t.Error(got)
	}
	if got := s.Sets("w"); got != nil {
		t.Error(got)
	}
	if got := s.Rules(); !slices.Equal(got, []string{".a .b", ":root", "h1"}) {
		t.Error(got)
	}
	if got := s.Rule("h1")["width"].Text; got != "1px" {
		t.Error(got)
	}
	if !IsSame(" 1px  2px", "1px 2px") || IsSame("1px", "2px") {
		t.Error("IsSame")
	}
}
