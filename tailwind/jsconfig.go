package tailwind

// Reading a project's config file. tailwind.config.js, .cjs, .mjs, .ts, .cts
// and .mts are read in Go, without a JavaScript engine: internal/jsread
// parses them, jseval.go works out the values, and jslib.go and jstext.go have
// the functions of lists, objects, texts and numbers. That covers what a config
// normally holds: data, variables, operators, functions, loops and imports of
// other files. Anything else (classes, async functions, most of Node, and what
// can't be done exactly as Node does it) is an UnsupportedError that says where
// it is, never a guess.

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
)

// ConfigFiles are the names a project's config file can have, in the order in
// which they are looked for: Tailwind's order, then JSON.
var ConfigFiles = []string{
	"tailwind.config.js", "tailwind.config.cjs", "tailwind.config.mjs",
	"tailwind.config.ts", "tailwind.config.cts", "tailwind.config.mts",
	"tailwind.config.json",
}

// UnsupportedError is the error for a config file that needs a JavaScript
// engine: What is the construct that can't be read, and where it is.
type UnsupportedError struct {
	File      string
	Line, Col int
	What      string
}

func (e *UnsupportedError) Error() string {
	return fmt.Sprintf("%s:%d:%d: %s can't be read without a JavaScript engine", e.File, e.Line, e.Col, e.What)
}

// LoadConfigFile reads and resolves a project's Tailwind config: a
// JavaScript or TypeScript file, or a .json file with the same keys, where
// plugins are given by name and options:
//
//	{
//	  "content": ["./views/**/*.html"],
//	  "theme": { "extend": { "colors": { "brand": "#0f766e" } } },
//	  "plugins": ["@tailwindcss/forms", ["@tailwindcss/typography", { "className": "wysiwyg" }]]
//	}
//
// A safelist pattern is text there: { "pattern": "bg-red-\\d+", "flags": "i" }.
// A JSON export of a resolved config (reference/export-config.cjs) is read
// too. plugins are enabled besides the config's own, and are given like those.
//
// Every file is read with readFile, by absolute path: the config, what it
// imports, and names tried for an import without an extension, which may not
// exist. nil means os.ReadFile.
func LoadConfigFile(name string, readFile func(string) ([]byte, error), plugins ...any) (*Config, error) {
	user, err := ReadConfigFile(name, readFile)
	if err != nil {
		return nil, err
	}
	return ResolveConfigFile(name, user, plugins...)
}

// ResolveConfigFile is ResolveConfig for a config that comes from the file
// name, as ReadConfigFile returns it. The content globs of a config with
// content.relative are absolute in the result.
func ResolveConfigFile(name string, user *Obj, plugins ...any) (*Config, error) {
	cfg, err := ResolveConfig(user, plugins...)
	if err != nil {
		return nil, atFile(jsmodule.RelPath(name), err)
	}
	if cfg.contentRelative {
		abs, err := filepath.Abs(name)
		if err != nil {
			return nil, err
		}
		dir := EscapeGlob(filepath.Dir(abs))
		for i, p := range cfg.Content {
			p, not := strings.CutPrefix(p, "!")
			if !filepath.IsAbs(p) {
				p = filepath.ToSlash(filepath.Join(dir, p))
			}
			if not {
				p = "!" + p
			}
			cfg.Content[i] = p
		}
	}
	return cfg, nil
}

// ReadConfigFile reads a config file without resolving it: the value for
// ResolveConfig. readFile is as for LoadConfigFile.
func ReadConfigFile(name string, readFile func(string) ([]byte, error)) (user *Obj, err error) {
	defer inFile(name, &err)
	defer catchBuildError(&err)
	if readFile == nil {
		readFile = jsmodule.FromDisk
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	name = jsmodule.RelPath(name)
	r := &jsRun{readFile: readFile, modules: map[string]*jsModule{}}
	src, err := readFile(abs)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(filepath.Ext(abs), ".json") {
		v, err := parseJSONFile(name, src)
		if err != nil {
			return nil, err
		}
		o, ok := v.(*Obj)
		if !ok {
			return nil, fmt.Errorf("%s: the config is not an object", name)
		}
		if err := decodeExport(o); err != nil {
			return nil, atFile(name, err)
		}
		if _, ok := o.M["plugins"].(float64); ok {
			// An export of a resolved config has the number of plugins, and
			// a theme that needs no defaults.
			o.Set("plugins", []any{})
			o.Set("presets", []any{})
		}
		return o, nil
	}
	m := r.load(jsmodule.RealPath(abs), name, src)
	v := m.value()
	if v == nil {
		return nil, fmt.Errorf("%s: the file exports no config (module.exports = {...} or export default {...})", name)
	}
	o, ok := v.(*Obj)
	if !ok {
		return nil, fmt.Errorf("%s: the config is not an object", name)
	}
	return r.config(o), nil
}

// inFile, deferred, puts the file name in front of what the build reports.
func inFile(name string, err *error) {
	if b, ok := (*err).(*BuildError); ok {
		*err = atFile(jsmodule.RelPath(name), b)
	}
}

// atFile puts the file name in front of an error that has no position.
func atFile(name string, err error) error {
	var u *UnsupportedError
	var s *jsread.Error
	var p *posError
	if errors.As(err, &u) || errors.As(err, &s) || errors.As(err, &p) {
		return err
	}
	return fmt.Errorf("%s: %w", name, err)
}

func parseJSONFile(name string, src []byte) (any, error) {
	v, err := ParseJSON(src)
	if err == nil {
		return v, nil
	}
	// Reading it once more as a whole gives the same mistake and place in every
	// version of Go. What ParseJSON gets for single tokens differs.
	var all any
	var se *json.SyntaxError
	if errors.As(json.Unmarshal(src, &all), &se) {
		before := string(src[:max(0, int(se.Offset)-1)])
		line, column := strings.Count(before, "\n")+1, len(before)-strings.LastIndexByte(before, '\n')
		return nil, fmt.Errorf("%s:%d:%d: %w", name, line, column, se)
	}
	return nil, fmt.Errorf("%s: %w", name, err)
}

// ---- modules ----

// jsRun is the reading of one config file with everything it imports.
type jsRun struct {
	readFile func(string) ([]byte, error)
	modules  map[string]*jsModule // by absolute path
	level    int                  // of the code that runs, see enter
	depth    int                  // of function calls and imports, 0 when nothing runs
	steps    int                  // expressions worked out since something runs
	configs  int                  // presets and configs of plugins around the one that config converts
	process  *jsHost              // see nodeProcess
	env      *jsHost              // process.env
	extras   map[any]*Obj         // see interopDefault
	reader   *JSReader            // nil for a config for Tailwind 3
	required map[string]bool      // see findFile

	globals   map[string]any  // see global
	builtins  map[string]any  // see tailwindModule
	colors    *Obj            // tailwindcss/colors, which functions in the theme get too
	lastIndex map[*RegExp]int // where exec() and test() go on with the flag g
}

// jsModule is one file.
type jsModule struct {
	run    *jsRun
	file   *jsread.File
	path   string // absolute
	module *Obj   // CommonJS's `module`
	// esm is set when the file has export statements, whose values are in
	// exports ("default" for the default one).
	esm     bool
	exports *Obj
	own     map[string]bool // the exports that it does not have from another file
	json    any
	scope   *jsScope
}

// load evaluates a file. shown is its name in errors.
func (r *jsRun) load(abs, shown string, src []byte) *jsModule {
	if m, ok := r.modules[abs]; ok {
		return m // with what it exports so far, when files import each other
	}
	r.depth++
	done := false
	defer func() {
		r.depth--
		if !done {
			delete(r.modules, abs) // the next require() runs it again
		}
	}()
	m := &jsModule{run: r, path: abs, module: ownObj("exports", ownObj()), exports: NewObj(), own: map[string]bool{}}
	r.modules[abs] = m
	if strings.EqualFold(filepath.Ext(abs), ".json") {
		v, err := parseJSONFile(shown, src)
		if err != nil {
			panic(&posError{msg: err.Error()})
		}
		m.json, done = ownCopy(v), true
		return m
	}
	f, err := jsread.Parse(shown, string(src))
	if err != nil {
		panic(err)
	}
	m.file = f
	m.scope = &jsScope{vars: map[string]*jsVar{}}
	m.scope.declareVars(f.Vars)
	m.run.exec(m, m.scope, f.Body)
	imported := map[string]bool{}
	var passedOn []*jsread.ExportNames // see passOn
	for i, s := range f.Body {
		if from := importedFile(s); from != "" && !imported[from] {
			imported[from] = true
			for _, d := range exportsFrom(from, f.Body[i:]) {
				if r.reader != nil && isExportAll(d) {
					passedOn = append(passedOn, d)
					continue
				}
				m.exportNames(d)
			}
		}
		switch d := s.(type) {
		case *jsread.ExportNames:
			m.esm = true
			if d.From == "" {
				m.exportNames(d)
			}
		case *jsread.ExportDefault:
			m.esm = true
		case *jsread.VarDecl:
			m.esm = m.esm || d.Export
			if d.Export {
				for _, n := range d.Target.Names() {
					m.exports.Set(n, m.scope.vars[n].value)
					m.own[n] = true
				}
			}
		case *jsread.FuncDecl:
			m.esm = m.esm || d.Export
			if d.Export {
				m.exports.Set(d.Func.Name, m.scope.vars[d.Func.Name].value)
				m.own[d.Func.Name] = true
			}
		}
	}
	m.passOn(passedOn)
	done = true
	return m
}

// importedFile is the file that a statement imports, or exports from.
func importedFile(s jsread.Stmt) string {
	switch d := s.(type) {
	case *jsread.Import:
		return d.From
	case *jsread.ExportNames:
		return d.From
	}
	return ""
}

// exportsFrom finds what the statements export from a file. Tailwind's loader
// does all of it where the file is first imported: names, then "* as name",
// then "*".
func exportsFrom(file string, body []jsread.Stmt) (found []*jsread.ExportNames) {
	for _, s := range body {
		if d, ok := s.(*jsread.ExportNames); ok && d.From == file {
			found = append(found, d)
		}
	}
	rank := func(d *jsread.ExportNames) int {
		switch {
		case isExportAll(d):
			return 2
		case len(d.Names) == 1 && d.Names[0].Name == "*":
			return 1
		}
		return 0
	}
	slices.SortStableFunc(found, func(a, b *jsread.ExportNames) int { return rank(a) - rank(b) })
	return found
}

// isExportAll reports whether d is `export * from`, without a name.
func isExportAll(d *jsread.ExportNames) bool {
	return len(d.Names) == 1 && d.Names[0].Name == "*" && d.Names[0].Local == "*"
}

func (m *jsModule) exportNames(d *jsread.ExportNames) {
	if d.From == "" {
		for _, n := range d.Names {
			m.exports.Set(n.Local, m.lookup(m.scope, &jsread.Ident{At: d.At, Name: n.Name}))
			m.own[n.Local] = !m.scope.vars[n.Name].imported
		}
		return
	}
	from := m.importModule(d.From, d)
	for _, n := range d.Names {
		if n.Name == "*" && n.Local != "*" {
			m.exports.Set(n.Local, from.namespace(m))
			continue
		}
		if n.Name == "*" {
			all, ok := from.namespace(m).(*Obj)
			if !ok {
				m.unsupported(d, "passing on "+d.From)
			}
			for k, v := range all.All() {
				if k != "default" && k != "__esModule" && !m.exports.Has(k) {
					m.exports.Set(k, v)
				}
			}
			continue
		}
		m.exports.Set(n.Local, from.member(m, n.Name, d))
	}
}

// value is what require(file) returns.
func (m *jsModule) value() any {
	switch {
	case m.file == nil:
		return m.json
	case m.esm:
		return m.run.interopDefault(m.exports)
	}
	return m.run.interopDefault(m.module.M["exports"])
}

// interopDefault is what Tailwind's loader (jiti 1) makes of a module with a
// default export: that export, to which it adds the other exports and, as a
// property that listing it does not show, "default".
func (r *jsRun) interopDefault(exports any) any {
	o, _ := exports.(*Obj)
	def := o.lookup("default")
	if isNullish(def) {
		return exports
	}
	if d, ok := def.(*Obj); ok {
		for k, v := range o.All() {
			if k != "default" && !d.Has(k) {
				d.Set(k, v)
			}
		}
	}
	if key := identity(def); key != nil {
		if r.extras == nil {
			r.extras = map[any]*Obj{}
		}
		r.extras[key] = o
	}
	return def
}

// identity is a key for the object, list or function that v is, or nil.
func identity(v any) any {
	switch x := v.(type) {
	case *Obj, *jsList, *jsFunc:
		return x
	case []any:
		if len(x) > 0 {
			return &x[0]
		}
	}
	return nil
}

// jsImported is a module as an import statement sees it. Tailwind's loader
// turns import statements into require() calls, so what they give is what
// require() returns, with the properties of a default export as names.
type jsImported struct {
	value any
	esm   *Obj // the values of its export statements, for a file that has them

	// For a JSReader there are these instead: the exports by name, and what
	// `import *` gives. See imported. A module that is built in has no file.
	file  *jsModule
	names *Obj
	all   any
}

// namespace is the value of x in `import * as x`.
func (i *jsImported) namespace(m *jsModule) any {
	if i.all != nil {
		return i.all
	}
	props := m.run.extras[identity(i.value)]
	switch x := i.value.(type) {
	case *Obj:
		if x == i.esm || x.Has("__esModule") {
			return x
		}
		props = x
	case *jsNative:
		props = x.props
	case *jsHost:
		props = x.props
	}
	out := NewObj()
	for k, v := range props.All() {
		out.Set(k, v)
	}
	out.Set("default", i.value)
	if h, ok := i.value.(*jsHost); ok {
		return &jsHost{name: h.name, props: out, methods: h.methods}
	}
	return out
}

// member returns one export; at is where it is imported.
func (i *jsImported) member(m *jsModule, name string, at jsread.Stmt) any {
	if name == "module.exports" {
		return i.value
	}
	if i.names != nil {
		v, ok := i.names.Get(name)
		if !ok {
			m.unsupported(at, fmt.Sprintf("an import of %q from a file that does not export it", name))
		}
		return v
	}
	o, isObj := i.value.(*Obj)
	if name == "default" && !(isObj && (o == i.esm || o.Has("__esModule"))) {
		return i.value
	}
	v := m.property(i.value, name, at)
	if v == nil && i.esm != nil {
		ok := false
		if v, ok = i.esm.Get(name); !ok {
			m.reject(at, "the imported file has no export %q", name)
		}
	}
	return v
}

// importModule finds a module by the name in require() or import.
func (m *jsModule) importModule(name string, at jsread.Node) *jsImported {
	if v, ok := m.builtin(name); ok {
		i := &jsImported{value: v}
		if m.run.reader != nil && !jsmodule.IsNode(name) {
			i.all = m.someExports(name, at, NewObj("default", v))
		}
		return i
	}
	if jsmodule.IsNode(name) {
		m.unsupported(at, "Node's "+strings.TrimPrefix(name, "node:")+" module")
	}
	local := jsmodule.IsLocal(name)
	file, src := m.findFile(name, at)
	if src == nil {
		e := m.mistake(at, "cannot find %q", name)
		if !local {
			e.msg += ": it is not installed"
			if m.run.reader == nil {
				e.msg += ", and not one of the plugins that go4wind has (" + strings.Join(PluginNames(), ", ") + ")"
			}
		}
		e.code = "MODULE_NOT_FOUND"
		panic(e)
	}
	loaded := func() *jsModule {
		if !local {
			// A package that runs code is unsupported as a whole.
			defer func() {
				switch e := recover().(type) {
				case nil:
				case *UnsupportedError:
					m.unsupported(at, fmt.Sprintf("the package %q (%s at %s:%d)", name, e.What, jsmodule.RelPath(e.File), e.Line))
				case *jsread.Error:
					m.unsupported(at, fmt.Sprintf("the package %q (%s)", name, e))
				default:
					panic(e)
				}
			}()
		}
		return m.run.load(file, jsmodule.RelPath(file), src)
	}()
	if m.run.reader != nil {
		return m.imported(name, at, loaded)
	}
	i := &jsImported{value: loaded.value()}
	if loaded.esm {
		i.esm = loaded.exports
	}
	return i
}

// builtin returns the modules go4wind has itself: Tailwind's own, the
// plugins ported to Go, mini-svg-data-uri, and of Node path and what ES modules
// need to do without __dirname and require. It has plugins of PostCSS too, which
// add nothing to a config.
func (m *jsModule) builtin(name string) (any, bool) {
	version := "3"
	if m.run.reader != nil {
		version = "4"
	}
	if jsmodule.ReadFile(m.run.readFile).HasOtherTailwind(m.path, name, version) {
		return nil, false
	}
	if v, ok := m.run.tailwindModule(name); ok {
		return v, true
	}
	name = strings.TrimSuffix(strings.TrimPrefix(name, "node:"), ".js")
	switch name {
	case "tailwindcss/plugin":
		return pluginModule(), true
	case "tailwindcss/resolveConfig":
		if m.run.reader != nil {
			return nil, false // Tailwind 4 has it no longer
		}
		return &jsNative{name: "resolveConfig", call: func(c *jsCall) any {
			o, ok := c.arg(0).(*Obj)
			if !ok {
				c.m.fail(c.at, "resolveConfig() needs a config")
			}
			cfg, err := ResolveConfig(c.m.run.config(o))
			if err != nil {
				c.m.reject(c.at, "%v", err)
			}
			return ownCopy(cfg.Object())
		}}, true
	case "path", "path/posix":
		return pathModule, true
	case "url":
		return urlModule, true
	case "module":
		return m.moduleModule(), true
	case "process":
		return m.run.nodeProcess(), true
	}
	if jsmodule.IsPostCSSPlugin(name) {
		return &jsNative{name: name, call: func(*jsCall) any {
			return NewObj("postcssPlugin", name)
		}, props: NewObj("postcss", true)}, true
	}
	if make, ok := namedPlugins[name]; ok && m.run.reader == nil {
		files, dir, pkg := jsmodule.ReadFile(m.run.readFile), filepath.Dir(m.path), name
		if name == flowbiteName {
			if _, src := files.Find(dir, name); src != nil {
				return nil, false // it can be read, whichever version it is
			}
			pkg = "flowbite"
		}
		return &jsNamedPlugin{name, warnOfVersion(pkg, name, files.Version(dir, pkg), make)}, true
	}
	return nil, false
}

// tailwindModule finds a module of Tailwind. A config gets the same values each
// time, and can change some: the default theme and config are copies for configs
// in Node too. What else a config can change of the colors, see changes.
func (r *jsRun) tailwindModule(name string) (any, bool) {
	name = strings.TrimSuffix(name, ".js")
	if v, ok := r.builtins[name]; ok {
		return v, true
	}
	module := JSModule
	if r.reader != nil {
		module = r.reader.Module
	}
	exports, ok := module(name)
	if !ok {
		return nil, false
	}
	v := r.module(exports)
	switch name {
	case "tailwindcss/colors":
		r.colors, _ = v.(*Obj)
		if r.colors != nil {
			r.colors.own = true
		}
	case "tailwindcss/defaultConfig", "tailwindcss/defaultTheme":
		if r.reader == nil {
			v = ownCopy(v)
		}
	}
	if r.builtins == nil {
		r.builtins = map[string]any{}
	}
	r.builtins[name] = v
	return v, true
}

// module is a module of Tailwind for a config file. One with a function as its
// default export is that function, with the exports as properties.
func (r *jsRun) module(exports any) any {
	v := r.fromGo(exports)
	if o, ok := exports.(*Obj); ok {
		if f, ok := o.M["default"].(JSFunc); ok {
			def := r.native("default", f)
			def.props, _ = v.(*Obj)
			return def
		}
	}
	return v
}

// pathModule is the part of Node's path module that configs use to build
// content globs.
var pathModule = func() *jsHost {
	fn := func(name string, f func(c *jsCall, args []string) any) *jsNative {
		return &jsNative{name: name, call: func(c *jsCall) any {
			args := make([]string, len(c.args))
			for i, a := range c.args {
				s, ok := a.(string)
				if !ok {
					c.m.fail(c.at, "path.%s needs strings", name)
				}
				args[i] = s
			}
			return f(c, args)
		}}
	}
	o := NewObj(
		"sep", "/",
		"join", fn("join", func(_ *jsCall, args []string) any { return jsmodule.Join(args...) }),
		"resolve", fn("resolve", func(c *jsCall, args []string) any {
			p, err := jsmodule.Resolve(args...)
			if err != nil {
				c.m.fail(c.at, "%v", err)
			}
			return p
		}),
		"dirname", fn("dirname", func(c *jsCall, args []string) any {
			if len(args) != 1 {
				c.m.fail(c.at, "path.dirname needs one string")
			}
			return jsmodule.Dirname(args[0])
		}),
	)
	host := &jsHost{name: "path", props: o}
	o.Set("posix", host)
	return host
}()

// urlModule is what ES modules use of Node's url module to get their own path.
var urlModule = &jsHost{name: "url", props: NewObj("fileURLToPath", &jsNative{name: "fileURLToPath", call: func(c *jsCall) any {
	s, _ := c.arg(0).(string)
	p, ok := jsmodule.FilePath(s)
	if !ok {
		c.m.fail(c.at, "fileURLToPath needs the URL of a file")
	}
	return p
}})}

// moduleModule is Node's module for ES modules that make a require() of their
// own.
func (m *jsModule) moduleModule() *jsHost {
	return &jsHost{name: "module", props: NewObj("createRequire", &jsNative{name: "createRequire", call: func(c *jsCall) any {
		from, _ := c.arg(0).(string)
		if p, ok := jsmodule.FilePath(from); ok {
			from = p
		}
		if from != filepath.ToSlash(m.path) {
			m.unsupported(c.at, "createRequire for another file")
		}
		return &jsNative{name: "require", partly: true, call: func(c *jsCall) any {
			name, ok := c.arg(0).(string)
			if !ok {
				c.m.fail(c.at, "require needs the name of a module")
			}
			return m.importModule(name, c.at).value
		}}
	}})}
}
