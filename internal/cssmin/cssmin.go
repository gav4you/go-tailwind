// Package cssmin makes style sheets smaller without changing what they say.
package cssmin

import (
	"strconv"
	"strings"
)

// Minify takes the white space and the comments out of a style sheet, except
// comments that start with an exclamation mark, which are about the licence. It
// also leaves out the last semicolon of a block, and writes 0.5 as .5.
//
// Everything else stays as it is and where it is. So nothing gets lost that only
// some browsers need, such as a declaration that comes twice, a prefix or a hack.
// Neither does CSS with a mistake, or CSS that is newer than this package.
func Minify(css string) string {
	m := &minifier{}
	m.out.Grow(len(css))
	i := 0
	if strings.HasPrefix(css, "\ufeff") { // the byte order mark
		i = len("\ufeff")
		m.out.WriteString(css[:i])
	}
	depth := 0         // of the blocks
	semicolon := false // whether there was one, which only says something if more follows in the block
	for {
		if i, _ = gap(css, i); i == len(css) {
			break
		}
		c := css[i]
		if c == ';' && depth > 0 {
			semicolon = true
			i++
			continue
		}
		if semicolon && !(c == '}' && depth > 0) {
			m.out.WriteByte(';')
		}
		semicolon = false
		if c == ';' || c == '}' {
			// At the top both belong to the rule after them, which is invalid then.
			m.out.WriteByte(c)
			if c == '}' {
				depth = max(depth-1, 0)
			}
			i++
			continue
		}
		if strings.HasPrefix(css[i:], "/*") {
			end := commentEnd(css, i)
			m.out.WriteString(css[i:end])
			i = end
			continue
		}
		end, colon := statement(css, i)
		block := end < len(css) && css[end] == '{'
		switch {
		case c == '@':
			name := nameEnd(css, i+1)
			m.out.WriteString(css[i:name])
			if start, _ := gap(css, name); start > name && start < end {
				m.out.WriteByte(' ')
			}
			m.write(css[name:end], params)
		case block:
			m.write(css[i:end], selector)
		case colon < 0:
			m.write(css[i:end], value)
		default:
			m.write(css[i:colon], selector)
			m.out.WriteByte(':')
			in := value
			if isCustom(css, i) {
				in = custom
			}
			m.write(css[colon+1:end], in)
		}
		switch {
		case block:
			m.out.WriteByte('{')
			depth++
			end++
		case end < len(css) && css[end] == ';':
			semicolon = true
			end++
		}
		i = end
	}
	if semicolon {
		m.out.WriteByte(';')
	}
	return m.out.String()
}

type minifier struct {
	out strings.Builder
}

// kind says what a piece of a statement is.
type kind int

const (
	selector kind = iota
	params        // of an at-rule
	value         // of a declaration
	custom        // the value of a custom property, which scripts can read
)

// write prints a piece of a statement without the white space that it can miss.
func (m *minifier) write(s string, in kind) {
	depth := 0
	var last byte // what is printed last: a punctuation mark, 'a' for another thing, or 0
	for i := 0; i < len(s); {
		if end, space := gap(s, i); end > i {
			next := mark(s, end)
			switch {
			case space && !needless(in, last, next, depth, s[end:]):
				m.out.WriteByte(' ')
			case !space && !strings.ContainsRune("\x00(,", rune(last)) && !strings.ContainsRune("\x00),", rune(next)):
				// Two words with only a comment between them stay two.
				m.out.WriteString("/**/")
			}
			i = end
			continue
		}
		last = mark(s, i)
		switch last {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		}
		end := pieceEnd(s, i)
		piece := s[i:end]
		if in == value && startsNumber(s, i) {
			sign := piece[:len(piece)-len(strings.TrimLeft(piece, "+-"))]
			if number := piece[len(sign):]; strings.HasPrefix(number, "0.") && len(number) > 2 && isDigit(number[2]) {
				piece = sign + number[1:]
			}
		}
		m.out.WriteString(piece)
		i = end
	}
}

// needless reports whether the white space between two characters says nothing.
// Both are punctuation marks, 'a' for other things, or 0 at the start and the end.
// after is what follows the white space.
func needless(in kind, last, next byte, depth int, after string) bool {
	is := func(c byte, marks string) bool { return c != 0 && strings.IndexByte(marks, c) >= 0 }
	switch {
	case last == 0 || next == 0:
		// But a custom property without a value is white space.
		return in != custom || last != 0 || next != 0 && next != '!'
	case is(last, ",:") && next == ')':
		return false // var(--name, ) and (--name: ) likewise
	case is(last, "~|^$*<>") && next == '=' || last == '/' && next == '*' || last == '<' && next == '!':
		return false // together they mean something else
	case is(last, "([,") || is(next, ")],"):
		return true
	}
	switch in {
	case selector:
		if last == '+' && startsNumber(after, 0) || next == '+' && startsNumber(strings.TrimLeft(after[1:], " \t\r\n\f"), 0) {
			return false // :nth-child(2n + 1), where +1 would be a number
		}
		return is(last, ">+~=") || is(next, ">+~=") || is(next, "|^$*") && strings.HasPrefix(after[1:], "=")
	case params:
		return depth > 0 && (is(last, ":<>=/") || is(next, ":<>=/"))
	default:
		return is(last, "!/") || is(next, "!/") || depth > 0 && (last == '*' || next == '*')
	}
}

// statement finds the end of the statement that starts at i, which is the semicolon
// after it, the { of its block, or the } of the block that it is in. It also finds
// the first colon, or -1.
func statement(css string, i int) (end, colon int) {
	custom := isCustom(css, i)
	var open []byte // what closes the brackets around i
	for colon = -1; i < len(css); {
		if end, _ := gap(css, i); end > i {
			i = end
			continue
		}
		c := css[i]
		switch {
		case len(open) > 0 && c == open[len(open)-1]:
			open = open[:len(open)-1]
		case c == '(':
			open = append(open, ')')
		case c == '[':
			open = append(open, ']')
		case c == '{' && (len(open) > 0 || custom && colon >= 0):
			open = append(open, '}') // a custom property can have a block as its value
		case len(open) > 0:
		case c == '{' || c == '}' || c == ';':
			return i, colon
		case c == ':' && colon < 0:
			colon = i
		}
		i = pieceEnd(css, i)
	}
	return i, colon
}

// isCustom reports whether a custom property starts at i.
func isCustom(css string, i int) bool {
	if !strings.HasPrefix(css[i:], "--") {
		return false
	}
	i, _ = gap(css, nameEnd(css, i))
	return i < len(css) && css[i] == ':'
}

// gap returns the end of the white space and the comments at i, and whether there
// is white space. A comment that has to stay is not part of it.
func gap(s string, i int) (end int, space bool) {
	for i < len(s) {
		switch {
		case isSpace(s[i]):
			space = true
			i++
		case strings.HasPrefix(s[i:], "/*") && !strings.HasPrefix(s[i:], "/*!"):
			i = commentEnd(s, i)
		default:
			return i, space
		}
	}
	return i, space
}

func commentEnd(s string, i int) int {
	if n := strings.Index(s[i+2:], "*/"); n >= 0 {
		return i + 2 + n + 2
	}
	return len(s)
}

// pieceEnd returns the end of what starts at i: a string, a name, a number with
// its unit, a url() without quotes, a comment, or a punctuation mark.
func pieceEnd(s string, i int) int {
	switch c := s[i]; {
	case c == '"' || c == '\'':
		return stringEnd(s, i)
	case startsNumber(s, i):
		return numberEnd(s, i)
	case c == '#' || c == '@':
		return nameEnd(s, i+1)
	case strings.HasPrefix(s[i:], "/*"):
		return commentEnd(s, i)
	case c == '\\' && !startsName(s, i):
		// Not an escape. White space after it could make it one.
		return min(i+2, len(s))
	case !startsName(s, i):
		return i + 1
	}
	end := nameEnd(s, i)
	if end == len(s) || s[end] != '(' || !strings.EqualFold(unescape(s[i:end]), "url") {
		return end
	}
	start := end + 1
	for start < len(s) && isSpace(s[start]) {
		start++
	}
	if start < len(s) && (s[start] == '"' || s[start] == '\'') {
		return end
	}
	for start < len(s) && s[start] != ')' {
		if s[start] == '\\' {
			start++
		}
		start++
	}
	return min(start+1, len(s))
}

// mark returns the punctuation mark at i, 'a' if there is another thing, and 0 at
// the end.
func mark(s string, i int) byte {
	if i == len(s) {
		return 0
	}
	if pieceEnd(s, i) > i+1 || startsName(s, i) || startsNumber(s, i) {
		return 'a'
	}
	return s[i]
}

func stringEnd(s string, i int) int {
	quote := s[i]
	for i++; i < len(s); {
		switch c := s[i]; {
		case c == '\\':
			i = escapeEnd(s, i)
		case c == quote, isNewline(c): // which ends a string that isn't closed
			return i + 1
		default:
			i++
		}
	}
	return i
}

// escapeEnd returns the end of the escape that starts at i.
func escapeEnd(s string, i int) int {
	start := i + 1
	for i = start; i < len(s) && i < start+6 && isHex(s[i]); {
		i++
	}
	switch {
	case strings.HasPrefix(s[i:], "\r\n"):
		return i + 2
	case i < len(s) && (i == start || isSpace(s[i])):
		return i + 1 // white space ends a number, and belongs to it
	}
	return i
}

func unescape(name string) string {
	var b strings.Builder
	for i := 0; i < len(name); {
		if name[i] != '\\' {
			b.WriteByte(name[i])
			i++
			continue
		}
		end := escapeEnd(name, i)
		if n, err := strconv.ParseUint(strings.TrimRight(name[i+1:end], " \t\r\n\f"), 16, 32); err == nil {
			b.WriteRune(rune(n))
		} else {
			b.WriteString(name[i+1 : end])
		}
		i = end
	}
	return b.String()
}

func startsNumber(s string, i int) bool {
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	if i < len(s) && s[i] == '.' {
		i++
	}
	return i < len(s) && isDigit(s[i])
}

func numberEnd(s string, i int) int {
	digits := func() {
		for i < len(s) && isDigit(s[i]) {
			i++
		}
	}
	if s[i] == '+' || s[i] == '-' {
		i++
	}
	digits()
	if i+1 < len(s) && s[i] == '.' && isDigit(s[i+1]) {
		i++
		digits()
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		if j := i + 1; startsNumber(s, j) && s[j] != '.' && !strings.HasPrefix(s[j+1:], ".") {
			i = j + 1
			digits()
		}
	}
	if startsName(s, i) {
		return nameEnd(s, i)
	}
	if i < len(s) && s[i] == '%' {
		i++
	}
	return i
}

func startsName(s string, i int) bool {
	if i < len(s) && s[i] == '-' {
		i++
		if i < len(s) && s[i] == '-' {
			return true
		}
	}
	return i < len(s) && (isName(s[i]) && !isDigit(s[i]) && s[i] != '-' || s[i] == '\\' && i+1 < len(s) && !isNewline(s[i+1]))
}

func nameEnd(s string, i int) int {
	for i < len(s) {
		switch {
		case isName(s[i]):
			i++
		case s[i] == '\\' && i+1 < len(s) && !isNewline(s[i+1]):
			i = escapeEnd(s, i)
		default:
			return i
		}
	}
	return i
}

func isSpace(c byte) bool   { return c == ' ' || c == '\t' || isNewline(c) }
func isNewline(c byte) bool { return c == '\n' || c == '\r' || c == '\f' }
func isDigit(c byte) bool   { return '0' <= c && c <= '9' }
func isHex(c byte) bool     { return isDigit(c) || 'a' <= c|0x20 && c|0x20 <= 'f' }
func isName(c byte) bool {
	return isDigit(c) || 'a' <= c|0x20 && c|0x20 <= 'z' || c == '-' || c == '_' || c >= 0x80 || c == 0
}
