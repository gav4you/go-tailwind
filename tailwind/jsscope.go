package tailwind

// The variables of a config file. The parser says which names each piece of code declares, see
// jsread.Scope. So the variables of a piece of code that runs are a list in the same order, and
// what a name in the file means has to be looked up only once.

import (
	"slices"

	"github.com/gav4you/go4wind/internal/jsread"
)

type (
	// jsScope has the variables of a piece of code that runs.
	jsScope struct {
		parent *jsScope
		fn     *jsScope // the function (or file) scope, for var
		names  *jsread.Scope
		vars   []jsVar  // one for each of the names
		call   *jsFrame // for the scope of a function or file
		strict bool     // of a class
	}
	jsVar struct {
		value any
		state jsState
	}
	// jsState is what the code can do with a variable.
	jsState uint8

	// jsWhere is where the variable is that a name in the file means: the one at index-1 in the
	// scope that is up levels further out. index is 0 if nobody has asked for it yet, and -1 if
	// the file does not declare the name. Below that it is for something of JavaScript's own, the
	// one at -2-index in jsRun.fixed.
	jsWhere struct{ up, index int32 }

	// jsBlock is a scope together with its variables, as long as these are few.
	jsBlock struct {
		jsScope
		few [4]jsVar
	}
	// jsCalled is the same for the scope of a function.
	jsCalled struct {
		jsScope
		frame jsFrame
		few   [4]jsVar
	}
)

const (
	isVar     jsState = iota // it can read it and change it
	isConst                  // it can only read it
	isOwnName                // it is what a function calls itself: without strict mode, changing it does nothing
	isUnready                // its declaration did not run yet
	// The value is a func() any that makes the value of an import when it is first used: imports of
	// types have no value and are never used. The code can't change it.
	isImport
	// The same, but it makes the value each time: Tailwind 3's loader looks for what the other file
	// exports wherever the code uses it, and that may have changed.
	isLive
)

// newScope makes a scope in another one.
func (r *jsRun) newScope(parent *jsScope, names *jsread.Scope) *jsScope {
	s := r.unused(&r.blocks, names)
	if s == nil {
		b := &jsBlock{}
		s = &b.jsScope
		s.vars = b.few[:0]
	}
	s.parent, s.fn = parent, parent.fn
	s.declare(names)
	return s
}

// newCall makes the scope for a call of a function, with its parameters and all that its code
// declares. Its frame is still empty.
func (r *jsRun) newCall(f *jsFunc) *jsScope {
	names := f.fn.Scope
	if names.Sloppy != nil && !f.m.strict(f.scope, f.fn) {
		names = names.Sloppy
	}
	s := r.unused(&r.called, names)
	if s == nil {
		c := &jsCalled{}
		s = &c.jsScope
		s.vars, s.call = c.few[:0], &c.frame
	}
	s.parent, s.fn = f.scope, s
	s.declare(names)
	return s
}

// unused finds a scope that free has put there. One that can be kept has to be a new one.
func (r *jsRun) unused(free *[]*jsScope, names *jsread.Scope) *jsScope {
	n := len(*free) - 1
	if n < 0 || names.Kept {
		return nil
	}
	s := (*free)[n]
	*free = (*free)[:n]
	return s
}

// declare gives a scope its variables. Nothing has a value yet.
func (s *jsScope) declare(names *jsread.Scope) {
	s.names = names
	if n := len(names.Names); n <= cap(s.vars) {
		s.vars = s.vars[:n]
	} else {
		s.vars = make([]jsVar, n)
	}
	for i := names.Late; i < names.Early; i++ {
		s.vars[i].state = isUnready
	}
}

// unready is for names that get their values one after the other.
func (s *jsScope) unready() {
	for i := range s.vars {
		s.vars[i].state = isUnready
	}
}

// again is a scope with the same variables, for the next run of a loop.
func (s *jsScope) again() *jsScope {
	n := *s
	n.vars = slices.Clone(s.vars)
	return &n
}

// free is for a scope whose code has come to its end: another piece of code can have it then.
// Making a new one can take longer than all that a function does.
func (r *jsRun) free(s *jsScope) {
	if s.names.Kept {
		return
	}
	clear(s.vars)
	s.vars, s.parent, s.strict = s.vars[:0], nil, false
	if s.call == nil {
		r.blocks = append(r.blocks, s)
		return
	}
	*s.call = jsFrame{}
	r.called = append(r.called, s)
}

// get is the variable of a scope with that name, or nil.
func (s *jsScope) get(name string) *jsVar {
	if i := s.names.Find(name); i >= 0 {
		return &s.vars[i]
	}
	return nil
}

// find is get for all scopes around a place.
func (s *jsScope) find(name string) *jsVar {
	for ; s != nil; s = s.parent {
		if v := s.get(name); v != nil {
			return v
		}
	}
	return nil
}

// variable is find for a name in the file, whose number is no. The scopes around that are always
// the same ones.
func (m *jsModule) variable(s *jsScope, no int32, name string) *jsVar {
	at := m.where[no]
	switch {
	case at.index > 0:
		for ; at.up > 0; at.up-- {
			s = s.parent
		}
		return &s.vars[at.index-1]
	case at.index < 0:
		return nil
	}
	at.index = -1
	var v *jsVar
	for up := int32(0); s != nil; s, up = s.parent, up+1 {
		if i := s.names.Find(name); i >= 0 {
			at, v = jsWhere{up, int32(i) + 1}, &s.vars[i]
			break
		}
	}
	if no != 0 {
		m.where[no] = at
	}
	return v
}

// readVar is the value of a variable.
func (m *jsModule) readVar(at jsread.Stmt, name string, v *jsVar) any {
	switch v.state {
	case isUnready:
		m.fail(at, "%s is used before its declaration", name)
	case isImport:
		*v = jsVar{v.value.(func() any)(), isConst}
	case isLive:
		return v.value.(func() any)()
	}
	return v.value
}

// hoist gives functions and imports to a scope, which can be used at once.
func (m *jsModule) hoist(s *jsScope) {
	for _, st := range s.names.First {
		switch d := st.(type) {
		case *jsread.FuncDecl:
			m.run.steps++
			s.vars[d.Index] = jsVar{value: &jsFunc{m: m, fn: d.Func, scope: s}}
		case *jsread.Import:
			m.declareImport(s, d)
		}
	}
}

// fileScope is the scope of the file.
func (m *jsModule) fileScope() *jsScope {
	names := m.file.Scope
	if names.Sloppy != nil && !m.strictFile {
		names = names.Sloppy
	}
	if !m.isES {
		names = names.With("exports", "module")
	}
	s := &jsScope{call: &jsFrame{}}
	s.fn = s
	s.declare(names)
	if !m.isES {
		for name, v := range map[string]*Obj{"exports": m.exports, "module": m.module} {
			if own := s.get(name); own.state == isVar {
				own.value = v
			}
		}
	}
	for _, st := range names.First { // other files can ask for them before they are there
		switch d := st.(type) {
		case *jsread.FuncDecl:
			s.vars[d.Index].state = isUnready
		case *jsread.Import:
			for _, name := range d.Locals() {
				s.get(name).state = isUnready
			}
		}
	}
	return s
}
