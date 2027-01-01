package tailwind

// Ports of tailwindcss 3 src/util/* helpers (MIT, see LICENSE.tailwindcss).

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/culori"
	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// ---- escaping (postcss-selector-parser className + cssesc isIdentifier) ----

// cssescIdentifier escapes a string as a CSS identifier the way cssesc does
// with {isIdentifier: true}.
func cssescIdentifier(s string) string {
	var out strings.Builder
	rs := []rune(s)
	for _, r := range rs {
		switch {
		case r < 0x20 || r > 0x7e:
			out.WriteString("\\" + strings.ToUpper(strconv.FormatInt(int64(r), 16)) + " ")
		case r == '\\' || isSingleEscape(byte(r)):
			out.WriteByte('\\')
			out.WriteRune(r)
		default:
			out.WriteRune(r)
		}
	}
	o := out.String()
	if len(o) >= 2 && o[0] == '-' && (o[1] == '-' || (o[1] >= '0' && o[1] <= '9')) {
		o = "\\-" + o[1:]
	} else if len(rs) > 0 && rs[0] >= '0' && rs[0] <= '9' {
		o = "\\3" + string(rs[0]) + " " + o[1:]
	}
	return removeExcessiveSpaces(o)
}

// regexSingleEscape = /[ -,./:-@[\]^`{-~]/
func isSingleEscape(c byte) bool {
	return (c >= ' ' && c <= ',') || c == '.' || c == '/' || (c >= ':' && c <= '@') ||
		c == '[' || c == ']' || c == '^' || c == '`' || (c >= '{' && c <= '~')
}

func isUpperHex(c byte) bool { return (c >= '0' && c <= '9') || (c >= 'A' && c <= 'F') }
func isHexOrSpace(c byte) bool {
	return isUpperHex(c) || (c >= 'a' && c <= 'f') || c == ' '
}

func removeExcessiveSpaces(output string) string {
	n := len(output)
	var result strings.Builder
	copied := 0
	i := 0
	for i < n {
		if output[i] != '\\' {
			i++
			continue
		}
		runEnd := i + 1
		for runEnd < n && output[runEnd] == '\\' {
			runEnd++
		}
		hexEnd := runEnd
		for hexEnd < n && hexEnd-runEnd < 7 && isUpperHex(output[hexEnd]) {
			hexEnd++
		}
		hexLen := hexEnd - runEnd
		next := byte(0)
		if hexEnd+1 < n {
			next = output[hexEnd+1]
		}
		if hexLen >= 1 && hexLen <= 6 && hexEnd < n && output[hexEnd] == ' ' && (hexEnd+1 >= n || !isHexOrSpace(next)) {
			if (runEnd-i-1)%2 == 0 {
				result.WriteString(output[copied:hexEnd])
				copied = hexEnd + 1
			}
			i = hexEnd + 1
		} else {
			i = runEnd
		}
	}
	if copied == 0 {
		return output
	}
	result.WriteString(output[copied:])
	return result.String()
}

func escapeCommas(s string) string { return strings.ReplaceAll(s, `\,`, `\2c `) }

// escapeClassName escapes a class name for use in a selector.
func escapeClassName(s string) string { return escapeCommas(cssescIdentifier(s)) }

func asClass(name string) string { return escapeCommas("." + escapeClassName(name)) }

func formatClass(prefix, key string) string {
	switch {
	case key == "DEFAULT":
		return prefix
	case key == "-" || key == "-DEFAULT":
		return "-" + prefix
	case strings.HasPrefix(key, "-"):
		return "-" + prefix + key
	case strings.HasPrefix(key, "/"):
		return prefix + key
	}
	return prefix + "-" + key
}

func nameClass(prefix, key string) string { return asClass(formatClass(prefix, key)) }

// ---- splitting ----

// splitAtTopLevelOnly splits on separator outside (), [], {}.
func splitAtTopLevelOnly(input, sep string) []string {
	var stack []byte
	var parts []string
	last := 0
	escaped := false
	for i := 0; i < len(input); i++ {
		c := input[i]
		if len(stack) == 0 && c == sep[0] && !escaped {
			if len(sep) == 1 || strings.HasPrefix(input[i:], sep) {
				// Of "---", split at "--", Tailwind makes two separators that
				// share a character: last is behind i then.
				parts = append(parts, input[min(last, i):i])
				last = i + len(sep)
			}
		}
		if escaped {
			escaped = false
		} else {
			escaped = c == '\\'
		}
		switch c {
		case '(', '[', '{':
			stack = append(stack, c)
		case ')':
			if len(stack) > 0 && stack[len(stack)-1] == '(' {
				stack = stack[:len(stack)-1]
			}
		case ']':
			if len(stack) > 0 && stack[len(stack)-1] == '[' {
				stack = stack[:len(stack)-1]
			}
		case '}':
			if len(stack) > 0 && stack[len(stack)-1] == '{' {
				stack = stack[:len(stack)-1]
			}
		}
	}
	return append(parts, input[last:])
}

// splitSpacesOutsideParens splits on runs of spaces not followed by a ")" before a "(",
// like JS value.split(/\ +(?![^(]*\))/g).
func splitSpacesOutsideParens(s string) []string {
	var out []string
	last := 0
	for i := 0; i < len(s); {
		if s[i] != ' ' {
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] == ' ' {
			j++
		}
		// lookahead from j? JS lookahead applies right after the space run;
		// but the regex is greedy on spaces with backtracking: any position in
		// the run qualifies the same way since spaces are not '(' or ')'.
		k := j
		insideParen := false
		for k < len(s) {
			if s[k] == '(' {
				break
			}
			if s[k] == ')' {
				insideParen = true
				break
			}
			k++
		}
		if insideParen {
			i = j
			continue
		}
		out = append(out, s[last:i])
		last = j
		i = j
	}
	return append(out, s[last:])
}

// ---- dataTypes ----

var autoVarInjectionExceptions = map[string]bool{
	"scroll-timeline-name": true, "timeline-scope": true, "view-timeline-name": true,
	"font-palette": true, "anchor-name": true, "anchor-scope": true, "position-anchor": true,
	"position-try-options": true, "scroll-timeline": true, "animation-timeline": true,
	"view-timeline": true, "position-try": true,
}

var urlPartRe = lazyregexp.New(`url\(.*?\)`)
var urlWholeRe = lazyregexp.New(`^url\(.*?\)$`)

// normalize converts an arbitrary value (underscores to spaces, math spacing...).
// property may be "" when there is no context.
func normalize(value string, property string) string {
	return normalizeR(value, property, true)
}

func normalizeR(value, property string, isRoot bool) string {
	isVarException := property != "" && autoVarInjectionExceptions[property]
	if strings.HasPrefix(value, "--") && !isVarException {
		return "var(" + value + ")"
	}
	if strings.Contains(value, "url(") {
		urls := urlPartRe.FindAllStringIndex(value, -1)
		if urls == nil {
			return value // a url( without its ), which Tailwind recurses on until it fails
		}
		var b strings.Builder
		last := 0
		for _, m := range urls {
			if m[0] > last {
				b.WriteString(normalizeR(value[last:m[0]], property, false))
			}
			b.WriteString(value[m[0]:m[1]])
			last = m[1]
		}
		if last < len(value) {
			part := value[last:]
			if urlWholeRe.MatchString(part) {
				b.WriteString(part)
			} else {
				b.WriteString(normalizeR(part, property, false))
			}
		}
		return b.String()
	}
	value = replaceUnderscores(value)
	if isRoot {
		value = jsTrim(value)
	}
	return addWhitespaceAroundMathOperators(value)
}

// replaceUnderscores: .replace(/([^\\])_+/g, c + spaces).replace(/^_/g,' ').replace(/\\_/g,'_')
func replaceUnderscores(v string) string {
	var b strings.Builder
	i := 0
	for i < len(v) {
		if i+1 < len(v) && v[i] != '\\' && v[i+1] == '_' {
			b.WriteByte(v[i])
			j := i + 1
			for j < len(v) && v[j] == '_' {
				b.WriteByte(' ')
				j++
			}
			i = j
			continue
		}
		b.WriteByte(v[i])
		i++
	}
	s := b.String()
	if strings.HasPrefix(s, "_") {
		s = " " + s[1:]
	}
	return strings.ReplaceAll(s, `\_`, "_")
}

var mathFunctions = []string{
	"calc", "min", "max", "clamp", "mod", "rem", "sin", "cos", "tan", "asin",
	"acos", "atan", "atan2", "pow", "sqrt", "hypot", "log", "exp", "round",
}

// addWhitespaceAroundMathOperators puts spaces around the operators and after
// the commas in math functions (src/util/math-operators.ts).
func addWhitespaceAroundMathOperators(input string) string {
	if !slices.ContainsFunc(mathFunctions, func(name string) bool { return strings.Contains(input, name) }) {
		return input
	}
	isDigit := func(c byte) bool { return '0' <= c && c <= '9' }
	isLower := func(c byte) bool { return 'a' <= c && c <= 'z' }
	isOperator := func(c byte) bool { return c == '+' || c == '*' || c == '/' || c == '-' }

	result := make([]byte, 0, len(input)+16)
	var format []bool // for each open paren, whether it belongs to a math function
	formatting := func() bool { return len(format) > 0 && format[len(format)-1] }
	// The last character of a number with its unit, or -1 outside of one
	valuePos, lastValuePos := -1, -1
	for i := 0; i < len(input); i++ {
		c := input[i]
		if isDigit(c) || valuePos >= 0 && (c == '%' || isLower(c) || 'A' <= c && c <= 'Z') {
			valuePos = i
		} else {
			lastValuePos, valuePos = valuePos, -1
		}

		switch {
		case c == '(':
			result = append(result, c)
			start := i
			for start > 0 && (isDigit(input[start-1]) || isLower(input[start-1])) {
				start--
			}
			name := input[start:i]
			format = append(format, slices.Contains(mathFunctions, name) || name == "" && formatting())
		case c == ')':
			result = append(result, c)
			if len(format) > 0 {
				format = format[:len(format)-1]
			}
		case c == ',' && formatting():
			result = append(result, ", "...)
		case c == ' ' && formatting() && result[len(result)-1] == ' ':
			// one space is enough
		case isOperator(c) && formatting():
			before := bytes.TrimRightFunc(result, func(r rune) bool { return r < 0x10000 && isJSSpace(uint16(r)) })
			prev, prevPrev := before[len(before)-1], before[len(before)-2] // at least a name and its paren
			var next byte
			if i+1 < len(input) {
				next = input[i+1]
			}
			switch {
			case (prev == 'e' || prev == 'E') && isDigit(prevPrev), // -3.4e-2
				isOperator(prev),
				prev == '(' || prev == ',': // it starts an argument
				result = append(result, c)
			case input[i-1] == ' ':
				result = append(result, c, ' ')
			case isDigit(prev), isDigit(next), prev == ')', next == '(', isOperator(next),
				lastValuePos >= 0 && lastValuePos == i-1:
				result = append(result, ' ', c, ' ')
			default:
				result = append(result, c)
			}
		default:
			result = append(result, c)
		}
	}
	return string(result)
}

var attrEqRe = lazyregexp.New(jsRe(`=.*`))

func normalizeAttributeSelectors(value string) string {
	if !strings.Contains(value, "=") {
		return value
	}
	return attrEqRe.ReplaceAllStringFunc(value, func(match string) string {
		if len(match) > 1 && (match[1] == '\'' || match[1] == '"') {
			return match
		}
		if len(match) > 2 {
			t := match[len(match)-1]
			if match[len(match)-2] == ' ' && (t == 'i' || t == 'I' || t == 's' || t == 'S') {
				return `="` + match[1:len(match)-2] + `" ` + string(t)
			}
		}
		return `="` + match[1:] + `"`
	})
}

var cssFnRe = lazyregexp.New(`^(min|max|clamp|calc)\(.*\)`)

func isCSSFunction(v string) bool { return cssFnRe.MatchString(v) }

func isURL(v string) bool { return strings.HasPrefix(v, "url(") }

// jsNumberValid reports whether JS Number(v) is not NaN.
func jsNumberValid(v string) bool {
	n := jsmath.Number(v)
	return n == n
}

func isNumber(v string) bool { return jsNumberValid(v) || isCSSFunction(v) }

func isPercentage(v string) bool {
	return (strings.HasSuffix(v, "%") && isNumber(v[:len(v)-1])) || isCSSFunction(v)
}

// NB: in the JS source the `\.` is inside a template literal, so it is a plain `.`.
var lengthRe = lazyregexp.New(`^[+-]?[0-9]*.?[0-9]+(?:[eE][+-]?[0-9]+)?(?:cm|mm|Q|in|pc|pt|px|em|ex|ch|rem|lh|rlh|vw|vh|vmin|vmax|vb|vi|svw|svh|lvw|lvh|dvw|dvh|cqw|cqh|cqi|cqb|cqmin|cqmax)$`)

func isLength(v string) bool { return v == "0" || lengthRe.MatchString(v) || isCSSFunction(v) }

func isLineWidth(v string) bool { return v == "thin" || v == "medium" || v == "thick" }

func isShadow(v string) bool {
	for _, s := range parseBoxShadowValue(normalize(v, "")) {
		if !s.valid {
			return false
		}
	}
	return true
}

func isColor(v string) bool {
	colors := 0
	for _, part := range splitAtTopLevelOnly(v, "_") {
		part = normalize(part, "")
		if strings.HasPrefix(part, "var(") {
			continue
		}
		if parseColor(part, true) != nil {
			colors++
			continue
		}
		return false
	}
	return colors > 0
}

func isImage(v string) bool {
	images := 0
	for _, part := range splitAtTopLevelOnly(v, ",") {
		part = normalize(part, "")
		if strings.HasPrefix(part, "var(") {
			continue
		}
		if isURL(part) || isGradient(part) || strings.HasPrefix(part, "element(") || strings.HasPrefix(part, "image(") ||
			strings.HasPrefix(part, "cross-fade(") || strings.HasPrefix(part, "image-set(") {
			images++
			continue
		}
		return false
	}
	return images > 0
}

var gradientTypes = []string{"conic-gradient", "linear-gradient", "radial-gradient",
	"repeating-conic-gradient", "repeating-linear-gradient", "repeating-radial-gradient"}

func isGradient(v string) bool {
	v = normalize(v, "")
	for _, t := range gradientTypes {
		if strings.HasPrefix(v, t+"(") {
			return true
		}
	}
	return false
}

func isPosition(v string) bool {
	positions := 0
	for _, part := range splitAtTopLevelOnly(v, "_") {
		part = normalize(part, "")
		if strings.HasPrefix(part, "var(") {
			continue
		}
		switch part {
		case "center", "top", "right", "bottom", "left":
			positions++
			continue
		}
		if isLength(part) || isPercentage(part) {
			positions++
			continue
		}
		return false
	}
	return positions > 0
}

var quotedFamilyRe = lazyregexp.New(`'[^"']+'|"[^"']+"`)

func isFamilyName(v string) bool {
	fonts := 0
	for _, part := range splitAtTopLevelOnly(v, ",") {
		part = normalize(part, "")
		if strings.HasPrefix(part, "var(") {
			continue
		}
		if strings.Contains(part, " ") && !quotedFamilyRe.MatchString(part) {
			return false
		}
		if part != "" && part[0] >= '0' && part[0] <= '9' {
			return false
		}
		fonts++
	}
	return fonts > 0
}

var genericNames = map[string]bool{"serif": true, "sans-serif": true, "monospace": true, "cursive": true,
	"fantasy": true, "system-ui": true, "ui-serif": true, "ui-sans-serif": true, "ui-monospace": true,
	"ui-rounded": true, "math": true, "emoji": true, "fangsong": true}

func isGenericName(v string) bool { return genericNames[v] }

func isAbsoluteSize(v string) bool {
	switch v {
	case "xx-small", "x-small", "small", "medium", "large", "x-large", "xx-large", "xxx-large":
		return true
	}
	return false
}

func isRelativeSize(v string) bool { return v == "larger" || v == "smaller" }

func isBackgroundSize(v string) bool {
	for _, part := range splitAtTopLevelOnly(v, ",") {
		var sizes []string
		for _, s := range splitAtTopLevelOnly(part, "_") {
			if s != "" {
				sizes = append(sizes, s)
			}
		}
		if len(sizes) == 1 && (sizes[0] == "cover" || sizes[0] == "contain") {
			continue
		}
		if len(sizes) != 1 && len(sizes) != 2 {
			return false
		}
		for _, s := range sizes {
			if !(isLength(s) || isPercentage(s) || s == "auto") {
				return false
			}
		}
	}
	return true
}

// ---- box shadow ----

type boxShadow struct {
	raw, keyword, x, y, blur, spread, color string
	unknown                                 []string
	valid                                   bool
}

var shadowLengthRe = lazyregexp.New(jsRe(`^-?(\d+|\.\d+)(.*?)$`))

func parseBoxShadowValue(input string) []*boxShadow {
	var out []*boxShadow
	for _, sh := range splitAtTopLevelOnly(input, ",") {
		value := jsTrim(sh)
		r := &boxShadow{raw: value}
		seen := map[string]bool{}
		for _, part := range splitSpacesOutsideParens(value) {
			switch {
			case !seen["KEYWORD"] && (part == "inset" || part == "inherit" || part == "initial" || part == "revert" || part == "unset"):
				r.keyword = part
				seen["KEYWORD"] = true
			case shadowLengthRe.MatchString(part):
				switch {
				case !seen["X"]:
					r.x = part
					seen["X"] = true
				case !seen["Y"]:
					r.y = part
					seen["Y"] = true
				case !seen["BLUR"]:
					r.blur = part
					seen["BLUR"] = true
				case !seen["SPREAD"]:
					r.spread = part
					seen["SPREAD"] = true
				}
			default:
				if r.color == "" {
					r.color = part
				} else {
					r.unknown = append(r.unknown, part)
				}
			}
		}
		r.valid = r.x != "" && r.y != ""
		out = append(out, r)
	}
	return out
}

func formatBoxShadowValue(shadows []*boxShadow) string {
	parts := make([]string, len(shadows))
	for i, s := range shadows {
		if !s.valid {
			parts[i] = s.raw
			continue
		}
		var p []string
		for _, x := range []string{s.keyword, s.x, s.y, s.blur, s.spread, s.color} {
			if x != "" {
				p = append(p, x)
			}
		}
		parts[i] = strings.Join(p, " ")
	}
	return strings.Join(parts, ", ")
}

// ---- color ----

type parsedColor struct {
	mode     string
	color    []string
	alpha    string
	hasAlpha bool
}

var (
	cValue    = `(?:\d+|\d*\.\d+)%?`
	cSep      = `(?:\s*,\s*|\s+)`
	cAlphaSep = `\s*[,/]\s*`
	cCustom   = `var\(--(?:[^ )]*?)(?:,(?:[^ )]*?|var\(--[^ )]*?\)))?\)`
	rgbRe     = lazyregexp.New(jsRe(`^(rgba?)\(\s*(` + cValue + `|` + cCustom + `)(?:` + cSep + `(` + cValue + `|` + cCustom + `))?(?:` + cSep + `(` + cValue + `|` + cCustom + `))?(?:` + cAlphaSep + `(` + cValue + `|` + cCustom + `))?\s*\)$`))
	hslRe     = lazyregexp.New(jsRe(`^(hsla?)\(\s*((?:` + cValue + `)(?:deg|rad|grad|turn)?|` + cCustom + `)(?:` + cSep + `(` + cValue + `|` + cCustom + `))?(?:` + cSep + `(` + cValue + `|` + cCustom + `))?(?:` + cAlphaSep + `(` + cValue + `|` + cCustom + `))?\s*\)$`))
	varOnlyRe = lazyregexp.New(jsRe(`^var\(.*?\)$`))
)

// hexParts returns the three or four numbers of a colour such as #a1b2c3 or #abc8, or nil.
func hexParts(value string) (parts []int) {
	digits, ok := strings.CutPrefix(value, "#")
	if !ok {
		return nil
	}
	n, err := strconv.ParseUint(digits, 16, 32)
	if err != nil {
		return nil
	}
	switch len(digits) {
	case 3, 4:
		for i := len(digits) - 1; i >= 0; i-- {
			parts = append(parts, int(n>>(4*i)&0xf*0x11))
		}
	case 6, 8:
		for i := len(digits)/2 - 1; i >= 0; i-- {
			parts = append(parts, int(n>>(8*i)&0xff))
		}
	}
	return parts
}

func parseColor(value string, loose bool) *parsedColor {
	value = jsTrim(value)
	if value == "transparent" {
		return &parsedColor{mode: "rgb", color: []string{"0", "0", "0"}, alpha: "0", hasAlpha: true}
	}
	if c, ok := culori.Names[value]; ok {
		return &parsedColor{mode: "rgb", color: []string{strconv.Itoa(c[0]), strconv.Itoa(c[1]), strconv.Itoa(c[2])}}
	}
	if parts := hexParts(value); parts != nil {
		pc := &parsedColor{mode: "rgb"}
		for _, n := range parts[:3] {
			pc.color = append(pc.color, strconv.Itoa(n))
		}
		if len(parts) == 4 {
			pc.alpha = jsmath.Format(float64(parts[3]) / 255)
			pc.hasAlpha = true
		}
		return pc
	}
	var m []string
	switch {
	case strings.HasPrefix(value, "rgb"):
		m = rgbRe.FindStringSubmatch(value)
	case strings.HasPrefix(value, "hsl"):
		m = hslRe.FindStringSubmatch(value)
	}
	if m == nil {
		return nil
	}
	var color []string
	for _, x := range m[2:5] {
		if x != "" {
			color = append(color, x)
		}
	}
	if len(color) == 2 && strings.HasPrefix(color[0], "var(") {
		return &parsedColor{mode: m[1], color: []string{color[0]}, alpha: color[1], hasAlpha: true}
	}
	if !loose && len(color) != 3 {
		return nil
	}
	if len(color) < 3 {
		anyVar := false
		for _, c := range color {
			if varOnlyRe.MatchString(c) {
				anyVar = true
			}
		}
		if !anyVar {
			return nil
		}
	}
	return &parsedColor{mode: m[1], color: color, alpha: m[5], hasAlpha: m[5] != ""}
}

func formatColor(c *parsedColor) string {
	if c.mode == "rgba" || c.mode == "hsla" {
		s := c.mode + "(" + strings.Join(c.color, ", ")
		if c.hasAlpha {
			s += ", " + c.alpha
		}
		return s + ")"
	}
	s := c.mode + "(" + strings.Join(c.color, " ")
	if c.hasAlpha {
		s += " / " + c.alpha
	}
	return s + ")"
}

// parseColorFormat turns "...<alpha-value>..." strings into a colour function.
func parseColorFormat(v any) any {
	if s, ok := v.(string); ok && strings.Contains(s, "<alpha-value>") {
		return ColorFunc(func(o ColorOptions) (any, error) {
			alpha := "1"
			if o.OpacityValue != nil {
				alpha = jsString(o.OpacityValue)
			}
			return strings.ReplaceAll(s, "<alpha-value>", alpha), nil
		})
	}
	return v
}

// colorFunc returns the function that a colour is, if it is one: a [ColorFunc] in the theme, and a
// [ConfigFunc] in the values that a plugin in a config gives its utilities.
func colorFunc(v any) (ColorFunc, bool) {
	switch f := v.(type) {
	case ColorFunc:
		return f, true
	case ConfigFunc:
		return func(o ColorOptions) (c any, err error) {
			defer catchBuildError(&err)
			a := &FuncArgs{ColorOptions: o}
			if o.own != nil {
				a.Theme = noTheme
			}
			return f(a), nil
		}, true
	}
	return nil, false
}

// toColorValue calls a color function with no options.
func toColorValue(v any) any {
	if f, ok := colorFunc(v); ok {
		return f.call(ColorOptions{})
	}
	return v
}

// withAlphaValue returns color with alpha applied, or def when it isn't a
// colour it can parse. nil is undefined.
func withAlphaValue(color, alpha, def any) any {
	if f, ok := colorFunc(color); ok {
		return f.call(ColorOptions{OpacityValue: alpha})
	}
	s, ok := color.(string)
	if !ok {
		return def
	}
	p := parseColor(s, true)
	if p == nil {
		return def
	}
	p.alpha = jsString(alpha)
	p.hasAlpha = true
	return formatColor(p)
}

// withAlphaVariable builds the declarations for a color utility.
func withAlphaVariable(color any, properties []string, variable string) *Obj {
	o := &Obj{}
	if f, ok := colorFunc(color); ok {
		o.Set(variable, "1")
		for _, p := range properties {
			o.Set(p, f.call(ColorOptions{OpacityVariable: variable, OpacityValue: "var(" + variable + ", 1)"}))
		}
		return o
	}
	s := jsString(color)
	p := parseColor(s, false)
	if p == nil || p.hasAlpha {
		for _, pr := range properties {
			o.Set(pr, color)
		}
		return o
	}
	o.Set(variable, "1")
	for _, pr := range properties {
		p.alpha = "var(" + variable + ", 1)"
		p.hasAlpha = true
		o.Set(pr, formatColor(p))
	}
	return o
}

// flattenColorPalette flattens nested color objects into "red-500" keys.
func flattenColorPalette(colors any) *Obj {
	out := &Obj{}
	for _, color := range forIn(colors) {
		switch color.v.(type) {
		case *Obj, []any:
			for n, v := range flattenColorPalette(color.v).All() {
				key := color.k
				if n != "DEFAULT" {
					key += "-" + n
				}
				out.Set(key, v)
			}
		default:
			out.Set(color.k, color.v)
		}
	}
	return out
}

var negNumRe = lazyregexp.New(`^[+-]?(\d+|\d*\.\d+)(e[+-]?\d+)?(%|\w+)?$`)

// negateValue returns the negated value, ok=false for undefined.
func negateValue(v any) (string, bool) {
	if _, ok := colorFunc(v); ok {
		return "", false
	}
	s := jsString(v)
	if s == "0" {
		return "0", true
	}
	if negNumRe.MatchString(s) {
		if strings.HasPrefix(s, "-") {
			return s[1:], true
		}
		if strings.HasPrefix(s, "+") {
			return "-" + s[1:], true
		}
		return "-" + s, true
	}
	for _, fn := range []string{"var", "calc", "min", "max", "clamp"} {
		if strings.Contains(s, fn+"(") {
			return "calc(" + s + " * -1)", true
		}
	}
	return "", false
}

// isSyntacticallyValidPropertyValue checks brackets/quotes balance and no top-level ':'.
func isSyntacticallyValidPropertyValue(value string) bool {
	var stack []byte
	inQuotes := false
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c == ':' && !inQuotes && len(stack) == 0 {
			return false
		}
		prevBackslash := i > 0 && value[i-1] == '\\'
		if (c == '"' || c == '\'' || c == '`') && !prevBackslash {
			inQuotes = !inQuotes
		}
		if inQuotes {
			continue
		}
		if prevBackslash {
			continue
		}
		switch c {
		case '{', '[', '(':
			stack = append(stack, c)
		case '}', ']', ')':
			want := map[byte]byte{'}': '{', ']': '[', ')': '('}[c]
			if len(stack) == 0 {
				return false
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if top != want {
				return false
			}
		}
	}
	return len(stack) == 0
}

// transformsTheme reports whether transformThemeValue has a rule of its own for a section.
func transformsTheme(section string) bool {
	switch section {
	case "fontSize", "outline", "fontFamily",
		"boxShadow", "transitionProperty", "transitionDuration", "transitionDelay",
		"transitionTimingFunction", "backgroundImage", "backgroundSize", "backgroundColor", "cursor", "animation",
		"gridTemplateColumns", "gridTemplateRows", "objectPosition":
		return true
	}
	return false
}

// transformThemeValue mirrors util/transformThemeValue for the given section.
// opts goes to a colour function; the sections with a rule of their own pass
// it nothing.
func (postcss postcssVersion) transformThemeValue(section string, v any, opts ColorOptions) any {
	switch v.(type) {
	case ColorFunc, ConfigFunc:
		if transformsTheme(section) {
			opts = ColorOptions{}
		}
		v, _ = callColor(v, opts)
	}
	switch section {
	case "fontSize", "outline":
		if a, ok := v.([]any); ok {
			if len(a) == 0 {
				return nil
			}
			return a[0]
		}
		return v
	case "fontFamily":
		fam := v
		if a, ok := v.([]any); ok && len(a) > 1 && isPlainObject(a[1]) {
			fam = a[0]
		}
		if a, ok := fam.([]any); ok {
			parts := make([]string, len(a))
			for i, x := range a {
				parts[i] = jsString(x)
			}
			return strings.Join(parts, ", ")
		}
		return fam
	case "boxShadow", "transitionProperty", "transitionDuration", "transitionDelay",
		"transitionTimingFunction", "backgroundImage", "backgroundSize", "backgroundColor", "cursor", "animation":
		if a, ok := v.([]any); ok {
			parts := make([]string, len(a))
			for i, x := range a {
				parts[i] = jsString(x)
			}
			return strings.Join(parts, ", ")
		}
		return v
	case "gridTemplateColumns", "gridTemplateRows", "objectPosition":
		if s, ok := v.(string); ok {
			return strings.Join(postcss.comma(s), " ")
		}
		return v
	}
	return v
}

func debugf(format string, a ...any) string { return fmt.Sprintf(format, a...) }
