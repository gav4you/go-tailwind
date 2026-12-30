package intellisense

import (
	"strings"

	"github.com/gav4you/go4wind/tailwind4"
)

// This file is about rules for a part of the page, such as .dark .card { … }. In many projects the
// colors of the theme are others there, so that bg-card says what two rules did.

// surroundings are what else is known about an element for which there is a state.
type surroundings struct {
	on    string   // the name of the background's color
	part  pagePart // of the page, that the state is for
	there []inPart
}

// inPart is what somebody wants of the same state in a part of the page.
type inPart struct {
	part   pagePart
	state  *state
	wanted map[string]string // by property. What is not there is as in the rest of the page
	apart  map[string]bool   // the properties for which it needs classes of its own
}

// parts returns the parts of the page with a theme of their own, by the variants for them: .dark by
// "dark:".
func (r *rulesReader) parts() map[string]pagePart {
	if r.byVariants != nil {
		return r.byVariants
	}
	r.byVariants = map[string]pagePart{}
	seen := map[pagePart]bool{}
	var exact, others []func()
	for _, name := range sortedKeys(r.setOutside()) {
		for _, t := range r.setOutside()[name] {
			if t.where == "" || t.isInside || seen[t.pagePart] {
				continue
			}
			seen[t.pagePart] = true
			var around []*tailwind4.TreeNode
			for _, query := range strings.Split(t.media, "@media ")[1:] {
				around = append(around, &tailwind4.TreeNode{Type: "atrule", Name: "media", Params: strings.TrimSpace(query)})
			}
			reader := &rulesReader{System: r.System, works: r.works}
			_, variants, ok := reader.stateOf(strings.TrimSpace(t.selector+" p"), around)
			if !ok || variants == "" {
				continue
			}
			add := func() {
				if _, ok := r.byVariants[variants]; !ok {
					r.byVariants[variants] = t.pagePart
				}
			}
			if len(reader.notes) == 0 {
				exact = append(exact, add)
			} else { // dark: is for something else in this project
				others = append(others, add)
			}
		}
	}
	for _, add := range append(exact, others...) {
		add()
	}
	return r.byVariants
}

// partOf returns the part of the page that some variants are for, and the variants without those
// for it: .dark and "hover:" for "dark:hover:".
func (r *rulesReader) partOf(variants string) (part pagePart, others string, ok bool) {
	parts := r.parts()
	for _, name := range sortedKeys(parts) {
		if i := strings.Index(r.Separator+variants, r.Separator+name); i >= 0 {
			return parts[name], variants[:i] + variants[i+len(name):], true
		}
	}
	return pagePart{}, variants, false
}

// wanted returns what a state sets, by property.
func (st *state) wanted() map[string]string {
	wanted := map[string]string{}
	for _, d := range st.asked {
		for _, set := range d.sets {
			wanted[set.property] = set.value
		}
	}
	return wanted
}

// inParts returns what is wanted of a state in the parts of the page.
func (e *element) inParts(st *state) (there []inPart) {
	if st.isInPart {
		return nil
	}
	// in returns the same state in a part of the page
	in := func(part pagePart, st *state) *state {
		for _, other := range e.states {
			if other.isInPart && other.part == part && other.others == st.variants && other.isImportant == st.isImportant {
				return other
			}
		}
		return nil
	}
	seen := map[pagePart]bool{}
	for _, other := range e.states {
		if !other.isInPart || seen[other.part] || in(other.part, st) == nil {
			continue
		}
		seen[other.part] = true
		same := in(other.part, st)
		p := inPart{other.part, same, same.wanted(), map[string]bool{}}
		for _, st2 := range e.states { // .dark .btn comes after .btn:hover, and wins there
			if st2 == st || st2.isInPart {
				continue
			}
			its := map[string]string{}
			if same := in(other.part, st2); same != nil {
				its = same.wanted()
			}
			for property := range st2.wanted() {
				if _, isThere := its[property]; !isThere {
					p.apart[property] = true
				}
			}
		}
		there = append(there, p)
	}
	return there
}

// leaveOut takes what the classes for the rest of the page do there already out of what is wanted
// in a part of it.
func (p inPart) leaveOut(c *chooser) {
	isDone := func(set setting) bool {
		if p.apart[set.property] || p.wanted[set.property] != set.value {
			return false
		}
		for i := len(c.classes) - 1; i >= 0; i-- {
			k := c.classes[i]
			if k.sets.at(set.property) < 0 {
				continue
			}
			does := k.in(p.part)
			at := does.at(set.property)
			return at >= 0 && does[at].value == set.value
		}
		return false
	}
	var asked []declaration
	for _, d := range p.state.asked {
		sets, written := settings(nil), []string(nil)
		for i, set := range d.sets {
			if !isDone(set) {
				sets, written = append(sets, set), append(written, d.written[i])
			}
		}
		if len(sets) > 0 {
			d.sets, d.written = sets, written
			asked = append(asked, d)
		}
	}
	p.state.asked = asked
}
