package templpages

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// This file has what set.go needs to know about types: which function a call runs.

// foreign is a type from outside of the project.
var foreign = declared{Expr: &ast.SelectorExpr{X: ast.NewIdent("?"), Sel: ast.NewIdent("?")}}

func isForeign(t declared) bool { _, ok := t.Expr.(*ast.SelectorExpr); return ok }

// under returns what a type is made of. A pointer counts as what it points to.
func (p *Project) under(t declared) declared {
	for range maxNested {
		switch x := plainType(t.Expr).(type) {
		case *ast.Ident:
			t.file.folder.readAll(p)
			to, ok := t.file.folder.types[x.Name]
			if !ok {
				return declared{x, t.file} // string, for example
			}
			t = to
		case *ast.SelectorExpr:
			if t.file == nil {
				return foreign
			}
			to := p.imported(t.file, nameOf(x.X))
			if to == nil {
				return foreign
			}
			to.readAll(p)
			t = to.types[x.Sel.Name]
		default:
			return declared{x, t.file}
		}
	}
	return declared{}
}

// plainType returns a type without its pointers, and without the types that it is made with.
func plainType(t ast.Expr) ast.Expr {
	if t == nil {
		return nil
	}
	return plain(generic(plain(t)))
}

// isFlat reports whether there are no pointers in what has a type, and no lists or maps, so
// that a copy of it has nothing that others have too.
func (w *setter) isFlat(t declared, depth int) bool {
	if depth > maxNested {
		return false
	}
	switch x := t.Expr.(type) {
	case *ast.ParenExpr:
		return w.isFlat(declared{x.X, t.file}, depth)
	case *ast.Ident:
		if t.file.folder.readAll(w.Project); t.file.folder.types[x.Name].Expr != nil {
			return w.isFlat(t.file.folder.types[x.Name], depth+1)
		}
		return isBasic(x.Name)
	case *ast.SelectorExpr:
		if t.file == nil {
			return false
		}
		if to := w.imported(t.file, nameOf(x.X)); to != nil {
			to.readAll(w.Project)
			return w.isFlat(to.types[x.Sel.Name], depth+1)
		}
		switch nameOf(x) {
		case "context.Context", "templ.Component", "templ.SafeURL", "templ.CSSClass", "time.Time", "time.Duration", "time.Month", "time.Weekday":
			return true
		}
	case *ast.ArrayType:
		return x.Len != nil && w.isFlat(declared{x.Elt, t.file}, depth+1)
	case *ast.StructType:
		is, ok := w.flat[x]
		if !ok {
			is = !slices.ContainsFunc(x.Fields.List, func(one *ast.Field) bool { return !w.isFlat(declared{one.Type, t.file}, depth+1) })
			w.flat[x] = is
		}
		return is
	}
	return false
}

// typeOf returns the type of an expression, if the code tells that.
func (e *evaluator) typeOf(x ast.Expr, s *scope) declared {
	w := &setter{Project: e.Project, fn: &function{file: s.file}, scope: s}
	if s.of != nil {
		w.fn, w.scope = s.of.fn, nil
	}
	return w.typeOf(x, 0, 0)
}

// noted tells the type of a variable in a component, of which Go's parser doesn't know where
// it is declared. It is x, or the type of one of the results of x.
type noted struct {
	x       ast.Expr
	isValue bool
	result  int
}

const itsType = " type" // behind the name of a variable

func (s *scope) note(name string, t ast.Expr) {
	if s.of == nil {
		s.let(name+itsType, noted{x: t})
	}
}

// noteValue does that for one of several variables with the values that they get.
func (s *scope) noteValue(x ast.Expr, values []ast.Expr, i int) {
	name, ok := x.(*ast.Ident)
	switch {
	case !ok || s.of != nil:
	case len(values) == 1:
		s.let(name.Name+itsType, noted{values[0], true, i})
	case i < len(values):
		s.let(name.Name+itsType, noted{values[i], true, 0})
	default:
		s.let(name.Name+itsType, noted{})
	}
}

// typeOfNoted returns the type of a variable in a component.
func (w *setter) typeOfNoted(name string, depth int) declared {
	for s := w.scope; s != nil; s = s.up {
		t, ok := s.vars[name+itsType].(noted)
		switch {
		case !ok:
		case t.isValue:
			w := *w
			w.scope = s
			return w.typeOf(t.x, t.result, depth)
		default:
			return declared{t.x, s.file}
		}
	}
	return declared{}
}

func isBasic(name string) bool {
	return isWhole(name) || name == "error" || name == "string" || name == "bool" || strings.HasPrefix(name, "float")
}

// item returns the type of what is in a list or a map.
func (w *setter) item(t declared) declared {
	switch t = w.under(t); x := t.Expr.(type) {
	case *ast.ArrayType:
		return declared{x.Elt, t.file}
	case *ast.MapType:
		return declared{x.Value, t.file}
	case *ast.Ellipsis:
		return declared{x.Elt, t.file}
	case *ast.SelectorExpr:
		return foreign
	}
	return declared{}
}

// typeOf returns the type of an expression, if the code around it tells that. It is that of
// one of the results of a call.
func (w *setter) typeOf(x ast.Expr, result, depth int) (t declared) {
	if depth++; depth > 4*maxNested {
		return declared{}
	}
	switch x := x.(type) {
	case *ast.ParenExpr:
		return w.typeOf(x.X, 0, depth)
	case *ast.StarExpr:
		t = w.typeOf(x.X, 0, depth)
		if at, ok := t.Expr.(*ast.StarExpr); ok {
			t.Expr = at.X
		}
		return t
	case *ast.SliceExpr:
		t = w.typeOf(x.X, 0, depth)
		on := w.under(t)
		if a, ok := on.Expr.(*ast.ArrayType); ok && a.Len != nil { // a list of the same items
			return declared{&ast.ArrayType{Elt: a.Elt}, on.file}
		}
		return t
	case *ast.UnaryExpr:
		if t = w.typeOf(x.X, 0, depth); x.Op == token.AND && t.Expr != nil {
			return declared{&ast.StarExpr{X: t.Expr}, t.file}
		} else if x.Op == token.RANGE {
			m, isMap := w.under(t).Expr.(*ast.MapType)
			switch {
			case result == 1:
				return w.item(t)
			case isMap:
				return declared{m.Key, w.under(t).file}
			}
			return declared{}
		}
		return t
	case *ast.CompositeLit:
		return declared{x.Type, w.fn.file}
	case *ast.TypeAssertExpr:
		return declared{x.Type, w.fn.file}
	case *ast.IndexExpr:
		return w.item(w.typeOf(x.X, 0, depth))
	case *ast.Ident:
		return w.typeOfName(x, depth)
	case *ast.SelectorExpr:
		if !w.isPackage(x.X) {
			return w.typeOfField(w.typeOf(x.X, 0, depth), x.Sel.Name)
		}
		if to := w.imported(w.fn.file, nameOf(x.X)); to != nil {
			to.readAll(w.Project)
			return w.typeOfVar(to, x.Sel.Name, depth)
		}
		return foreign
	case *ast.CallExpr:
		return w.typeOfCall(x, result, depth)
	}
	return declared{}
}

// typeOfCall returns the type of one of the results of a call.
func (w *setter) typeOfCall(x *ast.CallExpr, result, depth int) declared {
	if w.isType(x.Fun) {
		return declared{x.Fun, w.fn.file}
	}
	if on, name, ok := w.library(generic(x.Fun)); ok {
		switch {
		case name == "append" && len(x.Args) > 0:
			return w.typeOf(x.Args[0], 0, depth)
		case (name == "new" || name == "make") && len(x.Args) > 0:
			return declared{x.Args[0], w.fn.file}
		}
		if on == "errors" || name == "Errorf" {
			return declared{ast.NewIdent("error"), w.fn.file}
		}
		return foreign
	}
	t, ok := w.types[x]
	if !ok {
		if all, _ := w.callees(x); len(all) > 0 {
			t = all[0]
		} else if fun, ok := x.Fun.(*ast.SelectorExpr); ok && isForeign(w.under(w.typeOf(fun.X, 0, depth))) {
			t = foreigner
		}
		w.types[x] = t
	}
	switch {
	case t == foreigner:
		return foreign
	case t != nil && result < len(t.gets):
		return declared{t.gets[result], t.file}
	}
	return declared{}
}

var foreigner = &function{}

// typeOfName returns the type of a variable.
func (w *setter) typeOfName(x *ast.Ident, depth int) declared {
	if x.Obj == nil {
		if w.scope != nil && w.scope.has(x.Name) {
			return w.typeOfNoted(x.Name, depth)
		}
		return w.typeOfVar(w.fn.file.folder, x.Name, depth)
	}
	isIt := func(one ast.Expr) bool { return one.Pos() == x.Obj.Pos() }
	switch d := x.Obj.Decl.(type) {
	case *ast.Field:
		return declared{d.Type, w.fn.file}
	case *ast.ValueSpec:
		if d.Type != nil {
			return declared{d.Type, w.fn.file}
		}
		if i := slices.IndexFunc(d.Names, func(n *ast.Ident) bool { return isIt(n) }); i >= 0 && len(d.Values) > 0 {
			return w.typeOfOne(d.Values, len(d.Names), i, depth)
		}
		return w.typeOfVar(w.fn.file.folder, x.Name, depth) // a constant with the type of the one before
	case *ast.AssignStmt:
		if i := slices.IndexFunc(d.Lhs, isIt); i >= 0 {
			return w.typeOfOne(d.Rhs, len(d.Lhs), i, depth)
		}
	}
	return declared{}
}

// typeOfOne returns the type of the value for one of n variables.
func (w *setter) typeOfOne(values []ast.Expr, n, i, depth int) declared {
	if len(values) == n {
		return w.typeOf(values[i], 0, depth)
	}
	return w.typeOf(values[0], i, depth)
}

// typeOfVar returns the type of a variable of a package.
func (w *setter) typeOfVar(f *folder, name string, depth int) declared {
	if t, ok := f.vars[name]; ok {
		return t
	}
	d, ok := f.values[name]
	if !ok {
		return declared{}
	}
	return (&setter{Project: w.Project, fn: &function{file: d.file}}).typeOf(d.Expr, 0, depth)
}

// typeOfField returns the type of a field, which can also be one of a struct in the struct.
func (w *setter) typeOfField(t declared, name string) declared {
	if isForeign(w.under(t)) {
		return foreign
	}
	e := &evaluator{Project: w.Project}
	for range maxNested {
		if t.Expr == nil {
			break
		}
		o, _ := e.typed(plain(t.Expr), t.file)
		if o.folder == nil {
			break
		}
		if t, ok := o.folder.fields[o.kind+"."+name]; ok {
			return t
		}
		in, _, _ := e.through(o.folder, o.kind, name, 0)
		if in == "" {
			break
		}
		t = o.folder.fields[o.kind+"."+in]
	}
	return declared{}
}

func (w *setter) isPackage(x ast.Expr) bool {
	name, ok := x.(*ast.Ident)
	return ok && name.Obj == nil && (w.fn.file.imports[name.Name] != "" || name.Name == "templ")
}

// isType reports whether something is a type, as in Links(menu).
func (w *setter) isType(x ast.Expr) bool {
	switch x := plainType(x).(type) {
	case *ast.Ident:
		return (x.Obj == nil || x.Obj.Kind == ast.Typ) && (x.Name == "any" || x.Name == "string" || w.fn.file.folder.kinds[x.Name] != 0)
	case *ast.SelectorExpr:
		if w.isPackage(x.X) {
			if to := w.imported(w.fn.file, nameOf(x.X)); to != nil {
				to.readAll(w.Project)
				return to.kinds[x.Sel.Name] != 0
			}
		}
	case *ast.ArrayType, *ast.MapType, *ast.InterfaceType, *ast.StructType, *ast.FuncType, *ast.ChanType:
		return true
	}
	return false
}

// library returns the name of a function of Go's library, or of templ, and that of its
// package, which is "" if it needs no import. ok is false for all others.
func (w *setter) library(fun ast.Expr) (on, name string, ok bool) {
	switch fun := fun.(type) {
	case *ast.Ident:
		f := w.fn.file.folder
		return "", fun.Name, fun.Obj == nil && f.function(w.Project, fun.Name) == nil && f.kinds[fun.Name] == 0 && f.views[fun.Name] == nil
	case *ast.SelectorExpr:
		if w.isPackage(fun.X) {
			on = nameOf(fun.X)
			return on, fun.Sel.Name, w.imported(w.fn.file, on) == nil
		}
	}
	return "", "", false
}

// generic returns a function or a type without the types that it is made with, as If for
// If[string].
func generic(fun ast.Expr) ast.Expr {
	switch in := fun.(type) {
	case *ast.IndexExpr:
		return in.X
	case *ast.IndexListExpr:
		return in.X
	}
	return fun
}

// callees returns the functions that a call can run. ok is false if it can also be one that
// isn't known.
func (w *setter) callees(x *ast.CallExpr) (all []*function, ok bool) {
	one, isKnown := w.runs[x]
	if !isKnown {
		one.all, one.ok = w.functions(x.Fun)
		w.runs[x] = one
	}
	return one.all, one.ok
}

type callees struct {
	all []*function
	ok  bool
}

func (w *setter) functions(fun ast.Expr) (all []*function, ok bool) {
	switch fun := generic(fun).(type) {
	case *ast.Ident:
		if fun.Obj == nil || fun.Obj.Kind == ast.Fun {
			return w.function(w.fn.file.folder, fun.Name)
		}
	case *ast.SelectorExpr:
		if !w.isPackage(fun.X) {
			return w.methods(fun)
		}
		if to := w.imported(w.fn.file, nameOf(fun.X)); to != nil {
			return w.function(to, fun.Sel.Name)
		}
	}
	return nil, false
}

// function returns a function, or a component as one.
func (w *setter) function(f *folder, name string) (all []*function, ok bool) {
	if fn := f.function(w.Project, name); fn != nil {
		return []*function{fn}, true
	}
	if v := f.views[name]; v != nil {
		return []*function{v.function()}, true
	}
	return nil, false
}

// methods does that for a method.
func (w *setter) methods(x *ast.SelectorExpr) (all []*function, ok bool) {
	name := x.Sel.Name
	t := w.typeOf(x.X, 0, 0)
	_, isAny := w.under(t).Expr.(*ast.InterfaceType)
	if t.Expr == nil || isAny { // it can be any with this name
		here := w.fn.file
		near := []*folder{here.folder}
		for name := range here.imports {
			if to := w.imported(here, name); to != nil {
				near = append(near, to)
			}
		}
		for _, f := range near {
			f.readAll(w.Project)
			all = append(all, f.named[name]...)
			for _, v := range w.Project.methods[name] {
				if v.file.folder == f {
					all = append(all, v.function())
				}
			}
		}
		return all, len(all) > 0
	}
	if isForeign(w.under(t)) {
		return nil, false
	}
	e := &evaluator{Project: w.Project}
	if o, _ := e.typed(plain(t.Expr), t.file); o.folder != nil {
		e.inside(o.folder, o.kind, 0, func(f *folder, kind string) bool {
			all, ok = w.function(f, kind+"."+name)
			return ok
		})
	}
	return all, ok
}
