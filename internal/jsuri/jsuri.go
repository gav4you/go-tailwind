// Package jsuri has JavaScript's functions for what addresses are written with:
// %-escapes and base64.
package jsuri

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Decode is decodeURI(s). ok is false where that throws.
func Decode(s string) (decoded string, ok bool) { return decode(s, ";/?:@&=+$,#") }

// DecodeComponent is decodeURIComponent(s). ok is false where that throws.
func DecodeComponent(s string) (decoded string, ok bool) { return decode(s, "") }

// decode leaves the escapes of what is in keep.
func decode(s, keep string) (decoded string, ok bool) {
	var b strings.Builder
	for s != "" {
		if s[0] != '%' {
			b.WriteByte(s[0])
			s = s[1:]
			continue
		}
		var char []byte
		n := 0 // how much of s stands for char
		for !utf8.FullRune(char) {
			if n+3 > len(s) || s[n] != '%' {
				return "", false
			}
			c, err := strconv.ParseUint(s[n+1:n+3], 16, 8)
			if err != nil {
				return "", false
			}
			char = append(char, byte(c))
			n += 3
		}
		switch r, size := utf8.DecodeRune(char); {
		case r == utf8.RuneError && size == 1:
			return "", false
		case strings.ContainsRune(keep, r):
			b.WriteString(s[:n])
		default:
			b.Write(char)
		}
		s = s[n:]
	}
	return b.String(), true
}

// Encode is encodeURI(s).
func Encode(s string) string { return Escape(s, " \"%<>[\\]^`{|}") }

// Escape encodes the characters in special, control characters and all that are
// not ASCII.
func Escape(s, special string) string {
	var b strings.Builder
	for i := range len(s) {
		if c := s[i]; c < ' ' || c >= 0x7f || strings.IndexByte(special, c) >= 0 {
			b.WriteString("%" + strings.ToUpper(strconv.FormatUint(0x100|uint64(c), 16)[1:]))
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}
