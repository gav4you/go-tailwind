package tailwind4

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Corrections of Tailwind's known mistakes, for a stylesheet with
//
//	@import "go4wind/fixes.css";
//
// Without it the CSS stays that of Tailwind, mistakes and all.
//
// Most corrections are ported from pull requests for Tailwind that were still open when
// 4.3.5 was its newest version. A `#20886` in a comment is the number of such a pull request, or
// of an issue when nobody had a correction yet. When Tailwind releases one of them, its
// condition goes away here, and the CSS gets that of Tailwind again.

// corrections is what a stylesheet imports for them, with or without ".css". There is no
// such file. It only sets fixes.
const corrections = "go4wind/fixes"

// fixes says whether the known mistakes of Tailwind are corrected.
type fixes struct{ corrected bool }

// ---- Names in capital letters: #20738 ----
//
// CSS doesn't care about the case of what it defines itself: `@MEDIA` is `@media`, and `CALC()`
// is `calc()`. So these are written in lower case where a stylesheet, a class name or a plugin
// is read, and all that comes after it can compare them as they are.

// wideKeyword writes the value of a declaration in lower case when it is a keyword that each
// property has. Such a keyword is always the whole value.
func (f fixes) wideKeyword(value string) string {
	if f.corrected && isWideKeyword(value) {
		return lowerLetters(value)
	}
	return value
}

// lowerLetters writes A to Z in lower case and keeps all other characters.
func lowerLetters(s string) string {
	i := strings.IndexFunc(s, func(r rune) bool { return r >= 'A' && r <= 'Z' })
	if i < 0 {
		return s
	}
	b := []byte(s)
	for ; i < len(b); i++ {
		if isUpper(b[i]) {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}

// atRuleName writes the name of the at-rule in lower case that a variant starts with, as in
// `@MEDIA print`. It returns other selectors as they are.
func (f fixes) atRuleName(selector string) string {
	if !f.corrected || !strings.HasPrefix(selector, "@") {
		return selector
	}
	end := strings.IndexAny(selector, " \t\n\r\f({")
	if end < 0 {
		end = len(selector)
	}
	return lowerLetters(selector[:end]) + selector[end:]
}

// camelCaseFunctions are the functions that CSS writes with a capital letter.
var camelCaseFunctions = map[string]string{
	"rotatex":    "rotateX",
	"rotatey":    "rotateY",
	"rotatez":    "rotateZ",
	"scalex":     "scaleX",
	"scaley":     "scaleY",
	"scalez":     "scaleZ",
	"skewx":      "skewX",
	"skewy":      "skewY",
	"translatex": "translateX",
	"translatey": "translateY",
	"translatez": "translateZ",
}

// functionName returns the name of a function as CSS writes it. It is not for one that starts
// with `--`: those names are the project's own.
func functionName(name string) string {
	name = lowerLetters(name)
	if camelCase, ok := camelCaseFunctions[name]; ok {
		return camelCase
	}
	return name
}

// charAt is charCodeAt for ASCII: -1 behind the end.
func charAt(s string, i int) int {
	if i < len(s) {
		return int(s[i])
	}
	return -1
}

// isDashed reports whether the name at i starts with `--`. An escape in the place of one of
// them counts as one.
func isDashed(s string, i int) bool {
	c := charAt(s, i)
	if c != '-' {
		return c == '\\'
	}
	c = charAt(s, i+1)
	return c == '-' || c == '\\'
}

// functionNameStart returns where the name of a function starts in the letters before its `(`.
// A name can't start with a number, so a `-` after one is a minus: the name in `1px-calc(` is
// calc. It returns end when there is no name.
func functionNameStart(s string, start, end int) int {
	for i := start; i < end; {
		c := charAt(s, i)
		if c == '-' { // of a number, as in -1px
			c = charAt(s, i+1)
		}
		if c >= 0 && (c < '0' || c > '9') {
			return i
		}
		dash := strings.IndexByte(slice(s, i+1, end), '-')
		if dash < 0 {
			return end
		}
		i += 1 + dash + 1
	}
	return end
}

func hasUpper(s string) bool {
	for i := 0; i < len(s); i++ {
		if isUpper(s[i]) {
			return true
		}
	}
	return false
}

// lowerFunctionName does it for all that a value has before a `(`, which can be more than the
// name. In a value that is not decoded yet a `_` can become a space, so only what comes after
// the last one is changed.
func lowerFunctionName(value string) string {
	if !hasUpper(value) {
		return value
	}
	name, part := 0, 0 // where the name starts, and what comes after its last `_`
	isUpperCase := false
	for i := 0; i < len(value); i++ {
		switch c := value[i]; {
		case isUpper(c):
			isUpperCase = true
		case c == '\\':
			i++
			isUpperCase = isUpperCase || i < len(value) && isUpper(value[i])
		case c == '_':
			part, isUpperCase = i+1, false
		case !isIdentByte(c):
			name, part, isUpperCase = i+1, i+1, false
		}
	}
	if !isUpperCase {
		return value
	}
	start := functionNameStart(value, part, len(value))
	if isDashed(value, name) || isDashed(value, start) {
		return value
	}
	return value[:start] + functionName(value[start:])
}

// functionNames does it for each function in a value between brackets, before that is
// checked and decoded: the `_` in a `url(…)` stays as it is.
func (f fixes) functionNames(input string) string {
	if !f.corrected || strings.IndexByte(input, '(') < 0 || !hasUpper(input) {
		return input
	}
	var b strings.Builder
	last := 0
	start, isUpperCase := -1, false // of the name that is being read
	for i := 0; i < len(input); i++ {
		c := input[i]
		switch {
		case isUpper(c):
			if start < 0 {
				start = i
			}
			isUpperCase = true
		case c == '(':
			if isUpperCase {
				if name := functionNameStart(input, start, i); !isDashed(input, name) {
					b.WriteString(input[last:name])
					b.WriteString(functionName(input[name:i]))
					last = i
				}
			}
			start, isUpperCase = -1, false
		case c == '\\':
			if start < 0 {
				start = i
			}
			i++
			isUpperCase = isUpperCase || i < len(input) && isUpper(input[i])
		case c == '\'' || c == '"':
			i = skipString(input, i)
			start, isUpperCase = -1, false
		case c != '_' && isIdentByte(c):
			if start < 0 {
				start = i
			}
		default:
			start, isUpperCase = -1, false
		}
	}
	return b.String() + input[last:]
}

// nameEnd returns where the name ends that starts at i.
func nameEnd(s string, i int) int {
	for i < len(s) {
		if s[i] == '\\' {
			i += 2
		} else if isIdentByte(s[i]) {
			i++
		} else {
			break
		}
	}
	return min(i, len(s))
}

// lowerPseudoName does it for a selector that starts with the name of a pseudo-class or a
// pseudo-element.
func lowerPseudoName(selector string) string {
	name := len(selector) - len(strings.TrimLeft(selector, ":"))
	if isDashed(selector, name) {
		return selector
	}
	end := nameEnd(selector, name)
	return lowerLetters(selector[:end]) + selector[end:]
}

// lowerNth does it for what `:nth-child()` and the like have between their brackets, and
// says where the `of` is in it, or -1. What comes after the `of` is a selector.
func lowerNth(contents string) (string, int) {
	isSpace := func(i int) bool {
		return i >= 0 && i < len(contents) && strings.IndexByte(" \t\n\r\f", contents[i]) >= 0
	}
	lower := lowerLetters(contents)
	of := strings.Index(lower, "of")
	switch {
	case of < 0:
		return lower, of
	case isSpace(of-1) && isSpace(of+2):
		return lower[:of+3] + contents[of+3:], of
	}
	return contents, -1 // it is part of something else
}

// numberWithUnit is a number with an exponent and a unit. A unit such as `--foo` is the
// project's own.
var numberWithUnit = lazyregexp.New(`^[+-]?(?:\d*\.\d+|\d+)(?:[eE][+-]?\d+)?(?:[a-zA-Z][a-zA-Z\d-]*)?$`)

// units writes the units and exponents of numbers in lower case, and the schemes of
// addresses. It is for the value of a declaration that is not a variable.
func (f fixes) units(input string) string {
	if !f.corrected || !hasUpper(input) {
		return input
	}
	return urlSchemes(lowerUnits(input))
}

func lowerUnits(input string) string {
	if !hasUpperAfterDigit(input) {
		return input
	}
	ast, changed := fixes{true}.parseValue(input), false
	walk(&ast, func(n *valueNode, _ *visit[*valueNode]) valueAction {
		switch {
		case n.isFunction("url"):
			return valueAction{kind: walkSkip}
		case n.kind == wordValue && hasUpper(n.value) && numberWithUnit.MatchString(n.value):
			n.value, changed = lowerLetters(n.value), true
		}
		return valueAction{}
	}, nil)
	if !changed {
		return input
	}
	return valueToCSS(ast)
}

// hasUpperAfterDigit reports whether there can be a number with a capital letter.
func hasUpperAfterDigit(input string) bool {
	afterDigit := false
	for i := 0; i < len(input); i++ {
		switch c := input[i]; {
		case isUpper(c):
			if afterDigit {
				return true
			}
		case isDigit(c):
			afterDigit = true
		case !isLower(c) && c != '-':
			afterDigit = false
		}
	}
	return false
}

func urlSchemes(input string) string {
	if !strings.Contains(input, "url(") || !hasUpper(input) {
		return input
	}
	ast, changed := fixes{true}.parseValue(input), false
	walk(&ast, func(n *valueNode, _ *visit[*valueNode]) valueAction {
		if !n.isFunction("url") {
			return valueAction{}
		}
		url, quote := valueToCSS(n.nodes), ""
		if strings.HasPrefix(url, `"`) || strings.HasPrefix(url, "'") {
			quote = url[:1]
		}
		if lower := quote + (fixes{true}).urlScheme(url[len(quote):]); lower != url {
			n.nodes, changed = []*valueNode{word(lower)}, true
		}
		return valueAction{kind: walkSkip}
	}, nil)
	if !changed {
		return input
	}
	return valueToCSS(ast)
}

// urlScheme writes the scheme of an address in lower case, as in `HTTPS://example.com/A.png`.
// The rest of one can mean something else then. A single letter is a drive of Windows.
func (f fixes) urlScheme(url string) string {
	if !f.corrected {
		return url
	}
	for i := 0; i < len(url); i++ {
		switch c := url[i]; {
		case isUpper(c) || isLower(c):
		case c == ':' && i > 1:
			return lowerLetters(url[:i]) + url[i:]
		case i == 0 || !isDigit(c) && c != '+' && c != '-' && c != '.':
			return url
		}
	}
	return url
}

// withoutImportant takes the `!important` off the end of a value. With the corrections it
// can have capital letters, and space after the `!`.
func (f fixes) withoutImportant(value string) (string, bool) {
	const important = "important"
	i := len(value) - len(important)
	if i < 1 || !(value[i:] == important || f.corrected && strings.EqualFold(value[i:], important)) {
		return value, false
	}
	rest := value[:i]
	if f.corrected {
		rest = strings.TrimRight(rest, " \t\n\r\f")
	}
	rest, ok := strings.CutSuffix(rest, "!")
	return rest, ok
}

// asWritten returns the name of a function to compare it. Tailwind itself reads some of
// them in any case.
func (f fixes) asWritten(name string) string {
	if f.corrected {
		return name
	}
	return asciiLower(name)
}

// ---- Values ----

// hasVariable reports whether something in a value can be a `var(…)`: #20887.
func (f fixes) hasVariable(value string) bool {
	return strings.Contains(value, "var(") || f.corrected && strings.Contains(asciiLower(value), "var(")
}

// usedVariable returns the variable of the theme that a name from a file of the project uses.
// `VAR(--x)` is in the names that package scanner finds, but Tailwind doesn't see it: #20887.
func (f fixes) usedVariable(name string) (variable string, ok bool) {
	if f.corrected && len(name) > len("var()") && strings.EqualFold(name[:len("var(")], "var(") && name[len(name)-1] == ')' {
		name = name[len("var(") : len(name)-1]
	}
	return name, strings.HasPrefix(name, "--")
}

// percentage is what stands for an opacity such as 0.07. Multiplied by 100 that is
// 7.000000000000001, of which nobody needs the last digit: #20788.
func (f fixes) percentage(opacity float64) string {
	percent := opacity * 100
	if f.corrected {
		percent = toNumber(jsmath.ToFixed(percent, 10))
	}
	return numberString(percent) + "%"
}

// calls reports whether what comes before a `(` ends with the name of a function: after a
// `_`, which becomes a space, or after an operator, as in `2*var(--col_width)`: #20853.
func calls(value, name string) bool {
	start := len(value) - len(name)
	switch {
	case name == "var" && !strings.HasSuffix(lowerLetters(value), name),
		name != "var" && !strings.HasSuffix(value, name):
		return false
	case start == 0 || value[start-1] == '_':
		return true
	case value[start-1] != '-':
		return !isIdentByte(value[start-1])
	}
	// A `-` is a minus, unless it is part of a name such as `--my-var`
	ident := start - 1
	for ident > 0 && isIdentByte(value[ident-1]) {
		ident--
	}
	return !strings.HasPrefix(value[ident:], "--")
}

// ---- Keyframes ----

// keyframesName is the name of an animation: `@keyframes "spin"`, `@keyframes spin` and
// `@keyframes sp\69n` have the same.
func keyframesName(params string) string {
	if n := len(params); n > 1 && (params[0] == '"' || params[0] == '\'') && params[n-1] == params[0] &&
		!strings.ContainsAny(params, "\n\r\u2028\u2029") {
		params = params[1 : n-1]
	}
	return unescape(params)
}

func hasDeclarations(nodes []*node) bool {
	return slices.ContainsFunc(nodes, func(n *node) bool {
		return n.kind == declarationNode || hasDeclarations(n.nodes)
	})
}

// ---- Base styles ----

// htmlElements are those of HTML that a browser shows, with the old ones that it still knows.
// Those of web components have names of their own.
const htmlElements = `a, abbr, acronym, address, article, aside, audio, b, bdi, bdo, big, blockquote, body,
button, canvas, caption, center, cite, code, col, colgroup, data, dd, del, details, dfn,
dialog, dir, div, dl, dt, em, embed, fieldset, figcaption, figure, font, footer, form,
frame, frameset, h1, h2, h3, h4, h5, h6, header, hgroup, hr, html, i, iframe, img,
input, ins, kbd, label, legend, li, listing, main, map, mark, marquee, menu, meter, nav,
nobr, noscript, object, ol, optgroup, option, output, p, picture, plaintext, pre,
progress, q, rb, rp, rt, rtc, ruby, s, samp, search, section, select, selectedcontent,
slot, small, span, strike, strong, sub, summary, sup, svg, table, tbody, td, textarea,
tfoot, th, thead, time, tr, tt, u, ul, var, video, xmp`

// baseFixes are the corrections of Tailwind's base styles: what is there, and what takes its
// place.
var baseFixes = [][2]string{
	// Styles of the page win against those that a web component has for itself with `:host`,
	// also when they are for `*`: #15864. So only the elements of HTML lose their margins. Not
	// the parts of a formula either, which is MathML: a matrix needs its space.
	{`::file-selector-button {
  box-sizing: border-box; /* 1 */
  margin: 0; /* 2 */`, `::file-selector-button {
  box-sizing: border-box; /* 1 */
}

:where(` + htmlElements + `),
::after,
::before,
::backdrop,
::file-selector-button {
  margin: 0; /* 2 */`},

	// The browser's own background of a field is what tells it from the page: #17646. As in
	// version 3, only buttons lose it.
	{`
  background-color: transparent; /* 3 */`, ``},
	{`
  appearance: button;`, `
  appearance: button;
  background-color: transparent;`},

	// Firefox shows the caption of a table that is only there for screen readers: #20521
	{`
  border-collapse: collapse; /* 3 */
}`, `
  border-collapse: collapse; /* 3 */
}

caption {
  clip-path: inherit;
}`},

	// The browser puts these in the middle: #17593, #17945
	{`
::-webkit-outer-spin-button {
  height: auto;
}`, `
::-webkit-outer-spin-button {
  height: auto;
}

[popover],
dialog {
  margin: auto;
}`},
}

// baseStyles corrects a stylesheet of Tailwind that is built in. Its index.css has the base
// styles too, in a layer.
func (f fixes) baseStyles(css string) string {
	if !f.corrected {
		return css
	}
	for _, fix := range baseFixes {
		for _, indent := range []string{"\n", "\n  "} {
			css = strings.Replace(css, strings.ReplaceAll(fix[0], "\n", indent), strings.ReplaceAll(fix[1], "\n", indent), 1)
		}
	}
	return css
}
