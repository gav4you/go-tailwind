package templpages

import (
	"go/ast"
	"go/token"
	"strconv"
)

// This file keeps to the order in which Go runs a statement. The calls in it come first, from
// left to right, and all that is read there has what they have changed, as in
//
//	return user.Name, load(user)

// inOrder runs the calls in some expressions, if one of them can change something that is
// read there. It returns the scope for the expressions, which has what the calls give back.
// isAgain says that some are worked out several times. The calls run only once.
func (e *evaluator) inOrder(code ast.Node, s *scope, isAgain bool, all ...ast.Expr) *scope {
	calls, ok := e.calls[code]
	if !ok {
		o := &orderer{evaluator: e, s: s, isAfter: isAgain}
		for _, x := range all {
			ast.Inspect(x, o.visit)
		}
		if o.isNeeded {
			calls = o.calls
			for _, x := range calls {
				if e.results[x] == "" {
					e.results[x] = "result " + strconv.Itoa(len(e.results)) // which no code can have
				}
			}
		}
		e.calls[code] = calls
	}
	if len(calls) == 0 || s.has(e.results[calls[0]]) { // that is so if this is a part of others
		return s
	}
	in := s.inner()
	for _, x := range calls {
		v := e.look(x, in)
		in.let(e.results[x], v)
	}
	return in
}

// result returns what a call gave back that has run already.
func (e *evaluator) result(x ast.Expr, s *scope) (v value, ok bool) {
	if name := e.results[x]; name != "" {
		return s.get(name)
	}
	return nil, false
}

// orderer finds the calls in expressions.
type orderer struct {
	*evaluator
	s        *scope
	calls    []ast.Expr
	isAfter  bool // whether something is read already, or another call has run
	isNeeded bool
}

func (o *orderer) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.CallExpr:
		if len(n.Args) != 1 || !o.isType(n.Fun, o.s) {
			return o.add(n)
		}
		ast.Inspect(n.Args[0], o.visit)
		return false
	case *ast.FuncLit:
		return o.add(n)
	case *ast.BinaryExpr:
		if n.Op == token.LAND || n.Op == token.LOR {
			return o.add(n)
		}
	case *ast.SelectorExpr:
		ast.Inspect(n.X, o.visit)
		return false
	case *ast.CompositeLit:
		if _, kind := o.typed(n.Type, o.s.file); kind == mapType { // Go sets one key after the other
			return o.add(n)
		}
		for _, one := range n.Elts {
			if pair, ok := one.(*ast.KeyValueExpr); ok {
				if _, isName := pair.Key.(*ast.Ident); !isName {
					ast.Inspect(pair.Key, o.visit)
				}
				one = pair.Value
			}
			ast.Inspect(one, o.visit)
		}
		return false
	case *ast.Ident:
		o.isAfter = true
	}
	return true
}

func (o *orderer) add(x ast.Expr) bool {
	o.isNeeded = o.isNeeded || o.isAfter && !o.isQuiet(x, o.s)
	o.calls, o.isAfter = append(o.calls, x), true
	return false
}

// isQuiet reports whether the calls in an expression change nothing.
func (e *evaluator) isQuiet(x ast.Expr, s *scope) bool {
	is, ok := e.quiet[x]
	if ok {
		return is
	}
	is = true
	f := &sharer{evaluator: e, s: s}
	ast.Inspect(x, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			is = false
		case *ast.CallExpr:
			on, name := f.callee(n.Fun)
			in := s.file.folder
			if on != "" {
				in = e.imported(s.file, on)
			}
			isView := in != nil && in.views[name] != nil && on != aMethod
			is = is && (isView || e.isType(n.Fun, s) || isPure(on, name) && name != "append")
		}
		return is
	})
	e.quiet[x] = is
	return is
}

// logical works out a && b or a || b. It depends on a whether b runs.
func (e *evaluator) logical(x *ast.BinaryExpr, s *scope) value {
	a := e.read(x.X, s)
	is, ok := isTrue(a)
	if ok && is == (x.Op == token.LOR) {
		return is
	}
	return binary(x.Op, a, e.readIf(ok, x.Y, s))
}

// readIf returns the value of an expression that may not run, unless isSure is true.
func (e *evaluator) readIf(isSure bool, x ast.Expr, s *scope) value {
	if isSure || e.isQuiet(x, s) {
		return e.read(x, s)
	}
	out := s.inner()
	out.isMaybe = true
	v := e.read(x, out.inner())
	e.join(s, []*scope{out}, false)
	return v
}

// declare makes the variables of var a, b = x, y.
func (e *evaluator) declare(one *ast.ValueSpec, s *scope) {
	in, lost := e.inOrder(one, s, false, one.Values...), len(e.lost)
	values := make([]value, len(one.Names))
	for i := range values {
		if i < len(one.Values) {
			values[i] = e.eval(one.Values[i], in)
		} else if len(one.Values) == 0 {
			values[i] = e.declared(one.Type, s)
		}
	}
	for i, name := range one.Names {
		s.let(name.Name, e.still(values[i], lost, s))
		if one.Type != nil {
			if len(one.Values) > 0 {
				s.let(name.Name, e.into(s.now(name.Name), one.Type, s.file))
			}
			s.note(name.Name, one.Type)
		} else {
			s.noteValue(name, one.Values, i)
		}
	}
}

func (e *evaluator) assign(one *ast.AssignStmt, s *scope) {
	var places []ast.Expr // on the left
	for _, x := range one.Lhs {
		if _, isName := x.(*ast.Ident); !isName {
			places = append(places, x)
		}
	}
	isAgain := false
	for _, x := range places {
		isAgain = isAgain || !isPath(x)
	}
	in, lost := e.inOrder(one, s, isAgain, append(places, one.Rhs...)...), len(e.lost)
	values := make([]value, len(one.Lhs))
	keeps := in.keeps
	for i, x := range one.Rhs[:min(len(one.Rhs), len(one.Lhs))] { // of several results only the first one is known
		in.keeps = nameOf(one.Lhs[i])
		values[i] = e.eval(x, in)
	}
	in.keeps = keeps
	if len(one.Lhs) == 2 && len(one.Rhs) == 1 {
		switch x := one.Rhs[0].(type) {
		case *ast.IndexExpr: // size, ok := sizes[name]
			values[1] = e.hasKey(x, in)
		case *ast.TypeAssertExpr: // name, ok := v.(string)
			values[0] = e.oneOf(in, values[0], zero{})
		}
	}
	if one.Tok == token.DEFINE {
		for i, x := range one.Lhs {
			if !s.hasHere(nameOf(x)) {
				s.noteValue(x, one.Rhs, i)
			}
		}
	}
	if len(values) == 1 {
		e.assignTo(one.Lhs[0], values[0], one.Tok, in, s)
		return
	}
	// Go knows the places before the first of them gets its value. Until then the values have
	// names that no code can have
	in = in.inner()
	for i, v := range values {
		in.let(strconv.Itoa(i), e.still(v, lost, in))
	}
	to := make([]ast.Expr, len(values))
	for i, x := range one.Lhs {
		to[i] = e.settled(x, "in "+strconv.Itoa(i), in)
	}
	for i, x := range to {
		if v := in.now(strconv.Itoa(i)); x != nil {
			e.assignTo(x, v, one.Tok, in, s)
		} else {
			e.gone(reached(v, true, nil), in)
		}
	}
	for i, x := range to {
		if x == nil {
			e.spoil(one.Lhs[i], in)
		}
	}
}

// settled returns a place with names for the pointers on the way to it that they have now, or
// nil if it isn't known where it is. In
//
//	at, at.Next = at.Next, before
//
// that is at.Next of what at was before.
func (e *evaluator) settled(x ast.Expr, name string, s *scope) ast.Expr {
	named := func(name string, v value) ast.Expr {
		s.let(name, v)
		return ast.NewIdent(name)
	}
	in := func(x ast.Expr) ast.Expr {
		v := e.look(x, s)
		o, isObject := v.(*object)
		l, isList := v.(list)
		switch {
		case v == nil:
			return nil
		case isObject && (o.isShared || o.isMap) || isList && !l.isArray:
			return named(name, v)
		}
		return e.settled(x, name+" in", s)
	}
	switch x := x.(type) {
	case *ast.ParenExpr:
		return e.settled(x.X, name, s)
	case *ast.StarExpr:
		if on := in(x.X); on != nil {
			return &ast.StarExpr{X: on}
		}
		return nil
	case *ast.SelectorExpr:
		if on := in(x.X); on != nil {
			return &ast.SelectorExpr{X: on, Sel: x.Sel}
		}
		return nil
	case *ast.IndexExpr:
		if on := in(x.X); on != nil {
			return &ast.IndexExpr{X: on, Index: named(name+" at", e.read(x.Index, s))}
		}
		return nil
	}
	return x
}

// assignTo gives a value to something, which is in the scope out if it is a new variable.
func (e *evaluator) assignTo(to ast.Expr, v value, how token.Token, s, out *scope) {
	switch how {
	case token.ASSIGN, token.DEFINE:
	case token.ADD_ASSIGN:
		keeps := s.keeps
		s.keeps = nameOf(to)
		v = binary(token.ADD, e.read(to, s), v)
		s.keeps = keeps
	default:
		v = nil
	}
	switch to := to.(type) {
	case *ast.Ident:
		switch {
		case to.Name == "_":
		case how == token.DEFINE && !out.hasHere(to.Name):
			out.let(to.Name, v)
		case s.has(to.Name):
			e.put(to.Name, v, s)
		default: // a variable of the package
			e.gone(reached(v, true, nil), s)
		}
	case *ast.StarExpr:
		if p, ok := e.look(to.X, s).(*object); ok && p.isShared {
			at := *p
			at.isShared = false
			e.over(&at, v, s)
		} else {
			e.gone(reached(v, true, nil), s)
			e.leak(to.X, s)
		}
	case *ast.SelectorExpr: // props.Class = "w-64"
		e.change(to.X, text{{s: to.Sel.Name}}, false, v, s)
	case *ast.IndexExpr:
		e.change(to.X, asText(e.asKey(to.Index, s)), true, v, s)
	}
}
