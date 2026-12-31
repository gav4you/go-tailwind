package tailwind4

import (
	"math"
	"strings"
)

// Port of utils/infer-data-type.ts and utils/is-color.ts.

// inferDataType returns the first of the types that a value can be, or "".
func (f fixes) inferDataType(value string, types ...string) string {
	if strings.HasPrefix(value, "var(") {
		return ""
	}
	for _, t := range types {
		if f.isDataType(value, t) {
			return t
		}
	}
	return ""
}

func (f fixes) isDataType(value, dataType string) bool {
	switch dataType {
	case "color":
		return f.isColor(value)
	case "length":
		return f.isLength(value)
	case "percentage":
		return isPercentage(value)
	case "ratio":
		return isFraction(value)
	case "number":
		return isNumber(value)
	case "integer":
		return isPositiveInteger(value)
	case "url":
		return isURL(value)
	case "position":
		return f.isBackgroundPosition(value)
	case "bg-size":
		return f.isBackgroundSize(value)
	case "line-width":
		return f.isLineWidth(value)
	case "image":
		return f.isImage(value)
	case "family-name":
		return isFamilyName(value)
	case "generic-name":
		return isGenericName(value)
	case "absolute-size":
		return isAbsoluteSize(value)
	case "relative-size":
		return value == "larger" || value == "smaller"
	case "angle":
		return isAngle(value)
	case "vector":
		return isVector(value)
	}
	return false
}

// scanNumber splits a CSS number off the start of a value. It matches
// `[+-]?\d*\.?\d+(?:[eE][+-]?\d+)?`.
func scanNumber(value string) (rest string, ok bool) {
	i := 0
	if i < len(value) && (value[i] == '+' || value[i] == '-') {
		i++
	}
	start := i
	for i < len(value) && isDigit(value[i]) {
		i++
	}
	digits := i > start
	if i+1 < len(value) && value[i] == '.' && isDigit(value[i+1]) {
		i++
		for i < len(value) && isDigit(value[i]) {
			i++
		}
		digits = true
	}
	if !digits {
		return value, false
	}
	if i < len(value) && (value[i] == 'e' || value[i] == 'E') {
		j := i + 1
		if j < len(value) && (value[j] == '+' || value[j] == '-') {
			j++
		}
		if j < len(value) && isDigit(value[j]) {
			for j < len(value) && isDigit(value[j]) {
				j++
			}
			i = j
		}
	}
	return value[i:], true
}

// parseDimension splits a dimension such as `64rem` into its number and unit.
// Port of utils/dimensions.ts.
func parseDimension(value string) (n float64, unit string, ok bool) {
	end := strings.LastIndexFunc(value, func(r rune) bool { return r >= '0' && r <= '9' }) + 1
	number, unit := value[:end], value[end:]
	if rest, ok := scanNumber(number); !ok || rest != "" || strings.ContainsAny(number, "eE") {
		return 0, "", false
	}
	if unit != "%" {
		for i := 0; i < len(unit); i++ {
			if !isLower(unit[i]) && !isUpper(unit[i]) {
				return 0, "", false
			}
		}
	}
	return toNumber(number), unit, true
}

func isURL(value string) bool {
	return strings.HasPrefix(value, "url(") && strings.HasSuffix(value, ")") &&
		!strings.ContainsAny(value, "\n\r\u2028\u2029")
}

func (f fixes) isLineWidth(value string) bool {
	for _, part := range segment(value, ' ') {
		if !f.isLength(part) && !isNumber(part) && part != "thin" && part != "medium" && part != "thick" {
			return false
		}
	}
	return true
}

func (f fixes) isImage(value string) bool {
	count := 0
	for _, part := range segment(value, ',') {
		if f.corrected {
			part = trim(part) // #20789
		}
		if strings.HasPrefix(part, "var(") {
			continue
		}
		if !isURL(part) && !isGradient(part) && !isImageFunction(part) {
			return false
		}
		count++
	}
	return count > 0
}

func isGradient(value string) bool {
	value = strings.TrimPrefix(value, "repeating-")
	return strings.HasPrefix(value, "conic-gradient(") ||
		strings.HasPrefix(value, "linear-gradient(") ||
		strings.HasPrefix(value, "radial-gradient(")
}

func isImageFunction(value string) bool {
	return strings.HasPrefix(value, "element(") ||
		strings.HasPrefix(value, "image(") ||
		strings.HasPrefix(value, "cross-fade(") ||
		strings.HasPrefix(value, "image-set(")
}

func isGenericName(value string) bool {
	switch value {
	case "serif", "sans-serif", "monospace", "cursive", "fantasy", "system-ui",
		"ui-serif", "ui-sans-serif", "ui-monospace", "ui-rounded", "math",
		"emoji", "fangsong":
		return true
	}
	return false
}

func isFamilyName(value string) bool {
	count := 0
	for _, part := range segment(value, ',') {
		if part != "" && isDigit(part[0]) {
			return false
		}
		if strings.HasPrefix(part, "var(") {
			continue
		}
		count++
	}
	return count > 0
}

func isAbsoluteSize(value string) bool {
	switch value {
	case "xx-small", "x-small", "small", "medium", "large", "x-large", "xx-large", "xxx-large":
		return true
	}
	return false
}

func isNumber(value string) bool {
	rest, ok := scanNumber(value)
	return ok && rest == "" || hasMathFunction(value)
}

func isPercentage(value string) bool {
	rest, ok := scanNumber(value)
	return ok && rest == "%" || hasMathFunction(value)
}

func isFraction(value string) bool {
	if rest, ok := scanNumber(value); ok {
		if rest, ok = strings.CutPrefix(trimStart(rest), "/"); ok {
			if rest, ok = scanNumber(trimStart(rest)); ok && rest == "" {
				return true
			}
		}
	}
	return hasMathFunction(value)
}

func (f fixes) isLengthUnit(unit string) bool {
	switch unit {
	case "Q":
		return !f.corrected
	case "q":
		return f.corrected // values have their units in lower case then
	case "cm", "mm", "in", "pc", "pt", "px", "em", "ex", "ch", "cap", "ic",
		"rem", "rex", "rch", "rcap", "ric", "lh", "rlh",
		"vw", "vh", "vmin", "vmax", "vb", "vi",
		"svw", "svh", "svi", "svb", "svmin", "svmax",
		"lvw", "lvh", "lvi", "lvb", "lvmin", "lvmax",
		"dvw", "dvh", "dvi", "dvb", "dvmin", "dvmax",
		"cqw", "cqh", "cqi", "cqb", "cqmin", "cqmax":
		return true
	}
	return false
}

func (f fixes) isLength(value string) bool {
	if rest, ok := scanNumber(value); ok && f.isLengthUnit(rest) {
		return true
	}
	const spacing = "--spacing("
	return strings.HasPrefix(value, spacing) ||
		!f.corrected && len(value) >= len(spacing) && strings.EqualFold(value[:len(spacing)], spacing) ||
		hasMathFunction(value)
}

func (f fixes) isBackgroundPosition(value string) bool {
	count := 0
	for _, part := range segment(value, ' ') {
		switch part {
		case "center", "top", "right", "bottom", "left":
			count++
			continue
		}
		if strings.HasPrefix(part, "var(") {
			continue
		}
		if !f.isLength(part) && !isPercentage(part) {
			return false
		}
		count++
	}
	return count > 0
}

func (f fixes) isBackgroundSize(value string) bool {
	count := 0
	for _, size := range segment(value, ',') {
		if size == "cover" || size == "contain" {
			count++
			continue
		}
		values := segment(size, ' ')
		if len(values) > 2 {
			return false
		}
		valid := true
		for _, v := range values {
			valid = valid && (v == "auto" || f.isLength(v) || isPercentage(v))
		}
		if valid {
			count++
		}
	}
	return count > 0
}

func isAngle(value string) bool {
	rest, ok := scanNumber(value)
	return ok && (rest == "deg" || rest == "rad" || rest == "grad" || rest == "turn")
}

// isVector reports whether a value is the axis of `rotate`: three numbers.
func isVector(value string) bool {
	for i := range 3 {
		if i > 0 {
			rest := strings.TrimLeft(value, " ")
			if len(rest) == len(value) {
				return false
			}
			value = rest
		}
		rest, ok := scanNumber(value)
		if !ok {
			return false
		}
		value = rest
	}
	return value == ""
}

// isPositiveInteger reports whether a value is a whole number, 0 or more, as
// JavaScript would print it: not `01`, `1.0` or `+1`.
func isPositiveInteger(value string) bool {
	if n := len(value); n > 0 && n < 16 {
		for i := range n {
			if !isDigit(value[i]) {
				return false
			}
		}
		return n == 1 || value[0] != '0'
	}
	n := toNumber(value)
	return n >= 0 && n == math.Trunc(n) && !math.IsInf(n, 0) && numberString(n) == value
}

func isStrictPositiveInteger(value string) bool {
	return value != "0" && isPositiveInteger(value)
}

// isMultipleOfQuarter reports whether a value is a multiple of 0.25, 0 or
// more, as JavaScript would print it. Spacing and opacity values are.
func isMultipleOfQuarter(value string) bool {
	if value == "" || !isDigit(value[0]) {
		return false
	}
	if isPositiveInteger(value) { // as most are, and this is much quicker
		return true
	}
	n := toNumber(value)
	return n >= 0 && math.Mod(n, 0.25) == 0 && numberString(n) == value
}

func isValidSpacingMultiplier(value string) bool { return isMultipleOfQuarter(value) }
func isValidOpacityValue(value string) bool      { return isMultipleOfQuarter(value) }

func (f fixes) isColor(value string) bool {
	if strings.HasPrefix(value, "#") {
		return true
	}
	if i := strings.IndexByte(value, '('); i >= 0 {
		switch f.asWritten(value[:i]) {
		case "rgb", "rgba", "hsl", "hsla", "hwb", "color", "lab", "lch", "oklab", "oklch",
			"light-dark", "color-mix", "--alpha":
			return true
		}
		return false
	}
	return isNamedColor(value)
}

func isNamedColor(value string) bool { return namedColors[asciiLower(value)] }

var namedColors = func() map[string]bool {
	colors := map[string]bool{}
	for _, name := range strings.Fields(`
		aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue
		blueviolet brown burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk
		crimson cyan darkblue darkcyan darkgoldenrod darkgray darkgreen darkgrey darkkhaki
		darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon darkseagreen
		darkslateblue darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue
		dimgray dimgrey dodgerblue firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite
		gold goldenrod gray green greenyellow grey honeydew hotpink indianred indigo ivory khaki
		lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan
		lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen
		lightskyblue lightslategray lightslategrey lightsteelblue lightyellow lime limegreen linen
		magenta maroon mediumaquamarine mediumblue mediumorchid mediumpurple mediumseagreen
		mediumslateblue mediumspringgreen mediumturquoise mediumvioletred midnightblue mintcream
		mistyrose moccasin navajowhite navy oldlace olive olivedrab orange orangered orchid
		palegoldenrod palegreen paleturquoise palevioletred papayawhip peachpuff peru pink plum
		powderblue purple rebeccapurple red rosybrown royalblue saddlebrown salmon sandybrown
		seagreen seashell sienna silver skyblue slateblue slategray slategrey snow springgreen
		steelblue tan teal thistle tomato turquoise violet wheat white whitesmoke yellow
		yellowgreen

		transparent currentcolor

		canvas canvastext linktext visitedtext activetext buttonface buttontext buttonborder
		field fieldtext highlight highlighttext selecteditem selecteditemtext mark marktext
		graytext accentcolor accentcolortext`) {
		colors[name] = true
	}
	return colors
}()
