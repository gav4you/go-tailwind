package gotw

import (
	"fmt"
	"hash/maphash"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/gav4you/go-tailwind/tailwind"
)

// Builder builds one stylesheet again and again while its files are edited.
// Each Build looks at the config, the input CSS and the content files, and
// redoes only what changed since the one before. The stylesheet is always
// the one a clean build of the same files gives, byte for byte.
//
// A Builder is safe for concurrent use, and there is nothing to close.
type Builder struct {
	o  Options
	mu sync.Mutex

	config  deps // the files cfg was read from
	cfg     *tailwind.Config
	cfgErr  error
	input   deps // the files css was read from
	css     string
	cssErr  error
	content map[string]*source // the content files as last read
	cands   map[string]map[string]bool

	dirty   bool // the files changed since res was built
	res     Result
	err     error
	rev     int            // counts the updates
	changed map[string]int // the rev of each file's last change
}

// NewBuilder returns a Builder for o. It reads nothing before the first Build
// or Watch.
func NewBuilder(o Options) *Builder {
	if o.Dir == "" {
		o.Dir = "."
	}
	o.Dir = absPath(o.Dir)
	if o.ConfigPath != "" {
		o.ConfigPath = absPath(o.ConfigPath)
	}
	if o.Input != "" {
		o.Input = absPath(o.Input)
	}
	return &Builder{o: o, dirty: true, content: map[string]*source{}, cands: map[string]map[string]bool{}, changed: map[string]int{}}
}

func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// Build brings the stylesheet up to date with the files on disk and returns
// it. If none of them changed, that is the result of the last build. With an
// error, the Result is the last one that built, empty before the first.
func (b *Builder) Build() (Result, error) {
	if err := b.o.check(); err != nil {
		return Result{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.update()
	return b.res, b.err
}

// update reads the files that changed and, if any did, builds again.
func (b *Builder) update() {
	files, err := b.load()
	if err == nil && !b.dirty {
		return
	}
	var out string
	if err == nil {
		err = guard(func() (err error) {
			out, err = b.o.run(b.cfg, b.css, b.candidates())
			return err
		})
	}
	b.err = err
	if err == nil {
		b.dirty = false
		b.res = Result{CSS: out, Files: files, Candidates: len(b.candidates())}
	}
}

// load brings the config, the input CSS and the candidates up to date with
// the files, and returns the content files.
func (b *Builder) load() ([]string, error) {
	b.rev++
	if b.config == nil || b.config.changed(b.note) {
		b.config = deps{}
		b.cfgErr = guard(func() (err error) {
			b.cfg, err = b.o.loadConfig(b.config.read)
			return err
		})
	}
	if b.cfgErr != nil {
		return nil, b.cfgErr
	}
	if b.input == nil || b.input.changed(b.note) {
		b.input = deps{}
		b.css, b.cssErr = b.o.loadInput(b.input.read)
		for f := range b.input {
			b.note(f)
		}
	}
	if b.cssErr != nil {
		return nil, b.cssErr
	}
	if b.o.Candidates != nil {
		return nil, nil
	}
	files, err := tailwind.GlobFiles(b.o.Dir, b.cfg.Content)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		s := b.content[f]
		if s == nil {
			s = &source{}
		}
		_, changed, err := s.refresh(f)
		if err != nil {
			return nil, err
		}
		if !changed {
			continue
		}
		set, err := tailwind.ExtractFiles(b.cfg, []string{f})
		if err != nil {
			return nil, err
		}
		b.content[f], b.cands[f] = s, set
		b.note(f)
	}
	for f := range b.content {
		if _, ok := slices.BinarySearch(files, f); !ok {
			delete(b.content, f)
			delete(b.cands, f)
			b.note(f)
		}
	}
	return files, nil
}

func (b *Builder) candidates() []string {
	if b.o.Candidates != nil {
		return b.o.Candidates
	}
	set := map[string]bool{}
	for _, s := range b.cands {
		for c := range s {
			set[c] = true
		}
	}
	out := make([]string, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	return out
}

// note records that a file changed.
func (b *Builder) note(file string) {
	b.dirty = true
	b.changed[filepath.ToSlash(file)] = b.rev
}

// changedSince lists the files that changed after rev, in order.
func (b *Builder) changedSince(rev int) []string {
	var out []string
	for f, r := range b.changed {
		if r > rev {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return out
}

// guard runs fn and returns a panic in it (input the Go ports refuse) as an
// error.
func guard(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("gotw: %v", r)
		}
	}()
	return fn()
}

// source is a file as it was last read.
type source struct {
	size    int64
	mod     time.Time
	sum     uint64
	missing bool // it could not be read
	// settled is set once the file has been read long enough after its
	// modification time that a later save must show a different one.
	settled bool
}

// racy is the coarsest resolution of modification times in use (FAT).
const racy = 2 * time.Second

var seed = maphash.MakeSeed()

// refresh reads the file if it may have changed since the last read, and
// reports whether its content did.
func (s *source) refresh(path string) (data []byte, changed bool, err error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, false, err
	}
	if s.settled && st.Size() == s.size && st.ModTime().Equal(s.mod) {
		return nil, false, nil
	}
	now := time.Now()
	data, err = os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	sum := maphash.Bytes(seed, data)
	changed = s.mod.IsZero() || s.missing || sum != s.sum
	*s = source{size: st.Size(), mod: st.ModTime(), sum: sum, settled: now.Sub(st.ModTime()).Abs() > racy}
	return data, changed, nil
}

// deps are the files something was read from.
type deps map[string]*source

// read reads a file and remembers it, or that it could not be read.
func (d deps) read(path string) ([]byte, error) {
	s := &source{}
	d[path] = s
	data, _, err := s.refresh(path)
	if err != nil {
		*s = source{missing: true}
	}
	return data, err
}

// changed calls note for each of the files that is no longer as it was read,
// and reports whether there is one.
func (d deps) changed(note func(string)) bool {
	any := false
	for path, s := range d {
		_, changed, err := s.refresh(path)
		if changed || err != nil && !s.missing {
			note(path)
			any = true
		}
	}
	return any
}
