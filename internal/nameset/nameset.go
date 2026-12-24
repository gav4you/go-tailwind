// Package nameset has a set of names that come and go with the files or lines
// they are in.
package nameset

import (
	"hash/maphash"
	"sync"
)

// A Set holds names, and how often each was added. Several goroutines can use it
// at once.
type Set struct {
	seed  maphash.Seed
	parts [parts]part
}

// The names are in several maps, so that goroutines seldom wait for each other.
const parts = 64

type part struct {
	mu    sync.Mutex
	count map[string]int
}

// New returns an empty Set.
func New() *Set {
	s := &Set{seed: maphash.MakeSeed()}
	for i := range s.parts {
		s.parts[i].count = map[string]int{}
	}
	return s
}

// Add adds names. One that is added twice has to be removed twice.
func (s *Set) Add(names []string) {
	for _, name := range names {
		p := s.part(name)
		p.mu.Lock()
		p.count[name]++
		p.mu.Unlock()
	}
}

// Remove removes names that were added.
func (s *Set) Remove(names []string) {
	for _, name := range names {
		p := s.part(name)
		p.mu.Lock()
		if p.count[name]--; p.count[name] == 0 {
			delete(p.count, name)
		}
		p.mu.Unlock()
	}
}

func (s *Set) part(name string) *part {
	return &s.parts[maphash.String(s.seed, name)%parts]
}

// Names returns the names in the set, in no order.
func (s *Set) Names() []string {
	n := 0
	for i := range s.parts {
		n += len(s.parts[i].count)
	}
	names := make([]string, 0, n)
	for i := range s.parts {
		p := &s.parts[i]
		p.mu.Lock()
		for name := range p.count {
			names = append(names, name)
		}
		p.mu.Unlock()
	}
	return names
}
