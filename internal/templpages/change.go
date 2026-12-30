package templpages

import (
	"go/ast"
	"maps"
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
	if o, ok := v.(*object); ok && !o.isShared && !o.isMap && (o.marks != nil || o.hasMarks || o.open != nil) {
		return o
	}
	return nil
}

// own returns a value for another variable. A struct or an array is one of its own there.
func own(v value) value {
	if o := structIn(v); o != nil {
		c := *o
		if c.marks, c.open = nil, nil; c.hasMarks {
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

// pointedTo returns what a value is if it is no pointer, and what it points to if it is one.
func pointedTo(v value) value {
	if o, ok := v.(*object); ok && o.isShared {
		c := *o
		c.isShared, c.mayBeNil = false, false
		return own(&c)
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
		if x = plain(x); holder(x) != x {
			e.insides = append(e.insides, c.marks[0])
		}
		switch x := x.(type) {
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

// loosen notes that something can give a variable, or what is in one, another value at any time
// from now on.
func (e *evaluator) loosen(x ast.Expr, s *scope) {
	x = plain(x)
	was := e.look(x, s) // which it may still have, and others may have a pointer to it
	e.gone(reached(was, true, nil), s)
	switch x := x.(type) {
	case *ast.Ident:
		s.loosen(x.Name)
	case *ast.SelectorExpr:
		e.opens = true
		e.change(x.X, text{{s: x.Sel.Name}}, false, nil, s)
		e.opens = false
	case *ast.IndexExpr: // there are no pointers into a map
		e.lose(x.X, s)
	}
}

func (s *scope) loosen(name string) {
	for ; s != nil; s = s.up {
		if _, ok := s.vars[name]; !ok && !(s.isApart && s.up.has(name)) {
			continue
		}
		if s.let(name, nil); !s.isMaybe || s.isApart {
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
		if _, ok := s.vars[name]; ok && (!s.isMaybe || s.loose[name]) {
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
			var now value
			if t := e.typeOf(x, s); t.file != nil {
				now = e.unknown(t.Expr, t.file)
			}
			s.set(x.Name, now)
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
	if s.isLoose(name) {
		e.gone(reached(v, true, nil), s)
	}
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
	for _, name := range slices.Sorted(maps.Keys(old.open)) {
		e.gone(reached(c.field(name), true, nil), s) // it is there now, but isn't seen
	}
	c.opened(old.open)
	if c.marks = old.marks; c.marks != nil {
		e.changed(c.marks, c, s)
	}
	return c
}

// change sets a field of an object, or what a map has for a key.
func (e *evaluator) change(on ast.Expr, key text, isMap bool, v value, s *scope) {
	on = plain(on)
	opens := e.opens
	e.opens = false
	was := e.look(on, s)
	if was == nil {
		e.leak(on, s)
	}
	var now value
	o, ok := was.(*object)
	if was == (zero{}) {
		o, ok = newObject(), true
		if t := e.typeOf(on, s); !isMap {
			o.isWhole = false
			if t.file != nil {
				if of, kind := e.typed(plain(t.Expr), t.file); kind == structType {
					o = of
				}
			}
		}
		o.isMap, o.mayBeNil = isMap, true
	}
	if ok && !isMap {
		in, _, isKnown := e.through(o.folder, o.kind, key.String(), 0)
		if in != "" {
			e.opens = opens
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
		if name := key.String(); key.isSure() {
			was, mayLack := o.fields[name], isMap && e.mayNot && o.mayLack(name)
			v = e.over(was, e.intoField(v, o, name), s)
			if o.open[name] {
				defer e.gone(reached(v, true, nil), s) // it is there now, but isn't seen
			} else if opens {
				o.opened(map[string]bool{name: true})
			}
			if o.set(key, v); mayLack {
				o.lack(name)
			}
			if e.mayNot {
				defer e.gone(lostIn(v, []value{was}), s)
			}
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
	r, given := &replacer{marks: l.marks, mayNot: e.mayNot}, now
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
		e.replace(r, s)
	}
}

func (e *evaluator) replace(r *replacer, s *scope) {
	r.replace(s)
	if e.made != nil {
		for i, c := range e.made.all[e.before:] { // it may be changed before the page is written, or after
			if now, isNew := r.in(c, 0); isNew {
				e.made.all[e.before+i] = oneCall([]*call{c, now.(*call)})
			}
		}
	}
	if len(r.dropped) > 0 {
		e.gone(unique(r.dropped), s)
	}
}

// still returns what is left of a value that has no name yet, if others have got one since of
// which nothing is known. lost says how many of those there were.
func (e *evaluator) still(v value, lost int, s *scope) value {
	for lost < len(e.lost) {
		r := &replacer{marks: e.lost[lost:], isGone: true, lists: map[place]value{}}
		lost = len(e.lost)
		if now, isNew := r.in(v, 0); isNew {
			v = now
		}
		if len(r.dropped) > 0 {
			e.gone(unique(r.dropped), s)
		}
	}
	return v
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
	mayNot  bool            // it may stay what it was
	isPart  bool            // for has: only in its place, and not behind a pointer
	isKnown bool            // for has: only if something is known of it
	dropped []*value        // the marks of what was in others, and may still be there
	calls   map[*call]*call // what each of them is now
}

// drop notes that a value isn't known any more, except for what is in now.
func (r *replacer) drop(was, now value) { r.dropped = append(r.dropped, lostIn(now, []value{was})...) }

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
		if _, isText := c.all[i].(text); !isIt && !isText && slices.Contains(c.all[:i], value(andMore{})) {
			continue // it only says what else can be there
		}
		if !isIt || r.mayNot {
			r.drop(c.all[i], nil)
		}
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

// has reports whether there is something in a value that has one of the marks.
func (r *replacer) has(v value) bool {
	switch v := v.(type) {
	case *call:
		for _, one := range v.scope.vars {
			if r.has(one) {
				return true
			}
		}
		return r.has(v.children)
	case either:
		return slices.ContainsFunc(v, r.has)
	case *object:
		isIt := slices.ContainsFunc(v.marks, func(m *value) bool { return slices.Contains(r.marks, m) })
		if r.isPart && v.isShared || r.isKnown && len(v.keys) == 0 && !v.isWhole {
			isIt = false
		}
		return isIt || slices.ContainsFunc(v.values(), r.has)
	case list:
		isIt := slices.ContainsFunc(v.marks, func(m *value) bool { return slices.Contains(r.marks, m) })
		return isIt && !(r.isKnown && len(v.all) == 0) || slices.ContainsFunc(v.all, r.has)
	}
	return false
}

// emptied returns an object of which nothing is known any more. The pointers into it still
// lead there.
func (o *object) emptied() *object {
	c := &object{fields: map[string]value{}, isMap: o.isMap, isShared: o.isShared, mayBeNil: o.mayBeNil, marks: o.marks, hasMarks: o.hasMarks, open: o.open, kind: o.kind, folder: o.folder}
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
		if !r.has(v) {
			return v, false
		}
		r.drop(v, nil)
		return nil, true
	}
	switch v := v.(type) {
	case *call: // a component reads what it has got when it is written
		if now, ok := r.calls[v]; ok {
			return now, now != v
		}
		c := v
		change := func(one value, set func(value)) {
			if one, isNew := r.in(one, depth+1); isNew {
				if c == v {
					c = v.clone()
				}
				set(one)
			}
		}
		for name, one := range v.scope.vars {
			change(one, func(now value) { c.scope.vars[name] = now })
		}
		change(v.children, func(now value) { c.children = now })
		if r.calls == nil {
			r.calls = map[*call]*call{}
		}
		r.calls[v] = c
		return c, c != v
	case either:
		var out either
		for i, one := range v {
			if one, isNew := r.in(one, depth+1); isNew {
				if out == nil {
					out = slices.Clone(v)
				}
				out[i] = one
			}
		}
		if out != nil {
			return out, true
		}
	case *object:
		if slices.ContainsFunc(v.marks, func(m *value) bool { return m != abroad && slices.Contains(r.marks, m) }) {
			if r.isGone {
				r.drop(v, nil)
				return nil, true
			}
			c := v.emptied()
			if now, ok := r.now.(*object); ok && isOne(v.marks) && isOne(r.marks) {
				*c = *now
			} else {
				r.drop(v, c)
				r.drop(r.now, nil)
			}
			c.marks, c.isShared, c.mayBeNil = v.marks, v.isShared, v.mayBeNil
			return c, true
		}
		if len(v.keys) > 0 && slices.Contains(v.marks, abroad) && slices.Contains(r.marks, abroad) {
			c := v.emptied()
			r.drop(v, c)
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
			r.drop(v, nil)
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
	case *ast.BasicLit, *ast.Ident, *ast.BadExpr:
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

// isPure reports whether a function of Go's library, or of templ, leaves alone what it gets.
func isPure(on, name string) bool {
	switch on {
	case "templ", "strings", "cmp":
		return true
	case "strconv", "utf8":
		return !strings.HasPrefix(name, "Append")
	case "fmt":
		return !strings.HasPrefix(name, "Append") && !strings.HasPrefix(name, "Fprint") && !strings.Contains(strings.ToLower(name), "scan")
	case "log", "slog": // log.New(&out, "", 0)
		return !strings.HasPrefix(name, "New") && !strings.HasPrefix(name, "Set")
	case "slices", "maps":
		for _, one := range [...]string{"AppendSeq", "Compact", "Copy", "Delete", "Insert", "Replace", "Reverse", "SortFunc", "SortStable"} {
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

// isPrint reports whether a function changes only the first thing that it gets.
func isPrint(on, name string) bool { return on == "fmt" && strings.HasPrefix(name, "Fprint") }

// lends returns how many of the arguments of a call a function of Go's library can change.
// The others come behind these.
func (e *evaluator) lends(on, name string, x *ast.CallExpr, s *scope) int {
	n := len(x.Args)
	switch {
	case isPrint(on, name):
		return min(n, 1)
	case !isPure(on, name):
		return n
	case n > 1 && (on == "slices" || on == "maps") && strings.HasSuffix(name, "Func") && e.canChangeItems(x.Args[n-1], s):
		return n - 1
	}
	return 0
}

// canChangeItems reports whether a function changes what it gets that one of Go's library
// calls with the items of a list.
func (e *evaluator) canChangeItems(fun ast.Expr, s *scope) bool {
	var fn *function
	switch fun := fun.(type) {
	case *ast.FuncLit:
		if fn = e.literals[fun]; fn == nil {
			fn = &function{file: s.file, params: paramsOf(fun.Type), body: fun.Body.List, from: int(fun.Pos()) - 1, start: int(fun.Body.Pos()) - 1, end: int(fun.End()) - 1}
			e.literals[fun] = fn
		}
	case *ast.Ident:
		if !s.has(fun.Name) {
			fn = s.file.folder.function(e.Project, fun.Name)
		}
	case *ast.SelectorExpr:
		if id, ok := fun.X.(*ast.Ident); ok && !s.has(id.Name) && s.file.imports[id.Name] != "" {
			to := e.imported(s.file, id.Name)
			if to == nil { // strings.Compare
				return !isPure(id.Name, fun.Sel.Name)
			}
			fn = to.function(e.Project, fun.Sel.Name)
		}
	}
	return fn == nil || slices.ContainsFunc(fn.params, func(p param) bool { return len(e.setIn(fn)[p.name]) > 0 })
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
