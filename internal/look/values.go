package look

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/lightningcss"
	"github.com/gav4you/go4wind/internal/upgrade"
)

var sides = []string{"top", "right", "bottom", "left"}

// logical are the names that properties have in a page that is read from left to right.
var logical = strings.NewReplacer("inline-start", "left", "inline-end", "right", "block-start", "top", "block-end", "bottom")

var corners = map[string]string{
	"border-start-start-radius": "border-top-left-radius",
	"border-start-end-radius":   "border-top-right-radius",
	"border-end-end-radius":     "border-bottom-right-radius",
	"border-end-start-radius":   "border-bottom-left-radius",
}

// expand returns the properties that a declaration stands for.
func expand(d declaration) (all []declaration) {
	to := func(prop, value string) { all = append(all, declaration{prop, value, d.isImportant}) }
	if strings.HasPrefix(d.prop, "--") {
		return []declaration{d}
	}
	prop := strings.ToLower(d.prop)
	if corner := corners[prop]; corner != "" {
		prop = corner
	}
	// lead-SIDE-trail
	lead, trail := prop, ""
	switch {
	case prop == "inset" || strings.HasPrefix(prop, "inset-"):
		lead = ""
	case strings.HasPrefix(prop, "border-") && prop != "border-width" && prop != "border-style" && prop != "border-color":
		lead = "border"
	}
	for _, last := range []string{"-width", "-style", "-color"} {
		if strings.HasPrefix(prop, "border-") && strings.HasSuffix(prop, last) {
			lead, trail = "border", last
		}
	}
	name := func(side string) string { return strings.TrimPrefix(lead+"-", "-") + side + trail }
	parts := fields(d.value)
	at := func(i int) string {
		for i >= len(parts) {
			if i -= 2; i < 0 {
				i = 0
			}
		}
		return parts[i]
	}
	middle := strings.TrimSuffix(strings.TrimPrefix(prop, lead), trail)
	isBox := lead == "margin" || lead == "padding" || lead == "" || strings.HasPrefix(prop, "margin-") || strings.HasPrefix(prop, "padding-") || trail != ""
	if first, rest, ok := strings.Cut(prop, "-"); ok && (first == "margin" || first == "padding" || first == "inset") {
		if first == "inset" {
			first = ""
		}
		lead, middle = first, "-"+rest
	} else if prop == "inset" {
		middle = ""
	}
	switch {
	case len(parts) == 0:
		to(prop, d.value)
	case isBox && middle == "" && len(parts) <= 4:
		for i, side := range sides {
			to(name(side), at(i))
		}
	case isBox && middle == "-inline" && len(parts) <= 2:
		to(name("left"), at(0))
		to(name("right"), at(1))
	case isBox && middle == "-block" && len(parts) <= 2:
		to(name("top"), at(0))
		to(name("bottom"), at(1))
	case isBox:
		to(name(logical.Replace(strings.TrimPrefix(middle, "-"))), d.value)
	case prop == "border-radius" && len(parts) == 1:
		for _, side := range []string{"top-left", "top-right", "bottom-right", "bottom-left"} {
			to("border-"+side+"-radius", d.value)
		}
	case prop == "border-inline" || prop == "border-block" || prop == "border":
		for i, side := range sides {
			if prop == "border" || prop == "border-block" && i%2 == 0 || prop == "border-inline" && i%2 == 1 {
				all = append(all, borderSide(side, parts, d.isImportant)...)
			}
		}
	case slices.Contains([]string{"border-top", "border-right", "border-bottom", "border-left"}, prop):
		all = borderSide(strings.TrimPrefix(prop, "border-"), parts, d.isImportant)
	case prop == "gap" || prop == "grid-gap":
		to("row-gap", at(0))
		to("column-gap", at(1))
	case (prop == "overflow" || prop == "overscroll-behavior") && len(parts) <= 2:
		to(prop+"-x", at(0))
		to(prop+"-y", at(1))
	case prop == "word-wrap":
		to("overflow-wrap", d.value)
	default:
		to(prop, d.value)
	}
	return all
}

func borderSide(side string, parts []string, isImportant bool) []declaration {
	width, style, color := "medium", "none", "currentcolor"
	for _, part := range parts {
		switch {
		case slices.Contains([]string{"none", "hidden", "dotted", "dashed", "solid", "double", "groove", "ridge", "inset", "outset"}, part):
			style = part
		case part == "thin" || part == "medium" || part == "thick" || part[0] >= '0' && part[0] <= '9' || part[0] == '.' || strings.HasPrefix(part, "calc("):
			width = part
		default:
			color = part
		}
	}
	lead := "border-" + side
	return []declaration{{lead + "-width", width, isImportant}, {lead + "-style", style, isImportant}, {lead + "-color", color, isImportant}}
}

// fields splits a value at its spaces.
func fields(value string) (parts []string) {
	for _, part := range upgrade.SplitList(strings.Join(strings.Fields(value), " "), ' ') {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

// settle writes the values of an element in one way, and leaves out those that it has anyway.
func settle(props map[string]string) map[string]string {
	out := map[string]string{}
	size := plain("font-size", props["font-size"])
	for prop, value := range props {
		if bare, ok := withoutVendor(prop); ok {
			if _, ok := props[bare]; ok {
				continue
			}
		}
		switch prop {
		case "transform":
			settleTransform(value, out)
			continue
		case "translate", "rotate", "scale":
			settleTransform(prop+"("+strings.Join(fields(value), ",")+")", out)
			continue
		case "box-shadow":
			value = visibleShadows(plain(prop, value))
		case "filter", "backdrop-filter":
			if strings.TrimSpace(value) == "" {
				continue
			}
		case "transition-property":
			value = transitions(value)
		case "background-image":
			value = gradient(value)
		case "line-height":
			value = lineHeight(plain(prop, value), size)
		}
		value = plain(prop, value)
		if value == "" || value == "solid" && strings.HasPrefix(prop, "border-") {
			continue
		}
		out[prop] = value
	}
	// A line that is as good as no line
	if out["outline"] == "2px solid #0000" && out["outline-offset"] == "2px" {
		delete(out, "outline")
		delete(out, "outline-offset")
		out["outline-style"] = "none"
	}
	return out
}

func withoutVendor(prop string) (string, bool) {
	for _, vendor := range []string{"-webkit-", "-moz-", "-ms-"} {
		if bare, ok := strings.CutPrefix(prop, vendor); ok {
			return bare, true
		}
	}
	return "", false
}

var (
	plainMutex sync.Mutex
	plainTexts = map[[2]string]string{}
	oldBrowser = func() lightningcss.Browsers {
		b, _ := lightningcss.ParseBrowsers([]string{"chrome 90"}) // it only knows colors in sRGB
		return b
	}()
	clearColor = lazyregexp.New(`#[0-9a-f]{6}00\b|#[0-9a-f]{3}0\b|\btransparent\b`)
	hugeNumber = lazyregexp.New(`\b(?:\d{5,}|9999)px`)
	mixedColor = lazyregexp.New(`^color-mix\(in (?:srgb|oklab), *(.+?) ([\d.]+)%, *(?:transparent|#0000)\)$`)
	withAlpha  = lazyregexp.New(`^((?:rgb|hsl|oklch|lab|lch|hwb)a?\()(.+?)\s*(?:/\s*|, *)([\d.]+%?)\)$`)
)

// plain writes a value the way that Lightning CSS does, which works out sums and colors.
func plain(prop, value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	key := [2]string{prop, value}
	plainMutex.Lock()
	text, ok := plainTexts[key]
	plainMutex.Unlock()
	if ok {
		return text
	}
	text = value
	if css, err := lightningcss.Optimize("a{"+prop+":"+value+"}", true, oldBrowser); err == nil {
		css = strings.TrimPrefix(css, "a{")
		for _, part := range upgrade.SplitList(css[:max(0, strings.IndexByte(css, '}'))], ';') {
			if name, v, ok := strings.Cut(part, ":"); ok && name == prop {
				text = v
				break
			}
		}
	}
	text = clearColor.ReplaceAllString(text, "#0000")
	text = hugeNumber.ReplaceAllString(text, "9999px")
	text = strings.ReplaceAll(text, "currentColor", "currentcolor")
	if m := mixedColor.FindStringSubmatch(text); m != nil {
		text = faded(m[1], m[2]+"%")
	} else if m := withAlpha.FindStringSubmatch(text); m != nil && strings.Contains(m[2], "var(") {
		text = faded(m[1]+m[2]+")", m[3])
	}
	plainMutex.Lock()
	plainTexts[key] = text
	plainMutex.Unlock()
	return text
}

// faded is a color that isn't known with an opacity.
func faded(color, opacity string) string {
	number, isPercent := strings.CutSuffix(opacity, "%")
	n, _ := strconv.ParseFloat(number, 64)
	if isPercent {
		n /= 100
	}
	if n == 1 {
		return color
	}
	return color + " at " + strconv.FormatFloat(math.Round(n*1000)/1000, 'g', -1, 64)
}

// lineHeight turns a multiple of the font size into a length.
func lineHeight(value, size string) string {
	times, err := strconv.ParseFloat(value, 64)
	n, unit := number(size)
	if err != nil || unit == "" {
		return value
	}
	return strconv.FormatFloat(math.Round(times*n*1000)/1000, 'g', -1, 64) + unit
}

func number(value string) (n float64, unit string) {
	i := 0
	for i < len(value) && (value[i] >= '0' && value[i] <= '9' || value[i] == '.' || value[i] == '-') {
		i++
	}
	n, err := strconv.ParseFloat(value[:i], 64)
	if err != nil {
		return 0, ""
	}
	return n, value[i:]
}

// visibleShadows leaves out the shadows that have no size.
func visibleShadows(value string) string {
	if value == "none" {
		return ""
	}
	var kept []string
	for _, shadow := range upgrade.SplitList(value, ',') {
		shadow = strings.TrimSpace(shadow)
		isVisible := false
		for _, part := range fields(shadow) {
			n, unit := number(part)
			isVisible = isVisible || n != 0 || unit != "" && unit != "px" && part[0] != '#' && strings.HasPrefix(part, "calc")
		}
		if isVisible && !strings.HasSuffix(shadow, " #0000") {
			kept = append(kept, shadow)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	return strings.Join(kept, ",")
}

// transitions returns the properties that Tailwind 3 knew.
func transitions(value string) string {
	var names []string
	for _, name := range upgrade.SplitList(value, ',') {
		switch name = strings.TrimSpace(name); name {
		case "translate", "scale", "rotate":
			name = "transform"
		case "outline-color", "display", "content-visibility", "overlay", "pointer-events", "--tw-gradient-from", "--tw-gradient-via", "--tw-gradient-to", "-webkit-backdrop-filter", "-webkit-text-decoration-color":
			continue
		}
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return strings.Join(names, ",")
}

// gradient leaves out what a gradient does by itself.
func gradient(value string) string {
	open := strings.Index(value, "-gradient(")
	if open < 0 || upgrade.EndOfParentheses(value, open+9) != len(value) {
		return value
	}
	parts := upgrade.SplitList(value[open+10:len(value)-1], ',')
	for i, part := range parts {
		words := fields(part)
		if n := len(words); n >= 2 && words[n-2] == "in" && words[n-1] == "srgb" {
			words = words[:n-2]
		}
		if n := len(words); n >= 2 && len(parts) > 1 && i > 0 {
			place := words[n-1]
			if place == "0%" && i == 1 || place == "100%" && i == len(parts)-1 || place == "50%" && len(parts) == 4 && i == 2 {
				words = words[:n-1]
			}
		}
		for j, word := range words {
			if j == 0 && i > 0 {
				words[j] = plain("color", word)
			}
		}
		parts[i] = strings.Join(words, " ")
	}
	return value[:open+10] + strings.Join(parts, ",") + ")"
}

// settleTransform takes a transform apart, because Tailwind 4 has a property for each part.
func settleTransform(value string, out map[string]string) {
	set := func(prop, value, none string) {
		if value = plain("width", value); value != none && value != "0" && value != "0px" && value != "0%" || none == "1" && value != "1" {
			out[prop] = value
		}
	}
	value = strings.TrimSpace(value)
	if value == "" || value == "none" {
		return
	}
	for value != "" {
		open := strings.IndexByte(value, '(')
		if open < 0 {
			out["transform"] = value
			return
		}
		end := upgrade.EndOfParentheses(value, open)
		name := strings.ToLower(strings.TrimSpace(value[:open]))
		var args []string
		for _, arg := range upgrade.SplitList(value[open+1:max(open+1, end-1)], ',') {
			args = append(args, strings.TrimSpace(arg))
		}
		value = strings.TrimSpace(value[end:])
		if len(args) == 0 || args[0] == "none" {
			continue
		}
		angle := func(prop, text string) {
			if text = strings.TrimSuffix(text, "deg"); text != "0" {
				out[prop] = plain("rotate", text+"deg")
			}
		}
		switch name {
		case "translate", "translate3d":
			set("translate-x", args[0], "0")
			if len(args) > 1 {
				set("translate-y", args[1], "0")
			}
		case "translatez", "perspective":
			set(name, args[0], "0")
		case "scale":
			set("scale-x", percent(args[0]), "1")
			set("scale-y", percent(args[min(1, len(args)-1)]), "1")
		case "scalex", "scaley":
			set("scale-"+name[5:], percent(args[0]), "1")
		case "rotate", "skewx", "skewy", "rotatex", "rotatey", "rotatez":
			angle(name, args[0])
		default:
			out["transform"] = strings.TrimSpace(out["transform"] + " " + name + "(" + strings.Join(args, ",") + ")")
		}
	}
}

func percent(value string) string {
	if n, unit := number(value); unit == "%" {
		return strconv.FormatFloat(math.Round(n*1000)/100000, 'g', -1, 64)
	}
	return value
}

var (
	whereOnly  = lazyregexp.New(`:where\(`)
	ancestor   = lazyregexp.New(`^(.+?)\s+&([^\s>+~]*)$`)
	sibling    = lazyregexp.New(`^(.+?)\s*~\s*&([^\s>+~]*)$`)
	oldBetween = "& > :not([hidden]) ~ :not([hidden])"
	newBetween = "& > :not(:last-child)"
)

// relation writes in one way for which elements a selector is, when & is the one with the
// class. It leaves out what only says how much a selector counts.
func relation(selector string) string {
	selector = strings.Join(strings.Fields(selector), " ")
	for {
		m := whereOnly.FindStringIndex(selector)
		if m == nil {
			break
		}
		end := upgrade.EndOfParentheses(selector, m[1]-1)
		inner := selector[m[1]:max(m[1], end-1)]
		if len(upgrade.SplitList(inner, ',')) > 1 {
			inner = ":is(" + inner + ")"
		}
		selector = selector[:m[0]] + inner + selector[end:]
	}
	switch selector {
	case oldBetween, newBetween:
		return "between"
	}
	if m := ancestor.FindStringSubmatch(selector); m != nil && !strings.Contains(m[1], "&") {
		return "&" + m[2] + ":is(" + m[1] + " *)"
	}
	if m := sibling.FindStringSubmatch(selector); m != nil && !strings.Contains(m[1], "&") {
		return "&" + m[2] + ":is(" + m[1] + " ~ *)"
	}
	return selector
}

var (
	minWidth = lazyregexp.New(`\(\s*min-width\s*:\s*([^()]+?)\s*\)`)
	maxWidth = lazyregexp.New(`\(\s*max-width\s*:\s*([^()]+?)\s*\)`)
	remWidth = lazyregexp.New(`([\d.]+)rem\b`)
)

// condition writes a condition in one way.
func condition(params string) string {
	params = strings.Join(strings.Fields(params), " ")
	params = minWidth.ReplaceAllString(params, "(width >= $1)")
	params = maxWidth.ReplaceAllString(params, "(width <= $1)")
	return remWidth.ReplaceAllStringFunc(params, func(text string) string {
		n, _ := number(text)
		return strconv.FormatFloat(n*16, 'g', -1, 64) + "px"
	})
}

// specificity returns how much a selector counts: its ids, its classes and the like, and its
// elements.
func specificity(selector string) (spec [3]int) {
	add := func(more [3]int) {
		for i := range spec {
			spec[i] += more[i]
		}
	}
	name := func(i int) int {
		for i < len(selector) && (isWord(selector[i]) || selector[i] == '\\' || selector[i] >= 0x80) {
			if selector[i] == '\\' {
				i++
			}
			i++
		}
		return min(i, len(selector))
	}
	for i := 0; i < len(selector); {
		switch c := selector[i]; {
		case c == '#':
			spec[0]++
			i = max(name(i+1), i+1)
		case c == '.':
			spec[1]++
			i = max(name(i+1), i+1)
		case c == '[':
			spec[1]++
			for i < len(selector) && selector[i] != ']' {
				i++
			}
			i++
		case c == ':':
			isElement := strings.HasPrefix(selector[i:], "::")
			end := name(i + 1 + boolInt(isElement))
			word := strings.TrimLeft(selector[i:end], ":")
			inner := ""
			if end < len(selector) && selector[end] == '(' {
				after := upgrade.EndOfParentheses(selector, end)
				inner = selector[end+1 : max(end+1, after-1)]
				end = after
			}
			switch {
			case isElement || word == "before" || word == "after":
				spec[2]++
			case word == "where":
			case word == "is" || word == "not" || word == "has" || word == "matches" || word == "any":
				var most [3]int
				for _, part := range upgrade.SplitList(inner, ',') {
					if s := specificity(part); slices.Compare(s[:], most[:]) > 0 {
						most = s
					}
				}
				add(most)
			default:
				spec[1]++
			}
			i = max(end, i+1)
		case isWord(c) || c == '\\' || c >= 0x80:
			spec[2]++
			i = max(name(i), i+1)
		default:
			i++
		}
	}
	return spec
}
