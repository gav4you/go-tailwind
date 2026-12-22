package tailwind

// Tailwind's plugin API as plugins written in JavaScript get it: the port of
// buildPluginApi (src/lib/setupContextUtils.js) for values that come from
// JavaScript. The reader for plain configs uses it (jsapi.go), and so does the
// jsconfig module, which runs plugins in a JavaScript engine.

import (
	"strings"

	"github.com/gav4you/go-tailwind/internal/jsread"
)

// JSFunc is a function of a JavaScript engine that this package calls, or one
// that it gives to JavaScript. Arguments and results are values as in a config
// (see ResolveConfig), with JavaScript's functions as JSFunc and PostCSS's nodes
// as *Node. undefined is nil; so is null, except that an argument or a result
// that is null itself is Null{}.
type JSFunc func(args ...any) any

// Null is JavaScript's null where that is something else than undefined.
type Null = jsread.Null

// JS returns the functions of the plugin API by name (addUtilities, theme,
// ...) for a plugin that runs in a JavaScript engine. Each value is a JSFunc.
// A wrong call panics with a *BuildError.
func (a *PluginAPI) JS() *Obj {
	o := NewObj()
	add := func(name string, f func(args jsArgs) any) {
		o.Set(name, JSFunc(func(args ...any) any { return f(jsArgs{name, args}) }))
	}
	add("prefix", func(args jsArgs) any { return a.Prefix(args.str(0)) })
	add("e", func(args jsArgs) any { return escapeClassName(args.str(0)) })
	add("config", func(args jsArgs) any {
		if !truthy(args.at(0)) {
			return a.configValue(nil, nil)
		}
		return a.configValue(args.path(func(p string) []string { return strings.Split(p, ".") }), fromJS(args.at(1)))
	})
	add("theme", func(args jsArgs) any { return a.theme(args.path(toPath), fromJS(args.at(1))) })
	add("corePlugins", func(args jsArgs) any { return a.corePluginEnabled(args.str(0)) })
	add("variants", func(jsArgs) any { return []any{} })

	add("addBase", func(args jsArgs) any { a.AddBase(args.styles()...); return nil })
	add("addDefaults", func(args jsArgs) any {
		decls, ok := fromJS(args.at(1)).(*Obj)
		if !ok {
			fail("addDefaults() needs a group and an object")
		}
		a.AddDefaults(args.str(0), decls)
		return nil
	})
	add("addComponents", func(args jsArgs) any {
		a.addStyles(args, a.AddComponents, false)
		return nil
	})
	add("addUtilities", func(args jsArgs) any {
		a.addStyles(args, a.AddUtilities, true)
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

func (a *PluginAPI) addStyles(args jsArgs, add func(any, *UtilOptions), respectImportant bool) {
	opts := args.options(1)
	for _, s := range args.styles() {
		add(s, &UtilOptions{
			RespectPrefix:    opts.flag("respectPrefix", true),
			RespectImportant: opts.flag("respectImportant", respectImportant),
			PreserveSource:   opts.flag("preserveSource", false),
		})
	}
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
	mo.Values, _ = fromJS(opts.lookup("values")).(*Obj)
	switch m := fromJS(opts.lookup("modifiers")).(type) {
	case string:
		mo.Modifiers = m
	case *Obj:
		mo.Modifiers = m
	}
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
	if len(forIn(args.at(2))) > 0 {
		fail("addVariant() with options is not supported")
	}
	var fns []VariantFunc
	for _, d := range defs {
		switch d := d.(type) {
		case string:
			checkVariantFormat(name, d)
			fns = append(fns, fixedFormat(d))
		case JSFunc:
			fns = append(fns, func(v *VariantCtx) (string, []string, bool) {
				return variantResult(name, d(v.js()))
			})
		default:
			fail("the variant %q is neither a string nor a function", name)
		}
	}
	a.AddVariantFunc(name, nil, fns...)
}

func (a *PluginAPI) matchVariantJS(args jsArgs) {
	name := args.str(0)
	f, ok := args.at(1).(JSFunc)
	if !ok {
		fail("matchVariant() needs a function")
	}
	opts := args.options(2)
	vo := &VariantOptions{}
	vo.Values, _ = fromJS(opts.lookup("values")).(*Obj)
	if sort, ok := opts.lookup("sort").(JSFunc); ok {
		side := func(a sortArg) *Obj { return NewObj("value", a.value, "modifier", nullable(a.modifier)) }
		vo.Sort = func(a, b sortArg) int {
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
		extra.Set("container", v.Container())
		return variantResult(name, f(value, extra))
	}, vo)
}

func checkVariantFormat(name, format string) {
	if !isValidVariantFormatString(format) {
		fail("Your custom variant `%s` has an invalid format string. Make sure it's an at-rule or contains a `&` placeholder.", name)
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

// js is what a variant function in JavaScript is called with.
func (v *VariantCtx) js() *Obj {
	return NewObj(
		"modifySelectors", JSFunc(func(args ...any) any {
			f, ok := jsArgs{"modifySelectors", args}.at(0).(JSFunc)
			if !ok {
				fail("modifySelectors() needs a function")
			}
			v.modifySelectors(func(className, selector string) string {
				return jsString(fromJS(f(NewObj("className", className, "selector", selector))))
			})
			return v.Container()
		}),
		"container", v.Container(),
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

// styles returns the first argument as style objects or CSS nodes.
func (a jsArgs) styles() []any {
	var out []any
	var add func(v any)
	add = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				add(e)
			}
		case *Obj, *Node:
			out = append(out, x)
		default:
			fail("%s() needs an object with styles", a.name)
		}
	}
	add(fromJS(a.at(0)))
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
	case JSFunc:
		return ConfigFunc(func(a *FuncArgs) any { return fromJS(x(a.colorArgs())) })
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = fromJS(e)
		}
		return out
	case *Obj:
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
