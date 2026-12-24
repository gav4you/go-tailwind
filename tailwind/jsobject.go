package tailwind

// Properties as JavaScript has them. o.x = y makes one that can be listed and
// changed, and a config needs no others. But the compilers (esbuild, TypeScript,
// SWC, Babel, Rollup) make them when they turn an ES module into CommonJS, and
// most packages on npm are made that way:
//
//	Object.defineProperty(exports, "__esModule", { value: true });
//	Object.defineProperty(exports, "default", { enumerable: true, get: () => plugin });

import (
	"iter"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
)

type (
	// jsShape is what an object has that its keys and values do not tell. Most
	// have none.
	jsShape struct {
		hidden *Obj               // the properties that are not listed
		names  *Obj               // the names of all properties, in their order; but no symbols
		attrs  map[string]jsAttrs // of those that o.x = y would make in another way
		proto  any                // what the object inherits from; nil: Object.prototype
		frozen bool               // by Object.freeze()
		odd    error              // why it is no value for a config: Tailwind would not take it for a plain object
	}
	jsAttrs int

	// jsSymbol is a symbol. As the name of a property it is its text, which is no
	// name that a text can be. Such properties are among the hidden ones of a shape.
	jsSymbol string

	// jsGetter is the value of a property that is worked out each time it is read.
	jsGetter struct {
		m   *jsModule
		at  jsread.Node
		f   any // the function that does it, or undefined
		set any // the one that gets a new value, or undefined
		of  func() any
		no  string // why it can't be read
	}
)

// What Object.defineProperty() sets unless told otherwise.
const (
	hidden    jsAttrs = 1 << iota // enumerable: false
	readOnly                      // writable: false
	permanent                     // configurable: false
)

// The prototypes. They are only good for what they are compared with, for
// Object.create(), and for their methods.
var (
	objectPrototype   = &jsHost{name: "Object.prototype"}
	functionPrototype = &jsHost{name: "Function.prototype"}
	arrayPrototype    = &jsHost{name: "Array.prototype"}
	stringPrototype   = &jsHost{name: "String.prototype"}
)

const (
	symbolStart  = "\x00Symbol."
	iteratorName = symbolStart + "iterator"
	primitiveKey = symbolStart + "toPrimitive"
	tagName      = symbolStart + "toStringTag"
)

func isSymbol(name string) bool { return strings.HasPrefix(name, symbolStart) }

func (o *Obj) shape() *jsShape {
	if o.js == nil {
		o.js = &jsShape{hidden: NewObj(), names: NewObj(), attrs: map[string]jsAttrs{}}
		for _, k := range o.names {
			o.js.names.Set(k, nil)
		}
	}
	return o.js
}

// prop finds a property of an object, hidden or not. Its value can be a jsGetter.
func (o *Obj) prop(name string) (any, bool) {
	v, ok := o.Get(name)
	if !ok && o != nil && o.js != nil {
		v, ok = o.js.hidden.Get(name)
	}
	return v, ok
}

func (o *Obj) attrs(name string) jsAttrs {
	if o == nil || o.js == nil {
		return 0
	}
	a := o.js.attrs[name]
	if o.js.frozen {
		a |= readOnly | permanent
	}
	return a
}

// put makes or changes a property.
func (o *Obj) put(name string, v any, attrs jsAttrs) {
	if attrs == 0 && (o.js == nil || !o.js.hidden.Has(name)) && !isSymbol(name) {
		o.set(name, v)
		if o.js != nil {
			delete(o.js.attrs, name)
		}
		return
	}
	s := o.shape()
	s.attrs[name] = attrs
	switch {
	case isSymbol(name):
		s.hidden.set(name, v)
	case attrs&hidden != 0:
		o.remove(name)
		s.hidden.set(name, v)
		s.names.set(name, nil)
	case s.hidden.Has(name):
		s.hidden.Delete(name)
		o.values[name] = v
		o.names = slices.DeleteFunc(slices.Clone(s.names.names), s.hidden.Has)
	default:
		o.set(name, v)
	}
}

// drop deletes a property, hidden or not.
func (o *Obj) drop(name string) {
	o.Delete(name)
	if o.js != nil {
		o.js.hidden.Delete(name)
		o.js.names.Delete(name)
		delete(o.js.attrs, name)
	}
}

// read is the value of a property of v, which can be a jsGetter.
func (r *jsRun) read(v, property any) any {
	g, ok := property.(*jsGetter)
	switch {
	case !ok:
		return property
	case g.no != "":
		g.m.unsupported(g.at, g.no)
	case g.of != nil:
		return g.of()
	case g.f == nil:
		return nil
	}
	return g.m.callWith(g.at, g.f, v, nil)
}

// get is the value of a property that an object itself has.
func (r *jsRun) get(o *Obj, name string) any {
	v, _ := o.prop(name)
	return r.read(o, v)
}

// all lists the properties of an object with their values.
func (r *jsRun) all(o *Obj) iter.Seq2[string, any] {
	return func(yield func(string, any) bool) {
		for _, k := range slices.Clone(o.keys()) {
			if !yield(k, r.read(o, o.values[k])) {
				return
			}
		}
	}
}

// props returns the object that holds the properties of v: for an object that is
// v, and for a function, a list or a plugin what a config gave it, or nil.
func (r *jsRun) props(v any) *Obj {
	if o, ok := v.(*Obj); ok {
		return o
	}
	if key := identity(v); key != nil {
		return r.extras[key]
	}
	return nil
}

// identity is a key for the object, list or function that v is, or nil.
func identity(v any) any {
	switch x := v.(type) {
	case *Obj, *jsList, *jsFunc, *jsNative, *jsNamedPlugin, *jsPluginWithOptions, *PluginDef:
		return x
	case []any:
		if len(x) > 0 {
			return &x[0]
		}
	}
	return nil
}

// addProps is props for a value that gets a property. It is nil if v can't have
// one here.
func (r *jsRun) addProps(v any) *Obj {
	o := r.props(v)
	if key := identity(v); o == nil && key != nil {
		if r.extras == nil {
			r.extras = map[any]*Obj{}
		}
		o = ownObj()
		r.extras[key] = o
	}
	return o
}

// ---- what a value has ----

// functionNames are the properties that a function has from the start.
func (m *jsModule) functionNames(f *jsFunc) []string {
	switch {
	case !f.fn.Plain:
		return []string{"length", "name"}
	case m.strict(f.scope, f.fn):
		return strictFunction
	}
	return sloppyFunction
}

var (
	strictFunction = []string{"length", "name", "prototype"}
	sloppyFunction = []string{"length", "name", "arguments", "caller", "prototype"}
	pluginNames    = []string{"handler", "config"}
	optionsPlugin  = append(slices.Clip(strictFunction), "__isOptionsFunction", "__pluginFunction", "__configFunction")
)

// npmPluginNames are the properties that the plugins ported to Go have on npm: a
// function has those that plugin.withOptions() gives it.
var npmPluginNames = map[string][]string{
	"@tailwindcss/aspect-ratio":      pluginNames,
	"@tailwindcss/container-queries": pluginNames,
	"@tailwindcss/forms":             optionsPlugin,
	"@tailwindcss/line-clamp":        pluginNames,
	"@tailwindcss/typography":        optionsPlugin,
	"daisyui":                        pluginNames,
	"flowbite/plugin":                optionsPlugin,
	"tailwind-scrollbar":             optionsPlugin,
	"tailwindcss-animate":            pluginNames,
	"tailwindcss-rtl":                pluginNames,
}

// ownNames is Object.getOwnPropertyNames(v).
func (m *jsModule) ownNames(at jsread.Stmt, v any) []string {
	v = behind(v)
	m.ownInJiti(at, v, "default")
	names, more := m.firstNames(at, v), m.run.props(v)
	if _, isObj := v.(*Obj); isObj || more == nil {
		return names
	}
	for _, k := range m.firstNames(at, more) {
		if !slices.Contains(names, k) {
			names = append(names, k)
		}
	}
	return names
}

// firstNames is ownNames without what a config gave a function, a list or a plugin.
func (m *jsModule) firstNames(at jsread.Stmt, v any) (names []string) {
	switch x := v.(type) {
	case *Obj:
		if x.js == nil {
			return slices.Clone(x.names)
		}
		return slices.Clone(x.js.names.names)
	case *jsList, []any, string:
		kvs := m.listed(at, x)
		if items, ok := listOf(x); ok { // and not the properties of the list
			kvs = slices.DeleteFunc(kvs, func(kv keyVal) bool { i, isIndex := isArrayIndex(kv.k); return !isIndex || i >= uint64(len(items)) })
		}
		for _, kv := range kvs {
			names = append(names, kv.k)
		}
		return append(names, "length")
	case *jsFunc:
		m.notClass(at, x)
		names = m.functionNames(x)
	case *jsNative:
		names = x.names
		for _, k := range x.props.keys() {
			if names != nil && !slices.Contains(names, k) {
				names = append(slices.Clip(names), k)
			}
		}
	case *jsHost:
		names = x.names
	case *PluginDef:
		names = pluginNames
	case *jsPluginWithOptions:
		names = optionsPlugin
	case *jsNamedPlugin:
		names = npmPluginNames[x.name]
	}
	if m.run.reader != nil && len(names) == len(optionsPlugin) && isFunction(v) {
		names = optionsPlugin[:len(strictFunction)+1] // Tailwind 4 adds only __isOptionsFunction
	}
	if names == nil {
		m.unsupported(at, "listing what "+describeNode(at)+" has")
	}
	return slices.Clone(names)
}

func isIndex(name string) bool {
	_, ok := isArrayIndex(name)
	return ok
}

// own finds a property that v itself has. Its value can be a jsGetter.
func (m *jsModule) own(at jsread.Stmt, v any, name string) (value any, attrs jsAttrs, ok bool) {
	v = behind(v)
	if o := m.run.props(v); o != nil {
		if value, ok = o.prop(name); ok {
			return value, o.attrs(name), true
		}
	}
	m.ownInJiti(at, v, name)
	unknown := func() any { return &jsGetter{m: m, at: jsread.At(at.Offset()), no: "." + name} }
	switch x := v.(type) {
	case *Obj:
		return nil, 0, false
	case string:
		if name == "length" {
			return m.property(x, name, at), hidden | readOnly | permanent, true
		}
		if i, isIndex := isArrayIndex(name); isIndex && i < uint64(len(m.units(at, x))) {
			return m.property(x, name, at), readOnly | permanent, true
		}
		return nil, 0, false
	case *jsList, []any:
		l, isList := x.(*jsList)
		if isList {
			if l.frozen {
				attrs = readOnly | permanent
			}
			if l.holes && l.left == nil {
				m.unsupported(at, "this of a list with items left out")
			}
			if value, ok = l.props.Get(name); ok {
				return value, attrs, true
			}
		}
		items, _ := listOf(x)
		if name == "length" {
			return float64(len(items)), attrs | hidden | permanent, true
		}
		if i, isIndex := isArrayIndex(name); isIndex && i < uint64(len(items)) && !(isList && l.left[int(i)]) {
			return items[i], attrs, true
		}
		return nil, 0, false
	case *jsNative:
		if value, ok = x.props.Get(name); ok {
			return value, 0, true
		}
	case *jsHost:
		if value, ok = x.props.Get(name); ok {
			return value, 0, true
		}
	}
	if !slices.Contains(m.firstNames(at, v), name) {
		return nil, 0, false
	}
	switch name {
	case "length", "name":
		return unknown(), hidden | readOnly, true
	case "arguments", "caller":
		return jsread.Null{}, hidden | readOnly | permanent, true
	case "prototype":
		return unknown(), hidden | permanent, true
	case "__isOptionsFunction":
		return true, 0, true
	}
	return unknown(), 0, true
}

// symbols are the symbols among the names of what v has.
func (m *jsModule) symbols(at jsread.Stmt, v any) []string {
	v = behind(v)
	if !isObject(v) && !isFunction(v) {
		m.unsupported(at, "listing the symbols of "+describeNode(at))
	}
	o := m.run.props(v)
	if o == nil || o.js == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(o.js.hidden.names), func(k string) bool { return !isSymbol(k) })
}

// symbolProperty is the property of v with a symbol as its name, if v itself has none.
func (m *jsModule) symbolProperty(v any, name string, at jsread.Stmt) any {
	if name == iteratorName {
		switch v.(type) {
		case *jsList, []any, string, *jsMap, *jsArguments:
			return &jsNative{name: "values", call: func(c *jsCall) any { return &jsIter{c.m.values(c.at, v)} }}
		case *jsIter:
			return &jsNative{name: iteratorName, call: func(c *jsCall) any { return v }}
		}
	}
	switch x := v.(type) {
	case *Obj, *jsList, []any, string, float64, bool, *PluginDef, *jsNamedPlugin, *jsPluginWithOptions:
		return nil
	case *jsFunc:
		if x.fn.Plain || x.fn.Arrow && !x.fn.Async {
			return nil
		}
	}
	m.unsupported(at, "what "+describeNode(at)+" is")
	return nil
}

// inherits reports whether v has a property from its prototype.
func (m *jsModule) inherits(at jsread.Stmt, v any, name string) bool {
	v = behind(v)
	if isSymbol(name) {
		return m.symbolProperty(v, name, at) != nil
	}
	switch x := v.(type) {
	case *Obj:
		if x.js != nil && x.js.proto != nil {
			if x.js.proto == (jsread.Null{}) {
				return false
			}
			m.unsupported(at, "this of an object with another prototype")
		}
	case *jsList, []any:
		if listMethod(name) != nil || slices.Contains(arrayMethods, name) {
			return true
		}
	default:
		if isFunction(v) && name != "prototype" && slices.Contains(functionMethods, name) {
			return true
		}
	}
	return slices.Contains(objectMethods, name)
}

// notClass stops for a class: what it has is not known here.
func (m *jsModule) notClass(at jsread.Stmt, f *jsFunc) {
	if f.fn.Class {
		m.unsupported(at, "a class")
	}
}

// ---- Object.defineProperty ----

// define is Object.defineProperty(v, name, desc).
func (m *jsModule) define(at jsread.Node, v any, name string, desc any) {
	d, ok := desc.(*Obj)
	if !ok {
		m.unsupported(at, "defining a property with "+describeNode(at))
	}
	r := m.run
	field := func(name string) (any, bool) {
		p, ok := d.prop(name)
		return r.read(d, p), ok
	}
	value, hasValue := field("value")
	get, hasGet := field("get")
	set, hasSet := field("set")
	_, hasWritable := field("writable")
	if hasGet || hasSet {
		if hasValue || hasWritable {
			m.fail(at, "a property can't have a getter or setter and a value")
		}
		if get != nil && !isFunction(get) || set != nil && !isFunction(set) {
			m.fail(at, "a getter or setter must be a function")
		}
	}
	if f, ok := v.(*jsFunc); ok {
		m.notClass(at, f)
	}

	old, was, had := m.own(at, v, name)
	current, isGetter := old.(*jsGetter)
	if isGetter && current.of != nil {
		m.unsupported(at, "defining "+name+" again")
	}
	isGetter = isGetter && current.no == ""
	attrs := was
	if !had {
		attrs = hidden | readOnly | permanent
	}
	flag := func(name string, bit jsAttrs) {
		if x, ok := field(name); ok {
			if attrs |= bit; truthy(x) {
				attrs &^= bit
			}
		}
	}
	flag("enumerable", hidden)
	flag("configurable", permanent)
	switch {
	case hasGet || hasSet:
		g := &jsGetter{m: m, at: at, f: get, set: set}
		if isGetter {
			if !hasGet {
				g.f = current.f
			}
			if !hasSet {
				g.set = current.set
			}
			if sameValue(g.f, current.f) && sameValue(g.set, current.set) {
				g = current
			}
		}
		attrs |= readOnly
		value = g
	case hasValue || hasWritable:
		if isGetter {
			old = nil
			attrs |= readOnly
		}
		flag("writable", readOnly)
		if !hasValue {
			value = old
		}
	default:
		value = old
	}
	if had && was&permanent != 0 {
		_, getsGetter := value.(*jsGetter)
		if attrs&permanent == 0 || attrs&hidden != was&hidden || isGetter != (getsGetter && value.(*jsGetter).no == "") ||
			was&readOnly != 0 && (attrs&readOnly == 0 || !sameKey(value, old)) {
			m.fail(at, "%q can't be defined again", name)
		}
	}
	if o, ok := v.(*Obj); ok && o.js != nil && o.js.frozen {
		if !had {
			m.fail(at, "%q can't be added to a frozen object", name)
		}
		return
	}
	m.assign(at, v, name, value, attrs)
}

// defineAll is Object.defineProperties(v, descs).
func (m *jsModule) defineAll(at jsread.Node, v, descs any) {
	m.copyEach(at, descs, func(name string, desc any) { m.define(at, v, name, desc) })
}

// assign gives v a property.
func (m *jsModule) assign(at jsread.Stmt, v any, name string, value any, attrs jsAttrs) {
	if name == "__proto__" {
		m.unsupported(at, "the prototype of an object (__proto__)")
	}
	m.changes(at, v, name)
	if isSymbol(name) {
		m.namesWith(at, name)
	}
	if _, isObj := v.(*Obj); !isObj && (isIndex(name) || slices.Contains([]string{"arguments", "caller", "prototype"}, name) || name == "length" && !isFunction(v)) {
		m.unsupported(at, "this assignment")
	}
	o := m.run.addProps(v)
	if o == nil {
		m.unsupported(at, "this assignment")
	}
	o.put(name, value, attrs)
	if name == tagName {
		o.js.odd = m.unsupportedError(at, "a value with Symbol.toStringTag")
	}
	m.grow(at, o.Len(), entrySize)
}

// namesWith stops for a symbol that changes what JavaScript does with an object.
func (m *jsModule) namesWith(at jsread.Stmt, symbol string) {
	switch word := strings.TrimPrefix(symbol, symbolStart); word {
	case "hasInstance", "isConcatSpreadable", "match", "matchAll", "replace", "search", "species", "split", "unscopables":
		m.unsupported(at, "a property with the name Symbol."+word)
	}
}

// descriptor is Object.getOwnPropertyDescriptor(v, name).
func (m *jsModule) descriptor(at jsread.Stmt, v any, name string) any {
	value, attrs, ok := m.own(at, v, name)
	if !ok {
		return nil
	}
	d := ownObj()
	if g, ok := value.(*jsGetter); ok && g.no == "" {
		if g.of != nil {
			m.unsupported(at, "how the property "+name+" is made")
		}
		d.Set("get", g.f)
		d.Set("set", g.set)
	} else {
		d.put("value", value, 0)
		if ok { // it is not known, which matters when somebody reads it
			d.put("value", value, readOnly)
		}
		d.Set("writable", attrs&readOnly == 0)
	}
	d.Set("enumerable", attrs&hidden == 0)
	d.Set("configurable", attrs&permanent == 0)
	return d
}

// ---- prototypes ----

// prototype is Object.getPrototypeOf(v).
func (m *jsModule) prototype(at jsread.Stmt, v any) any {
	switch x := behind(v).(type) {
	case *Obj:
		if x.js != nil && x.js.proto != nil {
			return x.js.proto
		}
		return objectPrototype
	case *jsList, []any:
		return arrayPrototype
	case *PluginDef:
		return objectPrototype
	case *jsNamedPlugin:
		if !isFunction(x) {
			return objectPrototype
		}
	case *jsHost:
		switch x {
		case objectPrototype:
			return jsread.Null{}
		case functionPrototype, arrayPrototype, stringPrototype, m.run.fs, pathModule, urlModule:
			return objectPrototype
		}
	case *jsFunc:
		if x.fn.Async {
			m.unsupported(at, "the prototype of an async function")
		}
	case nil, jsread.Null:
		m.fail(at, "%s has no prototype", jsToString(v))
	}
	if isFunction(v) {
		return functionPrototype
	}
	m.unsupported(at, "the prototype of "+describeNode(at))
	return nil
}

// create is Object.create(proto).
func (m *jsModule) create(at jsread.Stmt, proto any) *Obj {
	o := ownObj()
	switch proto {
	case objectPrototype:
	case jsread.Null{}:
		o.shape().proto = proto
	case functionPrototype:
		o.shape().proto = proto
		o.js.odd = m.unsupportedError(at, "a value that inherits from another one")
	default:
		m.unsupported(at, "an object that inherits from another one")
	}
	return o
}

// objectPrototypeMethod finds what every object has.
func objectPrototypeMethod(name string) func(c *jsCall) any {
	switch name {
	case "hasOwnProperty":
		return func(c *jsCall) any { return c.m.has(c.at, c.this, c.str(0)) }
	case "propertyIsEnumerable":
		return func(c *jsCall) any {
			_, attrs, ok := c.m.own(c.at, c.this, c.str(0))
			return ok && attrs&hidden == 0
		}
	case "toString":
		return func(c *jsCall) any {
			switch x := behind(c.this).(type) {
			case nil:
				return "[object Undefined]"
			case jsread.Null:
				return "[object Null]"
			case bool:
				return "[object Boolean]"
			case float64:
				return "[object Number]"
			case string:
				return "[object String]"
			case *jsList, []any:
				return "[object Array]"
			case *RegExp:
				return "[object RegExp]"
			case *jsMap:
				return "[object " + x.class() + "]"
			case *Obj:
				if tag, ok := x.prop(tagName); ok {
					return "[object " + c.m.str(c.at, c.m.run.read(x, tag)) + "]"
				}
				return "[object Object]"
			case *PluginDef:
				return "[object Object]"
			case *jsFunc:
				switch {
				case x.fn.Async:
					return "[object AsyncFunction]"
				case x.fn.Plain, x.fn.Class, x.fn.Arrow:
					return "[object Function]"
				}
			}
			c.m.unsupported(c.at, "the text of "+describeNode(c.at))
			return nil
		}
	}
	return nil
}

// ---- functions ----

// functionMethod finds f.call, f.apply and f.bind.
func functionMethod(f any, name string) func(c *jsCall) any {
	run := func(c *jsCall, this any, args []any) any {
		n, ok := f.(*jsNative)
		if !ok || n.method == nil {
			return c.m.callWith(c.at, f, this, args)
		}
		if n.fits == nil || !n.fits(this) {
			c.m.unsupported(c.at, "."+n.name+"() of this value")
		}
		return n.run(&jsCall{name: n.name, m: c.m, at: c.at, this: this, args: args})
	}
	switch name {
	case "call":
		return func(c *jsCall) any { return run(c, c.arg(0), c.args[min(1, len(c.args)):]) }
	case "apply":
		return func(c *jsCall) any {
			var args []any
			if !isNullish(c.arg(1)) {
				args = c.m.arrayLike(c.at, c.arg(1))
			}
			return run(c, c.arg(0), args)
		}
	case "bind":
		return func(c *jsCall) any {
			this, bound := c.arg(0), slices.Clone(c.args[min(1, len(c.args)):])
			return &jsNative{name: "bound", names: strictFunction[:2], m: c.m, at: c.at, call: func(c *jsCall) any {
				return run(c, this, append(slices.Clip(bound), c.args...))
			}}
		}
	}
	return nil
}

// run calls the method of a value.
func (f *jsNative) run(c *jsCall) any {
	result := f.method(c)
	if l, ok := result.(*jsList); ok && result != c.this {
		c.m.grow(c.at, len(l.items), itemSize*len(l.items))
	}
	return result
}

// jsArguments is what the word arguments means in a function.
type jsArguments struct{ items []any }

// arrayLike returns the items of a list, or of arguments.
func (m *jsModule) arrayLike(at jsread.Stmt, v any) []any {
	if a, ok := v.(*jsArguments); ok {
		return a.items
	}
	items, ok := listOf(v)
	if !ok {
		m.unsupported(at, "using "+describeNode(at)+" as a list")
	}
	return items
}

// jsFrame is one call of a function, or the run of a file.
type jsFrame struct {
	fn   *jsread.Func // nil for a file
	this any
	args []any
}

// frame finds the call that this and arguments belong to in a scope, and the scope
// of that function. An arrow function has none of its own.
func (s *jsScope) frame() (*jsFrame, *jsScope) {
	for s.call == nil || s.call.fn != nil && s.call.fn.Arrow {
		s = s.parent
	}
	return s.call, s
}

// strict reports whether code runs in JavaScript's strict mode. f is a function
// that is made in that scope, or nil.
func (m *jsModule) strict(s *jsScope, f *jsread.Func) bool {
	if m.strictFile || f != nil && f.Strict {
		return true
	}
	for ; s != nil; s = s.parent {
		if s.call != nil && s.call.fn != nil && s.call.fn.Strict {
			return true
		}
	}
	return false
}

// this is the value of the word this.
func (m *jsModule) this(s *jsScope, at jsread.Node) any {
	f, _ := s.frame()
	switch f.this.(type) {
	case nil, jsread.Null:
		if !m.strict(s, nil) {
			return globalThis
		}
	case bool, float64, string:
		if !m.strict(s, nil) {
			m.unsupported(at, "this")
		}
	}
	return f.this
}

var globalThis = &jsHost{name: "globalThis"}

// arguments is the value of the word arguments.
func (m *jsModule) arguments(s *jsScope, at jsread.Node) any {
	f, own := s.frame()
	if f.fn == nil {
		m.unsupported(at, "the arguments of a file")
	}
	for i, p := range f.fn.Params {
		// Without strict mode, the parameters and arguments[i] are the same.
		if v := own.vars.get(p.Name); v != nil && i < len(f.args) && (v.get != nil || !sameValue(v.value, f.args[i])) {
			m.unsupported(at, "arguments after a parameter was changed")
		}
	}
	return &jsArguments{f.args}
}
