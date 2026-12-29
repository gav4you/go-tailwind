package templpages

import (
	"crypto/sha256"
	"go/ast"
	"go/token"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file works out what functions give back.

// view returns the component that a call is for, or nil.
func (e *evaluator) view(f ast.Expr, s *scope) *view {
	switch f := f.(type) {
	case *ast.IndexExpr: // Table[User](users)
		return e.view(f.X, s)
	case *ast.IndexListExpr:
		return e.view(f.X, s)
	case *ast.Ident:
		if !s.has(f.Name) {
			return s.file.folder.views[f.Name]
		}
	case *ast.SelectorExpr:
		if name, ok := f.X.(*ast.Ident); ok && !s.has(name.Name) {
			if to := e.imported(s.file, name.Name); to != nil {
				return to.views[f.Sel.Name]
			}
		}
		if all := e.methods[f.Sel.Name]; all != nil {
			v, _ := e.viewOn(e.look(f.X, s), f, s)
			return v
		}
	}
	return nil
}

// viewOn returns the component that is a method of a value, and what in the value it is on.
func (e *evaluator) viewOn(recv value, f *ast.SelectorExpr, s *scope) (v *view, on ast.Expr) {
	name := f.Sel.Name
	if o, ok := recv.(*object); ok && o.folder != nil && o.kind != "" {
		way, _ := e.inside(o.folder, o.kind, 0, func(f *folder, kind string) bool { v = f.views[kind+"."+name]; return v != nil })
		return v, along(f.X, way)
	}
	if all := e.methods[name]; len(all) == 1 { // of a type that isn't known, but no other has one
		return all[0], f.X
	}
	return nil, nil
}

// method returns the method of a value, and what in the value it is on.
func (e *evaluator) method(recv value, f *ast.SelectorExpr, s *scope) (on ast.Expr, fn *function) {
	name := f.Sel.Name
	if o, ok := recv.(*object); ok && o.folder != nil && o.kind != "" {
		way, _ := e.inside(o.folder, o.kind, 0, func(f *folder, kind string) bool {
			fn = f.function(e.Project, kind+"."+name)
			return fn != nil
		})
		return along(f.X, way), fn
	}
	return f.X, s.file.folder.function(e.Project, "."+name)
}

// inside looks for something in a type, and then in the structs in it. way has the names of
// those that lead there.
func (e *evaluator) inside(f *folder, kind string, depth int, has func(f *folder, kind string) bool) (way []string, ok bool) {
	if has(f, kind) {
		return nil, true
	}
	t, from := e.structOf(f, kind, 0)
	if t == nil || depth > maxNested {
		return nil, false
	}
	for _, one := range t.Fields.List {
		if one.Names != nil {
			continue
		}
		o, _ := e.typed(plain(one.Type), from)
		if o.folder == nil {
			continue
		}
		if way, ok := e.inside(o.folder, o.kind, depth+1, has); ok {
			return append([]string{o.kind}, way...), true
		}
	}
	return nil, false
}

func along(x ast.Expr, way []string) ast.Expr {
	for _, name := range way {
		x = &ast.SelectorExpr{X: x, Sel: ast.NewIdent(name)}
	}
	return x
}

// function returns a function by the name of it, or a method by ".Name" or "Type.Name".
func (f *folder) function(p *Project, name string) *function {
	f.readAll(p)
	return f.funcs[name]
}

func (e *evaluator) call(x *ast.CallExpr, s *scope) value {
	if v := e.view(x.Fun, s); v != nil {
		var recv value
		if f, ok := x.Fun.(*ast.SelectorExpr); ok && v.recv.name != "" {
			_, on := e.viewOn(e.look(f.X, s), f, s)
			recv = e.read(on, s)
		}
		args := e.values(x, s)
		c := &call{view: v, scope: e.bound(v.file, v.recv, recv, v.params, args, s)}
		if e.made != nil && slices.ContainsFunc(args, hasView) {
			e.made.add(c)
		}
		return c
	}
	if name := nameOf(x.Fun); (name == "make" || name == "new") && len(x.Args) > 0 && !s.has(name) {
		return e.fresh(name, x.Args, s)
	}
	if e.made != nil {
		return e.other(x, s)
	}
	fun := x.Fun
	switch f := fun.(type) { // utils.If[string](isOpen, "w-64")
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	name, on := "", "" // Join and strings
	var fn *function
	var recv value
	switch f := fun.(type) {
	case *ast.Ident:
		if name = f.Name; !s.has(name) {
			fn = s.file.folder.function(e.Project, name)
		}
	case *ast.SelectorExpr:
		name = f.Sel.Name
		if id, ok := f.X.(*ast.Ident); ok && !s.has(id.Name) && s.file.imports[id.Name] != "" || ok && id.Name == "templ" {
			on = id.Name
			if to := e.imported(s.file, on); to != nil {
				fn = to.function(e.Project, name)
			}
			break
		}
		recv = e.look(f.X, s)
		if t, ok := recv.(text); ok && name == "String" {
			return t // of a strings.Builder
		}
		on := f.X
		if on, fn = e.method(recv, f, s); on != f.X {
			recv = e.look(on, s)
		}
		o, ok := recv.(*object)
		switch {
		case fn != nil && fn.isShared && !(ok && o.isShared):
			recv = e.pointer(on, s)
		case fn == nil && e.canChange(recv, name):
			defer e.used(f.X, recv, s)
		}
	default:
		if e.isType(fun, s) && len(x.Args) == 1 { // []byte(name)
			return e.read(x.Args[0], s)
		}
		if f, ok := fun.(*ast.FuncLit); ok {
			e.literal(f, s)
		}
		e.lent(x, e.values(x, s), s)
		return nil
	}
	args := e.values(x, s)
	var v value
	switch {
	case fn != nil:
		v = e.run(fn, recv, args, s)
	case recv == nil:
		v = e.known(on, name, args, s)
	}
	switch {
	case fn != nil:
		e.lentUnknown(x, args, s)
	case !isPure(on, name) && !e.isType(fun, s):
		e.lent(x, args, s)
	}
	if t, ok := v.(text); ok && s.isFixed(x) {
		v = t.with(func(p *piece) { p.isChosen = false })
	}
	if fn == nil {
		return v
	}
	return s.marked(v, nameOf(fun))
}

// isFixed reports whether an expression is the same each time, as sizeOf("lg") is.
func (s *scope) isFixed(x ast.Expr) bool {
	is := true
	ast.Inspect(x, func(n ast.Node) bool {
		if name, ok := n.(*ast.Ident); ok && s.has(name.Name) {
			is = false
		}
		return is
	})
	return is
}

// unbound returns the scope of a function or a component of which it isn't known what it
// gets.
func (e *evaluator) unbound(f *file, recv param, params []param) *scope {
	var args []value
	for _, p := range params {
		if p.isRest {
			args = append(args, andMore{})
		} else {
			args = append(args, nil)
		}
	}
	return e.bound(f, recv, nil, params, args, &scope{})
}

// bound returns the scope of a function or a component with its parameters set.
func (e *evaluator) bound(f *file, recv param, on value, params []param, args []value, from *scope) *scope {
	s := &scope{file: f, depth: from.depth + 1}
	if recv.name != "" {
		if on == nil {
			on = e.unknown(recv.typ, f)
		}
		s.let(recv.name, own(on))
	}
	for i, p := range params {
		switch {
		case p.isRest:
			var all []value
			for _, v := range args[min(i, len(args)):] {
				if v, ok := v.(spread); ok {
					s.let(p.name, v.list)
					return s
				}
				all = append(all, own(v))
			}
			rest := newList(all...)
			rest.isFull = true
			s.let(p.name, rest)
		case i < len(args) && args[i] != nil:
			s.let(p.name, own(args[i]))
		default:
			s.let(p.name, e.unknown(p.typ, f))
		}
	}
	return s
}

var mergerRe = lazyregexp.New(`(?i)merge|^(?:cn|cx|tw)$`)

// known returns what a function gives back that isn't one of the project.
func (e *evaluator) known(on, name string, args []value, s *scope) value {
	if n := len(args) - 1; n >= 0 {
		if v, ok := args[n].(spread); ok {
			args = slices.Clone(args[:n])
			for _, one := range v.all {
				args = append(args, own(one))
			}
		}
	}
	switch on {
	case "":
		if len(args) == 0 {
			return nil
		}
		switch name {
		case "len":
			switch v := args[0].(type) {
			case list:
				if v.isSure() {
					return len(v.all)
				}
			case zero:
				return 0
			case text:
				if v.isSure() {
					return len(v.String())
				}
			}
			return nil
		case "append":
			switch v := args[0].(type) {
			case list:
				if len(args) == 1 {
					return v
				}
				return e.longer(v, args[1:], s)
			case zero:
				return newList(args[1:]...)
			case nil:
				return newList(slices.Concat([]value{andMore{}}, args[1:])...)
			}
			return nil
		case "string", "int", "any":
			return args[0]
		}
		if len(args) == 1 && s.file.folder.kinds[name] != 0 { // Size("lg")
			return args[0]
		}
	case "templ":
		switch name {
		case "KV":
			if len(args) != 2 {
				return nil
			}
			if is, ok := isTrue(args[1]); ok && is {
				return chosen(args[0], never)
			} else if ok {
				return zero{}
			}
			return maybe(asText(args[0]))
		case "Classes":
			return newList(args...)
		}
		if len(args) == 1 && name != "Raw" { // Class, SafeURL
			return args[0]
		}
		return nil
	case "strings":
		if len(args) == 0 {
			return nil
		}
		switch name {
		case "Join":
			if all, ok := args[0].(list); ok && len(args) == 2 {
				return joined(all.all, asText(args[1]))
			}
		case "TrimSpace":
			if t, ok := args[0].(text); ok {
				return t
			}
		}
		return nil
	case "cmp":
		var can []value // of which one is the first that isn't empty
		for _, v := range args {
			is, ok := isEmpty(v)
			switch {
			case v == andMore{}:
				return nil
			case !ok || !is:
				can = append(can, v)
			}
			if ok && !is {
				return e.oneOf(s, can...)
			}
		}
		return e.oneOf(s, append(can, zero{})...)
	case "fmt":
		if name == "Sprintf" && len(args) > 0 {
			return formatted(args)
		}
		return nil
	}
	if to := e.imported(s.file, on); to != nil && len(args) == 1 && to.kinds[name] != 0 {
		return args[0]
	}
	if mergerRe.MatchString(name) || mergerRe.MatchString(on) {
		return merged(args)
	}
	return nil
}

var verbRe = lazyregexp.New(`%[sdvq%]`)

// formatted returns what fmt.Sprintf does.
func formatted(args []value) value {
	format, ok := args[0].(text)
	if !ok || !format.isSure() {
		return nil
	}
	var all text
	n := 1
	for _, p := range format {
		at := 0
		for _, m := range verbRe.FindAllStringIndex(p.s, -1) {
			all = append(all, p.part(at, m[0]))
			switch at = m[1]; {
			case p.s[m[0]:m[1]] == "%%":
				all = append(all, piece{s: "%"})
				continue
			case n < len(args):
				all = append(all, asText(args[n])...)
			default:
				all = append(all, more...)
			}
			n++
		}
		all = append(all, p.part(at, len(p.s)))
	}
	return all
}

// joined returns what strings.Join does. What isn't there for sure has the text that comes
// between two of them with it: at its end up to the first one that is, and in front after it.
func joined(all []value, between text) value {
	first := slices.IndexFunc(all, isThere)
	var out text
	if first < 0 && !slices.Contains(all, value(andMore{})) && strings.TrimSpace(between.String()) != "" {
		out = more
	}
	for i, v := range all {
		add := func(t text) text { return slices.Concat(t, between) }
		if first >= 0 && i > first {
			add = func(t text) text { return slices.Concat(between, t) }
		}
		t := asText(v)
		switch {
		case v == andMore{}:
			t = more
		case !isThere(v):
			one := t[0]
			one.oneOf = nil
			for _, t := range t[0].oneOf {
				if len(t) > 0 {
					t = add(t)
				}
				one.oneOf = append(one.oneOf, t)
			}
			t = text{one}
		case i > first:
			t = add(t)
		}
		out = append(out, t...)
	}
	return out
}

// merged returns what a function gives back that takes away the classes which a later one
// contradicts. They are all still there, because which ones that are depends on the
// stylesheet.
func merged(args []value) value {
	all := text{}
	for _, t := range words(args) {
		if len(all) > 0 {
			all = append(all, piece{s: " "})
		}
		all = append(all, t...)
	}
	return all.with(func(p *piece) { p.isMerged = true })
}

func isMore(p piece) bool { return p.isMore }

// never is for words that are only there because of a condition.
func never(string) bool { return false }

// run returns what a function of the project gives back. Many get the same again and again,
// such as the one for the address of a stylesheet that is on each page.
func (e *evaluator) run(fn *function, recv value, args []value, from *scope) value {
	b, ok := asKey(nil, recv)
	for _, v := range args {
		if ok {
			b, ok = asKey(b, v)
		}
	}
	key := sha256.Sum256(b)
	if v, isKnown := fn.ran[key]; ok && isKnown {
		return v
	}
	rounds := e.rounds
	v, isAll := e.goThrough(fn, recv, args, from)
	if !ok || !isAll || e.left < 0 || e.rounds > rounds {
		return v
	}
	switch v.(type) {
	case nil, zero, bool, int, text: // each of the others is a new one each time
		if fn.ran == nil {
			fn.ran = map[[sha256.Size]byte]value{}
		}
		fn.ran[key] = v
	}
	return v
}

// asKey adds what tells a value from all others. ok is false for one with a component in it.
func asKey(b []byte, v value) (_ []byte, ok bool) {
	flags := func(all ...bool) {
		is := byte('A')
		for i, one := range all {
			if one {
				is += 1 << i
			}
		}
		b = append(b, is)
	}
	number := func(n int) { b = append(strconv.AppendInt(b, int64(n), 10), ':') }
	switch v := v.(type) {
	case nil:
		return append(b, 'n'), true
	case zero:
		return append(b, 'z'), true
	case andMore:
		return append(b, 'm'), true
	case bool:
		return strconv.AppendBool(b, v), true
	case int:
		number(v)
		return b, true
	case text:
		for _, p := range v {
			flags(p.file != nil, p.isPlain, p.isMore, p.isMerged, p.isChosen)
			if p.file != nil {
				number(p.file.id)
			}
			number(p.at)
			number(len(p.s))
			b = append(b, p.s...)
			for _, one := range p.oneOf {
				b, _ = asKey(append(b, '('), one)
			}
		}
		return append(b, ')'), true
	case spread:
		return asKey(append(b, '.'), v.list)
	case list:
		b = append(b, '[')
		for _, one := range v.all {
			if b, ok = asKey(b, one); !ok {
				return b, false
			}
		}
		return append(b, ']'), true
	case *object:
		b = append(append(b, '{'), v.kind...)
		if v.folder != nil {
			b = append(append(b, ' '), v.folder.name...)
		}
		flags(v.isWhole, v.isMap, v.isShared, v.mayBeNil)
		for _, key := range v.keys {
			b, _ = asKey(b, key)
			name := key.String()
			flags(v.lacks[name])
			if b, ok = asKey(b, v.fields[name]); !ok {
				return b, false
			}
		}
		return append(b, '}'), true
	}
	return b, false
}

// goThrough runs a function. isAll is false if there is more to know than what it gives
// back, because it changes something.
func (e *evaluator) goThrough(fn *function, recv value, args []value, from *scope) (v value, isAll bool) {
	s := e.bound(fn.file, fn.recv, recv, fn.params, args, from)
	s.of = &frame{fn: fn, up: from.of}
	for _, name := range fn.results {
		s.let(name, zero{})
	}
	marks := reached(recv, true, nil)
	for _, v := range args {
		marks = reached(v, true, marks)
	}
	if i := slices.Index(marks, abroad); i > 0 {
		marks[0], marks[i] = abroad, marks[0] // so that what is known of one of them stays
	}
	n, lost := len(e.touched), len(e.lost)
	how := isUnknown
	switch {
	case e.isDone(from):
	case s.of.isRound():
		e.rounds++
	default:
		v, how = e.steps(fn.body, s)
	}
	isAll = true
	switch touched := e.touched[n:]; {
	case how == isUnknown:
		e.changed(marks, nil, from)
		isAll = marks == nil
	default:
		for _, m := range marks {
			if slices.Contains(touched, m) {
				(&replacer{marks: []*value{m}, now: s.after(m, how)}).replace(from)
				isAll = false
			}
		}
	}
	marks = unique(slices.Clone(e.lost[lost:]))
	e.lost, e.touched = e.lost[:lost], append(e.touched[:n], unique(e.touched[n:])...)
	e.gone(marks, from)
	all := s.of.returned
	switch {
	case how == returns:
		all = append(all, v)
	case how == goesOn && len(fn.results) > 0:
		all = append(all, s.vars[fn.results[0]])
	case how != ends && how != goesOn:
		all = nil
	}
	if len(fn.results) > 0 && s.isLoose(fn.results[0]) { // a defer can change it
		all = nil
	}
	if v = e.oneOf(from, all...); len(e.lost) > lost {
		if marks := reached(v, true, nil); slices.ContainsFunc(marks, func(m *value) bool { return slices.Contains(e.lost[lost:], m) }) {
			e.gone(marks, from)
			v = nil
		}
	}
	if t, ok := v.(text); (v == nil || ok && t.has(isMore)) && mergerRe.MatchString(fn.name) {
		v = merged(args)
	}
	return v, isAll
}

// after returns what a function has made of something that it got, or nil.
func (s *scope) after(m *value, how flow) value {
	if how != goesOn && how != returns || len(s.of.returned) > 0 {
		return nil // there are several ends
	}
	for _, v := range s.vars {
		if marks := marksOf(v); isOne(marks) && marks[0] == m {
			return v
		}
	}
	return nil
}

// isRound reports whether a function has called itself for the second time.
func (f *frame) isRound() bool {
	n := 0
	for up := f.up; up != nil; up = up.up {
		if up.fn == f.fn {
			n++
		}
	}
	return n > 1
}

// flow says what happens after a statement.
type flow int

const (
	goesOn  flow = iota
	chose        // it goes on, and it is known which branch has run, or that none has
	returns      // a value
	ends         // each of several branches has returned one
	skips        // to the next round of a loop
	leaves       // the loop
	isUnknown
)

func (e *evaluator) steps(all []ast.Stmt, s *scope) (value, flow) {
	for i, one := range all {
		var others []ast.Stmt
		if parts, isAll := branches(one); parts != nil && !isAll {
			others = slices.Concat(all[:i], all[i+1:])
		}
		switch v, how := e.step(one, others, s); {
		case how == chose && canLeave(one): // what comes next is like one more branch
			s = s.inner()
			s.choice = e.choice(one, others)
		case how == isUnknown && e.made != nil:
		case how != goesOn && how != chose:
			return v, how
		}
	}
	return nil, goesOn
}

// later runs the call of a go or a defer. It isn't known when that is done.
func (e *evaluator) later(x *ast.CallExpr, s *scope) {
	e.read(x, s)
	if f, ok := x.Fun.(*ast.SelectorExpr); ok && isPath(f.X) && e.canChange(e.look(f.X, s), f.Sel.Name) {
		e.lose(f.X, s)
	}
	for _, x := range x.Args {
		if v := e.read(x, s); canShare(v) {
			e.gone(reached(v, true, nil), s)
			e.leak(x, s)
		}
	}
}

// canLeave reports whether one of the branches of an if or a switch ends the code around it.
func canLeave(one ast.Stmt) bool {
	parts, _ := branches(one)
	return slices.ContainsFunc(parts, func(part []ast.Stmt) bool {
		if len(part) == 0 {
			return false
		}
		switch last := part[len(part)-1].(type) {
		case *ast.ReturnStmt, *ast.BranchStmt:
			return true
		case *ast.IfStmt: // of an else
			return canLeave(last)
		}
		return false
	})
}

// branches returns the branches of an if or a switch. isAll is false if it can be that none
// of them runs.
func branches(one ast.Stmt) (parts [][]ast.Stmt, isAll bool) {
	switch one := one.(type) {
	case *ast.IfStmt:
		if parts = append(parts, one.Body.List); one.Else != nil {
			return append(parts, []ast.Stmt{one.Else}), true
		}
	case *ast.SwitchStmt:
		for _, c := range one.Body.List {
			c := c.(*ast.CaseClause)
			parts, isAll = append(parts, c.Body), isAll || c.List == nil
		}
	}
	return parts, isAll
}

// step runs a statement. others are the ones that run if none of its branches does.
func (e *evaluator) step(one ast.Stmt, others []ast.Stmt, s *scope) (value, flow) {
	if e.isDone(s) {
		return nil, isUnknown
	}
	switch one := one.(type) {
	case nil, *ast.EmptyStmt:
	case *ast.DeferStmt:
		e.later(one.Call, s)
	case *ast.GoStmt:
		e.later(one.Call, s)
	case *ast.BlockStmt:
		return e.steps(one.List, s.inner())
	case *ast.ReturnStmt:
		if len(one.Results) > 0 {
			v := e.eval(one.Results[0], s)
			for _, x := range one.Results[1:] { // which only have a name from now on
				e.gone(reached(e.eval(x, s), true, nil), s)
			}
			return v, returns
		}
		if s.of != nil && len(s.of.fn.results) > 0 {
			for _, name := range s.of.fn.results[1:] {
				e.gone(reached(s.now(name), true, nil), s)
			}
			return s.now(s.of.fn.results[0]), returns
		}
		return nil, returns
	case *ast.BranchStmt:
		switch {
		case one.Label != nil || one.Tok != token.CONTINUE && one.Tok != token.BREAK:
			return nil, isUnknown
		case one.Tok == token.CONTINUE:
			return nil, skips
		}
		return nil, leaves
	case *ast.ExprStmt:
		if !e.write(one.X, s) {
			e.read(one.X, s)
		}
	case *ast.AssignStmt:
		e.assign(one, s)
	case *ast.IncDecStmt:
		e.spoil(one.X, s)
	case *ast.DeclStmt:
		d, ok := one.Decl.(*ast.GenDecl)
		for _, spec := range d.Specs {
			if v, isValue := spec.(*ast.ValueSpec); ok && isValue {
				for i, name := range v.Names {
					s.let(name.Name, e.declared(v.Type, s))
					if i < len(v.Values) {
						s.let(name.Name, e.eval(v.Values[i], s))
					}
				}
			}
		}
	case *ast.IfStmt:
		s = s.inner()
		e.step(one.Init, nil, s)
		is, ok := isTrue(e.read(one.Cond, s))
		parts, isAll := branches(one)
		switch {
		case !ok:
			return e.perhaps(parts, isAll, s)
		case is:
			s.choice = e.choice(one, others)
			return chosenBy(e.steps(parts[0], s.inner()))
		case isAll:
			s.choice = e.choice(one, others)
			return chosenBy(e.steps(parts[1], s.inner()))
		}
		return nil, chose
	case *ast.SwitchStmt:
		return e.choose(one, others, s.inner())
	case *ast.RangeStmt:
		return e.loop(one, s)
	case *ast.ForStmt:
		s = s.inner()
		e.step(one.Init, nil, s)
		return e.repeat(one, one.Body, s)
	default:
		if e.made != nil {
			return e.stepInGo(one, s)
		}
		return nil, isUnknown // as a switch for the type of something, which costs more time than it says
	}
	return nil, goesOn
}

const maxRounds = 50

// item is what a loop has in one round.
type item struct{ key, value value }

// loop runs the body of a loop over a list for each of what is in it, as far as that is
// known.
func (e *evaluator) loop(one *ast.RangeStmt, s *scope) (value, flow) {
	on := e.read(one.X, s)
	all, isAll := itemsOf(on)
	_, isList := on.(list)
	round := func(s *scope, k, v value) *scope {
		in := s.inner()
		for i, x := range [...]ast.Expr{one.Key, one.Value} {
			switch name, ok := x.(*ast.Ident); {
			case !ok:
			case one.Tok == token.DEFINE:
				in.let(name.Name, own([...]value{k, v}[i]))
			default:
				s.set(name.Name, nil)
			}
		}
		return in
	}
	if isAll && len(all) <= maxRounds {
		// It is only gone through like that if it is known when it ends, and if nothing in a
		// map changes on the way
		touched, jumps, returned, made := len(e.touched), e.jumps, 0, 0
		if s.of != nil {
			returned = len(s.of.returned)
		}
		if e.made != nil {
			made = len(e.made.all)
		}
		out := s.inner()
		out.isMaybe = true
		v, how := value(nil), goesOn
		const current = "range" // what the list is now, which nothing in the code can have as its name
		if isList {
			out.let(current, on)
		}
		for _, item := range all {
			if isList {
				if l, ok := out.vars[current].(list); ok {
					item.value = l.all[item.key.(int)]
				} else {
					item.value = nil
				}
			}
			if v, how = e.steps(one.Body.List, round(out, item.key, item.value)); how != goesOn && how != skips {
				break
			}
		}
		delete(out.vars, current)
		if how == leaves || how == skips {
			how = goesOn
		}
		marks := marksOf(on)
		if e.jumps == jumps && (isList || !slices.ContainsFunc(e.touched[touched:], func(m *value) bool { return slices.Contains(marks, m) })) {
			for name, v := range out.vars {
				s.set(name, v)
			}
			return v, how
		}
		if e.jumps = jumps; s.of != nil {
			s.of.returned = s.of.returned[:returned]
		}
		if e.made != nil {
			e.made.all = e.made.all[:made]
		}
	}
	return e.repeat(one, one.Body, round(s, nil, nil))
}

// repeat runs the body of a loop of which it isn't known how often it runs.
func (e *evaluator) repeat(one ast.Stmt, body *ast.BlockStmt, s *scope) (value, flow) {
	jumps := e.jumps
	after := e.forgetChanged(one, false, s)
	v, how := e.perhaps([][]ast.Stmt{body.List}, false, s)
	after()
	e.jumps = jumps // that lead behind this loop, or to its next round
	return v, how
}

// itemsOf returns the items of a list or a map. isAll is false if there can be more.
func itemsOf(v value) (all []item, isAll bool) {
	switch v := v.(type) {
	case zero:
		return nil, true
	case list:
		for i, one := range v.all {
			if one != (andMore{}) {
				all = append(all, item{i, one})
			}
		}
		return all, v.isSure()
	case *object:
		if v.isMap {
			for _, key := range v.keys {
				all = append(all, item{key, v.fields[key.String()]})
			}
			return all, v.isWhole && len(v.lacks) == 0
		}
	}
	return nil, false
}

// perhaps runs several parts of the code, of which one runs in the program. If isAll is
// false, it can also be that none does.
func (e *evaluator) perhaps(parts [][]ast.Stmt, isAll bool, s *scope) (value, flow) {
	var open []*scope // of those after which it goes on
	for _, part := range parts {
		in := s.inner()
		in.isMaybe = true
		switch v, how := e.steps(part, in.inner()); {
		case how == goesOn:
			open = append(open, in)
		case how == returns && s.of != nil:
			s.of.returned = append(s.of.returned, v)
		case how == leaves || how == skips || how == returns: // it isn't gone after where that leads
			e.jumps++
			open = append(open, in)
		case how != ends:
			return nil, isUnknown
		}
	}
	if isAll && len(open) == 0 {
		return nil, ends
	}
	e.join(s, open, isAll)
	return nil, goesOn
}

func (e *evaluator) choose(one *ast.SwitchStmt, others []ast.Stmt, s *scope) (value, flow) {
	e.step(one.Init, nil, s)
	var on value = true
	if one.Tag != nil {
		on = e.read(one.Tag, s)
	}
	var is *ast.CaseClause // the one that runs
	isSure := true
	for _, c := range one.Body.List {
		c := c.(*ast.CaseClause)
		if c.List == nil && is == nil {
			is = c // unless another one does
		}
		if is != nil && is.List != nil {
			break
		}
		for _, x := range c.List {
			same, ok := isSame(on, e.read(x, s))
			if isSure = isSure && ok; ok && same {
				is = c
				break
			}
		}
	}
	switch {
	case !isSure:
		parts, isAll := branches(one)
		return e.cases(one, parts, isAll, s)
	case is == nil:
		return nil, chose
	}
	s.choice = e.choice(one, others)
	jumps := e.jumps
	v, how := e.steps(is.Body, s.inner())
	if how == leaves { // a break ends the switch
		how = chose
	}
	if e.jumps > jumps {
		e.forgetChanged(one, false, s)
	}
	return chosenBy(v, how)
}

// cases runs the parts of a switch of which it isn't known which one runs.
func (e *evaluator) cases(one ast.Stmt, parts [][]ast.Stmt, isAll bool, s *scope) (value, flow) {
	jumps := e.jumps
	for i, part := range parts {
		if n := len(part) - 1; n >= 0 {
			if last, ok := part[n].(*ast.BranchStmt); ok && last.Tok == token.BREAK && last.Label == nil {
				parts[i] = part[:n]
			}
		}
	}
	v, how := e.perhaps(parts, isAll, s)
	if e.jumps > jumps { // out of the middle of one
		e.forgetChanged(one, false, s)
	}
	return v, how
}

func chosenBy(v value, how flow) (value, flow) {
	if how == goesOn {
		how = chose
	}
	return v, how
}

// choice returns the names and the words that are in each branch of an if or a switch, or in
// its condition. If it can be that none of them runs, others are one more.
func (e *evaluator) choice(one ast.Stmt, others []ast.Stmt) choice {
	c, ok := e.choices[one]
	if !ok {
		parts, isAll := branches(one)
		if !isAll {
			parts = append(parts, others)
		}
		c = inEach(parts)
		switch one := one.(type) { // if class != "" { all = append(all, class) } is no choice of a class
		case *ast.IfStmt:
			c.read(one.Cond)
		case *ast.SwitchStmt:
			if one.Tag != nil {
				c.read(one.Tag)
			}
			for _, part := range one.Body.List {
				for _, x := range part.(*ast.CaseClause).List {
					c.read(x)
				}
			}
		}
		e.choices[one] = c
	}
	return c
}

func inEach(parts [][]ast.Stmt) choice {
	c := inAny(parts[0])
	for _, part := range parts[1:] {
		has := inAny(part)
		maps.DeleteFunc(c, func(what string, _ bool) bool { return !has[what] })
	}
	return c
}

// inAny returns the names and the words in code. It leaves out those that are only in some
// of the branches there, and the variables that get a value.
func inAny(code []ast.Stmt) choice {
	c := choice{}
	for _, one := range code {
		parts, isAll := branches(one)
		switch assign, ok := one.(*ast.AssignStmt); {
		case isAll:
			maps.Copy(c, inEach(parts))
		case ok:
			for _, x := range assign.Rhs {
				c.read(x)
			}
		case parts == nil:
			c.read(one)
		}
	}
	return c
}

// read adds what is in an expression or a statement.
func (c choice) read(n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident, *ast.SelectorExpr:
			if name := nameOf(n.(ast.Expr)); !strings.Contains(name, "?") {
				c[name] = true
			}
		case *ast.BasicLit:
			words, _ := strconv.Unquote(n.Value)
			for _, word := range strings.Fields(words) {
				c[`"`+word] = true
			}
		}
		return true
	})
}

// nameOf returns what the code calls something: "size" or "p.Size".
func nameOf(x ast.Expr) string {
	switch x := x.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return nameOf(x.X) + "." + x.Sel.Name
	}
	return "?"
}

// write runs a call that changes something: b.WriteString("p-4") for a strings.Builder, or
// maps.Copy(attrs, more). It reports whether x is one.
func (e *evaluator) write(x ast.Expr, s *scope) bool {
	c, ok := x.(*ast.CallExpr)
	if !ok {
		return false
	}
	switch name := nameOf(c.Fun); {
	case name == "maps.Copy" && len(c.Args) == 2:
		all, isAll := itemsOf(e.eval(c.Args[1], s))
		if !isAll {
			was := e.mayNot
			e.mayNot = true
			e.change(c.Args[0], more, true, nil, s)
			e.mayNot = was
		}
		for _, one := range all {
			e.change(c.Args[0], asText(one.key), true, one.value, s)
		}
		return true
	case strings.HasSuffix(name, ".WriteString") || strings.HasSuffix(name, ".WriteByte") || strings.HasSuffix(name, ".WriteRune"):
		on := strings.TrimSuffix(name, name[strings.LastIndexByte(name, '.'):])
		was, ok := s.get(on)
		if !ok || len(c.Args) != 1 {
			return false
		}
		v := e.read(c.Args[0], s)
		if v == nil && !strings.HasSuffix(name, "String") {
			v = text{{s: " "}} // a rune
		}
		s.set(on, append(slices.Clone(asText(was)), asText(v)...))
		return true
	}
	return false
}

func (e *evaluator) assign(one *ast.AssignStmt, s *scope) {
	values := make([]value, len(one.Lhs))
	keeps := s.keeps
	for i, x := range one.Rhs[:min(len(one.Rhs), len(one.Lhs))] { // of several results only the first one is known
		s.keeps = nameOf(one.Lhs[i])
		values[i] = e.eval(x, s)
	}
	s.keeps = keeps
	if len(one.Lhs) == 2 && len(one.Rhs) == 1 {
		switch x := one.Rhs[0].(type) {
		case *ast.IndexExpr: // size, ok := sizes[name]
			values[1] = e.hasKey(x, s)
		case *ast.TypeAssertExpr: // name, ok := v.(string)
			values[0] = e.oneOf(s, values[0], zero{})
		}
	}
	for i, to := range one.Lhs {
		v := values[i]
		if one.Tok == token.ADD_ASSIGN {
			s.keeps = nameOf(to)
			v = binary(token.ADD, e.read(to, s), v)
			s.keeps = keeps
		} else if one.Tok != token.ASSIGN && one.Tok != token.DEFINE {
			v = nil
		}
		switch to := to.(type) {
		case *ast.Ident:
			if one.Tok == token.DEFINE {
				s.let(to.Name, v)
				break
			}
			if !s.has(to.Name) { // a variable of the package
				e.gone(reached(v, true, nil), s)
			}
			e.put(to.Name, v, s)
		case *ast.StarExpr:
			if p, ok := e.look(to.X, s).(*object); ok && p.isShared {
				at := *p
				at.isShared = false
				e.over(&at, v, s)
			}
		case *ast.SelectorExpr: // props.Class = "w-64"
			e.change(to.X, text{{s: to.Sel.Name}}, false, v, s)
		case *ast.IndexExpr:
			e.change(to.X, asText(e.read(to.Index, s)), true, v, s)
		}
	}
}

// hasKey returns whether there is something in a map.
func (e *evaluator) hasKey(x *ast.IndexExpr, s *scope) value {
	name, isKnown := textOf(e.read(x.Index, s))
	on, ok := e.read(x.X, s).(*object)
	if !ok || !isKnown {
		return nil
	}
	if _, has := on.fields[name]; has && !on.lacks[name] || !has && on.isWhole {
		return has
	}
	return nil
}

// words returns the texts in the values of class={ ... }.
func words(args []value) (all []text) {
	for _, v := range args {
		switch v := v.(type) {
		case zero, bool, int:
		case list:
			all = append(all, words(v.all)...)
		case spread:
			all = append(all, words(v.all)...)
		case *object:
			if !v.isMap {
				all = append(all, more)
				continue
			}
			for _, key := range v.keys { // map[string]bool{"w-64": isOpen}
				if is, ok := isTrue(v.fields[key.String()]); !ok {
					all = append(all, maybe(key))
				} else if is {
					all = append(all, chosen(key, never).(text))
				}
			}
			if !v.isWhole {
				all = append(all, more)
			}
		default:
			if t := asText(v); len(t) > 0 {
				all = append(all, t)
			}
		}
	}
	return all
}
