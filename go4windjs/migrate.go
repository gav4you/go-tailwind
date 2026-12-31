package go4windjs

// From a config that runs code to one that go4wind reads without an engine. The
// file stays as it is, with its names, comments and imports, except where go4wind
// can't read it: there an expression is replaced by the value that it has when
// the config runs. Which ones that are is found by trying: each is read the way
// go4wind does and compared with what the engine made of it, from the config as a
// whole down to its parts.

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/internal/crash"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/tailwind"
)

// Migration is a config that go4wind reads without an engine.
type Migration struct {
	// Config is the text of the file. It belongs in the directory of the old
	// one, from where it imports the project's other files.
	Config string
	// Changed is false when go4wind could read the old one already.
	Changed bool
	// Notes say what the new config does not do like the old one, or which
	// packages from npm it still needs, and which line of the old one this is
	// about.
	Notes []string

	file     string
	packages folders // that it needs
}

// Migrate runs a config file and returns it as go4wind can read it without an
// engine. A plugin from a package is written out as what it adds for this project,
// so that the package isn't needed any more. If that can't be done in full, the
// plugin stays when go4wind can read its code, and a note names the packages that
// the new config needs in node_modules.
func Migrate(name string) (*Migration, error) {
	m, err := migrate(name, false)
	if err == errChanges {
		return migrate(name, true)
	}
	return m, err
}

// migrate does it. If it is plain, what plugins change in the config only gets a note.
func migrate(name string, plain bool) (m *Migration, err error) {
	g := &migration{name: name, plain: plain, files: map[string]fileRead{}, places: map[*goja.Object]place{}, done: map[*goja.Object]bool{}}
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	g.file = jsmodule.RealPath(abs) // which the config itself sees
	src, err := jsmodule.FromDisk(g.file)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(filepath.Ext(name), ".json") {
		return &Migration{Config: string(src), file: g.file}, nil // it runs no code
	}
	g.src = strings.ReplaceAll(string(src), "\r\n", "\n")
	g.style = styleOf(g.src)
	if err := g.run(); err != nil {
		same := &Migration{Config: string(src), file: g.file}
		if _, failed := same.ReadConfig("", g.read); failed == nil && g.e != nil && g.e.missing {
			return same, nil // it uses a package that go4wind has itself
		}
		return nil, err
	}
	defer func() {
		switch r := crash.Keep(recover()).(type) {
		case nil:
		case *crash.Crash:
			err = crash.Error(r)
		case error:
			err = r
		}
	}()
	m = g.migrate()
	if m.Changed && g.lacking != nil {
		return nil, g.lacking
	}
	if g.src != string(src) {
		m.Config = strings.ReplaceAll(m.Config, "\n", "\r\n")
	}
	return m, nil
}

type migration struct {
	name, file string // the path of the config, and the absolute one
	src        string
	style      style
	plain      bool

	e        *engine
	config   *goja.Object
	cfg      *tailwind.Config               // the config resolved
	asRead   *tailwind.Config               // the same as go4wind reads it, while all of it is compared
	theme    func(path string, def any) any // theme() in a section of it
	places   map[*goja.Object]place         // of the objects in the config
	loaded   []*snapshot                    // the objects of the file, which plugins can change
	themes   []themeValue                   // what theme() gave the plugin that is being written
	ran      []ranPlugin                    // the plugins of the config, in their order
	among    int                            // the place of the plugin that is being written, see placeAmong
	changing bool                           // it changes the config
	changer  tailwind.Plugin                // that plugin without its calls, see inPlace
	ended    bool                           // all of the plugins have run
	about    string                         // the comment about the package that this is from
	files    map[string]fileRead
	packages folders // those that the new config can use, see stays
	needed   folders // those of them that are used while a site is tried with them
	tooMuch  string  // why not all ways to write a plugin were tried, see quickNames
	patient  bool    // whether they are

	failure error // why something can't be written
	lacking error // why the engine can't tell what a plugin adds, see needsPostCSS
	leftOut bool  // whether that is so for functions for the content

	stmts   []*statement
	sites   []*site
	origins map[string]jsread.Node  // what the names of the file get their values from
	makers  map[*goja.Object]string // the modules whose functions made what is in the config
	at      int                     // the statement that is being changed
	edits   []edit
	esm     bool           // whether the file is an ES module
	typed   bool           // whether it is TypeScript
	taken   map[string]int // the names in it
	imports []newImport    // for what is written
	// done has the objects whose text can be read now. What replaced a part of
	// one can be not quite the same (see Migration.Notes).
	done map[*goja.Object]bool
}

// statement is a statement of the file.
type statement struct {
	jsread.StmtRange
	names   []string // that it declares
	values  []*site  // of its variables, or what it exports or assigns
	kind    statementKind
	removed bool
}

type statementKind int

const (
	other     statementKind = iota
	variables               // that no longer exist when their value can't be written
	hoisted                 // a function, import or type: can be used before
	export
)

// site is an expression that runs once, when the file does.
type site struct {
	jsread.Range
	node  jsread.Node
	of    *site   // the one around it
	parts []*site // in it
	// spread is where the dots are for the X in ...X, or -1.
	spread int
	value  goja.Value // nil when it did not run
	first  goja.Value // a copy of the value as it was then
}

// edit is new text for a part of the file.
type edit struct {
	start, end int
	text       any // see layout.go
}

// ---- running the config ----

const siteFunc = "__go4windjs_site"

// run runs the config and keeps what its expressions gave.
func (g *migration) run() error {
	_, newer, err := readConfig(g.name, g.read)
	if err != nil {
		return err // with the places of the file as it is
	}
	src := g.src
	g.esm, g.typed, g.taken = looksES(src), strings.Contains(filepath.Ext(g.file), "ts"), g.namesIn(src)
	if f, layout, err := jsread.ParseLayout(g.name, g.src); err == nil {
		g.setStatements(f, layout)
		var top []*site
		for _, st := range g.stmts {
			top = append(top, st.values...)
		}
		src = g.instrumented(0, len(g.src), top)
	}
	g.e = newEngine(g.read)
	g.e.ownPlugins, g.e.watch, g.e.newer = true, ignoreCalls, newer
	g.e.handlers = map[*tailwind.PluginDef]goja.Value{}
	set(g.e.vm.GlobalObject(), siteFunc, func(c goja.FunctionCall) goja.Value {
		s := g.sites[c.Argument(0).ToInteger()]
		s.value = c.Argument(1)
		if !isImport(s.node) {
			s.first = g.copy(s.value)
		}
		return s.value
	})
	return catch(func() {
		g.e.run(func() {
			exports := g.e.main(g.file, []byte(src))
			g.keep()
			g.makers = map[*goja.Object]string{}
			for _, s := range g.sites {
				if o, ok := s.value.(*goja.Object); ok {
					if file := g.madeBy(s.node); file != "" {
						g.makers[o] = file
					}
				}
			}
			for _, s := range g.sites {
				if s.first != nil && !equalValues(s.first, s.value) {
					s.value = s.first // later statements change it again
				}
			}
			g.config = exports.(*goja.Object)
			g.place(g.config, inConfig)
		})
		// A section of the theme that keeps what Tailwind calls it with.
		keep := tailwind.ConfigFunc(func(a *tailwind.FuncArgs) any { g.theme = a.Theme; return nil })
		probe := &tailwind.PluginDef{Config: tailwind.NewObj("theme", tailwind.NewObj("extend", tailwind.NewObj("(go4windjs)", keep)))}
		var user *tailwind.Obj
		g.e.run(func() { user = g.e.config(g.config) })
		_, err := tailwind.ResolveConfigFile(g.name, user, probe)
		if err == nil {
			g.cfg, err = tailwind.ResolveConfigFile(g.name, user) // without the probe, which a plugin can see
		}
		if err != nil {
			panic(err)
		}
	})
}

type fileRead struct {
	data []byte
	err  error
}

// read reads a file once.
func (g *migration) read(name string) ([]byte, error) {
	f, ok := g.files[name]
	if !ok {
		f.data, f.err = jsmodule.FromDisk(name)
		g.files[name] = f
	}
	return f.data, f.err
}

// catch returns the error with which f stops.
func catch(f func()) (err error) {
	defer func() {
		r := recover()
		if _, ok := r.(runtime.Error); ok {
			panic(r)
		}
		if e, ok := r.(error); ok {
			err = e
		} else if r != nil {
			panic(r)
		}
	}()
	f()
	return nil
}

// try runs f, which uses values of the engine.
func (g *migration) try(f func()) error { return catch(func() { g.e.run(f) }) }

// copy returns v with copies of the lists and objects in it that are just data,
// or nil when that is too much.
func (g *migration) copy(v goja.Value) goja.Value {
	left := 20000
	var copied func(v goja.Value) goja.Value
	copied = func(v goja.Value) goja.Value {
		o, ok := v.(*goja.Object)
		if !ok || !isData(o) {
			return v
		}
		to := g.e.vm.NewObject()
		if o.ClassName() == "Array" {
			to = g.e.vm.NewArray()
		}
		for _, k := range o.Keys() {
			if left--; left < 0 {
				break
			}
			set(to, k, copied(o.Get(k)))
		}
		return to
	}
	if c := copied(v); left >= 0 {
		return c
	}
	return nil
}

// isData reports whether o is a list or an object without a class of its own.
func isData(o *goja.Object) bool {
	if isFunction(o) {
		return false
	}
	switch proto := o.Prototype(); o.ClassName() {
	case "Array":
		return true
	case "Object":
		return proto == nil || proto.Prototype() == nil
	}
	return false
}

// equalValues compares a copy with what it was made of.
func equalValues(first, v goja.Value) bool {
	a, ok1 := first.(*goja.Object)
	b, ok2 := v.(*goja.Object)
	if !ok1 || !ok2 || !isData(a) {
		return first.StrictEquals(v) || first.SameAs(v)
	}
	if !isData(b) || !slices.Equal(a.Keys(), b.Keys()) {
		return false
	}
	return !slices.ContainsFunc(a.Keys(), func(k string) bool { return !equalValues(a.Get(k), b.Get(k)) })
}

func (g *migration) setStatements(f *jsread.File, layout *jsread.Layout) {
	g.origins = map[string]jsread.Node{}
	from := func(n jsread.Node, names ...string) {
		for _, name := range names {
			g.origins[name] = n
		}
	}
	for _, r := range layout.Stmts {
		st := &statement{StmtRange: r, kind: other}
		if len(r.Stmts) == 0 {
			st.kind = hoisted
		}
		for _, s := range r.Stmts {
			var value jsread.Node
			switch d := s.(type) {
			case *jsread.VarDecl:
				st.kind = variables
				st.names = append(st.names, d.Target.Names()...)
				value = d.Init
				from(d.Init, d.Target.Names()...)
			case *jsread.FuncDecl:
				st.kind = hoisted
				st.names = append(st.names, d.Func.Name)
			case *jsread.Import:
				st.kind = hoisted
				for _, n := range append([]jsread.ImportName{{Local: d.Default}, {Local: d.Namespace}}, d.Names...) {
					if n.Local != "" {
						st.names = append(st.names, n.Local)
						from(&jsread.Call{Fn: &jsread.Ident{Name: "require"}, Args: []jsread.Node{&jsread.Literal{Value: d.From}}}, n.Local)
					}
				}
			case *jsread.ExportDefault:
				st.kind = export
				value = d.X
			case *jsread.ExportNames:
				st.kind = export
			case *jsread.ExprStmt:
				if a, ok := d.X.(*jsread.Assign); ok {
					value = a.Value
				}
			}
			if value != nil {
				if s := g.newSite(layout, value, nil); s != nil {
					st.values = append(st.values, s)
				}
			}
		}
		g.stmts = append(g.stmts, st)
	}
}

func (g *migration) newSite(layout *jsread.Layout, n jsread.Node, of *site) *site {
	r, ok := layout.Exprs[n]
	if !ok {
		return nil
	}
	s := &site{Range: r, node: n, of: of, spread: -1}
	g.sites = append(g.sites, s)
	part := func(n jsread.Node) *site {
		if n == nil {
			return nil
		}
		p := g.newSite(layout, n, s)
		if p != nil {
			s.parts = append(s.parts, p)
		}
		return p
	}
	item := func(n jsread.Node) {
		if x, ok := n.(*jsread.Spread); !ok {
			part(n)
		} else if p := part(x.X); p != nil {
			p.spread = int(x.At)
		}
	}
	switch x := n.(type) {
	case *jsread.Object:
		for _, prop := range x.Props {
			if p := part(prop.Value); p != nil && prop.Spread {
				p.spread = p.Prop
			}
		}
	case *jsread.Array:
		for _, n := range x.Elems {
			item(n)
		}
	case *jsread.Call:
		if f, ok := x.Fn.(*jsread.Member); ok && f.Name == "fromEntries" {
			break // what it returns is easier to read than a list of its entries
		}
		for _, n := range x.Args {
			item(n)
		}
	case *jsread.Cond:
		part(x.Then)
		part(x.Else)
	}
	return s
}

// instrumented is a part of the file with calls that keep the value of each
// site.
func (g *migration) instrumented(from, to int, sites []*site) string {
	var b strings.Builder
	for _, s := range sites {
		b.WriteString(g.src[from:s.Start])
		text := g.instrumented(s.Start, s.End, s.parts)
		if s.Key != "" {
			b.WriteString(s.Key + ":")
			text = s.alone(text)
		}
		fmt.Fprintf(&b, "%s(%d,%s)", siteFunc, slices.Index(g.sites, s), text)
		from = s.End
	}
	b.WriteString(g.src[from:to])
	return b.String()
}

// alone is the expression for a site whose text is that of a property.
func (s *site) alone(text string) string {
	if _, ok := s.node.(*jsread.Ident); ok || s.Key == "" {
		return text // { a }
	}
	if strings.HasPrefix(s.Key, "[") {
		return "Object.values({ " + text + " })[0]"
	}
	name := s.Key
	if identifier.MatchString(name) {
		name = "'" + name + "'"
	}
	return "({ " + text + " })[" + name + "]"
}

// ---- places in a config ----

// place is where in a config a value is: the config around it, with @ for the
// value. It decides what the functions in the value are.
type place string

const (
	inConfig    place = "@"
	inPresets   place = "{ presets: @ }"
	inPreset    place = "{ presets: [@] }"
	inPlugins   place = "{ plugins: @ }"
	inPlugin    place = "{ plugins: [@] }"
	inTheme     place = "{ theme: @ }"
	inExtend    place = "{ theme: { extend: @ } }"
	inSection   place = "{ theme: { a: @ } }"        // of the theme
	inColors    place = "{ theme: { a: { b: @ } } }" // in a section, where functions are colours
	inContent   place = "{ content: @ }"
	inOptions   place = "{ content: { options: @ } }"            // as Tailwind 2 had them
	inExtract   place = "{ content: { files: [], extract: @ } }" // or in an extractor of Tailwind 2
	inTransform place = "{ content: { files: [], transform: @ } }"
	inDarkMode  place = "{ darkMode: @ }"
	inDark      place = "{ darkMode: ['variant', @] }" // selectors, or a function for a variant
	elsewhere   place = "{ a: @ }"
	inCall      place = "" // an argument of the plugin API, or what it calls returns
)

// in is the place of a property, or an item, of a value at the place p.
func (p place) in(key string) place {
	switch p {
	case inConfig, inPreset:
		switch key {
		case "presets":
			return inPresets
		case "plugins":
			return inPlugins
		case "theme":
			return inTheme
		case "content", "purge":
			return inContent
		case "darkMode":
			return inDarkMode
		}
	case inDarkMode:
		if key == "1" {
			return inDark
		}
	case inPresets:
		return inPreset
	case inPlugins:
		return inPlugin
	case inPlugin:
		if key == "config" {
			return inConfig
		}
	case inTheme:
		if key == "extend" {
			return inExtend
		}
		return inSection
	case inExtend:
		return inSection
	case inSection, inColors:
		return inColors
	case inContent:
		switch key {
		case "extract":
			return inExtract
		case "transform":
			return inTransform
		case "options":
			return inOptions
		}
	case inOptions:
		if key == "defaultExtractor" || key == "extractors" {
			return inExtract
		}
	case inExtract, inTransform, inCall:
		return p
	}
	return elsewhere
}

// place notes where the objects in a config are.
func (g *migration) place(v goja.Value, p place) {
	o, ok := v.(*goja.Object)
	if !ok || p == elsewhere {
		return
	}
	if _, ok := g.places[o]; ok {
		return
	}
	g.places[o] = p
	if isFunction(o) && p != inPlugin {
		return
	}
	for _, k := range o.Keys() {
		g.place(o.Get(k), p.in(k))
	}
}

// placeOf is where a site's value is in the config.
func (g *migration) placeOf(s *site) place {
	if s.spread >= 0 && s.of != nil {
		return g.placeOf(s.of)
	}
	if o, ok := s.value.(*goja.Object); ok {
		if p, ok := g.places[o]; ok {
			return p
		}
	}
	return elsewhere
}

// ---- changing the file ----

func (g *migration) migrate() *Migration {
	m := &Migration{file: g.file}
	if g.sameAs(g.src, g.config, inConfig) {
		m.Config = g.src
		return m
	}
	fixed := g.fixStatements()
	if fixed {
		g.tidy()
		g.closeGaps()
		g.addImports()
		m.Config, m.packages = g.text(0, len(g.src)), g.packages
		_, err := m.ReadConfig("", g.read)
		fixed = err == nil
	}
	if !fixed {
		g.packages, m.packages = nil, nil
		g.stmts, g.edits, g.taken, g.imports = nil, nil, nil, nil
		g.edits = []edit{{0, len(g.src), g.whole()}}
		m.Config = g.text(0, len(g.src))
	}
	m.Changed = m.Config != g.src
	for _, e := range g.edits {
		where := g.name
		if fixed {
			where = fmt.Sprintf("%s:%d", g.name, 1+strings.Count(g.src[:e.start], "\n"))
		}
		each(e.text, func(x any) {
			n, ok := x.(noted)
			if ok && n.now != nil {
				n.note = n.now(m)
			}
			if note := where + ": " + n.note; n.note != "" && !slices.Contains(m.Notes, note) {
				m.Notes = append(m.Notes, note)
			}
		})
	}
	return m
}

// ReadConfig reads the new config as go4wind does, for go4wind.Options.ReadConfig: it
// has no need to be a file yet, and packages of npm do not exist.
func (m *Migration) ReadConfig(_ string, readFile func(string) ([]byte, error)) (*tailwind.Obj, error) {
	return tailwind.ReadConfigFile(m.file, withoutPackages(m.file, m.Config, m.packages, nil, readFile))
}

// fixStatements makes each statement of the file one that go4wind can read. It
// reports whether that is possible.
func (g *migration) fixStatements() bool {
	exports := false
	for i, st := range g.stmts {
		g.at = i
		if g.isOwnPath(st) && slices.ContainsFunc(st.values, func(s *site) bool { return !g.readable(s.alone(g.text(s.Start, s.End))) }) {
			g.remove(st) // go4wind has these names itself
			continue
		}
		exports = exports || st.kind == export || st.kind == other && len(st.values) > 0
		for _, s := range st.values {
			if g.fix(s) {
				continue
			}
			if st.kind != variables {
				return false
			}
			if len(st.Stmts) > 1 {
				g.edits = append(g.edits, edit{s.Start, s.End, code("undefined")})
				continue
			}
			g.remove(st)
		}
		if st.kind == other && !g.readable("null") {
			return false
		}
	}
	return exports
}

// isOwnPath reports whether a statement declares __filename or __dirname as what
// they are without it in a config: ES modules do that for Node, which has these
// names in other files only.
func (g *migration) isOwnPath(st *statement) bool {
	if len(st.names) == 0 || len(st.names) != len(st.values) {
		return false
	}
	for i, name := range st.names {
		var path string
		switch name {
		case "__filename":
			path = g.file
		case "__dirname":
			path = filepath.Dir(g.file)
		default:
			return false
		}
		if v := st.values[i].value; v == nil || !goja.IsString(v) || filepath.ToSlash(v.String()) != filepath.ToSlash(path) {
			return false
		}
	}
	return true
}

// hasDir reports whether __dirname is the directory of the file in the present
// statement.
func (g *migration) hasDir() bool {
	for i, st := range g.stmts {
		if !st.removed && slices.Contains(st.names, "__dirname") {
			return i < g.at && g.isOwnPath(st)
		}
	}
	return true
}

// fix changes as little as possible of a site for go4wind to read it, and reports
// whether go4wind can now.
func (g *migration) fix(s *site) bool {
	if s.value == nil {
		return true
	}
	o, isObject := s.value.(*goja.Object)
	if isObject && g.done[o] && g.readable(s.alone(g.text(s.Start, s.End))) {
		return true
	}
	if s.of == nil && isImport(s.node) && g.readable(s.alone(g.text(s.Start, s.End))) {
		return true // what it is used for is another matter
	}
	p := g.placeOf(s)
	ok := g.reads(s.alone(g.text(s.Start, s.End)), s.value, p)
	if ok && (p != elsewhere || !isObject) {
		return true
	}
	before, fixed := len(g.edits), true
	for _, part := range s.parts {
		if o, isObject := part.value.(*goja.Object); !ok || isObject && g.holdsPlace(o, 0) {
			fixed = g.fix(part) && fixed
		}
	}
	if !ok && len(g.edits) > before {
		switch s.node.(type) {
		case *jsread.Object, *jsread.Array:
			ok = fixed && g.readable(s.alone(g.text(s.Start, s.End)))
		default:
			ok = g.reads(s.alone(g.text(s.Start, s.End)), s.value, p)
		}
	}
	if !ok {
		parts := slices.Clone(g.edits[before:])
		g.edits = g.edits[:before]
		if isImport(s.node) && s.of == nil {
			return false // its values go where they are used
		}
		if why := g.otherVersion(s.value, p); why != "" && g.stays(s, p, parts, why) {
			g.done[o] = true
			return true
		}
		g.tooMuch = ""
		text, written := g.write(s.value, p)
		why, full := g.inFull(text, written)
		stays := !full && g.stays(s, p, parts, why)
		if !stays && g.tooMuch != "" {
			g.tooMuch, g.patient = "", true
			text, written = g.write(s.value, p)
			g.patient = false
		}
		if stays {
			// with the packages that it uses
		} else if !written {
			return (p == inExtract || p == inTransform) && g.drop(s)
		} else {
			g.replace(s, text)
		}
	} else if len(g.edits) > before && !strings.Contains(g.src[s.Start:s.End], "\n") {
		g.oneLine(s, before)
	}
	if isObject {
		g.done[o] = true
	}
	return true
}

// isImport reports whether n is require('...') or a property of it.
func isImport(n jsread.Node) bool {
	switch x := n.(type) {
	case *jsread.Call:
		f, ok := x.Fn.(*jsread.Ident)
		return ok && f.Name == "require"
	case *jsread.Member:
		return isImport(x.X)
	}
	return false
}

// holdsPlace reports whether an object has a place in the config, or a part of
// it does.
func (g *migration) holdsPlace(o *goja.Object, depth int) bool {
	if _, ok := g.places[o]; ok || depth > 20 {
		return ok
	}
	if isFunction(o) {
		return false
	}
	for _, k := range o.Keys() {
		if v, ok := o.Get(k).(*goja.Object); ok && g.holdsPlace(v, depth+1) {
			return true
		}
	}
	return false
}

// replace puts new text in the place of a site.
func (g *migration) replace(s *site, text any) {
	start := s.Start
	switch {
	case s.Key != "":
		text = inner{object{{code(s.Key), text}}}
	case s.spread >= 0:
		if x, ok := text.(object); ok && !g.repeats(s, x) {
			start, text = s.spread, inner{x}
		} else if x, ok := text.(list); ok {
			start, text = s.spread, inner{x}
		}
	}
	g.edits = append(g.edits, edit{start, s.End, text})
}

// drop leaves the functions for the content out that s is.
func (g *migration) drop(s *site) bool {
	name, _, _ := strings.Cut(g.src[s.Prop:s.End], ":")
	note, ok := readers[strings.Trim(name, " '\"")]
	if s.Key != "" {
		note, ok = readers[s.Key]
	}
	if !ok || s.spread >= 0 {
		return false
	}
	start, end := s.Prop, s.End
	if rest := strings.TrimLeft(g.src[end:], " \t\n"); strings.HasPrefix(rest, ",") {
		end = len(g.src) - len(rest) + 1
		line := strings.LastIndexByte(g.src[:start], '\n') + 1
		after, _, _ := strings.Cut(g.src[end:], "\n")
		if strings.TrimSpace(g.src[line:start]+after) == "" { // it has lines of its own
			start, end = line, end+len(after)+1
		} else {
			end += len(after) - len(strings.TrimLeft(after, " \t"))
		}
	} else if before, ok := strings.CutSuffix(strings.TrimRight(g.src[:start], " \t\n"), ","); ok {
		start = len(before)
	}
	g.edits = append(g.edits, edit{start, end, noted{note: note, of: code("")}})
	g.leftOut = true
	return true
}

// repeats reports whether the object around ...s has a property of x itself.
func (g *migration) repeats(s *site, x object) bool {
	around, ok := s.of.node.(*jsread.Object)
	if !ok {
		return true
	}
	for _, p := range around.Props {
		if slices.ContainsFunc(x, func(q property) bool { return !p.Spread && q.key == str(p.Name) }) {
			return true
		}
	}
	return false
}

// oneLine writes a list, an object or a call that is on one line anew, because
// parts of it that changed can need more lines.
func (g *migration) oneLine(s *site, before int) {
	var parts int
	switch x := s.node.(type) {
	case *jsread.Object:
		parts = len(x.Props)
	case *jsread.Array:
		parts = len(x.Elems)
	case *jsread.Call:
		parts = len(x.Args)
	}
	leftOut := func(e edit) bool { n, ok := e.text.(noted); return ok && n.of == code("") }
	if parts == 0 || len(s.parts) != parts || slices.ContainsFunc(g.edits[before:], leftOut) {
		return
	}
	var items list
	open := 0
	end := -1 // of the part before
	for _, p := range s.parts {
		start := p.Start // of what an edit replaces
		if p.spread >= 0 {
			start = p.spread
		}
		from := start
		if p.Prop > 0 {
			from = p.Prop
		}
		if end < 0 {
			open = strings.LastIndexAny(g.src[:from], "([{")
			end = open + 1
		}
		if strings.Trim(g.src[end:from], ", ") != "" {
			return // a comment
		}
		end = p.End
		var x any
		i := slices.IndexFunc(g.edits[before:], func(e edit) bool { return e.end == p.End && (e.start == start || e.start == p.Start) })
		if i >= 0 {
			x = g.edits[before+i].text
		} else {
			x = code(g.text(p.Start, p.End))
			for _, e := range g.edits[before:] {
				if e.start >= p.Start && e.end <= p.End {
					each(e.text, func(in any) {
						if n, ok := in.(noted); ok {
							n.of = x
							x = n
						}
					})
				}
			}
		}
		if in, ok := x.(inner); ok {
			if o, ok := in.of.(object); ok {
				items = append(items, o.items()...)
			} else {
				items = append(items, in.of.(list)...)
			}
			continue
		}
		switch {
		case p.spread >= 0:
			x = property{nil, x}
		case p.Prop > 0 && p.Key == "":
			key, _, _ := strings.Cut(g.src[p.Prop:p.Start], ":")
			x = property{code(strings.TrimSpace(key)), x}
		}
		items = append(items, x)
	}
	if strings.Trim(g.src[end:s.End-1], ", ") != "" {
		return
	}
	var text any = items
	switch s.node.(type) {
	case *jsread.Object:
		o := make(object, len(items))
		for i, x := range items {
			if p, ok := x.(property); ok {
				o[i] = p
			} else {
				o[i] = property{code(""), x} // a method, or { a }
			}
		}
		text = o
	case *jsread.Call:
		text = call{g.src[s.Start:open], items}
	}
	g.edits = append(g.edits[:before], edit{s.Start, s.End, text})
}

// text is a part of the file with the edits in it.
func (g *migration) text(from, to int) string {
	var in []edit
	for _, e := range g.edits {
		if e.start >= from && e.end <= to {
			in = append(in, e)
		}
	}
	slices.SortStableFunc(in, func(a, b edit) int { return a.start - b.start })
	var b strings.Builder
	for _, e := range in {
		if e.start < from {
			continue // in one that is removed
		}
		b.WriteString(g.src[from:e.start])
		line := g.src[strings.LastIndexByte(g.src[:e.start], '\n')+1 : e.start]
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		b.WriteString(g.style.text(e.text, indent, len(line)))
		from = e.end
	}
	b.WriteString(g.src[from:to])
	return b.String()
}

// ---- reading the file as go4wind does ----

// reads reports whether go4wind reads an expression, at the place p of a config, as
// what v is there.
func (g *migration) reads(text string, v goja.Value, p place) bool {
	return g.sameAs(g.withConfig(text, p), v, p)
}

// sameAs reports whether go4wind reads a config as one that has v at the place p.
func (g *migration) sameAs(src string, v goja.Value, p place) bool {
	var want *tailwind.Obj
	if g.try(func() { want = g.around(v, p) }) != nil {
		return false
	}
	ok := false
	err := catch(func() {
		got, err := g.readConfig(src)
		if err == nil && p == inConfig {
			g.asRead, err = tailwind.ResolveConfigFile(g.name, got)
			defer func() { g.asRead = nil }()
		}
		if err != nil {
			panic(err)
		}
		ok = g.sameConfig(got, want)
	})
	return ok && err == nil
}

// readable reports whether go4wind can read an expression.
func (g *migration) readable(text string) bool {
	_, err := g.readConfig(g.withConfig(text, elsewhere))
	return err == nil
}

// around is the config that p puts around v.
func (g *migration) around(v goja.Value, p place) *tailwind.Obj {
	f, err := g.e.vm.RunString("(v) => (" + strings.Replace(string(p), "@", "v", 1) + ")")
	if err != nil {
		panic(err)
	}
	put, _ := goja.AssertFunction(f)
	return g.e.config(g.e.call(put, v).(*goja.Object))
}

// readConfig reads a config that is in the place of the file.
func (g *migration) readConfig(src string) (*tailwind.Obj, error) {
	return tailwind.ReadConfigFile(g.file, withoutPackages(g.file, src, g.packages, g.needed, g.read))
}

// withConfig is a config with the text at the place p. It has the statements
// before the present one.
func (g *migration) withConfig(text string, p place) string {
	var b strings.Builder
	for _, i := range g.imports {
		b.WriteString(i.text(&g.style))
	}
	for i, st := range g.stmts {
		if !st.removed && st.kind != export && (i < g.at || st.kind == hoisted || i == g.at && len(st.values) == 0) {
			b.WriteString(g.text(st.Start, st.End) + "\n")
		}
	}
	export := "module.exports = "
	if g.esm {
		export = "export default "
	}
	b.WriteString(export + strings.Replace(string(p), "@", "("+text+")", 1))
	return b.String()
}

// withoutPackages reads files where file has the text config and node_modules
// has nothing but these packages. It adds those with a file that is read to used.
func withoutPackages(file, config string, packages, used folders, readFile func(string) ([]byte, error)) func(string) ([]byte, error) {
	if readFile == nil {
		readFile = jsmodule.FromDisk
	}
	return func(name string) ([]byte, error) {
		if name == file {
			return []byte(config), nil
		}
		if !slices.Contains(strings.Split(filepath.ToSlash(name), "/"), "node_modules") {
			return readFile(name)
		}
		dir, ok := packages.has(name)
		if !ok {
			return nil, fs.ErrNotExist
		}
		data, err := readFile(name)
		if used != nil && err == nil {
			used[dir] = true
		}
		return data, err
	}
}

// ---- what nothing uses any more ----

// remove takes a statement out, with the comment that is right before it.
func (g *migration) remove(st *statement) {
	st.removed = true
	start, end := st.Start, st.End
	for {
		line := strings.LastIndexByte(g.src[:max(start-1, 0)], '\n') + 1
		if line == start || !strings.HasPrefix(strings.TrimSpace(g.src[line:start]), "//") {
			break
		}
		start = line
	}
	if start == 0 {
		start = st.Start // that comment is about the file
	}
	if after, _, ok := strings.Cut(g.src[end:], "\n"); ok && strings.TrimSpace(after) == "" {
		end += len(after) + 1
	}
	g.edits = slices.DeleteFunc(g.edits, func(e edit) bool { return e.start >= start && e.end <= end })
	g.edits = append(g.edits, edit{start, end, code("")})
}

// tidy removes the imports, variables and functions of the file that only what
// was replaced has used.
func (g *migration) tidy() {
	if len(g.edits) == 0 {
		return
	}
	old := g.namesIn(g.src)
	for again := true; again; {
		again = false
		all := g.namesIn(g.text(0, len(g.src)))
		for _, st := range g.stmts {
			if st.removed || len(st.names) == 0 || strings.HasPrefix(g.src[st.Start:], "export") {
				continue
			}
			own, oldOwn := g.namesIn(g.text(st.Start, st.End)), g.namesIn(g.src[st.Start:st.End])
			used := func(name string) bool { return all[name]-g.written(name) > own[name] }
			before := func(name string) bool { return old[name] > oldOwn[name] }
			if !slices.ContainsFunc(st.names, used) && slices.ContainsFunc(st.names, before) {
				g.remove(st)
				again = true
				break
			}
		}
	}
}

// closeGaps leaves one empty line where statements were removed, and none at the
// top and at the end.
func (g *migration) closeGaps() {
	slices.SortStableFunc(g.edits, func(a, b edit) int { return a.start - b.start })
	for i, e := range g.edits {
		if e.text != code("") {
			continue
		}
		if e.end == len(g.src) {
			g.edits[i].start = min(len(strings.TrimRight(g.src[:e.start], "\n"))+1, e.start)
			continue
		}
		if before := g.text(0, e.start); before == "" || strings.HasSuffix(before, "\n\n") {
			g.edits[i].end += len(g.src[e.end:]) - len(strings.TrimLeft(g.src[e.end:], "\n"))
		}
	}
}

// addImports puts the new imports that are used below the others.
func (g *migration) addImports() {
	used := g.namesIn(g.text(0, len(g.src)))
	text := g.newImports(func(name string) bool { return used[name] > 0 })
	if text == "" {
		return
	}
	at, below := 0, false
	for i, st := range g.stmts {
		if !st.removed && strings.HasPrefix(g.src[st.Start:], "import") {
			at, below = st.End, true
		} else if i == 0 {
			at = strings.LastIndex(g.src[:st.Start], "\n\n") + 1 // before a comment about it
			if at > 0 {
				at++
			}
		}
	}
	if below {
		text = "\n" + strings.TrimSuffix(text, "\n")
	} else {
		text += "\n"
	}
	g.edits = append([]edit{{at, at, code(text)}}, g.edits...)
}

func (g *migration) newImports(used func(name string) bool) (text string) {
	for _, i := range g.imports {
		if used(i.name) {
			text += i.text(&g.style)
		}
	}
	return text
}

// namesIn counts the names in a part of the file, without those of properties.
func (g *migration) namesIn(text string) map[string]int {
	n := map[string]int{}
	_, layout, _ := jsread.ParseLayout(g.name, text)
	for _, name := range layout.Names {
		n[name]++
	}
	return n
}

// written counts the functions with a name in the new parts of the file.
func (g *migration) written(name string) (n int) {
	for _, e := range g.edits {
		each(e.text, func(x any) {
			if f, ok := x.(function); ok && strings.HasPrefix(f.head, "function "+name+"(") {
				n++
			}
		})
	}
	return n
}

// uses counts how often a name is in the text, in comments and strings too.
func uses(text, name string) (n int) {
	part := func(c byte) bool {
		return c == '$' || c == '_' || c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= 0x80
	}
	for from := 0; ; {
		i := strings.Index(text[from:], name)
		if i < 0 {
			return n
		}
		start, end := from+i, from+i+len(name)
		if (start == 0 || !part(text[start-1])) && (end == len(text) || !part(text[end])) {
			n++
		}
		from = end
	}
}

// whole is the config written anew: just its values, and what the file says
// about itself at the top.
func (g *migration) whole() any {
	g.tooMuch, g.patient = "", true
	text, ok := g.write(g.config, inConfig)
	if !ok {
		if strings.HasPrefix(g.failure.Error(), g.name+":") {
			panic(g.failure) // it has the place in the file
		}
		panic(fmt.Errorf("%s: %w", g.name, g.failure))
	}
	d := document{about: topComment(g.src), esm: g.esm, typed: g.typed, config: text}
	used := g.namesIn("export default " + g.style.text(text, "", 0))
	d.imports = g.newImports(func(name string) bool { return used[name] > 0 })
	return d
}

// topComment is the comment that a file starts with, without a type.
func topComment(src string) string {
	rest := src
	for {
		rest = strings.TrimLeft(rest, " \t\n\ufeff")
		var end int
		switch {
		case strings.HasPrefix(rest, "//"):
			end = strings.Index(rest, "\n")
		case strings.HasPrefix(rest, "/*"):
			end = strings.Index(rest, "*/") + 2
		}
		if end <= 0 || strings.Contains(rest[:end], "@type") {
			return strings.TrimSpace(src[:len(src)-len(rest)])
		}
		rest = rest[end:]
	}
}
