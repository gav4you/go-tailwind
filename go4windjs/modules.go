package go4windjs

// Loading files the way Tailwind does. Its loader, jiti, leaves files that are
// CommonJS to Node and compiles the others (TypeScript and ES modules) to
// CommonJS; esbuild does that here. For Tailwind 4 see modules4.go.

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
	file   string // its absolute path
	name   string // the path for errors
	object *goja.Object
	// compiled is set when esbuild compiled the file: what it imports, and
	// what it exports, then goes through interop.
	compiled   bool
	saysES     bool                // see jsmodule.SaysES
	loader     loader              // node: then compiled says that it is an ES module
	forRequire *goja.Object        // what require() gives for an ES module in Node
	imports    map[string][]string // the names that such a module imports, by module
	loaded     bool
	order      []string // of its exports, when that matters (exportOrder)
	own        []string // of its exports in Node, those that are not from another module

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
		if from.compiled {
			return e.interop(b.exports)
		}
		return b.exports
	}
	file, src := e.find(from, name, false)
	if src == nil {
		e.notFound(from, name)
	}
	m, ok := e.modules[file]
	if !ok {
		m = e.load(file, src, jiti)
	}
	if from.compiled && strings.EqualFold(filepath.Ext(file), ".json") {
		e.jsonDefault(m)
	} else if from.compiled || m.compiled {
		return e.interop(m.exports())
	}
	return m.exports()
}

// jsonDefault makes what a JSON file has its own default export.
func (e *engine) jsonDefault(m *module) {
	if o, ok := m.exports().(*goja.Object); ok {
		_ = o.DefineDataProperty("default", o, goja.FLAG_NOT_SET, goja.FLAG_NOT_SET, goja.FLAG_NOT_SET)
	}
}

func (e *engine) find(from *module, name string, isImport bool) (file string, src []byte) {
	if strings.HasPrefix(name, "file:") {
		name = e.filePath(name)
	}
	dir := filepath.Dir(from.file)
	switch {
	case !e.v4:
		if file, ok := e.readFile.BaseStyles(dir, name); ok {
			return file, []byte(tailwind.Preflight())
		}
		return e.readFile.Find(dir, name)
	case from.loader != node:
		return e.readFile.Find4(dir, name, isImport)
	case isImport:
		return e.readFile.Import(dir, name)
	}
	return e.readFile.Require(dir, name)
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
	m := &module{file: file, name: jsmodule.RelPath(file), object: e.vm.NewObject(), loader: by, saysES: e.v4 && jsmodule.SaysES(src)}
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

// esModule is what jiti takes for the syntax of an ES module.
var esModule = regexp.MustCompile(`(?m)([\s;]|^)(import[\s\w*,{}]*from|import\s*["'*{]|export\b\s*(?:[*{]|default|class|type|function|const|var|let|async function)|import\.meta\b)`)

// power finds the operator **, which goja works out with Go's math.Pow. esbuild
// makes Math.pow of it, which is ours (see setGlobals).
var power = regexp.MustCompile(`[^/*]\*\*[^/*]`)

// compile returns the function that runs a file.
func (e *engine) compile(m *module, id, src string) goja.Value {
	src = strings.TrimPrefix(src, "\ufeff")
	if strings.HasPrefix(src, "#!") {
		src = "//" + src
	}
	if m.loader == node {
		m.compiled = e.isNodeES(m, src)
	} else {
		ext := filepath.Ext(m.file)
		m.compiled = ext != ".cjs" && (ext != ".js" || esModule.MatchString(src) || e.packageType(m.file) == "module")
	}
	if !m.compiled && !isTypeScript(m.file) && !power.MatchString(src) {
		m.shift = len(wrapper)
		program, err := goja.Parse(id, wrapper+src+"\n})", parser.WithDisableSourceMaps)
		if err == nil {
			if v, err := e.runAST(program); err == nil {
				return v
			}
		} else if at := m.syntaxError(err); at != nil && strings.HasSuffix(at.Msg, "nesting depth exceeded") {
			panic(at) // esbuild would run out of stack, as below
		}
		m.shift = 0
		// Syntax that goja does not have, or an ES module by the name .cjs.
		m.compiled = esModule.MatchString(src)
		if m.compiled && m.loader == node {
			e.throw("Cannot use import statement outside a module")
		}
	}
	return e.compileES(m, id, src)
}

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

func (e *engine) compileES(m *module, id, src string) goja.Value {
	// esbuild has no limit for brackets in each other. Go ends the process when they
	// take all of the stack, and nothing can recover from that.
	if err := jsread.TooDeep(m.name, src); err != nil {
		panic(err)
	}
	banner, footer, loader := wrapper, "})", api.LoaderJS
	define := map[string]string{"import.meta": "__importMeta"}
	if m.compiled {
		banner, footer = wrapperES, "}})"
		if e.v4 {
			define["require"] = "__require"
		}
	}
	if m.compiled && m.loader == node {
		if !esModule.MatchString(src) {
			src += "\nexport {}" // esbuild takes it for CommonJS otherwise
		}
		for _, name := range []string{"module", "exports", "__filename", "__dirname"} {
			define[name] = "__no_" + name // an ES module does not have it
		}
	}
	tsconfig := `{}`
	if isTypeScript(m.file) || m.compiled && m.loader != node {
		loader = api.LoaderTS
	}
	if m.loader == node {
		tsconfig = onlyTypes
	}
	r := api.Transform(src, api.TransformOptions{
		Loader:         loader,
		Format:         api.FormatCommonJS,
		Target:         api.ES2022,
		Sourcemap:      api.SourceMapExternal,
		SourcesContent: api.SourcesContentExclude,
		Sourcefile:     id,
		Banner:         banner,
		Footer:         footer,
		Define:         define,
		Supported:      map[string]bool{"dynamic-import": false, "exponent-operator": false},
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
	code := string(r.Code)
	if m.compiled && !strings.Contains(src, "__toESM") { // a bundle has the same functions itself
		code = moduleFuncs.Replace(code)
		if !e.v4 && strings.Count(src, "export") > 1 && !strings.Contains(src, "import.meta") {
			m.order = exportOrder(src)
		}
		if m.loader == node {
			code = strings.Replace(code, `__copyProps(__defProp({}, "__esModule", { value: true }), mod)`, "__copyProps({}, mod)", 1) // see all
			m.imports, m.own = importedNames(src), ownExports(code)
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
	"{ get: all[name], enumerable: true }", "{ get: ((get) => () => { try { return get() } catch {} })(all[name]), enumerable: true, configurable: true }",
	"{ get: () => from[key], enumerable:", "{ get: () => from[key], configurable: true, enumerable:",
	"(target, mod, secondTarget) => (", `(target, mod, secondTarget) => (mod = typeof mod == "string" ? { ...mod } : mod, `,
)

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
	case !e.v4 && !isES:
		e.toEnd(object.(*goja.Object), "default")
	}
	return object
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
	r := api.Transform(src, api.TransformOptions{Loader: api.LoaderTS, Target: api.ES2022, TsconfigRaw: `{}`, LogLevel: api.LogLevelSilent})
	code := string(r.Code) // each statement on a line of its own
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
		if b, err := e.readFile(filepath.Join(dir, "package.json")); err == nil {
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
	for _, k := range append(o.Keys(), "default") {
		if d.Get(k) != nil {
			continue
		}
		get := e.function("get", func(goja.FunctionCall) goja.Value { return o.Get(k) })
		listed := flag(k != "default")
		_ = d.DefineAccessorProperty(k, get, nil, listed, listed) // not for a frozen object
	}
	return def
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
	if from != nil && e.readFile.HasOtherTailwind(from.file, name, version) {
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
		if name == "daisyui" || !daisyui {
			return false
		}
		_, ok := tailwind.FindPort("daisyui").Other(e.readFile, filepath.Dir(from.file))
		return ok // the themes in it can be others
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

// markES marks exports as those of an ES module, as compilers do.
func (e *engine) markES(o *goja.Object) {
	_ = o.DefineDataProperty("__esModule", e.vm.ToValue(true), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_FALSE)
}
