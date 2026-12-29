package upgrade

import (
	"slices"
	"strconv"
	"strings"
)

// Leading keeps the line heights of an element that has a size of its own for the text in
// some state, as in `leading-tight text-xl md:text-2xl`. In Tailwind 3 every size brings its
// line height, so `md:text-2xl` wins against `leading-tight`. In Tailwind 4 a size has no line
// height next to a class for it, whatever its variants are. There `md:text-2xl/8` says so.
type Leading struct {
	Separator string
	// Sets returns the value that a class of Tailwind 3 gives to a property, or "".
	Sets func(class, property string) string
	// Order says which of two lists of variants has its rules later in Tailwind 3.
	Order func(a, b string) int
	// Theme returns the value of a variable in the theme of Tailwind 4, or "".
	Theme func(variable string) string
}

// Upgrade is for [Element].
func (l *Leading) Upgrade(classes []*Class, _ func(c *Class, message string)) {
	var heights []string // the variants of the classes that are only for the line height
	for _, c := range classes {
		if strings.Contains(c.Name, "leading-") && l.Sets(c.Name, "line-height") != "" && l.Sets(c.Name, "font-size") == "" {
			variants, _ := CutVariants(c.Name, l.Separator)
			heights = append(heights, variants)
		}
	}
	if len(heights) == 0 {
		l.keepHeights(classes)
		return
	}
	for _, c := range classes {
		variants, name := CutVariants(c.Name, l.Separator)
		height := ""
		if !c.Changed && strings.Contains(name, "text-") && !strings.Contains(name, "/") && l.Sets(c.Name, "font-size") != "" {
			height = l.Sets(c.Name, "line-height")
		}
		if height == "" {
			continue
		}
		for _, other := range heights {
			if other != variants && l.Order(strings.TrimSuffix(other, l.Separator), strings.TrimSuffix(variants, l.Separator)) < 0 {
				c.Replace(c.Name + "/" + leadingName(height))
				break
			}
		}
	}
}

// keepHeights is for `text-sm md:text-[1rem]`. The second class has no line height, so in Tailwind
// 3 that of the first one stays. In Tailwind 4 that is a multiple of the size, and grows with it.
func (l *Leading) keepHeights(classes []*Class) {
	for _, c := range classes {
		variants, name := CutVariants(c.Name, l.Separator)
		if c.Changed || variants == "" || !strings.Contains(name, "text-[") || strings.Contains(name, "/") ||
			l.Sets(c.Name, "font-size") == "" || l.Sets(c.Name, "line-height") != "" {
			continue
		}
		height, last := "", ""
		for _, other := range classes {
			from, size := CutVariants(other.Name, l.Separator)
			i, value := strings.Index(size, "text-"), l.Sets(other.Name, "line-height")
			if other == c || i < 0 || value == "" || !strings.Contains(l.Theme("--"+size[i:]+"--line-height"), "calc(") ||
				!isSubset(variantsOf(other.Name, l.Separator), variantsOf(c.Name, l.Separator)) && !l.isNarrower(from, variants) {
				continue
			}
			if height == "" || l.Order(strings.TrimSuffix(last, l.Separator), strings.TrimSuffix(from, l.Separator)) < 0 {
				height, last = value, from
			}
		}
		if height != "" {
			c.Replace(c.Name + "/" + leadingName(height))
		}
	}
}

// isNarrower reports whether a is a screen that b is wider than, as in `md:` and `lg:`.
func (l *Leading) isNarrower(a, b string) bool {
	a, b = strings.TrimSuffix(a, l.Separator), strings.TrimSuffix(b, l.Separator)
	return l.Theme("--breakpoint-"+a) != "" && l.Theme("--breakpoint-"+b) != "" && l.Order(a, b) < 0
}

// leadingName returns the modifier for a line height: 8 for 2rem.
func leadingName(height string) string {
	if number, ok := strings.CutSuffix(height, "rem"); ok {
		if n, err := strconv.ParseFloat(number, 64); err == nil && n*4 >= 3 && n*4 <= 10 && n*4 == float64(int(n*4)) {
			return strconv.Itoa(int(n * 4))
		}
	}
	return "[" + strings.ReplaceAll(height, " ", "_") + "]"
}

// Outline keeps an `outline-2` that draws nothing: in Tailwind 3 it only says how wide a line
// is, and `outline` that there is one. In Tailwind 4 it does both.
type Outline struct {
	Separator string
	Sets      func(class, property string) string // see [Leading]
}

// Upgrade is for [Element].
func (o *Outline) Upgrade(classes []*Class, _ func(c *Class, message string)) {
	var styles [][]string // the variants of the classes that say whether there is a line
	for _, c := range classes {
		if strings.Contains(c.Name, "outline") && (o.Sets(c.Name, "outline-style") != "" || o.Sets(c.Name, "outline") != "") {
			styles = append(styles, variantsOf(c.Name, o.Separator))
		}
	}
	for _, c := range classes {
		if c.Changed || !strings.Contains(c.Name, "outline") {
			continue
		}
		width := o.Sets(c.Name, "outline-width")
		variants := variantsOf(c.Name, o.Separator)
		if width == "" || width == "0px" || slices.ContainsFunc(styles, func(s []string) bool { return isSubset(s, variants) }) {
			continue
		}
		lead, name := CutVariants(c.Name, o.Separator)
		if strings.HasPrefix(name, "!") {
			lead += "!"
		}
		c.Replace(lead + "[outline-width:" + strings.ReplaceAll(width, " ", "_") + "]")
	}
}

// variantsOf returns the variants of a class.
func variantsOf(class, separator string) (variants []string) {
	rest, _ := CutVariants(class, separator)
	for rest != "" {
		var first string
		first, rest = CutFirstVariant(rest, separator)
		variants = append(variants, first)
	}
	return variants
}
