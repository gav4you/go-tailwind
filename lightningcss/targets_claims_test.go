// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import "testing"

// TestTargetsClaims checks, against data/compat.json and data/prefixes.json,
// every place where the port leaves out upstream code because "the targets
// support it" (PM decision 10, audit). Logical-property lowering
// (add_logical_rule and the logical fallbacks, which panic) is not ported: Next's
// targets support logical properties, and Tailwind 4 leaves them out of what it
// has compiled. The audit found four such claims false for Next's targets, and
// those lowerings are ported: :dir(), :lang() lists, percentage and shorthand
// text-decoration-thickness; light-dark is also unsupported and ported
// (color-scheme, add_dark_rule).
func TestTargetsClaims(t *testing.T) {
	for name, targets := range map[string]Targets{"Next": NextTargets, "Tailwind 4": Tailwind4Targets} {
		for _, f := range []string{
			"LogicalBorders", "LogicalBorderShorthand", "LogicalBorderRadius", "LogicalSize",
			"LogicalInset", "LogicalMargin", "LogicalMarginShorthand", "LogicalPadding", "LogicalPaddingShorthand",
			"LogicalTextAlign",
		} {
			if targets.ShouldCompileLogical(f) {
				t.Errorf("%s: %s's targets do not support it, but the port skips its lowering", f, name)
			}
		}
		if p := targets.Prefixes(PrefixNone, "AtResolution"); p != PrefixNone {
			t.Errorf("%s's targets need %s in front of the query for a resolution, but the port does not write it", name, p)
		}
		if isWebkitGradient(*targets.Browsers) {
			t.Errorf("%s's targets need -webkit-gradient(), but the port does not write it", name)
		}
	}
	for _, f := range []string{"DirSelector", "LangSelectorList", "TextDecorationThicknessPercent",
		"TextDecorationThicknessShorthand", "LightDark"} {
		if NextTargets.IsCompatible(f) {
			t.Errorf("%s: now supported by Next's targets; its ported lowering no longer runs", f)
		}
	}
}
