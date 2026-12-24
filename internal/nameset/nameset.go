// Package nameset keeps the class names in the files of a project up to date
// while the files are edited.
package nameset

import (
	"hash/maphash"
	"iter"
	"sync"
	"sync/atomic"
)

// A Set has the names in a number of files. Several goroutines can use it at
// once, for different files.
type Set struct {
	mu    sync.Mutex
	files map[string][]*item // the names or words of each file, each once
	names *table
}

// New returns an empty Set.
func New() *Set { return &Set{files: map[string][]*item{}, names: newTable()} }

// Set records the names in a file, in place of those that it had before. The
// same name can come again and again.
func (s *Set) Set(file string, names iter.Seq[string]) {
	release(s.swap(file, s.names.use(names, nil)))
}

// Remove forgets a file.
func (s *Set) Remove(file string) { release(s.swap(file, nil)) }

// Names returns the names in all files, in no order.
func (s *Set) Names() []string { return s.names.all() }

// swap returns what a file had before.
func (s *Set) swap(file string, items []*item) []*item {
	s.mu.Lock()
	defer s.mu.Unlock()
	last := s.files[file]
	if s.files[file] = items; items == nil {
		delete(s.files, file)
	}
	return last
}

// Words finds the names in files that have the same words again and again. It
// looks for names only once in each word.
type Words struct {
	set   *Set
	words *table
	find  func(word string) iter.Seq[string]
}

// Words returns a Words for a Set. find goes through the names in a word.
func (s *Set) Words(find func(word string) iter.Seq[string]) *Words {
	return &Words{s, newTable(), find}
}

// Set records the words in a file, in place of what the Set had for it before.
// If find panics, nothing changes.
func (w *Words) Set(file string, words iter.Seq[string]) {
	release(w.set.swap(file, w.words.use(words, func(word *item) {
		word.names = w.set.names.use(w.find(word.text), nil)
	})))
}

// A table has the words or the names that are in use.
type table struct {
	seed maphash.Seed
	// Several maps, so that goroutines seldom wait for each other.
	parts [64]struct {
		mu    sync.Mutex
		items map[string]*item
	}
	readers sync.Pool // of *reader
}

func newTable() *table {
	t := &table{seed: maphash.MakeSeed()}
	for i := range t.parts {
		t.parts[i].items = map[string]*item{}
	}
	return t
}

// An item is a word or a name.
type item struct {
	text  string
	table *table
	uses  atomic.Int64 // how many files or words have it; at 0 it is gone for good
	names []*item      // those in a word
}

// use counts one more use, unless the item is gone.
func (i *item) use() bool {
	for n := i.uses.Load(); n > 0; n = i.uses.Load() {
		if i.uses.CompareAndSwap(n, n+1) {
			return true
		}
	}
	return false
}

// release counts one use less for each item.
func release(items []*item) {
	for _, i := range items {
		if i.uses.Add(-1) > 0 {
			continue
		}
		p := &i.table.parts[i.table.part(i.text)]
		p.mu.Lock()
		if p.items[i.text] == i {
			delete(p.items, i.text)
		}
		p.mu.Unlock()
		release(i.names)
	}
}

// A reader remembers the items that a goroutine has used, so that it seldom has
// to look in the maps of all goroutines.
type reader struct {
	known map[string]int // the index in items
	items []known
	lists int // how many it has made
}

type known struct {
	*item
	list int // the last one with the item
}

// use returns the items for a number of texts, each item once, with one more
// use. It calls add for the new ones.
func (t *table) use(texts iter.Seq[string], add func(*item)) (items []*item) {
	r, ok := t.readers.Get().(*reader)
	if !ok {
		r = &reader{known: map[string]int{}}
	}
	r.lists++
	done := false
	defer func() {
		if !done { // a panic
			release(items)
		}
	}()
	for text := range texts {
		n, ok := r.known[text]
		if ok && r.items[n].list == r.lists {
			continue
		}
		if ok && r.items[n].use() {
			r.items[n].list = r.lists
			items = append(items, r.items[n].item)
			continue
		}
		item, isNew := t.item(text)
		items = append(items, item)
		if isNew && add != nil {
			add(item)
		}
		if !ok {
			n = len(r.items)
			r.known[item.text] = n
			r.items = append(r.items, known{})
		}
		r.items[n] = known{item, r.lists}
	}
	done = true
	t.readers.Put(r)
	return items
}

// item returns the item for a text, with one more use, and whether it is a new
// one.
func (t *table) item(text string) (i *item, isNew bool) {
	p := &t.parts[t.part(text)]
	p.mu.Lock()
	defer p.mu.Unlock()
	if i := p.items[text]; i != nil && i.use() {
		return i, false
	}
	// The copy lets go of the rest of the file.
	i = &item{text: string([]byte(text)), table: t}
	i.uses.Store(1)
	p.items[i.text] = i
	return i, true
}

func (t *table) part(text string) uint64 {
	return maphash.String(t.seed, text) % uint64(len(t.parts))
}

// all returns the texts of the items, in no order.
func (t *table) all() []string {
	n := 0
	for i := range t.parts {
		p := &t.parts[i]
		p.mu.Lock()
		n += len(p.items)
		p.mu.Unlock()
	}
	texts := make([]string, 0, n)
	for i := range t.parts {
		p := &t.parts[i]
		p.mu.Lock()
		for text := range p.items {
			texts = append(texts, text)
		}
		p.mu.Unlock()
	}
	return texts
}
