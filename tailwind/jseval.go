package tailwind

// Working out the values in a config file (see jsconfig.go): declarations,
// expressions, loops and functions. The library is in jslib.go. JavaScript's
// undefined is nil and its null is jsread.Null while a file is read; both become
// nil in the config.

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/jsmodule"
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
	}
	// jsNative is a function written in Go. Its properties are props and the
	// functions in methods.
	jsNative struct {
		name    string
		call    func(c *jsCall) any
		f       JSFunc // the function that it calls, when it is one of those
		props   *Obj
		methods jsMethods
		// partly: JavaScript has more properties than these
		partly bool
	}
	// jsHost is an object of JavaScript or Node of which props and methods are a
	// part.
	jsHost struct {
		name    string
		props   *Obj
		methods jsMethods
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
		vars   map[string]*jsVar
	}
	jsVar struct {
		value    any
		constant bool
		imported bool
		// get makes the value of an import when it is first used: imports of
		// types have no value and are never used.
		get func() any
	}
)

func (c *jsCall) arg(i int) any {
	if i < len(c.args) {
		return c.args[i]
	}
	return nil
}

// value returns an argument as a config value.
func (c *jsCall) value(i int) any { return c.m.run.value(c.arg(i)) }

// declareVars gives the names of var statements to a function or file. They
// exist from its start.
func (s *jsScope) declareVars(names []string) {
	s.fn = s
	for _, n := range names {
		if s.vars[n] == nil { // not a parameter
			s.vars[n] = &jsVar{}
		}
	}
}

func newScope(parent *jsScope) *jsScope {
	return &jsScope{parent: parent, fn: parent.fn, vars: map[string]*jsVar{}}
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
func (m *jsModule) unsupported(at jsread.Stmt, what string) {
	file, line, col := m.position(at)
	panic(&UnsupportedError{file, line, col, what})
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

func (r *jsRun) execAll(m *jsModule, s *jsScope, body []jsread.Stmt) (result any, end jsEnd) {
	for _, st := range body { // functions exist before their declaration
		if d, ok := st.(*jsread.FuncDecl); ok {
			s.vars[d.Func.Name] = &jsVar{value: &jsFunc{m, d.Func, s}}
		}
		if d, ok := st.(*jsread.Import); ok {
			m.declareImport(s, d)
		}
	}
	for _, st := range body {
		switch d := st.(type) {
		case *jsread.VarDecl:
			var v any
			if d.Init != nil {
				v = m.eval(s, d.Init)
			} else if d.Kind == "var" {
				continue // it exists, see declareVars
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
			result, end = r.exec(m, newScope(s), branch)
		case *jsread.Block:
			result, end = r.exec(m, newScope(s), d.Body)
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
		own := &jsScope{parent: s.parent, fn: s.fn, vars: make(map[string]*jsVar, len(s.vars))}
		for name, v := range s.vars {
			own.vars[name] = &jsVar{value: v.value, constant: v.constant}
		}
		s = own
		if !first && d.Step != nil {
			m.eval(s, d.Step)
		}
		if d.Test != nil && !(d.Do && first) && !truthy(m.eval(s, d.Test)) {
			return nil, atEnd
		}
		if v, end := r.exec(m, newScope(s), d.Body); end == byReturn {
			return v, end
		} else if end == byBreak {
			return nil, atEnd
		}
	}
}

// forOf runs for (... of X) and for (... in X).
func (r *jsRun) forOf(m *jsModule, s *jsScope, d *jsread.ForOf) (any, jsEnd) {
	x := m.eval(s, d.X)
	var next func() (any, bool)
	if d.Keys {
		keys := &jsList{}
		for _, kv := range m.properties(d.X, x) {
			keys.items = append(keys.items, kv.k)
		}
		all := m.values(d.X, keys)
		next = func() (any, bool) {
			for {
				k, ok := all()
				if o, isObj := x.(*Obj); !ok || !isObj || o.Has(k.(string)) { // not deleted meanwhile
					return k, ok
				}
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
		if v, end := r.exec(m, newScope(s), d.Body); end == byReturn {
			return v, end
		} else if end == byBreak {
			return nil, atEnd
		}
	}
}

// choose runs a switch statement. s is a new scope.
func (r *jsRun) choose(m *jsModule, s *jsScope, d *jsread.Switch) (any, jsEnd) {
	x := m.eval(s, d.X)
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
	var body []jsread.Stmt
	for _, c := range d.Cases[at:] {
		body = append(body, c.Body...)
	}
	v, end := r.exec(m, s, body)
	if end == byBreak {
		end = atEnd
	}
	return v, end
}

// jsErrorName is the name of the jsHost that is a JavaScript error.
const jsErrorName = "the error"

func (m *jsModule) throw(s *jsScope, d *jsread.Throw) {
	v := m.eval(s, d.X)
	what := v
	if e, ok := v.(*jsHost); ok && e.name == jsErrorName {
		what = e.props.lookup("message")
	}
	e := m.mistake(d, "%s", m.str(d.X, what))
	e.thrown, e.value = true, v
	panic(e)
}

// try runs a try statement. What needs an engine stops the config anyway.
func (r *jsRun) try(m *jsModule, s *jsScope, d *jsread.Try) (result any, end jsEnd) {
	level := r.level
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
		result, end = r.exec(m, newScope(s), body)
		return nil
	}
	thrown := run(s, d.Body)
	if thrown != nil && d.Catch != nil {
		s := newScope(s)
		if d.Param != nil {
			v := thrown.value
			if !thrown.thrown { // a mistake, for which Node has another text
				e := &jsHost{name: jsErrorName, props: NewObj()}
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
		if v, finally := r.exec(m, newScope(s), d.Finally); finally != atEnd {
			return v, finally
		}
	}
	if thrown != nil {
		panic(thrown)
	}
	return result, end
}

// count stops a config that runs for too long.
func (r *jsRun) count(m *jsModule, at jsread.Stmt) {
	if r.steps++; r.steps > maxSteps {
		m.unsupported(at, "a config that computes for so long")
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
	if d.Default == "" && d.Namespace == "" && d.Names == nil {
		load() // import "x" is there to run x
	}
	declare := func(name string, get func() any) {
		s.vars[name] = &jsVar{constant: true, imported: true, get: get}
	}
	if d.Default != "" {
		declare(d.Default, func() any { return load().member(m, "default", d) })
	}
	if d.Namespace != "" {
		declare(d.Namespace, func() any { return load().namespace(m) })
	}
	for _, n := range d.Names {
		declare(n.Local, func() any { return load().member(m, n.Name, d) })
	}
}

// bind gives the names of a pattern their values.
func (m *jsModule) bind(s *jsScope, p *jsread.Pattern, v any, kind string) {
	m.run.enter(m, p)
	m.bindPattern(s, p, v, kind)
	m.run.level--
}

func (m *jsModule) bindPattern(s *jsScope, p *jsread.Pattern, v any, kind string) {
	if v == nil && p.Default != nil {
		v = m.eval(s, p.Default)
	}
	switch p.Kind {
	case jsread.NamePattern:
		if kind == "var" {
			s = s.fn
		}
		s.vars[p.Name] = &jsVar{value: v, constant: kind == "const"}
	case jsread.ObjectPattern:
		if isNullish(v) {
			m.fail(p, "cannot take properties of %s", jsToString(v))
		}
		seen := map[string]bool{}
		for _, prop := range p.Props {
			name := prop.Name
			if prop.Computed != nil {
				name = m.propertyKey(prop.Computed, m.eval(s, prop.Computed))
			}
			seen[name] = true
			m.bind(s, prop.Target, m.property(v, name, prop.Target), kind)
		}
		if p.Rest != nil {
			rest := ownObj()
			for _, kv := range m.properties(p.Rest, v) {
				if !seen[kv.k] {
					rest.Set(kv.k, kv.v)
				}
			}
			m.bind(s, p.Rest, rest, kind)
		}
	case jsread.ArrayPattern:
		next := m.values(p, v)
		for _, e := range p.Elems {
			if v, _ := next(); e != nil {
				m.bind(s, e, v, kind)
			}
		}
		if p.Rest != nil {
			m.bind(s, p.Rest, &jsList{items: m.rest(p, next)}, kind)
		}
	}
}

// ---- expressions ----

const (
	maxCallDepth = 200
	maxLevels    = 100_000 // of code in code, in all calls together. Go ends the process when a stack gets too large.
)

var maxSteps = 20_000_000 // for a file, or for a call of one of its functions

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
		return &jsList{items: m.evalList(s, x, x.Elems), holes: slices.Contains(x.Elems, nil)}
	case *jsread.Object:
		return m.evalObject(s, x)
	case *jsread.Func:
		f := &jsFunc{m, x, s}
		if x.Name != "" { // it can call itself
			f.scope = newScope(s)
			f.scope.vars[x.Name] = &jsVar{value: f, constant: true}
		}
		return f
	case *jsread.Cond:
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
		get, set := m.reference(s, x.X)
		old := m.num(x.X, get())
		v := old + 1
		if x.Op == "--" {
			v = old - 1
		}
		set(v)
		if x.Postfix {
			return old
		}
		return v
	case *jsread.New:
		return m.evalNew(s, x)
	case *jsread.Member, *jsread.Call:
		v, _ := m.evalChain(s, n)
		return v
	case *jsread.Unsupported:
		m.unsupported(x, x.What)
	}
	m.fail(n, "unexpected expression")
	return nil
}

func (m *jsModule) lookup(s *jsScope, id *jsread.Ident) any {
	if v := s.find(id.Name); v != nil {
		if v.get != nil {
			v.value, v.get = v.get(), nil
		}
		return v.value
	}
	if v, ok := m.global(id); ok {
		return v
	}
	m.fail(id, "%s is not defined", id.Name)
	return nil
}

func (s *jsScope) find(name string) *jsVar {
	for ; s != nil; s = s.parent {
		if v, ok := s.vars[name]; ok {
			return v
		}
	}
	return nil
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
			return nil, false
		}
	case *jsMap:
		if x.set {
			return x.iter("values").next
		}
		return x.iter("entries").next
	case *jsIter:
		return x.next
	}
	m.fail(at, "%s is not a list", describeNode(at))
	return nil
}

func (m *jsModule) evalObject(s *jsScope, x *jsread.Object) any {
	o := ownObj()
	// In { ...x, a: 1, b: 2, a: 3 } b comes before a: after a spread at the start,
	// and up to the next one or a computed name, Node leaves out what is there
	// again.
	last := map[string]int{}
	if len(x.Props) > 0 && x.Props[0].Spread {
		for i, p := range x.Props[1:] {
			if !p.Spread && p.Computed == nil {
				last[p.Name] = i + 1
			}
		}
	}
	for i, p := range x.Props {
		if i > 0 && (p.Spread || p.Computed != nil) {
			clear(last)
		}
		if p.Spread {
			for _, kv := range m.properties(p.Value, m.eval(s, p.Value)) {
				o.Set(kv.k, kv.v)
			}
			continue
		}
		name := p.Name
		if p.Computed != nil {
			name = m.propertyKey(p.Computed, m.eval(s, p.Computed))
		}
		if v := m.eval(s, p.Value); last[name] <= i {
			o.Set(name, v)
		}
	}
	return o
}

func (m *jsModule) propertyKey(at jsread.Node, v any) string { return m.str(at, v) }

// evalChain evaluates a.b[c](d); short reports that an optional ?. ended it.
func (m *jsModule) evalChain(s *jsScope, n jsread.Node) (v any, short bool) {
	m.run.enter(m, n)
	v, short = m.evalLink(s, n)
	m.run.level--
	return v, short
}

func (m *jsModule) evalLink(s *jsScope, n jsread.Node) (v any, short bool) {
	switch x := n.(type) {
	case *jsread.Member:
		obj, short := m.evalChain(s, x.X)
		if short || x.Optional && isNullish(obj) {
			return nil, true
		}
		name := x.Name
		if x.Index != nil {
			name = m.propertyKey(x.Index, m.eval(s, x.Index))
		}
		if isNullish(obj) {
			m.fail(x, "cannot read %q of %s (%s)", name, describeNode(x.X), jsToString(obj))
		}
		return m.property(obj, name, x), false
	case *jsread.Call:
		fn, short := m.evalChain(s, x.Fn)
		if short || x.Optional && isNullish(fn) {
			return nil, true
		}
		if id, ok := x.Fn.(*jsread.Ident); ok && id.Name == "require" && s.find("require") == nil {
			return m.require(s, x), false
		}
		return m.call(x, fn, m.evalList(s, x, x.Args)), false
	}
	return m.eval(s, n), false
}

// evalNew makes something of a class that jsClass has, or an error.
func (m *jsModule) evalNew(s *jsScope, x *jsread.New) any {
	id, ok := x.Fn.(*jsread.Ident)
	if !ok || s.find(id.Name) != nil {
		m.unsupported(x, "new "+describeNode(x.Fn)+"()")
	}
	c := &jsCall{name: id.Name, m: m, at: x}
	if strings.HasSuffix(id.Name, "Error") && slices.Contains(jsGlobals, id.Name) {
		if c.args = m.evalList(s, x, x.Args); len(c.args) > 1 {
			m.unsupported(x, "new "+id.Name+"() with options")
		}
		e := NewObj("message", "")
		if c.arg(0) != nil {
			e.Set("message", c.str(0))
		}
		return &jsHost{name: jsErrorName, props: e}
	}
	class := jsClass(id.Name)
	if class == nil {
		m.unsupported(x, "new "+id.Name+"()")
	}
	c.args = m.evalList(s, x, x.Args)
	return class(c)
}

func (m *jsModule) require(s *jsScope, x *jsread.Call) any {
	args := m.evalList(s, x, x.Args)
	name, ok := "", false
	if len(args) == 1 {
		name, ok = args[0].(string)
	}
	if !ok {
		m.fail(x, "require needs the name of a module")
	}
	return m.importModule(name, x).value
}

// call calls a function value.
func (m *jsModule) call(at jsread.Node, fn any, args []any) any {
	r := m.run
	if r.depth++; r.depth > maxCallDepth {
		m.unsupported(at, "a function that keeps calling itself")
	}
	defer func() { r.depth-- }()
	switch f := fn.(type) {
	case *jsFunc:
		s := newScope(f.scope)
		s.fn = s
		for i, p := range f.fn.Params {
			var v any
			if i < len(args) {
				v = args[i]
			}
			f.m.bind(s, p, v, "let")
		}
		if f.fn.Rest != nil {
			f.m.bind(s, f.fn.Rest, &jsList{items: slices.Clone(args[min(len(f.fn.Params), len(args)):])}, "let")
		}
		if f.fn.Result != nil {
			return f.m.eval(s, f.fn.Result)
		}
		s.declareVars(f.fn.Vars)
		v, _ := r.exec(f.m, s, f.fn.Body)
		return v
	case *jsNative:
		return f.call(&jsCall{name: f.name, m: m, at: at, args: args})
	case *jsNamedPlugin:
		return m.namedPlugin(at, f, args)
	case *jsPluginWithOptions:
		return f.make(m, at, args)
	case ConfigFunc:
		var a FuncArgs
		if len(args) > 0 {
			a.ColorOptions = colorOptions(args[0])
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
	m.fail(at, "%s is not a function", name)
	return nil
}

// themeArgument finds the theme function in what a theme section is called
// with, when a config calls one itself.
func (m *jsModule) themeArgument(v any) any {
	switch x := v.(type) {
	case *Obj:
		return x.lookup("theme")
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
)

// property reads one property of a value that is not null or undefined.
func (m *jsModule) property(v any, name string, at jsread.Stmt) any {
	var method func(c *jsCall) any
	var methods []string // that JavaScript has
	switch x := v.(type) {
	case *Obj:
		if e, ok := x.Get(name); ok {
			return e
		}
	case *jsHost:
		if e, ok := x.props.Get(name); ok {
			return e
		}
		if x.methods != nil {
			method = x.methods(name)
		}
		if method == nil {
			m.unsupported(at, x.name+"."+name)
		}
	case *jsExports:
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
		method, methods = listMethod(name), arrayMethods
	case string:
		units := m.units(at, x)
		if name == "length" {
			return float64(len(units))
		}
		if i, ok := isArrayIndex(name); ok {
			if i < uint64(len(units)) {
				return m.text(at, units[i:i+1])
			}
			return nil
		}
		method, methods = stringMethod(name), stringMethods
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
		m.unsupported(at, "."+name)
	case *jsNative:
		if e, ok := x.props.Get(name); ok {
			return e
		}
		if x.methods != nil {
			method = x.methods(name)
		}
		if method == nil && x.partly {
			m.unsupported(at, x.name+"."+name)
		}
		methods = functionMethods
	case *jsNamedPlugin, *jsPluginWithOptions, *PluginDef:
		m.unsupported(at, "looking inside a plugin")
	case bool:
	default:
		if isFunction(v) {
			methods = functionMethods
		}
	}
	if e, ok := m.run.extras[identity(v)].Get(name); ok {
		return e
	}
	if method == nil && !isFunction(v) {
		method = anyMethod(name)
	}
	if method != nil {
		return &jsNative{name: name, call: func(c *jsCall) any {
			c.this = v
			result := method(c)
			if l, ok := result.(*jsList); ok && result != v {
				c.m.grow(c.at, len(l.items), itemSize*len(l.items))
			}
			return result
		}}
	}
	if containsStr(methods, name) || containsStr(objectMethods, name) {
		m.unsupported(at, "."+name)
	}
	if name == "default" && m.run.reader != nil {
		m.unsupported(at, "a default that may be all of a file") // see imported
	}
	return nil
}

func (m *jsModule) evalUnary(s *jsScope, x *jsread.Unary) any {
	switch x.Op {
	case "delete":
		t, ok := x.X.(*jsread.Member)
		if !ok {
			m.unsupported(x, "this delete")
		}
		o, name := m.target(s, t)
		if o, ok := o.(*Obj); ok {
			m.changes(x, o, name)
			o.Delete(name)
			return true
		}
		m.unsupported(x, "this delete")
	case "typeof":
		if id, ok := x.X.(*jsread.Ident); ok && s.find(id.Name) == nil {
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
	}
	if isFunction(v) {
		return "function"
	}
	return "object"
}

func isFunction(v any) bool {
	switch v.(type) {
	case *jsFunc, *jsNative, *jsNamedPlugin, *jsPluginWithOptions, ConfigFunc, ColorFunc:
		return true
	}
	return false
}

func (m *jsModule) evalBinary(s *jsScope, x *jsread.Binary) any {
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
		_, ls := l.(string)
		_, rs := r.(string)
		if ls || rs || isObject(l) || isObject(r) {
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
		return sameValue(l, r)
	case "!==":
		return !sameValue(l, r)
	case "==":
		if isNullish(l) || isNullish(r) {
			return isNullish(l) && isNullish(r)
		}
		if jsTypeof(l) != jsTypeof(r) {
			l, r = m.primitive(at, l), m.primitive(at, r)
			if jsTypeof(l) != jsTypeof(r) {
				return m.num(at, l) == m.num(at, r)
			}
		}
		return sameValue(l, r)
	case "!=":
		return !m.operate(at, "==", l, r).(bool)
	case "<", ">", "<=", ">=":
		l, r = m.primitive(at, l), m.primitive(at, r)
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
		switch o := r.(type) {
		case *Obj:
			return o.Has(m.str(at, l))
		case *jsList:
			if i, ok := isArrayIndex(m.str(at, l)); ok && !o.holes {
				return i < uint64(len(o.items))
			}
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

// target evaluates the object and the name of an assignment's left side.
func (m *jsModule) target(s *jsScope, t *jsread.Member) (any, string) {
	obj := m.eval(s, t.X)
	if isNullish(obj) {
		m.fail(t, "%s is %s", describeNode(t.X), jsToString(obj))
	}
	if t.Index != nil {
		return obj, m.propertyKey(t.Index, m.eval(s, t.Index))
	}
	return obj, t.Name
}

// reference is how to read and change a variable or a property.
func (m *jsModule) reference(s *jsScope, target jsread.Node) (get func() any, set func(v any)) {
	switch t := target.(type) {
	case *jsread.Ident:
		v := s.find(t.Name)
		if v == nil {
			m.fail(t, "%s is not defined", t.Name)
		}
		return func() any { return v.value }, func(n any) {
			if v.constant {
				m.fail(t, "%s is a constant", t.Name)
			}
			v.value = n
		}
	case *jsread.Member:
		obj, name := m.target(s, t)
		return func() any { return m.property(obj, name, t) }, func(v any) { m.setProperty(t, obj, name, v) }
	}
	m.eval(s, target) // an Unsupported node
	return nil, nil
}

func (m *jsModule) setProperty(at *jsread.Member, obj any, name string, v any) {
	switch o := obj.(type) {
	case *Obj:
		m.changes(at, o, name)
		if name == "__proto__" {
			m.unsupported(at, "the prototype of an object (__proto__)")
		}
		o.Set(name, v)
		return
	case *jsList:
		m.changes(at, o, name)
		i, ok := isArrayIndex(name)
		n, isNumber := v.(float64)
		switch {
		case ok && i < uint64(len(o.items)):
			o.items[i] = v
			return
		case ok && i == uint64(len(o.items)):
			o.items = append(o.items, v)
			m.grow(at, len(o.items), itemSize)
			return
		case name == "length" && isNumber && n >= 0 && n <= float64(len(o.items)) && n == math.Trunc(n):
			o.items = o.items[:int(n):int(n)]
			return
		}
	case *jsHost:
		if o == m.run.env {
			o.props.Set(name, m.str(at, v))
			return
		}
	}
	m.unsupported(at, "this assignment")
}

func (m *jsModule) evalAssign(s *jsScope, x *jsread.Assign) any {
	get, set := m.reference(s, x.Target)
	op := strings.TrimSuffix(x.Op, "=")
	switch op {
	case "":
	case "&&", "||", "??":
		old := get()
		if op == "&&" && !truthy(old) || op == "||" && truthy(old) || op == "??" && !isNullish(old) {
			return old
		}
	default:
		v := m.operate(x, op, get(), m.eval(s, x.Value))
		set(v)
		return v
	}
	v := m.eval(s, x.Value)
	set(v)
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
	return a == b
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
	if isFunction(v) {
		m.unsupported(at, "the text of a function")
	}
	switch x := v.(type) {
	case *jsList, []any:
		items, _ := listOf(x)
		return m.join(at, items, ",")
	case *Obj:
		if x.Has("toString") || x.Has("valueOf") {
			m.unsupported(at, "an object with a toString or valueOf of its own")
		}
	case *PluginDef:
		return "[object Object]"
	case *jsHost, *jsMap, *jsIter:
		if x == m.run.env {
			return "[object Object]"
		}
		m.unsupported(at, "the text of "+describeNode(at))
	}
	return jsToString(v)
}

// primitive makes a text of an object, as an operator does.
func (m *jsModule) primitive(at jsread.Node, v any) any {
	if v == nil || v == (jsread.Null{}) || jsTypeof(v) != "object" {
		return v
	}
	return m.str(at, v)
}

// num converts a value to a number as JavaScript does.
func (m *jsModule) num(at jsread.Node, v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		if f, ok := jsToNumber(x); ok {
			return f
		}
		return math.NaN()
	case nil:
		return math.NaN()
	case jsread.Null:
		return 0
	case bool:
		if x {
			return 1
		}
		return 0
	}
	if isFunction(v) {
		return math.NaN()
	}
	return m.num(at, m.str(at, v))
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

// ---- globals ----

// global returns the names a config file can use without declaring them.
func (m *jsModule) global(id *jsread.Ident) (any, bool) {
	switch id.Name {
	case "undefined":
		return nil, true
	case "NaN":
		return math.NaN(), true
	case "Infinity":
		return math.Inf(1), true
	case "module":
		return m.module, true
	case "exports":
		return m.module.M["exports"], true
	case "require":
		return &jsNative{name: "require", partly: true, call: func(c *jsCall) any {
			m.unsupported(c.at, "require passed on as a value")
			return nil
		}}, true
	// Paths have forward slashes on Windows too: configs make globs of them.
	case "__filename":
		return filepath.ToSlash(m.path), true
	case "__dirname":
		return filepath.ToSlash(filepath.Dir(m.path)), true
	case "import.meta":
		return &jsHost{name: "import.meta", props: NewObj("url", jsmodule.FileURL(m.path))}, true
	case "process":
		return m.run.nodeProcess(), true
	case "console":
		o := NewObj()
		for _, k := range []string{"debug", "error", "info", "log", "warn"} {
			o.Set(k, &jsNative{name: k, call: func(*jsCall) any { return nil }})
		}
		return &jsHost{name: "console", props: o}, true
	}
	if v, ok := m.run.globals[id.Name]; ok {
		return v, true
	}
	if v := libraryGlobal(id.Name); v != nil {
		if m.run.globals == nil {
			m.run.globals = map[string]any{}
		}
		m.run.globals[id.Name] = v
		return v, true
	}
	if containsStr(jsGlobals, id.Name) {
		m.unsupported(id, "JavaScript's "+id.Name)
	}
	return nil, false
}

// jsGlobals are the other global names in Node.
var jsGlobals = strings.Fields(`AbortController AbortSignal AggregateError Array ArrayBuffer Atomics BigInt BigInt64Array
	BigUint64Array Blob Boolean BroadcastChannel Buffer ByteLengthQueuingStrategy CompressionStream CountQueuingStrategy Crypto
	CryptoKey CustomEvent DOMException DataView Date DecompressionStream Error EvalError Event EventTarget File
	FinalizationRegistry Float32Array Float64Array FormData Function Headers Int16Array Int32Array Int8Array Intl Iterator JSON
	Map Math MessageChannel MessageEvent MessagePort Navigator Performance PerformanceEntry PerformanceObserver Promise Proxy
	RangeError ReadableStream ReferenceError Reflect RegExp Request Response Set SharedArrayBuffer SubtleCrypto Symbol
	SyntaxError TextDecoder TextEncoder TransformStream TypeError URIError URL URLSearchParams Uint16Array Uint32Array
	Uint8Array Uint8ClampedArray WeakMap WeakRef WeakSet WebAssembly WebSocket WritableStream arguments atob btoa
	clearImmediate clearInterval clearTimeout crypto decodeURI decodeURIComponent encodeURI encodeURIComponent escape eval fetch
	global globalThis isFinite isNaN navigator performance queueMicrotask setImmediate setInterval setTimeout structuredClone
	unescape`)

// nodeProcess is Node's process. Of the environment it only has NODE_ENV, as it is
// now, and what the config sets itself: what a config reads can end up in the
// stylesheet, for everybody to see, and other variables can hold secrets.
func (r *jsRun) nodeProcess() *jsHost {
	if r.process == nil {
		var mode any
		if v, ok := os.LookupEnv("NODE_ENV"); ok {
			mode = v
		}
		r.env = &jsHost{name: "process.env", props: NewObj("NODE_ENV", mode)}
		r.process = &jsHost{name: "process", props: NewObj(
			"env", r.env,
			"cwd", &jsNative{name: "cwd", call: func(c *jsCall) any {
				wd, err := os.Getwd()
				if err != nil {
					c.m.fail(c.at, "%v", err)
				}
				return filepath.ToSlash(wd)
			}},
		)}
	}
	return r.process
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
