package go4wind

import (
	"runtime"
	"slices"
	"sync/atomic"
	"time"

	"github.com/gav4you/go4wind/internal/workers"
	"github.com/gav4you/go4wind/tailwind4"
)

// A plugin can take a second to load, and JavaScript uses one processor for that. This
// file finds and reads the content files meanwhile, for the first build with Tailwind 4.

// aheadReader reads content files before it is known which of them count.
type aheadReader struct {
	sources   []tailwind4.Source // where it looks for them
	since     time.Time
	content   content // gets the names in them
	isStopped atomic.Bool

	hasFound chan bool // closed after the search, which fills the next ones
	found    *found
	paths    []string
	read     []*source // or nil, for each path
	reading  *workers.Shared

	files map[string]*source // those that it has read, after finish
}

// readAhead begins to read the files that sources name.
func (b *Builder) readAhead(sources []tailwind4.Source) {
	processors := runtime.GOMAXPROCS(0) - 1 // one is for the plugins
	if b.ahead != nil || b.content != nil || b.o.Candidates != nil || processors < 1 {
		return
	}
	r := &aheadReader{sources: withoutProgram(sources), since: clock(), content: b.o.newContent4(), hasFound: make(chan bool)}
	b.ahead = r
	go func() {
		defer close(r.hasFound)
		r.found, _ = search(func() (*found, error) { return findFiles(r.sources) })
		r.paths = slices.Clone(r.found.files)
		r.read = make([]*source, len(r.paths))
		r.reading = workers.Begin(processors, len(r.paths), func(i int) {
			if r.isStopped.Load() {
				return
			}
			s := &source{}
			if text, _, err := s.refresh(stat(r.paths[i])); err == nil {
				b.setNames(r.content, s, text)
				r.read[i] = s
			}
		})
	}()
}

// take returns the files that the search found, if it was for these sources and would find
// the same now.
func (r *aheadReader) take(sources []tailwind4.Source) *found {
	if r == nil || !slices.Equal(sources, r.sources) {
		return nil
	}
	<-r.hasFound
	if r.found.scan == nil || r.found.namesChanged(r.since) || r.found.ignore.isOld() {
		return nil
	}
	return r.found
}

// finish waits until all files are read.
func (r *aheadReader) finish() {
	<-r.hasFound
	r.reading.Join()
	r.files = map[string]*source{}
	for i, s := range r.read {
		if s != nil {
			r.files[r.paths[i]] = s
		}
	}
}

// stop is for a stylesheet that can't be built.
func (r *aheadReader) stop() {
	if r != nil {
		r.isStopped.Store(true)
		r.finish()
	}
}
