package jslang

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// NumberFormat is how Intl.NumberFormat writes numbers in a language for which
// [PlainNumbers] is true, by the options of the same names.
type NumberFormat struct {
	minInteger               int
	minFraction, maxFraction int
	minDigits, maxDigits     int // the significant ones, 0 if no option is for them
	grouping                 string
	percent                  bool
}

// FitsNumber reports whether a number as text has no more digits than a number can have, so
// that Format writes it as Intl.NumberFormat writes the text.
func FitsNumber(text string) bool {
	digits := 0
	for i := range len(text) {
		if isDigit(text[i]) {
			digits++
		}
	}
	return digits <= 15
}

// RangeError is a mistake in the options that is one in JavaScript too.
type RangeError string

func (e RangeError) Error() string { return string(e) }

// Unsupported names an option that NumberFormat does not have.
type Unsupported string

func (e Unsupported) Error() string { return "the option " + string(e) }

// usual are the options with one value that NumberFormat has.
var usual = [][2]string{
	{"notation", "standard"}, {"numberingSystem", "latn"}, {"roundingIncrement", "1"}, {"roundingMode", "halfExpand"},
	{"roundingPriority", "auto"}, {"signDisplay", "auto"}, {"trailingZeroDisplay", "auto"},
}

// NewNumberFormat reads the options. option gives the value of one: a bool, a float64, a
// string, or nil if it is undefined. The error is a [RangeError] or [Unsupported].
func NewNumberFormat(option func(name string) any) (f *NumberFormat, err error) {
	f = &NumberFormat{}
	for _, o := range usual {
		if v := option(o[0]); v != nil && fmt.Sprint(v) != o[1] {
			return nil, Unsupported(o[0])
		}
	}
	switch v := option("style"); v {
	case nil, "decimal":
	case "percent":
		f.percent = true
	default:
		return nil, Unsupported("style")
	}
	// number is an option from low to high.
	number := func(name string, low, high, otherwise int) int {
		var x float64
		switch v := option(name).(type) {
		case nil:
			return otherwise
		case float64:
			x = v
		case bool:
			if v {
				x = 1
			}
		default:
			err = Unsupported(name)
			return otherwise
		}
		if !(x >= float64(low) && x <= float64(high)) && err == nil {
			err = RangeError(name + " value is out of range.")
		}
		return int(x)
	}
	f.minInteger = number("minimumIntegerDigits", 1, 21, 1)
	has := func(names ...string) bool {
		return slices.ContainsFunc(names, func(name string) bool { return option(name) != nil })
	}
	usualFraction := 3
	if f.percent {
		usualFraction = 0
	}
	switch {
	case has("minimumSignificantDigits", "maximumSignificantDigits"):
		f.minDigits = number("minimumSignificantDigits", 1, 21, 1)
		f.maxDigits = number("maximumSignificantDigits", max(f.minDigits, 1), 21, 21)
	case has("minimumFractionDigits", "maximumFractionDigits"):
		const none = -1
		f.minFraction = number("minimumFractionDigits", 0, 100, none)
		f.maxFraction = number("maximumFractionDigits", 0, 100, none)
		switch {
		case err != nil:
		case f.minFraction == none:
			f.minFraction = 0
		case f.maxFraction == none:
			f.maxFraction = max(usualFraction, f.minFraction)
		case f.minFraction > f.maxFraction:
			err = RangeError("maximumFractionDigits value is out of range.")
		}
	default:
		f.maxFraction = usualFraction
	}
	if err != nil {
		return nil, err
	}
	switch v := option("useGrouping"); v {
	case nil, "true", "false", "auto":
		f.grouping = "auto"
	case true, "always":
		f.grouping = "always"
	case false, 0.0, "":
	case "min2":
		f.grouping = "min2"
	default:
		return nil, Unsupported("useGrouping")
	}
	return f, nil
}

// Format writes a number.
func (f *NumberFormat) Format(x float64) string {
	text, sign := "", ""
	if math.Signbit(x) {
		sign = "-"
	}
	switch {
	case x != x:
		return "NaN" + f.unit()
	case math.IsInf(x, 0):
		text = "∞"
	default:
		text = f.digits(math.Abs(x))
	}
	return sign + text + f.unit()
}

func (f *NumberFormat) unit() string {
	if f.percent {
		return "%"
	}
	return ""
}

// digits writes a number that is not negative. It is rounded as it is written, half up.
func (f *NumberFormat) digits(x float64) string {
	mantissa, exponent, _ := strings.Cut(strconv.FormatFloat(x, 'e', -1, 64), "e")
	digits := strings.TrimRight(strings.Replace(mantissa, ".", "", 1), "0")
	whole, _ := strconv.Atoi(exponent)
	whole++ // the digits before the point
	if digits == "" {
		whole = 0
	} else if f.percent {
		whole += 2
	}

	keep, fraction := whole+f.maxFraction, f.minFraction
	if f.maxDigits > 0 {
		keep = f.maxDigits
	}
	if keep < len(digits) {
		up := keep >= 0 && digits[keep] >= '5'
		digits = strings.TrimRight(digits[:max(keep, 0)], "0")
		if up {
			digits, whole = plusOne(digits, keep, whole)
		}
	}
	if f.maxDigits > 0 {
		fraction = f.minDigits - whole
		if digits == "" {
			fraction = f.minDigits - 1
		}
	}
	// With zeros for the places that it has no digits for.
	if whole < 0 {
		digits, whole = strings.Repeat("0", -whole)+digits, 0
	}
	digits += strings.Repeat("0", max(whole+max(fraction, 0)-len(digits), 0))
	integer, rest := digits[:whole], digits[whole:]
	integer = strings.Repeat("0", max(f.minInteger-len(integer), 0)) + integer

	if f.grouping != "" && !(f.grouping == "min2" && len(integer) < 5) {
		var groups []string
		for ; len(integer) > 3; integer = integer[:len(integer)-3] {
			groups = append(groups, integer[len(integer)-3:])
		}
		groups = append(groups, integer)
		slices.Reverse(groups)
		integer = strings.Join(groups, ",")
	}
	if rest = trimZeros(rest, max(fraction, 0)); rest != "" {
		return integer + "." + rest
	}
	return integer
}

// plusOne adds one to the last of n digits, which are written without the zeros at the end.
func plusOne(digits string, n, whole int) (string, int) {
	d := []byte(digits + strings.Repeat("0", n-len(digits)))
	for i := n - 1; i >= 0; i-- {
		if d[i] < '9' {
			d[i]++
			return strings.TrimRight(string(d[:i+1]), "0"), whole
		}
	}
	return "1", whole + 1
}

// trimZeros takes the zeros off the end, but leaves n digits.
func trimZeros(digits string, n int) string {
	for len(digits) > n && digits[len(digits)-1] == '0' {
		digits = digits[:len(digits)-1]
	}
	return digits
}
