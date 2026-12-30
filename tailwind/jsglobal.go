package tailwind

// What a config file can use without declaring it: JavaScript's own objects and
// functions, and those of Node.

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
)

// global returns the names a config file can use without declaring them.
func (m *jsModule) global(id *jsread.Ident) (any, bool) {
	if v, ok := m.run.made.prop(id.Name); ok {
		return m.read(id, globalThis, v), true
	}
	switch id.Name {
	case "require", "__filename", "__dirname":
		if m.isES {
			return nil, false
		}
		if m.maybeES() && !m.run.loaded {
			if m.run.tries > 0 {
				m.unsupported(id, id.Name+", for which the versions of Node differ,")
			}
			m.failedInNode()
		}
	}
	switch id.Name {
	case "undefined":
		return nil, true
	case "NaN":
		return math.NaN(), true
	case "Infinity":
		return math.Inf(1), true
	case "require":
		return m.requireFunction(), true
	// Paths have forward slashes on Windows too: configs make globs of them.
	case "__filename":
		return filepath.ToSlash(m.path), true
	case "__dirname":
		return filepath.ToSlash(filepath.Dir(m.path)), true
	case "import":
		return &jsNative{name: "import", partly: true, call: m.importLater}, true
	case "import.meta":
		return m.importMeta(), true
	case "process":
		return m.run.nodeProcess(), true
	case "console":
		return consoleObject, true
	case "performance":
		return performanceObject, true
	case "global", "globalThis":
		return globalThis, true
	}
	if v, ok := m.run.globals[id.Name]; ok {
		return v, true
	}
	v := libraryGlobal(id.Name)
	if v == nil {
		switch globalTypes[id.Name] {
		case "function":
			f := notHere(id.Name)
			f.library, f.v8 = true, !slices.Contains(inNode, id.Name)
			v = f
		case "object":
			v = &jsHost{name: id.Name, library: true}
		}
	}
	if v != nil {
		if m.run.globals == nil {
			m.run.globals = map[string]any{}
		}
		m.run.globals[id.Name] = v
		return v, true
	}
	if method := objectPrototypeMethod(id.Name); method != nil { // globalThis has it from Object.prototype
		return m.property(objectPrototype, id.Name, id), true
	}
	if containsStr(jsGlobals, id.Name) || containsStr(objectMethods, id.Name) {
		m.unsupported(id, "JavaScript's "+id.Name)
	}
	return nil, false
}

// maybeES reports whether some versions of Node run this file as an ES module. jiti runs
// it in the others, and gives it require, module, exports, __filename and __dirname, for
// which Node stops. That is so in all of them if Node has stopped before.
func (m *jsModule) maybeES() bool {
	return m.withJiti() && !m.byJiti() && (m.file.Modules || m.run.isESFile(m.path))
}

// ofCommonJS reports whether a name is one of these, and not a variable v of the file.
func (m *jsModule) ofCommonJS(name string, v *jsVar) bool {
	switch name {
	case "require", "__filename", "__dirname":
		_, ok := m.run.made.prop(name)
		return v == nil && !ok
	case "module", "exports":
		return v != nil && (v.value == any(m.module) || v.value == any(m.exports))
	}
	return false
}

// isGlobal reports whether globalThis has a property.
func (m *jsModule) isGlobal(at jsread.Stmt, name string) bool {
	switch name {
	case "require", "__filename", "__dirname", "import", "import.meta":
		_, ok := m.run.made.prop(name)
		return ok
	case "__proto__", "constructor":
		return true
	}
	if isSymbol(name) {
		m.unsupported(at, "the in operator here")
	}
	_, ok := m.global(&jsread.Ident{At: jsread.At(at.Offset()), Name: name})
	return ok
}

// importMeta is import.meta: where the file is.
func (m *jsModule) importMeta() *jsHost {
	return &jsHost{name: "import.meta", props: NewObj(
		"url", jsmodule.FileURL(m.path),
		"filename", filepath.ToSlash(m.path),
		"dirname", filepath.ToSlash(filepath.Dir(m.path)),
		"resolve", &jsNative{name: "resolve", partly: true, call: func(c *jsCall) any {
			name, at := m.required(c)
			return jsmodule.FileURL(m.resolve(name, at, nil, false))
		}},
	)}
}

// importLater is import(name), which gives a promise. The module would run after this file, and
// nothing here waits for it. But without such a module Node ends, although not at once.
func (m *jsModule) importLater(c *jsCall) (result any) {
	defer func() { result = promise(recover()) }()
	name, at := c.str(0), &jsread.Ident{At: jsread.At(c.at.Offset()), Name: "import"}
	if _, ok := m.builtin(name); ok || jsmodule.IsNode(name) {
		return nil
	}
	if _, src, _ := m.findIn(filepath.Dir(m.path), name, at, false); src == nil {
		m.notFound(name, at)
	}
	return nil
}

// ownGlobal is own for a property of globalThis that the config did not make.
func (m *jsModule) ownGlobal(at jsread.Stmt, name string) (value any, attrs jsAttrs, ok bool) {
	if isSymbol(name) || name == "constructor" || name == "__proto__" || objectPrototypeMethod(name) != nil || !m.isGlobal(at, name) {
		return nil, 0, false
	}
	value = m.globalProperty(name, at)
	switch x := value.(type) {
	case nil, float64: // undefined, NaN and Infinity
		return value, hidden | readOnly | permanent, true
	case *jsNative:
		if x.library && x.v8 {
			return value, hidden, true
		}
	case *jsHost:
		if x.library {
			return value, hidden, true
		}
	}
	return &jsGetter{m: m, of: func() any { return value }}, 0, true // Node has made it, in one way or another
}

// globalProperty is a property of globalThis.
func (m *jsModule) globalProperty(name string, at jsread.Stmt) any {
	if !m.isGlobal(at, name) { // only a file has names such as require
		return nil
	}
	v, _ := m.global(&jsread.Ident{At: jsread.At(at.Offset()), Name: name})
	return v
}

// libraryProperty is a property of one of JavaScript's own functions or objects that
// this reader does not have. Packages ask whether a function is there, or keep it in
// a variable, so what needs an engine is only to call it.
func (m *jsModule) libraryProperty(has any, name string, at jsread.Stmt) any {
	of, v8 := "", true
	switch x := has.(type) {
	case *jsHost:
		of = x.name
	case *jsNative:
		if of, v8 = x.name, x.v8; slices.Contains(jsErrors[1:], of) { // they inherit from the first one
			of = jsErrors[0]
			has, _ = m.global(&jsread.Ident{Name: of})
		}
	}
	_, known := libraryNames[of]
	function, other := libraryHas(of, name)
	switch {
	case of == "Error" && name == prepareStack:
		if set := m.run.prepareStack; set != nil {
			return *set
		}
		return notHere(of + "." + name)
	case name == "prototype" && prototypes[of] != nil:
		return prototypes[of]
	case !known || name == "prototype" || other:
		m.unsupported(at, of+"."+name)
	case function:
		f := notHere(of + "." + name)
		if call := libraryCall(of, name); call != nil {
			f.call = call
		}
		f.name, f.of, f.v8 = libraryName(of, name), has, v8
		return f
	}
	return nil
}

// performanceObject is performance, a clock.
var performanceObject = func() *jsHost {
	start := time.Now()
	return &jsHost{name: "performance", props: NewObj("now", &jsNative{name: "now", partly: true, call: func(*jsCall) any {
		return float64(time.Since(start)) / float64(time.Millisecond)
	}})}
}()

// libraryCall finds one of these functions that is here. The time and random numbers are other
// ones in each build, with Tailwind too.
func libraryCall(of, name string) func(c *jsCall) any {
	switch of + "." + name {
	case "Buffer.isBuffer":
		return func(c *jsCall) any {
			if _, ok := c.arg(0).(*jsProxy); ok {
				c.m.unsupported(c.at, "Buffer.isBuffer() of a Proxy")
			}
			h, ok := c.arg(0).(*jsHost)
			return ok && h.name == bufferName
		}
	case "Date.now":
		return func(*jsCall) any { return float64(time.Now().UnixMilli()) }
	case "Error.captureStackTrace":
		return func(c *jsCall) any {
			e, ok := c.arg(0).(*Obj)
			if !ok {
				c.m.unsupported(c.at, "Error."+name+"() of this value")
			}
			c.m.changes(c.at, e, "stack")
			c.m.captureStack(c.at, e)
			return nil
		}
	case "Math.random":
		return func(*jsCall) any { return rand.Float64() }
	case "Promise.resolve":
		return func(c *jsCall) any {
			if isAnyObject(c.arg(0)) {
				c.m.unsupported(c.at, "Promise.resolve() of an object")
			}
			return &jsHost{name: promiseName}
		}
	}
	return nil
}

// libraryName is the name of a function of JavaScript. A few have two.
func libraryName(of, name string) string {
	switch of + "." + name {
	case "Date.prototype.toGMTString":
		return "toUTCString"
	case "Set.prototype.keys":
		return "values"
	case "String.prototype.trimLeft":
		return "trimStart"
	case "String.prototype.trimRight":
		return "trimEnd"
	}
	return name
}

// notHere is a function of JavaScript or Node that needs an engine when it is called.
func notHere(what string) *jsNative {
	return &jsNative{name: what[strings.LastIndex(what, ".")+1:], partly: true, call: func(c *jsCall) any {
		c.m.unsupported(c.at, what+"()")
		return nil
	}}
}

// globalTypes is what typeof says about names that every version of Node has, but
// not this reader.
var globalTypes = func() map[string]string {
	types := map[string]string{"Atomics": "object", "Intl": "object", "JSON": "object", "WebAssembly": "object"}
	for _, name := range strings.Fields(`AggregateError ArrayBuffer BigInt BigInt64Array BigUint64Array Buffer DataView Date Error
		EvalError Float32Array Float64Array Function Int16Array Int32Array Int8Array Map Promise Proxy RangeError ReferenceError
		RegExp Set SharedArrayBuffer SyntaxError TextDecoder TextEncoder TypeError URIError URL URLSearchParams Uint16Array
		Uint32Array Uint8Array Uint8ClampedArray WeakMap WeakRef WeakSet clearImmediate clearInterval clearTimeout decodeURI
		decodeURIComponent encodeURI escape eval queueMicrotask setImmediate setInterval setTimeout structuredClone unescape`) {
		types[name] = "function"
	}
	return types
}()

// inNode are the functions among them that are written in JavaScript.
var inNode = strings.Fields(`Buffer TextDecoder TextEncoder URL URLSearchParams atob btoa clearImmediate clearInterval clearTimeout
	queueMicrotask setImmediate setInterval setTimeout structuredClone`)

// jsGlobals are the other global names in Node.
var jsGlobals = strings.Fields(`AbortController AbortSignal Blob BroadcastChannel ByteLengthQueuingStrategy CompressionStream
	CountQueuingStrategy Crypto CryptoKey CustomEvent DOMException DecompressionStream Event EventTarget File FinalizationRegistry
	FormData Headers Iterator MessageChannel MessageEvent MessagePort Navigator Performance PerformanceEntry PerformanceObserver
	ReadableStream Request Response SubtleCrypto TransformStream WebSocket WritableStream arguments crypto fetch
	navigator`)

// nodeProcess is Node's process. Of the environment it only has NODE_ENV, as it is
// now, and what the config sets itself: what a config reads can end up in the
// stylesheet, for everybody to see, and other variables can hold secrets.
func (r *jsRun) nodeProcess() *jsHost {
	if r.process == nil {
		r.env = &jsHost{name: "process.env", props: NewObj()}
		if mode, ok := os.LookupEnv("NODE_ENV"); ok {
			r.env.props.Set("NODE_ENV", mode)
		}
		r.process = &jsHost{name: "process", props: NewObj(
			"env", r.env,
			"cwd", &jsNative{name: "cwd", call: func(c *jsCall) any {
				wd, err := jsmodule.Cwd()
				if err != nil {
					c.m.fail(c.at, "%v", err)
				}
				return wd
			}},
			"platform", jsmodule.Platform(), "arch", jsmodule.Arch(),
			"binding", &jsNative{name: "binding", partly: true, call: processBinding},
		)}
	}
	return r.process
}

// openVariables are the variables of the environment that say how programs run.
var openVariables = strings.Fields("CI COLORTERM DEBUG FORCE_COLOR JEST_WORKER_ID NODE_DEBUG NODE_DISABLE_COLORS NO_COLOR TERM")

// environment is process.env[name] for a name other than NODE_ENV. A stylesheet is there for
// everyone to read, so a config gets only what can't be a password: that a variable is not
// set, and openVariables.
func (m *jsModule) environment(at jsread.Stmt, name string) (value any, ok bool) {
	if file, ok := m.run.dotenv[name]; ok {
		m.unsupported(at, "process.env."+name+", which has a value in "+file+",")
	}
	jsmodule.AskFor(name)
	v, ok := os.LookupEnv(name)
	if !ok {
		return nil, false
	}
	if !slices.Contains(openVariables, name) {
		m.unsupported(at, "process.env."+name+", which has a value here,")
	}
	return v, true
}

// ---- the global names ----

// libraryGlobal finds a function or object of JavaScript's library.
func libraryGlobal(name string) any {
	of := func(call func(c *jsCall) any, methods jsMethods, props ...any) any {
		return &jsNative{name: name, call: call, methods: methods, props: NewObj(props...), partly: true, library: true, v8: !slices.Contains(inNode, name)}
	}
	switch name {
	case "Array":
		return of(newArray, arrayMethod)
	case "Boolean":
		return of(func(c *jsCall) any { return truthy(c.arg(0)) }, nil)
	case "Buffer":
		return of(notHere(name).call, func(name string) func(c *jsCall) any {
			if name != "from" {
				return nil
			}
			return func(c *jsCall) any {
				text, ok := c.arg(0).(string)
				if encoding, _ := c.arg(1).(string); !ok || c.arg(1) != nil && encoding != "utf8" && encoding != "utf-8" {
					c.m.unsupported(c.at, "Buffer.from() of this value")
				}
				return newBuffer(text)
			}
		})
	case "Error", "EvalError", "RangeError", "ReferenceError", "SyntaxError", "TypeError", "URIError":
		return of(newError, nil)
	case "Function":
		return of(notHere(name).call, nil)
	case "Intl":
		return newIntl()
	case "JSON":
		return &jsHost{name: name, library: true, methods: jsonMethod}
	case "Math":
		return mathObject
	case "Number":
		return of(func(c *jsCall) any {
			if len(c.args) == 0 {
				return 0.0
			}
			return c.m.num(c.at, c.args[0])
		}, numberFunction, "EPSILON", 0x1p-52, "MAX_SAFE_INTEGER", 0x1p53-1, "MAX_VALUE", math.MaxFloat64, "MIN_SAFE_INTEGER", 1-0x1p53,
			"MIN_VALUE", math.SmallestNonzeroFloat64, "NEGATIVE_INFINITY", math.Inf(-1), "NaN", math.NaN(), "POSITIVE_INFINITY", math.Inf(1))
	case "Object":
		return of(func(c *jsCall) any {
			switch v := c.arg(0); {
			case isNullish(v):
				return ownObj()
			case isAnyObject(v):
				return v
			}
			return boxed(c.arg(0))
		}, objectMethod)
	case "Reflect":
		return &jsHost{name: name, library: true, methods: reflectMethod}
	case "String":
		return of(func(c *jsCall) any {
			if len(c.args) == 0 {
				return ""
			}
			return c.str(0)
		}, stringFunction)
	case "RegExp":
		return of(func(c *jsCall) any {
			if re, ok := c.arg(0).(*RegExp); ok && c.arg(1) == nil {
				return re
			}
			return newRegExp(c)
		}, nil)
	case "Symbol":
		f := of(func(c *jsCall) any {
			c.m.run.symbols++
			return jsSymbol(fmt.Sprintf("%s(%d)", symbolStart, c.m.run.symbols))
		}, func(name string) func(c *jsCall) any {
			if name != "for" {
				return nil
			}
			return func(c *jsCall) any { return jsSymbol(symbolStart + "for(" + c.str(0) + ")") }
		}).(*jsNative)
		for _, k := range []string{"asyncIterator", "hasInstance", "isConcatSpreadable", "iterator", "match", "matchAll", "replace",
			"search", "species", "split", "toPrimitive", "toStringTag", "unscopables"} {
			f.props.Set(k, jsSymbol(symbolStart+k))
		}
		return f
	case "atob", "btoa", "decodeURI", "decodeURIComponent", "encodeURI", "encodeURIComponent":
		return of(func(c *jsCall) any { return c.code(name) }, nil)
	case "isFinite":
		return of(func(c *jsCall) any { x := c.m.num(c.at, c.arg(0)); return x-x == 0 }, nil)
	case "isNaN":
		return of(func(c *jsCall) any { x := c.m.num(c.at, c.arg(0)); return x != x }, nil)
	case "parseFloat":
		return of((*jsCall).parseFloat, nil)
	case "parseInt":
		return of((*jsCall).parseInt, nil)
	case "structuredClone":
		return of(func(c *jsCall) any {
			if len(c.args) != 1 {
				c.m.unsupported(c.at, "structuredClone() with these arguments")
			}
			return c.structured(c.args[0], map[any]any{})
		}, nil)
	}
	return nil
}

// structured is a copy of a value with all that is in it, as structuredClone() makes it. seen
// has the copies so far.
func (c *jsCall) structured(v any, seen map[any]any) any {
	if _, ok := v.(jsSymbol); ok || isFunction(v) {
		c.m.fail(c.at, "structuredClone() can't copy a %s", jsTypeof(v))
	}
	if !isAnyObject(v) {
		return v
	}
	key := identity(v)
	if copied, ok := seen[key]; ok && key != nil {
		return copied
	}
	if c.m.run.depth++; c.m.run.depth > maxCallDepth {
		c.m.unsupported(c.at, "structuredClone() of values that are nested so deeply")
	}
	defer func() { c.m.run.depth-- }()
	var out any = ownObj()
	switch x := v.(type) {
	case *Obj:
		if inheritsMore(x) && above(x) != (jsread.Null{}) {
			c.m.unsupported(c.at, "structuredClone() of this value")
		}
	case *jsList, []any:
		l, isOwn := x.(*jsList)
		if isOwn && l.holes {
			c.m.unsupported(c.at, "structuredClone() of a list with items left out")
		}
		items, _ := listOf(x)
		c.m.grow(c.at, len(items), itemSize*len(items))
		list := &jsList{}
		out, seen[key] = list, list
		for _, item := range items {
			list.items = append(list.items, c.structured(item, seen))
		}
		if !isOwn || l.props == nil {
			return out
		}
	default:
		c.m.unsupported(c.at, "structuredClone() of this value")
	}
	seen[key] = out
	c.m.copyEach(c.at, v, func(name string, v any) {
		if _, isObj := out.(*Obj); !isSymbol(name) && (isObj || !isIndex(name)) {
			c.m.assign(c.at, out, name, c.structured(v, seen), 0)
		}
	})
	return out
}

// reflectMethod finds what Reflect has.
func reflectMethod(name string) func(c *jsCall) any {
	target := func(c *jsCall) any {
		if !isAnyObject(c.arg(0)) {
			c.m.fail(c.at, "Reflect.%s() needs an object", name)
		}
		return c.arg(0)
	}
	switch name {
	case "apply":
		return func(c *jsCall) any { return c.m.callWith(c.at, c.arg(0), c.arg(1), c.m.arrayLike(c.at, c.arg(2))) }
	case "construct":
		return func(c *jsCall) any {
			class, args, target := function(c.arg(0)), c.m.arrayLike(c.at, c.arg(1)), function(c.arg(0))
			if len(c.args) > 2 {
				target = function(c.arg(2))
			}
			for _, f := range []any{class, target} {
				if !canConstruct(f) {
					c.m.fail(c.at, "Reflect.construct() needs a constructor")
				}
			}
			if f, ok := class.(*jsNative); ok && f.library && f.name == "Boolean" && len(args) == 0 {
				return boxed(false) // Babel's helpers look whether Reflect.construct() works with that
			}
			return c.m.construct(c.at, class, args, target)
		}
	case "defineProperty":
		return func(c *jsCall) any {
			return c.m.canDefine(c.at, target(c), c.m.propertyKey(c.at, c.arg(1)), c.arg(2)) == ""
		}
	case "deleteProperty":
		return func(c *jsCall) any { return c.m.remove(c.at, target(c), c.m.propertyKey(c.at, c.arg(1))) }
	case "get", "set":
		return func(c *jsCall) any {
			v, key, more := target(c), c.m.propertyKey(c.at, c.arg(1)), 2
			if name == "set" {
				more = 3
			}
			receiver := v
			if len(c.args) > more {
				receiver = c.arg(more)
			}
			if name == "set" {
				return c.m.setFor(c.at, v, key, c.arg(2), receiver)
			}
			return c.m.getFor(c.at, v, key, receiver)
		}
	case "getOwnPropertyDescriptor":
		return func(c *jsCall) any { return c.m.descriptor(c.at, target(c), c.m.propertyKey(c.at, c.arg(1))) }
	case "getPrototypeOf":
		return func(c *jsCall) any { return c.m.prototype(c.at, target(c)) }
	case "has":
		return func(c *jsCall) any { v := target(c); return c.m.isIn(c.at, v, c.m.propertyKey(c.at, c.arg(1))) }
	case "setPrototypeOf":
		return func(c *jsCall) any {
			c.m.setPrototype(c.at, target(c), c.arg(1))
			return true
		}
	case "ownKeys":
		return func(c *jsCall) any {
			out := &jsList{}
			for _, k := range c.m.ownNames(c.at, target(c)) {
				out.items = append(out.items, k)
			}
			for _, k := range c.m.symbols(c.at, c.arg(0)) {
				out.items = append(out.items, jsSymbol(k))
			}
			c.m.grow(c.at, len(out.items), entrySize*len(out.items))
			return out
		}
	}
	return nil
}

// isInstance is v instanceof one of JavaScript's own classes. There is no value of
// most of them here.
func (m *jsModule) isInstance(at jsread.Stmt, v any, class string) bool {
	if p, ok := v.(*jsProxy); ok {
		v = m.targetOf(at, p, "getPrototypeOf")
	}
	switch x := v.(type) {
	case nil, jsread.Null, string, float64, bool, jsSymbol, jsread.BigInt:
		return false
	case *jsHost:
		if value, ok := inBox(x); ok {
			return class == "Object" || class == classOf(value)
		}
		if tag := x.tag(); tag != "" {
			return class == "Object" || class == tag || class == "Buffer" && x.name == bufferName
		}
		if x.name != jsErrorName || slices.Contains(jsErrors[1:], class) {
			m.unsupported(at, "the instanceof operator here")
		}
		return class == "Error" || class == "Object"
	case *jsMap:
		if class == x.class() {
			return true
		}
	case *Obj, *jsFunc:
		if inheritsMore(x) {
			switch {
			case class == "Object":
				return m.inheritsFrom(at, x, objectPrototype)
			case class == "Function":
				return m.inheritsFrom(at, x, functionPrototype)
			case class == "Array":
				return m.inheritsFrom(at, x, arrayPrototype)
			case slices.Contains(jsErrors, class):
				return m.inheritsFrom(at, x, m.errorPrototype(class))
			}
			return false
		}
	}
	switch class {
	case "Array":
		_, ok := listOf(v)
		return ok
	case "Function":
		return isFunction(v)
	case "RegExp":
		_, ok := v.(*RegExp)
		return ok
	}
	return class == "Object"
}

// jsClass finds what new makes something of.
func jsClass(name string) func(c *jsCall) any {
	switch name {
	case "Array":
		return newArray
	case "ArrayBuffer":
		return newArrayBuffer
	case "Boolean":
		return func(c *jsCall) any { return boxed(truthy(c.arg(0))) }
	case "DataView":
		return newDataView
	case "Error", "EvalError", "RangeError", "ReferenceError", "SyntaxError", "TypeError", "URIError":
		return newError
	case "Map", "Set", "WeakMap", "WeakSet":
		return newMap
	case "Number":
		return func(c *jsCall) any {
			if len(c.args) == 0 {
				return boxed(0.0)
			}
			return boxed(c.m.num(c.at, c.arg(0)))
		}
	case "Proxy":
		return newProxy
	case "RegExp":
		return newRegExp
	case "String":
		return func(c *jsCall) any {
			if len(c.args) == 0 {
				return boxed("")
			}
			return boxed(c.str(0))
		}
	case "URL":
		return newURL
	}
	if _, ok := typedArrays[name]; ok {
		return newTyped
	}
	return nil
}
