package tailwind

import (
	"fmt"
	"path/filepath"
	"slices"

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
	r, v, err := reader.load(name)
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
	r, v, err := reader.load(name)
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

// load runs a file. v is what it exports.
func (reader *JSReader) load(name string) (r *jsRun, v any, err error) {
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
	r = &jsRun{readFile: readFile, modules: map[string]*jsModule{}, reader: reader, required: map[string]bool{}}
	m := r.load(jsmodule.RealPath(abs), jsmodule.RelPath(name), src)
	exports := m.imported(name, jsread.At(0), m)
	if def := exports.names.lookup("default"); m.esm && !isNullish(def) {
		return r, def, nil
	}
	if e, ok := exports.value.(*jsExports); ok {
		e.whole()
	}
	return r, exports.value, nil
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

// Tailwind 4 runs a plugin or a config as Node does, and when that fails, with
// its loader, jiti. For some imports the two find different files, or make
// different things of the same file. A JSReader reads what they agree on. For the
// rest it has an UnsupportedError.

// findFile finds the file that an import statement or a require() means.
func (m *jsModule) findFile(name string, at jsread.Node) (string, []byte) {
	r := m.run
	files, dir := jsmodule.ReadFile(r.readFile), filepath.Dir(m.path)
	if r.reader == nil {
		return files.Find(dir, name)
	}
	byNode := files.Import
	_, isCall := at.(*jsread.Call)
	if isCall {
		byNode = files.Require
	}
	file, src := byNode(dir, name)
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

// imported is what an import of a file gives.
func (m *jsModule) imported(name string, at jsread.Node, file *jsModule) *jsImported {
	names := NewObj()
	single := func(o *Obj) any { return m.someExports(name, at, o) }
	commonJS := file.module.M["exports"]
	if file.esm {
		if o, ok := commonJS.(*Obj); !ok || o.Len() > 0 {
			m.unsupported(at, "a file with exports of two kinds")
		}
		if _, isCall := at.(*jsread.Call); isCall && file.exports.Has(moduleExports) {
			m.unsupported(at, fmt.Sprintf("require() of %q, which passes on what a CommonJS module exports,", name))
		}
		for _, k := range slices.Sorted(slices.Values(file.exports.keys())) { // as Node has them
			names.Set(k, file.exports.M[k])
		}
		i := &jsImported{value: names, file: file, names: names, all: names}
		if names.Has("default") {
			// jiti also finds what the default export has
			i.all = single(names)
			i.value = i.all
		}
		return i
	}

	if file.file == nil {
		commonJS = file.json
	}
	i := &jsImported{value: commonJS, file: file, names: names}
	var props *Obj
	switch x := commonJS.(type) {
	case *Obj:
		props = x
	case *jsNative:
		props = x.props
	}
	for k, v := range props.All() {
		names.Set(k, v)
	}
	names.Set(moduleExports, commonJS)
	if props.Has("default") {
		names.Delete("default") // for Node that is all of it
		i.value = single(props)
	} else {
		names.Set("default", commonJS)
	}
	i.all = single(names)
	return i
}

// moduleExports is the name that all of a CommonJS module has among its exports in
// Node. When an ES module passes that on, it is what require() of the ES module gives.
const moduleExports = "module.exports"

// passOn adds what the file exports with `export * from`, as Node does: not what it
// exports itself, or what two others both have, unless they have it from the same.
func (m *jsModule) passOn(from []*jsread.ExportNames) {
	passedOn, files := NewObj(), map[string]*jsModule{}
	conflicts := map[string]bool{}
	for _, d := range from {
		i := m.importModule(d.From, d)
		if i.file == nil {
			m.unsupported(d, "passing on "+d.From)
		}
		for k, v := range i.names.All() {
			if k == "default" || k == "__esModule" || m.exports.Has(k) {
				continue
			}
			file := i.file // where it is from, or nil
			if file.esm && !file.own[k] {
				file = nil
			}
			if was, ok := passedOn.Get(k); ok {
				other := files[k]
				conflicts[k] = conflicts[k] || !sameValue(was, v) || file != nil && other != nil && file != other
			}
			passedOn.Set(k, v)
			files[k] = file
		}
	}
	for k, v := range passedOn.All() {
		if !conflicts[k] {
			m.exports.Set(k, v)
		}
	}
}

// jsExports is an object with what a file exports, for which Node and jiti agree
// only about the single exports.
type jsExports struct {
	jsHost
	m  *jsModule // that imports it
	at jsread.Node
}

func (m *jsModule) someExports(name string, at jsread.Node, props *Obj) *jsExports {
	return &jsExports{jsHost{name: name, props: props}, m, at}
}

// whole stops because all of it is used.
func (e *jsExports) whole() {
	e.m.unsupported(e.at, fmt.Sprintf("everything that %q exports, together,", e.name))
}
