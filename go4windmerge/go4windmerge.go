// Package go4windmerge leaves out the classes that later ones replace, so that
// "p-2 p-4" becomes "p-4".
//
// Components need that. A button has classes of its own, a page gives it more,
// and which of two that contradict each other wins doesn't depend on their order
// in the page, but on that in the stylesheet:
//
//	m := go4windmerge.New(appCSS)
//	m.Merge("px-4 py-2 bg-brand text-white", "p-3") // "bg-brand text-white p-3"
//
// A [Merger] takes what a class sets from the stylesheet that the app serves. So it
// knows the project's theme, plugins and own utilities without any settings, works
// for Tailwind 3 and 4, and there is no list of Tailwind's classes to keep up to
// date.
//
// # What goes
//
// A class goes when the ones after it set everything that it sets, under the same
// variants. So "p-4 px-2 py-1" becomes "px-2 py-1", while "px-4 pl-8" stays as it
// is, and so does "p-2 hover:p-4". The others keep their order. The line height
// that comes with a font size goes with it: "text-sm text-[13px]" becomes
// "text-[13px]".
//
// Lists can be merged at once or one after the other, as components do that are
// made of others. The result is the same.
//
// Classes that the stylesheet doesn't have always stay: names for scripts, marks
// such as group and peer, and the classes of other stylesheets. In Tailwind 4 all
// classes stay that aren't utilities, which are those in @layer components, @layer
// base and outside of all layers.
//
// A component such as daisyUI's btn replaces no utilities, and only utilities that
// set all it sets replace it. But components of a kind replace each other, so that
// "btn btn-primary btn-error" becomes "btn btn-error". The stylesheets of Tailwind 3
// have no layers, so there every class that comes before the utilities counts as a
// component. In one of Tailwind 4 with the corrections of `@import "go4wind/fixes.css"`,
// those are the classes in @layer components.
package go4windmerge

import (
	"slices"
	"strings"
	"sync"
)

// A Merger merges the classes of one stylesheet. Several goroutines can use it at
// once. A nil Merger knows no classes, and only leaves out those that are there
// twice.
type Merger struct {
	classes map[string]*class
	numbers int       // how many different things they set
	pool    sync.Pool // of *scratch
}

// New returns a [Merger] for a stylesheet: the finished CSS that the app serves, and
// not the file that Tailwind makes it from. Reading a stylesheet of 100 KB takes
// some milliseconds, so do it once.
func New(css string) *Merger {
	m := &Merger{}
	m.classes, m.numbers = compile(css)
	return m
}

// Merge joins lists of classes and leaves out those that later ones replace.
func (m *Merger) Merge(classes ...string) string {
	s := m.merge(classes)
	defer m.done(s)
	s.out = s.out[:0]
	for _, w := range s.words {
		if w.stays {
			if len(s.out) > 0 {
				s.out = append(s.out, ' ')
			}
			s.out = append(s.out, w.name...)
		}
	}
	if len(classes) == 1 && string(s.out) == classes[0] {
		return classes[0]
	}
	return string(s.out)
}

// A Replaced class is one that Merge leaves out.
type Replaced struct {
	Class string
	By    []string // the later classes that together set what it sets
}

// Explain tells which classes Merge leaves out of the same lists, and which ones
// replace them.
func (m *Merger) Explain(classes ...string) []Replaced {
	s := m.merge(classes)
	defer m.done(s)
	var out []Replaced
	for i, w := range s.words {
		if !w.stays {
			out = append(out, Replaced{w.name, w.reason(s.words[i+1:])})
		}
	}
	return out
}

// scratch is what one call of Merge writes on.
type scratch struct {
	words []word
	later []*class // the classes after a word, the last one first
	left  []*class // those of them that stay
	run   uint32
	set   []uint32        // the last run in which a class set the thing with this number
	names map[string]bool // the later words that the stylesheet doesn't have
	out   []byte
}

type word struct {
	name  string
	class *class // nil if the stylesheet doesn't have it
	stays bool
}

func (m *Merger) merge(classes []string) *scratch {
	if m == nil {
		m = &Merger{}
	}
	s, ok := m.pool.Get().(*scratch)
	if !ok {
		s = &scratch{set: make([]uint32, m.numbers), names: map[string]bool{}}
	}
	for _, list := range classes {
		for name := range strings.FieldsFuncSeq(list, isSpace) {
			s.words = append(s.words, word{name: name, class: m.classes[name]})
		}
	}
	if s.run++; s.run == 0 { // it has been through all numbers
		clear(s.set)
		s.run = 1
	}
	for i := len(s.words) - 1; i >= 0; i-- {
		w := &s.words[i]
		c := w.class
		if c == nil {
			w.stays = !s.names[w.name]
			s.names[w.name] = true
			continue
		}
		w.stays = !slices.Contains(s.later, c) && !(s.may(c) && c.replaced(s.later, s.left))
		if s.later = append(s.later, c); w.stays {
			s.left = append(s.left, c)
		}
		s.add(c)
	}
	return s
}

// isSpace reports whether r separates two names. In a browser only these do. Others are a part
// of a name, such as the no-break space in content-['\u00a0'].
func isSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' }

func (m *Merger) done(s *scratch) {
	if m != nil && len(s.words) <= 1000 { // the room for more isn't worth keeping
		clear(s.words) // keep none of the app's texts
		clear(s.names)
		s.words, s.later, s.left = s.words[:0], s.later[:0], s.left[:0]
		m.pool.Put(s)
	}
}

// add notes what a class sets.
func (s *scratch) add(c *class) {
	for i := range c.sets {
		s.set[c.sets[i].what] = s.run
	}
	for i := range c.vars {
		s.set[c.vars[i].what] = s.run
	}
}

// may reports whether later classes set the same as a class at all. For most
// there are none, so it saves time to ask this first.
func (s *scratch) may(c *class) bool {
	if c.like != 0 || c.stays {
		return c.like != 0
	}
	for i := range c.sets {
		if p := &c.sets[i]; p.needs != 0 && !p.beside && s.set[p.what] != s.run {
			return false
		}
	}
	return true
}

// reason returns the names of the words that replace this one: of the later ones,
// as few as it takes.
func (w *word) reason(later []word) (names []string) {
	var all, left []*class
	for _, o := range later {
		if o.name == w.name {
			return []string{w.name}
		}
		if o.class != nil {
			if all = append(all, o.class); o.stays {
				left = append(left, o.class)
			}
		}
	}
	for _, c := range w.class.replacedBy(all, left) {
		names = append(names, c.name)
	}
	return names
}
