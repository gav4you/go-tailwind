package classcheck

import "strings"

// distance returns how far typed is from class, in slips of one letter. The
// commoner ones count for a little less than one: a letter left out, two
// swapped, one typed twice, the key next to it. A dash left out or added
// counts for half, a changed digit for two, since numbers are seldom typed
// wrong. Over limit, the result is not exact.
func distance(typed, class string, limit float64) float64 {
	if d := float64(len(typed) - len(class)); d > limit*2 || -d > limit*2 {
		return limit + 1
	}
	missing := func(c byte) float64 {
		if c == '-' {
			return 0.5
		}
		return 0.8
	}
	extra := func(i int) float64 {
		switch {
		case typed[i] == '-':
			return 0.5
		case i > 0 && typed[i] == typed[i-1]:
			return 0.7
		}
		return 0.9
	}
	var buf [3][64]float64
	if len(class) >= len(buf[0]) {
		return limit + 1
	}
	before, prev, row := buf[0][:], buf[1][:], buf[2][:]
	for j := range len(class) {
		prev[j+1] = prev[j] + missing(class[j])
	}
	for i := range len(typed) {
		row[0] = prev[0] + extra(i)
		least := row[0]
		for j := range len(class) {
			d := min(prev[j]+changed(typed[i], class[j]), prev[j+1]+extra(i), row[j]+missing(class[j]))
			if i > 0 && j > 0 && typed[i] == class[j-1] && typed[i-1] == class[j] && typed[i] != typed[i-1] {
				d = min(d, before[j-1]+0.8)
			}
			row[j+1] = d
			least = min(least, d)
		}
		if least > limit {
			return limit + 1
		}
		before, prev, row = prev, row, before
	}
	return prev[len(class)]
}

// letterSet returns the set of the letters and digits in s, one bit each.
func letterSet(s string) uint64 {
	var set uint64
	for i := range len(s) {
		switch c := s[i]; {
		case c >= 'a' && c <= 'z':
			set |= 1 << (c - 'a')
		case isDigit(c):
			set |= 1 << (26 + c - '0')
		}
	}
	return set
}

func changed(typed, letter byte) float64 {
	switch {
	case typed == letter:
		return 0
	case isDigit(typed) || isDigit(letter):
		return 2
	case nextTo(typed, letter):
		return 0.9
	}
	return 1
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// nextTo reports whether two letters are neighbours on a QWERTY keyboard.
func nextTo(a, b byte) bool {
	const rows = "qwertyuiop.asdfghjkl..zxcvbnm..."
	i, j := strings.IndexByte(rows, a), strings.IndexByte(rows, b)
	if i < 0 || j < 0 || a == '.' || b == '.' {
		return false
	}
	switch i - j {
	case 1, -1, 11, -11, 10, -10:
		return true
	}
	return false
}

func commonPrefix(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}
