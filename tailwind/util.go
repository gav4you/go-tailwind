package tailwind

// Ports of tailwindcss 3.4.17 src/util/* helpers (MIT, see LICENSE.tailwindcss).

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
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
				parts = append(parts, input[last:i])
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

// listComma is postcss list.comma.
func listComma(s string) []string {
	var out []string
	cur := strings.Builder{}
	func_ := 0
	var quote byte
	escape := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		split := false
		if escape {
			escape = false
		} else if c == '\\' {
			escape = true
		} else if quote != 0 {
			if c == quote {
				quote = 0
			}
		} else if c == '"' || c == '\'' {
			quote = c
		} else if c == '(' {
			func_++
		} else if c == ')' {
			if func_ > 0 {
				func_--
			}
		} else if func_ == 0 && c == ',' {
			split = true
		}
		if split {
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
		} else {
			cur.WriteByte(c)
		}
	}
	out = append(out, strings.TrimSpace(cur.String()))
	return out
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

var urlPartRe = regexp.MustCompile(`url\(.*?\)`)
var urlWholeRe = regexp.MustCompile(`^url\(.*?\)$`)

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
		value = strings.TrimSpace(value)
	}
	return normalizeMathOperatorSpacing(value)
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

var mathFnRe = regexp.MustCompile(`(calc|min|max|clamp)\(.+\)`)

var preventFormattingKeywords = []string{
	"min-content", "max-content", "fit-content",
	"safe-area-inset-top", "safe-area-inset-right", "safe-area-inset-bottom", "safe-area-inset-left",
	"titlebar-area-x", "titlebar-area-y", "titlebar-area-width", "titlebar-area-height",
	"keyboard-inset-top", "keyboard-inset-right", "keyboard-inset-bottom", "keyboard-inset-left",
	"keyboard-inset-width", "keyboard-inset-height",
	"radial-gradient", "linear-gradient", "conic-gradient", "repeating-radial-gradient",
	"repeating-linear-gradient", "repeating-conic-gradient",
	"anchor-size",
}

var spaceRunRe = regexp.MustCompile(`\s+`)

func normalizeMathOperatorSpacing(value string) string {
	return mathFnRe.ReplaceAllStringFunc(value, func(match string) string {
		var result strings.Builder
		lastChar := func() byte {
			t := strings.TrimRight(result.String(), " \t\n\r\f\v")
			if t == "" {
				return 0
			}
			return t[len(t)-1]
		}
		for i := 0; i < len(match); i++ {
			peek := func(w string) bool { return strings.HasPrefix(match[i:], w) }
			consumeUntil := func(chars string) string {
				min := -1
				for _, ch := range []byte(chars) {
					if idx := strings.IndexByte(match[i:], ch); idx >= 0 {
						if min < 0 || i+idx < min {
							min = i + idx
						}
					}
				}
				var r string
				if min < 0 {
					r = match[i:]
				} else {
					r = match[i:min]
				}
				i += len(r) - 1
				return r
			}
			c := match[i]
			if peek("var") {
				result.WriteString(consumeUntil("),"))
				continue
			}
			kw := ""
			for _, k := range preventFormattingKeywords {
				if peek(k) {
					kw = k
					break
				}
			}
			if kw != "" {
				result.WriteString(kw)
				i += len(kw) - 1
				continue
			}
			if peek("theme") {
				result.WriteString(consumeUntil(")"))
				continue
			}
			if peek("[") {
				result.WriteString(consumeUntil("]"))
				continue
			}
			if strings.IndexByte("+-*/", c) >= 0 && strings.IndexByte("(+-*/,", lastChar()) < 0 || (strings.IndexByte("+-*/", c) >= 0 && lastChar() == 0) {
				result.WriteString(" " + string(c) + " ")
			} else {
				result.WriteByte(c)
			}
		}
		return spaceRunRe.ReplaceAllString(result.String(), " ")
	})
}

var attrEqRe = regexp.MustCompile(`=.*`)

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

var cssFnRe = regexp.MustCompile(`^(min|max|clamp|calc)\(.*\)`)

func isCSSFunction(v string) bool { return cssFnRe.MatchString(v) }

func isURL(v string) bool { return strings.HasPrefix(v, "url(") }

// jsNumberValid reports whether JS Number(v) is not NaN.
func jsNumberValid(v string) bool {
	_, ok := jsToNumber(v)
	return ok
}

// jsToNumber converts like JS Number(v).
func jsToNumber(v string) (float64, bool) {
	s := strings.Trim(v, " \t\n\r\f\v\u00a0\ufeff")
	if s == "" {
		return 0, true
	}
	switch s {
	case "Infinity", "+Infinity":
		return math.Inf(1), true
	case "-Infinity":
		return math.Inf(-1), true
	}
	if len(s) > 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X' || s[1] == 'o' || s[1] == 'O' || s[1] == 'b' || s[1] == 'B') {
		base := map[byte]int{'x': 16, 'X': 16, 'o': 8, 'O': 8, 'b': 2, 'B': 2}[s[1]]
		n, err := strconv.ParseUint(s[2:], base, 64)
		return float64(n), err == nil
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-') {
			return 0, false
		}
	}
	if strings.ContainsAny(s, "_") {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			return f, true
		}
		return 0, false
	}
	return f, true
}

func isNumber(v string) bool { return jsNumberValid(v) || isCSSFunction(v) }

func isPercentage(v string) bool {
	return (strings.HasSuffix(v, "%") && isNumber(v[:len(v)-1])) || isCSSFunction(v)
}

// NB: in the JS source the `\.` is inside a template literal, so it is a plain `.`.
var lengthRe = regexp.MustCompile(`^[+-]?[0-9]*.?[0-9]+(?:[eE][+-]?[0-9]+)?(?:cm|mm|Q|in|pc|pt|px|em|ex|ch|rem|lh|rlh|vw|vh|vmin|vmax|vb|vi|svw|svh|lvw|lvh|dvw|dvh|cqw|cqh|cqi|cqb|cqmin|cqmax)$`)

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

var quotedFamilyRe = regexp.MustCompile(`'[^"']+'|"[^"']+"`)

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

var shadowLengthRe = regexp.MustCompile(`^-?(\d+|\.\d+)(.*?)$`)

func parseBoxShadowValue(input string) []*boxShadow {
	var out []*boxShadow
	for _, sh := range splitAtTopLevelOnly(input, ",") {
		value := strings.TrimSpace(sh)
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
	hexRe      = regexp.MustCompile(`(?i)^#([a-f\d]{2})([a-f\d]{2})([a-f\d]{2})([a-f\d]{2})?$`)
	shortHexRe = regexp.MustCompile(`(?i)^#([a-f\d])([a-f\d])([a-f\d])([a-f\d])?$`)
	cValue     = `(?:\d+|\d*\.\d+)%?`
	cSep       = `(?:\s*,\s*|\s+)`
	cAlphaSep  = `\s*[,/]\s*`
	cCustom    = `var\(--(?:[^ )]*?)(?:,(?:[^ )]*?|var\(--[^ )]*?\)))?\)`
	rgbRe      = regexp.MustCompile(`^(rgba?)\(\s*(` + cValue + `|` + cCustom + `)(?:` + cSep + `(` + cValue + `|` + cCustom + `))?(?:` + cSep + `(` + cValue + `|` + cCustom + `))?(?:` + cAlphaSep + `(` + cValue + `|` + cCustom + `))?\s*\)$`)
	hslRe      = regexp.MustCompile(`^(hsla?)\(\s*((?:` + cValue + `)(?:deg|rad|grad|turn)?|` + cCustom + `)(?:` + cSep + `(` + cValue + `|` + cCustom + `))?(?:` + cSep + `(` + cValue + `|` + cCustom + `))?(?:` + cAlphaSep + `(` + cValue + `|` + cCustom + `))?\s*\)$`)
	varOnlyRe  = regexp.MustCompile(`^var\(.*?\)$`)
)

func parseColor(value string, loose bool) *parsedColor {
	value = strings.TrimSpace(value)
	if value == "transparent" {
		return &parsedColor{mode: "rgb", color: []string{"0", "0", "0"}, alpha: "0", hasAlpha: true}
	}
	if c, ok := namedColors[value]; ok {
		return &parsedColor{mode: "rgb", color: []string{strconv.Itoa(c[0]), strconv.Itoa(c[1]), strconv.Itoa(c[2])}}
	}
	hexv := value
	if m := shortHexRe.FindStringSubmatch(value); m != nil {
		a := ""
		if m[4] != "" {
			a = m[4] + m[4]
		}
		hexv = "#" + m[1] + m[1] + m[2] + m[2] + m[3] + m[3] + a
	}
	if m := hexRe.FindStringSubmatch(hexv); m != nil {
		p := func(h string) string { n, _ := strconv.ParseInt(h, 16, 64); return strconv.FormatInt(n, 10) }
		pc := &parsedColor{mode: "rgb", color: []string{p(m[1]), p(m[2]), p(m[3])}}
		if m[4] != "" {
			n, _ := strconv.ParseInt(m[4], 16, 64)
			pc.alpha = jsNumber(float64(n) / 255)
			pc.hasAlpha = true
		}
		return pc
	}
	m := rgbRe.FindStringSubmatch(value)
	if m == nil {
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

// toColorValue calls a color function with no options.
func toColorValue(v any) any {
	if f, ok := v.(ColorFunc); ok {
		return f.call(ColorOptions{})
	}
	return v
}

// withAlphaValue returns color with alpha applied, or def when it isn't a
// colour it can parse. nil is undefined.
func withAlphaValue(color, alpha, def any) any {
	if f, ok := color.(ColorFunc); ok {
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
	if f, ok := color.(ColorFunc); ok {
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
	o, ok := colors.(*Obj)
	if !ok {
		return out
	}
	for _, k := range o.Keys {
		v := o.M[k]
		switch x := v.(type) {
		case *Obj:
			sub := flattenColorPalette(x)
			for _, n := range sub.Keys {
				key := k
				if n != "DEFAULT" {
					key = k + "-" + n
				}
				out.Set(key, sub.M[n])
			}
		case []any:
			// arrays are objects in JS: flatten by index
			for i, e := range x {
				out.Set(k+"-"+strconv.Itoa(i), e)
			}
		default:
			out.Set(k, v)
		}
	}
	return out
}

var negNumRe = regexp.MustCompile(`^[+-]?(\d+|\d*\.\d+)(e[+-]?\d+)?(%|\w+)?$`)

// negateValue returns the negated value, ok=false for undefined.
func negateValue(v any) (string, bool) {
	if _, ok := v.(ColorFunc); ok {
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

// transformThemeValue mirrors util/transformThemeValue for the given section.
// opts goes to a colour function; the sections with a rule of their own pass
// it nothing.
func transformThemeValue(section string, v any, opts ColorOptions) any {
	if f, ok := v.(ColorFunc); ok {
		switch section {
		case "fontSize", "outline", "fontFamily",
			"boxShadow", "transitionProperty", "transitionDuration", "transitionDelay",
			"transitionTimingFunction", "backgroundImage", "backgroundSize", "backgroundColor", "cursor", "animation",
			"gridTemplateColumns", "gridTemplateRows", "objectPosition":
			opts = ColorOptions{}
		}
		v = f.call(opts)
	}
	switch section {
	case "fontSize", "outline":
		if a, ok := v.([]any); ok && len(a) > 0 {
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
			return strings.Join(listComma(s), " ")
		}
		return v
	}
	return v
}

func debugf(format string, a ...any) string { return fmt.Sprintf(format, a...) }
