package tailwind

// What the functions of a config file can use: plugin() and the plugin API,
// theme() and the helpers of a theme section. Also the conversion of what a
// config file evaluates to into the values ResolveConfig takes.

import (
	"sync"

	"github.com/gav4you/go4wind/internal/jsread"
)

type (
	// jsNamedPlugin is a plugin ported to Go whose module exports a function that takes options.
	jsNamedPlugin struct {
		name  string
		make  PluginWithOptions
		names []string // of its properties on npm, or nil if they are not known
	}
	// jsPort is what the function handler of a plugin ported to Go is made from: the plugin
	// itself is an object with its handler and its config, like any other.
	jsPort struct {
		name   string
		plugin *PluginDef
		err    error // why there is none
		config any   // as the object has it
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
			r.handle(api, func() { r.invoke(h, r.pluginAPI(api)) })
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
		return m.portWith(at, other.Name, other.insteadOf(err), args)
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

// portWith is a plugin ported to Go for the options that a config calls it with.
func (m *jsModule) portWith(at jsread.Node, name string, make PluginWithOptions, args []any) any {
	var options *Obj
	if len(args) > 0 && !isNullish(args[0]) {
		o, ok := m.run.value(args[0]).(*Obj)
		if !ok {
			m.reject(at, "the options of %s are not an object", name)
		}
		options = o
	}
	d, err := make(options)
	if err != nil {
		m.reject(at, "%s: %v", name, err)
	}
	return m.run.portObject(&jsPort{name: name, plugin: d}, ownObj())
}

// portObject is a plugin ported to Go as JavaScript has it. config is what it has if it adds
// nothing to the config.
func (r *jsRun) portObject(p *jsPort, config any) *Obj {
	if p.config = config; p.err == nil && p.plugin.Config != nil {
		p.config = r.fromGo(p.plugin.Config)
	}
	handler := r.native("handler", func(args ...any) any {
		functions, ok := firstOrNil(args).(*Obj)
		if !ok || r.api == nil {
			fail("a plugin needs the functions that Tailwind gives it")
		}
		p.plugin.Handler(NewPluginAPI(functions, r.api.colors, r.api.warn))
		return nil
	})
	withOthers := handler.call
	handler.port = p
	handler.call = func(c *jsCall) any {
		if p.def().Handler == nil {
			return nil
		}
		if v := c.arg(0); r.apiValue == nil || v != any(r.apiValue) {
			if port := FindPort(p.name); port != nil && !port.SameCalls() {
				c.m.unsupported(c.at, "calling "+p.name+" with other functions than Tailwind's")
			}
			return withOthers(c)
		}
		p.plugin.Handler(r.api)
		return nil
	}
	return ownObj("handler", handler, "config", p.config)
}

func (p *jsPort) def() *PluginDef {
	if p.err != nil {
		fail("config: %v", p.err)
	}
	return p.plugin
}

// with is the plugin with a config that can be another one.
func (p *jsPort) with(r *jsRun, config any) *PluginDef {
	d := p.def()
	if sameValue(config, p.config) {
		return d
	}
	other := *d
	if other.Config = nil; !isNullish(config) {
		o, ok := config.(*Obj)
		if !ok {
			fail("config: the config of a plugin is not an object")
		}
		other.Config = r.config(o)
	}
	return &other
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
func (r *jsRun) value(v any) any { return r.convert(v, jsForm{api: r.reader != nil}, 0) }

// toGo makes a value of a config file one for the plugin API: its functions
// become JSFunc.
func (r *jsRun) toGo(v any) any { return r.convert(v, jsForm{api: true}, 0) }

// jsForm says for what convert makes a value.
type jsForm struct {
	api    bool // for the plugin API: as toGo, else as value
	styles bool // for addBase() and similar functions
	twins  bool // for a place that Tailwind looks at again after a change, see jstheme.go
	own    bool // and that only one Context has: the values of a utility
}

// notInherited stops for an object that inherits from another one: Tailwind would not take
// it for a plain object.
func (r *jsRun) notInherited(o *Obj) {
	if inheritsMore(o) && o.js.proto != (jsread.Null{}) {
		o.js.from.m.unsupported(o.js.from.at, "a value that inherits from another one")
	}
}

// convert makes a Go value of one of a config file.
func (r *jsRun) convert(v any, as jsForm, depth int) any {
	if depth > maxConfigDepth {
		fail("config: a value contains itself")
	}
	switch x := v.(type) {
	case string:
		r.steps += len(x) / 16
		return v
	case jsread.Null:
		if as.api {
			return x
		}
		return nil
	case *jsList, []any:
		own, _ := x.(*jsList)
		if as.twins && own != nil && own.twin != nil && !own.stale {
			return *own.twin
		}
		items, _ := listOf(x)
		r.steps += len(items)
		out := makeList(len(items))
		for i, e := range items {
			out[i] = r.convert(e, as, depth+1)
		}
		if as.twins && own != nil {
			out = r.pairLists(out, own)
		}
		r.madeOf(out, x)
		return out
	case *Obj:
		if as.twins && x.run != 0 {
			return x // it is the engine's
		} else if as.twins && x.twin != nil {
			return x.twin
		}
		if x.js != nil && x.js.odd != nil {
			panic(x.js.odd)
		}
		r.notInherited(x)
		r.steps += 4 * x.Len()
		out := sizedObj(x.Len())
		for k, e := range r.all(x) {
			if as.styles && isFunction(e) { // JavaScript makes a text of it
				if text, ok := textOfFunction(e); ok {
					e = text
				}
			}
			out.Set(k, r.convert(e, as, depth+1))
		}
		if as.twins {
			r.pair(out, x, as.own)
		}
		r.madeOf(out, x)
		return out
	case jsSymbol, jsread.BigInt:
		fail("config: a %s is where Tailwind needs a value", jsTypeof(x))
	case *jsExports:
		if v := together(function(x)); v != any(x) {
			return r.convert(v, as, depth)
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
		if css, ok := x.node.(*jsCSS); ok && as.api {
			return css.n
		}
	case *jsFunc, *jsNative:
		n, _ := x.(*jsNative)
		ours := n != nil && n.f != nil // from a function of Tailwind's, such as flattenColorPalette()
		if ours && as.api {
			return n.f
		} else if ours {
			return fromJS(n.f)
		}
		if !as.api {
			return ConfigFunc(func(a *FuncArgs) any {
				if a.own != nil {
					return a.own(x)
				}
				if a.Theme != nil {
					r.twins.resolving++
					defer func() { r.twins.resolving-- }()
				}
				v := r.invoke(x, r.funcArgs(a)...)
				r.sync()
				if a.Theme != nil {
					return r.inTheme(v)
				}
				return r.value(v)
			})
		}
		warn := r.warn // several stylesheets can have the same config
		return JSFunc(func(args ...any) any {
			if len(args) == 1 {
				if ask, ok := args[0].(*jsAsk); ok {
					*ask = jsAsk{r, x}
					return nil
				}
			}
			if warn != nil {
				r.warn = warn
			}
			js := make([]any, len(args))
			for i, a := range args {
				if f, ok := a.(JSFunc); ok { // from the values of a utility
					a = r.known(f)
				}
				js[i] = r.fromGo(a)
			}
			v := r.invoke(x, js...)
			r.sync()
			if len(args) == 1 {
				if a, ok := args[0].(*FuncArgs); ok && a.Theme != nil {
					return r.inTheme(v)
				}
			}
			return r.toGo(v)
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
				p = together(p)
				if o := r.props(p); o != nil && r.reader != nil {
					presets[i] = r.config(o) // of a function or a list, those that it has as properties
					continue
				}
				switch p := p.(type) {
				case *Obj:
					presets[i] = r.config(p)
				case *jsFunc:
					if r.reader != nil {
						presets[i] = NewObj() // only Tailwind 3 calls it
						break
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
			r.madeOf(presets, v)
			out.Set(k, presets)
			continue
		}
		if r.containsItself(v, map[any]bool{identity(o): true}) {
			if configKeys[k] {
				fail("config: %s contains itself, which Tailwind can't read either", k)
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
			out.Set(k, r.content(v))
			continue
		case "darkMode": // a function in it is one for addVariant()
			out.Set(k, r.convert(v, jsForm{api: true, twins: r.owners == nil}, 0))
			continue
		case "theme", "safelist", "blocklist":
			out.Set(k, r.inTheme(v))
			continue
		}
		out.Set(k, r.value(v))
	}
	r.madeOf(out, o)
	return out
}

// content converts the content setting, or its options. Extractors and transform are functions
// of text.
func (r *jsRun) content(v any) any {
	o, ok := v.(*Obj)
	if !ok {
		return r.inTheme(v)
	}
	r.notInherited(o)
	out := NewObj()
	for k, e := range r.all(o) {
		switch k {
		case "extract", "extractors", "defaultExtractor":
			out.Set(k, r.contentFuncs(e, func(f any) any {
				return func(line string) (found []string) {
					list, ok := r.listFrom(f, r.ofText(f, line))
					if !ok && !r.asking {
						fail("config: a function of content.%s does not return a list of class names", k)
					}
					for _, name := range list {
						found = append(found, textIn(name, "content."+k))
					}
					return found
				}
			}))
		case "transform":
			out.Set(k, r.contentFuncs(e, func(f any) any {
				return func(text string) string { return textIn(r.ofText(f, text), "content."+k) }
			}))
		case "options":
			out.Set(k, r.content(e))
		default:
			out.Set(k, r.inTheme(e))
		}
	}
	return out
}

// ofText calls a function of the content.
func (r *jsRun) ofText(f any, text string) any {
	if r.asking {
		r.answer = f
		return ""
	} else if n, ok := f.(*jsNative); ok && n.f != nil {
		return n.f(text) // from Tailwind's defaultExtractor()
	}
	found := r.invoke(f, text)
	for _, c := range r.twins.stale {
		r.refuse(c, changedLate)
	}
	return found
}

// listFrom is the list that a function of the content returned. From Node 22 on Tailwind takes a
// generator or another iterator as well, because they have filter() there.
func (r *jsRun) listFrom(f, returned any) (list []any, ok bool) {
	fn, isFunc := f.(*jsFunc)
	_, isIter := returned.(*jsIter)
	if !isFunc || !isIter && r.generator(returned, "") == nil {
		return listOf(returned)
	}
	r.push(fn.m, fn.fn)
	defer r.pop()
	fn.m.each(fn.fn, returned, func(v any) { list = append(list, v) })
	return list, true
}

// askContent finds the function of a config file that a function of the content is, or nil.
func (r *jsRun) askContent(call func()) any {
	r.asking, r.answer = true, nil
	defer func() { r.asking = false }()
	call()
	return r.answer
}

// textIn is a text that a function of the content returns.
func textIn(v any, name string) string {
	s, ok := v.(string)
	if !ok {
		fail("config: a function of %s returns a value of the type %s, not a text", name, jsTypeof(v))
	}
	return s
}

// contentFuncs converts a function of text, an object of them by file extension, or a list of
// { extractor, extensions }.
func (r *jsRun) contentFuncs(v any, convert func(f any) any) any {
	one := func(v any) any {
		if isFunction(v) {
			return convert(v)
		}
		return r.value(v)
	}
	if list, ok := listOf(v); ok {
		out := makeList(len(list))
		for i, e := range list {
			if o, ok := e.(*Obj); ok {
				out[i] = NewObj("extensions", r.value(r.get(o, "extensions")), "extractor", one(r.get(o, "extractor")))
			} else {
				out[i] = r.value(e)
			}
		}
		return out
	}
	o, ok := v.(*Obj)
	if !ok {
		return one(v)
	}
	out := NewObj()
	for ext, f := range r.all(o) {
		out.Set(ext, one(f))
	}
	return out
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
	entry := v
	defer func() {
		if d, ok := d.(*PluginDef); ok {
			if r.entries == nil {
				r.entries = map[*PluginDef]any{}
			}
			r.entries[d] = entry
		}
	}()
	v = together(function(v))
	p := r.exportedOther(v)
	if p == nil {
		return r.toPlugin(v)
	}
	if err := r.orPort(func() { d = r.toPlugin(v) }); err != nil {
		return r.plugin(p.instead(r, err))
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
		if p.port != nil {
			return p.port.with(r, config)
		}
		if p.m != nil {
			return r.pluginDef(p.m, p.at, p, config)
		}
	case *Obj:
		switch h := own("handler").(type) {
		case *jsFunc:
			return r.withPort(p, h.m, r.pluginDef(h.m, h.fn, h, own("config")))
		case *jsNative:
			if h.port != nil {
				return h.port.with(r, own("config"))
			}
			if h.m != nil {
				return r.withPort(p, h.m, r.pluginDef(h.m, h.at, h, own("config")))
			}
		}
	}
	if p, ok := v.(*jsHost); ok && p.name == promiseName {
		if r.reader != nil {
			fail("config: %s", jsread.PluginPromise)
		}
		return &PluginDef{Warning: jsread.PluginPromise}
	}
	if r.reader != nil {
		v = r.value(v)
		name := v
		if list, ok := v.([]any); ok && len(list) > 0 {
			name = list[0]
		}
		if name, ok := name.(string); ok && !r.hasNames { // with or without options
			return jsread.PluginName(name)
		}
		return v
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

// entry is a plugin in the list that a plugin gets with config('plugins').
func (r *jsRun) entry(d *PluginDef) any {
	v, ok := r.entries[d]
	if !ok {
		return r.portObject(&jsPort{name: "a plugin in Go", plugin: d}, ownObj())
	}
	if r.reader == nil {
		return v
	}
	// Tailwind 4 makes an object of each one.
	if truthy(r.get(r.props(v), "__isOptionsFunction")) {
		v = r.invoke(v)
	}
	if o, ok := v.(*Obj); ok {
		return o
	}
	return ownObj("handler", v)
}

// resolved is what resolveConfig() returns. The objects and lists in it that need no change are
// still those of the config o, or Tailwind's own, which can't be changed here.
func (r *jsRun) resolved(o *Obj) (*Obj, error) {
	was := r.owners
	r.owners = map[any]any{}
	defer func() { r.owners = was }()
	cfg, err := resolveConfig(r.config(o), func(from, to any) {
		if own, ok := r.owners[partKey(from)]; ok {
			r.madeOf(to, own)
		}
	})
	if err != nil {
		return nil, err
	}
	var part func(v any) any
	part = func(v any) any {
		key := partKey(v)
		if key == nil || defaultParts()[key] {
			return r.fromConfig("function", v)
		} else if own, ok := r.owners[key]; ok {
			return own
		}
		switch x := v.(type) {
		case []any:
			list := &jsList{items: make([]any, len(x))}
			r.owners[key] = list
			for i, e := range x {
				list.items[i] = part(e)
			}
			return list
		default:
			o := ownObj()
			r.owners[key] = o
			for k, e := range v.(*Obj).All() {
				o.set(k, part(e))
			}
			return o
		}
	}
	return part(cfg.JS()).(*Obj), nil
}

// partKey is a key for an object or a list in a config, or nil.
func partKey(v any) any {
	switch x := v.(type) {
	case *Obj:
		return x
	case []any:
		if len(x) > 0 {
			return struct {
				first *any
				n     int
			}{&x[0], len(x)}
		}
	}
	return nil
}

// defaultParts has the keys of what is in Tailwind's own config.
var defaultParts = sync.OnceValue(func() map[any]bool {
	parts := map[any]bool{}
	var add func(v any)
	add = func(v any) {
		if key := partKey(v); key != nil {
			parts[key] = true
		}
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				add(e)
			}
		case *Obj:
			for _, e := range x.All() {
				add(e)
			}
		}
	}
	d := loadDefaults()
	add(d.config)
	add(d.theme)
	add(d.colors)
	return parts
})

// madeOf notes which object or list of the config v is made of.
func (r *jsRun) madeOf(v, own any) {
	if key := partKey(v); r.owners != nil && key != nil {
		r.owners[key] = own
	}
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
		r.sync()
		def := c.arg(1)
		v := a.Theme(c.path(), def)
		if o, ok := v.(*Obj); ok && o != def {
			return ownCopy(o) // Tailwind gives a copy
		}
		return v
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
	r.api, r.apiValue = api, o
	return o
}

// native makes a function of Go callable in a config file.
func (r *jsRun) native(name string, f JSFunc) *jsNative {
	n := &jsNative{name: name, f: f}
	n.call = func(c *jsCall) any {
		defer func() {
			switch e := recover().(type) {
			case nil:
			case *BuildError:
				mistake := c.m.mistake(c.at, "%s", e.Msg)
				if mistake.thrown = e.Catchable; mistake.thrown {
					mistake.value = newError(&jsCall{name: jsErrors[0], m: c.m, at: c.at, args: []any{e.Msg}})
				}
				mistake.final = !e.Catchable
				panic(mistake)
			default:
				panic(e)
			}
		}()
		r.sync()
		if (name == "theme" || name == "config") && (isAnyObject(c.arg(1)) || c.arg(1) == jsread.Null{}) {
			def := c.arg(1)
			var like any
			if _, isList := listOf(def); isList {
				like = []any(nil)
			} else if isFunction(def) {
				like = JSFunc(nil)
			}
			v, own := WithDefault(f, r.toGo(c.arg(0)), like, func() any { return r.toGo(def) })
			if own {
				return def
			}
			return r.fromTheme(name, c.arg(0), v)
		}
		args := make([]any, len(c.args))
		for i, a := range c.args {
			if v, ok := r.argument(name, i, a); ok {
				args[i] = v
				continue
			}
			args[i] = r.convert(a, jsForm{api: true, styles: i == 0 && (name == "addBase" || name == "addComponents" || name == "addUtilities")}, 0)
		}
		if name == "theme" || name == "config" {
			return r.fromTheme(name, c.arg(0), f(args...))
		}
		v := f(args...)
		if n.helper {
			return r.fromHelper(v)
		}
		return r.fromGo(v)
	}
	return n
}

// fromHelper is fromGo for what a helper of Tailwind returns, such as flattenColorPalette(): a
// new object, which a config can change, with the functions that the config gave it.
func (r *jsRun) fromHelper(v any) any {
	if o, ok := v.(*Obj); ok {
		for k, e := range o.All() {
			if f, ok := e.(JSFunc); ok {
				o.Set(k, r.known(f))
			}
		}
	}
	return ownCopy(r.fromGo(v))
}

// known is the function of this config file that f is, or f.
func (r *jsRun) known(f JSFunc) any {
	if from := origin(f); from.run == r {
		return from.f
	}
	return f
}

// jsAsk is what a JSFunc is called with to find out which function of a config file it is.
type jsAsk struct {
	run *jsRun
	f   any
}

// origin finds that for a function in the values of the config. run is nil if it is from
// none.
func origin(f JSFunc) (from jsAsk) {
	defer func() { _ = recover() }() // it may be one that wants other arguments
	f(&from)
	return from
}

// functionOf finds the function of a config file that a function for a colour is, or nil.
func functionOf(color ColorFunc) (f any) {
	defer func() { _ = recover() }() // it may be one that wants other arguments
	_, _ = color(ColorOptions{own: func(v any) any { f = v; return nil }})
	return f
}

// noTheme is the theme of a function that is only called to find out which one it is. A call of
// nil would be a panic too, but Windows puts that on the stack of the goroutine first, and Go
// ends the program when there is no room for it.
func noTheme(string, any) any { panic("tailwind: this function gets no theme") }

// fromConfig is fromGo for a value of the config, in which a function of a file is still that
// one. With Tailwind 3 a plugin gets the same object each time. name is that of the value where
// it is, or "function".
func (r *jsRun) fromConfig(name string, v any) any {
	was := r.ofConfig
	r.ofConfig = true
	defer func() { r.ofConfig = was }()
	v, _ = r.convertGo(name, v)
	return v
}

// fromGo is what a config file gets for a value of the plugin API: functions
// and CSS nodes in it become ones that a config file can use.
func (r *jsRun) fromGo(v any) any {
	v, _ = r.convertGo("function", v)
	return v
}

// givenKey is the key in given for an object or a list, or nil if what is made of it is not kept.
func (r *jsRun) givenKey(v any) any {
	if !r.ofConfig || r.reader != nil {
		return nil
	}
	if r.given == nil {
		r.given = map[any]any{}
	}
	return partKey(v)
}

func (r *jsRun) convertGo(name string, v any) (out any, changed bool) {
	if key := r.givenKey(v); key != nil {
		if o, ok := r.given[key]; ok {
			return o, true
		}
		defer func() {
			if changed {
				r.given[key] = out
			}
		}()
	}
	switch x := v.(type) {
	case JSFunc:
		if r.ofConfig {
			from := origin(x)
			if from.run == r {
				return from.f, true
			} else if from.run != nil {
				name = "function"
			}
		}
		return r.native(name, x), true
	case JSLazy:
		v, _ = r.convertGo(name, x())
		return v, true
	case *FuncArgs:
		return r.reader.theme(r, x), true
	case ColorFunc, ConfigFunc:
		color, _ := colorFunc(x)
		switch f := functionOf(color).(type) {
		case nil:
		case JSFunc:
			if from := origin(f); from.f != nil {
				return from.f, true
			}
			return r.native(name, f), true
		default:
			return f, true
		}
	case *PluginDef:
		return r.entry(x), true
	case func(string) []string: // of content.extract
		if f := r.askContent(func() { x("") }); f != nil {
			return f, true
		}
	case func(string) string: // of content.transform
		if f := r.askContent(func() { x("") }); f != nil {
			return f, true
		}
	case PluginWithOptions:
		return r.portValue(name, "", x), true
	case *VariantCtx:
		return r.fromGo(x.js()), true
	case *Node:
		return cssNode(x), true
	case []any:
		if own := r.twinOfList(x); own != nil {
			return own, true
		}
		r.steps += len(x)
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
		if own := r.twinOf(x); own != nil {
			return own, true
		} else if r.isTheme(x) {
			return r.part(name, x), true
		}
		r.steps += x.Len()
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
