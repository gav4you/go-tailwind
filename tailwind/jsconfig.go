package tailwind

// Reading a project's config file. tailwind.config.js, .cjs, .mjs, .ts, .cts
// and .mts are read in Go, without a JavaScript engine: internal/jsread
// parses them, jseval.go works out the values, and jslib.go and jstext.go have
// the functions of lists, objects, texts and numbers. That covers what a config
// normally holds: data, variables, operators, functions, loops and imports of
// other files, and what compilers make of those for npm (jsobject.go). Anything
// else (classes, await, most of Node, and what can't be done exactly as Node does
// it) is an UnsupportedError that says where it is, never a guess.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/lazyregexp"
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
// imports or reads, and names tried for an import without an extension, which
// may not exist. For a folder the error is syscall.EISDIR, and the path ends in
// a slash if a plugin wants the names in it. nil means os.ReadFile.
func LoadConfigFile(name string, readFile func(string) ([]byte, error), plugins ...any) (*Config, error) {
	user, err := ReadConfigFile(name, readFile)
	if err != nil {
		return nil, err
	}
	return ResolveConfigFile(name, user, plugins...)
}

// ResolveConfigFile is [ResolveConfig] for a config that comes from the file
// name, as [ReadConfigFile] returns it. In the content globs a backslash is a
// slash, as Tailwind reads it on every system. Those of a config with
// content.relative are absolute in the result.
func ResolveConfigFile(name string, user *Obj, plugins ...any) (*Config, error) {
	cfg, err := ResolveConfig(user, plugins...)
	if err != nil {
		return nil, atFile(jsmodule.RelPath(name), err)
	}
	for i, p := range cfg.Content {
		cfg.Content[i] = slashGlob(p)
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
				p = filepath.ToSlash(jsmodule.From(dir, p))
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
// [ResolveConfig]. readFile is as for [LoadConfigFile].
func ReadConfigFile(name string, readFile func(string) ([]byte, error)) (*Obj, error) {
	if readFile == nil {
		readFile = jsmodule.FromDisk
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	name = jsmodule.RelPath(name)
	src, err := readFile(abs)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(filepath.Ext(abs), ".json") {
		return readJSONConfig(name, src)
	}
	abs = jsmodule.RealPath(abs)
	r := &jsRun{finder: jsmodule.New(readFile), modules: map[string]*jsModule{}}
	defer r.finder.Forget()
	user, err := r.readConfig(name, abs, src)
	if err != nil && r.older {
		r := &jsRun{finder: r.finder, modules: map[string]*jsModule{}, newer: true}
		if user, err := r.readConfig(name, abs, src); err == nil {
			return user, nil
		}
	}
	return user, err
}

func readJSONConfig(name string, src []byte) (*Obj, error) {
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
	if _, ok := o.lookup("plugins").(float64); ok {
		// An export of a resolved config has the number of plugins, and
		// a theme that needs no defaults.
		o.Set("plugins", []any{})
		o.Set("presets", []any{})
	}
	return o, nil
}

// readConfig runs the file abs, which has this name in errors.
func (r *jsRun) readConfig(name, abs string, src []byte) (user *Obj, err error) {
	defer inFile(name, &err)
	defer catchBuildError(&err)
	v := r.start(abs, name, src)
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
	finder  *jsmodule.Finder
	modules map[string]*jsModule // by absolute path
	natives map[string]*jsModule // see kept
	ran     []string             // the files that Node ran, or tried to, see unlink
	stops   map[jsStop]any       // the files that can't run, and why, see stop
	nodeRan bool                 // natives has what Node ran before it stopped
	level   int                  // of the code that runs, see enter
	base    int                  // the level at which somebody asked the generator that runs for a value
	depth   int                  // of function calls and imports, 0 when nothing runs
	sum     jsSum                // the last text that got longer
	calls   []*jsModule          // where the functions that run are from, nil for one that a config did not make
	steps   int                  // expressions worked out since something runs
	checkAt int                  // at how many steps check looks again
	heap    uint64               // the memory in use at the first check
	configs int                  // presets and configs of plugins around the one that config converts
	process *jsHost              // see nodeProcess
	util    *jsHost              // see newUtil
	types   *jsHost              // see utilTypes
	env     *jsHost              // process.env
	dotenv  map[string]string    // the variables that come from a file, with its name
	fs      *jsHost              // see fsModule
	lodash  *jsNative            // see lodashModule
	postcss *jsNative            // see postcssModule
	// postcssFolders are where the copies of it are that the files and Tailwind have.
	postcssFolders map[string]bool
	// postcssVersions has the versions of it, for the folders of the files that ask.
	postcssVersions map[string]postcssVersion
	extras          map[any]*Obj    // the properties of functions and other values, see props
	errors          map[string]*Obj // see errorPrototype
	parsed          map[string]*jsread.File
	trying          int             // the calls of tryNode that run
	older           bool            // see hasNoDefault and jsonDefault
	newer           bool            // the same
	symbols         int             // how many were made with Symbol()
	generators      map[*jsGen]bool // those that have started and not ended
	blocks, called  []*jsScope      // that nothing uses any more, see free
	waiting         int             // the levels of code that those keep which wait
	warn            func(string)    // gets what the plugin that runs writes there, or nil
	api             *PluginAPI      // what the plugin that runs got
	apiValue        *Obj            // and that as a value
	reader          *JSReader       // nil for a config for Tailwind 3
	nodeOnly        bool            // Node runs all files, see JSReader.load
	loaded          bool            // all files that it needs at once have run
	tries           int             // the try statements and async functions that run
	failed          bool            // Node has stopped at a mistake, see inBoth
	required        map[string]bool // see findFile
	unsure          map[string]bool // see jsModule.unsure
	got             map[any]jsGot   // see remember
	ofConfig        bool            // see fromConfig
	hasNames        bool            // for a JSReader: the config is JSON, which has plugins by name
	twins           jsTwins
	given           map[any]any // what fromConfig made of the objects and lists in a config with Tailwind 3
	outside         *Twins      // for a config in another engine, else nil
	owners          map[any]any // which objects and lists of the config others are made of, see resolved
	asking          bool        // a function of the content answers with itself, see askContent
	answer          any
	others          []*otherPlugin     // the plugins that it imports in place of a port
	ports           map[string]any     // see portValue
	pluginOptions   map[any]any        // what plugins of these were made with
	entries         map[*PluginDef]any // what the config has for them, see entry

	globals   map[string]any  // see global
	fixed     []any           // those of them that names in the files mean, see jsWhere
	made      *Obj            // the global variables that the config made
	builtins  map[string]any  // see tailwindModule
	colors    *Obj            // tailwindcss/colors, which functions in the theme get too
	lastIndex map[*RegExp]int // where exec() and test() go on with the flag g, if that is not 0
	regexps   map[RegExp]*jsRegex
	long      jsLong
	brief     []*jsBrief                          // that no call uses now
	templates map[*jsread.TemplateStrings]*jsList // see templateStrings

	prepareStack *any // what the config put into Error.prepareStackTrace, see jsstack.go
}

// jsModule is one file.
type jsModule struct {
	run      *jsRun
	file     *jsread.File
	path     string               // absolute
	module   *Obj                 // CommonJS's `module`
	exports  *Obj                 // what module.exports is unless the file replaces it
	esm      bool                 // it has export statements
	names    int                  // how many properties of exports are from those
	passedOn map[string]*jsModule // see passOnAll
	json     any
	askedBy  []*jsModule // for JSON: the files that got it, if that can have been from jiti, see hasDefault
	scope    *jsScope
	where    []jsWhere // for each name in the file, by its number
	sites    []jsSite  // the same for each call

	require *jsNative // see requireFunction

	byNode     bool // Node runs it, see start
	native     bool // for a JSReader: Node runs it in any case, see loadNative
	unsure     bool // and here it depends on the version, whatever runs the first file
	saysES     bool // see jsmodule.SaysES
	babel      bool // Tailwind 3's loader compiles it with Babel, which knows import.meta
	isES       bool // and as an ES module, see howInNode
	strictFile bool // all of it is in strict mode
	done       bool // it has run
}

// Tailwind 3 hands a config to Node's require(). That fails if Node can't run the
// config or a file that it requires, because it is an ES module or has types, or does
// not find one, because the name lacks the extension .ts. Then Tailwind's loader, jiti,
// runs the config. It compiles the files that need it, and still leaves the others to
// Node.
//
// It matters which of the two runs a file: Node gives it what the others export, but jiti
// their default export, if they have one. So `plugins: [require('x')]` for a package that
// exports { default: plugin } is a mistake that Node does not report in a CommonJS
// config, and works in all others.
//
// This is so in the versions of Node that can't require() an ES module: before 20.19 and
// 22.12. Later ones run most configs that are ES modules themselves, and there
// `import x from 'x'` is the same mistake for such a package.

// start runs the config file and returns the config.
func (r *jsRun) start(abs, shown string, src []byte) any {
	m := r.tryNode(abs, shown, src)
	if m == nil {
		m = r.load(abs, shown, src, false)
		return m.interop(jsread.At(0), m.exported())
	}
	v := m.exported()
	if o, ok := v.(*Obj); ok {
		if def := r.get(o, "default"); !isNullish(def) {
			return def
		}
	}
	return v
}

// open loads a file for the file m, which jiti runs and which has this name for it. jiti
// hands the name to Node, which does not find a file without its extension .cjs.
func (r *jsRun) open(m *jsModule, name, abs, shown string, src []byte) *jsModule {
	if m, ok := r.modules[abs]; ok {
		return m // with what it exports so far, when files import each other
	}
	files := r.finder
	if files.IsForNode(abs, src) {
		if found, _ := files.RequireOlder(filepath.Dir(m.path), name); found == abs {
			if m := r.tryNode(abs, shown, src); m != nil {
				return m
			}
		}
	}
	return r.load(abs, shown, src, false)
}

// tryNode lets Node run a file, with all that it requires. It returns nil if Node
// can't.
func (r *jsRun) tryNode(abs, shown string, src []byte) (m *jsModule) {
	if !r.isForNode(abs, shown, src) {
		return nil
	}
	level := r.level
	r.trying++
	defer func() {
		r.trying--
		if e := recover(); e != nil {
			if _, ok := e.(*posError); !ok {
				panic(e)
			}
			m, r.level = nil, level
		}
	}()
	return r.load(abs, shown, src, true)
}

// isForNode reports whether Node can run a file.
func (r *jsRun) isForNode(abs, shown string, src []byte) bool {
	switch strings.ToLower(filepath.Ext(abs)) {
	case ".json":
		return true
	case ".mjs":
		return false
	case ".js":
		if r.finder.PackageType(abs) == "module" {
			return false
		}
	}
	f := r.parse(abs, shown, src)
	return !f.Types && !f.Modules
}

func (r *jsRun) parse(abs, shown string, src []byte) *jsread.File {
	f := r.parsed[abs]
	if f == nil {
		var err error
		if f, err = jsread.Parse(shown, jsmodule.Text(src)); err != nil {
			panic(err)
		}
		if r.parsed == nil {
			r.parsed = map[string]*jsread.File{}
		}
		r.parsed[abs] = f
	}
	return f
}

// load evaluates a file. shown is its name in errors.
func (r *jsRun) load(abs, shown string, src []byte, byNode bool) *jsModule {
	native := r.nodeOnly || r.reader != nil && r.trying > 0
	if m, ok := r.kept(abs, native)[abs]; ok {
		return m
	}
	stop := jsStop{abs, native, byNode}
	r.stopAgain(stop)
	m, runs, why := r.evaluate(stop, shown, src)
	if why != nil {
		panic(r.stop(stop, why, runs)) // not in a deferred function, where that takes long with Go 1.24
	}
	return m
}

// evaluate does it. If the file stops, why is what stopped it, and runs tells whether it had
// begun to run.
func (r *jsRun) evaluate(file jsStop, shown string, src []byte) (m *jsModule, runs bool, why any) {
	abs, native, byNode := file.file, file.native, file.byNode
	modules := r.kept(abs, native)
	r.depth++
	done := false
	defer func() {
		r.left()
		if done {
			return
		}
		delete(modules, abs) // the next require() runs it again
		switch e := recover().(type) {
		case *UnsupportedError, *posError, *jsread.Error, needsLoader:
			why = e
		default:
			panic(e)
		}
	}()
	exports := ownObj()
	m = &jsModule{run: r, path: abs, module: ownObj("exports", exports), exports: exports, byNode: byNode, native: native}
	modules[abs] = m
	if native {
		r.ran = append(r.ran, abs)
	}
	if strings.EqualFold(filepath.Ext(abs), ".json") {
		m.json, done = r.jsonFile(shown, src), true
		return m, false, nil
	}
	f := r.parse(abs, shown, src)
	m.file = f
	for _, k := range []string{"children", "constructor", "filename", "id", "isPreloading", "loaded", "parent", "path", "paths"} {
		m.module.put(k, &jsGetter{m: m, no: "module." + k}, hidden)
	}
	m.module.put("require", &jsNative{name: "module.require", partly: true, call: m.requireFunction().call}, hidden)
	m.isES, m.unsure = m.native && (f.Modules || r.isESFile(abs)), r.unsure[abs]
	m.saysES = r.reader != nil && jsmodule.SaysES(src)
	m.babel = bytes.Contains(src, []byte("import.meta"))
	m.strictFile = f.Strict || !byNode || m.isES
	m.scope, m.where, m.sites = m.fileScope(), make([]jsWhere, f.Numbers), make([]jsSite, f.Calls)
	if byNode && !m.isES {
		m.scope.call.this = exports
	}
	m.esm = m.isES || slices.ContainsFunc(f.Body, isExport)
	if m.esm {
		exports.put("__esModule", true, hidden|readOnly|permanent)
		m.declareExports(f.Body)
	}
	m.names = exports.Len()
	m.hoist(m.scope)
	runs = true
	m.run.exec(m, m.scope, f.Body)
	m.done, done = true, true
	if m.isCulori(src) {
		m.culoriInGo()
	}
	if m.esm && !m.mixed() {
		for range r.all(exports) { // finds names that are not defined
		}
	}
	return m, true, nil
}

func isExport(s jsread.Stmt) bool {
	switch d := s.(type) {
	case *jsread.ExportNames, *jsread.ExportDefault:
		return true
	case *jsread.VarDecl:
		return d.Export
	case *jsread.FuncDecl:
		return d.Export
	}
	return false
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

// declareExports gives the exports of a file their names. A value is that of the
// variable when somebody reads it, as in Node. For what a file passes on, Tailwind's
// loader takes the place where the file it is from is first imported: names, then
// "* as name", then "*".
func (m *jsModule) declareExports(body []jsread.Stmt) {
	rank := func(d *jsread.ExportNames) int {
		switch {
		case isExportAll(d):
			return 2
		case len(d.Names) == 1 && d.Names[0].Name == "*":
			return 1
		}
		return 0
	}
	imported := map[string]bool{}
	for i, s := range body {
		if d, ok := s.(*jsread.Import); ok && (m.native || !hasNames(d)) {
			m.declareImport(m.scope, d) // the files run in the order of the statements
		}
		if from := importedFile(s); from != "" && !imported[from] {
			imported[from] = true
			var found []*jsread.ExportNames
			for _, s := range body[i:] {
				if d, ok := s.(*jsread.ExportNames); ok && d.From == from {
					found = append(found, d)
				}
			}
			slices.SortStableFunc(found, func(a, b *jsread.ExportNames) int { return rank(a) - rank(b) })
			for _, d := range found {
				m.passOn(d)
			}
		}
		switch d := s.(type) {
		case *jsread.ExportNames:
			if d.From == "" {
				for _, n := range d.Names {
					m.export(n.Local, n.Name, d.At)
				}
			}
		case *jsread.VarDecl:
			if d.Export {
				for _, n := range d.Target.Names() {
					m.export(n, n, d.At)
				}
			}
		case *jsread.FuncDecl:
			if d.Export {
				m.export(d.Func.Name, d.Func.Name, d.At)
			}
		case *jsread.ExportDefault:
			m.exports.Set("default", nil)
		}
	}
	if m.run.reader != nil {
		m.passOnAll(body)
	}
}

// isExportAll reports whether d is `export * from`, without a name.
func isExportAll(d *jsread.ExportNames) bool {
	return len(d.Names) == 1 && d.Names[0] == jsread.ImportName{Name: "*", Local: "*"}
}

// export makes a variable of the file an export.
func (m *jsModule) export(name, variable string, at jsread.At) {
	m.exports.put(name, &jsGetter{of: func() any {
		if v := m.scope.get(variable); !m.done && (v == nil || v.state == isUnready) {
			return nil // not yet, for files that import each other
		}
		return m.lookup(m.scope, &jsread.Ident{At: at, Name: variable})
	}}, 0)
}

// passOn is `export ... from`.
func (m *jsModule) passOn(d *jsread.ExportNames) {
	r, from := m.run, m.importModule(d.From, d)
	for _, n := range d.Names {
		if n.Name != "*" {
			from.find(m, n.Name, d)
		}
		switch {
		case n.Name != "*":
			m.exports.put(n.Local, &jsGetter{of: func() any { return from.member(m, n.Name, d) }}, 0)
			continue
		case n.Local != "*":
			m.exports.Set(n.Local, from.namespace(m, d))
			continue
		case r.reader != nil:
			continue // see passOnAll
		}
		all, ok := from.namespace(m, d).(*Obj)
		if !ok {
			m.unsupported(d, "passing on "+d.From)
		}
		for _, k := range slices.Clone(all.names) {
			if k != "default" && k != "__esModule" && !m.exports.Has(k) {
				m.exports.put(k, &jsGetter{of: func() any { return r.get(all, k) }}, 0)
			}
		}
	}
}

// exported is what the file exports, without anything that jiti makes of it.
func (m *jsModule) exported() any {
	if m.file == nil {
		return m.json
	}
	exports := m.module.lookup("exports")
	if m.esm && exports == any(m.exports) && m.mixed() {
		m.unsupported(jsread.At(0), "a file with exports of two kinds")
	}
	return exports
}

// mixed reports whether a file with export statements also gave exports.x a value, or
// replaced module.exports.
func (m *jsModule) mixed() bool {
	return m.module.lookup("exports") != any(m.exports) || m.exports.Len() != m.names
}

// interop is what jiti makes of the exports of a module with a default export: that
// export, which gets the others as properties too, and itself as one that is not
// listed. Neither is one here that holds an object which is the default export, as in
// `export const colors = {...}; export default colors`: such colors would be in
// themselves, and stop Tailwind. Later versions of Node load most of these files without
// jiti.
func (m *jsModule) interop(at jsread.Node, exports any) any {
	r := m.run
	o, ok := exports.(*Obj)
	if !ok {
		return exports
	}
	def := r.get(o, "default")
	switch def.(type) {
	case nil, jsread.Null:
		return exports
	case string, float64, bool, jsSymbol:
		return def
	}
	if d, ok := def.(*Obj); ok && d.js != nil && d.js.frozen {
		return def
	}
	keys := o.keys()
	if slices.Contains(keys, "default") {
		keys = slices.Concat([]string{"default"}, keys) // before the others, which can be made of it
	}
	for _, k := range keys {
		if _, _, ok := m.own(at, def, k); ok || m.inherits(at, def, k) {
			continue
		}
		props := r.addProps(def)
		if d, ok := def.(*Obj); props == nil || ok && !d.own {
			m.unsupported(at, "the default export of a file, which is not its own object,")
		}
		attrs := readOnly
		if k == "default" {
			attrs |= hidden | permanent
		} else if !isFunction(def) && r.exportHolds(o, k, def) {
			attrs |= hidden
		}
		props.put(k, &jsGetter{of: func() any { return r.get(o, k) }}, attrs)
	}
	return def
}

// exportHolds reports whether an export has the value def in it.
func (r *jsRun) exportHolds(exports *Obj, name string, def any) (yes bool) {
	level := r.level
	defer func() {
		switch e := recover().(type) {
		case nil:
		case *posError, *UnsupportedError: // that matters once somebody uses the export
			yes, r.level = false, level
		default:
			panic(e)
		}
	}()
	return holds(r.get(exports, name), identity(def), map[any]bool{})
}

// holds reports whether the object is v, or in it. It does not run accessors.
func holds(v, object any, seen map[any]bool) bool {
	key := identity(v)
	if key == nil || seen[key] {
		return false
	}
	if key == object {
		return true
	}
	seen[key] = true
	switch v.(type) {
	case *Obj, *jsList, []any:
		for _, kv := range forIn(v) {
			if holds(kv.v, object, seen) { // a *jsGetter has no identity
				return true
			}
		}
	}
	return false
}

// jsImported is a module as an import statement sees it. Tailwind's loader
// turns import statements into require() calls, so what they give is what
// require() returns, with the properties of a default export as names.
type jsImported struct {
	value    any
	commonJS bool // and it's from a file that is not an ES module

	// For a JSReader there are these instead: the exports by name, and what
	// `import *` gives. See imported. A module that is built in has no file.
	file  *jsModule
	names *Obj
	all   any
}

// isES reports whether v says that it is what an ES module exports.
func (r *jsRun) isES(v any) bool {
	p, _ := r.props(v).prop("__esModule")
	return truthy(r.read(v, p))
}

// find stops if Node does not find a name before it runs a file. That is a mistake for
// all versions, or depends on the version.
func (i *jsImported) find(m *jsModule, name string, at jsread.Stmt) {
	if m.native && i.names != nil && !i.names.Has(name) {
		m.notInNode(at, name)
	}
}

// namespace is the value of x in `import * as x`.
func (i *jsImported) namespace(m *jsModule, at jsread.Stmt) any {
	switch {
	case i.all != nil:
		return i.all
	case i.names != nil:
		m.notInNode(at, "*")
	case m.run.isES(i.value) && !i.hasNoDefault(m.run):
		return i.value
	}
	out := NewObj()
	switch x := i.value.(type) {
	case *jsHost:
		for k, v := range x.props.All() {
			out.Set(k, v)
		}
		out.Set("default", x)
		host := &jsHost{name: x.name, props: out, methods: x.methods}
		if x.names != nil {
			host.names = append(slices.Clip(x.names), "default")
		}
		return host
	case *jsNative:
		for k, v := range x.props.All() {
			out.Set(k, v)
		}
		for k, v := range m.run.all(m.run.props(x)) {
			out.Set(k, v)
		}
	default:
		for _, kv := range m.listed(at, x) {
			if g, ok := kv.v.(*jsGetter); !ok || g.no == "" {
				kv.v = m.run.read(x, kv.v)
			}
			out.Set(kv.k, kv.v)
		}
	}
	if m.run.isES(i.value) {
		out.put("__esModule", true, hidden)
		out.put("default", i.value, hidden)
		return out
	}
	out.Set("default", i.value)
	return out
}

// hasNoDefault reports whether the import of a default export gives all that the file exports
// because it has none, although it was compiled from an ES module. This is so in versions of
// Node from 20.19 and 22.12 on. Before, it is undefined, and that is what a config gets here if
// it works with it. If it stops, it runs once more, with r.newer.
func (i *jsImported) hasNoDefault(r *jsRun) bool {
	o, ok := i.value.(*Obj)
	if !ok || !i.commonJS || !r.isES(o) || r.get(o, "default") != nil {
		return false
	}
	r.older = true
	return r.newer
}

// member returns one export; at is where it is imported.
func (i *jsImported) member(m *jsModule, name string, at jsread.Stmt) any {
	switch {
	case i.names.Has(name):
		v := m.run.get(i.names, name)
		if name == "default" && isNullish(v) && !m.native {
			// jiti takes all that the file exports then
			m.unsupported(at, "a file whose default export is "+jsToString(v))
		}
		return v
	case name == moduleExports && !i.file.passesOnModule():
		return i.value // import x = require()
	case name == "default" && i.file != nil && (!i.file.esm || i.file.passesOnModule()):
		m.unsupported(at, fmt.Sprintf("the default export of %s, which depends on the version of Node,", jsmodule.RelPath(i.file.path)))
	case name == "default" && i.file != nil && i.file.done:
		m.failedInNode() // it does not start to run this file then, and jiti has all that the other one exports
		if i.file.native {
			return m.run.namespace(i.names)
		}
		return i.file.exports
	case i.names != nil:
		m.unsupported(at, fmt.Sprintf("an import of %q from a file that does not export it", name))
	}
	// In `export { default } from` Tailwind's loader forgets that all of a CommonJS
	// module is its default export. The compiler that it has for import.meta does not.
	_, passesOn := at.(*jsread.ExportNames)
	if name == "default" && (!m.run.isES(i.value) && (!passesOn || m.babel) || i.hasNoDefault(m.run)) {
		return i.value
	}
	return m.property(i.value, name, at)
}

// importModule finds a module by the name in require() or import.
func (m *jsModule) importModule(name string, at jsread.Node) *jsImported {
	i, port := m.importOther(name, at)
	if i != nil {
		return i
	}
	v, ok := any(port), port != nil
	if !ok {
		v, ok = m.builtin(name)
	}
	if ok {
		if name == dotenvConfig {
			for _, name := range strings.Fields("ENCODING PATH OVERRIDE") {
				m.environment(at, "DOTENV_CONFIG_"+name)
			}
			readDotenv(&jsCall{name: "config", m: m, at: at})
		}
		if !m.byNode && m.run.reader == nil {
			v = m.interop(at, v)
		}
		m.remember(at, v, nil)
		if m.run.reader == nil || isRequire(at) || jsmodule.IsNode(name) {
			return &jsImported{value: v}
		}
		return m.importedBuiltin(name, at, v)
	}
	if jsmodule.IsNode(name) {
		m.unsupported(at, "Node's "+strings.TrimPrefix(name, "node:")+" module")
	}
	return m.importFile(name, at, !jsmodule.IsLocal(name))
}

// importFile finds the file for a name and loads it. For a package as a whole, an error
// about code that can't be read names the package.
func (m *jsModule) importFile(name string, at jsread.Node, asWhole bool) *jsImported {
	file, src := m.findFile(name, at)
	if src == nil {
		m.notFound(name, at)
	}
	loaded := func() *jsModule {
		if asWhole {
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
		return m.run.loadFor(m, name, at, file, src)
	}()
	if m.native {
		return m.importedInNode(name, at, loaded)
	}
	if m.run.reader != nil {
		return m.imported(name, at, loaded)
	}
	i := &jsImported{value: loaded.exported(), commonJS: loaded.file != nil && !loaded.file.Modules}
	switch {
	case m.byNode:
	case loaded.file == nil:
		m.jsonDefault(at, i.value)
	default:
		i.value = m.interop(at, i.value)
	}
	return i
}

// jsonDefault puts what a JSON file has into itself as its default, as jiti does before it
// gives it to anybody.
//
// In Tailwind 4's version of jiti a default that the file has stays. In the one of Tailwind 3
// it does not, so a theme with all that such a file has contains itself, and Tailwind stops.
// A config that stops runs once more, and then the default stays there too, as in later
// versions of Node if the import says with { type: "json" }.
func (m *jsModule) jsonDefault(at jsread.Node, v any) {
	is4 := m.run.reader != nil
	if is4 && !truthy(v) {
		return
	}
	o := m.jsonProps(at, v)
	attrs := o.attrs("default")
	switch _, ok := o.prop("default"); {
	case !ok:
		attrs = hidden | readOnly | permanent
	case is4:
		return
	default:
		if m.run.older = true; m.run.newer {
			return
		}
	}
	o.put("default", v, attrs)
}

// jsonProps is where the properties of what a JSON file has are. jiti stops if it can't have any.
func (m *jsModule) jsonProps(at jsread.Node, v any) *Obj {
	o := m.run.addProps(v)
	if o == nil {
		m.fail(at, "a JSON file with neither an object nor a list in it can't be loaded here")
	}
	return o
}

// notFound stops because no file has this name.
func (m *jsModule) notFound(name string, at jsread.Node) {
	e := m.mistake(at, "cannot find %q", name)
	if !jsmodule.IsLocal(name) && m.run.port(name) == nil {
		e.msg += ": it is not installed"
		if m.run.reader == nil {
			e.msg += ", and not one of the plugins that go4wind has (" + strings.Join(PluginNames(), ", ") + ")"
		}
	}
	e.code, e.atLink = "MODULE_NOT_FOUND", !isRequire(at)
	panic(e)
}

// loadFor loads a file that the file m needs under this name.
func (r *jsRun) loadFor(m *jsModule, name string, at jsread.Node, file string, src []byte) *jsModule {
	shown := r.finder.RelPath(file)
	switch {
	case m.native:
		isES, ok := r.howInNode(file, shown, src)
		switch {
		case isRequire(at):
			ok = r.isForNode(file, shown, src)
		case lacksType(at, file):
			e := m.mistake(at, "Node can't run %q", name)
			e.atLink = true
			panic(e)
		}
		if other := r.kept(file, true)[file]; !ok || isES && other != nil && !other.done {
			m.notInNode(at, name)
		}
		r.trying++
		defer func() { r.trying-- }()
		return r.load(file, shown, src, true)
	case r.reader != nil:
		return m.openForJiti(at, file, shown, src)
	case !m.byNode:
		return r.open(m, name, file, shown, src)
	case r.modules[file] == nil && !r.isForNode(file, shown, src):
		if r.trying > 0 {
			m.reject(at, "Node can't run %q", name)
		}
		// For createRequire() in a file that jiti runs. Later versions of Node can do it.
		return r.load(file, shown, src, false)
	}
	return r.load(file, shown, src, true)
}

// builtin returns the modules go4wind has itself: Tailwind's own, the plugins ported to
// Go, some packages that plugins use, such as lodash and postcss-selector-parser, and of
// Node path, what fs has for reading files, and what ES modules need to do without
// __dirname and require. It has plugins of PostCSS too, which add nothing to a config.
func (m *jsModule) builtin(name string) (any, bool) {
	version := "3"
	if m.run.reader != nil {
		version = "4"
	}
	if m.run.finder.HasOtherTailwind(m.path, name, version) {
		return nil, false
	}
	if strings.TrimSuffix(name, ".js") == daisyuiThemesFile {
		if _, ok := FindPort("daisyui").other(m.run.finder, filepath.Dir(m.path)); ok {
			return nil, false
		}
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
		return &jsNative{name: "resolveConfig", names: strictFunction, call: func(c *jsCall) any {
			o, ok := c.arg(0).(*Obj)
			if !ok {
				c.m.fail(c.at, "resolveConfig() needs a config")
			}
			resolved, err := c.m.run.resolved(o)
			if err != nil {
				c.m.reject(c.at, "%v", err)
			}
			return resolved
		}}, true
	case "fs":
		return m.run.fsModule(), true
	case "path", "path/posix":
		return pathModule, true
	case "url":
		return urlModule, true
	case "util":
		if m.run.util == nil {
			m.run.util = m.run.newUtil()
		}
		return m.run.util, true
	case "module":
		return m.moduleModule(), true
	case "process":
		return m.run.nodeProcess(), true
	case "debug":
		return debugModule, true
	case "dotenv":
		return dotenvModule(), true
	case dotenvConfig:
		return ownObj(), true
	case "picocolors":
		return picocolors, true
	case "postcss":
		return m.postcss()
	case "css-selector-tokenizer", "postcss-js":
		if m.run.finder.Folder(filepath.Dir(m.path), name) != "" {
			return nil, false
		}
		if name == "postcss-js" {
			return m.run.postcssJS(), true
		}
		return selectorTokenizer, true
	case "postcss-selector-parser":
		return m.selectorParser()
	}
	if v, ok := m.lodash(name); ok {
		return v, true
	}
	if jsmodule.IsPostCSSPlugin(name) {
		return &jsNative{name: name, names: strictFunction, call: func(*jsCall) any {
			return NewObj("postcssPlugin", name, "Once", notHere(name))
		}, props: NewObj("postcss", true)}, true
	}
	if port := FindPort(name); port != nil && m.run.reader == nil {
		version := m.run.finder.Version(filepath.Dir(m.path), name)
		return m.run.portValue(name, version, port.inPackageJSON(version)), true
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
	if module == nil {
		return nil, false
	}
	exports, ok := module(name)
	if !ok {
		return nil, false
	}
	v := r.module(name, exports)
	if n, ok := v.(*jsNative); ok {
		n.helper = true
	} else if o, ok := v.(*Obj); ok {
		for _, e := range o.All() {
			if n, ok := e.(*jsNative); ok {
				n.helper = true
			}
		}
	}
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
// default export is that function, with the exports as properties. For Tailwind 3 it
// is what Node gives.
func (r *jsRun) module(name string, exports any) any {
	v, _ := r.convertGo(name, exports)
	o, ok := exports.(*Obj)
	if !ok {
		if f, ok := v.(*jsNative); ok {
			f.names = strictFunction
		}
		return v
	}
	f, ok := o.lookup("default").(JSFunc)
	if ok && (r.reader != nil || name == "mini-svg-data-uri") {
		def := r.native("default", f)
		def.props, _ = v.(*Obj)
		if r.reader == nil {
			def.names, def.props = sloppyFunction, NewObj("toSrcset", def.props.lookup("toSrcset"))
		}
		return def
	}
	if r.reader != nil || !strings.HasPrefix(name, "tailwindcss/lib/") {
		return v
	}
	es := NewObj()
	es.put("__esModule", true, hidden|readOnly|permanent)
	for k, e := range v.(*Obj).All() {
		if f, ok := e.(*jsNative); ok {
			f.names = strictFunction
		}
		es.Set(k, e)
	}
	if name == "tailwindcss/lib/public/colors" {
		colors, _ := r.tailwindModule("tailwindcss/colors")
		es.Set("default", colors)
	}
	return es
}

// pathModule is the part of Node's path module that configs use to build content globs
// and to find files.
var pathModule = func() *jsHost {
	fn := func(name string, f func(c *jsCall, args []string) any) *jsNative {
		return &jsNative{name: name, call: func(c *jsCall) any {
			args := make([]string, len(c.args))
			for i, a := range c.args {
				s, ok := a.(string)
				if !ok {
					c.m.fail(c.at, "path.%s needs strings", name)
				}
				c.m.looks(len(s))
				args[i] = s
			}
			return f(c, args)
		}}
	}
	// first is for a function that takes one path, and calls it with that.
	first := func(name string, f func(p string) any) *jsNative {
		return fn(name, func(c *jsCall, args []string) any {
			if len(args) != 1 {
				c.m.fail(c.at, "path.%s needs one string", name)
			}
			return f(args[0])
		})
	}
	resolved := func(c *jsCall, p string, err error) any {
		if err != nil {
			c.m.fail(c.at, "%v", err)
		}
		return p
	}
	o := NewObj(
		"sep", "/",
		"join", fn("join", func(_ *jsCall, args []string) any { return jsmodule.Join(args...) }),
		"resolve", fn("resolve", func(c *jsCall, args []string) any {
			p, err := jsmodule.Resolve(args...)
			return resolved(c, p, err)
		}),
		"relative", fn("relative", func(c *jsCall, args []string) any {
			if len(args) != 2 {
				c.m.fail(c.at, "path.relative needs two strings")
			}
			p, err := jsmodule.Relative(args[0], args[1])
			return resolved(c, p, err)
		}),
		"basename", fn("basename", func(c *jsCall, args []string) any {
			if len(args) == 0 {
				c.m.fail(c.at, "path.basename needs a string")
			}
			return jsmodule.Basename(args[0], strings.Join(args[1:min(len(args), 2)], ""))
		}),
		"dirname", first("dirname", func(p string) any { return jsmodule.Dirname(p) }),
		"extname", first("extname", func(p string) any { return jsmodule.Extname(p) }),
		"isAbsolute", first("isAbsolute", func(p string) any { return jsmodule.IsAbs(p) }),
		"normalize", first("normalize", func(p string) any { return jsmodule.Normalize(p) }),
		"parse", first("parse", parsePath),
	)
	host := &jsHost{name: "path", props: o, names: strings.Fields(`resolve normalize isAbsolute join relative toNamespacedPath
		dirname basename extname format parse matchesGlob sep delimiter win32 posix _makeLong`)}
	o.Set("posix", host)
	return host
}()

// parsePath is path.parse().
func parsePath(p string) any {
	root, dir := "", jsmodule.Dirname(p)
	if jsmodule.IsAbs(p) {
		root = filepath.ToSlash(filepath.VolumeName(p)) + "/"
	}
	if dir == "." && !strings.Contains(strings.TrimRight(filepath.ToSlash(p), "/"), "/") {
		dir = ""
	}
	base := jsmodule.Basename(p, "")
	ext := jsmodule.Extname(base)
	o := ownObj()
	for _, kv := range [][2]string{{"root", root}, {"dir", dir}, {"base", base}, {"ext", ext}, {"name", strings.TrimSuffix(base, ext)}} {
		o.Set(kv[0], kv[1])
	}
	return o
}

// urlModule is what ES modules use of Node's url module to get their own path.
var urlModule = &jsHost{
	name: "url",
	names: strings.Fields(`Url parse resolve resolveObject format URL URLSearchParams domainToASCII domainToUnicode pathToFileURL
		fileURLToPath fileURLToPathBuffer urlToHttpOptions`),
	props: NewObj(
		"fileURLToPath", &jsNative{name: "fileURLToPath", call: func(c *jsCall) any {
			s, _ := c.arg(0).(string)
			if u, ok := c.arg(0).(*jsHost); ok && u.name == urlName {
				s = *u.text
			}
			p, ok := jsmodule.FilePath(s)
			if !ok {
				c.m.fail(c.at, "fileURLToPath needs the URL of a file")
			}
			return p
		}},
		"pathToFileURL", &jsNative{name: "pathToFileURL", call: func(c *jsCall) any {
			s, ok := c.arg(0).(string)
			if !ok {
				c.m.fail(c.at, "pathToFileURL needs a path")
			}
			href, err := jsmodule.PathToFileURL(s)
			if err != nil {
				c.m.reject(c.at, "%v", err)
			}
			return fileURL(href)
		}},
	),
}

// urlName is the name of the jsHost that is the URL of a file.
const urlName = "the URL"

func fileURL(href string) *jsHost {
	return &jsHost{name: urlName, text: &href, props: NewObj("href", href, "pathname", strings.TrimPrefix(href, "file://"), "protocol", "file:"),
		methods: func(name string) func(c *jsCall) any {
			if name != "toString" && name != "toJSON" {
				return nil
			}
			return func(c *jsCall) any { return href }
		}}
}

// besideFile matches the paths for which new URL() is simple.
var besideFile = lazyregexp.New(`^[\w.@+~-][\w ./@+~-]*$`)

// newURL is new URL() for a file next to another one, or for a folder: new URL("./icons",
// import.meta.url). Compilers also write new URL("file:" + __filename) for
// import.meta.url.
func newURL(c *jsCall) any {
	ref, base := c.str(0), ""
	if path, ok := strings.CutPrefix(ref, "file:"); ok && len(c.args) == 1 {
		if href, ok := jsmodule.NewURL(path); ok {
			return fileURL(href)
		}
	}
	if c.arg(1) != nil {
		base = c.str(1)
	}
	from, err := url.Parse(base)
	if err != nil || from.Scheme != "file" || !besideFile.MatchString(ref) {
		c.m.unsupported(c.at, "new URL() of something other than a file next to this one")
	}
	return fileURL(from.ResolveReference(&url.URL{Path: ref}).String())
}

// debugModule is the package debug. With it a program tells what it does on the terminal,
// when the environment variable DEBUG asks for that. Here it never does, like
// console.log().
var debugModule = func() *jsNative {
	var logger func(*jsCall) any
	logger = func(*jsCall) any {
		return &jsNative{name: "debug", partly: true, call: func(*jsCall) any { return nil },
			props: NewObj("extend", &jsNative{name: "extend", names: strictFunction, call: logger})}
	}
	create := &jsNative{name: "createDebug", names: sloppyFunction, call: logger}
	create.props = NewObj("debug", create, "default", create)
	for _, name := range strings.Fields("coerce disable enable enabled humanize destroy init log formatArgs save load useColors") {
		create.props.Set(name, notHere("debug."+name))
	}
	for _, name := range strings.Fields("colors inspectOpts names skips formatters") {
		create.props.Set(name, &jsHost{name: "debug." + name})
	}
	create.props.Set("selectColor", notHere("debug.selectColor"))
	create.props.Set("namespaces", nil)
	return create
}()

// picocolors is the package picocolors, which colors what a program writes on the
// terminal. Here it never does, as in Node when the terminal has no colors.
var picocolors = func() *Obj {
	o := NewObj("isColorSupported", false, "createColors", notHere("picocolors.createColors"))
	for _, name := range strings.Fields(`reset bold dim italic underline inverse hidden strikethrough black red green yellow blue magenta
		cyan white gray bgBlack bgRed bgGreen bgYellow bgBlue bgMagenta bgCyan bgWhite blackBright redBright greenBright yellowBright
		blueBright magentaBright cyanBright whiteBright bgBlackBright bgRedBright bgGreenBright bgYellowBright bgBlueBright
		bgMagentaBright bgCyanBright bgWhiteBright`) {
		o.Set(name, &jsNative{name: "String", partly: true, call: func(c *jsCall) any { return c.str(0) }})
	}
	return o
}()

// selectorTokenizer is the package css-selector-tokenizer where it is not installed. Some
// plugins, such as daisyUI 4, load it for an option that few projects use.
var selectorTokenizer = NewObj("parse", notHere("css-selector-tokenizer.parse"), "stringify", notHere("css-selector-tokenizer.stringify"),
	"parseValues", notHere("css-selector-tokenizer.parseValues"), "stringifyValues", notHere("css-selector-tokenizer.stringifyValues"))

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
		if m.run.reader == nil && !m.byNode {
			own := *m // it is Node's require(), also when jiti runs the file
			own.byNode = true
			return own.newRequire()
		}
		return m.newRequire()
	}})}
}

// requireFunction is require() as a value, with what else it has.
func (m *jsModule) requireFunction() *jsNative {
	if m.require == nil {
		m.require = m.newRequire()
	}
	return m.require
}

func (m *jsModule) newRequire() *jsNative {
	return &jsNative{name: "require", partly: true,
		call: func(c *jsCall) any {
			defer m.run.afterRequire(len(m.run.ran))
			name, at := m.required(c)
			return m.importModule(name, at).value
		},
		props: NewObj("resolve", &jsNative{name: "resolve", partly: true, call: func(c *jsCall) any {
			name, at := m.required(c)
			return m.resolve(name, at, c.arg(1), true)
		}}),
	}
}

// afterRequire, deferred in require(), lets a try statement catch what has stopped an import
// statement in the file. ran is how many files Node had run before.
func (r *jsRun) afterRequire(ran int) {
	e := recover()
	if e, ok := e.(*posError); ok && e.byFile {
		r.unlink(e, ran)
		e.final, e.byFile, e.atLink = false, false, false
	}
	if e != nil {
		panic(e)
	}
}

// required returns the name of the module that require() is called for, and the place.
// Another file can call it too, and a place in that one says nothing here.
func (m *jsModule) required(c *jsCall) (string, jsread.Node) {
	at := c.at
	if c.m == nil || c.m.path != m.path || !isRequire(at) {
		at = &jsread.Call{Fn: &jsread.Ident{Name: c.name}}
	}
	name, ok := c.arg(0).(string)
	if !ok {
		m.fail(at, "%s needs the name of a module", c.name)
	}
	return name, at
}

// resolve finds the file for the name of a module, as require.resolve() and
// import.meta.resolve() do. options can say where to begin.
func (m *jsModule) resolve(name string, at jsread.Node, options any, isCall bool) string {
	if isCall && jsmodule.IsNode(name) {
		return name
	}
	dirs := []string{filepath.Dir(m.path)}
	if o, ok := options.(*Obj); ok {
		if paths, isList := listOf(m.property(o, "paths", at)); isList {
			dirs = nil
			for _, p := range paths {
				dir, err := jsmodule.Resolve(m.str(at, p))
				if err != nil {
					m.reject(at, "%v", err)
				}
				dirs = append(dirs, filepath.FromSlash(dir))
			}
		}
	}
	for _, dir := range dirs {
		if file, src, _ := m.findIn(dir, name, at, isCall); src != nil {
			return filepath.ToSlash(file)
		}
	}
	files := m.run.finder
	if m.run.reader == nil && len(dirs) > 0 {
		if file, ok := files.BaseStyles(dirs[0], name); ok {
			return filepath.ToSlash(file)
		}
	}
	// Node has a URL for a missing file too, unless the whole package is missing.
	if _, ok := m.builtin(name); ok || !isCall && (jsmodule.IsLocal(name) || files.HasPackage(dirs[0], name)) {
		m.unsupported(at, fmt.Sprintf("the place of %q, which is missing,", name))
	}
	m.notFound(name, at)
	return ""
}
