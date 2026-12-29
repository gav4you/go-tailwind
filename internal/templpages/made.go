package templpages

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// This file finds the pages that the Go code of a project puts together:
//
//	func (h *Handler) home(w http.ResponseWriter, r *http.Request) {
//		h.render(w, r, views.Home(h.user(r)))
//	}
//
//	func (h *Handler) render(w http.ResponseWriter, r *http.Request, content templ.Component) {
//		views.Layout("Shop", content).Render(r.Context(), w)
//	}
//
// Each function with a component of the project in it is gone through as if it ran, with
// arguments of which nothing is known.

// given is a context that has the children of a component, from templ.WithChildren.
type given struct{ children value }

// hasView reports whether there is a component in a value.
func hasView(v value) bool {
	switch v := v.(type) {
	case *call:
		return true
	case given:
		return hasView(v.children)
	case list:
		return slices.ContainsFunc(v, hasView)
	case *object:
		for _, one := range v.fields {
			if hasView(one) {
				return true
			}
		}
	}
	return false
}

// inGo returns the calls of components that the Go code makes with others in them.
func (p *Project) inGo() (all []*call) {
	names := map[string]bool{}
	for _, v := range p.views {
		names[v.name] = true
	}
	var files []string // that can have some of them
	for _, m := range slices.Clone(p.modules) {
		for _, name := range goFiles(m.folder) {
			src, err := p.read(name)
			if err != nil || len(src) > maxFile {
				continue
			}
			text := string(src)
			folder := filepath.Dir(name)
			if strings.Contains(text, "templ.Component") {
				p.about[folder] = true
			}
			if calls(text, names) && p.usesViews(folder, text) {
				files = append(files, name)
			}
		}
	}
	made := &made{names: names}
	for _, name := range files {
		folder := p.folder(filepath.Dir(name))
		folder.readAll(p)
		for _, f := range folder.files {
			if f.name != name {
				continue
			}
			for _, fn := range f.funcs {
				if calls(f.src[fn.start:fn.end], names) {
					e := &evaluator{Project: p, left: maxSteps, made: made}
					e.explore(fn)
				}
			}
			for _, x := range f.vars {
				if calls(f.src[x.Pos()-1:x.End()-1], names) {
					e := &evaluator{Project: p, left: maxSteps, made: made}
					e.eval(x, &scope{file: f, vars: map[string]value{}})
				}
			}
		}
	}
	return made.pages()
}

// usesViews reports whether a file is in a package with components, or imports one.
func (p *Project) usesViews(folder, src string) bool {
	if f := p.folders[folder]; f != nil && len(f.views) > 0 {
		return true
	}
	parsed, _ := parser.ParseFile(token.NewFileSet(), "", src, parser.ImportsOnly)
	if parsed == nil {
		return false
	}
	for _, one := range parsed.Imports {
		at, _ := strconv.Unquote(one.Path.Value)
		if f := p.at(at); f != nil && len(f.views) > 0 {
			return true
		}
	}
	return false
}

// calls reports whether there is a call of something with one of these names in some code.
func calls(code string, names map[string]bool) bool {
	for at := 0; ; {
		n := strings.IndexByte(code[at:], '(')
		if n < 0 {
			return false
		}
		end := at + n
		start := end
		for start > 0 && isWordByte(code[start-1]) {
			start--
		}
		if names[code[start:end]] {
			return true
		}
		at = end + 1
	}
}

func isWordByte(b byte) bool {
	return b == '_' || '0' <= b && b <= '9' || 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' || b >= 0x80
}

// goFiles returns the files of a module, but not those that templ has made, and no tests.
func goFiles(folder string) (names []string) {
	filepath.WalkDir(folder, func(name string, d fs.DirEntry, err error) error {
		switch base := filepath.Base(name); {
		case err != nil:
		case d.IsDir():
			if name != folder && (base[0] == '.' || base[0] == '_' || base == "node_modules" || base == "vendor" || base == "testdata") {
				return fs.SkipDir
			}
		case strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_templ.go") && !strings.HasSuffix(name, "_test.go"):
			names = append(names, name)
		}
		return nil
	})
	return names
}

// made has the calls that were found.
type made struct {
	names map[string]bool
	all   []*call
}

func (m *made) add(c *call) { m.all = append(m.all, c) }

// key names a component with those in it.
func key(v value, depth int) string {
	if depth > 8 {
		return ""
	}
	switch v := v.(type) {
	case *call:
		out := v.view.file.name + ":" + v.view.name + "("
		for _, p := range v.view.params {
			out += key(v.scope.vars[p.name], depth+1)
		}
		return out + key(v.children, depth+1) + ")"
	case list:
		out := ""
		for _, one := range v {
			out += key(one, depth+1)
		}
		return out
	case *object:
		out := ""
		for _, k := range v.keys {
			out += key(v.fields[k.String()], depth+1)
		}
		return out
	}
	return ""
}

// inner calls visit with each component in a value.
func inner(v value, depth int, visit func(*call)) {
	if depth > 8 {
		return
	}
	switch v := v.(type) {
	case *call:
		visit(v)
		for _, one := range v.scope.vars {
			inner(one, depth+1, visit)
		}
		inner(v.children, depth+1, visit)
	case list:
		for _, one := range v {
			inner(one, depth+1, visit)
		}
	case *object:
		for _, one := range v.fields {
			inner(one, depth+1, visit)
		}
	}
}

func (m *made) pages() (all []*call) {
	inside := map[string]bool{}
	for _, c := range m.all {
		inner(c, 0, func(o *call) {
			if o != c {
				inside[key(o, 0)] = true
				o.view.isPart = true
			}
		})
	}
	for _, c := range m.all {
		if k := key(c, 0); !inside[k] {
			inside[k] = true
			all = append(all, c)
		}
	}
	return all
}

// explore goes through a function.
func (e *evaluator) explore(fn *function) {
	s := bound(fn.file, fn.recv, nil, fn.params, make([]value, len(fn.params)), &scope{})
	for _, one := range fn.params {
		s.vars[one.name] = nil
	}
	s.of = &frame{fn: fn}
	e.steps(fn.body, s)
}

// literal goes through a function without a name.
func (e *evaluator) literal(x *ast.FuncLit, s *scope) {
	in := s.inner()
	in.isMaybe = true
	in.depth++
	for _, one := range x.Type.Params.List {
		for _, n := range one.Names {
			in.vars[n.Name] = nil
		}
	}
	in.of = &frame{fn: &function{file: s.file}, up: s.of}
	e.steps(x.Body.List, in.inner())
}

// other works out a call in Go code that makes pages, of something that is no component.
func (e *evaluator) other(x *ast.CallExpr, s *scope) value {
	args := e.values(x, s)
	var recv value
	var fn *function
	hasOne := slices.ContainsFunc(args, hasView)
	in := func(f *folder, name string) {
		if f != nil && e.about[f.name] {
			if fn = f.function(e.Project, name); fn != nil && !hasOne && !fn.isView {
				fn = nil
			}
		}
	}
	fun := x.Fun
	switch f := fun.(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	switch f := fun.(type) {
	case *ast.FuncLit:
		e.literal(f, s)
	case *ast.Ident:
		if !s.has(f.Name) {
			in(s.file.folder, f.Name)
		}
	case *ast.SelectorExpr:
		if id, ok := f.X.(*ast.Ident); ok && !s.has(id.Name) && s.file.imports[id.Name] != "" || ok && id.Name == "templ" {
			if id.Name == "templ" && f.Sel.Name == "WithChildren" && len(args) == 2 {
				return given{args[1]}
			}
			if to := e.imported(s.file, id.Name); to != nil {
				in(to, f.Sel.Name)
			} else if !hasOne {
				return e.known(id.Name, f.Sel.Name, args, s)
			}
			break
		}
		recv = e.eval(f.X, s)
		if c, ok := recv.(*call); ok && f.Sel.Name == "Render" && len(args) > 0 {
			if with, ok := args[0].(given); ok {
				one := *c
				if one.children = with.children; hasView(with.children) {
					e.made.add(&one)
				}
			}
			return nil
		}
		in(s.file.folder, "."+f.Sel.Name)
	}
	if fn == nil {
		return nil
	}
	return e.run(fn, recv, args, s)
}
