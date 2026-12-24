package classcheck

import (
	"math/bits"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// judgeName judges a class without its variants and !. likely says that they
// show it to be Tailwind's.
func (c *Checker) judgeName(name string, likely bool) Finding {
	sign, bare, prefixed := c.unprefix(name)
	if c.prefix != "" && !prefixed {
		// Another stylesheet can well have a class of the same name: that is
		// what a prefix is for.
		if full := c.full(sign, bare); c.Exists(full) {
			return Finding{Likely: likely, Suggestions: []string{full}}
		}
		return Finding{Likely: likely}
	}
	return c.judgeBare(sign, bare, likely || prefixed)
}

// unprefix splits a class into its minus sign and its name without the prefix.
func (c *Checker) unprefix(name string) (sign, bare string, prefixed bool) {
	if strings.HasPrefix(name, "-") {
		sign, name = "-", name[1:]
	}
	if c.prefix != "" && strings.HasPrefix(name, c.prefix) {
		return sign, name[len(c.prefix):], true
	}
	return sign, name, false
}

func (c *Checker) full(sign, bare string) string { return sign + c.prefix + bare }

func (c *Checker) judgeBare(sign, bare string, likely bool) Finding {
	f := Finding{Likely: likely || strings.ContainsAny(bare, "[]") || looksLikeTailwind(bare)}
	near, isValue := c.nearValues(c.full(sign, bare))
	if s := c.renamed(sign, bare); len(s) > 0 {
		for _, class := range near { // h-100 can be h-full or h-[25rem]
			if len(s) < maxSuggestions && !slices.Contains(s, class) {
				s = append(s, class)
			}
		}
		f.Suggestions = s
		f.Likely = f.Likely || strings.Contains(bare, "-") && !strings.HasPrefix(bare, "d-") && !strings.HasPrefix(bare, "fw-")
		return f
	}
	if isValue {
		return Finding{Likely: true, Suggestions: near}
	}
	if s := c.full(sign, bare) + "-500"; c.Has(s) { // bg-red
		return Finding{Likely: true, Suggestions: []string{s}}
	}
	if s := c.responsive(sign, bare); s != "" {
		f.Suggestions = []string{s}
		return f
	}
	if root, value, _ := strings.Cut(bare, "-"); colored[root] && tokens[value] {
		return f // a colour that the config lacks, not a slip for another
	}
	if base, modifier, ok := strings.Cut(bare, "/"); ok && !strings.Contains(modifier, "]") {
		if class := c.full(sign, base); c.Has(class) {
			return Finding{Likely: true, Suggestions: c.nearModifiers(class, modifier)}
		}
		f = c.judgeBare(sign, base, f.Likely)
		out := f.Suggestions[:0:0]
		for _, s := range f.Suggestions {
			if s += "/" + modifier; c.Has(s) {
				out = append(out, s)
			}
		}
		f.Suggestions = out
		return f
	}
	if r := c.roots[c.full(sign, bare)]; r != nil && len(r.numbers) > 2 && strings.Contains(bare, "-") { // grid-cols
		return Finding{Likely: true}
	}
	near, slip := c.nearest(c.full(sign, bare), f.Likely)
	f.Suggestions = near
	f.Likely = f.Likely || slip
	return f
}

var responsiveRe = regexp.MustCompile(`^([a-z]+(?:-[a-z]+)*?)-(sm|md|lg|xl)-(.+)$`)

// responsive returns the class for one that names its breakpoint in the
// middle, as Bootstrap does: md:flex-row for flex-md-row. "" when there is
// none.
func (c *Checker) responsive(sign, bare string) string {
	m := responsiveRe.FindStringSubmatch(bare)
	if m == nil || !c.hasVariant(m[2]) {
		return ""
	}
	class := c.full(sign, m[1]+"-"+m[3])
	if !c.Has(class) {
		renamed := c.renamed(sign, m[1]+"-"+m[3])
		if len(renamed) == 0 {
			return ""
		}
		class = renamed[0]
	}
	return m[2] + c.separator + class
}

var (
	shadeRe     = regexp.MustCompile(`^[a-z][a-z-]*-\d{2,4}$`)
	pixelsRe    = regexp.MustCompile(`^(?:text|rounded|font|leading)-\d+$`)
	looksSizeRe = regexp.MustCompile(`^(?:p|m|px|py|pt|pr|pb|pl|mx|my|mt|mr|mb|ml|gap|gap-x|gap-y|space-x|space-y)-\d*(?:xs|sm|md|lg|xl)$`)
)

// looksLikeTailwind reports whether a class that does not exist was still
// meant as Tailwind's: it has a root that only names a look, or a colour.
func looksLikeTailwind(bare string) bool {
	if pixelsRe.MatchString(bare) || looksSizeRe.MatchString(bare) {
		return true
	}
	parts := strings.Split(bare, "-")
	for i := 1; i < len(parts); i++ {
		root, value := strings.Join(parts[:i], "-"), strings.Join(parts[i:], "-")
		if looks[root] {
			return true
		}
		if palette[parts[i]] && i+1 < len(parts) && shadeRe.MatchString(value) {
			return true
		}
		if colored[root] && (palette[parts[i]] || tokens[parts[i]] || shadeRe.MatchString(value) || value == root) {
			return true
		}
	}
	return false
}

// renamed returns the classes that Tailwind has for a name from CSS or from
// elsewhere.
func (c *Checker) renamed(sign, bare string) []string {
	var out []string
	try := func(name string) {
		class := c.full(sign, name)
		if name == bare || name == "container" || slices.Contains(out, class) || len(out) == maxSuggestions {
			return
		}
		if c.Has(class) {
			out = append(out, class)
		} else if class = c.inBrackets(class); class != "" && !slices.Contains(out, class) {
			out = append(out, class)
		}
	}
	names := []string{bare}
	for _, r := range startRenames {
		if rest, ok := strings.CutPrefix(bare, r.from); ok && (rest == "" || strings.HasSuffix(r.from, "-")) {
			names = append(names, r.to+rest)
		}
	}
	if root, style, _ := strings.Cut(bare, "-"); (root == "text" || root == "font") && textStyles[style] {
		names = append(names, style)
	}
	for _, name := range names {
		try(name)
	}
	for _, name := range names {
		root, rest, ok := strings.Cut(name, "-")
		if !ok {
			continue
		}
		for _, r := range partRenames {
			if with := replacePart(rest, r.from, r.to); with != rest {
				try(root + "-" + with)
				try(root + "-" + with + "-500")
			}
		}
	}
	// grow-1 and border-1 have no number
	if base, ok := strings.CutSuffix(bare, "-1"); ok && len(out) == 0 {
		if v := c.engine.ClassValue(c.full(sign, base)); v == "1" || v == "1px" {
			try(base)
		}
	}
	return out
}

// replacePart replaces a whole part between dashes, or some whole ones.
func replacePart(s, from, to string) string {
	return strings.Trim(strings.Replace("-"+s+"-", "-"+from+"-", "-"+to+"-", 1), "-")
}

// nearModifiers returns class with the opacities next to the one asked for:
// bg-black/30, bg-black/35 and bg-black/[0.33] for bg-black/33.
func (c *Checker) nearModifiers(class, modifier string) []string {
	var out []string
	if kind, n := parseValue(strings.TrimSuffix(modifier, "%")); kind == number && n < 100 {
		for d := 1; d <= 100 && len(out) < 2; d++ {
			for _, m := range [...]int{int(n) - d, int(n) + d} {
				if s := class + "/" + strconv.Itoa(m); m >= 0 && c.Has(s) && len(out) < 2 {
					out = append(out, s)
				}
			}
		}
		if s := class + "/[" + trimFloat(n/100) + "]"; c.Has(s) {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		out = []string{class}
	}
	return out
}

// nearest returns the classes that are the fewest slips away from name. slip
// reports whether it is so few that name can be nothing else. likely says that
// it is one of Tailwind's, whatever its words.
func (c *Checker) nearest(name string, likely bool) (classes []string, slip bool) {
	limit := 1.0
	if len(name) >= 8 {
		limit = 2
	}
	if name == "" || !strings.Contains(name, "-") && name != strings.ToLower(name) {
		return nil, false // Table is a component
	}
	kind, _ := parseValue(name[strings.LastIndexByte(name, '-')+1:])
	type match struct {
		class string
		d     float64
	}
	var best []match
	letters := letterSet(name)
	for i, class := range c.classes {
		// a slip that counts for 0.9 changes two of the letters at most
		if float64(bits.OnesCount64(letters^c.letters[i])) > limit*2/0.9 {
			continue
		}
		if kind != word && !strings.HasSuffix(class, name[strings.LastIndexByte(name, '-')+1:]) {
			continue // the value is no slip, whatever is wrong with the rest
		}
		d := Distance(name, class, limit)
		if d > limit || !resembles(name, class, likely) {
			continue
		}
		limit = min(limit, d+0.2)
		best = append(best, match{class, d})
	}
	slices.SortStableFunc(best, func(a, b match) int {
		if a.d != b.d {
			return compare(a.d, b.d)
		}
		if n := commonPrefix(name, b.class) - commonPrefix(name, a.class); n != 0 {
			return n
		}
		if n := len(a.class) - len(b.class); n != 0 {
			return n
		}
		return strings.Compare(a.class, b.class)
	})
	for _, m := range best {
		if m.d > best[0].d+0.2 || len(classes) == maxSuggestions || !c.Has(m.class) {
			break
		}
		classes = append(classes, m.class)
		slip = slip || isSlip(name, m.class)
	}
	return classes, slip
}

var endings = [...]string{"s", "d", "ed", "r", "er", "y", "ing"}

// resembles reports whether name can be a slip for class: each word that
// differs has one letter wrong, or two in a long word, and is no word itself.
func resembles(name, class string, likely bool) bool {
	if name[0] == '-' != (class[0] == '-') {
		return false
	}
	a, b := strings.Split(name, "-"), strings.Split(class, "-")
	if len(a) != len(b) {
		return len(b[0]) > 1 && Distance(strings.Join(a, ""), strings.Join(b, ""), 1) <= 1
	}
	for i := range a {
		if a[i] == b[i] {
			continue
		}
		most := 1.0
		if len(b[i]) >= 7 {
			most = 2
		}
		if Distance(a[i], b[i], most) > most || !likely && len(a) < 3 && (ordinary[a[i]] || inflected(a[i], b[i])) {
			return false
		}
	}
	return true
}

// inflected reports whether a is a form of the word b, as blocks is of block.
// In centerr, the r was typed twice.
func inflected(a, b string) bool {
	ending, ok := strings.CutPrefix(a, b)
	return ok && len(b) > 3 && slices.Contains(endings[:], ending) && ending != b[len(b)-1:]
}

// isSlip reports whether name, which resembles class, is too close to it to be
// anything else.
func isSlip(name, class string) bool {
	a, b := strings.Split(name, "-"), strings.Split(class, "-")
	if len(a) != len(b) {
		return strings.Join(a, "") == strings.Join(b, "") && !nouns[b[0]]
	}
	for i := range a {
		if a[i] != b[i] && (len(a[i]) < 3 || i == 0 && len(b[i]) < 4) {
			return false
		}
	}
	return true
}
