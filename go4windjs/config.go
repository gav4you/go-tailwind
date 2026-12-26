package go4windjs

// The config itself, its plugins, and the plugin API.

import (
	"sync"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/tailwind"
)

// config converts a config object, whose plugins, presets and content hold
// other things than values.
func (e *engine) config(o *goja.Object) *tailwind.Obj {
	defer e.deeper("a preset or a plugin")()
	out := tailwind.NewObj()
	for _, k := range o.Keys() {
		v := o.Get(k)
		switch k {
		case "plugins":
			out.Set(k, e.list(v, e.plugin))
		case "presets":
			out.Set(k, e.list(v, e.preset))
		case "content", "purge":
			out.Set(k, e.content(v))
		default:
			if g, ok := e.value(k, v); ok {
				out.Set(k, g)
			}
		}
	}
	e.madeOf(out, o)
	return out
}

// deeper counts how deep the settings that are converted are in each other. what
// can't include itself. It returns the function to call at the end of it.
func (e *engine) deeper(what string) func() {
	if e.depth == 100 {
		e.throw("%s includes itself", what)
	}
	e.depth++
	return func() { e.depth-- }
}

// value converts one setting. ok is false for one that contains itself and that
// Tailwind does not read, as the config does that a file exports by its name and
// as its default.
func (e *engine) value(key string, v goja.Value) (g any, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			o, _ := r.(goja.Value)
			if _, isCircular := e.goValueOf(o).(circular); !isCircular {
				panic(r)
			}
			if key == "theme" {
				e.throw("the theme contains itself")
			}
			g, ok = nil, false
		}
	}()
	if !e.resolving {
		switch key {
		case "darkMode": // a function in it is one for addVariant()
			g, ok = e.twins.ConvertAPI(v)
		case "theme", "safelist", "blocklist":
			g, ok = e.twins.Convert(v)
		default:
			return e.toGo(v), true
		}
		if !ok && key == "theme" {
			e.throw("the theme contains itself")
		}
		return g, ok
	}
	if key == "darkMode" {
		return e.argument(v), true
	}
	return e.toGo(v), true
}

// list converts the items of a list; anything else is left for ResolveConfig to
// refuse.
func (e *engine) list(v goja.Value, convert func(goja.Value) any) any {
	o, ok := v.(*goja.Object)
	if !ok || o.ClassName() != "Array" {
		return e.toGo(v)
	}
	list := make([]any, o.Get("length").ToInteger())
	for i := range list {
		list[i] = convert(o.GetIdx(int64(i)))
	}
	e.madeOf(e.listKey(list), o)
	return list
}

func (e *engine) preset(v goja.Value) any {
	o, ok := v.(*goja.Object)
	if !ok {
		return e.toGo(v)
	}
	if f, ok := goja.AssertFunction(o); ok && !e.v4 { // Tailwind 4 reads its properties
		return tailwind.ConfigFunc(func(*tailwind.FuncArgs) (out any) {
			e.run(func() {
				if o, ok := e.call(f).(*goja.Object); ok {
					out = e.config(o)
				}
			})
			return out
		})
	}
	return e.config(o)
}

// content converts the content setting, or its options. Extractors and
// transform are functions of text.
func (e *engine) content(v goja.Value) any {
	o, ok := v.(*goja.Object)
	if !ok || o.ClassName() == "Array" {
		return e.contentValue(v)
	}
	defer e.deeper("the content setting")()
	out := tailwind.NewObj()
	for _, k := range o.Keys() {
		v := o.Get(k)
		switch k {
		case "extract", "extractors", "defaultExtractor":
			out.Set(k, e.contentFuncs(v, e.extractor))
		case "transform":
			out.Set(k, e.contentFuncs(v, e.transformer))
		case "options":
			out.Set(k, e.content(v))
		default:
			out.Set(k, e.contentValue(v))
		}
	}
	return out
}

// contentValue is a list of files, for example. A plugin that changes it is an error.
func (e *engine) contentValue(v goja.Value) any {
	if e.resolving {
		return e.toGo(v)
	}
	out, ok := e.twins.Convert(v)
	if !ok {
		e.throw("a value contains itself")
	}
	return out
}

// contentFuncs converts a function of text, an object of them by file
// extension, or a list of { extractor, extensions }.
func (e *engine) contentFuncs(v goja.Value, convert func(o *goja.Object) any) any {
	one := func(v goja.Value) any {
		if isFunction(v) {
			return convert(v.(*goja.Object))
		}
		return e.toGo(v)
	}
	o, ok := v.(*goja.Object)
	if !ok || isFunction(o) {
		return one(v)
	}
	if o.ClassName() == "Array" {
		return e.list(v, func(v goja.Value) any {
			o, ok := v.(*goja.Object)
			if !ok {
				return e.toGo(v)
			}
			return tailwind.NewObj("extensions", e.toGo(o.Get("extensions")), "extractor", one(o.Get("extractor")))
		})
	}
	out := tailwind.NewObj()
	for _, ext := range o.Keys() {
		out.Set(ext, one(o.Get(ext)))
	}
	return out
}

// isIterator reports whether o is a generator, for example. From Node 22 on Tailwind takes them
// for lists, because they have filter() there.
func isIterator(o *goja.Object) bool {
	_, ok := goja.AssertFunction(o.Get("next"))
	return ok
}

func (e *engine) extractor(o *goja.Object) any {
	f, _ := goja.AssertFunction(o)
	return func(content string) (found []string) {
		if e.answers(o) {
			return nil
		}
		e.run(func() {
			v := e.call(f, e.vm.ToValue(content))
			if o, ok := v.(*goja.Object); !ok || o.ClassName() != "Array" && !isIterator(o) {
				e.throw("a content extractor returned %s, not a list of class names", v)
			}
			e.vm.ForOf(v, func(v goja.Value) bool {
				found = append(found, e.textFor(v, "a content extractor"))
				return true
			})
		})
		return found
	}
}

func (e *engine) transformer(o *goja.Object) any {
	f, _ := goja.AssertFunction(o)
	return func(content string) (out string) {
		if e.answers(o) {
			return ""
		}
		e.run(func() { out = e.textFor(e.call(f, e.vm.ToValue(content)), "a function of content.transform") })
		return out
	}
}

// textFor is a text that a function for the content returned.
func (e *engine) textFor(v goja.Value, from string) string {
	if !goja.IsString(v) {
		e.throw("%s returned %s where Tailwind needs a text", from, v)
	}
	return v.String()
}

// ---- plugins ----

// plugin converts an entry of plugins: a function, what plugin() returns, or
// what plugin.withOptions() returns, called or not. Tailwind passes over
// anything else, the name of a package too, but undefined and null are errors.
func (e *engine) plugin(v goja.Value) any {
	if e.v4 {
		v = exported(v, isPlugin)
	}
	p := e.toPlugin(v)
	if d, ok := p.(*tailwind.PluginDef); ok {
		e.entries[d] = v
	}
	return p
}

// entry is a plugin in the list that a plugin gets with config('plugins').
func (e *engine) entry(d *tailwind.PluginDef) goja.Value {
	v := e.entries[d]
	if v == nil {
		v = e.pluginObject("a plugin in Go", d, nil)
		e.entries[d] = v
	}
	if !e.v4 {
		return v
	}
	// Tailwind 4 makes an object of each one.
	out := e.vm.NewObject()
	if f, ok := goja.AssertFunction(v); ok {
		if !isTrue(v.(*goja.Object).Get("__isOptionsFunction")) {
			set(out, "handler", v)
			return out
		}
		v = e.call(f)
	}
	if o, ok := v.(*goja.Object); ok {
		for _, k := range o.Keys() {
			set(out, k, o.Get(k))
		}
	}
	return out
}

func (e *engine) toPlugin(v goja.Value) any {
	o, ok := v.(*goja.Object)
	if !ok {
		if isNullish(v) || v.StrictEquals(e.vm.ToValue(false)) { // `condition && plugin`
			return e.toGo(v)
		}
		if s, ok := v.Export().(string); ok {
			return jsread.PluginName(s)
		}
		if e.v4 {
			return e.toGo(v)
		}
		return &tailwind.PluginDef{}
	}
	if d, ok := e.goValueOf(o).(*tailwind.PluginDef); ok {
		return d
	}
	if _, ok := o.Export().(*goja.Promise); ok {
		if e.v4 {
			e.throw("%s", jsread.PluginPromise)
		}
		return &tailwind.PluginDef{Warning: jsread.PluginPromise}
	}
	if f, ok := goja.AssertFunction(o); ok {
		if isTrue(o.Get("__isOptionsFunction")) {
			if o, ok = e.call(f).(*goja.Object); !ok {
				return nil
			}
			if d, ok := e.goValueOf(o).(*tailwind.PluginDef); ok {
				return d
			}
		}
	}
	d := &tailwind.PluginDef{}
	if c, ok := o.Get("config").(*goja.Object); ok && !isFunction(c) {
		d.Config = e.config(c)
	}
	var handler goja.Value = o
	if !isFunction(o) {
		handler = o.Get("handler")
	}
	if f, ok := goja.AssertFunction(handler); ok {
		d.Handler = func(api *tailwind.PluginAPI) {
			e.handler = handler
			e.run(func() { e.twins.Handle(api, func() { e.call(f, e.pluginAPI(api)) }) })
		}
		if e.handlers != nil {
			e.handlers[d] = handler
		}
	} else if e.v4 {
		e.throw("a plugin is not a function, and not what plugin() returns")
	}
	if !e.v4 && e.isLineClamp(o) {
		return tailwind.LineClamp(d)
	}
	return d
}

// pluginAPI is the object a plugin is called with.
func (e *engine) pluginAPI(api *tailwind.PluginAPI) goja.Value {
	o := e.toJS(api.JS()).(*goja.Object)
	for _, name := range []string{"theme", "config"} {
		f, _ := api.JS().Get(name)
		set(o, name, e.withDefault(api, name, f.(tailwind.JSFunc)))
	}
	if e.watch != nil {
		for _, name := range o.Keys() {
			f, _ := goja.AssertFunction(o.Get(name))
			set(o, name, e.function(name, func(c goja.FunctionCall) goja.Value {
				args := c.Arguments
				if e.filter != nil {
					if args = e.filter(name, args); args == nil {
						return goja.Undefined()
					}
				}
				v := e.call(f, args...)
				e.watch(name, args, v)
				return v
			}))
		}
	}
	if !e.v4 {
		e.lazy(o, "postcss", e.apiPostCSS)
	}
	e.setGoValue(o, api)
	return o
}

// variantAPI is the object that the function of a variant is called with.
func (e *engine) variantAPI(v *tailwind.VariantCtx) goja.Value {
	o := e.vm.NewObject()
	container := func() goja.Value { return e.container(v.Container()) }
	e.lazy(o, "container", container)
	set(o, "separator", v.Separator())
	set(o, "modifySelectors", e.function("modifySelectors", func(c goja.FunctionCall) goja.Value {
		f, ok := goja.AssertFunction(c.Argument(0))
		if !ok {
			e.throw("modifySelectors() needs a function")
		}
		root := container().(*goja.Object)
		e.vm.ForOf(root.Get("nodes"), func(node goja.Value) bool {
			rule := node.(*goja.Object)
			if rule.Get("type").String() != "rule" {
				return true
			}
			var list []any
			e.vm.ForOf(rule.Get("selectors"), func(selector goja.Value) bool {
				arg := e.vm.NewObject()
				e.lazy(arg, "className", func() goja.Value { return e.vm.ToValue(tailwind.ClassOf(selector.String())) })
				set(arg, "selector", selector)
				list = append(list, e.call(f, arg))
				return true
			})
			set(rule, "selectors", e.vm.NewArray(list...))
			return true
		})
		return root
	}))
	return o
}

// lazy defines a property that is worked out when it is read.
func (e *engine) lazy(o *goja.Object, key string, get func() goja.Value) {
	_ = o.DefineAccessorProperty(key, e.function(key, func(goja.FunctionCall) goja.Value { return get() }), nil, goja.FLAG_TRUE, goja.FLAG_TRUE)
}

// pluginModule is require('tailwindcss/plugin').
func (e *engine) pluginModule() goja.Value {
	if b, ok := e.builtins["tailwindcss/plugin"]; ok {
		return b.exports
	}
	plugin := e.function("createPlugin", func(c goja.FunctionCall) goja.Value {
		o := e.vm.NewObject()
		set(o, "handler", c.Argument(0))
		set(o, "config", c.Argument(1))
		return o
	})
	set(plugin, "withOptions", e.function("withOptions", func(c goja.FunctionCall) goja.Value {
		handler, config := c.Argument(0), c.Argument(1)
		makeHandler, ok := goja.AssertFunction(handler)
		if !ok {
			e.throw("plugin.withOptions() needs a function that returns the plugin")
		}
		makeConfig, _ := goja.AssertFunction(config)
		var f *goja.Object
		f = e.function("optionsFunction", func(c goja.FunctionCall) goja.Value {
			options := c.Argument(0)
			o := e.vm.NewObject()
			set(o, "__options", options)
			set(o, "handler", e.call(makeHandler, options))
			if makeConfig != nil {
				set(o, "config", e.call(makeConfig, options))
			} else {
				set(o, "config", e.vm.NewObject())
			}
			e.made[o] = f
			return o
		})
		set(f, "__isOptionsFunction", true)
		set(f, "__pluginFunction", handler)
		set(f, "__configFunction", config)
		return f
	}))
	e.builtins["tailwindcss/plugin"] = &builtin{plugin}
	return plugin
}

// goPlugin is a plugin from npm that go4wind has in Go, as its module
// exports it: a function of its options, or an object if it has none.
func (e *engine) goPlugin(name string, plugin tailwind.PluginWithOptions) goja.Value {
	if tailwind.IsPluginObject(name, e.v4) {
		d, err := plugin(nil)
		if err != nil {
			e.throw("%s: %v", name, err)
		}
		return e.pluginObject(name, d, nil)
	}
	var f *goja.Object
	f = e.function("optionsFunction", func(c goja.FunctionCall) goja.Value {
		var options *tailwind.Obj
		if v := c.Argument(0); !isNullish(v) {
			var ok bool
			if options, ok = e.toGo(v).(*tailwind.Obj); !ok {
				e.throw("the options of %s are not an object", name)
			}
		}
		d, err := plugin(options)
		if err != nil {
			e.throw("%s: %v", name, err)
		}
		o := e.pluginObject(name, d, c.Argument(0))
		e.made[o] = f
		return o
	})
	set(f, "__isOptionsFunction", true)
	return f
}

// pluginObject is a plugin in Go as JavaScript has it: with the options that it was called
// with, or nil if it was not.
func (e *engine) pluginObject(name string, d *tailwind.PluginDef, options goja.Value) *goja.Object {
	o := e.vm.NewObject()
	if options != nil {
		set(o, "__options", options)
	}
	set(o, "handler", e.function("handler", func(c goja.FunctionCall) goja.Value {
		if d.Handler == nil {
			return goja.Undefined()
		}
		api, ok := e.goValueOf(c.Argument(0)).(*tailwind.PluginAPI)
		port := tailwind.FindPort(name)
		sameCalls := port == nil || port.SameCalls()
		if !ok || sameCalls && e.watch != nil { // which has to see the calls
			// A plugin can call it with functions of its own.
			functions, isObject := e.argument(c.Argument(0)).(*tailwind.Obj)
			if !isObject || !sameCalls {
				e.throw("%s needs Tailwind's own plugin API", name)
			}
			colors, _ := e.toGo(e.builtin(nil, "tailwindcss/colors").exports).(*tailwind.Obj)
			api = tailwind.NewPluginAPI(functions, colors, e.console)
		}
		e.twins.Look()
		d.Handler(api)
		return goja.Undefined()
	}))
	if d.Config != nil {
		e.lazy(o, "config", sync.OnceValue(func() goja.Value { return e.toJS(d.Config) }))
	} else {
		set(o, "config", e.vm.NewObject())
	}
	e.setGoValue(o, d)
	return o
}

// postcssPlugin stands in for a plugin of PostCSS. Tailwind calls it when a
// project has it in the plugins of its config, and what it returns is not used.
func (e *engine) postcssPlugin(name string) goja.Value {
	f := e.function(name, func(goja.FunctionCall) goja.Value {
		o := e.vm.NewObject()
		set(o, "postcssPlugin", name)
		set(o, "Once", e.function("Once", func(goja.FunctionCall) goja.Value {
			e.throw("%s can't run in go4windjs", name)
			return nil
		}))
		return o
	})
	set(f, "postcss", true)
	return f
}

// svgModule is mini-svg-data-uri: a function with another as a property.
func (e *engine) svgModule() goja.Value {
	v, _ := tailwind.JSModule("mini-svg-data-uri")
	function, _ := v.(*tailwind.Obj).Get("default")
	toSrcset, _ := v.(*tailwind.Obj).Get("toSrcset")
	f := e.toJS(function).(*goja.Object)
	set(f, "toSrcset", e.toJS(toSrcset))
	return f
}
