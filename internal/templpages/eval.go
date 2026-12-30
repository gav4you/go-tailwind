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

// list has andMore in it if there may be others in it too. What comes behind that may not be
// there.
type list struct {
	all     []value
	marks   []*value // as those of an object. All lists that can share their memory have the same
	isFull  bool     // there is no room behind it, so append makes a new one of it
	isArray bool
}

type andMore struct{}

// spread is a list that a function gets as names...
type spread struct{ list }

func newList(all ...value) list {
	mark := new(value)
	*mark = len(all) // see reach
	return list{all: all, marks: []*value{mark}}
}

// isSure reports whether it is known how many there are in a list.
func (l list) isSure() bool { return l.known() == len(l.all) }

// known returns up to where it is known at which place each one is.
func (l list) known() int {
	if n := slices.IndexFunc(l.all, func(v value) bool { return !isThere(v) }); n >= 0 {
		return n
	}
	return len(l.all)
}

// isThere reports whether what is in a list is there for sure.
func isThere(v value) bool { t, ok := v.(text); return v != andMore{} && !(ok && t.mayLack()) }

// is reports whether two are the same list, and not only lists with the same in them.
func (l list) is(o list) bool {
	return len(l.all) == len(o.all) && len(l.marks) > 0 && slices.Equal(l.marks, o.marks) && (len(l.all) == 0 || &l.all[0] == &o.all[0])
}

// object is a struct or a map.
type object struct {
	fields   map[string]value
	keys     []text // in order
	isWhole  bool   // the others are empty
	isMap    bool
	isShared bool            // it is behind a pointer
	mayBeNil bool            // or there is nothing
	marks    []*value        // of all those that it can be, for what can have several names
	hasMarks bool            // a struct in it has some, or open fields
	open     map[string]bool // the fields that something else can change at any time
	lacks    map[string]bool // the keys of a map that may not be there
	kind     string          // the name of the type
	folder   *folder
}

func (o *object) set(key text, v value) {
	name := key.String()
	if _, ok := o.fields[name]; !ok {
		o.keys = append(o.keys, key)
	}
	if o.open[name] {
		v = nil
	}
	o.fields[name] = v
	delete(o.lacks, name)
}

// mayLack reports whether a key of a map may not be there.
func (o *object) mayLack(name string) bool {
	_, has := o.fields[name]
	return !has || o.lacks[name]
}

func (o *object) lack(name string) {
	if o.lacks == nil {
		o.lacks = map[string]bool{}
	}
	o.lacks[name] = true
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

func hasWord(text, word string) bool {
	for one := range strings.FieldsSeq(text) {
		if one == word {
			return true
		}
	}
	return false
}

func newObject() *object { return &object{fields: map[string]value{}, isWhole: true} }

// opened notes that something else can change these fields at any time from now on.
func (o *object) opened(fields map[string]bool) {
	if len(fields) == 0 {
		return
	}
	o.open = maps.Clone(o.open)
	if o.open == nil {
		o.open = map[string]bool{}
	}
	for name := range fields {
		o.open[name] = true
		o.set(text{{s: name}}, nil)
	}
}

// clone returns an object that can be changed. All others stay as they are.
func (o *object) clone() *object {
	c := *o
	c.fields, c.keys, c.lacks = maps.Clone(o.fields), slices.Clip(o.keys), maps.Clone(o.lacks)
	return &c
}

// call is a component with what it gets.
type call struct {
	view     *view
	scope    *scope
	children value // that Go code gives it, or nil
}

// clone returns a component that can get something else. All others stay as they are.
func (c *call) clone() *call {
	n, s := *c, *c.scope
	s.vars = maps.Clone(s.vars)
	n.scope = &s
	return &n
}

// either is a component that is one of these. nil stands for one that isn't known.
type either []value

func isView(v value) bool {
	switch v.(type) {
	case *call, either:
		return true
	}
	return false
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

// mayLack reports whether a text in a list is there under a condition.
func (t text) mayLack() bool {
	return len(t) == 1 && slices.ContainsFunc(t[0].oneOf, func(one text) bool { return len(one) == 0 })
}

func (t text) String() string {
	if len(t) == 1 {
		return t[0].s
	}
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
	children *children // what { children... } stands for, or nil
	of       *frame
	depth    int             // of the calls
	base     int             // where the expression starts in the file
	isMaybe  bool            // it is for code that runs under a condition
	isApart  bool            // what is loose in it isn't loose further out
	isSame   bool            // it is for the rest of the same block of code
	choice   choice          // for code that runs because of a condition that holds, or nil
	isWhole  bool            // the conditions further out don't matter here
	keeps    string          // the variable that is about to change, which has what it has in any case
	loose    map[string]bool // the variables that something can change at any time
}

// children is what a component has in the brackets behind its call.
type children struct {
	at     uint64 // tells them from others
	write  func()
	forget func() // what its code changes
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
	return &scope{file: s.file, up: s, children: s.children, of: s.of, depth: s.depth, base: s.base}
}

// let makes a variable.
func (s *scope) let(name string, v value) {
	if s.vars == nil {
		s.vars = map[string]value{}
	}
	s.vars[name] = v
}

// at returns the scope for an expression at a place in the file.
func (s *scope) at(base int) *scope {
	if s.vars == nil {
		s.vars = map[string]value{} // the same one for both
	}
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

// hasHere reports whether a variable is one of the same block, which := gives another value.
func (s *scope) hasHere(name string) bool {
	_, ok := s.vars[name]
	return ok || s.isSame && s.up.hasHere(name)
}

// now returns what a variable has, or nil.
func (s *scope) now(name string) value { v, _ := s.get(name); return v }

// set changes a variable. In code under a condition, only what follows there has the new
// value, until join is called.
func (s *scope) set(name string, v value) {
	if s.isLoose(name) {
		v = nil
	}
	for one := s; one != nil; one = one.up {
		if _, ok := one.vars[name]; ok || one.isMaybe && one.up.has(name) {
			one.let(name, v)
			return
		}
	}
	s.let(name, v)
}

// join sets the variables that these branches change to what they are after one of them.
// isAll is false if none of them may run.
func (e *evaluator) join(s *scope, branches []*scope, isAll bool) {
	names := map[string]bool{}
	for _, b := range branches {
		for name := range b.vars {
			names[name] = names[name] || s.has(name)
		}
	}
	var marks []*value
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
		v := oneOf(all...)
		s.set(name, v)
		marks = append(marks, lostIn(v, all)...)
	}
	e.gone(marks, s)
}

// oneOf returns what is known of a value that is one of these, which has a name from now on.
func (e *evaluator) oneOf(s *scope, all ...value) value {
	v := oneOf(all...)
	e.gone(lostIn(v, all), s)
	return v
}

// lostIn returns the marks of what one of the values is, or has in it, if that can't be seen
// from what is known of them together.
func lostIn(v value, all []value) (marks []*value) {
	for _, one := range all {
		marks = reached(one, true, marks)
	}
	if marks == nil {
		return nil
	}
	has := reached(v, true, nil)
	return slices.DeleteFunc(marks, func(m *value) bool { return slices.Contains(has, m) })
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
	case slices.ContainsFunc(all, isView):
		return oneView(all)
	case !slices.ContainsFunc(all, func(v value) bool { _, isList := v.(list); return !isList && v != (zero{}) }):
		return oneList(all)
	case !slices.ContainsFunc(all, func(v value) bool { _, isObject := v.(*object); return !isObject && v != (zero{}) }):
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
		all := []text{asText(v)}
		if all[0].mayLack() {
			all = all[0][0].oneOf
		} else if len(all[0]) == 0 {
			all[0] = text{{}} // there is a text, with nothing in it
		}
		for _, t := range all {
			if !slices.ContainsFunc(texts, t.isSame) {
				texts = append(texts, t)
			}
		}
	}
	switch {
	case !isText || len(texts) > maxBranches:
		return nil
	case len(texts) == 1:
		return texts[0]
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
	case nil, zero, bool, int, andMore:
		return a == b
	case text:
		b, ok := b.(text)
		return ok && a.isSame(b)
	case *object, *call:
		return a == b
	case list:
		b, ok := b.(list)
		return ok && a.is(b)
	}
	return false
}

// oneList returns what is known of a list that is one of these.
func oneList(all []value) value {
	out := list{isFull: true}
	var rest []value
	isWhole := true
	start := 0 // up to here it is known at which place each one is
	lists := make([]list, len(all))
	for i, v := range all {
		if l, ok := v.(list); ok {
			lists[i], out.isFull = l, out.isFull && l.isFull
			start = max(start, len(l.all))
		}
		for _, m := range lists[i].marks {
			if !slices.Contains(out.marks, m) {
				out.marks = append(out.marks, m)
			}
		}
	}
	for _, l := range lists {
		if n := slices.Index(l.all, value(andMore{})); n >= 0 {
			start, isWhole = min(start, n), false
		}
	}
	for i := range start {
		var values []value
		for _, l := range lists {
			if i < len(l.all) {
				values = append(values, l.all[i])
			}
		}
		v := oneOf(values...)
		if t, ok := v.(text); ok && len(values) < len(all) {
			v = maybe(t)
		} else if len(values) < len(all) {
			isWhole, rest = false, append(rest, v)
			continue
		}
		out.all = append(out.all, v)
	}
	for _, l := range lists {
		for _, v := range l.all[min(start, len(l.all)):] {
			if v != (andMore{}) && !slices.ContainsFunc(rest, func(o value) bool { return isEqual(o, v) }) {
				rest = append(rest, v)
			}
		}
	}
	if !isWhole {
		out.all = append(out.all, andMore{})
		for _, v := range rest {
			if t, ok := v.(text); ok {
				v = maybe(t)
			}
			out.all = append(out.all, v)
		}
	}
	out.reach(len(out.all))
	return out
}

// oneView returns which components a value can be.
func oneView(all []value) value {
	var out either
	hasOther := false
	add := func(v value) {
		c, ok := v.(*call)
		if !ok {
			hasOther = hasOther || v != zero{} // which nothing can write
			return
		}
		name := key(c, 0)
		for i, o := range out {
			if o := o.(*call); key(o, 0) == name {
				out[i] = oneCall([]*call{o, c})
				return
			}
		}
		if len(out) < maxBranches {
			out = append(out, c)
		} else {
			hasOther = true
		}
	}
	for _, v := range all {
		if v, ok := v.(either); ok {
			for _, one := range v {
				add(one)
			}
			continue
		}
		add(v)
	}
	switch {
	case hasOther:
		return append(out, nil)
	case len(out) == 1:
		return out[0]
	}
	return out
}

// oneCall returns what is known of a component that gets one of several things.
func oneCall(all []*call) *call {
	if len(all) == 1 {
		return all[0]
	}
	c, s := *all[0], *all[0].scope
	s.vars = nil
	of := func(get func(*call) value) value {
		var values []value
		for _, one := range all {
			if v := get(one); !slices.ContainsFunc(values, func(o value) bool { return isEqual(o, v) }) {
				values = append(values, v)
			}
		}
		return oneOf(values...)
	}
	for name := range all[0].scope.vars {
		s.let(name, of(func(one *call) value { return one.scope.vars[name] }))
	}
	c.scope, c.children = &s, of(func(one *call) value { return one.children })
	return &c
}

func oneObject(all []value) value {
	i := slices.IndexFunc(all, func(v value) bool { return v != (zero{}) })
	out := all[i].(*object).clone()
	all = slices.Clone(all)
	for i, v := range all {
		if v == (zero{}) {
			none := newObject()
			none.kind, none.isMap, none.mayBeNil = out.kind, out.isMap, true
			all[i] = none
		}
	}
	for _, v := range all {
		o := v.(*object)
		if o.kind != out.kind || o.isMap != out.isMap {
			return nil
		}
		out.isWhole, out.isShared, out.mayBeNil = out.isWhole && o.isWhole, out.isShared || o.isShared, out.mayBeNil || o.mayBeNil
		out.hasMarks = out.hasMarks || o.hasMarks
		out.opened(o.open)
		for _, m := range o.marks {
			if !slices.Contains(out.marks, m) {
				out.marks = append(slices.Clip(out.marks), m)
			}
		}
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
			o := v.(*object)
			if out.isMap && o.mayLack(name) {
				out.lack(name)
			}
			values = append(values, o.field(name))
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
	left     int
	made     *made    // for Go code that makes pages, or nil
	before   int      // how many of them there were
	touched  []*value // the marks of what has changed
	jumps    int      // how often it wasn't known whether a loop goes on
	rounds   int      // how often a function has called itself too often
	mayNot   bool     // whether what change is called for may not happen at all
	opens    bool     // whether something else can change the field at any time from now on
	lost     []*value // the marks of what has a name of which nothing is known
	insides  []*value // the marks of what is in something else, and has a pointer to it
	isInside bool     // whether it goes through a function that another one calls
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

// expr parses the expression in a file of templ.
func (p *Project) expr(c code) ast.Expr {
	x, ok := p.parsed[c]
	if !ok {
		x, _ = parser.ParseExpr(c.text)
		p.parsed[c] = x
	}
	return x
}

// exprs parses several, as in class={ "p-4", class }. They are what a call gets, or it is nil.
func (p *Project) exprs(c code) *ast.CallExpr {
	c.text = "f(" + c.text
	x, ok := p.parsed[c]
	if !ok {
		if x, _ = parser.ParseExpr(c.text + ")"); x == nil {
			x, _ = parser.ParseExpr(c.text + ",\n)") // Go wants a comma at the end of a line
		}
		p.parsed[c] = x
	}
	f, _ := x.(*ast.CallExpr)
	return f
}

// code works out the expression in a file of templ.
func (e *evaluator) code(c code, s *scope) value { return e.read(e.expr(c), s.at(c.at)) }

// args works out several.
func (e *evaluator) args(c code, s *scope) []value {
	f := e.exprs(c)
	if f == nil {
		return []value{nil}
	}
	return e.values(f, s.at(c.at-len("f(")))
}

func (e *evaluator) values(x *ast.CallExpr, s *scope) (all []value) {
	lost := len(e.lost)
	for i, a := range x.Args {
		v := e.read(a, s)
		if i == len(x.Args)-1 && x.Ellipsis.IsValid() {
			switch v := v.(type) {
			case list:
				all = append(all, spread{v})
				continue
			case zero:
				continue
			case nil:
				all = append(all, andMore{})
				continue
			}
		}
		all = append(all, v)
	}
	if lost < len(e.lost) {
		for i, v := range all {
			all[i] = e.still(v, lost, s)
		}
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
		v = own.eval(d.Expr, &scope{file: d.file})
		if v != nil && !f.fixed[name] {
			for way := range e.Project.setBy(f, name) {
				if e.isChanged(v, way) {
					return nil
				}
			}
		}
		f.known[name] = v
	}
	return v
}

// eval returns the value of an expression that something has from now on.
func (e *evaluator) eval(x ast.Expr, s *scope) value {
	v := e.read(x, s)
	if v == nil {
		e.leak(x, s)
	}
	return v
}

// read returns the value of an expression that is only looked at.
func (e *evaluator) read(x ast.Expr, s *scope) value { return own(e.look(x, s)) }

// look returns it with the marks that it has in its place.
func (e *evaluator) look(x ast.Expr, s *scope) value {
	if e.isDone(s) {
		return nil
	}
	switch x := x.(type) {
	case *ast.CallExpr, *ast.FuncLit:
		if v, ok := e.result(x.(ast.Expr), s); ok {
			return v
		}
	case *ast.BinaryExpr, *ast.IndexExpr, *ast.SliceExpr, *ast.CompositeLit:
		if v, ok := e.result(x.(ast.Expr), s); ok {
			return v
		}
		if x := x.(ast.Expr); !isPath(x) {
			s = e.inOrder(x, s, false, x)
		}
	}
	switch x := x.(type) {
	case *ast.BasicLit:
		return literal(x, s)
	case *ast.ParenExpr:
		return e.look(x.X, s)
	case *ast.StarExpr:
		return pointedTo(e.look(x.X, s))
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return e.pointer(x.X, s)
		}
		v := e.read(x.X, s)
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
		switch on := e.look(x.X, s).(type) {
		case zero:
			return on
		case *object:
			if on.folder != nil && on.kind != "" && on.fields[x.Sel.Name] == nil {
				if _, fn := e.method(on, x, s); fn != nil { // set := p.set
					e.lose(x.X, s)
					return nil
				}
			}
			return s.marked(e.field(on, x.Sel.Name), nameOf(x))
		}
	case *ast.TypeAssertExpr:
		return e.look(x.X, s)
	case *ast.IndexExpr:
		key := e.read(x.Index, s)
		switch on := e.look(x.X, s).(type) {
		case zero:
			return on
		case list:
			if i, ok := key.(int); ok && i >= 0 && i < on.known() {
				return on.all[i]
			}
		case *object:
			if name, ok := textOf(key); ok && s.isFixed(x) {
				return on.field(name)
			} else if ok {
				return chosen(on.field(name), on.isInAll)
			}
			if on.isMap && on.isWhole && len(on.keys) <= maxBranches {
				return e.oneOf(s, append(on.values(), zero{})...)
			}
		}
	case *ast.SliceExpr:
		switch on := e.look(x.X, s).(type) {
		case zero:
			return on
		case list:
			from := value(0)
			if x.Low != nil {
				from = e.read(x.Low, s)
			}
			return on.part(from, e.read(x.High, s), x.High == nil)
		}
	case *ast.CompositeLit:
		lost := len(e.lost)
		return e.still(e.composite(x, declared{x.Type, s.file}, s), lost, s)
	case *ast.BinaryExpr:
		if x.Op == token.LAND || x.Op == token.LOR {
			return e.logical(x, s)
		}
		a, b := e.read(x.X, s), e.read(x.Y, s)
		if nameOf(x.X) == "nil" && isBasicValue(b) || nameOf(x.Y) == "nil" && isBasicValue(a) {
			return x.Op == token.NEQ // it is in an any, where not even "" is nil
		}
		return binary(x.Op, a, b)
	case *ast.CallExpr:
		return e.call(x, s)
	case *ast.FuncLit:
		e.literal(x, s)
	}
	return nil
}

func isBasicValue(v value) bool {
	switch v.(type) {
	case text, int, bool:
		return true
	}
	return false
}

// into returns what something of a type has from a value. An any with a pointer in it that is
// nil isn't nil itself, so nothing is known of that.
func (e *evaluator) into(v value, t ast.Expr, f *file) value {
	if v == (zero{}) && e.isAny(t, f, 0) {
		return nil
	}
	return v
}

// intoField does that for a field of a struct.
func (e *evaluator) intoField(v value, o *object, name string) value {
	if o.folder == nil {
		if v == (zero{}) { // the type of the field isn't known
			return nil
		}
		return v
	}
	t := o.folder.fields[o.kind+"."+name]
	return e.into(v, t.Expr, t.file)
}

// isAny reports whether something of a type can have different types in it.
func (e *evaluator) isAny(t ast.Expr, f *file, depth int) bool {
	var in declared
	switch t := t.(type) {
	case *ast.InterfaceType:
		return true
	case *ast.Ident:
		f.folder.readAll(e.Project)
		if in = f.folder.types[t.Name]; in.Expr == nil {
			return t.Name == "any"
		}
	case *ast.SelectorExpr:
		if to := e.imported(f, nameOf(t.X)); to != nil {
			to.readAll(e.Project)
			in = to.types[t.Sel.Name]
		}
	}
	return in.Expr != nil && depth < maxNested && e.isAny(in.Expr, in.file, depth+1)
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

// typed returns an object of a type with nothing in it, and which kind of type that is. That
// is 0 if it isn't known.
func (e *evaluator) typed(t ast.Expr, f *file) (o *object, kind typeKind) {
	o = newObject()
	switch t := generic(t).(type) {
	case *ast.ArrayType:
		return o, listType
	case *ast.MapType:
		return o, mapType
	case *ast.StructType:
		if slices.ContainsFunc(t.Fields.List, func(one *ast.Field) bool { return one.Names == nil }) {
			return o, 0 // the fields of the struct in it have two names, which only a type with a name tells
		}
		return o, structType
	case *ast.Ident:
		o.kind, o.folder = t.Name, f.folder
	case *ast.SelectorExpr:
		o.kind = t.Sel.Name
		name := nameOf(t.X)
		if name == "templ" {
			if o.kind == "Attributes" {
				return o, mapType
			}
			return o, listType
		}
		o.folder = e.imported(f, name)
	}
	if o.folder != nil {
		o.folder.readAll(e.Project)
		kind = o.folder.kinds[o.kind]
	}
	return o, kind
}

// unknown returns what is known of something from its type alone, which are its methods and
// the types of its fields.
func (e *evaluator) unknown(t ast.Expr, f *file) value {
	star, isShared := t.(*ast.StarExpr)
	if isShared {
		t = star.X
	}
	o, kind := e.typed(t, f)
	if kind != structType || o.folder == nil {
		return nil
	}
	if o.isWhole = false; isShared {
		o.isShared, o.mayBeNil, o.marks = true, true, []*value{new(value), abroad}
	}
	return o
}

// structOf returns the struct that a type is, or nil if that isn't known.
func (e *evaluator) structOf(f *folder, kind string, depth int) (*ast.StructType, *file) {
	if f == nil || depth > maxNested {
		return nil, nil
	}
	f.readAll(e.Project)
	t := f.types[kind]
	if t.Expr == nil {
		return nil, nil
	}
	if s, ok := t.Expr.(*ast.StructType); ok {
		return s, t.file
	}
	o, _ := e.typed(t.Expr, t.file) // type Props = button.Props
	return e.structOf(o.folder, o.kind, depth+1)
}

// fieldsOf returns the names of the fields of a struct in order, or nil if they aren't known.
func (e *evaluator) fieldsOf(t ast.Expr, f *file) (names []string) {
	in, isHere := t.(*ast.StructType)
	if !isHere {
		o, _ := e.typed(t, f)
		in, f = e.structOf(o.folder, o.kind, 0)
	}
	if in == nil {
		return nil
	}
	for _, one := range in.Fields.List {
		for _, name := range one.Names {
			names = append(names, name.Name)
		}
		if one.Names == nil {
			o, _ := e.typed(plain(one.Type), f)
			names = append(names, o.kind)
		}
	}
	return names
}

// through returns the struct in a struct that has a field which it doesn't have itself, as
// Base in
//
//	type Button struct {
//		Base
//		Text string
//	}
//
// has the fields of Base. It returns "" if there is none. ok is false if it isn't known
// whether there is one.
func (e *evaluator) through(f *folder, kind, field string, depth int) (in string, has, ok bool) {
	t, from := e.structOf(f, kind, 0)
	if t == nil || depth > maxNested {
		return "", false, false
	}
	ok = true
	for _, one := range t.Fields.List {
		if slices.ContainsFunc(one.Names, func(n *ast.Ident) bool { return n.Name == field }) {
			return "", true, true
		}
		if one.Names != nil {
			continue
		}
		o, _ := e.typed(plain(one.Type), from)
		if o.kind == field {
			return "", true, true
		}
		if _, has, isKnown := e.through(o.folder, o.kind, field, depth+1); has && in == "" {
			in = o.kind
		} else {
			ok = ok && isKnown
		}
	}
	return in, in != "", ok || in != ""
}

// field returns a field, which can also be one of a struct in it.
func (e *evaluator) field(o *object, name string) value {
	if v := o.fields[name]; v != nil {
		return v
	}
	if _, ok := o.fields[name]; ok || !o.isWhole {
		if o.isMap || o.folder == nil {
			return nil
		}
		o.folder.readAll(e.Project)
		if t := o.folder.fields[o.kind+"."+name]; t.Expr != nil {
			return e.unknown(t.Expr, t.file)
		}
		if in, _, _ := e.through(o.folder, o.kind, name, 0); in != "" {
			if in, ok := e.field(o, in).(*object); ok {
				return e.field(in, name)
			}
		}
		return nil
	}
	if t, _ := e.structOf(o.folder, o.kind, 0); t == nil {
		return zero{}
	}
	in, _, ok := e.through(o.folder, o.kind, name, 0)
	switch {
	case !ok:
		return nil
	case in == "":
		if t := o.folder.fields[o.kind+"."+name]; e.isNumber(t.Expr, t.file) {
			return 0
		}
		return zero{}
	}
	switch v := e.field(o, in).(type) {
	case zero:
		return v
	case *object:
		return e.field(v, name)
	}
	return nil
}

// declared returns what a variable of a type has at first.
func (e *evaluator) declared(t ast.Expr, s *scope) value {
	if o, kind := e.typed(t, s.file); kind == structType {
		return o
	}
	if of := e.under(declared{t, s.file}); isFixed(of) {
		return e.filled(nil, of, s)
	}
	if e.isNumber(t, s.file) {
		return 0
	}
	return zero{}
}

// isFixed reports whether a type is an array, such as [2]string.
func isFixed(t declared) bool { a, ok := t.Expr.(*ast.ArrayType); return ok && a.Len != nil }

// filled returns an array, which has as many in it as its type says.
func (e *evaluator) filled(all []value, t declared, s *scope) value {
	if t.file != s.file {
		s = &scope{file: t.file}
	}
	of := t.Expr.(*ast.ArrayType)
	if _, ok := of.Len.(*ast.Ellipsis); !ok {
		n, ok := e.read(of.Len, s).(int)
		if !ok || n > maxBranches {
			return nil
		}
		for len(all) < n {
			all = append(all, e.declared(of.Elt, s))
		}
	}
	l := newList(all...)
	l.isArray = true
	return l
}

// behind returns a pointer to a value.
func behind(v value) value {
	o, ok := v.(*object)
	if !ok || o.isMap {
		return nil
	}
	c := *o
	c.isShared, c.marks = true, []*value{new(value)}
	return &c
}

// unread goes through a struct or a list of which nothing is known.
func (e *evaluator) unread(x *ast.CompositeLit, s *scope) value {
	for _, one := range x.Elts {
		if pair, ok := one.(*ast.KeyValueExpr); ok {
			one = pair.Value
		}
		e.gone(reached(e.eval(one, s), true, nil), s)
	}
	return nil
}

// composite returns the value of Props{Class: "w-64"}, []string{"w-64"} or map[string]bool{"w-64": isOpen}.
func (e *evaluator) composite(x *ast.CompositeLit, t declared, s *scope) value {
	o, kind := e.typed(t.Expr, t.file)
	switch of := e.under(t); kind {
	case listType:
		return e.listOf(x, of, s)
	case mapType:
		return e.mapOf(x, o, of, s)
	}
	var names []string // of the fields
	for i, one := range x.Elts {
		if pair, ok := one.(*ast.KeyValueExpr); ok {
			if name, ok := pair.Key.(*ast.Ident); ok {
				e.give(o, name.Name, e.eval(pair.Value, s), s)
			}
			continue
		}
		if names == nil && kind == structType {
			names = e.fieldsOf(t.Expr, t.file)
		}
		if len(names) != len(x.Elts) {
			return e.unread(x, s)
		}
		e.give(o, names[i], e.eval(one, s), s)
	}
	return o
}

// listOf returns the value of []string{"w-64"}, or [4]string{2: "w-64"}.
func (e *evaluator) listOf(x *ast.CompositeLit, t declared, s *scope) value {
	item := itemOf(t)
	var all []value
	at := 0
	for _, one := range x.Elts {
		if pair, ok := one.(*ast.KeyValueExpr); ok {
			n, ok := e.read(pair.Key, s).(int)
			if !ok || n > maxBranches {
				return e.unread(x, s)
			}
			one, at = pair.Value, n
		}
		for len(all) <= at {
			all = append(all, e.declared(item.Expr, &scope{file: item.file}))
		}
		all[at] = e.within(one, item, s)
		at++
	}
	if isFixed(t) {
		return e.filled(all, t, s)
	}
	l := newList(all...)
	l.isFull = true
	return l
}

const literalMap = "map" // the name of a map while it is made, which nothing in the code can have

// mapOf returns the value of map[string]bool{"w-64": isOpen}. Go sets one key after the
// other, so what is in the map already can change while the rest is worked out.
func (e *evaluator) mapOf(x *ast.CompositeLit, o *object, t declared, s *scope) value {
	o.isMap, o.marks = true, []*value{new(value)}
	isQuiet := e.isQuiet(x, s)
	if !isQuiet {
		s = s.inner()
		s.let(literalMap, o)
	}
	for _, one := range x.Elts {
		pair, ok := one.(*ast.KeyValueExpr)
		if !ok {
			return e.unread(x, s)
		}
		in := e.inOrder(pair, s, false, pair.Key, pair.Value)
		key, v := asText(e.asKey(pair.Key, in)), e.within(pair.Value, itemOf(t), in)
		if !isQuiet {
			if o, ok = s.now(literalMap).(*object); !ok {
				return e.unread(x, s)
			}
		}
		if key.isSure() {
			o.set(key, v)
		} else {
			o.isWhole = false
			e.gone(reached(v, true, nil), s)
		}
	}
	return o
}

// itemOf returns the type of what is in a list or a map, if it is known.
func itemOf(t declared) declared {
	switch of := t.Expr.(type) {
	case *ast.ArrayType:
		return declared{of.Elt, t.file}
	case *ast.MapType:
		return declared{of.Value, t.file}
	}
	return declared{}
}

// within returns the value of what is in the literal of a list or a map. There a literal can
// leave out its type.
func (e *evaluator) within(x ast.Expr, t declared, s *scope) value {
	lit, ok := x.(*ast.CompositeLit)
	if !ok || lit.Type != nil {
		return e.into(e.eval(x, s), t.Expr, t.file)
	}
	if to, ok := t.Expr.(*ast.StarExpr); ok {
		return behind(e.composite(lit, declared{to.X, t.file}, s))
	}
	return e.composite(lit, t, s)
}

// give sets a field of a new struct. Since Go 1.27, a literal can also name one of a struct in it.
func (e *evaluator) give(o *object, name string, v value, s *scope) {
	in, _, ok := e.through(o.folder, o.kind, name, 0)
	if in == "" {
		if t, _ := e.structOf(o.folder, o.kind, 0); t != nil && !ok {
			o.isWhole = false // it is of a struct in it that isn't known
		}
		o.set(text{{s: name}}, e.intoField(v, o, name))
		return
	}
	of, isIn := o.fields[in].(*object)
	if !isIn {
		t := o.folder.fields[o.kind+"."+in]
		of, _ = e.typed(t.Expr, t.file)
	}
	e.give(of, name, v, s)
	o.set(text{{s: in}}, of)
}

// asKey returns what a map gets as a key. A pointer that is one can come out of it anywhere.
func (e *evaluator) asKey(x ast.Expr, s *scope) value {
	v := e.eval(x, s)
	e.gone(reached(v, true, nil), s)
	return v
}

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
		n := slices.Index(v.all, value(andMore{}))
		if n < 0 {
			n = len(v.all)
		}
		return len(v.all) == 0, len(v.all) == 0 || slices.ContainsFunc(v.all[:n], isThere)
	case text:
		return v.isEmpty()
	case *object:
		return false, !v.mayBeNil
	case *call:
		return false, true
	}
	return false, false
}

// isSame reports whether two values are the same. ok is false if that isn't known.
func isSame(a, b value) (is, ok bool) {
	if a == (zero{}) {
		a, b = b, a
	}
	l, isList := a.(list)
	switch {
	case a == nil || b == nil || isList && len(l.all) == 0: // one with nothing in it isn't nil
		return false, false
	case b == (zero{}):
		return isEmpty(a)
	}
	if a, ok := textOf(a); ok {
		b, ok := textOf(b)
		return ok && a == b, ok
	}
	x, ok1 := a.(bool)
	y, ok2 := b.(bool)
	ok = ok1 && ok2
	return ok && x == y, ok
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
