// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import "testing"

// TestValues: property values that few stylesheets have. The expected output is npm
// lightningcss 1.33.0's (node reference/lcss-oracle.cjs).
func TestValues(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		// clip-path
		{"inset, equal sides",
			".a{clip-path:inset(1px 2px 1px 2px)}",
			".a{clip-path:inset(1px 2px)}"},
		{"inset, rounded",
			".a{clip-path:inset(10% ROUND 5px 5px 5px 5px / 2px 3px)}",
			".a{clip-path:inset(10% round 5px/2px 3px)}"},
		{"inset, rounded by nothing",
			".a{clip-path:inset(0px round 0px)}",
			".a{clip-path:inset(0)}"},
		{"inset, no offset",
			".a{clip-path:inset(round 1px)}",
			".a{clip-path:inset(round 1px)}"},
		{"circle, defaults",
			".a{clip-path:circle(closest-side at center)}",
			".a{clip-path:circle()}"},
		{"circle, corner",
			".a{clip-path:circle(50% at right 0px bottom 0px)}",
			".a{clip-path:circle(50% at right 0 bottom 0)}"},
		{"ellipse, defaults",
			".a{clip-path:ellipse(closest-side closest-side at 50% 50%)}",
			".a{clip-path:ellipse()}"},
		{"ellipse, one default",
			".a{clip-path:ellipse(farthest-side closest-side at left)}",
			".a{clip-path:ellipse(farthest-side closest-side at 0)}"},
		{"ellipse, one radius",
			".a{clip-path:ellipse(10px)}",
			".a{clip-path:ellipse(10px)}"},
		{"polygon",
			".a{clip-path:polygon(nonzero, 0px 0px, 100% 0px, calc(50% + 0px) 100%)}",
			".a{clip-path:polygon(0 0,100% 0,50% 100%)}"},
		{"polygon, evenodd",
			".a{clip-path:polygon(evenodd, 0 0, 1px 1px)}",
			".a{clip-path:polygon(evenodd,0 0,1px 1px)}"},
		{"shape and box",
			".a{clip-path:fill-box circle()}.b{clip-path:circle() border-box}",
			".a{clip-path:circle() fill-box}.b{clip-path:circle()}"},
		{"box alone",
			".a{clip-path:view-box}",
			".a{clip-path:view-box}"},
		{"clip-path, reference",
			`.a{clip-path:url("#clip")}`,
			".a{clip-path:url(#clip)}"},
		{"shape that is copied",
			`.a{clip-path:path("M0 0")}`,
			`.a{clip-path:path("M0 0")}`},

		// image-set()
		{"image-set, strings",
			`.a{background-image:image-set("a.png", "b.png" 2dppx)}`,
			`.a{background-image:-webkit-image-set(url(a.png) 1x,url(b.png) 2x);background-image:image-set("a.png" 1x,"b.png" 2x)}`},
		{"image-set, type",
			`.a{background-image:image-set("a.avif" type("image/avif") 1x, url(a.png) 96dpi)}`,
			`.a{background-image:-webkit-image-set(url(a.avif) 1x type("image/avif"),url(a.png) 96dpi);background-image:image-set("a.avif" 1x type("image/avif"),"a.png" 96dpi)}`},
		{"image-set, gradient",
			".a{background-image:image-set(linear-gradient(red, lab(50% 20 30)) 1x)}",
			".a{background-image:-webkit-image-set(linear-gradient(red,lab(50% 20 30)) 1x);background-image:image-set(linear-gradient(red,lab(50% 20 30)) 1x)}"},
		{"image-set, prefixed",
			`.a{background-image:-webkit-image-set(url(a.png) 1x, "b.png" 2x)}`,
			".a{background-image:-webkit-image-set(url(a.png) 1x,url(b.png) 2x)}"},
		{"image-set, other prefix",
			".a{background-image:-moz-image-set(url(a.png) 1x)}",
			".a{background-image:-moz-image-set(url(a.png) 1x)}"},
		{"image-set, mask",
			`.a{mask-image:image-set("a.png" 1x)}`,
			`.a{-webkit-mask-image:-webkit-image-set(url(a.png) 1x);-webkit-mask-image:image-set("a.png" 1x);mask-image:image-set("a.png" 1x)}`},
		{"image-set, border-image",
			`.a{border-image:image-set("a.png" 1x) 1}`,
			`.a{border-image:-webkit-image-set(url(a.png) 1x) 1;border-image:image-set("a.png" 1x) 1}`},
		{"image-set, list-style",
			`.a{list-style:image-set("a.png" 1x) inside}`,
			`.a{list-style:inside -webkit-image-set(url(a.png) 1x);list-style:inside image-set("a.png" 1x)}`},

		// -webkit-gradient()
		{"old gradient, linear",
			".a{background:-webkit-gradient(linear, left top, right bottom, from(red), color-stop(50%, #00ff00), color-stop(1, blue))}",
			".a{background:-webkit-gradient(linear,0 0,100% 100%,from(red),color-stop(.5,#0f0),to(#00f))}"},
		{"old gradient, radial",
			".a{background:-webkit-gradient(radial, center center, 0, 50% 50%, 20.50, color-stop(0%, red), to(blue))}",
			".a{background:-webkit-gradient(radial,50% 50%,0,50% 50%,20.5,from(red),to(#00f))}"},
		{"old gradient, numbers",
			".a{background:-webkit-gradient(linear, 0 0, 0% 100, from(red), to(blue))}",
			".a{background:-webkit-gradient(linear,0 0,0 100,from(red),to(#00f))}"},
		{"old gradient, new colour",
			".a{background:-webkit-gradient(linear, left top, left bottom, from(oklch(50% .1 20)), to(blue))}",
			".a{background:-webkit-gradient(linear,0 0,0 100%,from(oklch(50% .1 20)),to(#00f))}"},
		{"old gradient, no such side",
			".a{background:-webkit-gradient(linear, top left, 0 0, from(red))}",
			".a{background:-webkit-gradient(linear, top left, 0 0, from(red))}"},

		// lists
		{"symbols, default system",
			`.a{list-style-type:symbols(symbolic "○" '●')}`,
			`.a{list-style-type:symbols("○" "●")}`},
		{"symbols, system and image",
			`.a{list-style-type:SYMBOLS(Cyclic url("a.png") "b")}`,
			`.a{list-style-type:symbols(cyclic url(a.png) "b")}`},
		{"symbols in list-style",
			`.a{list-style:symbols("*") inside none}`,
			`.a{list-style:inside symbols("*")}`},

		// animation
		{"scroll, defaults",
			".a{animation-timeline:scroll(nearest block), scroll( root  inline )}",
			".a{animation-timeline:scroll(),scroll(root inline)}"},
		{"view, defaults",
			".a{animation-timeline:view(block auto auto), view(1px 1px x)}",
			".a{animation-timeline:view(),view(x 1px)}"},
		{"timeline in animation",
			".a{animation:spin 1s scroll(self)}",
			".a{animation:1s spin;animation-timeline:scroll(self)}"},
		{"timeline that is not one",
			".a{animation:spin 1s scroll(x y)}",
			".a{animation:spin 1s scroll(x y)}"},
		{"quoted name",
			`.a{animation:"spin" 1s var(--ease)}.b{animation-name:"spin", "none"}`,
			`.a{animation:spin 1s var(--ease)}.b{animation-name:spin,"none"}`},

		// a prefixed shorthand takes the values of the longhands along
		{"prefixed animation-name",
			".a{-webkit-animation-name:x;animation:x 1s}",
			".a{animation:1s x;-webkit-animation-name:}"},
		{"prefixed mask",
			".a{-webkit-mask:none;mask-image:none}",
			".a{-webkit-mask:none;mask-image:}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := safeRun(c.in); got != c.want {
				t.Errorf("\n in:   %s\n want: %s\n got:  %s", c.in, c.want, got)
			}
		})
	}
}

// TestAreasWithoutRow: a browser leaves out areas that have no row, and only them. So
// nothing may be written together with them. Upstream crashes.
func TestAreasWithoutRow(t *testing.T) {
	for _, css := range []string{
		".a{grid-template-rows:auto 1fr;grid-template-columns:1fr;grid-template-areas:}",
		".a{grid-template-rows:auto 1fr;grid-template-columns:1fr;grid-template-areas:;grid-auto-rows:auto;grid-auto-columns:auto;grid-auto-flow:row}",
	} {
		if got, err := Optimize(css, true, Browsers{}); got != css || err != nil {
			t.Errorf("got  %s %v\nwant %s", got, err, css)
		}
	}
}

// TestNames: when two names are the same. The expected output is npm
// lightningcss 1.33.0's.
func TestNames(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		// Some names are read as CSS once more, so an escaped space at the end of one
		// does not count.
		{"system colour",
			`a{color:canvas\ }`,
			"a{color:canvas}"},
		{"named colour",
			`a{color:red\ }`,
			`a{color:red\ }`},
		{"generic font family",
			`a{font-family:"serif ","/**/serif",serif}`,
			`a{font-family:"serif ","/**/serif",serif}`},
		{"keyword as an animation name",
			`a{animation:"alternate " 1s,paused\  2s}`,
			`a{animation:1s normal alternate\ ,2s running paused\ }`},
		{"page margin box",
			`@page{@top-left\ {margin:0}}`,
			"@page{@top-left{margin:0}}"},
		{"font feature",
			`@font-feature-values x{@styleset\ {a:1}}`,
			"@font-feature-values x{@styleset{a:1}}"},
		{"media feature",
			`@media (min-\ width:1px) and (wid\\74h:1px){a{top:0}}`,
			"@media (min-width:1px) and (width:1px){a{top:0}}"},
		{"container feature",
			`@container (\/\*\*\/width>1px){a{top:0}}`,
			"@container not (max-width:1px){a{top:0}}"},
		// Only ASCII letters have another case: the Kelvin sign is not a k.
		{"Kelvin sign in a keyword",
			`a{color:blac\212a ;display:bloc\212a }`,
			"a{color:blacK;display:blocK}"},
		{"Kelvin sign in a pseudo-class",
			`a:lin\212a {top:0}`,
			"a:linK{top:0}"},
		{"Kelvin sign in an at-rule",
			`@\212a eyframes x{to{top:0}}`,
			"@Keyframes x{to{top:0}}"},
		{"dotted capital I in a property",
			`a{d\130splay:none;color:red}`,
			"a{dİsplay:none;color:red}"},
		// The names of env() that browsers know are keywords.
		{"env() of the browser",
			"a{padding:env(SAFE-area-inset-TOP) env(Foo)}",
			"a{padding:env(safe-area-inset-top) env(Foo)}"},
		{"env() in a query",
			"@media (min-width:env(SAFE-area-inset-TOP)){a{top:0}}",
			"@media (min-width:env(safe-area-inset-top)){a{top:0}}"},
		{"env() of a reserved name",
			"a{padding:env(inherit);top:0}",
			"a{top:0}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := safeRun(c.in); got != c.want {
				t.Errorf("\n in:   %s\n want: %s\n got:  %s", c.in, c.want, got)
			}
		})
	}
}
