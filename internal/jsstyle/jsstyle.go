// Package jsstyle knows how postcss-js writes the properties of an object with styles.
package jsstyle

import (
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
)

// unitless are the properties whose numbers have no unit.
var unitless = map[string]bool{
	"box-flex": true, "box-flex-group": true, "column-count": true, "flex": true, "flex-grow": true,
	"flex-positive": true, "flex-shrink": true, "flex-negative": true, "font-weight": true,
	"line-clamp": true, "line-height": true, "opacity": true, "order": true, "orphans": true,
	"tab-size": true, "widows": true, "z-index": true, "zoom": true, "fill-opacity": true,
	"stroke-dashoffset": true, "stroke-opacity": true, "stroke-width": true,
}

// Unitless reports whether a number for a property of CSS stays without a unit.
func Unitless(property string) bool { return unitless[property] }

// Number is a number as the value of a property of CSS.
func Number(property string, x float64) string {
	if x == 0 || unitless[property] {
		return jsmath.Format(x)
	}
	return jsmath.Format(x) + "px"
}

// Property is the name in CSS for the name of a property in an object: font-size for fontSize.
func Property(name string) string {
	if strings.HasPrefix(name, "--") {
		return name
	}
	return Dashify(name)
}

// Dashify writes the capital letters of a name as small ones after a dash.
func Dashify(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			b.WriteByte('-')
			b.WriteByte(c + 32)
		} else {
			b.WriteByte(c)
		}
	}
	out := b.String()
	if strings.HasPrefix(out, "ms-") {
		out = "-" + out
	}
	return out
}
