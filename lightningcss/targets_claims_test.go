// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import "testing"

// TestNextTargetsClaims checks, against data/compat.json, every place the
// port skips upstream code because "the targets support it" (PM decision
// 10, audit). Logical-property lowering (add_logical_rule and the logical
// fallbacks, which panic) is not ported on the grounds that Next's targets
// (chrome/edge/firefox 111, safari 16.4) support logical properties. The
// audit found four such claims false, and those lowerings are now ported:
// :dir(), :lang() lists, percentage and shorthand text-decoration-thickness;
// light-dark is also unsupported and ported (color-scheme, add_dark_rule).
func TestNextTargetsClaims(t *testing.T) {
	for _, f := range []string{
		"LogicalBorders", "LogicalBorderShorthand", "LogicalBorderRadius", "LogicalSize",
		"LogicalInset", "LogicalMargin", "LogicalMarginShorthand", "LogicalPadding", "LogicalPaddingShorthand",
		"LogicalTextAlign",
	} {
		if !NextTargets.IsCompatible(f) {
			t.Errorf("%s: Next's targets do not support it, but the port skips its lowering", f)
		}
	}
	for _, f := range []string{"DirSelector", "LangSelectorList", "TextDecorationThicknessPercent",
		"TextDecorationThicknessShorthand", "LightDark"} {
		if NextTargets.IsCompatible(f) {
			t.Errorf("%s: now supported by Next's targets; its ported lowering no longer runs", f)
		}
	}
}
