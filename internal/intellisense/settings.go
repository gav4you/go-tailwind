package intellisense

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/culori"
	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file takes CSS apart, so that what two rules do can be compared, however they are written.

// setting is a property with its value, in a form in which those of two classes can be
// compared: padding-left, 16px. A part of a property for which Tailwind has classes of its own
// has a name of its own: translate-x is a part of transform.
type setting struct{ property, value string }

// settings are all that a class does. They are nil for one that does more than to set
// properties of the element itself, or that needs other classes.
type settings []setting

func (all settings) at(property string) int {
	return slices.IndexFunc(all, func(set setting) bool { return set.property == property })
}

// variableParts are the parts of a property that a class of Tailwind has in a variable.
var variableParts = map[string]string{
	"--tw-translate-x": "translate-x", "--tw-translate-y": "translate-y", "--tw-rotate": "rotate",
	"--tw-scale-x": "scale-x", "--tw-scale-y": "scale-y", "--tw-skew-x": "skew-x", "--tw-skew-y": "skew-y",
	"--tw-ring-color": "ring-color", "--tw-gradient-from": "gradient-from", "--tw-gradient-via": "gradient-via", "--tw-gradient-to": "gradient-to",
	"--tw-gradient-from-position": "gradient-from-position", "--tw-gradient-via-position": "gradient-via-position", "--tw-gradient-to-position": "gradient-to-position",
	"--tw-scroll-snap-strictness": "scroll-snap-strictness",
}

// unset are the variables that count for nothing where no class sets them.
var unset = map[string]string{
	"--tw-ring-offset-width": "0px", "--tw-ring-offset-color": "#fff", "--tw-border-spacing-x": "0", "--tw-border-spacing-y": "0",
}

var ringRe = lazyregexp.New(`0 0 0 calc\((\S+) \+ `)

// settingsOf reads what nested returns. usual is what a class does in the page as it is usually, if
// it does something else in a part of it, such as in dark mode.
func (s *System) settingsOf(nodes []*tailwind4.TreeNode) (all, usual settings) {
	return s.settingsIn(pagePart{}, nodes)
}

// settingsIn is settingsOf, and there is what a class does in a part of the page.
func (s *System) settingsIn(part pagePart, nodes []*tailwind4.TreeNode) (all, there settings) {
	nodes = betweenChildren(nodes)
	variables, has := map[string]string{}, map[string]bool{}
	for _, n := range nodes {
		switch {
		case n.Type == "atrule" && n.Name == "keyframes":
		case n.Type != "decl" || n.Important:
			return nil, nil
		case strings.HasPrefix(n.Prop, "--tw-"):
			variables[n.Prop] = n.Value
		default:
			has[n.Prop] = true
		}
	}
	add := func(property, value string) {
		themes, is := s.themes(value), value
		if len(themes) > 0 {
			is = themes[max(0, slices.IndexFunc(themes, func(t themed) bool { return t.pagePart == part }))].value
		}
		if len(themes) == 1 {
			value = is
		}
		sets, _ := s.expand(property, value)
		all = append(all, sets...)
		if is != value {
			sets, _ = s.expand(property, is)
		}
		there = append(there, sets...)
	}
	if isGradient := s.gradientOf(variables, add); isGradient {
		return all, different(there, all)
	}
	for _, n := range nodes {
		if n.Type != "decl" || isPrefixed(n.Prop) && has[withoutPrefix(n.Prop)] {
			continue
		}
		hasOthers := combinesOthers(n) || n.Prop == "scroll-snap-type"
		value := replaceVariables(n.Value, true, func(r reference) (string, bool) {
			if v, ok := variables[r.name]; ok {
				return v, true
			}
			if !strings.HasPrefix(r.name, "--tw-") { // which only another class sets
				return "", false
			}
			return cmp.Or(r.fallback, unset[r.name]), r.hasFallback || hasOthers
		})
		if part, ok := variableParts[n.Prop]; ok {
			if name, start := functionName(value); start > 0 && strings.HasPrefix(name, "skew") { // skewX(6deg)
				value = value[start:closing(value, start)]
			}
			add(part, value)
			continue
		}
		if strings.HasPrefix(n.Prop, "--tw-") || slices.Contains(combined, n.Value) {
			continue
		}
		if n.Prop == "transform" || n.Prop == "translate" || n.Prop == "scale" {
			if strings.Contains(n.Value, "var(--tw-") {
				continue // its parts are there already
			}
		}
		if m := ringRe.FindStringSubmatch(variables["--tw-ring-shadow"]); m != nil && hasOthers {
			add("ring-width", m[1])
			continue
		}
		if strings.Contains(n.Value, "var(--tw-gradient-stops)") {
			direction, _, _ := strings.Cut(strings.TrimPrefix(n.Value, "linear-gradient("), ",")
			if s.Version == 4 {
				var space string
				if direction, space, _ = strings.Cut(variables["--tw-gradient-position"], " in "); space != "srgb" {
					direction += " in " + cmp.Or(space, "oklab")
				}
			}
			if strings.HasPrefix(n.Value, "linear-gradient(") {
				all = append(all, setting{"gradient", direction})
				there = append(there, setting{"gradient", direction})
			}
			continue
		}
		if strings.Contains(value, "var(--tw-") {
			return nil, nil
		}
		if strings.TrimSpace(value) != "" {
			add(n.Prop, value)
		}
	}
	for _, sets := range []*settings{&all, &there} {
		withHeight(*sets)
		if sets.at("transition-property") >= 0 { // the others are only there if no class says something else
			*sets = slices.DeleteFunc(*sets, func(set setting) bool {
				return set.property == "transition-duration" || set.property == "transition-timing-function"
			})
		}
	}
	return all, different(there, all)
}

var (
	betweenRe = lazyregexp.New(`^(?::where\()?& > (?::not\(\[hidden\]\) ~ :not\(\[hidden\]\)|:not\(:last-child\))\)?$`)
	reverseRe = lazyregexp.New(`^calc\((.+) \* calc\(1 - var\(--tw-(space|divide)-([xy])-reverse\)\)\)$`)
)

// betweenChildren returns the declarations of space-y-4, divide-y and divide-gray-200, which are for
// the children of an element, as if they were properties of the element itself.
func betweenChildren(nodes []*tailwind4.TreeNode) (all []*tailwind4.TreeNode) {
	if len(nodes) != 1 || nodes[0].Type != "rule" || !betweenRe.MatchString(nodes[0].Selector) {
		return nodes
	}
	for _, n := range nodes[0].Nodes {
		property, value := "", n.Value
		m := reverseRe.FindStringSubmatch(n.Value)
		switch {
		case m != nil:
			property, value = m[2]+"-"+m[3], m[1]
		case n.Prop == "border-color", n.Prop == "border-style":
			property = "divide-" + strings.TrimPrefix(n.Prop, "border-")
		case n.Type == "decl" && (strings.HasPrefix(n.Prop, "--tw-") || strings.Contains(n.Value, "var(--tw-")):
			continue
		default:
			return nodes
		}
		all = append(all, &tailwind4.TreeNode{Type: "decl", Prop: property, Value: value, Important: n.Important})
	}
	return all
}

// different returns the settings in a part of the page, or nil if they are all there are.
func different(there, all settings) settings {
	if slices.Equal(all, there) {
		return nil
	}
	return there
}

// gradientOf reads from-blue-500, via-blue-500 and to-blue-500 of Tailwind 3, which set the
// variables of each other.
func (s *System) gradientOf(variables map[string]string, add func(property, value string)) (ok bool) {
	to, ok := variables["--tw-gradient-to"]
	if !ok || s.Version == 4 {
		return false
	}
	color := func(value string) string {
		value, _, _ = strings.Cut(value, " var(--tw-gradient-")
		return value
	}
	from, isFrom := variables["--tw-gradient-from"]
	_, via, isVia := strings.Cut(variables["--tw-gradient-stops"], "var(--tw-gradient-from), ")
	switch {
	case isFrom:
		add("gradient-from", color(from))
	case isVia:
		add("gradient-via", color(via))
	default:
		add("gradient-to", color(to))
	}
	return true
}

// isPrefixed reports whether a property is only for some browsers: -webkit-user-select.
func isPrefixed(property string) bool {
	return len(property) > 1 && property[0] == '-' && property[1] != '-'
}

func withoutPrefix(property string) string {
	_, rest, _ := strings.Cut(property[1:], "-")
	return rest
}

// withHeight has the height of a line in pixels if the size of the text is there too.
func withHeight(sets settings) {
	if size, height := sets.at("font-size"), sets.at("line-height"); size >= 0 && height >= 0 {
		sets[height].value = heightOf(sets[height].value, sets[size].value)
	}
}

// heightOf returns the height of a line in pixels, if it is one without a unit and the size of
// the text is known: 20px for 1.43 and 14px.
func heightOf(height, size string) string {
	times, err := strconv.ParseFloat(height, 64)
	pixels, isPixels := strings.CutSuffix(size, "px")
	of, wrong := strconv.ParseFloat(pixels, 64)
	if err != nil || wrong != nil || !isPixels {
		return height
	}
	return jsmath.Format(jsmath.Fixed(times*of, 1)) + "px"
}

// expand returns a declaration as settings of single properties, and their values as they are
// written.
func (s *System) expand(property, value string) (sets settings, written []string) {
	property = strings.ToLower(property)
	property = cmp.Or(olderNames[property], property)
	value = remembered(s.inlined, value, func() string {
		values := s.asSet()
		values.Pixels = false
		return strings.ReplaceAll(oneSpaced(strings.TrimSpace(values.Inlined(values.Inlined(value)))), ", ", ",")
	})
	for _, p := range s.split(property, value) {
		set := setting{p.property, s.comparable(p.property, p.value)}
		if other, ok := others[set]; ok {
			set = other
		} else if set.property == "clip" && s.Version == 4 && strings.Trim(set.value, "rect()1px 0,") == "" { // as sr-only was before
			set = setting{"clip-path", "inset(50%)"}
		}
		sets, written = append(sets, set), append(written, p.value)
	}
	return sets, written
}

// olderNames are properties that have another name now.
var olderNames = map[string]string{
	"word-wrap": "overflow-wrap", "grid-gap": "gap", "grid-row-gap": "row-gap", "grid-column-gap": "column-gap", "column-count": "columns",
}

// others are settings that say the same in another way.
var others = map[setting]setting{
	{"flex", "1 1 0%"}: {"flex", "1"}, {"flex", "1 1 0"}: {"flex", "1"}, {"flex", "1 1 auto"}: {"flex", "auto"},
	{"flex", "0 0 auto"}: {"flex", "none"}, {"flex", "0 1 auto"}: {"flex", "initial"}, {"flex", "0 auto"}: {"flex", "initial"},
	{"list-style", "none"}: {"list-style-type", "none"}, {"word-break", "break-word"}: {"overflow-wrap", "anywhere"},
	{"font-weight", "bold"}: {"font-weight", "700"}, {"font-weight", "normal"}: {"font-weight", "400"},
}

// withHexes is a value with its colors as #ff0000.
type withHexes struct {
	value   string
	isColor bool // and nothing else
}

// comparable writes a value in the same way as others that mean the same: sizes in pixels, times in
// milliseconds and colors as #ff0000.
func (s *System) comparable(property, value string) string {
	is := remembered(s.hexes, value, func() withHexes {
		value := hexed(mixed(strings.ToLower(value)), false)
		if c, ok := ReadColor(value); ok {
			return withHexes{c.Hex(), true}
		}
		return withHexes{value, false}
	})
	if value = is.value; is.isColor {
		return value
	}
	if property == "content" && len(value) > 1 && value[0] == '\'' && !strings.Contains(value, `"`) {
		value = `"` + value[1:len(value)-1] + `"`
	}
	if len(value) > 0 && ('a' > value[0] || value[0] > 'z') || strings.ContainsAny(value, "0123456789") {
		var b strings.Builder
		from := 0
		eachWord(value, func(word string, end int) {
			n, unit, ok := size(word)
			if !ok {
				var err error
				if n, err = strconv.ParseFloat(strings.TrimSuffix(word, "%"), 64); err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
					return
				}
				unit = word[len(strings.TrimSuffix(word, "%")):]
			}
			switch unit {
			case "rem":
				n, unit = float64(n*cmp.Or(s.Values.Root, 16)), "px"
			case "s":
				n, unit = float64(n*1000), "ms"
			}
			if n == 0 && (unit == "px" || unit == "em") {
				n, unit = 0, ""
			}
			b.WriteString(value[from:end-len(word)] + jsmath.Format(jsmath.Fixed(n, 3)) + unit)
			from = end
		})
		value = b.String() + value[from:]
	}
	switch {
	case strings.HasSuffix(property, "-radius") && strings.Contains(value, "infinity"):
		return "9999px"
	case property == "box-shadow":
		return shadowsOf(value, 4)
	case property == "text-shadow", property == "filter drop-shadow":
		return shadowsOf(value, 3)
	case property == "transform-origin", property == "object-position", property == "background-position":
		return placeOf(value)
	case (property == "grid-row" || property == "grid-column") && strings.HasPrefix(value, "span ") && !strings.Contains(value, "/"):
		return value + " / " + value
	case slices.Contains(fractions, property):
		if n, err := strconv.ParseFloat(value, 64); err == nil {
			return jsmath.Format(jsmath.Fixed(n*100, 3)) + "%"
		}
	}
	return value
}

// placeOf writes a place as its distance from the left and from the top: "0 50%" for left.
func placeOf(value string) string {
	x, y := "50%", "50%"
	words := strings.Fields(value)
	if len(words) == 0 || len(words) > 2 {
		return value
	}
	for i, word := range words {
		switch word {
		case "left":
			x = "0"
		case "right":
			x = "100%"
		case "top":
			y = "0"
		case "bottom":
			y = "100%"
		case "center":
		case "0%":
			word = "0"
			fallthrough
		default:
			if _, _, ok := size(word); !ok && word != "0" && !strings.HasSuffix(word, "%") {
				return value
			}
			if i == 0 {
				x = word
			} else {
				y = word
			}
		}
	}
	return x + " " + y
}

// fractions are the properties for which 0.5 is 50%.
var fractions = []string{
	"opacity", "scale-x", "scale-y", "filter brightness", "filter contrast", "filter grayscale", "filter invert", "filter opacity", "filter saturate", "filter sepia",
	"backdrop-filter brightness", "backdrop-filter contrast", "backdrop-filter grayscale", "backdrop-filter invert", "backdrop-filter opacity", "backdrop-filter saturate", "backdrop-filter sepia",
}

// shadowsOf writes each shadow with all its sizes and its color last. Those that nobody can see are
// left out.
func shadowsOf(value string, most int) string {
	var all []string
	for _, shadow := range splitAtCommas(value) {
		var sizes, rest []string
		color := ""
		for _, word := range wordsOf(shadow) {
			_, _, isSize := size(word)
			switch {
			case isSize || word == "0":
				sizes = append(sizes, word)
			case isColor(word):
				color = cmp.Or(hexOf(word), word)
			default:
				rest = append(rest, word)
			}
		}
		for len(sizes) < most {
			sizes = append(sizes, "0")
		}
		if strings.Trim(strings.Join(sizes, ""), "0") == "" && len(rest) == 0 || shadow == "none" || shadow == "" {
			continue
		}
		all = append(all, strings.Join(append(append(rest, sizes...), color), " "))
	}
	if len(all) == 0 {
		return "none"
	}
	return strings.Join(all, ",")
}

// hexOf returns a color as #ff0000, or "".
func hexOf(value string) string {
	if c, ok := ReadColor(value); ok {
		return c.Hex()
	}
	return ""
}

// isColor reports whether a word is a color.
func isColor(word string) bool {
	if word == "" {
		return false
	}
	if name, start := functionName(word); start > 0 {
		return slices.Contains(colorFunctions, strings.ToLower(name)) || name == "color-mix" || name == "color"
	}
	_, isName := culori.Names[strings.ToLower(word)]
	return isName || word[0] == '#' || strings.EqualFold(word, "currentcolor") || strings.EqualFold(word, "transparent")
}

// hexed writes the colors in a value that are functions as #ff0000. isOpaque leaves out those that
// something can be seen through.
func hexed(value string, isOpaque bool) string {
	if !strings.Contains(value, "(") {
		return value
	}
	var b strings.Builder
	from := 0
	for i := 0; i < len(value); {
		name, start := functionName(value[i:])
		switch {
		case value[i] == '"' || value[i] == '\'':
			i = skipString(value, i)
		case start == 0:
			i++
		case !slices.Contains(colorFunctions, strings.ToLower(name)):
			i += start
		default:
			end := min(closing(value, i+start)+1, len(value))
			if c, ok := ReadColor(value[i:end]); ok && (!isOpaque || !c.HasAlpha || c.Alpha == 1) {
				b.WriteString(value[from:i] + c.Hex())
				from = end
			}
			i = end
		}
	}
	return b.String() + value[from:]
}

var mixedRe = lazyregexp.New(`color-mix\(in [^,]+,\s*(\S+|\w+\(.*?\)) ([\d.]+)%,\s*transparent\)`)

// mixed returns #0000007f in place of color-mix(in oklab, #000 50%, transparent).
func mixed(value string) string {
	if !strings.Contains(value, "color-mix(") {
		return value
	}
	return replaceAll(mixedRe, value, func(m []string) string {
		c, ok := culori.Parse(m[1])
		if !ok {
			return m[0]
		}
		c.Alpha, c.HasAlpha = jsmath.Number(m[2])/100, true
		return c.CSS()
	})
}

// wordsOf splits a value at the spaces outside of brackets.
func wordsOf(value string) (words []string) { return splitOutside(value, ' ') }

// splitOutside splits a value at a character that is in no brackets and no string.
func splitOutside(value string, at byte) (words []string) {
	depth, start := 0, 0
	for i := 0; i <= len(value); i++ {
		switch {
		case i == len(value) || depth == 0 && value[i] == at:
			if word := strings.TrimSpace(value[start:min(i, len(value))]); word != "" {
				words = append(words, word)
			}
			start = i + 1
		case value[i] == '"' || value[i] == '\'':
			i = skipString(value, i) - 1
		case value[i] == '(':
			depth++
		case value[i] == ')':
			depth--
		}
	}
	return words
}
