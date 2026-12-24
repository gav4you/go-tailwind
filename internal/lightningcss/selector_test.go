// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import "testing"

// The expected output in this file is npm lightningcss 1.33.0's
// (node reference/lcss-oracle.cjs).

// TestNestingSelector: & anywhere in a compound selector, not only first.
func TestNestingSelector(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"after a class", ".p{.dark&{color:red}}", ".dark.p{color:red}"},
		{"twice", ".p{&&{color:red}}", ".p.p{color:red}"},
		{"before a pseudo-class", ".p{a&:hover,.b{color:red}}", "a.p:hover,.p .b{color:red}"},
		{"list of parents", ".p .q,#r{.a&{color:red}}", ".a:is(.p .q,#r){color:red}"},
		{"type parent", "p{.a&{color:red}}", ".a:is(p){color:red}"},
		{"in :not()", ".p{&:not(.a&){color:red}}", ".p:not(.a.p){color:red}"},
		{"in :is()", ".p{:is(.a&){color:red}}", ".a.p{color:red}"},
		{"top level", ".a&{color:red}", ".a:scope{color:red}"},

		// An & in an invalid part of :is() still stands for the parent, one
		// after "of" does not.
		{"invalid in :is()", ".p{:is(.a,&::before){color:red}}", ".a{color:red}"},
		{"in :nth-child()", ".p{:nth-child(2n of &){color:red}}", ".p :nth-child(2n of .p){color:red}"},
		{"invalid in :nth-child()", ".p{:nth-child(2n of .a,::before){color:red}}", ".p :nth-child(2n of .a){color:red}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := safeRun(c.in); got != c.want {
				t.Errorf("\n in:   %s\n want: %s\n got:  %s", c.in, c.want, got)
			}
		})
	}
}

// TestSelectorNamespaces: names with a namespace prefix.
func TestSelectorNamespaces(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"types", "svg|a,*|b,|c,*|*,svg|*{color:red}", "svg|a,*|b,|c,*|*,svg|*{color:red}"},
		{"in :not() and :is()", ".a:not(svg|b):is(*|c,|d){color:red}", ".a:not(svg|b):is(*|c,|d){color:red}"},
		{"attributes",
			`[xlink|href],[*|href=x i],[|href=x],[s\:x|href]{color:red}`,
			`[xlink|href],[*|href="x" i],[href=x],[s\:x|href]{color:red}`},
		{"attribute with capitals", `[HREF=x],[href="x"]{color:red}`, `[HREF="x"],[href=x]{color:red}`},
		{"nested", ".p{&svg|a{color:red}&*|*{top:0}|a&{left:0}}", "svg|a.p{color:red}*|*.p{top:0}|a.p{left:0}"},
		{"parent", "svg|a{.b &{color:red}}", ".b :is(svg|a){color:red}"},

		{"no name", "svg|{color:red}.z{top:0}", ".z{top:0}"},
		{"no name after &", ".p{&|{color:red}.a:is(&svg|)>&*|{top:0}|{left:0}& |{left:0}}", ".p{color:red}.a.p>.p{top:0}"},
		{"universal attribute", "[*]{color:red}[svg|*]{color:red}.z{top:0}", ".z{top:0}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := safeRun(c.in); got != c.want {
				t.Errorf("\n in:   %s\n want: %s\n got:  %s", c.in, c.want, got)
			}
		})
	}
}

// TestPseudos: pseudo-classes and pseudo-elements with arguments.
func TestPseudos(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		// ::part() takes names, and some pseudo-classes can follow it.
		{"parts",
			"a::part( x  y ):hover::before,::PART(x):first-child{color:red}",
			"a::part(x y):hover:before{color:red}::part(x):first-child{color:red}"},
		{"part after a part",
			"a::part(x)::part(y){color:red}b{top:0}",
			"b{top:0}"},
		{"something after a part",
			"a::part(x) b{color:red}a::part(x).c{color:red}b{top:0}",
			"b{top:0}"},
		{"part of any element",
			"*::part(x),*::before{color:red}",
			"*::part(x),:before{color:red}"},
		{"part with a list",
			"a::part(x,y){color:red}b{top:0}",
			"b{top:0}"},
		{"rules with parts",
			".a::part(x){color:red}.b::part(y){color:red}",
			".a::part(x),.b::part(y){color:red}"},
		{"part in :is() and :has()",
			".a:is(b,::part(x)){color:red}.a:has(::part(x)){top:0}",
			".a:is(b){color:red}.a:has(::part(x)){top:0}"},
		// ::slotted() takes one compound selector.
		{"slotted",
			"::slotted( a.b ),::Slotted(*)::before{color:red}",
			"::slotted(a.b),::slotted(*):before{color:red}"},
		{"slotted with a combinator",
			"::slotted(a b){color:red}b{top:0}",
			"b{top:0}"},
		{"slotted with a pseudo-element",
			"::slotted(a::before){color:red}b{top:0}",
			"b{top:0}"},
		{"pseudo-elements after slotted",
			"::slotted(a)::marker{color:red}::slotted(a)::selection{top:0}::slotted(a):hover{top:0}",
			"::slotted(a)::marker{color:red}"},
		{"slotted of any element",
			"*::slotted(a){color:red}slot::slotted(a){top:0}",
			"::slotted(a){color:red}slot::slotted(a){top:0}"},
		{"slotted parent",
			".a{&::slotted(&){color:red}::slotted(b){top:0}}",
			".a::slotted(.a){color:red}.a ::slotted(b){top:0}"},
		{"rules with slotted",
			".a::slotted(x){color:red}.b::slotted(x){color:red}",
			".a::slotted(x),.b::slotted(x){color:red}"},
		{":host() takes one compound selector",
			":host( .a.b ):hover{color:red}:host(.a .b){top:0}:host(::before){top:0}",
			":host(.a.b):hover{color:red}"},
		{":host() after a pseudo-element",
			"::before:host(.a){color:red}b{top:0}",
			"b{top:0}"},
		{":host() with a parent",
			".a{:host(&) b{color:red}}",
			":host(.a) b{color:red}"},
		{"cues",
			`::cue(v[voice="active"]),::cue-region(:past){color:red}::cue{top:0}`,
			"::cue(v[voice=active]){color:red}::cue-region(:past){color:red}::cue{top:0}"},
		{"cue with a list",
			"::cue(a,b){color:red}b{top:0}",
			"b{top:0}"},
		{"highlights",
			"::highlight(x){color:red}::highlight(x y){top:0}::HIGHLIGHT(Foo){left:0}",
			"::highlight(x){color:red}::highlight(Foo){left:0}"},
		{"highlight with a reserved name",
			"::highlight(default){color:red}b{top:0}",
			"b{top:0}"},
		{"pickers",
			"::picker(select),::picker-icon{color:red}",
			"::picker(select){color:red}::picker-icon{color:red}"},
		{"view transitions",
			"::view-transition-old(*):only-child,::view-transition-new( a.b.c ){color:red}",
			"::view-transition-old(*):only-child{color:red}::view-transition-new(a.b.c){color:red}"},
		{"view transition with only classes",
			"::view-transition-group(.x){color:red}::view-transition-group(){top:0}",
			"::view-transition-group(.x){color:red}"},
		{"view transition with one more token",
			"::view-transition-group(a,){color:red}::view-transition-group(a b){color:red}::view-transition-group(a b c){top:0}",
			"::view-transition-group(a){color:red}"},
		{":only-child after other pseudo-elements",
			"::before:only-child{color:red}b{top:0}",
			"b{top:0}"},
		{"names of view transitions",
			":root:active-view-transition-type(slide-in, Reverse){color:red}:active-view-transition{top:0}",
			":root:active-view-transition-type(slide-in,Reverse){color:red}:active-view-transition{top:0}"},
		{"states",
			":state( Foo ):hover{color:red}:state(a b){top:0}",
			":state(Foo):hover{color:red}"},
		{"state with a reserved name",
			":state(inherit){color:red}b{top:0}",
			"b{top:0}"},
		{"languages",
			`:lang(en , "fr-CA"){color:red}`,
			":is(:lang(en),:lang(fr-CA)){color:red}"},
		// Pseudos that lightningcss does not know keep their arguments.
		{"unknown functions",
			`:foo(a/**/  b  "c",.5){color:red}::Foo( a/**/  1.0 ){color:red}`,
			`:foo(a b "c",0.5){color:red}::Foo( a 1.0 ){color:red}`},
		{"unknown functions in a list",
			":foo(a),.b{color:red}::foo(a),.b{top:0}",
			":is(:foo(a),.b){color:red}.b{top:0}::foo(a){top:0}"},
		{"known pseudos without arguments",
			":state{color:red}::part{color:red}::slotted{color:red}::highlight{top:0}",
			":state{color:red}::part{color:red}::slotted{color:red}::highlight{top:0}"},
		// Rules join only if all browsers know their pseudos.
		{"states do not join",
			".a:state(x){color:red}.b{color:red}",
			".a:state(x){color:red}.b{color:red}"},
		{"parts join",
			".a::part(x){color:red}.b{color:red}",
			".a::part(x),.b{color:red}"},
		{"slotted elements join",
			".a::slotted(x){color:red}.b{color:red}",
			".a::slotted(x),.b{color:red}"},
		{"highlights do not join",
			".a::highlight(x){color:red}.b{color:red}",
			".a::highlight(x){color:red}.b{color:red}"},
		{"same selector twice",
			".a::part(x){color:red}.a::part( x ){top:0}::cue(b){color:red}::cue( b ){top:0}",
			".a::part(x){color:red;top:0}::cue(b){color:red}::cue(b){top:0}"},
		{"same names in another order",
			".a::part(x y){color:red}.a::part(y x){top:0}",
			".a::part(x y){color:red}.a::part(y x){top:0}"},
		// Specificity decides whether :is() can go.
		{"parts in a parent",
			".a::part(x),#b{& c{color:red}}",
			":is(.a::part(x),#b) c{color:red}"},
		{"slotted in a parent",
			".a,.b{&::slotted(c){color:red}c::part(x) &{top:0}}",
			":is(.a,.b)::slotted(c){color:red}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := safeRun(c.in); got != c.want {
				t.Errorf("\n in:   %s\n want: %s\n got:  %s", c.in, c.want, got)
			}
		})
	}
}
