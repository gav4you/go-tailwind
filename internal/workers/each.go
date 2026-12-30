package workers

import (
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/gav4you/go4wind/internal/crash"
)

// Each calls fn with each number below n, on as many goroutines as there are processors to
// run them.
func Each(n int, fn func(i int)) { Begin(min(runtime.GOMAXPROCS(0), n)-1, n, fn).Join() }

// Shared is what several goroutines do together.
type Shared struct {
	n     int
	fn    func(i int)
	next  atomic.Int64
	busy  sync.WaitGroup
	crash firstCrash
}

// Begin begins to call fn with each number below n, on that many goroutines.
func Begin(workers, n int, fn func(i int)) *Shared {
	w := &Shared{n: n, fn: fn}
	for range workers {
		w.busy.Add(1)
		go func() {
			defer w.busy.Done()
			w.help()
		}()
	}
	return w
}

func (w *Shared) help() {
	defer w.crash.catch()
	for i := int(w.next.Add(1)) - 1; i < w.n; i = int(w.next.Add(1)) - 1 {
		w.fn(i)
	}
}

// Join helps with what is left, and returns when all of it is done.
func (w *Shared) Join() {
	w.help()
	w.busy.Wait()
	w.crash.goOn()
}

// firstCrash is the first panic of several goroutines. A program can only catch what panics on its
// own goroutine, and anywhere else that ends it. So a panic goes on where the work was given out.
type firstCrash struct{ first atomic.Pointer[any] }

// catch is for a defer statement.
func (c *firstCrash) catch() {
	if r := recover(); r != nil {
		r = crash.Keep(r)
		c.first.CompareAndSwap(nil, &r)
	}
}

func (c *firstCrash) goOn() {
	if r := c.first.Load(); r != nil {
		panic(*r)
	}
}
