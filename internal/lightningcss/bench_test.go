// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import "testing"

// BenchmarkRun minifies the sheet of a large app.
func BenchmarkRun(b *testing.B) {
	css := string(readData(b, "../../testdata/ref/postiz-pipeline.min.css"))
	b.SetBytes(int64(len(css)))
	for b.Loop() {
		Run(css, NextTargets)
	}
}
