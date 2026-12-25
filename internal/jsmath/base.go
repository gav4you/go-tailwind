package jsmath

import (
	"math"
	"slices"
	"strconv"
)

// ToBase is x.toString(base). How many digits a number gets is V8's own choice: this
// follows DoubleToRadixCString in its src/numbers/conversions.cc, see licenses/v8.txt.
func ToBase(x float64, base int) string {
	if base == 10 || x-x != 0 {
		return Format(x)
	}
	size, by := math.Abs(x), float64(base)
	whole, fraction := math.Modf(size)
	// Digits are left out when they are worth less than half the distance to the next number.
	least := max((math.Nextafter(size, math.Inf(1))-size)/2, math.SmallestNonzeroFloat64)
	var digits []int
	for fraction >= least {
		fraction, least = float64(fraction*by), float64(least*by)
		digit := math.Floor(fraction)
		digits, fraction = append(digits, int(digit)), fraction-digit
		if (fraction > 0.5 || fraction == 0.5 && int(digit)%2 == 1) && fraction+least > 1 {
			// The last digit goes up by one, and the one before it when it was the largest.
			for len(digits) > 0 && digits[len(digits)-1] == base-1 {
				digits = digits[:len(digits)-1]
			}
			if len(digits) > 0 {
				digits[len(digits)-1]++
			} else {
				whole++
			}
			break
		}
	}

	var text []byte // from the end
	for _, digit := range slices.Backward(digits) {
		text = strconv.AppendInt(text, int64(digit), base)
	}
	if len(digits) > 0 {
		text = append(text, '.')
	}
	for whole/by >= 1<<53 { // the number doesn't have these digits
		whole /= by
		text = append(text, '0')
	}
	for {
		digit := math.Mod(whole, by)
		text = strconv.AppendInt(text, int64(digit), base)
		if whole = (whole - digit) / by; whole <= 0 {
			break
		}
	}
	if x < 0 {
		text = append(text, '-')
	}
	slices.Reverse(text)
	return string(text)
}
