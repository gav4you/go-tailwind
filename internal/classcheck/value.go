package classcheck

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

type valueKind int

const (
	word     valueKind = iota
	number             // 4, 0.5
	size               // sm, 2xl
	fraction           // 1/2
	length             // 100px, 50%, 1.5rem, 200ms
	hexColor           // #fff
	function           // calc(100%-2rem), var(--x)
)

var (
	numberRe   = lazyregexp.New(`^\d*\.?\d+$`)
	sizeRe     = lazyregexp.New(`^(\d*)(xs|sm|md|base|lg|xl)$`)
	fractionRe = lazyregexp.New(`^(\d+)/(\d+)$`)
	lengthRe   = lazyregexp.New(`^\d*\.?\d+(?:%|px|r?em|[sld]?v[hw]|vmin|vmax|ch|ex|fr|cm|mm|in|pt|pc|m?s|deg|g?rad|turn)$`)
	hexColorRe = lazyregexp.New(`^#(?:[0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	functionRe = lazyregexp.New(`^(?:calc|min|max|clamp|var|rgba?|hsla?|url|theme|repeat|minmax|fit-content)\(.*\)$`)
)

// parseValue tells what a value looks like and, for those that go in order,
// where it stands.
func parseValue(s string) (valueKind, float64) {
	if numberRe.MatchString(s) {
		n, _ := strconv.ParseFloat(s, 64)
		return number, n
	}
	if m := fractionRe.FindStringSubmatch(s); m != nil {
		a, _ := strconv.ParseFloat(m[1], 64)
		b, _ := strconv.ParseFloat(m[2], 64)
		if b == 0 {
			return word, 0
		}
		return fraction, a / b
	}
	if m := sizeRe.FindStringSubmatch(s); m != nil {
		n := 1.0
		if m[1] != "" {
			n, _ = strconv.ParseFloat(m[1], 64)
		}
		switch m[2] {
		case "xs":
			return size, -n
		case "sm":
			return size, 0
		case "md", "base":
			return size, 1
		case "lg":
			return size, 2
		}
		return size, 2 + n
	}
	switch {
	case lengthRe.MatchString(s):
		return length, 0
	case hexColorRe.MatchString(s):
		return hexColor, 0
	case functionRe.MatchString(s):
		return function, 0
	}
	return word, 0
}

// nearValues returns the classes with the values on either side of the one
// name asks for: p-12 and p-14 for p-13, and p-[3.25rem], which is what p-13
// would be. ok is false when name does not end in a value of a kind that its
// root takes.
func (c *Checker) nearValues(name string) (classes []string, ok bool) {
	for i := len(name) - 1; i > 0; i-- {
		if name[i] != '-' {
			continue
		}
		r := c.roots[name[:i]]
		if r == nil {
			continue
		}
		kind, n := parseValue(name[i+1:])
		vs := r.values(kind)
		if vs == nil || len(*vs) == 0 {
			continue
		}
		below, above := -1, -1
		for j, v := range *vs {
			if v.n <= n {
				below = j
			} else if above < 0 {
				above = j
			}
		}
		if kind == number {
			if classes = c.nextNumbers(name[:i+1], n); len(classes) > 0 {
				return classes, true
			}
		}
		add := func(j int) {
			if j >= 0 {
				classes = append(classes, name[:i+1]+(*vs)[j].text)
			}
		}
		switch {
		case below >= 0 && (*vs)[below].n == n:
			add(below)
			return classes, true
		case below >= 0 && above >= 0 && (*vs)[above].n-n < n-(*vs)[below].n:
			add(above)
			add(below)
		default:
			add(below)
			add(above)
		}
		if class := c.exact(name[:i], *vs, n); class != "" {
			classes = append(classes, class)
		}
		return classes, true
	}
	return nil, false
}

// nextNumbers returns start with the numbers on either side of n, for one that
// takes all quarters, as p- does in Tailwind 4, or all whole numbers, as z-.
func (c *Checker) nextNumbers(start string, n float64) []string {
	if c.version != 4 {
		return nil
	}
	var classes []string
	for _, step := range [...]float64{0.25, 1} {
		near, far := math.Floor(n/step)*step, math.Ceil(n/step)*step
		if far-n < n-near {
			near, far = far, near
		}
		for _, x := range [...]float64{near, far} {
			if class := start + trimFloat(x); c.has(class) && !slices.Contains(classes, class) {
				classes = append(classes, class)
			}
		}
		if len(classes) > 0 {
			break
		}
	}
	return classes
}

func trimFloat(n float64) string { return strconv.FormatFloat(math.Round(n*1e6)/1e6, 'f', -1, 64) }

var amountRe = lazyregexp.New(`^(-?\d*\.?\d+)([a-z%]*)$`)

// exact returns root with the value in brackets that its scale comes to at n,
// "" when the theme's values are not a scale.
func (c *Checker) exact(root string, vs []value, n float64) string {
	factor, unit, seen := 0.0, "", 0
	if n < vs[0].n && strings.HasSuffix(root, "leading") {
		return root + "-[" + trimFloat(n) + "]" // leading-1.5 is a line height of 1.5
	}
	for _, v := range vs {
		if v.n == 0 {
			continue
		}
		m := amountRe.FindStringSubmatch(c.classValue(root + "-" + v.text))
		if m == nil {
			return ""
		}
		x, _ := strconv.ParseFloat(m[1], 64)
		if seen > 0 && (m[2] != unit || math.Abs(x/v.n-factor) > factor*0.001) {
			return ""
		}
		factor, unit, seen = x/v.n, m[2], seen+1
	}
	if seen < 2 {
		return ""
	}
	class := root + "-[" + trimFloat(n*factor) + unit + "]"
	if !c.has(class) {
		return ""
	}
	return class
}

// inBrackets returns name with its value in brackets, for a value that
// Tailwind only takes in brackets: w-100px is w-[100px]. "" when it has none.
func (c *Checker) inBrackets(name string) string {
	for i := 1; i < len(name)-1; i++ {
		if name[i] != '-' {
			continue
		}
		value := name[i+1:]
		kind, _ := parseValue(value)
		if kind != length && kind != hexColor && kind != function && (kind != fraction || !strings.HasSuffix(name[:i], "aspect")) {
			continue
		}
		if class := name[:i] + "-[" + strings.ReplaceAll(value, " ", "_") + "]"; c.has(class) {
			return class
		}
	}
	return ""
}
