package go4wind

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gav4you/go4wind/internal/crash"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lightningcss"
	"github.com/gav4you/go4wind/internal/nodejs"
	"github.com/gav4you/go4wind/internal/workers"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// Builder builds one stylesheet again and again while its files are edited.
// Each Build looks at the config, the input CSS and the content files, and
// redoes only what changed since the one before: it reads the files that are
// new or changed, generates the classes that are new, and does nothing more
// when the stylesheet stays the same. The stylesheet is always the one a
// clean build of the same files gives, byte for byte.
//
// A Builder is safe for concurrent use, and there is nothing to close.
type Builder struct {
	o    Options
	once bool // there is only one build
	mu   sync.Mutex

	version    int  // of Tailwind
	versionOf  deps // the files it comes from
	versionErr error
	missing    bool // the input CSS names a stylesheet or folder that is not there

	at      string            // the config that the input CSS names with @config
	config  deps              // the files cfg comes from
	cfg     *tailwind.Config  // nil for Tailwind 4
	base    *tailwind.Builder // see shared
	cfgPath string            // the config file, or "" when there is none
	cfgErr  error
	input   deps   // the files css comes from, with those it imports
	css     string // "" for Tailwind 4 in a Node build
	cssErr  error
	find    finder // nil without a config
	found   *found
	all     bool               // Tailwind 3 has no config, so find looks in all files
	bundled bool               // the program that asks for the CSS has to know which files it is made from
	sheet   *nodeSheet         // the stylesheet for Tailwind 4 when a Node build has it, or nil
	modules loadedModules      // the plugins and configs of the stylesheet for Tailwind 4
	loaded  []string           // the files that the stylesheet for Tailwind 4 names, but none of an installed plugin
	names   []named            // what is in it instead of their paths
	inGo    *goFiles           // finds what the stylesheet for Tailwind 4 names by its path in Go
	lost    []string           // warnings about sources that it doesn't find
	scan    *scanner.Search    // the last search of Tailwind 4's scanner, or nil
	noRoot  string             // the folder that the stylesheet names with `source(…)`, if it is not there, or ""
	libs    libraryTracker     // the component libraries that content files import
	ahead   *aheadReader       // for the first build, or nil
	files   map[string]*source // the content files, libraries included
	content content            // their candidates
	syntax  syntax             // what content was read with
	unused  string             // a config that no @config names, for Tailwind 4, or ""
	listed  time.Time          // when loadContent last began
	renewed bool               // the input CSS or the config was loaded since then

	unsaved func(path string) (text string, ok bool) // the stylesheets that an editor has open, or nil
	goesOn  bool                                     // for an editor: after a mistake in the stylesheet, without the part that has it
	mistake error                                    // which a build would stop at then, or nil

	stale     bool                // something changed since the last build
	engine    engine              // for cfg and css, nil when either changed
	warnings  []string            // of the engine's last build
	noClasses bool                // it has a place for classes and got none
	said      []string            // what the plugins of cfg warned about while they ran
	built     string              // what the engine built for res
	tree      *tailwind.Node      // of built, for the pipeline next with Tailwind 3
	leftOut   []string            // warnings about what is in built and not in res
	steps     []lightningcss.Step // from built to res, for the source map
	res       Result              // the last good build
	loadErr   error               // why the files could not be read
	buildErr  error               // why the last build failed

	rev      int            // counts the updates
	unread   int            // how many files the last update could not find or read, without a PathError
	changed  map[string]int // the update that found a file changed last
	watchers int            // how many Watch calls are running
}

// content holds the candidates of the content files.
type content interface {
	Set(file, text string) error
	Remove(file string)
	Candidates() []string
}

// engine makes the stylesheet for candidates.
type engine interface {
	Build(candidates []string) (css string, err error)
}

// singleBuild is an engine for Tailwind 3 that does not get ready for another
// build, as a tailwind.Builder does.
type singleBuild struct {
	cfg  *tailwind.Config
	css  string
	opts tailwind.Options
}

func (s singleBuild) Build(candidates []string) (css string, err error) {
	return tailwind.BuildWith(s.cfg, s.css, candidates, s.opts)
}

// syntax is what decides how the candidates in a line are found.
type syntax struct {
	separator, prefix string
	functions         bool // the config's own, which can't be compared
}

// NewBuilder returns a [Builder] for o. It reads no file before the first Build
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
	return &Builder{o: o, modules: loadedModules{}, changed: map[string]int{}}
}

// Build brings the stylesheet up to date with the files on disk and returns
// it. If none of them changed, that is the result of the last build. With an
// error, the [Result] is the last one that built, or has only the version of
// Tailwind CSS when none has yet.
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
	deps    []entry
	names   []string // where Builder.names lead
	found   []entry  // the content files that the search found
	content []entry  // these and the files of the libraries
	sources []entry  // the files that decide which libraries there are
	err     error
	took    time.Duration // without the search
}

func (l listing) equal(m listing) bool {
	return slices.Equal(l.deps, m.deps) && slices.Equal(l.names, m.names) && slices.Equal(l.content, m.content) && slices.Equal(l.sources, m.sources)
}

// empty returns the files that are empty.
func (l listing) empty() map[string]bool {
	out := map[string]bool{}
	for _, list := range [][]entry{l.deps, l.content, l.sources} {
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
	var l listing
	start := time.Now()
	if b.find != nil && b.o.Candidates == nil {
		f := b.found
		switch {
		case f == nil || everywhere:
			f, l.err = search(b.find)
		case f.folders == nil || f.isOld():
			f, l.err = f.again(b.o.Dir, b.find)
		}
		if f != b.found {
			start = time.Now()
		}
		if l.err == nil {
			b.found, b.scan = f, f.scan
			l.found = statAll(f.files)
			b.libs.list(&l)
		}
	}
	lists := []deps{b.versionOf, b.config, b.input, b.libs.deps}
	if b.found != nil {
		lists = append(lists, b.found.ignore)
	}
	for _, d := range lists {
		for path := range d {
			l.deps = append(l.deps, stat(path))
		}
	}
	slices.SortFunc(l.deps, func(x, y entry) int { return cmp.Compare(x.path, y.path) })
	for _, n := range b.names {
		path, _ := n.find()
		l.names = append(l.names, path)
	}
	l.took = time.Since(start)
	return l
}

// update reads the files that changed and, if any did, builds again.
func (b *Builder) update(l listing) {
	b.updateOnce(l)
	if b.sheet == nil && nodejs.Again(b.err()) {
		b.names, b.versionOf, b.input, b.config = nil, nil, nil, nil // to load all again
		b.updateOnce(b.look(true))
	}
}

func (b *Builder) updateOnce(l listing) {
	b.rev++
	b.unread = 0
	b.loadErr = b.load(&l)
	if b.missing {
		b.unread++
	}
	if b.loadErr == nil && b.stale {
		b.stale = false
		b.buildErr = guard(func() error { return b.build(l.content) })
	}
	b.res.Inputs = b.inputs()
}

// inputs returns the files for Result.Inputs.
func (b *Builder) inputs() []string {
	var files []string
	for _, d := range []deps{b.versionOf, b.config, b.input} {
		for path, s := range d {
			if s.isForServer(path) {
				files = append(files, filepath.ToSlash(jsmodule.OnDisk(path)))
			}
		}
	}
	slices.Sort(files)
	return slices.Compact(files)
}

// load brings the input CSS, the config and the candidates up to date.
func (b *Builder) load(l *listing) error {
	if !b.missing && b.namesOther(l.names) {
		b.input.changed(b.note)
		b.names, b.versionOf, b.input = nil, nil, nil // to read them again
	}
	if err := b.loadVersion(); err != nil {
		return err
	}
	if b.version == 4 {
		return b.loadTailwind4(l)
	}
	if err := b.loadInput(); err != nil {
		return err
	}
	isNew, err := b.loadConfig()
	if err != nil {
		return err
	}
	if isNew {
		*l = b.look(true)
	}
	if l.err != nil {
		return l.err
	}
	return b.loadContent(l)
}

func (b *Builder) loadInput() error {
	if b.input != nil && !b.input.changed(b.note) {
		return b.cssErr
	}
	b.input, b.engine, b.stale = deps{}, nil, true
	if b.css, b.cssErr = b.o.loadInput(b.readSheet); b.cssErr != nil {
		return b.cssErr
	}
	at, err := tailwind.AtConfig(b.css, b.o.engineOptions().From, b.readSheet)
	if err == nil && at != b.at {
		b.at, b.config = at, nil
	}
	b.cssErr = err
	return err
}

// readSheet reads a file that the stylesheet is made from, as it is in an editor that has it
// open.
func (b *Builder) readSheet(path string) ([]byte, error) {
	data, err := b.input.read(path)
	if b.unsaved != nil {
		if text, ok := b.unsaved(path); ok {
			return []byte(text), nil
		}
	}
	return data, err
}

// loadConfig also says whether the config is a new one.
func (b *Builder) loadConfig() (isNew bool, err error) {
	if b.config != nil && !b.config.changed(b.note) {
		return false, b.cfgErr
	}
	b.config, b.cfg, b.base, b.said, b.engine, b.find, b.found, b.all, b.stale, b.renewed = deps{}, nil, nil, nil, nil, nil, nil, false, true, true
	b.cfgErr = guard(func() error {
		cfg, path, err := b.o.loadConfig(b.at, b.config.read)
		if err == nil {
			b.useConfig(cfg, path)
		}
		return err
	})
	return true, b.cfgErr
}

// useConfig takes a config, and the file that it comes from.
func (b *Builder) useConfig(cfg *tailwind.Config, path string) {
	syn := syntax{cfg.Separator, cfg.Prefix, len(cfg.Extract)+len(cfg.Transform) > 0}
	if b.content == nil || syn != b.syntax || syn.functions {
		b.files, b.content, b.syntax = nil, tailwind.NewContent(cfg), syn
	}
	b.cfg, b.cfgPath = cfg, path
	b.find = func() (*found, error) {
		files, err := tailwind.GlobFiles(b.o.Dir, cfg.Content)
		return &found{files: files}, err
	}
	if path == "" && b.o.Config == nil && cfg.Content == nil && !b.bundled {
		b.all, b.find = true, b.findAll()
	}
}

// shareConfig takes the config for Tailwind 3 that another Builder with the same options has read,
// if its files are as they were. The two can't be used at the same time then.
func (b *Builder) shareConfig(from *Builder) {
	if from != nil && from.cfg != nil && !from.config.isOld() {
		b.at, b.config, b.base = from.at, from.config.clone(), from.shared()
		b.useConfig(from.cfg, from.cfgPath)
	}
}

// shared has what all stylesheets for the config have in common, so that its plugins run only
// once.
func (b *Builder) shared() *tailwind.Builder {
	if b.base == nil {
		b.base = tailwind.NewBuilder(b.cfg, "", tailwind.Options{Warn: func(message string) {
			b.said = append(b.said, message)
			b.warn(message)
		}})
	}
	return b.base
}

// warn gets the warnings of the engine.
func (b *Builder) warn(message string) {
	if message == tailwind.NoUtilities {
		b.noClasses = true
	} else if !slices.Contains(b.warnings, message) { // a plugin can say it for each class
		b.warnings = append(b.warnings, message)
	}
}

func (b *Builder) loadContent(l *listing) (failed error) {
	if b.found != nil {
		for _, s := range b.found.ignore {
			if !s.read && s.size >= 0 {
				b.unread++ // so what it ignores was found
			}
		}
	}
	first := b.files == nil
	if first {
		b.files = map[string]*source{}
	}
	since, renewed := b.listed, b.renewed
	b.listed, b.renewed = clock(), false
	reads := map[string]*reading{}
	// The files that come or go because of another one, which is noted already. That can
	// also be the input CSS or the config, if it names other files now.
	var moved map[string]bool
	came := func(e entry) bool {
		return b.files[e.path] == nil && (moved[e.path] || renewed && e.mod < since.UnixNano())
	}
	went := func(path string) bool { return moved[path] || renewed && stat(path).size >= 0 }
	if b.o.Candidates == nil && !b.o.NoLibraries {
		finish := b.libs.search(b.o.Dir, l)
		b.read(l.content, reads)
		moved = finish(b.note)
	}
	b.read(l.content, reads)
	for _, e := range l.content {
		r := reads[e.path]
		err := r.err
		if errors.Is(err, fs.ErrNotExist) {
			continue // removed since it was listed
		}
		if err != nil && (b.version == 4 || b.all) {
			b.unread++
			continue // as Tailwind does
		}
		if r.changed && !first && !came(e) {
			b.note(e.path)
		}
		b.files[e.path], r.source.rev = r.source, b.rev
		if err == nil {
			err = r.source.err
		}
		if failed == nil {
			failed = err
		}
	}
	for path, s := range b.files {
		if s.rev != b.rev {
			delete(b.files, path)
			b.content.Remove(path)
			if !went(path) {
				b.note(path)
			}
		}
	}
	for path := range reads {
		if b.files[path] == nil { // read before it was clear that it does not belong to a library any more
			b.content.Remove(path)
		}
	}
	if b.ahead != nil {
		for path := range b.ahead.files {
			if b.files[path] == nil {
				b.content.Remove(path)
			}
		}
		b.ahead = nil
	}
	return failed
}

// reading is what came of reading a content file.
type reading struct {
	*source
	changed bool
	err     error // why it could not be read
}

// read reads the content files that changed and finds their candidates, several
// files at a time. It leaves out those in reads, where it puts the others.
func (b *Builder) read(files []entry, reads map[string]*reading) {
	var list []*reading
	var entries []entry
	for _, e := range files {
		if reads[e.path] != nil {
			continue
		}
		r := &reading{source: b.files[e.path]}
		if r.source == nil && b.ahead != nil {
			r.source = b.ahead.files[e.path]
		}
		if r.source == nil {
			r.source = &source{}
		}
		reads[e.path] = r
		if !r.same(e) {
			list, entries = append(list, r), append(entries, e)
		}
	}
	one := func(i int) {
		r, e := list[i], entries[i]
		var text []byte
		text, r.changed, r.err = r.refresh(e)
		if r.err == nil && r.changed {
			b.setNames(b.content, r.source, text)
		}
	}
	if b.syntax.functions {
		for i := range list {
			one(i)
		}
		return
	}
	workers.Each(len(list), one)
}

// setNames gives content the text of a file.
func (b *Builder) setNames(content content, file *source, text []byte) {
	if text = jsmodule.FromUTF16(text); (b.all || b.sheet != nil && len(b.sheet.loaded) > 0) && bytes.IndexByte(text, 0) >= 0 {
		text = nil // it is no text, but a program or a picture for example
	}
	file.loads3 = b.isGuess() && !filekind.IsDocument(file.path) && bytes.Contains(text, []byte("cdn.tailwindcss.com"))
	file.err = guard(func() error { return content.Set(file.path, string(text)) })
}

func (b *Builder) build(content []entry) error {
	first := b.engine == nil
	if first {
		opts := b.o.engineOptions()
		opts.ReadFile, opts.Warn = b.input.read, b.warn
		if b.o.Pipeline == Next {
			opts.Tree = func(root *tailwind.Node) { b.tree = root }
		}
		if b.once {
			b.engine = singleBuild{b.cfg, b.css, opts}
		} else {
			b.engine = b.shared().Sheet(b.css, opts)
		}
	}
	b.warnings, b.noClasses = nil, false
	if b.cfg != nil {
		b.warnings = slices.Clone(b.cfg.Warnings)
	}
	b.warnings = append(append(b.warnings, b.withoutEffect()...), b.otherVersion()...)
	if b.sheet == nil && b.o.hasInput() && strings.TrimSpace(b.css) == "" {
		b.warnings = append(b.warnings, b.o.inputName()+` is empty, so the stylesheet is too. For Tailwind 4, write @import "tailwindcss"; in it`)
	}
	b.warnings = append(b.warnings, b.lost...)
	var libs []string
	if b.libs.last != nil {
		libs = b.libs.last.modules
		b.warnings = append(b.warnings, b.libs.last.warnings...)
	}
	cands := b.o.Candidates
	var files []string
	if cands == nil {
		if b.hasNoPatterns() && len(b.cfg.RawContent) == 0 {
			b.warnings = append(b.warnings, noContent)
		}
		cands = b.content.Candidates()
		for _, e := range content {
			if b.files[e.path] != nil {
				files = append(files, e.path)
			}
		}
	}
	if first {
		for _, message := range b.said {
			b.warn(message)
		}
	}
	built, err := b.engine.Build(cands)
	if err != nil {
		return b.explain3(err)
	}
	e, _ := b.engine.(*tailwind4Engine)
	if e != nil {
		b.noClasses = b.sheet == nil && e.last.HasUtilities() && !e.last.HasClasses() && len(b.sources(e.last.Root(), e.last.Sources())) > 0
	}
	if b.noClasses && b.o.Candidates == nil && !b.hasNoPatterns() {
		found := slices.DeleteFunc(slices.Clone(b.found.files), func(file string) bool { return b.files[file] == nil }) // it is gone
		if !b.usesOwn(built, found) {
			why, _ := b.whyNone(found)
			b.warnings = append(b.warnings, "the stylesheet has no classes, because "+why)
		}
	}
	css := b.res.CSS
	if first || built != b.built {
		out, err := b.o.finish(built, b.version, 0)
		if err != nil {
			return err
		}
		css, b.steps, b.leftOut = out.CSS, nil, nil
		if b.o.SourceMap {
			b.steps = out.Steps
		}
		if skipped := out.Skipped; len(skipped) > 0 {
			var places []string
			if e != nil {
				places = places4(e.last, starts(skipped))
			} else {
				places = tailwind.PlacesAt(b.tree, starts(skipped))
				for i, place := range places {
					if slices.ContainsFunc(b.warnings, func(w string) bool { return strings.HasPrefix(w, place+": ") }) {
						places[i] = "" // an @import that is not inlined
					}
				}
			}
			b.leftOut = leftOut(skipped, places)
		}
		b.tree = nil
	}
	b.warnings = append(b.warnings, b.leftOut...)
	b.built, b.res.SourceMap = built, ""
	if e != nil && e.withMap {
		m := e.sourceMap
		for _, step := range b.steps {
			m = m.Then(step.CSS, step.Starts)
		}
		b.res.SourceMap = m.String()
	}
	b.res.CSS, b.res.Files, b.res.Candidates, b.res.Libraries, b.res.Warnings = css, files, len(cands), libs, b.warnings
	return nil
}

// hasNoPatterns reports whether a config for Tailwind 3 names no files to look for
// classes in.
func (b *Builder) hasNoPatterns() bool { return b.version == 3 && !b.all && len(b.cfg.Content) == 0 }

const noContent = "The `content` option in your Tailwind CSS configuration is missing or empty. Configure your content sources or your generated CSS will be missing styles."

// withoutEffect says which options do nothing with this version of Tailwind CSS.
// They are no errors, because its own command takes them without a word.
func (b *Builder) withoutEffect() (warnings []string) {
	if b.unused != "" {
		warnings = append(warnings, b.unused+" is not used, because Tailwind 4 needs @config in the input CSS for that. If your pages look right, delete it")
	}
	if b.all && b.found != nil {
		var configs []string
		for _, file := range b.found.files {
			if b.files[file] != nil && slices.Contains(tailwind.ConfigFiles, path.Base(file)) {
				configs = append(configs, file)
			}
		}
		const named = 3 // a folder with many projects can have hundreds
		for _, file := range configs[:min(len(configs), named)] {
			warnings = append(warnings, file+" is not used, because it is not in the project's own folder. The option -config can name it, or ConfigPath in Go")
		}
		if more := len(configs) - named; more > 0 {
			warnings = append(warnings, fmt.Sprintf("%d more configs in other folders are not used either", more))
		}
	}
	if b.version == 4 && b.o.Content != nil {
		warnings = append(warnings, "the content globs are not used, because Tailwind 4 needs @source in the input CSS for files that it does not find by itself")
	}
	if b.version == 4 && b.o.NoAutoprefixer {
		warnings = append(warnings, "there is no autoprefixer to leave out, because only Tailwind 3 has one")
	}
	if b.version == 3 && b.o.Optimize {
		warnings = append(warnings, "the option to optimize without minifying has no effect, because only Tailwind 4 has it")
	}
	if b.version == 4 {
		warnings = append(warnings, b.o.withoutLayers()...)
	}
	if opts := b.o.engineOptions(); b.version == 3 && len(b.o.Browsers) > 0 && !opts.Autoprefixer && !opts.Minify {
		warnings = append(warnings, "the browsers change nothing, because Tailwind 3 has them only for vendor prefixes and to minify")
	}
	if b.version == 3 && b.o.SourceMap {
		warnings = append(warnings, "there is no source map, because only Tailwind 4 has them")
	}
	return warnings
}

// withoutLayers returns a warning if there are browsers in which Tailwind 4 can't
// work.
func (o Options) withoutLayers() []string {
	older, _ := o.olderBrowsers()
	none := older.Before(lightningcss.CascadeLayers)
	if len(none) == 0 {
		return nil
	}
	return []string{"the stylesheet does nothing in " + enumerate(none) + ", because Tailwind 4 needs cascade layers. Tailwind 3 is for browsers without them"}
}

// finish is what the options do to the output of that version of Tailwind. It is an error
// when the minified CSS gets longer than most bytes, unless that is 0.
func (o Options) finish(css string, version, most int) (out lightningcss.Output, err error) {
	older, err := o.olderBrowsers()
	if err != nil {
		return out, err
	}
	out.CSS = css
	if version == 4 && o.isOptimized() {
		out, err = lightningcss.OptimizeUpTo(most, css, o.Minify || o.Pipeline == Next, older)
	}
	if err == nil && o.Pipeline == Next {
		first := out
		out, err = runLightningCSS(first.CSS, lightningcss.NextTargets)
		out.Steps = append(first.Steps, out.Steps...)
		if version == 4 {
			out.Skipped = first.Skipped // the others are not places in css
		}
	}
	var wrong *lightningcss.Error
	if errors.As(err, &wrong) {
		// Nobody sees these lines, so the place is what is on it
		err = fmt.Errorf("go4wind: %s, in %q", wrong.Message, oneLine(wrong.Text))
	}
	return out, err
}

// starts returns where in the stylesheet these parts start.
func starts(skipped []lightningcss.Skipped) []int {
	at := make([]int, len(skipped))
	for i, s := range skipped {
		at[i] = s.Pos
	}
	return at
}

// leftOut returns the warnings about CSS of the project that is not in the minified
// stylesheet, because it is not valid. places has a "file:line:column" for each part,
// or "" for what is not from the project's CSS.
func leftOut(skipped []lightningcss.Skipped, places []string) (warnings []string) {
	type warning struct {
		text string
		more int // parts from the same place, or with the same message for the file
	}
	var all []*warning
	known := map[string]*warning{}
	for i, place := range places {
		if place == "" { // any text can have what looks like a class, such as `bg-[var(...)]`
			continue
		}
		s, why := skipped[i], "it is not valid CSS"
		if strings.HasPrefix(s.Text, "@") {
			why = "it is not valid there"
		} else if s.IsRule {
			why = "this selector is not valid"
		}
		message := "left out `" + oneLine(s.Text) + "`, because " + why
		if s.IsLateImport {
			message = lateImport
		}
		if len(s.Lost) > 0 {
			message += ", and with it the declarations before it: " + enumerate(s.Lost)
		}
		file := place
		for range 2 {
			file = file[:strings.LastIndexByte(file, ':')]
		}
		w := cmp.Or(known[place], known[file+message])
		if w != nil {
			w.more++
		} else {
			w = &warning{text: place + ": " + message}
			all = append(all, w)
		}
		known[place], known[file+message] = w, w
	}
	for _, w := range all {
		if w.more > 0 {
			w.text += fmt.Sprintf(" (and %d more like it in this file)", w.more)
		}
		warnings = append(warnings, w.text)
	}
	return warnings
}

// note records that a file changed.
func (b *Builder) note(path string) {
	b.stale = true
	b.changed[filepath.ToSlash(jsmodule.OnDisk(path))] = b.rev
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

// guard runs fn and returns a panic as an error, see caught.
func guard(fn func() error) (err error) {
	defer caught(&err)
	return fn()
}

// caught, deferred, makes an error of a panic. That is how the Go ports refuse some input, and a
// mistake in them comes the same way.
func caught(err *error) {
	if r := recover(); r != nil {
		*err = crash.Error(r)
	}
}
