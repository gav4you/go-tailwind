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
}

type cutText struct {
	*box
	class     string // truncate or the like
	file, src string
}

// look notes the texts in a file.
func (t *cuts) look(c *checker, file, src string) {
	if !strings.Contains(src, "truncate") && !strings.Contains(src, "ellipsis") || filepath.Ext(file) == ".go" || c.missing.isApart(file) {
		return
	}
	plain := classfind.WithoutComments(src)
	for _, b := range boxes(file, plain) {
		i := slices.IndexFunc(b.classes, func(w classfind.Word) bool {
			return (strings.Contains(w.Text, "truncate") || strings.Contains(w.Text, "ellipsis")) && c.Has(w.Text) && !c.isIgnored(w.Text)
		})
		if i < 0 || b.isUnsure || b.isFixed(plain) {
			continue
		}
		t.all = append(t.all, &cutText{b, b.classes[i].Text, file, src})
		for ; b != nil && !b.isUnsure; b = b.around {
			for _, w := range b.classes {
				if c.Has(w.Text) && c.Exists(w.Text) {
					t.names[w.Text] = true
				}
			}
		}
	}
}

// ---- what gets as wide as the text ----

// cause is a reason why a text is not cut off.
type cause struct {
	*box // the element to change
	growth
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

// causes returns the elements that get as wide as a long text, from the text outwards. On
// a screen of this width the text is only cut off if none of them does. isHidden is true
// if the text isn't there.
func (l *layout) causes(text *box, width float64) (all []cause, isHidden bool) {
	s, ok := l.shape(text, width)
	if !ok || !s.cuts() || s.isFlex() || s.isGrid() || s.is("display", "none") {
		return nil, ok && s.is("display", "none")
	}
	add := func(b *box, how growth) { all = append(all, cause{b, how}) }
	for b := text; ; {
		up, around := shape(nil), b.around
		for ; ; around = around.around {
			if around == nil {
				return all, false
			}
			if up, ok = l.shape(around, width); !ok {
				return all, false
			}
			if up.is("display", "none") {
				return nil, true
			}
			if !up.is("display", "contents") {
				break
			}
		}

		if s.is("position", "absolute", "fixed") {
			return all, false // nothing around it goes by it
		}
		isItem := up.isFlex() || up.isGrid()
		isFloat := !isItem && !s.is("float", "", "none")
		if s.is("display", "inline") && !isItem && !isFloat {
			if b != text || l.cutsLine(around, width) {
				b, s = around, up // what is in it is as wide as what is around it
				continue
			}
			add(b, asLine)
			s["display"] = "block" // that is the advice
		}

		is, most, least := widthKind(s["width"]), widthKind(s["max-width"]), widthKind(s["min-width"])
		isCell := s.is("display", "table-cell")
		if is == widthFixed && !isCell || most == widthFixed || s.isContained() {
			return all, false
		}
		if least == widthContent && b.tag != "fieldset" {
			return nil, false // that is on purpose
		}
		isPart := is == widthPart || most == widthPart // it cannot be wider than its place
		isStretched := func(align string) bool {
			return slices.Contains([]string{"", "auto", "normal", "stretch"}, align) && !s.is("margin-left", "auto") && !s.is("margin-right", "auto")
		}
		switch {
		case is == widthContent && !isPart:
			add(b, asWide)
		case up.isGrid():
			if !isPart && !isStretched(cmp.Or(s["justify-self"], up["justify-items"])) {
				add(b, asWide)
			}
			// Nothing around a grid goes by a text in it, if its columns can be narrower
			// than that
			switch isPlain, isGiven := up.columns(); {
			case !isPlain || s.canShrink():
			case isGiven || strings.Contains(up["grid-auto-flow"], "column"):
				add(b, asItem)
			default:
				add(around, asGrid)
			}
			return all, false
		case isItem && strings.HasPrefix(up["flex-direction"], "column"):
			switch {
			case least == widthContent:
				add(b, asItem)
			case isPart:
			case !isStretched(cmp.Or(s["align-self"], up["align-items"])):
				add(b, asWide)
			case !up.is("flex-wrap", "", "nowrap"):
				return all, false
			}
		case isItem:
			switch {
			case isPart:
			case s.is("flex-shrink", "0") && s.is("flex-basis", "", "auto"):
				add(b, asStiff)
			case !s.canShrink():
				add(b, asItem)
			}
		case isCell || up.is("display", "table-row", "table-row-group", "table"):
			for around.tag != "table" {
				if around = around.around; around == nil {
					return all, false
				}
			}
			if up, ok = l.shape(around, width); ok && !up.is("table-layout", "fixed") {
				add(text, asTable)
			}
			return all, false
		case least == widthContent:
			add(b, asItem)
		case isPart:
		case b.tag == "button" || isFloat || strings.HasPrefix(s["display"], "inline-"):
			add(b, asWide)
		case !s.is("display", "block", "flex", "grid", "list-item", "flow-root"):
			return all, false
		}
		b, s = around, up
	}
}

// cutsLine reports whether what is around a part of a line can cut the line off itself.
func (l *layout) cutsLine(around *box, width float64) bool {
	s, ok := l.shape(around, width)
	for ok && !s.cuts() && s.is("display", "inline", "contents") {
		if around = around.around; around == nil {
			return false
		}
		s, ok = l.shape(around, width)
	}
	return !ok || s.cuts()
}

// uncut is a cause on some screens.
type uncut struct {
	cause
	from, to float64 // the widths of the screens, in pixels
	at       float64 // one of them with the text, which can be hidden on others
}

// found returns why a text isn't cut off, and on which screens.
func (l *layout) found(text *box) (all []uncut) {
	widths := []float64{0}
	for b := text; b != nil && !b.isUnsure; b = b.around {
		for _, w := range b.classes {
			for _, s := range l.own[w.Text] {
				widths = append(widths, s.from, s.to)
			}
		}
	}
	slices.Sort(widths)
	widths = slices.Compact(widths)
	hiddenFrom := 0.0 // the text isn't there from this width on
	for i, from := range widths {
		if math.IsInf(from, 1) {
			break
		}
		to := math.Inf(1)
		if i+1 < len(widths) {
			to = widths[i+1]
		}
		causes, isHidden := l.causes(text, from)
		if isHidden {
			for j := range all {
				if all[j].to == from {
					all[j].to = to
				}
			}
			continue
		}
		for _, one := range causes {
			j := slices.IndexFunc(all, func(u uncut) bool { return u.cause == one && u.to == from })
			if j >= 0 {
				all[j].to = to
				continue
			}
			all = append(all, uncut{one, hiddenFrom, to, from})
		}
		hiddenFrom = to
	}
	return all
}

// ---- what to change ----

// problems returns the problems in each file.
func (t *cuts) problems(c *checker) (map[string][]Problem, error) {
	if len(t.all) == 0 {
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
	var all []uncut
	texts := map[cause][]*cutText{}
	for _, text := range t.all {
		for _, u := range l.found(text.box) {
			if texts[u.cause] = append(texts[u.cause], text); len(texts[u.cause]) == 1 {
				all = append(all, u)
				continue
			}
			i := slices.IndexFunc(all, func(one uncut) bool { return one.cause == u.cause })
			all[i].from, all[i].to = min(all[i].from, u.from), max(all[i].to, u.to)
		}
	}
	problems := map[string][]Problem{}
	for _, u := range all {
		text := texts[u.cause][0]
		problems[text.file] = append(problems[text.file], u.problem(c, l, texts[u.cause]))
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
	with := func(property, name string) change {
		by := s[property+" by"]
		name = c.advised(name)
		if by == "" {
			return change{u.box, name, ""}
		}
		variants, full := splitOutside(by, ":"), splitOutside(name, ":")
		variants[len(variants)-1] = full[len(full)-1]
		return change{u.box, strings.Join(variants, ":"), by}
	}
	switch u.growth {
	case asLine:
		if s["display by"] == "" && !text.isAlone(l, u.at) {
			if around, ok := l.shape(u.around, u.at); ok && around["display by"] == "" && !around.is("display", "inline", "table-cell") {
				return change{u.around, c.Full("flex"), ""} // else what is next to it gets a line of its own
			}
		}
		return with("display", "block")
	case asItem:
		return with("min-width", "min-w-0")
	case asStiff:
		if s.canShrink() {
			return change{u.box, "", s["flex-shrink by"]}
		}
		return change{u.box, c.advised("min-w-0"), s["flex-shrink by"]}
	case asGrid:
		return with("grid-template-columns", "grid-cols-1")
	case asTable:
		return with("max-width", "max-w-xs")
	}
	return with("max-width", "max-w-full")
}

// inBrackets has the classes that a theme can lack.
var inBrackets = map[string]string{
	"min-w-0": "min-w-[0]", "max-w-full": "max-w-[100%]", "max-w-xs": "max-w-[20rem]", "grid-cols-1": "grid-cols-[minmax(0,1fr)]",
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
	p := Problem{File: display(text.file), Class: text.class}
	p.Line, p.Column = position(text.src, u.start)
	what, in := "its text", ""
	if len(texts) > 1 || text.box != u.box {
		var lines []string
		for _, text := range texts {
			line, _ := position(text.src, text.start)
			lines = append(lines, strconv.Itoa(line))
		}
		what, in = "the text in it", " in line "
		if lines = slices.Compact(lines); len(lines) > 1 {
			in = " in lines "
		}
		in += join(lines, 3)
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
	p.Message = strconv.Quote(text.class) + in + " cuts nothing off" + u.screens() + ", because " + because + "; " + advice
	return p
}

// screens says which screens this is about, if it isn't all of them.
func (u uncut) screens() string {
	px := func(width float64) string { return strconv.FormatFloat(width, 'f', -1, 64) + "px" }
	switch {
	case u.from == 0 && math.IsInf(u.to, 1):
		return ""
	case u.from == 0:
		return " on screens narrower than " + px(u.to)
	case math.IsInf(u.to, 1):
		return " on screens from " + px(u.from) + " on"
	}
	return " on screens from " + px(u.from) + " to " + px(u.to-1)
}

// isAlone reports whether nothing that is a part of a line is next to a text.
func (t *cutText) isAlone(l *layout, width float64) bool {
	src := classfind.WithoutComments(t.src)
	before, after := src[t.around.end:t.start], src[t.inside:max(t.inside, t.around.inside)]
	var last, next *box
	for _, b := range boxes(t.file, src) {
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
