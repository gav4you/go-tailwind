package templpages

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"iter"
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

// makers tells which code can put a component into another one. Most code that calls a
// component only writes it, and going through all of that would take most of the time.
type makers struct {
	views  map[string]bool // the names of components, and of functions that return one
	takers map[string]bool // the names of what can put a component that it gets into another one
	vars   map[string]bool // the names of variables of packages with a component in them
}

// canMake reports whether some code calls one of the takers, and has a component for it.
func (m *makers) canMake(code string) bool {
	all, views, takers := 0, 0, 0
	for name := range called(code) {
		isView, isTaker := m.views[name], m.takers[name]
		if isView {
			views++
		}
		if isTaker {
			takers++
		}
		if isView || isTaker {
			all++
		}
	}
	if takers == 0 || views > 0 && all > 1 {
		return takers > 0
	}
	for name := range m.vars {
		if strings.Contains(code, name) {
			return true
		}
	}
	return false
}

// inGo returns the calls of components that the Go code makes with others in them.
func (p *Project) inGo() []*call {
	m := &makers{map[string]bool{}, map[string]bool{"WithChildren": true}, map[string]bool{}}
	canHold := func(f *file, params []param) bool {
		return slices.ContainsFunc(params, func(one param) bool { return p.canHold(declared{one.typ, f}, map[ast.Expr]bool{}) })
	}
	for _, v := range p.views {
		m.views[v.name] = true
		if !m.takers[v.name] && canHold(v.file, v.params) {
			m.takers[v.name] = true
		}
	}
	var all []string       // the names of the files
	var takers []*function // that are one if they call another one
	for _, in := range slices.Clone(p.modules) {
		for _, name := range goFiles(in.folder) {
			all = append(all, name)
			if folder := filepath.Dir(name); !p.about[folder] && strings.Contains(p.source(name), "templ.Component") {
				p.about[folder] = true
				for _, fn := range p.folder(folder).functions(p) {
					if fn.isView {
						m.views[fn.name] = true
					}
					if canHold(fn.file, fn.params) {
						takers = append(takers, fn)
					}
				}
			}
		}
	}
	for n := -1; n != len(m.takers); {
		n = len(m.takers)
		for _, fn := range takers {
			if !m.takers[fn.name] && calls(fn.text(), m.takers) {
				m.takers[fn.name] = true
			}
		}
	}
	var files []*file // that can have a call of one
	for _, name := range all {
		src := p.source(name)
		if !calls(src, m.views) && !calls(src, m.takers) || !p.usesViews(filepath.Dir(name), src) {
			continue
		}
		folder := p.folder(filepath.Dir(name))
		folder.readAll(p)
		for _, f := range folder.files {
			if f.name == name {
				files = append(files, f)
			}
		}
	}
	for _, f := range p.folders {
		for name, one := range f.values {
			if x := one.Expr; !f.fixed[name] && calls(one.file.textOf(x), m.views) {
				m.vars[name] = true
			}
		}
	}
	made := &made{}
	for _, f := range files {
		for _, fn := range f.funcs {
			if m.canMake(fn.text()) {
				e := &evaluator{Project: p, left: maxSteps, made: made, before: len(made.all)}
				e.explore(fn)
			}
		}
		for _, x := range f.vars {
			if m.canMake(f.textOf(x)) {
				e := &evaluator{Project: p, left: maxSteps, made: made, before: len(made.all)}
				e.eval(x, &scope{file: f})
			}
		}
	}
	return made.pages()
}

// text returns the code of a function.
func (fn *function) text() string { return fn.file.between(fn.start, fn.end) }

func (f *file) textOf(x ast.Expr) string { return f.between(int(x.Pos())-1, int(x.End())-1) }

// between returns the code between two places. In a file that isn't finished, as in "var x = (1",
// Go's parser says that something ends behind the end of the file.
func (f *file) between(start, end int) string {
	return f.src[min(start, len(f.src)):min(end, len(f.src))]
}

// canHold reports whether there can be a component in what has a type. seen has the types
// with a name that it has looked at.
func (p *Project) canHold(t declared, seen map[ast.Expr]bool) bool {
	in := func(x ast.Expr) bool { return p.canHold(declared{x, t.file}, seen) }
	of := func(f *folder, name string) bool {
		to := f.types[name]
		if to.Expr == nil || seen[to.Expr] {
			return false
		}
		seen[to.Expr] = true
		return p.canHold(to, seen)
	}
	switch x := t.Expr.(type) {
	case *ast.ParenExpr:
		return in(x.X)
	case *ast.StarExpr:
		return in(x.X)
	case *ast.Ellipsis:
		return in(x.Elt)
	case *ast.ArrayType:
		return in(x.Elt)
	case *ast.MapType:
		return in(x.Value)
	case *ast.StructType:
		return slices.ContainsFunc(x.Fields.List, func(one *ast.Field) bool { return in(one.Type) })
	case *ast.IndexExpr:
		return in(x.X) || in(x.Index)
	case *ast.IndexListExpr:
		return in(x.X) || slices.ContainsFunc(x.Indices, in)
	case *ast.FuncType, *ast.ChanType: // it isn't known what comes out of them
		return false
	case *ast.Ident:
		if t.file.folder.readAll(p); t.file.folder.kinds[x.Name] != 0 {
			return of(t.file.folder, x.Name)
		}
		return !isBasic(x.Name) // any, or a type that the caller chooses
	case *ast.SelectorExpr:
		name := nameOf(x.X)
		if to := p.imported(t.file, name); to != nil {
			to.readAll(p)
			return of(to, x.Sel.Name)
		}
		first, _, _ := strings.Cut(t.file.imports[name], "/")
		return x.Sel.Name == "Component" || name != "templ" && (first == "" || strings.Contains(first, ".")) // not in Go's library
	}
	return true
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
	for name := range called(code) {
		if names[name] {
			return true
		}
	}
	return false
}

// called goes through the names of what some code calls.
func called(code string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for at := 0; ; {
			n := strings.IndexByte(code[at:], '(')
			if n < 0 {
				return
			}
			end := at + n
			at = end + 1
			if end > 0 && code[end-1] == ']' { // Table[User](users)
				for depth, first := 0, max(0, end-maxWay); end > first; {
					if end--; code[end] == ']' {
						depth++
					} else if code[end] == '[' {
						depth--
					}
					if depth == 0 {
						break
					}
				}
			}
			start := end
			for start > 0 && isWordByte(code[start-1]) {
				start--
			}
			if start < end && !yield(code[start:end]) {
				return
			}
		}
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
	later := s.inner() // what is known whenever it runs
	later.isMaybe, later.isApart = true, true
	lost := len(e.lost)
	if s.of != nil {
		e.forgetChanged(&ast.BlockStmt{List: following(s.of.fn.body, x)}, true, later)
	}
	added := len(e.lost)
	out := later.inner()
	out.isMaybe = true
	in := out.inner()
	in.depth++
	for _, one := range x.Type.Params.List {
		for _, n := range one.Names {
			in.let(n.Name, e.unknown(one.Type, s.file))
			in.note(n.Name, one.Type)
		}
	}
	in.of = &frame{fn: &function{file: s.file, body: x.Body.List}, up: s.of}
	e.steps(x.Body.List, in)
	e.lost = slices.Delete(e.lost, lost, added)
	e.join(s, []*scope{out}, false)
}

// following returns what of a function can run after some code in it: what follows, and all of
// a loop that has it in it.
func following(body []ast.Stmt, code ast.Node) (all []ast.Stmt) {
	for _, one := range body {
		if one.Pos() >= code.End() {
			all = append(all, one)
		}
		if one.Pos() >= code.End() || one.End() <= code.Pos() {
			continue
		}
		parts, _ := branches(one)
		if block, ok := one.(*ast.BlockStmt); ok {
			parts = [][]ast.Stmt{block.List}
		}
		i := slices.IndexFunc(parts, func(part []ast.Stmt) bool {
			return len(part) > 0 && part[0].Pos() <= code.Pos() && code.End() <= part[len(part)-1].End()
		})
		if i < 0 {
			all = append(all, one)
		} else {
			all = append(all, following(parts[i], code)...)
		}
	}
	return all
}

// other works out a call in Go code that makes pages, of something that is no component.
func (e *evaluator) other(x *ast.CallExpr, s *scope) value {
	fun := generic(x.Fun)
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
			if n := e.lends("", name, x, s); n > 0 && !e.isType(f, s) {
				e.lent(x, args[:min(n, len(args))], s)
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
			case id.Name == "templ" || id.Name == "fmt" || id.Name == "strings" || id.Name == "cmp" || name == "maps.Copy":
				if n := e.lends(id.Name, f.Sel.Name, x, s); n > 0 && name != "maps.Copy" {
					e.lent(x, args[:min(n, len(args))], s)
				}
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
		} else if (e.isInside || e.canLose(recv, s)) && e.canChange(recv, f.Sel.Name) {
			defer e.used(f.X, recv, s)
		}
	}
	if fn == nil {
		if e.isType(fun, s) && len(args) == 1 {
			_, kind := e.typed(plain(fun), s.file)
			return converted(args[0], kind)
		}
		e.lent(x, args, s)
		return nil
	}
	v := e.run(fn, recv, args, s)
	e.lentUnknown(x, args, s)
	return v
}

// canLose reports whether a change in a value can change something that is known. That is rare
// in what a function does besides making a page, and finding out whether a method changes
// something can take long.
func (e *evaluator) canLose(v value, s *scope) bool {
	marks := reached(v, true, nil)
	if marks == nil {
		return true
	}
	r := &replacer{marks: marks, isKnown: true}
	for one := s; one != nil; one = one.up {
		for _, v := range one.vars {
			if r.has(v) {
				return true
			}
		}
	}
	return slices.ContainsFunc(e.made.all[e.before:], func(c *call) bool { return r.has(c) })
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
