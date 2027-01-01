package go4wind

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file is the part of Stdio for Tailwind 4. It does what npm
// @tailwindcss/postcss, @tailwindcss/vite and @tailwindcss/webpack 4.3.5 do. The
// first one takes and returns the tree that PostCSS makes of a stylesheet, so that
// each rule keeps the place that it comes from. The others have the text.

// nodeTool is what asks for a stylesheet in a Node build.
type nodeTool int

const (
	postCSS nodeTool = iota
	vite
	webpack // Rspack and Turbopack too
	bundler // that of Bun, and esbuild
)

// nodeSheet is a stylesheet in a Node build.
type nodeSheet struct {
	tool  nodeTool
	given []byte          // the text, or the tree as JSON
	tree  *tailwind4.Tree // only for PostCSS
	from  string          // what the build calls it: its file, for Vite and webpack with a query, or ""
	file  string          // or ""

	rebaseURLs bool
	loaded     []string // the files that Bun's bundler has, of which some are not in the project
	awaited    []string // the files that can end a mistake when they come or change

	// findFile asks Vite for a file that the stylesheet names. It returns "" when
	// that finds none. It is nil for the others.
	findFile func(kind, name, base string) (string, error)

	shared  *sharedModules
	hasLock bool // of these, during a build

	// For Vite, if the environments of its build share what is found:
	build     string
	scans     *sharedScans
	sources   string // where to look, as text
	isScanned bool   // whether the class names come from there
}

// waitFor remembers which files can end a mistake: those that the search for a name
// depends on, and those that a plugin or a config has not found.
func (s *nodeSheet) waitFor(err error, files deps) {
	if s == nil {
		return
	}
	var tried *jsmodule.Tried
	if errors.As(err, &tried) {
		s.awaited = append(s.awaited, tried.Files...)
	}
	for path, f := range files {
		if !f.read && !endsInSlash(path) {
			s.awaited = append(s.awaited, path)
		}
	}
}

func (s *nodeSheet) compile(o tailwind4.Options) (*tailwind4.Compiler, error) {
	if s.tree == nil {
		return tailwind4.Compile(string(s.given), o)
	}
	return tailwind4.CompileTree(s.tree, o)
}

// options returns the options for a build in a folder.
func (s *nodeSheet) options(dir string) tailwind4.Options {
	o := tailwind4.Options{Base: dir, From: s.from, RebaseURLs: s.rebaseURLs}
	if s.file != "" {
		o.Base = filepath.Dir(s.file)
		o.NoPropertyFallback = (s.tool == postCSS || s.tool == webpack) && strings.HasSuffix(s.file, ".module.css")
	}
	return o
}

// sheetBuilder builds one stylesheet.
type sheetBuilder struct {
	sheetKey
	*Builder
}

type sheetKey struct {
	dir, from                    string
	optimize, minify, rebaseURLs bool
	vite                         viteRequest
	webpack                      webpackRequest
	bundler                      bundlerKey
}

type bundlerKey struct{ isAsking, sourceMap bool }

// maxSheets is how many stylesheets a Stdio remembers, the same number as in npm
// @tailwindcss/postcss.
const maxSheets = 50

// builderFor returns the builder for a stylesheet, for one build. done has to be
// called after it.
func (s *stdio) builderFor(req stdioRequest) (b *Builder, done func()) {
	key := sheetKey{dir: req.Dir, from: req.From, optimize: req.Optimize, minify: req.Minify, rebaseURLs: req.RebaseURLs}
	if req.Vite != nil {
		key.vite = *req.Vite
	}
	if req.Webpack != nil {
		key.webpack = *req.Webpack
	}
	if req.Bundler != nil {
		key.bundler = bundlerKey{true, req.Bundler.SourceMap}
	}
	isSame := func(b sheetBuilder) bool { return b.sheetKey == key }

	s.mu.Lock()
	if i := slices.IndexFunc(s.sheets, isSame); i >= 0 {
		b = s.sheets[i].Builder
		s.sheets = slices.Delete(s.sheets, i, i+1)
	}
	s.mu.Unlock()
	if b == nil {
		o := s.o
		o.Version, o.Dir = 4, req.Dir
		o.Optimize, o.Minify = o.Optimize || req.Optimize, o.Minify || req.Minify
		// Vite only makes use of one in development, where nothing is optimized
		o.SourceMap = key.webpack.SourceMap || key.bundler.sourceMap || key.vite.SourceMap && !o.isOptimized()
		b = NewBuilder(o)
		b.sheet = &nodeSheet{from: req.From, file: req.From, rebaseURLs: req.RebaseURLs, shared: &s.modules}
		switch {
		case req.Vite != nil:
			b.sheet.tool, b.sheet.file, b.sheet.rebaseURLs = vite, filepath.FromSlash(req.Vite.File), true
			b.sheet.build, b.sheet.scans = req.Vite.Build, &s.scans
		case req.Webpack != nil:
			b.sheet.tool, b.sheet.file, b.sheet.rebaseURLs = webpack, req.Webpack.File, true
		case req.Bundler != nil:
			b.sheet.tool, b.sheet.rebaseURLs = bundler, true
		}
	}
	if len(b.modules) > 0 {
		b.sheet.lockModules()
	}
	return b, func() {
		b.sheet.unlockModules()
		s.mu.Lock()
		defer s.mu.Unlock()
		// There can be one from a build at the same time, or from the last build of Vite
		s.sheets = slices.DeleteFunc(s.sheets, func(b sheetBuilder) bool {
			b.vite.Build = key.vite.Build
			return isSame(b)
		})
		s.sheets = append(s.sheets, sheetBuilder{key, b})
		if len(s.sheets) > maxSheets {
			s.sheets = slices.Delete(s.sheets, 0, 1)
		}
	}
}

// sharedModules are the plugins and configs of all stylesheets, because loading one
// can take seconds. A build that uses any has them until its end: JavaScript does one
// thing after the other.
type sharedModules struct {
	sync.Mutex
	loaded loadedModules
}

func (s *nodeSheet) lockModules() {
	if !s.hasLock {
		s.shared.Lock()
		s.hasLock = true
	}
}

func (s *nodeSheet) unlockModules() {
	if s.hasLock {
		s.hasLock = false
		s.shared.Unlock()
	}
}

// sharedScans are the class names that were found in the last builds of Vite. All
// environments of a build get the ones that the first of them has found, as with npm
// @tailwindcss/vite. Or the CSS for the server would also have those in what was
// written for the browser, when git does not ignore that.
type sharedScans struct {
	sync.Mutex
	builds []viteScans // the newest at the end
}

type viteScans struct {
	build   string
	names   map[string][]string // by where they were looked for
	answers map[string]*sharedAnswer
}

// sharedAnswer is the answer for a stylesheet that all environments of a build have. They
// have the same class names, so they would get the same CSS.
type sharedAnswer struct {
	sync.Mutex // while it is built
	answer     *stdioAnswer
}

// maxViteBuilds is for how many builds there are class names. Several can run at the
// same time.
const maxViteBuilds = 8

// of returns what there is for a build, which can be changed until the end of the lock.
func (s *sharedScans) of(build string) *viteScans {
	i := slices.IndexFunc(s.builds, func(b viteScans) bool { return b.build == build })
	if i < 0 {
		i, s.builds = len(s.builds), append(s.builds, viteScans{build, map[string][]string{}, map[string]*sharedAnswer{}})
		if i == maxViteBuilds {
			i, s.builds = i-1, slices.Delete(s.builds, 0, 1)
		}
	}
	return &s.builds[i]
}

// answerFor returns the answer that the environments of a build share for a stylesheet, or
// nil outside of a build. They share it when nothing but their name is different.
func (s *sharedScans) answerFor(req stdioRequest) *sharedAnswer {
	if req.Vite == nil || req.Vite.Build == "" {
		return nil
	}
	vite := *req.Vite
	vite.Environment = ""
	req.ID, req.Vite = 0, &vite
	key, err := json.Marshal(req)
	if err != nil {
		return nil
	}
	s.Lock()
	defer s.Unlock()
	answers := s.of(vite.Build).answers
	if answers[string(key)] == nil {
		answers[string(key)] = &sharedAnswer{}
	}
	return answers[string(key)]
}

// scanOf returns the class names that were found in this build already, or nil.
func (b *Builder) scanOf(sources []tailwind4.Source) []string {
	s := b.sheet
	if s == nil || s.build == "" || b.o.Candidates != nil {
		return nil
	}
	s.scans.Lock()
	defer s.scans.Unlock()
	return s.scans.of(s.build).names[fmt.Sprintf("%+v", sources)]
}

// takeScan is for a stylesheet that was just compiled. If its class names were looked for
// already in this build, it gets those.
func (b *Builder) takeScan(sources []tailwind4.Source) {
	if b.sheet == nil {
		return
	}
	names := b.scanOf(sources)
	b.sheet.sources = fmt.Sprintf("%+v", sources)
	if names != nil {
		b.o.Candidates, b.sheet.isScanned = names, true
		b.ahead.stop() // a config can have changed the sources
		b.ahead = nil
	}
}

// shareScan has the others in the build take the class names that were found.
func (b *Builder) shareScan(names []string) {
	s := b.sheet
	if s == nil || s.build == "" || s.sources == "" {
		return
	}
	s.scans.Lock()
	defer s.scans.Unlock()
	if scans := s.scans.of(s.build).names; scans[s.sources] == nil {
		scans[s.sources] = append([]string{}, names...) // which is not nil
	}
}

// buildTree is for a stylesheet that PostCSS has parsed.
func (s *stdio) buildTree(req stdioRequest, a *stdioAnswer) error {
	b, done := s.builderFor(req)
	defer done()
	if !bytes.Equal(b.sheet.given, req.Tree) {
		tree := &tailwind4.Tree{}
		if err := json.Unmarshal(req.Tree, tree); err != nil {
			return err
		}
		tree.Rebase(b.sheet.rebaseURLs && b.o.isOptimized())
		b.give(req.Tree, tree)
	}
	tree := b.sheet.tree
	if !tree.HasTailwind() {
		a.Unchanged = true
		return nil
	}

	engine, err := s.buildSheet(b, a)
	files := len(tree.Files)
	var wrong *tailwind4.Error
	switch {
	case a.Unchanged:
	case errors.As(err, &wrong):
		a.Error = &stdioError{Reason: wrong.Message, Offset: -1}
		if at := wrong.Place; at != nil {
			i := slices.Index(tree.Files, at.File)
			if i < 0 {
				i = files
				a.Tree = &tailwind4.Tree{Files: []*tailwind4.File{at.File}}
			}
			a.Error.Place = []int{i, at.Start, at.End}
		}
	case err == nil && engine.tree != nil:
		a.CSS = ""
		a.Tree = &tailwind4.Tree{Files: engine.tree.Files[files:], Nodes: engine.tree.Nodes}
	}
	return err
}

// buildText is for a stylesheet that Vite, webpack or another bundler has read.
func (s *stdio) buildText(req stdioRequest, a *stdioAnswer) error {
	if req.Bundler != nil {
		a.Version = 4 // an older program doesn't say so
	}
	switch {
	case req.Webpack != nil && !webpackRules.MatchString(req.CSS):
		a.Unchanged = true
		return nil
	case req.Bundler != nil && !tailwind4.MayHaveTailwind(req.CSS): // the bundler finds the mistakes
		a.Unchanged = true
		return nil
	case !tailwind4.MayHaveTailwind(req.CSS):
		// npm @tailwindcss/vite parses it nevertheless, and stops at a mistake
		err := tailwind4.CheckSyntax(req.CSS, req.From)
		a.fail(err)
		a.Unchanged = err == nil
		return err
	}
	shared := s.scans.answerFor(req)
	if shared == nil {
		return s.compileText(req, a)
	}
	shared.Lock()
	defer shared.Unlock()
	if shared.answer != nil {
		*a = *shared.answer
		a.ID = req.ID
		return nil
	}
	err := s.compileText(req, a)
	if err == nil {
		answer := *a
		shared.answer = &answer
	}
	return err
}

func (s *stdio) compileText(req stdioRequest, a *stdioAnswer) error {
	b, done := s.builderFor(req)
	defer done()
	if css := []byte(req.CSS); !bytes.Equal(b.sheet.given, css) {
		b.give(css, nil)
	}
	if b.isForVite() {
		b.sheet.findFile = func(kind, name, base string) (string, error) {
			return s.ask(stdioQuestion{req.ID, fileQuestion{kind, name, base}})
		}
	}
	if req.Bundler != nil {
		b.sheet.loaded = req.Bundler.Loaded
	}
	_, err := s.buildSheet(b, a)
	if b.isForVite() {
		a.Files = slices.DeleteFunc(a.Files, crashesVite)
	}
	a.fail(err)
	return err
}

// fail says where a mistake is that has a place.
func (a *stdioAnswer) fail(err error) {
	if wrong := (*tailwind4.Error)(nil); errors.As(err, &wrong) {
		a.Error = &stdioError{Reason: wrong.Message, Offset: -1}
		if at := wrong.Place; at != nil {
			a.Error.File = at.File.Path
			a.Error.Line, a.Error.Column = at.Position()
		}
	}
}

// webpackRules matches what a stylesheet needs to have for npm @tailwindcss/webpack,
// which leaves one as it is that has only functions like `theme(…)`.
var webpackRules = lazyregexp.New(`@(import|reference|theme|variant|config|plugin|apply|tailwind)\b`)

// crashesVite reports whether it is a file that npm @tailwindcss/vite does not watch,
// because Vite can't: https://github.com/tailwindlabs/tailwindcss/issues/16877
func crashesVite(file string) bool {
	return strings.HasSuffix(file, ".svg") && strings.ContainsAny(file, "#?")
}

// give takes a new version of the stylesheet.
func (b *Builder) give(given []byte, tree *tailwind4.Tree) {
	b.sheet.given, b.sheet.tree = given, tree
	b.input, b.find, b.found = nil, nil, nil // to compile it
}

// buildSheet builds the stylesheet of b.
func (s *stdio) buildSheet(b *Builder, a *stdioAnswer) (*tailwind4Engine, error) {
	res, err := b.Build()
	engine, _ := b.engine.(*tailwind4Engine)
	isTree := b.sheet.tree != nil
	a.Unchanged = err == nil && (engine.last.IsEmpty() || !isTree && engine.last.IsPlain())
	if a.Unchanged && isTree {
		return engine, nil
	}
	a.Files, a.Globs = b.watchedFiles()
	if b.scan != nil {
		a.Missing = b.scan.Missing()
	} else if b.noRoot != "" {
		a.Missing = []string{b.noRoot}
	}
	if b.sheet.tool == bundler {
		// esbuild waits for a file that it is told of like for any other. What `@source` names
		// can be a folder too, and then it only shows in the one that it is in
		for _, path := range a.Missing {
			a.Globs = append(a.Globs, stdioGlob{nearestFolder(path), "*"})
		}
		a.Files, a.Missing = sorted(append(a.Files, b.sheet.awaited...)), nil
	} else {
		a.Missing = sorted(append(a.Missing, b.sheet.awaited...))
	}
	if a.Unchanged || err != nil { // then res is that of the last good build
		return engine, err
	}
	if (b.isForVite() || b.sheet.tool == bundler) && engine.last.HasUtilities() {
		if err := isFolder(engine.last.Root()); err != nil {
			return engine, err
		}
	}
	for _, w := range res.Warnings {
		if b.libs.last != nil && slices.Contains(b.libs.last.warnings, w) {
			// It is about the project, not about this stylesheet
			s.mu.Lock()
			wasSaid := s.said[w]
			s.said[w] = true
			s.mu.Unlock()
			if wasSaid {
				continue
			}
		}
		a.Warnings = append(a.Warnings, w)
	}
	a.CSS, a.Map = res.CSS, res.SourceMap
	return engine, nil
}

// nearestFolder returns the nearest folder above a path that is there.
func nearestFolder(path string) string {
	folder := filepath.Dir(path)
	for !isDir(folder) && folder != filepath.Dir(folder) {
		folder = filepath.Dir(folder)
	}
	return folder
}

// isFolder is a check that only npm @tailwindcss/vite and bun-plugin-tailwind have:
// `source(…)` can have no pattern there.
func isFolder(root *tailwind4.Root) error {
	if root == nil || root.None {
		return nil
	}
	path := jsmodule.From(root.Base, root.Pattern)
	if info, err := jsmodule.Stat(path); err != nil || !info.IsDir() {
		message := fmt.Sprintf("The path given to `source(…)` must be a directory but got `source(%s)` instead.", filepath.ToSlash(path))
		return &tailwind4.Error{Message: message, Place: root.Place}
	}
	return nil
}

// watchedFiles returns what a dev server has to watch for the stylesheet, besides
// that itself.
func (b *Builder) watchedFiles() (files []string, globs []stdioGlob) {
	files, globs = append([]string{}, b.loaded...), []stdioGlob{}
	if b.libs.last != nil {
		files = append(files, b.libs.watched()...)
	}
	if b.scan != nil {
		for _, file := range b.scan.Files {
			files = append(files, b.scan.RealPath(file))
		}
		globs = b.watchedGlobs()
	}
	if b.sheet.tool == bundler && b.found != nil {
		for path, file := range b.found.ignore {
			if file.isForServer(path) {
				files = append(files, path)
			}
		}
	}
	itself := realPath(b.sheet.file)
	files = slices.DeleteFunc(files, func(file string) bool { return file == itself || file == b.sheet.file })
	if b.isForVite() {
		for i, file := range files {
			files[i] = filepath.ToSlash(file)
		}
	}
	return sorted(files), globs
}

// watchedGlobs returns where new files can come to those with classes.
func (b *Builder) watchedGlobs() []stdioGlob {
	globs := []stdioGlob{}
	if b.sheet.tool == bundler {
		for _, folder := range slices.Sorted(b.scan.Folders()) { // esbuild watches each one alone
			globs = append(globs, stdioGlob{folder, "*"})
		}
		return globs
	}
	dir := realPath(b.o.Dir)
	for _, g := range b.scan.Globs() {
		// Next.js would build without an end if this folder counted, when its output
		// is in one with a name of its own
		if g.Pattern != "*" || g.Folder != dir || b.isForVite() {
			globs = append(globs, stdioGlob{g.Folder, g.Pattern})
		}
	}
	return globs
}

// withLoaded returns a finder that also finds what the bundle has loaded, such as the
// components of a package, as in bun-plugin-tailwind. `source(…)` can leave them out.
func (s *nodeSheet) withLoaded(find finder, root *tailwind4.Root) finder {
	folder := ""
	if root != nil {
		if root.None {
			return find
		}
		folder = jsmodule.From(root.Base, root.Pattern)
	}
	return func() (*found, error) {
		f, err := find()
		if err != nil {
			return nil, err
		}
		for _, file := range s.loaded {
			if !filekind.IsStylesheet(file) && (folder == "" || within(folder, file)) {
				f.files = append(f.files, filepath.ToSlash(file))
			}
		}
		f.files = sorted(f.files)
		return f, nil
	}
}

// isForVite reports whether Vite gets the names of files. It has slashes in them on
// Windows too, and so do source maps.
func (b *Builder) isForVite() bool { return b.sheet != nil && b.sheet.tool == vite }
