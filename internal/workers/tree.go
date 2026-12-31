// Package workers does work on several goroutines.
package workers

import (
	"runtime"
	"sync"
)

// enough is how many items have to wait before another goroutine helps. To wake one up can
// take as long as to look into several folders.
const enough = 8

// Tree calls visit with an item, with those that it returns, and so on, for several of them
// at a time. It returns when nothing is left.
func Tree[T any](first T, visit func(item T) []T) {
	t := &tree[T]{visit: visit, items: []T{first}}
	t.change.L = &t.mu
	t.work()
	t.crash.goOn()
}

type tree[T any] struct {
	visit func(item T) []T

	mu      sync.Mutex
	change  sync.Cond // there are more items, or nothing is left
	items   []T
	busy    int // how many goroutines have an item, and may find others
	helpers int // how many there are besides the first

	crash firstCrash
}

func (t *tree[T]) work() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for {
		for len(t.items) == 0 && t.busy > 0 {
			t.change.Wait()
		}
		last := len(t.items) - 1
		if last < 0 {
			t.change.Broadcast()
			return
		}
		item := t.items[last]
		t.items = t.items[:last]
		t.busy++
		t.mu.Unlock()
		more := t.look(item)
		t.mu.Lock()
		t.busy--
		t.items = append(t.items, more...)
		for range last + len(more) - 1 { // this goroutine takes one of them
			t.change.Signal()
		}
		for len(t.items) > enough && t.helpers < runtime.GOMAXPROCS(0)-1 {
			t.helpers++
			go t.work()
		}
	}
}

func (t *tree[T]) look(item T) []T {
	defer t.crash.catch()
	return t.visit(item)
}
