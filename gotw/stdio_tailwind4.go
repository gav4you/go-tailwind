package gotw

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/tailwind4"
)

// This file is the part of Stdio for Tailwind 4. It does what npm
// @tailwindcss/postcss 4.3.5 does. That one takes and returns the tree that
// PostCSS makes of a stylesheet, so that each rule keeps the place that it comes
// from.

// parsedSheet is a stylesheet as PostCSS has parsed it.
type parsedSheet struct {
	text       []byte // the tree as JSON
	tree       *tailwind4.Tree
	from       string // its file, or ""
	rebaseURLs bool
}

func (p *parsedSheet) compile(o tailwind4.Options) (*tailwind4.Compiler, error) {
	return tailwind4.CompileTree(p.tree, o)
}

// options returns the options for a build in a folder.
func (p *parsedSheet) options(dir string) tailwind4.Options {
	o := tailwind4.Options{Base: dir, From: p.from, RebaseURLs: p.rebaseURLs}
	if p.from != "" {
		o.Base = filepath.Dir(p.from)
		o.NoPropertyFallback = strings.HasSuffix(p.from, ".module.css")
	}
	return o
}

// treeBuilder builds one stylesheet.
type treeBuilder struct {
	treeKey
	*Builder
}

type treeKey struct {
	dir, from                    string
	optimize, minify, rebaseURLs bool
}

// maxTrees is how many stylesheets a Stdio remembers, the same number as in npm's
// plugin.
const maxTrees = 50

func (s *stdio) builderFor(req stdioRequest) *Builder {
	key := treeKey{req.Dir, req.From, req.Optimize, req.Minify, req.RebaseURLs}
	i := slices.IndexFunc(s.trees, func(b treeBuilder) bool { return b.treeKey == key })
	var b treeBuilder
	if i >= 0 {
		b = s.trees[i]
		s.trees = slices.Delete(s.trees, i, i+1)
	} else {
		o := s.o
		o.Version, o.Dir = 4, req.Dir
		o.Optimize, o.Minify = o.Optimize || req.Optimize, o.Minify || req.Minify
		b = treeBuilder{key, NewBuilder(o)}
		b.parsed = &parsedSheet{from: req.From, rebaseURLs: req.RebaseURLs}
		b.shared, b.modules = s.modules, map[moduleFile]*loadedModule{}
	}
	if len(s.trees) == maxTrees {
		s.trees = slices.Delete(s.trees, 0, 1)
	}
	s.trees = append(s.trees, b)
	return b.Builder
}

func (s *stdio) buildTree(req stdioRequest, a *stdioAnswer) error {
	b := s.builderFor(req)
	p := b.parsed
	if !bytes.Equal(p.text, req.Tree) {
		tree := &tailwind4.Tree{}
		if err := json.Unmarshal(req.Tree, tree); err != nil {
			return err
		}
		tree.Rebase(p.rebaseURLs && (b.o.Optimize || b.o.Minify))
		p.text, p.tree = req.Tree, tree
		b.input, b.find, b.found = nil, nil, nil // to compile it
	}
	if !p.tree.HasTailwind() {
		a.Unchanged = true
		return nil
	}

	res, err := b.Build()
	engine, _ := b.engine.(*tailwind4Engine)
	if err == nil && engine.isEmpty {
		a.Unchanged = true
		return nil
	}
	a.Files, a.Globs = b.watchedTree()
	for _, w := range res.Warnings {
		if b.libs.last != nil && slices.Contains(b.libs.last.warnings, w) {
			// It is about the project, not about this stylesheet
			if s.said[w] {
				continue
			}
			s.said[w] = true
		}
		a.Warnings = append(a.Warnings, w)
	}
	files := len(p.tree.Files)
	var wrong *tailwind4.Error
	switch {
	case errors.As(err, &wrong):
		a.Error = &stdioError{Reason: wrong.Message, Offset: -1}
		if at := wrong.Place; at != nil {
			i := slices.Index(p.tree.Files, at.File)
			if i < 0 {
				i = files
				a.Tree = &tailwind4.Tree{Files: []*tailwind4.File{at.File}}
			}
			a.Error.Place = []int{i, at.Start, at.End}
		}
	case err != nil:
	case engine.tree != nil:
		a.Tree = &tailwind4.Tree{Files: engine.tree.Files[files:], Nodes: engine.tree.Nodes}
	default:
		a.CSS = res.CSS
	}
	return err
}

// watchedTree returns what a dev server has to watch for the stylesheet, besides
// that itself.
func (b *Builder) watchedTree() (files []string, globs []stdioGlob) {
	files, globs = append([]string{}, b.loaded...), []stdioGlob{}
	if b.libs.last != nil {
		files = append(files, b.libs.watched()...)
	}
	if b.scan != nil {
		for _, file := range b.scan.Files {
			files = append(files, b.scan.RealPath(file))
		}
		dir := realPath(b.o.Dir)
		for _, g := range b.scan.Globs() {
			// Next.js would build without an end if this folder counted, when its output
			// is in one with a name of its own
			if g.Pattern != "*" || g.Folder != dir {
				globs = append(globs, stdioGlob{g.Folder, g.Pattern})
			}
		}
	}
	from := realPath(b.parsed.from)
	files = slices.DeleteFunc(files, func(file string) bool { return file == from || file == b.parsed.from })
	return sorted(files), globs
}
