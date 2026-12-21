// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import "strings"

// Run is the whole lightningcss step of Next's Turbopack build: parse with
// error recovery, minify for the targets t and print minified. With
// NextTargets it is what Next 16 does to a CSS module's output.
func Run(css string, t Targets) string {
	s := ParseStylesheet(strings.TrimPrefix(css, "\ufeff"))
	s.Minify(t)
	return s.ToCSS(true, t)
}
