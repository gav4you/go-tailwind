// Package jslang is what JavaScript does by the rules of a language: the order of texts, their
// letters, and numbers as people read them. It knows this for texts in ASCII, in the languages that
// treat them as English does, and has it from Node.
package jslang

import (
	"slices"
	"strings"
)

// Default returns the language of the system, with the region if there is one, such as "da-DK".
// It is "en-US" when none is set, and "" for one without a name.
func Default() string {
	name, _, _ := strings.Cut(setting(), ".")
	switch name {
	case "C", "POSIX":
		return "en-US"
	}
	return strings.ReplaceAll(name, "_", "-")
}

// plain are the languages that treat texts in ASCII as English does. Among the others are Danish,
// where "aa" comes after "z", and Turkish, where a capital "i" has a dot.
var plain = strings.Fields(`af am ar as be bg bn bo ca de dz el en eo es fa ff fi fr ga gl gu he hi hy id in is it iw
	ja ka kk kl km kn ko ku ky lb ln lo mk ml mn mr ms my ne nl or pa pl ps pt ro ru se si sl st sv sw ta te ug uk ur vi wo xh
	yi zh zu`)

// Plain reports whether a language is one of these. The one without a name is.
func Plain(tag string) bool {
	name, region, _ := strings.Cut(tag, "-")
	return tag == "" || slices.Contains(plain, strings.ToLower(name)) && (region == "" || len(region) == 2 || len(region) == 3)
}

// Options are those of localeCompare().
type Options struct {
	Numeric           bool   // 2xl before 10xl
	Sensitivity       string // "base" and "accent" take a for A
	CaseFirst         string // "upper" sorts A before a
	IgnorePunctuation bool   // spaces, dashes and the like don't count
}

// order has the characters of ASCII in the order of the plain languages. The others, which are
// control characters, don't count.
const order = "\t\n\v\f\r _-,;:!?.'\"()[]{}@*/\\&#%`^+<=>|~$0123456789abcdefghijklmnopqrstuvwxyz"

// letter is a letter, or a whole number, as Compare looks at it.
type letter struct {
	place  int    // in order
	number string // without the zeros in front
	upper  bool
}

// Compare is a.localeCompare(b) in one of the plain languages. It returns -1, 0 or 1. ok is false
// for texts that are not in ASCII.
func Compare(a, b string, o Options) (result int, ok bool) {
	if a == b {
		return 0, true
	}
	if !o.Numeric && !o.IgnorePunctuation && isName(a) && isName(b) {
		return strings.Compare(a, b), true
	}
	return compare(a, b, o)
}

// isName reports whether a text has only small letters, digits and dashes, as the names in CSS.
// order has these as their bytes are.
func isName(s string) bool {
	for i := 0; i < len(s); i++ {
		if b := s[i]; (b < 'a' || b > 'z') && !isDigit(b) && b != '-' {
			return false
		}
	}
	return true
}

func compare(a, b string, o Options) (result int, ok bool) {
	x, ok := letters(a, o)
	y, okToo := letters(b, o)
	if !ok || !okToo {
		return 0, false
	}
	result = slices.CompareFunc(x, y, func(a, b letter) int {
		if a.place != b.place {
			return a.place - b.place
		}
		if n := len(a.number) - len(b.number); n != 0 {
			return n
		}
		return strings.Compare(a.number, b.number)
	})
	if result == 0 && o.Sensitivity != "base" && o.Sensitivity != "accent" {
		result = slices.CompareFunc(x, y, func(a, b letter) int {
			switch {
			case a.upper == b.upper:
				return 0
			case a.upper == (o.CaseFirst == "upper"):
				return -1
			}
			return 1
		})
	}
	return max(-1, min(result, 1)), true
}

// maxDigits is how long a number can be. ICU, which Node has the order from, takes a longer one
// for several.
const maxDigits = 254

func letters(s string, o Options) (all []letter, ok bool) {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b >= 0x80 {
			return nil, false
		}
		l := letter{upper: b >= 'A' && b <= 'Z'}
		if l.upper {
			b += 'a' - 'A'
		}
		l.place = strings.IndexByte(order, b)
		if l.place < 0 || o.IgnorePunctuation && l.place < strings.IndexByte(order, '`') {
			continue
		}
		if o.Numeric && isDigit(b) {
			end := i + 1
			for end < len(s) && isDigit(s[end]) {
				end++
			}
			l.place, l.number = strings.IndexByte(order, '0'), strings.TrimLeft(s[i:end], "0")
			if len(l.number) > maxDigits {
				return nil, false
			}
			i = end - 1
		}
		all = append(all, l)
	}
	return all, true
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// PlainNumbers reports whether numbers in a language are written as Number does it.
func PlainNumbers(tag string) bool {
	return slices.Contains([]string{"en", "en-US", "en-GB", "en-CA", "en-AU", "en-NZ", "en-IE"}, tag)
}

// Number is x.toLocaleString("en"): 1234.5678 is 1,234.568.
func Number(x float64) string { return plainNumber.Format(x) }

var plainNumber, _ = NewNumberFormat(func(string) any { return nil })
