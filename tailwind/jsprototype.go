package tailwind

// JavaScript's own classes: the names of what they and their prototypes have, and what of
// that is here.

import (
	"slices"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/jsread"
)

// libraryNames are the names of the functions that JavaScript's own functions, objects and
// prototypes have in every version of Node, with the number of their parameters if that is
// not 1.
var libraryNames = map[string]string{
	"Array": "from isArray of:0",
	"Array.prototype": `at concat copyWithin:2 entries:0 every fill filter find findIndex findLast findLastIndex flat:0 flatMap
		forEach includes indexOf join keys:0 lastIndexOf map pop:0 push reduce reduceRight reverse:0 shift:0 slice:2
		some sort splice:2 toLocaleString:0 toString:0 unshift values:0`,
	"ArrayBuffer":           "isView",
	"ArrayBuffer.prototype": "slice:2",
	"atob":                  "",
	"BigInt":                "asIntN:2 asUintN:2",
	"BigInt.prototype":      "toLocaleString:0 toString:0 valueOf:0",
	"Boolean":               "",
	"Boolean.prototype":     "toString:0 valueOf:0",
	"btoa":                  "",
	"Buffer": `alloc:3 allocUnsafe allocUnsafeSlow byteLength:2 compare:2 concat:2 copyBytesFrom:3 from:3 isBuffer
		isEncoding of:0`,
	"DataView": "",
	"DataView.prototype": `getBigInt64 getBigUint64 getFloat32 getFloat64 getInt16 getInt32 getInt8 getUint16 getUint32 getUint8
		setBigInt64:2 setBigUint64:2 setFloat32:2 setFloat64:2 setInt16:2 setInt32:2 setInt8:2 setUint16:2
		setUint32:2 setUint8:2`,
	"Date": "UTC:7 now:0 parse",
	"Date.prototype": `getDate:0 getDay:0 getFullYear:0 getHours:0 getMilliseconds:0 getMinutes:0 getMonth:0 getSeconds:0 getTime:0
		getTimezoneOffset:0 getUTCDate:0 getUTCDay:0 getUTCFullYear:0 getUTCHours:0 getUTCMilliseconds:0
		getUTCMinutes:0 getUTCMonth:0 getUTCSeconds:0 getYear:0 setDate setFullYear:3 setHours:4 setMilliseconds
		setMinutes:3 setMonth:2 setSeconds:2 setTime setUTCDate setUTCFullYear:3 setUTCHours:4 setUTCMilliseconds
		setUTCMinutes:3 setUTCMonth:2 setUTCSeconds:2 setYear toDateString:0 toGMTString:0 toISOString:0 toJSON
		toLocaleDateString:0 toLocaleString:0 toLocaleTimeString:0 toString:0 toTimeString:0 toUTCString:0 valueOf:0`,
	"decodeURI":           "",
	"decodeURIComponent":  "",
	"encodeURI":           "",
	"encodeURIComponent":  "",
	"Error":               "captureStackTrace:2",
	"escape":              "",
	"Function":            "",
	"Function.prototype":  "apply:2 bind call toString:0",
	"Generator.prototype": "next return throw", // which has no name of its own in JavaScript
	"isFinite":            "",
	"isNaN":               "",
	"JSON":                "parse:2 stringify:3",
	"Map":                 "",
	"Map.prototype":       "clear:0 delete entries:0 forEach get has keys:0 set:2 values:0",
	"Math": `abs acos acosh asin asinh atan atan2:2 atanh cbrt ceil clz32 cos cosh exp expm1 floor fround hypot:2 imul:2
		log log10 log1p log2 max:2 min:2 pow:2 random:0 round sign sin sinh sqrt tan tanh trunc`,
	"Number":           "isFinite isInteger isNaN isSafeInteger parseFloat parseInt:2",
	"Number.prototype": "toExponential toFixed toLocaleString:0 toPrecision toString valueOf:0",
	"Object": `assign:2 create:2 defineProperties:2 defineProperty:3 entries freeze fromEntries getOwnPropertyDescriptor:2
		getOwnPropertyDescriptors getOwnPropertyNames getOwnPropertySymbols getPrototypeOf hasOwn:2 is:2
		isExtensible isFrozen isSealed keys preventExtensions seal setPrototypeOf:2 values`,
	"Object.prototype": `__defineGetter__:2 __defineSetter__:2 __lookupGetter__ __lookupSetter__ hasOwnProperty isPrototypeOf
		propertyIsEnumerable toLocaleString:0 toString:0 valueOf:0`,
	"parseFloat":        "",
	"parseInt":          "",
	"Promise":           "all allSettled any race reject resolve",
	"Promise.prototype": "catch finally then:2",
	"Proxy":             "revocable:2",
	"Reflect": `apply:3 construct:2 defineProperty:3 deleteProperty:2 get:2 getOwnPropertyDescriptor:2 getPrototypeOf has:2
		isExtensible ownKeys preventExtensions set:3 setPrototypeOf:2`,
	"RegExp":           "",
	"RegExp.prototype": "compile:2 exec test toString:0",
	"Set":              "",
	"Set.prototype":    "add clear:0 delete entries:0 forEach has keys:0 values:0",
	"String":           "fromCharCode fromCodePoint raw",
	"String.prototype": `anchor at big:0 blink:0 bold:0 charAt charCodeAt codePointAt concat endsWith fixed:0 fontcolor fontsize
		includes indexOf italics:0 lastIndexOf link localeCompare match matchAll normalize:0 padEnd padStart repeat
		replace:2 replaceAll:2 search slice:2 small:0 split:2 startsWith strike:0 sub:0 substr:2 substring:2 sup:0
		toLocaleLowerCase:0 toLocaleUpperCase:0 toLowerCase:0 toString:0 toUpperCase:0 trim:0 trimEnd:0 trimLeft:0
		trimRight:0 trimStart:0 valueOf:0`,
	"Symbol":            "for keyFor",
	"Symbol.prototype":  "toString:0 valueOf:0",
	"structuredClone":   "",
	"unescape":          "",
	"WeakMap":           "",
	"WeakMap.prototype": "delete get has set:2",
	"WeakRef":           "",
	"WeakRef.prototype": "deref:0",
	"WeakSet":           "",
	"WeakSet.prototype": "add delete has",
}

// otherNames are those that only some versions of Node have, and those of what is not a
// function. The other ones are undefined.
var otherNames = map[string]string{
	"Array":                 "fromAsync",
	"Array.prototype":       "toReversed toSorted toSpliced with",
	"ArrayBuffer.prototype": "byteLength detached maxByteLength resizable resize transfer transferToFixedLength",
	"Buffer":                "poolSize",
	"DataView.prototype":    "buffer byteLength byteOffset getFloat16 setFloat16",
	"Error":                 "isError prepareStackTrace stackTraceLimit",
	"Function.prototype":    "arguments caller",
	"Generator.prototype":   "drop every filter find flatMap forEach map reduce some take toArray",
	"JSON":                  "isRawJSON rawJSON",
	"Map":                   "groupBy",
	"Map.prototype":         "size",
	"Math":                  "E LN10 LN2 LOG10E LOG2E PI SQRT1_2 SQRT2 f16round sumPrecise",
	"Number":                "EPSILON MAX_SAFE_INTEGER MAX_VALUE MIN_SAFE_INTEGER MIN_VALUE NEGATIVE_INFINITY NaN POSITIVE_INFINITY",
	"Object":                "groupBy",
	"Promise":               "try withResolvers",
	"RegExp":                "$& $' $+ $1 $2 $3 $4 $5 $6 $7 $8 $9 $_ escape input lastMatch lastParen leftContext rightContext",
	"RegExp.prototype":      "dotAll flags global hasIndices ignoreCase multiline source sticky unicode unicodeSets",
	"Set.prototype":         "difference intersection isDisjointFrom isSubsetOf isSupersetOf size symmetricDifference union",
	"String.prototype":      "isWellFormed toWellFormed",
	"Symbol": `asyncDispose asyncIterator dispose hasInstance isConcatSpreadable iterator match matchAll replace search species split
		toPrimitive toStringTag unscopables`,
	"Symbol.prototype": "description",
}

// librarySymbols are the names without "Symbol." of the symbols for which they have
// something, in every version of Node.
var librarySymbols = map[string]string{
	"Array": "species", "Array.prototype": "iterator unscopables", "ArrayBuffer": "species", "ArrayBuffer.prototype": "toStringTag",
	"BigInt.prototype": "toStringTag", "DataView.prototype": "toStringTag", "Date.prototype": "toPrimitive",
	"Function.prototype": "hasInstance", "Generator.prototype": "toStringTag", "JSON": "toStringTag", "Map": "species", "Map.prototype": "iterator toStringTag",
	"Math": "toStringTag", "Promise": "species", "Promise.prototype": "toStringTag", "Reflect": "toStringTag", "RegExp": "species",
	"RegExp.prototype": "match matchAll replace search split", "Set": "species", "Set.prototype": "iterator toStringTag",
	"String.prototype": "iterator", "Symbol.prototype": "toPrimitive toStringTag", "WeakMap.prototype": "toStringTag",
	"WeakRef.prototype": "toStringTag", "WeakSet.prototype": "toStringTag",
}

// parameters are how many each of JavaScript's own global functions and classes has, for
// those that don't have 1.
var parameters = map[string]int{"Date": 7, "Map": 0, "parseInt": 2, "Proxy": 2, "RegExp": 2, "Set": 0, "Symbol": 0, "WeakMap": 0, "WeakSet": 0}

// librarySets has the names of both, with the numbers of parameters.
var librarySets = sync.OnceValue(func() (sets [2]map[string]map[string]int) {
	for i, lists := range []map[string]string{libraryNames, otherNames} {
		sets[i] = map[string]map[string]int{}
		for of, names := range lists {
			sets[i][of] = map[string]int{}
			for _, name := range strings.Fields(names) {
				name, digit, more := strings.Cut(name, ":")
				n := 1
				if more {
					n = int(digit[0] - '0')
				}
				sets[i][of][name] = n
			}
		}
	}
	return sets
})

// libraryHas tells whether one of JavaScript's own functions, objects or prototypes has a
// function in every version of Node, or something else that is not known here.
func libraryHas(of, name string) (function, other bool) {
	sets := librarySets()
	_, function = sets[0][of][name]
	_, other = sets[1][of][name]
	return function, other
}

// isBare reports whether v is an object that inherits what all objects have, and nothing else.
func isBare(v any) (o *Obj, ok bool) {
	o, ok = v.(*Obj)
	return o, ok && (o.js == nil || o.js.proto == nil && o.js.left == nil)
}

// inAll reports whether all objects can have a property of this name.
func inAll(name string) bool {
	switch name {
	case "__defineGetter__", "__defineSetter__", "__lookupGetter__", "__lookupSetter__", "__proto__", "constructor",
		"hasOwnProperty", "isPrototypeOf", "propertyIsEnumerable", "toLocaleString", "toString", "valueOf",
		"default", "__esModule": // these two only with jiti
		return true
	}
	return isSymbol(name)
}

// length is how many parameters f has if it is one of JavaScript's own functions.
func (f *jsNative) length() (n int, ok bool) {
	of := ""
	switch x := f.of.(type) {
	case *jsHost:
		of = x.name
	case *jsNative:
		of = x.name
	}
	switch {
	case !f.v8 || f.bound != nil:
		return 0, false
	case f.library:
		if n, ok = parameters[f.name]; !ok {
			_, ok = libraryNames[f.name]
			n, ok = 1, ok || slices.Contains(jsErrors, f.name)
		}
		return n, ok
	case f == throwTypeError || of == iterators.name || f.name == protoGetter || strings.HasPrefix(f.name, "[Symbol."):
		return 0, true
	case f.name == protoSetter:
		return 1, true
	}
	n, ok = librarySets()[0][of][f.name]
	return n, ok
}

// isClass reports whether f is one of JavaScript's own classes with a prototype.
func (f *jsNative) isClass() bool { return f.library && f.name[0] <= 'Z' && f.name != "Proxy" }

// needNew are JavaScript's own classes that can't be called as functions.
var needNew = []string{"ArrayBuffer", "DataView", "Map", "Promise", "Proxy", "Set", "WeakMap", "WeakRef", "WeakSet"}

const (
	protoGetter = "get __proto__"
	protoSetter = "set __proto__"
)

// protoProperty is Object.prototype.__proto__.
func (m *jsModule) protoProperty(at jsread.Stmt) *jsGetter {
	get := func(c *jsCall) any { return c.m.prototype(c.at, c.this) }
	set := func(c *jsCall) any {
		proto := c.arg(0)
		if isNullish(c.this) {
			c.m.fail(c.at, "%s has no prototype", jsToString(c.this))
		}
		if isAnyObject(c.this) && (isAnyObject(proto) || proto == jsread.Null{}) {
			c.m.setPrototype(c.at, c.this, proto)
		}
		return nil
	}
	return &jsGetter{m: m, at: jsread.At(at.Offset()), f: m.method(objectPrototype, nil, protoGetter, get, isAny),
		set: m.method(objectPrototype, nil, protoSetter, set, isAny)}
}

// libraryOwn is own for one of JavaScript's own functions, objects and prototypes. None of
// what these have can be listed.
func (m *jsModule) libraryOwn(at jsread.Stmt, v any, name string) (value any, attrs jsAttrs, ok bool) {
	of, constants := "", (*Obj)(nil)
	switch x := v.(type) {
	case *jsHost:
		of, constants = x.name, x.props
	case *jsNative:
		if of, constants = x.name, x.props; name == "length" || name == "name" {
			return m.property(v, name, at), hidden | readOnly, true
		}
		if name == "prototype" {
			p := m.property(v, name, at)
			return p, hidden | readOnly | permanent, p != nil
		}
		if !x.library { // a method has nothing else
			return nil, 0, false
		}
	}
	if _, known := libraryNames[of]; !known {
		m.unsupported(at, "."+name)
	}
	if value, ok = constants.Get(name); ok {
		return value, hidden | readOnly | permanent, true
	}
	class, isProto := isPrototype(v)
	if word, ok := strings.CutPrefix(name, symbolStart); ok {
		switch {
		case !slices.Contains(strings.Fields(librarySymbols[of]), word):
			return nil, 0, false
		case name == iteratorName:
			return m.iteratorOf(v, class), hidden, true
		case name == tagName:
			return strings.TrimSuffix(of, ".prototype"), hidden | readOnly, true
		}
		m.unsupported(at, of+"[Symbol."+word+"]")
	}
	if isProto {
		switch {
		case name == "constructor":
			return m.property(v, name, at), hidden, true
		case name == "__proto__" && v == any(objectPrototype):
			return m.protoProperty(at), hidden | readOnly, true
		case name == "length" && class == "Array":
			return 0.0, hidden | permanent, true
		case name == "length" && class == "String":
			return 0.0, hidden | readOnly | permanent, true
		case (name == "length" || name == "name") && class == "Function":
			return m.property(v, name, at), hidden | readOnly, true
		}
	}
	switch function, other := libraryHas(of, name); {
	case function:
		return m.property(v, name, at), hidden, true
	case other:
		m.unsupported(at, of+"."+name)
	}
	return nil, 0, false
}

// tagOf is what Object.prototype.toString() calls one of JavaScript's or Node's own objects, or
// an object of one of their classes, or "".
func (m *jsModule) tagOf(h *jsHost) string {
	switch h {
	case globalThis:
		return "global"
	case consoleObject:
		return "console"
	case m.run.process:
		return "process"
	}
	class, isProto := isPrototype(h)
	switch {
	case !h.library || class == "Iterator":
		return h.tag()
	case !isProto:
		return h.name
	case class == "Date" || class == "RegExp":
		return "Object"
	}
	return class
}

// prototypes are those of JavaScript's classes. They are only good for what they are compared
// with, for Object.create(), and for their functions.
var prototypes = func() map[string]*jsHost {
	hosts := map[string]*jsHost{}
	for of := range libraryNames {
		if class, ok := strings.CutSuffix(of, ".prototype"); ok {
			hosts[class] = &jsHost{name: of, library: true}
		}
	}
	return hosts
}()

var (
	arrayPrototype    = prototypes["Array"]
	functionPrototype = prototypes["Function"]
	numberPrototype   = prototypes["Number"]
	objectPrototype   = prototypes["Object"]
	regexpPrototype   = prototypes["RegExp"]
	stringPrototype   = prototypes["String"]
)

// isPrototype returns the name of the class if v is one of those.
func isPrototype(v any) (class string, ok bool) {
	h, ok := v.(*jsHost)
	if !ok || !h.library {
		return "", false
	}
	return strings.CutSuffix(h.name, ".prototype")
}

// classOf is the class that made v, if that is not one of the config.
func classOf(v any) string {
	switch x := v.(type) {
	case *jsList, []any:
		return "Array"
	case bool:
		return "Boolean"
	case float64:
		return "Number"
	case string:
		return "String"
	case jsSymbol:
		return "Symbol"
	case jsread.BigInt:
		return "BigInt"
	case *RegExp:
		return "RegExp"
	case *jsMap:
		return x.class()
	}
	if isFunction(v) {
		return "Function"
	}
	return "Object"
}

// prototypeMethod finds a function of one of the prototypes. fits tells what .call() can give
// it.
func prototypeMethod(class, name string) (method func(c *jsCall) any, fits func(v any) bool) {
	switch class {
	case "Array":
		method, fits = listMethod(name), fitsList(name)
	case "Boolean", "Symbol":
		fits = func(v any) bool { return classOf(v) == class }
	case "Function":
		return functionMethod(name), isFunction
	case "Generator":
		return generatorMethod(name), isAny
	case "Map", "Set", "WeakMap", "WeakSet":
		return mapMethod(class, name), func(v any) bool { return classOf(v) == class }
	case "Number":
		method, fits = numberMethod(name), func(v any) bool { return classOf(v) == class }
	case "Object":
		return objectPrototypeMethod(name), isAny
	case "RegExp":
		method, fits = regexpMethod(name), func(v any) bool { return classOf(v) == class }
	case "String":
		method, fits = stringMethod(name), isText
	default:
		return nil, nil
	}
	switch {
	case method != nil:
	case name == "toString":
		method = func(c *jsCall) any { return c.m.plainText(c.at, c.this) }
	case name == "valueOf" && class != "Array" && class != "RegExp":
		method = func(c *jsCall) any { return c.this }
	}
	return method, fits
}

// fromClass is what v has from the prototype of a class, or from that of all objects.
func (m *jsModule) fromClass(v any, class, name string, at jsread.Stmt) any {
	host := prototypes[class]
	if method, fits := prototypeMethod(class, name); method != nil {
		return m.method(host, v, name, method, fits)
	}
	if name == "constructor" {
		known := true
		switch f := v.(type) {
		case *jsFunc:
			known = !f.fn.Async && !f.fn.Yields
		case *jsNative:
			known = f.v8
		case *jsIter:
			known = false
		default:
			known = class != "Generator"
		}
		if known {
			c, _ := m.global(&jsread.Ident{Name: class})
			return c
		}
	}
	switch function, other := libraryHas(host.name, name); {
	case function:
		return m.libraryProperty(host, name, at)
	case other || name == "constructor":
		m.unsupported(at, "."+name)
	case class != "Object":
		return m.fromClass(v, "Object", name, at)
	}
	return nil
}
