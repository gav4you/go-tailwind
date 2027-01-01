package tailwind

// Tailwind's plugin API as plugins written in JavaScript get it: the port of
// buildPluginApi (src/lib/setupContextUtils.js) for values that come from
// JavaScript. The reader for plain configs uses it (jsapi.go), and so does the
// jsconfig module, which runs plugins in a JavaScript engine.

import (
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
)

// JSFunc is a function of a JavaScript engine that this package calls, or one
// that it gives to JavaScript. Arguments and results are values as in a config
// (see [ResolveConfig]), with JavaScript's functions as JSFunc and PostCSS's nodes
// as [*Node]. undefined is nil; so is null, except that an argument or a result
// that is null itself is Null{}. A variant's function gets its [*VariantCtx].
type JSFunc func(args ...any) any

// WithDefault calls f, which is theme() or config() of the plugin API, with a path and a default
// value that is an object in JavaScript, or null. If nothing is there, a plugin gets that same
// object back, which it can change or compare: then own is true. But theme() makes a text of some
// lists, and calls a function, so it can be v all the same. like is a []any for a list, a JSFunc
// for a function, and nil for the rest, and def gives the value itself.
func WithDefault(f JSFunc, path, like any, def func() any) (v any, own bool) {
	missing := new(jsMissing)
	if v = f(path, missing); v != any(missing) {
		return v, false
	}
	switch like.(type) {
	case []any:
		_, own = f(path, []any{"", ""}).([]any)
	case JSFunc:
		own = isFunction(f(path, JSFunc(func(...any) any { return nil })))
	default:
		own = true
	}
	if own {
		return nil, true
	}
	return f(path, def()), false
}

// jsMissing stands for a value that is not there. It has a size, so each one has its own place.
type jsMissing struct{ _ byte }

// JSLazy is a property of an argument that is worked out when it is read.
type JSLazy func() any

// Null is JavaScript's null where that is something else than undefined.
type Null = jsread.Null

// JS returns the functions of the plugin API by name (addUtilities, theme,
// ...) for a plugin that runs in a JavaScript engine. Each value is a [JSFunc].
// A wrong call panics with a [*BuildError].
func (a *PluginAPI) JS() *Obj {
	if a.functions != nil {
		return a.functions
	}
	o := NewObj()
	add := func(name string, f func(args jsArgs) any) {
		o.Set(name, JSFunc(func(args ...any) any {
			if a.added != nil && (strings.HasPrefix(name, "add") || strings.HasPrefix(name, "match")) {
				*a.added = append(*a.added, func(js *Obj) { js.lookup(name).(JSFunc)(args...) })
			}
			return f(jsArgs{name, args})
		}))
	}
	add("prefix", func(args jsArgs) any { return a.Prefix(args.str(0)) })
	add("e", func(args jsArgs) any { return escapeClassName(args.str(0)) })
	add("config", func(args jsArgs) any {
		config := a.ctx.cfg.JS()
		if !truthy(args.at(0)) {
			return config
		}
		if v, _ := lookupPath(config, args.path(func(p string) []string { return strings.Split(p, ".") })); v != nil {
			return v
		}
		return fromJS(args.at(1))
	})
	add("theme", func(args jsArgs) any { return a.theme(args.path(toPath), fromJS(args.at(1))) })
	add("corePlugins", func(args jsArgs) any { return a.corePluginEnabled(args.str(0)) })
	add("variants", func(jsArgs) any { return makeList(0) })

	add("addBase", func(args jsArgs) any {
		for _, s := range args.styles() {
			if f, ok := s.(JSFunc); ok {
				a.addFunction("base", f, &UtilOptions{})
			} else {
				a.AddBase(s)
			}
		}
		return nil
	})
	add("addDefaults", func(args jsArgs) any {
		decls, ok := fromJS(args.at(1)).(*Obj)
		if !ok {
			fail("addDefaults() needs a group and an object")
		}
		a.AddDefaults(args.str(0), decls)
		return nil
	})
	add("addComponents", func(args jsArgs) any {
		a.addStyles(args, "components", a.AddComponents, false)
		return nil
	})
	add("addUtilities", func(args jsArgs) any {
		a.addStyles(args, "utilities", a.AddUtilities, true)
		return nil
	})
	add("matchUtilities", func(args jsArgs) any {
		a.matchJS(args, "utilities", true)
		return nil
	})
	add("matchComponents", func(args jsArgs) any {
		a.matchJS(args, "components", false)
		return nil
	})
	add("addVariant", func(args jsArgs) any { a.addVariantJS(args); return nil })
	add("matchVariant", func(args jsArgs) any { a.matchVariantJS(args); return nil })
	return o
}

func (a *PluginAPI) addStyles(args jsArgs, layer string, add func(any, *UtilOptions), respectImportant bool) {
	opts := args.options(1)
	for _, s := range args.styles() {
		options := &UtilOptions{
			RespectPrefix:    opts.flag("respectPrefix", true),
			RespectImportant: opts.flag("respectImportant", respectImportant),
			preserveSource:   opts.flag("preserveSource", false),
		}
		if f, ok := s.(JSFunc); ok {
			a.addFunction(layer, f, options)
		} else {
			add(s, options)
		}
	}
}

// addFunction adds a function in place of styles, as in addBase((theme) => ({ … })). It
// can't know its classes, so what it returns is always in the stylesheet. Tailwind calls it as
// one of its own that make styles, with a modifier in place of theme.
func (a *PluginAPI) addFunction(layer string, f JSFunc, options *UtilOptions) {
	if layer != "base" {
		a.ctx.classList = append(a.ctx.classList, classEntry{name: notOnDemand})
	}
	a.ctx.addEntry(notOnDemand, &pluginEntry{
		sort: a.ctx.offs.create(layer), layer: layer, options: options,
		fn: func(modifier string, isOnlyPlugin bool) (out []*Obj) {
			result := f(modifier, NewObj("isOnlyPlugin", isOnlyPlugin))
			list, ok := result.([]any)
			if !ok {
				list = []any{result}
			}
			for _, v := range list {
				if tuple, ok := v.([]any); ok && len(tuple) == 1 {
					v = tuple[0]
				}
				styles, ok := fromJS(v).(*Obj)
				if !ok {
					fail("the function for the layer %s returned something else than styles", layer)
				}
				out = append(out, styles)
			}
			return out
		},
	})
}

func (a *PluginAPI) matchJS(args jsArgs, layer string, respectImportant bool) {
	opts := args.options(1)
	var utils []NamedUtility
	for _, kv := range forIn(args.at(0)) {
		f, ok := kv.v.(JSFunc)
		if !ok {
			fail("%s() needs functions", args.name)
		}
		utils = append(utils, NamedUtility{kv.k, a.utilityJS(args.name, kv.k, f)})
	}
	mo := MatchOptions{
		Types:                  utilityTypes(opts.lookup("type")),
		SupportsNegativeValues: opts.flag("supportsNegativeValues", false),
		NoRespectPrefix:        !opts.flag("respectPrefix", true),
	}
	mo.Values = a.values(fromJS(opts.lookup("values")))
	mo.Modifiers = modifiers(fromJS(opts.lookup("modifiers")))
	a.matchLayer(layer, utils, mo, opts.flag("respectImportant", respectImportant))
}

// utilityJS is a function given to matchUtilities() as one for the engine.
func (a *PluginAPI) utilityJS(match, name string, f JSFunc) UtilityFn {
	return func(value, modifier any) []*Obj {
		args := []any{value}
		if a.ctx.cfg.flagEnabled("generalizedModifiers") {
			args = append(args, NewObj("modifier", nullable(modifier)))
		}
		var out []*Obj
		ret := fromJS(f(args...))
		list, ok := ret.([]any)
		if !ok {
			list = []any{ret}
		}
		for _, v := range list {
			if o, ok := v.(*Obj); ok {
				out = append(out, o)
			} else if truthy(v) {
				fail("the function for %q in %s() returned something else than styles", name, match)
			}
		}
		return out
	}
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

func (a *PluginAPI) addVariantJS(args jsArgs) {
	name, defs := args.str(0), []any{args.at(1)}
	if l, ok := defs[0].([]any); ok {
		defs = l
	}
	opts := args.options(2)
	if opts.lookup("sort") != nil {
		fail("addVariant() with the option sort is not supported")
	}
	var fns []VariantFunc
	for _, d := range defs {
		switch d := d.(type) {
		case string:
			checkVariantFormat(name, d)
			fns = append(fns, fixedFormat(d))
		case JSFunc:
			fns = append(fns, func(v *VariantCtx) (string, []string, bool) {
				return variantResult(name, d(v))
			})
		default:
			fail("the variant %q is neither a string nor a function", name)
		}
	}
	a.addVariantFuncs(name, &VariantOptions{before: variantsBefore(opts)}, fns)
}

// variantsBefore reads the option before: the name of a variant, or a list.
func variantsBefore(opts *Obj) (names []string) {
	switch x := opts.lookup("before").(type) {
	case nil:
	case []any:
		for _, name := range x {
			names = append(names, jsString(name))
		}
	default:
		names = []string{jsString(x)}
	}
	return names
}

func (a *PluginAPI) matchVariantJS(args jsArgs) {
	name := args.str(0)
	f, ok := args.at(1).(JSFunc)
	if !ok {
		fail("matchVariant() needs a function")
	}
	opts := args.options(2)
	vo := &VariantOptions{before: variantsBefore(opts)}
	vo.Values = objOf(opts.lookup("values"))
	if sort, ok := opts.lookup("sort").(JSFunc); ok {
		side := func(a VariantValue) *Obj { return NewObj("value", a.Value, "modifier", nullable(a.Modifier)) }
		vo.Sort = func(a, b VariantValue) int {
			d, ok := sort(side(a), side(b)).(float64)
			switch {
			case ok && d < 0:
				return -1
			case ok && d > 0:
				return 1
			case ok && d == 0:
				return 0
			}
			return sortNaN
		}
	}
	a.MatchVariant(name, func(value, modifier any, v *VariantCtx) (string, []string, bool) {
		extra := NewObj()
		if a.ctx.cfg.flagEnabled("generalizedModifiers") {
			extra.Set("modifier", nullable(modifier))
		}
		extra.Set("container", JSLazy(func() any { return v.Container() }))
		return variantResult(name, f(value, extra))
	}, vo)
}

func checkVariantFormat(name, format string) {
	if !isValidVariantFormatString(format) {
		panic(&BuildError{Catchable: true, Msg: "Your custom variant `" + name + "` has an invalid format string. Make sure it's an at-rule or contains a `&` placeholder."})
	}
}

func variantResult(name string, v any) (format string, list []string, skip bool) {
	switch x := v.(type) {
	case Null:
		return "", nil, true
	case string:
		if x != "" {
			checkVariantFormat(name, x)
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

// js is what a variant function in a config file that is read is called with.
func (v *VariantCtx) js() *Obj {
	return NewObj(
		"modifySelectors", JSFunc(func(args ...any) any {
			f, ok := jsArgs{"modifySelectors", args}.at(0).(JSFunc)
			if !ok {
				fail("modifySelectors() needs a function")
			}
			for _, r := range v.Container().Nodes {
				if r.Type != RuleNode {
					continue
				}
				sels := r.selectors(v.api.ctx.postcss())
				for i, s := range sels {
					sels[i] = jsString(fromJS(f(NewObj("className", ClassOf(s), "selector", s))))
				}
				r.SetSelectors(sels)
			}
			return v.Container()
		}),
		"container", v.Container(),
		"separator", v.Separator(),
	)
}

// Separator is the separator of the config, ":" by default.
func (v *VariantCtx) Separator() string { return v.api.ctx.cfg.Separator }

// jsArgs are the arguments of a call from JavaScript.
type jsArgs struct {
	name string // the function called
	args []any
}

func (a jsArgs) at(i int) any {
	if i < len(a.args) {
		return a.args[i]
	}
	return nil
}

func (a jsArgs) str(i int) string {
	switch v := a.at(i).(type) {
	case string:
		return v
	case float64, bool:
		return jsString(v)
	}
	fail("%s() needs a string", a.name)
	return ""
}

// path returns the keys in the first argument: a path such as "colors.red",
// which split takes apart, or ["colors", "red"].
func (a jsArgs) path(split func(string) []string) []string {
	switch p := a.at(0).(type) {
	case string:
		return split(p)
	case []any:
		keys := make([]string, len(p))
		for i, k := range p {
			keys[i] = jsString(k)
		}
		return keys
	}
	fail("%s() needs a path", a.name)
	return nil
}

// styles returns the first argument as style objects, CSS nodes or functions.
func (a jsArgs) styles() []any {
	var out []any
	var add func(v any, level int)
	add = func(v any, level int) {
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				add(e, level+1)
			}
			return
		case *Obj:
			out = append(out, fromJS(x))
			return
		case *Node:
			out = append(out, x)
			return
		case JSFunc:
			if level < 2 {
				out = append(out, x)
				return
			}
		}
		fail("%s() needs an object with styles", a.name)
	}
	add(a.at(0), 0)
	return out
}

// options returns an argument that holds options. A list is Tailwind 2's way
// of naming variants, which Tailwind 3 ignores.
func (a jsArgs) options(i int) *Obj {
	o, _ := a.at(i).(*Obj)
	return o
}

func (o *Obj) flag(key string, def bool) bool {
	if v, ok := o.Get(key); ok {
		return truthy(v)
	}
	return def
}

func nullable(v any) any {
	if v == nil {
		return Null{}
	}
	return v
}

// fromJS makes a config value of one from JavaScript, where a function is a
// colour.
func fromJS(v any) any {
	switch x := v.(type) {
	case Null:
		return nil
	case jsLinked:
		return x.v
	case JSFunc:
		return ConfigFunc(func(a *FuncArgs) any {
			if a.own != nil {
				return a.own(x)
			}
			return fromJS(x(a.colorArgs()))
		})
	case []any:
		out := makeList(len(x))
		for i, e := range x {
			out[i] = fromJS(e)
		}
		return out
	case *Obj:
		if x.Len() == 0 { // with the package for npm it can stand for one that stays in Node
			return x
		}
		out := NewObj()
		for k, e := range x.All() {
			out.Set(k, fromJS(e))
		}
		return out
	}
	return v
}

// colorArgs is the object that a colour function in JavaScript is called with.
func (a *FuncArgs) colorArgs() *Obj {
	o := NewObj()
	if a.OpacityVariable != "" {
		o.Set("opacityVariable", a.OpacityVariable)
	}
	if a.OpacityValue != nil {
		o.Set("opacityValue", a.OpacityValue)
	}
	return o
}
