package go4wind

import (
	"cmp"
	"errors"
	"fmt"
	"hash/fnv"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/classcheck"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file looks for the problems in the documents of an editor that need more than the
// document: the other files of its project, and a build. That can take a second. So it is a
// goroutine of its own that does it, with its own compilers, and nobody who types has to wait.

// problemFinder looks for problems in documents, one after the other.
type problemFinder struct {
	server *editorServer
	wake   chan struct{}

	mu     sync.Mutex
	wanted []*toLook                    // the last one comes first
	old    map[*editorProject]time.Time // when to read the files of a project again
	kept   map[*editorProject]bool      // the projects that there are, or nil
	saved  []savedPage

	// These are only for the goroutine
	projects  map[*editorProject]*checkedProject
	hasLoaded bool
}

// toLook is a document as it was when somebody asked for its problems. Nothing in it changes.
type toLook struct {
	doc     *editorDoc // only to say which one it is
	project *editorProject
	o       Options // of the project

	file       string // "" for a document without one
	name       string // the file's, with an extension that says how to read it
	text       string
	settings   *intellisense.Settings
	severities map[string]string // of the rules, from the settings
	root       float64           // the font size of the page
	isFirst    bool              // since the document was opened
	// isUnchecked says that nobody wants to know its problems. The files of the project have
	// to be read all the same, for the classes that they have rules for.
	isUnchecked bool
	// sure are the problems that are known already. inGo are sources that aren't there, but
	// that a Go module can have.
	sure, inGo []intellisense.Problem
	// unsaved are the stylesheets that are open, by their real paths. It is nil for a
	// document that the project's stylesheet does not import.
	unsaved  map[string]string
	inEditor bool // which shows a mistake somewhere, also when nobody knows where it is
}

// lookInside finds the problems that show in the document alone, by what a system has.
func (j *toLook) lookInside(parsed *intellisense.Document, system *intellisense.System) {
	j.sure, j.inGo = nil, nil
	if system == nil {
		return
	}
	for _, p := range system.Problems(parsed, j.doc.folder()) {
		if canBeInGo(p, j.text) {
			j.inGo = append(j.inGo, p)
		} else {
			j.sure = append(j.sure, p)
		}
	}
}

// isOff reports whether the settings turn a rule off.
func (j *toLook) isOff(code string) bool { return j.severities[code] == "ignore" }

// savedPage is a file that has other words now, and nothing else that matters.
type savedPage struct{ name, text string }

func newProblemFinder(s *editorServer) *problemFinder {
	return &problemFinder{server: s, wake: make(chan struct{}, 1), old: map[*editorProject]time.Time{}, projects: map[*editorProject]*checkedProject{}}
}

func (f *problemFinder) signal() {
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

// want has a document looked at. A look at an older text of it is no longer needed.
func (f *problemFinder) want(j *toLook) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forget(j.doc)
	f.wanted = append(f.wanted, j)
	if f.kept != nil {
		f.kept[j.project] = true // it can be newer than the list
	}
	f.signal()
}

// drop is for a document that is closed.
func (f *problemFinder) drop(d *editorDoc) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forget(d)
}

func (f *problemFinder) forget(d *editorDoc) {
	f.wanted = slices.DeleteFunc(f.wanted, func(j *toLook) bool { return j.doc == d })
}

// changed says that files of a project have changed, and how long to wait for more. Until
// then the finder goes by what it knows.
func (f *problemFinder) changed(p *editorProject, after time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	at := time.Now().Add(after)
	if last, ok := f.old[p]; ok && last.Before(at) && after == 0 {
		at = last
	}
	f.old[p] = at
	f.signal()
}

// keep has the finder forget all other projects.
func (f *problemFinder) keep(projects []*editorProject) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kept = map[*editorProject]bool{}
	for _, p := range projects {
		f.kept[p] = true
	}
	f.signal()
}

// save is for a page that was saved with nothing in it that changes how others are checked,
// except its words.
func (f *problemFinder) save(name, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved = append(f.saved, savedPage{name, text})
}

var freeMemory = debug.FreeOSMemory // tests don't: they have many servers at once

// run works until the server ends.
func (f *problemFinder) run() {
	const rest = time.Minute // without anything to do
	timer := time.NewTimer(0)
	defer timer.Stop()
	hasNews := false
	for {
		job, project, wait := f.next()
		switch {
		case job != nil:
			f.look(job)
			hasNews = true
			continue
		case project != nil:
			f.server.do(func() { f.server.lookAtAllOf(project) }) // the first of them reads the files
			continue
		}
		if f.hasLoaded { // which leaves much to clean up
			f.hasLoaded = false
			freeMemory()
		}
		isLast := hasNews && wait > rest
		if isLast {
			wait = rest
		}
		timer.Reset(wait)
		select {
		case <-f.wake:
		case <-timer.C:
			if isLast {
				hasNews = false
				for _, p := range f.projects {
					p.rest()
				}
				freeMemory()
			}
		case <-f.server.stop:
			return
		}
	}
}

// next returns what to do: a document to look at, or a project whose documents all need a new
// look. If there is neither it says how long to wait.
func (f *problemFinder) next() (job *toLook, project *editorProject, wait time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.kept != nil {
		maps.DeleteFunc(f.projects, func(p *editorProject, _ *checkedProject) bool { return !f.kept[p] })
		maps.DeleteFunc(f.old, func(p *editorProject, _ time.Time) bool { return !f.kept[p] })
	}
	for _, page := range f.saved {
		for _, p := range f.projects {
			p.saved(page)
		}
	}
	f.saved = nil
	if n := len(f.wanted) - 1; n >= 0 {
		job = f.wanted[n]
		f.wanted = f.wanted[:n]
		return job, nil, 0
	}
	wait = time.Hour
	for p, at := range f.old {
		known := f.projects[p]
		switch left := time.Until(at); {
		case known == nil:
			delete(f.old, p) // it reads the files anyway once it needs them
		case left > 0:
			wait = min(wait, left)
		case !at.Equal(known.asked):
			known.asked = at
			return nil, p, 0
		}
	}
	return nil, nil, wait
}

// look looks at a document, and gives the server what it has found.
func (f *problemFinder) look(j *toLook) {
	p := f.projects[j.project]
	if p == nil {
		p = &checkedProject{o: j.o, isOwn: j.project.isOwn}
		f.projects[j.project] = p
	}
	f.mu.Lock()
	at, isOld := f.old[j.project]
	if isOld = isOld && !time.Now().Before(at); isOld {
		delete(f.old, j.project)
	}
	f.mu.Unlock()
	const longest = 5 * time.Minute // others can change files too, as with git, and not all editors say so
	if p.b == nil || isOld || j.isFirst && time.Since(p.loaded) > longest {
		p.load(f.server.eo.Check, nil) // the server has another goroutine
		f.hasLoaded = true
		var own map[string]string
		if p.c != nil {
			own = p.c.missing.own.ruled
		}
		err := p.err
		f.server.do(func() { f.server.wasBuilt(j.project, own, err) })
	}
	if j.isUnchecked {
		return
	}
	problems, errs := p.look(j, func(some []intellisense.Problem) {
		some = slices.Clone(some)
		f.server.do(func() { f.server.foundSome(j, some) })
	})
	var unnamed deps
	if p.c != nil {
		unnamed = maps.Clone(p.c.others.madeFrom)
	}
	f.server.do(func() {
		j.project.unnamed = unnamed
		for _, err := range errs {
			f.server.reportOnce(err)
		}
		f.server.found(j, problems)
	})
}

// ---- a project ----

// checkedProject is what it takes to look for problems in the documents of a project.
type checkedProject struct {
	o     Options
	isOwn bool // see editorProject
	b     *Builder
	c     *checker
	files []string // that a check of the whole project looks at
	err   error    // why it doesn't build
	// isBefore says that c is from before err, or nil, see editorProject
	isBefore bool
	loaded   time.Time

	shorten *shortener               // for Tailwind 4, once it is needed
	names   *tailwind4.Canonicalizer // that it has, which takes long to get to know all names
	root    float64                  // the font size that they go by
	unseen  map[string]*Problem      // what unscanned has found out
	// asked is the time in problemFinder.old for which all of its documents got a new look. It
	// can have had none then, so that its files are still to be read.
	asked time.Time
}

// load reads the files of the project. What is made of the stylesheet and the config stays if
// these are as they were.
func (p *checkedProject) load(co CheckOptions, from *Builder) {
	p.asked, p.loaded = time.Time{}, time.Now()
	b, names := p.b, p.names
	if b == nil || p.isBefore || b.isOld() {
		b, names = NewBuilder(p.o), nil
		if p.isOwn { // the CSS of classes shows which of them win, and nothing has a place for it
			b.unsaved = func(path string) (string, bool) {
				text, err := jsmodule.FromDisk(path)
				return string(text) + "\n@tailwind utilities source(none);", err == nil && realFile(path) == realFile(p.o.Input)
			}
		}
	}
	b.goesOn, p.isBefore = true, true
	p.err = guard(func() error {
		if err := b.o.check(); err != nil {
			return err
		}
		if err := b.loadVersion(); err != nil {
			return err
		}
		c, files, err := b.checker(co, from)
		if err != nil {
			return err
		}
		c.start(co)
		p.b, p.c, p.files, p.names, p.shorten, p.unseen, p.isBefore = b, c, files, names, nil, map[string]*Problem{}, false
		return b.mistake
	})
	if p.b == nil {
		p.b = b
	}
}

// rest gives back memory while nobody writes.
func (p *checkedProject) rest() {
	if p.c != nil {
		p.c.missing.project = nil // with the text of all pages and code
	}
}

// saved is for a page that has other words now.
func (p *checkedProject) saved(page savedPage) {
	if p.c == nil {
		return
	}
	m := p.c.missing
	if m.words != nil {
		addWords(m.words, page.text)
	}
	m.project, m.scheme = nil, nil
	delete(p.unseen, page.name)
}

// look returns the problems in a document. A rule that fails has an error, and the others go
// on. tell gets those that are known before one that takes long.
func (p *checkedProject) look(j *toLook, tell func([]intellisense.Problem)) (all []intellisense.Problem, errs []error) {
	try := func(rule func() ([]intellisense.Problem, error)) {
		err := guard(func() error {
			more, err := rule()
			all = append(all, more...)
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	err := p.err                  // of the files as they were saved
	var typed *tailwind4.Compiler // of the stylesheets as the editor has them
	if j.unsaved != nil {
		if typed, err = p.tryBuild(j); err == nil && p.err != nil && mistakeIn(p.err, p.o).file == "" {
			err = p.err // such as one in a plugin, which only shows with classes
		}
		if typed != nil { // what the document defines counts in it before it is saved
			j.lookInside(intellisense.NewDocument(j.name, "", j.text, j.settings), intellisense.For4(typed))
		}
	}
	try(func() ([]intellisense.Problem, error) { return j.missingInGo(), nil })
	if p.c != nil {
		if p.b.version == 4 {
			p.b.compiled().BuildOnly(nil) // it forgets the classes of the last document
		}
		d := &doc{file: j.name, src: j.text}
		if j.file != "" {
			d.file = realSlashPath(j.file) + strings.TrimPrefix(j.name, filepath.ToSlash(j.file))
		}
		p.c.find = j.settings.Find
		p.c.startAnew()
		if j.isChecked(p, d) {
			d.isApart = p.c.missing.isApart(d.file)
			try(func() ([]intellisense.Problem, error) { return p.problems(j, d) })
		}
		try(func() ([]intellisense.Problem, error) { return p.applied(j, d, typed) })
		if p.b.version == 4 && p.shorten == nil {
			tell(all)
		}
		try(func() ([]intellisense.Problem, error) { return p.shorter(j, d) })
	}
	if j.isOff(buildError) {
		return all, errs
	}
	if wrong, ok := j.mistake(err); ok && !slices.ContainsFunc(slices.Concat(j.sure, all), func(known intellisense.Problem) bool {
		return known.Start < wrong.End && wrong.Start < known.End // that says it better
	}) {
		all = append(all, wrong)
	}
	return all, errs
}

// missingInGo returns the sources that no Go module has.
func (j *toLook) missingInGo() (all []intellisense.Problem) {
	for _, p := range j.inGo {
		folder := filepath.Dir(j.file)
		source := tailwind4.Source{Base: folder, Pattern: strings.Trim(j.text[p.Start:p.End], `"'`)}
		if _, wrong := j.o.goFiles(folder, jsmodule.FromDisk).sources([]tailwind4.Source{source}); len(wrong) > 0 {
			p.Message = wrong[0]
			all = append(all, p)
		}
	}
	return all
}

// canBeInGo reports whether a problem is that of an @source which names something by its path
// in Go.
func canBeInGo(p intellisense.Problem, src string) bool {
	return p.Code == missingSource && isGoPath(strings.Trim(src[p.Start:p.End], `"'`)) && strings.HasSuffix(strings.TrimRight(src[:p.Start], " \t\r\n"), "@source")
}

// isChecked reports whether a document is one that go4wind check looks at too.
func (j *toLook) isChecked(p *checkedProject, d *doc) bool {
	if filekind.IsStylesheet(j.name) || filekind.IsDocument(j.name) || filekind.Skip(j.name, []byte(j.text)) {
		return false
	}
	if j.file == "" || slices.Contains(p.files, filepath.ToSlash(j.file)) || slices.Contains(p.files, j.file) {
		return true
	}
	rel, isInProject := p.c.missing.rel(d.file)
	if !isInProject && isNew(j.file) {
		isInProject = slices.ContainsFunc(p.files, func(file string) bool { return alike(file) == alike(d.file) })
	}
	return (isInProject || p.c.missing.found[d.file]) && !filekind.IsTest(rel) && !slices.ContainsFunc(strings.Split(rel, "/"), filekind.IsOthers)
}

// The names of go4wind's own rules, by which settings can turn them off.
const (
	unknownClass   = "unknownClass"
	invalidValue   = "invalidValue" // no browser can read it
	forbiddenClass = "forbiddenClass"
	hiddenClass    = "classNotInCSS" // Tailwind doesn't see it
	classNameRule  = "classNameAttribute"
	noEffect       = "cssConflict" // as in Tailwind's server
	needsPlugin    = "needsFormsPlugin"
	textNotCut     = "textNotCut"
	needsMouse     = "needsMouse"
	noFocus        = "noFocusOutline"
	neverSticks    = "neverSticks"
	smallOnPhones  = "smallOnPhones"
	noColorScheme  = "noColorScheme"
	darkBySystem   = "darkMode"
	unseenPage     = "pageNotScanned"
	unknownApplied = "invalidApply"
	shorterClass   = "suggestCanonicalClasses"
	fewerClasses   = "suggestFewerClasses"
	missingSource  = "missingSource"
	buildError     = "buildError"
)

// problems returns what go4wind check says about a document.
func (p *checkedProject) problems(j *toLook, d *doc) (all []intellisense.Problem, err error) {
	c := p.c
	found, _ := c.look(d)
	for _, f := range found {
		code := map[problemKind]string{isUnknown: unknownClass, isIgnoredByBrowsers: invalidValue, isForbidden: forbiddenClass, isMissing: hiddenClass, isForReact: classNameRule}[f.kind]
		if j.isOff(code) {
			continue
		}
		q := intellisense.Problem{Start: f.pos, End: endOf(d.src, f.pos, f.Class), Code: code, Message: f.Message}
		for _, class := range f.Suggestions {
			q.Repairs = append(q.Repairs, intellisense.ReplaceWith(q.Start, q.End, class))
		}
		if f.kind == isForReact {
			q.Repairs = []intellisense.Repair{intellisense.ReplaceWith(q.Start, q.End, "class")}
			q.Repairs[0].IsSafe = true
		}
		all = append(all, q)
	}
	lists := c.lists(d.file, d.src)
	if !j.isOff(noEffect) {
		lost, err := c.contrary.lossesIn(c, d.src, lists)
		if err != nil {
			return all, err
		}
		all = append(all, lost...)
	}
	for _, rule := range []struct {
		code string
		find func(*checker) (findings, error)
	}{
		{needsPlugin, c.fields.problems}, {textNotCut, c.cuts.problems}, {needsMouse, c.hovers.problems}, {noFocus, c.tabs.problems}, {neverSticks, c.sticks.problems},
		{smallOnPhones, c.smalls.problems}, {noColorScheme, c.drawn.problems},
		{darkBySystem, func(c *checker) (findings, error) { f, err := c.themes.problems(c); return f, err }},
	} {
		if j.isOff(rule.code) {
			continue
		}
		of, err := rule.find(c)
		if err != nil {
			return all, err
		}
		for _, one := range of[d.file] {
			start := offsetOf(d.src, one.Line, one.Column)
			q := intellisense.Problem{Start: start, End: endOf(d.src, start, one.Class), Code: rule.code, Message: one.Message}
			for _, class := range one.Suggestions {
				q.Repairs = append(q.Repairs, intellisense.ReplaceWith(q.Start, q.End, class))
			}
			if rule.code == smallOnPhones {
				q.Repairs = append(q.Repairs, addViewport(d, start))
			}
			all = append(all, q)
		}
	}
	if one := p.unscanned(j, d); one != nil && !j.isOff(unseenPage) {
		for _, l := range lists {
			if i := slices.IndexFunc(l.Words, func(w classfind.Word) bool { return w.Text == one.Class }); i >= 0 {
				all = append(all, intellisense.Problem{Start: l.Words[i].Pos, End: l.Words[i].Pos + len(one.Class), Code: unseenPage, Message: one.Message})
				break
			}
		}
	}
	return all, nil
}

// unscanned returns the problem that no pattern matches the file of a document, if it has
// that. It is found out only once after each time that the file was saved, because that can
// take long.
func (p *checkedProject) unscanned(j *toLook, d *doc) *Problem {
	m := p.c.missing
	if j.file == "" || m.found[d.file] || !m.isKnown() {
		return nil
	}
	one, ok := p.unseen[d.file]
	if !ok {
		if pages, err := m.pages(p.c, []string{j.file}); err == nil && len(pages) > 0 {
			one = &pages[0].problem
		}
		p.unseen[d.file] = one
	}
	return one
}

// endOf returns where a class that is written at a place ends, or the word there that stands
// for it.
func endOf(src string, start int, class string) int {
	if class != "" && strings.HasPrefix(src[start:], class) {
		return start + len(class)
	}
	if m := tagStartRe.FindString(src[start:]); m != "" {
		return start + len(m)
	}
	end := start
	for end < len(src) && !strings.ContainsRune(" \t\r\n\f\"'`<>", rune(src[end])) {
		end++
	}
	return max(end, min(start+1, len(src)))
}

var tagStartRe = lazyregexp.New(`^<[\w:.-]+`)

// offsetOf is the reverse of position.
func offsetOf(src string, line, column int) int {
	start := 0
	for ; line > 1; line-- {
		i := strings.IndexByte(src[start:], '\n')
		if i < 0 {
			return len(src)
		}
		start += i + 1
	}
	for ; column > 1 && start < len(src); column-- {
		_, size := utf8.DecodeRuneInString(src[start:])
		start += size
	}
	return start
}

// ---- @apply ----

var utilityNameRe = lazyregexp.New(`@utility\s+([^\s{]+)`)

// definedIn returns what matches the names that a stylesheet has a @utility for.
func definedIn(css string) (names []*regexp.Regexp) {
	for _, m := range utilityNameRe.FindAllStringSubmatch(css, -1) {
		names = append(names, matching(m[1]))
	}
	return names
}

// isOneOf reports whether one of the names is that of a class, without its variants.
func isOneOf(names []*regexp.Regexp, class string) bool {
	parts := splitOutside(class, ":")
	return slices.ContainsFunc(names, func(re *regexp.Regexp) bool { return re.MatchString(strings.Trim(parts[len(parts)-1], "!")) })
}

// applied returns the problems with the classes in the @apply rules of a document. typed is what
// has the classes if stylesheets are not saved yet, or nil.
func (p *checkedProject) applied(j *toLook, d *doc, typed *tailwind4.Compiler) (all []intellisense.Problem, err error) {
	var lists []list
	for _, words := range classfind.Applied(d.file, d.src) {
		lists = append(lists, list{List: classfind.List{Kind: classfind.Attr, Words: words}, exist: len(words)})
	}
	if len(lists) == 0 {
		return nil, nil
	}
	c := p.c
	var isOwn func(class string) bool // that the document itself has
	if c.missing.version == 3 {
		own := &ownClasses{names: map[string]bool{}, tailwind: c.Checker}
		own.add(classfind.Styled(d.file, d.src))
		isOwn = func(class string) bool { return own.has(class) || c.missing.own.has(class) }
	} else {
		own := definedIn(d.src)
		isOwn = func(class string) bool { return isOneOf(own, class) }
	}
	if !j.isOff(unknownApplied) {
		known := c.Checker
		if typed != nil {
			known = classcheck.Tailwind4(typed, c.missing.own.has)
		}
		for _, l := range lists {
			for _, w := range l.Words {
				if known.Has(w.Text) || strings.ContainsAny(w.Text, "${}") || strings.HasPrefix(w.Text, "@") || w.Text == "!important" || isOwn(w.Text) {
					continue
				}
				f := known.Judge(w.Text)
				q := intellisense.Problem{Start: w.Pos, End: w.Pos + len(w.Text), Code: unknownApplied, Message: "can't apply the " + c.message(w.Text, f)}
				if !strings.HasPrefix(q.Message, "can't apply the unknown") {
					q.Message = c.message(w.Text, f)
				}
				for _, class := range f.Suggestions {
					q.Repairs = append(q.Repairs, intellisense.ReplaceWith(q.Start, q.End, class))
				}
				all = append(all, q)
			}
		}
	}
	if j.isOff(noEffect) {
		return all, nil
	}
	c.startAnew()
	c.contrary.look(c, d.file, d.src, lists)
	lost, err := c.contrary.lossesIn(c, d.src, lists)
	return append(all, lost...), err
}

// ---- shorter names ----

// shorter returns the class names that have a shorter form.
func (p *checkedProject) shorter(j *toLook, d *doc) (all []intellisense.Problem, err error) {
	if p.b.version != 4 || j.isOff(shorterClass) && j.isOff(fewerClasses) || filekind.IsDocument(j.name) {
		return nil, nil
	}
	isSheet := filekind.IsStylesheet(j.name)
	if !isSheet && filekind.Skip(j.name, []byte(j.text)) {
		return nil, nil
	}
	if p.root != j.root {
		p.root, p.names, p.shorten = j.root, nil, nil
	}
	if p.shorten == nil {
		if p.shorten, err = p.b.newShortener(CanonicalizeOptions{Rem: j.root}, p.files); err != nil {
			return nil, err
		}
		if p.names == nil {
			p.names = p.shorten.Canonicalizer
		}
		p.shorten.Canonicalizer = p.names
	}
	var names []shorterName
	if !isSheet {
		names = p.shorten.shorterNames(d.src, j.settings.Find(d.file, d.src), false)
	}
	var applied []classfind.List
	for _, words := range classfind.Applied(d.file, d.src) {
		applied = append(applied, classfind.List{Kind: classfind.Attr, Words: words})
	}
	sheets := intellisense.NewDocument(j.name, "", d.src, nil)
	for _, name := range p.shorten.shorterNames(d.src, applied, true) {
		// What makes a class of the project can be all that the class does, and it can't have itself in it
		if p.shorten.isDefined(name.now) {
			if sheet, _ := sheets.SheetAt(name.words[0].Pos); sheet.IsIn("@utility", name.words[0].Pos) {
				continue
			}
		}
		names = append(names, name)
	}
	for _, name := range names {
		all = append(all, name.problem(d.src))
	}
	return all, nil
}

// ---- builds ----

// tryBuild builds the project's stylesheet with what the editor has not saved yet. typed is what
// it is for Tailwind 4, without a rule that err is about, or nil.
func (p *checkedProject) tryBuild(j *toLook) (typed *tailwind4.Compiler, err error) {
	b := NewBuilder(j.o)
	b.goesOn = true
	b.unsaved = func(path string) (string, bool) { text, ok := j.unsaved[realFile(path)]; return text, ok }
	err = guard(func() error {
		if err := b.o.check(); err != nil {
			return err
		}
		if err := b.loadVersion(); err != nil {
			return err
		}
		if b.version == 4 {
			b.input = deps{}
			if err := b.compile(); err != nil {
				return err
			}
			typed = b.compiled()
			return b.mistake
		}
		if err := b.loadInput(); err != nil {
			return err
		}
		if _, err := b.loadConfig(); err != nil {
			return err
		}
		_, err := b.tryInput()
		return err
	})
	return typed, err
}

// mistake returns the problem that an error of a build has in a document. ok is false if it is
// about another file.
func (j *toLook) mistake(err error) (wrong intellisense.Problem, ok bool) {
	if err == nil || j.file == "" {
		return wrong, false
	}
	m := mistakeIn(err, j.o)
	if j.inEditor {
		m = m.shownIn(j.o)
	}
	if m.file == "" || realFile(m.file) != realFile(j.file) {
		return wrong, false
	}
	start, end := m.placeIn(j.text)
	return intellisense.Problem{Start: start, End: end, Code: buildError, Message: m.what}, true
}

// mistake is what stops a build.
type mistake struct {
	file         string // "" if it isn't known
	line, column int    // both count from 1
	length       int    // of the text that it is about, or 0
	what         string
}

// shownIn returns the mistake with a place: at the start of the project's stylesheet, if nobody
// knows a better one.
func (m mistake) shownIn(o Options) mistake {
	if m.file == "" {
		m.file = cmp.Or(o.Input, o.ConfigPath)
	}
	return m
}

// placeIn returns where in the text of its file the mistake is.
func (m mistake) placeIn(text string) (start, end int) {
	start = offsetOf(text, m.line, m.column)
	rest := text[start:]
	if m.length > 0 {
		rest = rest[:min(m.length, len(rest))]
		if i := strings.IndexAny(rest, "{\n"); i > 0 {
			rest = rest[:i] // not all of the block
		}
	} else if i := strings.IndexAny(rest, ";{}\n"); i >= 0 {
		rest = rest[:i] // the rest of the rule or the declaration
	}
	return start, max(start+len(strings.TrimRight(rest, " \t\r")), min(start+1, len(text)))
}

var errorPlaceRe = lazyregexp.New(`(?s)^(?:go4wind: )?(.+?):(\d+):(\d+): (.*)$`)

// mistakeIn returns what an error of a build is about.
func mistakeIn(err error, o Options) (m mistake) {
	m = mistake{line: 1, column: 1, what: strings.TrimPrefix(err.Error(), "go4wind: ")}
	var e *tailwind4.Error
	for errors.As(err, &e) && e.Err != nil { // that of the file that it is in
		if _, isLost := e.Err.(*jsmodule.Tried); isLost {
			break // the name of a file that isn't there
		}
		err = e.Err
	}
	if errors.As(err, &e) && e.Place != nil && !e.Place.File.IsBuiltIn() {
		m.line, m.column = e.Place.Position()
		m.length, m.what = e.Place.End-e.Place.Start, e.Message
		if what, code, ok := strings.Cut(m.what, "\n\n"); ok && strings.Contains(code, "\n> ") {
			m.what = what // the editor shows the place itself
		}
		m.file = pathOf(e.Place.File.Path, o)
		return m
	}
	if found := errorPlaceRe.FindStringSubmatch(err.Error()); found != nil {
		if file := pathOf(found[1], o); file != "" {
			m.file, m.what = file, found[4]
			m.line, _ = strconv.Atoi(found[2])
			m.column, _ = strconv.Atoi(found[3])
		}
	} else if name, what, ok := strings.Cut(m.what, ": "); ok && filepath.Ext(name) != "" { // the config as a whole
		if file := pathOf(name, o); file != "" {
			m.file, m.what = file, what
		}
	}
	return m
}

// pathOf returns the path of a file that an error names, or "".
func pathOf(name string, o Options) string {
	name = filepath.FromSlash(name)
	for _, folder := range []string{"", filepath.Dir(o.Input), cmp.Or(o.Dir, ".")} {
		file := name
		if folder != "" && !filepath.IsAbs(name) {
			file = filepath.Join(folder, name)
		}
		if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() {
			if abs, err := filepath.Abs(file); err == nil {
				return abs
			}
		}
	}
	return ""
}

// ---- pages ----

// factsOf returns a number for all in a page that matters for the checks of other files,
// besides its words: the classes that it has rules for or looks up, and what it loads.
func factsOf(text string) uint64 {
	h := fnv.New64a()
	fmt.Fprint(h, classfind.InlineStyles(text), classfind.Selected(text), styleRe.FindAllStringSubmatch(text, -1), setDarkRe.MatchString(text))
	if mayLoad(text) {
		h.Write([]byte(text))
	}
	return h.Sum64()
}
