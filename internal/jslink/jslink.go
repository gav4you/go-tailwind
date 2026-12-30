// Package jslink looks at ES modules as Node does before it runs the first of them: it finds the
// files that all their import statements name, and the names in these files. Where it stops, none
// of the files has run.
package jslink

import "github.com/gav4you/go4wind/internal/jsread"

// File is an ES module, or something else that one imports.
type File[M any] struct {
	Of   M // what the engine has for it
	IsES bool
	Body []jsread.Stmt // of an ES module

	links     []link[M]
	exports   map[string]export[M]
	all       []*File[M] // of which it passes on everything: export * from
	importers []*File[M]
	stop      *Stop
	seen      bool
}

// Stop is the reason why Node does not run a file.
type Stop struct {
	Why    any
	Unsure bool // it is one only for some versions of Node
}

// link is a statement that imports a file, or exports from one.
type link[M any] struct {
	at jsread.Stmt
	to *File[M]
}

// export is what an export of a file stands for: an export of another file, or without one a
// variable of its own. The name "*" is for all exports together.
type export[M any] struct {
	from *File[M]
	name string
}

// Engine knows the files, and says why Node stops at a statement in one of them.
type Engine[M any] interface {
	// Import returns what a statement names. The file is nil if nothing is known about it.
	Import(from M, at jsread.Stmt, name string) (*File[M], *Stop)
	// Name looks for a name in something that is no ES module, or for "*". Of a file that Import
	// did not know, of is empty.
	Name(from M, at jsread.Stmt, of M, name string) *Stop
	// NoName is for an ES module that does not export a name.
	NoName(from M, at jsread.Stmt, name string) *Stop
}

// Link returns why Node does not run an ES module, or nil. A reason for all versions of Node
// comes before one for some.
func Link[M any](e Engine[M], f *File[M]) *Stop {
	if f.seen {
		return f.stop
	}
	files := f.look(e, nil)
	for _, f := range files {
		f.needs(e)
	}
	for _, unsure := range []bool{false, true} {
		for _, f := range files {
			if f.stop != nil && f.stop.Unsure == unsure {
				f.tell()
			}
		}
	}
	return f.stop
}

// look finds what a file imports, and what these files do. It adds those that it sees for the
// first time to files.
func (f *File[M]) look(e Engine[M], files []*File[M]) []*File[M] {
	f.seen, files = true, append(files, f)
	for _, s := range f.Body {
		name := From(s)
		if name == "" {
			continue
		}
		to, stop := e.Import(f.Of, s, name)
		f.stopAt(stop)
		if to == nil {
			to = &File[M]{}
		}
		f.links = append(f.links, link[M]{s, to})
		if !to.IsES {
			continue
		}
		if to.importers = append(to.importers, f); !to.seen {
			files = to.look(e, files)
		}
		f.stopAt(to.stop)
	}
	f.declare()
	return files
}

// From is the module that a statement imports, or exports from, or an empty text.
func From(s jsread.Stmt) string {
	if from := jsread.SourceOf(s); from != nil {
		return from.From
	}
	return ""
}

func (f *File[M]) stopAt(stop *Stop) {
	if stop != nil && (f.stop == nil || f.stop.Unsure && !stop.Unsure) {
		f.stop = stop
	}
}

// tell gives the reason of a file to all that import it.
func (f *File[M]) tell() {
	for _, from := range f.importers {
		if was := from.stop; was != f.stop {
			if from.stopAt(f.stop); from.stop != was {
				from.tell()
			}
		}
	}
}

// ---- names ----

// declare notes what an ES module exports.
func (f *File[M]) declare() {
	f.exports = map[string]export[M]{}
	imported := map[string]export[M]{} // by the names in this file
	for _, k := range f.links {
		switch d := k.at.(type) {
		case *jsread.Import:
			imported[d.Default], imported[d.Namespace] = export[M]{k.to, "default"}, export[M]{k.to, "*"}
			for _, n := range d.Names {
				imported[n.Local] = export[M]{k.to, n.Name}
			}
		case *jsread.ExportNames:
			for _, n := range d.Names {
				if n.Local == "*" {
					f.all = append(f.all, k.to)
				} else {
					f.exports[n.Local] = export[M]{k.to, n.Name}
				}
			}
		}
	}
	for _, s := range f.Body {
		switch d := s.(type) {
		case *jsread.ExportNames:
			for _, n := range d.Names {
				if d.From == "" {
					f.exports[n.Local] = imported[n.Name]
				}
			}
		case *jsread.VarDecl:
			if d.Export {
				for _, name := range d.Target.Names() {
					f.exports[name] = export[M]{}
				}
			}
		case *jsread.FuncDecl:
			if d.Export {
				f.exports[d.Func.Name] = export[M]{}
			}
		case *jsread.ExportDefault:
			f.exports["default"] = export[M]{}
		}
	}
}

// needs looks for the names that a file needs from others.
func (f *File[M]) needs(e Engine[M]) {
	for _, k := range f.links {
		need := func(name string) {
			switch {
			case !k.to.IsES:
				f.stopAt(e.Name(f.Of, k.at, k.to.Of, name))
			case !k.to.has(name):
				f.stopAt(e.NoName(f.Of, k.at, name))
			}
		}
		var names []jsread.ImportName
		switch d := k.at.(type) {
		case *jsread.Import:
			if d.Default != "" {
				need("default")
			}
			if d.Namespace != "" {
				need("*")
			}
			names = d.Names
		case *jsread.ExportNames:
			names = d.Names
		}
		for _, n := range names {
			need(n.Name)
		}
	}
}

func (f *File[M]) has(name string) bool {
	if e, ok := f.exports[name]; ok && e.from == nil || name == "*" {
		return true
	}
	_, n := f.find(name, map[export[M]]bool{})
	return n == 1
}

// find finds what an export stands for in the end, and how many of these there are: more than one
// if a file passes on everything from two others that have something else by this name. Node takes
// neither then.
func (f *File[M]) find(name string, seen map[export[M]]bool) (found export[M], n int) {
	at := export[M]{f, name}
	switch e, ok := f.exports[name]; {
	case !f.IsES || name == "*":
		return at, 1
	case seen[at]: // files that pass it on to each other
		return at, 0
	case ok && e.from == nil:
		return at, 1
	case ok:
		seen[at] = true
		return e.from.find(e.name, seen)
	case name == "default":
		return at, 0
	}
	seen[at] = true
	for _, from := range f.all {
		switch e, more := from.find(name, seen); {
		case more == 0:
		case !from.IsES: // it can have the name
			return e, 1
		case more > 1, n > 0 && e != found:
			return at, 2
		default:
			found, n = e, 1
		}
	}
	return found, n
}
