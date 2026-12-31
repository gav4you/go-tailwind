package intellisense

import (
	"cmp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Values says what the values in a stylesheet are for a reader: a size in pixels, a color
// that people know, and what a variable of the theme or calc() stands for.
type Values struct {
	// Variable finds the value of a variable of the theme, by its name with the two
	// hyphens. It is nil with Tailwind 3, which has none.
	Variable func(name string) (value string, ok bool)

	// Others returns the values that a variable has in parts of the page, such as black for
	// "dark" with `@theme dark`. It is nil if there are none.
	Others func(name string) []OtherValue

	// inUse says what a value is with the variables that the project's stylesheet sets, or "".
	// It is nil if the reader has that at hand.
	inUse func(value string) string

	// plains is what plain returned for each value. It is nil where nobody asks for the same
	// again and again.
	plains map[string]string

	Pixels bool    // whether sizes in rem get their pixels
	Root   float64 // how many pixels a rem has, usually 16
}

// OtherValue is the value of a variable for a variant.
type OtherValue struct{ Variant, Value string }

// comment is one that goes into a text.
type comment struct {
	at   int
	text string
}

func withComments(s string, comments []comment) string {
	slices.SortStableFunc(comments, func(a, b comment) int { return cmp.Compare(a.at, b.at) })
	var b strings.Builder
	from := 0
	for _, c := range comments {
		b.WriteString(s[from:c.at] + " /* " + c.text + " */")
		from = c.at
	}
	b.WriteString(s[from:])
	return b.String()
}

// Annotated returns the value of a declaration with comments in it.
func (v *Values) Annotated(value string) string {
	comments := v.themeComments(value)
	if v.Pixels {
		comments = append(comments, v.pixels(value)...)
	}
	return withComments(value, append(comments, colors(value, known)...))
}

// AnnotatedQuery is Annotated for what follows @media or @container.
func (v *Values) AnnotatedQuery(params string) string {
	if !v.Pixels {
		return params
	}
	var comments []comment
	eachWord(params, func(word string, end int) {
		if n, unit, ok := size(word); ok && (unit == "rem" || unit == "em") {
			comments = append(comments, comment{end, jsmath.Format(n*16) + "px"})
		}
	})
	return withComments(params, comments)
}

// AnnotatedSelector is AnnotatedQuery for a selector of a variant that starts with @media
// or @container.
func (v *Values) AnnotatedSelector(selector string) string {
	name, params, ok := strings.Cut(selector, " ")
	if !ok || name != "@media" && name != "@container" {
		return selector
	}
	return name + " " + v.AnnotatedQuery(params)
}

// Inlined returns the value of a declaration as a line of text shows it: with the values
// of the theme in place of its variables, and pixels as comments.
func (v *Values) Inlined(value string) string {
	if v.Variable != nil {
		seen := map[string]bool{}
		inline := func(r reference) (string, bool) {
			if !strings.HasPrefix(r.name, "--") || seen[r.name] {
				return "", false
			}
			value, ok := v.Variable(r.name)
			if !ok {
				return r.fallback, r.hasFallback
			}
			if strings.Contains(value, "var(") {
				seen[r.name] = true
			}
			return value, true
		}
		value = replaceCalc(value, func(expression string, _, _ int) (string, bool) {
			return Evaluate(replaceVariables(expression, true, inline))
		})
		value = replaceVariables(value, true, inline)
	}
	value = strings.TrimSpace(value)
	if v.Pixels {
		value = withComments(value, v.pixels(value))
	}
	return value
}

// themeComments are those for calc() and for the variables of the theme.
func (v *Values) themeComments(value string) (comments []comment) {
	if v.Variable == nil {
		return nil
	}
	with := func(of string) string {
		same := v.inPixels(of)
		if same == of {
			same = known(of)
		}
		if same != of {
			of += " = " + same
		}
		return of
	}
	add := func(at int, of string) bool {
		text := with(of)
		if text != of {
			comments = append(comments, comment{at, text})
		}
		return text != of
	}
	var done [][2]int // where the comment for calc() says it all
	replaceCalc(value, func(expression string, start, end int) (string, bool) {
		inlined := replaceVariables(expression, true, func(r reference) (string, bool) {
			if !strings.HasPrefix(r.name, "--") {
				return "", false
			}
			value, ok := v.Variable(r.name)
			if !ok {
				return "", false
			}
			return replaceCalc(value, func(expression string, _, _ int) (string, bool) { return Evaluate(expression) }), true
		})
		result, ok := Evaluate(inlined)
		if !ok || result == expression {
			return "", false
		}
		done = append(done, [2]int{start, end})
		if !add(end+1, result) {
			comments = append(comments, comment{end + 1, result})
		}
		return "", false
	})
	replaceVariables(value, false, func(r reference) (string, bool) {
		if !strings.HasPrefix(r.name, "--") || slices.ContainsFunc(done, func(d [2]int) bool { return d[0] <= r.start && r.end <= d[1] }) {
			return "", false
		}
		value, ok := v.Variable(r.name)
		if !ok {
			return "", false
		}
		if v.Others != nil {
			if others := v.Others(r.name); len(others) > 0 {
				text := with(value)
				for _, o := range others {
					text += ", " + o.Variant + ": " + with(o.Value)
				}
				comments = append(comments, comment{r.end + 1, text})
				return "", false
			}
		}
		if add(r.end+1, value) {
			return "", false
		}
		value = replaceCalc(value, func(expression string, _, _ int) (string, bool) {
			result, ok := Evaluate(expression)
			if !ok || result == expression {
				return "", false
			}
			return "calc(" + expression + ") ≈ " + result, true
		})
		comments = append(comments, comment{r.end + 1, value})
		return "", false
	})
	return comments
}

// pixels are the comments for the sizes in rem.
func (v *Values) pixels(value string) (comments []comment) {
	if !strings.Contains(value, "rem") {
		return nil
	}
	eachWord(value, func(word string, end int) {
		if n, unit, ok := size(word); ok && unit == "rem" {
			comments = append(comments, comment{end, jsmath.Format(float64(n*v.Root)) + "px"})
		}
	})
	return comments
}

// inPixels has pixels in place of the sizes in rem.
func (v *Values) inPixels(value string) string {
	var b strings.Builder
	from := 0
	for _, c := range v.pixels(value) {
		start := from + strings.LastIndexAny(value[from:c.at], " \t\n\r\f/,:()") + 1
		b.WriteString(value[from:start] + c.text)
		from = c.at
	}
	return b.String() + value[from:]
}

// known is a color in the notation that most people know, #ff0000, or the value itself if
// it is no color or sRGB does not have it.
func known(value string) string {
	c, ok := ReadColor(value)
	if !ok || !c.InRGB() {
		return value
	}
	return c.Hex()
}

// nearly is known with the nearest color that sRGB has.
func nearly(value string) string {
	if c, ok := ReadColor(value); ok && !c.InRGB() {
		return "≈ " + c.Hex()
	}
	return known(value)
}

var colorFunctions = []string{"rgb", "rgba", "hsl", "hsla", "lch", "lab", "oklch", "oklab"}

// colors are the comments for the colors that a value starts with, or that a fallback is. in
// returns another notation for a color, or the same.
func colors(value string, in func(string) string) (comments []comment) {
	if !slices.ContainsFunc(colorFunctions, func(name string) bool { return strings.Contains(value, name) }) {
		return nil
	}
	for i := 0; i < len(value); {
		name, rest := functionName(value[i:])
		switch {
		case value[i] == '"' || value[i] == '\'':
			i = skipString(value, i)
		case rest == 0:
			i++
		case name == "var" || name == "":
			i += rest
		default:
			end := closing(value, i+rest)
			// Without what is only known in the browser: rgb(1 2 3 / var(--opacity))
			if words := argumentsOf(value[i+rest : end]); len(words) > 2 && end < len(value) && slices.Contains(colorFunctions, name) {
				color := name + "(" + strings.Join(words, " ") + ")"
				if same := in(color); same != color {
					comments = append(comments, comment{end + 1, same})
				}
			}
			i = end + 1
		}
	}
	return comments
}

// argumentsOf returns the words in the arguments of a function, without other functions.
func argumentsOf(s string) (words []string) {
	depth, start := 0, 0
	for i := 0; i <= len(s); i++ {
		if i < len(s) && strings.IndexByte(" \t\n\r\f/,:()", s[i]) < 0 {
			continue
		}
		isFunction := i < len(s) && s[i] == '('
		if depth == 0 && start < i && !isFunction {
			words = append(words, s[start:i])
		}
		if isFunction {
			depth++
		} else if i < len(s) && s[i] == ')' {
			depth--
		}
		start = i + 1
	}
	return words
}

// functionName is the name of the function that s starts with, and where its arguments
// start, or 0.
func functionName(s string) (name string, start int) {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '(':
			return s[:i], i + 1
		case c != '-' && c != '_' && (c < '0' || '9' < c) && (c|0x20 < 'a' || 'z' < c|0x20) && c < 0x80:
			return "", 0
		}
	}
	return "", 0
}

// closing is the place of the bracket that closes the function whose arguments start at
// start, or the length of s.
func closing(s string, start int) int {
	for i, depth := start, 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"', '\'':
			i = skipString(s, i) - 1
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return len(s)
}

// skipString returns the place after the string that starts at start.
func skipString(s string, start int) int {
	for i := start + 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case s[start]:
			return i + 1
		}
	}
	return len(s)
}

// eachWord calls f for each part of a value between spaces, commas, colons, slashes and
// brackets, with its end.
func eachWord(value string, f func(word string, end int)) {
	start := -1
	flush := func(end int) {
		if start >= 0 {
			f(value[start:end], end)
		}
		start = -1
	}
	for i := 0; i < len(value); i++ {
		switch c := value[i]; {
		case c == '"' || c == '\'':
			flush(i)
			i = skipString(value, i) - 1
		case c == '/' && strings.HasPrefix(value[i:], "/*"):
			flush(i)
			end := strings.Index(value[i+2:], "*/")
			if end < 0 {
				return
			}
			i += end + 3
		case c == '(' && start >= 0 && strings.EqualFold(value[start:i], "url"):
			start = -1
			i = closing(value, i+1)
		case strings.IndexByte(" \t\n\r\f/,:()*<>=", c) >= 0:
			flush(i)
		case start < 0:
			start = i
		}
	}
	flush(len(value))
}

var sizeRe = lazyregexp.New(`^([+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?)([a-zA-Z]+)$`)

// size reads a number with a unit.
func size(word string) (n float64, unit string, ok bool) {
	m := sizeRe.FindStringSubmatch(word)
	if m == nil {
		return 0, "", false
	}
	return jsmath.Number(m[1]), m[2], true
}

// reference is a use of a variable: var(--name, fallback).
type reference struct {
	name, fallback string
	hasFallback    bool
	start, end     int // of the var(…), without the bracket at its end
}

// maxGrowth is how much longer a value can get by the values of its variables. Those that use each
// other would make it longer and longer.
const maxGrowth = 20_000

// replaceVariables replaces each var() for which replace gives something else. With
// again, it looks at that too.
func replaceVariables(s string, again bool, replace func(reference) (string, bool)) string {
	if !strings.Contains(s, "var(") {
		return s
	}
	type replaced struct {
		at int
		by string
	}
	seen := map[replaced]bool{}
	longest := len(s) + maxGrowth
	for i := 0; i < len(s) && len(s) < longest; i++ {
		if !strings.HasPrefix(s[i:], "var(") {
			continue
		}
		depth, comma := 0, -1
	inside:
		for j := i + 4; j < len(s); j++ {
			switch c := s[j]; {
			case c == '(':
				depth++
			case c == ')' && depth > 0:
				depth--
			case c == '\\':
				j++
			case c == ',' && depth == 0 && comma < 0:
				comma = j
			case c == ')':
				r := reference{name: s[i+4 : j], start: i, end: j}
				if comma >= 0 {
					r.name, r.fallback, r.hasFallback = s[i+4:comma], s[comma+1:j], true
				}
				replacement, ok := replace(r)
				if !ok || strings.Contains(replacement, "var("+r.name+")") || strings.Contains(replacement, "var("+r.name+",") {
					break inside
				}
				s = s[:i] + replacement + s[j+1:]
				if key := (replaced{i, replacement}); again && !seen[key] {
					seen[key] = true
					i--
				}
				break inside
			}
		}
	}
	return s
}

// replaceCalc replaces each calc() for which replace gives something else. start and end
// are where it is, without the bracket at its end.
func replaceCalc(s string, replace func(expression string, start, end int) (string, bool)) string {
	for i := 0; i < len(s); i++ {
		if !strings.HasPrefix(s[i:], "calc(") {
			continue
		}
		depth := 0
	inside:
		for j := i + 5; j < len(s); j++ {
			switch c := s[j]; {
			case c == '(':
				depth++
			case c == ')' && depth > 0:
				depth--
			case c == ')':
				if replacement, ok := replace(s[i+5:j], i, j); ok {
					s = s[:i] + replacement + s[j+1:]
				}
				break inside
			}
		}
	}
	return s
}
