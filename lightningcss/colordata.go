// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Colour tables of cssparser 0.37.0 (src/color.rs, named_colors) and
// lightningcss 1.0.0-alpha.72 (src/values/color.rs, short_color_name), read
// from data/enums.json, which reference/export-lightningcss-tables.cjs makes
// from those sources.

package lightningcss

import "strconv"

// namedColors: cssparser 0.37.0's named colours (data/enums.json).
var namedColors = enumsFile.NamedColors

// shortColorNames: rgb -> the colour name lightningcss prints instead of a
// longer hex code (short_color_name, data/enums.json).
var shortColorNames = func() map[uint32]string {
	m := map[uint32]string{}
	for k, v := range enumsFile.ShortColors {
		n, err := strconv.ParseUint(k, 16, 32)
		if err != nil {
			panic(err)
		}
		m[uint32(n)] = v
	}
	return m
}()
