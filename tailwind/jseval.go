package tailwind

// Working out the values in a config file (see jsconfig.go): declarations,
// expressions, loops and functions. The library is in jslib.go, and the global
// names are in jsglobal.go. JavaScript's undefined is nil and its null is
// jsread.Null while a file is read; both become nil in the config.

import (
	"cmp"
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
	// returns is set for what is no mistake: the function return() of a generator lets its code
	// end where it waits, but not without the finally of a try statement around that.
	returns bool
	byFile  bool // final only because an import ran the file with it
	atLink  bool // Node finds it at an import statement, before it runs anything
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
		helper  bool                // it is one that a module of Tailwind exports
		library bool                // it is JavaScript's own: libraryNames has the names of all
		v8      bool                // it is not written in JavaScript, as some of Node are, so its text is known
		names   []string            // what Object.getOwnPropertyNames() lists before props; nil: not known
		make    func(c *jsCall) any // for a class: what new does

		// For the method of the value self there is also the method for any value that
		// fits, which .call() can give it. of is what has it for all such values.
		method func(c *jsCall) any
		self   any
		fits   func(v any) bool
		of     any

		// For a function that a config file made with .bind(): of what, and where.
		bound *jsBound
		m     *jsModule
		at    jsread.Node

		port *jsPort // for the handler of a plugin that is written in Go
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
		like any // for a method of lists that was called on something else, of which this is a list now
		args []any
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
	toLabel // and beyond that a number for each label, see breakTo
)

// breakTo and continueTo are how a statement ends that jumps to a label.
func breakTo(label int) jsEnd    { return toLabel + jsEnd(2*label) }
func continueTo(label int) jsEnd { return toLabel + jsEnd(2*label+1) }

// inLoop tells what a loop with these labels does when its body ended: go on with the next
// run, or end itself in the way that it returns.
func (e jsEnd) inLoop(labels []int) (goesOn bool, end jsEnd) {
	switch {
	case e == atEnd || e == byContinue:
		return true, atEnd
	case e == byBreak:
		return false, atEnd
	}
	return slices.ContainsFunc(labels, func(label int) bool { return e == continueTo(label) }), e
}

// exec runs statements. result is what a return statement returns.
func (r *jsRun) exec(m *jsModule, s *jsScope, body []jsread.Stmt) (result any, end jsEnd) {
	if len(body) == 0 {
		return nil, atEnd
	}
	r.enter(m, body[0])
	result, end = r.runAll(m, s, body)
	r.level--
	return result, end
}

// block is exec with a scope of its own, if the statements declare something.
func (r *jsRun) block(m *jsModule, s *jsScope, body *jsread.Body) (result any, end jsEnd) {
	if body.Scope == nil {
		return r.exec(m, s, body.Stmts)
	}
	s = r.newScope(s, body.Scope)
	m.hoist(s)
	result, end = r.exec(m, s, body.Stmts)
	r.free(s)
	return result, end
}

func (r *jsRun) runAll(m *jsModule, s *jsScope, body []jsread.Stmt) (result any, end jsEnd) {
	for _, st := range body {
		switch d := st.(type) {
		case *jsread.FuncDecl:
			if d.Hoisted && !m.strict(s, nil) {
				*s.fn.get(d.Func.Name) = jsVar{value: s.vars[d.Index].value}
			}
		case *jsread.VarDecl:
			var v any
			if d.Init == nil {
				if d.Kind == "var" {
					continue // it is there already
				}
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
			branch := &d.Else
			if truthy(m.eval(s, d.Test)) {
				branch = &d.Then
			}
			result, end = r.block(m, s, branch)
		case *jsread.Block:
			result, end = r.block(m, s, &d.Body)
		case *jsread.Loop:
			result, end = r.loop(m, s, d)
		case *jsread.ForOf:
			result, end = r.forOf(m, s, d)
		case *jsread.Switch:
			result, end = r.choose(m, s, d)
		case *jsread.Labeled:
			if result, end = r.block(m, s, &d.Body); end == breakTo(d.Label) {
				end = atEnd
			}
		case *jsread.Break:
			if d.Label != 0 {
				return nil, breakTo(d.Label)
			}
			return nil, byBreak
		case *jsread.Continue:
			if d.Label != 0 {
				return nil, continueTo(d.Label)
			}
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

// loop runs for (...; ...; ...), while and do.
func (r *jsRun) loop(m *jsModule, s *jsScope, d *jsread.Loop) (result any, end jsEnd) {
	if d.Scope == nil {
		r.exec(m, s, d.Init)
		return r.repeat(m, s, d, false)
	}
	s = r.newScope(s, d.Scope)
	r.exec(m, s, d.Init)
	result, end = r.repeat(m, s, d, d.Scope.Kept)
	r.free(s)
	return result, end
}

// repeat runs a loop from its first test on. With kept set, each run has variables of its own, which
// functions made in it keep.
func (r *jsRun) repeat(m *jsModule, s *jsScope, d *jsread.Loop, kept bool) (any, jsEnd) {
	for first := true; ; first = false {
		r.count(m, d)
		if kept {
			s = s.again()
		}
		if !first && d.Step != nil {
			m.eval(s, d.Step)
		}
		if d.Test != nil && !(d.Do && first) && !truthy(m.eval(s, d.Test)) {
			return nil, atEnd
		}
		v, end := r.block(m, s, &d.Body)
		if goesOn, end := end.inLoop(d.Labels); !goesOn {
			return v, end
		}
	}
}

// forOf runs for (... of X) and for (... in X).
func (r *jsRun) forOf(m *jsModule, s *jsScope, d *jsread.ForOf) (any, jsEnd) {
	around := s
	if d.Scope != nil {
		around = r.newScope(s, d.Scope)
		around.unready()
	}
	x := m.eval(around, d.X)
	if d.Scope != nil {
		r.free(around)
	}
	var steps jsSteps
	if d.Keys {
		all := m.values(d.X, m.enumerable(d.X, x))
		steps.next = func() (any, bool) {
			for {
				k, ok := all.next()
				if o, isObj := x.(*Obj); ok && isObj {
					if _, is := r.find(o, k.(string)); !is {
						continue // it was deleted meanwhile
					}
				}
				return k, ok
			}
		}
	} else {
		steps = m.values(d.X, x)
	}
	for {
		r.count(m, d)
		item, ok := steps.next()
		if !ok {
			return nil, atEnd
		}
		var v any
		var end jsEnd
		steps.guard(r, func() {
			s := s
			if d.Scope != nil {
				s = r.newScope(s, d.Scope)
				s.unready()
			}
			m.bind(s, d.Target, item, d.Kind)
			if v, end = r.block(m, s, &d.Body); d.Scope != nil {
				r.free(s)
			}
		})
		if goesOn, end := end.inLoop(d.Labels); !goesOn {
			steps.close()
			return v, end
		}
	}
}

// choose runs a switch statement.
func (r *jsRun) choose(m *jsModule, s *jsScope, d *jsread.Switch) (result any, end jsEnd) {
	x := m.eval(s, d.X)
	if d.Scope == nil {
		return r.chosen(m, s, d, x)
	}
	s = r.newScope(s, d.Scope)
	m.hoist(s)
	result, end = r.chosen(m, s, d, x)
	r.free(s)
	return result, end
}

func (r *jsRun) chosen(m *jsModule, s *jsScope, d *jsread.Switch, x any) (any, jsEnd) {
	at := -1
	for i, c := range d.Cases {
		if c.Test != nil && m.same(c.Test, x, m.eval(s, c.Test)) {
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

func (m *jsModule) throw(s *jsScope, d *jsread.Throw) { panic(m.thrown(d, d.X, m.eval(s, d.X))) }

// thrown is the mistake that the config makes with throw v.
func (m *jsModule) thrown(at jsread.Stmt, x jsread.Node, v any) *posError {
	e := m.mistake(at, "%s", m.thrownText(x, v))
	e.thrown, e.value = true, v
	return e
}

// try runs a try statement. What needs an engine stops the config anyway.
func (r *jsRun) try(m *jsModule, s *jsScope, d *jsread.Try) (result any, end jsEnd) {
	r.tries++
	defer func() { r.tries-- }()
	run := func(s *jsScope, body *jsread.Body) (thrown *posError) {
		return r.catch(func() { result, end = r.block(m, s, body) })
	}
	thrown := run(s, &d.Body)
	if thrown != nil && !thrown.returns && d.Catch.Stmts != nil {
		s := s
		if d.Param != nil {
			v := thrown.value
			if !thrown.thrown { // a mistake, for which Node has another text
				v = errorValue(thrown.code)
			}
			s = r.newScope(s, d.Scope)
			s.unready()
			m.bind(s, d.Param, v, "let")
		}
		thrown = run(s, &d.Catch)
	}
	if d.Finally.Stmts != nil {
		if v, finally := r.block(m, s, &d.Finally); finally != atEnd {
			return v, finally
		}
	}
	if thrown != nil {
		panic(thrown)
	}
	return result, end
}

// errorValue is an error of Node's, whose text is not known.
func errorValue(code string) *jsHost {
	e := &jsHost{name: jsErrorName, props: NewObj(), names: []string{"stack", "message", "name"}}
	if code != "" {
		e.props.Set("code", code)
	}
	return e
}

// catch runs f and gives the mistake that a catch gets, if there is one.
func (r *jsRun) catch(f func()) (thrown *posError) {
	thrown, other := r.stopped(f)
	if other != nil {
		panic(other) // With Go 1.24 it takes minutes to do that in thousands of deferred functions
	}
	return thrown
}

// stopped runs f, and returns what has stopped it: a mistake that a catch gets, or another one.
func (r *jsRun) stopped(f func()) (thrown *posError, other error) {
	level := r.level - r.base
	r.tries++
	defer func() {
		r.tries--
		switch e := recover().(type) {
		case nil:
		case *posError:
			if e.final {
				other = e
				return
			}
			thrown, r.level = e, r.base+level
		case *UnsupportedError:
			other = e
		default:
			panic(e)
		}
	}()
	f()
	return nil, nil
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
				if e, ok := e.(*posError); ok && !e.final {
					e.final, e.byFile = true, true // Node loads all files before it runs this one
				}
				if e != nil {
					panic(e)
				}
			}()
			from = m.importModule(d.From, d)
		}
		return from
	}
	// Tailwind 3's loader leaves out imports that nothing uses. They can be types.
	atOnce := m.native || d.Used
	if !hasNames(d) {
		load() // import "x" is there to run x
	} else if atOnce {
		load = m.loadAtOnce(d, load)
	}
	declare := func(name string, get func() any) { *s.get(name) = jsVar{get, isImport} }
	declareExport := func(name, export string) {
		declare(name, func() any { return load().member(m, export, d) })
		if m.run.reader == nil {
			s.get(name).state = isLive
		}
	}
	if d.Default != "" {
		declareExport(d.Default, "default")
	}
	if d.Namespace != "" {
		declare(d.Namespace, func() any { return load().namespace(m, d) })
		if v := s.get(d.Namespace); atOnce && !m.native {
			_ = m.later(func() { m.readVar(d, d.Namespace, v) }) // it may be a copy, which later changes don't reach
		}
	}
	for _, n := range d.Names {
		declareExport(n.Local, n.Name)
	}
}

func hasNames(d *jsread.Import) bool { return d.Default != "" || d.Namespace != "" || d.Names != nil }

// loadAtOnce does what load does, and looks for the names: Node stops here if a file
// or a name is missing, and jiti if a file is. If a file can't be read without an engine,
// that only matters once somebody uses what it exports.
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
		return jsRef{s: s, at: p, name: p.Name, v: m.variable(s, p.No, p.Name)}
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
		state := isVar
		if kind == "const" {
			state = isConst
		}
		s.vars[p.Index] = jsVar{v, state}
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
		steps, more := m.values(p, v), true
		next := func() (v any, ok bool) {
			if more { // nobody asks an iterator again that is at its end, or that made a mistake
				more = false
				v, more = steps.next()
			}
			return v, more
		}
		own := steps
		if ask := steps.ask; ask != nil {
			own.ask = func(sent jsSent) (step jsStep, has bool) {
				if more {
					return ask(sent)
				}
				return step, false
			}
		}
		own.guard(m.run, func() {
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
		})
		own.close()
	}
}

// ---- expressions ----

const (
	maxCallDepth = 200
	maxLevels    = 100_000 // of code in code, in all calls together. Go ends the process when a stack gets too large.
)

// The limits for a file, or for a call of one of its functions. A plugin for icons needs
// 28 million steps for 10,000 icons.
var (
	maxSteps         = 300_000_000
	maxMemory uint64 = 1 << 29 // more than there was at the start, see check
)

func (m *jsModule) eval(s *jsScope, n jsread.Node) any {
	m.run.count(m, n)
	switch x := n.(type) { // most of all are one of these
	case *jsread.Literal:
		return x.Value
	case *jsread.Ident:
		return m.lookup(s, x)
	}
	m.run.enter(m, n)
	v := m.evalNode(s, n)
	m.run.level--
	return v
}

func (m *jsModule) evalNode(s *jsScope, n jsread.Node) any {
	switch x := n.(type) {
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
	case *jsread.TemplateStrings:
		return m.templateStrings(x)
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
		if x.Self != nil { // it can call itself
			f.scope = m.run.newScope(s, x.Self)
			f.scope.vars[0] = jsVar{f, isOwnName}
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
		return m.evalBinary(s, x).any()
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
	case *jsread.Yield:
		return m.evalYield(s, x)
	case *jsread.Unsupported:
		m.unsupported(x, x.What)
	}
	m.fail(n, "unexpected expression")
	return nil
}

func (m *jsModule) lookup(s *jsScope, id *jsread.Ident) any {
	if v := m.variable(s, id.No, id.Name); v != nil {
		return m.readVar(id, id.Name, v)
	}
	r := m.run
	if i := m.where[id.No].index; i < -1 && r.made == nil {
		return r.fixed[-2-i]
	}
	if f, _ := s.frame(); id.Name == "arguments" && f.fn != nil {
		return m.arguments(s, id)
	}
	v, ok := m.global(id)
	if !ok {
		m.fail(id, "%s is not defined", id.Name)
	}
	if id.No > 0 && (r.globals[id.Name] != nil || id.Name == "undefined") {
		r.fixed = append(r.fixed, v)
		m.where[id.No].index = int32(-1 - len(r.fixed))
	}
	return v
}

func isSpread(n jsread.Node) bool {
	_, ok := n.(*jsread.Spread)
	return ok
}

func (m *jsModule) evalList(s *jsScope, at jsread.Node, elems []jsread.Node) []any {
	return m.evalInto(make([]any, 0, len(elems)), s, at, elems)
}

// evalInto is evalList that appends to a list.
func (m *jsModule) evalInto(out []any, s *jsScope, at jsread.Node, elems []jsread.Node) []any {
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
	return m.rest(at, m.values(at, v).next)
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
func (m *jsModule) values(at jsread.Stmt, v any) (steps jsSteps) {
	switch x := v.(type) {
	case string:
		steps.next = func() (any, bool) {
			if x == "" {
				return nil, false
			}
			_, n := utf8.DecodeRuneInString(x)
			c := x[:n]
			x = x[n:]
			return c, true
		}
		return steps
	case *jsList, []any:
		i := -1
		steps.next = func() (any, bool) {
			l, _ := listOf(x)
			if i++; i < len(l) {
				return l[i], true
			}
			i = pastEnd
			return nil, false
		}
		return steps
	case *jsArguments:
		i := -1
		steps.next = func() (any, bool) {
			if i++; i < len(x.items) {
				return x.at(i), true
			}
			return nil, false
		}
		return steps
	case *jsMap:
		if x.set {
			return jsSteps{next: x.iter("values").next}
		}
		return jsSteps{next: x.iter("entries").next}
	case *jsIter:
		return jsSteps{next: x.next}
	case *jsHost:
		if value, ok := inBox(x); ok {
			return m.values(at, value)
		}
		t, ok := x.node.(*jsTyped)
		if !ok {
			m.unsupported(at, "all of "+x.name)
		}
		i := -1
		steps.next = func() (any, bool) {
			if i++; i < len(t.items) {
				return t.items[i], true
			}
			return nil, false
		}
		return steps
	case *Obj, *jsFunc:
		if f, ok := m.custom(at, x, iteratorName); ok {
			return m.steps(at, m.callWith(jsread.At(at.Offset()), f, x, nil))
		}
		if m.run.generator(x, "") != nil {
			return m.steps(at, x)
		}
		if above(x) != any(objectPrototype) && m.inherits(at, x, iteratorName) {
			m.unsupported(at, "an object that inherits from a list")
		}
	case *jsProxy:
		m.unsupported(at, "all of a Proxy")
	case *jsExports:
		x.whole()
	}
	m.fail(at, "%s is not a list", describeNode(at))
	return steps
}

func (m *jsModule) evalObject(s *jsScope, x *jsread.Object) any {
	o := sizedObj(len(x.Props))
	o.own = true
	accessor := func(p jsread.Prop, name string) {
		g := &jsGetter{m: m, at: p.Value}
		if old, ok := o.prop(name); ok {
			if other, ok := old.(*jsGetter); ok {
				*g = *other
			}
		}
		f := m.eval(s, p.Function(name)).(*jsFunc)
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
			if from := m.eval(s, p.Value); !m.spread(p.Value, o, from, len(x.Props)-1-i) {
				m.copyEach(p.Value, from, func(name string, v any) { m.assign(p.Value, o, name, v, 0) })
			}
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
		value := p.Value
		if p.Computed != nil {
			value = p.Function(name)
		}
		v := m.eval(s, value)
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

// spread is { ...v } for an object that has names and values and nothing else. o is still being
// made, and gets about so many more properties afterwards. If it returns false, copyEach has to
// do it.
func (m *jsModule) spread(at jsread.Node, o *Obj, v any, more int) bool {
	from, ok := v.(*Obj)
	if !ok || from.js != nil && from.js.hidden.Len() > 0 {
		return false
	}
	m.sure(at, from, "")
	m.lists(at, from)
	m.run.steps += (1 + entrySize/64) * from.Len() // as assign does
	if n := from.Len() + more; o.Len() == 0 && n > cap(o.few) && n <= maxFew {
		o.names, o.few = make([]string, 0, n), make([]any, 0, n)
	}
	for name, value := range from.All() {
		if _, ok := value.(*jsGetter); ok || name == "__proto__" {
			return false
		}
		o.put(name, value, 0)
	}
	m.grow(at, o.Len(), 0)
	return true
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
	name := m.str(at, v)
	m.looks(len(name) / 4)
	return name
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
		obj, short := m.owner(s, x)
		if short {
			return nil, nil, true
		}
		v, this := m.member(s, x, obj)
		return v, this, false
	case *jsread.Call:
		if _, ok := x.Fn.(*jsread.Super); ok {
			frame, _ := s.frame()
			return m.callSuper(x, frame, m.evalList(s, x, x.Args)), nil, false
		}
		var fn, this any
		if method, ok := methodOf(x); ok {
			obj, short := m.owner(s, method)
			if short {
				return nil, nil, true
			}
			of, site := m.run.builtin(obj), &m.sites[x.No]
			if of != nil && of == site.of {
				return m.callMethod(s, x, site, obj), nil, false
			}
			fn, this = m.member(s, method, obj)
			if f, ok := fn.(*jsNative); ok && f.of != nil && f.of == of && f.method != nil {
				*site = jsSite{of, &jsNative{name: f.name, v8: f.v8, method: f.method, fits: f.fits, of: of}, isBrief(of, f.name)}
			}
		} else {
			fn, this, short = m.evalChain(s, x.Fn)
		}
		fn = m.inBoth(x, fn, !x.Optional)
		if short || x.Optional && isNullish(fn) {
			return nil, nil, true
		}
		if f, ok := fn.(*jsFunc); ok && f.inGo == nil && f.fn.Simple && !f.fn.Arguments && !f.fn.Class && !slices.ContainsFunc(x.Args, isSpread) {
			return m.callSimple(s, x, f, this), nil, false
		}
		return m.callWith(x, fn, this, m.evalList(s, x, x.Args)), nil, false
	}
	return m.eval(s, n), nil, false
}

// callSimple calls a function of the config that has nothing of its arguments but its parameters.
// So they are worked out where these are.
func (m *jsModule) callSimple(s *jsScope, x *jsread.Call, f *jsFunc, this any) any {
	r := m.run
	own := r.newCall(f)
	*own.call = jsFrame{fn: f.fn, f: f, this: this}
	for i, arg := range x.Args {
		if v := m.eval(s, arg); i < len(f.fn.Params) {
			own.vars[i].value = v
		}
	}
	r.push(m, x)
	defer r.pop()
	result := m.runFunc(x, f, own)
	r.free(own)
	return result
}

// owner is what has the property x of a chain. short is as in evalChain.
func (m *jsModule) owner(s *jsScope, x *jsread.Member) (obj any, short bool) {
	obj, _, short = m.evalChain(s, x.X)
	obj = m.inBoth(x, obj, !x.Optional)
	return obj, short || x.Optional && isNullish(obj)
}

// member reads the property x of its owner obj. this is as in evalChain.
func (m *jsModule) member(s *jsScope, x *jsread.Member, obj any) (v, this any) {
	name := x.Name
	var key any
	if x.Index != nil {
		at := m.operand(s, x.Index)
		if at.isNumber {
			if v, ok := itemAt(obj, at.f); ok {
				return v, obj
			}
		}
		key = at.any()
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
		return m.privateMember(s, x, obj, name), obj
	}
	if v, this, ok := m.onlyInJiti(x, obj, name); ok {
		return v, this
	}
	return m.property(obj, name, x), obj
}

// itemAt is what a list or a text has at a position. ok is false if property has to look for it.
func itemAt(v any, at float64) (item any, ok bool) {
	i := int(at)
	if float64(i) != at || i < 0 {
		return nil, false
	}
	switch x := v.(type) {
	case *jsList:
		if i < len(x.items) {
			return x.items[i], true
		}
	case []any:
		if i < len(x) {
			return x[i], true
		}
	case string:
		if i < len(x) && shortASCII(x) {
			return characters[x[i]], true
		}
	}
	return nil, false
}

// shortASCII reports whether a text has nothing but ASCII characters, each of which is one byte
// and one UTF-16 unit. It does not look at long ones.
func shortASCII(s string) bool {
	return len(s) <= shortText && isASCII(s)
}

// jsSite is what a call of the kind a.name() found the last time: the function of JavaScript
// that all have which of is for, see builtin.
type jsSite struct {
	of    any
	f     *jsNative
	brief bool // see isBrief
}

// isBrief reports whether a function of JavaScript keeps nothing of what it is called with when
// it returns.
func isBrief(of any, name string) bool {
	switch of {
	case any(mathObject), any(numberPrototype), any(regexpPrototype):
		return true
	case any(stringPrototype), any(arrayPrototype):
		return !slices.Contains([]string{"entries", "keys", "matchAll", "values", iteratorName}, name)
	}
	return false
}

// methodOf finds a.name in a call of that kind.
func methodOf(x *jsread.Call) (method *jsread.Member, ok bool) {
	if method, ok = x.Fn.(*jsread.Member); !ok || method.Index != nil || x.No == 0 {
		return nil, false
	}
	_, super := method.X.(*jsread.Super)
	return method, !super
}

// builtin is for a value that has no functions but those of JavaScript what has them: a
// prototype, or v itself. No config can change these. It is nil for all other values.
func (r *jsRun) builtin(v any) any {
	switch x := v.(type) {
	case string:
		return stringPrototype
	case float64:
		return numberPrototype
	case *jsList:
		if x.props == nil {
			return arrayPrototype
		}
	case *RegExp:
		return regexpPrototype
	case *jsHost:
		if x.library {
			return x
		}
	case *jsNative:
		if x.library && r.extras[x] == nil {
			return x
		}
	}
	return nil
}

// callMethod calls the function that a call found the last time.
func (m *jsModule) callMethod(s *jsScope, x *jsread.Call, site *jsSite, this any) any {
	r := m.run
	if !site.brief {
		c := &jsCall{name: site.f.name, m: m, at: x, this: this, args: m.evalList(s, x, x.Args)}
		r.push(m, x)
		defer r.pop()
		return site.f.run(c)
	}
	var c *jsBrief
	if n := len(r.brief) - 1; n < 0 {
		c = &jsBrief{}
	} else {
		c = r.brief[n]
		r.brief = r.brief[:n]
	}
	c.jsCall = jsCall{name: site.f.name, m: m, at: x, this: this, args: m.evalInto(c.room[:0], s, x, x.Args)}
	r.push(m, x)
	defer r.pop()
	v := site.f.run(&c.jsCall)
	*c = jsBrief{}
	r.brief = append(r.brief, c)
	return v
}

// jsBrief is a call of a function that keeps nothing of it, so another call can use its memory.
type jsBrief struct {
	jsCall
	room [3]any // for the arguments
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
		s := r.newCall(f)
		*s.call = jsFrame{fn: f.fn, f: f, this: this, args: args}
		result = m.runFunc(at, f, s)
		r.free(s)
		return result
	case *jsNative:
		c := &jsCall{name: f.name, m: m, at: at, this: this, args: args}
		if f.library && (slices.Contains(needNew, f.name) || typedArrays[f.name].size > 0) {
			m.fail(at, "%s can only be called with new", f.name)
		}
		if f.method == nil || sameKey(this, f.self) {
			return f.call(c)
		}
		switch f.of {
		case any(objectPrototype):
		case any(stringPrototype):
			if c.this = unboxed(this); !isNullish(this) && f.name != "toString" && f.name != "valueOf" {
				c.this = m.str(at, this)
			}
		default:
			c.this = unboxed(this)
		}
		if f.fits == nil || !f.fits(c.this) {
			if f.v8 && isNullish(this) {
				m.fail(at, "%s() can't be called for %s", f.name, jsToString(this))
			}
			m.unsupported(at, "."+f.name+"() of another value")
		}
		return f.run(c)
	case *jsProxy:
		if trap := f.trap(m, at, "apply"); trap != nil && isFunction(f.of) {
			return f.call(m, at, trap, this, &jsList{items: args})
		}
		return m.callWith(at, f.of, this, args)
	case *jsNamedPlugin:
		return m.portWith(at, f.name, f.make, args)
	case *jsPluginWithOptions:
		return f.make(m, at, args)
	case ConfigFunc, ColorFunc:
		var a FuncArgs
		if len(args) > 0 {
			a.ColorOptions = r.colorOptions(args[0])
			if theme := m.themeArgument(args[0]); theme != nil {
				a.Theme = func(path string, def any) any { return r.value(m.call(at, theme, []any{path, def})) }
			}
		}
		a.own = func(f any) any { return m.callWith(at, r.fromGo(f), this, args) }
		if f, ok := f.(ConfigFunc); ok {
			return f(&a)
		}
		v, _ := callColor(f, a.ColorOptions)
		return v
	}
	name := describeNode(at)
	if c, ok := at.(*jsread.Call); ok {
		name = describeNode(c.Fn)
	}
	mistake := m.mistake(at, "%s is not a function", name)
	if p := r.exportedOther(fn); p != nil { // an old version, which took no options
		return m.portWith(at, p.Name, p.insteadOf(r.orPort(func() { panic(mistake) })), args)
	}
	panic(mistake)
}

// push and pop are around each call.
func (r *jsRun) push(m *jsModule, at jsread.Stmt) {
	r.steps++
	if r.depth++; r.depth > maxCallDepth {
		m.unsupported(at, "a function that keeps calling itself")
	}
	r.calls = append(r.calls, nil)
}

func (r *jsRun) pop() {
	r.calls = r.calls[:len(r.calls)-1]
	r.left()
}

// left counts down depth when a call or an import has ended.
func (r *jsRun) left() {
	if r.depth--; r.depth == 0 && len(r.generators) > 0 {
		r.stopGenerators()
	}
}

// runFunc runs the code of a function in a scope that newCall made, with the frame of the call.
func (m *jsModule) runFunc(at jsread.Node, f *jsFunc, s *jsScope) (result any) {
	r, fn, args := m.run, f.fn, s.call.args
	r.calls[len(r.calls)-1] = f.m
	if fn.Async {
		r.tries++
		defer func() { r.tries--; result = promise(recover()) }()
	}
	r.steps += len(s.vars) - s.names.Late
	if fn.Simple {
		for i := range min(len(args), len(fn.Params)) {
			s.vars[i].value = args[i]
		}
	} else {
		f.m.bindParams(s, fn, args)
	}
	if fn.Result != nil {
		return f.m.eval(s, fn.Result)
	}
	own := s
	if fn.Defaults { // a function in the expressions of the parameters doesn't see the variables of the body
		own = f.m.bodyScope(s, fn)
	}
	if fn.Arguments && slices.Contains(fn.Vars, "arguments") {
		if v := own.get("arguments"); v.value == nil && fn.Scope.Find("arguments") >= fn.Scope.Late {
			v.value = f.m.arguments(own, fn)
		}
	}
	f.m.hoist(own)
	if fn.Yields && !fn.Async {
		return f.m.newGenerator(at, f, own)
	}
	result, _ = r.exec(f.m, own, fn.Body.Stmts)
	if fn.Defaults {
		r.free(own)
	}
	return result
}

// bindParams gives the parameters of a function their values.
func (m *jsModule) bindParams(s *jsScope, fn *jsread.Func, args []any) {
	if fn.Defaults { // an expression can't use the parameters that come later
		s.unready()
	}
	for i, p := range fn.Params {
		var v any
		if i < len(args) {
			v = args[i]
		}
		m.bind(s, p, v, "let")
	}
	if fn.Rest != nil {
		m.bind(s, fn.Rest, &jsList{items: slices.Clone(args[min(len(fn.Params), len(args)):])}, "let")
	}
}

// bodyScope is the scope for the body of a function whose parameters are in s.
func (m *jsModule) bodyScope(s *jsScope, fn *jsread.Func) *jsScope {
	names := fn.Body.Scope
	if names.Sloppy != nil && !m.strict(s, nil) {
		names = names.Sloppy
	}
	own := m.run.newScope(s, names)
	own.fn = own
	for i, name := range names.Names[names.Early:] { // a var with the name of a parameter begins with its value
		if param := s.get(name); param != nil {
			own.vars[names.Early+i].value = param.value
		}
	}
	return own
}

// promise is what an async function gives. All that the function does before its
// first await it does at once, in Node too, but nothing here can wait for its
// result. A mistake in it ends Node later on, whether or not a try is around the call.
const promiseName = "a promise"

func promise(mistake any) *jsHost {
	switch e := mistake.(type) {
	case nil:
		return &jsHost{name: promiseName}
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

// What all objects and all functions have besides their own properties.
var (
	objectMethods   = []string{"__proto__", "constructor", "hasOwnProperty", "isPrototypeOf", "propertyIsEnumerable", "toLocaleString", "toString", "valueOf"}
	functionMethods = []string{"apply", "arguments", "bind", "call", "caller", "length", "name", "prototype"}
	// Only newer versions of Node have these.
	iteratorMethods = []string{"drop", "every", "filter", "find", "flatMap", "forEach", "map", "reduce", "some", "take", "toArray"}
)

func isList(v any) bool {
	_, ok := listOf(v)
	_, isArguments := v.(*jsArguments)
	return ok || isArguments
}

// fitsList tells of what a method of lists can be called on besides lists: slice() and others that
// call no function take anything that has a length.
func fitsList(method string) func(v any) bool {
	switch method {
	case "at", "includes", "indexOf", "join", "lastIndexOf", "slice":
		return func(v any) bool {
			switch x := v.(type) {
			case *Obj, *jsIter, string, float64, bool:
				return true
			case *jsHost:
				_, ok := x.node.(*jsTyped)
				return ok || isList(x)
			}
			return isList(v)
		}
	case "every", "filter", "find", "findIndex", "findLast", "findLastIndex", "flatMap", "forEach", "map", "reduce", "reduceRight", "some":
		return func(v any) bool { return isText(v) || isList(v) }
	}
	return isList
}

func isText(v any) bool { _, ok := v.(string); return ok }

func isAny(any) bool { return true }

// property reads one property of a value that is not null or undefined.
func (m *jsModule) property(v any, name string, at jsread.Stmt) any {
	switch x := v.(type) {
	case *jsProxy:
		return m.getFor(at, v, name, v)
	case *jsList:
		if name == "length" {
			return number(float64(len(x.items)))
		}
	case string:
		if name == "length" && shortASCII(x) {
			return number(float64(len(x)))
		}
	}
	if e, ok := m.run.props(v).prop(name); ok {
		return m.read(at, v, e)
	}
	if _, ok := isBare(v); ok && !inAll(name) {
		return nil
	}
	if v, ok := m.ofProxy(at, v, name); ok {
		return v
	}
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
	class := classOf(v)
	switch x := v.(type) {
	case *Obj, *jsFunc:
		c, _ := isPrototype(end)
		if class == "Object" && c != class && c != "Generator" { // the object is not what the functions there are for
			if function, other := libraryHas(c+".prototype", name); function || other || name == "length" || name == "name" || name == "constructor" {
				m.unsupported(at, "."+name)
			}
		}
		class = c
	case *jsHost:
		if e, ok := x.props.Get(name); ok {
			return m.read(at, v, e)
		}
		if c, ok := isPrototype(x); ok {
			switch class = c; {
			case name == "length" && (c == "Array" || c == "Function" || c == "String"):
				return 0.0
			case name == "name" && c == "Function":
				return ""
			}
			break
		}
		if x == urlModule && (name == "URL" || name == "URLSearchParams") {
			f, _ := m.global(&jsread.Ident{Name: name})
			return f
		}
		if x.node != nil {
			if e, ok := x.node.get(m, at, name); ok {
				return e
			}
		}
		if x.methods != nil {
			if method := x.methods(name); method != nil {
				return m.method(x, v, name, method, isAny)
			}
		}
		if tag := x.tag(); prototypes[tag] != nil {
			return m.fromClass(v, tag, name, at)
		}
		switch {
		case x == globalThis:
			return m.globalProperty(name, at)
		case x == m.run.env && !isSymbol(name) && !slices.Contains(objectMethods, name):
			value, _ := m.environment(at, name)
			return value
		case name == "hasOwnProperty" || name == "propertyIsEnumerable" || x.library && slices.Contains(objectMethods, name):
			return m.fromClass(v, "Object", name, at)
		case slices.Contains(objectMethods, name):
		case x.library:
			return m.libraryProperty(x, name, at)
		case x.names != nil && !slices.Contains(x.names, name):
			return nil
		}
		if strings.HasPrefix(x.name, "a ") {
			m.unsupported(at, "."+name+" of "+x.name)
		}
		m.unsupported(at, x.name+"."+name)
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
	case *jsArguments:
		if name == "length" {
			return float64(len(x.items))
		}
		if i, ok := isArrayIndex(name); ok && i < uint64(len(x.items)) {
			return x.at(int(i))
		}
		if name == "callee" {
			e, _, _ := m.own(at, x, name)
			return m.read(at, v, e)
		}
	case string:
		i, isIndex := isArrayIndex(name)
		if isIndex || name == "length" {
			units := m.units(at, x)
			switch {
			case !isIndex:
				return float64(units.len())
			case i < uint64(units.len()):
				return m.cut(at, units, int(i), int(i)+1)
			}
			return nil
		}
	case *RegExp:
		switch name {
		case "source":
			return x.Source
		case "flags":
			flags := strings.Split(x.Flags, "")
			slices.Sort(flags)
			return strings.Join(flags, "")
		case "dotAll", "global", "ignoreCase", "multiline", "sticky", "unicode":
			return strings.Contains(x.Flags, map[string]string{"dotAll": "s", "global": "g", "ignoreCase": "i", "multiline": "m", "sticky": "y", "unicode": "u"}[name])
		case "lastIndex":
			return float64(m.run.lastIndex[x])
		}
	case *jsMap:
		if name == "size" && !x.weak {
			return float64(len(x.at))
		}
	case *jsIter:
		if name == "next" {
			return m.method(iterators, v, name, func(c *jsCall) any {
				v, ok := c.this.(*jsIter).next()
				result := ownObj()
				result.Set("value", v)
				result.Set("done", !ok)
				return result
			}, func(v any) bool { _, ok := v.(*jsIter); return ok })
		}
		if slices.Contains(iteratorMethods, name) {
			m.unsupported(at, "."+name)
		}
	case *jsNative:
		if e, ok := x.props.Get(name); ok {
			return e
		}
		if x.library && x.name == "Number" && (name == "parseFloat" || name == "parseInt") {
			f, _ := m.global(&jsread.Ident{Name: name})
			return f
		}
		if x.methods != nil {
			if method := x.methods(name); method != nil {
				// Array.from() makes a list of the class that it is called on.
				return m.method(x, v, name, method, func(this any) bool { return x.name != "Array" || name == "isArray" || this == v || !isFunction(this) })
			}
		}
		switch {
		case name == "name" && (x.library || x.v8 && x.bound == nil):
			return x.name
		case name == "length" && x.v8 && x.bound == nil:
			if n, ok := x.length(); ok {
				return float64(n)
			}
			m.unsupported(at, "."+name)
		case (name == "name" || name == "length") && x.bound != nil:
			return m.boundTo(at, x.bound, name)
		case name == "prototype" && x.library && slices.Contains(jsErrors, x.name):
			return m.errorPrototype(x.name)
		case name == "prototype" && x.v8 && !x.isClass():
			return nil
		case slices.Contains(functionMethods, name) && functionMethod(name) == nil:
			if name != "prototype" || !x.library {
				m.unsupported(at, "."+name)
			}
			return m.libraryProperty(x, name, at)
		case functionMethod(name) != nil || slices.Contains(objectMethods, name):
		case x.library:
			return m.libraryProperty(x, name, at)
		case x.partly || slices.Contains(x.names, name):
			m.unsupported(at, x.name+"."+name)
		}
	case ConfigFunc, ColorFunc:
		if slices.Contains(functionMethods, name) && functionMethod(name) == nil {
			m.unsupported(at, "."+name)
		}
	case *jsNamedPlugin, *jsPluginWithOptions:
		if slices.Contains(m.firstNames(at, v), name) {
			if name == "__isOptionsFunction" {
				return true
			}
			m.unsupported(at, "looking inside a plugin")
		}
	}
	return m.fromClass(v, class, name, at)
}

// method is a function of JavaScript as the value v has it. of is what the function belongs to.
func (m *jsModule) method(of, v any, name string, method func(c *jsCall) any, fits func(v any) bool) *jsNative {
	n := &jsNative{name: name, method: method, self: v, fits: fits, of: of}
	switch of := of.(type) {
	case *jsHost:
		if n.v8 = of.library; n.v8 {
			n.name = libraryName(of.name, name)
		}
	case *jsNative:
		n.v8 = of.v8
	}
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

func (m *jsModule) evalUnary(s *jsScope, x *jsread.Unary) any {
	switch x.Op {
	case "delete":
		t, ok := x.X.(*jsread.Member)
		if !ok || isPrivate(t) {
			m.unsupported(x, "this delete")
		}
		to := m.refer(s, t)
		v, name := to.obj, m.nameOf(&to)
		gone := m.remove(x, v, name)
		if !gone && m.strict(s, nil) {
			m.fail(x, "%q can't be deleted", name)
		}
		return gone
	case "typeof":
		id, ok := x.X.(*jsread.Ident)
		if ok && m.maybeES() && m.ofCommonJS(id.Name, m.variable(s, id.No, id.Name)) {
			m.unsupported(x, "typeof "+id.Name+", for which the versions of Node differ,")
		}
		if ok && m.variable(s, id.No, id.Name) == nil {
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
	case *jsFunc, *jsNative, *jsNamedPlugin, *jsPluginWithOptions, ConfigFunc, ColorFunc:
		return true
	case *jsProxy:
		return isFunction(x.of)
	case *jsExports:
		return isFunction(x.raw)
	}
	return v == functionPrototype
}

// jsNumber is a value, or a number of which no value was made yet: that takes memory, and most
// numbers are only there to count with them.
type jsNumber struct {
	v        any // not set for a number that is new
	f        float64
	isNumber bool
}

func numberOr(v any) jsNumber {
	f, ok := v.(float64)
	return jsNumber{v, f, ok}
}

func (n jsNumber) any() any {
	if n.isNumber && n.v == nil {
		return number(n.f)
	}
	return n.v
}

// smallNumbers are 0, 1, 2 ... as values.
var smallNumbers = func() (values [1024]any) {
	for i := range values {
		values[i] = float64(i)
	}
	return values
}()

// number makes a value of a number, without new memory for a small one.
func number(f float64) any {
	if i := int(f); uint(i) < uint(len(smallNumbers)) && float64(i) == f && (i != 0 || !math.Signbit(f)) {
		return smallNumbers[i]
	}
	return f
}

// operand is eval for what stands beside an operator.
func (m *jsModule) operand(s *jsScope, n jsread.Node) jsNumber {
	x, ok := n.(*jsread.Binary)
	if !ok {
		return numberOr(m.eval(s, n))
	}
	m.run.count(m, x)
	m.run.enter(m, x)
	v := m.evalBinary(s, x)
	m.run.level--
	return v
}

func (m *jsModule) evalBinary(s *jsScope, x *jsread.Binary) jsNumber {
	if l, ok := x.L.(*jsread.Binary); ok && x.Op == "+" && l.Op == "+" {
		return m.evalSum(s, x)
	}
	if name, ok := x.L.(*jsread.Private); ok && x.Op == "in" {
		v := behind(m.eval(s, x.R))
		if !isAnyObject(v) {
			m.fail(x, "the in operator needs an object")
		}
		_, ok := m.privates(v, false)[m.private(s, name, name.Name)]
		return jsNumber{v: ok}
	}
	l := m.operand(s, x.L)
	switch x.Op {
	case "&&":
		if !truthy(l.any()) {
			return l
		}
		return m.operand(s, x.R)
	case "||":
		if truthy(l.any()) {
			return l
		}
		return m.operand(s, x.R)
	case "??":
		if !isNullish(l.any()) {
			return l
		}
		return m.operand(s, x.R)
	}
	r := m.operand(s, x.R)
	if l.isNumber && r.isNumber {
		switch a, b := l.f, r.f; x.Op {
		case "+":
			return jsNumber{f: a + b, isNumber: true}
		case "-":
			return jsNumber{f: a - b, isNumber: true}
		case "*":
			return jsNumber{f: float64(a * b), isNumber: true}
		case "/":
			return jsNumber{f: a / b, isNumber: true}
		case "<":
			return jsNumber{v: a < b}
		case ">":
			return jsNumber{v: a > b}
		case "<=":
			return jsNumber{v: a <= b}
		case ">=":
			return jsNumber{v: a >= b}
		case "===", "==":
			return jsNumber{v: a == b}
		case "!==", "!=":
			return jsNumber{v: a != b}
		}
	}
	return numberOr(m.operate(x, x.Op, l.any(), r.any()))
}

// evalSum evaluates a + b + c. From the first text on all is one text, which is made at the end.
func (m *jsModule) evalSum(s *jsScope, x *jsread.Binary) jsNumber {
	var some [8]*jsread.Binary
	sums := append(some[:0], x) // the last + comes first
	first := x.L
	for {
		sum, ok := first.(*jsread.Binary)
		if !ok || sum.Op != "+" {
			break
		}
		m.run.count(m, sum)
		sums = append(sums, sum)
		first = sum.L
	}
	var room [8]string
	texts, length := room[:0], 0
	add := func(at jsread.Node, v any) {
		text := m.str(at, v)
		texts = append(texts, text)
		length += len(text)
	}
	so := m.operand(s, first)
	for _, sum := range slices.Backward(sums) {
		r := m.operand(s, sum.R)
		switch {
		case len(texts) > 0:
			add(sum, m.primitive(sum, r.any()))
		case so.isNumber && r.isNumber:
			so = jsNumber{f: so.f + r.f, isNumber: true}
		default:
			a, b := m.primitive(sum, so.any()), m.primitive(sum, r.any())
			if !isText(a) && !isText(b) {
				so = numberOr(m.operate(sum, "+", a, b))
				continue
			}
			add(sum, a)
			add(sum, b)
		}
	}
	if len(texts) == 0 {
		return so
	}
	m.grow(x, length, length)
	return jsNumber{v: strings.Join(texts, "")}
}

func (m *jsModule) operate(at jsread.Node, op string, l, r any) any {
	switch op {
	case ",":
		return r
	case "+":
		if a, ok := l.(string); ok {
			if b, ok := r.(string); ok {
				m.grow(at, len(a)+len(b), len(a)+len(b))
				return m.run.sum.add(a, b)
			}
		}
		l, r = m.primitive(at, l), m.primitive(at, r)
		if isText(l) || isText(r) {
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
		switch a := l.(type) {
		case nil:
			return r == nil
		case string:
			b, ok := r.(string)
			return ok && m.equal(a, b)
		case bool:
			b, ok := r.(bool)
			return ok && a == b
		}
		m.notSameProxy(at, l, r)
		if f, ok := l.(*jsNative); ok && f.method != nil && !sameValue(l, r) {
			if g, ok := r.(*jsNative); ok && (g.method != nil || g.name == f.name) && !(f.v8 && g.v8) {
				m.unsupported(at, "comparing two such functions") // some have two names, or are in two places
			}
		}
		return m.same(at, l, r)
	case "!==":
		return !m.operate(at, "===", l, r).(bool)
	case "==":
		if isNullish(l) || isNullish(r) {
			return isNullish(l) && isNullish(r)
		}
		if m.run.noNumber(l) && !isText(r) || m.run.noNumber(r) && !isText(l) {
			return m.operate(at, "===", l, r)
		}
		if isAnyObject(l) != isAnyObject(r) {
			if l, r = m.primitive(at, l), m.primitive(at, r); isNullish(l) || isNullish(r) {
				return false
			}
		}
		if kind, other := jsTypeof(l), jsTypeof(r); kind != other && kind != "symbol" && other != "symbol" && !isAnyObject(l) {
			return m.num(at, l) == m.num(at, r)
		}
		return m.operate(at, "===", l, r)
	case "!=":
		return !m.operate(at, "==", l, r).(bool)
	case "<", ">", "<=", ">=":
		if m.run.noNumber(l) && hasNumber(r) || m.run.noNumber(r) && hasNumber(l) {
			return false
		}
		l, r = m.primitiveFor(at, l, "number"), m.primitiveFor(at, r, "number")
		order := 0
		ls, ok1 := l.(string)
		rs, ok2 := r.(string)
		if ok1 && ok2 {
			m.looks(min(len(ls), len(rs)))
			order = compareText(ls, rs)
		} else {
			a, b := m.num(at, l), m.num(at, r)
			if a != a || b != b { // NaN
				return false
			}
			order = cmp.Compare(a, b)
		}
		switch op {
		case "<":
			return order < 0
		case ">":
			return order > 0
		case "<=":
			return order <= 0
		}
		return order >= 0
	case "in":
		if !isAnyObject(r) {
			m.fail(at, "the in operator needs an object, not %s", jsTypeof(r))
		}
		return m.isIn(at, r, m.propertyKey(at, l))
	case "instanceof":
		if e, ok := l.(*jsExports); ok && e.raw == nil {
			m.unsupported(at, "instanceof with all that a file exports")
		}
		switch class := function(r).(type) {
		case *jsFunc:
			return m.madeBy(at, l, class)
		case *jsNative:
			if class.library {
				return m.isInstance(at, l, class.name)
			} else if class.make != nil {
				return ofIntl(l, class.name) || m.isCSS(at, l, class.name)
			} else if class.bound != nil {
				return m.operate(at, op, l, class.bound.fn)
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
	at   jsread.Node // the *jsread.Ident, *jsread.Pattern or *jsread.Member
	v    *jsVar      // nil for one that the config does not declare
	obj  any         // what has the property
	name string      // that of the variable or property
	key  any         // an object to make the name of, each time that the property is used
}

// refer finds what a target means. Whether that can be read or changed only matters when it is.
func (m *jsModule) refer(s *jsScope, target jsread.Node) jsRef {
	to := jsRef{s: s, at: target}
	switch t := target.(type) {
	case *jsread.Ident:
		to.name, to.v = t.Name, m.variable(s, t.No, t.Name)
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
		return m.readVar(t, t.Name, to.v)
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
	case *jsread.Ident, *jsread.Pattern:
		switch {
		case to.v == nil:
			strict := m.strict(to.s, nil)
			if _, ok := m.global(&jsread.Ident{At: jsread.At(t.Offset()), Name: to.name}); !ok && strict {
				m.fail(t, "%s is not defined", to.name)
			}
			m.setProperty(t, globalThis, to.name, v, strict)
		case to.v.state == isVar:
			to.v.value = v
		case to.v.state == isUnready:
			m.fail(t, "%s is used before its declaration", to.name)
		case to.v.state == isOwnName && !m.strict(to.s, nil):
		default:
			m.fail(t, "%s is a constant", to.name)
		}
	case *jsread.Member:
		name := m.nameOf(to)
		if isPrivate(t) {
			m.setPrivate(to.s, t, to.obj, name, v)
			return
		}
		if refused := m.give(t, to.obj, name, v); refused != "" && m.strict(to.s, nil) {
			m.fail(t, "%s", refused)
		}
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
	if refused := m.give(at, obj, name, v); refused != "" && strict {
		m.fail(at, "%s", refused)
	}
}

// give is setProperty that returns what is wrong, as set does.
func (m *jsModule) give(at jsread.Node, obj any, name string, v any) (refused string) {
	if _, ok := obj.(*jsProxy); !ok {
		return m.set(at, obj, name, v, obj)
	}
	if !m.setFor(at, obj, name, v, obj) {
		return fmt.Sprintf("%q can't be changed", name)
	}
	return ""
}

// set gives obj a property, or calls the setter that it has with receiver as this. If that is
// not possible, it returns what is wrong, which matters only in strict mode.
func (m *jsModule) set(at jsread.Node, obj any, name string, v, receiver any) (refused string) {
	if name == tagName && !m.gotFrom(at, obj, name) && m.symbolProperty(obj, name, at) != nil {
		return "Symbol.toStringTag can't be changed" // one of JavaScript's classes has it
	}
	switch o := obj.(type) {
	case *jsList:
		if old, _ := o.props.prop(name); o.frozen && name != "__proto__" {
			if _, isGetter := old.(*jsGetter); !isGetter {
				return fmt.Sprintf("%q can't be changed", name)
			}
			break
		}
		m.changes(at, o, name)
		i, ok := isArrayIndex(name)
		switch {
		case ok && i < maxJSLength:
			if more := int(i) + 1 - len(o.items); more > 0 {
				m.grow(at, int(i), itemSize*more)
			}
			o.set(int(i), v)
			return ""
		case name == "length":
			m.setLength(at, o, v)
			return ""
		}
	case string, float64, bool, jsSymbol, jsread.BigInt:
		if name == "__proto__" {
			m.unsupported(at, "this assignment")
		}
		return fmt.Sprintf("a %s can't have a property %q of its own", jsTypeof(o), name)
	case *jsArguments:
		if i, ok := isArrayIndex(name); ok && i < uint64(len(o.items)) {
			o.set(int(i), v)
			return ""
		}
	case *jsHost:
		if o.node != nil {
			o.node.set(m, at, name, v)
			return ""
		}
		if o == m.run.env {
			o.props.Set(name, m.str(at, v))
			return ""
		}
	case *jsFunc:
		if m.notClass(at, o); m.keeps(o, name) {
			return fmt.Sprintf("%q can't be changed", name)
		}
		if name == "prototype" && o.hasPrototype() {
			if o.more != nil && o.more.fixed {
				return fmt.Sprintf("%q can't be changed", name)
			}
			m.assign(at, o, name, v, 0)
			return ""
		}
	case *RegExp:
		if name == "lastIndex" {
			i, ok := v.(float64)
			if !ok || i != math.Trunc(i) || i < 0 || i > maxJSLength || math.Signbit(i) {
				m.unsupported(at, "this assignment")
			}
			m.run.goOnFrom(o, int(i))
			return ""
		}
	case *jsNative:
		if o.library && o.name == "Error" && name == prepareStack {
			kept := v // v itself would move to the heap in each call
			m.run.prepareStack = &kept
			return ""
		}
		if o.bound != nil && m.keeps(o, name) {
			return fmt.Sprintf("%q can't be changed", name)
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
			return ""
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
		m.callWith(at, g.set, receiver, []any{v})
		return ""
	case isGetter || attrs&readOnly != 0 || !ok && isObj && o.js != nil && o.js.frozen:
		return fmt.Sprintf("%q can't be changed", name)
	}
	if !ok {
		attrs = 0 // it is a new one, also if there is one with that name that it inherits
	}
	m.changes(at, obj, name)
	m.assign(at, obj, name, v, attrs)
	return ""
}

// keeps reports whether name is the length or the name that the function f has from the start,
// which an assignment does not change.
func (m *jsModule) keeps(f any, name string) bool {
	_, defined := m.run.props(f).prop(name)
	return !defined && (name == "length" || name == "name")
}

func (m *jsModule) evalAssign(s *jsScope, x *jsread.Assign) any {
	if p, ok := x.Target.(*jsread.Pattern); ok {
		v := m.eval(s, x.Value)
		m.bind(s, p, v, "")
		return v
	}
	to := m.refer(s, x.Target)
	op := x.Op[:len(x.Op)-1]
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
	case *Obj, *jsList, []any:
		return true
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
func sameKey(a, b any) bool {
	x, ok1 := a.(float64)
	y, ok2 := b.(float64)
	return sameValue(a, b) || ok1 && ok2 && x != x && y != y
}

// equal compares two texts.
func (m *jsModule) equal(a, b string) bool {
	if len(a) == len(b) {
		m.looks(len(a) / 8)
	}
	return a == b
}

// same is a === b.
func (m *jsModule) same(at jsread.Stmt, a, b any) bool {
	if x, ok := a.(string); ok {
		y, ok := b.(string)
		return ok && m.equal(x, y)
	}
	if noPlace(a) && noPlace(b) {
		m.unsupported(at, "comparing two empty lists that the config did not make")
	}
	return sameValue(a, b)
}

// noPlace reports whether v is an empty list of Go that can't be told from another one. Those
// that makeList makes can.
func noPlace(v any) bool {
	l, ok := v.([]any)
	return ok && cap(l) == 0
}

// place is where a list of Go is in memory.
func place(l []any) *any {
	if cap(l) == 0 {
		return nil
	}
	return &l[:1][0]
}

func sameValue(a, b any) bool {
	la, ok1 := a.([]any)
	lb, ok2 := b.([]any)
	if ok1 || ok2 {
		return ok1 && ok2 && place(la) != nil && place(la) == place(lb)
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

// jsToString is String(v) for the simple values.
func jsToString(v any) string {
	if v == (jsread.Null{}) {
		return "null"
	}
	return jsString(v)
}

// str converts a value to a string as JavaScript does.
func (m *jsModule) str(at jsread.Node, v any) string {
	if text, ok := v.(string); ok {
		return text
	}
	if m.customized(v) {
		v = simpleValue(m, at, v, "string")
	}
	return m.plainText(at, v)
}

// plainText is str for a value for which the config has no function that does it.
func (m *jsModule) plainText(at jsread.Node, v any) string {
	switch v.(type) {
	case *jsIter, *jsProxy, *jsExports:
		m.unsupported(at, "the text of "+describeNode(at))
	}
	if isFunction(v) {
		return m.functionText(at, v)
	}
	switch x := v.(type) {
	case *jsList, []any:
		items, _ := listOf(x)
		return m.join(at, items, ",")
	case *Obj:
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
		if _, ok := isPrototype(x); !ok && m.tagOf(x) != "" {
			return "[object " + m.tagOf(x) + "]"
		}
		m.unsupported(at, "the text of "+describeNode(at))
	case *jsMap:
		return "[object " + x.class() + "]"
	case *jsArguments:
		return "[object Arguments]"
	}
	return jsToString(v)
}

func (m *jsModule) functionText(at jsread.Node, v any) string {
	text, ok := textOfFunction(v)
	if ok && m.run.reader != nil && m.canBeProxy(v) && m.run.exportsOf(v) != nil {
		ok = false // the proxy of jiti has no text of its own
	}
	if _, isOwn := v.(*jsFunc); isOwn && !ok {
		m.unsupported(at, "the text of a function")
	} else if !ok {
		m.unsupported(at, "the text of this function")
	}
	return text
}

// textOfFunction is the text of a function, if that is known: what the file has if Node runs
// that as it is.
func textOfFunction(v any) (text string, ok bool) {
	name := ""
	switch f := function(v).(type) {
	case *jsFunc:
		if !f.m.byNode {
			return "", false
		}
		return f.m.file.Text(f.fn), true
	case *jsNative:
		if f.name == bareValue && f.f != nil {
			text = BareValueText(f.f)
			return text, text != ""
		} else if !f.v8 {
			return "", false
		} else if f.bound == nil {
			name = f.name
		}
	case *jsHost, *jsProxy:
	default:
		return "", false
	}
	return "function " + name + "() { [native code] }", true
}

// primitive makes a simple value of an object or a function, as an operator does.
func (m *jsModule) primitive(at jsread.Node, v any) any { return m.primitiveFor(at, v, "default") }

// primitiveFor is primitive for an operator that wants a "number", or takes what comes by
// "default".
func (m *jsModule) primitiveFor(at jsread.Node, v any, want string) any {
	switch v := unboxed(v).(type) {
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
		m.looks(len(x))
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
	case *jsHost:
		if value, ok := inBox(x); ok {
			return m.num(at, value)
		}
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
