package gotwjs

// Loading files the way Tailwind does. Its loader, jiti, leaves files that are
// CommonJS to Node and compiles the others (TypeScript and ES modules) to
// CommonJS; esbuild does that here.

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/dop251/goja"
	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"
	"github.com/evanw/esbuild/pkg/api"

	"github.com/gav4you/go-tailwind/internal/jsmodule"
	"github.com/gav4you/go-tailwind/internal/jsread"
	"github.com/gav4you/go-tailwind/tailwind"
)

// module is a file that was imported.
type module struct {
	file   string // its absolute path
	name   string // the path for errors
	object *goja.Object
	// compiled is set when esbuild compiled the file: what it imports, and
	// what it exports, then goes through interop.
	compiled bool
	loaded   bool
	shift    int // columns before the text of the file on its first line
}

func (m *module) exports() goja.Value { return m.object.Get("exports") }

// builtin is a module that is not a file.
type builtin struct {
	exports goja.Value
}

// require is what require(name), or an import of name, gives in the file from.
func (e *engine) require(from *module, name string) goja.Value {
	if b := e.builtin(from, name); b != nil {
		if from.compiled {
			return e.interop(b.exports)
		}
		return b.exports
	}
	file, src := e.find(from, name)
	if src == nil {
		e.notFound(from, name)
	}
	m, ok := e.modules[file]
	if !ok {
		m = e.load(from, file, src)
	}
	if from.compiled && strings.EqualFold(filepath.Ext(file), ".json") {
		if o, ok := m.exports().(*goja.Object); ok {
			_ = o.DefineDataProperty("default", o, goja.FLAG_NOT_SET, goja.FLAG_NOT_SET, goja.FLAG_NOT_SET)
		}
	} else if from.compiled || m.compiled {
		return e.interop(m.exports())
	}
	return m.exports()
}

func (e *engine) find(from *module, name string) (file string, src []byte) {
	if strings.HasPrefix(name, "file:") {
		name = e.filePath(name)
	}
	return e.readFile.Find(filepath.Dir(from.file), name)
}

func (e *engine) notFound(from *module, name string) {
	msg := "Cannot find module '" + name + "'"
	if !jsmodule.IsLocal(name) {
		msg += ": it is not installed, and not one that gotwjs has itself"
	}
	err := e.newError(msg)
	_ = err.Set("code", "MODULE_NOT_FOUND")
	panic(err)
}

// load runs a file, or reads it when it is JSON.
func (e *engine) load(parent *module, file string, src []byte) *module {
	m := &module{file: file, name: jsmodule.RelPath(file), object: e.vm.NewObject()}
	set(m.object, "exports", e.vm.NewObject())
	set(m.object, "filename", filepath.ToSlash(file))
	set(m.object, "id", filepath.ToSlash(file))
	set(m.object, "loaded", false)
	e.modules[file] = m
	defer func() {
		if !m.loaded {
			delete(e.modules, file)
		}
	}()
	if strings.EqualFold(filepath.Ext(file), ".json") {
		set(m.object, "exports", e.parseJSON(m, src))
	} else {
		id := len(e.files)
		e.files = append(e.files, m)
		f, _ := goja.AssertFunction(e.compile(m, strconv.Itoa(id), string(src)))
		dir := filepath.ToSlash(filepath.Dir(file))
		_, err := f(m.exports(), m.exports(), e.requireFunc(m), m.object, e.vm.ToValue(filepath.ToSlash(file)), e.vm.ToValue(dir), e.importMeta(m))
		if err != nil {
			panic(err)
		}
	}
	m.loaded = true
	set(m.object, "loaded", true)
	return m
}

func (e *engine) parseJSON(m *module, src []byte) goja.Value {
	parse, _ := goja.AssertFunction(e.vm.Get("JSON").ToObject(e.vm).Get("parse"))
	v, err := parse(goja.Undefined(), e.vm.ToValue(strings.TrimPrefix(string(src), "\ufeff")))
	if err != nil {
		e.throw("%s: %s", m.name, strings.TrimPrefix(e.errorText(err), "SyntaxError: "))
	}
	return v
}

func (e *engine) errorText(err error) string {
	if ex, ok := err.(*goja.Exception); ok {
		return e.message(ex.Value())
	}
	return err.Error()
}

// ---- compiling ----

const (
	wrapper = "(function (exports, require, module, __filename, __dirname) {"
	// wrapperES is for a file that was an ES module.
	wrapperES = `(function (exports, require, module, __filename, __dirname, __importMeta) {"use strict";`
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
	ext := filepath.Ext(m.file)
	m.compiled = ext != ".cjs" && (ext != ".js" || esModule.MatchString(src) || e.packageType(m.file) == "module")
	if !m.compiled && !power.MatchString(src) {
		m.shift = len(wrapper)
		program, err := goja.Parse(id, wrapper+src+"\n})", parser.WithDisableSourceMaps)
		if err == nil {
			if v, err := e.runAST(program); err == nil {
				return v
			}
		}
		m.shift = 0
		// Syntax that goja does not have, or an ES module by the name .cjs.
		m.compiled = esModule.MatchString(src)
	}
	return e.compileES(m, id, src)
}

func (e *engine) runAST(program *ast.Program) (goja.Value, error) {
	prog, err := goja.CompileAST(program, false)
	if err != nil {
		return nil, err
	}
	return e.vm.RunProgram(prog)
}

func (e *engine) compileES(m *module, id, src string) goja.Value {
	banner, loader := wrapper, api.LoaderJS
	if m.compiled {
		banner, loader = wrapperES, api.LoaderTS
	}
	r := api.Transform(src, api.TransformOptions{
		Loader:         loader,
		Format:         api.FormatCommonJS,
		Target:         api.ES2022,
		Sourcemap:      api.SourceMapInline,
		SourcesContent: api.SourcesContentExclude,
		Sourcefile:     id,
		Banner:         banner,
		Footer:         "})",
		Define:         map[string]string{"import.meta": "__importMeta"},
		Supported:      map[string]bool{"dynamic-import": false, "exponent-operator": false},
		TsconfigRaw:    `{}`,
		LogLevel:       api.LogLevelSilent,
	})
	if len(r.Errors) > 0 {
		err := &jsread.Error{File: m.name, Line: 1, Col: 1, Msg: r.Errors[0].Text}
		if l := r.Errors[0].Location; l != nil {
			err.Line, err.Col = l.Line, l.Column+1
		}
		panic(err)
	}
	program, err := goja.Parse(id, string(r.Code))
	if err == nil {
		var v goja.Value
		if v, err = e.runAST(program); err == nil {
			return v
		}
	}
	fail("%s: %v", m.name, err)
	return nil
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
			panic(e.vm.NewTypeError("The \"id\" argument must be of type string. Received %s", c.Argument(0)))
		}
		return s.String()
	}
	f := e.function("require", func(c goja.FunctionCall) goja.Value { return e.require(m, name(c)) })
	set(f, "resolve", e.function("resolve", func(c goja.FunctionCall) goja.Value {
		id := name(c)
		file, src := e.find(m, id)
		if src == nil {
			if e.builtin(m, id) != nil {
				return e.vm.ToValue(id)
			}
			e.notFound(m, id)
		}
		return e.vm.ToValue(filepath.ToSlash(file))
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
	set(o, "url", fileURL(m.file))
	set(o, "filename", filepath.ToSlash(m.file))
	set(o, "dirname", filepath.ToSlash(filepath.Dir(m.file)))
	set(o, "env", e.process().Get("env"))
	set(o, "resolve", e.function("resolve", func(c goja.FunctionCall) goja.Value {
		file, src := e.find(m, c.Argument(0).String())
		if src == nil {
			e.notFound(m, c.Argument(0).String())
		}
		return e.vm.ToValue(fileURL(file))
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

// ---- file URLs ----

func fileURL(file string) string {
	p := filepath.ToSlash(file)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// filePath is fileURLToPath.
func (e *engine) filePath(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "file" {
		panic(e.vm.NewTypeError("The URL must be of scheme file"))
	}
	p := u.Path
	if runtime.GOOS == "windows" && len(p) > 2 && p[2] == ':' {
		p = p[1:]
	}
	return p
}

// ---- built-in modules ----

// builtin returns a module that is not a file, or nil.
func (e *engine) builtin(from *module, name string) *builtin {
	name = strings.TrimPrefix(name, "node:")
	if replaceable(name) {
		if _, src := e.find(from, name); src != nil {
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
// because those are of the version that go-tailwind is.
func replaceable(name string) bool {
	return name == "postcss" || name == "mini-svg-data-uri" || slices.Contains(tailwind.PluginNames(), name)
}

func (e *engine) newBuiltin(name string) goja.Value {
	if v := e.nodeModule(name); v != nil {
		return v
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
			cfg, err := tailwind.ResolveConfig(e.config(o))
			if err != nil {
				panic(err)
			}
			return e.toJS(cfg.Object())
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
		return e.goPlugin(name)
	}
	return nil
}

// markES marks exports as those of an ES module, as compilers do.
func (e *engine) markES(o *goja.Object) {
	_ = o.DefineDataProperty("__esModule", e.vm.ToValue(true), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_FALSE)
}
