package gotw

import (
	"cmp"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/gav4you/go-tailwind/tailwind"
)

// Builder builds one stylesheet again and again while its files are edited.
// Each Build looks at the config, the input CSS and the content files, and
// redoes only what changed since the one before: it reads the lines of a file
// that are new, generates the classes that are new, and does nothing more
// when the stylesheet stays the same. The stylesheet is always the one a
// clean build of the same files gives, byte for byte.
//
// A Builder is safe for concurrent use, and there is nothing to close.
type Builder struct {
	mu sync.Mutex
	workspace

	input  deps // the files css comes from, with those it imports
	css    string
	cssErr error

	engine   *tailwind.Builder // for cfg and css, nil when either changed
	warnings []string          // of the engine's last build
	built    string            // what the engine built for res
	res      Result            // the last good build
	loadErr  error             // why the files could not be read
	buildErr error             // why the last build failed

	watchers int // how many Watch calls are running
}

// NewBuilder returns a Builder for o. It reads no file before the first Build
// or Watch.
func NewBuilder(o Options) *Builder {
	if o.Dir == "" {
		o.Dir = "."
	}
	for _, p := range []*string{&o.Dir, &o.ConfigPath, &o.Input} {
		if *p == "" {
			continue
		}
		if abs, err := filepath.Abs(*p); err == nil {
			*p = abs
		}
	}
	return &Builder{workspace: workspace{o: o, changed: map[string]int{}}}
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
	// Searching a large tree for new files can take longer than the build. If
	// Watch does that already, look only where files are.
	b.update(b.look(b.watchers == 0 || b.found == nil || b.found.took < 10*time.Millisecond))
	return b.res, b.err()
}

func (b *Builder) err() error {
	if b.loadErr != nil {
		return b.loadErr
	}
	return b.buildErr
}

// listing is the files the stylesheet is built from, as they are on disk now.
type listing struct {
	deps, content []entry
	err           error
	took          time.Duration // without the search
}

func (l listing) equal(m listing) bool {
	return slices.Equal(l.deps, m.deps) && slices.Equal(l.content, m.content)
}

// empty returns the files that are empty.
func (l listing) empty() map[string]bool {
	out := map[string]bool{}
	for _, list := range [][]entry{l.deps, l.content} {
		for _, e := range list {
			if e.size == 0 {
				out[e.path] = true
			}
		}
	}
	return out
}

// look lists the files. Unless everywhere is set, it leaves out new ones in
// folders that were not near any content at the last search.
func (b *Builder) look(everywhere bool) listing {
	l := b.lookForContent(everywhere)
	start := time.Now()
	l.deps = b.lookDeps()
	l.took += time.Since(start)
	return l
}

func (b *Builder) lookDeps() []entry {
	var out []entry
	for _, d := range []deps{b.config, b.input} {
		for path := range d {
			out = append(out, stat(path))
		}
	}
	slices.SortFunc(out, func(x, y entry) int { return cmp.Compare(x.path, y.path) })
	return out
}

// update reads the files that changed and, if any did, builds again. It
// returns the listing with what the config and the input CSS name now.
func (b *Builder) update(l listing) listing {
	b.rev++
	b.loadErr = b.load(&l)
	if b.loadErr == nil && b.stale {
		b.stale = false
		b.buildErr = guard(func() error { return b.build(l.content) })
	}
	l.deps = b.lookDeps() // with the files that the build found imported
	return l
}

// load brings the input CSS, the config and the candidates up to date.
func (b *Builder) load(l *listing) error {
	if err := b.loadInput(); err != nil {
		return err
	}
	fresh, err := b.loadConfig()
	if err != nil {
		return err
	}
	if fresh {
		b.engine = nil
		*l = b.look(true)
	}
	if l.err != nil {
		return l.err
	}
	return b.loadContent(l.content)
}

func (b *Builder) loadInput() error {
	if b.input != nil && !b.input.changed(b.note) {
		return b.cssErr
	}
	b.input, b.engine, b.stale = deps{}, nil, true
	if b.css, b.cssErr = b.o.loadInput(b.input.read); b.cssErr != nil {
		return b.cssErr
	}
	at, err := tailwind.AtConfig(b.css, b.o.Input, b.input.read)
	if err == nil && at != b.at {
		b.at, b.config = at, nil
	}
	b.cssErr = err
	return err
}

func (b *Builder) build(content []entry) error {
	first := b.engine == nil
	if first {
		opts := b.o.engineOptions()
		opts.ReadFile = b.input.read
		opts.Warn = func(message string) { b.warnings = append(b.warnings, message) }
		b.engine = tailwind.NewBuilder(b.cfg, b.css, opts)
	}
	b.warnings = slices.Clone(b.cfg.Warnings)
	cands := b.o.Candidates
	var files []string
	if cands == nil {
		if !b.hasContent() {
			b.warnings = append(b.warnings, noContent)
		}
		cands = b.content.Candidates()
		for _, e := range content {
			if b.files[e.path] != nil {
				files = append(files, e.path)
			}
		}
	}
	built, err := b.engine.Build(cands)
	if err != nil {
		return err
	}
	css := b.res.CSS
	if first || built != b.built {
		css = b.o.finish(built)
	}
	b.built, b.res = built, Result{CSS: css, Files: files, Candidates: len(cands), Warnings: b.warnings}
	return nil
}

// changedSince lists the files that changed after an update.
func (b *Builder) changedSince(rev int) []string {
	var out []string
	for path, r := range b.changed {
		if r > rev {
			out = append(out, path)
		}
	}
	slices.Sort(out)
	return out
}
