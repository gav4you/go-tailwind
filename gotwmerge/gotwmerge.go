// Package gotwmerge leaves out the classes that later ones replace, so that
// "p-2 p-4" becomes "p-4".
//
// Components need that. A button has classes of its own, a page gives it more,
// and which of two that contradict each other wins doesn't depend on their order
// in the page, but on that in the stylesheet:
//
//	m := gotwmerge.New(appCSS)
//	m.Merge("px-4 py-2 bg-brand text-white", "p-3") // "bg-brand text-white p-3"
//
// A Merger takes what a class sets from the stylesheet that the app serves. So it
// knows the project's theme, plugins and own utilities without any settings, works
// for Tailwind 3 and 4, and there is no list of Tailwind's classes to keep up to
// date.
//
// # What goes
//
// A class goes when the ones after it set everything that it sets, under the same
// variants. So "p-4 px-2 py-1" becomes "px-2 py-1", while "px-4 pl-8" stays as it
// is, and so does "p-2 hover:p-4". The others keep their order.
//
// Classes that the stylesheet doesn't have always stay: names for scripts, marks
// such as group and peer, and the classes of other stylesheets. In Tailwind 4 all
// classes stay that aren't utilities, which are those in @layer components, @layer
// base and outside of all layers.
//
// A component such as daisyUI's btn replaces no utilities, and only utilities that
// set all it sets replace it. But components of a kind replace each other, so that
// "btn btn-primary btn-error" becomes "btn btn-error".
package gotwmerge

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
	sizes   sizes
	pool    sync.Pool // of *scratch
}

// New returns a Merger for a stylesheet: the finished CSS that the app serves, and
// not the file that Tailwind makes it from. Reading a stylesheet of 100 KB takes
// some milliseconds, so do it once.
func New(css string) *Merger {
	m := &Merger{}
	m.classes, m.sizes = compile(css)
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
			out = append(out, Replaced{w.name, s.reason(i)})
		}
	}
	return out
}

// scratch is what one call of Merge writes on. The numbers of a class are places in
// its lists. What an earlier call left there has another run, and doesn't count.
type scratch struct {
	words []word
	run   uint32
	given []given  // what the classes further on set, by its number
	read  []uint32 // the variables that they read
	like  []uint32 // the components among them
	out   []byte
}

type word struct {
	name  string
	class *class // nil if the stylesheet doesn't have it
	stays bool
}

// is reports whether two words are the same. Classes are quicker to compare than
// names.
func (w *word) is(other *word) bool {
	return w.class == other.class && (w.class != nil || w.name == other.name)
}

// given is what the classes further on set of one group under one condition.
type given struct {
	run          uint32
	value, depth int32
	sides, fills sides
	by           *class
}

func (m *Merger) merge(classes []string) *scratch {
	var s *scratch
	if m != nil {
		s, _ = m.pool.Get().(*scratch)
	}
	if s == nil {
		s = &scratch{}
		if m != nil {
			s.given, s.read, s.like = make([]given, m.sizes.whats), make([]uint32, m.sizes.names), make([]uint32, m.sizes.likes)
		}
	}
	for _, list := range classes {
		for name := range strings.FieldsSeq(list) {
			w := word{name: name}
			if m != nil {
				w.class = m.classes[name]
			}
			s.words = append(s.words, w)
		}
	}
	s.start()
	for i := len(s.words) - 1; i >= 0; i-- {
		w := &s.words[i]
		again := slices.ContainsFunc(s.words[i+1:], func(o word) bool { return o.is(w) })
		if w.stays = !again && !s.replaced(w.class); w.stays {
			s.add(w.class)
		}
	}
	return s
}

func (m *Merger) done(s *scratch) {
	if m != nil {
		clear(s.words) // keep none of the app's texts
		s.words = s.words[:0]
		m.pool.Put(s)
	}
}

// start begins without any classes.
func (s *scratch) start() {
	if s.run++; s.run == 0 { // it has been through all numbers
		clear(s.given)
		clear(s.read)
		clear(s.like)
		s.run = 1
	}
}

// replaced reports whether the classes further on set all that this one sets.
func (s *scratch) replaced(c *class) bool {
	if c == nil {
		return false
	}
	if c.like != 0 && s.like[c.like] == s.run {
		return true
	}
	if c.stays {
		return false
	}
	left, off := false, false
	for i := range c.sets {
		p, g := &c.sets[i], &s.given[c.sets[i].what]
		var by sides
		if g.run == s.run && g.depth <= p.depth {
			by = g.sides
			if p.beside {
				by |= g.fills
			}
			if p.open && by != 0 && g.value != p.value && g.by != nil && g.by.feeds(c) {
				by = 0 // they work together, as "scale-3d scale-50"
			}
			off = off || g.value == none
		}
		if p.needs&^by != 0 {
			if !p.beside {
				return false
			}
			left = true
		}
	}
	if left && !off {
		return false
	}
	for i := range c.vars {
		if v := &c.vars[i]; s.read[v.name] == s.run && s.given[v.what].run != s.run {
			return false
		}
	}
	return true
}

// feeds reports whether a class sets a variable that another one takes from it.
func (c *class) feeds(other *class) bool {
	for _, sets := range [...][]setting{c.vars, c.sets} {
		for i := range sets {
			if sets[i].name != 0 && slices.Contains(other.takes, sets[i].name) {
				return true
			}
		}
	}
	return false
}

// add notes what a class sets that stays.
func (s *scratch) add(c *class) {
	if c == nil {
		return
	}
	s.like[c.like] = s.run
	for _, name := range c.reads {
		s.read[name] = s.run
	}
	for _, sets := range [...][]setting{c.sets, c.vars} {
		for i := range sets {
			p := &sets[i]
			g := &s.given[p.what]
			if p.what == 0 || g.run == s.run && g.depth < p.depth {
				continue
			}
			if g.run != s.run || g.depth > p.depth {
				*g = given{run: s.run, depth: p.depth}
			}
			g.fills = (g.fills | p.fills).with()
			if p.gives != 0 {
				g.sides, g.value, g.by = (g.sides | p.gives).with(), p.value, c
			}
		}
	}
}

// reason returns the classes that replace the one at i: of those further on, as
// few as it takes.
func (s *scratch) reason(i int) (by []string) {
	w := &s.words[i]
	later := slices.DeleteFunc(slices.Clone(s.words[i+1:]), func(o word) bool { return !o.stays })
	for n := 0; n < len(later); {
		fewer := slices.Delete(slices.Clone(later), n, n+1)
		s.start()
		again := false
		for _, o := range slices.Backward(fewer) {
			again = again || o.is(w)
			s.add(o.class)
		}
		if again || s.replaced(w.class) {
			later = fewer
		} else {
			n++
		}
	}
	for _, o := range later {
		by = append(by, o.name)
	}
	return by
}
