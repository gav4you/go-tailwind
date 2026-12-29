package templpages

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// This file finds out which variables of a package stay what they are at first. Code can
// change what is in one under another name, as in
//
//	for _, item := range menu {
//		if item.URL == at {
//			item.Group.IsOpen = true
//		}
//	}
//
// For each variable it notes the ways to what changes. Here that is ".Group.IsOpen=" for
// item, and "*|.Group.IsOpen=" for menu. What is on the way tells whether that changes the
// menu: it does if Group is a pointer to something.
//
// A way has these steps:
//
//	.Name  a field
//	*      any of the items of a list, or of the values of a map
//	|      a copy of it
//	&      a pointer to it
//
// and one of these at its end:
//
//	=      it gets another value
//	!      a method runs on it, or it changes through a pointer to it
//	+      append writes behind it, which can be in the middle of a list
//	?      anything in it can change
//
// or nothing, if a function gets it that can do anything with it.

// spot is the place of something: a variable, and the way to it from there.
type spot struct{ name, way string }

// ways has the ways to what changes, by the names of the variables.
type ways map[string]map[string]bool

const maxWay = 200 // for n = n.Next

// add adds a way, and reports whether it is a new one.
func (c ways) add(name, way string) bool {
	way = strings.ReplaceAll(way, "||", "|")
	if c[name] == nil {
		c[name] = map[string]bool{}
	}
	if len(c[name]) > maxBranches || len(way) > maxWay {
		way = "?"
	}
	isNew := !c[name][way]
	c[name][way] = true
	return isNew
}

// firstStep returns the first step of a way.
func firstStep(way string) string {
	if way == "" || way[0] != '.' {
		return way[:min(1, len(way))]
	}
	if n := strings.IndexAny(way[1:], ".*|&=!+?"); n >= 0 {
		return way[:n+1]
	}
	return way
}

// behindWay returns the rest of a way behind the way to, or "" if what changes has that in
// it. ok is false if nothing changes there.
func behindWay(way, to string) (rest string, ok bool) {
	for ; to != ""; to = to[len(firstStep(to)):] {
		step := firstStep(strings.TrimLeft(way, "|&"))
		if step == "" || step == "!" || step == "?" {
			return strings.TrimLeft(way, "|&!"), true
		}
		if step == "=" || step == "+" || !isSameStep(step, firstStep(to)) {
			return "", false
		}
		way = strings.TrimLeft(way, "|&")[len(step):]
	}
	return way, strings.TrimLeft(way, "|&") != "="
}

// isSameStep reports whether two steps can lead to the same. A * stands for a field too, as
// in Link{"/", "Home"}.
func isSameStep(a, b string) bool { return a == b || a == "*" || b == "*" }

// setter goes through a function.
type setter struct {
	*Project
	fn     *function
	own    map[string]bool // the names of the variables that aren't of the package
	set    ways
	others []alias
	gives  [2][]spot // the results
}

// alias says that something has another name.
type alias struct{ to, from spot }

// setIn returns what a function changes in its variables, and in those of its package. These
// have a / in front of their names.
func (p *Project) setIn(fn *function) ways {
	if fn.set != nil {
		return fn.set
	}
	w := &setter{Project: p, fn: fn, own: map[string]bool{fn.recv.name: true}, set: ways{}}
	fn.set = w.set
	for _, one := range fn.params {
		w.own[one.name] = true
	}
	for i, name := range fn.results {
		if w.own[name] = true; i < len(w.gives) {
			w.gives[i] = append(w.gives[i], spot{name, ""})
		}
	}
	for _, one := range fn.body {
		w.visit(one, false)
	}
	w.spread()
	for i, all := range w.gives {
		fn.gives[i] = w.origins(all)
	}
	return w.set
}

// setBy returns what the code of a package changes in its variables.
func (p *Project) setBy(f *folder) ways {
	if f.sets != nil {
		return f.sets
	}
	w := &setter{Project: p, own: map[string]bool{}, set: ways{}}
	f.sets = w.set
	for _, file := range f.files {
		w.fn = &function{file: file}
		all := slices.Clone(file.funcs)
		for _, x := range file.vars {
			all = append(all, &function{file: file, body: []ast.Stmt{&ast.ExprStmt{X: x}}})
		}
		for _, fn := range all {
			for name, ways := range p.setIn(fn) {
				if strings.HasPrefix(name, "/") {
					for way := range ways {
						w.set.add(name, way)
					}
				}
			}
		}
	}
	for name, one := range f.values {
		w.fn = &function{file: one.file}
		w.stored(spot{"/" + name, ""}, one.Expr, 0)
	}
	w.spread()
	return w.set
}

func (w *setter) visit(code ast.Node, isInner bool) {
	ast.Inspect(code, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			w.visit(n.Type, true)
			w.visit(n.Body, true)
			return false
		case *ast.Field:
			for _, name := range n.Names {
				w.own[name.Name] = true
			}
		case *ast.AssignStmt:
			for i, to := range n.Lhs {
				from, result := n.Rhs[min(i, len(n.Rhs)-1)], 0
				if len(n.Rhs) < len(n.Lhs) {
					result = i
				}
				w.assign(to, from, result, n.Tok)
			}
		case *ast.ValueSpec:
			for i, to := range n.Names {
				if w.own[to.Name] = true; len(n.Values) == len(n.Names) {
					w.assign(to, n.Values[i], 0, token.DEFINE)
				} else if len(n.Values) == 1 {
					w.assign(to, n.Values[0], i, token.DEFINE)
				}
			}
		case *ast.RangeStmt:
			if n.Key != nil {
				w.assign(n.Key, nil, 0, n.Tok)
			}
			if n.Value != nil {
				w.assign(n.Value, &ast.IndexExpr{X: n.X}, 0, n.Tok)
			}
		case *ast.IncDecStmt:
			w.assign(n.X, nil, 0, token.ASSIGN)
		case *ast.SendStmt:
			w.lend(n.Value, "", "", anyWay)
		case *ast.ReturnStmt:
			for i := range w.gives {
				if len(n.Results) == 0 || isInner {
					break
				}
				x, result := n.Results[min(i, len(n.Results)-1)], 0
				if len(n.Results) == 1 {
					result = i
				}
				w.gives[i] = append(w.gives[i], w.paths(x, result)...)
			}
		case *ast.CallExpr:
			w.call(n)
		}
		return true
	})
}

var (
	anyWay  = map[string]bool{"": true}
	noMarks = strings.NewReplacer("|", "", "&", "")
)

// assign notes that something gets a value, which is one of the results if from is a call.
func (w *setter) assign(to, from ast.Expr, result int, how token.Token) {
	if name, ok := to.(*ast.Ident); ok && how == token.DEFINE {
		w.own[name.Name] = true
	}
	end := "="
	if _, ok := to.(*ast.StarExpr); ok {
		end = "!"
	}
	for _, one := range w.paths(to, 0) {
		if how != token.DEFINE {
			w.set.add(one.name, one.way+end)
		}
		if from != nil {
			one.way = noMarks.Replace(one.way)
			w.stored(one, from, result)
		}
	}
}

func (w *setter) stored(to spot, from ast.Expr, result int) {
	w.inside(from, result, "", func(way string, from spot) {
		if at := (spot{to.name, to.way + way}); at != from {
			w.others = append(w.others, alias{at, from})
		}
	})
}

// lend notes that a function gets something, and what it changes in it.
func (w *setter) lend(x ast.Expr, way, mark string, ways map[string]bool) {
	w.inside(x, 0, way, func(at string, from spot) {
		for way := range ways {
			if rest, ok := behindWay(way, at); ok {
				w.set.add(from.name, from.way+mark+"|"+rest)
			}
		}
	})
}

// inside calls has for all that has a name in what an expression makes, as nav in
// Page{Nav: nav}, with the way to it there.
func (w *setter) inside(x ast.Expr, result int, way string, has func(way string, from spot)) {
	switch x := x.(type) {
	case *ast.ParenExpr:
		w.inside(x.X, result, way, has)
		return
	case *ast.UnaryExpr:
		if lit, ok := x.X.(*ast.CompositeLit); ok {
			w.inside(lit, 0, way, has)
			return
		}
	case *ast.CompositeLit:
		_, isList := x.Type.(*ast.ArrayType)
		_, isMap := x.Type.(*ast.MapType)
		for _, one := range x.Elts {
			step := "*"
			if pair, ok := one.(*ast.KeyValueExpr); ok {
				one = pair.Value
				if key, ok := pair.Key.(*ast.Ident); ok && !isList && !isMap {
					step = "." + key.Name
				}
			}
			w.inside(one, 0, way+step, has)
		}
		return
	case *ast.CallExpr:
		if w.isAppend(x) {
			for i, one := range x.Args {
				step := ""
				if i > 0 && !x.Ellipsis.IsValid() {
					step = "*"
				}
				w.inside(one, 0, way+step, has)
			}
			return
		}
	}
	for _, from := range w.paths(x, result) {
		has(way, from)
	}
}

func (w *setter) isAppend(x *ast.CallExpr) bool {
	return nameOf(x.Fun) == "append" && !w.own["append"] && len(x.Args) > 0
}

// behind returns what is a step further than an expression.
func (w *setter) behind(x ast.Expr, step string) (all []spot) {
	w.inside(x, 0, "", func(way string, from spot) {
		if way == "" {
			all = append(all, spot{from.name, from.way + step})
		} else if first := firstStep(way); first == way && isSameStep(first, step) {
			all = append(all, from)
		}
	})
	return all
}

// paths returns what an expression can be.
func (w *setter) paths(x ast.Expr, result int) (all []spot) {
	step := ""
	switch x := x.(type) {
	case *ast.Ident:
		switch x.Name {
		case "_", "nil", "true", "false":
			return nil
		}
		if !w.own[x.Name] {
			return []spot{{"/" + x.Name, ""}}
		}
		return []spot{{x.Name, ""}}
	case *ast.ParenExpr:
		return w.paths(x.X, result)
	case *ast.StarExpr:
		return w.paths(x.X, 0)
	case *ast.TypeAssertExpr:
		return w.paths(x.X, 0)
	case *ast.SliceExpr:
		all, step = w.paths(x.X, 0), "&"
	case *ast.UnaryExpr:
		if x.Op != token.AND {
			return nil
		}
		all, step = w.paths(x.X, 0), "&"
	case *ast.SelectorExpr:
		if w.isPackage(x.X) {
			return nil // a variable of it
		}
		return w.behind(x.X, "."+x.Sel.Name)
	case *ast.IndexExpr:
		return w.behind(x.X, "*")
	case *ast.CallExpr:
		return w.given(x, result)
	}
	for i := range all {
		all[i].way += step
	}
	return all
}

func (w *setter) isPackage(x ast.Expr) bool {
	name, ok := x.(*ast.Ident)
	return ok && !w.own[name.Name] && (w.fn.file.imports[name.Name] != "" || name.Name == "templ")
}

// callee returns the function of a call, and what it is on if it is a method. canChange is
// false if it leaves alone all that it gets.
func (w *setter) callee(x *ast.CallExpr) (fn *function, recv ast.Expr, canChange bool) {
	fun := x.Fun
	switch in := fun.(type) {
	case *ast.IndexExpr:
		fun = in.X
	case *ast.IndexListExpr:
		fun = in.X
	}
	folder := w.fn.file.folder
	switch fun := fun.(type) {
	case *ast.Ident:
		if w.own[fun.Name] {
			return nil, nil, true
		}
		return folder.funcs[fun.Name], nil, !isPure("", fun.Name) && folder.kinds[fun.Name] == 0 && folder.views[fun.Name] == nil
	case *ast.SelectorExpr:
		if !w.isPackage(fun.X) {
			return folder.funcs["."+fun.Sel.Name], fun.X, true
		}
		on := nameOf(fun.X)
		if in := w.imported(w.fn.file, on); in != nil {
			fn = in.function(w.Project, fun.Sel.Name)
			return fn, nil, in.views[fun.Sel.Name] == nil
		}
		return nil, nil, !isPure(on, fun.Sel.Name)
	case *ast.ArrayType, *ast.MapType, *ast.InterfaceType:
		return nil, nil, false
	}
	return nil, nil, true
}

func (w *setter) call(x *ast.CallExpr) {
	if w.isAppend(x) {
		for _, one := range w.paths(x.Args[0], 0) {
			w.set.add(one.name, one.way+"+")
		}
	}
	fn, recv, canChange := w.callee(x)
	if !canChange {
		return
	}
	switch {
	case recv == nil:
	case fn == nil:
		w.inside(recv, 0, "", func(at string, from spot) {
			if at == "" {
				w.set.add(from.name, from.way+"!")
			} else {
				w.set.add(from.name, from.way+"|")
			}
		})
	case fn.isShared:
		w.lend(recv, "", "&", w.setIn(fn)[fn.recv.name])
	default:
		w.lend(recv, "", "", w.setIn(fn)[fn.recv.name])
	}
	for i, arg := range x.Args {
		if fn == nil {
			w.lend(arg, "", "", anyWay)
		} else if n := len(fn.params); n > 0 {
			way, to := "", fn.params[min(i, n-1)]
			if to.isRest && !x.Ellipsis.IsValid() {
				way = "*"
			}
			w.lend(arg, way, "", w.setIn(fn)[to.name])
		}
	}
}

// given returns what one of the results of a call can be.
func (w *setter) given(x *ast.CallExpr, result int) (all []spot) {
	fn, recv, canChange := w.callee(x)
	switch {
	case fn == nil && !canChange && len(x.Args) == 1 && !w.isPackage(x.Fun): // Links(menu)
		return w.paths(x.Args[0], 0)
	case fn == nil || result >= len(fn.gives):
		return nil
	}
	w.setIn(fn)
	for _, one := range fn.gives[result] {
		var from []spot
		mark := "|"
		at := slices.IndexFunc(fn.params, func(p param) bool { return p.name == one.name })
		switch {
		case strings.HasPrefix(one.name, "/"):
			if mark = ""; fn.file.folder == w.fn.file.folder {
				from = []spot{{one.name, ""}}
			}
		case one.name == fn.recv.name && recv != nil:
			if from = w.paths(recv, 0); fn.isShared {
				mark = "&"
			}
		case at >= 0 && at < len(x.Args) && !fn.params[at].isRest:
			from = w.paths(x.Args[at], 0)
		}
		for _, p := range from {
			all = append(all, spot{p.name, p.way + mark + one.way})
		}
	}
	return all
}

// spread notes for all variables what changes in them under other names.
func (w *setter) spread() {
	for range maxNested {
		isDone := true
		for _, one := range w.others {
			for way := range w.set[one.to.name] {
				if rest, ok := behindWay(way, one.to.way); ok && w.set.add(one.from.name, one.from.way+"|"+rest) {
					isDone = false
				}
			}
		}
		if isDone {
			return
		}
	}
}

// origins returns what something of a function is outside of it.
func (w *setter) origins(all []spot) (out []spot) {
	seen := map[spot]bool{}
	for len(all) > 0 && len(seen) < 10*maxBranches {
		at := all[0]
		if all = all[1:]; seen[at] || len(at.way) > maxWay {
			continue
		}
		seen[at] = true
		if !w.own[at.name] || at.name == w.fn.recv.name || slices.ContainsFunc(w.fn.params, func(p param) bool { return p.name == at.name }) {
			out = append(out, at)
		}
		for _, one := range w.others {
			if one.to.name != at.name || len(one.to.way) > len(at.way) {
				continue
			}
			if rest, ok := behindWay(at.way, one.to.way); ok {
				all = append(all, spot{one.from.name, strings.ReplaceAll(one.from.way+"|"+rest, "||", "|")})
			}
		}
	}
	return out
}

// isChanged reports whether a variable that has this value at first changes at a way.
func (e *evaluator) isChanged(v value, way string) bool {
	isCopy, isPointer := false, false
	for {
		o, isObject := v.(*object)
		isShared := isObject && (o.isShared || o.isMap)
		if l, ok := v.(list); ok {
			isShared = !l.isArray
		}
		switch step := firstStep(way); step {
		case "":
			return isPointer && !isCopy || v != nil && v != zero{} && canShare(v)
		case "?":
			return true
		case "=":
			return !isPointer && !isCopy
		case "+":
			return isPointer && !isCopy
		case "!":
			_, isText := v.(text)
			_, isNumber := v.(int)
			_, isBool := v.(bool)
			return isShared || !isCopy && v != nil && (isPointer || !isText && !isNumber && !isBool && !isView(v))
		case "|":
			isCopy = isCopy || !isPointer
			way = way[1:]
		case "&":
			isPointer = true
			way = way[1:]
		case "*":
			way, isCopy, isPointer = way[1:], isCopy && !isShared, false
			if way == "=" {
				return !isCopy
			}
			var all []value
			switch v := v.(type) {
			case zero:
				continue
			case list:
				all = v.all
			case *object:
				all = v.values()
			}
			if isCopy {
				way = "|" + way
			}
			return slices.ContainsFunc(all, func(one value) bool { return e.isChanged(one, way) })
		default:
			isCopy, isPointer = isCopy && !isShared, false
			if v == (zero{}) {
				way = way[len(step):]
				continue
			}
			if !isObject {
				return false
			}
			if in, _, _ := e.through(o.folder, o.kind, step[1:], 0); in != "" {
				way = "." + in + way
				continue
			}
			v, way = e.field(o, step[1:]), way[len(step):]
		}
	}
}
