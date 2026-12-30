package go4wind

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// This file finds the projects in some folders, such as those of an editor, and loads them.

// projectSearch finds the projects and keeps them.
type projectSearch struct {
	o        Options
	settings editorSettings
	folders  []string
	projects []*editorProject
	searched time.Time                 // when the projects were last looked for
	searches int                       // counts what can put a document into another project
	took     time.Duration             // and how long that took
	longest  time.Duration             // that it can take in one folder
	wasCut   bool                      // it took longer than that
	files    projectFiles              // that they were found by
	own      map[string]*editorProject // of single stylesheets, by their real paths

	report   func(what any)  // tells people what went wrong
	reported map[string]bool // once
	onSearch func()          // called when the projects were looked for
	onLoad   func(p *editorProject)
}

func newProjectSearch(o Options) projectSearch {
	return projectSearch{o: o, settings: defaultEditorSettings(), longest: longestSearch, own: map[string]*editorProject{}, reported: map[string]bool{}}
}

// reportOnce is for what can go wrong in the same way each time.
func (s *projectSearch) reportOnce(err error) {
	if err != nil && !s.reported[err.Error()] {
		s.reported[err.Error()] = true
		s.report(err)
	}
}

// addFolder adds a folder to those that are searched, and says if it wasn't one of them.
func (s *projectSearch) addFolder(folder string) bool {
	if folder == "" || slices.Contains(s.folders, filepath.Clean(folder)) {
		return false
	}
	s.folders = append(s.folders, filepath.Clean(folder))
	return true
}

// nameOf returns the name of a file for people, who know it by the folder that is open.
func (s *projectSearch) nameOf(file string) string {
	for _, folder := range s.folders {
		for _, folder := range []string{folder, realFile(folder)} {
			if name, err := filepath.Rel(folder, file); err == nil && filepath.IsLocal(name) {
				return filepath.ToSlash(name)
			}
		}
	}
	return filepath.ToSlash(file)
}

// editorProject is a stylesheet that loads Tailwind 4, or a config for Tailwind 3 with the
// stylesheet that it is for, and what an editor needs of them.
type editorProject struct {
	o      Options
	isOwn  bool            // it is only for one stylesheet, which has an @reference
	dir    string          // the real path of o.Dir
	sheets map[string]bool // its stylesheets as they were found, by their real paths

	b      *Builder             // that loaded it last
	system *intellisense.System // of the last time that it loaded, or nil
	own    map[string]string    // the classes that it has without Tailwind, see ownClasses.ruled
	sorter *Sorter              // in the same way as system
	err    error                // of the last time
	looked time.Time            // when it was last compared with its files
	// isBefore says that system is from before err, or nil. With a mistake in an @apply, a
	// condition or a declaration there is a new one without that, see checkLike.
	isBefore bool

	// good is the Builder of the last time that it loaded, or nil. from is what
	// says there where the class names are, and sources are these files, or nil if nobody asked.
	// isGuess says that somebody asked before it had loaded for the first time.
	good    *Builder
	from    string
	sources *projectSources
	isGuess bool

	takes   func(file string) bool // the files that a setting gives it, or nil
	wrong   string                 // the URI of a file that isn't open and has a mistake, or ""
	unnamed deps                   // that problems were found with, and that its stylesheet doesn't name
}

// projectSources says where the class names of a project are.
type projectSources struct {
	named map[string]bool // the files that the stylesheet or the config names
	found time.Time       // when these were looked for
	root  string          // the folder that the stylesheet names, or ""
	isAll bool            // all of the project's folder is searched
}

// canLack reports whether a file has come since the others were looked for, so that the project
// can name it too.
func (is *projectSources) canLack(file string) bool {
	info, err := os.Stat(file)
	return err == nil && !is.named[file] && info.ModTime().After(is.found.Add(-2*time.Second)) // a clock can go in steps of 2 s
}

// isFor reports whether two projects are the same.
func (p *editorProject) isFor(o Options) bool {
	return p.o.Input == o.Input && p.o.ConfigPath == o.ConfigPath && p.o.Dir == o.Dir && p.o.Version == o.Version
}

// allProjects returns the projects, with those of single stylesheets.
func (s *projectSearch) allProjects() []*editorProject {
	return slices.AppendSeq(slices.Clone(s.projects), maps.Values(s.own))
}

// isPinned reports whether the options say which project there is.
func (o Options) isPinned() bool {
	return o.hasInput() || o.isForTailwind3() || o.Version != 0
}

// projectOf returns the project that a document belongs to, as its files are now. It is nil
// if there is none.
func (s *projectSearch) projectOf(d *editorDoc) *editorProject {
	if s.searched.IsZero() || d.project == nil && time.Since(s.searched) > max(5*time.Second, 20*s.took) {
		s.findProjects()
	}
	if d.searches != s.searches {
		d.project = s.findProjectOf(d)
		d.searches = s.searches // that can have looked for them again
	}
	if d.project != nil {
		s.load(d.project)
	}
	return d.project
}

func (s *projectSearch) findProjectOf(d *editorDoc) *editorProject {
	if s.o.isPinned() {
		return s.projects[0]
	}
	if d.file == "" {
		if len(s.projects) == 1 {
			return s.projects[0]
		}
		return nil
	}
	file := realFile(d.file)
	d.isNew = isNew(file)
	// The editor can have only this file open, or a folder of the project without a stylesheet
	isIn := slices.ContainsFunc(s.folders, func(folder string) bool { return isInFolder(file, realFile(folder)) })
	for _, names := range [][]string{rootNames, rootNames[:1]} {
		if isIn && len(s.projects) > 0 {
			break
		}
		if folder := folderAbove(filepath.Dir(d.file), "", names); folder != "" && s.addFolder(folder) {
			s.findProjects()
			isIn = true
		}
	}
	for _, p := range s.projects {
		if p.sheets[file] {
			return p
		}
	}
	if p := s.ownProject(d, file); p != nil {
		return p
	}
	if len(s.settings.named) > 0 {
		return first(slices.DeleteFunc(slices.Clone(s.projects), func(p *editorProject) bool { return !p.takes(file) }))
	}
	if len(s.projects) < 2 {
		return first(s.projects)
	}
	// The one in the deepest folder around the document, or all if it is in none of them
	var some, others []*editorProject
	for _, p := range s.projects {
		switch {
		case !isInFolder(file, p.dir) || len(some) > 0 && len(p.dir) < len(some[0].dir):
			others = append(others, p)
		case len(some) > 0 && len(p.dir) > len(some[0].dir):
			some, others = []*editorProject{p}, append(others, some...)
		default:
			some = append(some, p)
		}
	}
	if len(some) == 0 {
		some, others = others, nil
	}
	p := some[0]
	if len(some) > 1 {
		p = s.bestOf(some, file)
	}
	// Another one can still name the document
	others = slices.DeleteFunc(others, func(p *editorProject) bool { return !p.canName() })
	if len(others) > 0 && s.covers(p, file) < 2 {
		if other := s.bestOf(others, file); s.covers(other, file) == 2 {
			p = other
		}
	}
	return p
}

// canName reports whether a project says where its class names are, going by its text only.
func (p *editorProject) canName() bool {
	text, _ := jsmodule.FromDisk(p.o.Input)
	return p.o.Version != 4 || bytes.Contains(text, []byte("source"))
}

// bestOf returns the project whose sources fit a file best, or else the one that is nearest.
func (s *projectSearch) bestOf(projects []*editorProject, file string) *editorProject {
	folder := filepath.Dir(file)
	far := func(p *editorProject) int { return distance(folder, filepath.Dir(p.main())) }
	projects = slices.SortedFunc(slices.Values(projects), func(a, b *editorProject) int {
		return cmp.Or(far(a)-far(b), cmp.Compare(a.main(), b.main()))
	})
	const most = 8 // to load only to compare them
	best, covers := projects[0], -1
	for _, p := range projects[:min(len(projects), most)] {
		if n := s.covers(p, file); n > covers {
			best, covers = p, n
		}
	}
	return best
}

func first(projects []*editorProject) *editorProject {
	if len(projects) == 0 {
		return nil
	}
	return projects[0]
}

// main returns the file that a project is named after.
func (p *editorProject) main() string { return cmp.Or(p.o.Input, p.o.ConfigPath, p.o.Dir) }

// covers says how well the sources of a project fit a file: 2 if the stylesheet or the config
// names it or a folder that it is in, and 1 if all of the project is searched and it is there.
//
// With a mistake in a project nobody knows its sources. They are those from before it then. If
// there are none, they are what is next to its stylesheet, unless that names no sources: classes
// of another project would not be right.
func (s *projectSearch) covers(p *editorProject, file string) int {
	s.load(p)
	if p.isGuess = p.good == nil; !p.isGuess && (p.sources == nil || p.sources.canLack(file)) {
		p.sources = p.findSources()
	}
	is := p.sources
	if is == nil {
		is = &projectSources{isAll: !p.canName()}
		if !is.isAll {
			is.root = filepath.Dir(realFile(p.main()))
		}
	}
	switch {
	case is.named[file] || is.named[alike(file)] && isNew(file) || is.root != "" && isInFolder(file, is.root):
		return 2
	case is.isAll && isInFolder(file, p.dir):
		return 1
	}
	return 0
}

func (p *editorProject) findSources() *projectSources {
	is := &projectSources{named: map[string]bool{}, found: time.Now()}
	var files []string
	if p.good.version == 4 {
		files, _ = scanner.Files(p.good.compiled().Sources())
		root := p.good.compiled().Root()
		is.isAll = root == nil
		if folder, err := findRoot(root); err == nil && folder != "" {
			is.root = realFile(folder)
		}
	} else if p.good.cfg != nil {
		files, _ = tailwind.GlobFiles(p.good.o.Dir, p.good.cfg.Content)
	}
	for _, file := range files {
		file = realFile(file)
		is.named[file], is.named[alike(file)] = true, true
	}
	return is
}

// alike stands for the files of the same kind in a folder. What finds one of them most likely
// finds a new one too, once it is saved.
func alike(file string) string {
	return filepath.ToSlash(filepath.Dir(file)) + "/*" + filepath.Ext(file)
}

func isNew(file string) bool {
	_, err := os.Stat(file)
	return errors.Is(err, fs.ErrNotExist)
}

var referenceRe = lazyregexp.New(`(?m)^\s*@reference\s+["']`)

// ownProject returns the project of a stylesheet that nothing imports and that names the one
// with its theme, as those of components do.
func (s *projectSearch) ownProject(d *editorDoc, file string) *editorProject {
	if !filekind.IsStylesheet(file) || !referenceRe.MatchString(d.text.Content) {
		return nil
	}
	if text, err := jsmodule.FromDisk(d.file); err != nil || !referenceRe.Match(text) {
		delete(s.own, file)
		return nil // it isn't saved yet
	}
	p := s.own[file]
	if p == nil {
		o := s.o
		o.Input, o.Version, o.Dir = d.file, 4, s.folderOf(d.file)
		p = &editorProject{o: o, isOwn: true, dir: realFile(o.Dir), sheets: map[string]bool{file: true}}
		s.own[file] = p
	}
	s.load(p)
	if p.system == nil {
		return nil
	}
	return p
}

// load reads the files of a project if they are new or have changed.
func (s *projectSearch) load(p *editorProject) {
	const again = time.Second
	if p.b != nil {
		if time.Since(p.looked) < again {
			return
		}
		p.looked = time.Now()
		if !p.b.isOld() {
			if p.unnamed.isOld() {
				p.unnamed = nil
				s.onLoad(p)
			}
			return
		}
	}
	b := NewBuilder(p.o)
	var system *intellisense.System
	err := guard(func() (err error) {
		system, err = b.loadSystem()
		return err
	})
	p.b, p.err, p.looked = b, err, time.Now()
	if p.isBefore = system == nil; !p.isBefore {
		from := b.sourcesNamed()
		if p.isGuess || p.good != nil && from != p.from {
			s.searches++
		}
		p.system, p.sorter, p.good, p.from, p.sources, p.isGuess = system, b.sorter(), b, from, nil, false
		system.SetOwn(p.own)
		s.settings.applyTo(system)
	}
	s.onLoad(p)
}

// sourcesNamed returns what says where the class names are.
func (b *Builder) sourcesNamed() string {
	if b.version == 4 {
		c := b.compiled()
		root := c.Root()
		if root != nil {
			root.Place = nil
		}
		return fmt.Sprintf("%+v %+v", c.Sources(), root)
	}
	return fmt.Sprintf("%q", b.cfg.Content)
}

// isOld reports whether the files that a stylesheet and its config come from are not as they
// were.
func (b *Builder) isOld() bool {
	for _, d := range []deps{b.versionOf, b.config, b.input} {
		if d.isOld() {
			return true
		}
	}
	for _, n := range b.names { // of packages, and files that weren't there
		if path, _ := n.find(); path != n.path {
			return true
		}
	}
	return b.missing
}

// loadSystem loads what an editor asks about the Tailwind of a project. With a mistake in a rule
// that defines nothing, there is a system all the same, and the error says what is wrong.
func (b *Builder) loadSystem() (*intellisense.System, error) {
	if err := b.o.check(); err != nil {
		return nil, err
	}
	if err := b.loadVersion(); err != nil {
		return nil, err
	}
	if b.version == 4 {
		b.input, b.goesOn = deps{}, true
		if err := b.compile(); err != nil {
			return nil, err
		}
		return intellisense.For4(b.compiled()), b.mistake
	}
	if err := b.loadInput(); err != nil {
		return nil, err
	}
	if _, err := b.loadConfig(); err != nil {
		return nil, err
	}
	options := b.o.engineOptions()
	options.ReadFile = b.readSheet
	e, err := b.shared().Editor(b.css, options)
	if b.mistake = b.explain3(err); err != nil && b.goOn(err, func() (err error) {
		e, err = b.shared().Editor(b.css, options)
		return err
	}) != nil {
		return nil, b.mistake
	}
	return intellisense.For3(b.cfg, e), b.mistake
}

// ---- finding projects ----

// sheetInfo is what a stylesheet says about the project that it is in.
type sheetInfo struct {
	kind    filekind.Kind
	imports []string
	config  string // that it names with @config, or ""
}

func (a sheetInfo) equal(b sheetInfo) bool {
	return a.kind == b.kind && a.config == b.config && slices.Equal(a.imports, b.imports)
}

// projectFiles are the files in the folders of an editor that tell which projects there are.
type projectFiles struct {
	sheets   map[string]sheetInfo
	configs  map[string]bool
	excludes []func(file string) bool // that a setting leaves out
}

func (f *projectFiles) isExcluded(file string) bool {
	return slices.ContainsFunc(f.excludes, func(excludes func(string) bool) bool { return excludes(file) })
}

var configNameRe = lazyregexp.New(`@config\s*(?:"([^"\n]+)"|'([^'\n]+)')`)

func readSheet(file string) (s sheetInfo, ok bool) {
	b, err := jsmodule.FromDisk(file)
	if err != nil || len(b) > maxSource {
		return s, false
	}
	css := string(b)
	sign, imports := filekind.FindSign(css)
	s.kind, s.imports = sign.Kind, imports
	if strings.Contains(css, "@config") {
		if m := configNameRe.FindStringSubmatch(cssCommentRe.ReplaceAllString(css, "")); m != nil {
			s.config = filepath.Join(filepath.Dir(file), filepath.FromSlash(m[1]+m[2]))
		}
	}
	if s.kind == filekind.Uses4 && strings.Contains(css, "@tailwind utilities") {
		s.kind = filekind.Loads4
	}
	return s, true
}

// add notes a file, if it is one of them.
func (f *projectFiles) add(file string) {
	if f.isExcluded(file) {
		return
	}
	if filekind.IsStylesheet(file) {
		if s, ok := readSheet(file); ok {
			f.sheets[file] = s
		}
	} else if slices.Contains(tailwind.ConfigFiles, filepath.Base(file)) {
		f.configs[file] = true
	}
}

// isNews reports whether a file that has changed, come or gone can make another project of
// what there is.
func (f *projectFiles) isNews(file string) bool {
	_, err := os.Stat(file)
	real := realFile(file)
	switch {
	case f.isExcluded(real):
		return false
	case filekind.IsStylesheet(file):
		last, known := f.sheets[real]
		now, ok := readSheet(real)
		if err != nil || !ok {
			return known && last.kind > filekind.Uses
		}
		return !now.equal(last)
	case slices.Contains(tailwind.ConfigFiles, filepath.Base(file)):
		return f.configs[real] != (err == nil)
	}
	return false
}

// longestSearch is how long to look for projects in a folder. Some people open the one with
// all that they have.
const longestSearch = 10 * time.Second

var errTooLong = errors.New("it has too many files")

// findProjects looks for the projects in the folders.
func (s *projectSearch) findProjects() {
	start := time.Now()
	old := s.allProjects()
	s.projects, s.files, s.wasCut = nil, projectFiles{sheets: map[string]sheetInfo{}, configs: map[string]bool{}}, false
	if s.o.isPinned() {
		s.projects = []*editorProject{{o: s.o, dir: realFile(cmp.Or(s.o.Dir, "."))}}
	} else {
		for _, folder := range s.folders {
			if excludes, err := tailwind.MatchGlobs(realFile(folder), s.settings.Tailwind.Files.Exclude); err != nil {
				s.reportOnce(fmt.Errorf("go4wind can't use the setting tailwindCSS.files.exclude: %w", err))
			} else {
				s.files.excludes = append(s.files.excludes, excludes)
			}
			start := time.Now()
			err := Options{Dir: folder}.walkUntil(func(file string, copied bool) error {
				if !copied {
					s.files.add(file)
				}
				if time.Since(start) > s.longest {
					return errTooLong
				}
				return nil
			})
			if s.wasCut = s.wasCut || err == errTooLong; err == errTooLong {
				s.report("go4wind has not looked for projects in all of " + folder + ", because it has too many files. The options -input and -config can name the one to use")
			}
		}
		s.projects = s.files.projects(s)
	}
	for i, p := range s.projects {
		for _, q := range old {
			if q.isFor(p.o) {
				q.sheets, q.takes, q.sources = p.sheets, p.takes, nil
				s.projects[i] = q
			}
		}
	}
	for file, p := range s.own {
		if _, err := os.Stat(file); err != nil || slices.ContainsFunc(s.projects, func(q *editorProject) bool { return q.sheets[file] || q == p }) {
			delete(s.own, file)
		}
	}
	s.searched = time.Now()
	s.searches++
	s.took = s.searched.Sub(start)
	s.onSearch()
}

// projects returns the projects that the files make, in the order of their folders. Those that
// a setting names are in its order.
func (f projectFiles) projects(s *projectSearch) []*editorProject {
	if len(s.settings.named) == 0 {
		all := f.from(s, f.starts(), slices.Sorted(maps.Keys(f.configs)), false)
		slices.SortStableFunc(all, func(a, b *editorProject) int { return cmp.Compare(a.main(), b.main()) })
		return all
	}
	var all []*editorProject
	for _, folder := range s.folders {
		for _, n := range s.settings.named {
			file := realFile(filepath.Join(folder, filepath.FromSlash(n.file)))
			if filepath.IsAbs(n.file) {
				file = realFile(n.file)
			}
			takes, err := tailwind.MatchGlobs(realFile(folder), n.globs)
			if err == nil {
				_, err = os.Stat(file)
			}
			if err != nil {
				s.reportOnce(fmt.Errorf("go4wind can't use %q in the setting tailwindCSS.experimental.configFile: %w", n.file, err))
				continue
			}
			var starts, configs []string
			if filekind.IsStylesheet(file) {
				starts = []string{file}
				if _, ok := f.sheets[file]; !ok { // it is in a folder that nobody looks in
					f.sheets[file], _ = readSheet(file)
				}
			} else {
				configs = []string{file}
			}
			for _, p := range f.from(s, starts, configs, true) {
				p.takes = takes
				all = append(all, p)
			}
		}
	}
	return all
}

// from returns the projects of these stylesheets and configs. isNamed says that somebody named
// them.
func (f projectFiles) from(s *projectSearch, starts, configs []string, isNamed bool) (all []*editorProject) {
	add := func(o Options, sheets []string) {
		for _, p := range all {
			if p.isFor(o) {
				for _, sheet := range sheets {
					p.sheets[sheet] = true
				}
				return
			}
		}
		p := &editorProject{o: o, dir: realFile(o.Dir), sheets: map[string]bool{}}
		for _, sheet := range sheets {
			p.sheets[sheet] = true
		}
		all = append(all, p)
	}
	used := map[string]bool{} // the configs that have a project, or that a stylesheet names
	for _, sheet := range f.sheets {
		if sheet.config != "" {
			used[sheet.config] = true
		}
	}
	var folders4 []string
	type start struct {
		file   string
		sheets []string
	}
	var for3 []start
	for _, file := range starts {
		sheets := f.reach(file)
		version, config := 0, ""
		for _, sheet := range sheets {
			info := f.sheets[sheet]
			config = cmp.Or(config, info.config)
			switch {
			case info.kind == filekind.Loads4:
				version = 4
			case info.kind == filekind.Loads3:
				version = max(version, 3)
			}
		}
		if version == 0 && !isNamed { // it only has the utilities, as both versions can
			version = cmp.Or(asksFor(s.folderOf(file)), 3) // as a build takes it
		}
		o := s.o
		o.Input, o.Version, o.Dir = file, version, s.folderOf(file)
		if version != 3 {
			folders4 = append(folders4, o.Dir)
			add(o, sheets)
			continue
		}
		for3 = append(for3, start{file, sheets})
	}
	for _, at := range for3 {
		o := s.o
		o.Input, o.Version, o.Dir = at.file, 3, s.folderOf(at.file)
		named := ""
		for _, sheet := range at.sheets {
			named = cmp.Or(named, f.sheets[sheet].config)
		}
		if named != "" {
			o.Dir = filepath.Dir(named)
		} else if config := f.nearestConfig(at.file); config != "" {
			o.ConfigPath, o.Dir, used[config] = config, filepath.Dir(config), true
		}
		if isPreprocessed(o.Input) { // a bundler makes CSS of it first
			o.Input = ""
			if named != "" {
				o.ConfigPath = named
			}
		}
		add(o, at.sheets)
	}
	for _, config := range configs {
		dir := filepath.Dir(config)
		isLeftOver := slices.ContainsFunc(folders4, func(folder string) bool {
			// A build goes by the stylesheet, also where package.json still asks for version 3
			return folder == dir || (isInFolder(folder, dir) || isInFolder(dir, folder)) && asksFor(dir) != 3
		})
		if used[config] || isLeftOver || slices.ContainsFunc(all, func(p *editorProject) bool {
			return p.o.Version == 3 && p.o.ConfigPath != "" && filepath.Dir(p.o.ConfigPath) == dir
		}) {
			continue
		}
		o := s.o
		o.ConfigPath, o.Version, o.Dir = config, 3, dir
		add(o, nil)
	}
	return all
}

// isPreprocessed reports whether a stylesheet is no CSS yet.
func isPreprocessed(file string) bool {
	switch filepath.Ext(file) {
	case ".scss", ".sass", ".less", ".styl":
		return true
	}
	return false
}

// asksFor returns the version of Tailwind that the package.json in a folder asks for, or 0.
func asksFor(folder string) int {
	text, err := os.ReadFile(filepath.Join(folder, "package.json"))
	switch {
	case err != nil:
		return 0
	case packageWith3.Match(text):
		return 3
	case packageWith4.Match(text):
		return 4
	}
	return 0
}

// starts returns the stylesheets that load Tailwind and that no other one imports, sorted. Of
// one that others import it returns those.
func (f projectFiles) starts() []string {
	importers := map[string][]string{}
	for file, sheet := range f.sheets {
		for _, name := range sheet.imports {
			if imported := f.imported(file, name); imported != "" && imported != file {
				importers[imported] = append(importers[imported], file)
			}
		}
	}
	found := map[string]bool{}
	for file, sheet := range f.sheets {
		if sheet.kind != filekind.Either && sheet.kind != filekind.Loads3 && sheet.kind != filekind.Loads4 {
			continue
		}
		seen, none := map[string]bool{file: true}, true
		for next := []string{file}; len(next) > 0; next = next[1:] {
			if len(importers[next[0]]) == 0 {
				found[next[0]], none = true, false
			}
			for _, importer := range importers[next[0]] {
				if !seen[importer] {
					seen[importer] = true
					next = append(next, importer)
				}
			}
		}
		if none { // they import each other
			found[file] = true
		}
	}
	return slices.Sorted(maps.Keys(found))
}

// reach returns a stylesheet and those that it imports.
func (f projectFiles) reach(file string) []string {
	all := []string{file}
	for i := 0; i < len(all); i++ {
		for _, name := range f.sheets[all[i]].imports {
			if imported := f.imported(all[i], name); imported != "" && !slices.Contains(all, imported) {
				all = append(all, imported)
			}
		}
	}
	return all
}

// imported returns the stylesheet of the project that one means by a name, or "".
func (f projectFiles) imported(file, name string) string {
	name = filepath.FromSlash(strings.TrimPrefix(name, "~"))
	path := filepath.Join(filepath.Dir(file), name)
	for _, path := range []string{path, path + ".css", path + ".scss", filepath.Join(filepath.Dir(path), "_"+filepath.Base(path)+".scss"), path + ".pcss"} {
		if _, ok := f.sheets[path]; ok {
			return path
		}
	}
	return ""
}

// nearestConfig returns the config for Tailwind 3 that a stylesheet goes with: the next one
// further up, or else the one that is least far away. It is "" when there is none.
func (f projectFiles) nearestConfig(file string) string {
	dir := filepath.Dir(file)
	best, least := "", 0
	for _, config := range slices.Sorted(maps.Keys(f.configs)) {
		folder := filepath.Dir(config)
		far := distance(dir, folder)
		if !isInFolder(dir, folder) {
			far += 1000
		}
		if best == "" || far < least {
			best, least = config, far
		}
	}
	return best
}

// folderOf returns the folder of the project that a file is in: the next one further up with
// a go.mod, a package.json or a git repository, or else the one that is open in the editor.
func (s *projectSearch) folderOf(file string) string {
	dir, last := filepath.Dir(file), ""
	for _, folder := range s.folders {
		if folder = realFile(folder); isInFolder(realFile(file), folder) && len(folder) > len(last) {
			last = folder
		}
	}
	return cmp.Or(folderAbove(dir, last, rootNames), last, dir)
}

// rootNames are what the root of a project has one of. The first is that of a repository.
var rootNames = []string{".git", "go.mod", "package.json"}

// folderAbove returns the next folder from dir up that has one of some names, but none above
// last. It is "" when there is none.
func folderAbove(dir, last string, names []string) string {
	for {
		for _, name := range names {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				return dir
			}
		}
		up := filepath.Dir(dir)
		if up == dir || last != "" && realFile(dir) == last {
			return ""
		}
		dir = up
	}
}

// isInFolder reports whether a file or a folder is in a folder, or is that.
func isInFolder(file, folder string) bool {
	rel, err := filepath.Rel(folder, file)
	return err == nil && filepath.IsLocal(rel)
}

// distance returns how many folders there are between two.
func distance(from, to string) int {
	rel, err := filepath.Rel(from, to)
	if err != nil {
		return 1000
	}
	if rel == "." {
		return 0
	}
	return strings.Count(filepath.ToSlash(rel), "/") + 1
}

// realFile returns the path of a file without links. The file does not have to be there.
func realFile(file string) string {
	if abs, err := filepath.Abs(file); err == nil {
		file = abs
	}
	if real, err := filepath.EvalSymlinks(file); err == nil {
		return real
	}
	if dir := filepath.Dir(file); dir != file {
		return filepath.Join(realFile(dir), filepath.Base(file))
	}
	return file
}

// findPackage returns what an npm package or a Go module has by a name that a rule such as
// "plugin" of a stylesheet in a folder gives, or "". It does not ask the go command, because
// an editor waits for it.
func (o Options) findPackage(rule, name, folder string) string {
	if rule == "plugin" || rule == "reference" {
		if file, err := tailwind4.FindModule(name, folder); err == nil {
			return file
		}
		if file, err := tailwind4.FindStylesheet(name, folder); err == nil {
			return file
		}
	}
	if !isGoPath(name) {
		return ""
	}
	inGo := o.goFiles(folder, jsmodule.FromDisk)
	inGo.noGo = true
	if rule != "source" {
		file, _, _ := inGo.sheet(name)
		return file
	}
	moved, _ := inGo.sources([]tailwind4.Source{{Base: folder, Pattern: name}})
	if moved[0].Base == folder {
		return ""
	}
	return filepath.Join(moved[0].Base, filepath.FromSlash(moved[0].Pattern))
}

// ---- changes ----

// filesChanged is called when files were saved, or came or went.
func (s *editorServer) filesChanged(files []string) {
	isNews, isConfig := false, false
	var changed []string // that the checks of other files go by
	for _, file := range files {
		switch name := filepath.Base(file); {
		case filekind.IsStylesheet(file) || slices.Contains(tailwind.ConfigFiles, name):
			isConfig = true
			isNews = isNews || !s.searched.IsZero() && s.files.isNews(file)
		case name == "package.json" || name == "go.mod" || name == "go.sum" || s.isLoaded(file):
			isConfig = true
		case s.isOnlyWords(file):
			continue
		}
		changed = append(changed, realFile(file))
	}
	if isNews {
		s.findProjects()
	}
	if isConfig {
		for _, p := range s.allProjects() {
			p.looked = time.Time{}
		}
		s.searches++ // one that has no open documents can say now that some of them are its own
		s.lookAtAll()
	}
	for _, p := range s.allProjects() {
		// A config can name pages outside of its folder
		if slices.ContainsFunc(changed, func(file string) bool { return isInFolder(file, p.dir) || p.b != nil && s.covers(p, file) == 2 }) {
			s.finder.changed(p, savePause)
		}
	}
}

// isOnlyWords reports whether a page that was saved differs only in its words from what it was
// before. Then the checks of the others go on as they are.
func (s *editorServer) isOnlyWords(file string) bool {
	for _, d := range s.docs {
		if d.file != file {
			continue
		}
		s.lookSoon(d, 0)
		facts := factsOf(d.text.Content)
		if facts == d.facts {
			s.finder.save(realSlashPath(file), d.text.Content)
			return true
		}
		d.facts = facts
	}
	return false
}

// isLoaded reports whether a project was loaded from a file, such as a plugin.
func (s *editorServer) isLoaded(file string) bool {
	return slices.ContainsFunc(s.allProjects(), func(p *editorProject) bool {
		return p.b != nil && (p.b.input[file] != nil || p.b.config[file] != nil)
	})
}

// lookAtAll looks for problems in all documents again.
func (s *editorServer) lookAtAll() {
	for _, d := range s.docs {
		s.lookSoon(d, 0)
	}
}
