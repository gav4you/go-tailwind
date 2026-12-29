package tailwind

// NewPluginAPI makes the API for plugins from functions with the names that they
// have in JavaScript, such as addUtilities and theme, each a [JSFunc], and from the
// colors that tailwindcss/colors has. warn gets what a plugin in JavaScript writes with
// console.warn and console.error. Package tailwind4 calls plugins with it, so that the
// same ones work with both versions of Tailwind.
func NewPluginAPI(functions, colors *Obj, warn func(string)) *PluginAPI {
	return &PluginAPI{functions: functions, colors: colors, warn: warn}
}

// SetPlaces says where the plugins that run with the API can change something. All of a
// stylesheet get the same.
func (a *PluginAPI) SetPlaces(p *Places) { a.places = p }

// Simplify replaces the object that o has at key by its property of. Tailwind 4 does that with a
// screen { min: "640px" }, in the object that the config has. If o is from a config in JavaScript,
// Simplify changes the config's object too, for all that have it. It returns false for others,
// which it leaves as they are.
func (o *Obj) Simplify(key, of string) bool {
	if o.run == 0 || o.twin == nil || o.twin.js != nil {
		return false
	}
	places := []*Obj{o, o.twin}
	if o.twin.outside { // see Twins.follow
		places, o.twin.stale = places[:1], true
	}
	for _, o := range places {
		v, _ := o.lookup(key).(*Obj)
		o.set(key, v.lookup(of))
	}
	return true
}

// color returns a colour of tailwindcss/colors.
func (a *PluginAPI) color(name, shade string) string {
	colors := a.colors
	if colors == nil {
		colors = loadDefaults().colors
	}
	shades, _ := colors.lookup(name).(*Obj)
	return jsString(shades.lookup(shade))
}

// call calls one of the functions of another engine.
func (a *PluginAPI) call(name string, args ...any) any {
	f, ok := a.functions.lookup(name).(JSFunc)
	if !ok {
		fail("Tailwind 4 has no function %s() for plugins", name)
	}
	return withoutNull(f(args...))
}

// withoutNull returns a value as this package has it: null is nil.
func withoutNull(v any) any {
	switch x := v.(type) {
	case Null:
		return nil
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = withoutNull(e)
		}
		return out
	case *Obj:
		out := NewObj()
		for k, e := range x.All() {
			out.Set(k, withoutNull(e))
		}
		return out
	}
	return v
}

// styleValue is a value with styles as one of JavaScript.
func styleValue(styles any) any {
	objects, ok := styles.([]*Obj)
	if !ok {
		return goValue(styles)
	}
	list := make([]any, 0, len(objects))
	for _, o := range objects {
		if o != nil {
			list = append(list, o)
		}
	}
	return list
}

func (a *PluginAPI) callMatch(layer string, utils []NamedUtility, mo MatchOptions) {
	functions := NewObj()
	for _, u := range utils {
		functions.Set(u.Name, JSFunc(func(args ...any) any {
			args = append(args, nil, nil)
			extra, _ := args[1].(*Obj)
			return styleValue(u.Fn(args[0], withoutNull(extra.lookup("modifier"))))
		}))
	}
	options := NewObj()
	if mo.Values != nil {
		options.Set("values", mo.Values)
	}
	if len(mo.Types) > 0 {
		types := make([]any, len(mo.Types))
		for i, t := range mo.Types {
			types[i] = t.Type
		}
		options.Set("type", types)
	}
	if mo.SupportsNegativeValues {
		options.Set("supportsNegativeValues", true)
	}
	if mo.Modifiers != nil {
		options.Set("modifiers", mo.Modifiers)
	}
	name := "matchUtilities"
	if layer == "components" {
		name = "matchComponents"
	}
	a.call(name, functions, options)
}

func (a *PluginAPI) callVariant(name string, formats []string) {
	list := make([]any, len(formats))
	for i, format := range formats {
		list[i] = format
	}
	a.call("addVariant", name, list)
}

func (a *PluginAPI) callMatchVariant(name string, fn func(value any, modifier any, v *VariantCtx) (string, []string, bool), opts *VariantOptions) {
	options := NewObj()
	if opts.Values != nil {
		options.Set("values", opts.Values)
	}
	if opts.Sort != nil {
		side := func(v any) VariantValue {
			o, _ := v.(*Obj)
			return VariantValue{withoutNull(o.lookup("value")), withoutNull(o.lookup("modifier"))}
		}
		options.Set("sort", JSFunc(func(args ...any) any { return float64(opts.Sort(side(args[0]), side(args[1]))) }))
	}
	a.call("matchVariant", name, JSFunc(func(args ...any) any {
		extra, _ := args[1].(*Obj)
		format, list, _ := fn(args[0], withoutNull(extra.lookup("modifier")), nil)
		if list == nil {
			return format
		}
		formats := make([]any, len(list))
		for i, format := range list {
			formats[i] = format
		}
		return formats
	}), options)
}
