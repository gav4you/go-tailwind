package go4wind

import (
	"cmp"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file finds elements with sticky that never stick, because of something around them:
//
//	<div class="overflow-hidden rounded-lg">
//	  <header class="sticky top-0">{ title }</header>
//
// An element sticks inside the nearest one around it that can scroll. For a browser this
// <div> is one, because of overflow-hidden. But nobody can scroll there, and it is as high
// as all that is in it. So the header leaves the screen together with the rest, which only
// shows once the page is longer than the screen.

// sticks has the elements of the project that are to stick.
type sticks struct {
	all   []*sticker
	names map[string]bool // the classes on them and around them
	seen  map[placed]bool
	inFiles
}

// sticker is an element that is to stick.
type sticker struct {
	*box
	class  string // sticky or the like
	lists  []*box // what can scroll next to it, or next to something around it
	others []*box // the same element in other places of a page
}

var (
	// sideRe matches the classes that say where an element sticks, without their variants.
	sideRe = lazyregexp.New(`^[-!]*\[?(?:top|bottom|left|right|start|end|inset)\b`)
	// sideStyleRe matches a style attribute that can say it.
	sideStyleRe = lazyregexp.New(`(?i)(?:^|[^-\w])(?:top|bottom|left|right|inset[-\w]*)\b["'` + "`" + `]?\s*:`)
	// scrollerRe matches those with which others stick inside an element.
	scrollerRe = lazyregexp.New(`\boverflow\S*(?:hidden|auto|scroll)`)
)

func hasClass(all []classfind.Word, re *lazyregexp.Regexp) bool {
	return slices.ContainsFunc(all, func(w classfind.Word) bool { return re.MatchString(w.Text) })
}

// look notes the elements in a file or a page.
func (t *sticks) look(c *checker, d *doc) {
	if filepath.Ext(d.file) == ".go" || !strings.Contains(d.src, "sticky") || d.isApart {
		return
	}
	_, all := c.boxes(d)
	var lists []*box
	places := map[spot][]*box{}
	for _, b := range all {
		if hasClass(b.classes, scrollerRe) {
			lists = append(lists, b)
		}
		if d.page != nil && strings.Contains(b.text, "sticky") {
			at := b.spot(b.start)
			places[at] = append(places[at], b)
		}
	}
	for _, b := range all {
		if t.has(b) && !b.isUnsure {
			t.drop(b)
		}
		i := slices.IndexFunc(b.classes, func(w classfind.Word) bool {
			return strings.Contains(w.Text, "sticky") && c.Has(w.Text) && !c.isIgnored(w.Text)
		})
		if i < 0 || b.isUnsure || t.seen[b.placed()] {
			continue
		}
		t.seen[b.placed()] = true
		if c.hasSide(b) && !b.isInScroller() {
			continue // as most of them
		}
		s := &sticker{box: b, class: b.classes[i].Text}
		var around []*box
		for up := b; up != nil && !up.isUnsure; up = up.around {
			c.addNames(t.names, up)
			around = append(around, up)
		}
		for _, o := range lists {
			if slices.Contains(around, o.around) && !slices.Contains(around, o) {
				c.addNames(t.names, o)
				s.lists = append(s.lists, o)
			}
		}
		for _, o := range places[b.spot(b.start)] {
			if o != b {
				s.others = append(s.others, o)
			}
		}
		t.all = append(t.all, s)
		t.add(b)
	}
}

// hasSide reports whether a class can say where an element sticks.
func (c *checker) hasSide(b *box) bool {
	isSide := func(w classfind.Word) bool {
		parts := splitOutside(w.Text, ":")
		return sideRe.MatchString(strings.Replace(parts[len(parts)-1], c.Full(""), "", 1))
	}
	return slices.ContainsFunc(b.classes, isSide) || slices.ContainsFunc(b.perhaps, isSide)
}

// isInScroller reports whether a class around an element can keep it from sticking.
func (b *box) isInScroller() bool {
	for up := b.around; up != nil && !up.isUnsure; up = up.around {
		if hasClass(up.classes, scrollerRe) {
			return true
		}
	}
	return false
}

// ---- what keeps it from sticking ----

// sticking is about whether an element sticks, and inside of what.
var sticking = topic{
	props: setOf(`display position float top bottom left right inset inset-block inset-block-start inset-block-end
		inset-inline inset-inline-start inset-inline-end height max-height block-size max-block-size aspect-ratio
		overflow overflow-x overflow-y overflow-inline overflow-block min-width min-height min-block-size
		flex flex-grow flex-shrink flex-basis flex-flow flex-direction flex-wrap align-items align-self place-items place-self
		grid grid-template grid-template-rows grid-auto-rows
		columns column-count container container-type contain writing-mode zoom`),
	matters: func(s setting, _ compound) bool {
		if strings.HasPrefix(s.value, "-moz-") {
			return false // the same follows for the other browsers
		}
		switch s.prop {
		case "position":
			return s.value != "relative" && s.value != "static"
		case "display":
			return s.value != "none" && s.value != "list-item"
		case "height", "max-height", "block-size", "max-block-size":
			return widthKind(s.value) != widthAuto
		}
		return !strings.HasPrefix(s.prop, "min-")
	},
	applied: func(text string) []setting {
		if stickyApplyRe.MatchString(text) {
			return []setting{{prop: "overflow", value: "auto"}}
		}
		return nil
	},
	inStyle: lazyregexp.New(`(?i)height|block-size|aspect|top|bottom|align|place`),
}

// stickyApplyRe matches the utilities that can change that.
var stickyApplyRe = lazyregexp.New(`[\s:!](?:block|contents|flow-root|absolute|fixed|sticky|(?:inline|flex|grid|table|h|max-h|size|aspect|basis|shrink|grow|overflow|items|self|place|auto-rows|columns|line-clamp|top|bottom|left|right|start|end|inset)(?:-[^\s;]*)?)(?:[\s!]|$)`)

// hold is what keeps an element from sticking: one around it that counts as something that
// scrolls, but never does.
type hold struct {
	*box
	by        string // the class that makes it one
	canScroll bool   // it would scroll if it had a height
	limit     string // the class that says that it has none, if there is one
}

// holds returns what keeps an element from sticking on a screen of this width, from the
// inside outwards. isNone is true if there is no such element, or if it isn't to stick.
func (l *layout) holds(b *box, width float64) (all []hold, isNone bool) {
	chain, isHidden := l.chain(b, width)
	if isHidden || len(chain) == 0 || chain[0].box != b || chain[0].shape != nil && !chain[0].is("position", "sticky") {
		return nil, true
	}
	isSet := func(side string) bool { return !chain[0].is(side, "", "auto") }
	if chain[0].shape == nil || !isSet("top") && !isSet("bottom") || isSet("left") || isSet("right") || hasStyle(b.text, sideStyleRe) {
		return nil, false // to the sides it can work all the same
	}
	for i := 1; i < len(chain); i++ {
		e := chain[i]
		if e.shape == nil || e.tag == "html" {
			break
		}
		if e.tag == "body" { // what it has counts for the whole page, unless <html> has something too
			if i+1 == len(chain) || chain[i+1].shape == nil || chain[i+1].is("overflow-x", "", "visible") && chain[i+1].is("overflow-y", "", "visible") {
				break
			}
		}
		if !isOpen(chain[i:]) || e.is("position", "absolute") && l.canSet(e.box, setting.isPlace) {
			break // it can scroll, or what is in it can be too long for it, and what is around it scrolls
		}
		if e.isScroller() {
			h := hold{box: e.box}
			if h.by, h.canScroll = e.scrollerBy(); h.by == "" {
				break
			}
			if h.canScroll {
				h.limit = e.shape["max-height by"]
				return append(all, h), false // with a height it would stick in there
			}
			all = append(all, h)
		}
		if e.is("position", "absolute", "fixed") || e.is("position", "relative") && !(e.isAtZero("top") && e.isAtZero("bottom")) {
			break // it need not move with what is around it, or it isn't where that has its place for it
		}
		if (e.is("height", "100%") || e.width("min-height") == widthPart) && isItem(heightOf(chain[i:])) {
			break // it is as high as an item, and what is next to it sticks out of that
		}
	}
	return all, false
}

// isAtZero reports whether a side of an element is where it would be without a class for it.
func (s shape) isAtZero(side string) bool { return s.is(side, "", "auto", "0", "0px") }

// isScroller reports whether others stick inside an element, because it counts as one that
// scrolls.
func (s shape) isScroller() bool {
	isOne := func(prop string) bool { return s.is(prop, "hidden", "auto", "scroll") }
	switch {
	case s.isTable(): // it has no other values
		return s.is("overflow-x", "hidden") && s.is("overflow-y", "hidden")
	case s.is("display", "inline") || s.isInTable() && !s.is("display", "table-cell"):
		return false
	}
	return isOne("overflow-x") || isOne("overflow-y")
}

// scrollerBy returns the class that makes an element one that counts as such, and whether
// one could scroll up and down there if it had a height. The class is "" if no other one in
// its place would do.
func (s shape) scrollerBy() (by string, canScroll bool) {
	x, y := s["overflow-x by"], s["overflow-y by"]
	switch canScroll = !s.is("display", "table-cell"); { // no height limits that
	case !canScroll && x != y && x != "" && y != "":
		return "", false
	case s.is("overflow-y", "auto", "scroll"):
		return y, canScroll
	case s.is("overflow-y", "", "visible") && s.is("overflow-x", "auto", "scroll"):
		return x, canScroll
	case s.is("overflow-y", "clip") || s.is("overflow-x", "auto", "scroll"):
		return "", false // for the newest browsers it isn't one, or it scrolls to the sides
	case s.is("overflow-y", "hidden"):
		by = y
		if s.is("overflow-x", "hidden") && x != y {
			return "", false
		}
	default:
		by = x
	}
	if !strings.Contains(by, "hidden") {
		return "", false // such as truncate
	}
	return by, false
}

// isOpen reports whether the first of these elements is at least as high as all that is in
// it, so that it never scrolls. The others are around it.
func isOpen(chain []laid) bool {
	e := chain[0]
	switch {
	case e.shape == nil || e.tag == "dialog" || strings.Contains(e.text, " popover") || e.isSized() || e.isGrid() && !e.hasOpenRows():
		return false
	case e.isTable() || e.isInTable() || e.is("display", "inline"):
		return true // these grow with any height
	case !e.is("aspect-ratio", "", "auto") || !e.is("display", "block", "flow-root", "list-item", "inline-block", "flex", "inline-flex", "grid", "inline-grid"):
		return false
	}
	for _, prop := range []string{"height", "max-height"} {
		switch kind := e.width(prop); {
		case kind == widthPart && e.is(prop, "100%") && !e.is("position", "absolute", "fixed") && isPartOfOpen(chain): // so it does nothing
		case kind == widthPart || kind == widthFixed:
			return false
		}
	}
	switch {
	case e.is("position", "fixed"):
		return false
	case e.is("position", "absolute"):
		return e.is("top", "", "auto") || e.is("bottom", "", "auto")
	case e.tag == "html":
		return true
	case len(chain) == 1 || chain[1].shape == nil:
		return e.tag == "body" // in <html class={ theme }> nothing else is likely
	}
	up := chain[1]
	isStretched := slices.Contains([]string{"", "auto", "normal", "stretch"}, cmp.Or(e.shape["align-self"], up.shape["align-items"]))
	switch {
	case up.isRow():
		return !isStretched || isOpen(chain[1:])
	case up.isFlex():
		isShare := e.width("flex-basis") == widthPart || e.is("flex-basis", "0") // of what is left
		if !isShare && e.width("flex-basis") == widthFixed {
			return false // it can be lower than what is in it
		}
		return !isShare && e.is("flex-shrink", "0") || isOpen(chain[1:])
	case up.isGrid():
		return !isStretched || isOpen(chain[1:])
	}
	return up.is("display", "block", "flow-root", "list-item", "inline-block", "inline") || up.isTable() || up.isInTable()
}

// isPartOfOpen reports whether the first of these elements, with a height of 100%, is at
// least as high as all that is in it, because what it is a part of goes by what is in it. In
// most places the 100% do nothing then, and in an item of a row they are the height of the
// highest item. But in a column, one that can be lower than what is in it gives way to others.
func isPartOfOpen(chain []laid) bool {
	up := heightOf(chain)
	if len(up) == 0 || up[0].isInTable() || !isOpen(up) {
		return false
	}
	return !isItem(up) || !up[0].isFlex() || up[0].isRow() || !chain[0].isScroller() && chain[0].is("min-height", "", "auto")
}

// heightOf returns the element whose height counts for one with 100%, and those around it.
func heightOf(chain []laid) []laid {
	up := chain[1:]
	for len(up) > 0 && up[0].is("display", "inline") { // a line has none
		up = up[1:]
	}
	return up
}

// isItem reports whether the first of these elements is an item of a row, a column or a grid.
func isItem(chain []laid) bool { return len(chain) > 1 && (chain[1].isFlex() || chain[1].isGrid()) }

// isSized reports whether the height of an element doesn't go by what is in it.
func (s shape) isSized() bool {
	return strings.Contains(s["contain"], "size") || s.is("contain", "strict") || !s.is("container-type", "", "normal", "inline-size")
}

// openRowRe matches the rows of a grid that are as high as what is in them, if the grid is.
var openRowRe = lazyregexp.New(`^(?:|none|auto|min-content|max-content|\d*\.?\d+fr|minmax\((?:0(?:px)?|auto|min-content),\s*(?:auto|max-content|\d*\.?\d+fr)\))$`)

func (s shape) hasOpenRows() bool {
	if s["grid"] != "" || s["grid-template"] != "" {
		return false
	}
	return !slices.ContainsFunc(append(splitOutside(s["grid-template-rows"], " "), s["grid-auto-rows"]), func(row string) bool {
		if in, ok := strings.CutPrefix(row, "repeat("); ok { // repeat(3, minmax(0, 1fr))
			_, row, _ = strings.Cut(strings.TrimSuffix(in, ")"), ",")
			row = strings.TrimSpace(row)
		}
		return !openRowRe.MatchString(row)
	})
}

// isItem reports whether an element is an item of a flex row or of a grid on one of these
// screens, and nothing says how narrow it can get. With hidden it can be narrower than what
// is in it, and with clip it can't.
func (l *layout) isItem(b *box, on screenWidths) bool {
	return slices.ContainsFunc(l.steps(b), func(width float64) bool {
		chain, _ := l.chain(b, width)
		return on.has(width) && len(chain) > 1 && chain[0].shape != nil && chain[1].shape != nil &&
			(chain[1].isRow() || chain[1].isGrid()) && chain[0].is("min-width", "", "auto")
	})
}

// isShort reports whether a list next to an element scrolls by itself, as in a menu with a
// field above the list. Then what is around both of them never gets longer than the screen.
func (l *layout) isShort(s *sticker, h hold) bool {
	return slices.ContainsFunc(s.lists, func(o *box) bool {
		for up := o.around; up != h.box; up = up.around {
			if up == nil {
				return false // it is further out
			}
		}
		return slices.ContainsFunc(l.steps(o), func(width float64) bool {
			chain, isHidden := l.chain(o, width)
			return !isHidden && len(chain) > 0 && (chain[0].shape == nil || chain[0].is("overflow-y", "auto", "scroll") && !isOpen(chain))
		})
	})
}

// ---- what to change ----

// found returns what keeps an element from sticking, and on which screens.
func (t *sticks) found(l *layout, s *sticker) []onScreen[hold] {
	if slices.ContainsFunc(s.others, func(o *box) bool { return !o.isInScroller() || len(onScreens(l, o, l.holds)) == 0 }) {
		return nil // such as in the other branch of an if
	}
	return slices.DeleteFunc(onScreens(l, s.box, l.holds), func(one onScreen[hold]) bool { return l.isShort(s, one.what) })
}

// isLoose reports whether nothing says where an element sticks, although somebody can
// scroll it away.
func (l *layout) isLoose(b *box) bool {
	if l.mayChange(b) || hasStyle(b.text, sideStyleRe) || l.isReached(b) || l.canSet(b, setting.isPlace) {
		return false
	}
	places := 0
	for _, w := range b.classes {
		switch sets := l.own[w.Text]; {
		case slices.ContainsFunc(sets, setting.isPlace):
			return false
		case slices.ContainsFunc(sets, func(s setting) bool { return s.prop == "position" }):
			places++
		}
	}
	return places < 3 && slices.ContainsFunc(l.steps(b), func(width float64) bool { // three are a list of what there is
		chain, isHidden := l.chain(b, width)
		return !isHidden && len(chain) > 0 && chain[0].box == b && chain[0].is("position", "sticky") && !isStill(chain)
	})
}

// isStill reports whether the first of these elements stays where it is anyway, as in a
// layout that is as high as the screen, where only a part of it scrolls.
func isStill(chain []laid) bool {
	for i, e := range chain {
		isWhole := e.tag == "html" || e.tag == "body" // it counts for the page, which is as high as the screen
		switch {
		case i == 0:
		case e.shape == nil || !isWhole && !isOpen(chain[i:]) && (e.is("overflow-y", "auto", "scroll") || e.is("overflow-x", "auto", "scroll", "hidden") && e.is("overflow-y", "", "visible")):
			return false
		case e.is("position", "fixed") || e.is("overflow-y", "hidden") && (isWhole || !isOpen(chain[i:])):
			return true
		}
	}
	return false
}

// problems returns the problems in each file.
func (t *sticks) problems(c *checker) (findings, error) {
	if t.all = slices.DeleteFunc(t.all, func(s *sticker) bool { return t.isOut(s.box) }); len(t.all) == 0 {
		return nil, nil
	}
	l, err := c.layout(t.names, sticking)
	if err != nil {
		return nil, err
	}
	isFine := func(s *sticker) bool { return !l.isLoose(s.box) && len(t.found(l, s)) == 0 }
	if t.all = slices.DeleteFunc(t.all, isFine); len(t.all) == 0 {
		return nil, nil
	}
	if err := l.addAll(c); err != nil { // this takes longer
		return nil, err
	}
	type key struct { // of the same hold in several pages, for elements with the same class
		spot
		by, on, class string
	}
	type held struct {
		onScreen[hold]
		class string
		at    []spot
	}
	var order []key
	all := map[key]*held{}
	problems := findings{}
	for _, s := range t.all {
		if l.isLoose(s.box) {
			side, other := "top-0", "another one"
			switch s.tag {
			case "footer":
				side = "bottom-0"
			case "th", "td":
				other = strconv.Quote(c.advised("left-0"))
			}
			problems.add(c, s.doc, s.start, Problem{Class: s.class, Message: strconv.Quote(s.class) + " never sticks, because it has no side to stick to; add " + strconv.Quote(c.advised(side)) + " or " + other})
			continue
		}
		for _, one := range t.found(l, s) {
			h := one.what
			key := key{h.spot(h.start), h.by, one.on.String(), s.class}
			if all[key] == nil {
				all[key] = &held{onScreen: one, class: s.class}
				order = append(order, key)
			}
			all[key].at = append(all[key].at, s.spot(s.start))
		}
	}
	for _, key := range order {
		one := all[key]
		h := one.what
		problems.add(c, h.doc, h.start, h.problem(c, l, one.class, one.on, c.lines(h.doc, key.file, one.at)))
	}
	return problems, nil
}

// problem says why the elements in these lines never stick.
func (h hold) problem(c *checker, l *layout, class string, on screenWidths, lines string) Problem {
	message := strconv.Quote(class) + " in " + lines + " never sticks" + on.String() + ", because " + strconv.Quote(h.by) + " keeps it to this <" + h.tag + ">"
	if h.canScroll {
		advice := "add " + strconv.Quote(c.advised("max-h-screen"))
		if h.limit != "" {
			advice = "write " + strconv.Quote(under(c.advised("max-h-screen"), h.limit)) + " in place of " + strconv.Quote(h.limit)
		}
		return Problem{Class: class, Message: message + ", which has no height and never scrolls up or down; " + advice + " or another height"}
	}
	message += ", which never scrolls; "
	other := strings.ReplaceAll(h.by, "hidden", "clip")
	if other == h.by {
		return Problem{Class: class, Message: message + "leave it out"}
	}
	if l.isItem(h.box, on) {
		other += " " + under(c.advised("min-w-0"), h.by)
	}
	return Problem{Class: class, Message: message + "write " + strconv.Quote(other) + " in its place"}
}
