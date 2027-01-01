package workers

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type node struct {
	below  []*node
	visits atomic.Int32
}

// TestTree: each item of a tree is visited once, and all of them before Tree returns.
func TestTree(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
	rnd := rand.New(rand.NewPCG(1, 2))
	for round := range 2000 {
		runtime.GOMAXPROCS(1 + round%8)
		all := []*node{{}}
		for range rnd.IntN(200) {
			n := &node{}
			above := all[rnd.IntN(len(all))]
			if round%5 == 0 {
				above = all[len(all)-1] // one below the other
			}
			above.below = append(above.below, n)
			all = append(all, n)
		}
		Tree(all[0], func(n *node) []*node {
			n.visits.Add(1)
			return n.below
		})
		for i, n := range all {
			if got := n.visits.Load(); got != 1 {
				t.Fatalf("round %d: item %d of %d has %d visits", round, i, len(all), got)
			}
		}
	}
}

// TestTreeHelpers: many items are visited several at a time, also when the others have waited
// for them, and a few by one goroutine.
func TestTreeHelpers(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(4))
	for _, c := range []struct{ first, then, atOnce int32 }{{0, enough, 1}, {0, 100, 4}, {100, 100, 4}} {
		var now, most atomic.Int32
		Tree("root", func(item string) []string {
			switch item {
			case "root":
				return append([]string{"slow"}, make([]string, c.first)...)
			case "slow":
				if c.first > 0 {
					time.Sleep(50 * time.Millisecond) // the others have nothing left then
				}
				return strings.Split(strings.Repeat("counts ", int(c.then)-1)+"counts", " ")
			case "counts":
				n := now.Add(1)
				for m := most.Load(); m < n && !most.CompareAndSwap(m, n); m = most.Load() {
				}
				time.Sleep(time.Millisecond)
				now.Add(-1)
			}
			return nil
		})
		if got := most.Load(); got != c.atOnce {
			t.Errorf("%d items after %d: %d at a time, want %d", c.then, c.first, got, c.atOnce)
		}
	}
}

// TestCrash: a panic on one of the goroutines goes on where the work was given out, and there it
// can be caught.
func TestCrash(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(4))
	crashed := func(work func()) (why any) {
		defer func() { why = fmt.Sprint(recover()) }()
		work()
		return nil
	}
	const n = 100
	for bad := range n {
		var visits atomic.Int32
		visit := func(i int) {
			visits.Add(1)
			if time.Sleep(10 * time.Microsecond); i == bad {
				panic("oh")
			}
		}
		if got := crashed(func() { Each(n, visit) }); got != "oh" || visits.Load() != n {
			t.Errorf("Each at %d: %v after %d visits", bad, got, visits.Load())
		}
		visits.Store(0)
		tree := func(i int) (below []int) {
			if i == -1 {
				for i := range n {
					below = append(below, i)
				}
				return below
			}
			visit(i)
			return nil
		}
		if got := crashed(func() { Tree(-1, tree) }); got != "oh" || visits.Load() != n {
			t.Errorf("Tree at %d: %v after %d visits", bad, got, visits.Load())
		}
	}
}
