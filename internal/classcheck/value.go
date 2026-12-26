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
	if s != "" && 'a' <= s[0] && s[0] <= 'z' && s[len(s)-1] != ')' && !sizeRe.MatchString(s) {
		return word, 0 // as most values are, without the time for the other expressions
	}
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
		if _, bare, _ := c.unprefix(name[:i]); ratios[bare] {
			if class := name[:i] + "-[" + name[i+1:] + "]"; c.has(class) {
				return []string{class}, true
			}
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
		class := c.exact(name[:i], *vs, n)
		if class == "" {
			return classes, true
		}
		if n >= 200 && strings.HasSuffix(class, "rem]") { // w-600 was hardly meant to be 150rem
			if classes = []string{name[:i] + "-[" + name[i+1:] + "px]"}; n >= 300 {
				return classes, true
			}
		}
		for _, v := range r.sizes { // max-w-128 is as wide as max-w-lg
			if named := name[:i+1] + v.text; name[:i]+"-["+c.classValue(named)+"]" == class {
				class = named
			}
		}
		return append(classes, class), true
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
	if whole := math.Round(factor); math.Abs(factor-whole) < factor*0.0001 {
		factor = whole // 5/6 is 83.333333%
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
		if m := amountRe.FindStringSubmatch(value); m != nil && units[m[2]] != nil {
			_, bare, _ := c.unprefix(name[:i])
			if first, _, _ := strings.Cut(bare, "-"); !units[m[2]][first] {
				if class := name[:i+1] + m[1]; c.has(class) { // py-2s
					return class
				}
				continue
			}
		}
		if class := name[:i] + "-[" + strings.ReplaceAll(value, " ", "_") + "]"; c.has(class) {
			return class
		}
	}
	return ""
}

// sameValue returns the class for one with a name or a fraction that only other
// utilities have for a length: min-w-[24rem] for min-w-sm, because max-w-sm is
// that wide, and py-0.5 and py-[50%] for py-1/2.
func (c *Checker) sameValue(bare string) []string {
	var out []string
	try := func(class string) {
		if class = c.full("", class); c.has(class) && len(out) < maxSuggestions {
			out = append(out, class)
		}
	}
	for i := len(bare) - 1; i > 0; i-- {
		if bare[i] != '-' {
			continue
		}
		root, text := bare[:i], bare[i+1:]
		kind, n := parseValue(text)
		others := [...]string{"w", "max-w"}
		if heights[root] {
			others = [...]string{"h", "max-w"}
		} else if !widths[root] {
			if r := c.roots[c.full("", root)]; r != nil && len(r.numbers) > 2 && kind == fraction && !c.isColor(c.full("", bare)) {
				try(root + "-" + trimFloat(n))
				try(root + "-[" + trimFloat(n*100) + "%]")
			}
			continue
		}
		if kind != size && kind != fraction && text != "screen" {
			continue
		}
		for _, other := range others {
			switch class := c.full("", other+"-"+text); {
			case other == root || len(out) > 0 || !c.has(class):
			case c.version == 3:
				try(root + "-[" + c.classValue(class) + "]")
			case kind == size:
				try(root + "-(--container-" + text + ")")
			}
		}
		if class := "max-w-" + text; len(out) > 0 && kind == size && root != "min-w" && root != "min-h" {
			try(class) // no page is as high as that
		}
	}
	return out
}

// ofColor returns the classes for a colour that is written without what it is
// for: text-zinc-300, bg-zinc-300 and border-zinc-300 for zinc-300.
func (c *Checker) ofColor(bare string) []string {
	var out []string
	if first, _, _ := strings.Cut(bare, "-"); palette[first] || tokens[first] {
		for _, root := range [...]string{"text-", "bg-", "border-"} {
			if class := c.full("", root+bare); c.has(class) && c.isColor(class) {
				out = append(out, class)
			}
		}
	}
	return out
}
