package tailwind

// Proxy, and what else asks for a property with another object as the word this.

import (
	"slices"

	"github.com/gav4you/go4wind/internal/jsread"
)

// jsProxy is new Proxy(of, traps) for an object, a list or a function of the config.
type jsProxy struct {
	of    any
	traps *Obj
}

func newProxy(c *jsCall) any {
	traps, _ := c.arg(1).(*Obj)
	switch c.arg(0).(type) {
	case *Obj, *jsFunc, *jsList:
	default:
		traps = nil
	}
	if traps == nil {
		c.m.unsupported(c.at, "new Proxy() of this")
	}
	return &jsProxy{c.arg(0), traps}
}

// trap is the function that the Proxy has for an operation. If it is nil, the operation goes
// on with what the Proxy is for.
func (p *jsProxy) trap(m *jsModule, at jsread.Stmt, operation string) any {
	f := m.property(p.traps, operation, at)
	if isNullish(f) {
		return nil
	}
	if !isFunction(f) {
		m.fail(at, "the %s of a Proxy must be a function", operation)
	}
	return f
}

// call calls that function.
func (p *jsProxy) call(m *jsModule, at jsread.Stmt, f any, args ...any) any {
	return m.callWith(jsread.At(at.Offset()), f, p.traps, append([]any{p.of}, args...))
}

// targetOf is v, or what a Proxy is for if v is one. It stops if the Proxy has a function for
// one of the operations, which are those that come next.
func (m *jsModule) targetOf(at jsread.Stmt, v any, operations ...string) any {
	for {
		p, ok := v.(*jsProxy)
		if !ok {
			return behind(v)
		}
		for _, operation := range operations {
			if p.trap(m, at, operation) != nil {
				m.unsupported(at, "this with a Proxy that has the function "+operation+"()")
			}
		}
		v = p.of
	}
}

// fixed is the own property of what a Proxy is for, if that can't be changed: then the functions
// of the Proxy can't say something else.
func (p *jsProxy) fixed(m *jsModule, at jsread.Stmt, name string) (value any, attrs jsAttrs, ok bool) {
	if isFunction(p.of) && (name == "length" || name == "name") {
		return nil, 0, false
	}
	value, attrs, ok = m.own(at, p.of, name)
	return value, attrs, ok && attrs&permanent != 0
}

// keyOf is the name of a property as a value.
func keyOf(name string) any {
	if isSymbol(name) {
		return jsSymbol(name)
	}
	return name
}

// getFor is the property of v as receiver has it, which is this for a getter: a Proxy for v,
// for example.
func (m *jsModule) getFor(at jsread.Stmt, v any, name string, receiver any) any {
	if p, ok := v.(*jsProxy); ok {
		f := p.trap(m, at, "get")
		if f == nil {
			return m.getFor(at, p.of, name, receiver)
		}
		got := p.call(m, at, f, keyOf(name), receiver)
		if value, attrs, ok := p.fixed(m, at, name); ok && attrs&readOnly != 0 && !sameKey(got, value) {
			m.unsupported(at, "."+name+" of such a Proxy")
		}
		return got
	}
	if same, ok := receiver.(*jsProxy); sameKey(receiver, v) || ok && !m.computes(at, v, name) && same.of == v {
		return m.property(v, name, at)
	}
	switch v.(type) {
	case *Obj, *jsFunc, *jsList, []any:
	default:
		m.unsupported(at, "."+name+" for another object")
	}
	if !isFunction(v) || name != "length" && name != "name" {
		if e, _, ok := m.own(at, v, name); ok {
			return m.read(at, receiver, e)
		}
		if inheritsMore(v) {
			if e, _, end := m.inherited(at, v, name); end == nil {
				return m.read(at, receiver, e)
			}
		}
	}
	return m.property(v, name, at)
}

// computes reports whether a function gives the value of a property of v, which gets
// something as this.
func (m *jsModule) computes(at jsread.Stmt, v any, name string) bool {
	e, ok := m.run.props(v).prop(name)
	if !ok && inheritsMore(v) {
		e, _, _ = m.inherited(at, v, name)
	}
	_, ok = e.(*jsGetter)
	return ok
}

// setFor is Reflect.set(v, name, value, receiver).
func (m *jsModule) setFor(at jsread.Node, v any, name string, value, receiver any) bool {
	if p, ok := v.(*jsProxy); ok {
		f := p.trap(m, at, "set")
		if f == nil {
			return m.setFor(at, p.of, name, value, receiver)
		}
		if !truthy(p.call(m, at, f, keyOf(name), value, receiver)) {
			return false
		}
		if _, attrs, ok := p.fixed(m, at, name); ok && attrs&readOnly != 0 {
			m.unsupported(at, "setting ."+name+" of such a Proxy")
		}
		return true
	}
	if !sameKey(receiver, v) && m.targetOf(at, receiver, "getOwnPropertyDescriptor", "defineProperty") != v {
		m.unsupported(at, "Reflect.set() for another object")
	}
	return m.set(at, v, name, value, receiver) == ""
}

// isIn is name in v.
func (m *jsModule) isIn(at jsread.Stmt, v any, name string) bool {
	if o, ok := isBare(v); ok && !inAll(name) {
		_, ok = o.prop(name)
		return ok
	}
	if p, ok := v.(*jsProxy); ok {
		f := p.trap(m, at, "has")
		if f == nil {
			return m.isIn(at, p.of, name)
		}
		has := truthy(p.call(m, at, f, keyOf(name)))
		if _, _, ok := p.fixed(m, at, name); ok && !has {
			m.unsupported(at, "the in operator with such a Proxy")
		}
		return has
	}
	if v == any(globalThis) {
		return m.isGlobal(at, name)
	}
	m.sure(at, v, name)
	_, _, ok := m.own(at, v, name)
	return ok || m.inherits(at, v, name)
}

// remove is delete v[name]. It reports whether the property is gone.
func (m *jsModule) remove(at jsread.Stmt, v any, name string) bool {
	f, isFunc := v.(*jsFunc)
	l, isList := v.(*jsList)
	bound := false
	switch x := v.(type) {
	case *jsProxy:
		f := x.trap(m, at, "deleteProperty")
		if f == nil {
			return m.remove(at, x.of, name)
		}
		if !truthy(x.call(m, at, f, keyOf(name))) {
			return false
		}
		if _, _, ok := x.fixed(m, at, name); ok {
			m.unsupported(at, "this delete")
		}
		return true
	case *Obj, *jsFunc, *jsList:
	default:
		if x, ok := x.(*jsNative); ok && x.bound != nil {
			bound = true
		} else if isAnyObject(v) {
			if _, _, ok := m.own(at, v, name); ok {
				h, _ := v.(*jsHost)
				if h == nil || marked(h) == nil || slices.Contains(cssNames, name) {
					m.unsupported(at, "this delete")
				}
				delete(marked(h).marks, name)
			}
			return true
		}
	}
	_, attrs, ok := m.own(at, v, name)
	if !ok {
		return true
	}
	if attrs&permanent != 0 {
		return false
	}
	if isFunc && slices.Contains(m.firstNames(at, f), name) || bound && (name == "length" || name == "name") {
		m.unsupported(at, "this delete")
	}
	m.changes(at, v, name)
	if o, ok := v.(*Obj); ok {
		m.looks(2 * o.Len())
	}
	if i, isIndex := isArrayIndex(name); isIndex && isList {
		l.remove(int(i))
		return true
	}
	m.run.props(v).drop(name)
	return true
}
