package tailwind4

import (
	"cmp"
	"math"
	"strings"
)

// Port of utils/compare.ts and utils/compare-breakpoints.ts.

// compare orders two strings alphanumerically: runs of digits are compared as
// numbers.
func compare(a, z string) int {
	n := min(len(a), len(z))
	for i := 0; i < n; i++ {
		ac, zc := a[i], z[i]
		if isDigit(ac) && isDigit(zc) {
			aEnd, zEnd := i+1, i+1
			for aEnd < len(a) && isDigit(a[aEnd]) {
				aEnd++
			}
			for zEnd < len(z) && isDigit(z[zEnd]) {
				zEnd++
			}
			an, zn := a[i:aEnd], z[i:zEnd]
			if an == zn {
				continue
			}
			if order := cmp.Compare(toNumber(an), toNumber(zn)); order != 0 {
				return order
			}
			// The same number written differently, such as `0123` and `123`
			return strings.Compare(an, zn)
		}
		if ac == zc {
			continue
		}
		return compareUnits(a[i:], z[i:])
	}
	return cmp.Compare(len(a), len(z))
}

// compareUnits compares two different strings by UTF-16 code units, as
// JavaScript does. That is the byte order of UTF-8, but for characters outside
// the Basic Multilingual Plane, which come before U+E000 and up.
func compareUnits(a, z string) int {
	i := 0
	for i < len(a) && i < len(z) && a[i] == z[i] {
		i++
	}
	if i == len(a) || i == len(z) {
		return cmp.Compare(len(a), len(z))
	}
	ac, zc := a[i], z[i]
	if ac >= 0xee && zc >= 0xee && (ac >= 0xf0) != (zc >= 0xf0) {
		return cmp.Compare(zc, ac)
	}
	return cmp.Compare(ac, zc)
}

// compareBreakpoints orders breakpoint values: by unit or function name, then
// by number.
func compareBreakpoints(a, z string, ascending bool) int {
	if a == z {
		return 0
	}
	if order := compareUnits(breakpointBucket(a), breakpointBucket(z)); order != 0 {
		return order
	}
	order := parseFloatPrefix(a) - parseFloatPrefix(z)
	// The contents are not numbers, such as `calc(100%-1rem)`: compare them as
	// strings to keep the order the same every time.
	if math.IsNaN(order) {
		return compareUnits(a, z)
	}
	if !ascending {
		order = -order
	}
	return cmp.Compare(order, 0)
}

// breakpointBucket is what values are grouped by: the name of a CSS function,
// or the unit.
func breakpointBucket(value string) string {
	if i := strings.IndexByte(value, '('); i >= 0 {
		return value[:i]
	}
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r == '.' {
			return -1
		}
		return r
	}, value)
}
