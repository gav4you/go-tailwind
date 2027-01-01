package go4wind

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/notify"
)

// Event is one build of [Watch].
type Event struct {
	// Result is the current stylesheet. When Err is set it is the last one
	// that built, with an empty CSS if none has yet.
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

// Watch looks at the files as soon as the system tells it that something changed. It also
// looks when nobody told it anything, because the system doesn't know of every change: on
// network drives, in some containers and in WSL.
const (
	pace = 100 * time.Millisecond // the time between two looks

	// calm is the time between two looks as long as the system told of every change, and
	// calmSearch the time between two searches.
	calm       = 2 * time.Second
	calmSearch = time.Minute

	// When something changed, Watch looks again after a short pause, until
	// nothing moves any more: editors put a new file in the place of the old,
	// and tools write many at once. A file that was just emptied counts as
	// moving, because that is how most programs begin to save, and on a busy
	// machine the text can take longer than a pause to follow. So does one
	// that changed while it was read.
	pause     = 25 * time.Millisecond
	maxPauses = 20

	// While nothing changes, looking at the files takes at most one part in
	// share of the time, and so does searching everywhere for new ones.
	share = 50

	// When the system keeps telling about other files, Watch stops listening between two
	// looks, for this long times the number of such looks in a row, up to pace.
	noise = 10 * time.Millisecond
)

var after = time.After // tests replace it, to wait for the system alone

// rest is the time to wait after a look or a search that took this long. It
// has an upper limit, because one can also take long only once, when the
// computer is busy or goes to sleep in the middle of it.
func rest(took, least, most time.Duration) time.Duration {
	return min(max(share*took, least), most)
}

// Watch is the function [Watch] on this [Builder]. Build can be called at the
// same time, for example to serve the stylesheet: the two share their work,
// and fn still hears of every change that Build was the first to see.
func (b *Builder) Watch(ctx context.Context, fn func(Event)) error {
	if err := b.o.check(); err != nil {
		return err
	}
	b.addWatcher(1)
	defer b.addWatcher(-1)
	w := watcher{b: b, system: notify.New(ctx)}
	if w.system != nil {
		w.news = w.system.C
		defer w.system.Close()
	}
	for ctx.Err() == nil {
		w.search()
		e, report, wait := w.look()
		if report {
			fn(e)
		}
		if w.follow() {
			wait = pause // something can have changed until now
		}
		w.wait(ctx, wait)
	}
	return nil
}

// wait waits for the next look: this long, or until the system tells that something
// changed.
func (w *watcher) wait(ctx context.Context, d time.Duration) {
	sleep := func(d time.Duration, news <-chan struct{}) {
		select {
		case <-ctx.Done():
		case <-after(d):
		case <-news:
			w.told = true
		}
	}
	deaf := min(w.deaf, d)
	sleep(deaf, nil)
	sleep(d-deaf, w.news)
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
	unread  int             // Builder.unread then
	pauses  int
	took    time.Duration // for the updates since the last event
	rev     int           // the update that the last event reported
	failed  string        // and its error

	system *notify.Listener // which tells about changes, or nil
	news   <-chan struct{}  // from it
	stale  bool             // the files can be others than those that it listens to
	all    bool             // it listens to all of them
	fresh  bool             // only since the last look, or that has files of a new search or of names that lead to others
	told   bool             // it told about a change since the last look
	idle   int              // how many looks in a row it asked for although nothing had changed
	deaf   time.Duration    // how long nobody listens to it after this look
	heard  bool             // it told of a change that a look found then
	missed bool             // it did not tell of one

	searched time.Time // when the last search began
	wanted   bool      // something changed since then
}

// isCalm reports whether the system tells of every change, as far as one can see.
func (w *watcher) isCalm() bool { return w.all && w.heard && !w.missed }

// search searches for new files if it is time to. That can take a while in a
// large tree, so a Build is not kept waiting meanwhile.
func (w *watcher) search() {
	b := w.b
	start := time.Now()
	if start.Before(w.next) {
		return
	}
	b.mu.Lock()
	find, last := b.find, b.found
	if find == nil || last == nil {
		b.mu.Unlock()
		return
	}
	if w.isCalm() && last.scan != nil && start.Before(w.searched.Add(calmSearch)) && !(w.wanted && last.namesChanged(w.searched)) {
		w.wanted = false
		b.mu.Unlock()
		return
	}
	before := *last
	before.folders = maps.Clone(last.folders) // a Build changes them
	b.mu.Unlock()

	f, err := before.again(b.o.Dir, find)
	w.searched, w.wanted, w.next = start, false, start.Add(rest(time.Since(start), time.Second, time.Minute))
	b.mu.Lock()
	defer b.mu.Unlock()
	if err == nil && b.found == last { // or a Build has searched since
		b.found, b.scan = f, f.scan
		w.fresh = w.fresh || !slices.Equal(f.files, last.files)
	}
}

// look looks at the files and builds if any changed. It returns the event, if
// there is one to report, and how long to wait before the next look.
func (w *watcher) look() (e Event, report bool, wait time.Duration) {
	b := w.b
	b.mu.Lock()
	defer b.mu.Unlock()
	w.listen()
	l := b.look(false)
	w.fresh = w.fresh || !slices.Equal(l.names, w.last.names)
	if w.moved(l) && w.started && w.pauses < maxPauses {
		w.pauses, w.deaf = w.pauses+1, pause
		return e, false, pause
	}

	start := time.Now()
	b.update(l)
	w.took += time.Since(start)
	e = Event{Result: b.res, Err: b.err(), Took: w.took}
	failed := ""
	if e.Err != nil {
		failed = e.Err.Error()
	}
	if w.started {
		e.Changed = b.changedSince(w.rev)
	}
	report = !w.started || len(e.Changed) > 0 || failed != w.failed
	if report && w.pauses < maxPauses {
		// A file that moved since the look may have been read when it was half
		// written. One that cannot be read may be locked by the program that
		// saves it.
		moved := w.moved(b.look(false))
		var pathErr *fs.PathError
		locked := b.unread > w.unread || failed != w.failed && errors.As(e.Err, &pathErr)
		if w.started && (moved || locked) {
			w.pauses, w.deaf = w.pauses+1, pause
			return e, false, pause
		}
	}
	wait = w.settle(l)
	w.started, w.rev, w.failed = true, b.rev, failed
	w.pauses, w.took, w.empty, w.unread = 0, 0, w.last.empty(), b.unread
	return e, report, wait
}

// listen takes what the system told until now.
func (w *watcher) listen() {
	select {
	case <-w.news:
		w.told = true
	default:
	}
}

// settle ends a look after which nothing moves any more. It returns how long to wait
// before the next one.
func (w *watcher) settle(l listing) (wait time.Duration) {
	w.listen()
	told, changed := w.told, w.pauses > 0
	switch {
	case w.fresh || !w.all:
	case changed && told:
		w.heard = true
	case changed:
		w.missed = true
	}
	w.idle, w.deaf = w.idle+1, 0
	if changed || !told {
		w.idle = 0
	} else if w.idle > 1 { // the first can be for the stylesheet, which fn has written
		w.deaf = rest(l.took+w.took, min(time.Duration(w.idle)*noise, pace), time.Second)
	}
	if !w.started || changed || told {
		w.stale, w.wanted = true, true
	}
	w.told, w.fresh = false, false

	wait = rest(l.took, pace, time.Second)
	if w.isCalm() {
		wait = calm
		due := time.Until(w.next)
		if f := w.b.found; w.wanted && due <= 0 && f != nil && f.scan != nil {
			w.wanted = f.namesChanged(w.searched) // most often not, and then this look is enough
		}
		if w.wanted {
			wait = min(wait, max(0, due))
		}
	}
	return wait
}

// follow has the system tell about the files of the last look. It reports whether that is
// more than before.
func (w *watcher) follow() (isNew bool) {
	if w.system == nil || !w.stale {
		return false
	}
	w.b.mu.Lock()
	files := w.b.toFollow(w.last)
	w.b.mu.Unlock()
	w.all, isNew = w.system.Follow(files)
	w.stale, w.fresh = false, w.fresh || isNew
	return isNew
}

// toFollow returns the files of a listing and the folders in which others can come to
// them.
func (b *Builder) toFollow(l listing) notify.Files {
	f := notify.Files{Tree: b.o.Dir}
	folders := map[string]bool{}
	add := func(folder string) {
		if !folders[folder] {
			folders[folder] = true
			f.Folders = append(f.Folders, folder)
		}
	}
	for _, list := range [][]entry{l.content, l.deps, l.sources} {
		for _, e := range list {
			path := jsmodule.OnDisk(filepath.FromSlash(e.path))
			if e.size >= 0 && !endsInSlash(path) {
				f.Files = append(f.Files, path)
			}
			add(filepath.Dir(path))
		}
	}
	add(b.o.Dir)
	if b.found != nil {
		for folder := range b.found.folders {
			add(folder)
		}
	}
	if b.found != nil && b.found.scan != nil {
		for folder := range b.found.scan.Folders() {
			add(folder)
		}
	}
	return f
}

// moved reports whether the files are not as they were at the last look, or
// one was just emptied.
func (w *watcher) moved(l listing) bool {
	moved := !l.equal(w.last)
	for file := range l.empty() {
		moved = moved || !w.empty[file]
	}
	w.last = l
	return moved
}
