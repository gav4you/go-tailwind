package tailwind

// Reading a project's config file. tailwind.config.js, .cjs, .mjs, .ts, .cts
// and .mts are read in Go, without a JavaScript engine: internal/jsread
// parses them, jseval.go works out the values. That covers what a config
// normally holds: data, variables, spreads, template strings, operators,
// imports of other files, and short functions such as theme sections, colours
// and inline plugins. Anything else (loops, classes, JavaScript's library,
// plugins that exist only in JavaScript) is an UnsupportedError that says
// where it is, never a guess.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go-tailwind/internal/jsread"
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
// The content globs of a config with content.relative are absolute in the
// result.
//
// Every file is read with readFile, by absolute path: the config, what it
// imports, and names tried for an import without an extension, which may not
// exist. nil means os.ReadFile.
func LoadConfigFile(name string, readFile func(string) ([]byte, error), plugins ...any) (*Config, error) {
	user, err := ReadConfigFile(name, readFile)
	if err != nil {
		return nil, err
	}
	cfg, err := ResolveConfig(user, plugins...)
	if err != nil {
		return nil, atFile(relPath(name), err)
	}
	if cfg.contentRelative {
		abs, err := filepath.Abs(name)
		if err != nil {
			return nil, err
		}
		dir := globEscaper.Replace(filepath.ToSlash(filepath.Dir(abs)))
		for i, p := range cfg.Content {
			p, not := strings.CutPrefix(p, "!")
			if !filepath.IsAbs(p) {
				p = path.Join(dir, p)
			}
			if not {
				p = "!" + p
			}
			cfg.Content[i] = p
		}
	}
	return cfg, nil
}

// globEscaper makes a glob of a path that matches it. On Windows a backslash
// is a slash there, so it can't escape anything.
var globEscaper = func() *strings.Replacer {
	if filepath.Separator == '\\' {
		return strings.NewReplacer("[", "[[]", "{", "?", "}", "?")
	}
	return strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`, "]", `\]`, "{", `\{`, "}", `\}`)
}()

// ReadConfigFile reads a config file without resolving it: the value for
// ResolveConfig. readFile is as for LoadConfigFile.
func ReadConfigFile(name string, readFile func(string) ([]byte, error)) (user *Obj, err error) {
	defer func() {
		if b, ok := err.(*BuildError); ok {
			err = atFile(name, b)
		}
	}()
	defer catchBuildError(&err)
	if readFile == nil {
		readFile = os.ReadFile
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	name = relPath(name)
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
	m := r.load(abs, name, src)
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
	depth    int                  // of function calls
	steps    int                  // expressions worked out so far
	process  *jsHost              // see nodeProcess
	extras   map[any]*Obj         // see interopDefault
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
	json    any
	scope   *jsScope
}

// load evaluates a file. shown is its name in errors.
func (r *jsRun) load(abs, shown string, src []byte) *jsModule {
	if m, ok := r.modules[abs]; ok {
		return m // with what it exports so far, when files import each other
	}
	m := &jsModule{run: r, path: abs, module: NewObj("exports", NewObj()), exports: NewObj()}
	r.modules[abs] = m
	if strings.EqualFold(filepath.Ext(abs), ".json") {
		v, err := parseJSONFile(shown, src)
		if err != nil {
			panic(&posError{err.Error()})
		}
		m.json = v
		return m
	}
	f, err := jsread.Parse(shown, string(src))
	if err != nil {
		panic(err)
	}
	m.file = f
	m.scope = &jsScope{vars: map[string]*jsVar{}}
	m.scope.fn = m.scope
	m.run.exec(m, m.scope, f.Body)
	for _, s := range f.Body {
		switch d := s.(type) {
		case *jsread.ExportNames:
			m.esm = true
			m.exportNames(d)
		case *jsread.ExportDefault:
			m.esm = true
		case *jsread.VarDecl:
			m.esm = m.esm || d.Export
			if d.Export {
				for _, n := range patternNames(d.Target) {
					m.exports.Set(n, m.scope.vars[n].value)
				}
			}
		case *jsread.FuncDecl:
			m.esm = m.esm || d.Export
			if d.Export {
				m.exports.Set(d.Func.Name, m.scope.vars[d.Func.Name].value)
			}
		}
	}
	return m
}

func patternNames(p *jsread.Pattern) []string {
	if p == nil {
		return nil
	}
	if p.Kind == jsread.NamePattern {
		return []string{p.Name}
	}
	var out []string
	for _, prop := range p.Props {
		out = append(out, patternNames(prop.Target)...)
	}
	for _, e := range p.Elems {
		out = append(out, patternNames(e)...)
	}
	return append(out, patternNames(p.Rest)...)
}

func (m *jsModule) exportNames(d *jsread.ExportNames) {
	if d.From == "" {
		for _, n := range d.Names {
			m.exports.Set(n.Local, m.lookup(m.scope, &jsread.Ident{At: d.At, Name: n.Name}))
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
	case *Obj, *jsFunc:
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
}

// namespace is the value of x in `import * as x`.
func (i *jsImported) namespace(m *jsModule) any {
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
		return &jsHost{h.name, out}
	}
	return out
}

// member returns one export; at is where it is imported.
func (i *jsImported) member(m *jsModule, name string, at jsread.Stmt) any {
	if name == "module.exports" {
		return i.value
	}
	o, isObj := i.value.(*Obj)
	if name == "default" && !(isObj && (o == i.esm || o.Has("__esModule"))) {
		return i.value
	}
	v := m.property(i.value, name, at)
	if v == nil && i.esm != nil {
		ok := false
		if v, ok = i.esm.Get(name); !ok {
			m.fail(at, "the imported file has no export %q", name)
		}
	}
	return v
}

// importModule finds a module by the name in require() or import.
func (m *jsModule) importModule(name string, at jsread.Node) *jsImported {
	if v, ok := m.builtin(name); ok {
		return &jsImported{value: v}
	}
	if n, ok := strings.CutPrefix(name, "node:"); ok || containsStr(nodeModules, strings.SplitN(name, "/", 2)[0]) {
		m.unsupported(at, "Node's "+n+" module")
	}
	var file string
	var src []byte
	local := strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../") || name == "." || name == ".." || filepath.IsAbs(name)
	if local {
		file, src = m.run.findFile(resolvePath(filepath.Dir(m.path), name))
		if src == nil {
			m.fail(at, "cannot find %q", name)
		}
	} else if file, src = m.run.findPackage(filepath.Dir(m.path), name); src == nil {
		m.fail(at, "cannot find %q: it is not installed, and not one of the plugins that go-tailwind has (%s)", name, strings.Join(PluginNames(), ", "))
	}
	loaded := func() *jsModule {
		if !local {
			// A package that runs code is unsupported as a whole.
			defer func() {
				switch e := recover().(type) {
				case nil:
				case *UnsupportedError:
					m.unsupported(at, fmt.Sprintf("the package %q (%s at %s:%d)", name, e.What, relPath(e.File), e.Line))
				case *jsread.Error:
					m.unsupported(at, fmt.Sprintf("the package %q (%s)", name, e))
				default:
					panic(e)
				}
			}()
		}
		return m.run.load(file, relPath(file), src)
	}()
	i := &jsImported{value: loaded.value()}
	if loaded.esm {
		i.esm = loaded.exports
	}
	return i
}

// relPath shortens a path for errors when it is below the working directory.
func relPath(p string) string {
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(wd, p); err == nil && !strings.HasPrefix(rel, "..") {
			return rel
		}
	}
	return p
}

func resolvePath(dir, name string) string {
	if filepath.IsAbs(name) {
		return filepath.Clean(name)
	}
	return filepath.Join(dir, filepath.FromSlash(name))
}

var moduleExtensions = []string{".js", ".cjs", ".mjs", ".ts", ".cts", ".mts", ".json"}

// findFile reads the file an import means: the name itself, the name with an
// extension, or the index of a directory.
func (r *jsRun) findFile(p string) (string, []byte) {
	read := func(p string) []byte {
		if b, err := r.readFile(p); err == nil {
			return append([]byte{}, b...) // not nil, even when empty
		}
		return nil
	}
	if slices.Contains(moduleExtensions, filepath.Ext(p)) {
		if b := read(p); b != nil {
			return p, b
		}
		// TypeScript files import each other as ./x.js.
		if ts := strings.TrimSuffix(p, "js") + "ts"; strings.HasSuffix(p, "js") {
			if b := read(ts); b != nil {
				return ts, b
			}
		}
	}
	for _, ext := range moduleExtensions {
		if b := read(p + ext); b != nil {
			return p + ext, b
		}
	}
	for _, ext := range moduleExtensions {
		if f := filepath.Join(p, "index"+ext); true {
			if b := read(f); b != nil {
				return f, b
			}
		}
	}
	return "", nil
}

// findPackage reads the file a package name means, from the node_modules
// directories at and above dir.
func (r *jsRun) findPackage(dir, name string) (string, []byte) {
	parts := strings.SplitN(name, "/", 3)
	n := 1
	if strings.HasPrefix(name, "@") {
		n = 2
	}
	if len(parts) < n || strings.Contains(name, `\`) {
		return "", nil
	}
	pkg, sub := strings.Join(parts[:n], "/"), strings.Join(parts[n:], "/")
	for {
		root := filepath.Join(dir, "node_modules", filepath.FromSlash(pkg))
		if b, err := r.readFile(filepath.Join(root, "package.json")); err == nil {
			v, _ := ParseJSON(b)
			o, _ := v.(*Obj)
			if e := o.lookup("exports"); e != nil {
				target := packageExport(e, sub)
				if target == "" {
					return "", nil
				}
				return r.findFile(filepath.Join(root, filepath.FromSlash(target)))
			}
			if sub == "" {
				if main, ok := o.lookup("main").(string); ok && main != "" {
					if f, b := r.findFile(filepath.Join(root, filepath.FromSlash(main))); b != nil {
						return f, b
					}
				}
			}
			return r.findFile(filepath.Join(root, filepath.FromSlash(sub)))
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", nil
		}
		dir = up
	}
}

// packageExport looks a subpath up in the "exports" of a package.json.
func packageExport(e any, sub string) string {
	key := "."
	if sub != "" {
		key = "./" + sub
	}
	var target func(v any, star string) string
	target = func(v any, star string) string {
		switch x := v.(type) {
		case string:
			return strings.ReplaceAll(x, "*", star)
		case []any:
			for _, v := range x {
				if t := target(v, star); t != "" {
					return t
				}
			}
		case *Obj:
			for _, conditions := range [][]string{{"node", "require", "default"}, {"node", "import", "default"}} {
				for k, v := range x.All() {
					if slices.Contains(conditions, k) {
						if t := target(v, star); t != "" {
							return t
						}
					}
				}
			}
		}
		return ""
	}
	o, ok := e.(*Obj)
	if !ok || o.Len() > 0 && !strings.HasPrefix(o.Keys[0], ".") {
		if sub != "" {
			return ""
		}
		return target(e, "")
	}
	if v, ok := o.Get(key); ok {
		return target(v, "")
	}
	found, longest := "", -1
	for k, v := range o.All() {
		before, after, ok := strings.Cut(k, "*")
		if ok && len(before) > longest && len(key) >= len(k) && strings.HasPrefix(key, before) && strings.HasSuffix(key, after) {
			found, longest = target(v, key[len(before):len(key)-len(after)]), len(before)
		}
	}
	return found
}

// builtin returns the modules go-tailwind has itself: Tailwind's own, the
// plugins ported to Go, mini-svg-data-uri and Node's path.
func (m *jsModule) builtin(name string) (any, bool) {
	name = strings.TrimSuffix(strings.TrimPrefix(name, "node:"), ".js")
	switch name {
	case "tailwindcss/plugin":
		return pluginModule(), true
	case "tailwindcss/colors", "tailwindcss/lib/public/colors":
		return Colors(), true
	case "tailwindcss/defaultTheme":
		return DefaultTheme(), true
	case "tailwindcss/defaultConfig":
		return DefaultConfig(), true
	case "tailwindcss/lib/util/flattenColorPalette":
		return moduleFunc("flattenColorPalette", func(c *jsCall) any { return flattenColorPalette(c.value(0)) }), true
	case "tailwindcss/lib/util/toColorValue":
		return moduleFunc("toColorValue", func(c *jsCall) any {
			v := c.value(0)
			if color, ok := callColor(v, ColorOptions{}); ok {
				return color
			}
			return v
		}), true
	case "mini-svg-data-uri":
		return svgModule, true
	case "path", "path/posix":
		return pathModule, true
	case "process":
		return m.run.nodeProcess(), true
	}
	if _, ok := namedPlugins[name]; ok {
		return &jsNamedPlugin{name}, true
	}
	return nil, false
}

// moduleFunc is a module whose default export is a function.
func moduleFunc(name string, call func(c *jsCall) any) *jsNative {
	f := &jsNative{name: name, call: call}
	f.props = NewObj("default", f)
	return f
}

// svgModule is mini-svg-data-uri.
var svgModule = func() *jsNative {
	uri := func(c *jsCall) string {
		svg, ok := c.arg(0).(string)
		if !ok {
			c.m.fail(c.at, "%s() needs a string", c.name)
		}
		return svgToDataURI(svg)
	}
	return &jsNative{
		name: "svgToTinyDataUri",
		call: func(c *jsCall) any { return uri(c) },
		props: NewObj("toSrcset", &jsNative{name: "toSrcset", call: func(c *jsCall) any {
			return strings.ReplaceAll(uri(c), " ", "%20")
		}}),
	}
}()

// pathModule is the part of Node's path module that configs use to build
// content globs.
var pathModule = func() *jsHost {
	args := func(c *jsCall) []string {
		out := make([]string, len(c.args))
		for i, a := range c.args {
			s, ok := a.(string)
			if !ok {
				c.m.fail(c.at, "path.%s needs strings", c.name)
			}
			out[i] = filepath.ToSlash(s)
		}
		return out
	}
	o := NewObj("sep", "/")
	o.Set("join", &jsNative{name: "join", call: func(c *jsCall) any {
		a := args(c)
		p := path.Join(append(a, ".")...)
		if len(a) > 0 && strings.HasSuffix(a[len(a)-1], "/") && p != "/" {
			p += "/"
		}
		return p
	}})
	o.Set("resolve", &jsNative{name: "resolve", call: func(c *jsCall) any {
		wd, err := os.Getwd()
		if err != nil {
			c.m.fail(c.at, "%v", err)
		}
		p := filepath.ToSlash(wd)
		for _, a := range args(c) {
			switch {
			case filepath.IsAbs(a):
				p = a
			case strings.HasPrefix(a, "/"): // on Windows: on the same drive
				p = filepath.VolumeName(p) + a
			default:
				p = path.Join(p, a)
			}
		}
		return path.Clean(p)
	}})
	o.Set("dirname", &jsNative{name: "dirname", call: func(c *jsCall) any {
		a := args(c)
		if len(a) != 1 {
			c.m.fail(c.at, "path.dirname needs one string")
		}
		p := strings.TrimRight(a[0], "/")
		if i := strings.LastIndexByte(p, '/'); i > 0 {
			return p[:i]
		}
		if strings.HasPrefix(a[0], "/") {
			return "/"
		}
		return "."
	}})
	host := &jsHost{"path", o}
	o.Set("posix", host)
	return host
}()

// nodeModules are the other modules that Node has itself.
var nodeModules = strings.Fields(`assert async_hooks buffer child_process cluster console constants crypto dgram
	diagnostics_channel dns domain events fs http http2 https inspector module net os perf_hooks punycode querystring readline
	repl sea sqlite stream string_decoder sys test timers tls trace_events tty url util v8 vm wasi worker_threads zlib`)
