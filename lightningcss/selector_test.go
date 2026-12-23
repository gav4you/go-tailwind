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
		{"universal attribute", "[*]{color:red}[svg|*]{color:red}.z{top:0}", ".z{top:0}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := safeRun(c.in); got != c.want {
				t.Errorf("\n in:   %s\n want: %s\n got:  %s", c.in, c.want, got)
			}
		})
	}
}
