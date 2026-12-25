package jsread

import (
	"math/big"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokName
	tokNumber
	tokString
	tokPunct
)

type token struct {
	kind       tokenKind
	text       string // the name, the punctuator, the string's value or the digits of a BigInt
	num        float64
	start, end int
	newline    bool // a line break comes before it
	escaped    bool // a string with escapes (never a directive)
	half       bool // a string with half of a character, which text has not
}

// is reports whether the token is this punctuator or keyword.
func (t token) is(text string) bool {
	return (t.kind == tokPunct || t.kind == tokName) && t.text == text
}

type lexer struct {
	src  string
	pos  int
	tok  token
	last int  // where the text before tok ends, without the space between
	half bool // readEscape read half of a character

	names map[int]string // for Layout.Names; nil: nobody asked for it
}

// failure is a syntax error. Its line is only counted once try can't go on after it.
type failure struct {
	offset int
	msg    string
	final  bool // try must not go on after it
}

func (l *lexer) fail(offset int, msg string) { panic(&failure{offset: offset, msg: msg}) }

// punctuators has them by their first character, the longest first.
var punctuators = func() (by [256][]string) {
	for _, p := range strings.Fields(">>>= ... === !== **= <<= >>= >>> &&= ||= ??= " +
		"=> == != <= >= && || ?? ?. ++ -- += -= *= /= %= &= |= ^= << >> ** " +
		"{ } ( ) [ ] ; , < > + - * / % & | ^ ! ~ ? : = . @ # `") {
		by[p[0]] = append(by[p[0]], p)
	}
	return by
}()

func isNameStart(r rune) bool { return r == '$' || r == '_' || unicode.IsLetter(r) }

func isNamePart(r rune) bool {
	return isNameStart(r) || unicode.IsDigit(r) || unicode.In(r, unicode.Mn, unicode.Mc, unicode.Pc) || r == 0x200c || r == 0x200d
}

func isLineBreak(r rune) bool { return r == '\n' || r == '\r' || r == 0x2028 || r == 0x2029 }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// skipSpace moves over white space and comments and reports line breaks.
func (l *lexer) skipSpace() (newline bool) {
	for l.pos < len(l.src) {
		r, n := utf8.DecodeRuneInString(l.src[l.pos:])
		rest := l.src[l.pos:]
		switch {
		case isLineBreak(r):
			newline = true
			l.pos += n
		case r == 0xfeff || unicode.IsSpace(r):
			l.pos += n
		case strings.HasPrefix(rest, "//"), l.pos == 0 && strings.HasPrefix(rest, "#!"):
			for l.pos < len(l.src) {
				r, n := utf8.DecodeRuneInString(l.src[l.pos:])
				if isLineBreak(r) {
					break
				}
				l.pos += n
			}
		case strings.HasPrefix(rest, "/*"):
			end := strings.Index(rest[2:], "*/")
			if end < 0 {
				l.fail(l.pos, "this comment is not closed")
			}
			if strings.ContainsFunc(rest[:end+2], isLineBreak) {
				newline = true
			}
			l.pos += end + 4
		default:
			return newline
		}
	}
	return newline
}

// isProperty reports whether the name that ends at l.pos, after the token
// before, is that of a property: a.name or { name: a }.
func (l *lexer) isProperty(before token) bool {
	if before.is("{") || before.is(",") {
		return strings.HasPrefix(strings.TrimLeft(l.src[l.pos:], " \t\r\n"), ":")
	}
	return before.is(".") || before.is("?.")
}

// next reads the next token into l.tok.
func (l *lexer) next() {
	l.last = l.pos
	before := l.tok
	nl := l.skipSpace()
	l.tok = token{start: l.pos, newline: nl}
	defer func() { l.tok.end = l.pos }()
	if l.pos >= len(l.src) {
		return
	}
	c := l.src[l.pos]
	r, n := utf8.DecodeRuneInString(l.src[l.pos:])
	switch {
	case c == '"' || c == '\'':
		l.tok.kind = tokString
		l.tok.text = l.readString(c)
	case isDigit(c) || c == '.' && l.pos+1 < len(l.src) && isDigit(l.src[l.pos+1]):
		l.tok.kind = tokNumber
		l.tok.num = l.readNumber()
	case isNameStart(r) || c == '\\':
		l.tok.kind, l.tok.text = tokName, l.readName(r, n)
		if l.names != nil && !l.isProperty(before) {
			l.names[l.tok.start] = l.tok.text
		}
	default:
		for _, p := range punctuators[c] {
			if !strings.HasPrefix(l.src[l.pos:], p) {
				continue
			}
			if p == "?." && l.pos+2 < len(l.src) && isDigit(l.src[l.pos+2]) {
				continue // a ? .5 : b
			}
			l.tok.kind, l.tok.text = tokPunct, p
			l.pos += len(p)
			return
		}
		l.fail(l.pos, "unexpected character "+strconv.QuoteRune(r))
	}
}

// readName reads a name that begins with the character r, n bytes long.
func (l *lexer) readName(r rune, n int) string {
	start := l.pos
	for ; isNamePart(r); r, n = utf8.DecodeRuneInString(l.src[l.pos:]) {
		l.pos += n
	}
	if !strings.HasPrefix(l.src[l.pos:], `\u`) {
		if l.pos == start {
			l.fail(start, "unexpected character "+strconv.QuoteRune(r))
		}
		return l.src[start:l.pos]
	}
	var b strings.Builder // esbuild writes ε as \u03B5
	b.WriteString(l.src[start:l.pos])
	for l.pos < len(l.src) {
		at, escaped := l.pos, strings.HasPrefix(l.src[l.pos:], `\u`)
		if r, n = utf8.DecodeRuneInString(l.src[l.pos:]); escaped {
			var c strings.Builder
			l.readEscape(&c)
			r, _ = utf8.DecodeRuneInString(c.String())
		}
		half := escaped && r > 0xFFFF && l.src[at+2] != '{' // \ud842\udfb7 are two
		if b.Len() == 0 && !isNameStart(r) || !isNamePart(r) || half {
			if escaped {
				l.fail(at, "invalid escape in a name")
			}
			break
		}
		if !escaped {
			l.pos += n
		}
		b.WriteRune(r)
	}
	plain := func(r rune) bool { return 'a' <= r && r <= 'z' }
	if strings.TrimLeftFunc(b.String(), plain) == "" {
		l.fail(start, "an escape in a name that needs none") // a keyword can't have one
	}
	return b.String()
}

func (l *lexer) readNumber() float64 {
	start := l.pos
	word := func() { // letters, digits and _
		for l.pos < len(l.src) && (isDigit(l.src[l.pos]) || l.src[l.pos] == '_' || l.src[l.pos] >= 'a' && l.src[l.pos] <= 'z' || l.src[l.pos] >= 'A' && l.src[l.pos] <= 'Z') {
			l.pos++
		}
	}
	bad := func() { l.fail(start, "invalid number "+l.src[start:l.pos]) }
	if base := map[string]int{"0x": 16, "0o": 8, "0b": 2}[strings.ToLower(l.src[start:min(start+2, len(l.src))])]; base != 0 {
		word()
		digits, isBig := strings.CutSuffix(l.src[start+2:l.pos], "n")
		n, ok := new(big.Int).SetString(strings.ReplaceAll(digits, "_", ""), base)
		if !ok {
			bad()
		}
		if isBig {
			l.tok.text = n.String()
		}
		f, _ := new(big.Float).SetInt(n).Float64()
		return f
	}
	digits := func() {
		for l.pos < len(l.src) && (isDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
			l.pos++
		}
	}
	digits()
	if whole := l.pos; whole < len(l.src) && l.src[whole] == 'n' {
		l.tok.text = strings.ReplaceAll(l.src[start:whole], "_", "") // 10n
		if word(); l.pos > whole+1 || len(l.tok.text) > 1 && l.tok.text[0] == '0' {
			bad()
		}
		return 0
	}
	if l.pos < len(l.src) && l.src[l.pos] == '.' {
		l.pos++
		digits()
	}
	if l.pos < len(l.src) && (l.src[l.pos] == 'e' || l.src[l.pos] == 'E') {
		l.pos++
		if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
			l.pos++
		}
		digits()
	}
	end := l.pos
	if word(); l.pos > end {
		bad() // 3px
	}
	text := l.src[start:end]
	if len(text) > 1 && text[0] == '0' && isDigit(text[1]) {
		bad() // 010 means 8 in old JavaScript and is an error in modules
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(text, "_", ""), 64)
	if err != nil && f == 0 {
		bad()
	}
	return f
}

func (l *lexer) readString(quote byte) string {
	start := l.pos
	l.half = false
	var b strings.Builder
	for l.pos++; ; {
		if l.pos >= len(l.src) || l.src[l.pos] == '\n' || l.src[l.pos] == '\r' {
			l.fail(start, "this string is not closed")
		}
		switch c := l.src[l.pos]; c {
		case quote:
			l.pos++
			l.tok.half = l.half
			return b.String()
		case '\\':
			l.tok.escaped = true
			l.readEscape(&b)
		default:
			b.WriteByte(c)
			l.pos++
		}
	}
}

// readEscape reads the escape sequence at l.pos.
func (l *lexer) readEscape(b *strings.Builder) {
	start := l.pos
	l.pos++
	if l.pos >= len(l.src) {
		l.fail(start, "incomplete escape")
	}
	r, n := utf8.DecodeRuneInString(l.src[l.pos:])
	l.pos += n
	hex := func(digits int) rune {
		if l.pos+digits > len(l.src) {
			l.fail(start, "incomplete escape")
		}
		v, err := strconv.ParseUint(l.src[l.pos:l.pos+digits], 16, 31) // as many as a rune has
		if err != nil || v > utf8.MaxRune {
			l.fail(start, "invalid escape")
		}
		l.pos += digits
		return rune(v)
	}
	switch r {
	case 'n':
		b.WriteByte('\n')
	case 't':
		b.WriteByte('\t')
	case 'r':
		b.WriteByte('\r')
	case 'b':
		b.WriteByte('\b')
	case 'v':
		b.WriteByte('\v')
	case 'f':
		b.WriteByte('\f')
	case '0', '1', '2', '3', '4', '5', '6', '7':
		if r != '0' || l.pos < len(l.src) && isDigit(l.src[l.pos]) {
			l.fail(start, "octal escapes are not allowed")
		}
		b.WriteByte(0)
	case 'x':
		b.WriteRune(hex(2))
	case 'u':
		if l.pos < len(l.src) && l.src[l.pos] == '{' {
			end := strings.IndexByte(l.src[l.pos:], '}')
			if end < 2 {
				l.fail(start, "invalid escape")
			}
			l.pos++
			u := hex(end - 1)
			l.half = l.half || utf16.IsSurrogate(u)
			b.WriteRune(u)
			l.pos++
			return
		}
		u := hex(4)
		if utf16.IsSurrogate(u) {
			if rest := l.src[l.pos:]; strings.HasPrefix(rest, `\u`) && !strings.HasPrefix(rest, `\u{`) {
				l.pos += 2
				u = utf16.DecodeRune(u, hex(4))
			}
			l.half = l.half || utf16.IsSurrogate(u) || u == utf8.RuneError
		}
		b.WriteRune(u)
	case '\r':
		if l.pos < len(l.src) && l.src[l.pos] == '\n' {
			l.pos++
		}
	case '\n', 0x2028, 0x2029: // a line continuation
	default:
		b.WriteRune(r)
	}
}

// readRegexp reads the regular expression that starts at the current token,
// a "/" or "/=", and moves on.
func (l *lexer) readRegexp() *Regexp {
	start := l.tok.start
	class := false
	i := start + 1
	for ; ; i++ {
		if i >= len(l.src) || l.src[i] == '\n' || l.src[i] == '\r' {
			l.fail(start, "this regular expression is not closed")
		}
		if l.src[i] == '\\' {
			i++
		} else if l.src[i] == '[' {
			class = true
		} else if l.src[i] == ']' {
			class = false
		} else if l.src[i] == '/' && !class {
			break
		}
	}
	re := &Regexp{At: At(start), Source: l.src[start+1 : i]}
	l.pos = i + 1
	for l.pos < len(l.src) && l.src[l.pos] >= 'a' && l.src[l.pos] <= 'z' {
		l.pos++
	}
	re.Flags = l.src[i+1 : l.pos]
	l.next()
	return re
}
