package templpages

import (
	"go/ast"
	"go/token"
	"maps"
	"slices"
	"strconv"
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
//	?      anything in it, or all of it
//
// and one of these at its end:
//
//	=      it gets another value
//	!      a method runs on it, or it changes through a pointer to it
//	+      append writes behind it, which can be in the middle of a list
//
// or nothing, if a function gets it that can do anything with it.

// spot is the place of something: a variable, and the way to it from there. A variable of
// the package has a / in front of its name, and one that is declared in a function has a
// number behind it.
type spot struct{ name, way string }

// elsewhere stands for all variables of other packages, and for all that isn't known.
const elsewhere = "/ "

var anywhere = []held{{"", spot{elsewhere, ""}}}

// held says that something is at a way in something else, as nav is at ".Nav" in
// Page{Nav: nav}.
type held struct {
	way  string
	from spot
}

// ways has the ways to what changes, by the names of the variables.
type ways map[string]map[string]bool

const (
	maxWay   = 200 // for n = n.Next
	maxHeld  = 10  // places in something where another thing can be
	maxGiven = 40  // things in one result of a function
	maxPuts  = 100 // things that a function puts into others
)

// add adds a way, and reports whether it is a new one.
func (c ways) add(at spot) (way string, isNew bool) {
	all := c[at.name]
	if all == nil {
		all = map[string]bool{}
		c[at.name] = all
	}
	if way = short(at.way); len(all) > maxBranches {
		way = "?"
	}
	if all[way] || all["?"] {
		return way, false
	}
	all[way] = true
	return way, true
}

// short returns a way in the form in which it can be compared with others.
func short(way string) string {
	for strings.Contains(way, "||") {
		way = strings.ReplaceAll(way, "||", "|")
	}
	if n := strings.IndexByte(way, '?'); n >= 0 {
		return way[:n+1]
	}
	if len(way) > maxWay {
		return "?"
	}
	return way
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

// isSameStep reports whether two steps can lead to the same. A * stands for a field too, as
// in Link{"/", "Home"}.
func isSameStep(a, b string) bool { return a == b || a == "*" || b == "*" }

// goBoth goes two ways as long as they lead to the same, and returns what is left of both.
// The name of a struct in a struct can be missing in either: p.Base.Title is p.Title.
func (p *Project) goBoth(a, b string) (restA, restB string, ok bool) {
	for {
		b = strings.TrimLeft(b, "|&")
		at := strings.TrimLeft(a, "|&")
		stepA, stepB := firstStep(at), firstStep(b)
		switch {
		case stepB == "":
			return a, "", true
		case stepA == "" || stepA == "!" || stepA == "=" || stepA == "+":
			return at, b, true
		case stepA == "?" || stepB == "?":
			return "?", "", true
		case isSameStep(stepA, stepB):
			a, b = at[len(stepA):], b[len(stepB):]
		case p.embeds[stepA]:
			a = at[len(stepA):]
		case p.embeds[stepB]:
			b = b[len(stepB):]
		default:
			return "", "", false
		}
	}
}

// follow returns what changes in something that is at a way in a variable, if something
// changes at another way in that variable. ok is false if nothing does.
func (p *Project) follow(change, to string) (rest string, ok bool) {
	rest, left, ok := p.goBoth(change, to)
	if left == "" {
		return rest, ok && strings.TrimLeft(rest, "|&") != "="
	}
	return "", ok && rest != "=" && rest != "+"
}

// atWay returns what is at a way in something that has all these in it.
func (p *Project) atWay(way string, all []held) (out []held) {
	for _, h := range all {
		if h, ok := p.oneAt(way, h); ok {
			out = append(out, h)
		}
	}
	return few(out)
}

func (p *Project) oneAt(way string, h held) (held, bool) {
	rest, left, ok := p.goBoth(way, h.way)
	switch {
	case left != "":
		return held{left, h.from}, ok
	case h.way != "":
		rest = "|" + rest
	}
	return held{"", spot{h.from.name, short(h.from.way + rest)}}, ok
}

// somewhere says that a variable, or something in it, is anywhere in something else.
func somewhere(name string) held { return held{"?", spot{name, "?"}} }

// few returns each of them once. Of what is in many places it only says that it is somewhere.
func few(all []held) (out []held) {
	if len(all) < 2 {
		return all
	}
	seen, count := map[held]bool{}, map[string]int{}
	for _, h := range all {
		if !seen[h] {
			seen[h] = true
			count[h.from.name]++
		}
	}
	for _, h := range all {
		if one := somewhere(h.from.name); count[h.from.name] > maxHeld || seen[one] {
			h, seen[one] = one, true
		}
		if seen[h] && !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	return out
}

// within returns the same for something that has it all at a way.
func within(way string, all []held) []held {
	out := make([]held, len(all))
	for i, h := range all {
		out[i] = held{short(way + h.way), h.from}
	}
	return out
}

// marked returns the same for a copy of it, or for a pointer to it.
func marked(all []held, mark string) []held {
	out := make([]held, len(all))
	for i, h := range all {
		if h.way == "" {
			h.from.way = short(h.from.way + mark)
		}
		out[i] = h
	}
	return out
}

// setter goes through a function.
type setter struct {
	*Project
	fn       *function
	set      ways
	others   map[string][]held // what the variables have that others have too
	has      map[link]bool
	names    map[string][]string // see namesFrom
	gives    [][]held
	isCalled map[ast.Expr]bool // the functions of calls
	scope    *scope            // of an expression in a component
	about    map[string]bool   // the variables that have to do with those that lookFor is about, or nil
	isAbout  bool              // whether it is to look at each call, because all of it has to do with them
}

type link struct {
	name string
	held
}

func (p *Project) setterOf(fn *function) *setter {
	return &setter{Project: p, fn: fn, set: fn.set, others: map[string][]held{}, has: map[link]bool{}, names: map[string][]string{}, isCalled: map[ast.Expr]bool{}}
}

// setIn returns what a function changes in its parameters, and in the variables of its
// package.
//
// Functions can call each other in a circle. All of these are looked at again and again,
// until nothing new comes.
func (p *Project) setIn(fn *function) ways {
	if fn.set != nil {
		if fn.isOpen {
			p.low = min(p.low, fn.at)
			fn.callers[p.looked] = true
		}
		return fn.set
	}
	fn.set, fn.puts, fn.gives = ways{}, map[string][]held{}, make([][]held, len(fn.gets))
	fn.at, fn.isOpen, fn.callers = len(p.open), true, map[*function]bool{p.looked: true}
	p.open = append(p.open, fn)
	low := p.low
	p.low = fn.at + 1
	p.look(fn)
	if p.low < fn.at { // one that was begun before this goes on with it
		p.low = min(p.low, low)
		return fn.set
	}
	circle := slices.Clone(p.open[fn.at:])
	slices.Reverse(circle) // those that are called come first, most of the time
	for next := circle; p.low == fn.at && len(next) > 0; {
		isNext := map[*function]bool{}
		for _, one := range next {
			if p.look(one) {
				maps.Copy(isNext, one.callers)
			}
		}
		next = slices.DeleteFunc(slices.Clone(circle), func(one *function) bool { return !isNext[one] })
	}
	for _, one := range circle {
		one.isOpen, one.callers = false, nil
	}
	p.open, p.low = p.open[:fn.at], low
	return fn.set
}

// look goes through a function, and reports whether something new came of it.
func (p *Project) look(fn *function) (isNew bool) {
	defer func(was *function) { p.looked = was }(p.looked)
	p.looked = fn
	was := fn.set.count()
	return p.lookWith(p.setterOf(fn)) || was != fn.set.count()
}

// lookWith does that with what is known already. It doesn't report changes in fn.set.
func (p *Project) lookWith(w *setter) (isNew bool) {
	fn := w.fn
	w.gives = make([][]held, len(fn.gives))
	for i, name := range fn.results {
		w.gives[i] = []held{{"", spot{name, ""}}}
	}
	for _, one := range fn.body {
		w.visit(one, false)
	}
	w.share()
	w.spread()
	for i, all := range w.gives {
		all = few(slices.Concat(fn.gives[i], w.outside(all)))
		if len(all) > maxGiven {
			w.mix(all)
			all = all[:maxGiven]
		}
		if !slices.Equal(all, fn.gives[i]) {
			fn.gives[i], isNew = all, true
		}
	}
	return w.puts() || isNew
}

func (c ways) count() (n int) {
	for _, all := range c {
		n += len(all)
	}
	return n
}

// mix says that anything can change in what this is from. Then nobody needs to know where it
// is any more.
func (w *setter) mix(all []held) {
	for _, h := range all {
		w.set.add(spot{h.from.name, "?"})
	}
}

// setBy returns what the code of a package changes in one of its variables. It looks at the
// functions that have the name of the variable in them, at those that call one of these if
// that hands on a pointer into it, and so on.
func (p *Project) setBy(f *folder, name string) map[string]bool {
	w := p.setterOf(&function{set: ways{}})
	w.set.add(spot{elsewhere, "?"})
	names := map[string]bool{name: true} // of variables with something of this one, and of functions that hand it on
	isOne := func(name string) bool { return len(name) > 0 && name[0] == '/' && names[name[1:]] }
	hasOne := func(all []held) bool {
		return slices.ContainsFunc(all, func(h held) bool { return isOne(h.from.name) })
	}
	var all []*user
	seen, looked := map[*user]bool{}, map[*user]*function{}
	for n := 0; n < len(names); {
		n = len(names)
		for name := range names {
			for _, one := range f.usersOf(name) {
				if !seen[one] {
					seen[one] = true
					all = append(all, one)
				}
			}
		}
		for _, one := range all {
			if one.view != nil {
				one.fn = one.view.function()
			}
			if one.fn == nil {
				w.fn = &function{file: one.file}
				if one.has == nil {
					one.has = w.in(one.x, 0)
				}
				if hasOne(one.has) {
					names[one.name] = true
				}
				continue
			}
			fn := p.lookFor(one.fn, names)
			looked[one] = fn
			for to, has := range fn.puts {
				if !hasOne(has) {
				} else if to[0] == '/' {
					names[to[1:]] = true
				} else {
					names[one.name] = true
				}
			}
			if slices.ContainsFunc(fn.gives, hasOne) {
				names[one.name] = true
			}
		}
		delete(names, "")
	}
	isOther := func(h held) bool { return !isOne(h.from.name) }
	for _, one := range all {
		if one.fn == nil {
			w.store(spot{"/" + one.name, ""}, slices.DeleteFunc(slices.Clone(one.has), isOther))
			continue
		}
		for name, ways := range looked[one].set {
			if isOne(name) {
				for way := range ways {
					w.set.add(spot{name, way})
				}
			}
		}
		for name, has := range looked[one].puts {
			if name[0] == '/' {
				w.store(spot{name, ""}, slices.DeleteFunc(slices.Clone(has), isOther))
			}
		}
	}
	w.spread()
	return w.set["/"+name]
}

// lookFor goes through a function for what it does with some variables of its package. It
// leaves out the calls that have nothing to do with these. A function that sets up a whole
// server calls all others in the end.
func (p *Project) lookFor(fn *function, names map[string]bool) *function {
	c := *fn
	c.set, c.puts, c.gives, c.isMixed = ways{}, map[string][]held{}, make([][]held, len(fn.gets)), false
	w := p.setterOf(&c)
	w.about = map[string]bool{}
	for name := range names {
		w.about["/"+name] = true
	}
	for n := 0; n < len(w.about); {
		n = len(w.about)
		p.lookWith(w)
		for isNew := true; isNew; {
			isNew = false
			for name, all := range w.others {
				if !w.about[name] && !w.isOne(all) {
					continue
				}
				for _, h := range all {
					isNew = isNew || !w.about[name] || !w.about[h.from.name]
					w.about[name], w.about[h.from.name] = true, true
				}
			}
		}
	}
	return &c
}

func (w *setter) isOne(all []held) bool {
	return slices.ContainsFunc(all, func(h held) bool { return w.about[h.from.name] })
}

// leavesOut reports whether a call has nothing to do with the variables that it is about.
func (w *setter) leavesOut(fn *function, got map[string][]held) bool {
	return w.about != nil && !w.isAbout && !w.about["/"+fn.name] && !slices.ContainsFunc(slices.Collect(maps.Values(got)), w.isOne)
}

// linked works out several things that get into each other. If one of them has to do with the
// variables that it is about, it leaves out no call in the others.
func (w *setter) linked(get func() [][]held) {
	if all := get(); w.about != nil && !w.isAbout && slices.ContainsFunc(all, w.isOne) {
		w.isAbout = true
		get()
		w.isAbout = false
	}
}

// user is code of a package that has the name of one of its variables or functions in it.
type user struct {
	name string    // of the function, or of the variable that has this value
	fn   *function // or nil for the value of a variable
	view *view     // the component that fn is made of
	file *file
	x    ast.Expr
	has  []held // what the value has that others have too
}

// usersOf returns the code of a package with a name in it.
func (f *folder) usersOf(name string) []*user {
	if f.users != nil {
		return f.users[name]
	}
	f.users = map[string][]*user{}
	is := map[string]bool{}
	for name := range f.values {
		is[name] = !f.fixed[name]
	}
	for name := range f.vars {
		is[name] = !f.fixed[name]
	}
	for _, file := range f.files {
		for _, fn := range file.funcs {
			is[fn.name] = true
		}
	}
	add := func(one *user, start, end int) {
		for word := range strings.FieldsFuncSeq(one.file.between(start, end), func(r rune) bool { return r < 128 && !isName(byte(r)) }) {
			if all := f.users[word]; is[word] && (len(all) == 0 || all[len(all)-1] != one) {
				f.users[word] = append(all, one)
			}
		}
	}
	for _, file := range f.files {
		for _, fn := range file.funcs {
			add(&user{name: fn.name, fn: fn, file: file}, fn.start, fn.end)
		}
		for _, x := range file.vars {
			start, end := int(x.Pos())-1, int(x.End())-1
			add(&user{fn: &function{file: file, body: []ast.Stmt{&ast.ExprStmt{X: x}}, from: start, start: start, end: end}, file: file}, start, end)
		}
		for _, v := range file.views {
			add(&user{view: v, file: file}, v.start, v.end)
		}
	}
	for name, one := range f.values {
		if !f.fixed[name] {
			add(&user{name: name, file: one.file, x: one.Expr}, int(one.Pos())-1, int(one.End())-1)
		}
	}
	return f.users[name]
}

// named returns the name of a variable, see spot.
func (w *setter) named(x *ast.Ident) string {
	if x.Obj == nil { // of another file, or in code that isn't in one
		if x.Name == w.fn.recv.name || slices.ContainsFunc(w.fn.params, func(p param) bool { return p.name == x.Name }) {
			return x.Name
		}
		return "/" + x.Name
	}
	switch at := int(x.Obj.Pos()) - 1; {
	case at < w.fn.from || at >= w.fn.end:
		return "/" + x.Name
	case at < w.fn.start:
		return x.Name
	default:
		return x.Name + "@" + strconv.Itoa(at)
	}
}

func isLocal(name string) bool { return strings.Contains(name, "@") }

func (w *setter) visit(code ast.Node, isInner bool) {
	ast.Inspect(code, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			for _, one := range n.Type.Params.List { // anything can call it, with anything
				if !w.isFlat(declared{one.Type, w.fn.file}, 0) {
					for _, to := range one.Names {
						w.assign(to, func() []held { return anywhere }, token.DEFINE)
					}
				}
			}
			w.visit(n.Body, true)
			return false
		case *ast.AssignStmt:
			for i, to := range n.Lhs {
				from, result := n.Rhs[min(i, len(n.Rhs)-1)], 0
				if len(n.Rhs) < len(n.Lhs) {
					result = i
				}
				w.assign(to, func() []held { return w.in(from, result) }, n.Tok)
			}
		case *ast.ValueSpec:
			for i, to := range n.Names {
				if len(n.Values) == len(n.Names) {
					w.assign(to, func() []held { return w.in(n.Values[i], 0) }, token.DEFINE)
				} else if len(n.Values) == 1 {
					w.assign(to, func() []held { return w.in(n.Values[0], i) }, token.DEFINE)
				}
			}
		case *ast.RangeStmt:
			t := w.under(w.typeOf(n.X, 0, 0))
			m, isMap := t.Expr.(*ast.MapType)
			isFlat := w.isFlat(w.item(t), 0) && !(isMap && !w.isFlat(declared{m.Key, t.file}, 0))
			items := func() []held {
				if isFlat {
					return nil
				}
				return w.atWay("*", w.in(n.X, 0))
			}
			for _, to := range [...]ast.Expr{n.Key, n.Value} {
				if to != nil {
					w.assign(to, items, n.Tok)
				}
			}
		case *ast.IncDecStmt:
			w.assign(n.X, func() []held { return nil }, token.ASSIGN)
		case *ast.SendStmt:
			w.lend(w.in(n.Value, 0), "")
		case *ast.ReturnStmt:
			for i, x := range n.Results {
				if isInner { // of a function without a name, which anything can call
					w.lendAll(x)
					continue
				}
				for j := i; j < len(w.gives) && (j == i || len(n.Results) == 1); j++ {
					w.gives[j] = append(w.gives[j], w.in(x, j-i)...)
				}
			}
		case *ast.CallExpr:
			w.isCalled[generic(n.Fun)] = true
			w.call(n)
		case *ast.KeyValueExpr:
			w.isCalled[n.Key] = true // it is the name of a field, not of a function
		case *ast.Ident:
			if !w.isCalled[n] && (n.Obj == nil || n.Obj.Kind == ast.Fun) {
				w.asValue(n)
			}
		case *ast.SelectorExpr:
			w.isCalled[n.Sel] = true
			if !w.isCalled[n] {
				w.asValue(n)
			}
		}
		return true
	})
}

// assign notes that something gets a value.
func (w *setter) assign(to ast.Expr, value func() []held, how token.Token) {
	name, isName := to.(*ast.Ident)
	isNew := isName && how == token.DEFINE && (name.Obj == nil || name.Obj.Pos() == name.Pos())
	end := "="
	if _, ok := to.(*ast.StarExpr); ok {
		end = "!"
	}
	var places, from, key []held
	w.linked(func() [][]held {
		places, from = w.places(to, 0), value()
		if in, ok := to.(*ast.IndexExpr); ok { // the key of a map can be a pointer
			key = w.in(in.Index, 0)
		}
		return [][]held{places, from, key}
	})
	for _, at := range places {
		if at.way != "" { // it is only somewhere in that
			at.from.way = "?"
		}
		if !isNew {
			w.set.add(spot{at.from.name, at.from.way + end})
		}
		w.store(at.from, from)
		w.store(at.from, key)
	}
}

// store notes that something at a place has all these in it.
func (w *setter) store(to spot, all []held) {
	for _, h := range within(noMarks.Replace(to.way), all) {
		if one := (link{to.name, h}); !w.has[one] && h.from != (spot{to.name, h.way}) {
			w.has[one] = true
			w.others[to.name] = append(w.others[to.name], h)
		}
	}
}

var noMarks = strings.NewReplacer("|", "", "&", "")

// lend notes that something changes at a way in something that has all these in it.
func (w *setter) lend(all []held, way string) {
	for _, h := range all {
		if rest, ok := w.follow(way, h.way); ok {
			w.set.add(spot{h.from.name, h.from.way + "|" + rest})
		}
	}
}

// lendAll notes that anything can be done with what an expression gives.
func (w *setter) lendAll(x ast.Expr) {
	n := 1
	if call, ok := x.(*ast.CallExpr); ok {
		all, _ := w.callees(call)
		for _, one := range all {
			n = max(n, len(one.gets))
		}
	}
	for i := range n {
		w.lend(w.in(x, i), "")
	}
}

// in returns what others have too in what an expression gives. In a text, that is nothing.
func (w *setter) in(x ast.Expr, result int) []held {
	if w.isFlat(w.typeOf(x, result, 0), 0) {
		return nil
	}
	return w.places(x, result)
}

// places does that for something that gets another value too.
func (w *setter) places(x ast.Expr, result int) []held {
	switch x := x.(type) {
	case *ast.Ident:
		if x.Name != "_" && (x.Obj != nil || x.Name != "nil" && x.Name != "true" && x.Name != "false") {
			return []held{{"", spot{w.named(x), ""}}}
		}
	case *ast.ParenExpr:
		return w.places(x.X, result)
	case *ast.StarExpr:
		return w.places(x.X, 0)
	case *ast.TypeAssertExpr:
		return w.places(x.X, 0)
	case *ast.SliceExpr:
		return marked(w.places(x.X, 0), "&")
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return marked(w.places(x.X, 0), "&")
		}
	case *ast.SelectorExpr:
		if w.isPackage(x.X) {
			return anywhere
		}
		return w.atWay("."+x.Sel.Name, w.places(x.X, 0))
	case *ast.IndexExpr:
		return w.atWay("*", w.places(x.X, 0))
	case *ast.CompositeLit:
		return w.literal(x, declared{x.Type, w.fn.file})
	case *ast.CallExpr:
		return w.given(x, result)
	}
	return nil
}

// literal returns that for a struct, a list or a map.
func (w *setter) literal(x *ast.CompositeLit, t declared) (all []held) {
	t = w.under(t)
	_, isStruct := t.Expr.(*ast.StructType)
	_, isMap := t.Expr.(*ast.MapType)
	w.linked(func() [][]held {
		all = nil
		for _, one := range x.Elts {
			step := "*"
			if pair, ok := one.(*ast.KeyValueExpr); ok {
				one = pair.Value
				if key, ok := pair.Key.(*ast.Ident); ok && isStruct {
					step = "." + key.Name
				} else if isMap {
					all = append(all, within("*", w.in(pair.Key, 0))...)
				}
			}
			if lit, ok := one.(*ast.CompositeLit); ok && lit.Type == nil {
				all = append(all, within(step, w.literal(lit, w.item(t)))...)
			} else {
				all = append(all, within(step, w.in(one, 0))...)
			}
		}
		return [][]held{all}
	})
	return few(all)
}

// call notes what a call changes.
func (w *setter) call(x *ast.CallExpr) {
	if w.isType(x.Fun) {
		return
	}
	on, name, isLibrary := w.library(generic(x.Fun))
	switch {
	case !isLibrary:
	case on == "" && name == "append" && len(x.Args) > 0:
		for _, h := range w.in(x.Args[0], 0) {
			if h.way == "" {
				w.set.add(spot{h.from.name, h.from.way + "+"})
			}
		}
		return
	case isPure(on, name):
		w.withItems(x, on, name)
		return
	case isPrint(on, name) && len(x.Args) > 0:
		w.lendAll(x.Args[0])
		return
	}
	all, ok := w.callees(x)
	for _, fn := range all {
		if got := w.got(x, fn); !w.leavesOut(fn, got) {
			w.run(fn, got)
		}
	}
	if ok {
		return
	}
	if fun, ok := x.Fun.(*ast.SelectorExpr); ok && !w.isPackage(fun.X) {
		w.lend(w.places(fun.X, 0), "!")
	}
	for _, one := range x.Args {
		w.lendAll(one)
	}
}

// got returns what a function has in its parameters from a call.
func (w *setter) got(x *ast.CallExpr, fn *function) (got map[string][]held) {
	w.linked(func() [][]held {
		got = w.gotIn(x, fn)
		return slices.Collect(maps.Values(got))
	})
	return got
}

func (w *setter) gotIn(x *ast.CallExpr, fn *function) map[string][]held {
	got := map[string][]held{}
	if fun, ok := x.Fun.(*ast.SelectorExpr); ok && fn.recv.name != "" {
		got[fn.recv.name] = w.receiver(fun, fn)
	}
	if len(fn.params) == 0 {
		return got
	}
	add := func(i int, all []held) {
		to := fn.params[min(i, len(fn.params)-1)]
		if to.isRest && !x.Ellipsis.IsValid() {
			all = within("*", all)
		}
		got[to.name] = append(got[to.name], marked(all, "|")...)
	}
	if len(x.Args) == 1 && len(fn.params) > 1 { // show(load())
		for i := range fn.params {
			if _, ok := x.Args[0].(*ast.CallExpr); ok || i == 0 {
				add(i, w.in(x.Args[0], i))
			}
		}
		return got
	}
	for i, one := range x.Args {
		add(i, w.in(one, 0))
	}
	return got
}

// receiver returns what a method has as its receiver.
func (w *setter) receiver(x *ast.SelectorExpr, fn *function) []held {
	if fn.isShared {
		return marked(w.places(x.X, 0), "&|")
	}
	return marked(w.places(x.X, 0), "|")
}

// run notes what a function changes, and what it puts into something else.
func (w *setter) run(fn *function, got map[string][]held) {
	for name, ways := range w.setIn(fn) {
		for way := range ways {
			w.lend(got[name], way)
		}
	}
	for name, all := range fn.puts {
		for _, h := range all {
			from := w.known(h.from, fn, got)
			for _, to := range w.known(spot{name, ""}, fn, got) {
				if rest, left, ok := w.goBoth(h.way, to.way); ok && left == "" && (rest != "" || to.way == "") {
					w.store(spot{to.from.name, to.from.way + rest}, from)
				}
			}
		}
	}
}

// known returns what something outside of a function is where that is called.
func (w *setter) known(at spot, fn *function, got map[string][]held) []held {
	all := got[at.name]
	if strings.HasPrefix(at.name, "/") {
		if fn.file.folder != w.fn.file.folder {
			at.name = elsewhere
		}
		all = []held{{"", spot{at.name, ""}}}
	}
	return w.atWay(at.way, all)
}

// given returns what others have too in one of the results of a call.
func (w *setter) given(x *ast.CallExpr, result int) (all []held) {
	if w.isType(x.Fun) && len(x.Args) == 1 {
		return w.in(x.Args[0], 0)
	}
	if on, name, ok := w.library(generic(x.Fun)); ok {
		return w.givenBy(on, name, x)
	}
	fns, _ := w.callees(x)
	for _, fn := range fns {
		got := w.got(x, fn)
		if w.leavesOut(fn, got) {
			continue
		}
		if w.setIn(fn); result < len(fn.gives) {
			for _, h := range fn.gives[result] {
				all = append(all, within(h.way, w.known(h.from, fn, got))...)
			}
		}
	}
	return few(all)
}

// givenBy does that for a function of Go's library.
func (w *setter) givenBy(on, name string, x *ast.CallExpr) (all []held) {
	isAppend := on == "" && name == "append"
	isOr := on == "cmp" && name == "Or"
	if !isAppend && !isOr && (on != "slices" && on != "maps" || isNew(on, name)) {
		return nil
	}
	w.linked(func() [][]held {
		all = nil
		for i, one := range x.Args {
			one := w.in(one, 0)
			items := w.atWay("*", one)
			switch {
			case isOr, isAppend && i == 0, name == "Clip", name == "Grow":
				all = append(all, one...)
			case isAppend && !x.Ellipsis.IsValid():
				all = append(all, within("*", one)...)
			case strings.HasPrefix(name, "Max"), strings.HasPrefix(name, "Min"):
				all = append(all, items...)
			case name == "Chunk":
				all = append(all, within("**", items)...)
			default:
				all = append(all, within("*", items)...)
			}
		}
		return [][]held{all}
	})
	return few(all)
}

// withItems notes what a function changes that one of Go's library calls with the items of a
// list, as in slices.IndexFunc(menu, isOpen).
func (w *setter) withItems(x *ast.CallExpr, on, name string) {
	if on != "slices" && on != "maps" || !strings.HasSuffix(name, "Func") || len(x.Args) == 0 {
		return
	}
	last := len(x.Args) - 1
	items := func() (all []held) {
		for _, one := range x.Args[:last] {
			all = append(all, w.atWay("*", w.in(one, 0))...)
		}
		return all
	}
	fun := x.Args[last]
	if lit, ok := fun.(*ast.FuncLit); ok {
		for _, one := range lit.Type.Params.List {
			for _, to := range one.Names {
				w.assign(to, items, token.DEFINE)
			}
		}
		return
	}
	if _, _, ok := w.library(fun); ok { // strings.Compare
		return
	}
	all, ok := w.functions(fun)
	for _, fn := range all {
		got := map[string][]held{}
		for _, p := range fn.params {
			got[p.name] = items()
		}
		if !w.leavesOut(fn, got) {
			w.run(fn, got)
		}
	}
	if !ok {
		w.lend(items(), "")
	}
}

// asValue notes that something has a function or a method, if x is the name of one. It can call
// it at any time, with anything, and do anything with what that gives back.
func (w *setter) asValue(x ast.Expr) {
	all, _ := w.functions(x)
	for _, fn := range all {
		got := map[string][]held{}
		w.linked(func() [][]held {
			for _, p := range fn.params {
				got[p.name] = anywhere
			}
			if fun, ok := x.(*ast.SelectorExpr); ok && fn.recv.name != "" {
				got[fn.recv.name] = w.receiver(fun, fn)
			}
			return slices.Collect(maps.Values(got))
		})
		if w.leavesOut(fn, got) {
			continue
		}
		w.run(fn, got)
		for _, all := range fn.gives {
			for _, h := range all {
				w.lend(w.known(h.from, fn, got), "")
			}
		}
	}
}

// puts notes what a function puts into something that others have too, by the names of the
// variables that lead there. It reports whether something new came of it.
func (w *setter) puts() (isNew bool) {
	puts, out := map[string][]held{}, map[spot][]held{}
	for name, all := range w.others {
		for _, h := range all {
			put := func(to spot) {
				from, ok := out[h.from]
				if !ok {
					from = w.outside([]held{{"", h.from}})
					out[h.from] = from
				}
				puts[to.name] = append(puts[to.name], within(noMarks.Replace(to.way), from)...)
				if len(puts[to.name]) > 10*maxPuts {
					puts[to.name] = few(puts[to.name])
				}
			}
			if h.way != "" && !isLocal(name) || strings.HasPrefix(name, "/") {
				put(spot{name, h.way})
			}
		}
	}
	n := 0
	for name, all := range puts {
		all = few(append(slices.Clone(w.fn.puts[name]), all...))
		n += len(all)
		if puts[name] = all; !slices.Equal(all, w.fn.puts[name]) {
			isNew = true
		}
	}
	if n <= maxPuts && !w.fn.isMixed {
		maps.Copy(w.fn.puts, puts)
		return isNew
	}
	w.fn.isMixed, w.fn.puts = true, nil
	for name, all := range puts {
		w.set.add(spot{name, "?"})
		w.mix(all)
	}
	return false // see look for what is new in w.set
}

// share notes for all variables what is put into them under other names, as into page here:
//
//	now := page
//	now.Menu = menu
func (w *setter) share() {
	for n := -1; n < len(w.has); {
		n = len(w.has)
		clear(w.names)
		known := map[spot][]spot{}
		for name, all := range w.others {
			for _, h := range all {
				if h.way == "" {
					continue
				}
				last := max(0, strings.LastIndexAny(h.way, ".*?"))
				in := spot{name, h.way[:last]}
				same, ok := known[in]
				if !ok {
					same = w.same(in)
					known[in] = same
				}
				for _, at := range same {
					w.store(spot{at.name, at.way + h.way[last:]}, []held{{"", h.from}})
				}
			}
		}
	}
}

// same returns what else a place in a function is.
func (w *setter) same(at spot) (out []spot) {
	next, seen := []spot{at}, map[spot]bool{}
	for i := 0; i < len(next); i++ {
		at := next[i]
		if seen[at] {
			continue
		}
		seen[at] = true
		out = append(out, at)
		if len(next) > maxBranches { // it can be anywhere
			out = nil
			for _, name := range w.namesFrom(next[0].name) {
				out = append(out, spot{name, "?"})
			}
			return out
		}
		for _, h := range w.others[at.name] {
			if h, ok := w.oneAt("|"+at.way, h); ok && h.way == "" {
				next = append(next, h.from)
			}
		}
	}
	return out
}

// outside returns what something in a function is outside of it, or has in it from there.
func (w *setter) outside(all []held) (out []held) {
	next, seen := slices.Clone(all), map[held]bool{}
	for i := 0; i < len(next); i++ {
		h := next[i]
		if seen[h] {
			continue
		}
		if seen[h] = true; !isLocal(h.from.name) {
			out = append(out, h)
		}
		if len(next) > len(all)+2*maxBranches {
			out = nil
			for _, h := range all {
				for _, name := range w.namesFrom(h.from.name) {
					if !isLocal(name) {
						out = append(out, somewhere(name))
					}
				}
			}
			return few(out)
		}
		for _, one := range w.others[h.from.name] {
			if one, ok := w.oneAt("|"+h.from.way, one); ok {
				next = append(next, held{short(h.way + one.way), one.from})
			}
		}
	}
	return few(out)
}

// namesFrom returns the variables of which something can be in a variable.
func (w *setter) namesFrom(name string) []string {
	out, ok := w.names[name]
	if ok {
		return out
	}
	out, seen := []string{name}, map[string]bool{name: true}
	for i := 0; i < len(out); i++ {
		for _, h := range w.others[out[i]] {
			if !seen[h.from.name] {
				seen[h.from.name] = true
				out = append(out, h.from.name)
			}
		}
	}
	w.names[name] = out
	return out
}

// spread notes for all variables what changes in them under other names.
func (w *setter) spread() {
	var next []spot
	for name, all := range w.set {
		for way := range all {
			next = append(next, spot{name, way})
		}
	}
	for len(next) > 0 {
		at := next[len(next)-1]
		next = next[:len(next)-1]
		for _, h := range w.others[at.name] {
			if rest, ok := w.follow(at.way, h.way); ok {
				if way, isNew := w.set.add(spot{h.from.name, h.from.way + "|" + rest}); isNew {
					next = append(next, spot{h.from.name, way})
				}
			}
		}
	}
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
