package look

import (
	"cmp"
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
	// The name of a side is between lead and trail
	lead, trail, middle, isBox := "", "", "", false
	for _, name := range []string{"margin", "padding", "inset", "scroll-margin", "scroll-padding"} {
		if rest, ok := strings.CutPrefix(prop, name); ok && (rest == "" || rest[0] == '-') && rest != "-trim" {
			if lead, middle, isBox = name+"-", rest, true; name == "inset" {
				lead = ""
			}
		}
	}
	for _, name := range []string{"-width", "-style", "-color"} {
		if rest, ok := strings.CutPrefix(prop, "border"); ok && strings.HasSuffix(rest, name) {
			lead, trail, middle, isBox = "border-", name, strings.TrimSuffix(rest, name), true
		}
	}
	name := func(side string) string { return lead + side + trail }
	parts := fields(d.value)
	at := func(i int) string {
		for i >= len(parts) {
			i = max(i-2, 0)
		}
		return parts[i]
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

// swapSides gives each side what the one across has.
func swapSides(props map[string]string) map[string]string {
	swap := strings.NewReplacer("top", "bottom", "bottom", "top", "left", "right", "right", "left")
	out := map[string]string{}
	for prop, value := range props {
		if strings.HasSuffix(prop, "-style") || strings.HasSuffix(prop, "-color") {
			out[prop] = value
		} else {
			out[swap.Replace(prop)] = value
		}
	}
	return out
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
			value = filters(value)
		case "transition-property":
			value = transitions(value)
		case "background-image":
			value = gradient(value)
		case "background":
			value = cmp.Or(gradient(value), value)
		case "justify-self", "align-self", "justify-items":
			value = strings.TrimPrefix(value, "flex-") // the same in a grid
		case "line-height":
			value = lineHeight(plain(prop, value), size)
		}
		value = plain(prop, value)
		if value == "" || value == "solid" && strings.HasPrefix(prop, "border-") {
			continue
		}
		out[prop] = value
	}
	switch out["clip"] {
	case "rect(0, 0, 0, 0)":
		delete(out, "clip")
		out["clip-path"] = "inset(50%)"
	case "auto":
		delete(out, "clip")
		out["clip-path"] = "none"
	}
	if out["outline-width"] == "0" {
		delete(out, "outline-style")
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
	colorOf    = lazyregexp.New(`\b(?:oklch|oklab|lch|lab|hsl|rgb|color)\([^()]*\)`)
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
	text = colorOf.ReplaceAllStringFunc(optimized(prop, unmixed(value)), func(color string) string { return optimized("color", color) })
	for _, other := range []string{"scale", "letter-spacing"} { // it works out sums for some properties only
		if strings.HasPrefix(text, "calc(") && !strings.Contains(text, "var(") {
			if sum := optimized(other, text); !strings.Contains(sum, "(") && !strings.Contains(sum, ",") {
				text = sum
			}
		}
	}
	text = clearColor.ReplaceAllString(text, "#0000")
	text = fullAlpha.ReplaceAllString(text, "$1)")
	text = mixedVariable.ReplaceAllStringFunc(text, func(text string) string {
		m := mixedVariable.FindStringSubmatch(text)
		n, _ := strconv.ParseFloat(m[2], 64)
		return m[1] + " / " + strings.TrimPrefix(strconv.FormatFloat(n/100, 'g', 4, 64), "0") + ")"
	})
	text = hugeNumber.ReplaceAllString(text, "9999px")
	text = strings.ReplaceAll(text, "currentColor", "currentcolor")
	if m := mixedColor.FindStringSubmatch(text); m != nil {
		text = faded(plain("color", m[1]), m[2]+"%")
	} else if m := withAlpha.FindStringSubmatch(text); m != nil && strings.Contains(m[2], "var(") {
		text = faded(m[1]+m[2]+")", m[3])
	}
	plainMutex.Lock()
	plainTexts[key] = text
	plainMutex.Unlock()
	return text
}

var (
	// `rgb(var(--ink) / 0.3)` in the way of Tailwind 4
	mixedVariable = lazyregexp.New(`color-mix\(in oklab, ?(rgb\(var\([^()]*\))\) ([\d.]+)%, ?#0000\)`)
	fullAlpha     = lazyregexp.New(`(\bvar\([^()]*\))\s*/\s*1\)`)
	partOfIt      = lazyregexp.New(`calc\(([\d.]+) \* 100%\)`)
	allOfIt       = lazyregexp.New(`^(.+?)\s+100%$`)
)

// unmixed leaves out where a color is mixed with none of another one.
func unmixed(value string) string {
	const start = "color-mix("
	value = partOfIt.ReplaceAllStringFunc(value, func(text string) string {
		n, _ := number(partOfIt.FindStringSubmatch(text)[1])
		return strconv.FormatFloat(math.Round(n*1e6)/1e4, 'g', -1, 64) + "%"
	})
	for from := 0; ; {
		at := strings.Index(value[from:], start)
		if at < 0 {
			return value
		}
		at += from
		end := upgrade.EndOfParentheses(value, at+len(start)-1)
		parts := upgrade.SplitList(value[at+len(start):max(at+len(start), end-1)], ',')
		from = at + len(start)
		if len(parts) != 3 || !slices.Contains([]string{"transparent", "#0000"}, strings.TrimSpace(parts[2])) {
			continue
		}
		if m := allOfIt.FindStringSubmatch(strings.TrimSpace(parts[1])); m != nil {
			value, from = value[:at]+m[1]+value[end:], at
		}
	}
}

// optimized is what Lightning CSS makes of a value.
func optimized(prop, value string) string {
	text := value
	if css, err := lightningcss.Optimize("a{"+prop+":"+value+"}", true, oldBrowser); err == nil {
		css = strings.TrimPrefix(css, "a{")
		for _, part := range upgrade.SplitList(css[:max(0, strings.IndexByte(css, '}'))], ';') {
			if name, v, ok := strings.Cut(part, ":"); ok && name == prop {
				text = v
				break
			}
		}
	}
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
	if err != nil || unit == "" || unit == "%" {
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

// filters writes the numbers of filters without percent signs.
func filters(value string) string {
	value = strings.NewReplacer("blur(0)", "", "drop-shadow(0 0 #0000)", "").Replace(strings.Join(strings.Fields(value), " "))
	value = strings.TrimSpace(value)
	return filterPercent.ReplaceAllStringFunc(value, func(text string) string { return "(" + percent(text[1:len(text)-1]) + ")" })
}

var filterPercent = lazyregexp.New(`\([\d.]+%\)`)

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
	if layers := upgrade.SplitList(value, ','); len(layers) > 1 {
		for i, layer := range layers {
			if seen := gradient(strings.TrimSpace(layer)); seen != "" {
				layers[i] = seen
			}
		}
		return strings.Join(layers, ",")
	}
	open := strings.Index(value, "-gradient(")
	if open < 0 {
		return value
	}
	if end := upgrade.EndOfParentheses(value, open+9); end < len(value) {
		if seen := gradient(value[:end]); seen != "" {
			return seen + value[end:]
		}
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
				if words[j] = plain("color", word); strings.HasSuffix(words[j], " at 0") {
					words[j] = "#0000"
				}
			}
		}
		parts[i] = strings.Join(words, " ")
	}
	if len(parts) == 3 && parts[1] == "#0000" && parts[2] == "#0000" || len(parts) == 2 && parts[0] == "#0000" && parts[1] == "#0000" {
		return "" // nothing to see
	}
	return value[:open+10] + strings.Join(parts, ",") + ")"
}

// settleTransform takes a transform apart, because Tailwind 4 has a property for each part.
func settleTransform(value string, out map[string]string) {
	set := func(prop, value, none string) {
		as := "width"
		if none == "1" {
			as = "scale"
		}
		if value = plain(as, value); value != none && (none == "1" || value != "0px" && value != "0%") {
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
				if strings.HasPrefix(text, "calc(") {
					out[prop] = plain("rotate", text)
				}
			}
		}
		switch name {
		case "translate", "translate3d":
			set("translate-x", args[0], "0")
			if len(args) > 1 {
				set("translate-y", args[1], "0")
			}
		case "translatex", "translatey":
			set("translate-"+name[9:], args[0], "0")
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
	commas    = lazyregexp.New(` *, *`)
	whereOnly = lazyregexp.New(`:where\(`)
	between   = " > * after another one"
	// Part of a compound, in :is() for no reason
	oneCompound     = lazyregexp.New(`:is\(([.\[:](?:[^\s,()>+~\\]|\\.)+)\)`)
	tightCombinator = lazyregexp.New(`\s*([>+~])\s*`)
	// Tailwind 4 has the direction that a browser finds out as well as the attribute for it
	direction = lazyregexp.New(`:dir\((rtl|ltr)\), (\[dir="(?:rtl|ltr)"\])`)
	// Of these, version 3 had only the attribute, which <details> and <dialog> get
	isOpen = lazyregexp.New(`:is\(\[open\], :popover-open, :open\)|:where\(\[open\], :popover-open, :open\)`)
	// A name for any element says nothing next to something else
	anyElement = lazyregexp.New(`([\s>+~(])\*([:.\[#])`)
	// Something about the whole page, such as dark mode
	inPage = lazyregexp.New(`:is\(([.\[][^\s:,()]+ \*)\)`)

	oldBetween = ">:not([hidden])~:not([hidden])"
	newBetween = ">:not(:last-child)"
)

// Relation writes in one way for which elements a selector is, when & is the one with the
// class. It leaves out what only says how much a selector counts.
func Relation(selector string) string {
	selector = commas.ReplaceAllString(strings.Join(strings.Fields(selector), " "), ", ")
	selector = direction.ReplaceAllString(selector, "$2")
	selector = isOpen.ReplaceAllString(selector, "[open]")
	// The arrow of <summary> has a name of its own in Safari
	selector = strings.ReplaceAll(selector, "::-webkit-details-marker", "::marker")
	selector = anyElement.ReplaceAllString(selector, "$1$2")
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
	if strings.HasPrefix(selector, ":is(") {
		if end := upgrade.EndOfParentheses(selector, 3); end > 4 && len(upgrade.SplitList(selector[4:end-1], ',')) == 1 {
			return Relation(selector[4:end-1] + selector[end:])
		}
	}
	const within = ":is(& *)" // `[type="date"]:is(.dark *)` is `.dark [type="date"]`
	if before, after, ok := strings.Cut(selector, within); ok && !hasCombinator(before) && !hasCombinator(after) {
		return "& " + sortParts(cmp.Or(before+after, "*"))
	}
	for {
		m := oneCompound.FindStringSubmatchIndex(selector)
		if m == nil {
			break
		}
		selector = selector[:m[0]] + selector[m[2]:m[3]] + selector[m[1]:]
	}
	for {
		at := strings.Index(selector, "(:is(")
		if at < 0 {
			break
		}
		end := upgrade.EndOfParentheses(selector, at+4)
		if end >= len(selector) || selector[end] != ')' {
			break
		}
		selector = selector[:at+1] + selector[at+5:end-1] + selector[end:]
	}
	selector = tightCombinator.ReplaceAllString(selector, "$1")
	for {
		// .peer:hover~:is(.peer:focus~&)
		at := strings.LastIndex(selector[:max(0, strings.Index(selector, "&"))], ":is(")
		if at < 1 {
			break
		}
		end := upgrade.EndOfParentheses(selector, at+3)
		inner := Relation(selector[at+4 : max(at+4, end-1)])
		if !strings.HasPrefix(inner, "&") {
			break
		}
		selector = selector[:at] + inner + selector[end:]
	}
	if before, after, ok := strings.Cut(selector, "&"); ok && before != "" && !strings.Contains(after, "&") && !hasCombinator(after) {
		if outer, isNext := strings.CutSuffix(before, "~"); isNext {
			selector = "&" + after + ":is(" + outer + "~*)"
		} else if outer, isIn := strings.CutSuffix(before, " "); isIn {
			selector = "&" + after + ":is(" + outer + " *)"
		}
	}
	selector = joinNear(selector)
	if strings.HasPrefix(selector, "&") && strings.ContainsAny(inPage.ReplaceAllString(selector, ""), " >+~") {
		// It doesn't matter whether the element or something in it is asked for that
		var pages strings.Builder
		selector = inPage.ReplaceAllStringFunc(selector, func(page string) string {
			pages.WriteString(page)
			return ""
		})
		selector = "&" + pages.String() + selector[1:]
	}
	if children, ok := strings.CutSuffix(selector, oldBetween); ok {
		return sortParts(children) + between
	}
	return sortParts(selector)
}

// hasCombinator reports whether a selector is about several elements, outside of parentheses.
func hasCombinator(selector string) bool {
	depth := 0
	for i := 0; i < len(selector); i++ {
		switch selector[i] {
		case '\\':
			i++
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ' ', '>', '+', '~':
			if depth == 0 {
				return true
			}
		}
	}
	return false
}

var near = lazyregexp.New(`:is\((\.(?:[^\s~()\[:\\]|\\.)+)([^\s~()]*)(~\*| \*)\)`)

// joinNear writes `:is(.peer:hover~*):is(.peer:focus~*)` as `:is(.peer:hover:focus~*)`: next to
// an element, or around it, there is only one with that name.
func joinNear(selector string) string {
	var kinds []string
	states := map[string]string{}
	for _, m := range near.FindAllStringSubmatch(selector, -1) {
		kind := m[1] + "\x00" + m[3]
		if _, ok := states[kind]; !ok {
			kinds = append(kinds, kind)
		}
		states[kind] += m[2]
	}
	return near.ReplaceAllStringFunc(selector, func(text string) string {
		m := near.FindStringSubmatch(text)
		i := slices.Index(kinds, m[1]+"\x00"+m[3])
		if i < 0 || kinds[i] == "" {
			return ""
		}
		all := states[kinds[i]]
		kinds[i] = ""
		return ":is(" + m[1] + all + m[3] + ")"
	})
}

// sortParts writes the parts of each compound in one order, because :hover:focus is the same as
// :focus:hover: the name of an element, &, and the others by the alphabet. What comes after a
// pseudo-element is about that.
func sortParts(selector string) string {
	var b strings.Builder
	var name string
	var parts []string
	flush := func() {
		slices.Sort(parts)
		b.WriteString(name + strings.Join(parts, ""))
		name, parts = "", nil
	}
	for i := 0; i < len(selector); {
		end := i + 1
		switch c := selector[i]; {
		case strings.HasPrefix(selector[i:], "::"):
			flush()
			end = upgrade.EndOfName(selector, i+2)
			b.WriteString(selector[i:end])
		case c == ':':
			end = upgrade.EndOfName(selector, i+1)
			part := selector[i:end]
			if end < len(selector) && selector[end] == '(' {
				after := upgrade.EndOfParentheses(selector, end)
				part += "(" + sortParts(selector[end+1:max(end+1, after-1)]) + ")"
				end = after
			}
			if part == ":before" || part == ":after" {
				flush()
				b.WriteString(part)
			} else {
				parts = append(parts, part)
			}
		case c == '[':
			for end < len(selector) && selector[end-1] != ']' {
				end++
			}
			parts = append(parts, selector[i:end])
		case c == '&':
			parts = append(parts, "&")
		case c == '.' || c == '#':
			end = max(upgrade.EndOfName(selector, i+1), end)
			parts = append(parts, selector[i:end])
		case isWord(c) || c == '\\' || c == '*' || c >= 0x80:
			end = max(upgrade.EndOfName(selector, i), end)
			name += selector[i:end]
		default:
			flush()
			b.WriteByte(c)
		}
		i = max(end, i+1)
	}
	flush()
	return b.String()
}

var (
	betweenWidths = lazyregexp.New(`\(([^()<>=]+?)\s*>=\s*width\s*>=\s*([^()<>=]+?)\)`)

	minWidth  = lazyregexp.New(`\(\s*min-width\s*:\s*([^()]+?)\s*\)`)
	maxWidth  = lazyregexp.New(`\(\s*max-width\s*:\s*([^()]+?)\s*\)`)
	widthLast = lazyregexp.New(`\(([^()<>=]+?)\s*([<>]=?)\s*width\)`)
	remWidth  = lazyregexp.New(`([\d.]+)rem\b`)
)

// condition writes a condition in one way.
func condition(params string) string {
	params = strings.Join(strings.Fields(params), " ")
	params = widthLast.ReplaceAllStringFunc(params, func(text string) string {
		m := widthLast.FindStringSubmatch(text)
		return "(width " + map[string]string{"<": ">", "<=": ">=", ">": "<", ">=": "<="}[m[2]] + " " + m[1] + ")"
	})
	params = betweenWidths.ReplaceAllString(params, "(width >= $2) and (width <= $1)")
	params = minWidth.ReplaceAllString(params, "(width >= $1)")
	params = maxWidth.ReplaceAllString(params, "(width <= $1)")
	if inner, ok := strings.CutPrefix(params, "not all and (width >= "); ok && !strings.Contains(inner, "(") {
		params = "(width < " + inner
	}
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
	name := func(i int) int { return upgrade.EndOfName(selector, i) }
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
