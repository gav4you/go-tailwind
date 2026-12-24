package tailwind

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
)

// PluginWithOptions is what plugin.withOptions() makes in JavaScript: a function
// that makes a plugin. options is nil when there are none.
type PluginWithOptions func(options *Obj) (*PluginDef, error)

// JSReader reads plugins and configs in JavaScript or TypeScript for another
// version of Tailwind than ReadConfigFile, with the same limits: what needs a
// JavaScript engine is an *UnsupportedError. Package tailwind4 uses it.
//
// Values are as for JSFunc. A function in the theme of a config gets a *FuncArgs
// with Theme as its only argument.
type JSReader struct {
	// ReadFile reads a file by its absolute path. nil means os.ReadFile.
	ReadFile func(string) ([]byte, error)

	// Module returns what a module exports that is built in, such as
	// tailwindcss/colors. A plugin is a *PluginDef or a PluginWithOptions.
	// tailwindcss/plugin is not asked for.
	Module func(name string) (exports any, ok bool)
}

// Config reads a config file. The plugins in it are *PluginDef, or what a JSON
// file has: their names.
func (reader *JSReader) Config(name string) (config *Obj, err error) {
	defer inFile(name, &err)
	defer catchBuildError(&err)
	r, v, err := reader.load(name, func(r *jsRun, v any) bool {
		names := r.props(v)
		return slices.ContainsFunc(configNames, func(name string) bool { _, ok := names.prop(name); return ok })
	})
	if err != nil {
		return nil, err
	}
	o, ok := v.(*Obj)
	if !ok {
		fail("the file exports no config (module.exports = {...} or export default {...})")
	}
	return r.config(o), nil
}

// Plugin reads the file of a plugin. The result is a *PluginDef or a
// PluginWithOptions.
func (reader *JSReader) Plugin(name string) (plugin any, err error) {
	defer inFile(name, &err)
	defer catchBuildError(&err)
	r, v, err := reader.load(name, func(r *jsRun, v any) bool {
		handler, _ := r.props(v).prop("handler")
		return isFunction(v) || isFunction(r.read(v, handler))
	})
	if err != nil {
		return nil, err
	}
	switch p := v.(type) {
	case *jsNamedPlugin:
		return p.make, nil
	case *jsPluginWithOptions:
		return PluginWithOptions(func(options *Obj) (d *PluginDef, err error) {
			defer inFile(name, &err)
			defer catchBuildError(&err)
			var args []any
			if options != nil {
				args = []any{ownCopy(r.fromGo(options))}
			}
			return p.make(p.m, p.at, args).(*PluginDef), nil
		}), nil
	}
	d, ok := r.plugin(v).(*PluginDef)
	if !ok {
		fail("the file exports no plugin (module.exports = plugin(...) or export default plugin(...))")
	}
	return d, nil
}

// configNames are the settings that show that an object is a config.
var configNames = []string{"blocklist", "content", "darkMode", "important", "plugins", "prefix", "presets", "theme"}

// Tailwind 4 runs a plugin or a config as Node does, and when that fails, with its
// loader, jiti. A JSReader does the first with files that all versions of Node run the
// same way, and with everything that they import.
//
// The others are for the loader, or that depends on the version of Node, as with
// TypeScript. For some imports the two find different files, or make different things
// of the same file. There a JSReader reads what they agree on. For the rest it has an
// UnsupportedError.

// needsLoader is a panic that stops the run of a file which not every version of Node
// runs, or not in the same way.
type needsLoader struct{}

// load runs a file. v is the plugin or the config in what it exports. In a file that
// was compiled to CommonJS that is exports.default. Node has all exports as the
// default there, so npm's Tailwind stops at such a plugin and finds no setting in
// such a config. Its standalone program takes them. isIt tells whether all exports
// are a plugin or a config.
func (reader *JSReader) load(name string, isIt func(r *jsRun, v any) bool) (r *jsRun, v any, err error) {
	readFile := reader.ReadFile
	if readFile == nil {
		readFile = jsmodule.FromDisk
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, nil, err
	}
	src, err := readFile(abs)
	if err != nil {
		return nil, nil, err
	}
	abs, shown := jsmodule.RealPath(abs), jsmodule.RelPath(name)
	r = &jsRun{readFile: readFile, modules: map[string]*jsModule{}, reader: reader, nodeOnly: true}
	if m := r.inNode(abs, shown, src); m != nil {
		r.loaded = true
		v := m.exported()
		if m.esm {
			v = r.get(m.exports, "default")
		}
		def := r.get(r.props(v), "default")
		if !isIt(r, v) && r.isES(v) && (isObject(def) || isFunction(def)) {
			return r, def, nil
		}
		return r, v, nil
	}

	r = &jsRun{readFile: readFile, modules: map[string]*jsModule{}, reader: reader, required: map[string]bool{}}
	m := r.load(abs, shown, src, r.isForNode(abs, shown, src))
	exports := m.imported(name, jsread.At(0), m)
	if def := r.get(exports.names, "default"); m.esm && !isNullish(def) {
		return r, def, nil
	}
	if e, ok := exports.value.(*jsExports); ok {
		def := r.get(e.props, "default")
		switch {
		case e.raw == nil && e.names != nil:
			return r, e.props, nil
		case e.raw == nil:
			e.whole()
		case isIt(r, e.raw):
			return r, e.raw, nil
		case r.isES(e.raw) && (isObject(def) || isFunction(def)):
			return r, def, nil
		default:
			e.whole()
		}
	}
	return r, exports.value, nil
}

// inNode runs a file as every version of Node does. It returns nil if there is a
// version that can't, or that does something else.
func (r *jsRun) inNode(abs, shown string, src []byte) (m *jsModule) {
	defer func() {
		switch e := recover().(type) {
		case nil:
		case needsLoader, *posError, *jsread.Error:
			m = nil
		default:
			panic(e)
		}
	}()
	isES, ok := r.howInNode(abs, shown, src)
	if !ok {
		return nil
	}
	m = r.load(abs, shown, src, true)
	if isES && isNullish(r.get(m.exports, "default")) {
		return nil
	}
	return m
}

// howInNode tells whether Node runs a file as an ES module or as CommonJS when it is
// imported. ok is false if Node can't, or if that depends on the version.
func (r *jsRun) howInNode(abs, shown string, src []byte) (isES, ok bool) {
	switch strings.ToLower(filepath.Ext(abs)) {
	case ".mjs":
		isES = true
	case ".js":
		isES = jsmodule.ReadFile(r.readFile).PackageType(abs) == "module"
	case ".cjs":
	default:
		return false, false
	}
	f := r.parse(abs, shown, src)
	return isES, !f.Types && f.Modules == isES
}

// notInNode stops where the versions of Node differ. After the plugin or the config
// was loaded, nothing else can run it.
func (m *jsModule) notInNode(at jsread.Stmt, name string) {
	if m.run.loaded {
		m.unsupported(at, fmt.Sprintf("%q, for which the versions of Node differ,", name))
	}
	panic(needsLoader{})
}

// theme is the argument for a function in the theme of a config: the function
// theme(), which has itself and the colors as properties.
func (reader *JSReader) theme(r *jsRun, a *FuncArgs) any {
	theme := r.native("theme", func(args ...any) any {
		path := jsArgs{"theme", args}
		return a.Theme(path.str(0), path.at(1))
	})
	theme.props = NewObj("theme", theme)
	if colors, ok := r.tailwindModule("tailwindcss/colors"); ok {
		theme.props.Set("colors", colors)
	}
	return theme
}

// ---- what a file imports ----

func isRequire(at jsread.Node) bool {
	_, ok := at.(*jsread.Call)
	return ok
}

// findFile finds the file that an import statement or a require() means.
func (m *jsModule) findFile(name string, at jsread.Node) (string, []byte) {
	r := m.run
	files, dir := jsmodule.ReadFile(r.readFile), filepath.Dir(m.path)
	if r.reader == nil && m.byNode {
		return files.Require(dir, name)
	}
	if r.reader == nil {
		return files.Find(dir, name)
	}
	isCall := isRequire(at)
	byNode := files.Import
	if isCall {
		byNode = files.Require
	}
	file, src := byNode(dir, name)
	if r.nodeOnly {
		if files.DependsOnNode(dir, name, isCall) {
			m.notInNode(at, name)
		}
		return file, src
	}
	// jiti takes the import statements of a file for require(), if that was how it
	// came to the file.
	isCall = isCall || r.required[m.path]
	other, b := files.Find4(dir, name, !isCall)
	switch {
	case src == nil:
		file, src = other, b
	case b != nil && other != file:
		m.unsupported(at, fmt.Sprintf("the package %q, which has several files for this,", name))
	}
	if isCall && r.modules[file] == nil {
		r.required[file] = true
	}
	return file, src
}

// importedInNode is what an import of a file gives in Node.
func (m *jsModule) importedInNode(name string, at jsread.Node, file *jsModule) *jsImported {
	exports := file.exported()
	switch {
	case isRequire(at):
		return &jsImported{value: exports}
	case !file.esm:
		// Node looks for other names in the text of a CommonJS file
		return &jsImported{names: NewObj("default", exports)}
	}
	names, o := file.exports, NewObj()
	o.shape().proto = jsread.Null{}
	o.put(tagName, "Module", hidden|readOnly|permanent)
	for _, k := range slices.Sorted(slices.Values(names.keys())) {
		o.put(k, &jsGetter{of: func() any { return m.run.get(names, k) }}, permanent)
	}
	return &jsImported{names: names, all: o}
}

// imported is what an import of a file gives.
func (m *jsModule) imported(name string, at jsread.Node, file *jsModule) *jsImported {
	r, names := m.run, NewObj()
	single := func(o *Obj, raw any) any { return &jsExports{jsHost{name: name, props: o}, m, at, raw} }
	list := func(o *Obj, keys []string) {
		for _, k := range keys {
			names.put(k, &jsGetter{of: func() any { return r.get(o, k) }}, 0)
		}
	}
	if file.esm {
		if file.mixed() {
			m.unsupported(at, "a file with exports of two kinds")
		}
		list(file.exports, slices.Sorted(slices.Values(file.exports.keys()))) // as Node has them
		all := &jsExports{jsHost{name: name, props: names}, m, at, nil}
		if file.done && !names.Has("default") { // else jiti also finds what that has
			all.names = append(slices.Clone(names.Keys), "default", "__esModule")
		}
		return &jsImported{value: all, names: names, all: all}
	}

	commonJS := file.exported()
	i := &jsImported{value: commonJS, names: names}
	props := r.props(commonJS)
	if f, ok := commonJS.(*jsNative); ok {
		props = f.props
	}
	list(props, props.keys())
	def := r.get(props, "default")
	if !props.Has("default") || isFunction(commonJS) && sameValue(def, commonJS) {
		names.Set("default", commonJS)
	} else {
		names.Delete("default") // for Node that is all of it
		i.value = single(props, commonJS)
	}
	i.all = single(names, nil)
	return i
}

// jsExports is an object with what a file exports, for which Node and jiti agree
// only about the single exports. If names is set, they also agree about a list of all.
type jsExports struct {
	jsHost
	m  *jsModule // that imports it
	at jsread.Node
	// raw is what a CommonJS file exports. For a require() of it Node gives that.
	// jiti gives a proxy of it that has more: __esModule, and for what is missing
	// what the default export has.
	raw any
}

// function is v, or the function that a CommonJS file exports if v is such a file.
func function(v any) any {
	if e, ok := v.(*jsExports); ok && isFunction(e.raw) {
		return e.raw
	}
	return v
}

// behind is v, or all that a CommonJS file exports if v is such a file: a list of
// its names is the same with a proxy.
func behind(v any) any {
	if e, ok := v.(*jsExports); ok && e.raw != nil {
		return e.raw
	}
	return v
}

// property is a property that both have, or neither.
func (e *jsExports) property(m *jsModule, name string, at jsread.Stmt) any {
	def := m.run.get(e.props, "default")
	_, _, ok := m.own(at, e.raw, name)
	switch {
	case name == "__esModule":
		if !m.run.isES(e.raw) {
			m.unsupported(at, e.name+"."+name)
		}
		return true
	case name == "default":
		if o := m.run.props(def); isNullish(def) || m.run.isES(e.raw) && isFunction(m.run.get(o, name)) {
			m.unsupported(at, e.name+"."+name)
		}
	case ok || m.inherits(at, e.raw, name):
	case isObject(def) || isFunction(def):
		if _, _, ok := m.own(at, def, name); ok || m.inherits(at, def, name) {
			m.unsupported(at, e.name+"."+name)
		}
		return nil
	}
	return m.property(e.raw, name, at)
}

// exportsOf finds the file in CommonJS or JSON that exports v, or nil.
func (r *jsRun) exportsOf(v any) *jsModule {
	if isObject(v) || isFunction(v) {
		for _, m := range r.modules {
			if !m.esm && sameValue(m.exported(), v) {
				return m
			}
		}
	}
	return nil
}

// withJiti reports whether jiti can be what runs a file. A require() gives a proxy
// there, and a new one each time. For JSON it gives the object, which has itself as
// its default.
func (r *jsRun) withJiti() bool { return r.reader != nil && !r.nodeOnly }

// onlyInJiti stops where v does not have a property, but would have it with jiti.
func (m *jsModule) onlyInJiti(at jsread.Stmt, v any, name string) {
	if name != "default" && name != "__esModule" || !m.run.withJiti() {
		return
	}
	if from := m.run.exportsOf(v); from != nil && (from.file != nil || name == "default") {
		m.unsupported(at, "."+name+" of all that a file exports")
	}
}

// ownInJiti is onlyInJiti for what asks v itself and not the proxy.
func (m *jsModule) ownInJiti(at jsread.Stmt, v any, name string) {
	if m.run.withJiti() && name == "default" {
		if from := m.run.exportsOf(v); from != nil && from.file == nil {
			m.unsupported(at, "."+name+" of a JSON file")
		}
	}
}

// notSameProxy stops where what a file exports is compared with itself.
func (m *jsModule) notSameProxy(at jsread.Stmt, a, b any) {
	if !m.run.withJiti() {
		return
	}
	_, ok1 := a.(*jsExports)
	_, ok2 := b.(*jsExports)
	if a, b = behind(a), behind(b); ok1 && ok2 || sameValue(a, b) && m.run.exportsOf(a) != nil {
		m.unsupported(at, "comparing all that a file exports")
	}
}

// interopDefault works out what compilers make of `import x from`, for a file that was
// not made by one:
//
//	mod && mod.__esModule ? mod : { default: mod }
//
// Node and jiti take different branches, but the default is all that the file exports
// in both.
func (m *jsModule) interopDefault(s *jsScope, x *jsread.Cond) (v any, ok bool) {
	object, isObject := x.Else.(*jsread.Object)
	test, isBinary := x.Test.(*jsread.Binary)
	if !m.run.withJiti() || !isObject || !isBinary || len(object.Props) != 1 || object.Props[0].Name != "default" || test.Op != "&&" {
		return nil, false
	}
	flag, isMember := test.R.(*jsread.Member)
	if !isMember || flag.Name != "__esModule" {
		return nil, false
	}
	name := ""
	for _, n := range []jsread.Node{test.L, flag.X, x.Then, object.Props[0].Value} {
		id, ok := n.(*jsread.Ident)
		if !ok || name != "" && id.Name != name {
			return nil, false
		}
		name = id.Name
	}
	v = m.lookup(s, test.L.(*jsread.Ident))
	file := m.run.exportsOf(v)
	if file == nil || file.file == nil || m.run.isES(v) {
		return nil, false
	}
	return &jsExports{jsHost{name: jsmodule.RelPath(file.path), props: NewObj("default", v)}, m, x, nil}, true
}

// whole stops because all of it is used.
func (e *jsExports) whole() {
	e.m.unsupported(e.at, fmt.Sprintf("everything that %q exports, together,", e.name))
}
