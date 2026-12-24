package tailwind

// What the functions of a config file can use: plugin() and the plugin API,
// theme() and the helpers of a theme section. Also the conversion of what a
// config file evaluates to into the values ResolveConfig takes.

import (
	"fmt"

	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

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
		name: "plugin",
		call: func(c *jsCall) any {
			return c.m.run.pluginDef(c.m, c.at, c.arg(0), c.arg(1))
		},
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
	case *jsFunc:
		d.Handler = func(api *PluginAPI) { r.invoke(h, r.pluginAPI(api)) }
	default:
		m.reject(at, "the plugin is not a function")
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

func (p *jsPluginWithOptions) make(m *jsModule, at jsread.Node, args []any) any {
	var config any
	if p.config != nil {
		config = m.call(at, p.config, args)
	}
	return m.run.pluginDef(m, at, m.call(at, p.plugin, args), config)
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

// warnOfVersion makes a plugin in Go warn if the project has a version of its
// package, pkg, that can differ: another major version, or for 0.x another minor
// one.
func warnOfVersion(pkg, name, version string, plugin PluginWithOptions) PluginWithOptions {
	own := pluginVersions[name]
	have, want := versionRe.FindStringSubmatch(own), versionRe.FindStringSubmatch(version)
	if have == nil || want == nil || have[1] == want[1] && (have[1] != "0" || have[2] == want[2] || want[2] == "") {
		return plugin
	}
	hint := "The add-on gotwjs runs the plugin that is installed."
	if name == flowbiteName {
		hint = "It uses the plugin itself if that is installed."
	}
	return func(options *Obj) (*PluginDef, error) {
		d, err := plugin(options)
		if err != nil {
			return nil, err
		}
		warnings := d.warnings
		d.warnings = func(config *Obj) []string {
			out := []string{fmt.Sprintf("This project has %s %s, but go4wind uses its own port of %s, so some styles can differ. %s", pkg, version, own, hint)}
			if warnings != nil {
				out = append(out, warnings(config)...)
			}
			return out
		}
		return d, nil
	}
}

var versionRe = lazyregexp.New(`(\d+)(?:\.(\d+))?`)

// invoke calls a function of a config file from Go.
func (r *jsRun) invoke(f any, args ...any) any {
	if r.depth == 0 {
		r.steps, r.level = 0, 0 // the limits are for one call: Watch calls them for hours
	}
	switch f := f.(type) {
	case *jsFunc:
		return f.m.call(f.fn, f, args)
	case ConfigFunc, ColorFunc:
		var o ColorOptions
		if len(args) > 0 {
			o = colorOptions(args[0])
		}
		v, _ := callColor(f, o)
		return v
	}
	fail("config: this function cannot be used here")
	return nil
}

// colorOptions reads what a config file calls a colour with.
func colorOptions(v any) (c ColorOptions) {
	o, _ := v.(*Obj)
	if v := o.lookup("opacityValue"); !isNullish(v) {
		c.OpacityValue = v
	}
	if v := o.lookup("opacityVariable"); !isNullish(v) {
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
		out := make([]any, len(items))
		for i, e := range items {
			out[i] = r.convert(e, api, depth+1)
		}
		return out
	case *Obj:
		out := NewObj()
		for k, e := range x.All() {
			out.Set(k, r.convert(e, api, depth+1))
		}
		return out
	case *jsExports:
		x.whole()
	case *jsMap, *jsIter:
		fail("config: a Set, Map or iterator is where Tailwind needs a list or an object")
	case *jsHost:
		if x == r.env {
			fail("config: all of process.env can't be a value, only process.env.NODE_ENV")
		}
	case *jsFunc, *jsNative:
		if !api {
			return ConfigFunc(func(a *FuncArgs) any { return r.value(r.invoke(x, r.funcArgs(a)...)) })
		}
		if n, ok := x.(*jsNative); ok && n.f != nil {
			return n.f
		}
		return JSFunc(func(args ...any) any {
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
	out := NewObj()
	for k, v := range o.All() {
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
				switch p := p.(type) {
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
		if containsItself(v, map[any]bool{identity(o): true}) {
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
			options, _ := c.lookup("options").(*Obj)
			noFunctions(k+".extract", c.lookup("extract"))
			noFunctions(k+".transform", c.lookup("transform"))
			noFunctions(k+".options.defaultExtractor", options.lookup("defaultExtractor"))
			noFunctions(k+".options.extractors", options.lookup("extractors"))
		case "darkMode": // a function in it is one for addVariant()
			out.Set(k, r.toGo(v))
			continue
		}
		out.Set(k, r.value(v))
	}
	return out
}

// noFunctions refuses functions in v, which work on the text of the content.
func noFunctions(name string, v any) {
	switch v := v.(type) {
	case *jsFunc:
		v.m.unsupported(v.fn, name)
	case *Obj, *jsList, []any:
		for _, kv := range forIn(v) {
			noFunctions(name, kv.v)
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
func containsItself(v any, around map[any]bool) bool {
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
			if containsItself(kv.v, around) {
				return true
			}
		}
	}
	return false
}

// plugin converts an entry of plugins. Tailwind 3 calls a function and what an
// object has as its handler. Anything else adds nothing there, the name of a
// package too, but undefined and null are errors.
func (r *jsRun) plugin(v any) any {
	switch p := v.(type) {
	case *jsFunc:
		return r.pluginDef(p.m, p.fn, p, nil)
	case *jsNamedPlugin:
		d, err := p.make(nil)
		if err != nil {
			fail("config: %v", err)
		}
		return d
	case *jsPluginWithOptions:
		return p.make(p.m, p.at, nil)
	case *Obj:
		if h, ok := p.lookup("handler").(*jsFunc); ok {
			return r.pluginDef(h.m, h.fn, h, p.lookup("config"))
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
		if config, ok := p.lookup("config").(*Obj); ok && !p.Has("handler") {
			return &PluginDef{Config: r.config(config)}
		}
		if p.lookup("handler") != nil {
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

func (c *jsCall) path() string {
	p, ok := c.arg(0).(string)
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
		o.Set("postcss", unsupportedObject("postcss", "parse", "root", "rule", "atRule", "decl", "comment", "list"))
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
		args := make([]any, len(c.args))
		for i, a := range c.args {
			args[i] = r.toGo(a)
		}
		return r.fromGo(f(args...))
	}}
}

// fromGo is what a config file gets for a value of the plugin API: functions
// and CSS nodes in it become ones that a config file can use. Working on the
// nodes themselves needs an engine.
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
		return unsupportedObject("container", "append", "each", "prepend", "walk", "walkAtRules", "walkDecls", "walkRules"), true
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

// unsupportedObject stands for an object of PostCSS: naming it is fine,
// calling its methods is not.
func unsupportedObject(name string, methods ...string) *Obj {
	o := NewObj()
	for _, k := range methods {
		o.Set(k, &jsNative{name: k, call: func(c *jsCall) any {
			c.m.unsupported(c.at, name+"."+k+"()")
			return nil
		}})
	}
	return o
}
