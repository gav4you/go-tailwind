// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import "testing"

// TestKeyframeSteps: the steps a keyframe can have. The expected output is
// npm lightningcss 1.33.0's (node reference/lcss-oracle.cjs).
func TestKeyframeSteps(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"timeline ranges",
			"@keyframes k{entry 0%{opacity:0}exit 100%{opacity:1}}",
			"@keyframes k{entry 0%{opacity:0}exit 100%{opacity:1}}"},
		{"every range name",
			"@keyframes k{cover 0%{top:0}contain 10.50%{top:1px}ENTRY-Crossing 25%{top:2px}exit-crossing 100%{top:3px}}",
			"@keyframes k{cover 0%{top:0}contain 10.5%{top:1px}entry-crossing 25%{top:2px}exit-crossing 100%{top:3px}}"},
		{"list",
			"@keyframes k{from,entry 10%,50%,to{opacity:0}}",
			"@keyframes k{0%,entry 10%,50%,to{opacity:0}}"},
		{"maths",
			"@keyframes k{calc(25% * 2){opacity:0}entry min(20%,100%){opacity:.5}calc(100%){opacity:1}}",
			"@keyframes k{50%{opacity:0}entry 20%{opacity:.5}to{opacity:1}}"},

		// A step that does not parse drops its keyframe only.
		{"range without a percentage", "@keyframes k{entry{opacity:0}to{opacity:1}}", "@keyframes k{to{opacity:1}}"},
		{"range with a number", "@keyframes k{entry 0{opacity:0}to{opacity:1}}", "@keyframes k{to{opacity:1}}"},
		{"unknown range", "@keyframes k{entry 0%,scroll 0%{opacity:0}to{opacity:1}}", "@keyframes k{to{opacity:1}}"},

		// A prefixed rule joins the unprefixed one when their steps are equal,
		// which from and 0%, or to and 100%, are not.
		{"equal ranges",
			"@-webkit-keyframes k{entry 0%{opacity:0}}@keyframes k{entry 0%{opacity:0}}",
			"@keyframes k{entry 0%{opacity:0}}"},
		{"different ranges",
			"@-webkit-keyframes k{entry 0%{opacity:0}}@keyframes k{exit 0%{opacity:0}}",
			"@-webkit-keyframes k{entry 0%{opacity:0}}@keyframes k{exit 0%{opacity:0}}"},
		{"range and percentage",
			"@-webkit-keyframes k{entry 0%{opacity:0}}@keyframes k{0%{opacity:0}}",
			"@-webkit-keyframes k{entry 0%{opacity:0}}@keyframes k{0%{opacity:0}}"},
		{"from and from",
			"@-webkit-keyframes k{from{opacity:0}}@keyframes k{from{opacity:0}}",
			"@keyframes k{0%{opacity:0}}"},
		{"from and 0%",
			"@-webkit-keyframes k{from{opacity:0}}@keyframes k{0%{opacity:0}}",
			"@-webkit-keyframes k{0%{opacity:0}}@keyframes k{0%{opacity:0}}"},
		{"to and 100%",
			"@-webkit-keyframes k{to{opacity:0}}@keyframes k{100%{opacity:0}}",
			"@-webkit-keyframes k{to{opacity:0}}@keyframes k{to{opacity:0}}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := safeRun(c.in); got != c.want {
				t.Errorf("\n in:   %s\n want: %s\n got:  %s", c.in, c.want, got)
			}
		})
	}
}
