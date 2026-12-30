package go4wind

import (
	"cmp"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file finds long texts that are not cut off, although they have the class truncate,
// because something around them gets as wide as the text:
//
//	<div class="flex">
//	  <div class="flex-1">
//	    <p class="truncate">{ name }</p>
//
// Nothing in a flex row is narrower than what is in it, unless it has min-w-0. A short text
// looks right, so that this only shows with the first long name.

// cuts has the texts of the project that are to be cut off.
type cuts struct {
	all   []*cutText
	names map[string]bool // the classes on them and around them
	seen  map[placed]bool
	inFiles
}

type cutText struct {
	*box
	class string // truncate or the like
}

// look notes the texts in a file or a page.
func (t *cuts) look(c *checker, d *doc) {
	if !strings.Contains(d.src, "truncate") && !strings.Contains(d.src, "ellipsis") || filepath.Ext(d.file) == ".go" || d.isApart {
		return
	}
	plain, all := c.boxes(d)
	for _, b := range all {
		if t.has(b) && !b.isUnsure && !b.isFixed(plain) {
			t.drop(b)
		}
		i := slices.IndexFunc(b.classes, func(w classfind.Word) bool {
			return (strings.Contains(w.Text, "truncate") || strings.Contains(w.Text, "ellipsis")) && c.Has(w.Text) && !c.isIgnored(w.Text)
		})
		if i < 0 || b.isUnsure || b.isFixed(plain) || t.seen[b.placed()] {
			continue
		}
		t.seen[b.placed()] = true
		t.all = append(t.all, &cutText{b, b.classes[i].Text})
		t.add(b)
		for ; b != nil && !b.isUnsure; b = b.around {
			c.addNames(t.names, b)
		}
	}
}

// ---- what gets as wide as the text ----

// cause is a reason why a text is not cut off.
type cause struct {
	*box // the element to change
	growth
	by string // the class there that says so, if there is one
}

// growth is a way in which an element gets as wide as a text in it.
type growth int

const (
	asLine  growth = iota // it is a part of a line of text, which truncate does nothing for
	asWide                // its width goes by what is in it
	asItem                // an item of a flex row or of a grid is not narrower than that
	asStiff               // nor does it shrink
	asGrid                // the columns of the grid are not
	asTable               // the columns of the table are not
)

// because returns an element as a cause.
func (e laid) because(how growth) cause {
	decidedBy := map[growth]string{
		asLine: "display", asWide: "max-width", asItem: "min-width", asStiff: "flex-shrink", asGrid: "grid-template-columns", asTable: "max-width",
	}
	return cause{e.box, how, e.shape[decidedBy[how]+" by"]}
}

// causes returns the elements that get as wide as a long text, from the text outwards. On
// a screen of this width the text is only cut off if none of them does. isHidden is true
// if the text isn't there.
func (l *layout) causes(text *box, width float64) (all []cause, isHidden bool) {
	chain, isHidden := l.chain(text, width)
	if isHidden || len(chain) == 0 || chain[0].box != text || !chain[0].cuts() || chain[0].isFlex() || chain[0].isGrid() || chain[0].isTable() {
		return nil, isHidden
	}
	add := func(e laid, how growth) { all = append(all, e.because(how)) }
	for i, e := range chain {
		if e.tag == "fieldset" && e.shape["min-width by"] == "" && !e.isContained() {
			add(e, asItem) // with any width and in any place
			e.shape["min-width"] = "0px"
		}
		if e.is("position", "absolute", "fixed") {
			isBetween := e.width("width") == widthAuto && !e.is("left", "", "auto") && !e.is("right", "", "auto")
			switch {
			case e.width("min-width") == widthContent:
				return nil, false // that is on purpose
			case !e.isLimited() && !e.isPart() && !isBetween && !l.canSet(e.box, setting.isPlace):
				add(e, asWide)
			}
			return all, false // nothing around it goes by it
		}
		if i+1 == len(chain) || chain[i+1].shape == nil {
			return all, false
		}
		up := chain[i+1]
		if e.is("display", "inline") {
			if i > 0 || cutsLine(chain[1:]) {
				e.shape = shape{"display": "block"} // what is in it is as wide as what is around it
			} else {
				add(e, asLine)
				e.shape["display"] = "block" // that is the advice
			}
		}
		switch {
		case e.width("min-width") == widthContent && !e.isContained():
			return nil, false // on purpose too
		case e.isLimited():
			return all, false
		}
		isStretched := func(align string) bool {
			winsMargin := func(s setting) bool { return s.isMargin() && !s.isWeak } // as space-x-2 around it does in version 3
			hasAuto := (e.is("margin-left", "auto") || e.is("margin-right", "auto")) && !l.canSet(e.box, winsMargin)
			return slices.Contains([]string{"", "auto", "normal", "stretch"}, align) && !hasAuto
		}
		isContent := e.width("width") == widthContent
		switch {
		case up.isGrid():
			isPlain, isGiven := up.columns()
			if up.is("min-width", "max-content") || !isGiven && up.width("grid-auto-columns") == widthContent {
				return nil, false
			}
			if !e.isPart() && (isContent || !isStretched(cmp.Or(e.shape["justify-self"], up.shape["justify-items"]))) {
				add(e, asWide)
			}
			switch isGiven = isGiven || strings.Contains(up.shape["grid-auto-flow"], "column"); {
			case !isPlain || up.hasShares() && e.spans():
				return all, false
			case !isGiven && (!e.canShrink() || e.is("width", "min-content", "max-content")):
				add(up, asGrid)
			case !e.canShrink():
				add(e, asItem)
			}
			return append(all, stiff(chain[i+1:])...), false
		case up.isRow():
			switch {
			case e.isStiff():
				add(e, asStiff)
			case e.isPart():
			case !e.canShrink():
				add(e, asItem)
			}
			if e.hasBasis() {
				return all, false // nothing around it gets wider than that
			}
		case e.isPart() && !up.isInTable():
		case isContent && !e.isInTable():
			add(e, asWide)
		case up.isFlex():
			if !isStretched(cmp.Or(e.shape["align-self"], up.shape["align-items"])) || !up.is("flex-wrap", "", "nowrap") {
				add(e, asWide)
			}
		case e.isInTable() || up.isInTable():
		case e.tag == "button" || !e.is("float", "", "none") || strings.HasPrefix(e.shape["display"], "inline-"):
			add(e, asWide)
		case !e.is("display", "block", "flex", "grid", "list-item", "flow-root"):
			return all, false
		}
		if !up.isFlex() && (e.isInTable() || up.isInTable() || up.isTable()) {
			if around, is := limitsTable(chain[i+1:]); is {
				return append(all, stiff(around)...), false
			}
			// If the text itself is limited, nothing around it gets wider
			all = slices.DeleteFunc(all, func(c cause) bool { return c.growth != asLine })
			add(chain[0], asTable)
			return all, false
		}
	}
	return all, false
}

// cutsLine reports whether the elements around a part of a line can cut the line off
// themselves.
func cutsLine(chain []laid) bool {
	for _, e := range chain {
		if e.shape == nil || e.cuts() || !e.is("display", "inline") {
			return e.shape == nil || e.cuts()
		}
	}
	return false
}

// limitsTable reports whether something says how wide the columns of a table get. The
// elements are around what is in one of them. It returns the table and what is around it.
func limitsTable(chain []laid) (rest []laid, is bool) {
	for i, e := range chain {
		switch {
		case e.shape == nil || e.is("display", "table-cell") && e.width("max-width") == widthFixed:
			return nil, true
		case !e.isInTable(): // table-fixed does nothing for one that is as wide as what is in it
			return chain[i:], e.isTable() && e.is("table-layout", "fixed") && !e.is("width", "", "auto", "max-content")
		}
	}
	return nil, true // the table is in another file
}

// stiff returns what gets as wide as a text in a grid or a table with columns that can be
// narrower than the text. That is only what is as wide as all that is in it, no matter how
// narrow it could be.
func stiff(chain []laid) (all []cause) {
	for i, e := range chain {
		switch {
		case i+1 == len(chain) || chain[i+1].shape == nil || e.isLimited() || e.is("width", "min-content") || e.is("position", "absolute", "fixed"):
			return all
		case e.is("display", "inline") || e.isInTable(): // widths do nothing for these
		case chain[i+1].isRow():
			if e.hasBasis() {
				return all
			}
			if e.isStiff() && !e.is("width", "fit-content") && !e.is("max-width", "fit-content") {
				all = append(all, e.because(asStiff))
			}
		case e.is("width", "max-content") && !e.isPart():
			return append(all, e.because(asWide))
		}
		if chain[i+1].isGrid() && chain[i+1].hasFixedColumn() {
			return all // the text can be in that one
		}
	}
	return all
}

// uncut is a cause on some screens.
type uncut struct {
	cause
	on screenWidths
	at float64 // one of these widths with the text, which can be hidden on others
}

// uncutText is a text with one of the reasons.
type uncutText struct {
	*cutText
	uncut
}

// screenWidths are widths of screens in pixels, from one up to another. They are in order,
// and there is something between any two.
type screenWidths [][2]float64

// add returns the widths with these too.
func (w screenWidths) add(from, to float64) screenWidths {
	w = slices.DeleteFunc(slices.Clone(w), func(one [2]float64) bool {
		if one[1] < from || to < one[0] {
			return false
		}
		from, to = min(from, one[0]), max(to, one[1])
		return true
	})
	w = append(w, [2]float64{from, to})
	slices.SortFunc(w, func(a, b [2]float64) int { return cmp.Compare(a[0], b[0]) })
	return w
}

// with returns the widths with others.
func (w screenWidths) with(others screenWidths) screenWidths {
	for _, one := range others {
		w = w.add(one[0], one[1])
	}
	return w
}

func (w screenWidths) has(width float64) bool {
	return slices.ContainsFunc(w, func(one [2]float64) bool { return one[0] <= width && width < one[1] })
}

// String returns " on screens from 768px on". For all screens it is "".
func (w screenWidths) String() string {
	px := func(width float64) string { return strconv.FormatFloat(width, 'f', -1, 64) + "px" }
	var all []string
	for _, one := range w {
		from, to := one[0], one[1]
		switch isOpen := math.IsInf(to, 1); {
		case from == 0 && isOpen:
			return ""
		case from == 0:
			all = append(all, "narrower than "+px(to))
		case isOpen:
			all = append(all, "from "+px(from)+" on")
		default:
			all = append(all, "from "+px(from)+" to "+px(to-1))
		}
	}
	return " on screens " + join(all, len(all))
}

// steps returns the widths of the screens on which something changes for an element or for
// what is around it.
func (l *layout) steps(b *box) []float64 {
	widths := []float64{0}
	for ; b != nil && !b.isUnsure; b = b.around {
		for _, w := range b.classes {
			for _, s := range l.own[w.Text] {
				widths = append(widths, s.from, s.to)
			}
		}
	}
	slices.Sort(widths)
	return slices.Compact(widths)
}

// found returns why a text isn't cut off, and on which screens.
func (l *layout) found(text *box) (all []uncut) {
	for _, one := range onScreens(l, text, l.causes) {
		all = append(all, uncut{one.what, one.on, one.at})
	}
	return all
}

// onScreen is something that is so on some screens.
type onScreen[T any] struct {
	what T
	on   screenWidths
	at   float64 // one of these widths with the element, which can be hidden on others
}

// onScreens returns what somebody finds about an element, with the screens on which that is
// so. Where the element is hidden, nothing speaks against it.
func onScreens[T comparable](l *layout, b *box, find func(b *box, width float64) (all []T, isHidden bool)) (all []onScreen[T]) {
	widths := l.steps(b)
	hiddenFrom := 0.0 // the element isn't there from this width on
	for i, from := range widths {
		if math.IsInf(from, 1) {
			break
		}
		to := math.Inf(1)
		if i+1 < len(widths) {
			to = widths[i+1]
		}
		found, isHidden := find(b, from)
		if isHidden {
			for j, one := range all {
				if slices.ContainsFunc(one.on, func(on [2]float64) bool { return on[1] == from }) {
					all[j].on = one.on.add(from, to)
				}
			}
			continue
		}
		for _, what := range found {
			j := slices.IndexFunc(all, func(one onScreen[T]) bool { return one.what == what })
			if j < 0 {
				j, all = len(all), append(all, onScreen[T]{what: what, at: from})
			}
			all[j].on = all[j].on.add(hiddenFrom, to)
		}
		hiddenFrom = to
	}
	return all
}

// ---- what to change ----

// problems returns the problems in each file.
func (t *cuts) problems(c *checker) (findings, error) {
	if t.all = slices.DeleteFunc(t.all, func(text *cutText) bool { return t.isOut(text.box) }); len(t.all) == 0 {
		return nil, nil
	}
	l, err := c.layout(t.names, widths)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(t.all, func(text *cutText) bool { return len(l.found(text.box)) > 0 }) {
		return nil, nil
	}
	if err := l.addAll(c); err != nil { // this takes longer
		return nil, err
	}
	type key struct { // of the same cause in several pages
		spot
		growth
		by string
	}
	keyOf := func(u uncut) key { return key{u.spot(u.start), u.growth, u.by} }
	var all []uncut // with the screens of all their texts
	texts := map[key][]*uncutText{}
	for _, text := range t.all {
		for _, u := range l.found(text.box) {
			key := keyOf(u)
			i := slices.IndexFunc(texts[key], func(o *uncutText) bool { return o.cutText.isPlaceOf(text.box) })
			if i < 0 {
				i, texts[key] = len(texts[key]), append(texts[key], &uncutText{text, u})
			}
			one := texts[key][i]
			one.on = one.on.with(u.on)
			if i = slices.IndexFunc(all, func(one uncut) bool { return keyOf(one) == key }); i < 0 {
				all = append(all, u)
			} else {
				all[i].on = all[i].on.with(u.on)
			}
		}
	}
	problems := findings{}
	for _, u := range all {
		// The message names the texts for which it is right on all these screens. What helps
		// them helps the others too
		texts := texts[keyOf(u)]
		i := slices.IndexFunc(texts, func(one *uncutText) bool { return slices.Equal(one.on, u.on) })
		u = texts[max(i, 0)].uncut
		var named []*cutText
		for _, one := range texts {
			if slices.Equal(one.on, u.on) {
				named = append(named, one.cutText)
			}
		}
		problems.add(c, u.doc, u.start, u.problem(c, l, named))
	}
	return problems, nil
}

// change is what helps against a cause: a class for an element, or one that it has to
// lose.
type change struct {
	*box
	add, drop string
}

// change returns what to change so that an element gets no wider than its place.
func (u uncut) change(c *checker, l *layout, text *cutText) change {
	s, _ := l.shape(u.box, u.at)
	// with returns a class that takes the place of the one that sets this property, if
	// there is one
	with := func(name string) change {
		name = c.advised(name)
		if u.by == "" {
			return change{u.box, name, ""}
		}
		return change{u.box, under(name, u.by), u.by}
	}
	switch u.growth {
	case asLine:
		isItem := u.by == "" && !text.isAlone(c, l, u.at) // else what is next to it gets a line of its own
		for _, width := range l.steps(u.box) {
			if isItem && u.on.has(width) {
				s, _ := l.shape(u.box, width)
				up, ok := l.shape(u.around, width)
				isItem = ok && s.canShrink() && !s.is("flex-shrink", "0") && s.width("width") != widthContent && (up["display by"] == "" && !up.is("display", "inline", "table-cell") || up.is("display", "none"))
			}
		}
		if isItem {
			return change{u.around, c.Full("flex"), ""}
		}
		return with("block")
	case asItem:
		return with("min-w-0")
	case asStiff:
		if s.canShrink() {
			return change{u.box, "", u.by}
		}
		return change{u.box, c.advised("min-w-0"), u.by}
	case asGrid:
		return with("grid-cols-1")
	case asTable:
		return with("max-w-xs")
	}
	return with("max-w-full")
}

// under returns a class with the variants of another one: md:min-w-0 for min-w-0 and
// md:w-max.
func under(name, other string) string {
	variants, full := splitOutside(other, ":"), splitOutside(name, ":")
	variants[len(variants)-1] = full[len(full)-1]
	return strings.Join(variants, ":")
}

// inBrackets has the classes that a theme can lack.
var inBrackets = map[string]string{
	"min-w-0": "min-w-[0]", "max-w-full": "max-w-[100%]", "max-w-xs": "max-w-[20rem]", "grid-cols-1": "grid-cols-[minmax(0,1fr)]",
	"max-h-screen": "max-h-[100vh]", "top-0": "top-[0]", "bottom-0": "bottom-[0]", "left-0": "left-[0]",
}

// advised returns the full name of a class, or of the same with its value in brackets if the
// project's theme lacks it.
func (c *checker) advised(name string) string {
	if other, ok := inBrackets[name]; ok && !c.Exists(c.Full(name)) {
		name = other
	}
	return c.Full(name)
}

// problem says why these texts are not cut off.
func (u uncut) problem(c *checker, l *layout, texts []*cutText) Problem {
	text, to := texts[0], u.change(c, l, texts[0])
	what, in := "its text", ""
	if len(texts) > 1 || !text.isPlaceOf(u.box) {
		var at []spot
		for _, text := range texts {
			at = append(at, text.spot(text.start))
		}
		what, in = "the text in it", " in "+c.lines(u.doc, u.spot(u.start).file, at)
	}
	tag := "<" + u.tag + ">"
	because := map[growth]string{
		asLine:  "this " + tag + " is a part of a line of text",
		asWide:  "this " + tag + " gets as wide as " + what,
		asItem:  "this " + tag + " is never narrower than " + what,
		asStiff: strconv.Quote(to.drop) + " keeps this " + tag + " as wide as " + what,
		asGrid:  "the columns of this " + tag + " are never narrower than the text in them",
		asTable: "the columns of a table are never narrower than the text in them",
	}[u.growth]
	advice := "add " + strconv.Quote(to.add)
	switch {
	case to.add == "":
		advice = "leave it out"
	case u.growth == asStiff:
		advice = "write " + strconv.Quote(to.add) + " in its place"
	case to.drop != "":
		advice = "write " + strconv.Quote(to.add) + " in place of " + strconv.Quote(to.drop)
	case u.growth == asTable:
		advice += " or another width"
	case to.box != u.box:
		advice += " to the <" + to.tag + "> around it"
	}
	return Problem{Class: text.class, Message: strconv.Quote(text.class) + in + " cuts nothing off" + u.on.String() + ", because " + because + "; " + advice}
}

// isAlone reports whether nothing that is a part of a line is next to a text.
func (t *cutText) isAlone(c *checker, l *layout, width float64) bool {
	src, all := c.boxes(t.doc)
	before, after := src[t.around.end:t.start], src[t.inside:max(t.inside, t.around.inside)]
	var last, next *box
	for _, b := range all {
		switch {
		case b.around == nil || b.around.start != t.around.start || b.start == t.start:
		case b.start < t.start:
			last, before = b, src[b.inside:t.start]
		case next == nil:
			next, after = b, src[t.inside:b.start]
		}
	}
	// isNext reports whether what is on one side is a part of the line
	isNext := func(between string, other *box) bool {
		if elseRe.MatchString(between) {
			return false // only one of them is there
		}
		if other != nil {
			if s, ok := l.shape(other, width); !ok || !s.is("display", "block", "flex", "grid", "table", "list-item", "flow-root", "none") {
				return true
			}
		}
		between = anyTagRe.ReplaceAllString(between, "") // their end tags
		return strings.TrimSpace(controlRe.ReplaceAllString(between, "")) != ""
	}
	return !isNext(before, last) && !isNext(after, next)
}

var (
	// controlRe matches what a page has for a template: {{...}}, and lines of templ such
	// as "for _, x := range all {"
	controlRe = lazyregexp.New(`\{\{.*?\}\}|(?m:^\s*(?:(?:if|for|switch)\b.*\{|\}.*|(?:case\b.*|default):)$)`)
	elseRe    = lazyregexp.New(`\{\{-?\s*else\b|\}\s*else\b|(?m:^\s*(?:case\b.*|default):$)|\) : \(`)
)
