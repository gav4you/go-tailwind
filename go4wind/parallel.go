package go4wind

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// parallel calls fn with each number below n, on as many goroutines as there are
// processors to run them.
func parallel(n int, fn func(i int)) {
	beginWork(min(runtime.GOMAXPROCS(0), n)-1, n, fn).join()
}

// sharedWork is what several goroutines do together.
type sharedWork struct {
	n    int
	fn   func(i int)
	next atomic.Int64
	busy sync.WaitGroup
}

// beginWork begins to call fn with each number below n, on that many goroutines.
func beginWork(workers, n int, fn func(i int)) *sharedWork {
	w := &sharedWork{n: n, fn: fn}
	for range workers {
		w.busy.Add(1)
		go func() {
			defer w.busy.Done()
			w.help()
		}()
	}
	return w
}

func (w *sharedWork) help() {
	for i := int(w.next.Add(1)) - 1; i < w.n; i = int(w.next.Add(1)) - 1 {
		w.fn(i)
	}
}

// join helps with what is left, and returns when all of it is done.
func (w *sharedWork) join() {
	w.help()
	w.busy.Wait()
}
