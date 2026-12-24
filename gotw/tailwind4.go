package gotw

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go-tailwind/tailwind4"
	"github.com/gav4you/go-tailwind/tailwind4/scanner"
)

// This file builds a stylesheet for Tailwind 4 the way the Tailwind CLI 4.3.5
// does. The input CSS has the config or names a file with it, and a scanner finds
// the content files.

// loadVersion finds out which version of Tailwind CSS to build with.
func (b *Builder) loadVersion() error {
	last, changed := b.versionOf, []string{}
	note := func(path string) { changed = append(changed, path) }
	if last != nil && !last.changed(note) && !b.missing {
		return b.versionErr
	}
	b.versionOf = deps{}
	version, missing, err := b.o.version(b.versionOf)
	b.versionErr = err
	if err == nil && version == b.version {
		if version == 3 {
			b.missing = missing
		}
		return nil
	}
	for path := range b.versionOf {
		if last != nil && last[path] == nil {
			note(path)
		}
	}
	for _, path := range changed {
		b.note(path)
	}
	if err == nil {
		// Nothing of the other version is of use
		b.version, b.missing, b.stale = version, missing, true
		b.config, b.cfg, b.input, b.engine = nil, nil, nil, nil
		b.find, b.found, b.files, b.content = nil, nil, nil, nil
	}
	return err
}

// version returns the version of Tailwind CSS that the options ask for, or the
// one that the input CSS is written for. It reads that with files. missing says
// that a stylesheet which could change the answer is not there.
func (o Options) version(files deps) (version int, missing bool, err error) {
	switch {
	case o.Version != 0:
		return o.Version, false, nil
	case o.ConfigPath != "" || o.Config != nil || o.Input == "":
		return 3, false, nil
	}
	css, err := files.read(o.Input)
	if err != nil {
		return 0, false, err
	}
	is4, missing := files.isTailwind4(string(css), filepath.Dir(o.Input))
	if is4 {
		return 4, false, nil
	}
	return 3, missing, nil
}

var (
	cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssImport  = regexp.MustCompile(`@import\s+["']([^"':]+)["']`) // not of a URL

	// What only a stylesheet for Tailwind 4 has. `@import "tailwindcss/utilities"`
	// and `@config` are in Tailwind 3 too.
	tailwind4Rule = regexp.MustCompile(`@(?:theme|source|utility|variant|custom-variant|plugin|reference)\b|` +
		`@import\s+["']tailwindcss(?:/(?:index|theme|preflight)(?:\.css)?)?["']|` +
		`@(?:import|tailwind)\s[^;{}]*\b(?:source|prefix)\(`)
)

// isTailwind4 tells whether a stylesheet in the folder base, or one that it
// imports, is written for Tailwind 4, and whether an import is missing. It skips
// those that d has already.
func (d deps) isTailwind4(css, base string) (is4, missing bool) {
	css = cssComment.ReplaceAllString(css, "")
	if tailwind4Rule.MatchString(css) {
		return true, false
	}
	for _, match := range cssImport.FindAllStringSubmatch(css, -1) {
		if strings.HasPrefix(match[1], "tailwindcss/") {
			continue // those for Tailwind 4 are in tailwind4Rule
		}
		sheet, err := tailwind4.LoadFile(match[1], base)
		if err != nil {
			missing = true
			continue
		}
		if d[sheet.Path] != nil {
			continue
		}
		css, err := d.read(sheet.Path)
		if err != nil {
			missing = true
			continue
		}
		is4, more := d.isTailwind4(string(css), sheet.Base)
		if is4 {
			return true, false
		}
		missing = missing || more
	}
	return false, missing
}

// checkTailwind4 reports an option that is only for Tailwind 3.
func (o Options) checkTailwind4() error {
	switch {
	case o.ConfigPath != "" || o.Config != nil || o.Plugins != nil:
		return errors.New("gotw: a stylesheet for Tailwind 4 has its config in it, or names it with @config and @plugin, so ConfigPath, Config and Plugins are only for Tailwind 3")
	case o.Content != nil:
		return errors.New("gotw: a stylesheet for Tailwind 4 says where to look for class names, with @source, so Content is only for Tailwind 3")
	case o.Pipeline != "" && o.Pipeline != CLI:
		return fmt.Errorf("gotw: there is no pipeline %s for Tailwind 4 yet, only %s", o.Pipeline, CLI)
	}
	return nil
}

// loadTailwind4 is load for Tailwind 4.
func (b *Builder) loadTailwind4(l *listing) error {
	if b.input == nil || b.input.changed(b.note) || b.missing {
		b.input, b.missing, b.engine, b.find, b.found, b.stale = deps{}, false, nil, nil, nil, true
		b.cssErr = guard(b.compile)
		if b.cssErr == nil {
			*l = b.look(true)
		}
	}
	if b.cssErr != nil {
		return b.cssErr
	}
	if l.err != nil {
		return l.err
	}
	if b.content == nil {
		b.content = foundNames{}
	}
	return b.loadContent(l)
}

// compile reads the input CSS and what it imports, for the engine, and finds out
// where to look for content files.
func (b *Builder) compile() error {
	if err := b.o.checkTailwind4(); err != nil {
		return err
	}
	css, base := `@import "tailwindcss";`, b.o.Dir
	if b.o.Input != "" {
		content, err := b.input.read(b.o.Input)
		if err != nil {
			return err
		}
		css, base = string(content), filepath.Dir(b.o.Input)
	}
	type name struct{ id, base string }
	imported := map[name]tailwind4.Stylesheet{}
	loadStylesheet := func(id, base string) (tailwind4.Stylesheet, error) {
		sheet, ok := imported[name{id, base}]
		if ok {
			return sheet, nil
		}
		sheet, err := tailwind4.LoadFile(id, base)
		if err != nil {
			b.missing = true
			return sheet, err
		}
		content, err := b.input.read(sheet.Path)
		sheet.Content = string(content)
		imported[name{id, base}] = sheet
		return sheet, err
	}
	type moduleName struct {
		kind tailwind4.ModuleKind
		name
	}
	modules := map[moduleName]tailwind4.Module{}
	loadModule := func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
		key := moduleName{r.Kind, name{r.ID, r.Base}}
		module, ok := modules[key]
		if ok {
			return module, nil
		}
		load := b.o.LoadModule
		if load == nil {
			load = tailwind4.LoadModule
		}
		files := len(b.input)
		r.ReadFile = b.input.read
		module, err := load(r)
		if err != nil {
			b.missing = b.missing || len(b.input) == files // there is no file to wait for
			return module, err
		}
		modules[key] = module
		return module, nil
	}
	engine := &tailwind4Engine{
		compile: func() (*tailwind4.Compiler, error) {
			return tailwind4.Compile(css, tailwind4.Options{Base: base, LoadStylesheet: loadStylesheet, LoadModule: loadModule})
		},
		warn: func(message string) { b.warnings = append(b.warnings, message) },
	}
	c, err := engine.compile()
	if err != nil {
		return err
	}
	if err := checkRoot(c.Root()); err != nil {
		b.missing = true
		return err
	}

	sources := append(scanner.Sources(c, b.o.Dir), b.o.frontendSources()...)
	// The program itself can be in the folder
	if program, err := os.Executable(); err == nil {
		sources = append(sources, tailwind4.Source{Base: filepath.Dir(program), Pattern: filepath.Base(program), Negated: true})
	}
	// The stylesheet uses variables of the theme
	if b.o.Input != "" {
		sources = append(sources, tailwind4.Source{Base: base, Pattern: filepath.Base(b.o.Input)})
	}
	b.find = func() ([]string, error) {
		files, err := scanner.Files(sources)
		for i, file := range files {
			files[i] = filepath.ToSlash(file)
		}
		slices.Sort(files) // on Windows the order can be another one now
		return files, err
	}
	engine.compiled = c
	b.engine = engine
	return nil
}

// checkRoot returns an error when the folder that the stylesheet names with
// `source(…)` does not exist, up to where a pattern starts in it.
func checkRoot(root *tailwind4.Root) error {
	if root == nil || root.None {
		return nil
	}
	folder := root.Pattern
	if i := strings.IndexAny(folder, "*{"); i >= 0 {
		folder = folder[:strings.LastIndexByte(folder[:i], '/')+1]
	}
	if !filepath.IsAbs(folder) {
		folder = filepath.Join(root.Base, folder)
	}
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return &tailwind4.Error{Message: fmt.Sprintf("The `source(%s)` does not exist or is not a directory.", root.Pattern)}
	}
	return nil
}

// tailwind4Engine is the engine for a stylesheet. A Compiler keeps the class
// names of earlier builds, so each build needs a new one.
type tailwind4Engine struct {
	compile  func() (*tailwind4.Compiler, error)
	compiled *tailwind4.Compiler // for the next build, or nil
	warn     func(message string)
}

func (e *tailwind4Engine) Build(names []string) (css string, err error) {
	c := e.compiled
	e.compiled = nil
	if c == nil {
		if c, err = e.compile(); err != nil {
			return "", err
		}
	}
	for _, message := range c.Warnings() {
		e.warn(message)
	}
	return c.Build(names)
}

// foundNames has the class names in each content file.
type foundNames map[string][]string

func (f foundNames) Set(file, text string) error {
	// The dot at the start of `.name` does not start an extension
	extension := path.Ext(strings.TrimPrefix(path.Base(file), "."))
	f[file] = scanner.Extract([]byte(text), strings.TrimPrefix(extension, "."))
	return nil
}

func (f foundNames) Remove(file string) { delete(f, file) }

// Candidates returns the names in all files, sorted.
func (f foundNames) Candidates() []string {
	all := map[string]struct{}{}
	for _, names := range f {
		for _, name := range names {
			all[name] = struct{}{}
		}
	}
	return slices.Sorted(maps.Keys(all))
}
