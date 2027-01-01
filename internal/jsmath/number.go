package jsmath

import (
	"errors"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// Number is Number(s): what is no number is NaN, and an empty string is 0.
func Number(s string) float64 {
	s = strings.TrimFunc(s, IsSpace)
	switch s {
	case "":
		return 0
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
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
		if base > 0 {
			n, ok := new(big.Int).SetString(s[2:], base)
			if !ok || s[2] == '+' || s[2] == '-' {
				return math.NaN()
			}
			x, _ := new(big.Float).SetInt(n).Float64()
			return x
		}
	}
	// Go also takes "inf", "0x1p-2" and "1_000".
	if strings.Trim(s, "0123456789.eE+-") != "" {
		return math.NaN()
	}
	x, err := strconv.ParseFloat(s, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) { // then x is infinite
		return math.NaN()
	}
	return x
}

// ParseFloat is parseFloat(s): the number that s starts with, or NaN if there is
// none.
func ParseFloat(s string) float64 {
	s = strings.TrimLeftFunc(s, IsSpace)
	i := 0
	is := func(chars string) bool { return i < len(s) && strings.IndexByte(chars, s[i]) >= 0 }
	digits := func() (n int) {
		for is("0123456789") {
			i++
			n++
		}
		return n
	}
	if is("+-") {
		i++
	}
	if strings.HasPrefix(s[i:], "Infinity") {
		return Number(s[:i+len("Infinity")])
	}
	n := digits()
	if is(".") {
		i++
		n += digits()
	}
	if n == 0 {
		return math.NaN()
	}
	end := i
	if is("eE") {
		i++
		if is("+-") {
			i++
		}
		if digits() > 0 {
			end = i
		}
	}
	return Number(s[:end])
}

// ParseInt is parseInt(s, base). For a base like 36, a number of more than 53 bits need not be
// the nearest one: Node reads such a text in parts of up to 27 bits, and rounds after each.
func ParseInt(s string, base int32) float64 {
	s = strings.TrimLeftFunc(s, IsSpace)
	negative := strings.HasPrefix(s, "-")
	if negative || strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if isHex := len(s) > 1 && s[0] == '0' && s[1]|0x20 == 'x'; isHex && (base == 0 || base == 16) {
		s, base = s[2:], 16
	} else if base == 0 {
		base = 10
	}
	if base < 2 || base > 36 {
		return math.NaN()
	}
	end := 0
	for end < len(s) && digit(s[end]) < uint32(base) {
		end++
	}
	if end == 0 {
		return math.NaN()
	}
	s = strings.TrimLeft(s[:end], "0")
	x := 0.0
	switch {
	case s == "":
	case base == 10:
		x, _ = strconv.ParseFloat(s, 64) // infinite if it is too large
	case base&(base-1) == 0:
		if len(s) > 1024 {
			x = math.Inf(1)
			break
		}
		n, _ := new(big.Int).SetString(s, int(base))
		x, _ = new(big.Float).SetInt(n).Float64()
	default:
		for s != "" {
			part, by := uint32(0), uint32(1)
			for s != "" && by*uint32(base) <= math.MaxUint32/36 {
				part, by, s = part*uint32(base)+digit(s[0]), by*uint32(base), s[1:]
			}
			x = float64(x*float64(by)) + float64(part)
		}
	}
	if negative {
		return -x
	}
	return x
}

// digit is the value of a digit, or a large number.
func digit(c byte) uint32 {
	switch {
	case '0' <= c && c <= '9':
		return uint32(c - '0')
	case 'a' <= c|0x20 && c|0x20 <= 'z':
		return uint32(c|0x20-'a') + 10
	}
	return 99
}

// IsSpace reports whether r is what JavaScript calls white space, which is \s in
// its regular expressions.
func IsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// Format is String(x).
func Format(x float64) string {
	switch abs := math.Abs(x); {
	case x != x:
		return "NaN"
	case math.IsInf(x, 1):
		return "Infinity"
	case math.IsInf(x, -1):
		return "-Infinity"
	case x == 0: // -0 too
		return "0"
	case abs >= 1e21 || abs < 1e-6:
		// "1e-07" in Go is "1e-7" in JavaScript
		mantissa, exp, _ := strings.Cut(strconv.FormatFloat(x, 'e', -1, 64), "e")
		return mantissa + "e" + exp[:1] + strings.TrimLeft(exp[1:], "0")
	}
	return strconv.FormatFloat(x, 'f', -1, 64)
}

// Round is Math.round(x).
func Round(x float64) float64 {
	whole := math.Ceil(x)
	if whole-0.5 > x {
		whole--
	}
	return whole
}

// Fixed is Number(x.toFixed(digits)).
func Fixed(x float64, digits int) float64 {
	if x == 0 || !(math.Abs(x) < 1e21) {
		return x + 0
	}
	x, _ = strconv.ParseFloat(ToFixed(x, digits), 64)
	return x
}

// ToFixed is x.toFixed(digits).
func ToFixed(x float64, digits int) string {
	switch {
	case !(math.Abs(x) < 1e21):
		return Format(x)
	// Halfway between two results, JavaScript takes the one that is further from
	// 0, and Go the even one. Only odd multiples of a power of 1/2 are there.
	case math.Mod(math.Ldexp(math.Abs(x), digits+1), 2) == 1:
		return new(big.Rat).SetFloat64(x).FloatString(digits)
	}
	return strconv.FormatFloat(x+0, 'f', digits, 64) // -0 is 0 there
}

// ToPrecision is x.toPrecision(digits), with at least one digit.
func ToPrecision(x float64, digits int) string {
	if x-x != 0 {
		return Format(x)
	}
	// All digits of the number, which has fewer than 800: halfway between two
	// results, JavaScript takes the larger one, and Go the even one.
	all, exp, _ := strings.Cut(strconv.FormatFloat(math.Abs(x), 'e', 800, 64), "e")
	d := []byte("0" + all[:1] + all[2:])
	e, _ := strconv.Atoi(exp)
	up := d[digits+1] >= '5'
	d = d[:digits+1]
	for i := digits; up; i-- {
		if up = d[i] == '9'; up {
			d[i] = '0'
		} else {
			d[i]++
		}
	}
	if d[0] == '0' {
		d = d[1:]
	} else { // 9.99 with two digits is 10
		d, e = d[:digits], e+1
	}
	s := string(d)
	switch {
	case e < -6 || e >= digits:
		if digits > 1 {
			s = s[:1] + "." + s[1:]
		}
		if s += "e"; e > 0 {
			s += "+"
		}
		s += strconv.Itoa(e)
	case e < 0:
		s = "0." + strings.Repeat("0", -e-1) + s
	case e < digits-1:
		s = s[:e+1] + "." + s[e+1:]
	}
	if x < 0 {
		s = "-" + s
	}
	return s
}
