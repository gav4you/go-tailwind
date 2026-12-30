package tailwind

// Classes, functions that new makes objects with, and what objects inherit from each
// other. Packages that work with colors have them:
//
//	function Color(value) { this.value = value }
//	Color.prototype.lighten = function (by) { return new Color(...) }
//
// The end of what an object inherits from is one of JavaScript's own prototypes, such as
// objectPrototype, or null.

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
)

type (
	// jsParts is what some functions have besides their code.
	jsParts struct {
		prototype any               // the property prototype, once made says so
		made      bool              // somebody has asked for prototype, or set it
		fixed     bool              // prototype can't be changed
		proto     any               // what the function itself inherits from; nil: Function.prototype
		home      any               // the object or the class that it is a method of, for super
		class     *jsClassParts     // for a class
		stops     *UnsupportedError // for a class that can't be read, for somebody who uses it
		private   jsPrivates        // what a class has with names such as #x
	}
	jsClassParts struct {
		derived bool      // it extends something
		fields  []jsField // of the objects that it makes
		methods []*jsPrivate
	}
	// jsField is a field of a class, or static { ... }.
	jsField struct {
		at       jsread.Stmt
		name     string
		private  *jsPrivate
		block    bool
		compiled bool    // see compiledClass
		filled   bool    // see filled
		value    *jsFunc // gives the value; nil: undefined
	}
	// jsPrivate is one of the names such as #x in a class. Each time that the class is
	// made it is another one.
	jsPrivate struct {
		name   string
		value  any // of a method, or a jsGetter
		method bool
	}
	jsPrivates map[*jsPrivate]any

	// jsPlace is a place in a file.
	jsPlace struct {
		m  *jsModule
		at jsread.Stmt
	}
)

// parts is what there is in more, for somebody who changes it.
func (f *jsFunc) parts() *jsParts {
	if f.more == nil {
		f.more = &jsParts{}
	}
	return f.more
}

// isConstructor reports whether new can make something of the function.
func (f *jsFunc) isConstructor() bool { return f.fn.Plain || f.fn.Class }

// hasPrototype reports whether the function has a property prototype. An async generator
// function has one too, but nothing can use that.
func (f *jsFunc) hasPrototype() bool { return f.isConstructor() || f.fn.Yields && !f.fn.Async }

// canConstruct reports whether new can call a function, as far as that is known.
func canConstruct(fn any) bool {
	switch f := function(fn).(type) {
	case *jsFunc:
		return f.isConstructor()
	case *jsNative:
		if f.bound != nil {
			return canConstruct(f.bound.fn)
		}
		return !f.v8 || f.library && f.name[0] <= 'Z' && f.name != "Symbol" && f.name != "BigInt"
	case *jsProxy:
		return canConstruct(f.of)
	}
	return isFunction(fn) && fn != any(functionPrototype)
}

func (f *jsFunc) derived() bool { return f.more != nil && f.more.class != nil && f.more.class.derived }

// prototype is F.prototype, which the objects inherit from that new F() makes, or the call of
// a generator function.
func (f *jsFunc) prototype() any {
	p := f.parts()
	if !p.made {
		o := ownObj()
		if f.fn.Yields {
			o.js = &jsShape{proto: generatorPrototype, from: jsPlace{f.m, f.fn}}
		} else {
			o.put("constructor", f, hidden)
		}
		p.prototype, p.made = o, true
	}
	return p.prototype
}

// length is how many arguments a function takes, as it says.
func (f *jsFunc) length() float64 {
	n := slices.IndexFunc(f.fn.Params, func(p *jsread.Pattern) bool { return p.Default != nil })
	if n < 0 {
		n = len(f.fn.Params)
	}
	return float64(n)
}

// ---- what a value inherits from ----

// above is what an object or a function of a config inherits from. It is nil for all others.
func above(v any) any {
	switch x := v.(type) {
	case *Obj:
		if x.js != nil && x.js.proto != nil {
			return x.js.proto
		}
		return objectPrototype
	case *jsFunc:
		if x.more != nil && x.more.proto != nil {
			return x.more.proto
		}
		return functionPrototype
	}
	return nil
}

// climb is above, for a way through all that a value inherits from. It counts the steps,
// so that such ways can't go on for ever.
func (r *jsRun) climb(v any) any {
	r.steps++
	return above(v)
}

// inheritsMore reports whether v inherits from something else than all objects or
// functions do.
func inheritsMore(v any) bool {
	switch x := v.(type) {
	case *Obj:
		return x.js != nil && x.js.proto != nil
	case *jsFunc:
		return x.more != nil && x.more.proto != nil
	}
	return false
}

// inherited finds a property in what v inherits from. Its value can be a jsGetter. If
// there is none, end is where what the config made ends: one of JavaScript's own
// prototypes, one of its functions, or null.
func (m *jsModule) inherited(at jsread.Stmt, v any, name string) (value any, attrs jsAttrs, end any) {
	for {
		v = above(v)
		m.run.count(m, at)
		switch x := v.(type) {
		case *Obj:
			if value, ok := x.prop(name); ok {
				return value, x.attrs(name), nil
			}
		case *jsFunc:
			if value, attrs, ok := m.own(at, x, name); ok {
				return value, attrs, nil
			}
		default:
			return nil, 0, v
		}
	}
}

// gotFrom reports whether custom finds a property.
func (m *jsModule) gotFrom(at jsread.Stmt, v any, name string) bool {
	_, ok := m.run.props(v).prop(name)
	if !ok && inheritsMore(v) {
		_, _, end := m.inherited(at, v, name)
		ok = end == nil
	}
	return ok
}

// custom is a property that v has from the config: from the start, or because it inherits
// it from something that the config made.
func (m *jsModule) custom(at jsread.Stmt, v any, name string) (any, bool) {
	e, ok := m.run.props(v).prop(name)
	if !ok && inheritsMore(v) {
		var end any
		e, _, end = m.inherited(at, v, name)
		ok = end == nil
	}
	if !ok {
		return nil, false
	}
	return m.read(at, v, e), true
}

// find is prop for an object that can inherit the property.
func (r *jsRun) find(o *Obj, name string) (any, bool) {
	v, ok := o.prop(name)
	if ok || o == nil || !inheritsMore(o) {
		return v, ok
	}
	for p := above(o); ; p = r.climb(p) {
		x := r.props(p)
		if v, ok = x.prop(name); ok || p == nil {
			return v, ok
		}
	}
}

// setPrototype is Object.setPrototypeOf(v, proto).
func (m *jsModule) setPrototype(at jsread.Stmt, v, proto any) {
	v, proto = behind(v), m.canInherit(at, behind(proto))
	if old := above(v); old != nil && old == proto {
		return
	}
	for p := proto; p != nil; p = m.run.climb(p) {
		if p == v {
			m.fail(at, "an object can't inherit from itself")
		}
	}
	if o, ok := v.(*Obj); ok && o.js != nil && o.js.frozen {
		m.fail(at, "a frozen object can't get another prototype")
	}
	m.inherit(at, v, proto)
}

// inherit is setPrototype for a new object or function, from which proto can't inherit.
func (m *jsModule) inherit(at jsread.Stmt, v, proto any) {
	switch x := v.(type) {
	case *Obj:
		if x.own {
			if proto == objectPrototype {
				proto = nil
			}
			s := x.light()
			s.proto, s.from = proto, jsPlace{m, at}
			return
		}
	case *jsFunc:
		if proto == functionPrototype {
			proto = nil
		}
		x.parts().proto = proto
		return
	}
	m.unsupported(at, "changing what this value inherits from")
}

// canInherit returns what an object is to inherit from, if that is possible here.
func (m *jsModule) canInherit(at jsread.Stmt, proto any) any {
	switch p := proto.(type) {
	case *Obj, *jsFunc, jsread.Null:
		return p
	case *jsHost:
		if p == objectPrototype || p == functionPrototype || p == arrayPrototype {
			return p
		}
	case *jsNative:
		if p.library {
			return p
		}
	}
	if !isAnyObject(proto) {
		m.fail(at, "an object can only inherit from another one or from null, not from %s", jsToString(proto))
	}
	m.unsupported(at, "an object that inherits from such a value")
	return nil
}

// isPrototypeOf is proto.isPrototypeOf(v).
func (m *jsModule) isPrototypeOf(at jsread.Stmt, proto, v any) bool {
	if !isAnyObject(v) {
		return false
	}
	proto = behind(proto)
	if isNullish(proto) {
		m.fail(at, "isPrototypeOf() can't be called for %s", jsToString(proto))
	}
	switch proto.(type) {
	case *Obj, *jsFunc, *jsNative, *jsHost:
	case *jsList, []any, *jsArguments, *jsMap, *RegExp, string, float64, bool: // nothing can inherit from these, see canInherit
		return false
	default:
		m.unsupported(at, "isPrototypeOf() of this value")
	}
	for v = m.targetOf(at, v, "getPrototypeOf"); ; {
		m.run.count(m, at)
		switch v = m.prototype(at, v); v {
		case proto:
			return true
		case jsread.Null{}:
			return false
		}
	}
}

// enumerable lists the names that for (... in v) visits.
func (m *jsModule) enumerable(at jsread.Stmt, v any) []any {
	if o, ok := v.(*Obj); ok && o.js == nil { // most are like this
		m.lists(at, o)
		out := make([]any, o.Len())
		for i, k := range o.names {
			out[i] = k
		}
		return out
	}
	kvs := m.listed(at, v)
	out := make([]any, len(kvs))
	for i, kv := range kvs {
		out[i] = kv.k
	}
	v = m.targetOf(at, v, "getPrototypeOf")
	if !inheritsMore(v) {
		return out
	}
	seen := map[string]bool{}
	for p := v; ; p = m.run.climb(p) {
		if above(p) == nil { // JavaScript's own prototypes and functions have nothing else that is listed
			if f, ok := p.(*jsNative); ok && slices.Contains(jsErrors, f.name) && !seen["stackTraceLimit"] {
				out = append(out, "stackTraceLimit")
			}
			return out
		}
		for _, k := range m.ownNames(at, p) {
			if seen[k] {
				continue
			}
			seen[k] = true
			if _, attrs, _ := m.own(at, p, k); p != v && attrs&hidden == 0 {
				out = append(out, k)
			}
		}
		m.grow(at, len(out), entrySize*len(seen))
	}
}

// ---- new ----

// evalNew makes something of a class that jsClass has, of an error, or of a function or a
// class of the config.
func (m *jsModule) evalNew(s *jsScope, x *jsread.New) any {
	id, ok := x.Fn.(*jsread.Ident)
	if ok && m.variable(s, id.No, id.Name) == nil && !m.run.made.Has(id.Name) {
		if class := jsClass(id.Name); class != nil {
			return class(&jsCall{name: id.Name, m: m, at: x, args: m.evalList(s, x, x.Args)})
		}
	}
	fn := m.eval(s, x.Fn)
	return m.construct(x, fn, m.evalList(s, x, x.Args), fn)
}

// construct is new fn(...args). target is what new.target is in it: fn, or a class that
// extends it.
func (m *jsModule) construct(at jsread.Node, fn any, args []any, target any) any {
	fn, target = function(fn), function(target)
	if p, ok := fn.(*jsProxy); ok {
		if !canConstruct(p) {
			m.fail(at, "%s is not a constructor", describeNew(at))
		}
		if trap := p.trap(m, at, "construct"); trap != nil {
			made := p.call(m, at, trap, &jsList{items: args}, target)
			if !isAnyObject(made) {
				m.fail(at, "the construct of a Proxy must return an object")
			}
			return made
		}
		return m.construct(at, p.of, args, target)
	}
	f, ok := fn.(*jsFunc)
	if !ok {
		return m.constructNative(at, fn, args, target)
	}
	if !f.isConstructor() {
		m.fail(at, "%s is not a constructor", describeNew(at))
	}
	m.notClass(at, f)
	m.run.push(m, at)
	defer m.run.pop()
	frame := &jsFrame{fn: f.fn, f: f, args: args, target: target, unset: f.derived()}
	if !frame.unset {
		frame.this = m.instance(at, target)
		m.initialize(at, f, frame.this)
	}
	var result any
	switch {
	case f.fn.Body.Stmts != nil:
		s := m.run.newCall(f)
		s.call = frame
		result = m.runFunc(at, f, s)
	case frame.unset: // it only calls super(...args)
		m.callSuper(at, frame, args)
	}
	switch {
	case isAnyObject(result):
		return result
	case frame.unset:
		m.fail(at, "the constructor has not called super()")
	case result != nil && f.derived():
		m.fail(at, "the constructor of a class that extends another one can only return an object")
	}
	return frame.this
}

// constructNative is construct for what is not a function of the config.
func (m *jsModule) constructNative(at jsread.Node, fn any, args []any, target any) any {
	f, _ := fn.(*jsNative)
	switch {
	case !isFunction(fn) && !isHost(fn) || fn == functionPrototype: // a class that extends null has that
		m.fail(at, "%s is not a constructor", describeNew(at))
	case f == nil:
	case f.bound != nil:
		if target == fn {
			target = f.bound.fn
		}
		return m.construct(at, f.bound.fn, append(f.bound.args, args...), target)
	case f.library && slices.Contains(jsErrors, f.name):
		return m.newError(at, m.instance(at, target), args)
	case f.library && f.name == "Object" && target != fn:
		return m.instance(at, target)
	case !canConstruct(f):
		m.fail(at, "%s is not a constructor", describeNew(at))
	case f.library && f.name == "Object":
		return f.call(&jsCall{name: f.name, m: m, at: at, args: args})
	case target != fn:
		m.unsupported(at, "a class that extends "+f.name)
	default:
		class := f.make
		if f.library {
			class = jsClass(f.name)
		}
		if class != nil {
			return class(&jsCall{name: f.name, m: m, at: at, args: args})
		}
	}
	m.unsupported(at, "new "+describeNew(at)+"()")
	return nil
}

// describeNew names what stands behind the word new.
func describeNew(at jsread.Node) string {
	switch x := at.(type) {
	case *jsread.New:
		return describeNode(x.Fn)
	case *jsread.Call:
		if _, ok := x.Fn.(*jsread.Super); ok {
			return "what the class extends"
		}
	}
	return "this value"
}

// instance makes an object that inherits from target.prototype.
func (m *jsModule) instance(at jsread.Node, target any) *Obj {
	o := ownObj()
	m.grow(at, 0, entrySize)
	if p := behind(m.property(target, "prototype", at)); isAnyObject(p) && p != objectPrototype {
		o.js = &jsShape{proto: m.canInherit(at, p), from: jsPlace{m, at}}
	}
	return o
}

// madeBy is v instanceof f.
func (m *jsModule) madeBy(at jsread.Stmt, v any, f *jsFunc) bool {
	m.notClass(at, f)
	if is, ok := m.custom(at, f, hasInstance); ok && !isNullish(is) {
		return truthy(m.callWith(jsread.At(at.Offset()), is, f, []any{v}))
	}
	if !isAnyObject(v) {
		return false
	}
	var p any
	if f.hasPrototype() {
		p = behind(f.prototype())
	}
	if !isAnyObject(p) {
		m.fail(at, "the function on the right of instanceof has no prototype")
	}
	return m.inheritsFrom(at, v, p)
}

// inheritsFrom reports whether p is among what v inherits from.
func (m *jsModule) inheritsFrom(at jsread.Stmt, v, p any) bool {
	v = m.targetOf(at, v, "getPrototypeOf")
	for {
		next := m.run.climb(v)
		if next == nil {
			if above(p) != nil {
				return false // what the config did not make does not inherit from what it made
			}
			next = m.prototype(at, v)
		}
		if next == p {
			return true
		} else if next == (jsread.Null{}) {
			return false
		}
		v = next
	}
}

// endsAt is the last one of JavaScript's prototypes that v inherits from.
func (m *jsModule) endsAt(at jsread.Stmt, v any) any {
	_, _, end := m.inherited(at, v, "")
	return end
}

// ---- classes ----

// notClass stops for a class that can't be read.
func (m *jsModule) notClass(at jsread.Stmt, f *jsFunc) {
	if f.more != nil && f.more.stops != nil {
		panic(f.more.stops)
	}
	if f.fn.Unread {
		m.unsupported(at, "a class")
	}
}

// evalClass makes a class. Many packages have some that a plugin does not need. So one that
// needs an engine only stops the config when it is used, unless the code in it could have
// done something else already.
func (m *jsModule) evalClass(s *jsScope, x *jsread.Class) any {
	var f *jsFunc
	err := m.later(func() { f = m.newClass(s, x) })
	if err == nil {
		return f
	}
	names := []jsread.Node{x.Extends}
	for _, d := range x.Members {
		if d.Static && (d.Field || d.Block) {
			panic(err)
		}
		names = append(names, d.Computed)
	}
	if !onlyReads(names...) {
		panic(err)
	}
	return &jsFunc{m: m, fn: x.Constructor, scope: s, more: &jsParts{stops: err}}
}

// onlyReads reports whether expressions are names, properties and the like, which change nothing.
func onlyReads(list ...jsread.Node) bool {
	for _, n := range list {
		ok := false
		switch x := n.(type) {
		case nil, *jsread.Ident, *jsread.Literal:
			ok = true
		case *jsread.Template:
			ok = onlyReads(x.Exprs...)
		case *jsread.Member:
			ok = onlyReads(x.X) && (x.Index == nil || onlyReads(x.Index))
		}
		if !ok {
			return false
		}
	}
	return true
}

// later runs f, and returns the error if that needs an engine.
func (m *jsModule) later(f func()) (needsEngine *UnsupportedError) {
	level := m.run.level
	defer func() {
		e := recover()
		if u, ok := e.(*UnsupportedError); ok {
			needsEngine, m.run.level = u, level
		} else if e != nil {
			panic(e)
		}
	}()
	f()
	return nil
}

func (m *jsModule) newClass(s *jsScope, x *jsread.Class) *jsFunc {
	s = m.run.newScope(s, x.Scope)
	s.strict = true
	proto := ownObj()
	class := &jsClassParts{derived: x.Extends != nil}
	f := &jsFunc{m: m, fn: x.Constructor, scope: s, more: &jsParts{prototype: proto, made: true, fixed: true, home: proto, class: class}}
	if x.Name != "" { // it is not there yet
		s.vars[0].state = isUnready
	}
	private := map[string]*jsPrivate{}
	for i := range x.Members {
		if d := &x.Members[i]; d.Private && private[d.Name] == nil {
			private[d.Name] = &jsPrivate{name: d.Name, method: !d.Field}
			*s.get(d.Name) = jsVar{private[d.Name], isConst}
		}
	}
	if x.Extends != nil {
		m.extends(x, f, proto, behind(m.eval(s, x.Extends)))
	}
	compiled := m.compiledClass(x)
	filled := compiled && filled(x)
	proto.put("constructor", f, hidden)
	var static []jsField
	for i := range x.Members {
		d := &x.Members[i]
		var target any = proto
		if d.Static {
			target = f
		}
		name, value := d.Name, d.Value
		if d.Computed != nil {
			name = m.propertyKey(d.Computed, m.eval(s, d.Computed))
			if d.Field {
				value = d.FieldNamed(name)
			} else {
				value = d.Function(name)
			}
		}
		var fn *jsFunc
		if value != nil {
			fn = &jsFunc{m: m, fn: value.(*jsread.Func), scope: s, more: &jsParts{home: target}}
		}
		switch p := private[name]; {
		case d.Block || d.Field:
			field := jsField{at: d.At, name: name, value: fn, block: d.Block, compiled: compiled, filled: filled}
			if d.Private {
				field.private = p
			}
			if d.Static {
				static = append(static, field)
			} else {
				class.fields = append(class.fields, field)
			}
		case d.Private:
			old := p.value
			if p.value = fn; d.Getter || d.Setter {
				p.value = m.accessor(d, old, fn)
			}
			switch {
			case old != nil:
			case d.Static:
				m.addPrivate(d.At, f, p, nil)
			default:
				class.methods = append(class.methods, p)
			}
		case d.Getter || d.Setter:
			old, _ := m.run.props(target).prop(name)
			m.assign(d.At, target, name, m.accessor(d, old, fn), hidden|readOnly)
		default:
			m.assign(d.At, target, name, fn, hidden)
		}
		m.grow(d.At, 0, entrySize)
	}
	if x.Name != "" {
		s.vars[0] = jsVar{f, isConst}
	}
	for _, d := range static {
		m.addField(d, f)
	}
	return f
}

// accessor adds a function that reads or sets a property to the one that old has already.
func (m *jsModule) accessor(d *jsread.ClassMember, old any, f *jsFunc) *jsGetter {
	g := &jsGetter{m: m, at: d.Value}
	if other, ok := old.(*jsGetter); ok {
		*g = *other
	}
	if d.Getter {
		g.f = f
	} else {
		g.set = f
	}
	return g
}

// extends lets the class f, whose prototype is proto, inherit from another one.
func (m *jsModule) extends(x *jsread.Class, f *jsFunc, proto *Obj, parent any) {
	at := x.Extends
	if parent == (jsread.Null{}) {
		m.inherit(at, proto, parent)
		return
	}
	known := false
	switch p := parent.(type) {
	case *jsFunc:
		m.notClass(at, p)
		known = p.isConstructor()
	case *jsNative:
		known = p.library && (p.name == "Object" || slices.Contains(jsErrors, p.name)) || p.bound != nil
	}
	if _, own := parent.(*jsFunc); !known && !own && (isFunction(parent) || isHost(parent)) {
		m.unsupported(at, "a class that extends "+describeNode(at))
	} else if !known {
		m.fail(at, "a class can't extend %s, which is not a constructor", describeNode(at))
	}
	p := behind(m.property(parent, "prototype", at))
	if !isAnyObject(p) && p != (jsread.Null{}) {
		m.fail(at, "a class can't extend %s, whose prototype is no object", describeNode(at))
	}
	m.inherit(at, proto, m.canInherit(at, p))
	m.inherit(at, f, m.canInherit(at, parent))
}

func isHost(v any) bool { _, ok := v.(*jsHost); return ok }

// isLibrary reports whether v is the one of JavaScript's functions with that name.
func isLibrary(v any, name string) bool {
	f, ok := v.(*jsNative)
	return ok && f.library && f.name == name
}

// isPrivate reports whether x is y.#name.
func isPrivate(x *jsread.Member) bool { return x.Index == nil && strings.HasPrefix(x.Name, "#") }

// initialize gives a new object the fields of the class f.
func (m *jsModule) initialize(at jsread.Node, f *jsFunc, this any) {
	if f.more == nil || f.more.class == nil {
		return
	}
	for _, p := range f.more.class.methods {
		m.addPrivate(at, this, p, nil)
	}
	for _, d := range f.more.class.fields {
		m.addField(d, this)
	}
}

func (m *jsModule) addField(d jsField, this any) {
	var v any
	if d.value != nil {
		v = d.value.m.callWith(d.value.fn, d.value, this, nil)
	}
	at := jsread.At(d.at.Offset())
	switch {
	case d.block:
	case d.private != nil:
		m.addPrivate(at, this, d.private, v)
	default:
		old, attrs, had := m.own(at, this, d.name)
		if d.compiled {
			known := had
			if !had && inheritsMore(this) {
				var from any
				old, attrs, from = m.inherited(at, this, d.name)
				known = from == nil || slices.Contains(objectMethods, d.name)
			}
			if _, isGetter := old.(*jsGetter); isGetter || attrs&readOnly != 0 || known && d.value == nil {
				m.unsupported(at, "a field of a class in place of what is there")
			}
			if d.value == nil {
				if o, ok := this.(*Obj); !ok {
					m.unsupported(at, "such a field of a class")
				} else if !d.filled {
					o.light().left = append(o.light().left, d.name)
				}
				return
			}
		}
		if had && attrs&permanent != 0 {
			m.fail(at, "%q can't be defined again", d.name)
		}
		if o, ok := this.(*Obj); ok && o.js != nil && o.js.frozen {
			m.fail(at, "%q can't be added to a frozen object", d.name)
		}
		m.assign(at, this, d.name, v, 0)
	}
}

// compiledClass reports whether Tailwind's loader compiles the fields of a class. Node does
// that itself when it can run the config, so all has to stop that would not be the same then:
// the loader turns { x = 1 } into this.x = 1 at the start of the constructor or after super(),
// and does not know private fields.
func (m *jsModule) compiledClass(x *jsread.Class) bool {
	if m.byNode || m.run.reader != nil || m.babel {
		return false
	}
	var fields, others jsread.Stmt
	objects := false
	for i := range x.Members {
		switch d := &x.Members[i]; {
		case d.Field && !d.Private:
			fields = d
			objects = objects || !d.Static
			if d.Computed != nil && !d.Number || d.Static && d.Value == nil {
				m.unsupported(d, "such a field of a class")
			}
		case d.Block || d.Field:
			others = d
		}
	}
	if fields != nil && others != nil {
		m.unsupported(others, "a class with fields and private ones")
	}
	if f := x.Constructor; objects && f.Super != nil && !slices.ContainsFunc(f.Body.Stmts, func(st jsread.Stmt) bool {
		e, ok := st.(*jsread.ExprStmt)
		return ok && e.X == f.Super
	}) {
		m.unsupported(f.Super, "super() inside of something else, in a class with fields")
	}
	return fields != nil
}

// filled reports whether the constructor of a class begins with this.a = ..., this.b = ... for
// its fields without a value, and these are its last ones. Then nothing can see that
// Tailwind's loader leaves them out, and that they are undefined in Node until then.
func filled(x *jsread.Class) bool {
	var fields []*jsread.ClassMember
	for i := range x.Members {
		switch d := &x.Members[i]; {
		case !d.Field || d.Static || d.Private:
		case d.Value == nil:
			fields = append(fields, d)
		case fields != nil:
			return false
		}
	}
	body := x.Constructor.Body.Stmts
	if x.Constructor.Super != nil && len(body) > 0 {
		body = body[1:] // super(), or compiledClass stops
	}
	if len(body) < len(fields) {
		return false
	}
	for i, d := range fields {
		st, _ := body[i].(*jsread.ExprStmt)
		if st == nil {
			return false
		}
		set, _ := st.X.(*jsread.Assign)
		if set == nil || set.Op != "=" || !withoutThis(set.Value) {
			return false
		}
		to, _ := set.Target.(*jsread.Member)
		if to == nil || to.Index != nil || to.Name != d.Name {
			return false
		}
		if _, this := to.X.(*jsread.This); !this {
			return false
		}
	}
	return true
}

// withoutThis reports whether this is nowhere in an expression. It knows only simple ones.
func withoutThis(x jsread.Node) bool {
	all := func(list ...jsread.Node) bool {
		return !slices.ContainsFunc(list, func(x jsread.Node) bool { return !withoutThis(x) })
	}
	switch x := x.(type) {
	case nil, *jsread.Ident, *jsread.Literal, *jsread.Regexp:
		return true
	case *jsread.Template:
		return all(x.Exprs...)
	case *jsread.Array:
		return all(x.Elems...)
	case *jsread.Object:
		return !slices.ContainsFunc(x.Props, func(p jsread.Prop) bool { return !all(p.Computed, p.Value) })
	case *jsread.Spread:
		return all(x.X)
	case *jsread.Unary:
		return all(x.X)
	case *jsread.Binary:
		return all(x.L, x.R)
	case *jsread.Cond:
		return all(x.Test, x.Then, x.Else)
	case *jsread.Member:
		return all(x.X, x.Index)
	case *jsread.Call:
		return all(x.Fn) && all(x.Args...)
	case *jsread.New:
		return all(x.Fn) && all(x.Args...)
	}
	return false
}

// ---- super ----

// callSuper is super(...args) in the call of a constructor.
func (m *jsModule) callSuper(at jsread.Node, frame *jsFrame, args []any) any {
	if frame.f == nil || !frame.f.derived() {
		m.reject(at, "super() is only for the constructor of a class that extends another one")
	}
	this := m.construct(at, above(frame.f), args, frame.target)
	if !frame.unset {
		m.fail(at, "super() was called twice")
	}
	frame.this, frame.unset = this, false
	m.initialize(at, frame.f, this)
	return this
}

// superProperty is super.name in a method.
func (m *jsModule) superProperty(s *jsScope, at jsread.Node, name string) (v, this any) {
	frame, _ := s.frame()
	if frame.f == nil || frame.f.more == nil || frame.f.more.home == nil {
		m.reject(at, "super is only for methods")
	}
	this = m.this(s, at)
	home := frame.f.more.home
	e, _, end := m.inherited(at, home, name)
	switch {
	case end == nil:
		return m.read(at, this, e), this
	case above(home) == any(jsread.Null{}):
		m.fail(at, "cannot read %q of super (null)", name)
	}
	return m.property(m.create(at, end), name, at), this
}

// ---- private names ----

// privates is what v has with private names. With add set it is there to be changed, or nil
// if v can't have any here.
func (m *jsModule) privates(v any, add bool) jsPrivates {
	var all *jsPrivates
	switch x := v.(type) {
	case *Obj:
		if add {
			x.light()
		} else if x.js == nil {
			return nil
		}
		all = &x.js.private
	case *jsFunc:
		if !add && x.more == nil {
			return nil
		}
		all = &x.parts().private
	default:
		return nil
	}
	if *all == nil && add {
		*all = jsPrivates{}
	}
	return *all
}

func (m *jsModule) addPrivate(at jsread.Stmt, v any, p *jsPrivate, value any) {
	m.run.count(m, at)
	all := m.privates(v, true)
	if all == nil {
		m.unsupported(at, p.name+" of this value")
	}
	if _, ok := all[p]; ok {
		m.fail(at, "%s can't be added twice", p.name)
	}
	all[p] = value
}

// private finds what a private name means at a place.
func (m *jsModule) private(s *jsScope, at jsread.Stmt, name string) *jsPrivate {
	v := s.find(name)
	if v == nil {
		m.reject(at, "%s is not in a class around this", name)
	}
	return v.value.(*jsPrivate)
}

// privatesWith finds what v.#name means, and the private names of v, which has it.
func (m *jsModule) privatesWith(s *jsScope, at jsread.Node, v any, name string) (*jsPrivate, jsPrivates) {
	p, all := m.private(s, at, name), m.privates(v, false)
	if _, ok := all[p]; !ok {
		if !isAnyObject(v) || above(v) != nil {
			m.fail(at, "this value has no %s", name)
		}
		m.unsupported(at, name+" of this value")
	}
	return p, all
}

// privateMember is v.#name.
func (m *jsModule) privateMember(s *jsScope, at jsread.Node, v any, name string) any {
	v = behind(v)
	p, all := m.privatesWith(s, at, v, name)
	if !p.method {
		return all[p]
	}
	g, isGetter := p.value.(*jsGetter)
	if !isGetter {
		return p.value
	}
	if g.f == nil {
		m.fail(at, "%s can only be set", name)
	}
	return m.run.read(v, g)
}

// setPrivate is v.#name = value.
func (m *jsModule) setPrivate(s *jsScope, at jsread.Node, v any, name string, value any) {
	v = behind(v)
	p, all := m.privatesWith(s, at, v, name)
	if !p.method {
		all[p] = value
		return
	}
	g, isGetter := p.value.(*jsGetter)
	if !isGetter || g.set == nil {
		m.fail(at, "%s can't be changed", name)
	}
	m.callWith(at, g.set, v, []any{value})
}

// ---- simple values ----

// customized reports whether the config can have a function that makes a text or a number of
// the value v. Lists and functions have one only if somebody gave it to them.
func (m *jsModule) customized(v any) bool {
	o, isObj := v.(*Obj)
	if isObj && o.js == nil {
		return o.Has("toString") || o.Has("valueOf")
	}
	return isObj || inheritsMore(v) || m.run.props(v) != nil
}

// noNumber reports whether v is a function whose text is its code, which is never a number.
func (r *jsRun) noNumber(v any) bool {
	if !isFunction(v) {
		return false
	}
	for ; v != nil; v = r.climb(v) {
		o := r.props(v)
		for _, name := range []string{primitiveKey, "valueOf", "toString"} {
			if _, ok := o.prop(name); ok {
				return false
			}
		}
	}
	return true
}

// simpleValue is the method simple. As a variable that is set when the program starts, it
// lets JavaScript's own things, which are variables too, make texts and numbers of values.
var simpleValue func(m *jsModule, at jsread.Node, v any, want string) any

func init() { simpleValue = (*jsModule).simple }

// simple is what an operator makes of an object, a list or a function, with the functions
// that this has for it. want is "string", "number" or "default".
func (m *jsModule) simple(at jsread.Node, v any, want string) any {
	isSimple := func(v any) bool { return !isAnyObject(v) }
	if f, ok := m.custom(at, v, primitiveKey); ok && !isNullish(f) {
		if x := m.callWith(at, f, v, []any{want}); isSimple(x) {
			return x
		}
		m.fail(at, "an object can't be made a simple value")
	}
	names := []string{"valueOf", "toString"}
	if want == "string" {
		slices.Reverse(names)
	}
	if _, isList := listOf(v); isList {
		names = append(names, "join") // the function toString() of a list calls it
	}
	o, isObj := v.(*Obj)
	for _, name := range names {
		f, ok := m.custom(at, v, name)
		if !ok {
			if isObj && name == "toString" {
				switch m.endsAt(at, o) {
				case any(objectPrototype), any(generatorPrototype):
					return "[object " + m.kind(at, o) + "]"
				case jsread.Null{}:
				default:
					m.unsupported(at, "the text of "+describeNode(at))
				}
			}
			continue
		}
		if isFunction(f) {
			if x := m.callWith(at, f, v, nil); isSimple(x) {
				return x
			}
		}
	}
	if isObj {
		m.fail(at, "an object without a function toString() has no text")
	}
	return m.plainText(at, v)
}
