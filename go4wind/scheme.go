package go4wind

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/culori"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file finds what nobody can see on a dark page that doesn't tell the browser that it
// is dark:
//
//	<select class="bg-transparent dark:text-white">
//	<input type="date" class="dark:bg-gray-800 dark:text-white">
//
// Chrome and Edge draw the list of a <select> themselves. The text in it has the color of the
// <select>, and behind that is the background of the <select>, on white. So here the list has
// white text on white. And the icon in a date field is black. With color-scheme: dark in the
// CSS of the page the icon is white, and scroll bars and checkboxes are for a dark page as
// well. The list is on black then, but only since version 158 of both. In older ones its
// options need a background of their own.
//
// Firefox goes by the color of the text, and on a Mac and on phones the system draws the
// list. So whoever makes a page there sees nothing of this.

// drawnParts has the elements of the project of which the browser draws a part itself. It also has
// others for which it chooses a color, because what corrects a list can hide their text.
type drawnParts struct {
	all   []*drawnPart
	pages []*box          // the elements <body>
	names map[string]bool // the classes on all of these and around them
	seen  map[placed]bool
	inFiles
}

type drawnPart struct {
	*box
	kind      string // "select" or the type of a date field, or "" if only the text in it counts
	options   []*box // in a <select>, unless they come from elsewhere
	isGrouped bool   // in groups with a look of their own
}

var (
	typeRe = lazyregexp.New(`\stype=["'{]*([\w-]*)`)
	dateRe = lazyregexp.New(`^(?:date|datetime-local|month|week|time)$`)
	// textlessRe matches the types of fields without a text.
	textlessRe = lazyregexp.New(`^(?:checkbox|radio|hidden|range|color|file|image)$`)
	// alwaysOpenRe matches what a <select> has that shows its list in the page.
	alwaysOpenRe = lazyregexp.New(`[\s:](?:multiple|size)[\s=?/>]`)
	// fixedRe matches what a date field without an icon has in any case. Nobody can change it.
	fixedRe = lazyregexp.New(`(?i)\s(?:disabled|readonly)(?:\s*/?>|\s+[\w@:.-]+\??[\s=/>]|\s*=\s*["'](?:|true|disabled|readonly)["'])`)
	// unseenRe matches the classes of an element that nobody sees as it is, because a script
	// puts its own in place of it, or because a browser draws its list like the rest of the page.
	unseenRe = lazyregexp.New(`^(?:hidden|sr-only|appearance-\[base-select\])$`)
)

// kindOf returns "select" or the type of a date field, or "" for other elements and for a field that
// nobody can open. It reports whether there is a text in it.
func (b *box) kindOf() (kind string, hasText bool) {
	switch b.tag {
	case "select":
		if !alwaysOpenRe.MatchString(b.text) && !disabledRe.MatchString(b.text) {
			kind = b.tag
		}
	case "input":
		if m := typeRe.FindStringSubmatch(b.text); m != nil {
			is := strings.ToLower(m[1])
			if dateRe.MatchString(is) && !fixedRe.MatchString(b.text) {
				kind = is
			}
			return kind, !textlessRe.MatchString(is)
		}
	}
	return kind, true
}

// look notes those in a file or a page.
func (t *drawnParts) look(c *checker, d *doc) {
	if d.isApart || !hasAny(d.src, []string{"<select", "<input", "<textarea", "<body", "<html", "<dialog", "popover"}) {
		return
	}
	_, all := c.boxes(d)
	inDialog := 0 // up to where the last one goes
	for i, b := range all {
		if b.tag == "dialog" || b.hasAttr("popover") {
			inDialog = max(inDialog, b.inside)
		}
		kind, hasText := b.kindOf()
		p, isPage := &drawnPart{box: b, kind: kind}, b.tag == "body"
		switch b.tag {
		case "select", "textarea", "body":
		case "input":
			if !hasText {
				continue
			}
		case "html":
			if slices.ContainsFunc(all[i:], func(o *box) bool { return o.tag == "body" }) {
				continue
			}
			p.box, isPage = &box{doc: b.doc, start: b.start, tag: "body", around: b}, true
		default:
			if b.start > inDialog {
				continue
			}
		}
		if t.has(b) {
			t.drop(b)
		}
		if t.seen[b.placed()] {
			continue
		}
		t.seen[b.placed()] = true
		if isPage {
			t.pages = append(t.pages, p.box)
		} else if b.isBound || hasClass(b.classes, unseenRe) {
			continue
		}
		if b.tag == "select" {
			for _, o := range all[i+1:] {
				if o.start >= b.inside {
					break
				}
				if o.tag == "option" {
					p.options = append(p.options, o)
				}
				t.addNames(o)
				p.isGrouped = p.isGrouped || o.tag == "optgroup" && o.hasLook()
			}
		}
		t.all = append(t.all, p)
		for up := b; up != nil; up = up.around {
			t.addNames(up)
		}
		t.add(b)
	}
}

// addNames adds the classes of an element. Tailwind 3 leaves out those of the project's own
// that no page has.
func (t *drawnParts) addNames(b *box) {
	for _, words := range [][]classfind.Word{b.classes, b.perhaps} {
		for _, w := range words {
			t.names[w.Text] = true
		}
	}
}

// hasLook reports whether an element can look different from what is around it.
func (b *box) hasLook() bool {
	return b.isBound || len(b.classes)+len(b.perhaps) > 0 || b.hasAttr("style")
}

// ---- the colors in the stylesheet ----

const (
	plainTheme = iota // the one that a page always has
	darkTheme
	allThemes
)

const (
	textColor = "color"
	backColor = "background-color"
	backImage = "background-image"
)

// paint is a color that a rule gives an element.
type paint struct {
	prop, value string
	isDark      bool  // it is for the dark theme
	isInside    bool  // and only for what is in the element that says so, which is <html>
	isUnsure    bool  // it goes by something else as well, such as hover
	rank        int64 // of two the higher one wins
}

// palette has the colors that the stylesheet gives to elements with a class or a name.
type palette struct {
	paints    map[string][]paint // by ".class" or "select"
	variables [allThemes]map[string]string
	bySystem  bool   // the system can say that the theme is dark
	darkAt    string // the selector of a page in the dark theme
	lightAt   string
	count     int
}

// ruleAt is where a rule is in a stylesheet.
type ruleAt struct {
	selector         string
	isDark, isUnsure bool
	layer            int
}

func (p *palette) read(nodes []*tailwind4.TreeNode, in ruleAt) {
	for _, n := range nodes {
		now := in
		switch {
		case n.Type == "decl":
			p.add(n, in)
			continue
		case n.Type == "rule":
			now.selector = nested(in.selector, n.Selector)
		case n.Type != "atrule":
			continue
		case n.Name == "property":
			for _, d := range n.Nodes {
				if _, ok := p.variables[plainTheme][n.Params]; !ok && d.Prop == "initial-value" {
					p.variables[plainTheme][n.Params] = d.Value
				}
			}
			continue
		case n.Name == "layer":
			now.layer = 0
			if n.Params == "utilities" {
				now.layer = 1
			}
		case n.Name == "supports":
		case n.Name == "media" && strings.Contains(n.Params, "prefers-color-scheme: dark"):
			now.isDark = true
		case n.Name == "media" && !strings.Contains(n.Params, "print") && !strings.Contains(n.Params, "forced-colors"), n.Name == "container":
			now.isUnsure = true
		default:
			continue
		}
		p.read(n.Nodes, now)
	}
}

// themeMark matches what an element has in one theme: .dark, .theme-dark, [data-theme="dark"].
// It is .tw-dark with Tailwind 3 and the prefix of its documentation.
const themeMark = `(\.(?:is-|mode-|theme-|tw-)?(?:dark|light)(?:-?(?:mode|theme))?|\[[\w-]+[~|^$*]?=["']?(?:theme-)?(?:dark|light)["']?\])`

var (
	// aroundIsRe and startIsRe match what a selector has for one theme: ":where(.dark, .dark *)"
	// or ".dark " at its start.
	aroundIsRe = lazyregexp.New(`:(?:is|where)\(\s*(?:html|body|:root)?` + themeMark + `(?:[\s,][^()]*)?\)`)
	startIsRe  = lazyregexp.New(`^(?:html|body|:root)?` + themeMark + `(?:\s+|$)`)
	pageRe     = lazyregexp.New(`^(?:(?::root|:host|html)(?::not\([^()]*\))?)?$`)
	isTagRe    = lazyregexp.New(`^[a-z]+$`)
	// partOfRe matches a selector for some fields or options.
	partOfRe = lazyregexp.New(`(?:^|[\s>+~(,])(select|option|input|textarea)\b[^\s>+~]*$`)
	// ofTypeRe matches one for the fields of a type, such as those of the forms plugin, and
	// "input:where([type='button'])" in the base styles of Tailwind 3.
	ofTypeRe = lazyregexp.New(`^(?:input)?(?::where\()?\[type=["']?([\w-]+)["']?\]\)?$`)
)

// add notes a declaration.
func (p *palette) add(d *tailwind4.TreeNode, in ruleAt) {
	prop := d.Prop
	if prop == "background" {
		prop = backColor
	}
	isVariable := strings.HasPrefix(prop, "--")
	isOpacity := isVariable && strings.HasSuffix(prop, "-opacity") // of bg-opacity-50 next to bg-white
	if !isVariable && prop != textColor && prop != backColor && prop != backImage {
		return
	}
	p.count++
	for _, one := range splitOutside(in.selector, ",") {
		rank := int64(in.layer)<<50 + int64(specificity(one))<<32 + int64(p.count)
		if d.Important {
			rank += 1 << 60
		}
		one, mark, isInside := strip(strings.TrimSpace(one))
		isLight := strings.Contains(mark, "light")
		isDark := in.isDark || mark != "" && !isLight
		switch {
		case isLight:
			p.lightAt = mark
		case mark != "":
			p.darkAt = mark
		case isDark:
			p.bySystem = true
		}
		name, isAlone := one, true
		switch {
		case pageRe.MatchString(one):
			name = "html"
			if isVariable && !in.isUnsure && !isLight {
				theme := plainTheme
				if isDark {
					theme = darkTheme
				}
				p.variables[theme][prop] = d.Value
			}
		case isTagRe.MatchString(one):
		case ofTypeRe.MatchString(one):
			name = "type=" + ofTypeRe.FindStringSubmatch(one)[1]
		default:
			var class string
			class, isAlone = ownClass(one)
			name = "." + class
			if class == "" {
				m := partOfRe.FindStringSubmatch(one)
				if m == nil || strings.Contains(one, "[multiple") || strings.Contains(one, "[size") {
					continue
				}
				name = m[1]
			}
		}
		if isVariable && !isOpacity {
			continue
		}
		p.paints[name] = append(p.paints[name], paint{prop, d.Value, isDark, isInside, in.isUnsure || isLight || !isAlone, rank})
	}
}

// specificity returns how much a selector counts next to others. First come the classes in it, and
// then the names.
func specificity(selector string) (sum int) {
	for i := 0; i < len(selector); {
		if name := nameRe.FindString(selector[i:]); name != "" {
			sum++
			i += len(name)
			continue
		}
		c := selector[i]
		i++
		switch c {
		case '.', '#':
			sum += 100
			i += len(nameRe.FindString(selector[i:]))
		case '[':
			sum += 100
			i = closing(selector, i-1, true) + 1
		case ':':
			name, more := nameRe.FindString(selector[i:]), 100
			if i += len(name); i < len(selector) && selector[i] == '(' {
				end := closing(selector, i, true)
				if slices.Contains([]string{"is", "not", "has", "where"}, name) {
					more = 0
					for _, one := range splitOutside(selector[i+1:end], ",") {
						if name != "where" {
							more = max(more, specificity(one))
						}
					}
				}
				i = end + 1
			}
			sum += more
		}
	}
	return sum
}

// strip takes out what a selector has for one theme. isInside is true if the rule is only for
// what is in an element with this mark.
func strip(one string) (rest, mark string, isInside bool) {
	const is = ":is("
	if strings.HasPrefix(one, is) && closing(one, len(is)-1, true) == len(one)-1 { // Tailwind 3 writes it around the rest
		one = one[len(is) : len(one)-1]
	}
	if m := aroundIsRe.FindStringSubmatchIndex(one); m != nil {
		isInside = !strings.Contains(one[m[0]:m[1]], ",")
		one, mark = one[:m[0]]+one[m[1]:], one[m[2]:m[3]]
	}
	if m := startIsRe.FindStringSubmatchIndex(one); m != nil {
		one, mark = one[m[1]:], one[m[2]:m[3]]
		isInside = one != ""
	}
	return one, mark, isInside
}

// values returns what an element can have for a property in a theme. The first one is what
// it has if nothing else plays a part, or "".
func (p *palette) values(b *box, prop string, theme int) []string {
	all, best := []string{""}, int64(-1)
	see := func(name string, isSure bool) {
		for _, one := range p.paints[name] {
			switch {
			case one.prop != prop || one.isDark && theme != darkTheme || one.isInside && b.tag == "html":
			case one.isUnsure || !isSure:
				all = append(all, one.value)
			case one.rank > best:
				best, all[0] = one.rank, one.value
			}
		}
	}
	see(b.tag, true)
	if b.tag == "input" {
		if m := typeRe.FindStringSubmatch(b.text); m != nil {
			see("type="+m[1], true)
		}
	}
	for _, w := range b.classes {
		see("."+w.Text, true)
	}
	for _, w := range b.perhaps {
		see("."+w.Text, false)
	}
	return all
}

// colors returns the colors that values of an element stand for, or nil if one isn't known.
func (p *palette) colors(b *box, values []string, theme int) (all []shade) {
	isKnown := true
	v := intellisense.Values{Variable: func(name string) (value string, ok bool) {
		if strings.HasSuffix(name, "-opacity") {
			all := p.values(b, name, theme)
			for i, value := range all {
				all[i] = cmp.Or(value, "1")
			}
			if all = slices.Compact(all); len(all) > 1 {
				isKnown = false
			}
			return all[0], true
		}
		if value, ok = p.variables[theme][name]; !ok {
			value, ok = p.variables[plainTheme][name]
		}
		return value, ok
	}}
	for _, value := range values {
		value = strings.ToLower(v.Inlined(value))
		if !isKnown {
			return nil
		}
		share := 1.0
		if m := fadedRe.FindStringSubmatch(value); m != nil {
			value = m[1]
			share, _ = strconv.ParseFloat(m[2], 64)
			share /= 100
		}
		c, ok := culori.Parse(value)
		switch {
		case value == "" || value == "transparent":
			c, share = black, 0
		case !ok:
			return nil
		}
		if c.HasAlpha {
			share *= c.Alpha
		}
		c.Alpha, c.HasAlpha = share, true
		all = append(all, shade{c, c})
	}
	return all
}

// fadedRe matches a color such as that of bg-white/10.
var fadedRe = lazyregexp.New(`^color-mix\(in [^,]+,\s*(.*?)\s*([\d.]+)%,\s*transparent\)$`)

// ---- what can be seen ----

// shade is a color as it is now, and once the browser knows that the page is dark. Only those
// that the browser chooses differ.
type shade struct{ now, told culori.Color }

func gray(share float64) culori.Color {
	return culori.Color{Space: "rgb", Ch: culori.Channels{share, share, share}}
}

var (
	white = gray(1)
	black = gray(0)
	// canvas is what CSS calls the background of a page that has none, here of a dark one.
	canvas = gray(18. / 255)
	// gray800 is what a message has for the options of one list, #1f2937.
	gray800 = culori.Color{Space: "rgb", Ch: culori.Channels{31. / 255, 41. / 255, 55. / 255}}

	paper = shade{white, canvas} // a page, a <dialog> or a list without a background
	ink   = shade{black, white}  // text without a color, and the icon in a date field
	// These two are a <select> and a text field without a background. Tailwind 3 has no base
	// styles for that.
	plainSelect = shade{gray(239. / 255), gray(107. / 255)}
	plainField  = shade{white, gray(59. / 255)}
)

// on returns the color that one has on top of another.
func (s shade) on(under shade) shade {
	return shade{over(s.now, under.now), over(s.told, under.told)}
}

func over(top, under culori.Color) culori.Color {
	r, g, b, alpha := top.Clamped()
	r0, g0, b0, _ := under.Clamped()
	mix := func(a, b float64) float64 { return float64(a*alpha) + float64(b*(1-alpha)) }
	return culori.Color{Space: "rgb", Ch: culori.Channels{mix(r, r0), mix(g, g0), mix(b, b0)}}
}

// contrast returns that of a color and what is behind it.
func contrast(c, back culori.Color) float64 {
	return culori.Contrast(over(c, back).Luminance(), back.Luminance())
}

// The guidelines for the web want a contrast of 4.5 for a text, and of 3 for a large one and
// for an icon. With less than 2 nobody can read a text.
const (
	tooFaint = 2
	legible  = 3
)

// areLight reports whether nobody can read a text in one of these colors on white.
func areLight(texts []shade) bool {
	return len(texts) > 0 && !slices.ContainsFunc(texts, func(c shade) bool { return c.now.Alpha == 0 && c.now.HasAlpha || contrast(c.now, white) >= tooFaint })
}

// fill returns what a browser fills an element with that has no background.
func (b *box) fill() (with shade, ok bool) {
	switch {
	case b.tag == "select":
		return plainSelect, true
	case b.tag == "input" || b.tag == "textarea":
		return plainField, true
	case b.tag == "dialog" || b.hasAttr("popover"):
		return paper, true
	}
	return shade{}, false
}

// textIn returns the colors that the text in an element can have, or nil if it can be another
// one. The first is what it has if nothing else plays a part. onPage are those of the page.
func (p *palette) textIn(b *box, theme int, onPage []shade) []shade {
	var others []shade
	for up := b; up != nil; up = up.around {
		if up.isBound && paintedRe.MatchString(up.text) {
			return nil
		}
		values := p.values(up, textColor, theme)
		isOwn := !slices.Contains([]string{"", "inherit", "unset", "currentcolor"}, strings.ToLower(values[0]))
		startsAnew := up.tag == "html"
		if _, ok := up.fill(); ok && values[0] == "" { // for these a browser does not go by what is around them
			startsAnew = true
		}
		if !isOwn {
			values = values[1:]
		}
		some := p.colors(up, values, theme)
		switch {
		case len(some) != len(values):
			return nil
		case isOwn:
			return append(some, others...)
		case startsAnew:
			return slices.Concat([]shade{ink}, some, others)
		}
		others = append(others, some...)
	}
	if onPage == nil {
		return nil
	}
	return append(slices.Clone(onPage), others...)
}

// paintedRe matches the utilities for the color of a text.
var paintedRe = lazyregexp.New(`\btext-(?:\w+-\d|white|black|[\[(]|[\w-]*(?:foreground|primary|secondary|base-))`)

// textOn returns the colors of the text on the pages, or nil if one can be another one.
func (p *palette) textOn(pages []*box, theme int) (all []shade) {
	atLeast := p.textIn(&box{tag: "html"}, theme, nil)
	if len(pages) == 0 {
		pages = []*box{{tag: "body"}}
		if len(atLeast) > 0 && atLeast[0] == ink {
			atLeast = nil // the page can have a class for it
		}
	}
	for _, page := range pages {
		some := p.textIn(page, theme, atLeast)
		if some == nil {
			return nil
		}
		all = append(all, some...)
	}
	return all
}

// behind returns the color that an element is on, as far as that is known.
func (p *palette) behind(b *box, theme int) (on shade, isKnown bool) {
	var layers []shade
	for up := b.around; ; up = up.around {
		if up == nil {
			if b.tag != "body" {
				return paper, false
			}
			up = &box{tag: "html"}
		}
		b = up
		image, values := p.values(up, backImage, theme), p.values(up, backColor, theme)
		colors := p.colors(up, values, theme)
		if len(image)+len(values) > 2 || image[0] != "" && image[0] != "none" || len(colors) != 1 || up.hasAttr("style") || up.isBound || hasClass(up.classes, placedRe) {
			return paper, false
		}
		if with, ok := up.fill(); ok && values[0] == "" {
			colors[0] = with
		}
		if layers = append(layers, colors[0]); colors[0].isOpaque() || up.tag == "html" {
			break
		}
	}
	on = paper
	for _, layer := range slices.Backward(layers) {
		on = layer.on(on)
	}
	return on, true
}

func (s shade) isOpaque() bool { return !s.now.HasAlpha || s.now.Alpha == 1 }

// placedRe matches the classes of an element that can be on top of others than those around it.
var placedRe = lazyregexp.New(`^(?:[\w-]+:)*(?:absolute|fixed)$`)

// judgement is what can be seen of an element in a theme.
type judgement struct {
	isUnseen   bool // nobody can see its list or its icon, although one can read the field and the browser could do better
	needsBack  bool // for that its options need a background in older browsers
	hides      bool // what corrects a whole page hides something here
	hidesLight bool // and so does what this does where the page is light
}

// see looks at an element in a theme. onPage are the colors of the text on the pages.
func (p *palette) see(b *drawnPart, theme int, onPage []shade) (s judgement) {
	own := p.values(b.box, backColor, theme)
	backs, texts := p.colors(b.box, own, theme), p.textIn(b.box, theme, onPage)
	if with, ok := b.fill(); ok && own[0] == "" && len(backs) > 0 {
		backs[0] = with
	}
	page, isKnown := p.behind(b.box, theme)
	s.isUnseen = b.kind != "" && len(backs) > 0
	canRead := len(texts) == 0 // the field itself, on the background that the project gives it, or nobody knows
	for _, back := range backs {
		on, isSure := back.on(page), isKnown || back.isOpaque()
		for _, text := range texts {
			can := contrast(text.now, on.now) >= tooFaint
			canRead = canRead || can || !back.isOpaque() || back.now != back.told
			s.hides = s.hides || isSure && can && contrast(text.told, on.told) < tooFaint
		}
		if b.kind != "" && b.kind != "select" {
			isSeen := contrast(ink.now, on.now) >= legible
			s.isUnseen = s.isUnseen && !isSeen
			// The browser can hear it from the page or from the field alone
			s.hides = s.hides || isSure && isSeen && min(contrast(ink.told, on.told), contrast(ink.told, on.now)) < legible
		}
	}
	if b.kind != "select" {
		s.isUnseen = s.isUnseen && canRead
		return s
	}
	s.isUnseen = false
	options := b.options
	if len(options) == 0 {
		options = []*box{{tag: "option", around: b.box}}
	}
	isFine := true
	for _, o := range options {
		if o.isBound || o.hasAttr("style") {
			continue
		}
		mine, fronts := p.textIn(o, theme, onPage), p.colors(o, p.values(o, backColor, theme), theme)
		isSeen := len(mine)*len(fronts)*len(backs) == 0 // or nobody knows
		for _, text := range mine {
			isFine = isFine && contrast(text.now, gray800) >= legible
			s.hides = s.hides || contrast(text.told, canvas) < tooFaint
			s.hidesLight = s.hidesLight || contrast(text.now, white) < tooFaint
			for _, front := range fronts {
				for _, back := range backs {
					on := front.on(back.on(paper))
					isSeen = isSeen || contrast(text.now, on.now) >= tooFaint
					// In older browsers the list stays on white, also if the browser knows that the page is dark
					inOlder := front.on(back.on(shade{white, white}))
					s.needsBack = s.needsBack || min(contrast(text.told, on.told), contrast(text.told, inOlder.told)) < tooFaint
				}
			}
		}
		s.isUnseen = s.isUnseen || !isSeen
		// With a background of its own, somebody has chosen what it looks like
		isFine = isFine && (isSeen || !slices.ContainsFunc(fronts, func(front shade) bool { return front.now.Alpha > 0 }))
	}
	s.needsBack = s.needsBack || s.isUnseen
	s.isUnseen = s.isUnseen && isFine && canRead
	return s
}

var (
	optionRe = lazyregexp.New(`option|\*:|picker-indicator`)
	paintsRe = lazyregexp.New(`(?i)color|background`)
)

// canDiffer reports whether an element isn't in a page with Tailwind, or whether something
// else can give it or its options a color.
func (b *drawnPart) canDiffer(c *checker, css string) bool {
	isElsewhere := func(w classfind.Word) bool {
		return !c.Has(w.Text) && c.Exists(w.Text) && !strings.Contains(css, "."+w.Text)
	}
	isStyled := false
	for up := b.box; up != nil; up = up.around {
		if hasClass(up.classes, optionRe) {
			return true
		}
		isStyled = isStyled || slices.ContainsFunc(up.classes, func(w classfind.Word) bool { return c.Has(w.Text) })
	}
	return b.isGrouped || !isStyled || hasStyle(b.text, paintsRe) || slices.ContainsFunc(b.classes, isElsewhere) ||
		slices.ContainsFunc(b.options, func(o *box) bool { return slices.ContainsFunc(o.classes, isElsewhere) })
}

// ---- what the rest of the project says ----

// clue is an expression that is looked for in all files of a project. By itself that can take as long
// as all the rest of the check, since a match can begin with one of many letters. So first comes a
// look for the parts. Every match has one of them, and most files have none.
type clue struct {
	re    *lazyregexp.Regexp
	parts []string
}

func (k clue) isIn(text string) bool { return hasAny(text, k.parts) && k.re.MatchString(text) }

func hasAny(text string, parts []string) bool {
	return slices.ContainsFunc(parts, func(part string) bool { return strings.Contains(text, part) })
}

var (
	// tellsScheme finds what tells the browser that a page is dark, or can be: in CSS, in a
	// script, in a class or in a meta element. The libraries do it by themselves. With base-select
	// a list looks like the rest of the page.
	tellsScheme = clue{lazyregexp.New(`(?:^|[^-])\bcolor-scheme|[cC]olorScheme\b|\bscheme-(?:dark|light|only|normal)|\bbase-select\b|\bdaisyui\b|` +
		`Provider\b[^;]*\bfrom\s*["'](?:@[\w-]+/)?[\w-]*-themes?["'/]|` +
		`["'](?:(?:mode-watcher|[\w-]+-themes|tanstack-theme-kit|fumadocs-ui|nextra|@kobalte/core/color-mode|@radix-ui/themes|@astrojs/starlight)["'/]|@chakra-ui/|@mantine/)`),
		[]string{"scheme", "Scheme", "base-select", "daisyui", "-theme", "mode-watcher", "fumadocs-ui", "nextra", "@kobalte/", "@radix-ui/", "@astrojs/", "@chakra-ui/", "@mantine/"}}
	// replacesParts finds the scripts that put a list or a calendar of their own in place of the
	// browser's, in a text in small letters.
	replacesParts = clue{lazyregexp.New(`\b(?:flatpickr|pikaday|tom-?select|select2|choices\.js|slim-?select|selectize|nice-select|bootstrap-select)\b`),
		[]string{"flatpickr", "pikaday", "select2", "choices.js", "selectize", "tom-select", "tomselect", "slim-select", "slimselect", "nice-select", "bootstrap-select"}}
	// choosesDark finds what chooses the dark theme.
	choosesDark = clue{lazyregexp.New("[\"'`](?:tw-)?dark[\"'`]|<(?:html|body)\\b[^<>]*[\\s\"'{](?:tw-)?dark(?:[\\s\"']|:\\s)|\\buse(?:Dark|ColorMode)\\(|\\.dark\\s+(?:to|on)\\b|\\bclassList\\.\\w+\\(\\s*\\w*[tT]heme"),
		[]string{`dark"`, "dark'", "dark`", "<html", "<body", "useDark", "useColorMode", ".dark", "classList."}}
	// partRuleRe matches the rules for lists and icons in a stylesheet.
	partRuleRe = lazyregexp.New(`(?:(?:^|[\s,>+~}])(?:select|option|optgroup)\b|picker-indicator)[^{};]*\{([^{}]*)`)
	paintRe    = lazyregexp.New(`(?:^|[;\s])(?:color|background(?:-color)?|filter|opacity|display)\s*:\s*([\w#(-]+)|@apply[^;]*[\s:!](?:bg-|text-|invert|opacity-|hidden)`)
)

// mentions reports whether something is in a text outside of its comments.
func mentions(text string, isSheet bool, k clue) bool {
	if !k.isIn(text) {
		return false
	}
	if isSheet {
		return k.isIn(cssCommentRe.ReplaceAllString(text, ""))
	}
	return k.isIn(classfind.WithoutComments(text))
}

// paintsParts reports whether a stylesheet gives lists a color, or date fields another icon.
func paintsParts(css string) bool {
	for _, rule := range partRuleRe.FindAllStringSubmatch(cssCommentRe.ReplaceAllString(css, ""), -1) {
		for _, m := range paintRe.FindAllStringSubmatch(rule[1], -1) {
			if !slices.Contains([]string{"inherit", "transparent", "none"}, m[1]) {
				return true
			}
		}
	}
	return false
}

// schemeSaid is what a project says outside of the elements that a browser draws.
type schemeSaid struct {
	is        bool // something tells the browser that a page is dark, or can change what it draws
	hasSwitch bool // something chooses the dark theme
	hasLooks  bool // there are options with a look of their own that no <select> is around
}

// saysScheme looks for that in all files of the project.
func (c *checker) saysScheme() (*schemeSaid, error) {
	if c.missing.scheme != nil {
		return c.missing.scheme, nil
	}
	said, seen := &schemeSaid{}, map[string]bool{}
	see := func(file string) {
		isSheet := filekind.IsStylesheet(file)
		if said.is || seen[file] || !isSheet && !filekind.IsCode(file) {
			return
		}
		seen[file] = true
		read, err := os.ReadFile(file)
		text := string(read)
		switch {
		case err != nil || !isSheet && filekind.HasLongLine(read) || isSheet && hasUtilities(text): // or a script of others
		case mentions(text, isSheet, tellsScheme) || !isSheet && mentions(strings.ToLower(text), isSheet, replacesParts):
			said.is = true
		case isSheet:
			said.is = !c.missing.inputs[realSlashPath(file)] && paintsParts(text)
		default:
			said.hasSwitch = said.hasSwitch || choosesDark.isIn(text)
			for _, m := range styleRe.FindAllStringSubmatch(text, -1) {
				said.is = said.is || paintsParts(m[1])
			}
			if !said.hasLooks && strings.Contains(text, "<opt") {
				d := &doc{file: file, src: classfind.WithoutComments(text)}
				said.hasLooks = slices.ContainsFunc(boxes(d, d.src), func(b *box) bool {
					if b.tag != "option" && b.tag != "optgroup" || !b.hasLook() {
						return false
					}
					for b != nil && b.tag != "select" {
						b = b.around
					}
					return b == nil
				})
			}
		}
	}
	err := c.missing.o.walk(func(file string, _ bool) { see(file) })
	for _, file := range c.missing.scanned { // which can be in the folder of another package
		see(file)
	}
	if err == nil {
		c.missing.scheme = said
	}
	return said, err
}

// ---- problems ----

// noScheme is what a problem has in place of a class.
const noScheme = "color-scheme"

// problems returns the problems in each file.
func (t *drawnParts) problems(c *checker) (findings, error) {
	t.all = slices.DeleteFunc(t.all, func(b *drawnPart) bool { return t.isOut(b.box) })
	t.pages = slices.DeleteFunc(t.pages, t.isOut)
	if !slices.ContainsFunc(t.all, func(b *drawnPart) bool { return b.kind != "" }) || c.isIgnored(noScheme) || mentions(c.sheet, true, tellsScheme) {
		return nil, nil // the sheet has the CSS of plugins and packages too
	}
	css, err := c.whole(slices.Sorted(maps.Keys(t.names)))
	if err != nil {
		return nil, err
	}
	nodes, err := nodesOf(css)
	if err != nil {
		return nil, nil // it is written in another language, such as Sass
	}
	p := &palette{paints: map[string][]paint{}, variables: [allThemes]map[string]string{{}, {}}}
	p.read(nodes, ruleAt{layer: 2})

	var unseen [allThemes][]*drawnPart
	var isDark, canHide, needBack [allThemes]bool // the page, what the line for it does to others, and what else that needs
	hidesLight := false
	hides, seen := map[spot]bool{}, map[spot]bool{}
	for _, theme := range []int{darkTheme, plainTheme} { // what is in the plain one is in both
		onPage := p.textOn(t.pages, theme)
		isDark[theme] = areLight(onPage) || theme == darkTheme && onPage == nil
		for _, b := range t.all {
			s, at := p.see(b, theme, onPage), b.spot(b.start)
			hides[at] = hides[at] || s.hides || b.kind != "" && hasClass(b.classes, optionRe)
			canHide[theme] = canHide[theme] || hides[at]
			needBack[theme] = needBack[theme] || s.needsBack
			hidesLight = hidesLight || s.hidesLight && theme == plainTheme
			if s.isUnseen {
				unseen[theme] = append(unseen[theme], b)
			}
		}
		unseen[theme] = slices.DeleteFunc(unseen[theme], func(b *drawnPart) bool { return hides[b.spot(b.start)] || b.canDiffer(c, css) })
	}
	if slices.ContainsFunc(t.pages, p.startsDark) { // then the other theme may be one that nobody ever sees
		unseen[plainTheme] = slices.DeleteFunc(unseen[plainTheme], func(b *drawnPart) bool { return !slices.Contains(unseen[darkTheme], b) })
	}
	for theme, some := range unseen { // one can be in several pages, and in both themes
		unseen[theme] = slices.DeleteFunc(some, func(b *drawnPart) bool {
			at := b.spot(b.start)
			was := seen[at]
			seen[at] = true
			return was
		})
	}
	if len(unseen[plainTheme])+len(unseen[darkTheme]) == 0 {
		return nil, nil
	}
	said, err := c.saysScheme()
	if err != nil || said.is {
		return nil, err
	}
	hasDark := p.bySystem || said.hasSwitch
	if !hasDark {
		unseen[darkTheme] = nil // nobody sees that
	}
	if said.hasLooks { // which can be those of any list that has none itself
		isOther := func(b *drawnPart) bool { return b.tag == "select" && len(b.options) == 0 }
		for theme, some := range unseen {
			canHide[theme] = canHide[theme] || slices.ContainsFunc(t.all, isOther)
			unseen[theme] = slices.DeleteFunc(some, isOther)
		}
	}
	if hasDark { // a line for the plain theme is for the dark one too
		canHide[plainTheme] = canHide[plainTheme] || canHide[darkTheme]
		needBack[plainTheme] = needBack[plainTheme] || needBack[darkTheme]
	}
	if p.darkAt == "" { // and one for a dark system is also for a light one
		canHide[darkTheme] = canHide[darkTheme] || hidesLight
	}
	all := findings{}
	report := func(b *drawnPart, theme int, why string) {
		message := "the list of this <select> has light text on white in Chrome and Edge on Windows and Linux"
		if b.tag == "input" {
			message = "the icon of this <input type=" + b.kind + "> is black on a dark background in Chrome and Edge"
		}
		if theme == darkTheme {
			message = "in the dark theme " + message
		}
		all.add(c, b.doc, b.start, Problem{Class: noScheme, Message: message + ", because " + why})
	}
	for theme, some := range unseen {
		if len(some) > 0 && isDark[theme] && !canHide[theme] {
			// One line corrects all of them, so they are one problem
			if theme == plainTheme {
				some = append(some, unseen[darkTheme]...)
			}
			why := "nothing tells the browser that the page is dark; add " + p.line(theme, needBack[theme]) + " " + c.stylesheet()
			if n := len(some) - 1; n == 1 {
				why += ", which corrects another field too"
			} else if n > 1 {
				why += fmt.Sprintf(", which corrects %d more fields too", n)
			}
			if report(some[0], theme, why); theme == plainTheme {
				break
			}
			continue
		}
		for _, b := range some {
			report(b, theme, p.onField(c, b, theme))
		}
	}
	return all, nil
}

// startsDark reports whether a page has the dark theme as it is written, as <html class="dark"> does.
func (p *palette) startsDark(page *box) bool {
	name, isClass := strings.CutPrefix(p.darkAt, ".")
	for up := page; up != nil && p.darkAt != ""; up = up.around {
		if isClass && slices.ContainsFunc(up.classes, func(w classfind.Word) bool { return w.Text == name }) || !isClass && strings.Contains(unquoted(up.text), unquoted(p.darkAt[1:len(p.darkAt)-1])) {
			return true
		}
	}
	return false
}

func unquoted(text string) string { return strings.NewReplacer(`"`, "", "'", "").Replace(text) }

// line returns what is missing in the stylesheet, and "to" or "in".
func (p *palette) line(theme int, needsBack bool) string {
	// The second part is for the options, and for the names of groups. It leaves out their color,
	// because with one an option that is disabled looks like any other.
	page, scheme, back := ":root", "dark", "select * { background-color: canvas; }"
	switch {
	case theme == plainTheme && p.lightAt == "":
	case theme == darkTheme && p.darkAt == "":
		scheme = "light dark"
	case theme == darkTheme && !p.bySystem:
		page = unquoted(p.darkAt)
	case needsBack:
		return `"color-scheme: dark" and "` + back + `" to the dark theme in`
	default:
		return `"color-scheme: dark" to the dark theme in`
	}
	line := page + " { color-scheme: " + scheme + "; }"
	if needsBack {
		line += " " + page + " " + back
	}
	return strconv.Quote(line) + " to"
}

// stylesheet names the one with Tailwind.
func (c *checker) stylesheet() string {
	if name := c.missing.o.Input; name != "" {
		return display(name)
	}
	return "your stylesheet"
}

// onField returns why nobody sees something in a single element, and the class that corrects it.
// There is none if dark: goes by the system and the theme by what the page has.
func (p *palette) onField(c *checker, b *drawnPart, theme int) string {
	why, name := "the browser draws it for a light page; give it ", "[color-scheme:dark]"
	if c.missing.version == 4 {
		name = "scheme-dark"
	}
	if b.tag == "select" {
		why, name = "its options have no dark background; give it ", c.Full("bg-gray-800")
		if !c.Exists(name) {
			name = c.Full("bg-[#1f2937]")
		}
		name = "*" + c.separator + strings.TrimPrefix(name, c.lead())
	}
	if theme == darkTheme {
		name = "dark" + c.separator + name
	}
	name = c.lead() + name
	if theme == darkTheme && !p.bySystem {
		if css, err := c.buildOnly([]string{name}); err == nil && strings.Contains(css, "prefers-color-scheme") {
			if b.tag == "select" {
				return "its options have no dark background; give them one in the dark theme"
			}
			return why + `"color-scheme: dark" in the dark theme`
		}
	}
	return why + "the class " + strconv.Quote(name)
}
