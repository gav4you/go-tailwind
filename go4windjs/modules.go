package go4windjs

// Loading files the way Tailwind 3 does. It has Node require() a config. That fails when
// the config or a file that it needs is an ES module or has types. Then Tailwind's loader,
// jiti, runs the config. It leaves files that are CommonJS to Node, too, and compiles the
// others to CommonJS; esbuild does that here. See jsRun.start in the core, which says why it
// matters which of the two runs a file. For Tailwind 4 see modules4.go.

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dop251/goja"
	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"
	"github.com/evanw/esbuild/pkg/api"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// loader is what loads a file.
type loader int

const (
	jiti        loader = iota // Tailwind's own
	jitiRequire               // for require(), and what files that it loads import: of Tailwind 4 only
	node
)

// module is a file that was imported.
type module struct {
	file       string // its absolute path
	name       string // the path for errors
	object     *goja.Object
	compiled   bool                // from an ES module or from TypeScript, by esbuild
	saysES     bool                // see jsmodule.SaysES
	loader     loader              // node: then compiled says that it is an ES module
	forRequire *goja.Object        // what require() gives for an ES module in Node
	forImport  *goja.Object        // see namespaceOf
	imports    map[string][]string // the names that such a module imports, by module
	loaded     bool
	uses       map[string]string // the files that it has found, by the names that it has for them
	order      []string          // of its exports, when that matters (exportOrder)
	own        []string          // of its exports in Node, those that are not from another module

	// Where the code that runs is in the file: shift is the number of columns
	// before the file's text on the first line, or sourceMap has it.
	shift     int
	sourceMap []byte
}

func (m *module) exports() goja.Value { return m.object.Get("exports") }

// builtin is a module that is not a file.
type builtin struct {
	exports goja.Value
}

// require is what require(name), or an import of name, gives in the file from.
func (e *engine) require(from *module, name string) goja.Value {
	if e.v4 {
		return e.require4(from, name, false)
	}
	if b := e.builtin(from, name); b != nil {
		if from.loader == node {
			return b.exports
		}
		return e.interop(b.exports)
	}
	file, src := e.find(from, name, false)
	if src == nil {
		e.notFound(from, name)
	}
	m := e.modules[file]
	if m == nil && from.loader != node && e.finder.IsForNode(file, src) {
		// jiti hands the name to Node, which does not find a file without its extension .cjs
		if found, _ := e.finder.RequireOlder(filepath.Dir(from.file), name); found == file {
			m = e.tryNode(file, src, false)
		}
	}
	if m == nil {
		by := from.loader
		if by == node && e.trying == 0 && !e.finder.IsForNode(file, src) {
			by = jiti // for createRequire() in a file that jiti runs. Later versions of Node can do it
		}
		m = e.load(file, src, by)
	}
	switch {
	case from.loader == node:
		return m.exports()
	case strings.EqualFold(filepath.Ext(file), ".json"):
		e.jsonDefault(m)
		return m.exports()
	}
	return e.interop(m.exports())
}

// jsonDefault makes what a JSON file has its own default export, as jiti does. The version of
// it for Tailwind 4 leaves one alone that the file has. With the one for Tailwind 3 a theme
// with all of the file contains itself then, and Tailwind stops. A config that stops runs once
// more, and the default stays there too, as in later versions of Node if the import says
// with { type: "json" }.
func (e *engine) jsonDefault(m *module) {
	v := m.exports()
	o, ok := v.(*goja.Object)
	hasOwn := ok && o.Get("default") != nil
	e.older = e.older || hasOwn && !e.v4
	switch {
	case hasOwn && (e.v4 || e.newer), e.v4 && !v.ToBoolean():
	case ok:
		_ = o.DefineDataProperty("default", o, goja.FLAG_NOT_SET, goja.FLAG_NOT_SET, goja.FLAG_NOT_SET)
	default:
		panic(e.vm.NewTypeError("a JSON file with neither an object nor a list in it can't be loaded here"))
	}
}

func (e *engine) find(from *module, name string, isImport bool) (file string, src []byte) {
	defer func(name string) {
		if src != nil && from.uses != nil {
			from.uses[name] = file
		}
	}(name)
	if strings.HasPrefix(name, "file:") {
		name = e.filePath(name)
	}
	dir := filepath.Dir(from.file)
	switch {
	case !e.v4:
		if file, ok := e.finder.BaseStyles(dir, name); ok {
			return file, []byte(tailwind.Preflight())
		}
		if from.loader == node {
			return e.finder.RequireOlder(dir, name)
		}
		return e.finder.Find(dir, name)
	case from.loader != node:
		return e.finder.Find4(dir, name, isImport)
	case isImport:
		return e.finder.Import(dir, name)
	}
	return e.finder.Require(dir, name)
}

func (e *engine) notFound(from *module, name string) {
	msg := "Cannot find module '" + name + "'"
	if !jsmodule.IsLocal(name) {
		msg += ": it is not installed, and not one that go4windjs has itself"
		e.missing = true
	}
	err := e.newError(msg)
	_ = err.Set("code", "MODULE_NOT_FOUND")
	panic(err)
}

// load runs a file, or reads it when it is JSON.
func (e *engine) load(file string, src []byte, by loader) *module {
	m := &module{
		file: file, name: jsmodule.RelPath(file), object: e.vm.NewObject(), loader: by,
		saysES: e.v4 && jsmodule.SaysES(src), uses: map[string]string{},
	}
	modules := e.modules
	if by == node {
		modules = e.natives
	}
	set(m.object, "exports", e.vm.NewObject())
	set(m.object, "filename", filepath.ToSlash(file))
	set(m.object, "id", filepath.ToSlash(file))
	set(m.object, "loaded", false)
	modules[file] = m
	defer func() {
		if !m.loaded {
			delete(modules, file)
		}
	}()
	if strings.EqualFold(filepath.Ext(file), ".json") {
		set(m.object, "exports", e.parseJSON(m, src))
	} else {
		id := len(e.files)
		e.files = append(e.files, m)
		f, _ := goja.AssertFunction(e.compile(m, strconv.Itoa(id), jsmodule.Text(src)))
		dir := filepath.ToSlash(filepath.Dir(file))
		require, own := goja.Value(e.requireFunc(m)), goja.Undefined()
		if e.v4 && m.compiled {
			// What esbuild makes of an import statement, and require() in the file
			if by != node {
				own = require
			}
			require = e.function("import", func(c goja.FunctionCall) goja.Value { return e.require4(m, c.Argument(0).String(), true) })
		}
		all := e.function("", func(c goja.FunctionCall) goja.Value { return e.all(m, c.Argument(0), c.Argument(2)) })
		_, err := f(m.exports(), m.exports(), require, m.object, e.vm.ToValue(filepath.ToSlash(file)), e.vm.ToValue(dir), e.importMeta(m), all, own)
		if err != nil {
			if by == node && e.v4 {
				e.failed[file] = err // see byNode
			}
			panic(err)
		}
		e.sortExports(m)
	}
	m.loaded = true
	set(m.object, "loaded", true)
	return m
}

func (e *engine) parseJSON(m *module, src []byte) goja.Value {
	parse, _ := goja.AssertFunction(e.vm.Get("JSON").ToObject(e.vm).Get("parse"))
	v, err := parse(goja.Undefined(), e.vm.ToValue(strings.TrimPrefix(string(src), "\ufeff")))
	if err != nil {
		// The core's error for it says where.
		if _, err := tailwind.ReadConfigFile(m.name, func(string) ([]byte, error) { return src, nil }); err != nil {
			e.throw("%v", err)
		}
		panic(err)
	}
	return v
}

// ---- compiling ----

const (
	wrapper = "(function (exports, require, module, __filename, __dirname) {"
	// wrapperES is for a file that was an ES module. It may declare names of the
	// wrapper itself, most often __filename and __dirname, so it gets a block.
	wrapperES = `(function (exports, require, module, __filename, __dirname, __importMeta, __all, __require) {"use strict";{`
)

// looksES reports whether jiti takes a file for an ES module by its text.
func looksES(src string) bool { return jsmodule.HasModuleSyntax([]byte(src)) }

// hasPower finds the operator **, which goja works out with Go's math.Pow. esbuild
// makes Math.pow of it, which is ours (see setGlobals). A comment can begin with /**.
func hasPower(src string) bool {
	for at := 1; at < len(src); at++ {
		i := strings.Index(src[at:], "**")
		if i < 0 {
			break
		}
		at += i
		if !strings.Contains("/*", src[at-1:at]) && at+2 < len(src) && !strings.Contains("/*", src[at+2:at+3]) {
			return true
		}
	}
	return false
}

// compile returns the function that runs a file.
func (e *engine) compile(m *module, id, src string) goja.Value {
	src = strings.TrimPrefix(src, "\ufeff")
	if strings.HasPrefix(src, "#!") {
		src = "//" + src
	}
	switch ext := filepath.Ext(m.file); {
	case m.loader == node && e.v4:
		if m.compiled = e.isNodeES(m.file, src); !m.compiled && isTypeScript(m.file) && looksES(withoutTypes(src)) {
			e.throw("Cannot use import statement outside a module")
		}
	case m.loader == node:
		if ext == ".mjs" || ext == ".js" && e.packageType(m.file) == "module" {
			err := e.newError("require() of ES Module " + m.name + " not supported.")
			set(err, "code", "ERR_REQUIRE_ESM")
			panic(err)
		}
	case e.v4:
		m.compiled = ext != ".cjs" && (ext != ".js" || looksES(src) || e.packageType(m.file) == "module")
	default:
		m.compiled = e.hasTypes(m) || m.hasStatements(src)
	}
	if !m.compiled && !e.hasTypes(m) {
		if !hasPower(src) {
			start := e.wrapperFor(m)
			m.shift = len(start)
			program, err := goja.Parse(id, start+src+"\n})", parser.WithDisableSourceMaps)
			if err == nil {
				if v, err := e.runAST(program); err == nil {
					return v
				}
			} else if at := m.syntaxError(err); at != nil && strings.HasSuffix(at.Msg, "nesting depth exceeded") {
				panic(at) // esbuild would run out of stack, as below
			}
			m.shift = 0
		}
		// Syntax that goja does not have, or an ES module by the name .cjs.
		m.compiled = m.hasStatements(src)
		if m.compiled && m.loader == node {
			e.throw("Cannot use import statement outside a module")
		}
	}
	return e.compileES(m, id, src)
}

// hasStatements reports whether a file has import or export statements.
func (m *module) hasStatements(src string) bool {
	if !looksES(src) {
		return false
	}
	f, err := jsread.Parse(m.name, src)
	return err != nil || f.Modules // and it's not only a comment that looks like one
}

// hasTypes reports whether a file is compiled as TypeScript. The versions of Node that
// Tailwind 3 is compared with take every file that is no .mjs or .json for JavaScript.
func (e *engine) hasTypes(m *module) bool { return isTypeScript(m.file) && (e.v4 || m.loader != node) }

func isTypeScript(file string) bool {
	return slices.Contains([]string{".ts", ".mts", ".cts"}, filepath.Ext(file))
}

func (e *engine) runAST(program *ast.Program) (goja.Value, error) {
	prog, err := goja.CompileAST(program, false)
	if err != nil {
		return nil, err
	}
	return e.vm.RunProgram(prog)
}

// wrapperFor is the wrapper of a file that is CommonJS. Tailwind 3's loader compiles it when
// Node can't run it, and then writes "use strict".
func (e *engine) wrapperFor(m *module) string {
	if m.loader == node || e.v4 {
		return wrapper
	}
	return wrapper + `"use strict";`
}

func (e *engine) compileES(m *module, id, src string) goja.Value {
	// esbuild has no limit for brackets in each other. Go ends the process when they
	// take all of the stack, and nothing can recover from that.
	if err := jsread.TooDeep(m.name, src); err != nil {
		panic(err)
	}
	banner, footer, loader := e.wrapperFor(m), "})", api.LoaderJS
	define := map[string]string{"import.meta": "__importMeta"}
	if m.compiled {
		banner, footer = wrapperES, "}})"
		if e.v4 {
			define["require"] = "__require"
		}
	}
	if m.compiled && m.loader == node {
		if !looksES(src) {
			src += "\nexport {}" // esbuild takes it for CommonJS otherwise
		}
		for _, name := range []string{"module", "exports", "__filename", "__dirname"} {
			define[name] = "__no_" + name // an ES module does not have it
		}
	}
	tsconfig := `{}`
	// The loader of Tailwind 3 has two compilers. Sucrase, which leaves out types in each file, does
	// not know import.meta
	bySucrase := !e.v4 && m.loader != node && m.compiled && !strings.Contains(src, "import.meta")
	if e.hasTypes(m) || bySucrase {
		loader = api.LoaderTS
	}
	text, places := src, marks{}
	switch {
	case m.loader == node:
		tsconfig = onlyTypes
	case bySucrase:
		text, places = m.mark(src)
	case loader == api.LoaderTS:
		text = m.forBabel(src, e.v4)
	}
	r := api.Transform(text, api.TransformOptions{
		Loader:         loader,
		Format:         api.FormatCommonJS,
		Target:         api.ES2022,
		Sourcemap:      api.SourceMapExternal,
		SourcesContent: api.SourcesContentExclude,
		Sourcefile:     id,
		Banner:         banner,
		Footer:         footer,
		Define:         define,
		Supported:      map[string]bool{"async-generator": false, "dynamic-import": false, "exponent-operator": false},
		TsconfigRaw:    tsconfig,
		LogLevel:       api.LogLevelSilent,
	})
	if len(r.Errors) > 0 {
		err := &jsread.Error{File: m.name, Line: 1, Col: 1, Msg: r.Errors[0].Text}
		if strings.HasPrefix(err.Msg, "Top-level await") {
			err.Msg = "await outside of a function can't be used"
			if !e.v4 {
				err.Msg += ", as in Tailwind's own loader"
			}
		}
		if l := r.Errors[0].Location; l != nil {
			err.Line, err.Col = l.Line, l.Column+1
		}
		panic(err)
	}
	code := places.put(string(r.Code))
	if m.compiled && !strings.Contains(src, "__toESM") { // a bundle has the same functions itself
		code = moduleFuncs.Replace(code)
		if bySucrase {
			code = strings.Replace(code, "target = mod != null ?", `target = typeof mod == "string" ? { ...mod } : mod != null ?`, 1)
			if defaultFrom.MatchString(src) {
				code = passOnDefaults(code, src)
			}
			if strings.Count(src, "export") > 1 {
				m.order = exportOrder(src)
			}
		}
		if m.loader == node {
			code = strings.Replace(code, `__copyProps(__defProp({}, "__esModule", { value: true }), mod)`, "__copyProps({}, mod)", 1) // see all
			code = lateDefault(strings.Replace(code, tooEarly, "all[name]", 1), src)
			m.imports, m.own = importedNames(e.links[m.file].Body), ownExports(code)
			if strings.Count(code, "\n__reExport(") > 1 { // of export * from
				m.order = exportOrder(src)
			}
		}
	}
	m.sourceMap = r.Map
	program, err := goja.Parse(id, code, parser.WithDisableSourceMaps)
	if err == nil {
		var v goja.Value
		if v, err = e.runAST(program); err == nil {
			return v
		}
	}
	if at := m.syntaxError(err); at != nil {
		panic(at)
	}
	fail("%s: %v", m.name, err)
	return nil
}

// syntaxError is the engine's error for the syntax of the file, or nil for one that
// does not say where it is.
func (m *module) syntaxError(err error) *jsread.Error {
	var syntax *goja.CompilerSyntaxError
	if !errors.As(err, &syntax) || syntax.File == nil {
		return nil
	}
	at := m.place(syntax.File.Position(syntax.Offset))
	if at != nil {
		at.Msg = "SyntaxError: " + syntax.Message
	}
	return at
}

// ---- the order of exports ----

// A config can depend on the order in which a module has its exports, when it
// lists them: import * as screens from './screens'. In Tailwind's loader that is
// the order of its export statements, with what stands for the whole module as
// default at the end. esbuild sorts them by name, after default.

// moduleFuncs changes the functions that esbuild adds to a file for this. It
// also makes an export undefined that files which import each other read too
// early, where esbuild has an exception. And export * from a module that is a
// text passes on its characters.
var moduleFuncs = strings.NewReplacer(
	"=> (target = mod != null ?", "=> __all(mod, target = mod != null ?",
	"{ value: mod, enumerable: true }", "{ value: mod, enumerable: true, configurable: true }",
	"{ get: all[name], enumerable: true }", "{ get: "+tooEarly+", enumerable: true, configurable: true }",
	"{ get: () => from[key], enumerable:", "{ get: () => from[key], configurable: true, enumerable:",
	"(target, mod, secondTarget) => (", `(target, mod, secondTarget) => (mod = typeof mod == "string" ? { ...mod } : mod, `,
)

// tooEarly makes an export undefined that is read before the file has run. Node stops there.
const tooEarly = "((get) => () => { try { return get() } catch {} })(all[name])"

// lateDefault does the same for the default export, for which esbuild has a variable that is
// undefined at first.
func lateDefault(code, src string) string {
	_, name, _ := strings.Cut(code, "\n  default: () => ")
	name, _, _ = strings.Cut(name, "\n")
	name = strings.TrimSuffix(name, ",")
	if name == "" || strings.Contains(src, name) { // it is a variable of the file
		return code
	}
	return strings.Replace(code, "\nvar "+name+" = ", "\nlet "+name+" = ", 1)
}

// defaultFrom matches `export { default as name } from`.
var defaultFrom = regexp.MustCompile(`\bexport\s*\{[^{}]*\bdefault\b[^{}]*\}\s*from\b`)

// passOnDefaults makes such exports in the compiled code of a file what they are with
// Tailwind's loader. That forgets that all of a CommonJS module is its default export.
func passOnDefaults(code, src string) string {
	names := map[string]bool{}
	for _, m := range moduleStatement.FindAllStringSubmatch(statements(src), -1) {
		if m[moduleStatement.SubexpIndex("from")] == "" {
			continue
		}
		for _, item := range strings.Split(m[moduleStatement.SubexpIndex("list")], ",") {
			if words := strings.Fields(item); len(words) > 0 && words[0] == "default" {
				names[strings.Trim(words[len(words)-1], `"`)] = true
			}
		}
	}
	return exportGetters.ReplaceAllStringFunc(code, func(list string) string {
		return defaultGetter.ReplaceAllStringFunc(list, func(getter string) string {
			m := defaultGetter.FindStringSubmatch(getter)
			if !names[m[2]] {
				return getter
			}
			return m[1] + strings.ReplaceAll("() => @.__esModule ? @.default : @.default.default", "@", m[3])
		})
	})
}

var defaultGetter = regexp.MustCompile(`(?m)^(  "?(.+?)"?: )\(\) => (import_\w+)\.default\b`)

// all is what `import * as` gives in the file from of a module with these
// exports. esbuild has made object for it, for which it needs the name __esModule. In Node no
// ES module has that, except for a require() of one that has a default.
func (e *engine) all(from *module, exports, object goja.Value) goja.Value {
	o, ok := exports.(*goja.Object)
	isES := ok && isTrue(o.Get("__esModule"))
	switch {
	case from.loader == node:
		return e.namespace(exports)
	case e.v4 && isES:
		return exports
	case isES:
		if d := o.Get("default"); (d == nil || goja.IsUndefined(d)) && e.isCommonJS(o) {
			e.older = true
			if e.newer {
				e.addDefault(o, object.(*goja.Object))
			}
		}
	case !e.v4:
		keys := []string{"default"}
		if ok && slices.Contains(o.Keys(), "default") {
			keys = o.Keys() // it stays in its place
		}
		e.toEnd(object.(*goja.Object), keys...)
	}
	return object
}

// isCommonJS reports whether exports are those of a file that is not an ES module.
func (e *engine) isCommonJS(exports *goja.Object) bool {
	for _, m := range e.modules {
		if m.exports() == goja.Value(exports) {
			return !m.compiled
		}
	}
	return false
}

// addDefault makes exports the default export of object, which esbuild has made of them, for
// as long as they have none.
func (e *engine) addDefault(exports, object *goja.Object) {
	get := e.function("get", func(goja.FunctionCall) goja.Value {
		if d := exports.Get("default"); d != nil && !goja.IsUndefined(d) {
			return d
		}
		return exports
	})
	_ = object.DefineAccessorProperty("default", get, nil, goja.FLAG_TRUE, goja.FLAG_FALSE)
}

// sort puts the properties of o in the order of their names.
func (e *engine) sort(o *goja.Object) {
	keys := o.Keys()
	slices.Sort(keys)
	e.toEnd(o, keys...)
}

// toEnd moves properties of o to its end, in the order of keys.
func (e *engine) toEnd(o *goja.Object, keys ...string) {
	object := e.vm.Get("Object").(*goja.Object)
	describe, _ := goja.AssertFunction(object.Get("getOwnPropertyDescriptor"))
	define, _ := goja.AssertFunction(object.Get("defineProperty"))
	for _, k := range keys {
		key := e.vm.ToValue(k)
		if p := e.call(describe, o, key); !goja.IsUndefined(p) && o.Delete(k) == nil {
			e.call(define, o, key, p)
		}
	}
}

// sortExports puts the exports of a module that has run in the order m.order.
func (e *engine) sortExports(m *module) {
	o, ok := m.exports().(*goja.Object)
	if ok && m.loader == node && m.compiled {
		if m.order != nil {
			e.dropConflicts(m)
		}
		e.sort(o) // Node has them in this order
		e.tagModule(o)
		return
	}
	if !ok || m.order == nil {
		return
	}
	var keys []string
	add := func(k string) {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	for _, k := range m.order {
		from, all := strings.CutPrefix(k, "* ")
		if !all {
			add(k)
			continue
		}
		if other, ok := e.require(m, from).(*goja.Object); ok {
			for _, k := range other.Keys() {
				if k != "default" {
					add(k)
				}
			}
		}
	}
	for _, k := range o.Keys() {
		add(k)
	}
	e.toEnd(o, keys...)
}

// exportOrder lists the names that an ES module exports in the order of its
// statements, with "* file" for all those of another module. What it exports
// from another module counts from where it first imports that.
func exportOrder(src string) (names []string) {
	code := statements(src)
	type place struct{ names, modules, all []string }
	var places []*place
	files := map[string]*place{}
	for _, at := range moduleStatement.FindAllStringSubmatchIndex(code, -1) {
		group := func(name string) string {
			if i := 2 * moduleStatement.SubexpIndex(name); at[i] >= 0 {
				return code[at[i]:at[i+1]]
			}
			return ""
		}
		file := group("import") + group("star") + group("from")
		p := files[file]
		if p == nil || file == "" {
			p = &place{}
			places, files[file] = append(places, p), p
		}
		switch {
		case group("import") != "":
		case group("as") != "":
			p.modules = append(p.modules, group("as"))
		case group("star") != "":
			p.all = []string{"* " + file}
		case group("list") != "":
			for _, item := range strings.Split(group("list"), ",") {
				if words := strings.Fields(item); len(words) > 0 {
					p.names = append(p.names, strings.Trim(words[len(words)-1], `"`))
				}
			}
		case group("pattern") != "":
			for _, name := range bound.FindAllString(balanced(code[at[1]-1:]), -1) {
				if !strings.HasSuffix(name, ":") {
					p.names = append(p.names, name)
				}
			}
		default:
			p.names = append(p.names, group("default")+group("name"))
		}
	}
	for _, p := range places {
		names = slices.Concat(names, p.names, p.modules, p.all)
	}
	return names
}

// statements is the code of an ES module with each statement on a line of its own. An
// import that nothing uses is in it too, if esbuild can tell that it is no type.
func statements(src string) string {
	options := api.TransformOptions{Loader: api.LoaderTS, Target: api.ES2022, TsconfigRaw: onlyTypes, LogLevel: api.LogLevelSilent}
	r := api.Transform(src, options)
	if len(r.Errors) > 0 {
		options.TsconfigRaw = `{}`
		r = api.Transform(src, options)
	}
	return string(r.Code)
}

var (
	moduleStatement = regexp.MustCompile(`(?m)^(?:` +
		`import (?:[^"]* from )?"(?P<import>[^"]*)"` +
		`|export \* (?:as (?P<as>\S+) )?from "(?P<star>[^"]*)"` +
		`|export \{(?P<list>[^}]*)\}(?: from "(?P<from>[^"]*)")?` +
		`|export (?P<default>default)` +
		`|export (?:async )?(?:function\*?|class|const|let|var) (?:(?P<name>[^\s({\[=;]+)|(?P<pattern>[{\[])))`)
	// bound matches the names in a pattern such as { a, b: c }, and with a
	// colon those of properties.
	bound = regexp.MustCompile(`[\pL_$][\pL\pN_$]*:?`)
)

// balanced is the part of s up to the bracket that closes the first one.
func balanced(s string) string {
	depth := 0
	for i := range len(s) {
		switch s[i] {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			if depth--; depth == 0 {
				return s[:i]
			}
		}
	}
	return s
}

// packageType is the "type" in the package.json next to or above a file.
func (e *engine) packageType(file string) string {
	for dir := filepath.Dir(file); ; dir = filepath.Dir(dir) {
		if b, err := e.finder.Read(filepath.Join(dir, "package.json")); err == nil {
			var p struct{ Type any }
			_ = json.Unmarshal(b, &p)
			s, _ := p.Type.(string)
			return s
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}

// ---- what modules get ----

// requireFunc is the function require of a file.
func (e *engine) requireFunc(m *module) goja.Value {
	name := func(c goja.FunctionCall) string {
		s, ok := c.Argument(0).(goja.String)
		if !ok {
			err := e.vm.NewTypeError("The \"id\" argument must be of type string. Received %s", c.Argument(0))
			set(err, "code", "ERR_INVALID_ARG_TYPE")
			panic(err)
		}
		return s.String()
	}
	f := e.function("require", func(c goja.FunctionCall) goja.Value { return e.require(m, name(c)) })
	set(f, "resolve", e.function("resolve", func(c goja.FunctionCall) goja.Value {
		id, from := name(c), []module{*m}
		if o, ok := c.Argument(1).(*goja.Object); ok && !isNullish(o.Get("paths")) {
			from = nil
			e.list(o.Get("paths"), func(dir goja.Value) any {
				abs, err := filepath.Abs(dir.String())
				if err != nil {
					e.throw("%v", err)
				}
				from = append(from, module{file: filepath.Join(abs, "file"), loader: m.loader})
				return nil
			})
		}
		for _, m := range from {
			if file, src := e.find(&m, id, false); src != nil {
				return e.vm.ToValue(filepath.ToSlash(file))
			}
		}
		if e.builtin(m, id) == nil {
			e.notFound(m, id)
		}
		return e.vm.ToValue(id)
	}))
	set(f, "cache", e.vm.NewObject())
	set(f, "extensions", e.vm.NewObject()) // packages register loaders in it
	return f
}

// importMeta is import.meta.
func (e *engine) importMeta(m *module) goja.Value {
	if !m.compiled {
		return goja.Undefined()
	}
	o := e.vm.NewObject()
	set(o, "url", jsmodule.FileURL(m.file))
	set(o, "filename", filepath.ToSlash(m.file))
	set(o, "dirname", filepath.ToSlash(filepath.Dir(m.file)))
	set(o, "env", e.process().Get("env"))
	set(o, "resolve", e.function("resolve", func(c goja.FunctionCall) goja.Value {
		file, src := e.find(m, c.Argument(0).String(), true)
		if src == nil {
			e.notFound(m, c.Argument(0).String())
		}
		return e.vm.ToValue(jsmodule.FileURL(file))
	}))
	return o
}

// interop is what jiti makes of the exports of a module: its default export,
// to which it adds the other exports, or all of them when there is none.
func (e *engine) interop(exports goja.Value) goja.Value {
	o, ok := exports.(*goja.Object)
	if !ok || isFunction(o) {
		return exports
	}
	def := o.Get("default")
	if isNullish(def) {
		return exports
	}
	d, ok := def.(*goja.Object)
	if !ok {
		return def
	}
	if d == o { // JSON, or an object that already is its own default
		return def
	}
	for _, k := range append([]string{"default"}, o.Keys()...) { // the others can be made of it
		if d.Get(k) != nil {
			continue
		}
		get := e.function("get", func(goja.FunctionCall) goja.Value { return o.Get(k) })
		listed := flag(k != "default" && (isFunction(d) || !e.exportHolds(o, k, d)))
		_ = d.DefineAccessorProperty(k, get, nil, listed, listed) // not for a frozen object
	}
	return def
}

// exportHolds reports whether an export has the object def in it, without running accessors
// that are in it. Such an export is not listed, as in `export const colors = {...}; export
// default colors`: such colors would be in themselves, and stop Tailwind. Later versions of
// Node load most of these files without jiti.
func (e *engine) exportHolds(exports *goja.Object, name string, def *goja.Object) bool {
	if e.holds == nil {
		f, err := e.vm.RunString(`(exports, name, object) => {
			const seen = new Set()
			const isIn = (value) => {
				if (value === object) return true
				if (!value || !['object', 'function'].includes(typeof value) || seen.has(value)) return false
				seen.add(value)
				return Object.values(Object.getOwnPropertyDescriptors(value)).some((p) => p.enumerable && isIn(p.value))
			}
			return isIn(exports[name])
		}`)
		if err != nil {
			panic(err)
		}
		e.holds, _ = goja.AssertFunction(f)
	}
	yes, err := e.holds(goja.Undefined(), exports, e.vm.ToValue(name), def)
	return err == nil && yes.ToBoolean()
}

// defaultExport is `config.default ?? config`.
func (e *engine) defaultExport(v goja.Value) goja.Value {
	if o, ok := v.(*goja.Object); ok {
		if d := o.Get("default"); !isNullish(d) {
			return d
		}
	}
	return v
}

// filePath is fileURLToPath.
func (e *engine) filePath(s string) string {
	p, ok := jsmodule.FilePath(s)
	if !ok {
		panic(e.vm.NewTypeError("The URL must be of scheme file"))
	}
	return p
}

// ---- built-in modules ----

// builtin returns a module that is not a file, or nil.
func (e *engine) builtin(from *module, name string) *builtin {
	name = strings.TrimPrefix(name, "node:")
	version := "3"
	if e.v4 {
		version = "4"
	}
	if from != nil && e.finder.HasOtherTailwind(from.file, name, version) {
		return nil
	}
	if e.replaceable(from, name) {
		if _, src := e.find(from, name, from.compiled); src != nil {
			return nil
		}
	}
	if b, ok := e.builtins[name]; ok {
		return b
	}
	v := e.newBuiltin(name)
	if v == nil {
		return nil
	}
	b := &builtin{v}
	e.builtins[name] = b
	return b
}

// replaceable reports whether a built-in module only stands in for a package
// that is not installed. Tailwind's own modules are always the built-in ones,
// because those are of the version that go4wind is.
func (e *engine) replaceable(from *module, name string) bool {
	daisyui := name == "daisyui" || strings.HasPrefix(name, "daisyui/")
	if e.ownPlugins && (daisyui || strings.HasPrefix(name, "@tailwindcss/")) {
		port := tailwind.FindPort(name)
		if daisyui {
			port = tailwind.FindPort("daisyui")
		}
		if port != nil {
			_, other := port.Other(e.finder.Read, filepath.Dir(from.file))
			return other
		}
	}
	plugins := tailwind.PluginNames
	if e.v4 {
		plugins = tailwind4.PluginNames
	}
	return name == "postcss" || name == "mini-svg-data-uri" || slices.Contains(plugins(), name) ||
		!e.v4 && (daisyui || jsmodule.IsPostCSSPlugin(name) && !strings.HasPrefix(name, "tailwindcss"))
}

func (e *engine) newBuiltin(name string) goja.Value {
	if v := e.nodeModule(name); v != nil {
		return v
	}
	if e.v4 {
		return e.builtin4(name)
	}
	switch strings.TrimSuffix(name, ".js") {
	case "tailwindcss/plugin":
		return e.pluginModule()
	case "tailwindcss/lib/public/create-plugin", "tailwindcss/lib/util/createPlugin":
		o := e.vm.NewObject()
		set(o, "default", e.pluginModule())
		e.markES(o)
		return o
	case "tailwindcss/resolveConfig":
		return e.function("resolveConfig", func(c goja.FunctionCall) goja.Value {
			o, ok := c.Argument(0).(*goja.Object)
			if !ok {
				e.throw("resolveConfig() needs a config")
			}
			return e.resolved(o)
		})
	case "mini-svg-data-uri":
		return e.svgModule()
	case "postcss":
		return e.newPostCSS()
	}
	if v, ok := tailwind.JSModule(name); ok {
		exports := e.toJS(v)
		if o, ok := v.(*tailwind.Obj); ok && o.Has("default") {
			e.markES(exports.(*goja.Object))
			if strings.TrimSuffix(name, ".js") == flattenColors {
				f, _ := o.Get("default")
				set(exports.(*goja.Object), "default", e.flattenColors(f.(tailwind.JSFunc)))
			}
		}
		return exports
	}
	if slices.Contains(tailwind.PluginNames(), name) {
		return e.goPlugin(name, func(options *tailwind.Obj) (*tailwind.PluginDef, error) { return tailwind.NewPlugin(name, options) })
	}
	if jsmodule.IsPostCSSPlugin(name) {
		return e.postcssPlugin(name)
	}
	return nil
}

const flattenColors = "tailwindcss/lib/util/flattenColorPalette"

// flattenColors is that helper of Tailwind, whose result has the functions that it gets.
func (e *engine) flattenColors(flatten tailwind.JSFunc) goja.Value {
	return e.function("default", func(c goja.FunctionCall) goja.Value {
		colors := flatten(e.argument(c.Argument(0)))
		defer func(was bool) { e.giving4 = was }(e.giving4)
		e.giving4 = true
		return e.toJS(colors)
	})
}

// markES marks exports as those of an ES module, as compilers do.
func (e *engine) markES(o *goja.Object) {
	_ = o.DefineDataProperty("__esModule", e.vm.ToValue(true), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_FALSE)
}
