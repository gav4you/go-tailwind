package classcheck

import (
	"math/bits"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// judgeName judges a class without its variants and !. likely says that they
// show it to be Tailwind's.
func (c *Checker) judgeName(name string, likely bool) Finding {
	sign, bare, prefixed := c.unprefix(name)
	if c.prefix != "" && !prefixed {
		// Another stylesheet can well have a class of the same name: that is
		// what a prefix is for.
		if full := c.full(sign, bare); c.exists(full) {
			return Finding{Likely: likely, Suggestions: []string{full}}
		}
		return Finding{Likely: likely}
	}
	if prefixed && sign == "" && c.known(bare) { // tw-btn: the project's own classes have none
		return Finding{Likely: true, Suggestions: []string{bare}}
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

// Full returns the class with the prefix that all of Tailwind's classes have here.
func (c *Checker) Full(name string) string { return c.lead + c.full("", name) }

func (c *Checker) judgeBare(sign, bare string, likely bool) Finding {
	f := c.suggest(sign, bare, likely)
	if f.Plugin = c.plugin(sign + bare); f.Plugin != "" {
		f.Suggestions = nil
		return f
	}
	if f.Default = c.withPlugin("")(sign + bare); f.Default {
		f.Likely = f.Likely || strings.Contains(bare, "-") // shadow can be a name of one's own
		// text-black is no slip for font-black
		root, _, _ := strings.Cut(bare, "-")
		f.Suggestions = slices.DeleteFunc(f.Suggestions, func(class string) bool { return !strings.HasPrefix(class, c.full(sign, root)) })
	}
	if len(f.Suggestions) == 0 && sign == "" {
		base, modifier := cutModifier(bare)
		f.Lacks = c.lacking(base)
		if s := c.withoutShade(c.full("", base)); s != "" && modifier == "" {
			f.Suggestions = []string{s}
		}
	}
	return f
}

// suggest looks for the classes that a name can be a slip for.
func (c *Checker) suggest(sign, bare string, likely bool) Finding {
	f := Finding{Likely: likely || strings.ContainsAny(bare, "[]") || strings.Contains(bare, "-(--") || looksLikeTailwind(bare)}
	near, isValue := c.nearValues(c.full(sign, bare))
	if s := c.renamed(sign, bare); len(s) > 0 {
		root := bare[:max(strings.LastIndexByte(bare, '-'), 0)]
		sure := ratios[root] || slices.ContainsFunc(startRenames, func(r rename) bool { return r.from == bare })
		for _, class := range near { // h-100 can be h-full or h-[25rem], but opacity-1 is not opacity-0
			if len(s) < maxSuggestions && !sure && !slices.Contains(s, class) {
				s = append(s, class)
			}
		}
		f.Suggestions = s
		first, _, dashed := strings.Cut(bare, "-")
		f.Likely = f.Likely || dashed && !foreign[first]
		return f
	}
	if isValue {
		return Finding{Likely: true, Suggestions: near}
	}
	if sign == "" {
		if s := c.sameValue(bare); len(s) > 0 {
			return Finding{Likely: true, Suggestions: s}
		}
		if s := c.ofColor(bare); likely && len(s) > 0 { // without a variant it can be the name of the colour
			return Finding{Likely: true, Suggestions: s}
		}
	}
	if r := c.roots[c.full(sign, bare)]; r != nil && slices.ContainsFunc(r.numbers, func(v value) bool { return v.text == "500" }) { // bg-red
		f.Likely = f.Likely || strings.Contains(bare, "-") // duration can be a name
		f.Suggestions = []string{c.full(sign, bare) + "-500"}
		return f
	}
	if s := c.full(sign, bare) + "%"; c.has(s) { // from-10, and with corrections mask-conic-from-10
		f.Likely = f.Likely || strings.Count(bare, "-") > 1
		f.Suggestions = []string{s}
		return f
	}
	if s := c.full("", bare); sign != "" && c.has(s) { // -p-4
		return Finding{Likely: true, Suggestions: []string{s}}
	}
	if s := c.responsive(sign, bare); s != "" {
		f.Suggestions = []string{s}
		return f
	}
	if root, value, _ := strings.Cut(bare, "-"); colored[root] && tokens[value] {
		return f // a colour that the config lacks, not a slip for another
	}
	if base, modifier := cutModifier(bare); modifier != "" {
		if class := c.full(sign, base); c.has(class) {
			f := Finding{Likely: true, Suggestions: c.nearModifiers(class, modifier)}
			if color := c.classValue(class); color != "" && c.isColor(class) && !c.has(class+"/[0.5]") {
				f.Reason = `has no CSS, because its color is "` + color + `", without <alpha-value>`
				f.Cause = Cause{Kind: NoAlpha, Name: color}
			} else if kind, n := parseValue(modifier); c.corrected && kind == number && n > 100 && c.isColor(class) {
				f.Reason, f.Suggestions = "has no CSS, because an opacity can't be more than 100", nil // 150 can be 15, 50 and 100
			}
			return f
		}
		f = c.judgeBare(sign, base, f.Likely)
		out := f.Suggestions[:0:0]
		for _, s := range f.Suggestions {
			if s += "/" + modifier; c.has(s) {
				out = append(out, s)
			}
		}
		f.Suggestions = out
		return f
	}
	if r := c.roots[c.full(sign, bare)]; r != nil && len(r.numbers) > 2 && strings.Contains(bare, "-") { // grid-cols
		return Finding{Likely: true}
	}
	if i := strings.IndexAny(bare, "[("); i > 1 && bare[i-1] == '-' { // bgg-[#fff]
		f.Suggestions, _ = c.nearest(c.full(sign, bare[:i-1]), bare[i-1:], true)
		return f
	}
	f.Suggestions, f.Slip = c.nearest(c.full(sign, bare), "", f.Likely)
	f.Likely = f.Likely || f.Slip
	return f
}

// cutModifier splits a class at the last / that is not in brackets, as
// bg-black/50. modifier is "" when there is none.
func cutModifier(class string) (base, modifier string) {
	depth := 0
	for i := len(class) - 1; i > 0; i-- {
		switch class[i] {
		case ']', ')':
			depth++
		case '[', '(':
			depth--
		case '/':
			if depth == 0 {
				return class[:i], class[i+1:]
			}
		}
	}
	return class, ""
}

var responsiveRe = lazyregexp.New(`^([a-z]+(?:-[a-z]+)*?)-(sm|md|lg|xl)-(.+)$`)

// responsive returns the class for one that names its breakpoint in the
// middle, as Bootstrap does: md:flex-row for flex-md-row. "" when there is
// none.
func (c *Checker) responsive(sign, bare string) string {
	m := responsiveRe.FindStringSubmatch(bare)
	if m == nil || !c.IsVariant(m[2]) {
		return ""
	}
	class := c.full(sign, m[1]+"-"+m[3])
	if span := c.full("", "col-span-"+m[3]); m[1] == "col" && c.has(span) { // col-6 is the sixth column in Tailwind 4
		class = span
	} else if !c.has(class) {
		renamed := c.renamed(sign, m[1]+"-"+m[3])
		if len(renamed) == 0 {
			return ""
		}
		class = renamed[0]
	}
	return m[2] + c.separator + class
}

var (
	shadeRe     = lazyregexp.New(`^[a-z][a-z-]*-\d{2,4}$`)
	pixelsRe    = lazyregexp.New(`^(?:text|rounded|font|leading)-\d+$`)
	looksSizeRe = lazyregexp.New(`^(?:p|m|px|py|pt|pr|pb|pl|mx|my|mt|mr|mb|ml|gap|gap-x|gap-y|space-x|space-y)-\d*(?:xs|sm|md|lg|xl)$`)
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
		if c.has(class) {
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
		if r.from == bare {
			try(r.to)
		}
	}
	if base, ok := strings.CutSuffix(bare, "-1"); ok { // grow-1 and border-1 have no number
		if v := c.classValue(c.full(sign, base)); v == "1" || v == "1px" {
			try(base)
		}
	}
	if len(out) > 0 { // border-l-none is border-l-0, whatever border- and none can mean
		return out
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
	if base, ok := strings.CutSuffix(bare, "-0"); ok && strings.HasPrefix(base, "rounded") {
		try(base + "-none")
	}
	return out
}

// replacePart replaces a whole part between dashes, or some whole ones.
func replacePart(s, from, to string) string {
	return strings.Trim(strings.Replace("-"+s+"-", "-"+from+"-", "-"+to+"-", 1), "-")
}

// nearModifiers returns class with the opacities next to the one asked for:
// bg-black/30, bg-black/35 and bg-black/[0.33] for bg-black/33. Or it is a line
// height, as in text-sm/6.
func (c *Checker) nearModifiers(class, modifier string) []string {
	var out []string
	if kind, n := parseValue(strings.TrimSuffix(modifier, "%")); kind == number && n < 100 {
		out = c.nextNumbers(class+"/", n)
		for d := 0; d <= 100 && len(out) < 2; d++ {
			for _, m := range [...]int{int(n) - d, int(n) + d} {
				if s := class + "/" + strconv.Itoa(m); m >= 0 && c.has(s) && len(out) < 2 && !slices.Contains(out, s) {
					out = append(out, s)
				}
			}
		}
		if s := class + "/[" + trimFloat(n/100) + "]"; c.isColor(class) && c.has(s) {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		out = []string{class}
	}
	return out
}

// isColor reports whether class sets a colour, as border-t-red-500 does.
func (c *Checker) isColor(class string) bool {
	_, bare, _ := c.unprefix(class)
	for {
		_, value, ok := strings.Cut(bare, "-")
		if !ok {
			return false
		}
		if c.has(c.full("", "fill-"+value)) {
			return true
		}
		bare = value
	}
}

// nearest returns the classes that are the fewest slips away from name. slip
// reports whether it is so few that name can be nothing else. likely says that
// it is one of Tailwind's, whatever its words. If name is only the root of a
// class, value is the rest of it: "-[#fff]".
func (c *Checker) nearest(name, value string, likely bool) (classes []string, slip bool) {
	limit := 1.0
	if len(name) >= 8 {
		limit = 2
	}
	if name == "" || !strings.Contains(name, "-") && name != strings.ToLower(name) {
		return nil, false // Table is a component
	}
	type match struct {
		class string
		d     float64
	}
	var best []match
	compareTo := func(class string) {
		d := Distance(name, class, limit)
		if d > limit || !resembles(name, class, likely) || !c.has(class+value) {
			return
		}
		limit = min(limit, d+0.2)
		best = append(best, match{class, d})
	}
	if value != "" {
		for root := range c.roots {
			compareTo(root)
		}
	} else {
		letters, last := letterSet(name), name[strings.LastIndexByte(name, '-')+1:]
		kind, _ := parseValue(last)
		for i, class := range c.classes {
			// a slip that counts for 0.9 changes two of the letters at most
			if float64(bits.OnesCount64(letters^c.letters[i])) > limit*2/0.9 {
				continue
			}
			if kind != word && !strings.HasSuffix(class, last) {
				continue // the value is no slip, whatever is wrong with the rest
			}
			compareTo(class)
		}
		if c.version == 4 && (kind == number || kind == fraction) { // the list has only the common ones
			for root, r := range c.roots {
				if len(*r.values(kind)) > 0 {
					compareTo(root + "-" + last)
				}
			}
		}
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
		if m.d > best[0].d+0.2 || len(classes) == maxSuggestions || value != "" && m.d > best[0].d {
			break // with a value in brackets there is less to go by: nearly all take one
		}
		if slices.Contains(classes, m.class) {
			continue
		}
		classes = append(classes, m.class+value)
		slip = slip || isSlip(name, m.class)
	}
	return classes, slip
}

var endings = [...]string{"s", "d", "ed", "r", "er", "y", "ing"}

// resembles reports whether name can be a slip for class: each word that
// differs has one letter wrong, or two in a long word, and is no word itself.
// A single word has one at most: concerts are not contents.
func resembles(name, class string, likely bool) bool {
	if name[0] == '-' != (class[0] == '-') {
		return false
	}
	a, b := strings.Split(name, "-"), strings.Split(class, "-")
	if len(a) != len(b) {
		return len(b[0]) > 1 && Distance(strings.Join(a, ""), strings.Join(b, ""), 1) <= 1
	}
	if isTypo(name, class) {
		return true
	}
	for i := range a {
		if a[i] == b[i] {
			continue
		}
		most := 1.0
		if len(b[i]) >= 7 && (likely || len(a) > 1) {
			most = 2
		}
		if len(a[i]) == 1 && len(b[i]) == 1 && Distance(a[i], b[i], 1) >= 1 {
			return false // of d-20, nothing is left that speaks for h-20
		}
		if Distance(a[i], b[i], most) > most || !likely && len(a) < 3 && (ordinary[a[i]] || inflected(a[i], b[i])) {
			return false
		}
	}
	return true
}

// isTypo reports whether a name with a dash is class, mistyped: a letter is
// missing or too many, two are swapped, or it is the key next to the right one.
// Then it is a slip even with a word in it, as in font-old. With another letter
// in place it can be a name of its own, as order-list is no order-last. So can
// one with a short first word: bi-repeat is no bg-repeat.
func isTypo(name, class string) bool {
	a, b := strings.Split(name, "-"), strings.Split(class, "-")
	if len(a) < 2 || a[0] != b[0] && len(b[0]) < 4 && len(b) < 3 || Distance(name, class, 1) >= 1 {
		return false
	}
	for i := range a {
		if inflected(a[i], b[i]) {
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
	switch {
	case len(a) != len(b):
		return strings.Join(a, "") == strings.Join(b, "") && !nouns[b[0]]
	case len(a) == 1:
		return len(class) > 3 && Distance(name, class, 1) < 1
	case !isTypo(name, class):
		return false
	}
	for i := range a {
		switch {
		case a[i] == b[i]:
		case len(a[i]) < 3 && len(b[i]) < 3 && a[i] != "": // text-l can be anything, space--4 can't
			return false
		case len(b) < 3 && ordinary[a[i]] && (i == 0 || nouns[b[0]] || len(b[0]) < 3): // form-error, list-one, h-main
			return false
		}
	}
	return true
}
