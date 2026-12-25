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
	if v, ok := m.run.made[id.Name]; ok {
		return v, true
	}
	switch id.Name {
	case "require", "__filename", "__dirname":
		if m.isES {
			return nil, false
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
	case "import.meta":
		return m.importMeta(), true
	case "process":
		return m.run.nodeProcess(), true
	case "console":
		return consoleObject, true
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
			f.library = true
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

// setGlobal is global.x = v, which is also what x = v does if no x is declared.
func (m *jsModule) setGlobal(at jsread.Stmt, name string, v any) {
	if _, ok := m.run.made[name]; !ok {
		if _, ok := m.global(&jsread.Ident{At: jsread.At(at.Offset()), Name: name}); ok {
			m.unsupported(at, "changing the global "+name)
		}
		if m.run.made == nil {
			m.run.made = map[string]any{}
		}
	}
	m.run.made[name] = v
}

// globalProperty is a property of globalThis.
func (m *jsModule) globalProperty(name string, at jsread.Stmt) any {
	switch name {
	case "require", "__filename", "__dirname":
		return nil // only a file has them
	}
	v, _ := m.global(&jsread.Ident{At: jsread.At(at.Offset()), Name: name})
	return v
}

// libraryNames are the names of what JavaScript's own functions and objects have in
// every version of Node, besides the length, name and prototype of a function. What
// is not here is undefined.
var libraryNames = map[string]string{
	"Array":    "from isArray of",
	"BigInt":   "asIntN asUintN",
	"Boolean":  "",
	"Buffer":   "alloc allocUnsafe allocUnsafeSlow byteLength compare concat copyBytesFrom from isBuffer isEncoding of poolSize",
	"Date":     "UTC now parse",
	"Error":    "captureStackTrace",
	"Function": "",
	"JSON":     "parse stringify",
	"Map":      "",
	"Math": `E LN10 LN2 LOG10E LOG2E PI SQRT1_2 SQRT2 abs acos acosh asin asinh atan atan2 atanh cbrt ceil clz32 cos cosh exp expm1
		floor fround hypot imul log log10 log1p log2 max min pow random round sign sin sinh sqrt tan tanh trunc`,
	"Number": `EPSILON MAX_SAFE_INTEGER MAX_VALUE MIN_SAFE_INTEGER MIN_VALUE NEGATIVE_INFINITY NaN POSITIVE_INFINITY isFinite
		isInteger isNaN isSafeInteger parseFloat parseInt`,
	"Object": `assign create defineProperties defineProperty entries freeze fromEntries getOwnPropertyDescriptor
		getOwnPropertyDescriptors getOwnPropertyNames getOwnPropertySymbols getPrototypeOf hasOwn is isExtensible isFrozen isSealed
		keys preventExtensions seal setPrototypeOf values`,
	"Promise": "all allSettled any race reject resolve",
	"Reflect": `apply construct defineProperty deleteProperty get getOwnPropertyDescriptor getPrototypeOf has isExtensible ownKeys
		preventExtensions set setPrototypeOf`,
	"Set":    "",
	"String": "fromCharCode fromCodePoint raw",
	"Symbol": `asyncIterator for hasInstance isConcatSpreadable iterator keyFor match matchAll replace search species split
		toPrimitive toStringTag unscopables`,
	"WeakMap":            "",
	"WeakSet":            "",
	"atob":               "",
	"btoa":               "",
	"decodeURI":          "",
	"decodeURIComponent": "",
	"encodeURI":          "",
	"encodeURIComponent": "",
	"escape":             "",
	"isFinite":           "",
	"isNaN":              "",
	"parseFloat":         "",
	"parseInt":           "",
	"unescape":           "",
}

// newerNames are those that only some versions of Node have.
var newerNames = map[string]string{
	"Array":   "fromAsync",
	"Error":   "isError stackTraceLimit", // the second one is a number, and everywhere
	"JSON":    "isRawJSON rawJSON",
	"Map":     "groupBy",
	"Math":    "f16round sumPrecise",
	"Object":  "groupBy",
	"Promise": "try withResolvers",
	"Symbol":  "asyncDispose dispose",
}

// libraryProperty is a property of one of JavaScript's own functions or objects that
// this reader does not have. Packages ask whether a function is there, or keep it in
// a variable, so what needs an engine is only to call it.
func (m *jsModule) libraryProperty(of, name string, at jsread.Stmt) any {
	if slices.Contains(jsErrors, of) {
		of = jsErrors[0] // the others inherit from it
	}
	names, known := libraryNames[of]
	switch {
	case of == "Error" && name == "captureStackTrace":
		return &jsNative{name: name, partly: true, call: func(c *jsCall) any {
			e, ok := c.arg(0).(*Obj)
			if !ok {
				c.m.unsupported(c.at, "Error."+name+"() of this value")
			}
			c.m.changes(c.at, e, "stack")
			c.m.captureStack(c.at, e)
			return nil
		}}
	case of == "Error" && name == prepareStack:
		if set := m.run.prepareStack; set != nil {
			return *set
		}
		return notHere(of + "." + name)
	case !known || name == "prototype" || slices.Contains(strings.Fields(newerNames[of]), name):
		m.unsupported(at, of+"."+name)
	case m.run.unseen > 0 && of+"."+name == "Date.now":
		return &jsNative{name: name, partly: true, call: func(*jsCall) any { return float64(time.Now().UnixMilli()) }}
	case m.run.unseen > 0 && of+"."+name == "Math.random":
		return &jsNative{name: name, partly: true, call: func(*jsCall) any { return rand.Float64() }}
	case slices.Contains(strings.Fields(names), name):
		return notHere(of + "." + name)
	}
	return nil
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
		decodeURIComponent encodeURI escape eval queueMicrotask setImmediate setInterval setTimeout unescape`) {
		types[name] = "function"
	}
	return types
}()

// jsGlobals are the other global names in Node.
var jsGlobals = strings.Fields(`AbortController AbortSignal Blob BroadcastChannel ByteLengthQueuingStrategy CompressionStream
	CountQueuingStrategy Crypto CryptoKey CustomEvent DOMException DecompressionStream Event EventTarget File FinalizationRegistry
	FormData Headers Iterator MessageChannel MessageEvent MessagePort Navigator Performance PerformanceEntry PerformanceObserver
	ReadableStream Request Response SubtleCrypto TransformStream WebSocket WritableStream arguments crypto fetch
	navigator performance structuredClone`)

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
				wd, err := jsmodule.Cwd()
				if err != nil {
					c.m.fail(c.at, "%v", err)
				}
				return wd
			}},
		)}
	}
	return r.process
}

// ---- the global names ----

// libraryGlobal finds a function or object of JavaScript's library.
func libraryGlobal(name string) any {
	of := func(call func(c *jsCall) any, methods jsMethods, props ...any) any {
		return &jsNative{name: name, call: call, methods: methods, props: NewObj(props...), partly: true, library: true}
	}
	switch name {
	case "Array":
		return of(newArray, arrayMethod, "prototype", arrayPrototype)
	case "Boolean":
		return of(func(c *jsCall) any { return truthy(c.arg(0)) }, nil, "prototype", booleanPrototype)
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
		return of(notHere(name).call, nil, "prototype", functionPrototype)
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
			case isObject(v) || isFunction(v):
				return v
			}
			c.m.unsupported(c.at, "Object() of this value")
			return nil
		}, objectMethod, "prototype", objectPrototype)
	case "Reflect":
		return &jsHost{name: name, library: true, methods: reflectMethod}
	case "String":
		return of(func(c *jsCall) any {
			if len(c.args) == 0 {
				return ""
			}
			return c.str(0)
		}, nil, "prototype", stringPrototype)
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
	}
	return nil
}

// reflectMethod finds what Reflect has.
func reflectMethod(name string) func(c *jsCall) any {
	target := func(c *jsCall) any {
		if !isObject(c.arg(0)) && !isFunction(c.arg(0)) {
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
				if !isFunction(f) {
					c.m.fail(c.at, "Reflect.construct() needs a constructor")
				}
				if f, ok := f.(*jsFunc); ok && !f.isConstructor() {
					c.m.fail(c.at, "Reflect.construct() needs a constructor")
				}
			}
			if f, ok := class.(*jsNative); ok && f.library && f.name == "Boolean" && len(args) == 0 {
				return &jsHost{name: booleanObject} // Babel's helpers look whether Reflect.construct() works with that
			}
			return c.m.construct(c.at, class, args, target)
		}
	case "get":
		return func(c *jsCall) any {
			v, key := target(c), c.m.propertyKey(c.at, c.arg(1))
			if len(c.args) < 3 || c.arg(2) == v {
				return c.m.property(v, key, c.at)
			}
			if e, ok := c.m.run.props(v).prop(key); ok {
				return c.m.read(c.at, c.arg(2), e)
			}
			e, _, end := c.m.inherited(c.at, v, key)
			if end == nil {
				return c.m.read(c.at, c.arg(2), e)
			}
			return c.m.property(c.m.create(c.at, end), key, c.at)
		}
	case "getOwnPropertyDescriptor":
		return func(c *jsCall) any { return c.m.descriptor(c.at, target(c), c.m.propertyKey(c.at, c.arg(1))) }
	case "getPrototypeOf":
		return func(c *jsCall) any { return c.m.prototype(c.at, target(c)) }
	case "has":
		return func(c *jsCall) any { return c.m.operate(c.at, "in", c.arg(1), target(c)) }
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
	switch x := v.(type) {
	case nil, jsread.Null, string, float64, bool, jsSymbol, jsread.BigInt:
		return false
	case *jsHost:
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

// booleanObject is the name of what new Boolean() gives.
const booleanObject = "a Boolean object"

func isBoolean(v any) bool {
	h, ok := v.(*jsHost)
	return v == true || v == false || ok && h.name == booleanObject
}

func booleanPrototypeMethod(name string) func(c *jsCall) any {
	if name != "valueOf" {
		return nil
	}
	return func(c *jsCall) any { return c.this == true }
}

// functionPrototypeMethod finds what a function has from Function.prototype.
func functionPrototypeMethod(name string) func(c *jsCall) any {
	switch name {
	case "apply", "bind", "call":
		return func(c *jsCall) any { return functionMethod(c.this, name)(c) }
	case "toString":
		return func(c *jsCall) any { return c.m.str(c.at, c.this) }
	}
	return nil
}

// jsClass finds what new makes something of.
func jsClass(name string) func(c *jsCall) any {
	switch name {
	case "Array":
		return newArray
	case "Error", "EvalError", "RangeError", "ReferenceError", "SyntaxError", "TypeError", "URIError":
		return newError
	case "Map", "Set", "WeakMap", "WeakSet":
		return newMap
	case "Proxy":
		return newProxy
	case "RegExp":
		return newRegExp
	case "URL":
		return newURL
	}
	return nil
}

// jsProxy is new Proxy(f, { get }) for a function f that the config made. esbuild puts
// that into an ES module that has a require() in it.
type jsProxy struct {
	of    *jsFunc
	traps *Obj
}

func newProxy(c *jsCall) any {
	f, _ := c.arg(0).(*jsFunc)
	traps, _ := c.arg(1).(*Obj)
	if f == nil || traps == nil {
		c.m.unsupported(c.at, "new Proxy() of this")
	}
	p := &jsProxy{f, traps}
	p.trap(c.m, c.at)
	return p
}

// trap is the function get, which must be all that there is.
func (p *jsProxy) trap(m *jsModule, at jsread.Stmt) any {
	get := m.run.get(p.traps, "get")
	if !isFunction(get) || p.traps.Len() != 1 || p.traps.js != nil && p.traps.js.proto != nil {
		m.unsupported(at, "new Proxy() with these functions")
	}
	return get
}
