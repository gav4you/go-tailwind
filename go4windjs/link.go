package go4windjs

import (
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/internal/jslink"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
)

// What Node does before it runs an ES module: it finds the files that all import statements name,
// in the module and in those that it imports, and looks for the names in them.

// nodeFile is a file as Node sees it then, or a module that is built in.
type nodeFile struct {
	path string
	has  func(name string) bool // what it exports if it is no ES module, or nil if nothing is known
}

type linkedFile = jslink.File[*nodeFile]

// link stops with Node's error if it can't run an ES module because of an import statement, in
// the module or in one that it imports. Then none of them has run.
func (e *engine) link(file string, src []byte) (isES bool) {
	f := e.linkedFile(file, src)
	if stop := jslink.Link(linker{e}, f); stop != nil {
		panic(stop.Why)
	}
	return f.IsES
}

func (e *engine) linkedFile(file string, src []byte) *linkedFile {
	f := e.links[file]
	if f != nil {
		return f
	}
	f = &linkedFile{Of: &nodeFile{path: file}}
	switch text := jsmodule.Text(src); {
	case strings.EqualFold(filepath.Ext(file), ".json"):
		f.Of.has = func(name string) bool { return name == "default" }
	case !e.isNodeES(file, text):
		f.Of.has = func(name string) bool {
			return name == "default" || name == "module.exports" || !jsmodule.LacksExport(src, name)
		}
	default:
		// A mistake in the syntax comes up when the file runs
		if parsed, err := jsread.Parse(jsmodule.RelPath(file), text); err == nil {
			f.IsES, f.Body = true, parsed.Body
		}
	}
	e.links[file] = f
	return f
}

// linker finds the files for package jslink.
type linker struct{ *engine }

func (e linker) Import(from *nodeFile, at jsread.Stmt, name string) (to *linkedFile, stop *jslink.Stop) {
	m := &module{file: from.path, loader: node, compiled: true}
	stop = e.stopped(func() {
		if d, ok := at.(*jsread.Import); ok && d.Requires {
			e.throw("Node does not run import x = require()")
		}
		if b := e.builtin(m, name); b != nil {
			all := e.namespace(b.exports)
			to = &linkedFile{Of: &nodeFile{has: func(name string) bool { return all.Get(name) != nil }}}
			return
		}
		file, src := e.find(m, name, true)
		if src == nil {
			e.notFound(m, name)
		}
		if strings.EqualFold(filepath.Ext(file), ".json") && !jsread.SourceOf(at).With {
			e.throw("Module %q needs an import attribute of \"type: json\"", name)
		}
		to = e.linkedFile(file, src)
	})
	return to, stop
}

func (e linker) Name(_ *nodeFile, at jsread.Stmt, of *nodeFile, name string) *jslink.Stop {
	if of == nil || of.has == nil || name == "*" || of.has(name) {
		return nil
	}
	return e.NoName(nil, at, name)
}

func (e linker) NoName(_ *nodeFile, at jsread.Stmt, name string) *jslink.Stop {
	return e.stopped(func() { e.throw("The requested module %q does not provide an export named %q", jslink.From(at), name) })
}

// stopped returns the error with which f stops, or nil.
func (e linker) stopped(f func()) *jslink.Stop {
	ex := e.vm.Try(func() {
		defer e.rethrow()
		f()
	})
	if ex == nil {
		return nil
	}
	return &jslink.Stop{Why: ex}
}

// importedNames lists what an ES module imports by name from others, by module.
func importedNames(body []jsread.Stmt) map[string][]string {
	names := map[string][]string{}
	for _, s := range body {
		var list []jsread.ImportName
		switch d := s.(type) {
		case *jsread.Import:
			if list = d.Names; d.Default != "" {
				names[d.From] = append(names[d.From], "default")
			}
		case *jsread.ExportNames:
			list = d.Names
		}
		for _, n := range list {
			if from := jslink.From(s); n.Name != "*" {
				names[from] = append(names[from], n.Name)
			}
		}
	}
	return names
}
