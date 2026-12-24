// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import "testing"

// TestLicenseComments: /*! ... */ comments stay when nothing else comes
// before them. The expected output is npm lightningcss 1.33.0's
// (node reference/lcss-oracle.cjs).
func TestLicenseComments(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"top", "/*! a */\n/*! b\n */.a{color:red}/*! c */", "/*! a */\n/*! b\n */\n.a{color:red}"},
		{"before @import", `/*! a */@import "x";.a{color:red}`, "/*! a */\n@import \"x\";.a{color:red}"},
		{"alone", "/*! a */", "/*! a */\n"},
		{"after another comment", "/* x *//*! a */.a{color:red}", ".a{color:red}"},
		{"after a rule", ".a{color:red}/*! a */.b{color:tan}", ".a{color:red}.b{color:tan}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := safeRun(c.in); got != c.want {
				t.Errorf("\n in:   %q\n want: %q\n got:  %q", c.in, c.want, got)
			}
		})
	}
}
