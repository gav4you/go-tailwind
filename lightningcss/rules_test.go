// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import "testing"

// TestReplacedRules: a rule is dropped when a later one has the same selectors
// and properties. The expected output is npm lightningcss 1.33.0's (node
// reference/lcss-oracle.cjs).
func TestReplacedRules(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"the same selector and properties",
			".a{color:red;top:0}.b{top:0}.a{color:#00f;top:1px}",
			".b{top:0}.a{color:#00f;top:1px}"},
		{"in another order",
			".a{x:1;y:1}.b{top:0}.a{y:2;x:2}",
			".a{x:1;y:1}.b{top:0}.a{y:2;x:2}"},
		{"important or not",
			".a{color:red!important}.b{top:0}.a{color:#00f}",
			".b{top:0}.a{color:#00f}"},
		{"one property more",
			".a{color:red;top:0}.b{top:0}.a{color:#00f}",
			".a{color:red;top:0}.b{top:0}.a{color:#00f}"},

		// what prints the same is not the same
		{"a selector that prints the same, in between",
			".a:is(.b){color:red}.c{top:0}.a.b{color:#00f}.c{left:0}.a:is(.b){color:green}",
			".c{top:0}.a.b{color:#00f}.c{left:0}.a.b{color:green}"},
		{"other prefixes in between",
			".a{-webkit-hyphens:none;-moz-hyphens:none}.b{top:0}.a{hyphens:none}.b{left:0}.a{-webkit-hyphens:auto;-moz-hyphens:auto}",
			".b{top:0}.a{-webkit-hyphens:none;hyphens:none}.b{left:0}.a{-webkit-hyphens:auto;-moz-hyphens:auto}"},

		// A rule that became part of the one before it leaves its place to the
		// next one. Upstream takes that for the one to drop if it is alike.
		{"in the place of a rule that was alike",
			".a,.b{top:0}.a{color:red}.b{color:red}.a{color:#00f}",
			".a,.b{color:red;top:0}"},
		{"in the place of a rule that printed the same",
			".a{hyphens:none}:is(.a){-webkit-hyphens:none}:is(.a){hyphens:none}.a{-webkit-hyphens:none}",
			".a,.a{-webkit-hyphens:none;hyphens:none}.a{-webkit-hyphens:none}"},
		{"when that place is no longer there",
			".a{color:red;top:0}.a,.b{color:red}.a{top:0}.b{top:0}.a{top:0}",
			".a,.a,.b{color:red;top:0}.a{top:0}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := safeRun(c.in); got != c.want {
				t.Errorf("\n in:   %s\n want: %s\n got:  %s", c.in, c.want, got)
			}
		})
	}
}
