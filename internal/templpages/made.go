package templpages

import (
	"bytes"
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
	case *call, either:
		return true
	case given:
		return hasView(v.children)
	case list:
		return slices.ContainsFunc(v.all, hasView)
	case spread:
		return hasView(v.list)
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
func (p *Project) inGo() []*call {
	names := map[string]bool{} // of components, and of functions that return one
	for _, v := range p.views {
		names[v.name] = true
	}
	type source struct{ name, text string }
	var all []source
	for _, m := range slices.Clone(p.modules) {
		for _, name := range goFiles(m.folder) {
			src, err := p.read(name)
			if err != nil || len(src) > maxFile {
				continue
			}
			all = append(all, source{name, string(src)})
			if folder := filepath.Dir(name); !p.about[folder] && bytes.Contains(src, []byte("templ.Component")) {
				p.about[folder] = true
				for _, fn := range p.folder(folder).functions(p) {
					if fn.isView {
						names[fn.name] = true
					}
				}
			}
		}
	}
	var files []string // that can have a call of one
	for _, f := range all {
		if calls(f.text, names) && p.usesViews(filepath.Dir(f.name), f.text) {
			files = append(files, f.name)
		}
	}
	made := &made{}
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
					e.eval(x, &scope{file: f})
				}
			}
		}
	}
	return made.pages()
}

// functions returns the functions of a package.
func (f *folder) functions(p *Project) (all []*function) {
	f.readAll(p)
	for _, file := range f.files {
		all = append(all, file.funcs...)
	}
	return all
}

// usesViews reports whether a file is in a package about components, or imports one.
func (p *Project) usesViews(dir, src string) bool {
	has := func(f *folder) bool { return f != nil && (len(f.views) > 0 || p.about[f.name]) }
	if p.about[dir] || has(p.folders[dir]) {
		return true
	}
	parsed, _ := parser.ParseFile(token.NewFileSet(), "", src, parser.ImportsOnly)
	if parsed == nil {
		return false
	}
	for _, one := range parsed.Imports {
		at, _ := strconv.Unquote(one.Path.Value)
		if has(p.at(at)) {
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
type made struct{ all []*call }

func (m *made) add(c *call) { m.all = append(m.all, c) }

// addWith adds a component with what comes into its brackets.
func (m *made) addWith(v, children value) {
	switch v := v.(type) {
	case *call:
		c := *v
		c.children = children
		m.add(&c)
	case either:
		for _, one := range v {
			m.addWith(one, children)
		}
	}
}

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
	case either:
		return "[" + key(list{all: v}, depth) + "]"
	case list:
		out := ""
		for _, one := range v.all {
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
	case either:
		inner(list{all: v}, depth, visit)
	case list:
		for _, one := range v.all {
			inner(one, depth+1, visit)
		}
	case *object:
		for _, one := range v.fields {
			inner(one, depth+1, visit)
		}
	}
}

// pages returns the calls that are in no other one. Several of the same components are one.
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
	same := map[string][]*call{}
	var names []string
	for _, c := range m.all {
		k := key(c, 0)
		if inside[k] {
			continue
		}
		if same[k] == nil {
			names = append(names, k)
		}
		same[k] = append(same[k], c)
	}
	for _, name := range names {
		all = append(all, oneCall(same[name]))
	}
	return all
}

// explore goes through a function.
func (e *evaluator) explore(fn *function) {
	s := e.unbound(fn.file, fn.recv, fn.params)
	s.of = &frame{fn: fn}
	e.steps(fn.body, s)
}

// literal goes through a function without a name. It isn't known when it runs, or whether.
func (e *evaluator) literal(x *ast.FuncLit, s *scope) {
	e.forgetChanged(x.Body, true, s)
	if e.made == nil {
		return
	}
	out := s.inner()
	out.isMaybe = true
	in := out.inner()
	in.depth++
	for _, one := range x.Type.Params.List {
		for _, n := range one.Names {
			in.let(n.Name, e.unknown(one.Type, s.file))
		}
	}
	in.of = &frame{fn: &function{file: s.file}, up: s.of}
	e.steps(x.Body.List, in)
	e.join(s, []*scope{out}, false)
}

// other works out a call in Go code that makes pages, of something that is no component.
func (e *evaluator) other(x *ast.CallExpr, s *scope) value {
	fun := x.Fun
	switch f := fun.(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	name := nameOf(fun)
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
	switch f := fun.(type) {
	case *ast.FuncLit:
		e.literal(f, s)
		e.lent(x, args, s)
		return nil
	case *ast.Ident:
		if s.has(name) {
			break
		}
		if in(s.file.folder, name); fn == nil && s.file.folder.function(e.Project, name) == nil {
			if name == "delete" || name == "copy" || name == "clear" {
				e.spoil(x.Args[0], s)
			}
			if !isPure("", name) && !e.isType(f, s) {
				e.lent(x, args, s)
			}
			return e.known("", name, args, s)
		}
	case *ast.SelectorExpr:
		if id, ok := f.X.(*ast.Ident); ok && !s.has(id.Name) && s.file.imports[id.Name] != "" || ok && id.Name == "templ" {
			to := e.imported(s.file, id.Name)
			switch {
			case to != nil:
				in(to, f.Sel.Name)
			case name == "templ.WithChildren" && len(args) == 2:
				return given{args[1]}
			case name == "templ.Join":
				return newList(args...)
			case id.Name == "templ" || id.Name == "fmt" || id.Name == "strings" || id.Name == "cmp" || name == "maps.Copy":
				return e.known(id.Name, f.Sel.Name, args, s)
			}
			break
		}
		recv = e.look(f.X, s)
		if isView(recv) {
			if f.Sel.Name == "Render" && len(args) > 0 {
				if with, ok := args[0].(given); ok && hasView(with.children) {
					e.made.addWith(recv, with.children)
				}
			}
			return nil
		}
		on, m := e.method(recv, f, s)
		if m != nil && e.about[m.file.folder.name] && (hasOne || m.isView) {
			fn = m
			if on != f.X {
				recv = e.look(on, s)
			}
		} else if e.canChange(recv, f.Sel.Name) {
			defer e.used(f.X, recv, s)
		}
	}
	if fn == nil {
		if e.isType(fun, s) && len(args) == 1 {
			return args[0]
		}
		e.lent(x, args, s)
		return nil
	}
	v := e.run(fn, recv, args, s)
	e.lentUnknown(x, args, s)
	return v
}

// fresh returns what make or new does.
func (e *evaluator) fresh(name string, args []ast.Expr, s *scope) value {
	o, kind := e.typed(args[0], s.file)
	switch {
	case name == "new":
		return behind(e.declared(args[0], s))
	case kind == mapType:
		o.isMap, o.marks = true, []*value{new(value)}
		return o
	case kind == listType && len(args) > 1:
		if n, ok := e.read(args[1], s).(int); ok && n == 0 {
			l := newList()
			l.isFull = len(args) == 2 // there is room for more
			return l
		}
	}
	return nil
}

// stepInGo runs a statement that is rare in what components use.
func (e *evaluator) stepInGo(one ast.Stmt, s *scope) (value, flow) {
	switch one := one.(type) {
	case *ast.LabeledStmt:
		return e.step(one.Stmt, nil, s)
	case *ast.SendStmt:
		e.gone(reached(e.eval(one.Value, s), true, nil), s)
	case *ast.TypeSwitchStmt:
		s = s.inner()
		e.step(one.Init, nil, s)
		if set, ok := one.Assign.(*ast.AssignStmt); ok {
			e.leak(set.Rhs[0], s)
			s.let(nameOf(set.Lhs[0]), nil)
		}
		var parts [][]ast.Stmt
		isAll := false
		for _, c := range one.Body.List {
			c := c.(*ast.CaseClause)
			parts, isAll = append(parts, c.Body), isAll || c.List == nil
		}
		return e.cases(one, parts, isAll, s)
	case *ast.SelectStmt:
		var parts [][]ast.Stmt
		for _, c := range one.Body.List {
			c := c.(*ast.CommClause)
			parts = append(parts, append([]ast.Stmt{c.Comm}, c.Body...))
		}
		return e.cases(one, parts, true, s)
	default:
		return nil, isUnknown
	}
	return nil, goesOn
}
