package tailwind

import (
	"fmt"
	"maps"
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
// version of Tailwind than [ReadConfigFile], with the same limits: what needs a
// JavaScript engine is an [*UnsupportedError]. Package tailwind4 uses it.
//
// Values are as for [JSFunc]. A function in the theme of a config gets a [*FuncArgs]
// with Theme as its only argument.
type JSReader struct {
	// ReadFile reads a file by its absolute path, as for LoadConfigFile. nil means
	// os.ReadFile.
	ReadFile func(string) ([]byte, error)

	// Module returns what a module exports that is built in, such as
	// tailwindcss/colors. A plugin is a *PluginDef or a PluginWithOptions.
	// tailwindcss/plugin is not asked for. nil means that there are no others.
	Module func(name string) (exports any, ok bool)

	// Port returns the plugin from Module that is a port of one from npm, or nil if
	// that one is no port. If a project has it installed in another version, the port
	// only takes its place when that can't be used. nil means that none is a port.
	Port func(name string) *Port
}

// Config reads a config file. The plugins in it are [*PluginDef], or what a JSON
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
	r.hasNames = strings.EqualFold(filepath.Ext(name), ".json")
	switch v := together(v).(type) {
	case *Obj:
		return r.config(v), nil
	case *jsExports:
		v.whole()
	}
	fail("the file exports no config (module.exports = {...} or export default {...})")
	return nil, nil
}

// Plugin reads the file of a plugin. The result is a [*PluginDef] or a
// [PluginWithOptions].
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
	def := func(v any) *PluginDef {
		d, ok := v.(*PluginDef)
		if !ok {
			fail("the file exports no plugin (module.exports = plugin(...) or export default plugin(...))")
		}
		return d
	}
	var withOptions func(args []any) any
	switch p := v.(type) {
	case *jsNamedPlugin:
		return p.make, nil
	case *jsPluginWithOptions:
		withOptions = func(args []any) any { return r.plugin(p.make(p.m, p.at, args)) }
	default:
		if isConfigFunction(v) && r.props(v).Has("__isOptionsFunction") { // the file has a plugin.withOptions() of its own
			withOptions = func(args []any) any { return r.plugin(r.invoke(v, args...)) }
		}
	}
	if withOptions == nil {
		return def(r.plugin(v)), nil
	}
	return PluginWithOptions(func(options *Obj) (d *PluginDef, err error) {
		defer inFile(name, &err)
		defer catchBuildError(&err)
		var args []any
		if options != nil {
			args = []any{ownCopy(r.fromGo(options))}
		}
		return def(withOptions(args)), nil
	}), nil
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
// runs, or not in the same way. It has the error for where nothing else can run it.
type needsLoader struct{ err *UnsupportedError }

func (e needsLoader) panic(r *jsRun) {
	if r.loaded { // the plugin or the config
		panic(e.err)
	}
	panic(e)
}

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
	r = &jsRun{finder: jsmodule.New(readFile), modules: map[string]*jsModule{}, reader: reader, nodeOnly: true}
	defer r.finder.Forget()
	if m := r.inNode(abs, shown, src); m != nil {
		r.loaded = true
		r.flush()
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

	maps.DeleteFunc(r.stops, func(_ jsStop, why any) bool { _, isES := why.(posError); return isES })
	if r.failed {
		// What Node ran before it stopped stays as it is, but not the ES modules: Tailwind asks
		// for these under a name of its own ("?id="), which jiti doesn't use
		maps.DeleteFunc(r.modules, func(_ string, m *jsModule) bool { return m.isES || m.esm })
		r.natives, r.nodeRan, r.nodeOnly = r.modules, true, false
	} else {
		r = &jsRun{finder: r.finder, natives: map[string]*jsModule{}, stops: r.stops, links: r.links, parsed: r.parsed, reader: reader}
	}
	r.modules, r.required, r.unsure = map[string]*jsModule{}, map[string]bool{}, map[string]bool{}
	m := r.load(abs, shown, src, r.isForNode(abs, shown, src))
	r.loaded = true
	r.flush()
	exports := m.imported(name, jsread.At(0), m)
	if def := r.get(exports.names, "default"); m.esm && !isNullish(def) {
		return r, def, nil
	}
	if e, ok := exports.value.(*jsExports); ok {
		def := r.get(e.props, "default")
		switch {
		case e.raw == nil:
			return r, e, nil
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

// bareValue is the name of a function in the theme of Tailwind 4: it makes the value for a
// class such as border-7, which the theme does not have.
const bareValue = "__BARE_VALUE__"

// bareValueTexts are the texts of these functions in Tailwind 4.3.5, by what they make of 7
// or of 7/7. Plugins that make a class for each value of the theme write them into the CSS.
var bareValueTexts = map[string]string{
	"7":                         "e=>{if(d(e.value))return e.value}",
	"7%":                        "e=>{if(d(e.value))return`${e.value}%`}",
	"7px":                       "e=>{if(d(e.value))return`${e.value}px`}",
	"7ms":                       "e=>{if(d(e.value))return`${e.value}ms`}",
	"7deg":                      "e=>{if(d(e.value))return`${e.value}deg`}",
	"7/7":                       `e=>{if(e.fraction===null)return;let[t,r]=u(e.fraction,"/");if(!(!d(t)||!d(r)))return e.fraction}`,
	"repeat(7, minmax(0, 1fr))": "e=>{if(d(Number(e.value)))return`repeat(${e.value}, minmax(0, 1fr))`}",
}

// BareValueText returns JavaScript's text of f, if that is Tailwind's own function
// __BARE_VALUE__ in a section of the theme of Tailwind 4, or an empty text.
func BareValueText(f JSFunc) string {
	made, _ := f(NewObj("kind", "named", "value", "7", "fraction", Null{})).(string)
	if made == "" {
		made, _ = f(NewObj("kind", "named", "value", "7/7", "fraction", "7/7")).(string)
	}
	return bareValueTexts[made]
}

// kept has the files that have run, or run now, which the next one that needs them gets. With
// jiti there are two: Node doesn't know what jiti runs. So a file can run twice, for Node and
// for jiti, each time with variables of its own. Only a JSON file is the same one for both.
func (r *jsRun) kept(abs string, native bool) map[string]*jsModule {
	if r.natives != nil && (native || strings.EqualFold(filepath.Ext(abs), ".json")) {
		return r.natives
	}
	return r.modules
}

// inNode runs a file as every version of Node does. It returns nil if there is a
// version that can't, or that does something else. With r.failed set, none can.
func (r *jsRun) inNode(abs, shown string, src []byte) (m *jsModule) {
	defer func() {
		switch e := recover().(type) {
		case nil:
		case *posError:
			m, r.level, r.failed = nil, 0, !e.final || e.byFile
		case needsLoader, *jsread.Error:
			m = nil
		default:
			panic(e)
		}
	}()
	isES, ok := r.howInNode(abs, shown, src)
	if !ok {
		return nil
	}
	if isES {
		r.link(abs, shown, src)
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
	case ".mjs", ".js", ".cjs":
	default:
		return false, false
	}
	f := r.parse(abs, shown, src)
	isES = r.isESFile(abs)
	return isES, !f.Types && (isES || !f.Modules)
}

// isESFile reports whether every version of Node takes a file for an ES module.
func (r *jsRun) isESFile(abs string) bool {
	ext := strings.ToLower(filepath.Ext(abs))
	return ext == ".mjs" || ext == ".js" && r.finder.PackageType(abs) == "module"
}

// openForJiti loads a file for one that jiti can be what runs. jiti lets Node load it, with
// all that it needs, if it is an ES module that Node takes for one, and not for a require(),
// or if it is in CommonJS. So there it does not matter which of the two runs the first file.
// Only if that fails does jiti compile the file, and that fails in a version of Node that
// runs the first file too.
func (m *jsModule) openForJiti(at jsread.Node, abs, shown string, src []byte) *jsModule {
	r := m.run
	byNode, mistake := r.isForNode(abs, shown, src), lacksType(at, abs)
	if !mistake {
		isNodes := byNode && r.finder.IsForNode(abs, src) ||
			r.isESFile(abs) && !isRequire(at) && !r.required[m.path]
		// Later versions of Node can require() an ES module, also one in TypeScript. In a try
		// statement they go on if something is wrong with it, and there jiti has no part in it
		inTry := isRequire(at) && r.tries > 0 && !m.byJiti() && (r.isESFile(abs) || jsmodule.IsTypeScript(abs) && r.parse(abs, shown, src).Modules)
		if !isNodes && !inTry || r.modules[abs] != nil {
			return r.load(abs, shown, src, byNode)
		}
		var file *jsModule
		switch file, mistake = r.loadNative(abs, shown, src); {
		case inTry:
			mistake = file == nil
		case file != nil:
			return file
		}
	}
	switch {
	case !mistake:
		r.unsure[abs] = true
	case !m.goesOn():
		m.failedInNode()
	default:
		r.load(abs, shown, src, byNode) // it can stop jiti too
		m.onlyJiti(at)
	}
	return r.load(abs, shown, src, byNode)
}

// hasType reports whether an import statement has attributes, as in `with { type: 'json' }`.
func hasType(at jsread.Node) bool {
	from := jsread.SourceOf(at)
	return from != nil && from.With
}

// lacksType reports whether an import statement for a JSON file has none. Then every version
// of Node stops at it. With them, only versions such as 20.0 to 20.9 leave the file to jiti.
func lacksType(at jsread.Node, file string) bool {
	return strings.EqualFold(filepath.Ext(file), ".json") && !isRequire(at) && !hasType(at)
}

// byJiti reports whether it is jiti that runs this file, in every version of Node.
func (m *jsModule) byJiti() bool { return m.run.failed && !m.unsure }

// failedInNode notes that Node stops in this file, so jiti runs it.
func (m *jsModule) failedInNode() { m.run.failed, m.unsure = true, false }

// goesOn reports whether Node goes on after a mistake here, as in a try statement. Then jiti
// has no part in it, unless it is what runs this file already.
func (m *jsModule) goesOn() bool { return !m.byJiti() && (m.run.tries > 0 || m.run.loaded) }

// onlyJiti stops at a file that Node can't run, where it goes on without it.
func (m *jsModule) onlyJiti(at jsread.Node) {
	m.unsupported(at, "a file that only Tailwind's loader can run")
}

// loadNative runs a file as Node does. file is nil if it can't, or if that depends on
// the version. mistake tells whether it was a mistake that stopped it.
func (r *jsRun) loadNative(abs, shown string, src []byte) (file *jsModule, mistake bool) {
	level, ran := r.level, len(r.ran)
	r.trying++
	defer func() {
		r.trying--
		switch e := recover().(type) {
		case nil:
			return
		case *posError:
			mistake = !e.final || e.byFile
		case needsLoader:
			r.forget(ran)
		default:
			panic(e)
		}
		file, r.level = nil, level
	}()
	if r.isESFile(abs) || jsmodule.IsTypeScript(abs) {
		r.link(abs, shown, src)
	}
	return r.load(abs, shown, src, true), false
}

// jsStop is a file that has stopped, and what ran it.
type jsStop struct {
	file           string
	native, byNode bool // as in jsModule
}

// stop notes why a file has stopped, if the next file that imports it gets the same without
// that it runs again: because it needs an engine, or because Node keeps an ES module that has
// stopped. In a package with hundreds of files each of them would be tried again for each one
// that imports it. It returns the panic to go on with.
func (r *jsRun) stop(file jsStop, why any) any {
	if r.stops == nil {
		r.stops = map[jsStop]any{}
	}
	switch e := why.(type) {
	case *UnsupportedError:
		if r.tries == 0 { // which can be the reason
			r.stops[file] = e
		}
	case *posError:
		if file.native && r.isESFile(file.file) {
			r.stops[file] = *e // a copy, because others change it
		}
	}
	return why
}

// stopAgain stops if that has been noted.
func (r *jsRun) stopAgain(file jsStop) {
	switch e := r.stops[file].(type) {
	case *UnsupportedError:
		panic(e)
	case posError:
		panic(&e)
	}
}

// forget forgets the files that ran for Node, or tried to, after the first ones.
func (r *jsRun) forget(ran int) {
	for _, file := range r.ran[ran:] {
		delete(r.kept(file, true), file)
	}
	r.ran = r.ran[:ran]
}

// notInNode stops where the versions of Node differ.
func (m *jsModule) notInNode(at jsread.Stmt, name string) {
	needsLoader{m.unsupportedError(at, fmt.Sprintf("%q, for which the versions of Node differ,", name))}.panic(m.run)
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
	switch at := at.(type) {
	case *jsread.Call:
		return true
	case *jsread.Import:
		return at.Requires // import x = require("y")
	}
	return false
}

// findFile finds the file that an import statement or a require() means.
func (m *jsModule) findFile(name string, at jsread.Node) (string, []byte) {
	r := m.run
	file, src, inNode := m.findIn(filepath.Dir(m.path), name, at, isRequire(at))
	if src != nil && !inNode {
		if m.goesOn() {
			m.onlyJiti(at)
		}
		m.failedInNode()
	}
	if m.withJiti() && (isRequire(at) || r.required[m.path]) && r.modules[file] == nil {
		r.required[file] = true
	}
	return file, src
}

// findIn finds the file for a name in one of the folder dir. isCall is for require(),
// not for an import statement. at is only for errors. inNode tells whether there can be a
// version of Node that finds it.
func (m *jsModule) findIn(dir, name string, at jsread.Node, isCall bool) (file string, src []byte, inNode bool) {
	r, files := m.run, m.run.finder
	byNode := files.Import
	switch {
	case r.reader == nil && !m.byNode:
		file, src = files.Find(dir, name)
		return file, src, true
	case r.reader == nil && isCall:
		file, src = files.RequireOlder(dir, name)
		return file, src, true
	case r.reader == nil:
		file, src = files.Import(dir, name)
		return file, src, true
	case isCall:
		byNode = files.Require
	}
	file, src = byNode(dir, name)
	if m.native {
		if files.DependsOnNode(dir, name, isCall) {
			m.notInNode(at, name)
		}
		return file, src, true
	}
	inNode = src != nil || files.DependsOnNode(dir, name, isCall)
	// jiti takes the import statements of a file for require(), if that was how it
	// came to the file.
	other, b := files.Find4(dir, name, !isCall && !r.required[m.path])
	switch {
	case src == nil:
		file, src = other, b
	case b != nil && other != file:
		m.unsupported(at, fmt.Sprintf("the package %q, which has several files for this,", name))
	}
	return file, src, inNode
}

// importedInNode is what an import of a file gives in Node.
func (m *jsModule) importedInNode(name string, at jsread.Node, file *jsModule) *jsImported {
	exports := file.exported()
	m.remember(at, exports, file)
	switch {
	case isRequire(at):
		return &jsImported{value: exports}
	case !file.esm:
		file.keep(m.run.props(exports))
		// Node looks for other names in the text of a CommonJS file
		return &jsImported{file: file, names: NewObj("default", exports)}
	}
	return &jsImported{file: file, names: file.exports, all: m.run.namespace(file.exports)}
}

// importedBuiltin is what an import of a module gives that is built in.
func (m *jsModule) importedBuiltin(name string, at jsread.Node, v any) *jsImported {
	i, names := &jsImported{value: v}, NewObj("default", v)
	switch {
	case m.native:
		i.names = names // the others are for the loader
		if strings.HasPrefix(name, "tailwindcss/") {
			i.all = m.run.namespace(names) // Tailwind's own are ES modules
		}
	case !strings.HasSuffix(name, ".json"):
		i.all = &jsExports{jsHost{name: name, props: names}, m, at, nil}
	}
	return i
}

// namespace is what `import * as` gives in Node for an ES module with these exports.
func (r *jsRun) namespace(names *Obj) *Obj {
	o := NewObj()
	o.shape().proto = jsread.Null{}
	o.put(tagName, "Module", hidden|readOnly|permanent)
	for _, k := range slices.Sorted(slices.Values(names.keys())) {
		o.put(k, &jsGetter{of: func() any { return r.get(names, k) }}, permanent)
	}
	return o
}

// keep returns the values that the exports of a CommonJS file had when the first import statement
// ran it. Node keeps them for all of these, if it sees the names in the text of the file.
func (m *jsModule) keep(exports *Obj) *Obj {
	if m.kept == nil && exports != nil {
		m.kept = exports.Clone()
	}
	return m.kept
}

// hasChanged reports whether an export certainly has another value than before.
func hasChanged(before, now any) bool {
	switch before.(type) {
	case *jsGetter, ConfigFunc, ColorFunc: // these can't be compared
		return false
	}
	return !sameKey(before, now) && !(noPlace(before) && noPlace(now))
}

// imported is what an import of a file gives.
func (m *jsModule) imported(name string, at jsread.Node, file *jsModule) *jsImported {
	r, names := m.run, NewObj()
	single := func(o *Obj, raw any) any { return &jsExports{jsHost{name: name, props: o}, m, at, raw} }
	// The default export stays what it is now, and the other values what they are when somebody
	// reads them first, because jiti keeps them. If files import each other, that can be before
	// one of them has run.
	setDefault := func(v any) {
		names.put("default", &jsGetter{of: func() any {
			if isNullish(v) { // jiti takes all that the file exports then
				m.unsupported(at, "a file whose default export is "+jsToString(v))
			}
			return v
		}}, 0)
	}
	list := func(o *Obj, keys []string, kept *Obj) {
		for _, k := range keys {
			if k == "default" {
				setDefault(r.get(o, k))
				continue
			}
			var v any
			known := false
			names.put(k, &jsGetter{of: func() any {
				if !known {
					v, known = r.get(o, k), true
					if was, ok := kept.Get(k); ok && hasChanged(was, v) {
						m.unsupported(at, fmt.Sprintf("the export %q, which changes after the import,", k))
					}
				}
				return v
			}}, 0)
		}
	}
	if file.esm {
		switch {
		case file.mixed():
			m.unsupported(at, "a file with exports of two kinds")
		case isRequire(at) && (file.exports.Has(moduleExports) || file.passesOnModule()):
			m.unsupported(at, fmt.Sprintf("require() of %q, which exports something as %q,", name, moduleExports))
		}
		list(file.exports, slices.Sorted(slices.Values(file.exports.keys())), nil) // as Node has them
		all := &jsExports{jsHost{name: name, props: names}, m, at, nil}
		// With a default export jiti also finds what that has, and moduleExports is a name
		// only in newer versions of Node
		if file.done && !names.Has("default") && !file.passesOnModule() {
			all.names = append(slices.Clone(names.names), "default", "__esModule")
		}
		return &jsImported{value: all, file: file, names: names, all: all}
	}

	commonJS := file.exported()
	m.remember(at, commonJS, file)
	i := &jsImported{value: commonJS, file: file, names: names}
	isJSON := file.file == nil
	switch {
	case !isJSON:
	case m.byJiti() && r.nodeRan:
		m.jsonDefault(at, commonJS)
	default:
		if m.byJiti() && truthy(commonJS) {
			m.jsonProps(at, commonJS)
		}
		file.askedBy = append(file.askedBy, m)
	}
	props := r.props(commonJS)
	if f, ok := commonJS.(*jsNative); ok {
		props = f.props
	}
	byImport := file.native && !isRequire(at) && !r.required[m.path] // jiti has it from Node's import() then
	var kept *Obj
	if byImport {
		kept = file.keep(props)
	}
	list(props, props.keys(), kept)
	def := r.get(props, "default")
	switch isFunc := isFunction(def); {
	case isJSON && r.isES(commonJS): // what import statements were compiled to looks for that
		setDefault(def)
	case isJSON || !props.Has("default") || isFunction(commonJS) && sameValue(def, commonJS):
		names.Set("default", commonJS)
	case byImport && !(isFunc && file.saysES && r.isES(commonJS)):
		names.Set("default", commonJS)
	default:
		names.Delete("default") // for Node that is all of it
		i.value = single(props, commonJS)
	}
	if i.all = single(names, nil); isJSON && hasType(at) && !m.byJiti() {
		i.all = single(NewObj("default", commonJS), nil) // Node has no other names
	}
	return i
}

// moduleExports is a name that Node 23 and newer have among the exports of a CommonJS
// module, for all of them together. An ES module can pass that on, or have the name for
// something else, and then this is what require() of it gives in Node 20.19 and newer.
const moduleExports = "module.exports"

// passesOnModule reports whether an ES module has the name moduleExports from a CommonJS
// module, in the versions of Node that have it there.
func (m *jsModule) passesOnModule() bool { return m != nil && m.passedOn[moduleExports] != nil }

// passOnAll adds what a file has from others with `export * from`. What it exports itself
// comes first. A name that two others have, and not for the same variable, is no export of
// the file in Node, and jiti stops there.
func (m *jsModule) passOnAll(body []jsread.Stmt) {
	r, own := m.run, slices.Clone(m.exports.keys())
	m.passedOn = map[string]*jsModule{}
	for _, s := range body {
		d, ok := s.(*jsread.ExportNames)
		if !ok || !isExportAll(d) {
			continue
		}
		from := m.importModule(d.From, d)
		switch {
		case from.file != nil && from.file.file == nil && d.With && !m.byJiti():
			m.unsupported(d, "passing on all of a JSON file")
		case from.file == nil:
			m.unsupported(d, "passing on "+d.From)
		}
		names := slices.Clone(from.names.names)
		if !from.file.esm && from.file.file != nil || from.file.passesOnModule() {
			names = append(names, moduleExports)
		}
		for _, k := range names {
			if k == "default" || k == "__esModule" || slices.Contains(own, k) {
				continue
			}
			was, again := m.passedOn[k]
			switch {
			case !again:
				m.passedOn[k] = from.file
				if from.names.Has(k) {
					m.exports.put(k, &jsGetter{of: func() any { return r.get(from.names, k) }}, 0)
				}
			case was != nil && was.origin(k) == from.file.origin(k):
			case m.native || k == moduleExports:
				m.passedOn[k] = nil
				m.exports.drop(k)
			default:
				m.unsupported(d, fmt.Sprintf("passing on two exports with the name %q", k))
			}
		}
	}
}

// jsBinding is what an export stands for: a variable of a file, which need not be the one
// that exports it.
type jsBinding struct {
	file     *jsModule // nil for a module that is built in
	variable string
}

// origin finds the variable that an export stands for.
func (m *jsModule) origin(name string) jsBinding {
	if from := m.passedOn[name]; from != nil {
		return from.origin(name)
	}
	if !m.esm {
		return jsBinding{m, name}
	}
	// first in the export statements, and then what these export in the imports
	find := func(names []jsread.ImportName) (found bool) {
		i := slices.IndexFunc(names, func(n jsread.ImportName) bool { return n.Local == name && n.Name != "*" })
		if i >= 0 {
			name = names[i].Name
		}
		return i >= 0
	}
	for _, s := range m.file.Body {
		if d, ok := s.(*jsread.ExportNames); ok && find(d.Names) {
			if d.From != "" {
				return m.importModule(d.From, d).origin(d.From, name)
			}
			break
		}
	}
	for _, s := range m.file.Body {
		if d, ok := s.(*jsread.Import); ok && find(append(slices.Clip(d.Names), jsread.ImportName{Name: "default", Local: d.Default})) {
			return m.importModule(d.From, d).origin(d.From, name)
		}
	}
	return jsBinding{m, name}
}

func (i *jsImported) origin(from, name string) jsBinding {
	if i.file == nil {
		return jsBinding{nil, from + " " + name}
	}
	return i.file.origin(name)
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

// jsOnlyInJiti is a property that jiti finds among the exports of a file, because the
// default export has it. In Node it is undefined.
type jsOnlyInJiti struct {
	name  string
	value any
}

// onlyInJiti finds such a property of what an import or a require() gave. this is what has
// it: the default export.
func (m *jsModule) onlyInJiti(at jsread.Stmt, from any, name string) (v, this any, ok bool) {
	e, ok := from.(*jsExports)
	if !ok {
		if name == "default" && m.run.isWrapped(from) && m.canBeProxy(from) && !m.byJiti() && !m.has(at, from, name) {
			return &jsOnlyInJiti{describeNode(at), from}, from, true
		}
		return nil, nil, false
	}
	if e.raw != nil || e.props.Has(name) || name == "__esModule" {
		return nil, nil, false
	}
	def := m.run.get(e.props, "default")
	if !isObject(def) && !isFunction(def) {
		return nil, nil, false
	}
	if v, _, ok = m.own(at, def, name); ok {
		v = &jsOnlyInJiti{e.name + "." + name, m.read(at, def, v)}
	}
	return v, def, ok
}

// inBoth is v, or its value if only jiti has it. This is fine if the code reads something
// of v or calls it: in Node that is a mistake, and then jiti runs the file. But Node can go
// on after it, in a try statement or when Tailwind calls a function of the config later.
func (m *jsModule) inBoth(at jsread.Stmt, v any, isUsed bool) any {
	only, ok := v.(*jsOnlyInJiti)
	switch {
	case !ok:
		return v
	case m.byJiti():
	case !isUsed || m.run.tries > 0 || m.run.loaded:
		m.unsupported(at, only.name)
	}
	m.failedInNode()
	return only.value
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

// together is v, or an object with everything that a file exports if v stands for that and
// Node and jiti find the same names in it.
func together(v any) any {
	if e, ok := v.(*jsExports); ok && e.raw == nil && e.names != nil {
		return e.props
	}
	return v
}

// property is a property that both have, or neither.
func (e *jsExports) property(m *jsModule, name string, at jsread.Stmt) any {
	def := m.run.get(e.props, "default")
	_, _, ok := m.own(at, e.raw, name)
	switch {
	case m.byJiti() && (name == "__esModule" || name == "default"):
		if o := m.run.props(def); name == "__esModule" {
			return true
		} else if isNullish(def) {
			return e.raw
		} else if f := m.run.get(o, name); m.run.isES(e.raw) && isFunction(f) {
			return f
		}
		return def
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

// exportsOf finds the file in CommonJS that exports v, or nil.
func (r *jsRun) exportsOf(v any) *jsModule {
	if isObject(v) || isFunction(v) {
		for _, modules := range []map[string]*jsModule{r.modules, r.natives} {
			for _, m := range modules {
				if m.file != nil && !m.esm && sameValue(m.exported(), v) {
					return m
				}
			}
		}
	}
	return nil
}

// withJiti reports whether jiti can be what runs this file. A require() gives a proxy
// there, and a new one each time. For JSON it gives the object, see hasDefault.
func (m *jsModule) withJiti() bool { return m.run.reader != nil && !m.native }

// jsGot tells how the files of a run got a module: as it is, or as a proxy of jiti.
type jsGot struct {
	asIs, proxy, builtin bool
	json                 *jsModule // the JSON file that it is from
}

// remember notes how this file gets a module: jiti's require() gives a proxy, and an import
// statement what is the default. file is nil for a module that is built in.
func (m *jsModule) remember(at jsread.Node, v any, file *jsModule) {
	r, key := m.run, placeOf(v)
	if key == nil || r.reader == nil || r.nodeOnly {
		return
	}
	if r.got == nil {
		r.got = map[any]jsGot{}
	}
	g := r.got[key]
	switch {
	case file != nil && file.file == nil:
		g.json = file
	case m.native || !isRequire(at):
		g.asIs = true
	default:
		g.proxy, g.builtin = true, file == nil
	}
	r.got[key] = g
}

// hasDefault reports whether v is what a JSON file has, and jiti has made it its own default
// because a file that it runs asked for it. It is for a run in which that isn't certain when the
// file asks, see jsonDefault for the others. Node keeps the same object, so the files that it
// runs find the default too, but not those that it ran before that.
func (m *jsModule) hasDefault(at jsread.Stmt, v any) bool {
	json := m.run.got[placeOf(v)].json
	if json == nil || json.askedBy == nil {
		return false
	}
	if m.native || !slices.ContainsFunc(json.askedBy, (*jsModule).byJiti) {
		m.unsupported(at, ".default of a JSON file")
	}
	return true
}

func (r *jsRun) isWrapped(v any) bool { key := placeOf(v); return key != nil && r.got[key].builtin }

// canBeProxy reports whether v can be a proxy of jiti in this file, if v is a module.
func (m *jsModule) canBeProxy(v any) bool {
	g := m.run.got[placeOf(v)]
	if m.withJiti() {
		return g.proxy || !g.asIs && g.json == nil
	}
	return g.proxy && !g.asIs // from a file that jiti runs
}

func placeOf(v any) any {
	if host, ok := v.(*jsHost); ok {
		return host
	}
	return identity(v)
}

// ofProxy finds what only jiti's proxy has when v does not have the property itself. It
// stops when it can be Node that runs the file.
func (m *jsModule) ofProxy(at jsread.Stmt, v any, name string) (value any, ok bool) {
	switch {
	case name != "default" && name != "__esModule":
		return nil, false
	case name == "default" && m.hasDefault(at, v):
		return v, true
	case !m.canBeProxy(v):
		return nil, false
	}
	if !m.run.isWrapped(v) {
		from := m.run.exportsOf(v)
		if from == nil || from == m && m.byJiti() {
			return nil, false
		}
	}
	if !m.byJiti() || !m.native && m.run.got[placeOf(v)].asIs {
		m.unsupported(at, "."+name+" of all that a file exports")
	}
	if name == "default" {
		return v, true
	}
	return true, true
}

// notSameProxy stops where what a file exports is compared with itself.
func (m *jsModule) notSameProxy(at jsread.Stmt, a, b any) {
	if !m.canBeProxy(a) || !m.canBeProxy(b) {
		return
	}
	_, ok1 := a.(*jsExports)
	_, ok2 := b.(*jsExports)
	if a, b = behind(a), behind(b); ok1 && ok2 || sameValue(a, b) && (m.run.exportsOf(a) != nil || m.run.isWrapped(a)) {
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
	if !m.withJiti() || !isObject || !isBinary || len(object.Props) != 1 || object.Props[0].Name != "default" || test.Op != "&&" {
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
	from := "a module"
	if !m.run.isWrapped(v) {
		file := m.run.exportsOf(v)
		if file == nil {
			return nil, false
		}
		from = jsmodule.RelPath(file.path)
	}
	if m.run.isES(v) {
		return nil, false
	}
	return &jsExports{jsHost{name: from, props: NewObj("default", v)}, m, x, nil}, true
}

// whole stops because all of it is used.
func (e *jsExports) whole() {
	e.m.unsupported(e.at, fmt.Sprintf("everything that %q exports, together,", e.name))
}
