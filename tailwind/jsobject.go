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
		hidden  *Obj               // the properties that are not listed
		names   *Obj               // the names of all properties, in their order; but no symbols. nil: those of the object
		attrs   map[string]jsAttrs // of those that o.x = y would make in another way
		proto   any                // what the object inherits from; nil: Object.prototype
		from    jsPlace            // where it got that
		private jsPrivates         // what it has with names such as #x
		isError bool               // new Error() made it, or a class that extends that
		frozen  bool               // by Object.freeze()
		odd     error              // why it is no value for a config: Tailwind would not take it for a plain object
		gen     *jsGen             // for a generator
		// left are the fields without a value in its class. In Node they are there from the
		// start. Tailwind's loader leaves them out, so they come when something sets them.
		left []string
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

const (
	symbolStart  = "\x00Symbol."
	hasInstance  = symbolStart + "hasInstance"
	iteratorName = symbolStart + "iterator"
	primitiveKey = symbolStart + "toPrimitive"
	tagName      = symbolStart + "toStringTag"
)

func isSymbol(name string) bool { return strings.HasPrefix(name, symbolStart) }

// light is the shape of an object without the names, for those who don't need them.
func (o *Obj) light() *jsShape {
	if o.js == nil {
		o.js = &jsShape{}
	}
	return o.js
}

func (o *Obj) shape() *jsShape {
	s := o.light()
	if s.names == nil {
		s.hidden, s.names, s.attrs = NewObj(), NewObj(), map[string]jsAttrs{}
		for _, k := range o.names {
			s.names.Set(k, nil)
		}
	}
	return s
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
		o.set(name, v)
		o.order(slices.DeleteFunc(slices.Clone(s.names.names), s.hidden.Has))
	default:
		o.set(name, v)
	}
}

// drop deletes a property, hidden or not.
func (o *Obj) drop(name string) {
	o.Delete(name)
	if o.js != nil && o.js.names != nil {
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

// get is the value of a property of an object, as far as the config gave it one.
func (r *jsRun) get(o *Obj, name string) any {
	v, _ := r.find(o, name)
	return r.read(o, v)
}

// all lists the properties of an object with their values.
func (r *jsRun) all(o *Obj) iter.Seq2[string, any] {
	return func(yield func(string, any) bool) {
		for _, k := range slices.Clone(o.keys()) {
			if !yield(k, r.read(o, o.lookup(k))) {
				return
			}
		}
	}
}

// props returns the object that holds the properties of v: for an object that is
// v, and for a function, a list or a plugin what a config gave it, or nil.
func (r *jsRun) props(v any) *Obj {
	switch x := v.(type) {
	case *Obj:
		return x
	case *jsList:
		return x.props
	case *jsHost:
		if x == globalThis {
			return r.made
		}
	}
	if key := identity(v); key != nil {
		return r.extras[key]
	}
	return nil
}

// identity is a key for the object, list or function that v is, or nil.
func identity(v any) any {
	switch x := v.(type) {
	case *Obj, *jsList, *jsFunc, *jsNative, *jsNamedPlugin, *jsPluginWithOptions:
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
	if v == any(globalThis) && r.made == nil {
		r.made = ownObj()
	}
	key := identity(v)
	if o := r.props(v); o != nil || key == nil {
		return o
	}
	o := ownObj()
	if l, ok := v.(*jsList); ok {
		l.props = o
		return o
	}
	if r.extras == nil {
		r.extras = map[any]*Obj{}
	}
	r.extras[key] = o
	return o
}

// ---- what a value has ----

// functionNames are the properties that a function has from the start.
func (m *jsModule) functionNames(at jsread.Stmt, f *jsFunc) []string {
	switch m.notClass(at, f); {
	case f.fn.Yields && f.fn.Async:
		m.unsupported(at, "listing what an async generator function has")
	case !f.hasPrototype():
		return []string{"length", "name"}
	case f.fn.Class || f.fn.Yields || f.m.strict(f.scope, f.fn):
		return strictFunction
	}
	return sloppyFunction
}

var (
	strictFunction = []string{"length", "name", "prototype"}
	sloppyFunction = []string{"length", "name", "arguments", "caller", "prototype"}
	optionsPlugin  = append(slices.Clip(strictFunction), "__isOptionsFunction", "__pluginFunction", "__configFunction")
)

// npmPluginNames are the properties of the plugins ported to Go that are functions on npm:
// those that plugin.withOptions() gives them.
var npmPluginNames = map[string][]string{
	"@tailwindcss/forms":      optionsPlugin,
	"@tailwindcss/typography": optionsPlugin,
	"flowbite/plugin":         optionsPlugin,
	"tailwind-scrollbar":      optionsPlugin,
	"tailwindcss-rtl":         optionsPlugin,
}

// npmPluginObjects are the ported plugins that are what plugin() returns.
var npmPluginObjects = []string{
	"@tailwindcss/aspect-ratio", "@tailwindcss/container-queries", lineClampName, "daisyui", "tailwindcss-animate",
}

// sure stops where Node and Tailwind's loader would give an object other properties, or in
// another order. With a name only that one counts.
func (m *jsModule) sure(at jsread.Stmt, v any, name string) {
	o, ok := v.(*Obj)
	if ok && o.js != nil && o.js.left != nil && (name == "" || slices.Contains(o.js.left, name) && !o.Has(name)) {
		m.unsupported(at, "asking for the properties of an object whose class has fields without a value")
	}
}

// ownNames is Object.getOwnPropertyNames(v).
func (m *jsModule) ownNames(at jsread.Stmt, v any) []string {
	v = m.targetOf(at, v, "ownKeys")
	first, more := m.firstNames(at, v), m.run.props(v)
	if !more.Has("default") && m.hasDefault(at, v) {
		first = append(first, "default")
	}
	if _, isObj := v.(*Obj); isObj || more == nil {
		return first
	}
	names := first
	for _, k := range m.firstNames(at, more) {
		if !slices.Contains(first, k) {
			names = append(names, k)
		}
	}
	return names
}

// firstNames is ownNames without what a config gave a function, a list or a plugin.
func (m *jsModule) firstNames(at jsread.Stmt, v any) (names []string) {
	switch x := unboxed(v).(type) {
	case float64, bool, jsSymbol, jsread.BigInt, *jsMap:
		return nil
	case *Obj:
		m.sure(at, x, "")
		if x.js == nil || x.js.names == nil {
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
		names = m.functionNames(at, x)
	case *jsNative:
		names = x.names
		for _, k := range x.props.keys() {
			if names != nil && !slices.Contains(names, k) {
				names = append(slices.Clip(names), k)
			}
		}
	case *jsHost:
		if t, ok := x.node.(*jsTyped); ok {
			for _, kv := range t.listed(m, at) {
				names = append(names, kv.k)
			}
			return names
		}
		names = x.names
	case *jsPluginWithOptions:
		names = optionsPlugin
	case *jsNamedPlugin:
		names = x.names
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
	v = unboxed(m.targetOf(at, v, "getOwnPropertyDescriptor"))
	if o := m.run.props(v); o != nil {
		if value, ok = o.prop(name); ok {
			return value, o.attrs(name), true
		}
	}
	if name == "default" && m.hasDefault(at, v) {
		return v, hidden | readOnly | permanent, true
	}
	unknown := func() any { return &jsGetter{m: m, at: jsread.At(at.Offset()), no: "." + name} }
	switch x := v.(type) {
	case *Obj, float64, bool, jsSymbol, jsread.BigInt, *jsMap, *jsIter:
		return nil, 0, false
	case *RegExp:
		if name == "lastIndex" {
			return m.property(x, name, at), hidden | permanent, true
		}
		return nil, 0, false
	case string:
		if name == "length" {
			return m.property(x, name, at), hidden | readOnly | permanent, true
		}
		if i, isIndex := isArrayIndex(name); isIndex && i < uint64(m.units(at, x).len()) {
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
		}
		items, _ := listOf(x)
		if name == "length" {
			return float64(len(items)), attrs | hidden | permanent, true
		}
		if i, isIndex := isArrayIndex(name); isIndex && i < uint64(len(items)) && !(isList && l.left[int(i)]) {
			return items[i], attrs, true
		}
		return nil, 0, false
	case *jsArguments:
		switch i, isIndex := isArrayIndex(name); {
		case isIndex && i < uint64(len(x.items)):
			return x.at(int(i)), 0, true
		case name == "length":
			return float64(len(x.items)), hidden, true
		case name == "callee" && x.callee != nil:
			return x.callee, hidden, true
		case name == "callee":
			return &jsGetter{m: m, at: jsread.At(at.Offset()), f: throwTypeError, set: throwTypeError}, hidden | permanent, true
		case name == iteratorName:
			return m.iterator(x), hidden, true
		}
		return nil, 0, false
	case *jsFunc:
		m.notClass(at, x)
		switch {
		case name == "prototype" && x.hasPrototype():
			attrs = hidden | permanent
			if x.more != nil && x.more.fixed {
				attrs |= readOnly
			}
			return x.prototype(), attrs, true
		case name == "length":
			return x.length(), hidden | readOnly, true
		case name == "name":
			return m.functionName(at, x), hidden | readOnly, true
		}
	case *jsNative:
		if x.v8 && x.bound == nil {
			return m.libraryOwn(at, v, name)
		}
		if value, ok = x.props.Get(name); ok || name == tagName {
			return value, 0, ok
		}
		if x.bound != nil && (name == "name" || name == "length") {
			return m.boundTo(at, x.bound, name), hidden | readOnly, true
		}
	case *jsHost:
		if x == globalThis {
			return m.ownGlobal(at, name)
		}
		if x.library {
			return m.libraryOwn(at, v, name)
		}
		if value, ok = x.props.Get(name); ok {
			return value, 0, true
		}
		if x == m.run.env && !isSymbol(name) {
			value, ok = m.environment(at, name)
			return value, 0, ok
		}
		if t, ok := x.node.(*jsTyped); ok {
			if i, isIndex := isArrayIndex(name); isIndex && i < uint64(len(t.items)) {
				return t.items[i], 0, true
			}
			return nil, 0, false
		}
		if x.tag() != "" && (x.name != bufferName || isSymbol(name)) {
			return nil, 0, false
		}
		if css := marked(x); css != nil {
			if value, ok = css.marks[name]; ok || !slices.Contains(cssNames, name) {
				return value, 0, ok
			}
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

// functionName is the name that a function has from the start.
func (m *jsModule) functionName(at jsread.Stmt, f *jsFunc) any {
	name, symbol, isSymbol := strings.Cut(f.fn.Given, symbolStart)
	switch {
	case f.fn.Name != "":
		return f.fn.Name
	case f.fn.Unsure && !f.m.byNode, isSymbol && strings.HasPrefix(symbol, "("):
		return &jsGetter{m: m, at: jsread.At(at.Offset()), no: ".name of this function"}
	case isSymbol:
		return name + "[Symbol." + symbol + "]"
	}
	return name
}

// symbols are the symbols among the names of what v has.
func (m *jsModule) symbols(at jsread.Stmt, v any) []string {
	v = unboxed(m.targetOf(at, v, "ownKeys"))
	switch x := v.(type) {
	case float64, bool, string, jsSymbol, jsread.BigInt, *jsMap, *RegExp:
		return nil
	case *jsArguments:
		return []string{iteratorName}
	case *jsHost:
		if _, known := libraryNames[x.name]; x.tag() != "" || x.library && known && librarySymbols[x.name] == "" {
			return nil
		}
	}
	if !isObject(v) && !isFunction(v) {
		m.unsupported(at, "listing the symbols of "+describeNode(at))
	}
	o := m.run.props(v)
	if o == nil || o.js == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(o.js.hidden.keys()), func(k string) bool { return !isSymbol(k) })
}

// symbolProperty is the property of v with a symbol as its name, if v itself has none.
func (m *jsModule) symbolProperty(v any, name string, at jsread.Stmt) any {
	if name == iteratorName {
		if f := m.iterator(v); f != nil {
			return f
		}
	}
	switch x := unboxed(v).(type) {
	case *Obj:
		if m.endsAt(at, x) == any(generatorPrototype) {
			switch name {
			case iteratorName:
				return m.ownIterator(x)
			case tagName:
				return "Generator"
			}
		}
		return nil
	case *jsList, []any, *jsArguments, string, float64, bool, *jsNamedPlugin, *jsPluginWithOptions:
		return nil
	case jsSymbol, jsread.BigInt, *jsMap, *RegExp:
		value, _, _ := m.libraryOwn(at, prototypes[classOf(x)], name)
		return value
	case *jsHost:
		if x.library {
			value, _, _ := m.libraryOwn(at, v, name)
			return value
		}
		if css := marked(x); css != nil {
			return css.marks[name]
		}
		switch tag := x.tag(); {
		case tag == "":
		case name == tagName:
			return tag
		case prototypes[tag] != nil || typedArrays[tag].size > 0 && name != iteratorName && x.name != bufferName:
			return nil
		}
	case *jsNative:
		switch {
		case name == tagName && x.bound != nil:
			return m.symbolProperty(x.bound.fn, name, at)
		case x.v8 && name != hasInstance || name == tagName:
			return nil // libraryOwn has what they have
		}
	case *jsFunc:
		switch {
		case name == hasInstance:
		case name == tagName && x.fn.Async && x.fn.Yields:
			return "AsyncGeneratorFunction"
		case name == tagName && x.fn.Async:
			return "AsyncFunction"
		case name == tagName && x.fn.Yields:
			return generatorFunction
		default:
			return nil
		}
	}
	m.unsupported(at, "what "+describeNode(at)+" is")
	return nil
}

// iterator is the function that gives the iterator of a value of JavaScript.
func (m *jsModule) iterator(v any) any {
	switch x := unboxed(v).(type) {
	case *jsArguments:
		return m.iteratorOf(v, "Array")
	case *jsIter:
		return m.ownIterator(v)
	case *jsList, []any, string, *jsMap:
		return m.iteratorOf(v, classOf(x))
	}
	if class, ok := isPrototype(v); ok {
		return m.iteratorOf(v, class)
	}
	return nil
}

// ownIterator is the function that iterators have, which gives the iterator itself.
func (m *jsModule) ownIterator(v any) any {
	return m.method(iterators, v, "[Symbol.iterator]", func(c *jsCall) any { return c.this }, isAnyObject)
}

func (m *jsModule) iteratorOf(v any, class string) any {
	name := ""
	switch class {
	case "Array", "Set":
		name = "values"
	case "Map":
		name = "entries"
	case "String":
		return m.method(stringPrototype, v, "[Symbol.iterator]", func(c *jsCall) any { return &jsIter{c.m.values(c.at, c.this).next} }, isText)
	default:
		return nil
	}
	method, fits := prototypeMethod(class, name)
	return m.method(prototypes[class], v, name, method, fits)
}

// inherits reports whether v has a property from its prototype.
func (m *jsModule) inherits(at jsread.Stmt, v any, name string) bool {
	v = unboxed(m.targetOf(at, v, "has", "getPrototypeOf"))
	end := above(v)
	if inheritsMore(v) {
		if _, _, end = m.inherited(at, v, name); end == nil {
			return true
		}
		if f, ok := end.(*jsNative); ok {
			if _, _, ok = m.own(at, f, name); ok {
				return true
			}
			end = functionPrototype
		}
	}
	if end == (jsread.Null{}) {
		return false
	}
	if isSymbol(name) {
		return m.symbolProperty(v, name, at) != nil
	}
	class := classOf(v)
	if c, ok := isPrototype(end); ok {
		class = c
	}
	if h, ok := v.(*jsHost); ok && h.tag() != "" && objectPrototypeMethod(name) == nil {
		if isIndex(name) {
			return false
		}
		m.unsupported(at, "the in operator here")
	}
	if name == "constructor" || name == "__proto__" || name == "length" && class == "Array" || name == "name" && class == "Function" {
		return true
	}
	for _, class := range []string{class, "Object"} {
		switch function, other := libraryHas(class+".prototype", name); {
		case function:
			return true
		case other && class == "Function": // arguments and caller
			return true
		case other:
			m.unsupported(at, "."+name)
		}
	}
	return false
}

// ---- Object.defineProperty ----

// define is Object.defineProperty(v, name, desc).
func (m *jsModule) define(at jsread.Node, v any, name string, desc any) {
	if why := m.canDefine(at, v, name, desc); why != "" {
		m.fail(at, "%q %s", name, why)
	}
}

// canDefine is Reflect.defineProperty(v, name, desc). If that is false, it says why.
func (m *jsModule) canDefine(at jsread.Node, v any, name string, desc any) (why string) {
	d, ok := desc.(*Obj)
	if !ok {
		m.unsupported(at, "defining a property with "+describeNode(at))
	}
	r := m.run
	field := func(name string) (any, bool) {
		p, ok := r.find(d, name)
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
			return "can't be defined again"
		}
	}
	if o, ok := v.(*Obj); ok && o.js != nil && o.js.frozen {
		if !had {
			return "can't be added to a frozen object"
		}
		return ""
	}
	m.assign(at, v, name, value, attrs)
	return ""
}

// defineAll is Object.defineProperties(v, descs).
func (m *jsModule) defineAll(at jsread.Node, v, descs any) {
	if !isAnyObject(v) || isNullish(descs) {
		m.fail(at, "Object.defineProperties() needs an object and its properties")
	}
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
	if f, ok := v.(*jsFunc); ok && name == "prototype" && f.hasPrototype() {
		p := f.parts()
		p.prototype, p.made, p.fixed = value, true, attrs&readOnly != 0
		return
	}
	if _, isObj := v.(*Obj); !isObj && v != any(globalThis) && (isIndex(name) || slices.Contains([]string{"arguments", "caller", "prototype"}, name) || !isFunction(v) && (name == "length" || name == "constructor")) {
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
	case "isConcatSpreadable", "match", "matchAll", "replace", "search", "split", "unscopables":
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
	switch x := unboxed(m.targetOf(at, v, "getPrototypeOf")).(type) {
	case *Obj:
		return above(x)
	case *jsList, []any:
		return arrayPrototype
	case *jsHost:
		switch x {
		case objectPrototype:
			return jsread.Null{}
		case generatorPrototype:
			return iterators
		case m.run.fs, pathModule, urlModule:
			return objectPrototype
		}
		if x.library {
			return objectPrototype
		}
		if p := prototypes[x.tag()]; p != nil {
			return p
		}
	case *jsNative:
		if x.library && slices.Contains(jsErrors[1:], x.name) {
			class, _ := m.global(&jsread.Ident{Name: jsErrors[0]})
			return class
		}
	case *jsFunc:
		if m.notClass(at, x); inheritsMore(x) {
			return above(x)
		}
		if x.fn.Async || x.fn.Yields {
			m.unsupported(at, "the prototype of such a function")
		}
	case string, float64, bool, jsSymbol, jsread.BigInt, *RegExp, *jsMap:
		return prototypes[classOf(x)]
	case *jsArguments:
		return objectPrototype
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
	m.inherit(at, o, m.canInherit(at, behind(proto)))
	return o
}

// objectPrototypeMethod finds what every object has.
func objectPrototypeMethod(name string) func(c *jsCall) any {
	switch name {
	case "hasOwnProperty":
		return func(c *jsCall) any { return c.m.has(c.at, c.this, c.m.propertyKey(c.at, c.arg(0))) }
	case "isPrototypeOf":
		return func(c *jsCall) any { return c.m.isPrototypeOf(c.at, c.this, c.arg(0)) }
	case "propertyIsEnumerable":
		return func(c *jsCall) any {
			_, attrs, ok := c.m.own(c.at, c.this, c.m.propertyKey(c.at, c.arg(0)))
			return ok && attrs&hidden == 0
		}
	case "valueOf":
		return func(c *jsCall) any {
			if isNullish(c.this) {
				c.m.fail(c.at, "valueOf() can't be called for %s", jsToString(c.this))
			}
			if !isAnyObject(c.this) {
				return boxed(c.this)
			}
			return c.this
		}
	case "toString":
		return func(c *jsCall) any { return "[object " + c.m.kind(c.at, c.this) + "]" }
	}
	return nil
}

// kind is what Object.prototype.toString() calls a value.
func (m *jsModule) kind(at jsread.Stmt, v any) string {
	v = unboxed(behind(v))
	if f, ok := v.(*jsFunc); ok {
		m.notClass(at, f)
	}
	var tag any
	if p, ok := v.(*jsProxy); ok {
		tag = m.getFor(at, p, tagName, p)
	} else if tag, ok = m.custom(at, v, tagName); !ok && isFunction(v) {
		tag = m.symbolProperty(v, tagName, at)
	}
	if isText(tag) {
		return tag.(string)
	}
	switch x := v.(type) {
	case nil:
		return "Undefined"
	case jsread.Null:
		return "Null"
	case *Obj:
		switch {
		case x.js != nil && x.js.isError:
			return "Error"
		case m.endsAt(at, x) == any(generatorPrototype):
			return "Generator"
		}
	case *jsArguments:
		return "Arguments"
	case *jsHost:
		if tag := m.tagOf(x); tag != "" {
			return tag
		}
		m.unsupported(at, "the text of "+describeNode(at))
	case *jsProxy:
		if _, isList := listOf(m.targetOf(at, x)); isList {
			return "Array"
		}
	case *jsIter, *jsExports:
		m.unsupported(at, "the text of "+describeNode(at))
	}
	return classOf(v)
}

// ---- functions ----

// functionMethod finds what a function has from Function.prototype.
func functionMethod(name string) func(c *jsCall) any {
	switch name {
	case "apply":
		return func(c *jsCall) any {
			var args []any
			if !isNullish(c.arg(1)) {
				args = c.m.arrayLike(c.at, c.arg(1))
			}
			return c.m.callWith(c.at, c.this, c.arg(0), args)
		}
	case "bind":
		return func(c *jsCall) any {
			b := &jsBound{fn: function(c.this), this: c.arg(0), args: slices.Clip(slices.Clone(c.args[min(1, len(c.args)):])), depth: 1}
			of := b.fn
			if p, ok := of.(*jsProxy); ok {
				of = p.of
			}
			if f, ok := of.(*jsNative); ok && f.bound != nil {
				if b.depth += f.bound.depth; b.depth > maxCallDepth {
					c.m.unsupported(c.at, "a function that is bound so often")
				}
			}
			return &jsNative{name: "bound", names: strictFunction[:2], v8: true, bound: b, m: c.m, at: c.at, call: func(c *jsCall) any {
				return c.m.callWith(c.at, b.fn, b.this, append(b.args, c.args...))
			}}
		}
	case "call":
		return func(c *jsCall) any { return c.m.callWith(c.at, c.this, c.arg(0), c.args[min(1, len(c.args)):]) }
	case "toString":
		return func(c *jsCall) any { return c.m.functionText(c.at, c.this) }
	}
	return nil
}

// jsBound is what fn.bind(this, ...args) keeps.
type jsBound struct {
	fn, this any
	args     []any
	depth    int // 1, and more if fn is such a function too
}

// boundTo is the name or the length of a function that .bind() gave.
func (m *jsModule) boundTo(at jsread.Stmt, b *jsBound, name string) any {
	if o := m.run.props(b.fn); o != nil {
		if _, changed := o.prop(name); changed {
			m.unsupported(at, "."+name) // whether that was before
		}
	}
	switch v := m.property(b.fn, name, at).(type) {
	case float64:
		return max(0, v-float64(len(b.args)))
	case string:
		return "bound " + v
	}
	if name == "name" {
		return "bound "
	}
	return 0.0
}

// run calls the method of a value.
func (f *jsNative) run(c *jsCall) any {
	if a, ok := c.this.(*jsArguments); ok && slices.Contains(changingMethods, f.name) {
		return a.change(c, f.method)
	}
	if f.of == any(arrayPrototype) && !isList(c.this) {
		c.like, c.this = c.this, c.m.likeList(c.at, c.this)
		if isText(c.like) {
			c.like = boxed(c.like)
		}
	}
	result := f.method(c)
	if l, ok := result.(*jsList); ok && result != c.this {
		c.m.grow(c.at, len(l.items), itemSize*len(l.items))
	}
	return result
}

// jsArguments is what the word arguments means in a function. Without strict mode, a
// parameter and its argument are the same: vars has the parameters, as far as there are any.
type jsArguments struct {
	items  []any
	vars   []*jsVar
	callee *jsFunc // nil if a program that asks for the function gets an error
}

// throwTypeError is what stands behind arguments.callee then.
var throwTypeError = &jsNative{name: "", names: strictFunction[:2], v8: true, call: func(c *jsCall) any {
	c.m.fail(c.at, "arguments.callee can't be used in strict mode")
	return nil
}}

// at returns an argument as it is now.
func (a *jsArguments) at(i int) any {
	if i >= len(a.vars) || a.vars[i] == nil {
		return a.items[i]
	}
	return a.vars[i].value
}

func (a *jsArguments) set(i int, v any) {
	a.items[i] = v
	if i < len(a.vars) && a.vars[i] != nil {
		a.vars[i].value = v
	}
}

// changingMethods are those of lists that change the list.
var changingMethods = []string{"copyWithin", "fill", "pop", "push", "reverse", "shift", "sort", "splice", "unshift"}

// change calls a method of lists on the arguments that changes them.
func (a *jsArguments) change(c *jsCall, method func(c *jsCall) any) any {
	c.m.newItems(c.at, float64(len(a.items)))
	l := &jsList{items: slices.Clone(a.list())}
	c.this = l
	result := method(c)
	a.items, a.vars = l.items, a.vars[:min(len(l.items), len(a.vars))]
	for i := range a.vars {
		a.set(i, l.items[i])
	}
	if result == any(l) {
		return a
	}
	return result
}

// list returns all arguments as they are now. The list is only to be read.
func (a *jsArguments) list() []any {
	for i := range a.vars {
		a.items[i] = a.at(i)
	}
	return a.items
}

// arrayLike returns the items of what has the arguments for a function: of a list, of
// arguments, or of an object with a length.
func (m *jsModule) arrayLike(at jsread.Node, v any) []any {
	if a, ok := v.(*jsArguments); ok {
		m.newItems(at, float64(len(a.items)))
		return slices.Clone(a.list())
	}
	if items, ok := listOf(v); ok {
		m.looks(len(items))
		return items
	}
	if _, ok := v.(*Obj); ok {
		return m.likeList(at, v).items
	}
	if isAnyObject(v) {
		m.unsupported(at, "using "+describeNode(at)+" as a list")
	}
	m.fail(at, "the arguments for a function must be a list")
	return nil
}

// jsFrame is one call of a function, or the run of a file.
type jsFrame struct {
	fn     *jsread.Func // nil for a file
	f      *jsFunc      // the function, also nil for a file
	this   any
	unset  bool // there is no this before super()
	args   []any
	target any          // new.target
	list   *jsArguments // arguments, once it was used
	gen    *jsGen       // for the code of a generator
}

// frame finds the call that this and arguments belong to in a scope, and the scope
// of that function. An arrow function has none of its own.
func (s *jsScope) frame() (*jsFrame, *jsScope) {
	for s.call == nil || s.call.fn != nil && s.call.fn.Arrow {
		s = s.parent
	}
	return s.call, s
}

// nearest is the call of the function around the scope, also of an arrow function.
func (s *jsScope) nearest() *jsFrame {
	for s.call == nil {
		s = s.parent
	}
	return s.call
}

// strict reports whether code runs in JavaScript's strict mode. f is a function
// that is made in that scope, or nil.
func (m *jsModule) strict(s *jsScope, f *jsread.Func) bool {
	if m.strictFile || f != nil && f.Strict {
		return true
	}
	for ; s != nil; s = s.parent {
		if s.strict || s.call != nil && s.call.fn != nil && s.call.fn.Strict {
			return true
		}
	}
	return false
}

// this is the value of the word this.
func (m *jsModule) this(s *jsScope, at jsread.Node) any {
	f, own := s.frame()
	if f.unset {
		m.fail(at, "this is not there before super()")
	}
	switch f.this.(type) {
	case nil, jsread.Null:
		if !m.strict(own, nil) {
			return globalThis
		}
	case bool, float64, string, jsSymbol, jsread.BigInt:
		if !m.strict(own, nil) {
			f.this = boxed(f.this) // one object for the whole call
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
	if f.list != nil {
		return f.list
	}
	f.list = &jsArguments{items: slices.Clone(f.args)}
	simple := f.fn.Rest == nil && !f.fn.Defaults && !slices.ContainsFunc(f.fn.Params, func(p *jsread.Pattern) bool { return p.Kind != jsread.NamePattern })
	if simple && !m.strict(own, nil) {
		f.list.callee = f.f
		f.list.vars = make([]*jsVar, min(len(f.args), len(f.fn.Params)))
		for i := range f.list.vars {
			name := f.fn.Params[i].Name
			if !slices.ContainsFunc(f.fn.Params[i+1:], func(p *jsread.Pattern) bool { return p.Name == name }) {
				f.list.vars[i] = own.get(name)
			}
		}
	}
	return f.list
}
