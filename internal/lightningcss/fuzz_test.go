// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import "testing"

// FuzzRun looks for CSS that makes the minifier crash or never end:
//
//	go test -run XXX -fuzz FuzzRun ./lightningcss
func FuzzRun(f *testing.F) {
	for _, p := range loadPairs(f, "../../testdata/lightningcss/"+oracleFiles["upstream"]) {
		f.Add(p[0])
	}
	f.Fuzz(func(t *testing.T, css string) { Run(css, NextTargets) })
}
