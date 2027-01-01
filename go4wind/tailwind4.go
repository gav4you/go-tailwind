package go4wind

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// This file builds a stylesheet for Tailwind 4 the way the Tailwind CLI 4.3.5
// does. The input CSS has the config or names a file with it, and a scanner finds
// the content files.

// checkTailwind4 reports an option that is only for Tailwind 3.
func (o Options) checkTailwind4() error {
	if o.Config != nil || o.Plugins != nil {
		return errors.New("go4wind: a stylesheet for Tailwind 4 has its config in it, or names it with @config and @plugin, so Config and Plugins are only for Tailwind 3")
	}
	return nil
}

// isForTailwind3 reports whether there are options that only Tailwind 3 uses.
func (o Options) isForTailwind3() bool {
	return o.checkTailwind4() != nil || o.ConfigPath != "" || o.Content != nil
}

// scansInput reports whether the input CSS is one of the texts that are scanned,
// because it uses variables of the theme. Tailwind's command looks for them there,
// but not its plugins.
func (o Options) scansInput() bool { return !o.isForBundler() }

// loadTailwind4 is load for Tailwind 4.
func (b *Builder) loadTailwind4(l *listing) error {
	if b.input == nil || b.input.changed(b.note) || b.missing {
		b.input, b.missing, b.engine, b.find, b.found, b.stale, b.renewed = deps{}, false, nil, nil, nil, true, true
		b.cssErr = guard(b.compile)
		if b.cssErr == nil {
			*l = b.look(true)
		}
	}
	if err := cmp.Or(b.cssErr, l.err); err != nil {
		b.ahead.stop()
		b.ahead = nil
		return err
	}
	if b.ahead != nil {
		b.ahead.finish()
		b.content = b.ahead.content
	} else if b.content == nil {
		b.content = b.o.newContent4()
	}
	return b.loadContent(l)
}

// newContent4 returns what the class names of the content files go into for Tailwind 4.
func (o Options) newContent4() content {
	names := scanner.NewContent()
	if o.scansInput() {
		names.Set("", []byte(o.InputCSS), "css")
	}
	return foundNames{names}
}

// named is a file or a folder that a stylesheet names.
type named struct {
	path string // "" if there was none
	find func() (path string, err error)
}

func (b *Builder) addNames(names ...named) {
	if !b.once {
		b.names = append(b.names, names...)
	}
}

// namesOther reports whether a name in the stylesheet leads to another file now: that
// of a package which was updated, or one that a new file has too.
func (b *Builder) namesOther(now []string) bool {
	for i, n := range b.names {
		if now[i] != n.path {
			b.note(cmp.Or(now[i], n.path))
			return true
		}
	}
	return false
}

// compile reads the input CSS and what it imports, for the engine, and finds out
// where to look for content files.
func (b *Builder) compile() error {
	if err := b.o.checkTailwind4(); err != nil {
		return err
	}
	compile, options, err := b.stylesheet()
	if err != nil {
		return err
	}
	b.loaded, b.names, b.scan, b.noRoot = nil, nil, nil, ""
	if b.sheet != nil && b.sheet.isScanned {
		b.o.Candidates, b.sheet.isScanned = nil, false
	}
	type name struct{ id, base string }
	imported := map[name]tailwind4.Stylesheet{}
	b.lost = nil
	if b.sheet != nil {
		b.sheet.awaited = nil
	}
	b.inGo = b.o.goFiles(options.Base, func(name string) ([]byte, error) {
		text, err := b.input.read(name)
		b.uses(name, *b.input[name])
		return text, err
	})
	options.LoadStylesheet = func(id, base string) (tailwind4.Stylesheet, error) {
		sheet, ok := imported[name{id, base}]
		if ok {
			return sheet, nil
		}
		sheet, err := b.findStylesheet(id, base)
		if err != nil {
			b.missing = true
			b.sheet.waitFor(err, nil)
			return sheet, err
		}
		if !sheet.IsBuiltIn() {
			b.loaded = append(b.loaded, sheet.Path)
		}
		err = b.input.readStylesheet(&sheet, id, base)
		if b.unsaved != nil && !sheet.IsBuiltIn() {
			if text, ok := b.unsaved(sheet.Path); ok {
				sheet.Content, err = text, nil
			}
		}
		if b.sheet != nil && b.sheet.tree != nil {
			sheet.Content = strings.TrimPrefix(sheet.Content, "\ufeff") // PostCSS counts from after it
		}
		imported[name{id, base}] = sheet
		return sheet, err
	}
	type moduleName struct {
		kind tailwind4.ModuleKind
		name
	}
	modules, hasConfig, runsOther := map[moduleName]*loadedModule{}, false, false
	options.LoadModule = func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
		key := moduleName{r.Kind, name{r.ID, r.Base}}
		m := modules[key]
		if m == nil {
			hasConfig = hasConfig || r.Kind == tailwind4.ConfigModule
			var err error
			if m, err = b.loadModule(r); err != nil {
				b.missing = b.missing || len(m.files) == 0 // there is no file to wait for
				b.sheet.waitFor(err, m.files)
				return tailwind4.Module{}, err
			}
			modules[key] = m
			runsOther = runsOther || hasRegistered() || b.o.LoadModule != nil && m.Repeatable == nil
		}
		m.user = b
		return m.Module, nil
	}
	options.BeforeModules = func(root *tailwind4.Root, rules []tailwind4.Source) {
		if sources := b.sourcesIn(root, rules, options.Base); b.scanOf(sources) == nil {
			b.readAhead(sources)
		}
	}
	engine := &tailwind4Engine{
		compile:  func() (*tailwind4.Compiler, error) { return compile(options) },
		warn:     func(message string) { b.warnings = append(b.warnings, message) },
		withMap:  b.o.SourceMap,
		withTree: b.sheet != nil && b.sheet.tree != nil && !b.o.isOptimized(),
		forNode:  b.sheet != nil,
		inOrder:  b.o.Candidates != nil,
	}
	c, err := engine.compile()
	if b.mistake = nil; err != nil {
		if err = b.explain4(err, options); c == nil || !b.goesOn {
			return err
		}
		b.mistake = err
	}
	folder, err := findRoot(c.Root())
	if err != nil {
		b.missing, b.noRoot = true, rootFolder(c.Root())
		return err
	}
	if b.sheet == nil { // Tailwind's own plugins go on without the folder
		b.addNames(named{folder, func() (string, error) { return findRoot(c.Root()) }})
	}
	engine.compiled, engine.isFixed = c, !runsOther
	b.engine = engine
	b.unused = ""
	switch {
	case b.sheet != nil: // Tailwind's own plugins say nothing about it either
	case b.o.ConfigPath != "":
		if !b.input.has(b.o.ConfigPath) {
			b.unused = b.o.ConfigPath
		}
	case !hasConfig: // many projects still have the one of Tailwind 3
		b.unused = b.o.findConfig(b.input.read)
	}

	if b.sheet != nil && !c.HasUtilities() {
		return nil // there is no use for class names
	}
	sources := b.sourcesIn(c.Root(), c.Sources(), options.Base)
	b.takeScan(sources)
	b.find = b.findIn(sources)
	if b.sheet != nil && b.sheet.tool == bundler {
		b.find = b.sheet.withLoaded(b.find, c.Root())
	}
	return nil
}

// sourcesIn returns where to look for the class names of the stylesheet in the folder base.
// It also notes the sources that it doesn't find.
func (b *Builder) sourcesIn(root *tailwind4.Root, rules []tailwind4.Source, base string) (sources []tailwind4.Source) {
	sources, b.lost = b.inGo.sources(b.sources(root, rules))
	if b.o.Input != "" && b.o.InputCSS == "" && b.o.scansInput() {
		sources = append(sources, tailwind4.Source{Base: base, Pattern: filepath.Base(b.o.Input)})
	}
	return sources
}

// findIn returns a finder for the files that sources name.
func (b *Builder) findIn(sources []tailwind4.Source) finder {
	sources = withoutProgram(sources)
	return func() (*found, error) {
		if f := b.ahead.take(sources); f != nil {
			return f, nil
		}
		return findFiles(sources)
	}
}

// withoutProgram leaves out the program itself, which can be in the folder.
func withoutProgram(sources []tailwind4.Source) []tailwind4.Source {
	if program, err := os.Executable(); err == nil {
		sources = append(sources, tailwind4.Source{Base: filepath.Dir(program), Pattern: filepath.Base(program), Negated: true})
	}
	return sources
}

// findFiles finds the files that sources name.
func findFiles(sources []tailwind4.Source) (*found, error) {
	f := &found{ignore: deps{}}
	scan, err := scanner.Find(sources, f.ignore.read)
	if err != nil {
		return nil, err
	}
	f.scan, f.files = scan, make([]string, len(scan.Files))
	for i, file := range scan.Files {
		f.files[i] = filepath.ToSlash(file)
	}
	slices.Sort(f.files) // on Windows the order can be another one now
	return f, nil
}

// findAll returns a finder for Tailwind 3 without a config, which would find no
// file by itself. It finds those that Tailwind 4 does, but no stylesheets: the
// one that is built has the class names of the last time.
func (b *Builder) findAll() finder {
	find := b.findIn([]tailwind4.Source{{Base: b.o.Dir, Pattern: "**/*"}})
	return func() (*found, error) {
		f, err := find()
		if err == nil {
			f.files = slices.DeleteFunc(f.files, filekind.IsStylesheet)
		}
		return f, err
	}
}

// loadedModule is a plugin or a config for Tailwind 4.
type loadedModule struct {
	tailwind4.Module
	files deps     // that it has read
	user  *Builder // which it reads them for
}

func (m *loadedModule) isRepeatable() bool { return m.Repeatable != nil && m.Repeatable() }

// loadedModules are plugins and configs by their files.
type loadedModules map[moduleFile]*loadedModule

type moduleFile struct {
	kind tailwind4.ModuleKind
	path string
}

// loadModule loads a plugin or a config, or takes the one that it or another stylesheet
// of the Node build has loaded, because running it can take seconds. When this stylesheet
// is compiled again, it is loaded anew if one of its files has changed, and if it can be
// another one without that.
func (b *Builder) loadModule(r tailwind4.ModuleRequest) (*loadedModule, error) {
	m := &loadedModule{files: deps{}, user: b}
	r.ReadFile = func(name string) ([]byte, error) {
		text, err := m.files.read(name)
		m.user.uses(name, *m.files[name])
		return text, err
	}
	load := func() (_ *loadedModule, err error) {
		if b.o.LoadModule != nil {
			m.Module, err = b.o.LoadModule(r)
		} else {
			m.Module, err = tailwind4.LoadModule(r)
		}
		if b.sheet == nil {
			err = withOurs(err, r)
		}
		return m, err
	}
	if b.once {
		return load()
	}
	isOurs := r.Kind == tailwind4.PluginModule && slices.Contains(tailwind4.PluginNames(), r.ID)
	if !isOurs {
		id, err := b.findFile("js", r.ID, r.Base)
		if err != nil {
			return m, err
		}
		r.ID = cmp.Or(id, r.ID)
	}
	find := func() (string, error) { return tailwind4.FindModule(r.ID, r.Base) }
	path, notFound := find()
	b.addNames(named{path, find})
	if isOurs && (notFound != nil || b.o.LoadModule == nil && !tailwind4.HasOtherVersion(r)) {
		return load() // the one in Go, which all can use at the same time
	}
	shared := b.modules
	if b.sheet != nil {
		b.sheet.lockModules()
		shared = b.sheet.shared.loaded
	}
	if notFound != nil {
		return load()
	}
	file := moduleFile{r.Kind, path}
	if m := shared[file]; m != nil && (m != b.modules[file] || m.isRepeatable()) && !m.files.isOld() {
		for path, s := range m.files {
			b.uses(path, *s)
		}
		b.modules[file] = m
		return m, nil
	}
	m, err := load()
	if err == nil {
		shared[file], b.modules[file] = m, m
	}
	return m, err
}

// notInstalled is how the error ends for a config that needs a package which isn't
// there.
const notInstalled = ": it is not installed"

// withOurs adds the plugins that go4wind has to the error for a package that isn't
// there, as with Tailwind 3. In a Node build the errors are in Tailwind's own words.
func withOurs(err error, r tailwind4.ModuleRequest) error {
	if err == nil {
		return nil
	}
	ours := ", and not one of the plugins that go4wind has (" + strings.Join(tailwind4.PluginNames(), ", ") + ")"
	var e *tailwind4.Error
	if errors.As(err, &e) && e.NotFound {
		if r.Kind == tailwind4.PluginModule && !jsmodule.IsLocal(r.ID) {
			return &tailwind4.Error{Message: e.Message + notInstalled + ours}
		}
	} else if strings.HasSuffix(err.Error(), notInstalled) {
		return fmt.Errorf("%w%s", err, ours)
	}
	return err
}

// findStylesheet finds a stylesheet that another one imports. The content is for
// b.input to read.
func (b *Builder) findStylesheet(id, base string) (sheet tailwind4.Stylesheet, err error) {
	path, err := b.findFile("css", id, base)
	if err != nil {
		return sheet, err
	}
	if path != "" {
		sheet = tailwind4.Stylesheet{Base: filepath.Dir(path), Path: path}
	} else {
		var n named
		if sheet, n, err = b.inGo.load(id, base); err != nil {
			return sheet, b.howToImport(err, id, base)
		}
		b.addNames(n)
	}
	if b.isForVite() && !sheet.IsBuiltIn() {
		sheet.Path = filepath.ToSlash(sheet.Path)
	}
	return sheet, nil
}

// readStylesheet reads a stylesheet that one in the folder base imports as id. For one
// that is built in it looks for the package, because that is used once it is there.
func (d deps) readStylesheet(sheet *tailwind4.Stylesheet, id, base string) error {
	if sheet.IsBuiltIn() {
		installed(d.read, id, base)
		return nil
	}
	content, err := d.read(sheet.Path)
	sheet.Content = jsmodule.Text(content)
	return err
}

// installed reports whether there is a package for a name in a stylesheet of the folder
// base.
func installed(read jsmodule.ReadFile, name, base string) bool {
	base, err := filepath.Abs(base)
	if err != nil {
		return false
	}
	_, ok := jsmodule.New(read).Installed(base, name)
	return ok
}

// howToImport adds to the error for an import without a file what is wrong, or what to
// write in place of it. A name that doesn't start with ./ or ../ is that of a package, or
// a path in Go. In a Node build the errors are in Tailwind's own words, but for such a
// path.
func (b *Builder) howToImport(err error, id, base string) error {
	var e *tailwind4.Error
	if !errors.As(err, &e) || !e.NotFound || !canHaveSheet(id) {
		return err
	}
	why := ""
	_, notBeside := tailwind4.FindStylesheet("./"+id, base)
	_, _, notInGo := b.inGo.sheet(id)
	switch {
	case notBeside == nil && b.sheet == nil:
		why = fmt.Sprintf(": without ./ this is the name of a package. For the file, write @import %q", "./"+id)
	case notInGo != nil:
		why = ": " + notInGo.Error()
	case b.sheet == nil && !installed(jsmodule.FromDisk, id, base):
		file := strings.TrimSuffix(path.Base(strings.TrimSuffix(id, "/css")), ".css") + ".css"
		why = fmt.Sprintf("%s. Without Node, put the stylesheet of the package next to this one and write @import %q", notInstalled, "./"+file)
	}
	return &tailwind4.Error{Message: e.Message + why, Err: e.Err, NotFound: true}
}

// findFile asks the Node build for a file, if it can answer. The path is "" when
// it doesn't know it.
func (b *Builder) findFile(kind, name, base string) (path string, err error) {
	if b.sheet == nil || b.sheet.findFile == nil {
		return "", nil
	}
	return b.sheet.findFile(kind, name, base)
}

// uses adds a file that a plugin or a config has read.
func (b *Builder) uses(name string, s source) {
	b.input[name] = &s
	if s.isForServer(name) {
		b.loaded = append(b.loaded, name)
	}
}

// stylesheet returns the function that compiles the stylesheet, and the options
// for it that say where it is from.
func (b *Builder) stylesheet() (compile func(tailwind4.Options) (*tailwind4.Compiler, error), options tailwind4.Options, err error) {
	if b.sheet != nil {
		return b.sheet.compile, b.sheet.options(b.o.Dir), nil
	}
	css := `@import "tailwindcss";`
	options.Base, options.From = b.o.inputDir(), "stdin.css"
	if b.o.hasInput() {
		if css, err = b.o.readInput(b.readSheet); err != nil {
			return nil, options, err
		}
		b.css, options.From = css, b.o.inputName()
		if b.o.isForBundler() {
			options.RebaseURLs, options.NoPropertyFallback = true, strings.HasSuffix(options.From, ".module.css")
		}
	}
	return func(o tailwind4.Options) (*tailwind4.Compiler, error) { return tailwind4.Compile(css, o) }, options, nil
}

// rootFolder returns the folder that the stylesheet names with `source(…)`, up to where a
// pattern starts in it, or "" for none.
func rootFolder(root *tailwind4.Root) string {
	if root == nil || root.None {
		return ""
	}
	folder := root.Pattern
	if i := strings.IndexAny(folder, "*{"); i >= 0 {
		folder = folder[:strings.LastIndexByte(folder[:i], '/')+1]
	}
	return jsmodule.OnDisk(jsmodule.From(root.Base, folder))
}

// findRoot is rootFolder for one that has to exist.
func findRoot(root *tailwind4.Root) (folder string, err error) {
	if folder = rootFolder(root); folder == "" {
		return "", nil
	}
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return "", &tailwind4.Error{Message: fmt.Sprintf("The `source(%s)` does not exist or is not a directory.", root.Pattern), Place: root.Place}
	}
	return folder, nil
}

// tailwind4Engine is the engine for a stylesheet.
type tailwind4Engine struct {
	compile  func() (*tailwind4.Compiler, error)
	compiled *tailwind4.Compiler // for the next build, or nil
	warn     func(message string)
	withMap  bool
	withTree bool
	forNode  bool // a stylesheet of a Node build, where Vite and webpack move an `@import` to the top
	inOrder  bool // the names have the order that they are used in
	isFixed  bool // a plugin only has to run again when a file has changed that it read: none is of a program

	words   map[string]bool     // names that are no class names, so that a build only has to look at new ones
	wordsOf *tailwind4.Compiler // for which they are that
	lost    map[string]*use     // what withoutEffect found out about the classes

	// Of the last build
	classes   []string
	css       string
	said      []string // its warnings
	sourceMap *tailwind4.SourceMap
	tree      *tailwind4.Tree
	last      *tailwind4.Compiler
	warned    int // how many warnings it had before it knew any class
}

func (e *tailwind4Engine) Build(names []string) (css string, err error) {
	c := e.compiled
	e.compiled = nil
	if c == nil && e.last != nil && e.isFixed {
		classes := e.classesIn(names, e.last)
		if slices.Equal(classes, e.classes) {
			e.say()
			return e.css, nil
		}
		// A warning or an error can be about a class that is gone
		if len(e.last.Warnings()) == e.warned {
			if css, err = e.last.BuildOnly(classes); err == nil {
				e.finish(e.last, classes, css)
				return css, nil
			}
		}
	}
	if c == nil {
		if c, err = e.compile(); err != nil {
			return "", err
		}
	}
	e.warned = len(c.Warnings())
	classes := e.classesIn(names, c)
	css, err = c.Build(classes)
	if err != nil {
		if said := c.Warnings()[e.warned:]; len(said) > 0 { // by a plugin that was asked for a class
			err = fmt.Errorf("%w. The plugin says: %s", err, strings.Join(said, " "))
		}
		return "", err
	}
	e.finish(c, classes, css)
	return css, nil
}

// finish notes what a build has made.
func (e *tailwind4Engine) finish(c *tailwind4.Compiler, classes []string, css string) {
	e.classes, e.css, e.last = classes, css, c
	if e.lost == nil || !e.isFixed {
		e.lost = map[string]*use{}
	}
	e.said = slices.Concat(c.Warnings(), unclosed(c), openImports(c), withoutEffect(c, css, classes, e.lost))
	if !e.forNode {
		e.said = append(e.said, lateImports(c)...)
	}
	e.say()
	if e.withMap {
		e.sourceMap = c.SourceMap()
	}
	if e.withTree {
		e.tree = c.Tree()
	}
}

// say gives the warnings of the last build.
func (e *tailwind4Engine) say() {
	for _, message := range e.said {
		e.warn(message)
	}
}

// Tests replace it, because their program has plugins of its own.
var hasRegistered = tailwind4.HasRegistered

// maxWords is how many words an engine remembers besides twice the names that there are:
// while files are edited, there are others all the time.
const maxWords = 10_000

// classesIn leaves out the names that are only words, and sorts the others.
func (e *tailwind4Engine) classesIn(names []string, c *tailwind4.Compiler) []string {
	if e.words == nil || !c.HasSameWords(e.wordsOf) || len(e.words) > 2*len(names)+maxWords {
		e.words = map[string]bool{}
	}
	e.wordsOf = c
	var classes []string
	for _, name := range names {
		if e.words[name] {
			continue
		}
		if c.IsWord(name) {
			e.words[name] = true
		} else {
			classes = append(classes, name)
		}
	}
	if !e.inOrder {
		slices.Sort(classes)
	}
	return classes
}

// unclosed returns a warning for each `(` that takes the rest of its file along.
func unclosed(c *tailwind4.Compiler) (warnings []string) {
	for _, place := range c.Unclosed() {
		missing := tailwind4.Error{Message: "Missing closing ), so this rule and all that comes after it in the file are not in the stylesheet", Place: place}
		if message := missing.Error(); !slices.Contains(warnings, message) { // a file can be imported twice
			warnings = append(warnings, message)
		}
	}
	return warnings
}

const lateImport = "browsers pass over this @import, because other rules come before it. Move it to the top of the input CSS"

// lateImports returns a warning for each `@import` that has no effect, such as that of
// a font after `@import "tailwindcss"`.
func lateImports(c *tailwind4.Compiler) (warnings []string) {
	for _, place := range c.LateImports() {
		late := tailwind4.Error{Message: lateImport, Place: place}
		warnings = append(warnings, late.Error())
	}
	return warnings
}

// openImports returns a warning for each `@import` that lacks its semicolon. Tailwind
// writes CSS that browsers can't use then, and says nothing.
func openImports(c *tailwind4.Compiler) (warnings []string) {
	for _, place := range c.OpenImports() {
		open := tailwind4.Error{Message: "a semicolon is missing at the end of this rule, so browsers pass over all that it imports and over the rule after it", Place: place}
		warnings = append(warnings, open.Error())
	}
	return warnings
}

// places4 returns where the CSS of the project is that is not in the minified
// stylesheet, for leftOut.
func places4(c *tailwind4.Compiler, starts []int) []string {
	type start struct {
		file *tailwind4.File
		at   int
	}
	late := map[start]bool{} // lateImports has a warning about them
	for _, place := range c.LateImports() {
		late[start{place.File, place.Start}] = true
	}
	places := make([]string, len(starts))
	for i, place := range c.PlacesAt(starts) {
		if place != nil && !late[start{place.File, place.Start}] {
			line, column := place.Position()
			places[i] = fmt.Sprintf("%s:%d:%d", place.File.Path, line, column)
		}
	}
	return places
}

// oneLine returns a piece of CSS for a message.
func oneLine(css string) string {
	css = strings.Join(strings.Fields(css), " ")
	if len(css) > 200 {
		css = strings.ToValidUTF8(css[:200], "") + "…"
	}
	return css
}

// sources returns where to look for the class names of a stylesheet for Tailwind 4.
func (b *Builder) sources(root *tailwind4.Root, rules []tailwind4.Source) []tailwind4.Source {
	return append(scanner.SourcesOf(root, rules, b.o.Dir), b.o.frontendSources()...)
}

// compiled returns the stylesheet for Tailwind 4 as it was compiled last.
func (b *Builder) compiled() *tailwind4.Compiler {
	e := b.engine.(*tailwind4Engine)
	return cmp.Or(e.compiled, e.last)
}

// foundNames has the class names in the content files.
type foundNames struct{ *scanner.Content }

func (f foundNames) Set(file, text string) error {
	f.Content.Set(file, []byte(text), extension(file))
	return nil
}

// extension returns what the scanner takes for the extension of a file. The dot
// at the start of `.name` does not start one.
func extension(file string) string {
	return strings.TrimPrefix(path.Ext(strings.TrimPrefix(path.Base(file), ".")), ".")
}

// Candidates returns the names in all files, in no order.
func (f foundNames) Candidates() []string { return f.Names() }
