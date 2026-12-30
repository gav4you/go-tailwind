package templpages

import (
	"go/ast"
	"go/token"
	"maps"
	"slices"
	"strings"
)

// This file has what is done about code that isn't gone through step by step: a loop of
// which it isn't known how often it runs, or a function without a name that runs later. All
// that it changes is unknown from then on, whatever name the code has for it.

// forgetChanged forgets all that some code changes, which runs several times, or later. A
// list or a text that only gets longer there still has what it had. If the code only runs
// in a loop, after has to be called behind that.
func (e *evaluator) forgetChanged(code ast.Node, isLater bool, s *scope) (after func()) {
	f := &forgetter{sharer: sharer{evaluator: e, s: s, names: map[string]*local{}}, isLater: isLater}
	f.visit(code)
	f.lookUp()
	f.forget()
	return f.after
}

// forgetter finds out what some code changes.
type forgetter struct {
	sharer
	isLater bool // whether the code that is looked at runs later
	gets    []get
	uses    []use
	sets    []set
	longer  []ast.Expr // the lists that append gets
}

// get says that a variable gets a value.
type get struct {
	name string
	from ast.Expr
}

// use is something that the code does with what can have another name.
type use struct {
	x       ast.Expr
	what    useOf
	method  string          // the one that changes it, or ""
	ways    func() []string // returns the ways to what changes in it. It is nil if that can be anything.
	isLater bool
}

type useOf int

const (
	fills   useOf = iota // it gets another value, as p.Class or all[0] do
	changes              // a method can change it, or something has a pointer to it
	lends                // a function gets it, which can change what it has a pointer to
	keeps                // it gets another name, of which nothing is known later
)

// set is a variable from outside that gets another value.
type set struct {
	name    *ast.Ident
	longer  func(was value) value // what it can have from now on
	isLater bool
}

func anything(value) value { return nil }

func moreText(was value) value { return append(slices.Clone(asText(was)), more...) }

func (f *forgetter) use(x ast.Expr, what useOf) { f.add(use{x: x, what: what}) }

// add notes a use. Of code that runs later it is taken that it changes all that it gets. To
// find out more would take most of the time in large projects, and hardly any page needs it.
func (f *forgetter) add(one use) {
	if one.isLater = f.isLater; f.isLater {
		one.method, one.ways = "", nil
	}
	f.uses = append(f.uses, one)
}

func (f *forgetter) visit(code ast.Node) {
	ast.Inspect(code, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			was := f.isLater
			f.isLater = true
			f.visit(n.Body)
			f.isLater = was
			return false
		case *ast.AssignStmt:
			for i, to := range n.Lhs {
				f.assign(to, n.Rhs[min(i, len(n.Rhs)-1)], n.Tok)
			}
		case *ast.ValueSpec:
			for i, to := range n.Names {
				if len(n.Values) > 0 {
					f.assign(to, n.Values[min(i, len(n.Values)-1)], token.DEFINE)
				}
			}
		case *ast.IncDecStmt:
			f.set(n.X, anything)
		case *ast.RangeStmt:
			item := &ast.IndexExpr{X: n.X, Index: &ast.BadExpr{}}
			if n.Value != nil {
				f.assign(n.Value, item, n.Tok)
			}
			if n.Key != nil && !f.hasPlainKeys(n.X) { // for item := range slices.Values(menu)
				f.assign(n.Key, item, n.Tok)
				f.assign(n.Key, n.X, n.Tok)
			} else if n.Key != nil && n.Tok == token.ASSIGN {
				f.set(n.Key, anything)
			}
		case *ast.SendStmt:
			f.use(n.Value, keeps)
		case *ast.ReturnStmt:
			for _, x := range n.Results {
				if f.isLater {
					f.use(x, keeps)
				}
			}
		case *ast.GoStmt:
			f.keepAll(n.Call.Args)
		case *ast.DeferStmt:
			f.keepAll(n.Call.Args)
		case *ast.UnaryExpr:
			if n.Op == token.AND && isPath(n.X) {
				f.use(n.X, changes)
			}
		case *ast.CallExpr:
			f.call(n)
		}
		return true
	})
}

// hasPlainKeys reports whether what a loop has first in each round is a number or a text.
func (f *forgetter) hasPlainKeys(x ast.Expr) bool {
	if x, ok := x.(*ast.CallExpr); ok {
		on, name := f.callee(x.Fun)
		if on == "slices" || on == "maps" {
			return name == "Backward" || name == "All"
		}
	}
	w := f.setterOf(&function{})
	t := w.under(f.typeOf(x, f.s))
	switch t := t.Expr.(type) {
	case *ast.ArrayType, *ast.Ellipsis:
		return true
	case *ast.MapType:
		return w.isFlat(declared{t.Key, w.under(f.typeOf(x, f.s)).file}, 0)
	case *ast.Ident:
		return isBasic(t.Name)
	case nil:
		if isPath(x) {
			v := f.look(x, f.s)
			o, isObject := v.(*object)
			return v != nil && (!isObject || o.isWhole)
		}
	}
	return false
}

func (f *forgetter) keepAll(all []ast.Expr) {
	for _, x := range all {
		f.use(x, keeps)
	}
}

func (f *forgetter) assign(to, from ast.Expr, how token.Token) {
	if at, ok := to.(*ast.IndexExpr); ok { // the key of a map can be a pointer
		f.use(at.Index, keeps)
	}
	if name, ok := to.(*ast.Ident); ok {
		f.gets = append(f.gets, get{name.Name, from})
	}
	switch how {
	case token.DEFINE:
	case token.ADD_ASSIGN:
		f.set(to, moreText)
	case token.ASSIGN:
		if add, ok := from.(*ast.CallExpr); ok && nameOf(add.Fun) == "append" && len(add.Args) > 0 && nameOf(add.Args[0]) == nameOf(to) {
			f.set(to, func(was value) value { return f.known("", "append", []value{was, andMore{}}, f.s) })
			return
		}
		f.use(from, keeps)
		f.set(to, anything)
	default:
		f.set(to, anything)
	}
}

func (f *forgetter) set(to ast.Expr, longer func(was value) value) {
	if name, ok := to.(*ast.Ident); ok {
		f.sets = append(f.sets, set{name, longer, f.isLater})
	} else {
		f.use(to, fills)
	}
}

func (f *forgetter) call(x *ast.CallExpr) {
	if v := f.view(x.Fun, f.s); v != nil {
		fn := v.function()
		if fun, ok := x.Fun.(*ast.SelectorExpr); ok && fn.recv.name != "" {
			f.add(use{x: fun.X, what: changes, ways: func() []string { return f.waysIn(fn, fn.recv.name) }})
		}
		f.gives(x, fn)
		return
	}
	on, name := f.callee(x.Fun)
	if fun, ok := x.Fun.(*ast.SelectorExpr); ok && on == aMethod && isPath(fun.X) {
		if !isWrite(name) {
			f.add(use{x: fun.X, what: changes, method: name})
		} else if marksOf(f.look(fun.X, f.s)) == nil { // of a strings.Builder
			f.set(fun.X, moreText)
		}
	}
	switch {
	case on == "" && name == "append" && len(x.Args) > 1:
		f.longer = append(f.longer, x.Args[0])
		f.keepAll(x.Args[1:])
	default:
		var fn *function
		if on == "" {
			fn = f.s.file.folder.function(f.Project, name)
		} else if to := f.imported(f.s.file, on); to != nil {
			fn = to.function(f.Project, name)
		}
		if fn != nil {
			f.gives(x, fn)
			return
		}
		for _, one := range x.Args[:f.lends(on, name, x, f.s)] {
			f.use(one, lends)
		}
	}
}

// gives notes what a function can change in what it gets.
func (f *forgetter) gives(x *ast.CallExpr, fn *function) {
	for i, one := range x.Args {
		f.add(use{x: one, what: lends, ways: func() []string { return f.waysIn(fn, fn.param(i).name) }})
	}
}

// param returns what a function has for the argument at a place.
func (fn *function) param(i int) param {
	if len(fn.params) == 0 {
		return param{}
	}
	return fn.params[min(i, len(fn.params)-1)]
}

// lookUp finds what the variables of the code can be. It can need several rounds, as for
// n = n.Next, but not more than there are variables.
func (f *forgetter) lookUp() {
	for _, one := range f.gets {
		f.names[one.name] = &local{leadsTo: map[*value]bool{}, roots: map[string]bool{}}
	}
	isFirst := true
	for isNew := true; isNew && f.left > 0; isFirst = false {
		isNew = false
		for _, one := range f.gets {
			f.left--
			f.roots = map[string]bool{}
			to := f.names[one.name]
			all, marks := f.of(one.from)
			var in []*value
			for _, v := range all {
				if in = reached(copied(v), true, in); !isFirst || slices.ContainsFunc(to.values, func(o value) bool { return isEqual(o, v) }) {
					continue
				}
				if len(to.values) < maxBranches {
					to.values = append(to.values, v)
				} else {
					marks = reached(copied(v), true, marks)
				}
			}
			for i, m := range append(marks, in...) {
				if to.leadsTo[m] {
					continue
				}
				if to.leadsTo[m], isNew = true, true; !isFirst || i < len(marks) {
					to.marks = append(to.marks, m)
				}
			}
			for name := range f.roots {
				isNew = isNew || !to.roots[name]
				to.roots[name] = true
			}
		}
	}
}

func (f *forgetter) forget() {
	var now, later []*value // the marks of what changes
	var filled, changed, lost []ast.Expr
	loose := map[string]bool{}
	for _, one := range f.uses {
		f.roots = map[string]bool{}
		marks := &now
		if one.isLater || one.what == keeps {
			marks = &later
		}
		isOutside := !one.isLater && f.s.has(rootOf(one.x))
		all, others := f.of(one.x)
		if one.ways != nil {
			if one.what == lends && others == nil && pointersIn(one.x) == nil && !slices.ContainsFunc(all, func(v value) bool { return v != nil && canShare(v) }) {
				continue // whatever changes, nothing is known of it, and finding out can take long
			}
			ways := one.ways()
			if ways == nil || others == nil && !slices.ContainsFunc(all, func(v value) bool {
				return v == nil || slices.ContainsFunc(ways, func(way string) bool { return f.isChanged(v, way) })
			}) {
				continue
			}
		}
		switch one.what {
		case fills:
			if *marks = f.holders(holder(one.x), *marks); isOutside {
				filled = append(filled, fixed(one.x))
			}
		case changes:
			if one.method != "" && !slices.ContainsFunc(all, func(v value) bool { return v == nil || f.canChange(v, one.method) }) {
				continue
			}
			if *marks = f.holders(one.x, *marks); isOutside {
				changed = append(changed, fixed(one.x))
			}
		default:
			*marks = append(*marks, others...)
			for _, v := range all {
				*marks = reached(copied(v), one.what == keeps, *marks)
			}
			for _, x := range pointersIn(one.x) {
				if one.what == keeps {
					lost = append(lost, fixed(x))
				} else {
					*marks = f.in(x, *marks)
				}
			}
			if others == nil && !slices.ContainsFunc(all, canShare) {
				continue
			}
		}
		if one.isLater {
			maps.Copy(loose, f.roots)
		}
	}
	f.after()
	for _, x := range filled {
		f.fill(x, f.s)
	}
	for _, x := range changed {
		f.spoil(x, f.s)
	}
	f.changed(unique(now), nil, f.s)
	f.gone(unique(later), f.s)
	for _, x := range lost {
		f.lose(x, f.s)
	}
	for name := range loose {
		f.loosen(ast.NewIdent(name), f.s)
	}
	for _, one := range f.sets { // last, because what a variable had can have other names
		if one.isLater {
			f.loosen(one.name, f.s)
		} else if was, ok := f.s.get(one.name.Name); ok {
			f.put(one.name.Name, one.longer(was), f.s)
			f.gone(lostIn(f.s.now(one.name.Name), []value{was}), f.s) // it may still be that
		}
	}
}

// after notes that each round of a loop writes behind the same list.
func (f *forgetter) after() {
	for _, x := range f.longer {
		all, _ := f.of(x)
		for _, v := range all {
			if l, ok := v.(list); ok {
				f.written(l, f.s)
			}
		}
	}
}

// pointersIn returns what there are pointers to in an expression, as x in &Data{Name: &x}.
func pointersIn(x ast.Expr) (all []ast.Expr) {
	ast.Inspect(x, func(n ast.Node) bool {
		if at, ok := n.(*ast.UnaryExpr); ok && at.Op == token.AND && isPath(at.X) {
			all = append(all, at.X)
		}
		_, isFunc := n.(*ast.FuncLit)
		return !isFunc
	})
	return all
}

// rootOf returns the name of the variable in which something is, as p for p.Items[0].
func rootOf(x ast.Expr) string {
	for {
		switch in := plain(x).(type) {
		case *ast.Ident:
			return in.Name
		case *ast.IndexExpr:
			x = in.X
		case *ast.SelectorExpr:
			x = in.X
		case *ast.SliceExpr:
			x = in.X
		default:
			return ""
		}
	}
}

// holder returns what something is in, as p for p.Class.
func holder(x ast.Expr) ast.Expr {
	switch in := x.(type) {
	case *ast.SelectorExpr:
		return in.X
	case *ast.IndexExpr:
		return in.X
	case *ast.StarExpr:
		return in.X
	case *ast.ParenExpr:
		return holder(in.X)
	}
	return x
}

// fixed returns a path without the places in it that can be others each time.
func fixed(x ast.Expr) ast.Expr {
	switch in := x.(type) {
	case *ast.SelectorExpr:
		return &ast.SelectorExpr{X: fixed(in.X), Sel: in.Sel}
	case *ast.IndexExpr:
		at := in.Index
		if _, ok := at.(*ast.BasicLit); !ok {
			at = &ast.BadExpr{}
		}
		return &ast.IndexExpr{X: fixed(in.X), Index: at}
	case *ast.StarExpr:
		return &ast.StarExpr{X: fixed(in.X)}
	case *ast.ParenExpr:
		return fixed(in.X)
	}
	return x
}

// canShare reports whether a value can be something that has another name too. What a
// function gets as a copy, it is taken to leave alone.
func canShare(v value) bool {
	switch v := v.(type) {
	case text, bool, int, *call, either:
		return false
	case *object:
		return v.isShared || v.isMap
	}
	return true
}

// sharer finds out what an expression can be, and what it can have in it.
type sharer struct {
	*evaluator
	s     *scope
	names map[string]*local // the variables of code that isn't gone through
	roots map[string]bool   // the variables from outside that were looked at
}

// local is what a variable of such code can be.
type local struct {
	values  []value
	marks   []*value // of what it can also be, or have in it
	leadsTo map[*value]bool
	roots   map[string]bool // the variables from outside that it has something of
}

// copied is like own, but a list in it has no mark, because that would be a new one each time.
func copied(v value) value {
	if o := structIn(v); o != nil {
		c := o.clone()
		c.marks, c.hasMarks, c.open = nil, false, nil
		for name, one := range c.fields {
			c.fields[name] = copied(one)
		}
		return c
	}
	if l, ok := v.(list); ok && l.isArray {
		l.all, l.marks = slices.Clone(l.all), nil
		for i, one := range l.all {
			l.all[i] = copied(one)
		}
		return l
	}
	return v
}

// leak notes that x gets a name of which nothing is known.
func (e *evaluator) leak(x ast.Expr, s *scope) {
	switch x.(type) {
	case *ast.BasicLit, *ast.BinaryExpr, *ast.Ident, *ast.FuncLit:
	default:
		e.gone((&sharer{evaluator: e, s: s}).in(x, nil), s)
	}
}

// in adds the marks of all that x leads to.
func (f *sharer) in(x ast.Expr, marks []*value) []*value {
	all, others := f.of(x)
	marks = append(marks, others...)
	for _, v := range all {
		marks = reached(copied(v), true, marks)
	}
	return unique(marks)
}

func unique(marks []*value) []*value {
	has := make(map[*value]bool, len(marks))
	return slices.DeleteFunc(marks, func(m *value) bool {
		was := has[m]
		has[m] = true
		return was
	})
}

// holders adds the marks of what changes if something in x does.
func (f *sharer) holders(x ast.Expr, marks []*value) []*value {
	x = plain(x)
	all, others := f.of(x)
	marks = append(marks, others...)
	isIn := false // whether it is a part of something else, as a struct can be
	for _, v := range all {
		marks = append(marks, marksOf(v)...)
		o, ok := v.(*object)
		isIn = isIn || v == zero{} || ok && !o.isShared && !o.isMap
	}
	if _, isName := x.(*ast.Ident); isIn && !isName {
		return f.holders(holder(x), marks)
	}
	return marks
}

// of returns the values that x can be, and the marks of what it can also be, or have in it.
func (f *sharer) of(x ast.Expr) (all []value, marks []*value) {
	switch x := x.(type) {
	case *ast.ParenExpr:
		return f.of(x.X)
	case *ast.StarExpr:
		return f.of(x.X)
	case *ast.TypeAssertExpr:
		return f.of(x.X)
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return f.of(x.X)
		}
	case *ast.Ident:
		one := f.names[x.Name]
		v, ok := f.s.get(x.Name)
		if ok && f.roots != nil {
			f.roots[x.Name] = true
		}
		switch {
		case one == nil && !ok: // setBy finds out what changes in a variable of the package
			return []value{nil}, nil
		case one == nil:
			return []value{f.look(x, f.s)}, nil
		case ok && v != nil:
			all = append(all, v)
		}
		if f.roots != nil {
			maps.Copy(f.roots, one.roots)
		}
		for _, v := range one.values {
			all = append(all, copied(v))
		}
		return all, slices.Clip(one.marks)
	case *ast.SelectorExpr:
		if name, ok := x.X.(*ast.Ident); ok && !f.s.has(name.Name) && f.names[name.Name] == nil && f.s.file.imports[name.Name] != "" {
			return []value{nil}, nil // a variable of another package
		}
		on, marks := f.of(x.X)
		for _, v := range on {
			switch v := v.(type) {
			case nil, zero:
				all = append(all, v)
			case *object:
				one := f.field(v, x.Sel.Name)
				if f.isPlain(v.folder, v.kind, x.Sel.Name) {
					one = false // whatever it is, it leads to nothing
				} else if o, ok := one.(*object); ok && slices.Contains(o.marks, abroad) && v.fields[x.Sel.Name] == nil {
					c := *o
					c.marks = []*value{abroad} // the other one is new each time
					one = &c
				}
				all = append(all, one)
			}
		}
		return all, marks
	case *ast.IndexExpr:
		on, marks := f.of(x.X)
		for _, v := range on {
			items, isAll := itemsOf(v)
			for _, one := range items {
				all = append(all, one.value)
			}
			if !isAll {
				all = append(all, nil)
			}
		}
		return all, marks
	case *ast.SliceExpr:
		if all, marks = f.of(x.X); f.names != nil { // append can write into the list then
			for _, v := range all {
				if l, ok := v.(list); ok {
					all = append(all, l.part(nil, nil, false))
				}
			}
		}
		return all, marks
	case *ast.CompositeLit:
		for _, one := range x.Elts {
			if pair, ok := one.(*ast.KeyValueExpr); ok {
				one = pair.Value
			}
			marks = f.in(one, marks)
		}
	case *ast.CallExpr:
		return f.result(x)
	}
	return all, marks
}

// result is like of, for what a call gives back.
func (f *sharer) result(x *ast.CallExpr) (all []value, marks []*value) {
	if f.view(x.Fun, f.s) != nil {
		return nil, nil
	}
	on, name := f.callee(x.Fun)
	switch {
	case len(x.Args) == 1 && f.names[nameOf(plain(x.Fun))] == nil && f.isType(x.Fun, f.s):
		return f.of(x.Args[0])
	case on == "" && name == "append" && len(x.Args) > 0:
		all, marks = f.of(x.Args[0])
		for _, one := range x.Args[1:] {
			marks = f.in(one, marks)
		}
		return all, marks
	case on == "cmp" && name == "Or":
		for _, one := range x.Args {
			more, others := f.of(one)
			all, marks = append(all, more...), append(marks, others...)
		}
		return all, marks
	case isNew(on, name) || f.names == nil && on != "slices" && on != "maps":
		return nil, nil
	}
	if fun, ok := x.Fun.(*ast.SelectorExpr); ok && on == aMethod {
		marks = f.in(fun.X, marks)
	}
	for _, one := range x.Args {
		marks = f.in(one, marks)
	}
	return nil, marks
}

const aMethod = "." // in place of the package that a function is of

// callee returns the name of a function, and that of the package if it is one of another
// package.
func (f *sharer) callee(fun ast.Expr) (on, name string) {
	switch fun := generic(fun).(type) {
	case *ast.Ident:
		if !f.s.has(fun.Name) && f.names[fun.Name] == nil {
			return "", fun.Name
		}
	case *ast.SelectorExpr:
		if id, ok := fun.X.(*ast.Ident); ok && !f.s.has(id.Name) && f.names[id.Name] == nil && (f.s.file.imports[id.Name] != "" || id.Name == "templ") {
			return id.Name, fun.Sel.Name
		}
		return aMethod, fun.Sel.Name
	}
	return "?", "?"
}

// isPlain reports whether a field of a struct is a number, a text or the like, which has no
// pointers in it.
func (e *evaluator) isPlain(f *folder, kind, field string) bool {
	if f == nil {
		return false
	}
	t, ok := f.fields[kind+"."+field]
	if in, _, _ := e.through(f, kind, field, 0); !ok && in != "" {
		if t = f.fields[kind+"."+in]; t.Expr == nil {
			return false
		}
		o, _ := e.typed(plain(t.Expr), t.file)
		return e.isPlain(o.folder, o.kind, field)
	}
	switch name := e.basic(t); name {
	case "string", "bool", "time.Time", "time.Duration":
		return true
	default:
		return strings.HasPrefix(name, "float") || isWhole(name)
	}
}

// isNumber reports whether a type is one of the whole numbers.
func (e *evaluator) isNumber(t ast.Expr, f *file) bool { return isWhole(e.basic(declared{t, f})) }

func isWhole(name string) bool {
	return strings.HasPrefix(name, "int") || strings.HasPrefix(name, "uint") || name == "byte" || name == "rune"
}

// basic returns the name of the type of Go that a type is, or "".
func (e *evaluator) basic(t declared) string {
	for range maxNested {
		switch x := t.Expr.(type) {
		case *ast.Ident:
			next, ok := t.file.folder.types[x.Name]
			if !ok {
				return x.Name
			}
			t = next
		case *ast.SelectorExpr:
			in := e.imported(t.file, nameOf(x.X))
			if in == nil {
				return nameOf(x)
			}
			in.readAll(e.Project)
			t = in.types[x.Sel.Name]
		default:
			return ""
		}
	}
	return ""
}

// isType reports whether an expression is a type, as in any(x).
func (e *evaluator) isType(x ast.Expr, s *scope) bool {
	switch x := plain(x).(type) {
	case *ast.Ident:
		return !s.has(x.Name) && (x.Name == "any" || x.Name == "string" || s.file.folder.kinds[x.Name] != 0)
	case *ast.ArrayType, *ast.MapType, *ast.InterfaceType, *ast.StructType, *ast.FuncType, *ast.ChanType:
		return true
	}
	return false
}

// isNew reports whether what a function gives back has nothing of what it gets.
func isNew(on, name string) bool {
	switch on {
	case "templ", "fmt", "strings", "cmp", "strconv", "log", "slog", "utf8":
		return true
	case "slices", "maps":
		for _, one := range [...]string{"BinarySearch", "Compare", "Contains", "Equal", "Index", "IsSorted", "Keys"} {
			if strings.HasPrefix(name, one) {
				return true
			}
		}
	case "":
		switch name {
		case "len", "cap", "min", "max", "new", "make", "string", "int", "copy":
			return true
		}
	case aMethod:
		return name == "String" || name == "Error"
	}
	return false
}
