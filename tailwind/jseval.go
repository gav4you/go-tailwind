package tailwind

// Working out the values in a config file (see jsconfig.go): declarations,
// expressions, loops and functions. The library is in jslib.go, and the global
// names are in jsglobal.go. JavaScript's undefined is nil and its null is
// jsread.Null while a file is read; both become nil in the config.

import (
	"errors"
	"fmt"
	"math"
	"runtime/metrics"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/jsread"
)

// posError is an error in a config file whose message starts with the place.
type posError struct {
	msg    string
	code   string // as Node's error has it
	thrown bool   // by a throw statement, which threw value
	value  any
	final  bool // see reject
}

func (e *posError) Error() string { return e.msg }

type (
	// jsFunc is a function of a config file.
	jsFunc struct {
		m     *jsModule
		fn    *jsread.Func
		scope *jsScope
		inGo  func(c *jsCall) (result any, ok bool) // does the same for some arguments, or nil
		more  *jsParts                              // see jsclass.go; most have nothing there
	}
	// jsNative is a function written in Go. Its properties are props and the
	// functions in methods.
	jsNative struct {
		name    string
		call    func(c *jsCall) any
		f       JSFunc // the function that it calls, when it is one of those
		props   *Obj
		methods jsMethods
		partly  bool                // JavaScript has more properties than these
		library bool                // it is JavaScript's own: libraryNames has the names of all
		names   []string            // what Object.getOwnPropertyNames() lists before props; nil: not known
		make    func(c *jsCall) any // for a class: what new does

		// For the method of the value self there is also the method for any value that
		// fits, which .call() can give it. of is what has it for all such values.
		method func(c *jsCall) any
		self   any
		fits   func(v any) bool
		of     any

		// For a function that a config file made with .bind(): where.
		m  *jsModule
		at jsread.Node
	}
	// jsHost is an object of JavaScript or Node of which props and methods are a
	// part.
	jsHost struct {
		name    string
		props   *Obj
		methods jsMethods
		names   []string // all that it has, or nil if that is not known
		library bool     // it is JavaScript's own: libraryNames has the names of all
		text    *string  // what String() makes of it, or nil if that is not known
		chain   *jsChain // for what lodash gives: _(value)
		node    jsNode   // for a node of a selector or of a stylesheet
	}
	// jsNode is what has the properties of a jsHost besides its props.
	jsNode interface {
		get(m *jsModule, at jsread.Stmt, name string) (v any, ok bool)
		set(m *jsModule, at jsread.Stmt, name string, v any)
		print(m *jsModule, at jsread.Stmt) string
	}
	// jsCall is one call of a jsNative.
	jsCall struct {
		name string
		m    *jsModule
		at   jsread.Node
		this any // the value that has the function, for a method
		args []any
	}
	jsScope struct {
		parent *jsScope
		fn     *jsScope // the function (or file) scope, for var
		vars   jsVars
		call   *jsFrame // for the scope of a function or file
		strict bool     // of a class
	}
	// jsVars are the variables of a scope. Most scopes have a few, and a list of
	// those takes much less memory than a map.
	jsVars struct {
		list  []jsNamed
		index map[string]int // where they are in the list, once there are many
	}
	jsNamed struct {
		name string
		*jsVar
	}
	jsVar struct {
		value any
		// get makes the value of an import when it is first used: imports of
		// types have no value and are never used. See also declareRandom.
		get      func() any
		random   bool // get can give another value each time
		constant bool
		ownName  bool // it is what a function calls itself: without strict mode, changing it does nothing
		unready  bool // its declaration did not run yet
	}
)

func (h *jsHost) String() string { return h.name }

func (c *jsCall) arg(i int) any {
	if i < len(c.args) {
		return c.args[i]
	}
	return nil
}

// value returns an argument as a config value.
func (c *jsCall) value(i int) any { return c.m.run.value(c.arg(i)) }

// declareVars gives the names of var statements to a function or file. They
// exist from its start. s can be a scope in that of the parameters.
func (m *jsModule) declareVars(s *jsScope, names []string) {
	s.fn = s
	m.run.steps += len(names)
	for _, n := range names {
		if s.vars.get(n) != nil {
			continue // a parameter
		}
		v := &jsVar{}
		if s.call == nil {
			if param := s.parent.vars.get(n); param != nil {
				v.value = param.value
			}
		}
		if n == "arguments" && v.value == nil {
			if f, _ := s.frame(); f.fn != nil && f == s.nearest() {
				v.value = m.arguments(s, f.fn)
			}
		}
		s.vars.set(n, v)
	}
}

// own is the variable of a scope with that name. If there is none, it makes one.
func (s *jsScope) own(name string) *jsVar {
	v := s.vars.get(name)
	if v == nil {
		v = &jsVar{}
		s.vars.set(name, v)
	}
	return v
}

func newScope(parent *jsScope) *jsScope { return &jsScope{parent: parent, fn: parent.fn} }

// at says where a variable is in the list, or -1.
func (v *jsVars) at(name string) int {
	if v.index != nil {
		if i, ok := v.index[name]; ok {
			return i
		}
		return -1
	}
	for i := range v.list {
		if v.list[i].name == name {
			return i
		}
	}
	return -1
}

func (v *jsVars) get(name string) *jsVar {
	if i := v.at(name); i >= 0 {
		return v.list[i].jsVar
	}
	return nil
}

func (v *jsVars) set(name string, to *jsVar) {
	if i := v.at(name); i >= 0 {
		v.list[i].jsVar = to
		return
	}
	v.list = append(v.list, jsNamed{name, to})
	if n := len(v.list); v.index != nil {
		v.index[name] = n - 1
	} else if n > 8 {
		v.index = make(map[string]int, n)
		for i, x := range v.list {
			v.index[x.name] = i
		}
	}
}

func (m *jsModule) position(at jsread.Stmt) (string, int, int) {
	line, col := m.file.Position(at.Offset())
	return m.file.Name, line, col
}

func (m *jsModule) mistake(at jsread.Stmt, format string, a ...any) *posError {
	file, line, col := m.position(at)
	return &posError{msg: fmt.Sprintf("%s:%d:%d: %s", file, line, col, fmt.Sprintf(format, a...))}
}

// fail stops with an error in the config file, where Node has one too.
func (m *jsModule) fail(at jsread.Stmt, format string, a ...any) {
	panic(m.mistake(at, format, a...))
}

// reject is fail for a mistake that Node has at another time, or not at all. So
// a try statement around it does not count.
func (m *jsModule) reject(at jsread.Stmt, format string, a ...any) {
	e := m.mistake(at, format, a...)
	e.final = true
	panic(e)
}

// unsupported stops because the config needs a JavaScript engine.
func (m *jsModule) unsupported(at jsread.Stmt, what string) { panic(m.unsupportedError(at, what)) }

func (m *jsModule) unsupportedError(at jsread.Stmt, what string) *UnsupportedError {
	file, line, col := m.position(at)
	return &UnsupportedError{file, line, col, what}
}

// ---- statements ----

// jsEnd says how a list of statements ended.
type jsEnd int

const (
	atEnd jsEnd = iota
	byReturn
	byBreak
	byContinue
)

// exec runs statements. result is what a return statement returns.
func (r *jsRun) exec(m *jsModule, s *jsScope, body []jsread.Stmt) (result any, end jsEnd) {
	if len(body) == 0 {
		return nil, atEnd
	}
	r.enter(m, body[0])
	result, end = r.execAll(m, s, body)
	r.level--
	return result, end
}

// block is exec with a scope of its own, for what stands between braces.
func (r *jsRun) block(m *jsModule, s *jsScope, body []jsread.Stmt) (any, jsEnd) {
	if slices.ContainsFunc(body, declares) {
		s = newScope(s)
	}
	return r.exec(m, s, body)
}

// declares reports whether a statement gives the scope around it a name.
func declares(st jsread.Stmt) bool {
	switch d := st.(type) {
	case *jsread.VarDecl:
		return d.Kind != "var"
	case *jsread.FuncDecl:
		return true
	}
	return false
}

// hoist makes the names that statements declare. Functions and imports can be used at
// once, and all others when their declaration ran.
func (m *jsModule) hoist(s *jsScope, body []jsread.Stmt) {
	for _, st := range body {
		switch d := st.(type) {
		case *jsread.FuncDecl:
			m.run.steps++
			*s.own(d.Func.Name) = jsVar{value: &jsFunc{m: m, fn: d.Func, scope: s}}
		case *jsread.Import:
			m.declareImport(s, d)
		case *jsread.VarDecl:
			if m.run.steps++; d.Kind != "var" {
				s.unready(d.Target)
			}
		}
	}
}

// unready makes the names of a pattern, which have no value yet.
func (s *jsScope) unready(p *jsread.Pattern) {
	if p.Kind == jsread.NamePattern {
		s.vars.set(p.Name, &jsVar{unready: true})
		return
	}
	for _, name := range p.Names() {
		s.vars.set(name, &jsVar{unready: true})
	}
}

func (r *jsRun) execAll(m *jsModule, s *jsScope, body []jsread.Stmt) (result any, end jsEnd) {
	m.hoist(s, body)
	return r.runAll(m, s, body)
}

func (r *jsRun) runAll(m *jsModule, s *jsScope, body []jsread.Stmt) (result any, end jsEnd) {
	for _, st := range body {
		switch d := st.(type) {
		case *jsread.FuncDecl:
			if d.Hoisted && !m.strict(s, nil) {
				*s.fn.own(d.Func.Name) = jsVar{value: s.own(d.Func.Name).value}
			}
		case *jsread.VarDecl:
			var v any
			if d.Init == nil {
				if d.Kind == "var" {
					continue // it exists, see declareVars
				}
			} else if m.declareRandom(s, d) {
				continue
			} else {
				v = m.eval(s, d.Init)
			}
			m.bind(s, d.Target, v, d.Kind)
		case *jsread.ExprStmt:
			m.eval(s, d.X)
		case *jsread.Return:
			if d.X == nil {
				return nil, byReturn
			}
			return m.eval(s, d.X), byReturn
		case *jsread.If:
			branch := d.Else
			if truthy(m.eval(s, d.Test)) {
				branch = d.Then
			}
			result, end = r.block(m, s, branch)
		case *jsread.Block:
			result, end = r.block(m, s, d.Body)
		case *jsread.Loop:
			result, end = r.loop(m, newScope(s), d)
		case *jsread.ForOf:
			result, end = r.forOf(m, s, d)
		case *jsread.Switch:
			result, end = r.choose(m, newScope(s), d)
		case *jsread.Break:
			return nil, byBreak
		case *jsread.Continue:
			return nil, byContinue
		case *jsread.Throw:
			m.throw(s, d)
		case *jsread.Try:
			result, end = r.try(m, s, d)
		case *jsread.ExportDefault:
			m.exports.Set("default", m.eval(s, d.X))
		}
		if end != atEnd {
			return result, end
		}
	}
	return nil, atEnd
}

// loop runs for (...; ...; ...), while and do. s is a new scope.
func (r *jsRun) loop(m *jsModule, s *jsScope, d *jsread.Loop) (any, jsEnd) {
	r.exec(m, s, d.Init)
	for first := true; ; first = false {
		r.count(m, d)
		// Each run has variables of its own, which functions made in it keep.
		own := &jsScope{parent: s.parent, fn: s.fn}
		for _, v := range s.vars.list {
			own.vars.set(v.name, &jsVar{value: v.value, constant: v.constant, get: v.get})
		}
		s = own
		if !first && d.Step != nil {
			m.eval(s, d.Step)
		}
		if d.Test != nil && !(d.Do && first) && !truthy(m.eval(s, d.Test)) {
			return nil, atEnd
		}
		if v, end := r.block(m, s, d.Body); end == byReturn {
			return v, end
		} else if end == byBreak {
			return nil, atEnd
		}
	}
}

// forOf runs for (... of X) and for (... in X).
func (r *jsRun) forOf(m *jsModule, s *jsScope, d *jsread.ForOf) (any, jsEnd) {
	around := s
	if d.Kind != "" && d.Kind != "var" {
		around = newScope(s)
		around.unready(d.Target)
	}
	x := m.eval(around, d.X)
	var next func() (any, bool)
	if d.Keys {
		all := m.values(d.X, m.enumerable(d.X, x))
		next = func() (any, bool) {
			for {
				k, ok := all()
				if o, isObj := x.(*Obj); ok && isObj {
					if _, is := r.find(o, k.(string)); !is {
						continue // it was deleted meanwhile
					}
				}
				return k, ok
			}
		}
	} else {
		next = m.values(d.X, x)
	}
	for {
		r.count(m, d)
		v, ok := next()
		if !ok {
			return nil, atEnd
		}
		s := newScope(s)
		m.bind(s, d.Target, v, d.Kind)
		if v, end := r.block(m, s, d.Body); end == byReturn {
			return v, end
		} else if end == byBreak {
			return nil, atEnd
		}
	}
}

// choose runs a switch statement. s is a new scope.
func (r *jsRun) choose(m *jsModule, s *jsScope, d *jsread.Switch) (any, jsEnd) {
	x := m.eval(s.parent, d.X)
	for _, c := range d.Cases {
		m.hoist(s, c.Body)
	}
	at := -1
	for i, c := range d.Cases {
		if c.Test != nil && sameValue(x, m.eval(s, c.Test)) {
			at = i
			break
		}
	}
	if at < 0 {
		at = slices.IndexFunc(d.Cases, func(c jsread.Case) bool { return c.Test == nil })
	}
	if at < 0 {
		return nil, atEnd
	}
	r.enter(m, d)
	defer func() { r.level-- }()
	for _, c := range d.Cases[at:] {
		if v, end := r.runAll(m, s, c.Body); end == byBreak {
			break
		} else if end != atEnd {
			return v, end
		}
	}
	return nil, atEnd
}

func (m *jsModule) throw(s *jsScope, d *jsread.Throw) {
	v := m.eval(s, d.X)
	e := m.mistake(d, "%s", m.thrownText(d.X, v))
	e.thrown, e.value = true, v
	panic(e)
}

// try runs a try statement. What needs an engine stops the config anyway.
func (r *jsRun) try(m *jsModule, s *jsScope, d *jsread.Try) (result any, end jsEnd) {
	level := r.level
	r.tries++
	defer func() { r.tries-- }()
	run := func(s *jsScope, body []jsread.Stmt) (thrown *posError) {
		defer func() {
			if e := recover(); e != nil {
				ok := false
				if thrown, ok = e.(*posError); !ok || thrown.final {
					panic(e)
				}
				r.level = level
			}
		}()
		result, end = r.block(m, s, body)
		return nil
	}
	thrown := run(s, d.Body)
	if thrown != nil && d.Catch != nil {
		s := newScope(s)
		if d.Param != nil {
			v := thrown.value
			if !thrown.thrown { // a mistake, for which Node has another text
				e := &jsHost{name: jsErrorName, props: NewObj(), names: []string{"stack", "message", "name"}}
				if thrown.code != "" {
					e.props.Set("code", thrown.code)
				}
				v = e
			}
			m.bind(s, d.Param, v, "let")
		}
		thrown = run(s, d.Catch)
	}
	if d.Finally != nil {
		if v, finally := r.block(m, s, d.Finally); finally != atEnd {
			return v, finally
		}
	}
	if thrown != nil {
		panic(thrown)
	}
	return result, end
}

// count stops a config that runs for too long, or that keeps more and more.
func (r *jsRun) count(m *jsModule, at jsread.Stmt) {
	if r.steps++; r.steps > r.checkAt {
		r.check(m, at)
	}
}

func (r *jsRun) check(m *jsModule, at jsread.Stmt) {
	if r.steps > maxSteps {
		m.unsupported(at, "a config that computes for so long")
	}
	r.checkAt = min(r.steps+1_000_000, maxSteps)
	heap := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/gc/heap/live:bytes"}}
	metrics.Read(heap)
	if r.heap == 0 { // what is there already, together with what is not needed any more
		r.heap = heap[0].Value.Uint64()
	} else if heap[1].Value.Uint64() > r.heap+maxMemory {
		m.unsupported(at, "a config that needs so much memory")
	}
}

// enter goes one level deeper into the code that runs. The caller counts down level
// after it. An error does not, so try does that for it.
func (r *jsRun) enter(m *jsModule, at jsread.Stmt) {
	if r.level++; r.level > maxLevels {
		m.unsupported(at, "code that is nested so deeply")
	}
}

func (m *jsModule) declareImport(s *jsScope, d *jsread.Import) {
	var from *jsImported
	load := func() *jsImported {
		if from == nil {
			defer func() {
				e := recover()
				if e, ok := e.(*posError); ok {
					e.final = true // Node loads all files before it runs this one
				}
				if e != nil {
					panic(e)
				}
			}()
			from = m.importModule(d.From, d)
		}
		return from
	}
	if !hasNames(d) {
		load() // import "x" is there to run x
	} else if m.run.nodeOnly {
		load = m.loadAtOnce(d, load)
	}
	declare := func(name string, get func() any) {
		s.vars.set(name, &jsVar{constant: true, get: get})
	}
	if d.Default != "" {
		declare(d.Default, func() any { return load().member(m, "default", d) })
	}
	if d.Namespace != "" {
		declare(d.Namespace, func() any { return load().namespace(m, d) })
	}
	for _, n := range d.Names {
		declare(n.Local, func() any { return load().member(m, n.Name, d) })
	}
}

func hasNames(d *jsread.Import) bool { return d.Default != "" || d.Namespace != "" || d.Names != nil }

// loadAtOnce does what load does, and looks for the names: Node stops here if a file
// or a name is missing. If a file can't be read without an engine, that only matters
// once somebody uses what it exports.
func (m *jsModule) loadAtOnce(d *jsread.Import, load func() *jsImported) func() *jsImported {
	needsEngine := m.later(func() {
		from := load()
		if d.Default != "" {
			from.find(m, "default", d)
		}
		for _, n := range d.Names {
			from.find(m, n.Name, d)
		}
	})
	return func() *jsImported {
		if needsEngine != nil {
			panic(needsEngine)
		}
		return load()
	}
}

// bind gives the names of a pattern their values. Without a kind, that is an
// assignment to what is there.
func (m *jsModule) bind(s *jsScope, p *jsread.Pattern, v any, kind string) {
	m.bindTo(s, p, m.aim(s, p, kind), v, kind)
}

// aim finds what a pattern without a kind assigns to, which JavaScript does before it reads the
// value.
func (m *jsModule) aim(s *jsScope, p *jsread.Pattern, kind string) jsRef {
	switch {
	case p.Kind == jsread.MemberPattern:
		return m.refer(s, p.Member)
	case p.Kind == jsread.NamePattern && (kind == "" || kind == "var"):
		return m.refer(s, &jsread.Ident{At: p.At, Name: p.Name})
	}
	return jsRef{}
}

func (m *jsModule) bindTo(s *jsScope, p *jsread.Pattern, to jsRef, v any, kind string) {
	m.run.enter(m, p)
	m.bindPattern(s, p, to, v, kind)
	m.run.level--
}

func (m *jsModule) bindPattern(s *jsScope, p *jsread.Pattern, to jsRef, v any, kind string) {
	if v == nil && p.Default != nil {
		v = m.eval(s, p.Default)
	}
	switch p.Kind {
	case jsread.MemberPattern:
		m.put(&to, v)
	case jsread.NamePattern:
		if to.at != nil {
			m.put(&to, v)
			return
		}
		*s.own(p.Name) = jsVar{value: v, constant: kind == "const"}
	case jsread.ObjectPattern:
		needsObject := func() {
			if isNullish(v) {
				m.fail(p, "cannot take properties of %s", jsToString(v))
			}
		}
		if len(p.Props) == 0 || p.Props[0].Computed != nil {
			needsObject()
		}
		seen := map[string]bool{}
		for _, prop := range p.Props {
			name := prop.Name
			if prop.Computed != nil {
				name = m.propertyKey(prop.Computed, m.eval(s, prop.Computed))
			}
			seen[name] = true
			to := m.aim(s, prop.Target, kind)
			needsObject() // Node only notices when it reads the first property
			m.bindTo(s, prop.Target, to, m.property(v, name, prop.Target), kind)
		}
		if p.Rest != nil {
			to := m.aim(s, p.Rest, kind)
			rest := ownObj()
			m.copyOthers(p.Rest, v, seen, func(name string, v any) { rest.put(name, v, 0) })
			m.bindTo(s, p.Rest, to, rest, kind)
		}
	case jsread.ArrayPattern:
		values, more := m.values(p, v), true
		next := func() (v any, ok bool) {
			if more { // nobody asks an iterator again that is at its end
				v, more = values()
			}
			return v, more
		}
		for _, e := range p.Elems {
			if e == nil {
				next()
				continue
			}
			to := m.aim(s, e, kind)
			v, _ := next()
			m.bindTo(s, e, to, v, kind)
		}
		if p.Rest != nil {
			to := m.aim(s, p.Rest, kind)
			m.bindTo(s, p.Rest, to, &jsList{items: m.rest(p, next)}, kind)
		}
	}
}

// ---- expressions ----

const (
	maxCallDepth = 200
	maxLevels    = 100_000 // of code in code, in all calls together. Go ends the process when a stack gets too large.
)

// The limits for a file, or for a call of one of its functions. A plugin for icons needs
// 40 million steps for 10,000 icons.
var (
	maxSteps         = 100_000_000
	maxMemory uint64 = 1 << 29 // more than there was at the start, see check
)

func (m *jsModule) eval(s *jsScope, n jsread.Node) any {
	m.run.count(m, n)
	m.run.enter(m, n)
	v := m.evalNode(s, n)
	m.run.level--
	return v
}

func (m *jsModule) evalNode(s *jsScope, n jsread.Node) any {
	switch x := n.(type) {
	case *jsread.Literal:
		return x.Value
	case *jsread.Ident:
		return m.lookup(s, x)
	case *jsread.This:
		return m.this(s, x)
	case *jsread.Regexp:
		return &RegExp{x.Source, x.Flags}
	case *jsread.Template:
		var b strings.Builder
		for i, str := range x.Strings {
			b.WriteString(str)
			if i < len(x.Exprs) {
				v := m.str(x.Exprs[i], m.eval(s, x.Exprs[i]))
				b.WriteString(v)
				m.grow(x, b.Len(), len(v))
			}
		}
		return b.String()
	case *jsread.Array:
		l := &jsList{items: m.evalList(s, x, x.Elems), holes: slices.Contains(x.Elems, nil)}
		if l.holes && !slices.ContainsFunc(x.Elems, isSpread) {
			l.left = map[int]bool{}
			for i, e := range x.Elems {
				if e == nil {
					l.left[i] = true
				}
			}
		}
		return l
	case *jsread.Object:
		return m.evalObject(s, x)
	case *jsread.Func:
		f := &jsFunc{m: m, fn: x, scope: s}
		if x.Name != "" { // it can call itself
			f.scope = newScope(s)
			f.scope.vars.set(x.Name, &jsVar{value: f, constant: true, ownName: true})
		}
		return f
	case *jsread.Class:
		return m.evalClass(s, x)
	case *jsread.NewTarget:
		f, _ := s.frame()
		return f.target
	case *jsread.Cond:
		if v, ok := m.interopDefault(s, x); ok {
			return v
		}
		if truthy(m.eval(s, x.Test)) {
			return m.eval(s, x.Then)
		}
		return m.eval(s, x.Else)
	case *jsread.Unary:
		return m.evalUnary(s, x)
	case *jsread.Binary:
		return m.evalBinary(s, x)
	case *jsread.Assign:
		return m.evalAssign(s, x)
	case *jsread.Update:
		to := m.refer(s, x.X)
		old := m.num(x.X, m.value(&to))
		v := old + 1
		if x.Op == "--" {
			v = old - 1
		}
		m.put(&to, v)
		if x.Postfix {
			return old
		}
		return v
	case *jsread.New:
		return m.evalNew(s, x)
	case *jsread.Member, *jsread.Call:
		v, _, _ := m.evalChain(s, n)
		return m.inBoth(n, v, false)
	case *jsread.Unsupported:
		m.unsupported(x, x.What)
	}
	m.fail(n, "unexpected expression")
	return nil
}

func (m *jsModule) lookup(s *jsScope, id *jsread.Ident) any {
	if v := s.find(id.Name); v != nil {
		return m.variable(id, v)
	}
	if f, _ := s.frame(); id.Name == "arguments" && f.fn != nil {
		return m.arguments(s, id)
	}
	if v, ok := m.global(id); ok {
		return v
	}
	m.fail(id, "%s is not defined", id.Name)
	return nil
}

// variable is the value of a variable.
func (m *jsModule) variable(at *jsread.Ident, v *jsVar) any {
	switch {
	case v.get == nil:
		if v.unready {
			m.fail(at, "%s is used before its declaration", at.Name)
		}
	case v.random:
		return v.get() // another one each time, for what nobody sees
	default:
		v.value, v.get = v.get(), nil
	}
	return v.value
}

func (s *jsScope) find(name string) *jsVar {
	for ; s != nil; s = s.parent {
		if v := s.vars.get(name); v != nil {
			return v
		}
	}
	return nil
}

func isSpread(n jsread.Node) bool {
	_, ok := n.(*jsread.Spread)
	return ok
}

func (m *jsModule) evalList(s *jsScope, at jsread.Node, elems []jsread.Node) []any {
	out := make([]any, 0, len(elems))
	for _, e := range elems {
		if e == nil {
			out = append(out, nil)
		} else if sp, ok := e.(*jsread.Spread); ok {
			items := m.iterate(sp.X, m.eval(s, sp.X))
			out = append(out, items...)
			m.grow(at, len(out), itemSize*len(items))
		} else {
			out = append(out, m.eval(s, e))
		}
	}
	return out
}

// iterate lists what for...of visits. The list is only to be read.
func (m *jsModule) iterate(at jsread.Stmt, v any) []any {
	if l, ok := listOf(v); ok {
		return l
	}
	return m.rest(at, m.values(at, v))
}

// rest lists what is left.
func (m *jsModule) rest(at jsread.Stmt, next func() (any, bool)) []any {
	out := []any{}
	for {
		v, ok := next()
		if !ok {
			return out
		}
		out = append(out, v)
		m.grow(at, len(out), itemSize)
	}
}

// values is iterate one by one. A list can grow meanwhile.
func (m *jsModule) values(at jsread.Stmt, v any) (next func() (any, bool)) {
	switch x := v.(type) {
	case string:
		return func() (any, bool) {
			if x == "" {
				return nil, false
			}
			_, n := utf8.DecodeRuneInString(x)
			c := x[:n]
			x = x[n:]
			return c, true
		}
	case *jsList, []any:
		i := -1
		return func() (any, bool) {
			l, _ := listOf(x)
			if i++; i < len(l) {
				return l[i], true
			}
			i = pastEnd
			return nil, false
		}
	case *jsArguments:
		i := -1
		return func() (any, bool) {
			if i++; i < len(x.items) {
				return x.at(i), true
			}
			return nil, false
		}
	case *jsMap:
		if x.set {
			return x.iter("values").next
		}
		return x.iter("entries").next
	case *jsIter:
		return x.next
	case *Obj, *jsFunc:
		if f, ok := m.custom(at, x, iteratorName); ok {
			return m.steps(at, m.callWith(jsread.At(at.Offset()), f, x, nil))
		}
		if above(x) != any(objectPrototype) && m.inherits(at, x, iteratorName) {
			m.unsupported(at, "an object that inherits from a list")
		}
	case *jsHost:
		m.unsupported(at, "all of "+x.name)
	}
	m.fail(at, "%s is not a list", describeNode(at))
	return nil
}

// steps is values for what a function Symbol.iterator of the config returned.
func (m *jsModule) steps(at jsread.Stmt, it any) (next func() (any, bool)) {
	switch x := it.(type) {
	case *jsIter:
		return x.next
	case *Obj:
	default:
		if isAnyObject(it) {
			m.unsupported(at, "going through "+describeNode(at))
		}
		m.fail(at, "%s has no iterator", describeNode(at))
	}
	if m.property(it, "return", at) != nil {
		m.unsupported(at, "an iterator with a function return()")
	}
	call, f := jsread.At(at.Offset()), m.property(it, "next", at)
	return func() (any, bool) {
		step := m.callWith(call, f, it, nil)
		if !isAnyObject(step) {
			m.fail(at, "next() of an iterator gives no object")
		}
		if truthy(m.property(step, "done", at)) {
			return nil, false
		}
		return m.property(step, "value", at), true
	}
}

func (m *jsModule) evalObject(s *jsScope, x *jsread.Object) any {
	o := ownObj()
	accessor := func(p jsread.Prop, name string) {
		g := &jsGetter{m: m, at: p.Value}
		if old, ok := o.prop(name); ok {
			if other, ok := old.(*jsGetter); ok {
				*g = *other
			}
		}
		f := m.eval(s, p.Value).(*jsFunc)
		f.parts().home = o
		if p.Getter {
			g.f = f
		} else {
			g.set = f
		}
		o.put(name, g, readOnly)
	}
	accessors := func(late []jsread.Prop) {
		for _, p := range late {
			accessor(p, fixedName(p))
		}
	}
	replaced, late, end := afterSpread(x.Props)
	for i, p := range x.Props {
		if i == end {
			accessors(late)
		}
		if p.Spread {
			m.copyEach(p.Value, m.eval(s, p.Value), func(name string, v any) { m.assign(p.Value, o, name, v, 0) })
			continue
		}
		name := p.Name
		if p.Computed != nil {
			name = m.propertyKey(p.Computed, m.eval(s, p.Computed))
		}
		if p.Default != nil {
			m.fail(p.Default, "unexpected = in an object")
		}
		if p.Getter || p.Setter {
			if i >= end {
				accessor(p, name)
			}
			continue
		}
		v := m.eval(s, p.Value)
		if fn, ok := p.Value.(*jsread.Func); ok && fn.Method {
			v.(*jsFunc).parts().home = o
		}
		switch {
		case p.Proto:
			if isAnyObject(v) || v == (jsread.Null{}) {
				m.inherit(p.Value, o, m.canInherit(p.Value, behind(v)))
			}
		case name == "__proto__":
			m.unsupported(p.Value, "a property with the name __proto__")
		case replaced[i]:
		case isSymbol(name):
			m.assign(p.Computed, o, name, v, 0)
		default:
			o.put(name, v, 0)
		}
	}
	if end == len(x.Props) {
		accessors(late)
	}
	return o
}

// fixedName is the name of a property if it is written as it is, and not worked out.
func fixedName(p jsread.Prop) string {
	if n, ok := p.Computed.(*jsread.Literal); ok && p.Number {
		return jsToString(n.Value)
	}
	return p.Name
}

// afterSpread tells how Node makes the properties of { ...x, a: 1, get b() {}, c: 2 },
// which begins with a spread: up to the next spread or computed name, which is at
// end, it leaves out what is there again further on, and makes the getters and
// setters last.
func afterSpread(props []jsread.Prop) (replaced map[int]bool, late []jsread.Prop, end int) {
	if len(props) < 3 || !props[0].Spread {
		return nil, nil, 0
	}
	fixed := func(p jsread.Prop) bool { return !p.Spread && (p.Computed == nil || p.Number) }
	for end = 1; end < len(props) && fixed(props[end]); end++ {
	}
	later := map[string]jsread.Prop{}
	for i := len(props) - 1; i > 0; i-- {
		p := props[i]
		if !fixed(p) || p.Proto {
			continue
		}
		name := fixedName(p)
		l, again := later[name]
		switch {
		case !again:
			later[name] = p
		case p.Getter && l.Setter || p.Setter && l.Getter: // both of them make the property
		default:
			if replaced == nil {
				replaced = map[int]bool{}
			}
			replaced[i] = i < end
			if l.Getter || l.Setter {
				later[name] = p
			}
		}
	}
	for i, p := range props[:end] {
		if (p.Getter || p.Setter) && !replaced[i] {
			late = append(late, p)
		}
	}
	return replaced, late, end
}

// copyEach hands what a value has to set, for { ...from } and Object.assign().
func (m *jsModule) copyEach(at jsread.Node, from any, set func(name string, v any)) {
	m.copyOthers(at, from, nil, set)
}

// copyOthers is copyEach without some names, which it does not read.
func (m *jsModule) copyOthers(at jsread.Stmt, from any, not map[string]bool, set func(name string, v any)) {
	o := m.run.props(from)
	_, isObj := from.(*Obj)
	for _, kv := range m.listed(at, from) {
		if not[kv.k] {
			continue
		}
		v, ok := kv.v, true
		if isObj && o.js != nil { // a getter or a setter can have changed it by now
			v, ok = o.prop(kv.k)
			ok = ok && o.attrs(kv.k)&hidden == 0
		}
		if ok {
			set(kv.k, m.run.read(from, v))
		}
	}
	if o == nil || o.js == nil {
		return
	}
	for _, k := range slices.Clone(o.js.hidden.keys()) {
		if v, ok := o.prop(k); ok && isSymbol(k) && !not[k] && o.attrs(k)&hidden == 0 {
			set(k, m.run.read(from, v))
		}
	}
}

// propertyKey is the name of the property that v means.
func (m *jsModule) propertyKey(at jsread.Node, v any) string {
	if symbol, ok := v.(jsSymbol); ok {
		return string(symbol)
	}
	return m.str(at, v)
}

// evalChain evaluates a.b[c](d); short reports that an optional ?. ended it. this
// is the value that has the property v: what v is called with as a method.
func (m *jsModule) evalChain(s *jsScope, n jsread.Node) (v, this any, short bool) {
	m.run.enter(m, n)
	v, this, short = m.evalLink(s, n)
	m.run.level--
	return v, this, short
}

func (m *jsModule) evalLink(s *jsScope, n jsread.Node) (v, this any, short bool) {
	switch x := n.(type) {
	case *jsread.Member:
		if _, ok := x.X.(*jsread.Super); ok {
			name := x.Name
			if x.Index != nil {
				name = m.propertyKey(x.Index, m.eval(s, x.Index))
			}
			v, this := m.superProperty(s, x, name)
			return v, this, false
		}
		obj, _, short := m.evalChain(s, x.X)
		obj = m.inBoth(x, obj, !x.Optional)
		if short || x.Optional && isNullish(obj) {
			return nil, nil, true
		}
		name := x.Name
		var key any
		if x.Index != nil {
			key = m.eval(s, x.Index)
		}
		if isNullish(obj) {
			if x.Index != nil && !isAnyObject(key) {
				name = m.propertyKey(x.Index, key)
			}
			m.fail(x, "cannot read %q of %s (%s)", name, describeNode(x.X), jsToString(obj))
		}
		if x.Index != nil {
			name = m.propertyKey(x.Index, key)
		}
		if isPrivate(x) {
			return m.privateMember(s, x, obj, name), obj, false
		}
		if e, ok := obj.(*jsExports); ok {
			if v, def, ok := e.onlyInJiti(m, name, x); ok {
				return v, def, false
			}
		}
		return m.property(obj, name, x), obj, false
	case *jsread.Call:
		if _, ok := x.Fn.(*jsread.Super); ok {
			frame, _ := s.frame()
			return m.callSuper(x, frame, m.evalList(s, x, x.Args)), nil, false
		}
		fn, this, short := m.evalChain(s, x.Fn)
		fn = m.inBoth(x, fn, !x.Optional)
		if short || x.Optional && isNullish(fn) {
			return nil, nil, true
		}
		if this == any(consoleObject) && fn != nil {
			m.forConsole(s, x)
			return m.callWith(x, fn, this, nil), nil, false
		}
		return m.callWith(x, fn, this, m.evalList(s, x, x.Args)), nil, false
	}
	return m.eval(s, n), nil, false
}

// call calls a function value.
func (m *jsModule) call(at jsread.Node, fn any, args []any) any { return m.callWith(at, fn, nil, args) }

// callWith is call for a function in which the word this means something.
func (m *jsModule) callWith(at jsread.Node, fn, this any, args []any) (result any) {
	r := m.run
	r.push(m, at)
	defer r.pop()
	switch f := function(fn).(type) {
	case *jsFunc:
		if f.inGo != nil {
			if v, ok := f.inGo(&jsCall{m: m, at: at, args: args}); ok {
				return v
			}
		}
		if f.fn.Class {
			m.notClass(at, f)
			m.fail(at, "a class can only be called with new")
		}
		return m.runFunc(at, f, &jsFrame{fn: f.fn, f: f, this: this, args: args})
	case *jsNative:
		c := &jsCall{name: f.name, m: m, at: at, args: args}
		if f.method == nil || sameKey(this, f.self) {
			return f.call(c)
		}
		if f.fits == nil || !f.fits(this) {
			m.unsupported(at, "."+f.name+"() of another value")
		}
		c.this = this
		return f.run(c)
	case *jsProxy:
		return m.callWith(at, f.of, this, args)
	case *jsNamedPlugin:
		return m.namedPlugin(at, f, args)
	case *jsPluginWithOptions:
		return f.make(m, at, args)
	case ConfigFunc:
		var a FuncArgs
		if len(args) > 0 {
			a.ColorOptions = r.colorOptions(args[0])
			if theme := m.themeArgument(args[0]); theme != nil {
				a.Theme = func(path string, def any) any { return r.value(m.call(at, theme, []any{path, def})) }
			}
		}
		return f(&a)
	case ColorFunc:
		return r.invoke(f, args...)
	}
	name := describeNode(at)
	if c, ok := at.(*jsread.Call); ok {
		name = describeNode(c.Fn)
	}
	mistake := m.mistake(at, "%s is not a function", name)
	if p := r.exportedOther(fn); p != nil { // an old version, which took no options
		return m.namedPlugin(at, p.instead(r.orPort(func() { panic(mistake) })), args)
	}
	panic(mistake)
}

// push and pop are around each call.
func (r *jsRun) push(m *jsModule, at jsread.Stmt) {
	if r.depth++; r.depth > maxCallDepth {
		m.unsupported(at, "a function that keeps calling itself")
	}
	r.calls = append(r.calls, nil)
}

func (r *jsRun) pop() { r.depth, r.calls = r.depth-1, r.calls[:len(r.calls)-1] }

// runFunc runs the code of a function.
func (m *jsModule) runFunc(at jsread.Node, f *jsFunc, call *jsFrame) (result any) {
	r := m.run
	r.calls[len(r.calls)-1] = f.m
	if f.fn.Async {
		r.tries++
		defer func() { r.tries--; result = promise(recover()) }()
	}
	s := newScope(f.scope)
	s.fn = s
	s.call = call
	if f.fn.Defaults { // an expression can't use the parameters that come later
		for _, p := range f.fn.Params {
			s.unready(p)
		}
		if f.fn.Rest != nil {
			s.unready(f.fn.Rest)
		}
	}
	for i, p := range f.fn.Params {
		var v any
		if i < len(call.args) {
			v = call.args[i]
		}
		f.m.bind(s, p, v, "let")
	}
	if f.fn.Rest != nil {
		f.m.bind(s, f.fn.Rest, &jsList{items: slices.Clone(call.args[min(len(f.fn.Params), len(call.args)):])}, "let")
	}
	if f.fn.Result != nil {
		return f.m.eval(s, f.fn.Result)
	}
	if f.fn.Defaults { // a function in these expressions doesn't see the variables of the body
		s = newScope(s)
	}
	f.m.declareVars(s, f.fn.Vars)
	if f.fn.Hoisted != nil && !f.m.strict(s, nil) {
		f.m.declareVars(s, f.fn.Hoisted)
	}
	v, _ := r.exec(f.m, s, f.fn.Body)
	return v
}

// promise is what an async function gives. All that the function does before its
// first await it does at once, in Node too, but nothing here can wait for its
// result. A mistake in it ends Node later on, whether or not a try is around the call.
func promise(mistake any) *jsHost {
	switch e := mistake.(type) {
	case nil:
		return &jsHost{name: "a promise"}
	case *posError:
		e.final = true
	}
	panic(mistake)
}

// themeArgument finds the theme function in what a theme section is called
// with, when a config calls one itself.
func (m *jsModule) themeArgument(v any) any {
	switch x := v.(type) {
	case *Obj:
		return m.run.get(x, "theme")
	case *jsNative:
		return x.props.lookup("theme")
	}
	return nil
}

// What values have besides their own properties.
var (
	objectMethods = []string{"__proto__", "constructor", "hasOwnProperty", "isPrototypeOf", "propertyIsEnumerable", "toLocaleString", "toString", "valueOf"}
	arrayMethods  = []string{"at", "copyWithin", "entries", "every", "fill", "filter", "find", "findIndex", "findLast", "findLastIndex",
		"flat", "flatMap", "forEach", "includes", "indexOf", "keys", "lastIndexOf", "map", "pop", "push", "reduce", "reduceRight",
		"reverse", "shift", "slice", "some", "sort", "splice", "toReversed", "toSorted", "toSpliced", "unshift", "values", "with"}
	stringMethods = []string{"at", "charAt", "charCodeAt", "codePointAt", "concat", "endsWith", "includes", "indexOf", "isWellFormed",
		"lastIndexOf", "localeCompare", "match", "matchAll", "normalize", "padEnd", "padStart", "repeat", "replace", "replaceAll", "search",
		"slice", "split", "startsWith", "substr", "substring", "toLocaleLowerCase", "toLocaleUpperCase", "toLowerCase", "toUpperCase",
		"toWellFormed", "trim", "trimEnd", "trimLeft", "trimRight", "trimStart"}
	numberMethods   = []string{"toExponential", "toFixed", "toPrecision"}
	functionMethods = []string{"apply", "arguments", "bind", "call", "caller", "length", "name", "prototype"}
	// Only newer versions of Node have these.
	iteratorMethods = []string{"drop", "every", "filter", "find", "flatMap", "forEach", "map", "reduce", "some", "take", "toArray"}
)

func isList(v any) bool {
	_, ok := listOf(v)
	_, isArguments := v.(*jsArguments)
	return ok || isArguments
}

// fitsList tells of what a method of lists can be called on: slice() makes a list of
// anything that has a length.
func fitsList(method string) func(v any) bool {
	if method != "slice" {
		return isList
	}
	return func(v any) bool {
		_, isIter := v.(*jsIter)
		_, isObj := v.(*Obj)
		return isIter || isObj || isText(v) || isList(v)
	}
}

func isText(v any) bool { _, ok := v.(string); return ok }

func isAny(any) bool { return true }

// property reads one property of a value that is not null or undefined.
func (m *jsModule) property(v any, name string, at jsread.Stmt) any {
	var method func(c *jsCall) any
	var methods []string      // that JavaScript has
	var fits func(v any) bool // see jsNative
	if e, ok := m.run.props(v).prop(name); ok {
		return m.read(at, v, e)
	}
	m.onlyInJiti(at, v, name)
	end := above(v) // where what the config made ends
	if f, ok := v.(*jsFunc); ok && slices.Contains(sloppyFunction, name) {
		if e, _, ok := m.own(at, f, name); ok {
			return m.read(at, v, e)
		} else if name == "prototype" && end == functionPrototype {
			return nil // only what new can call has one
		}
	}
	if inheritsMore(v) {
		var e any
		if e, _, end = m.inherited(at, v, name); end == nil {
			return m.read(at, v, e)
		}
		if f, ok := end.(*jsNative); ok { // a class that extends JavaScript's Error
			if !slices.Contains(functionMethods, name) && !slices.Contains(objectMethods, name) {
				return m.property(f, name, at)
			}
			end = functionPrototype
		}
		if end == (jsread.Null{}) {
			return nil
		}
	}
	if isSymbol(name) {
		return m.symbolProperty(v, name, at)
	}
	if name == "__proto__" {
		return m.prototype(at, v)
	}
	switch x := v.(type) {
	case *jsProxy:
		return m.call(at, x.trap(m, at), []any{x.of, name, x})
	case *Obj:
		method, fits = objectPrototypeMethod(name), isAny
		switch end {
		case arrayPrototype:
			methods = append(slices.Clip(arrayMethods), "concat", "join", "length")
		case functionPrototype:
			methods = functionMethods
		}
		if end != any(objectPrototype) && (name == "toString" || name == "valueOf" || name == "constructor") {
			m.unsupported(at, "."+name)
		}
	case *jsHost:
		if e, ok := x.props.Get(name); ok {
			return m.read(at, v, e)
		}
		if x.node != nil {
			if e, ok := x.node.get(m, at, name); ok {
				return e
			}
		}
		if x.methods != nil {
			method, fits = x.methods(name), isAny
		}
		switch x {
		case objectPrototype:
			method, fits = objectPrototypeMethod(name), isAny
		case arrayPrototype:
			method, fits = listMethod(name), fitsList(name)
		case stringPrototype:
			method, fits = stringMethod(name), isText
		case functionPrototype:
			method, fits = functionPrototypeMethod(name), isFunction
		case booleanPrototype:
			method, fits = booleanPrototypeMethod(name), isBoolean
		case globalThis:
			return m.globalProperty(name, at)
		}
		if method == nil && name != "toString" && name != "valueOf" && strings.HasSuffix(x.name, ".prototype") {
			method, fits = objectPrototypeMethod(name), isAny
		}
		if method == nil && !slices.Contains(objectMethods, name) {
			if x.library {
				return m.libraryProperty(x.name, name, at)
			}
			if x.names != nil && !slices.Contains(x.names, name) {
				return nil
			}
		}
		if method == nil && strings.HasPrefix(x.name, "a ") {
			m.unsupported(at, "."+name+" of "+x.name)
		} else if method == nil {
			m.unsupported(at, x.name+"."+name)
		}
	case *jsExports:
		if x.raw != nil {
			return x.property(m, name, at)
		}
		return m.property(&x.jsHost, name, at)
	case *jsList, []any:
		items, _ := listOf(x)
		if name == "length" {
			return float64(len(items))
		}
		if i, ok := isArrayIndex(name); ok && i < uint64(len(items)) {
			return items[i]
		}
		if l, ok := x.(*jsList); ok {
			if e, ok := l.props.Get(name); ok {
				return e
			}
		}
		method, methods, fits = listMethod(name), arrayMethods, fitsList(name)
	case *jsArguments:
		if name == "length" {
			return float64(len(x.items))
		}
		if i, ok := isArrayIndex(name); ok && i < uint64(len(x.items)) {
			return x.at(int(i))
		}
		if name == "callee" {
			m.unsupported(at, "arguments.callee")
		}
	case string:
		i, isIndex := isArrayIndex(name)
		if isIndex || name == "length" {
			units := m.units(at, x)
			switch {
			case !isIndex:
				return float64(len(units))
			case i < uint64(len(units)):
				return m.text(at, units[i:i+1])
			}
			return nil
		}
		method, methods, fits = stringMethod(name), stringMethods, isText
	case float64:
		method, methods = numberMethod(name), numberMethods
	case *RegExp:
		switch name {
		case "source":
			return x.Source
		case "flags":
			flags := strings.Split(x.Flags, "")
			slices.Sort(flags)
			return strings.Join(flags, "")
		}
		if method = regexpMethod(name); method == nil {
			m.unsupported(at, "a regular expression's "+name)
		}
	case *jsMap:
		if name == "size" {
			return float64(len(x.at))
		}
		if method = x.method(name); method == nil {
			m.unsupported(at, "."+name)
		}
	case *jsIter:
		if name == "next" {
			fits = func(v any) bool { _, ok := v.(*jsIter); return ok }
			method = func(c *jsCall) any {
				v, ok := c.this.(*jsIter).next()
				result := ownObj()
				result.Set("value", v)
				result.Set("done", !ok)
				return result
			}
		}
		methods = iteratorMethods
	case *jsNative:
		if e, ok := x.props.Get(name); ok {
			return e
		}
		if x.methods != nil {
			method = x.methods(name)
			// Array.from() makes a list of the class that it is called on.
			fits = func(this any) bool { return x.name != "Array" || this == v || !isFunction(this) }
		}
		if method == nil {
			method = functionMethod(v, name)
		}
		switch {
		case x.library && name == "name":
			return x.name
		case x.library && name == "prototype" && slices.Contains(jsErrors, x.name):
			return m.errorPrototype(x.name)
		}
		switch {
		case method != nil || slices.Contains(functionMethods, name) || slices.Contains(objectMethods, name):
		case x.library:
			return m.libraryProperty(x.name, name, at)
		case x.partly || slices.Contains(x.names, name):
			m.unsupported(at, x.name+"."+name)
		}
		methods = functionMethods
	case *jsNamedPlugin, *jsPluginWithOptions, *PluginDef:
		if slices.Contains(m.firstNames(at, v), name) {
			if name == "__isOptionsFunction" {
				return true
			}
			m.unsupported(at, "looking inside a plugin")
		}
		if isFunction(v) {
			method, methods = functionMethod(v, name), functionMethods
		} else {
			method = objectPrototypeMethod(name)
		}
		fits = isAny
	case bool:
	default:
		if end == any(objectPrototype) { // a function with another prototype than other ones
			method, fits = objectPrototypeMethod(name), isAny
		} else if isFunction(v) {
			method, methods = functionMethod(v, name), functionMethods
		}
	}
	switch {
	case method != nil:
	case !isFunction(v):
		method = anyMethod(name)
	case name == "hasOwnProperty" || name == "propertyIsEnumerable" || name == "isPrototypeOf":
		method, fits = objectPrototypeMethod(name), isAny
	}
	if method != nil {
		return m.method(v, name, method, fits)
	}
	if name == "constructor" {
		if c := m.constructor(v); c != nil {
			return c
		}
	}
	if containsStr(methods, name) || containsStr(objectMethods, name) {
		m.unsupported(at, "."+name)
	}
	return nil
}

// method is a function of JavaScript as the value v has it.
func (m *jsModule) method(v any, name string, method func(c *jsCall) any, fits func(v any) bool) *jsNative {
	n := &jsNative{name: name, method: method, self: v, fits: fits, of: methodsOf(v)}
	n.call = func(c *jsCall) any {
		c.this = v
		return n.run(c)
	}
	return n
}

// read is the value of a property that code reads at this place.
func (m *jsModule) read(at jsread.Stmt, v, property any) any {
	if g, ok := property.(*jsGetter); ok && g.no != "" {
		m.unsupported(at, g.no)
	}
	return m.run.read(v, property)
}

// constructor is what simple values are made with, or nil.
func (m *jsModule) constructor(v any) any {
	name := ""
	switch x := v.(type) {
	case *Obj, *PluginDef:
		name = "Object"
	case *jsList, []any:
		name = "Array"
	case string:
		name = "String"
	case float64:
		name = "Number"
	case bool:
		name = "Boolean"
	case *jsFunc:
		if name = "Function"; x.fn.Async || x.fn.Yields {
			return nil
		}
	default:
		return nil
	}
	c, _ := m.global(&jsread.Ident{Name: name})
	return c
}

func (m *jsModule) evalUnary(s *jsScope, x *jsread.Unary) any {
	switch x.Op {
	case "delete":
		t, ok := x.X.(*jsread.Member)
		if !ok || isPrivate(t) {
			m.unsupported(x, "this delete")
		}
		to := m.refer(s, t)
		v, name := to.obj, m.nameOf(&to)
		f, isFunc := v.(*jsFunc)
		l, isList := v.(*jsList)
		if _, isObj := v.(*Obj); !isObj && !isFunc && !isList && isAnyObject(v) {
			m.unsupported(x, "this delete")
		}
		_, attrs, ok := m.own(x, v, name)
		if !ok {
			return true
		}
		if attrs&permanent != 0 {
			if m.strict(s, nil) {
				m.fail(x, "%q can't be deleted", name)
			}
			return false
		}
		if isFunc && slices.Contains(m.firstNames(x, f), name) {
			m.unsupported(x, "this delete")
		}
		m.changes(x, v, name)
		if i, isIndex := isArrayIndex(name); isIndex && isList {
			l.remove(int(i))
			return true
		}
		m.run.props(v).drop(name)
		return true
	case "typeof":
		if id, ok := x.X.(*jsread.Ident); ok && s.find(id.Name) == nil {
			if f, _ := s.frame(); id.Name == "arguments" && f.fn != nil {
				return "object"
			}
			if t := globalTypes[id.Name]; t != "" {
				return t
			}
			if _, ok := m.global(id); !ok {
				return "undefined"
			}
		}
		return jsTypeof(m.eval(s, x.X))
	}
	v := m.eval(s, x.X)
	switch x.Op {
	case "!":
		return !truthy(v)
	case "void":
		return nil
	case "-":
		return -m.num(x, v)
	case "+":
		return m.num(x, v)
	case "~":
		return float64(^toInt32(m.num(x, v)))
	}
	m.unsupported(x, "the "+x.Op+" operator")
	return nil
}

func jsTypeof(v any) string {
	switch v.(type) {
	case nil:
		return "undefined"
	case string:
		return "string"
	case float64:
		return "number"
	case bool:
		return "boolean"
	case jsSymbol:
		return "symbol"
	case jsread.BigInt:
		return "bigint"
	}
	if isFunction(v) {
		return "function"
	}
	return "object"
}

func isFunction(v any) bool {
	switch x := v.(type) {
	case *jsFunc, *jsNative, *jsProxy, *jsPluginWithOptions, ConfigFunc, ColorFunc:
		return true
	case *jsNamedPlugin:
		return len(npmPluginNames[x.name]) != len(pluginNames)
	case *jsExports:
		return isFunction(x.raw)
	}
	return v == functionPrototype
}

func (m *jsModule) evalBinary(s *jsScope, x *jsread.Binary) any {
	if name, ok := x.L.(*jsread.Private); ok && x.Op == "in" {
		v := behind(m.eval(s, x.R))
		if !isAnyObject(v) {
			m.fail(x, "the in operator needs an object")
		}
		_, ok := m.privates(v, false)[m.private(s, name, name.Name)]
		return ok
	}
	l := m.eval(s, x.L)
	switch x.Op {
	case "&&":
		if !truthy(l) {
			return l
		}
		return m.eval(s, x.R)
	case "||":
		if truthy(l) {
			return l
		}
		return m.eval(s, x.R)
	case "??":
		if !isNullish(l) {
			return l
		}
		return m.eval(s, x.R)
	}
	return m.operate(x, x.Op, l, m.eval(s, x.R))
}

func (m *jsModule) operate(at jsread.Node, op string, l, r any) any {
	switch op {
	case ",":
		return r
	case "+":
		l, r = m.primitive(at, l), m.primitive(at, r)
		_, ls := l.(string)
		_, rs := r.(string)
		if ls || rs {
			s := m.str(at, l) + m.str(at, r)
			m.grow(at, len(s), len(s))
			return s
		}
		return m.num(at, l) + m.num(at, r)
	case "-":
		return m.num(at, l) - m.num(at, r)
	case "*":
		return m.num(at, l) * m.num(at, r)
	case "/":
		return m.num(at, l) / m.num(at, r)
	case "%":
		return math.Mod(m.num(at, l), m.num(at, r))
	case "**":
		return jsmath.Pow(m.num(at, l), m.num(at, r))
	case "===":
		m.notSameProxy(at, l, r)
		if f, ok := l.(*jsNative); ok && f.method != nil && !sameValue(l, r) {
			if g, ok := r.(*jsNative); ok && (g.method != nil || g.name == f.name) {
				m.unsupported(at, "comparing two functions of JavaScript") // some have two names, or are in two places
			}
		}
		return sameValue(l, r)
	case "!==":
		return !m.operate(at, "===", l, r).(bool)
	case "==":
		if isNullish(l) || isNullish(r) {
			return isNullish(l) && isNullish(r)
		}
		if m.run.noNumber(l) && !isText(r) || m.run.noNumber(r) && !isText(l) {
			return m.operate(at, "===", l, r)
		}
		if jsTypeof(l) != jsTypeof(r) {
			l, r = m.primitive(at, l), m.primitive(at, r)
			if jsTypeof(l) != jsTypeof(r) {
				return m.num(at, l) == m.num(at, r)
			}
		}
		return m.operate(at, "===", l, r)
	case "!=":
		return !m.operate(at, "==", l, r).(bool)
	case "<", ">", "<=", ">=":
		if m.run.noNumber(l) && hasNumber(r) || m.run.noNumber(r) && hasNumber(l) {
			return false
		}
		l, r = m.primitiveFor(at, l, "number"), m.primitiveFor(at, r, "number")
		var less, greater bool
		ls, ok1 := l.(string)
		rs, ok2 := r.(string)
		if ok1 && ok2 {
			less, greater = utf16Less(ls, rs), utf16Less(rs, ls)
		} else {
			a, b := m.num(at, l), m.num(at, r)
			less, greater = a < b, a > b
			if a != a || b != b { // NaN
				return false
			}
		}
		return map[string]bool{"<": less, ">": greater, "<=": !greater, ">=": !less}[op]
	case "in":
		host, isHost := r.(*jsHost)
		_, isArguments := r.(*jsArguments)
		if isObject(r) || isFunction(r) || isArguments || isHost && host.names != nil {
			name := m.propertyKey(at, l)
			_, _, ok := m.own(at, r, name)
			return ok || m.inherits(at, r, name)
		}
		if !isAnyObject(r) {
			m.fail(at, "the in operator needs an object, not %s", jsTypeof(r))
		}
	case "instanceof":
		switch class := function(r).(type) {
		case *jsFunc:
			return m.madeBy(at, l, class)
		case *jsNative:
			if class.library {
				return m.isInstance(at, l, class.name)
			} else if class.make != nil {
				return m.isCSS(at, l, class.name)
			}
		}
		if !isFunction(r) && !isHost(r) {
			m.fail(at, "what is on the right of instanceof is not a function")
		}
	case "&":
		return float64(toInt32(m.num(at, l)) & toInt32(m.num(at, r)))
	case "|":
		return float64(toInt32(m.num(at, l)) | toInt32(m.num(at, r)))
	case "^":
		return float64(toInt32(m.num(at, l)) ^ toInt32(m.num(at, r)))
	case "<<":
		return float64(toInt32(m.num(at, l)) << (toInt32(m.num(at, r)) & 31))
	case ">>":
		return float64(toInt32(m.num(at, l)) >> (toInt32(m.num(at, r)) & 31))
	case ">>>":
		return float64(uint32(toInt32(m.num(at, l))) >> (toInt32(m.num(at, r)) & 31))
	}
	m.unsupported(at, "the "+op+" operator here")
	return nil
}

// jsRef is a variable or a property that code reads and changes.
type jsRef struct {
	s    *jsScope
	at   jsread.Node // the *jsread.Ident or *jsread.Member
	v    *jsVar      // nil for one that the config does not declare
	obj  any         // what has the property
	name string      // that of the property
	key  any         // an object to make the name of, each time that the property is used
}

// refer finds what a target means. Whether that can be read or changed only matters when it is.
func (m *jsModule) refer(s *jsScope, target jsread.Node) jsRef {
	to := jsRef{s: s, at: target}
	switch t := target.(type) {
	case *jsread.Ident:
		to.v = s.find(t.Name)
	case *jsread.Member:
		if _, ok := t.X.(*jsread.Super); ok {
			m.unsupported(t, "changing a property of super")
		}
		to.obj, to.name = m.eval(s, t.X), t.Name
		if t.Index != nil {
			if key := m.eval(s, t.Index); isAnyObject(key) {
				to.key = key
			} else {
				to.name = m.propertyKey(t.Index, key)
			}
		}
	default:
		m.eval(s, target) // an Unsupported node
	}
	return to
}

// nameOf is the name of a property that is used now.
func (m *jsModule) nameOf(to *jsRef) string {
	t := to.at.(*jsread.Member)
	if isNullish(to.obj) {
		m.fail(t, "%s is %s", describeNode(t.X), jsToString(to.obj))
	}
	if to.key != nil {
		return m.propertyKey(t.Index, to.key)
	}
	return to.name
}

// value reads a variable or a property.
func (m *jsModule) value(to *jsRef) any {
	switch t := to.at.(type) {
	case *jsread.Ident:
		if to.v == nil {
			return m.lookup(to.s, t)
		}
		return m.variable(t, to.v)
	case *jsread.Member:
		name := m.nameOf(to)
		if isPrivate(t) {
			return m.privateMember(to.s, t, to.obj, name)
		}
		return m.property(to.obj, name, t)
	}
	return nil
}

// put gives a variable or a property a value.
func (m *jsModule) put(to *jsRef, v any) {
	switch t := to.at.(type) {
	case *jsread.Ident:
		switch {
		case to.v == nil:
			if _, ok := m.global(t); !ok && m.strict(to.s, nil) {
				m.fail(t, "%s is not defined", t.Name)
			}
			m.setGlobal(t, t.Name, v)
		case to.v.unready:
			m.fail(t, "%s is used before its declaration", t.Name)
		case to.v.ownName && !m.strict(to.s, nil):
		case to.v.constant:
			m.fail(t, "%s is a constant", t.Name)
		default:
			to.v.value, to.v.get = v, nil
		}
	case *jsread.Member:
		name := m.nameOf(to)
		if isPrivate(t) {
			m.setPrivate(to.s, t, to.obj, name, v)
			return
		}
		m.setProperty(t, to.obj, name, v, m.strict(to.s, nil))
	}
}

// setLength is list.length = v.
func (m *jsModule) setLength(at jsread.Stmt, l *jsList, v any) {
	if isAnyObject(v) {
		m.num(at, v) // JavaScript asks an object twice
	}
	n := m.num(at, v)
	switch {
	case n != math.Trunc(n) || n < 0 || n >= 1<<32:
		m.fail(at, "a list can't have that length")
	case n > maxJSLength:
		m.unsupported(at, "a list of that length")
	case n < float64(len(l.items)):
		l.items = l.items[:int(n):int(n)]
		for i := range l.left {
			if i >= int(n) {
				l.fill(i)
			}
		}
		l.holes = l.holes && n > 0
	case n > float64(len(l.items)):
		m.grow(at, int(n), itemSize*(int(n)-len(l.items)))
		l.extend(int(n))
	}
}

// setProperty is obj[name] = v. Where that is not possible it is an error in strict
// mode, and otherwise nothing happens.
func (m *jsModule) setProperty(at jsread.Node, obj any, name string, v any, strict bool) {
	switch o := obj.(type) {
	case *jsList:
		m.changes(at, o, name)
		i, ok := isArrayIndex(name)
		switch {
		case ok && i < maxJSLength:
			if more := int(i) + 1 - len(o.items); more > 0 {
				m.grow(at, int(i), itemSize*more)
			}
			o.set(int(i), v)
			return
		case name == "length":
			m.setLength(at, o, v)
			return
		}
	case string, float64, bool, jsSymbol, jsread.BigInt:
		if name == "__proto__" {
			m.unsupported(at, "this assignment")
		}
		if strict {
			m.fail(at, "%s can't have a property %q of its own", describeNode(at.(*jsread.Member).X), name)
		}
		return
	case *jsArguments:
		if i, ok := isArrayIndex(name); ok && i < uint64(len(o.items)) {
			o.set(int(i), v)
			return
		}
	case *jsHost:
		if o == globalThis {
			m.setGlobal(at, name, v)
			return
		}
		if o.node != nil {
			o.node.set(m, at, name, v)
			return
		}
		if o == m.run.env {
			o.props.Set(name, m.str(at, v))
			return
		}
	case *jsFunc:
		m.notClass(at, o)
		_, defined := m.run.props(o).prop(name)
		if !defined && (name == "length" || name == "name") { // they can only be defined
			if strict {
				m.fail(at, "%q can't be changed", name)
			}
			return
		}
		if name == "prototype" && o.isConstructor() {
			if o.more != nil && o.more.fixed {
				if strict {
					m.fail(at, "%q can't be changed", name)
				}
				return
			}
			m.assign(at, o, name, v, 0)
			return
		}
	case *jsNative:
		if o.library && o.name == "Error" && name == prepareStack {
			m.run.prepareStack = &v
			return
		}
	}
	props := m.run.props(obj)
	old, ok := props.prop(name)
	attrs := props.attrs(name)
	if !ok {
		attrs = 0
		var end any
		if inheritsMore(obj) {
			if old, attrs, end = m.inherited(at, obj, name); end == functionPrototype && slices.Contains(functionMethods, name) || end == arrayPrototype && name == "length" {
				m.unsupported(at, "this assignment")
			}
		}
		if name == "__proto__" && old == nil {
			if end != (jsread.Null{}) && (isAnyObject(v) || v == (jsread.Null{})) {
				m.setPrototype(at, obj, v)
			} else if end == (jsread.Null{}) {
				m.unsupported(at, "a property with the name __proto__")
			}
			return
		}
	}
	g, isGetter := old.(*jsGetter)
	o, isObj := obj.(*Obj)
	switch {
	case isGetter && g.no != "":
		m.unsupported(at, g.no)
	case isGetter && g.of != nil:
		m.unsupported(at, "this assignment")
	case isGetter && g.set != nil:
		m.callWith(at, g.set, obj, []any{v})
		return
	case isGetter || attrs&readOnly != 0 || !ok && isObj && o.js != nil && o.js.frozen:
		if strict {
			m.fail(at, "%q can't be changed", name)
		}
		return
	}
	if !ok {
		attrs = 0 // it is a new one, also if there is one with that name that it inherits
	}
	m.changes(at, obj, name)
	m.assign(at, obj, name, v, attrs)
}

func (m *jsModule) evalAssign(s *jsScope, x *jsread.Assign) any {
	if p, ok := x.Target.(*jsread.Pattern); ok {
		v := m.eval(s, x.Value)
		m.bind(s, p, v, "")
		return v
	}
	to := m.refer(s, x.Target)
	op := strings.TrimSuffix(x.Op, "=")
	switch op {
	case "":
	case "&&", "||", "??":
		old := m.value(&to)
		if op == "&&" && !truthy(old) || op == "||" && truthy(old) || op == "??" && !isNullish(old) {
			return old
		}
	default:
		old := m.value(&to)
		v := m.operate(x, op, old, m.eval(s, x.Value))
		m.put(&to, v)
		return v
	}
	v := m.eval(s, x.Value)
	m.put(&to, v)
	return v
}

// ---- values ----

func isNullish(v any) bool { return v == nil || v == jsread.Null{} }

func isObject(v any) bool {
	switch v.(type) {
	case *Obj, *jsList, []any, *PluginDef:
		return true
	case *jsNamedPlugin:
		return !isFunction(v)
	}
	return false
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil, jsread.Null:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && x == x
	case string:
		return x != ""
	case jsread.BigInt:
		return x != "0"
	}
	return true
}

// sameKey is sameValue for includes(), Set and Map, where NaN is NaN.
func sameKey(a, b any) bool { return sameValue(a, b) || a != a && b != b }

func sameValue(a, b any) bool {
	la, ok1 := a.([]any)
	lb, ok2 := b.([]any)
	if ok1 || ok2 {
		return ok1 && ok2 && len(la) > 0 && len(lb) > 0 && &la[0] == &lb[0]
	}
	for _, v := range []any{a, b} {
		switch v.(type) {
		case ConfigFunc, ColorFunc: // Go functions can't be compared
			return false
		}
	}
	if f, ok := a.(*jsNative); ok && f.of != nil {
		g, ok := b.(*jsNative)
		return ok && g.of == f.of && g.name == f.name
	}
	return a == b
}

// hasNumber tells of the simple values that an operator makes a number of.
func hasNumber(v any) bool {
	switch v.(type) {
	case nil, jsread.Null, float64, bool:
		return true
	}
	return false
}

// methodsOf is what has the methods of a value, always the same one, or nil.
func methodsOf(v any) any {
	switch v.(type) {
	case *jsHost, *jsNative:
		return v
	case *Obj:
		return objectPrototype
	case *jsList, []any:
		return arrayPrototype
	case string:
		return stringPrototype
	case *jsFunc:
		return functionPrototype
	}
	return nil
}

// jsToString is String(v) for the simple values.
func jsToString(v any) string {
	if v == (jsread.Null{}) {
		return "null"
	}
	return jsString(v)
}

// str converts a value to a string as JavaScript does.
func (m *jsModule) str(at jsread.Node, v any) string {
	if m.customized(v) {
		v = simpleValue(m, at, v, "string")
	}
	return m.plainText(at, v)
}

// plainText is str for a value for which the config has no function that does it.
func (m *jsModule) plainText(at jsread.Node, v any) string {
	if isFunction(v) {
		m.unsupported(at, "the text of a function")
	}
	switch x := v.(type) {
	case *jsList, []any:
		items, _ := listOf(x)
		return m.join(at, items, ",")
	case *Obj, *PluginDef, *jsNamedPlugin:
		return "[object Object]"
	case jsSymbol:
		m.unsupported(at, "the text of a symbol")
	case jsread.BigInt:
		return string(x)
	case *jsHost:
		switch {
		case x == m.run.env:
			return "[object Object]"
		case x.text != nil:
			return *x.text
		case x.node != nil:
			return x.node.print(m, at)
		}
		m.unsupported(at, "the text of "+describeNode(at))
	case *jsMap, *jsIter:
		m.unsupported(at, "the text of "+describeNode(at))
	case *jsArguments:
		return "[object Arguments]"
	}
	return jsToString(v)
}

// primitive makes a simple value of an object or a function, as an operator does.
func (m *jsModule) primitive(at jsread.Node, v any) any { return m.primitiveFor(at, v, "default") }

// primitiveFor is primitive for an operator that wants a "number", or takes what comes by
// "default".
func (m *jsModule) primitiveFor(at jsread.Node, v any, want string) any {
	switch v.(type) {
	case nil, jsread.Null, string, float64, bool, jsSymbol, jsread.BigInt:
		return v
	}
	if m.customized(v) {
		return simpleValue(m, at, v, want)
	}
	return m.plainText(at, v)
}

// num converts a value to a number as JavaScript does.
func (m *jsModule) num(at jsread.Node, v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		return jsmath.Number(x)
	case nil:
		return math.NaN()
	case jsread.Null:
		return 0
	case bool:
		if x {
			return 1
		}
		return 0
	case jsread.BigInt:
		m.unsupported(at, "computing with a BigInt")
	}
	switch {
	case m.run.noNumber(v):
		return math.NaN()
	case m.customized(v):
		return m.num(at, simpleValue(m, at, v, "number"))
	}
	return m.num(at, m.plainText(at, v))
}

// describeNode names an expression in an error: theme.colors.blue.
func describeNode(n jsread.Stmt) string {
	var parts []string // the last comes first
	for len(parts) < 20 {
		switch x := n.(type) {
		case *jsread.Ident:
			return x.Name + reversed(parts)
		case *jsread.Member:
			n = x.X
			name := "." + x.Name
			if x.Index != nil {
				name = "[...]"
				if l, ok := x.Index.(*jsread.Literal); ok {
					if s, ok := l.Value.(string); ok {
						name = "[" + strconv.Quote(s) + "]"
					}
				}
			}
			parts = append(parts, name)
			continue
		case *jsread.Call:
			n = x.Fn
			parts = append(parts, "()")
			continue
		}
		break
	}
	return "this value" + reversed(parts)
}

func reversed(parts []string) string {
	slices.Reverse(parts)
	return strings.Join(parts, "")
}

// catchBuildError turns the errors that the build and the config reader
// throw into a returned one.
func catchBuildError(err *error) {
	r := recover()
	if r == nil {
		return
	}
	if e, ok := r.(error); ok {
		var (
			b *BuildError
			p *posError
			u *UnsupportedError
			s *jsread.Error
		)
		if errors.As(e, &b) || errors.As(e, &p) || errors.As(e, &u) || errors.As(e, &s) {
			*err = e
			return
		}
	}
	panic(r)
}
