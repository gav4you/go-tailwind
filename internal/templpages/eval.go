package templpages

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// This file works out what an expression of Go is, as far as the code says so.

// value is what is known about a value: a text, a list, an object, a call of a component, a
// bool, an int or zero. It is nil if nothing is known about it.
type value any

// zero is what a variable has before something sets it: "", 0, false, nil, or a struct with
// nothing in it.
type zero struct{}

type list []value

// object is a struct or a map.
type object struct {
	fields  map[string]value
	keys    []text // in order
	isWhole bool   // the others are empty
	isMap   bool
	kind    string // the name of the type
	folder  *folder
}

func (o *object) set(key text, v value) {
	name := key.String()
	if _, ok := o.fields[name]; !ok {
		o.keys = append(o.keys, key)
	}
	o.fields[name] = v
}

// field returns a field, or what is in a map.
func (o *object) field(name string) value {
	if v, ok := o.fields[name]; ok || !o.isWhole {
		return v
	}
	return zero{}
}

// values returns what is in all the fields.
func (o *object) values() (all []value) {
	for _, key := range o.keys {
		all = append(all, o.fields[key.String()])
	}
	return all
}

// isInAll reports whether a word is in each text of a map.
func (o *object) isInAll(word string) bool {
	for _, v := range o.fields {
		if t, ok := v.(text); !ok || !hasWord(t.String(), word) {
			return false
		}
	}
	return true
}

func hasWord(text, word string) bool { return slices.Contains(strings.Fields(text), word) }

func newObject() *object { return &object{fields: map[string]value{}, isWhole: true} }

// copied returns a value that changes for itself.
func copied(v value) value {
	if o, ok := v.(*object); ok {
		c := *o
		c.fields, c.keys = maps.Clone(o.fields), slices.Clone(o.keys)
		return &c
	}
	return v
}

// call is a component with what it gets.
type call struct {
	view     *view
	scope    *scope
	children value // that Go code gives it, or nil
}

// text is a string in pieces, which can be from different places.
type text []piece

type piece struct {
	s        string
	file     *file // where it is written, or nil
	at       int
	isPlain  bool   // each byte of it is where the one before it ends
	oneOf    []text // it is one of these, which depends on a condition
	isMore   bool   // there may be more here, which isn't known
	isMerged bool   // it was given to a function like tailwind-merge
	isChosen bool   // there because of a condition that holds
}

var more = text{{isMore: true}}

// isSure reports whether a text is known.
func (t text) isSure() bool {
	return !slices.ContainsFunc(t, func(p piece) bool { return p.oneOf != nil || p.isMore })
}

// isEmpty reports whether there is nothing in a text. ok is false if that isn't known.
func (t text) isEmpty() (is, ok bool) {
	is, ok = true, true
	for _, p := range t {
		switch {
		case p.isMore:
			ok = false
		case p.s != "":
			return false, true
		case p.oneOf != nil:
			if !slices.ContainsFunc(p.oneOf, func(one text) bool { is, ok := one.isEmpty(); return is || !ok }) {
				return false, true
			}
			ok = false
		}
	}
	return is, ok
}

// isSame reports whether two texts are the same, from the same places.
func (t text) isSame(o text) bool {
	return slices.EqualFunc(t, o, func(a, b piece) bool {
		return a.s == b.s && a.file == b.file && a.at == b.at && a.isMore == b.isMore && a.isMerged == b.isMerged &&
			a.isChosen == b.isChosen && slices.EqualFunc(a.oneOf, b.oneOf, text.isSame)
	})
}

func (t text) String() string {
	var all strings.Builder
	for _, p := range t {
		all.WriteString(p.s)
	}
	return all.String()
}

// textOf returns the text that a value is, if it is one that is known.
func textOf(v value) (string, bool) {
	switch v := v.(type) {
	case zero:
		return "", true
	case int:
		return strconv.Itoa(v), true
	case text:
		return v.String(), v.isSure()
	}
	return "", false
}

// asText returns a value as a text, which may not be known in part.
func asText(v value) text {
	if t, ok := v.(text); ok {
		return t
	}
	if s, ok := textOf(v); ok {
		return text{{s: s}}
	}
	return more
}

// scope has the variables at a place.
type scope struct {
	file     *file
	vars     map[string]value
	up       *scope
	children func() // writes what { children... } stands for
	of       *frame
	depth    int    // of the calls
	base     int    // where the expression starts in the file
	isMaybe  bool   // it is for code that runs under a condition
	choice   choice // for code that runs because of a condition that holds, or nil
	isWhole  bool   // the conditions further out don't matter here
	keeps    string // the variable that is about to change, which has what it has in any case
}

// frame is a call of a function.
type frame struct {
	fn       *function
	up       *frame
	returned []value // under conditions
}

// choice has the names and the words for which it doesn't matter which branch of an if or a
// switch runs. A word is there with a quote in front of it.
type choice map[string]bool

// marked returns a value with those of its words marked that are at a place because of a
// condition. name is what the code there has for the value, or "" if that has it in quotes.
func (s *scope) marked(v value, name string) value {
	var all []choice
	for ; s != nil && !s.isWhole; s = s.up {
		if s.keeps == name && name != "" {
			return v
		}
		if s.choice != nil {
			all = append(all, s.choice)
		}
	}
	if len(all) == 0 {
		return v
	}
	return chosen(v, func(word string) bool {
		what := name
		if what == "" {
			what = `"` + word
		}
		return !slices.ContainsFunc(all, func(c choice) bool { return !c[what] })
	})
}

func (s *scope) inner() *scope {
	return &scope{file: s.file, vars: map[string]value{}, up: s, children: s.children, of: s.of, depth: s.depth, base: s.base}
}

// at returns the scope for an expression at a place in the file.
func (s *scope) at(base int) *scope {
	in := *s
	in.base = base
	return &in
}

func (s *scope) get(name string) (value, bool) {
	for ; s != nil; s = s.up {
		if v, ok := s.vars[name]; ok {
			return v, true
		}
	}
	return nil, false
}

func (s *scope) has(name string) bool { _, ok := s.get(name); return ok }

// set changes a variable. In code under a condition, only what follows there has the new
// value, until join is called.
func (s *scope) set(name string, v value) {
	for one := s; one != nil; one = one.up {
		if _, ok := one.vars[name]; ok || one.isMaybe && one.up.has(name) {
			one.vars[name] = v
			return
		}
	}
	s.vars[name] = v
}

// join sets the variables that these branches change to what they are after one of them.
// isAll is false if none of them may run.
func (s *scope) join(branches []*scope, isAll bool) {
	names := map[string]bool{}
	for _, b := range branches {
		for name := range b.vars {
			names[name] = names[name] || s.has(name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if !names[name] {
			continue
		}
		was, _ := s.get(name)
		var all []value
		if !isAll {
			all = append(all, was)
		}
		for _, b := range branches {
			if v, ok := b.vars[name]; ok {
				all = append(all, v)
			} else {
				all = append(all, was)
			}
		}
		s.set(name, oneOf(all...))
	}
}

// oneOf returns what is known of a value that is one of these.
func oneOf(all ...value) value {
	if len(all) == 0 {
		return nil
	}
	first := all[0]
	switch {
	case !slices.ContainsFunc(all, func(v value) bool { return !isEqual(v, first) }):
		return first
	case !slices.ContainsFunc(all, func(v value) bool { _, isList := v.(list); return !isList && v != (zero{}) }):
		return oneList(all)
	case !slices.ContainsFunc(all, func(v value) bool { _, isObject := v.(*object); return !isObject }):
		return oneObject(all)
	}
	var texts []text
	isText := false
	for _, v := range all {
		if _, ok := v.(text); ok {
			isText = true
		} else if v != nil && v != (zero{}) {
			return nil
		}
		texts = append(texts, asText(v))
	}
	if !isText {
		return nil
	}
	var start text // that all of them have
	for len(texts[0]) > 0 && !slices.ContainsFunc(texts, func(t text) bool { return len(t) == 0 || !t[:1].isSame(texts[0][:1]) }) {
		start = append(start, texts[0][0])
		for i := range texts {
			texts[i] = texts[i][1:]
		}
	}
	return append(start, piece{oneOf: texts})
}

// isEqual reports whether two values are the same as far as that is known.
func isEqual(a, b value) bool {
	switch a := a.(type) {
	case nil, zero, bool, int:
		return a == b
	case text:
		b, ok := b.(text)
		return ok && a.isSame(b)
	case *object, *call:
		return a == b
	}
	return false
}

// oneList returns what is known of a list that is one of these.
func oneList(all []value) value {
	var out list
	for i := 0; ; i++ {
		var values []value
		for _, v := range all {
			if l, _ := v.(list); i < len(l) {
				values = append(values, l[i])
			}
		}
		if len(values) == 0 {
			return out
		}
		v := oneOf(values...)
		if t, ok := v.(text); ok && len(values) < len(all) {
			v = maybe(t)
		}
		out = append(out, v)
	}
}

func oneObject(all []value) value {
	out := copied(all[0]).(*object)
	for _, v := range all[1:] {
		o := v.(*object)
		if o.kind != out.kind || o.isMap != out.isMap {
			return nil
		}
		out.isWhole = out.isWhole && o.isWhole
		for _, key := range o.keys {
			if _, ok := out.fields[key.String()]; !ok {
				out.set(key, out.field(key.String()))
			}
		}
	}
	for _, key := range out.keys {
		name := key.String()
		var values []value
		for _, v := range all {
			values = append(values, v.(*object).field(name))
		}
		out.fields[name] = oneOf(values...)
	}
	return out
}

// maybe returns a text that is there under a condition.
func maybe(t text) text { return text{{oneOf: []text{t, {}}}} }

// chosen returns a value whose words are there because of a condition that holds, except
// those for which isAlways is true.
func chosen(v value, isAlways func(word string) bool) value {
	t, ok := v.(text)
	if !ok {
		return v
	}
	var all text
	for _, p := range t {
		p.oneOf = slices.Clone(p.oneOf)
		for i, one := range p.oneOf {
			p.oneOf[i] = chosen(one, isAlways).(text)
		}
		words, n := strings.Fields(p.s), 0
		for _, word := range words {
			if isAlways(word) {
				n++
			}
		}
		if n == 0 || n == len(words) {
			p.isChosen = p.isChosen || n < len(words)
			all = append(all, p)
			continue
		}
		for _, word := range words { // each one with the spaces in front of it
			end := strings.Index(p.s, word) + len(word)
			one := p.part(0, end)
			one.isChosen = one.isChosen || !isAlways(word)
			all = append(all, one)
			p = p.part(end, len(p.s))
		}
		all = append(all, p)
	}
	return all
}

// part returns a part of a piece.
func (p piece) part(start, end int) piece {
	if p.s = p.s[start:end]; p.isPlain {
		p.at += start
	}
	return p
}

// with returns a text with something changed in each of its pieces.
func (t text) with(change func(*piece)) text {
	t = slices.Clone(t)
	for i := range t {
		one := slices.Clone(t[i].oneOf)
		for n := range one {
			one[n] = one[n].with(change)
		}
		t[i].oneOf = one
		change(&t[i])
	}
	return t
}

// has reports whether something is true for a piece of a text.
func (t text) has(is func(piece) bool) bool {
	return slices.ContainsFunc(t, func(p piece) bool {
		return is(p) || slices.ContainsFunc(p.oneOf, func(one text) bool { return one.has(is) })
	})
}

// evaluator works out values, with a limit for how long it takes.
type evaluator struct {
	*Project
	left int
	made *made // for Go code that makes pages, or nil
}

const (
	maxSteps    = 200_000
	maxDepth    = 40
	maxBranches = 40 // of a map
)

func (e *evaluator) isDone(s *scope) bool {
	e.left--
	return e.left < 0 || s.depth > maxDepth
}

// code works out the expression in a file of templ.
func (e *evaluator) code(c code, s *scope) value {
	x, ok := e.parsed[c.text]
	if !ok {
		x, _ = parser.ParseExpr(c.text)
		e.parsed[c.text] = x
	}
	return e.eval(x, s.at(c.at))
}

// args works out several, as in class={ "p-4", class }.
func (e *evaluator) args(c code, s *scope) []value {
	src := "f(" + c.text + ")"
	x, ok := e.parsed[src]
	if !ok {
		if x, _ = parser.ParseExpr(src); x == nil {
			x, _ = parser.ParseExpr("f(" + c.text + ",\n)") // Go wants a comma at the end of a line
		}
		e.parsed[src] = x
	}
	f, ok := x.(*ast.CallExpr)
	if !ok {
		return []value{nil}
	}
	return e.values(f, s.at(c.at-len("f(")))
}

func (e *evaluator) values(x *ast.CallExpr, s *scope) (all []value) {
	for i, a := range x.Args {
		v := e.eval(a, s)
		if i == len(x.Args)-1 && x.Ellipsis.IsValid() {
			switch v := v.(type) {
			case list:
				all = append(all, v...)
				continue
			case zero:
				continue
			}
		}
		all = append(all, v)
	}
	return all
}

// global returns the value of a constant or a variable of a package.
func (e *evaluator) global(f *folder, name string) value {
	f.readAll(e.Project)
	d, ok := f.values[name]
	if !ok {
		return nil
	}
	v, isKnown := f.known[name]
	if !isKnown {
		f.known[name] = nil // no value of Go needs itself
		own := &evaluator{Project: e.Project, left: maxSteps}
		v = own.eval(d.Expr, &scope{file: d.file, vars: map[string]value{}})
		f.known[name] = v
	}
	return v
}

func (e *evaluator) eval(x ast.Expr, s *scope) value {
	if e.isDone(s) {
		return nil
	}
	switch x := x.(type) {
	case *ast.BasicLit:
		return literal(x, s)
	case *ast.ParenExpr:
		return e.eval(x.X, s)
	case *ast.StarExpr:
		return e.eval(x.X, s)
	case *ast.UnaryExpr:
		v := e.eval(x.X, s)
		if x.Op == token.AND {
			return v
		}
		if is, ok := isTrue(v); ok && x.Op == token.NOT {
			return !is
		}
	case *ast.Ident:
		switch x.Name {
		case "true", "false":
			return x.Name == "true"
		case "nil":
			return zero{}
		}
		v, ok := s.get(x.Name)
		if !ok {
			v = e.global(s.file.folder, x.Name)
		}
		return s.marked(v, x.Name)
	case *ast.SelectorExpr:
		if name, ok := x.X.(*ast.Ident); ok && !s.has(name.Name) {
			if f := e.imported(s.file, name.Name); f != nil {
				return s.marked(e.global(f, x.Sel.Name), nameOf(x))
			}
		}
		switch on := e.eval(x.X, s).(type) {
		case zero:
			return on
		case *object:
			return s.marked(on.field(x.Sel.Name), nameOf(x))
		}
	case *ast.IndexExpr:
		key := e.eval(x.Index, s)
		switch on := e.eval(x.X, s).(type) {
		case zero:
			return on
		case list:
			if i, ok := key.(int); ok && i >= 0 && i < len(on) {
				return on[i]
			}
		case *object:
			if name, ok := textOf(key); ok && s.isFixed(x) {
				return on.field(name)
			} else if ok {
				return chosen(on.field(name), on.isInAll)
			}
			if on.isMap && on.isWhole && len(on.keys) <= maxBranches {
				return oneOf(append(on.values(), zero{})...)
			}
		}
	case *ast.CompositeLit:
		return e.composite(x, s)
	case *ast.BinaryExpr:
		return binary(x.Op, e.eval(x.X, s), e.eval(x.Y, s))
	case *ast.CallExpr:
		return e.call(x, s)
	case *ast.FuncLit:
		if e.made != nil {
			e.literal(x, s)
		}
	}
	return nil
}

func literal(x *ast.BasicLit, s *scope) value {
	switch x.Kind {
	case token.INT:
		if n, err := strconv.Atoi(x.Value); err == nil {
			return n
		}
	case token.STRING:
		if t, err := strconv.Unquote(x.Value); err == nil {
			// The first byte of the expression is at 1 for the parser, so this is behind the quote
			return s.marked(text{{s: t, file: s.file, at: s.base + int(x.ValuePos), isPlain: t == x.Value[1:len(x.Value)-1]}}, "")
		}
	}
	return nil
}

// composite returns the value of Props{Class: "w-64"}, []string{"w-64"} or map[string]bool{"w-64": isOpen}.
func (e *evaluator) composite(x *ast.CompositeLit, s *scope) value {
	o := newObject()
	o.folder = s.file.folder
	kind := structType
	switch t := x.Type.(type) {
	case *ast.ArrayType:
		kind = listType
	case *ast.MapType:
		kind = mapType
	case *ast.Ident:
		o.kind = t.Name
	case *ast.SelectorExpr:
		o.kind = t.Sel.Name
		o.folder = nil
		if name, ok := t.X.(*ast.Ident); ok && name.Name == "templ" {
			if kind = listType; o.kind == "Attributes" {
				kind = mapType
			}
		} else if ok {
			o.folder = e.imported(s.file, name.Name)
		}
	case nil: // in a list, where the type is that of all
		if len(x.Elts) > 0 && !isPair(x.Elts[0]) {
			if e.made != nil {
				for _, one := range x.Elts {
					e.eval(one, s)
				}
			}
			return nil
		}
	}
	if o.kind != "" && o.folder != nil {
		o.folder.readAll(e.Project)
		if k := o.folder.kinds[o.kind]; k == mapType || k == listType {
			kind = k
		}
	}
	o.isMap = kind == mapType
	all := list{}
	for _, one := range x.Elts {
		p, isPair := one.(*ast.KeyValueExpr)
		switch {
		case kind == listType && isPair:
			all = append(all, e.eval(p.Value, s))
		case kind == listType:
			all = append(all, e.eval(one, s))
		case !isPair:
			return nil // the fields have no names here
		case o.isMap:
			if key := asText(e.eval(p.Key, s)); key.isSure() {
				o.set(key, e.eval(p.Value, s))
			} else {
				o.isWhole = false
			}
		default:
			if name, ok := p.Key.(*ast.Ident); ok {
				o.set(text{{s: name.Name}}, e.eval(p.Value, s))
			}
		}
	}
	if kind == listType {
		return all
	}
	return o
}

func isPair(x ast.Expr) bool { _, ok := x.(*ast.KeyValueExpr); return ok }

// isTrue returns the bool that a value is, if that is known.
func isTrue(v value) (is, ok bool) {
	if v == (zero{}) {
		return false, true
	}
	is, ok = v.(bool)
	return is, ok
}

// isEmpty reports whether a value is the one that its type starts with.
func isEmpty(v value) (is, ok bool) {
	switch v := v.(type) {
	case zero:
		return true, true
	case bool:
		return !v, true
	case int:
		return v == 0, true
	case list:
		return len(v) == 0, true
	case text:
		return v.isEmpty()
	case *object, *call:
		return false, true
	}
	return false, false
}

func isSame(a, b value) (is, ok bool) {
	switch {
	case a == nil || b == nil:
		return false, false
	case b == (zero{}):
		return isEmpty(a)
	case a == (zero{}):
		return isEmpty(b)
	}
	if a, ok := textOf(a); ok {
		b, ok := textOf(b)
		return a == b, ok
	}
	x, ok1 := a.(bool)
	y, ok2 := b.(bool)
	return x == y, ok1 && ok2
}

func binary(op token.Token, a, b value) value {
	switch op {
	case token.LAND, token.LOR:
		x, ok1 := isTrue(a)
		y, ok2 := isTrue(b)
		decides := op == token.LOR // whatever the other one is
		switch {
		case ok1 && x == decides || ok2 && y == decides:
			return decides
		case ok1 && ok2:
			return !decides
		}
		return nil
	case token.EQL, token.NEQ:
		if is, ok := isSame(a, b); ok {
			return is == (op == token.EQL)
		}
		return nil
	}
	n, ok1 := a.(int)
	m, ok2 := b.(int)
	switch {
	case ok1 && ok2:
		switch op {
		case token.ADD:
			return n + m
		case token.SUB:
			return n - m
		case token.MUL:
			return n * m
		case token.GTR:
			return n > m
		case token.GEQ:
			return n >= m
		case token.LSS:
			return n < m
		case token.LEQ:
			return n <= m
		}
	case op == token.ADD && !ok1 && !ok2 && (a != nil || b != nil):
		return append(slices.Clone(asText(a)), asText(b)...)
	}
	return nil
}
