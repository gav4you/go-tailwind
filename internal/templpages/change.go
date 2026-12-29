package templpages

import (
	"go/ast"
	"slices"
	"strconv"
	"strings"
)

// This file keeps track of what changes. Code can change something under another name than
// the one that is read later, as in
//
//	var user User
//	err := db.First(&user, id)
//
// and then nothing may be known of the user any more.

// abroad is a mark of all that comes from elsewhere, such as what a function gets, or what
// that has pointers to. Two of them can always be the same.
var abroad = new(value)

// isOne reports whether marks are those of one thing, not of one of several.
func isOne(marks []*value) bool {
	return (len(marks) == 1 || len(marks) == 2 && marks[1] == abroad) && marks[0] != abroad
}

// marksOf returns what tells a map, a list or what is behind a pointer from all others. If
// it can be one of several, each has a mark.
func marksOf(v value) []*value {
	switch v := v.(type) {
	case *object:
		return v.marks
	case list:
		return v.marks
	}
	return nil
}

// reached adds the marks of all that a value leads to. What a function gets as a copy, it
// is taken to leave alone, unless isAll is true.
func reached(v value, isAll bool, marks []*value) []*value {
	if all, ok := v.(spread); ok {
		v = all.list
	}
	own := marksOf(v)
	if own == nil && !isAll || len(own) > 0 && slices.Contains(marks, own[0]) {
		return marks
	}
	marks = append(marks, own...)
	switch v := v.(type) {
	case *object:
		for _, one := range v.fields {
			marks = reached(one, true, marks)
		}
	case list:
		for _, one := range v.all {
			marks = reached(one, true, marks)
		}
	}
	return marks
}

// marksIn returns the marks of a value and of the structs in it.
func marksIn(v value) []*value {
	marks := marksOf(v)
	if o, ok := v.(*object); ok && o.hasMarks {
		marks = slices.Clone(marks)
		for _, one := range o.fields {
			if structIn(one) != nil {
				marks = append(marks, marksIn(one)...)
			}
		}
	}
	return marks
}

// structIn returns the struct that a value is, if there is a pointer to it, or into it.
func structIn(v value) *object {
	if o, ok := v.(*object); ok && !o.isShared && !o.isMap && (o.marks != nil || o.hasMarks) {
		return o
	}
	return nil
}

// own returns a value for another variable. A struct or an array is one of its own there.
func own(v value) value {
	if o := structIn(v); o != nil {
		c := *o
		if c.marks = nil; c.hasMarks {
			c = *c.clone()
			c.hasMarks = false
			for name, one := range c.fields {
				c.fields[name] = own(one)
			}
		}
		return &c
	}
	switch v := v.(type) {
	case list:
		if v.isArray {
			c := newList(slices.Clone(v.all)...)
			for i, one := range c.all {
				c.all[i] = own(one)
			}
			c.isArray = true
			return c
		}
	}
	return v
}

// maybeOwn is like own if it isn't known whether a struct is one of its own.
func maybeOwn(v value) value {
	o := structIn(v)
	if o == nil {
		return v
	}
	c := o.clone()
	if isOne(c.marks) {
		c.marks = append(slices.Clip(c.marks), new(value))
	}
	for name, one := range c.fields {
		c.fields[name] = maybeOwn(one)
	}
	return c
}

// plain returns an expression without the brackets and stars around it.
func plain(x ast.Expr) ast.Expr {
	for {
		switch in := x.(type) {
		case *ast.ParenExpr:
			x = in.X
		case *ast.StarExpr:
			x = in.X
		default:
			return x
		}
	}
}

// pointer returns &x.
func (e *evaluator) pointer(x ast.Expr, s *scope) value {
	o, ok := e.look(plain(x), s).(*object)
	if !ok || o.isShared || o.isMap { // it is of a text, for example
		e.loosen(x, s)
		return nil
	}
	c := *o
	if c.marks == nil {
		c.marks = []*value{new(value)}
		if e.isAbroad(x, s) {
			c.marks = append(c.marks, abroad)
		}
		in := c
		switch x := plain(x).(type) {
		case *ast.Ident:
			if s.has(x.Name) {
				s.set(x.Name, &in)
			}
		case *ast.SelectorExpr:
			e.change(x.X, text{{s: x.Sel.Name}}, false, &in, s)
		case *ast.IndexExpr:
			e.change(x.X, asText(e.read(x.Index, s)), true, &in, s)
		}
	}
	c.isShared = true
	return &c
}

// isAbroad reports whether x is in something that comes from elsewhere.
func (e *evaluator) isAbroad(x ast.Expr, s *scope) bool {
	x = plain(x)
	in := holder(x)
	return in != x && (slices.Contains(marksOf(e.look(in, s)), abroad) || e.isAbroad(in, s))
}

// lose notes that something can change x at any time from now on, whatever name it has.
func (e *evaluator) lose(x ast.Expr, s *scope) {
	x = plain(x)
	if marks := marksIn(e.look(x, s)); marks != nil {
		e.gone(marks, s)
		return
	}
	switch x := x.(type) {
	case *ast.Ident:
		e.loosen(x, s)
	case *ast.SelectorExpr:
		e.lose(x.X, s)
	case *ast.IndexExpr:
		e.lose(x.X, s)
	}
}

// loosen notes that something can give a variable another value at any time from now on.
func (e *evaluator) loosen(x ast.Expr, s *scope) {
	name, ok := plain(x).(*ast.Ident)
	if !ok {
		e.spoil(x, s)
		return
	}
	if was, _ := s.get(name.Name); structIn(was) != nil {
		e.gone(marksIn(was), s) // for those that have a pointer to it
	}
	s.loosen(name.Name)
}

func (s *scope) loosen(name string) {
	for ; s != nil; s = s.up {
		if _, ok := s.vars[name]; !ok {
			continue
		}
		if s.vars[name] = nil; !s.isMaybe {
			if s.loose == nil {
				s.loose = map[string]bool{}
			}
			s.loose[name] = true
			return
		}
	}
}

func isArray(v value) bool { l, ok := v.(list); return ok && l.isArray }

func (s *scope) isLoose(name string) bool {
	for ; s != nil; s = s.up {
		if _, ok := s.vars[name]; ok && !s.isMaybe {
			return s.loose[name]
		}
	}
	return false
}

// spoil notes that something has changed, but not to what.
func (e *evaluator) spoil(x ast.Expr, s *scope) {
	x = plain(x)
	if marks := marksIn(e.look(x, s)); marks != nil {
		e.changed(marks, nil, s)
		return
	}
	switch x := x.(type) {
	case *ast.Ident:
		if s.has(x.Name) {
			s.set(x.Name, nil)
		}
	case *ast.IndexExpr:
		if _, ok := e.look(x.X, s).(list); ok {
			e.change(x.X, asText(e.read(x.Index, s)), true, nil, s)
			return
		}
		e.spoil(x.X, s)
	case *ast.SelectorExpr:
		e.fill(x, s)
	}
}

// fill notes that something in another one may get another value, but not which one.
func (e *evaluator) fill(x ast.Expr, s *scope) {
	was := e.mayNot
	e.mayNot = true
	switch x := x.(type) {
	case *ast.SelectorExpr:
		e.change(x.X, text{{s: x.Sel.Name}}, false, nil, s)
	case *ast.IndexExpr:
		e.change(x.X, asText(e.read(x.Index, s)), true, nil, s)
	default:
		e.spoil(x, s)
	}
	e.mayNot = was
}

// used notes that a method runs on x of which nothing is known.
func (e *evaluator) used(x ast.Expr, recv value, s *scope) {
	e.changed(reached(recv, true, nil), nil, s)
	e.spoil(x, s)
}

// put gives a variable another value.
func (e *evaluator) put(name string, v value, s *scope) {
	was, _ := s.get(name)
	s.set(name, e.over(was, v, s))
}

// over returns what a value is in the place of another one. If there are pointers to that,
// they lead to this one from now on.
func (e *evaluator) over(was, now value, s *scope) value {
	old := structIn(was)
	if old == nil {
		return now
	}
	c := &object{fields: map[string]value{}, kind: old.kind, folder: old.folder, isWhole: now == zero{}}
	if o, ok := now.(*object); ok && !o.isShared && !o.isMap {
		c = o.clone()
	}
	for _, key := range old.keys {
		if in := old.fields[key.String()]; structIn(in) != nil {
			c.set(key, e.over(in, c.field(key.String()), s))
			c.hasMarks = true
		}
	}
	if c.marks = old.marks; c.marks != nil {
		e.changed(c.marks, c, s)
	}
	return c
}

// change sets a field of an object, or what a map has for a key.
func (e *evaluator) change(on ast.Expr, key text, isMap bool, v value, s *scope) {
	on = plain(on)
	was := e.look(on, s)
	var now value
	o, ok := was.(*object)
	if was == (zero{}) {
		o, ok = newObject(), true
		o.isMap, o.mayBeNil = isMap, true
	}
	if ok && !isMap {
		in, _, isKnown := e.through(o.folder, o.kind, key.String(), 0)
		if in != "" {
			e.change(&ast.SelectorExpr{X: on, Sel: ast.NewIdent(in)}, key, false, v, s)
			return
		}
		if t, _ := e.structOf(o.folder, o.kind, 0); !isKnown && t != nil {
			ok = false
		}
	}
	marks := marksOf(was)
	if slices.Contains(marks, abroad) { // it can have other names there
		all := reached(v, true, nil)
		if structIn(v) != nil {
			all = all[len(marksOf(v)):]
		}
		defer e.gone(all, s)
	} else if _, isList := was.(list); !isList && (!ok || !key.isSure()) { // it isn't known where v is then
		defer e.gone(reached(v, true, nil), s)
	}
	if all := reached(v, true, nil); slices.ContainsFunc(all, func(m *value) bool { return m != abroad && slices.Contains(marks, m) }) {
		e.gone(all, s) // it has itself in it now, so there is no end to the names for it
		return
	}
	if l, ok := was.(list); ok {
		e.changeItem(l, key, v, s)
		return
	}
	if ok {
		o = o.clone()
		o.mayBeNil = o.mayBeNil && e.mayNot // Go would have stopped
		if key.isSure() {
			v = e.over(o.fields[key.String()], v, s)
			o.set(key, v)
			o.hasMarks = o.hasMarks || structIn(v) != nil
		} else {
			o.isWhole = false
			for name, one := range o.fields {
				o.fields[name] = e.oneOf(s, one, v)
			}
		}
		if slices.Contains(marks, abroad) && slices.Contains(e.lost, abroad) {
			o = o.emptied()
		}
		now = o
	} else {
		marks = marksIn(was)
	}
	e.changed(marks, now, s)
	switch on := on.(type) {
	case *ast.Ident:
		if s.has(on.Name) {
			s.set(on.Name, now)
		}
	case *ast.SelectorExpr:
		if marks == nil {
			e.change(on.X, text{{s: on.Sel.Name}}, false, now, s)
		}
	case *ast.IndexExpr:
		if marks == nil {
			e.change(on.X, asText(e.read(on.Index, s)), true, now, s)
		}
	default:
		if marks == nil {
			e.spoil(on, s)
		}
	}
}

// many stands for more than there are in any list.
const many = 1 << 30

// reach notes that a list with so many in it shares its memory with this one.
func (l list) reach(n int) {
	for _, m := range l.marks {
		if most, _ := (*m).(int); most < n {
			*m = n
		}
	}
}

// part returns l[from:to], or l[from:].
func (l list) part(from, to value, isRest bool) value {
	n := l.known()
	i, ok := from.(int)
	if l.reach(many); i > 0 || !ok {
		l.reach(many + 1) // the places in it are others
	}
	switch j, isKnown := to.(int); {
	case !ok || i < 0 || i > n:
	case isRest:
		return list{all: l.all[i:len(l.all):len(l.all)], marks: l.marks}
	case isKnown && j >= i && j <= n:
		return list{all: l.all[i:j:j], marks: l.marks}
	}
	return list{all: []value{andMore{}}, marks: l.marks}
}

// longer returns a list with more in it, as append does. If there is room for them behind
// the list, that writes over what others have there.
func (e *evaluator) longer(l list, more []value, s *scope) value {
	all := append(slices.Clone(l.all), more...)
	for i, one := range l.all {
		if all[i] = own(one); !l.isFull {
			all[i] = maybeOwn(one)
		}
	}
	if l.isFull {
		return newList(all...)
	}
	if e.written(l, s) { // others have them too now, but it isn't known where
		if marks := reached(newList(more...), true, nil); len(marks) > 1 {
			e.gone(marks, s)
			all = append(all[:len(l.all)], andMore{})
		}
	}
	out := list{all: all, marks: l.marks}
	out.reach(len(all))
	return out
}

// written notes that something may have come behind a list, where another one can have
// something else. It reports whether that can be.
func (e *evaluator) written(l list, s *scope) bool {
	for _, m := range l.marks {
		if most, _ := (*m).(int); most > len(l.all) && !l.isFull {
			e.touch(&replacer{marks: l.marks, but: l, from: l.known(), isOther: most > many}, s)
			return true
		}
	}
	return false
}

// changeItem sets what a list has at a place.
func (e *evaluator) changeItem(l list, at text, now value, s *scope) {
	r, given := &replacer{marks: l.marks}, now
	if i, err := strconv.Atoi(at.String()); err == nil && at.isSure() && i >= 0 && i < l.known() {
		if now = e.over(l.all[i], now, s); marksOf(l.all[i]) != nil && structIn(l.all[i]) != nil {
			return // it is in its place now
		}
		r.but, r.from, r.isItem, r.now = l, i, true, now
	} else {
		for _, one := range l.all {
			if structIn(one) != nil {
				e.gone(marksIn(one), s)
			}
		}
	}
	for _, m := range l.marks {
		if most, _ := (*m).(int); most > many {
			r.isOther = true
		}
	}
	e.touch(r, s)
	if r.isOther || !r.isItem { // another one can have it too, or it isn't known where it is
		e.gone(reached(given, true, nil), s)
	}
}

// changed puts what something is now in its place, wherever a name for it is. now is nil if
// that isn't known.
func (e *evaluator) changed(marks []*value, now value, s *scope) {
	e.touch(&replacer{marks: marks, now: now}, s)
}

// gone notes that nothing is known of something from now on, whatever happens to it. It has
// a name of which nothing is known.
func (e *evaluator) gone(marks []*value, s *scope) {
	e.lost = append(e.lost, marks...)
	e.touch(&replacer{marks: marks, isGone: true}, s)
}

func (e *evaluator) touch(r *replacer, s *scope) {
	if len(r.marks) > 0 {
		e.touched = append(e.touched, r.marks...)
		r.replace(s)
	}
}

func (r *replacer) replace(s *scope) {
	r.lists = map[place]value{}
	copies, others := map[string]bool{}, map[string]bool{} // what is further out under the same name
	for one := s; one != nil; one = one.up {
		for name, v := range one.vars {
			if copies[name] {
				continue
			}
			was := v
			switch v, isNew := r.in(v, 0); {
			case !isNew:
			case others[name]:
				one.let(name, nil)
			case v == nil && r.isGone && (structIn(was) != nil || isArray(was)):
				s.loosen(name) // each value of the variable is at the place that is lost
			default:
				s.set(name, v)
			}
		}
		for name := range one.vars {
			if copies[name] = one.isMaybe; !one.isMaybe {
				others[name] = true
			}
		}
	}
}

type replacer struct {
	marks   []*value
	now     value
	isGone  bool
	lists   map[place]value // what each of them is now, or nil
	but     list            // the one through which something changes
	from    int             // and from which place on
	isItem  bool            // only there, and now is what it has there
	isOther bool            // the places can be others in other lists
}

// place tells a list from all others.
type place struct {
	first *value
	n     int
}

// item returns what a list with one of the marks is now.
func (r *replacer) item(l list) list {
	isIt := l.is(r.but)
	if isIt && !r.isItem {
		return l
	}
	c := l
	c.all = slices.Clone(l.all)
	n, from, to := l.known(), r.from, len(l.all)
	if from = min(from, n); !isIt && r.isOther {
		from = 0
	} else if r.isItem && from < n {
		to = from + 1
	}
	for i := from; i < to; i++ {
		switch {
		case isIt:
			c.all[i] = r.now
		case isThere(c.all[i]):
			c.all[i] = nil
		default:
			c.all[i] = andMore{}
		}
	}
	return c
}

// emptied returns an object of which nothing is known any more. The pointers into it still
// lead there.
func (o *object) emptied() *object {
	c := &object{fields: map[string]value{}, isMap: o.isMap, isShared: o.isShared, marks: o.marks, hasMarks: o.hasMarks, kind: o.kind, folder: o.folder}
	for _, key := range o.keys {
		if in := structIn(o.fields[key.String()]); o.hasMarks && in != nil {
			c.set(key, in.emptied())
		}
	}
	return c
}

// in returns what a value is with the new one in it.
func (r *replacer) in(v value, depth int) (value, bool) {
	if depth > maxNested {
		return v, false
	}
	switch v := v.(type) {
	case *object:
		if slices.ContainsFunc(v.marks, func(m *value) bool { return m != abroad && slices.Contains(r.marks, m) }) {
			if r.isGone {
				return nil, true
			}
			c := v.emptied()
			if now, ok := r.now.(*object); ok && isOne(v.marks) && isOne(r.marks) {
				*c = *now
			}
			c.marks, c.isShared, c.mayBeNil = v.marks, v.isShared, v.mayBeNil
			return c, true
		}
		if len(v.keys) > 0 && slices.Contains(v.marks, abroad) && slices.Contains(r.marks, abroad) {
			c := v.emptied()
			for _, key := range c.keys {
				if one, isNew := r.in(v.fields[key.String()], depth+1); isNew {
					c.fields[key.String()] = one
				}
			}
			return c, true
		}
		var c *object
		for name, one := range v.fields {
			if one, isNew := r.in(one, depth+1); isNew {
				if c == nil {
					c = v.clone()
				}
				c.fields[name] = one
			}
		}
		if c != nil {
			return c, true
		}
	case list:
		if len(v.all) == 0 {
			break
		}
		isIn := slices.ContainsFunc(v.marks, func(m *value) bool { return slices.Contains(r.marks, m) })
		if isIn && r.isGone {
			return nil, true
		}
		at := place{&v.all[0], len(v.all)}
		if now, ok := r.lists[at]; ok {
			if now == nil {
				return v, false
			}
			return now, true
		}
		c := v
		if isIn {
			c = r.item(v)
		}
		isNew := isIn && !c.is(v)
		for i, one := range c.all {
			if one, ok := r.in(one, depth+1); ok {
				if !isNew {
					c.all, isNew = slices.Clone(c.all), true
				}
				c.all[i] = one
			}
		}
		if isNew {
			r.lists[at] = c
			return c, true
		}
		r.lists[at] = nil
	}
	return v, false
}

const maxNested = 8 // of values in others

// lent notes that a call gives a function these values, which can do anything with them.
func (e *evaluator) lent(x *ast.CallExpr, all []value, s *scope) {
	var marks []*value
	for _, v := range all {
		marks = reached(v, false, marks)
	}
	e.changed(marks, nil, s)
	e.lentUnknown(x, all, s)
}

// lentUnknown does that for those values that aren't known, but can be something that is.
func (e *evaluator) lentUnknown(x *ast.CallExpr, all []value, s *scope) {
	var marks []*value
	for i, v := range all {
		if v == nil || v == (andMore{}) {
			can, others := (&sharer{evaluator: e, s: s}).of(x.Args[i])
			marks = append(marks, others...)
			for _, v := range can {
				marks = reached(own(v), false, marks)
			}
		}
	}
	e.changed(marks, nil, s)
}

// isPath reports whether an expression only names something, as p.Items[0] does.
func isPath(x ast.Expr) bool {
	switch x := plain(x).(type) {
	case *ast.BasicLit, *ast.Ident:
		return true
	case *ast.SelectorExpr:
		return isPath(x.X)
	case *ast.IndexExpr:
		return isPath(x.X) && isPath(x.Index)
	}
	return false
}

// isWrite reports whether a method is one of a strings.Builder that adds something.
func isWrite(name string) bool {
	return name == "WriteString" || name == "WriteByte" || name == "WriteRune"
}

// isPure reports whether a function leaves alone what it gets.
func isPure(on, name string) bool {
	switch on {
	case "templ", "fmt", "strings", "cmp", "strconv", "log", "slog", "utf8":
		return true
	case "slices", "maps":
		for _, one := range [...]string{"Compact", "Copy", "Delete", "Insert", "Replace", "Reverse", "SortFunc", "SortStable"} {
			if strings.HasPrefix(name, one) {
				return false
			}
		}
		return name != "Sort"
	case "":
		switch name {
		case "len", "cap", "append", "min", "max", "new", "make", "panic", "string", "int":
			return true
		}
	}
	return false
}

// canChange reports whether a method can change what it is on.
func (e *evaluator) canChange(recv value, name string) bool {
	switch v := recv.(type) {
	case zero:
		return name != "String" && name != "Len" && !strings.HasPrefix(name, "Write") // of a strings.Builder
	case text:
		return name == "Reset"
	case list:
		return true
	case *object:
		if v.folder != nil && v.kind != "" {
			if fn := v.folder.function(e.Project, v.kind+"."+name); fn != nil {
				return len(e.setIn(fn)[fn.recv.name]) > 0
			}
		}
		return true
	}
	return false
}
