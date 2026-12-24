// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"sort"
	"testing"
)

// TestEveryPropertyTyped (PM decision 10a): every property of
// lightningcss 1.0.0-alpha.72's define_properties! has a Go value parser, so
// a declaration is a typed value or Property::Unparsed exactly when upstream's
// is: nothing is guessed.
func TestEveryPropertyTyped(t *testing.T) {
	var missing []string
	for name, info := range propTable() {
		if typedParsers[name] == nil {
			missing = append(missing, name+" ("+info.Type+")")
		}
	}
	for name := range typedParsers {
		if propTable()[name] == nil {
			t.Error("no property " + name)
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Error("no Go parser for " + m)
	}
}
