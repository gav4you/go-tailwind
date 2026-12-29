package go4wind

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/templpages"
)

// This file finds the classes that a page gives to a component, and that lose there against
// one of its own:
//
//	templ Button(class string) {
//		<button class={ "rounded px-3", class }>{ children... }</button>
//	}
//
//	templ Page() {
//		@Button("px-2") { Save }
//	}
//
// The button keeps its px-3, because that comes later in the stylesheet than px-2.

// mixed is a group of classes that are not all written in the same place.
type mixed struct {
	group
	doc *doc
	tag templpages.Tag
	are []weight // of the classes
}

// weight says which classes are meant to win against which others.
type weight int

const (
	itsOwn    weight = iota // the component has it
	itsChoice               // also, but because of a condition, such as one for the size
	fromPage                // it gets it
)

// lookAt notes the classes of an element in a page.
func (t *contrary) lookAt(c *checker, d *doc, tag templpages.Tag) {
	_, home := d.page.Component(tag.Start)
	file := d.spot(tag.Start).file
	words, _ := wordsIn(d.src, tag.Class)
	if d.isBound(tag) {
		words = append(words, boundWords(d.src[tag.Start:tag.End], tag.Start)...)
	}
	var always [fromPage + 1][]classfind.Word
	var sometimes []classfind.Word
	weightOf := func(w classfind.Word) weight {
		name, from := d.page.Component(w.Pos)
		switch {
		case name != "" && (from != home || d.spot(w.Pos).file != file):
			return fromPage
		case d.page.IsChosen(w.Pos):
			return itsChoice
		}
		return itsOwn
	}
	for _, w := range words {
		switch {
		case d.page.IsMerged(w.Pos):
			return // so that none contradicts another
		case !c.Has(w.Text) || !c.Exists(w.Text) || c.isIgnored(w.Text):
		case w.When == classfind.Sometimes:
			sometimes = append(sometimes, w)
		default:
			always[weightOf(w)] = append(always[weightOf(w)], w)
		}
	}
	add := func(m *mixed) {
		if len(m.words) < 2 {
			return
		}
		m.doc, m.tag = d, tag
		key := fmt.Sprint(m.key(), m.are, d.spot(tag.Start))
		for _, w := range m.words {
			key += fmt.Sprint(d.spot(w.Pos))
		}
		if t.seen[key] {
			return
		}
		t.seen[key] = true
		t.mixed = append(t.mixed, m)
		if _, ok := t.files[m.key()]; !ok {
			t.files[m.key()] = nil
			for _, w := range m.words {
				t.names[w.Text] = true
			}
		}
	}
	all := &mixed{}
	for i, words := range always {
		all.words = append(all.words, words...)
		all.are = append(all.are, slices.Repeat([]weight{weight(i)}, len(words))...)
	}
	add(all)
	for _, w := range sometimes {
		m := &mixed{group: group{words: []classfind.Word{w}, isOptional: true}, are: []weight{max(weightOf(w), itsChoice)}}
		for i, o := range all.words {
			if all.are[i] < m.are[0] && o.Text != w.Text {
				m.words, m.are = append(m.words, o), append(m.are, all.are[i])
			}
		}
		add(m)
	}
}

// boundWords returns the classes in attributes such as :class, which are there under a
// condition. The start tag starts at a place in the page.
func boundWords(tag string, start int) (all []classfind.Word) {
	for _, l := range classfind.Find("page.html", tag) {
		if l.Value == 0 || !boundAttrRe.MatchString(tag[max(0, l.Value-50):l.Value]) {
			continue
		}
		for _, w := range l.Words {
			if w.When != classfind.Unsure {
				all = append(all, classfind.Word{Text: w.Text, Pos: start + w.Pos, When: classfind.Sometimes})
			}
		}
	}
	return all
}

// isMeant reports whether a class that has no effect is one of a constant or a function
// with all those that win behind it, as h-5 is here if chip has it: class={ chip(kind), "h-4" }
func (m *mixed) isMeant(l lost) bool {
	w := m.words[l.place]
	_, home := m.doc.page.Component(m.tag.Start)
	if _, from := m.doc.page.Component(w.Pos); from == home && m.doc.spot(w.Pos).file == m.doc.spot(m.tag.Start).file {
		return false
	}
	return !slices.ContainsFunc(m.words, func(o classfind.Word) bool { return slices.Contains(l.by, o.Text) && o.Pos < w.Pos })
}

// problems adds what is wrong in the group.
func (m *mixed) problems(c *checker, found []lost, all findings) {
	d := m.doc
	var own []lost
	given := map[spot][]lost{} // by the start of the line where the page gives them
	var order []spot
	for _, l := range found {
		most := itsOwn // of those that win
		for i, w := range m.words {
			if slices.Contains(l.by, w.Text) {
				most = max(most, m.are[i])
			}
		}
		switch is := m.are[l.place]; {
		case is == fromPage && most < fromPage:
			at := d.spot(m.words[l.place].Pos)
			line, _ := c.position(d, at)
			if at.pos = line; given[at] == nil {
				order = append(order, at)
			}
			given[at] = append(given[at], l)
		case is < fromPage && most == itsOwn && !m.isMeant(l):
			own = append(own, l)
		}
	}
	// winners returns the classes that win against these, and where they are for a message
	// in a file
	winners := func(lost []lost, file string) (names []string, in string) {
		var spots []spot
		for _, l := range lost {
			for _, name := range l.by {
				if name = strconv.Quote(name); slices.Contains(names, name) {
					continue
				}
				names = append(names, name)
			}
			for _, w := range m.words {
				if slices.Contains(l.by, w.Text) {
					spots = append(spots, d.spot(w.Pos))
				}
			}
		}
		return names, c.lines(d, file, spots)
	}
	come := func(names []string) string {
		if len(names) > 1 {
			return "come"
		}
		return "comes"
	}
	if len(own) <= mostLosses {
		for _, l := range own {
			w := m.words[l.place]
			at := d.spot(w.Pos)
			line, _ := c.position(d, at)
			names, in := winners([]lost{l}, at.file)
			message := strconv.Quote(w.Text) + " has no effect next to " + join(names, len(names))
			if in != "line "+strconv.Itoa(line) {
				message += " in " + in
			}
			message += ", which "
			if m.isOptional || m.are[l.place] == itsChoice {
				message += map[bool]string{true: "are", false: "is"}[len(names) > 1] + " always there and "
			}
			all.addOne(c, d, w.Pos, Problem{Class: w.Text, Message: message + come(names) + " later in Tailwind's CSS"})
		}
	}
	for _, at := range order {
		lost := given[at]
		var classes, advice []string
		for _, l := range lost {
			class := m.words[l.place].Text
			classes = append(classes, strconv.Quote(class))
			advice = append(advice, strconv.Quote(c.important(class)))
		}
		names, in := winners(lost, at.file)
		component, _ := d.page.Component(m.tag.Start)
		has, write := "has", "write "+join(advice, len(advice))
		if len(classes) > 1 {
			has = "have"
		}
		if len(classes) > 3 {
			write = "write " + advice[0] + " and so on"
		}
		first := m.words[lost[0].place]
		all.addOne(c, d, first.Pos, Problem{Class: first.Text, Message: fmt.Sprintf(
			"%s %s no effect on the <%s> of %s, because its own %s in %s %s later in Tailwind's CSS; %s",
			join(classes, 3), has, m.tag.Name, component, join(names, 3), in, come(names), write)})
	}
}

// important returns the class with the mark that makes it win.
func (c *checker) important(class string) string {
	if c.missing.version == 3 {
		variants := splitOutside(class, c.separator)
		variants[len(variants)-1] = "!" + variants[len(variants)-1]
		return strings.Join(variants, c.separator)
	}
	return class + "!"
}
