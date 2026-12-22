package tailwind

// What the functions of a config file can use: plugin() and the plugin API,
// theme() and the helpers of a theme section. Also the conversion of what a
// config file evaluates to into the values ResolveConfig takes.

import "github.com/gav4you/go-tailwind/internal/jsread"

type (
	// jsNamedPlugin is a plugin ported to Go, as its module exports it.
	jsNamedPlugin struct{ name string }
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
		m.fail(at, "the plugin is not a function")
	}
	if !isNullish(config) {
		o, ok := config.(*Obj)
		if !ok {
			m.fail(at, "the plugin's config is not an object")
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

func (m *jsModule) namedPlugin(at jsread.Node, name string, args []any) any {
	if name == lineClampPlugin {
		return name // ResolveConfig has a warning for it
	}
	var options *Obj
	if len(args) > 0 && !isNullish(args[0]) {
		o, ok := m.run.value(args[0]).(*Obj)
		if !ok {
			m.fail(at, "the options of %s are not an object", name)
		}
		options = o
	}
	d, err := NewPlugin(name, options)
	if err != nil {
		m.fail(at, "%s: %v", name, err)
	}
	return d
}

// invoke calls a function of a config file from Go.
func (r *jsRun) invoke(f any, args ...any) any {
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
func (r *jsRun) value(v any) any { return r.convert(v, 0) }

func (r *jsRun) convert(v any, depth int) any {
	if depth > maxConfigDepth {
		fail("config: a value contains itself")
	}
	switch x := v.(type) {
	case jsread.Null:
		return nil
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = r.convert(e, depth+1)
		}
		return out
	case *Obj:
		out := NewObj()
		for k, e := range x.All() {
			out.Set(k, r.convert(e, depth+1))
		}
		return out
	case *jsFunc, *jsNative:
		return ConfigFunc(func(a *FuncArgs) any { return r.value(r.invoke(x, r.funcArgs(a)...)) })
	}
	return v
}

// config converts a config object, whose plugins, presets and content hold
// other things than values.
func (r *jsRun) config(o *Obj) *Obj {
	out := NewObj()
	for k, v := range o.All() {
		switch k {
		case "plugins":
			list, ok := v.([]any)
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
			list, ok := v.([]any)
			if !ok {
				break
			}
			presets := make([]any, len(list))
			for i, p := range list {
				switch p := p.(type) {
				case *Obj:
					presets[i] = r.config(p)
				case *jsFunc:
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
		case "content", "purge":
			if c, ok := v.(*Obj); ok {
				for _, name := range []string{"extract", "transform"} {
					fns := []any{c.lookup(name)}
					for _, kv := range forIn(c.lookup(name)) {
						fns = append(fns, kv.v)
					}
					for _, f := range fns {
						if f, ok := f.(*jsFunc); ok {
							f.m.unsupported(f.fn, k+"."+name)
						}
					}
				}
			}
		}
		if containsItself(v, map[any]bool{identity(o): true}) {
			if configKeys[k] {
				fail("config: %s contains itself, which Tailwind can't read either (an object that a file exports by name and also as its default gets a property with that name: itself)", k)
			}
			// So does the config itself in `export const config = {...};
			// export default config`, where nothing reads it.
			continue
		}
		out.Set(k, r.value(v))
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

// containsItself reports whether v holds one of the objects around it.
func containsItself(v any, around map[any]bool) bool {
	key := identity(v)
	if key == nil {
		return false
	}
	if around[key] {
		return true
	}
	around[key] = true
	defer delete(around, key)
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			if containsItself(e, around) {
				return true
			}
		}
	case *Obj:
		for _, e := range x.All() {
			if containsItself(e, around) {
				return true
			}
		}
	}
	return false
}

func (r *jsRun) plugin(v any) any {
	switch p := v.(type) {
	case *jsFunc:
		return r.pluginDef(p.m, p.fn, p, nil)
	case *jsNamedPlugin:
		if p.name == lineClampPlugin {
			return p.name
		}
		d, err := NewPlugin(p.name, nil)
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
	return r.value(v)
}

// ---- what functions receive ----

// funcArgs is what Tailwind calls a function in a theme with.
func (r *jsRun) funcArgs(a *FuncArgs) []any {
	if a.Theme == nil {
		o := NewObj()
		if a.OpacityVariable != "" {
			o.Set("opacityVariable", a.OpacityVariable)
		}
		if a.OpacityValue != nil {
			o.Set("opacityValue", a.OpacityValue)
		}
		return []any{o}
	}
	utils := NewObj(
		"colors", loadDefaults().colors,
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
		c.m.fail(c.at, "%s() needs a path", c.name)
	}
	return p
}

// styles returns an argument as style objects.
func (c *jsCall) styles(i int) []*Obj {
	var out []*Obj
	var add func(v any)
	add = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				add(e)
			}
		case *Obj:
			out = append(out, x)
		default:
			c.m.fail(c.at, "%s() needs an object with styles", c.name)
		}
	}
	add(c.value(i))
	return out
}

// options returns an argument that holds options; a list is Tailwind 2's
// way of naming variants, which Tailwind 3 ignores.
func (c *jsCall) options(i int) *Obj {
	o, _ := c.arg(i).(*Obj)
	return o
}

func (o *Obj) flag(key string, def bool) bool {
	if v, ok := o.Get(key); ok {
		return truthy(v)
	}
	return def
}

// pluginAPI is the object a plugin function is called with.
func (r *jsRun) pluginAPI(api *PluginAPI) *Obj {
	o := NewObj()
	add := func(name string, call func(c *jsCall) any) { o.Set(name, &jsNative{name: name, call: call}) }

	add("theme", func(c *jsCall) any { return api.Theme(c.path(), r.value(c.arg(1))) })
	add("config", func(c *jsCall) any {
		if isNullish(c.arg(0)) {
			return api.ConfigValue("", nil)
		}
		return api.ConfigValue(c.path(), c.arg(1))
	})
	add("corePlugins", func(c *jsCall) any { return api.corePluginEnabled(c.path()) })
	add("variants", func(c *jsCall) any { return []any{} })
	add("e", func(c *jsCall) any { return escapeClassName(c.m.str(c.at, c.arg(0))) })
	add("prefix", func(c *jsCall) any { return api.Prefix(c.m.str(c.at, c.arg(0))) })

	add("addBase", func(c *jsCall) any { api.AddBase(c.styles(0)); return nil })
	add("addComponents", func(c *jsCall) any {
		opts := c.options(1)
		api.AddComponents(c.styles(0), &UtilOptions{
			RespectPrefix:    opts.flag("respectPrefix", true),
			RespectImportant: opts.flag("respectImportant", false),
			PreserveSource:   opts.flag("preserveSource", false),
		})
		return nil
	})
	add("addUtilities", func(c *jsCall) any {
		opts := c.options(1)
		api.AddUtilities(c.styles(0), &UtilOptions{
			RespectPrefix:    opts.flag("respectPrefix", true),
			RespectImportant: opts.flag("respectImportant", true),
			PreserveSource:   opts.flag("preserveSource", false),
		})
		return nil
	})
	match := func(layer string, respectImportant bool) func(c *jsCall) any {
		return func(c *jsCall) any {
			var utils []NamedUtility
			for _, kv := range forIn(c.arg(0)) {
				utils = append(utils, NamedUtility{kv.k, r.utility(c, api, kv.v)})
			}
			opts := c.options(1)
			mo := MatchOptions{
				Types:                  utilityTypes(r.value(opts.lookup("type"))),
				SupportsNegativeValues: opts.flag("supportsNegativeValues", false),
				NoRespectPrefix:        !opts.flag("respectPrefix", true),
			}
			mo.Values, _ = r.value(opts.lookup("values")).(*Obj)
			switch m := r.value(opts.lookup("modifiers")).(type) {
			case string:
				mo.Modifiers = m
			case *Obj:
				mo.Modifiers = m
			}
			api.matchLayer(layer, utils, mo, opts.flag("respectImportant", respectImportant))
			return nil
		}
	}
	add("matchUtilities", match("utilities", true))
	add("matchComponents", match("components", false))

	add("addVariant", func(c *jsCall) any {
		name, defs := c.path(), []any{c.arg(1)}
		if l, ok := defs[0].([]any); ok {
			defs = l
		}
		var fns []VariantFunc
		for _, d := range defs {
			switch d := d.(type) {
			case string:
				c.checkVariant(name, d)
				fns = append(fns, fixedFormat(d))
			case *jsFunc:
				fns = append(fns, func(v *VariantCtx) (string, []string, bool) {
					return c.variantResult(name, r.invoke(d, r.variantAPI(v)))
				})
			default:
				c.m.fail(c.at, "the variant %q is neither a string nor a function", name)
			}
		}
		if len(forIn(c.arg(2))) > 0 {
			c.m.unsupported(c.at, "addVariant with options")
		}
		api.AddVariantFunc(name, nil, fns...)
		return nil
	})
	add("matchVariant", func(c *jsCall) any {
		name, fn := c.path(), c.arg(1)
		if !isFunction(fn) {
			c.m.fail(c.at, "matchVariant() needs a function")
		}
		opts := c.options(2)
		vo := &VariantOptions{}
		vo.Values, _ = r.value(opts.lookup("values")).(*Obj)
		if sort := opts.lookup("sort"); sort != nil {
			side := func(a sortArg) *Obj { return NewObj("value", a.value, "modifier", nullable(a.modifier)) }
			vo.Sort = func(a, b sortArg) int {
				switch d := c.m.num(c.at, r.invoke(sort, side(a), side(b))); {
				case d < 0:
					return -1
				case d > 0:
					return 1
				case d == 0:
					return 0
				}
				return sortNaN
			}
		}
		api.MatchVariant(name, func(value, modifier any, v *VariantCtx) (string, []string, bool) {
			extra := r.variantAPI(v)
			extra.Set("modifier", nullable(modifier))
			return c.variantResult(name, r.invoke(fn, value, extra))
		}, vo)
		return nil
	})
	o.Set("postcss", unsupportedObject("postcss", "parse", "root", "rule", "atRule", "decl", "comment", "list"))
	return o
}

func nullable(v any) any {
	if v == nil {
		return jsread.Null{}
	}
	return v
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

func utilityTypes(v any) []TypeSpec {
	var out []TypeSpec
	list, ok := v.([]any)
	if !ok {
		list = []any{v}
	}
	for _, t := range list {
		switch t := t.(type) {
		case string:
			out = append(out, TypeSpec{Type: t})
		case []any: // ["color", { preferOnConflict: true }]
			if len(t) == 0 {
				continue
			}
			spec := TypeSpec{Type: jsString(t[0])}
			if len(t) > 1 {
				o, _ := t[1].(*Obj)
				spec.PreferOnConflict = o.flag("preferOnConflict", false)
			}
			out = append(out, spec)
		}
	}
	return out
}

func (r *jsRun) utility(c *jsCall, api *PluginAPI, fn any) UtilityFn {
	if !isFunction(fn) {
		c.m.fail(c.at, "%s() needs functions", c.name)
	}
	return func(value, modifier any) []*Obj {
		args := []any{value}
		if api.ctx.cfg.flagEnabled("generalizedModifiers") {
			args = append(args, NewObj("modifier", nullable(modifier)))
		}
		var out []*Obj
		ret := r.value(r.invoke(fn, args...))
		list, ok := ret.([]any)
		if !ok {
			list = []any{ret}
		}
		for _, v := range list {
			if o, ok := v.(*Obj); ok {
				out = append(out, o)
			} else if truthy(v) {
				c.m.fail(c.at, "a function of %s() returned something else than styles", c.name)
			}
		}
		return out
	}
}

func (c *jsCall) checkVariant(name, format string) {
	if !isValidVariantFormatString(format) {
		c.m.fail(c.at, "Your custom variant `%s` has an invalid format string. Make sure it's an at-rule or contains a `&` placeholder.", name)
	}
}

func (c *jsCall) variantResult(name string, v any) (format string, list []string, skip bool) {
	switch x := v.(type) {
	case jsread.Null:
		return "", nil, true
	case string:
		if x != "" {
			c.checkVariant(name, x)
		}
		return x, nil, false
	case []any:
		list = []string{}
		for _, e := range x {
			if s, ok := e.(string); ok {
				list = append(list, s)
			}
		}
		return "", list, false
	}
	return "", nil, false
}

// variantAPI is what a variant function is called with.
func (r *jsRun) variantAPI(v *VariantCtx) *Obj {
	container := unsupportedObject("container", "append", "each", "prepend", "walk", "walkAtRules", "walkDecls", "walkRules")
	return NewObj(
		"modifySelectors", &jsNative{name: "modifySelectors", call: func(c *jsCall) any {
			v.modifySelectors(func(className, selector string) string {
				return c.m.str(c.at, r.invoke(c.arg(0), NewObj("className", className, "selector", selector)))
			})
			return container
		}},
		"container", container,
		"separator", v.api.ctx.cfg.Separator,
	)
}

// modifySelectors rewrites the selectors of the rules being varied, like
// JavaScript's modifySelectors(({ className, selector }) => ...).
func (v *VariantCtx) modifySelectors(fn func(className, selector string) string) {
	for _, r := range v.Container().Nodes {
		if r.Type != RuleNode {
			continue
		}
		var sels []string
		for _, s := range r.Selectors() {
			class := ""
			for _, n := range parseSelector(s).sels[0].nodes {
				if n.kind == selClass {
					class = n.value
				}
			}
			sels = append(sels, fn(class, s))
		}
		r.Selector = joinSelectors(r.Selector, sels)
	}
}
