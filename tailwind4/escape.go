package tailwind4

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Port of utils/escape.ts.

// escape is CSS.escape: it writes a string as a CSS identifier.
// https://drafts.csswg.org/cssom/#serialize-an-identifier
func escape(value string) string {
	if value == "-" {
		return `\-`
	}
	plain := true
	for i := 0; i < len(value); i++ {
		if c := value[i]; !isIdentByte(c) || isDigit(c) && (i == 0 || i == 1 && value[0] == '-') {
			plain = false
			break
		}
	}
	if plain {
		return value
	}

	var b strings.Builder
	b.Grow(len(value) + 8)
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch {
		case c == 0:
			b.WriteString("\uFFFD")
		case c < 0x20 || c == 0x7f || isDigit(c) && (i == 0 || i == 1 && value[0] == '-'):
			b.WriteByte('\\')
			b.WriteString(strconv.FormatInt(int64(c), 16))
			b.WriteByte(' ')
		case isIdentByte(c):
			b.WriteByte(c)
		default:
			b.WriteByte('\\')
			b.WriteByte(c)
		}
	}
	return b.String()
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isLower(c byte) bool { return c >= 'a' && c <= 'z' }
func isUpper(c byte) bool { return c >= 'A' && c <= 'Z' }

// isIdentByte reports whether a byte needs no escaping in an identifier.
// Every byte of a character outside ASCII is 0x80 or above.
func isIdentByte(c byte) bool {
	return c >= 0x80 || c == '-' || c == '_' || isDigit(c) || isLower(c) || isUpper(c)
}

// unescape reads the escapes of a CSS identifier or string.
func unescape(escaped string) string {
	if strings.IndexByte(escaped, '\\') < 0 {
		return escaped
	}
	var b strings.Builder
	b.Grow(len(escaped))
	for i := 0; i < len(escaped); i++ {
		if escaped[i] != '\\' || i+1 == len(escaped) {
			b.WriteByte(escaped[i])
			continue
		}
		end := i + 1
		for end < len(escaped) && end < i+7 && isHex(escaped[end]) {
			end++
		}
		if end == i+1 { // any other character stands for itself
			i++
			b.WriteByte(escaped[i])
			continue
		}
		code, _ := strconv.ParseUint(escaped[i+1:end], 16, 32)
		if code == 0 || code > utf8.MaxRune || code >= 0xd800 && code <= 0xdfff {
			code = utf8.RuneError
		}
		b.WriteRune(rune(code))
		if end < len(escaped) {
			switch escaped[end] {
			case '\t', '\n', '\f', '\r', ' ':
				end++
			}
		}
		i = end - 1
	}
	return b.String()
}

func isHex(c byte) bool {
	return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}
