package go4wind

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/classcheck"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// This file finds classes that exist and that the stylesheet still lacks,
// because Tailwind does not see them: their names are put together at run time,
// or no content pattern matches the page that they are in.

// missing knows what a build of the project makes.
type missing struct {
	o       Options
	version int // of Tailwind
	own     *ownClasses
	inputs  map[string]bool // the input CSS and the config, with all that they load
	scanned []string        // the files that a build finds, or nil if that is not certain
	found   map[string]bool // their names, as realSlashPath has them
	folders []string        // those of the project, in the same way
	content []string        // the patterns that find the files, for Tailwind 3
	sources []tailwind4.Source

	words   map[string]bool // in the files that are scanned
	built   sync.Once       // for the next four
	engine  engine
	sheet   string          // the stylesheet
	css     map[string]bool // the classes in it
	tried   map[string]bool // what added found out
	project *classfind.Project
	scheme  *schemeSaid     // once saysScheme has looked for it
	inGit   map[string]bool // the project's files that git does not ignore
	others  *ownClasses     // those of its other stylesheets, once isElsewhere needs them
}

// newMissing returns what there is to know before a build. loaded are the files
// that the stylesheet and its config come from.
func (b *Builder) newMissing(version int, own *ownClasses, scanned []string, loaded ...deps) *missing {
	m := &missing{o: b.o, version: version, own: own, scanned: scanned, inputs: map[string]bool{}, found: map[string]bool{}}
	for _, files := range loaded {
		for file := range files {
			m.inputs[realSlashPath(file)] = true
		}
	}
	if b.o.Input != "" { // InputCSS can stand for it
		m.inputs[realSlashPath(b.o.Input)] = true
	}
	for _, file := range scanned {
		m.found[realSlashPath(file)] = true
	}
	m.folders = []string{realSlashPath(b.o.Dir)}
	for _, f := range b.o.Frontend {
		m.folders = append(m.folders, realSlashPath(b.o.frontendPath(f)))
	}
	return m
}

// isKnown reports whether it is known which files a build scans. If it scans
// none, the patterns are all wrong, or in options that the check did not get.
func (m *missing) isKnown() bool { return m.o.Candidates == nil && len(m.scanned) > 0 }

// written returns the words in the files that are scanned, as far as they can be
// classes. A class that is one of them needs no build to know that it is in the
// stylesheet, and a build takes long.
func (m *missing) written() map[string]bool {
	if m.words != nil {
		return m.words
	}
	m.words = map[string]bool{}
	for _, file := range m.scanned {
		text, _ := os.ReadFile(file)
		addWords(m.words, string(text))
	}
	return m.words
}

// addWords adds those of a text that can be classes.
func addWords(words map[string]bool, text string) {
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return r <= ' ' || strings.ContainsRune("\"'`", r) }) {
		if len(w) <= maxClass && !strings.ContainsAny(w, "{}$<>") && (!strings.Contains(w, "%") || strings.Contains(w, "[")) { // not bg-${color} or bg-%s
			words[w] = true
		}
	}
}

const maxClass = 1 << 8

// build makes the stylesheet, to know the classes in it. ok is false when that
// fails.
func (m *missing) build() (ok bool) {
	m.built.Do(func() {
		m.tried = map[string]bool{}
		b := NewBuilder(m.o)
		if _, err := b.Build(); err == nil {
			m.engine, m.sheet, m.css = b.engine, b.built, styled(b.built)
		}
	})
	return m.css != nil
}

func styled(css string) map[string]bool {
	out := map[string]bool{}
	for _, class := range classfind.Styled("", css).Classes {
		out[class] = true
	}
	return out
}

// has reports whether a class is in the stylesheet. That can be so without a rule
// of its own: dropdown-content is in the one that daisyUI has for dropdown.
func (m *missing) has(class string) bool { return m.build() && m.css[class] }

// lacks reports whether the stylesheet has no CSS for a class that Tailwind has,
// and the project has none of its own.
func (m *missing) lacks(c *checker, class string) bool {
	return c.Has(class) && !m.own.has(class) && !m.own.built[class] && !m.written()[class] && m.build() && !m.css[class]
}

// added returns those of the classes that the stylesheet has CSS for once a page
// has them. It has none for a class that it leaves out on purpose, as with
// @source not inline("ring"), and for no class when it only has the theme.
func (m *missing) added(classes ...string) []string {
	if len(classes) == 0 || !m.build() {
		return nil
	}
	var fresh, out []string
	for _, class := range classes {
		if _, ok := m.tried[class]; !ok {
			fresh = append(fresh, class)
		}
	}
	if len(fresh) > 0 {
		css, _ := m.engine.Build(fresh)
		made := styled(css)
		for _, class := range fresh {
			m.tried[class] = made[class]
		}
	}
	for _, class := range classes {
		if m.tried[class] {
			out = append(out, class)
		}
	}
	return out
}

// ---- names put together at run time ----

// name returns the problem with a name that is put together at run time: the
// classes that it can be and that are not in the stylesheet.
func (m *missing) name(c *checker, file, src string, b classfind.Built) (p Problem, ok bool) {
	if !m.isKnown() || m.isTest(realSlashPath(file)) {
		return p, false
	}
	var classes []string
	pattern := ""
	for _, n := range b.Names {
		found := false
		for _, name := range m.filledIn(file, n) {
			for _, class := range strings.Fields(name) {
				if !c.CanBeName(class) && m.lacks(c, class) {
					found = true
					if !slices.Contains(classes, class) {
						classes = append(classes, class)
					}
				}
			}
		}
		if !found && strings.Contains(n.Text, classfind.Unknown) {
			if class, ok := c.Fits(n.Text); ok && m.hasNone(n.Text) && len(m.added(class)) > 0 {
				pattern = strings.ReplaceAll(n.Text, classfind.Unknown, "*")
			}
		}
	}
	classes = m.added(classes...)
	switch {
	case len(classes) > 0:
		p.Class = classes[0]
	case pattern != "":
		p.Class = pattern
	default:
		return p, false
	}
	longer := func(class string) bool { return class != p.Class && strings.HasPrefix(class, p.Class) }
	switch {
	case len(classes) == 0:
		p.Message = `"` + pattern + `" is put together at run time, so Tailwind does not see it; write out each class in full`
	case strings.HasPrefix(src[b.Pos:], p.Class) && !slices.ContainsFunc(classes, longer): // flex${on ? " p-4" : ""}, for Tailwind 4
		p.Message = `"` + p.Class + `" touches what is filled in after it, so Tailwind does not see it; put a space between them`
	case len(classes) == 1:
		p.Message = `"` + p.Class + `" is put together at run time, so Tailwind does not see it; write it out in full`
	default:
		p.Message = and(classes) + " are put together at run time, so Tailwind does not see them; write them out in full"
	}
	return p, true
}

// and lists classes, in quotes.
func and(classes []string) string {
	const most = 4
	last := `"` + classes[len(classes)-1] + `"`
	if len(classes) == 1 {
		return last
	}
	if n := len(classes) - most; n > 1 {
		classes, last = classes[:most+1], fmt.Sprint(n, " more")
	}
	return `"` + strings.Join(classes[:len(classes)-1], `", "`) + `" and ` + last
}

// hasNone reports whether no class of the stylesheet or the project's own can be
// what a name with values in it stands for.
func (m *missing) hasNone(name string) bool {
	if m.own.has(strings.ReplaceAll(name, classfind.Unknown, "*")) { // with CheckOptions.Ignore
		return false
	}
	re := classcheck.Pattern(name)
	hasOne := func(classes map[string]bool) bool {
		for class := range classes {
			if re.MatchString(class) {
				return true
			}
		}
		return false
	}
	return !hasOne(m.own.names) && !hasOne(m.own.built) && !hasOne(m.written()) && m.build() && !hasOne(m.css)
}

// filledIn returns a name with what the code says that its values are.
func (m *missing) filledIn(file string, n classfind.Name) []string {
	if len(n.Values) == 0 {
		return []string{n.Text}
	}
	project := m.code()
	file = realSlashPath(file)
	out := []string{n.Text}
	for i, v := range n.Values {
		values, all := project.Values(file, v)
		if len(n.Values) > 1 && (!all || len(values) != 1) {
			return nil // which goes with which?
		}
		if i == 0 {
			out = nil
			for _, value := range values {
				out = append(out, strings.Replace(n.Text, classfind.Unknown, value, 1))
			}
		} else {
			out[0] = strings.Replace(out[0], classfind.Unknown, values[0], 1)
		}
	}
	return out
}

// code returns the code that values can come from: the files that are scanned,
// and the others of the project that are in use.
func (m *missing) code() *classfind.Project {
	if m.project != nil {
		return m.project
	}
	m.project = &classfind.Project{}
	seen := map[string]bool{}
	add := func(name string) {
		if seen[name] || m.isTest(name) {
			return
		}
		seen[name] = true
		if text, err := os.ReadFile(filepath.FromSlash(name)); err == nil && len(text) < maxSource && !filekind.Skip(name, text) {
			m.project.Add(name, string(text))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(m.found)) {
		add(name)
	}
	m.walk(func(name string) {
		if filekind.IsCode(name) {
			add(name)
		}
	})
	return m.project
}

// walk calls visit with the names of the files that can be a part of the app, as
// realSlashPath has them.
func (m *missing) walk(visit func(name string)) error {
	return m.o.walk(func(file string, copied bool) { // in the real folders, and without links
		if name := filepath.ToSlash(file); !copied && !m.isSpare(name) {
			visit(name)
		}
	})
}

const maxSource = 1 << 19 // a larger one is data, or a bundle

// realSlashPath returns the one name that a file has however it is found.
func realSlashPath(file string) string { return filepath.ToSlash(realFile(filepath.FromSlash(file))) }

var spareRe = lazyregexp.New(`(?i)(?:^|/)(?:[._][^/]*|tests?|e2e|fixtures?|examples?|samples?|demos?|docs?|documentation|design|mock-?ups?|mocks?|prototypes?|drafts?|archived?|old|backup|legacy|deprecated|planning|storybook|stories|dist|build|out|output|target|coverage|te?mp|e?mails?|newsletters?|third_party|vendor|node_modules|skills|handoff|scaffold(?:s|ing)?|boilerplate|skeletons?|gen|generated|generators?|codegen)/`)

// isTest reports whether a file is a part of the tests.
func (m *missing) isTest(name string) bool {
	if rel, ok := m.rel(name); ok {
		name = rel
	}
	return filekind.IsTest(name)
}

// isSpare reports whether a file is not a part of the app but of the tests, or
// in a folder for other things, such as examples, going by its name.
func (m *missing) isSpare(name string) bool {
	rel, ok := m.rel(name)
	return !ok || filekind.IsTest(rel) || spareRe.MatchString(rel)
}

// rel returns the path of a file or folder in the project.
func (m *missing) rel(name string) (rel string, ok bool) {
	for _, folder := range m.folders {
		if rel, ok = strings.CutPrefix(name, strings.TrimSuffix(folder, "/")+"/"); ok {
			break
		}
	}
	return rel, ok
}

// ---- pages that no pattern matches ----

// pages returns the pages that a build does not find although they have classes
// of Tailwind's that are not in the stylesheet, with the problem at the first of
// these. It only looks in files when they are given.
func (m *missing) pages(c *checker, files []string) ([]page, error) {
	if !m.isKnown() || m.o.Input != "" && m.isSpare(realSlashPath(m.o.Input)) { // which is an example's
		return nil, nil
	}
	var pages []page
	look := func(name string) {
		if filekind.IsCode(name) && !m.found[name] && !mailRe.MatchString(name) {
			if p, ok := c.page(name); ok {
				pages = append(pages, p)
			}
		}
	}
	for _, file := range files {
		if name := realSlashPath(file); !m.isSpare(name) {
			look(name)
		}
	}
	if len(files) == 0 {
		if err := m.walk(look); err != nil {
			return nil, err
		}
	}
	// The quickest way to rule them all out comes first
	for _, rule := range []func([]page) ([]page, error){m.notIgnored, m.notBuilt, m.used, m.lacking(c)} {
		var err error
		if pages, err = rule(pages); err != nil || len(pages) == 0 {
			return nil, err
		}
	}
	m.explain(pages)
	return pages, nil
}

var (
	mailRe = lazyregexp.New(`(?i)(?:^|/)(?:[\w-]*[_-])?(?:e?mails?|newsletters?)(?:[_.-][^/]*)?$`)
	cdnRe  = lazyregexp.New(`cdn\.tailwindcss\.com|@tailwindcss/browser|<(?:link|script)[^>]*https?://[^>]*tailwind`)
)

var ignoredRe = lazyregexp.New(`(?m)^//go:build ignore\b`)

// page is a file that no pattern matches, with classes of Tailwind's.
type page struct {
	name, src string
	classes   []classfind.Word
	lacks     []string       // those that are not in the stylesheet
	first     classfind.Word // of these
	problem   Problem
}

// page reads a file, and reports whether it has classes of Tailwind's, going by
// those that can be nothing else, and hardly any other words where classes are.
func (c *checker) page(name string) (p page, ok bool) {
	text, err := os.ReadFile(filepath.FromSlash(name))
	if err != nil || len(text) > maxSource || !bytes.Contains(text, []byte("lass")) || filekind.Skip(name, text) || ignoredRe.Match(text) || filekind.HasLongLine(text) {
		return p, false
	}
	p = page{name: name, src: string(text)}
	words, exist := 0, 0
	utilities := map[string]bool{}
	for _, l := range c.lists(name, p.src, nil) {
		if l.Kind != classfind.Attr && l.Kind != classfind.Code {
			continue
		}
		words += len(l.Words)
		exist += l.exist
		for _, w := range l.Words {
			if c.isUtility(w.Text) {
				utilities[w.Text] = true
			}
		}
		p.classes = append(p.classes, l.Words...)
	}
	return p, len(utilities) >= 3 && exist*5 >= words*4
}

// isUtility reports whether a class can be nothing but one of Tailwind's.
func (c *checker) isUtility(class string) bool {
	return strings.ContainsAny(class, "-:/[") && !c.CanBeName(class) && c.Has(class)
}

// notIgnored returns the pages that neither git nor a pattern leaves out.
func (m *missing) notIgnored(pages []page) ([]page, error) {
	tracked, err := m.tracked()
	if err != nil {
		return nil, err
	}
	leftOut, err := m.leftOut()
	return slices.DeleteFunc(pages, func(p page) bool { return !tracked[p.name] || leftOut[p.name] }), err
}

var (
	// Patterns for what no build makes of the project's pages
	notBuiltRe = lazyregexp.New(`^(?:\.{0,2}/)*src/|(?:^|/)(?:node_modules|vendor|pkg/mod)/`)
	// Patterns that name no folder or file, such as ./*.html
	namelessRe = lazyregexp.New(`^(?:\.{0,2}/)*[^/]*[*?\[]`)
)

// notBuilt returns the pages that Tailwind does not see in another form either,
// one that a build gives them: home.templ is in home_templ.go too, app.ts in a
// script, and any page can be in the HTML or the list of classes that a program
// writes. Git often ignores these files, so they need not be there.
func (m *missing) notBuilt(pages []page) ([]page, error) {
	tracked, err := m.tracked()
	if err != nil {
		return nil, err
	}
	seen, scripts := map[string]bool{}, false
	for _, p := range m.patterns() {
		files, err := p.files()
		if err != nil {
			return nil, err
		}
		written, list, forScripts := false, false, false
		for _, one := range p.alternatives() {
			switch ext := path.Ext(one); {
			case ext == ".go":
				written = true
				templ := strings.TrimSuffix(strings.TrimSuffix(one, ".go"), "_templ") + ".templ"
				more, err := pattern{templ, p.find}.files()
				if err != nil {
					return nil, err
				}
				maps.Copy(seen, more)
			case filekind.IsScript(ext):
				forScripts = true
			case ext == ".html" || ext == ".htm":
			case ext == ".json" || ext == ".txt":
				list = true
			case ext == "" || strings.ContainsAny(ext, "*?[]{}()@+!|"): // it can be any
				for file := range files {
					forScripts = forScripts || filekind.IsScript(path.Ext(file))
				}
			default: // .templ, .tsx and so on, which people write
				written = true
			}
		}
		if notBuiltRe.MatchString(filepath.ToSlash(p.text)) {
			continue
		}
		scripts = scripts || forScripts
		if written || namelessRe.MatchString(filepath.ToSlash(p.text)) {
			continue
		}
		for file := range files {
			if _, ok := m.rel(file); ok && !tracked[file] && !notBuiltRe.MatchString(file) {
				list = true
			}
		}
		if list || len(files) == 0 {
			return nil, nil
		}
	}
	return slices.DeleteFunc(pages, func(p page) bool {
		switch path.Ext(p.name) {
		case ".templ":
			return seen[p.name]
		case ".jsx", ".ts", ".mts", ".cts", ".tsx", ".vue", ".svelte", ".astro":
			return scripts
		}
		return scripts && filekind.IsScript(path.Ext(p.name))
	}), nil
}

// used returns the pages that the app uses, if they can only have their classes
// from the stylesheet.
func (m *missing) used(pages []page) ([]page, error) {
	pages = slices.DeleteFunc(pages, func(p page) bool { return isGo(p.name) && !m.isImported(p) })
	if slices.ContainsFunc(pages, func(p page) bool { return !isGo(p.name) }) {
		names := m.code().Named(func(file string) bool { return m.found[file] || isGo(file) })
		pages = slices.DeleteFunc(pages, func(p page) bool {
			name := path.Base(p.name)
			return !isGo(p.name) && !names[name] && !names[strings.TrimSuffix(name, path.Ext(name))]
		})
	}
	if len(pages) > 0 && m.hasOther() {
		return nil, nil
	}
	return pages, nil
}

// isImported reports whether the package that a templ or Go file is in is a part
// of the app: it is the program, it has a file that is scanned, another file
// imports it, or go generate builds it, as it does with one for the browser.
func (m *missing) isImported(p page) bool {
	folder := path.Dir(p.name)
	if mainRe.MatchString(p.src) {
		return true
	}
	for name := range m.found {
		if path.Dir(name) == folder {
			return true
		}
	}
	rel, ok := m.rel(folder)
	parts := strings.Split(rel, "/")
	return ok && (m.code().Imports(strings.Join(parts[max(0, len(parts)-2):], "/")) || m.code().Builds(folder))
}

func isGo(file string) bool { return path.Ext(file) == ".go" || path.Ext(file) == ".templ" }

var mainRe = lazyregexp.New(`(?m)^package main\b`)

// lacking returns the pages with classes that the stylesheet lacks.
func (m *missing) lacking(c *checker) func(pages []page) ([]page, error) {
	return func(pages []page) (out []page, err error) {
		for _, p := range pages {
			for _, w := range p.classes {
				if !slices.Contains(p.lacks, w.Text) && m.lacks(c, w.Text) {
					p.lacks = append(p.lacks, w.Text)
				}
			}
			p.lacks = m.added(p.lacks...)
			i := slices.IndexFunc(p.classes, func(w classfind.Word) bool { return slices.Contains(p.lacks, w.Text) && c.isUtility(w.Text) })
			if i >= 0 {
				p.first = p.classes[i]
				out = append(out, p)
			}
		}
		return out, nil
	}
}

// explain sets the problem of each of the pages.
func (m *missing) explain(pages []page) {
	fixes := fixes(m.patterns())
	for i := range pages {
		p := &pages[i]
		what := `no pattern in "content" matches this file`
		if m.version == 4 {
			what = "no @source has this file"
		}
		lacks := `"` + p.first.Text + `" is`
		if n := len(p.lacks); n > 1 {
			lacks = fmt.Sprintf(`"%s" and %d more of its classes are`, p.first.Text, n-1)
		}
		message := what + ", so " + lacks + " not in the CSS"
		if i := slices.IndexFunc(fixes, func(f fix) bool { return f.files[p.name] }); i >= 0 {
			message += fixes[i].String()
		}
		line, column := position(p.src, p.first.Pos)
		p.problem = Problem{File: display(p.name), Line: line, Column: column, Class: p.first.Text, Message: message}
	}
}

// tracked returns the files of the project that git does not ignore.
func (m *missing) tracked() (files map[string]bool, err error) {
	if m.inGit != nil {
		return m.inGit, nil
	}
	sources := []tailwind4.Source{{Base: m.o.Dir, Pattern: "**/*"}}
	for _, f := range m.o.Frontend {
		sources = append(sources, tailwind4.Source{Base: m.o.frontendPath(f), Pattern: "**/*"})
	}
	m.inGit, err = names(scanner.Files(sources))
	return m.inGit, err
}

func names(files []string, err error) (map[string]bool, error) {
	out := map[string]bool{}
	for _, file := range files {
		out[realSlashPath(file)] = true
	}
	return out, err
}

// leftOut returns the files that a pattern says not to scan, or that it would
// without a slip.
func (m *missing) leftOut() (map[string]bool, error) {
	if m.version == 4 {
		var sources []tailwind4.Source
		for _, s := range m.sources {
			if s.Negated {
				sources = append(sources, tailwind4.Source{Base: s.Base, Pattern: withoutSlip(s.Pattern)})
			}
		}
		return names(scanner.Files(sources))
	}
	var globs []string
	for _, g := range m.content {
		if isNegated(g) {
			g = withoutSlip(g[1:])
			globs = append(globs, g, g+"/**/*")
		}
	}
	return names(tailwind.GlobFiles(m.o.Dir, globs))
}

// pattern is one that says what to scan.
type pattern struct {
	text string
	find func(text string) ([]string, error)
}

func (p pattern) files() (map[string]bool, error) { return names(p.find(p.text)) }

var lastBracesRe = lazyregexp.New(`^(.*)[{(]([^{}()]*)[})]$`)

// alternatives returns the pattern once for each of the names in the braces that
// it ends with, or as it is.
func (p pattern) alternatives() []string {
	m := lastBracesRe.FindStringSubmatch(p.text)
	if m == nil {
		return []string{p.text}
	}
	out := strings.FieldsFunc(m[2], func(r rune) bool { return r == ',' || r == '|' })
	for i := range out {
		out[i] = m[1] + out[i]
	}
	return out
}

func (m *missing) patterns() (out []pattern) {
	for _, s := range m.sources {
		if !s.Negated {
			out = append(out, pattern{s.Pattern, func(text string) ([]string, error) {
				return scanner.Files([]tailwind4.Source{{Base: s.Base, Pattern: text}})
			}})
		}
	}
	return append(out, m.o.patterns(m.content)...)
}

// patterns is for those of Tailwind 3.
func (o Options) patterns(content []string) (out []pattern) {
	for _, text := range content {
		if !isNegated(text) {
			out = append(out, pattern{text, func(text string) ([]string, error) { return tailwind.GlobFiles(o.Dir, []string{text}) }})
		}
	}
	return out
}

// isNegated reports whether a pattern of Tailwind 3 says what not to scan.
func isNegated(pattern string) bool {
	return strings.HasPrefix(pattern, "!") && !strings.HasPrefix(pattern, "!(")
}

// fix is a pattern that is not written as it was meant.
type fix struct {
	from, to string
	files    map[string]bool // that it matches then
}

func (f fix) String() string { return fmt.Sprintf(`; write "%s" in place of "%s"`, f.to, f.from) }

var bracesRe = lazyregexp.New(`\{[^{}]*\}`)

// withoutSlip returns a pattern as it was meant: a space in its braces stands
// for itself, and so do the braces if there is one name in them, as in
// *.{templ}.
func withoutSlip(pattern string) string {
	return bracesRe.ReplaceAllStringFunc(pattern, func(braces string) string {
		names := strings.Split(braces[1:len(braces)-1], ",")
		for i := range names {
			names[i] = strings.TrimSpace(names[i])
		}
		if len(names) == 1 && !strings.Contains(braces, "..") {
			return names[0]
		}
		return "{" + strings.Join(names, ",") + "}"
	})
}

// fixes returns the patterns with a slip that match files without it.
func fixes(patterns []pattern) (out []fix) {
	for _, p := range patterns {
		fixed := pattern{withoutSlip(p.text), p.find}
		if fixed.text == p.text {
			continue
		}
		if files, err := fixed.files(); err == nil && len(files) > 0 {
			out = append(out, fix{p.text, fixed.text, files})
		}
	}
	return out
}

var configRe = lazyregexp.New(`^tailwind[\w.-]*\.(?:js|cjs|mjs|ts|cts|mts|json)$`)

// hasOther reports whether the project has more than one stylesheet of
// Tailwind's, a config for one, or a page that loads Tailwind itself: the page
// can have its classes from there.
func (m *missing) hasOther() bool {
	other := false
	sheets := 0
	if m.o.Input == "" && m.version == 3 {
		sheets-- // it can be that nobody named the one that there is
	}
	m.walk(func(name string) {
		if other || m.inputs[name] {
			return
		}
		if configRe.MatchString(path.Base(name)) {
			other = m.version == 3 // with Tailwind 4 it is often one that is left over
			return
		}
		if !filekind.IsStylesheet(name) && !filekind.IsCode(name) {
			return
		}
		text, err := os.ReadFile(filepath.FromSlash(name))
		if err != nil || !bytes.Contains(text, []byte("tailwind")) {
			return
		}
		if filekind.IsStylesheet(name) {
			if s, _ := filekind.FindSign(string(text)); s.Kind == filekind.Loads3 || s.Kind == filekind.Loads4 {
				sheets++
			}
			other = sheets > 0
		} else {
			other = cdnRe.Match(text) && cdnRe.MatchString(classfind.WithoutComments(string(text)))
		}
	})
	return other
}

// position returns the line and the column of an offset, from 1.
func position(src string, pos int) (line, column int) {
	start := strings.LastIndexByte(src[:pos], '\n') + 1
	return strings.Count(src[:pos], "\n") + 1, utf8.RuneCountInString(src[start:pos]) + 1
}
