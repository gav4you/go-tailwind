package designtokens

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// This file finds out what tokens are for, and their names in a theme.

// kebab writes a name as in a class: "Brand Color/Primary" and brandColor/primary are both
// brand-color-primary. It is what Style Dictionary does, but 2XL stays a word, and 0.5 a number.
func kebab(name string) string {
	var b strings.Builder
	runes := []rune(numberRe.ReplaceAllString(name, "${1}_${2}"))
	at := func(i int) rune {
		if i < 0 || i >= len(runes) {
			return 0
		}
		return runes[i]
	}
	isBig := func(r rune) bool { return r >= 'A' && r <= 'Z' }
	isSmall := func(r rune) bool { return r >= 'a' && r <= 'z' }
	isDigit := func(r rune) bool { return r >= '0' && r <= '9' }
	word := false // there is a letter in the word before
	for i, r := range runes {
		switch {
		case isBig(r) && (isSmall(at(i-1)) || isDigit(at(i-1)) && word || isBig(at(i-1)) && isSmall(at(i+1))):
			b.WriteByte('-')
			fallthrough
		case isBig(r), isSmall(r):
			word = true
			b.WriteRune(r)
		case isDigit(r), r == '_' && isDigit(at(i-1)) && isDigit(at(i+1)) && !word:
			b.WriteRune(r)
		default:
			word = false
			b.WriteByte('-')
		}
	}
	return strings.Trim(dashesRe.ReplaceAllString(strings.ToLower(b.String()), "-"), "-")
}

var (
	numberRe = regexp.MustCompile(`(\d)[.,](\d)`)
	dashesRe = regexp.MustCompile(`-{2,}`)
)

// isForClass says if a name has only letters that a class can have. Signs and pictures don't count,
// because kebab leaves them out.
func isForClass(name string) bool {
	return !strings.ContainsFunc(name, func(r rune) bool { return r > unicode.MaxASCII && unicode.IsLetter(r) })
}

// kind says what a token is for: the name of a group in Tailwind's theme, such as color.
type kind string

const (
	nothing     kind = ""
	color       kind = "color"
	font        kind = "font"
	text        kind = "text" // the size of a text, or all of it
	weight      kind = "font-weight"
	leading     kind = "leading"
	tracking    kind = "tracking"
	spacing     kind = "spacing"
	radius      kind = "radius"
	borderWidth kind = "border-width"
	shadow      kind = "shadow"
	insetShadow kind = "inset-shadow"
	blur        kind = "blur"
	opacity     kind = "opacity"
	breakpoint  kind = "breakpoint"
	container   kind = "container"
	aspect      kind = "aspect"
	zIndex      kind = "z-index"
	duration    kind = "transition-duration"
	delay       kind = "transition-delay"
	ease        kind = "ease"

	offset kind = "offset" // only a part of a shadow
)

// phrases are the words in the names of tokens that say what they are for. They aren't in the name in
// the theme then: font/size/large is text-large. What comes first counts first.
var phrases = []struct {
	kind  kind
	where place
	words string // the longer ones first
}{
	{spacing, atStart, "spacings,spacing,spaces,space,spacers,spacer,gaps,gap"},
	{text, anywhere, "font sizes,font size,text sizes,text size,type size,type scale,font scale,text scale,typography size,typography scale,size font,size text,sizes font,fontsize"},
	{leading, anywhere, "line heights,line height,lineheight"},
	{leading, atAnEnd, "leading"}, // and not in the middle, as in button/leading/icon
	{tracking, anywhere, "letter spacings,letter spacing,letterspacing"},
	{tracking, atAnEnd, "tracking"},
	{borderWidth, anywhere, "border widths,border width,border sizes,border size,stroke widths,stroke width,stroke weight"},
	{weight, anywhere, "font weights,font weight,weights,weight,fontweight"},
	{font, anywhere, "font families,font family,font face,font stack,typeface,typefaces,families,family,fontfamily"},
	{font, atAnEnd, "fonts,font"},
	{radius, anywhere, "border radii,border radius,corner radii,corner radius,radii,radius,rounded,rounding,corners,corner,borderradius"},
	{shadow, anywhere, "box shadows,box shadow,drop shadows,drop shadow,shadows,shadow,elevations,elevation,boxshadow"},
	{blur, anywhere, "blurs,blur"},
	{opacity, anywhere, "opacities,opacity"},
	{zIndex, anywhere, "z indices,z indexes,z index,zindex"},
	{zIndex, atStart, "layers,layer,z"},
	{aspect, anywhere, "aspect ratios,aspect ratio,aspect"},
	{delay, anywhere, "delays,delay"},
	{duration, anywhere, "durations,duration"},
	{ease, anywhere, "easings,easing,timing function,cubic bezier,curves,curve,ease"},
	{container, anywhere, "max widths,max width"},
	{container, atStart, "containers,container"},
	{breakpoint, atStart, "breakpoints,breakpoint,screens,screen,viewports,viewport"},
	{borderWidth, anywhere, "strokes,stroke,borders,border"},
	{spacing, atStart, "sizing,sizes,size,dimensions,dimension,dimensional"},
}

// place says where in a name some words have to be.
type place int

const (
	anywhere place = iota
	atStart        // also behind a word such as size or base
	atAnEnd
)

// ofScope says what a variable in Figma is for that has a scope.
var ofScope = map[string]kind{
	"CORNER_RADIUS": radius, "GAP": spacing, "WIDTH_HEIGHT": spacing, "FONT_SIZE": text, "FONT_WEIGHT": weight, "FONT_STYLE": weight,
	"FONT_FAMILY": font, "LINE_HEIGHT": leading, "LETTER_SPACING": tracking, "STROKE_FLOAT": borderWidth, "OPACITY": opacity,
}

// ofType says what tokens of each type can be for. Which one it is, the name says. The first one is for
// names that don't say it.
var ofType = map[string][]kind{
	"color":         {color},
	"fontfamily":    {font},
	"fontfamilies":  {font},
	"fontweight":    {weight},
	"fontweights":   {weight},
	"fontsize":      {text},
	"fontsizes":     {text},
	"lineheight":    {leading},
	"lineheights":   {leading},
	"letterspacing": {tracking},
	"typography":    {text},
	"shadow":        {shadow},
	"boxshadow":     {shadow},
	"borderradius":  {radius},
	"borderwidth":   {borderWidth},
	"spacing":       {spacing, breakpoint, container, radius},
	"sizing":        {spacing, breakpoint, container, radius},
	"opacity":       {opacity},
	"cubicbezier":   {ease},
	"duration":      {duration, delay},
	"time":          {duration, delay},
	"dimension":     {spacing, text, leading, tracking, radius, borderWidth, breakpoint, container, blur},
	"number":        {nothing, text, leading, tracking, weight, spacing, radius, borderWidth, breakpoint, container, blur, opacity, zIndex, aspect, duration, delay},
	"string":        {nothing, font, weight, ease, aspect},
}

// again are words with which a name says once more what its group is for, as in spacing/space-4 and
// opacity/grain-opacity. The longer ones are first.
var again = map[kind][]string{
	font: {"font family", "family", "font"}, text: {"font size", "text size", "size"}, weight: {"font weight", "weight"},
	leading: {"line height", "leading"}, tracking: {"letter spacing", "tracking"},
	spacing: {"spacing", "space"}, radius: {"border radius", "corner radius", "radius"}, borderWidth: {"border width", "border"},
	shadow: {"box shadow", "drop shadow", "shadow"}, blur: {"blur"}, opacity: {"opacity"}, aspect: {"aspect ratio", "aspect", "ratio"},
	breakpoint: {"breakpoint", "screen"}, container: {"max width", "container"}, zIndex: {"z index", "z"},
	duration: {"duration"}, delay: {"delay"}, ease: {"easing", "ease"},
}

// groupsOf are the words at the start of a name that say no more than what it is for.
var groupsOf = func() map[kind][]string {
	writing := []string{"typography", "typo", "type", "text", "font", "fonts"}
	motion := []string{"motion", "animation", "transition", "time", "timing"}
	effects := []string{"effect", "effects"}
	return map[kind][]string{
		color: {"color", "colors", "colour", "colours", "palette", "palettes"},
		font:  writing, text: writing, weight: writing, leading: writing, tracking: writing,
		duration: motion, delay: motion, ease: motion,
		shadow: effects, blur: effects, opacity: effects,
		radius: {"border", "borders", "shape"}, borderWidth: {"border", "borders"},
	}
}()

var (
	// outer are words that people put around all of their tokens.
	outer = []string{"primitive", "primitives", "semantic", "semantics", "global", "globals", "token", "tokens", "alias", "aliases", "foundation", "foundations"}
	// sometimes are such words only if one for a kind follows, as in base/color/red.
	sometimes = []string{"base", "core", "ref", "reference", "sys", "system", "theme", "brand", "component", "comp"}
	// sizes are words for all kinds of lengths. size/radius/small is a radius.
	sizes = []string{"size", "sizes", "sizing", "dimension", "dimensions"}
	// inside are words for the space in something.
	inside = []string{"padding", "gap", "margin", "gutter", "inset", "spacing", "space", "height"}
)

// nameless are the kinds with a class that has no name behind it, such as rounded and border.
var nameless = []kind{radius, borderWidth, shadow, insetShadow, blur, opacity, tracking, zIndex, ease}

// placeOf says what a token is for, and which names it can have in a theme, the best one first. hints
// are what it could be for if its name doesn't say it, the best one first.
func placeOf(path []string, typ string, hints []kind) (kind, []string) {
	kinds := ofType[strings.ToLower(typ)]
	all := wordsOf(path)
	if len(kinds) == 0 || len(all) == 0 {
		return nothing, nil
	}
	words := withoutOuter(all)
	k, rest := saidBy(words, kinds)
	if k == nothing {
		k = firstOf(hints, kinds)
	}
	if k == nothing {
		k = kinds[0]
		if k != nothing && slices.Contains(kinds, text) && isTextSize(words) {
			k = text
		}
	}
	if k == nothing {
		return nothing, nil
	}
	for {
		switch {
		case len(rest) > 2 && slices.Contains(sometimes, rest[0]) && slices.Contains(groupsOf[k], rest[1]):
		case len(rest) > 1 && slices.Contains(groupsOf[k], rest[0]):
		default:
			if len(rest) == 0 && !slices.Contains(nameless, k) {
				rest = []string{"default"} // font-default, because there is no class with the name font
				if k == container {
					rest[0] = "container"
				}
				words, all = slices.Concat(words, rest), slices.Concat(all, rest)
			}
			whole := strings.Join(all, "-")
			names := []string{strings.Join(rest, "-"), strings.Join(words, "-"), whole, string(k) + "-" + whole}
			return k, slices.Compact(names)
		}
		rest = rest[1:]
	}
}

var sizeRe = regexp.MustCompile(`^(?:\d*x*[sml]|\d*x*(?:sm|md|lg)|small|medium|large|big|tiny|huge|base|\d+)$`)

// isTextSize says if a length has a name such as text/small, font/2xl or text/heading/large, and not
// text/underline/offset.
func isTextSize(words []string) bool {
	if !slices.Contains(groupsOf[text], words[0]) || slices.ContainsFunc(words, func(word string) bool {
		return slices.Contains(inside, word) || slices.Contains([]string{"width", "thickness", "indent", "offset", "measure"}, word)
	}) {
		return false
	}
	return len(words) == 2 || len(words) == 3 && sizeRe.MatchString(words[2])
}

// wordsOf returns the words in the names on the way to a token.
func wordsOf(path []string) (words []string) {
	for i, part := range path {
		if i == len(path)-1 && i > 0 && (part == "$root" || strings.EqualFold(part, "DEFAULT")) {
			break
		}
		if part = kebab(part); part != "" {
			words = append(words, strings.Split(part, "-")...)
		}
	}
	return words
}

// isAround says if the name of a group is one that people put around all of their tokens or colors.
func isAround(name string) bool {
	words := strings.Split(kebab(name), "-")
	for _, list := range [][]string{outer, sometimes, groupsOf[color], {"themes", "mode", "modes", "scheme", "schemes"}} {
		words = slices.DeleteFunc(words, func(word string) bool { return slices.Contains(list, word) })
	}
	return len(words) == 0
}

func withoutOuter(words []string) []string {
	for len(words) > 1 && slices.Contains(outer, words[0]) {
		words = words[1:]
	}
	return words
}

// saysSomething says if the name of a group has a word that says what is in it, such as text or spacing.
func saysSomething(name string) bool {
	words := wordsOf([]string{name})
	for _, kinds := range ofType {
		isGroup := func(k kind) bool { return len(words) > 0 && slices.Contains(groupsOf[k], words[0]) }
		if k, _ := saidBy(words, kinds); k != nothing || slices.ContainsFunc(kinds, isGroup) {
			return true
		}
	}
	return false
}

// saidBy returns the kind that some words say, and the words without those for it.
func saidBy(words []string, kinds []kind) (kind, []string) {
	k, rest := phraseIn(words, kinds)
	if k == nothing {
		if k = lastWord(words, kinds); k != nothing {
			rest = words[:len(words)-1]
		}
	}
	return k, rest
}

func firstOf(hints, kinds []kind) kind {
	for _, k := range hints {
		if k != nothing && slices.Contains(kinds, k) {
			return k
		}
	}
	return nothing
}

// phraseIn looks for the words for a kind, and returns the others.
func phraseIn(words []string, kinds []kind) (kind, []string) {
	for _, p := range phrases {
		if !slices.Contains(kinds, p.kind) {
			continue
		}
		for start := range words {
			before := words[:start]
			if start == 1 && (slices.Contains(sizes, words[0]) || slices.Contains(sometimes, words[0]) || slices.Contains(groupsOf[p.kind], words[0])) {
				before = nil
			}
			for phrase := range strings.SplitSeq(p.words, ",") {
				phrase := strings.Fields(phrase)
				if len(words)-start < len(phrase) || !slices.Equal(words[start:start+len(phrase)], phrase) {
					continue
				}
				after := words[start+len(phrase):]
				if len(before) == 0 || p.where == anywhere || p.where == atAnEnd && len(after) == 0 {
					// The padding of a container is no container
					if (p.kind == container || p.kind == breakpoint) && slices.ContainsFunc(after, func(word string) bool { return slices.Contains(inside, word) }) {
						continue
					}
					if len(before) == 0 {
						after = withoutAgain(p.kind, after, again[p.kind])
						if slices.Contains(sizes, phrase[0]) { // size/size-icon
							after = withoutAgain(p.kind, after, []string{"size"})
						}
					}
					return p.kind, slices.Concat(before, after)
				}
			}
		}
	}
	return nothing, words
}

// withoutAgain leaves out words that say the kind once more, if they are the first or the last ones.
func withoutAgain(k kind, words, phrases []string) []string {
	for _, phrase := range phrases {
		phrase := strings.Fields(phrase)
		n := len(words) - len(phrase)
		switch {
		case n < 0 || n == 0 && !slices.Contains(nameless, k):
		case slices.Equal(words[:len(phrase)], phrase):
			return words[len(phrase):]
		case slices.Equal(words[n:], phrase):
			return words[:n]
		}
	}
	return words
}

// lastWord finds the kind for names such as heading/h1/size, which begin with a word for text.
func lastWord(words []string, kinds []kind) kind {
	if len(words) < 2 || !slices.Contains([]string{"typography", "typo", "type", "text", "font", "heading", "headline", "title", "body"}, words[0]) {
		return nothing
	}
	of := map[string]kind{"size": text, "height": leading}[words[len(words)-1]]
	return firstOf([]kind{of}, kinds)
}

// ofFile finds the kind in the name of a file or its folder: spacing.json, or "Spacing/Mode 1.tokens.json"
// for a collection in Figma, whose own name isn't in the file.
func ofFile(file string, typ string) kind {
	kinds := ofType[strings.ToLower(typ)]
	parts := strings.Split(file, "/")
	slices.Reverse(parts)
	for _, part := range parts[:min(len(parts), 2)] {
		words := strings.Split(kebab(withoutEnd(path.Base(part))), "-")
		for i := range words {
			if k, _ := phraseIn(words[i:], kinds); k != nothing {
				return k
			}
		}
	}
	return nothing
}
