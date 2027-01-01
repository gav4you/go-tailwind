package go4windjs

// Values between JavaScript and the core, which has objects as *tailwind.Obj,
// lists as []any, numbers as float64, and functions of its own types.

import (
	"reflect"
	"slices"
	"strings"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/tailwind"
)

func isNullish(v goja.Value) bool { return v == nil || goja.IsUndefined(v) || goja.IsNull(v) }

// isTrue reports whether v counts as true in a condition.
func isTrue(v goja.Value) bool { return v != nil && v.ToBoolean() }

func isFunction(v goja.Value) bool { _, ok := goja.AssertFunction(v); return ok }

// typeOf is typeof v, for a value that is not an object.
func (e *engine) typeOf(v goja.Value) string {
	if _, ok := v.(*goja.Symbol); ok {
		return "symbol"
	}
	return strings.ToLower(v.ToObject(e.vm).ClassName())
}

// toText is what JavaScript makes of v where it needs a text.
func (e *engine) toText(v goja.Value) string {
	if _, ok := v.(*goja.Symbol); ok {
		panic(e.vm.NewTypeError("Cannot convert a Symbol value to a string"))
	}
	return v.String()
}

// flag is a bool for the attributes of a property.
func flag(b bool) goja.Flag {
	if b {
		return goja.FLAG_TRUE
	}
	return goja.FLAG_FALSE
}

// set sets a property that is known to be writable.
func set(o *goja.Object, key string, v any) {
	if err := o.Set(key, v); err != nil {
		panic(err)
	}
}

// hide defines a property that listing the object does not show.
func (e *engine) hide(o *goja.Object, key string, v any) {
	_ = o.DefineDataProperty(key, e.vm.ToValue(v), goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_FALSE)
}

// goBox keeps a Go value in a JavaScript object without conversion.
type goBox struct{ v any }

// setGoValue makes o stand for the Go value v.
func (e *engine) setGoValue(o *goja.Object, v any) {
	_ = o.DefineDataPropertySymbol(e.goValue, e.vm.ToValue(&goBox{v}), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_FALSE)
}

// goValueOf returns the Go value that v stands for, or nil.
func (e *engine) goValueOf(v goja.Value) any {
	o, ok := v.(*goja.Object)
	if !ok {
		return nil
	}
	if box, ok := o.GetSymbol(e.goValue).(*goja.Object); ok {
		if b, ok := box.Export().(*goBox); ok {
			return b.v
		}
	}
	return nil
}

// function makes a function that JavaScript can call. An error that f raises is
// an exception there.
func (e *engine) function(name string, f func(c goja.FunctionCall) goja.Value) *goja.Object {
	o := e.vm.ToValue(func(c goja.FunctionCall) goja.Value {
		defer e.rethrow()
		return f(c)
	}).(*goja.Object)
	_ = o.DefineDataProperty("name", e.vm.ToValue(name), goja.FLAG_FALSE, goja.FLAG_TRUE, goja.FLAG_FALSE)
	return o
}

// ---- to Go ----

// circular marks the exception for a value that contains itself.
type circular struct{}

// maxDepth is how many objects and lists can be in each other in a value.
const maxDepth = 1000

// converter makes Go values of JavaScript's.
type converter struct {
	e *engine
	// api is for the arguments and results of the plugin API, and everything
	// in Tailwind 4: functions become JSFunc, and null is Null. In a config
	// functions become ConfigFunc, and null is nil.
	api    bool
	styles bool           // for addBase() and similar functions
	around []*goja.Object // the objects around the value, to find circles
}

// toGo converts a value of a config.
func (e *engine) toGo(v goja.Value) any { return (&converter{e: e, api: e.v4}).convert(v) }

// argument converts a value for the plugin API.
func (e *engine) argument(v goja.Value) any {
	return (&converter{e: e, api: true}).convert(v)
}

func (c *converter) convert(v goja.Value) any {
	if isNullish(v) {
		if c.api && v != nil && goja.IsNull(v) {
			return tailwind.Null{}
		}
		return nil
	}
	o, ok := v.(*goja.Object)
	if p := c.e.proxied[o]; p != nil {
		o = p
	}
	if !ok {
		switch {
		case goja.IsString(v):
			return v.String()
		case goja.IsNumber(v):
			return v.ToFloat()
		case v.ExportType() == reflect.TypeFor[bool]():
			return v.ToBoolean()
		}
		c.e.throw("a config can't have a value of the type %s", c.e.typeOf(v))
	}
	switch x := c.e.goValueOf(o).(type) {
	case tailwind.ConfigFunc, tailwind.ColorFunc, tailwind.JSFunc:
		if _, isAPI := x.(tailwind.JSFunc); isAPI == c.api {
			return x
		}
	}
	if n := c.e.cssNode(o); n != nil && !c.e.v4 {
		return n
	}
	if isFunction(o) {
		if c.api {
			return c.e.jsFunc(o)
		}
		return c.e.configFunc(o)
	}
	if slices.Contains(c.around, o) {
		itself := c.e.newError("a value contains itself")
		c.e.setGoValue(itself, circular{})
		panic(itself)
	}
	if len(c.around) == maxDepth {
		c.e.throw("a value has more than %d objects and lists in each other", maxDepth)
	}
	c.around = append(c.around, o)
	defer func() { c.around = c.around[:len(c.around)-1] }()
	switch o.ClassName() {
	case "Array":
		n := o.Get("length").ToInteger()
		list := make([]any, n, max(1, n)) // an empty one with a place in memory, see listKey
		for i := range list {
			list[i] = c.convert(o.GetIdx(int64(i)))
		}
		c.e.madeOf(c.e.listKey(list), o)
		return list
	case "RegExp":
		return &tailwind.RegExp{Source: o.Get("source").String(), Flags: o.Get("flags").String()}
	case "String":
		return o.String()
	case "Number":
		return o.ToFloat()
	case "Boolean":
		return o.ToBoolean()
	}
	out := tailwind.NewObj()
	for _, k := range o.Keys() {
		v := o.Get(k)
		if f, ok := v.(*goja.Object); ok && c.styles && isFunction(f) {
			v = f.ToString()
		}
		out.Set(k, c.convert(v))
	}
	c.e.madeOf(out, o)
	return out
}

// madeOf notes that the object or list of Go with this key is o in the config.
func (e *engine) madeOf(key any, o *goja.Object) {
	if e.resolving && key != nil {
		e.given[key] = o
	}
}

// resolved is what resolveConfig() returns. The objects and lists in it that need no change are
// still those of the config o.
func (e *engine) resolved(o *goja.Object) goja.Value {
	given, giving, resolving := e.given, e.giving, e.resolving
	e.given, e.giving, e.resolving = map[any]*goja.Object{}, true, true
	defer func() { e.given, e.giving, e.resolving = given, giving, resolving }()
	cfg, err := tailwind.ResolveConfig(e.config(o))
	if err != nil {
		panic(err)
	}
	return e.toJS(cfg.JS())
}

// configFunc is a function in a config: a section of the theme, a colour or a
// preset.
func (e *engine) configFunc(o *goja.Object) tailwind.ConfigFunc {
	f, _ := goja.AssertFunction(o)
	return func(a *tailwind.FuncArgs) (out any) {
		if e.answers(o) {
			return o
		}
		e.run(func() {
			call := func() any { return e.call(f, e.sectionArgs(a)...) }
			if a.Theme == nil {
				out = e.toGo(call().(goja.Value))
			} else {
				out = e.section(call)
			}
		})
		return out
	}
}

// jsFunc is a function given to the plugin API.
func (e *engine) jsFunc(o *goja.Object) tailwind.JSFunc {
	f, _ := goja.AssertFunction(o)
	return func(args ...any) (out any) {
		if e.answers(o) {
			return o
		}
		e.run(func() {
			js := make([]goja.Value, len(args))
			for i, a := range args {
				if f, ok := a.(tailwind.JSFunc); ok { // from the values of a utility
					if own := e.origin(func() { f() }); own != nil {
						js[i] = own
						continue
					}
				}
				js[i] = e.toJS(a)
			}
			if len(args) > 0 {
				if a, ok := args[0].(*tailwind.FuncArgs); ok && a.Theme != nil {
					out = e.section(func() any { return e.call(f, js...) })
					return
				}
			}
			open := len(e.containers)
			v := e.call(f, js...)
			e.closeContainers(open)
			if o, ok := v.(*goja.Object); !ok || !e.isForeign(o) { // a variant may return its container
				out = e.argument(v)
			}
		})
		return out
	}
}

// section is what call returns, which calls a function that makes a section of the theme.
func (e *engine) section(call func() any) any {
	if e.resolving {
		return e.toGo(call().(goja.Value))
	}
	out, ok := e.twins.Section(call)
	if !ok {
		e.throw("a value contains itself")
	}
	return out
}

func (e *engine) call(f goja.Callable, args ...goja.Value) goja.Value {
	return e.callAs(goja.Undefined(), f, args)
}

func (e *engine) callAs(this goja.Value, f goja.Callable, args []goja.Value) goja.Value {
	v, err := f(this, args...)
	if err != nil {
		panic(err)
	}
	return v
}

// themeCall is a call from JavaScript of a function that is in Go, which call does. That can
// be one of a theme that JavaScript made: a plugin has it from theme(), and can call it with
// anything, but in Go it knows only what Tailwind calls it with. So e.asking makes such a
// function answer with itself, to be called as it is.
func (e *engine) themeCall(c goja.FunctionCall, call func() any) any {
	v := e.ask(call)
	switch own, ok := v.(*goja.Object); {
	case e.answer == nil:
		return v
	case ok && own == e.answer:
		f, _ := goja.AssertFunction(own)
		return e.callAs(c.This, f, c.Arguments)
	}
	return call() // one in Go that calls one from JavaScript
}

// ask calls a function in Go to find out if it is one from JavaScript, which is e.answer then.
func (e *engine) ask(call func() any) any {
	e.asking, e.answer = true, nil
	defer func() { e.asking = false }()
	return call()
}

// answers reports whether the function o has to return itself, see themeCall.
func (e *engine) answers(o *goja.Object) bool {
	if !e.asking {
		return false
	}
	e.asking, e.answer = false, o
	return true
}

// ---- to JavaScript ----

func (e *engine) toJS(v any) goja.Value {
	switch x := v.(type) {
	case nil:
		return goja.Undefined()
	case goja.Value:
		return x
	case tailwind.Null:
		return goja.Null()
	case string, bool, float64, int:
		return e.vm.ToValue(x)
	case []any:
		key := e.listKey(x)
		if o := e.given[key]; o != nil {
			return o
		}
		items := make([]any, len(x))
		for i, v := range x {
			items[i] = e.toJS(v)
		}
		o := e.vm.NewArray(items...)
		if key != nil {
			e.given[key] = o
		}
		return o
	case []string:
		items := make([]any, len(x))
		for i, v := range x {
			items[i] = v
		}
		return e.vm.NewArray(items...)
	case *tailwind.Obj:
		if x == nil {
			return goja.Undefined()
		}
		if o := e.given[x]; e.giving && o != nil {
			return o
		}
		o := e.vm.NewObject()
		if e.giving {
			e.given[x] = o
		}
		for k, v := range x.All() {
			if f, ok := v.(tailwind.JSLazy); ok {
				e.lazy(o, k, func() goja.Value { return e.toJS(f()) })
				continue
			}
			js := goja.Value(nil)
			if f, ok := v.(tailwind.JSFunc); ok {
				js = e.named(k, f)
			} else {
				js = e.toJS(v)
			}
			_ = o.DefineDataProperty(k, js, goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_TRUE)
		}
		return o
	case *tailwind.Node:
		return e.container(x)
	case *tailwind.VariantCtx:
		return e.variantAPI(x)
	case *tailwind.PluginDef:
		return e.entry(x)
	case func(string) []string: // of content.extract
		e.ask(func() any { return x("") })
		if e.answer != nil {
			return e.answer
		}
	case func(string) string: // of content.transform
		e.ask(func() any { return x("") })
		if e.answer != nil {
			return e.answer
		}
	case *tailwind.FuncArgs:
		return e.themeArgument(x)
	case tailwind.JSFunc:
		return e.named("", x)
	case tailwind.ConfigFunc:
		if own := e.origin(func() { x(&tailwind.FuncArgs{Theme: noTheme}) }); own != nil {
			return own
		}
		return e.goFunction(x, func(c goja.FunctionCall) any {
			return e.themeCall(c, func() any { return x(e.funcArgs(c.Arguments)) })
		})
	case tailwind.ColorFunc:
		v := e.ask(func() any { v, _ := x(tailwind.ColorOptions{}); return v })
		if own, ok := v.(*goja.Object); ok && own == e.answer {
			return own
		}
		return e.goFunction(x, func(c goja.FunctionCall) any {
			return e.themeCall(c, func() any {
				v, err := x(e.funcArgs(c.Arguments).ColorOptions)
				if err != nil {
					panic(err)
				}
				return v
			})
		})
	case *tailwind.RegExp:
		o, err := e.vm.New(e.vm.Get("RegExp"), e.vm.ToValue(x.Source), e.vm.ToValue(x.Flags))
		if err != nil {
			panic(err)
		}
		return o
	case tailwind.SafelistPattern:
		o := tailwind.NewObj("pattern", &tailwind.RegExp{Source: x.Pattern, Flags: x.Flags})
		if x.Variants != nil {
			o.Set("variants", x.Variants)
		}
		return e.toJS(o)
	}
	return goja.Undefined() // a plugin in Go
}

// named is the function f of the core for JavaScript, with the name that it has in its object.
func (e *engine) named(name string, f tailwind.JSFunc) goja.Value {
	if e.giving4 {
		if own := e.origin(func() { f() }); own != nil {
			return own
		}
	}
	o := e.goFunction(f, func(c goja.FunctionCall) any {
		list := make([]any, len(c.Arguments))
		for i, a := range c.Arguments {
			styles := i == 0 && (name == "addBase" || name == "addComponents" || name == "addUtilities")
			if v, ok := e.twins.Argument(name, i, a); ok {
				list[i] = v
				continue
			}
			list[i] = (&converter{e: e, api: true, styles: styles}).convert(a)
		}
		return f(list...)
	})
	if e.giving4 && name == "__BARE_VALUE__" {
		if text := tailwind.BareValueText(f); text != "" {
			print := e.function("toString", func(goja.FunctionCall) goja.Value { return e.vm.ToValue(text) })
			_ = o.DefineDataProperty("toString", print, goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_FALSE)
		}
	}
	return o
}

// origin is the function of JavaScript behind one of a config that call calls. A plugin gets
// that same function, which can use this, and whose text it can read.
func (e *engine) origin(call func()) (own *goja.Object) {
	e.asking, e.answer = true, nil
	defer func() {
		e.asking = false
		_ = recover() // it is one of Tailwind that wants an argument
	}()
	call()
	return e.answer
}

// noTheme is the theme of a function that origin calls. A call of nil would be a panic too, but
// Windows puts that on the stack of the goroutine first, and Go ends the program when there is
// no room for it.
func noTheme(string, any) any { panic("go4windjs: this function gets no theme") }

// goFunction is the function v of the core for JavaScript.
func (e *engine) goFunction(v any, call func(c goja.FunctionCall) any) *goja.Object {
	o := e.function("", func(c goja.FunctionCall) goja.Value { return e.toJS(call(c)) })
	e.setGoValue(o, v)
	return o
}

// withDefault is f for JavaScript, which is theme() or config() of the plugin API.
func (e *engine) withDefault(api *tailwind.PluginAPI, name string, f tailwind.JSFunc) goja.Value {
	o := e.function("", func(c goja.FunctionCall) goja.Value {
		path, def := e.argument(c.Argument(0)), c.Argument(1)
		o, isObject := def.(*goja.Object)
		if !isObject && !goja.IsNull(def) {
			return e.toJS(e.twins.Given(api, name, path, func() any { return f(path, e.argument(def)) }))
		}
		var like any
		switch {
		case isObject && isFunction(o):
			like = tailwind.JSFunc(nil)
		case isObject && o.ClassName() == "Array":
			like = []any(nil)
		}
		own := false
		v := e.twins.Given(api, name, path, func() (v any) {
			v, own = tailwind.WithDefault(f, path, like, func() any { return e.argument(def) })
			return v
		})
		if own {
			return def
		}
		return e.toJS(v)
	})
	e.setGoValue(o, f)
	return o
}

// give is toJS for a value of the config. With Tailwind 3 a plugin gets the same object each
// time, as in Node. Those of Tailwind 4 are new ones there too, but the functions in them are
// the same.
func (e *engine) give(v any) goja.Value {
	defer func(giving, giving4 bool) { e.giving, e.giving4 = giving, giving4 }(e.giving, e.giving4)
	e.giving, e.giving4 = !e.v4, e.v4
	return e.toJS(v)
}

// listKey is the key in given for a list, or nil if it is not kept.
func (e *engine) listKey(l []any) any {
	if !e.giving || cap(l) == 0 { // an empty one with no place can't be told from others
		return nil
	}
	return struct {
		first *any
		n     int
	}{&l[:1][0], len(l)}
}

// ---- arguments of functions in a config ----

// sectionArgs is what Tailwind calls a function in a config with: a section
// of the theme gets theme() and helpers, a colour its opacity.
func (e *engine) sectionArgs(a *tailwind.FuncArgs) []goja.Value {
	if a.Theme == nil {
		o := e.vm.NewObject()
		if a.OpacityVariable != "" {
			set(o, "opacityVariable", a.OpacityVariable)
		}
		if a.OpacityValue != nil {
			set(o, "opacityValue", e.toJS(a.OpacityValue))
		}
		return []goja.Value{o}
	}
	theme := e.themeFunction("resolvePath", a)
	utils := e.vm.NewObject()
	colors := e.builtin(nil, "tailwindcss/colors").exports
	negative := e.function("negative", func(c goja.FunctionCall) goja.Value {
		return e.toJS(tailwind.Negative(e.toGo(c.Argument(0))))
	})
	breakpoints := e.function("breakpoints", func(c goja.FunctionCall) goja.Value {
		return e.toJS(tailwind.Breakpoints(e.toGo(c.Argument(0))))
	})
	for _, o := range []*goja.Object{utils, theme} {
		set(o, "colors", colors)
		set(o, "negative", negative)
		set(o, "breakpoints", breakpoints)
	}
	set(theme, "theme", theme)
	return []goja.Value{theme, utils}
}

// themeFunction is theme() for a function in a config. It gives the default value back as it is.
func (e *engine) themeFunction(name string, a *tailwind.FuncArgs) *goja.Object {
	theme := tailwind.JSFunc(func(args ...any) any { return a.Theme(args[0].(string), args[1]) })
	return e.function(name, func(c goja.FunctionCall) goja.Value {
		path := c.Argument(0).String()
		if list, ok := c.Argument(0).(*goja.Object); ok && list.ClassName() == "Array" && !e.v4 {
			path = "" // ["spacing", "1.5"] is [spacing][1.5]
			for _, i := range list.Keys() {
				path += "[" + list.Get(i).String() + "]"
			}
		}
		v, own := tailwind.WithDefault(theme, path, nil, nil)
		if own {
			return c.Argument(1)
		}
		return e.toJS(v)
	})
}

// funcArgs is the reverse: the arguments with which JavaScript calls a function
// that is one of the default theme's, or a colour.
func (e *engine) funcArgs(args []goja.Value) *tailwind.FuncArgs {
	a := &tailwind.FuncArgs{}
	if len(args) == 0 {
		return a
	}
	o, ok := args[0].(*goja.Object)
	if !ok {
		return a
	}
	if v := o.Get("opacityValue"); !isNullish(v) {
		a.OpacityValue = e.toGo(v)
	}
	if v := o.Get("opacityVariable"); !isNullish(v) {
		a.OpacityVariable = v.String()
	}
	theme, ok := goja.AssertFunction(o.Get("theme"))
	if !ok {
		theme, ok = goja.AssertFunction(o)
	}
	if ok {
		a.Theme = func(path string, def any) any {
			return e.toGo(e.call(theme, e.vm.ToValue(path), e.toJS(def)))
		}
	}
	return a
}
