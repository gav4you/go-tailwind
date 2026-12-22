package gotw

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/gav4you/go-tailwind/tailwind"
)

// workspace is a config and the content files it names, kept up to date with the
// files on disk.
type workspace struct {
	o  Options
	at string // the config that the input CSS names, instead of the one in o

	config  deps // the files cfg comes from
	cfg     *tailwind.Config
	cfgErr  error
	found   *found
	files   map[string]*source // the content files
	content *tailwind.Content  // their candidates
	syntax  syntax             // what content was read with

	stale   bool           // something changed since the last build
	rev     int            // counts the updates
	changed map[string]int // the update that found a file changed last
}

// syntax is what decides how the candidates in a line are found.
type syntax struct {
	separator, prefix string
	functions         bool // the config's own, which can't be compared
}

// loadConfig reads the config if it isn't up to date, and says if it did.
func (w *workspace) loadConfig() (fresh bool, err error) {
	if w.config != nil && !w.config.changed(w.note) {
		return false, w.cfgErr
	}
	w.config, w.cfg, w.found, w.stale = deps{}, nil, nil, true
	w.cfgErr = guard(func() error {
		cfg, err := w.o.loadConfig(w.at, w.config.read)
		if err != nil {
			return err
		}
		syn := syntax{cfg.Separator, cfg.Prefix, len(cfg.Extract)+len(cfg.Transform) > 0}
		if w.content == nil || syn != w.syntax || syn.functions {
			w.files, w.content, w.syntax = nil, tailwind.NewContent(cfg), syn
		}
		w.cfg = cfg
		return nil
	})
	return true, w.cfgErr
}

// lookForContent lists the content files. Unless everywhere is set, it leaves
// out new ones in folders that were not near any content at the last search.
func (w *workspace) lookForContent(everywhere bool) (l listing) {
	if w.cfg == nil || w.o.Candidates != nil {
		return l
	}
	f, start := w.found, time.Now()
	switch {
	case f == nil || everywhere:
		f, l.err = search(w.o.Dir, w.cfg.Content)
	case f.folders == nil || f.hasNews():
		f, l.err = f.again(w.o.Dir, w.cfg.Content)
	}
	if f != w.found {
		start = time.Now()
	}
	if l.err == nil {
		w.found = f
		for _, file := range f.files {
			if e := stat(file); e.size >= 0 {
				l.content = append(l.content, e)
			}
		}
	}
	l.took = time.Since(start)
	return l
}

func (w *workspace) loadContent(content []entry) (failed error) {
	first := w.files == nil
	if first {
		w.files = map[string]*source{}
	}
	for _, e := range content {
		s := w.files[e.path]
		if s == nil {
			s = &source{}
		}
		text, changed, err := s.refresh(e)
		if errors.Is(err, fs.ErrNotExist) {
			continue // removed since it was listed
		}
		w.files[e.path], s.rev = s, w.rev
		if changed && !first {
			w.note(e.path)
		}
		if err == nil {
			if changed {
				s.err = guard(func() error { return w.content.Set(e.path, string(text)) })
			}
			err = s.err
		}
		if failed == nil {
			failed = err
		}
	}
	for path, s := range w.files {
		if s.rev != w.rev {
			delete(w.files, path)
			w.content.Remove(path)
			w.note(path)
		}
	}
	return failed
}

const noContent = "The `content` option in your Tailwind CSS configuration is missing or empty. Configure your content sources or your generated CSS will be missing styles."

// hasContent reports whether the config says where classes are used.
func (w *workspace) hasContent() bool { return len(w.cfg.Content)+len(w.cfg.RawContent) > 0 }

// note records that a file changed.
func (w *workspace) note(path string) {
	w.stale = true
	w.changed[filepath.ToSlash(path)] = w.rev
}

// guard runs fn and returns a panic, which is how the Go ports refuse some
// input, as an error.
func guard(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("gotw: %v", r)
		}
	}()
	return fn()
}
