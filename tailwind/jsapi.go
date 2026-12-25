package tailwind

// What the functions of a config file can use: plugin() and the plugin API,
// theme() and the helpers of a theme section. Also the conversion of what a
// config file evaluates to into the values ResolveConfig takes.

import "github.com/gav4you/go4wind/internal/jsread"

type (
	// jsNamedPlugin is a plugin ported to Go, as its module exports it.
	jsNamedPlugin struct {
		name string
		make PluginWithOptions
	}
	// jsPluginWithOptions is what plugin.withOptions() returns.
	jsPluginWithOptions struct {
		plugin, config any
		m              *jsModule
		at             jsread.Node
	}
)

// pluginModule is require('tailwindcss/plugin').
func pluginModule() *jsNative {
	return &jsNative{
		name:  "plugin",
		names: strictFunction,
		call:  func(c *jsCall) any { return ownObj("handler", c.arg(0), "config", c.arg(1)) },
		props: NewObj("withOptions", &jsNative{name: "withOptions", call: func(c *jsCall) any {
			return &jsPluginWithOptions{c.arg(0), c.arg(1), c.m, c.at}
		}}),
	}
}

func (r *jsRun) pluginDef(m *jsModule, at jsread.Node, handler, config any) *PluginDef {
	d := &PluginDef{}
	switch h := handler.(type) {
	case nil:
	case Plugin:
		d.Handler = h
	default:
		if !isConfigFunction(h) {
			m.reject(at, "the plugin is not a function")
		}
		d.Handler = func(api *PluginAPI) {
			r.warn = api.warn
			r.invoke(h, r.pluginAPI(api))
		}
	}
	if !isNullish(config) {
		o, ok := config.(*Obj)
		if !ok {
			m.reject(at, "the plugin's config is not an object")
		}
		d.Config = r.config(o)
	}
	return d
}

// isConfigFunction reports whether v is a function that a config file made.
func isConfigFunction(v any) bool {
	switch f := v.(type) {
	case *jsFunc:
		return true
	case *jsNative:
		return f.m != nil
	}
	return false
}

func (p *jsPluginWithOptions) make(m *jsModule, at jsread.Node, args []any) any {
	other := p.m.otherOf()
	if other == nil {
		return p.makeOwn(m, at, args)
	}
	var plugin *Obj
	if err := m.run.orPort(func() { plugin = p.makeOwn(m, at, args) }); err != nil {
		return m.namedPlugin(at, other.instead(err), args)
	}
	if m.run.pluginOptions == nil {
		m.run.pluginOptions = map[any]any{}
	}
	m.run.pluginOptions[plugin] = firstOrNil(args)
	return plugin
}

func (p *jsPluginWithOptions) makeOwn(m *jsModule, at jsread.Node, args []any) *Obj {
	plugin := ownObj()
	if m.run.reader == nil {
		plugin.Set("__options", firstOrNil(args))
	}
	plugin.Set("handler", m.call(at, p.plugin, args))
	var config any = ownObj()
	if p.config != nil {
		config = m.call(at, p.config, args)
	}
	plugin.Set("config", config)
	return plugin
}

func firstOrNil(args []any) any {
	if len(args) == 0 {
		return nil
	}
	return args[0]
}

func (m *jsModule) namedPlugin(at jsread.Node, p *jsNamedPlugin, args []any) any {
	var options *Obj
	if len(args) > 0 && !isNullish(args[0]) {
		o, ok := m.run.value(args[0]).(*Obj)
		if !ok {
			m.reject(at, "the options of %s are not an object", p.name)
		}
		options = o
	}
	d, err := p.make(options)
	if err != nil {
		m.reject(at, "%s: %v", p.name, err)
	}
	return d
}

// invoke calls a function of a config file from Go.
func (r *jsRun) invoke(f any, args ...any) any {
	if r.depth == 0 {
		r.steps, r.checkAt, r.heap, r.level = 0, min(1_000_000, maxSteps), 0, 0 // the limits are for one call: Watch calls them for hours
	}
	switch f := f.(type) {
	case *jsFunc:
		return f.m.call(f.fn, f, args)
	case *jsNative:
		if f.m != nil {
			return f.m.call(f.at, f, args)
		}
	case ConfigFunc, ColorFunc:
		var o ColorOptions
		if len(args) > 0 {
			o = r.colorOptions(args[0])
		}
		v, _ := callColor(f, o)
		return v
	}
	fail("config: this function cannot be used here")
	return nil
}

// colorOptions reads what a config file calls a colour with.
func (r *jsRun) colorOptions(v any) (c ColorOptions) {
	o, _ := v.(*Obj)
	if v := r.get(o, "opacityValue"); !isNullish(v) {
		c.OpacityValue = v
	}
	if v := r.get(o, "opacityVariable"); !isNullish(v) {
		c.OpacityVariable = jsToString(v)
	}
	return c
}

// ---- conversion to config values ----

const maxConfigDepth = 200

// value converts what a config file evaluates to into config values:
// functions become ConfigFunc, null becomes nil.
func (r *jsRun) value(v any) any { return r.convert(v, r.reader != nil, 0) }

// toGo makes a value of a config file one for the plugin API: its functions
// become JSFunc.
func (r *jsRun) toGo(v any) any { return r.convert(v, true, 0) }

// notInherited stops for an object that inherits from another one: Tailwind would not take
// it for a plain object.
func (r *jsRun) notInherited(o *Obj) {
	if inheritsMore(o) && o.js.proto != (jsread.Null{}) {
		o.js.from.m.unsupported(o.js.from.at, "a value that inherits from another one")
	}
}

func (r *jsRun) convert(v any, api bool, depth int) any {
	if depth > maxConfigDepth {
		fail("config: a value contains itself")
	}
	switch x := v.(type) {
	case jsread.Null:
		if api {
			return x
		}
		return nil
	case *jsList, []any:
		items, _ := listOf(x)
		out := makeList(len(items))
		for i, e := range items {
			out[i] = r.convert(e, api, depth+1)
		}
		return out
	case *Obj:
		if x.js != nil && x.js.odd != nil {
			panic(x.js.odd)
		}
		r.notInherited(x)
		out := NewObj()
		for k, e := range r.all(x) {
			out.Set(k, r.convert(e, api, depth+1))
		}
		return out
	case jsSymbol, jsread.BigInt:
		fail("config: a %s is where Tailwind needs a value", jsTypeof(x))
	case *jsExports:
		if v := together(function(x)); v != any(x) {
			return r.convert(v, api, depth)
		}
		x.whole()
	case *jsMap, *jsIter, *jsArguments:
		fail("config: a Set, Map or iterator is where Tailwind needs a list or an object")
	case *jsProxy:
		fail("config: a Proxy is where Tailwind needs a value or a function")
	case *jsHost:
		if x == r.env {
			fail("config: all of process.env can't be a value, only process.env.NODE_ENV")
		}
		if css, ok := x.node.(*jsCSS); ok && api {
			return css.n
		}
	case *jsFunc, *jsNative:
		if !api {
			return ConfigFunc(func(a *FuncArgs) any { return r.value(r.invoke(x, r.funcArgs(a)...)) })
		}
		if n, ok := x.(*jsNative); ok && n.f != nil {
			return n.f
		}
		warn := r.warn // several stylesheets can have the same config
		return JSFunc(func(args ...any) any {
			if warn != nil {
				r.warn = warn
			}
			js := make([]any, len(args))
			for i, a := range args {
				js[i] = r.fromGo(a)
			}
			return r.toGo(r.invoke(x, js...))
		})
	}
	return v
}

// config converts a config object, whose plugins, presets and content hold
// other things than values.
func (r *jsRun) config(o *Obj) *Obj {
	if r.configs > 100 {
		fail("config: a preset or a plugin includes itself")
	}
	r.configs++
	defer func() { r.configs-- }()
	r.notInherited(o)
	out := NewObj()
	for k, v := range r.all(o) {
		switch k {
		case "plugins":
			list, ok := listOf(v)
			if !ok {
				break
			}
			plugins := make([]any, len(list))
			for i, p := range list {
				plugins[i] = r.plugin(p)
			}
			out.Set(k, plugins)
			continue
		case "presets":
			list, ok := listOf(v)
			if !ok {
				break
			}
			presets := make([]any, len(list))
			for i, p := range list {
				switch p := together(p).(type) {
				case *Obj:
					presets[i] = r.config(p)
				case *jsFunc:
					if r.reader != nil {
						break // only Tailwind 3 calls it
					}
					presets[i] = ConfigFunc(func(*FuncArgs) any {
						if o, ok := r.invoke(p).(*Obj); ok {
							return r.config(o)
						}
						return nil
					})
				default:
					presets[i] = r.value(p)
				}
			}
			out.Set(k, presets)
			continue
		}
		if r.containsItself(v, map[any]bool{identity(o): true}) {
			if configKeys[k] {
				fail("config: %s contains itself, which Tailwind can't read either (an object that a file exports by name and also as its default gets a property with that name: itself)", k)
			}
			// So does the config itself in `export const config = {...};
			// export default config`, where nothing reads it.
			continue
		}
		switch k {
		case "content", "purge":
			if r.reader != nil {
				break // Tailwind 4 has no use for them
			}
			c, _ := v.(*Obj)
			options, _ := r.get(c, "options").(*Obj)
			r.noFunctions(k+".extract", r.get(c, "extract"))
			r.noFunctions(k+".transform", r.get(c, "transform"))
			r.noFunctions(k+".options.defaultExtractor", r.get(options, "defaultExtractor"))
			r.noFunctions(k+".options.extractors", r.get(options, "extractors"))
		case "darkMode": // a function in it is one for addVariant()
			out.Set(k, r.toGo(v))
			continue
		}
		out.Set(k, r.value(v))
	}
	return out
}

// noFunctions refuses functions in v, which work on the text of the content.
func (r *jsRun) noFunctions(name string, v any) {
	switch f := v.(type) {
	case *jsFunc:
		f.m.unsupported(f.fn, name)
	case *jsNative:
		if f.m != nil {
			f.m.unsupported(f.at, name)
		}
	case *Obj, *jsList, []any:
		for _, kv := range forIn(v) {
			r.noFunctions(name, r.read(v, kv.v))
		}
	}
}

// configKeys are the properties of a config that Tailwind reads.
var configKeys = map[string]bool{
	"blocklist": true, "content": true, "corePlugins": true, "darkMode": true,
	"experimental": true, "future": true, "important": true, "mode": true,
	"plugins": true, "prefix": true, "presets": true, "purge": true,
	"safelist": true, "separator": true, "theme": true, "variants": true,
}

// containsItself reports whether v holds one of the objects around it, or is so
// deep that it might as well.
func (r *jsRun) containsItself(v any, around map[any]bool) bool {
	key := identity(v)
	if key == nil {
		return false
	}
	if around[key] || len(around) > maxConfigDepth {
		return true
	}
	around[key] = true
	defer delete(around, key)
	switch v.(type) {
	case *Obj, *jsList, []any:
		for _, kv := range forIn(v) {
			if r.containsItself(r.read(v, kv.v), around) {
				return true
			}
		}
	}
	return false
}

// plugin converts an entry of plugins. Tailwind 3 calls a function and what an
// object has as its handler. Anything else adds nothing there, the name of a
// package too, but undefined and null are errors.
func (r *jsRun) plugin(v any) (d any) {
	v = together(function(v))
	p := r.exportedOther(v)
	if p == nil {
		return r.toPlugin(v)
	}
	if err := r.orPort(func() { d = r.toPlugin(v) }); err != nil {
		return r.plugin(p.instead(err))
	}
	return d
}

func (r *jsRun) toPlugin(v any) any {
	own := func(name string) any { return r.get(r.props(v), name) }
	if truthy(own("__isOptionsFunction")) { // from a plugin.withOptions() that is not go4wind's
		if !isConfigFunction(v) {
			fail("config: a plugin has __isOptionsFunction, but is not a function")
		}
		v = r.invoke(v)
	}
	var config any // Tailwind 3 takes that of a function too
	if r.reader == nil {
		config = own("config")
	}
	switch p := v.(type) {
	case *jsFunc:
		return r.withPort(p, p.m, r.pluginDef(p.m, p.fn, p, config))
	case *jsNamedPlugin:
		d, err := p.make(nil)
		if err != nil {
			fail("config: %v", err)
		}
		return d
	case *jsPluginWithOptions:
		return r.plugin(p.make(p.m, p.at, nil))
	case *jsNative:
		if p.m != nil {
			return r.pluginDef(p.m, p.at, p, config)
		}
	case *Obj:
		switch h := own("handler").(type) {
		case *jsFunc:
			return r.withPort(p, h.m, r.pluginDef(h.m, h.fn, h, own("config")))
		case *jsNative:
			if h.m != nil {
				return r.withPort(p, h.m, r.pluginDef(h.m, h.at, h, own("config")))
			}
		}
	}
	if r.reader != nil {
		return r.value(v)
	}
	switch p := v.(type) {
	case nil, jsread.Null, *PluginDef:
		return r.value(v)
	case bool:
		if !p { // `condition && plugin`
			return p
		}
	case string:
		return jsread.PluginName(p)
	case *jsNative:
		if p.props.lookup("postcss") == true {
			return &PluginDef{Handler: func(*PluginAPI) {}}
		}
	case *Obj:
		_, hasHandler := p.prop("handler")
		if config, ok := r.get(p, "config").(*Obj); ok && !hasHandler {
			return &PluginDef{Config: r.config(config)}
		}
		if r.get(p, "handler") != nil {
			return r.value(v)
		}
	}
	return &PluginDef{}
}

// ---- what functions receive ----

// funcArgs is what Tailwind calls a function in a theme with.
func (r *jsRun) funcArgs(a *FuncArgs) []any {
	if a.Theme == nil {
		return []any{a.colorArgs()}
	}
	colors, _ := r.tailwindModule("tailwindcss/colors")
	utils := NewObj(
		"colors", colors,
		"negative", &jsNative{name: "negative", call: func(c *jsCall) any { return Negative(c.value(0)) }},
		"breakpoints", &jsNative{name: "breakpoints", call: func(c *jsCall) any { return Breakpoints(c.value(0)) }},
	)
	theme := &jsNative{name: "theme", props: utils.Clone(), call: func(c *jsCall) any {
		return a.Theme(c.path(), c.arg(1))
	}}
	theme.props.Set("theme", theme)
	return []any{theme, utils}
}

// path is the path for theme(). With Tailwind 3 it can be a list, such as
// ["spacing", "1.5"], which is [spacing][1.5] here.
func (c *jsCall) path() string {
	p, ok := c.arg(0).(string)
	if list, isList := listOf(c.arg(0)); isList && c.m.run.reader == nil {
		for _, part := range list {
			p += "[" + c.m.str(c.at, part) + "]"
		}
		ok = true
	}
	if !ok {
		c.m.reject(c.at, "%s() needs a path", c.name)
	}
	return p
}

// pluginAPI is the object a plugin function is called with.
func (r *jsRun) pluginAPI(api *PluginAPI) *Obj {
	o := NewObj()
	for name, f := range api.JS().All() {
		o.Set(name, r.native(name, f.(JSFunc)))
	}
	if r.reader == nil {
		o.Set("postcss", r.postcssModule())
	}
	return o
}

// native makes a function of Go callable in a config file.
func (r *jsRun) native(name string, f JSFunc) *jsNative {
	return &jsNative{name: name, f: f, call: func(c *jsCall) any {
		defer func() {
			switch e := recover().(type) {
			case nil:
			case *BuildError:
				c.m.reject(c.at, "%s", e.Msg)
			default:
				panic(e)
			}
		}()
		if (name == "theme" || name == "config") && (isAnyObject(c.arg(1)) || c.arg(1) == jsread.Null{}) {
			def := c.arg(1)
			var like any
			if _, isList := listOf(def); isList {
				like = []any(nil)
			} else if isFunction(def) {
				like = JSFunc(nil)
			}
			v, own := f.WithDefault(r.toGo(c.arg(0)), like, func() any { return r.toGo(def) })
			if own {
				return def
			}
			return r.fromGo(v)
		}
		args := make([]any, len(c.args))
		for i, a := range c.args {
			args[i] = r.toGo(a)
		}
		return r.fromGo(f(args...))
	}}
}

// fromGo is what a config file gets for a value of the plugin API: functions
// and CSS nodes in it become ones that a config file can use.
func (r *jsRun) fromGo(v any) any {
	v, _ = r.convertGo("function", v)
	return v
}

func (r *jsRun) convertGo(name string, v any) (out any, changed bool) {
	switch x := v.(type) {
	case JSFunc:
		return r.native(name, x), true
	case JSLazy:
		v, _ = r.convertGo(name, x())
		return v, true
	case *FuncArgs:
		return r.reader.theme(r, x), true
	case PluginWithOptions:
		return &jsNamedPlugin{name, x}, true
	case *VariantCtx:
		return r.fromGo(x.js()), true
	case *Node:
		return cssNode(x), true
	case []any:
		list := x
		for i, e := range x {
			if e, ok := r.convertGo(name, e); ok {
				if !changed {
					list, changed = append([]any{}, x...), true
				}
				list[i] = e
			}
		}
		return list, changed
	case *Obj:
		o := x
		for k, e := range x.All() {
			if e, ok := r.convertGo(k, e); ok {
				if !changed {
					o, changed = x.Clone(), true
				}
				o.Set(k, e)
			}
		}
		return o, changed
	}
	return v, false
}
