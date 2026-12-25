package tailwind

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
)

// newUtil makes what packages use of Node's util module when they are loaded.
func (r *jsRun) newUtil() *jsHost {
	o := NewObj(
		"deprecate", &jsNative{name: "deprecate", partly: true, call: func(c *jsCall) any {
			f := c.arg(0)
			if !isFunction(f) {
				c.m.unsupported(c.at, "util.deprecate() without a function")
			}
			return &jsNative{name: "deprecated", partly: true, call: func(c *jsCall) any { return c.m.callWith(c.at, f, c.this, c.args) }}
		}},
		"inherits", &jsNative{name: "inherits", partly: true, call: func(c *jsCall) any {
			prototype := func(i int) any { return c.m.property(c.arg(i), "prototype", c.at) }
			if !isFunction(c.arg(0)) || !isFunction(c.arg(1)) || !isAnyObject(prototype(0)) || !isAnyObject(prototype(1)) {
				c.m.unsupported(c.at, "util.inherits() with these arguments")
			}
			c.m.assign(c.at, c.arg(0), "super_", c.arg(1), hidden)
			c.m.setPrototype(c.at, prototype(0), prototype(1))
			return nil
		}},
		"promisify", &jsNative{name: "promisify", partly: true, call: func(c *jsCall) any { return notHere("util.promisify()") }},
	)
	o.Set("types", r.utilTypes())
	for _, name := range strings.Fields("callbackify debuglog format inspect isDeepStrictEqual parseArgs stripVTControlCharacters toUSVString") {
		o.Set(name, notHere("util."+name))
	}
	return &jsHost{name: "util", props: o}
}

// utilTypes is util.types, functions that say of which class a value is.
func (r *jsRun) utilTypes() *jsHost {
	if r.types != nil {
		return r.types
	}
	tagged := func(classes ...string) func(v any) bool {
		return func(v any) bool {
			h, ok := v.(*jsHost)
			return ok && slices.Contains(classes, h.tag())
		}
	}
	isMap := func(class string) func(v any) bool {
		return func(v any) bool {
			x, ok := v.(*jsMap)
			return ok && x.class() == class
		}
	}
	isBoxed := func(classes ...string) func(v any) bool {
		return func(v any) bool {
			if class, ok := isPrototype(v); ok { // three of them are such objects
				return slices.Contains([]string{"Boolean", "Number", "String"}, class) && slices.Contains(classes, class)
			}
			value, ok := inBox(v)
			return ok && slices.Contains(classes, classOf(value))
		}
	}
	isCode := func(is func(f *jsread.Func) bool) func(v any) bool {
		return func(v any) bool {
			f, ok := v.(*jsFunc)
			return ok && is(f.fn)
		}
	}
	views := []string{"DataView"}
	for class := range typedArrays {
		views = append(views, class)
	}
	is := map[string]func(v any) bool{
		"isAnyArrayBuffer":    tagged("ArrayBuffer"),
		"isArgumentsObject":   func(v any) bool { _, ok := v.(*jsArguments); return ok },
		"isArrayBuffer":       tagged("ArrayBuffer"),
		"isArrayBufferView":   tagged(views...),
		"isAsyncFunction":     isCode(func(f *jsread.Func) bool { return f.Async }),
		"isBigIntObject":      isBoxed("BigInt"),
		"isBooleanObject":     isBoxed("Boolean"),
		"isBoxedPrimitive":    isBoxed("BigInt", "Boolean", "Number", "String", "Symbol"),
		"isDataView":          tagged("DataView"),
		"isGeneratorFunction": isCode(func(f *jsread.Func) bool { return f.Yields }),
		"isGeneratorObject":   func(v any) bool { return r.generator(v, "") != nil },
		"isMap":               isMap("Map"),
		"isNativeError": func(v any) bool {
			o, isObj := v.(*Obj)
			h, isHost := v.(*jsHost)
			return isObj && o.js != nil && o.js.isError || isHost && h.name == jsErrorName
		},
		"isNumberObject": isBoxed("Number"),
		"isPromise":      tagged("Promise"),
		"isProxy":        func(v any) bool { _, ok := v.(*jsProxy); return ok },
		"isRegExp":       func(v any) bool { _, ok := v.(*RegExp); return ok },
		"isSet":          isMap("Set"),
		"isStringObject": isBoxed("String"),
		"isSymbolObject": isBoxed("Symbol"),
		"isTypedArray":   tagged(views[1:]...),
		"isWeakMap":      isMap("WeakMap"),
		"isWeakSet":      isMap("WeakSet"),
	}
	for class := range typedArrays {
		is["is"+class] = tagged(class)
	}
	// What this reader has no value of, or an iterator of a kind that it does not know.
	for _, name := range strings.Fields(`isBigInt64Array isBigUint64Array isCryptoKey isDate isExternal isKeyObject isMapIterator
		isModuleNamespaceObject isSetIterator isSharedArrayBuffer`) {
		is[name] = nil
	}
	r.types = &jsHost{name: "util.types", props: NewObj()}
	for name, is := range is {
		r.types.props.Set(name, &jsNative{name: name, partly: true, call: func(c *jsCall) any {
			v := behind(c.arg(0))
			if is != nil {
				return is(v)
			}
			switch v.(type) {
			case *jsIter, *jsExports:
				c.m.unsupported(c.at, "util.types."+name+"() of this value")
			}
			return false
		}})
	}
	return r.types
}

// processBinding is process.binding(), the old way to parts of Node. lodash asks for "util"
// there if it can't have util.types.
func processBinding(c *jsCall) any {
	if c.arg(0) != "util" {
		c.m.unsupported(c.at, "process.binding() of this")
	}
	o := ownObj()
	for _, name := range strings.Fields(`isArrayBuffer isAsyncFunction isDate isExternal isMap isMapIterator isNativeError isPromise
		isRegExp isSet isSetIterator isAnyArrayBuffer isArrayBufferView isDataView isTypedArray isUint8Array`) {
		o.Set(name, c.m.run.utilTypes().props.lookup(name))
	}
	return o
}
