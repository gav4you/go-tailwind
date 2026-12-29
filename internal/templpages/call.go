package templpages

import (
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
		return s.file.folder.views["."+f.Sel.Name]
	}
	return nil
}

// function returns a function by the name of it, or a method by ".Name" or "Type.Name".
func (f *folder) function(p *Project, name string) *function {
	f.readAll(p)
	return f.funcs[name]
}

func (e *evaluator) call(x *ast.CallExpr, s *scope) value {
	if v := e.view(x.Fun, s); v != nil {
		var recv value
		if f, ok := x.Fun.(*ast.SelectorExpr); ok && v.recv != "" {
			recv = e.eval(f.X, s)
		}
		args := e.values(x, s)
		c := &call{view: v, scope: bound(v.file, v.recv, recv, v.params, args, s)}
		if e.made != nil && slices.ContainsFunc(args, hasView) {
			e.made.add(c)
		}
		return c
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
		recv = e.eval(f.X, s)
		if o, ok := recv.(*object); ok && o.folder != nil && o.kind != "" {
			fn = o.folder.function(e.Project, o.kind+"."+name)
		}
		if t, ok := recv.(text); ok && fn == nil && name == "String" {
			return t // of a strings.Builder
		}
		if fn == nil {
			fn = s.file.folder.function(e.Project, "."+name)
		}
	default: // []byte(name)
		if len(x.Args) == 1 {
			return e.eval(x.Args[0], s)
		}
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

// bound returns the scope of a function or a component with its parameters set.
func bound(f *file, recv string, on value, params []param, args []value, from *scope) *scope {
	s := &scope{file: f, vars: map[string]value{}, depth: from.depth + 1}
	if recv != "" {
		s.vars[recv] = copied(on)
	}
	for i, p := range params {
		switch {
		case p.isRest:
			rest := list{}
			for _, v := range args[min(i, len(args)):] {
				rest = append(rest, copied(v))
			}
			s.vars[p.name] = rest
		case i < len(args):
			s.vars[p.name] = copied(args[i])
		default:
			s.vars[p.name] = nil
		}
	}
	return s
}

var mergerRe = lazyregexp.New(`(?i)merge|^(?:cn|cx|tw)$`)

// known returns what a function gives back that isn't one of the project.
func (e *evaluator) known(on, name string, args []value, s *scope) value {
	switch on {
	case "":
		if len(args) == 0 {
			return nil
		}
		switch name {
		case "len":
			switch v := args[0].(type) {
			case list:
				return len(v)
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
				return append(slices.Clone(v), args[1:]...)
			case zero:
				return append(list{}, args[1:]...)
			}
			return nil
		case "make", "new":
			return zero{}
		case "string", "int":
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
			return list(args)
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
				return joined(all, asText(args[1]))
			}
		case "TrimSpace":
			if t, ok := args[0].(text); ok {
				return t
			}
		}
		return nil
	case "cmp":
		for _, v := range args {
			if is, ok := isEmpty(v); !ok || !is {
				return v // or nothing is known
			}
		}
		return zero{}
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

func joined(all []value, between text) value {
	out := text{}
	for i, v := range all {
		if i > 0 {
			out = append(out, between...)
		}
		out = append(out, asText(v)...)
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

// run returns what a function of the project gives back.
func (e *evaluator) run(fn *function, recv value, args []value, from *scope) value {
	s := bound(fn.file, fn.recv, recv, fn.params, args, from)
	s.of = &frame{fn: fn, up: from.of}
	for _, name := range fn.results {
		s.vars[name] = zero{}
	}
	v, how := value(nil), isUnknown
	if !e.isDone(from) && !s.of.isRound() {
		v, how = e.steps(fn.body, s)
	}
	all := s.of.returned
	switch {
	case how == returns:
		all = append(all, v)
	case how == goesOn && len(fn.results) > 0:
		all = append(all, s.vars[fn.results[0]])
	case how != ends && how != goesOn:
		all = nil
	}
	v = oneOf(all...)
	if t, ok := v.(text); (v == nil || ok && t.has(isMore)) && mergerRe.MatchString(fn.name) {
		return merged(args)
	}
	return v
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
	case nil, *ast.EmptyStmt, *ast.DeferStmt, *ast.GoStmt:
	case *ast.BlockStmt:
		return e.steps(one.List, s.inner())
	case *ast.ReturnStmt:
		if len(one.Results) > 0 {
			v := e.eval(one.Results[0], s)
			if e.made != nil {
				for _, x := range one.Results[1:] {
					e.eval(x, s)
				}
			}
			return v, returns
		}
		if s.of != nil && len(s.of.fn.results) > 0 {
			v, _ := s.get(s.of.fn.results[0])
			return v, returns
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
		if e.made != nil {
			e.eval(one.X, s)
		}
		e.write(one.X, s)
	case *ast.AssignStmt:
		e.assign(one, s)
	case *ast.IncDecStmt:
		if name, ok := one.X.(*ast.Ident); ok {
			s.set(name.Name, nil)
		}
	case *ast.DeclStmt:
		d, ok := one.Decl.(*ast.GenDecl)
		for _, spec := range d.Specs {
			if v, isValue := spec.(*ast.ValueSpec); ok && isValue {
				for i, name := range v.Names {
					s.vars[name.Name] = zero{}
					if i < len(v.Values) {
						s.vars[name.Name] = e.eval(v.Values[i], s)
					}
				}
			}
		}
	case *ast.IfStmt:
		s = s.inner()
		e.step(one.Init, nil, s)
		is, ok := isTrue(e.eval(one.Cond, s))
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
		all, isAll := itemsOf(e.eval(one.X, s))
		if len(all) > maxRounds {
			all, isAll = nil, false
		}
		if !isAll {
			if v, how := e.perhaps([][]ast.Stmt{one.Body.List}, false, s); how != goesOn {
				return v, how
			}
		}
		for _, item := range all {
			in := s.inner()
			if name, ok := one.Key.(*ast.Ident); ok {
				in.vars[name.Name] = item.key
			}
			if name, ok := one.Value.(*ast.Ident); ok {
				in.vars[name.Name] = item.value
			}
			switch v, how := e.steps(one.Body.List, in); how {
			case leaves:
				return nil, goesOn
			case returns, ends, isUnknown:
				return v, how
			}
		}
	case *ast.ForStmt:
		return e.perhaps([][]ast.Stmt{one.Body.List}, false, s)
	default:
		return nil, isUnknown
	}
	return nil, goesOn
}

const maxRounds = 50

// item is what a loop has in one round.
type item struct{ key, value value }

// itemsOf returns the items of a list or a map. isAll is false if there can be more.
func itemsOf(v value) (all []item, isAll bool) {
	switch v := v.(type) {
	case zero:
		return nil, true
	case list:
		for i, one := range v {
			all = append(all, item{i, one})
		}
		return all, true
	case *object:
		if v.isMap {
			for _, key := range v.keys {
				all = append(all, item{key, v.fields[key.String()]})
			}
			return all, v.isWhole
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
		case how != ends:
			return nil, isUnknown
		}
	}
	if isAll && len(open) == 0 {
		return nil, ends
	}
	s.join(open, isAll)
	return nil, goesOn
}

func (e *evaluator) choose(one *ast.SwitchStmt, others []ast.Stmt, s *scope) (value, flow) {
	e.step(one.Init, nil, s)
	var on value = true
	if one.Tag != nil {
		on = e.eval(one.Tag, s)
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
			same, ok := isSame(on, e.eval(x, s))
			if isSure = isSure && ok; ok && same {
				is = c
				break
			}
		}
	}
	switch {
	case !isSure:
		parts, isAll := branches(one)
		return e.perhaps(parts, isAll, s)
	case is == nil:
		return nil, chose
	}
	s.choice = e.choice(one, others)
	v, how := e.steps(is.Body, s.inner())
	if how == leaves { // a break ends the switch
		how = chose
	}
	return chosenBy(v, how)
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
// maps.Copy(attrs, more).
func (e *evaluator) write(x ast.Expr, s *scope) {
	c, ok := x.(*ast.CallExpr)
	if !ok {
		return
	}
	switch name := nameOf(c.Fun); {
	case name == "maps.Copy" && len(c.Args) == 2:
		all, isAll := itemsOf(e.eval(c.Args[1], s))
		if !isAll {
			e.change(c.Args[0], more, true, nil, s)
		}
		for _, one := range all {
			e.change(c.Args[0], asText(one.key), true, one.value, s)
		}
	case strings.HasSuffix(name, ".WriteString") || strings.HasSuffix(name, ".WriteByte") || strings.HasSuffix(name, ".WriteRune"):
		on := strings.TrimSuffix(name, name[strings.LastIndexByte(name, '.'):])
		was, ok := s.get(on)
		if !ok || len(c.Args) != 1 {
			return
		}
		v := e.eval(c.Args[0], s)
		if v == nil && !strings.HasSuffix(name, "String") {
			v = text{{s: " "}} // a rune
		}
		s.set(on, append(slices.Clone(asText(was)), asText(v)...))
	}
}

func (e *evaluator) assign(one *ast.AssignStmt, s *scope) {
	values := make([]value, len(one.Lhs))
	for i, x := range one.Rhs[:min(len(one.Rhs), len(one.Lhs))] { // of several results only the first one is known
		in := s.inner()
		in.keeps = nameOf(one.Lhs[i])
		values[i] = copied(e.eval(x, in))
	}
	if x, ok := one.Rhs[0].(*ast.IndexExpr); ok && len(one.Lhs) == 2 && len(one.Rhs) == 1 { // size, ok := sizes[name]
		values[1] = e.hasKey(x, s)
	}
	for i, to := range one.Lhs {
		v := values[i]
		if one.Tok == token.ADD_ASSIGN {
			in := s.inner()
			in.keeps = nameOf(to)
			v = binary(token.ADD, e.eval(to, in), v)
		} else if one.Tok != token.ASSIGN && one.Tok != token.DEFINE {
			v = nil
		}
		switch to := to.(type) {
		case *ast.Ident:
			if one.Tok == token.DEFINE {
				s.vars[to.Name] = v
			} else {
				s.set(to.Name, v)
			}
		case *ast.SelectorExpr: // props.Class = "w-64"
			e.change(to.X, text{{s: to.Sel.Name}}, false, v, s)
		case *ast.IndexExpr:
			e.change(to.X, asText(e.eval(to.Index, s)), true, v, s)
		}
	}
}

// hasKey returns whether there is something in a map.
func (e *evaluator) hasKey(x *ast.IndexExpr, s *scope) value {
	name, isKnown := textOf(e.eval(x.Index, s))
	on, ok := e.eval(x.X, s).(*object)
	if !ok || !isKnown {
		return nil
	}
	if _, has := on.fields[name]; has || on.isWhole {
		return has
	}
	return nil
}

// change sets a field of an object, or what a map has for a key.
func (e *evaluator) change(on ast.Expr, key text, isMap bool, v value, s *scope) {
	was := e.eval(on, s)
	o, ok := copied(was).(*object)
	if was == (zero{}) {
		o, ok = newObject(), true
		o.isMap = isMap
	}
	var now value
	if ok {
		if now = o; key.isSure() {
			o.set(key, v)
		} else {
			o.isWhole = false
		}
	}
	switch on := on.(type) {
	case *ast.Ident:
		if s.has(on.Name) {
			s.set(on.Name, now)
		}
	case *ast.SelectorExpr:
		e.change(on.X, text{{s: on.Sel.Name}}, false, now, s)
	}
}

// words returns the texts in the values of class={ ... }.
func words(args []value) (all []text) {
	for _, v := range args {
		switch v := v.(type) {
		case zero, bool, int:
		case list:
			all = append(all, words(v)...)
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
