package prettiercss

import (
	"strings"
	"unicode/utf16"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of what src/utilities and src/language-css/print/misc.js have for strings, numbers
// and lines.

func trim(s string) string      { return strings.TrimFunc(s, jsmath.IsSpace) }
func trimLeft(s string) string  { return strings.TrimLeftFunc(s, jsmath.IsSpace) }
func trimRight(s string) string { return strings.TrimRightFunc(s, jsmath.IsSpace) }

// ---- Strings ----

// endOfString is where the string ends that starts at i, or -1.
func endOfString(s string, i int) int {
	for quote, at := s[i], i+1; at < len(s); at++ {
		switch s[at] {
		case quote:
			return at + 1
		case '\\':
			at++
		}
	}
	return -1
}

// printString gives a string single quotes, unless it needs fewer backslashes with double
// ones.
func printString(raw string) string {
	content := raw[1 : len(raw)-1]
	quote, other := byte('\''), byte('"')
	if strings.Count(content, "'") > strings.Count(content, `"`) {
		quote, other = other, quote
	}
	if raw[0] == quote {
		return raw
	}
	out := []byte{quote}
	for i := 0; i < len(content); i++ {
		c := content[i]
		if c == '\\' && i+1 < len(content) {
			if next := content[i+1]; next == other {
				i++
				c = other
			} else if next == quote || next == '\\' {
				out = append(out, c)
				i++
				c = next
			}
		} else if c == quote {
			out = append(out, '\\')
		}
		out = append(out, c)
	}
	return string(append(out, quote))
}

func adjustStrings(s string) string {
	if !strings.ContainsAny(s, `'"`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '"' || s[i] == '\'' {
			if end := endOfString(s, i); end > 0 {
				b.WriteString(printString(s[i:end]))
				i = end
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

var flagRe = lazyregexp.New(`^([^\n\r\x{2028}\x{2029}]+?)[\s\v\x{feff}\pZ]+([a-zA-Z])$`)

func quoteAttributeValue(value string) string {
	flag := ""
	if m := flagRe.FindStringSubmatch(value); m != nil {
		value, flag = m[1], " "+m[2]
	}
	if !strings.ContainsAny(value, `'"`) {
		value = "'" + value + "'"
	}
	return value + flag
}

// lower is maybeToLowerCase.
func lower(s string) string {
	if strings.ContainsAny(s, "$@#") || strings.HasPrefix(s, "%") || strings.HasPrefix(s, "--") || strings.HasPrefix(s, ":--") ||
		strings.Contains(s, "(") && strings.Contains(s, ")") {
		return s
	}
	return strings.ToLower(s)
}

func lastLineHasInlineComment(s string) bool {
	return strings.Contains(s[strings.LastIndexAny(s, "\n\r")+1:], "//")
}

// ---- Numbers ----

// units has the units of css-units-list 2.1.0, by their names in lower case.
var units = func() map[string]string {
	m := map[string]string{}
	for _, unit := range strings.Fields("em rem ex rex cap rcap ch rch ic ric lh rlh " +
		"vw svw lvw dvw vh svh lvh dvh vi svi lvi dvi vb svb lvb dvb vmin svmin lvmin dvmin vmax svmax lvmax dvmax " +
		"cm mm Q in pt pc px deg grad rad turn s ms Hz kHz dpi dpcm dppx x cqw cqh cqi cqb cqmin cqmax fr") {
		m[strings.ToLower(unit)] = unit
	}
	return m
}()

func printUnit(unit string) string {
	if known, ok := units[strings.ToLower(unit)]; ok {
		return known
	}
	return unit
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

// exponentRe finds an exponent: the number before it, its sign, and the zeros it begins with.
var exponentRe = lazyregexp.New(`^([+-]?[\d.]+)e([+-]?)(0*)`)

// printNumber is printCssNumber.
func printNumber(s string) string {
	if len(s) == 1 {
		return s
	}
	s = strings.ToLower(s)
	if m := exponentRe.FindStringSubmatch(s); m != nil {
		rest := s[len(m[0]):]
		switch {
		case rest != "" && isDigit(rest[0]):
			s = m[1] + "e" + strings.TrimPrefix(m[2], "+") + rest
		case rest == "" && m[3] != "":
			s = m[1]
		case m[3] != "":
			s = m[1] + "e" + strings.TrimPrefix(m[2], "+") + "0" + rest
		}
	}
	if sign := len(s) - len(strings.TrimLeft(s, "+-")); sign < 2 && strings.HasPrefix(s[sign:], ".") {
		s = s[:sign] + "0" + s[sign:]
	}
	// The zeros at the end of a fraction, then the dot, if nothing follows it
	for i := 0; i < len(s); i++ {
		if s[i] != '.' {
			continue
		}
		end := i + 1
		for end < len(s) && isDigit(s[end]) {
			end++
		}
		if zeros := end; end == len(s) || s[end] == 'e' {
			for zeros > i+1 && s[zeros-1] == '0' {
				zeros--
			}
			if zeros == i+1 {
				zeros = i
			}
			return s[:zeros] + s[end:]
		}
	}
	return s
}

// adjustNumbers is for numbers in text that is not a value, such as a selector.
func adjustNumbers(s string) string {
	if !strings.ContainsAny(s, "0123456789") {
		return s
	}
	var b strings.Builder
	last := 0
	for _, m := range numberRe.FindAllStringSubmatchIndex(s, -1) {
		if m[4] < 0 || m[2] >= 0 { // a string, or a number at the end of a word
			continue
		}
		unit := ""
		if m[6] >= 0 {
			unit = strings.ToLower(s[m[6]:m[7]])
		}
		if known, ok := units[unit]; ok {
			unit = known
		} else if unit != "" && unit != "n" {
			continue
		}
		b.WriteString(s[last:m[4]])
		b.WriteString(printNumber(s[m[4]:m[5]]))
		b.WriteString(unit)
		last = m[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// numberRe finds strings, so that nothing in them is taken for a number, and numbers: the
// word before one, the number, and its unit.
var numberRe = lazyregexp.New(`"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'` +
	`|([$@]?[_a-zA-Z[:^ascii:]][\w[:^ascii:]-]*)?((?:\d*\.\d+|\d+\.?)(?:[eE][+-]?\d+)?)([a-zA-Z]+)?`)

// ---- Lines ----

// hasNewlineBefore says whether only spaces are between i and the start of its line.
func hasNewlineBefore(s string, i int) bool {
	s = strings.TrimRight(s[:i], " \t")
	return strings.HasSuffix(s, "\n") || strings.HasSuffix(s, "\u2028") || strings.HasSuffix(s, "\u2029")
}

func skipNewline(s string) string {
	for _, newline := range []string{"\n", "\u2028", "\u2029"} {
		if strings.HasPrefix(s, newline) {
			return s[len(newline):]
		}
	}
	return s
}

// isNextLineEmpty says whether the line after the one with i has nothing in it.
func isNextLineEmpty(s string, i int) bool {
	s = s[min(i, len(s)):]
	for before := -1; before != len(s); {
		before = len(s)
		s = strings.TrimLeft(s, ",; \t")
		if strings.HasPrefix(s, "/*") {
			if _, after, ok := strings.Cut(s[2:], "*/"); ok {
				s = after
			}
		}
		s = strings.TrimLeft(s, " \t")
	}
	if strings.HasPrefix(s, "//") {
		s = s[max(0, strings.IndexByte(s, '\n')):]
	}
	s = strings.TrimLeft(skipNewline(s), " \t")
	return skipNewline(s) != s
}

// ---- Width ----

// textWidth is how much room a text takes: 2 for a character of Chinese and the like and
// for most emoji, 0 for a combining character or one that is not to be seen.
func textWidth(s string) int {
	ascii := true
	for i := range len(s) {
		if s[i] < ' ' || s[i] > 0x7f {
			ascii = false
			break
		}
	}
	if ascii {
		return len(s)
	}
	width := 0
	s = emojiRe.ReplaceAllStringFunc(halves(s), func(emoji string) string {
		if width++; !strings.Contains(narrowEmoji, whole(emoji)) {
			width++
		}
		return ""
	})
	for _, r := range whole(s) {
		switch {
		case r <= 0x1f, r >= 0x7f && r <= 0x9f, r >= 0x300 && r <= 0x36f, r >= 0xfe00 && r <= 0xfe0f:
		case isWide(r):
			width += 2
		default:
			width++
		}
	}
	return width
}

func isWide(r rune) bool {
	low, high := 0, len(wideRanges)/2
	for low < high {
		if at := (low + high) / 2; r > wideRanges[2*at+1] {
			low = at + 1
		} else {
			high = at
		}
	}
	return 2*low < len(wideRanges) && r >= wideRanges[2*low]
}

// halves gives each half of a surrogate pair in UTF-16 a character of its own, behind all
// that Unicode has given out, because Go has no regular expressions for UTF-16.
func halves(s string) string {
	var b strings.Builder
	for _, unit := range utf16.Encode([]rune(s)) {
		if r := rune(unit); utf16.IsSurrogate(r) {
			b.WriteRune(r + 0x100000)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// whole takes back what halves did.
func whole(s string) string {
	var text []uint16
	for _, r := range s {
		text = append(text, uint16(r))
	}
	return string(utf16.Decode(text))
}
