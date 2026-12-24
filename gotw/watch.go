package gotw

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"time"
)

// Event is one build of Watch.
type Event struct {
	// Result is the current stylesheet. When Err is set it is the last one
	// that built, empty if none has yet.
	Result
	// Err is why this build failed. Watch goes on, and builds again at the
	// next save.
	Err error
	// Changed lists the files added, edited or removed since the last event,
	// in order: content files, the config, the input CSS and what it imports,
	// and what decides which libraries there are, such as go.mod, as absolute
	// slash-separated paths. It is nil for the first event.
	Changed []string
	// Took is how long the build took.
	Took time.Duration
}

// Watch builds the stylesheet and calls fn, and again each time the config,
// the input CSS, a file it imports or a content file is saved, until ctx is
// done.
//
// fn is called for every build, one at a time and in order, from the
// goroutine that called Watch: also for one that failed, and for a save that
// left the stylesheet as it was. A failed build does not end Watch, even if
// it is the first: it builds again once a file is saved. Watch itself writes
// no files and prints nothing.
//
// It returns nil once ctx is done, and an error at once if o has a mistake
// that no edit can put right, such as an unknown plugin.
func Watch(ctx context.Context, o Options, fn func(Event)) error {
	return NewBuilder(o).Watch(ctx, fn)
}

// Watch looks at the files instead of asking the system for notifications:
// those need different code on each system, and do not come through
// everywhere (network drives, containers, WSL).
const (
	pace = 100 * time.Millisecond // the time between two looks

	// When something changed, Watch looks again after a short pause, until
	// nothing moves any more: editors put a new file in the place of the old,
	// and tools write many at once. A file that was just emptied counts as
	// moving, because that is how most programs begin to save, and on a busy
	// machine the text can take longer than a pause to follow.
	pause     = 25 * time.Millisecond
	maxPauses = 20

	// While nothing changes, looking at the files takes at most one part in
	// share of the time, and so does searching everywhere for new ones.
	share = 50
)

// Watch is the function Watch on this Builder. Build can be called at the
// same time, for example to serve the stylesheet: the two share their work,
// and fn still hears of every change that Build was the first to see.
func (b *Builder) Watch(ctx context.Context, fn func(Event)) error {
	if err := b.o.check(); err != nil {
		return err
	}
	b.addWatcher(1)
	defer b.addWatcher(-1)
	w := watcher{b: b}
	for ctx.Err() == nil {
		w.search()
		e, report, wait := w.look()
		if report {
			fn(e)
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
	return nil
}

func (b *Builder) addWatcher(n int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.watchers += n
}

// watcher is one call of Watch.
type watcher struct {
	b       *Builder
	started bool      // the first event was reported
	next    time.Time // when to search for new files again
	last    listing
	empty   map[string]bool // the files that were empty at the last update
	pauses  int
	rev     int    // the update that the last event reported
	failed  string // and its error
}

// search searches for new files if it is time to. That can take a while in a
// large tree, so a Build is not kept waiting meanwhile.
func (w *watcher) search() {
	b := w.b
	start := time.Now()
	if start.Before(w.next) {
		return
	}
	b.mu.Lock()
	cfg, last := b.cfg, b.found
	if cfg == nil || last == nil {
		b.mu.Unlock()
		return
	}
	f := &found{files: last.files, folders: maps.Clone(last.folders)}
	b.mu.Unlock()

	f, err := f.again(b.o.Dir, cfg.Content)
	w.next = start.Add(max(10*pace, share*time.Since(start)))
	b.mu.Lock()
	defer b.mu.Unlock()
	if err == nil && b.found == last { // or a Build has searched since
		b.found = f
	}
}

// look looks at the files and builds if any changed. It returns the event, if
// there is one to report, and how long to wait before the next look.
func (w *watcher) look() (e Event, report bool, wait time.Duration) {
	b := w.b
	b.mu.Lock()
	defer b.mu.Unlock()
	l := b.look(false)
	moved := !l.equal(w.last)
	for file := range l.empty() {
		moved = moved || !w.empty[file]
	}
	w.last = l
	if w.started && moved && w.pauses < maxPauses {
		w.pauses++
		return e, false, pause
	}

	start := time.Now()
	w.last = b.update(l)
	w.empty = w.last.empty()
	e = Event{Result: b.res, Err: b.err(), Took: time.Since(start)}
	failed := ""
	if e.Err != nil {
		failed = e.Err.Error()
	}
	// A file that cannot be read may be locked by the program that saves it.
	var pathErr *fs.PathError
	if w.started && failed != w.failed && errors.As(e.Err, &pathErr) && w.pauses < maxPauses {
		w.pauses++
		return e, false, pause
	}
	w.pauses = 0
	if w.started {
		e.Changed = b.changedSince(w.rev)
	}
	report = !w.started || len(e.Changed) > 0 || failed != w.failed
	w.started, w.rev, w.failed = true, b.rev, failed
	return e, report, max(pace, share*l.took)
}
