// Package go4windjs runs a project's Tailwind config in a JavaScript engine that
// is written in Go too. With it go4wind builds projects whose config or
// plugins are programs, still without Node:
//
//	res, err := go4wind.Build(go4wind.Options{
//		ReadConfig: go4windjs.ReadConfig, // for Tailwind 3
//		LoadModule: go4windjs.LoadModule, // for Tailwind 4
//		Input:      "styles/input.css",
//	})
//
// The command go4windjs (cmd/go4windjs) is go4wind with this package added.
//
// go4wind itself reads the configs that hold data and short functions, and
// says what it can't read in the others. This package is a module of its own, so
// that only projects that need an engine depend on one: it uses goja to run
// JavaScript and esbuild to compile TypeScript and ES modules.
//
// The packages that a config imports come from node_modules, as in Node, but
// only as files: nothing needs Node or npm to be installed. Tailwind's own
// modules are built in: tailwindcss/plugin, /colors, /defaultTheme,
// /defaultConfig, /resolveConfig and the helpers of tailwindcss/lib/util that
// plugins use, as far as the version of Tailwind has them. So are the plugins
// that go4wind has in Go ([tailwind.PluginNames], [tailwind4.PluginNames]),
// mini-svg-data-uri and a small postcss, for projects that do not have those
// packages installed. Of Node's own modules a config can use what it needs to
// find and read files; the others are an error when they are used.
package go4windjs

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dop251/goja"
	"github.com/dop251/goja/file"
	"github.com/go-sourcemap/sourcemap"
	"golang.org/x/text/collate"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/tailwind"
)

// ReadConfig runs a config file (.js, .cjs, .mjs, .ts, .cts or .mts) and
// returns the config for [tailwind.ResolveConfigFile]. A .json file is read as
// [tailwind.ReadConfigFile] reads it. It is meant for go4wind.Options.ReadConfig.
//
// Files that are imported are read with readFile, by absolute path; nil means
// os.ReadFile.
//
// The functions in the config run in one JavaScript engine, so only one build at
// a time can use it.
func ReadConfig(name string, readFile func(string) ([]byte, error)) (*tailwind.Obj, error) {
	user, _, err := readConfig(name, readFile)
	return user, err
}

// readConfig is ReadConfig. It also reports whether only later versions of Node run the
// config, see engine.older.
func readConfig(name string, readFile func(string) ([]byte, error)) (user *tailwind.Obj, newer bool, err error) {
	if strings.EqualFold(filepath.Ext(name), ".json") {
		user, err = tailwind.ReadConfigFile(name, readFile)
		return user, false, err
	}
	if readFile == nil {
		readFile = jsmodule.FromDisk
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, false, err
	}
	src, err := readFile(abs)
	if err != nil {
		return nil, false, err
	}
	abs = jsmodule.RealPath(abs)
	e := newEngine(readFile)
	user, err = e.readConfig(name, abs, src)
	if err != nil && e.older {
		e := newEngine(readFile)
		e.newer = true
		if user, err := e.readConfig(name, abs, src); err == nil {
			return user, true, nil
		}
	}
	if err != nil && e.missing {
		if user, err := tailwind.ReadConfigFile(name, readFile); err == nil {
			return user, false, nil
		}
	}
	return user, false, err
}

func (e *engine) readConfig(name, file string, src []byte) (user *tailwind.Obj, err error) {
	defer inFile(name, &err)
	defer e.finder.Forget()
	e.run(func() { user = e.configFile(e.main(file, src)) })
	return user, nil
}

// inFile, deferred, returns an error that was raised for a file.
func inFile(name string, err *error) {
	switch r := recover().(type) {
	case nil:
	case *jsread.Error:
		*err = r
	case *tailwind.BuildError:
		*err = fmt.Errorf("%s: %w", jsmodule.RelPath(name), r)
	default:
		panic(r)
	}
}

// main runs the file of a config or a plugin and returns its default export.
func (e *engine) main(file string, src []byte) goja.Value {
	if e.v4 {
		return e.main4(file, src)
	}
	m := e.tryNode(file, src, false)
	if m == nil && e.finder.IsForNode(file, src) {
		m = e.tryNode(file, src, false) // jiti lets Node try once more
	}
	if m != nil {
		return e.defaultExport(m.exports())
	}
	return e.defaultExport(e.interop(e.load(file, src, jiti).exports()))
}

// configFile converts the config that a file exports.
func (e *engine) configFile(v goja.Value) *tailwind.Obj {
	o, ok := v.(*goja.Object)
	if !ok || isFunction(o) {
		fail("the file exports no config (module.exports = {...} or export default {...})")
	}
	return e.config(o)
}

// engine runs one config file with everything it imports.
type engine struct {
	vm       *goja.Runtime
	finder   *jsmodule.Finder
	modules  map[string]*module // by absolute path
	files    []*module          // by number, which is a file's name in the engine
	builtins map[string]*builtin
	// goValue is the property of a JavaScript object that has the Go value
	// it stands for.
	goValue                   *goja.Symbol
	nodes                     map[tailwind.NodeType]*goja.Object // the classes of CSS nodes, and what these have in common:
	nodeClass, containerClass *goja.Object
	collators                 map[string]*collate.Collator
	console                   func(text string)
	start                     time.Time
	depth                     int                  // see deeper
	given                     map[any]*goja.Object // what give made, by the object or list of Go
	giving, giving4           bool
	twins                     *tailwind.Twins
	resolving                 bool                               // given has what the config itself made too, see resolved
	entries                   map[*tailwind.PluginDef]goja.Value // what the config has for its plugins
	asking                    bool                               // see themeCall
	answer                    *goja.Object
	// missing is set when a package is not installed. go4wind has some itself that
	// this engine does not have, such as lodash, and may be able to read the file.
	missing bool
	// isUnsteady is set when JavaScript asks for something that can be different the next
	// time although no file has changed, such as the time.
	isUnsteady bool
	looked     lookedAt

	// For Migrate (migrate.go):
	ownPlugins bool                          // Tailwind's official ones and daisyUI in Go, also when that version of them is installed
	made       map[*goja.Object]*goja.Object // plugins, by which function of options
	// watch gets each call that plugins make to the plugin API.
	watch func(name string, args []goja.Value, result goja.Value)
	// filter gets it before, and returns the arguments to call it with, or nil to leave it out.
	filter func(name string, args []goja.Value) []goja.Value
	// handler is the function of the plugin that ran last, and handlers has the one of each.
	handler  goja.Value
	handlers map[*tailwind.PluginDef]goja.Value

	natives map[string]*module // that Node runs, by absolute path; for Tailwind 3 the same as modules
	trying  int                // how many files Node tries to run, see tryNode
	holds   goja.Callable      // see exportHolds
	// older is set when a file imports the default export of one that was compiled from an
	// ES module and has none. That is undefined, except in versions of Node from 20.19 and
	// 22.12 on, where it is all that the file exports, as for any other file in CommonJS. A
	// config that stops then runs once more, with newer. The same for a JSON file, see
	// jsonDefault.
	older, newer bool

	// For Tailwind 4 (modules4.go, tailwind4.go):
	v4         bool
	proxied    map[*goja.Object]*goja.Object // what interop4 gave, and of which exports
	namespaces map[*goja.Object]bool         // what namespace made
	links      map[string]*linkedFile        // what Node has looked at before it runs anything, see link
	failed     map[string]error              // the mistakes of files that have stopped in Node, see byNode

	// For projects with the package postcss (installed.go):
	postcss      *goja.Object
	postcssKnown bool
	containers   []*tailwind.Node // that plugins have as nodes of the package
	marked       []*tailwind.Node // the nodes behind those, by number

	buffers *goja.Object // the class Buffer, or nil if nothing has asked for it
}

func newEngine(readFile func(string) ([]byte, error)) *engine {
	e := &engine{
		vm:        goja.New(),
		given:     map[any]*goja.Object{},
		entries:   map[*tailwind.PluginDef]goja.Value{},
		finder:    jsmodule.New(readFile),
		modules:   map[string]*module{},
		builtins:  map[string]*builtin{},
		made:      map[*goja.Object]*goja.Object{},
		goValue:   goja.NewSymbol("Go value"),
		collators: map[string]*collate.Collator{},
		console:   func(text string) { fmt.Fprintln(os.Stderr, text) },
		start:     time.Now(),
	}
	e.twins = tailwind.NewTwins(twinValues{e}, false)
	e.natives = e.modules
	e.vm.SetMaxCallStackSize(10_000)
	e.vm.SetTimeSource(e.now)
	e.vm.SetRandSource(func() float64 {
		e.isUnsteady = true
		return rand.Float64()
	})
	e.setLanguage()
	e.setIntl()
	e.setGlobals()
	return e
}

func (e *engine) now() time.Time {
	e.isUnsteady = true
	return time.Now()
}

// ---- errors ----

func fail(format string, a ...any) {
	panic(&tailwind.BuildError{Msg: fmt.Sprintf(format, a...)})
}

// run calls f, which works with JavaScript values, from Go. An exception in it
// becomes a panic with an error that says where it was thrown, which the build
// returns to its caller.
func (e *engine) run(f func()) {
	defer func() {
		r := recover()
		if err, ok := r.(error); ok {
			var deep *goja.StackOverflowError
			if errors.As(err, &deep) {
				panic(e.failure("Maximum call stack size exceeded", deep.Stack()))
			}
		}
		if r != nil {
			panic(r)
		}
	}()
	if ex := e.vm.Try(f); ex != nil {
		if err, ok := e.goValueOf(ex.Value()).(error); ok {
			panic(err)
		}
		panic(e.failure(e.message(ex.Value()), ex.Stack()))
	}
}

// message is the text of something that was thrown.
func (e *engine) message(v goja.Value) (s string) {
	s = "an exception"
	e.vm.Try(func() { s = strings.TrimPrefix(v.String(), "Error: ") })
	return s
}

// failure is the error for an exception: where it was thrown, and for one in a
// package also where the project's own files got there.
func (e *engine) failure(msg string, stack []goja.StackFrame) error {
	var first, own *jsread.Error
	for _, f := range stack {
		at := e.place(f)
		if at == nil {
			continue
		}
		if first == nil {
			first = at
		}
		if !strings.Contains(at.File, "node_modules") {
			own = at
			break
		}
	}
	if first == nil {
		return &tailwind.BuildError{Msg: msg}
	}
	first.Msg = msg
	if own != nil && own != first {
		first.Msg += fmt.Sprintf(" (called from %s:%d:%d)", own.File, own.Line, own.Col)
	}
	return first
}

// place is where a stack frame is, or nil when it is not in a file.
func (e *engine) place(f goja.StackFrame) *jsread.Error {
	if m := e.moduleOf(f); m != nil {
		return m.place(f.Position())
	}
	return nil
}

// moduleOf is the file that a stack frame is in, or nil.
func (e *engine) moduleOf(f goja.StackFrame) *module {
	n, err := strconv.Atoi(f.Position().Filename)
	if err != nil || n >= len(e.files) {
		return nil
	}
	return e.files[n]
}

// place is where a position in the code that runs is in the file, or nil when it
// is not from there.
func (m *module) place(p file.Position) *jsread.Error {
	switch {
	case m.sourceMap != nil:
		sources, err := sourcemap.Parse("", m.sourceMap)
		if err != nil {
			return nil
		}
		_, _, line, col, ok := sources.Source(p.Line, p.Column-1)
		if !ok {
			return nil // in a function that esbuild added
		}
		p.Line, p.Column = line, col+1
	case p.Line == 1:
		p.Column -= m.shift
	}
	return &jsread.Error{File: m.name, Line: p.Line, Col: max(p.Column, 1)}
}

// throw raises an exception from a function in Go that JavaScript called.
func (e *engine) throw(format string, a ...any) {
	panic(e.newError(fmt.Sprintf(format, a...)))
}

func (e *engine) newError(msg string) *goja.Object { return e.newErrorOf("Error", msg) }

func (e *engine) newErrorOf(class, msg string) *goja.Object {
	o, err := e.vm.New(e.vm.Get(class), e.vm.ToValue(msg))
	if err != nil {
		panic(err)
	}
	return o
}

// rethrow, deferred, makes an exception of an error that the core raised.
func (e *engine) rethrow() {
	switch r := recover().(type) {
	case nil:
	case *tailwind.BuildError:
		panic(e.newError(r.Msg))
	case *jsread.Error:
		o := e.newError(r.Error())
		e.setGoValue(o, r)
		panic(o)
	default:
		panic(r)
	}
}
