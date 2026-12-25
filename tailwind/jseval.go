package tailwind

// Working out the values in a config file (see jsconfig.go): expressions,
// declarations and calls of functions that have neither loops nor
// JavaScript's library. JavaScript's undefined is nil and its null is
// jsread.Null while a file is read; both become nil in the config.

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
)

// posError is an error in a config file whose message starts with the place.
type posError struct{ msg string }

func (e *posError) Error() string { return e.msg }

type (
	// jsFunc is a function of a config file.
	jsFunc struct {
		m     *jsModule
		fn    *jsread.Func
		scope *jsScope
	}
	// jsNative is a function written in Go; props are its properties.
	jsNative struct {
		name  string
		call  func(c *jsCall) any
		f     JSFunc // the function that it calls, when it is one of those
		props *Obj
		// partly: JavaScript has more properties than props
		partly bool
	}
	// jsHost is an object of JavaScript or Node of which props is a part.
	jsHost struct {
		name  string
		props *Obj
	}
	// jsCall is one call of a jsNative.
	jsCall struct {
		name string
		m    *jsModule
		at   jsread.Node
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
		// own says that value is a list that nothing else has: the variable was
		// declared with [...], and not read since. Only then push works, because
		// the others would not see the list grow.
		own bool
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

func newScope(parent *jsScope) *jsScope {
	return &jsScope{parent: parent, fn: parent.fn, vars: map[string]*jsVar{}}
}

func (m *jsModule) position(at jsread.Stmt) (string, int, int) {
	line, col := m.file.Position(at.Offset())
	return m.file.Name, line, col
}

// fail stops with an error in the config file.
func (m *jsModule) fail(at jsread.Stmt, format string, a ...any) {
	file, line, col := m.position(at)
	panic(&posError{fmt.Sprintf("%s:%d:%d: %s", file, line, col, fmt.Sprintf(format, a...))})
}

// unsupported stops because the config needs a JavaScript engine.
func (m *jsModule) unsupported(at jsread.Stmt, what string) {
	file, line, col := m.position(at)
	panic(&UnsupportedError{file, line, col, what})
}

// ---- statements ----

// exec runs statements; returned reports that a return statement ended them.
func (r *jsRun) exec(m *jsModule, s *jsScope, body []jsread.Stmt) (result any, returned bool) {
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
			}
			m.bind(s, d.Target, v, d.Kind)
			if _, ok := d.Init.(*jsread.Array); ok && d.Target.Kind == jsread.NamePattern {
				s.find(d.Target.Name).own = true
			}
		case *jsread.ExprStmt:
			m.eval(s, d.X)
		case *jsread.Return:
			if d.X == nil {
				return nil, true
			}
			return m.eval(s, d.X), true
		case *jsread.If:
			branch := d.Else
			if truthy(m.eval(s, d.Test)) {
				branch = d.Then
			}
			if v, ok := r.exec(m, newScope(s), branch); ok {
				return v, true
			}
		case *jsread.Block:
			if v, ok := r.exec(m, newScope(s), d.Body); ok {
				return v, true
			}
		case *jsread.ExportDefault:
			m.exports.Set("default", m.eval(s, d.X))
		}
	}
	return nil, false
}

func (m *jsModule) declareImport(s *jsScope, d *jsread.Import) {
	var from *jsImported
	load := func() *jsImported {
		if from == nil {
			from = m.importModule(d.From, d)
		}
		return from
	}
	declare := func(name string, get func() any) {
		s.vars[name] = &jsVar{constant: true, get: get}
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
			rest := NewObj()
			for _, kv := range m.entries(p.Rest, v) {
				if !seen[kv.k] {
					rest.set(kv.k, kv.v)
				}
			}
			m.bind(s, p.Rest, rest, kind)
		}
	case jsread.ArrayPattern:
		list := m.iterate(p, v)
		for i, e := range p.Elems {
			if e == nil {
				continue
			}
			var v any
			if i < len(list) {
				v = list[i]
			}
			m.bind(s, e, v, kind)
		}
		if p.Rest != nil {
			m.bind(s, p.Rest, append([]any{}, list[min(len(p.Elems), len(list)):]...), kind)
		}
	}
}

// ---- expressions ----

const maxCallDepth = 200

var maxSteps = 20_000_000 // for a file, or for a call of one of its functions

func (m *jsModule) eval(s *jsScope, n jsread.Node) any {
	if m.run.steps++; m.run.steps > maxSteps {
		m.unsupported(n, "a config that computes for so long")
	}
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
				b.WriteString(m.str(x.Exprs[i], m.eval(s, x.Exprs[i])))
			}
		}
		return b.String()
	case *jsread.Array:
		return m.evalList(s, x.Elems)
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
		v.own = false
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

func (m *jsModule) evalList(s *jsScope, elems []jsread.Node) []any {
	out := make([]any, 0, len(elems))
	for _, e := range elems {
		if e == nil {
			out = append(out, nil)
		} else if sp, ok := e.(*jsread.Spread); ok {
			out = append(out, m.iterate(sp.X, m.eval(s, sp.X))...)
		} else {
			out = append(out, m.eval(s, e))
		}
	}
	return out
}

// iterate lists what for...of visits.
func (m *jsModule) iterate(at jsread.Stmt, v any) []any {
	switch x := v.(type) {
	case []any:
		return x
	case string:
		out := []any{}
		for _, r := range x {
			out = append(out, string(r))
		}
		return out
	}
	m.fail(at, "%s is not a list", describeNode(at))
	return nil
}

func (m *jsModule) evalObject(s *jsScope, x *jsread.Object) any {
	o := NewObj()
	for _, p := range x.Props {
		if p.Spread {
			for _, kv := range m.entries(p.Value, m.eval(s, p.Value)) {
				o.set(kv.k, kv.v)
			}
			continue
		}
		name := p.Name
		if p.Computed != nil {
			name = m.propertyKey(p.Computed, m.eval(s, p.Computed))
		}
		o.set(name, m.eval(s, p.Value))
	}
	return o
}

func (m *jsModule) propertyKey(at jsread.Node, v any) string { return m.str(at, v) }

// evalChain evaluates a.b[c](d); short reports that an optional ?. ended it.
func (m *jsModule) evalChain(s *jsScope, n jsread.Node) (v any, short bool) {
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
		if length, ok := m.push(s, x); ok {
			return length, false
		}
		fn, short := m.evalChain(s, x.Fn)
		if short || x.Optional && isNullish(fn) {
			return nil, true
		}
		if id, ok := x.Fn.(*jsread.Ident); ok && id.Name == "require" && s.find("require") == nil {
			return m.require(s, x), false
		}
		return m.call(x, fn, m.evalList(s, x.Args)), false
	}
	return m.eval(s, n), false
}

// push does x if it is NAME.push(...) for a variable with a list of its own.
func (m *jsModule) push(s *jsScope, x *jsread.Call) (length any, ok bool) {
	f, ok := x.Fn.(*jsread.Member)
	if !ok || f.Name != "push" {
		return nil, false
	}
	id, ok := f.X.(*jsread.Ident)
	if !ok {
		return nil, false
	}
	v := s.find(id.Name)
	if v == nil || !v.own {
		return nil, false
	}
	more := m.evalList(s, x.Args)
	if !v.own {
		m.unsupported(f, "."+f.Name)
	}
	list := append(v.value.([]any), more...)
	v.value = list
	return float64(len(list)), true
}

func (m *jsModule) require(s *jsScope, x *jsread.Call) any {
	args := m.evalList(s, x.Args)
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
			f.m.bind(s, f.fn.Rest, append([]any{}, args[min(len(f.fn.Params), len(args)):]...), "let")
		}
		if f.fn.Result != nil {
			return f.m.eval(s, f.fn.Result)
		}
		v, _ := r.exec(f.m, s, f.fn.Body)
		return v
	case *jsNative:
		return f.call(&jsCall{f.name, m, at, args})
	case *jsNamedPlugin:
		return m.namedPlugin(at, f, args)
	case *jsPluginWithOptions:
		return f.make(m, at, args)
	case ConfigFunc, ColorFunc:
		var a FuncArgs
		if len(args) > 0 {
			a.ColorOptions = colorOptions(args[0])
			if theme := m.themeArgument(args[0]); theme != nil {
				a.Theme = func(path string, def any) any { return r.value(m.call(at, theme, []any{path, def})) }
			}
		}
		a.own = func(f any) any { return m.call(at, r.fromGo(f), args) }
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
	var methods []string
	switch x := v.(type) {
	case *Obj:
		if e, ok := x.Get(name); ok {
			return e
		}
	case *jsHost:
		if e, ok := x.props.Get(name); ok {
			return e
		}
		m.unsupported(at, x.name+"."+name)
	case *jsExports:
		return m.property(&x.jsHost, name, at)
	case []any:
		if name == "length" {
			return float64(len(x))
		}
		if i, ok := isArrayIndex(name); ok && i < uint64(len(x)) {
			return x[i]
		}
		switch name {
		case "join":
			return &jsNative{name: name, call: func(c *jsCall) any {
				sep := ","
				if a := c.arg(0); a != nil {
					sep = m.str(c.at, a)
				}
				parts := make([]string, len(x))
				for i, e := range x {
					if !isNullish(e) {
						parts[i] = m.str(c.at, e)
					}
				}
				return strings.Join(parts, sep)
			}}
		case "concat":
			return &jsNative{name: name, call: func(c *jsCall) any {
				out := append([]any{}, x...)
				for _, a := range c.args {
					if l, ok := a.([]any); ok {
						out = append(out, l...)
					} else {
						out = append(out, a)
					}
				}
				return out
			}}
		}
		methods = arrayMethods
	case string:
		units := utf16Encode(x)
		if name == "length" {
			return float64(len(units))
		}
		if i, ok := isArrayIndex(name); ok {
			if i < uint64(len(units)) {
				return utf16Decode(units[i : i+1])
			}
			return nil
		}
		methods = stringMethods
	case float64:
		methods = numberMethods
	case *RegExp:
		switch name {
		case "source":
			return x.Source
		case "flags":
			return x.Flags
		}
		m.unsupported(at, "using a regular expression")
	case *jsNative:
		if e, ok := x.props.Get(name); ok {
			return e
		}
		if x.partly {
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
	if containsStr(methods, name) || containsStr(objectMethods, name) {
		m.unsupported(at, "."+name)
	}
	if name == "default" && m.run.reader != nil {
		m.unsupported(at, "a default that may be all of a file") // see imported
	}
	return m.run.extras[identity(v)].lookup(name)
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
			return m.str(at, l) + m.str(at, r)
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
	case "==", "!=":
		equal := sameValue(l, r)
		if isNullish(l) || isNullish(r) {
			equal = isNullish(l) && isNullish(r)
		} else if jsTypeof(l) != jsTypeof(r) {
			m.unsupported(at, "comparing different kinds of values with "+op)
		}
		return equal == (op == "==")
	case "<", ">", "<=", ">=":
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
		if o, ok := r.(*Obj); ok {
			return o.Has(m.str(at, l))
		}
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

func (m *jsModule) evalAssign(s *jsScope, x *jsread.Assign) any {
	var get func() any
	var set func(v any)
	switch t := x.Target.(type) {
	case *jsread.Ident:
		v := s.find(t.Name)
		if v == nil {
			m.fail(t, "%s is not defined", t.Name)
		}
		if v.constant {
			m.fail(t, "%s is a constant", t.Name)
		}
		get, set = func() any { return v.value }, func(n any) { v.value, v.own = n, false }
	case *jsread.Member:
		obj, name := m.target(s, t)
		get = func() any { return m.property(obj, name, t) }
		switch o := obj.(type) {
		case *Obj:
			if name == "__proto__" {
				m.unsupported(t, "the prototype of an object (__proto__)")
			}
			set = func(v any) { o.set(name, v) }
		case []any:
			if i, ok := isArrayIndex(name); ok && i < uint64(len(o)) {
				set = func(v any) { o[i] = v }
			}
		case *jsHost:
			if o == m.run.env {
				set = func(v any) { o.props.Set(name, m.str(x.Value, v)) }
			}
		}
		if set == nil {
			m.unsupported(x, "this assignment")
		}
	default:
		m.eval(s, x.Target) // an Unsupported node
	}
	op := strings.TrimSuffix(x.Op, "=")
	switch op {
	case "":
	case "&&", "||", "??":
		old := get()
		if op == "&&" && !truthy(old) || op == "||" && truthy(old) || op == "??" && !isNullish(old) {
			return old
		}
		op = ""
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
	case *Obj, []any:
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
	if l, ok := v.([]any); ok {
		parts := make([]string, len(l))
		for i, e := range l {
			if !isNullish(e) {
				parts[i] = jsToString(e)
			}
		}
		return strings.Join(parts, ",")
	}
	return jsString(v)
}

// str converts a value to a string as JavaScript does.
func (m *jsModule) str(at jsread.Node, v any) string {
	if isFunction(v) {
		m.unsupported(at, "the text of a function")
	}
	switch v.(type) {
	case *PluginDef, *jsHost:
		return "[object Object]"
	}
	return jsToString(v)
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
	m.unsupported(at, "a number made of "+describeNode(at))
	return 0
}

// describeNode names an expression in an error: theme.colors.blue.
func describeNode(n jsread.Stmt) string {
	switch x := n.(type) {
	case *jsread.Ident:
		return x.Name
	case *jsread.Member:
		if x.Index != nil {
			if l, ok := x.Index.(*jsread.Literal); ok {
				if s, ok := l.Value.(string); ok {
					return describeNode(x.X) + "[" + strconv.Quote(s) + "]"
				}
			}
			return describeNode(x.X) + "[...]"
		}
		return describeNode(x.X) + "." + x.Name
	case *jsread.Call:
		return describeNode(x.Fn) + "()"
	}
	return "this value"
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
		return m.module.values["exports"], true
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
		return &jsHost{"import.meta", NewObj("url", jsmodule.FileURL(m.path))}, true
	case "process":
		return m.run.nodeProcess(), true
	case "console":
		o := NewObj()
		for _, k := range []string{"debug", "error", "info", "log", "warn"} {
			o.Set(k, &jsNative{name: k, call: func(*jsCall) any { return nil }})
		}
		return &jsHost{"console", o}, true
	case "Object":
		return objectGlobal, true
	case "String":
		return &jsNative{name: "String", partly: true, call: func(c *jsCall) any {
			if len(c.args) == 0 {
				return ""
			}
			return m.str(c.at, c.args[0])
		}}, true
	case "Number":
		return &jsNative{name: "Number", partly: true, call: func(c *jsCall) any {
			if len(c.args) == 0 {
				return 0.0
			}
			return m.num(c.at, c.args[0])
		}}, true
	case "parseFloat":
		return &jsNative{name: "parseFloat", call: func(c *jsCall) any {
			s := jsTrim(m.str(c.at, c.arg(0)))
			for prefix, sign := range map[string]int{"Infinity": 1, "+Infinity": 1, "-Infinity": -1} {
				if strings.HasPrefix(s, prefix) {
					return math.Inf(sign)
				}
			}
			if !jsParseFloatOK(s) {
				return math.NaN()
			}
			return parseFloatJS(s)
		}}, true
	case "parseInt":
		return &jsNative{name: "parseInt", call: func(c *jsCall) any {
			if r := c.arg(1); r != nil && r != 10.0 {
				m.unsupported(c.at, "parseInt with a base other than 10")
			}
			n, ok := parseIntJS(m.str(c.at, c.arg(0)))
			if !ok {
				return math.NaN()
			}
			return float64(n)
		}}, true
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

// objectGlobal is the part of Object that needs no engine.
var objectGlobal = &jsNative{
	name:   "Object",
	partly: true,
	call:   func(c *jsCall) any { c.m.unsupported(c.at, "Object()"); return nil },
	props: NewObj("assign", &jsNative{name: "assign", call: func(c *jsCall) any {
		target, ok := c.arg(0).(*Obj)
		if !ok {
			c.m.unsupported(c.at, "this Object.assign()")
		}
		for _, src := range c.args[1:] {
			for _, kv := range c.m.entries(c.at, src) {
				target.set(kv.k, kv.v)
			}
		}
		return target
	}}),
}

// nodeProcess is Node's process. Of the environment it only has NODE_ENV, as it is
// now, and what the config sets itself: what a config reads can end up in the
// stylesheet, for everybody to see, and other variables can hold secrets.
func (r *jsRun) nodeProcess() *jsHost {
	if r.process == nil {
		var mode any
		if v, ok := os.LookupEnv("NODE_ENV"); ok {
			mode = v
		}
		r.env = &jsHost{"process.env", NewObj("NODE_ENV", mode)}
		r.process = &jsHost{"process", NewObj(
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
