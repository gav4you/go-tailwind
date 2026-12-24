// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import "testing"

// TestFoundAtRandom: what random stylesheets found (see reference/fuzz). The
// expected output is npm lightningcss 1.33.0's (node reference/lcss-oracle.cjs).
func TestFoundAtRandom(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"gap in rules that join when they are no longer nested",
			".a{&:hover{gap:1px 2px}&:hover{color:red}}",
			".a:hover{color:red;gap:1px 2px}"},
		{"quoted names of animations beside a variable",
			`a{animation:var(--x) "foo",1s 'b c',var(--y) "none"}`,
			`a{animation:var(--x) foo,1s b\ c,var(--y) "none"}`},
		{"a colour in a custom property is not the word for it",
			".a{--c:red}.b{--c:rgb(255 0 0 / 1)}.c{--c:#f00}",
			".a{--c:red}.b,.c{--c:red}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := safeRun(c.in); got != c.want {
				t.Errorf("\n in:   %s\n want: %s\n got:  %s", c.in, c.want, got)
			}
		})
	}
}
