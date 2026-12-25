package go4wind

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/nameset"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// This file builds a stylesheet for Tailwind 4 the way the Tailwind CLI 4.3.5
// does. The input CSS has the config or names a file with it, and a scanner finds
// the content files.

// checkTailwind4 reports an option that is only for Tailwind 3.
func (o Options) checkTailwind4() error {
	switch {
	case o.Config != nil || o.Plugins != nil:
		return errors.New("go4wind: a stylesheet for Tailwind 4 has its config in it, or names it with @config and @plugin, so Config and Plugins are only for Tailwind 3")
	case o.Pipeline != "" && o.Pipeline != CLI:
		return fmt.Errorf("go4wind: there is no pipeline %s for Tailwind 4 yet, only %s", o.Pipeline, CLI)
	}
	return nil
}

// isForTailwind3 reports whether there are options that only Tailwind 3 uses.
func (o Options) isForTailwind3() bool {
	return o.checkTailwind4() != nil || o.ConfigPath != "" || o.Content != nil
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
	if b.found != nil {
		for _, s := range b.found.ignore {
			if !s.read && s.size >= 0 {
				b.unread++ // so what it ignores was found
			}
		}
	}
	if b.content == nil {
		b.content = newFoundNames()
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
	b.sheets = nil
	if b.o.Input != "" {
		content, err := b.input.read(b.o.Input)
		if err != nil {
			return err
		}
		css, base = string(content), filepath.Dir(b.o.Input)
		b.sheets = append(b.sheets, &sheet{path: b.o.Input, css: css})
	}
	type name struct{ id, base string }
	imported := map[name]tailwind4.Stylesheet{}
	loadStylesheet := func(id, base string) (tailwind4.Stylesheet, error) {
		s, ok := imported[name{id, base}]
		if ok {
			return s, nil
		}
		s, err := tailwind4.LoadFile(id, base)
		if err != nil {
			b.missing = true
			return s, err
		}
		content, err := b.input.read(s.Path)
		s.Content = string(content)
		imported[name{id, base}] = s
		b.sheets = append(b.sheets, &sheet{path: s.Path, css: s.Content})
		return s, err
	}
	type moduleName struct {
		kind tailwind4.ModuleKind
		name
	}
	modules, hasConfig := map[moduleName]tailwind4.Module{}, false
	loadModule := func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
		key := moduleName{r.Kind, name{r.ID, r.Base}}
		module, ok := modules[key]
		if ok {
			return module, nil
		}
		hasConfig = hasConfig || r.Kind == tailwind4.ConfigModule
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
	b.unused = ""
	switch {
	case b.o.ConfigPath != "":
		if !b.input.has(b.o.ConfigPath) {
			b.unused = b.o.ConfigPath
		}
	case !hasConfig: // many projects still have the one of Tailwind 3
		b.unused = b.o.findConfig(b.input.read)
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
	b.find = func() ([]string, deps, error) {
		ignore := deps{}
		files, err := scanner.FilesUsing(sources, ignore.read)
		for i, file := range files {
			files[i] = filepath.ToSlash(file)
		}
		slices.Sort(files) // on Windows the order can be another one now
		return files, ignore, err
	}
	engine.compiled, engine.prefix, engine.unclosed = c, c.Prefix(), b.unclosed(c)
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
	prefix   string         // of the class names
	unclosed []string       // warnings that the stylesheet has in every build
	plain    map[string]int // see withoutClasses
}

func (e *tailwind4Engine) Build(names []string) (css string, err error) {
	c := e.compiled
	e.compiled = nil
	if c == nil {
		if c, err = e.compile(); err != nil {
			return "", err
		}
	}
	for _, message := range slices.Concat(c.Warnings(), e.unclosed) {
		e.warn(message)
	}
	return c.Build(names)
}

// foundNames has the class names in the content files.
type foundNames struct {
	mu    sync.Mutex
	files map[string][]string // the names in each file
	names *nameset.Set
}

func newFoundNames() *foundNames {
	return &foundNames{files: map[string][]string{}, names: nameset.New()}
}

func (f *foundNames) Set(file, text string) error {
	// The dot at the start of `.name` does not start an extension
	extension := path.Ext(strings.TrimPrefix(path.Base(file), "."))
	names := scanner.Extract([]byte(text), strings.TrimPrefix(extension, "."))
	f.names.Add(names)
	f.names.Remove(f.swap(file, names))
	return nil
}

func (f *foundNames) Remove(file string) { f.names.Remove(f.swap(file, nil)) }

// swap returns the last names in a file.
func (f *foundNames) swap(file string, names []string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	last := f.files[file]
	if f.files[file] = names; names == nil {
		delete(f.files, file)
	}
	return last
}

// Candidates returns the names in all files, sorted.
func (f *foundNames) Candidates() []string {
	names := f.names.Names()
	slices.Sort(names)
	return names
}
