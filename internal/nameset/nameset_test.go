package nameset

import (
	"fmt"
	"slices"
	"sync"
	"testing"
)

// TestSet: names that several goroutines add and remove are in the set as long
// as one of them has them.
func TestSet(t *testing.T) {
	s := New()
	var names []string
	for i := range 1000 {
		names = append(names, fmt.Sprintf("name-%04d", i))
	}
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				s.Add(names)
				s.Remove(names)
			}
			s.Add(names[g*100 : g*100+200])
		}()
	}
	wg.Wait()
	sorted := func() []string {
		got := s.Names()
		slices.Sort(got)
		return got
	}
	if got := sorted(); !slices.Equal(got, names[:900]) {
		t.Errorf("got %d names, %q", len(got), got)
	}
	for g := range 8 {
		s.Remove(names[g*100 : g*100+200])
		if got, want := sorted(), names[min(900, g*100+100):900]; g < 7 && !slices.Equal(got, want) {
			t.Errorf("%d: got %d names, want %d", g, len(got), len(want))
		}
	}
	if got := s.Names(); len(got) > 0 {
		t.Errorf("%q left", got)
	}
}
