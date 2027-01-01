package tailwind

// The import and export statements of a file: what they give, and when they run the other files.
//
// Node looks at all of these statements before it runs anything, see link. Then it runs what a
// file imports, in the order of the statements, and after that the file. Tailwind's loader makes
// calls of require() out of them. Babel, the compiler of Tailwind 4, puts these before the other
// code of the file too. Sucrase, the one of Tailwind 3, leaves each where the statement was.

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jslink"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
)

// jsSource is another file, as the statements of a file name it. The first of them that the code
// comes to does what all do.
type jsSource struct {
	loads   []func()              // of the import statements
	exports []*jsread.ExportNames // what passes on something from it
	needed  bool                  // it is there for more than names that nothing uses
	done    bool
	passed  []string // the names of what is passed on
}

// declareNames gives a file the names in its import and export statements, before any other file
// runs that can ask for them.
func (m *jsModule) declareNames(body []jsread.Stmt) {
	m.sources = map[string]*jsSource{}
	source := func(name string) *jsSource {
		if m.sources[name] == nil {
			m.sources[name] = &jsSource{}
		}
		return m.sources[name]
	}
	for _, s := range body {
		switch d := s.(type) {
		case *jsread.Import:
			if load := m.declareImport(d); !d.Requires {
				from := source(d.From)
				from.loads, from.needed = append(from.loads, load), from.needed || d.Used || len(d.Locals()) == 0
			}
		case *jsread.ExportNames:
			if d.From != "" {
				from := source(d.From)
				from.exports, from.needed = append(from.exports, d), from.needed || len(d.Names) > 0
				continue
			}
			for _, n := range d.Names {
				switch {
				case m.scope.get(n.Name) != nil:
					m.export(n.Local, n.Name, d.At)
				case m.native || m.babel:
					m.fail(d, "%s is not defined", n.Name)
				} // Sucrase takes it for a type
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
			if m.native {
				m.exports.put("default", &jsGetter{of: func() any { panic(m.mistake(d, "the default export is used before the file has run")) }}, 0)
			}
		}
	}
}

// export makes a variable of the file an export. If files import each other, one can ask for it
// before the other has run. That is a mistake in Node, and undefined with Tailwind's loader.
func (m *jsModule) export(name, variable string, at jsread.At) {
	m.exports.put(name, &jsGetter{of: func() any {
		if v := m.scope.get(variable); !m.done && !m.native && (v == nil || v.state == isUnready) {
			return nil
		}
		return m.lookup(m.scope, &jsread.Ident{At: at, Name: variable})
	}}, 0)
}

// declareImport gives a file the names in an import statement. load runs what it imports. Before
// that, somebody who asks for one of the names does so.
func (m *jsModule) declareImport(d *jsread.Import) (load func()) {
	var from *jsImported
	var needsEngine *UnsupportedError
	get := func() *jsImported {
		if needsEngine != nil {
			panic(needsEngine)
		}
		if from == nil {
			defer func() {
				e := recover()
				if e, ok := e.(*posError); ok && !e.final {
					e.final, e.byFile = true, true // this file has not begun to run, so nothing in it can catch that
				}
				if e != nil {
					panic(e)
				}
			}()
			from = m.importModule(d.From, d)
		}
		return from
	}
	declare := func(name string, of func() any) { *m.scope.get(name) = jsVar{of, isImport} }
	declareExport := func(name, export string) {
		declare(name, func() any { return get().member(m, export, d) })
		if m.run.reader == nil || m.native {
			m.scope.get(name).state = isLive
		}
	}
	if d.Default != "" {
		declareExport(d.Default, "default")
	}
	if d.Namespace != "" {
		declare(d.Namespace, func() any { return get().namespace(m, d) })
	}
	for _, n := range d.Names {
		declareExport(n.Local, n.Name)
	}
	return func() {
		if len(d.Locals()) == 0 {
			get()
			return
		}
		// If a file can't be read without an engine, that only matters once somebody uses what it exports
		needsEngine = m.later(func() { get() })
		if v := m.scope.get(d.Namespace); v != nil && !m.native {
			_ = m.later(func() { m.readVar(d, d.Namespace, v) }) // it may be a copy, which later changes don't reach
		}
	}
}

// importAll runs the files that a file names, where that comes before the code of the file.
func (m *jsModule) importAll(body []jsread.Stmt) {
	for _, s := range body {
		if d, ok := s.(*jsread.Import); !ok || !d.Requires {
			m.importAt(s)
		}
	}
	if m.run.reader != nil {
		m.passOnAll(body)
		m.names = m.exports.Len()
	}
}

// importAt does what a statement does that names another file, when the code comes to it.
func (m *jsModule) importAt(s jsread.Stmt) {
	name := jslink.From(s)
	if name == "" {
		return
	}
	if d, ok := s.(*jsread.Import); ok && d.Requires {
		if x := d.Names[0].Local; d.Used || m.babel && m.run.reader == nil { // the Babel of Tailwind 3 is an older one
			_ = m.later(func() { m.readVar(d, x, m.scope.get(x)) })
		}
		return
	}
	from := m.sources[name]
	if from.done || m.leavesOut(s, from) {
		return
	}
	from.done = true
	for _, load := range from.loads {
		load()
	}
	// The names come first, then "* as name", then "*"
	rank := func(d *jsread.ExportNames) int {
		switch {
		case isExportAll(d):
			return 2
		case len(d.Names) == 1 && d.Names[0].Name == "*":
			return 1
		}
		return 0
	}
	slices.SortStableFunc(from.exports, func(a, b *jsread.ExportNames) int { return rank(a) - rank(b) })
	names := len(m.exports.names)
	for _, d := range from.exports {
		m.passOn(d)
	}
	from.passed = slices.Clone(m.exports.names[names:])
	m.names += len(from.passed)
}

// sortExports puts what a file exports in the order of the statements. A config can depend on it,
// when it lists all of that: import * as screens from './screens'.
func (m *jsModule) sortExports(body []jsread.Stmt) {
	sorted, all := NewObj(), m.exports
	add := func(names ...string) {
		for _, k := range names {
			if all.Has(k) {
				sorted.Set(k, nil)
			}
		}
	}
	for _, s := range body {
		if from := m.sources[jslink.From(s)]; from != nil {
			add(from.passed...)
		}
		switch d := s.(type) {
		case *jsread.ExportNames:
			for _, n := range d.Names {
				add(n.Local)
			}
		case *jsread.VarDecl:
			if d.Export {
				add(d.Target.Names()...)
			}
		case *jsread.FuncDecl:
			if d.Export {
				add(d.Func.Name)
			}
		case *jsread.ExportDefault:
			add("default")
		}
	}
	add(all.names...)
	all.order(sorted.names)
}

// leavesOut reports whether the compiler leaves out a statement, because it takes what that names
// for types.
func (m *jsModule) leavesOut(s jsread.Stmt, from *jsSource) bool {
	if m.native {
		return false
	}
	switch d := s.(type) {
	case *jsread.Import:
		isEmpty := len(d.Locals()) == 0 // import {} from, or import { type a } from
		switch {
		case d.OnlyRuns():
			return false
		case !m.babel:
			return isEmpty || !from.needed
		case isEmpty:
			return d.Types
		}
		return !d.Used && jsmodule.IsTypeScript(m.path) // Babel leaves out names only there
	case *jsread.ExportNames:
		if m.babel {
			return len(d.Names) == 0 && d.Types
		}
	}
	return !from.needed
}

// isExportAll reports whether d is `export * from`, without a name.
func isExportAll(d *jsread.ExportNames) bool {
	return len(d.Names) == 1 && d.Names[0] == jsread.ImportName{Name: "*", Local: "*"}
}

// passOn is `export ... from`.
func (m *jsModule) passOn(d *jsread.ExportNames) {
	r, from := m.run, m.importModule(d.From, d)
	for _, n := range d.Names {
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

// ---- what Node does first ----

// jsNodeFile is a file as Node sees it before it runs any.
type jsNodeFile = jslink.File[*jsModule]

// jsLinker finds the files for package jslink.
type jsLinker struct{ *jsRun }

// link stops where Node can't run an ES module because of an import statement, in the file or in
// one that it imports. Node looks at all of these before it runs the first file.
func (r *jsRun) link(abs, shown string, src []byte) {
	f, loaded := r.linked(abs, shown, src), r.loaded
	r.loaded = false // see notInNode: what Link finds is kept
	stop := jslink.Link(jsLinker{r}, f)
	r.loaded = loaded
	if stop == nil {
		return
	}
	switch e := stop.Why.(type) {
	case posError:
		panic(&e)
	case needsLoader:
		e.panic(r)
	}
}

// linked is what is known about an ES module.
func (r *jsRun) linked(abs, shown string, src []byte) *jsNodeFile {
	f := r.links[abs]
	if f == nil {
		m := &jsModule{run: r, path: abs, native: true, isES: true, file: r.parse(abs, shown, src)}
		f = &jsNodeFile{Of: m, IsES: true, Body: m.file.Body}
		if r.links == nil {
			r.links = map[string]*jsNodeFile{}
		}
		r.links[abs] = f
	}
	return f
}

// Import finds what importModule imports.
func (l jsLinker) Import(m *jsModule, at jsread.Stmt, name string) (to *jsNodeFile, stop *jslink.Stop) {
	stop = stopped(func() {
		r, isOther := l.jsRun, false
		if port := r.port(name); port != nil {
			_, isOther = port.other(r.finder, filepath.Dir(m.path))
		}
		if v, ok := m.builtin(name); !isOther && (ok || jsmodule.IsNode(name)) {
			switch {
			case jsmodule.IsNode(name):
				return
			case strings.HasSuffix(name, ".json"), strings.HasPrefix(name, "lodash/") && !strings.HasSuffix(name, ".js"):
				m.notInNode(at, name)
			}
			to = &jsNodeFile{Of: &jsModule{path: name, json: v}}
			return
		}
		file, src := m.findFile(name, at)
		if src == nil {
			m.notFound(name, at)
		}
		shown := r.finder.RelPath(file)
		switch isES, ok := r.howInNode(file, shown, src); {
		case lacksType(at, file):
			m.fail(at, "Node can't run %q", name)
		case !ok:
			m.notInNode(at, name)
		case isES:
			to = r.linked(file, shown, src)
		default:
			to = &jsNodeFile{Of: &jsModule{path: file}}
		}
	})
	return to, stop
}

// Name looks for a name in what is no ES module. Only the default export of that is certain. For
// the others Node looks in the text of a file.
func (jsLinker) Name(m *jsModule, at jsread.Stmt, of *jsModule, name string) *jslink.Stop {
	d, isImport := at.(*jsread.Import)
	switch {
	case of == nil, name == "default", name == "*" && isImport && !d.Used:
		return nil
	case name == "*" && strings.HasPrefix(of.path, "tailwindcss/"): // Tailwind's own are ES modules
		if d, ok := at.(*jsread.ExportNames); !ok || !isExportAll(d) {
			return nil
		}
	}
	return stopped(func() { m.notInNode(at, name) })
}

// NoName is for a name that an ES module does not export.
func (jsLinker) NoName(m *jsModule, at jsread.Stmt, name string) *jslink.Stop {
	return stopped(func() { m.fail(at, "%q does not export %q", jslink.From(at), name) })
}

// stopped calls f, which looks at an import statement, and returns why Node stops there. What
// the reader can't do comes up when the file runs.
func stopped(f func()) (stop *jslink.Stop) {
	defer func() {
		switch e := recover().(type) {
		case nil, *UnsupportedError, *jsread.Error:
		case *posError:
			stop = &jslink.Stop{Why: *e} // a copy, because others change it
		case needsLoader:
			stop = &jslink.Stop{Why: e, Unsure: true}
		default:
			panic(e)
		}
	}()
	f()
	return nil
}
