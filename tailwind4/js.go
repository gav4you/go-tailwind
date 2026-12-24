package tailwind4

import (
	"math"
	"strconv"
	"strings"
	"unicode"
)

// JavaScript's own rules for numbers and strings, where Tailwind's output
// depends on them.

// isJSSpace reports whether String.prototype.trim removes a character.
func isJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0xfeff, 0x2028, 0x2029:
		return true
	}
	return r > 0x7f && unicode.Is(unicode.Zs, r)
}

func trim(s string) string      { return strings.TrimFunc(s, isJSSpace) }
func trimStart(s string) string { return strings.TrimLeftFunc(s, isJSSpace) }
func trimEnd(s string) string   { return strings.TrimRightFunc(s, isJSSpace) }

// toNumber is Number(string): NaN when the string is not a number.
func toNumber(s string) float64 {
	s = trim(s)
	if s == "" {
		return 0
	}
	if len(s) > 2 && s[0] == '0' {
		base := 0
		switch s[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			n := 0.0
			for i := 2; i < len(s); i++ {
				d, err := strconv.ParseUint(s[i:i+1], base, 8)
				if err != nil {
					return math.NaN()
				}
				n = float64(n*float64(base)) + float64(d)
			}
			return n
		}
	}
	switch s {
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	// ParseFloat also takes "inf", "nan", hexadecimal floats and "_".
	for i := 0; i < len(s); i++ {
		if c := s[i]; !isDigit(c) && c != '.' && c != '+' && c != '-' && c != 'e' && c != 'E' {
			return math.NaN()
		}
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil && !math.IsInf(n, 0) { // out of range is Infinity, as in JavaScript
		return math.NaN()
	}
	return n
}

// parseFloatPrefix is parseFloat(string): the number a string starts with.
func parseFloatPrefix(s string) float64 {
	s = trimStart(s)
	end := numberEnd(s)
	if end == 0 {
		rest := strings.TrimLeft(s, "+-")
		if len(s)-len(rest) <= 1 && strings.HasPrefix(rest, "Infinity") {
			if s[0] == '-' {
				return math.Inf(-1)
			}
			return math.Inf(1)
		}
		return math.NaN()
	}
	return toNumber(s[:end])
}

// numberEnd returns the length of the decimal number a string starts with, 0
// when it does not start with one.
func numberEnd(s string) int {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := 0
	for i < len(s) && isDigit(s[i]) {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		j := i + 1
		for j < len(s) && isDigit(s[j]) {
			j++
			digits++
		}
		if digits > 0 {
			i = j
		}
	}
	if digits == 0 {
		return 0
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		if j < len(s) && isDigit(s[j]) {
			for j < len(s) && isDigit(s[j]) {
				j++
			}
			i = j
		}
	}
	return i
}

// numberString is String(number).
func numberString(n float64) string {
	switch {
	case math.IsNaN(n):
		return "NaN"
	case math.IsInf(n, 1):
		return "Infinity"
	case math.IsInf(n, -1):
		return "-Infinity"
	case n == 0:
		return "0" // also for -0
	}
	if abs := math.Abs(n); abs >= 1e21 || abs < 1e-6 {
		s := strconv.FormatFloat(n, 'e', -1, 64)
		mantissa, exponent, _ := strings.Cut(s, "e")
		sign := exponent[:1]
		return mantissa + "e" + sign + strings.TrimLeft(exponent[1:], "0")
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

// asciiLower is toLowerCase for the comparisons with ASCII keywords.
func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if isUpper(s[i]) {
			return strings.ToLower(s)
		}
	}
	return s
}
