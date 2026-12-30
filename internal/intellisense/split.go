package intellisense

import (
	"slices"
	"strconv"
	"strings"
)

// part is a property with its value as somebody wrote it.
type part struct{ property, value string }

// boxes are the properties that stand for one on each side of an element. The * is where the
// side goes.
var boxes = map[string]string{
	"padding": "padding-*", "margin": "margin-*", "inset": "*", "scroll-padding": "scroll-padding-*", "scroll-margin": "scroll-margin-*",
	"border-width": "border-*-width", "border-style": "border-*-style", "border-color": "border-*-color",
}

var (
	sides   = [4]string{"top", "right", "bottom", "left"}
	corners = [4]string{"top-left", "top-right", "bottom-right", "bottom-left"}
	// pairs are the properties that stand for two.
	pairs = map[string][2]string{
		"gap": {"row-gap", "column-gap"}, "overflow": {"overflow-x", "overflow-y"}, "overscroll-behavior": {"overscroll-behavior-x", "overscroll-behavior-y"},
		"place-content": {"align-content", "justify-content"}, "place-items": {"align-items", "justify-items"}, "place-self": {"align-self", "justify-self"},
	}
	// halves are those for the start and the end of a line, or for the first line and the last.
	halves = halvesOf(boxes)

	lineStyles = []string{"none", "hidden", "dotted", "dashed", "solid", "double", "groove", "ridge", "inset", "outset"}
	easings    = []string{"ease", "linear", "ease-in", "ease-out", "ease-in-out", "step-start", "step-end"}
)

// halvesOf returns the two sides of padding-block, padding-inline and so on.
func halvesOf(boxes map[string]string) map[string][2]string {
	halves := map[string][2]string{}
	for of, pattern := range boxes {
		for axis, sides := range map[string][2]string{"block": {"top", "bottom"}, "inline": {"left", "right"}} {
			name := of + "-" + axis
			if of, last, isBorder := strings.Cut(of, "-"); isBorder && of == "border" {
				name = "border-" + axis + "-" + last
			}
			halves[name] = [2]string{strings.Replace(pattern, "*", sides[0], 1), strings.Replace(pattern, "*", sides[1], 1)}
		}
	}
	return halves
}

// split returns the properties that a declaration sets, one for each that a class can be about. A
// value that it can't take apart stays as it is.
func (s *System) split(property, value string) []part {
	whole := []part{{property, value}}
	words := wordsOf(value)
	if len(words) == 0 {
		return whole
	}
	four := func(names [4]string, pattern string) (all []part) {
		if len(words) > 4 || slices.Contains(words, "/") {
			return whole
		}
		for i, name := range names { // top, right, bottom, left
			word := words[0]
			switch {
			case i < len(words):
				word = words[i]
			case i == 3 && len(words) > 1:
				word = words[1]
			}
			all = append(all, part{strings.Replace(pattern, "*", name, 1), word})
		}
		return all
	}
	if pattern, ok := boxes[property]; ok {
		return four(sides, pattern)
	}
	for _, names := range []map[string][2]string{pairs, halves} {
		if pair, ok := names[property]; ok && len(words) < 3 {
			return []part{{pair[0], words[0]}, {pair[1], words[len(words)-1]}}
		}
	}
	var all []part
	switch property {
	case "border-radius":
		return four(corners, "border-*-radius")
	case "border", "border-top", "border-right", "border-bottom", "border-left":
		return s.splitLine(property, words)
	case "outline":
		if s.Version == 3 && (value == "none" || value == "0") {
			// This is outline-none, which can be seen where a page has the colors of the system
			return []part{{"outline-width", "2px"}, {"outline-style", "solid"}, {"outline-color", "transparent"}, {"outline-offset", "2px"}}
		} else if value == "0" {
			value = "none"
		}
		return s.splitLine(property, wordsOf(value))
	case "background":
		for _, p := range splitBackground(words) {
			all = append(all, s.split(p.property, p.value)...)
		}
	case "background-image":
		all = splitGradient(value)
	case "text-decoration":
		all = splitDecoration(words)
	case "border-spacing":
		if len(words) == 1 {
			all = []part{{property, value + " " + value}}
		}
	case "scroll-snap-type":
		if len(words) == 2 {
			all = []part{{property, words[0]}, {"scroll-snap-strictness", words[1]}}
		}
	case "flex-flow":
		if len(words) == 2 {
			all = []part{{"flex-direction", words[0]}, {"flex-wrap", words[1]}}
		}
	case "font":
		all = splitFont(words)
	case "transition":
		all = splitTransition(value)
	case "transform":
		all = splitTransform(words)
	case "translate", "scale":
		if len(words) < 3 && value != "none" {
			if last := words[len(words)-1]; len(words) == 1 || !isZero(words[0]) || isZero(last) {
				all = append(all, part{property + "-x", words[0]})
			}
			if len(words) > 1 || property == "scale" {
				all = append(all, part{property + "-y", words[len(words)-1]})
			}
		}
	case "filter", "backdrop-filter":
		all = splitFilter(property, words)
	case "box-shadow":
		if len(words) == 5 && isZero(words[0]) && isZero(words[1]) && isZero(words[2]) && !isZero(words[3]) && isColor(words[4]) {
			all = []part{{"ring-width", words[3]}, {"ring-color", words[4]}}
		}
	}
	if all == nil {
		return whole
	}
	return all
}

func isZero(word string) bool { return word == "0" || word == "0px" }

// splitLine reads "1px solid #ddd".
func (s *System) splitLine(property string, words []string) (all []part) {
	add := func(what, value string) {
		if property == "border" {
			what = "border-" + what
			all = append(all, s.split(what, value)...)
			return
		}
		all = append(all, part{property + "-" + what, value})
	}
	hasWidth := slices.ContainsFunc(words, func(word string) bool { _, _, ok := size(word); return ok })
	for _, word := range words {
		_, _, isSize := size(word)
		switch style := strings.ToLower(word); {
		case word == "0" || isSize:
			add("width", word)
		case style == "solid" && len(words) > 1 && property == "outline" && s.Version == 4: // which outline-2 has
		case slices.Contains(lineStyles, style):
			add("style", style)
		case isColor(word), hasWidth && strings.HasPrefix(word, "var("):
			add("color", word)
		default:
			return []part{{property, strings.Join(words, " ")}}
		}
	}
	return all
}

// splitDecoration reads "underline dotted #f00".
func splitDecoration(words []string) (all []part) {
	for _, word := range words {
		_, _, isSize := size(word)
		switch lower := strings.ToLower(word); {
		case slices.Contains([]string{"none", "underline", "overline", "line-through"}, lower):
			all = append(all, part{"text-decoration-line", lower})
		case slices.Contains([]string{"solid", "double", "dotted", "dashed", "wavy"}, lower):
			all = append(all, part{"text-decoration-style", lower})
		case isSize || lower == "from-font":
			all = append(all, part{"text-decoration-thickness", word})
		case isColor(word):
			all = append(all, part{"text-decoration-color", word})
		default:
			return nil
		}
	}
	return all
}

// splitBackground reads the background of an element with one image or none.
func splitBackground(words []string) (all []part) {
	var position, sizes, repeat []string
	isSize := false
	for _, word := range words {
		name, _ := functionName(word)
		_, _, hasUnit := size(word)
		hasUnit = hasUnit || word == "0" || strings.HasSuffix(word, "%")
		switch lower := strings.ToLower(word); {
		case lower == "none" || name == "url" || strings.HasSuffix(name, "-gradient"):
			all = append(all, part{"background-image", word})
		case lower == "/":
			isSize = true
		case isSize && (hasUnit || lower == "cover" || lower == "contain" || lower == "auto"):
			sizes = append(sizes, lower)
		case hasUnit || lower == "center" || slices.Contains(sides[:], lower):
			position, isSize = append(position, lower), false
		case slices.Contains([]string{"repeat", "no-repeat", "repeat-x", "repeat-y", "space", "round"}, lower):
			repeat, isSize = append(repeat, lower), false
		case lower == "fixed" || lower == "local" || lower == "scroll":
			all = append(all, part{"background-attachment", lower})
		case isColor(word):
			all = append(all, part{"background-color", word})
		default:
			return nil
		}
	}
	for _, p := range []struct {
		property string
		words    []string
	}{{"background-repeat", repeat}, {"background-position", position}, {"background-size", sizes}} {
		if len(p.words) > 0 {
			all = append(all, part{p.property, strings.Join(p.words, " ")})
		}
	}
	return all
}

// directions are the ones that a gradient can have, in degrees.
var directions = map[string]string{"0deg": "to top", "90deg": "to right", "180deg": "to bottom", "270deg": "to left"}

// splitGradient reads linear-gradient(to right, #000, #fff), for which there are bg-linear-to-r,
// from-black and to-white.
func splitGradient(value string) (all []part) {
	inside, ok := strings.CutPrefix(value, "linear-gradient(")
	if !ok || closing(inside, 0) != len(inside)-1 {
		return nil
	}
	stops := splitOutside(inside[:len(inside)-1], ',')
	direction := "to bottom"
	if len(stops) == 0 {
		return nil
	}
	if first := strings.ToLower(stops[0]); strings.HasPrefix(first, "to ") || strings.HasSuffix(first, "deg") {
		direction, stops = first, stops[1:]
	}
	if to, ok := directions[direction]; ok {
		direction = to
	}
	if words := strings.Fields(direction); len(words) == 3 && (words[1] == "left" || words[1] == "right") {
		direction = words[0] + " " + words[2] + " " + words[1]
	}
	names, places := []string{"from", "via", "to"}, []string{"0%", "50%", "100%"}
	switch len(stops) {
	case 2:
		names, places = []string{"from", "to"}, []string{"0%", "100%"}
	case 3:
	default:
		return nil
	}
	all = []part{{"gradient", direction}}
	for i, stop := range stops {
		words := wordsOf(stop)
		if len(words) == 0 || len(words) > 2 || !isColor(words[0]) && !strings.HasPrefix(words[0], "var(") {
			return nil
		}
		all = append(all, part{"gradient-" + names[i], words[0]})
		if len(words) == 2 && words[1] != places[i] && !(i == 0 && isZero(words[1])) {
			all = append(all, part{"gradient-" + names[i] + "-position", words[1]})
		}
	}
	return all
}

// splitFont reads "italic 600 14px/20px Inter, sans-serif".
func splitFont(words []string) (all []part) {
	for i, word := range words {
		height := ""
		if before, after, ok := strings.Cut(word, "/"); ok {
			word, height = before, after
		}
		if _, _, isSize := size(word); isSize || strings.HasSuffix(word, "%") {
			all = append(all, part{"font-size", word})
			rest := words[i+1:]
			if len(rest) > 1 && rest[0] == "/" {
				height, rest = rest[1], rest[2:]
			}
			if height != "" {
				all = append(all, part{"line-height", height})
			}
			if len(rest) == 0 {
				return nil
			}
			return append(all, part{"font-family", strings.Join(rest, " ")})
		}
		switch _, err := strconv.ParseUint(word, 10, 16); {
		case word == "normal":
		case word == "italic":
			all = append(all, part{"font-style", word})
		case word == "bold" || err == nil:
			all = append(all, part{"font-weight", word})
		default:
			return nil
		}
	}
	return nil
}

// splitTransition reads "opacity 0.2s ease-in, color 0.2s ease-in".
func splitTransition(value string) (all []part) {
	var properties []string
	var duration, easing, delay string
	for i, one := range splitOutside(value, ',') {
		property := "all"
		var times []string
		how := ""
		for _, word := range wordsOf(one) {
			_, unit, isTime := size(word)
			name, _ := functionName(word)
			switch {
			case isTime && (unit == "s" || unit == "ms") || word == "0":
				times = append(times, word)
			case slices.Contains(easings, word) || name == "cubic-bezier" || name == "steps" || name == "linear":
				how = word
			case isIdentifier(word):
				property = word
			default:
				return nil
			}
		}
		times = append(times, "", "")
		if i > 0 && (times[0] != duration || times[1] != delay || how != easing) {
			return nil
		}
		duration, delay, easing = times[0], times[1], how
		properties = append(properties, property)
	}
	all = []part{{"transition-property", strings.Join(properties, ",")}}
	for _, p := range []part{{"transition-duration", duration}, {"transition-timing-function", easing}, {"transition-delay", delay}} {
		if p.value != "" && !(p.property == "transition-delay" && (p.value == "0" || p.value == "0s" || p.value == "0ms")) {
			all = append(all, p)
		}
	}
	return all
}

func isIdentifier(word string) bool {
	return word != "" && !strings.ContainsFunc(word, func(c rune) bool {
		return c != '-' && c != '_' && (c < '0' || '9' < c) && (c|0x20 < 'a' || 'z' < c|0x20)
	})
}

// splitTransform reads "translateY(-2px) scale(1.05)". Tailwind moves an element, then turns it and
// then makes it bigger, and another order gives something else.
func splitTransform(words []string) (all []part) {
	step := 0
	for _, word := range words {
		name, start := functionName(word)
		if start == 0 {
			return nil
		}
		arguments := splitOutside(word[start:closing(word, start)], ',')
		if len(arguments) == 0 {
			return nil
		}
		is := func(n, most int) bool {
			isNext := step <= n && len(arguments) <= most
			step = n
			return isNext
		}
		switch last := arguments[len(arguments)-1]; strings.ToLower(name) {
		case "translate":
			if !is(1, 2) {
				return nil
			}
			if len(arguments) == 1 {
				last = "0"
			}
			if !isZero(arguments[0]) || isZero(last) {
				all = append(all, part{"translate-x", arguments[0]})
			}
			if !isZero(last) {
				all = append(all, part{"translate-y", last})
			}
		case "translatex", "translatey", "scalex", "scaley":
			n := map[byte]int{'t': 1, 's': 3}[name[0]]
			if !is(n, 1) {
				return nil
			}
			all = append(all, part{strings.ToLower(name[:len(name)-1]) + "-" + strings.ToLower(name[len(name)-1:]), last})
		case "rotate":
			if !is(2, 1) {
				return nil
			}
			all = append(all, part{"rotate", last})
		case "scale":
			if !is(3, 2) {
				return nil
			}
			all = append(all, part{"scale-x", arguments[0]}, part{"scale-y", last})
		case "skewx", "skewy":
			if !is(4, 1) || slices.ContainsFunc(all, func(p part) bool { return strings.HasPrefix(p.property, "scale") }) {
				return nil
			}
			all = append(all, part{"skew-" + strings.ToLower(name[4:]), last})
		default:
			return nil
		}
	}
	for i, p := range all {
		if slices.ContainsFunc(all[:i], func(other part) bool { return other.property == p.property }) {
			return nil
		}
	}
	return all
}

// splitFilter reads "blur(4px) brightness(1.5)".
func splitFilter(property string, words []string) (all []part) {
	for _, word := range words {
		name, start := functionName(word)
		if start == 0 {
			return nil
		}
		p := part{property + " " + strings.ToLower(name), word[start:closing(word, start)]}
		if i := slices.IndexFunc(all, func(other part) bool { return other.property == p.property }); i >= 0 {
			all[i].value += "," + p.value
			continue
		}
		all = append(all, p)
	}
	return all
}
