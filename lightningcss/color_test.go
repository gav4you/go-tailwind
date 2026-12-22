// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"encoding/json"
	"testing"
)

// TestColors (decision 10e): hand-written cases for each gap the port had in
// modern colours, by gap, made with npm lightningcss 1.33.0
// (reference/make-color-fixtures.cjs). There is no ratchet: every case must
// print what the reference prints.
func TestColors(t *testing.T) {
	var gaps map[string][][2]string
	if err := json.Unmarshal(readData(t, "../testdata/lightningcss/colors.json"), &gaps); err != nil {
		t.Fatal(err)
	}
	if len(gaps) == 0 {
		t.Fatal("no cases")
	}
	for gap, cases := range gaps {
		t.Run(gap, func(t *testing.T) {
			for _, c := range cases {
				if got := safeRun(c[0]); got != c[1] {
					t.Errorf("\n in:   %s\n want: %s\n got:  %s", c[0], c[1], got)
				}
			}
		})
	}
}
