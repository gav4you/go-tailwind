package go4windjs

// Plugins as code that go4wind can read: the calls that they make to the plugin
// API. A function in such a call is written as what it returns, with the value
// and the modifier of a class in their places.

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/tailwind"
)

// apiCall is a call that a plugin makes to the plugin API.
type apiCall struct {
	name string
	args []goja.Value
	x    []any // the arguments as code; functions are still a *goja.Object
}

// plugin is a plugin as code.
func (g *migration) plugin(o *goja.Object) any {
	if isFunction(o) && isTrue(o.Get("__isOptionsFunction")) {
		f, _ := goja.AssertFunction(o)
		o = g.e.call(f).(*goja.Object)
	}
	from := o
	if f, ok := g.e.made[o]; ok {
		from = f
	}
	name, about := g.packageOf(from)
	if slices.Contains(tailwind.PluginNames(), name) {
		var x any = code(g.require(name))
		if options := o.Get("__options"); !isNullish(options) {
			x = call{g.require(name), list{g.value(options, inCall, 0)}}
		}
		if g.reads(g.style.text(x, "", 0), o, inPlugin) {
			return x
		}
	}
	def, ok := g.e.plugin(o).(*tailwind.PluginDef)
	if !ok {
		panic(errUnwritable)
	}
	config := object{}
	if c, ok := o.Get("config").(*goja.Object); ok && !isFunction(c) {
		config, _ = g.value(c, inConfig, 0).(object)
	}
	if def.Handler == nil {
		if len(config) == 0 {
			return object{} // it adds nothing
		}
		return object{{str("config"), config}}
	}
	calls, changes := g.record(def)
	defer func() { g.before = 0 }()
	var body []any
	for _, c := range calls {
		if x := g.apiCall(c); x != nil {
			body = append(body, x)
		}
	}
	var x any = g.pluginFunc(o, body)
	others, ok := g.others(x, g.reference(def.Handler, calls...))
	what := "the plugin"
	if name != "" {
		what = "the plugin " + name
	}
	if !ok {
		panic(errors.New(what + " does something that needs a JavaScript engine"))
	}
	if len(config) > 0 {
		x = call{g.require("tailwindcss/plugin"), list{x, config}}
	} else if g.typed {
		x = call{g.require("tailwindcss/plugin"), list{x}} // which has the types of the function's arguments
	}
	if about != "" && about != g.about {
		x = commented{about, x}
	}
	if len(others) > 0 {
		x = noted{what + " " + differ(others), x}
	}
	if changes {
		x = noted{what + " changes the theme or something else in the config, which the new one doesn't do", x}
	}
	return x
}

// differ says which classes get other CSS.
func differ(classes []string) string {
	short := slices.DeleteFunc(slices.Clone(classes), func(c string) bool {
		return strings.HasPrefix(c, "hover:") || strings.Contains(c, "!") || strings.Contains(c, "[--a:b]")
	})
	if len(short) == 0 {
		short = classes
	}
	some := strings.Join(short[:min(3, len(short))], ", ")
	switch n := len(short) - 3; {
	case n == 1:
		some += " and another one"
	case n > 1:
		some += fmt.Sprintf(" and %d more", n)
	}
	return "gives other CSS for " + some
}

// require is code for a module of Tailwind or a plugin: the name that the file
// has for it already, one that it gets when it is an ES module, or a call.
func (g *migration) require(name string) string {
	for i, st := range g.stmts {
		if st.removed || i >= g.at && st.kind != hoisted {
			continue
		}
		for _, s := range st.Stmts {
			switch d := s.(type) {
			case *jsread.Import:
				if strings.TrimSuffix(d.From, ".js") == name && d.Default != "" {
					return d.Default
				}
			case *jsread.VarDecl:
				c, _ := d.Init.(*jsread.Call)
				if c == nil || !isImport(c) || len(c.Args) != 1 || d.Target.Kind != jsread.NamePattern {
					continue
				}
				if l, ok := c.Args[0].(*jsread.Literal); ok && (l.Value == name || l.Value == name+".js") {
					return d.Target.Name
				}
			}
		}
	}
	if !g.esm {
		return g.requireCall(name)
	}
	for _, i := range g.imports {
		if i.from == name {
			return i.name
		}
	}
	words := strings.Split(path.Base(name), "-")
	for i, w := range words[1:] {
		words[i+1] = strings.ToUpper(w[:1]) + w[1:]
	}
	local := strings.Join(words, "")
	for n := 2; g.taken[local] > 0; n++ {
		local = strings.Join(words, "") + strconv.Itoa(n)
	}
	g.imports = append(g.imports, newImport{local, name})
	return local
}

func (g *migration) requireCall(name string) string {
	return g.style.text(call{"require", list{str(name)}}, "", 0)
}

// newImport is an import that the file doesn't have yet.
type newImport struct{ name, from string }

func (i newImport) text(s *style) string {
	return "import " + i.name + " from " + s.string(i.from) + s.semi + "\n"
}

var (
	// pluginAPI are the functions of the plugin API.
	pluginAPI = []string{"addBase", "addComponents", "addDefaults", "addUtilities", "addVariant", "matchComponents", "matchUtilities", "matchVariant", "theme", "config", "corePlugins", "e", "prefix"}
	// helpers are functions in modules of Tailwind.
	helpers = []string{"flattenColorPalette", "toColorValue", "withAlphaVariable"}
)

// pluginFunc is a plugin that makes these calls. o is the old one, or nil.
func (g *migration) pluginFunc(o *goja.Object, calls []any) function {
	names := map[string]bool{}
	in := func(text string) {
		for _, n := range slices.Concat(pluginAPI, helpers) {
			names[n] = names[n] || uses(text, n) > 0
		}
	}
	for _, c := range calls {
		each(c, func(x any) {
			switch x := x.(type) {
			case call:
				names[x.fn] = true
			case code:
				in(string(x))
			case pattern:
				for i := 1; i < len(x); i += 2 {
					in(x[i])
				}
			}
		})
	}
	var used []string
	for _, n := range pluginAPI {
		if names[n] {
			used = append(used, n)
		}
	}
	args := "({ " + strings.Join(used, ", ") + " })"
	if len(used) == 0 {
		args = "()"
	}
	var body []any
	for _, n := range helpers {
		if names[n] {
			body = append(body, code("const "+n+" = "+g.requireCall("tailwindcss/lib/util/"+n)+".default"))
		}
	}
	body = append(body, calls...)
	// A function of the file keeps its name.
	if o != nil && isFunction(o) {
		if name := o.Get("name"); name != nil && identifier.MatchString(name.String()) && strings.Contains(g.src, "function "+name.String()) {
			return function{"function " + name.String() + args, body}
		}
	}
	return function{args + " =>", body}
}

// ranPlugin is one that has run with all the others.
type ranPlugin struct {
	handler goja.Value
	changes bool // it changed the config
}

// neededBefore returns how many plugins have to run before this one for it to see the config as in
// the project: all that come before it, or none if they don't change anything.
func (g *migration) neededBefore(def *tailwind.PluginDef) int {
	if g.ran == nil {
		g.ran = make([]ranPlugin, len(g.cfg.Plugins))
		plugins := make([]tailwind.Plugin, len(g.cfg.Plugins))
		for i, h := range g.cfg.Plugins {
			plugins[i] = func(api *tailwind.PluginAPI) {
				before := g.e.twins.Changes()
				g.e.handler = nil
				h(api)
				g.ran[i] = ranPlugin{g.e.handler, g.e.twins.Changes() > before}
			}
		}
		_, _ = g.buildCSS("", plugins, nil) // the project has this error too
	}
	change := false
	for i, p := range g.ran {
		if p.handler != nil && p.handler == g.e.handlers[def] {
			if change {
				return i
			}
			break
		}
		change = change || p.changes
	}
	return 0
}

// record runs a plugin and returns its calls, and whether it changes the config too. It sets
// g.before, which is for what comes next.
func (g *migration) record(def *tailwind.PluginDef) (calls []*apiCall, changes bool) {
	g.before = g.neededBefore(def)
	g.themes = nil
	watch := func(name string, args []goja.Value, result goja.Value) {
		if name == "theme" || name == "config" {
			g.keepTheme(name, args, result)
		}
		if !strings.HasPrefix(name, "add") && !strings.HasPrefix(name, "match") {
			return
		}
		c := &apiCall{name: name, args: slices.Clone(args)} // the engine reuses args
		for i, a := range args {
			if o, ok := a.(*goja.Object); ok && i == 1 && looksLater(name) {
				c.args[i] = g.shallow(o)
			}
			c.x = append(c.x, g.value(a, inCall, 0))
		}
		calls = append(calls, c)
	}
	defer func() { g.e.watch = ignoreCalls }()
	run := func(api *tailwind.PluginAPI) {
		before := g.e.twins.Changes()
		g.e.watch = watch
		def.Handler(api)
		g.e.watch = ignoreCalls
		changes = g.e.twins.Changes() > before
		g.e.run(func() {
			for _, c := range calls {
				if len(c.args) < 2 || !looksLater(c.name) {
					continue
				}
				c.x[1] = g.value(c.args[1], inCall, 0)
				if options, ok := c.args[1].(*goja.Object); ok {
					if values, ok := options.Get("values").(*goja.Object); ok {
						set(options, "values", g.shallow(values)) // as they are now
					}
				}
			}
		})
	}
	if _, err := g.buildCSS("", g.with(g.before, run), nil); err != nil {
		panic(err)
	}
	return calls, changes
}

// looksLater reports whether Tailwind looks at the values in the options of this call for each
// class, so that a plugin can still change them after the call. It copies the options themselves.
func looksLater(call string) bool { return call == "matchComponents" || call == "matchUtilities" }

// shallow is another object with the properties of o.
func (g *migration) shallow(o *goja.Object) *goja.Object {
	to := g.e.vm.NewObject()
	for _, k := range o.Keys() {
		set(to, k, o.Get(k))
	}
	return to
}

func ignoreCalls(string, []goja.Value, goja.Value) {}

// themeValue is what a plugin can have from the theme.
type themeValue struct {
	x      any // the call that returns it
	object *goja.Object
	keys   []string
	values []goja.Value
}

// keepTheme notes what theme() returned, or config('theme.…'), to write the call for it instead.
func (g *migration) keepTheme(name string, args []goja.Value, result goja.Value) {
	o, ok := result.(*goja.Object)
	if !ok || isFunction(o) || o.ClassName() != "Object" || len(args) == 0 || !goja.IsString(args[0]) {
		return
	}
	path := args[0].String()
	section, inTheme := path, true
	if name == "config" {
		section, inTheme = strings.CutPrefix(path, "theme.")
	}
	if def, ok := g.theme(section, nil).(*tailwind.Obj); !inTheme || !ok || def.Len() == 0 {
		return // the default that the plugin has
	}
	t := themeValue{x: call{name, list{str(path)}}, object: o}
	flat := themeValue{x: call{"flattenColorPalette", list{t.x}}}
	var flatten func(prefix string, o *goja.Object)
	flatten = func(prefix string, o *goja.Object) {
		for _, k := range o.Keys() {
			v, name := o.Get(k), prefix+"-"+k
			if prefix == "" {
				t.keys, t.values = append(t.keys, k), append(t.values, v)
				name = k
			} else if k == "DEFAULT" {
				name = prefix
			}
			if in, ok := v.(*goja.Object); ok && !isFunction(in) {
				flatten(name, in)
			} else {
				flat.keys, flat.values = append(flat.keys, name), append(flat.values, v)
			}
		}
	}
	flatten("", o)
	g.themes = append(g.themes, t)
	if len(flat.keys) > len(t.keys) {
		g.themes = append(g.themes, flat)
	}
}

// fromTheme is code for the values of the theme that an object starts with, and
// how many of its keys those are.
func (g *migration) fromTheme(o *goja.Object, keys []string) (x any, n int) {
	for _, t := range g.themes {
		if t.object == o {
			return t.x, len(keys)
		}
		if len(t.keys) < 3 || len(t.keys) <= n || len(t.keys) > len(keys) || !slices.Equal(t.keys, keys[:len(t.keys)]) {
			continue
		}
		same := true
		for i, k := range t.keys {
			same = same && t.values[i].StrictEquals(o.Get(k))
		}
		if same {
			x, n = t.x, len(t.keys)
		}
	}
	return x, n
}

// apiCall is a call as code, or nil when it does nothing.
func (g *migration) apiCall(c *apiCall) any {
	args := slices.Clone(c.x)
	for len(args) > 0 && args[len(args)-1] == code("undefined") {
		args = args[:len(args)-1]
	}
	if len(args) == 0 {
		return nil
	}
	switch c.name {
	case "addBase":
		args = list{withTexts(args[0])}
	case "addComponents", "addUtilities":
		args[0] = withTexts(args[0])
		if len(args) > 1 {
			if options, ok := args[1].(object); ok {
				options = slices.DeleteFunc(slices.Clone(options), func(p property) bool { return p.key == str("variants") })
				args[1] = options
				if len(options) == 0 {
					args = args[:1]
				}
			} else {
				args = args[:1] // Tailwind 2's list of variants
			}
		}
	case "addVariant":
		return g.addVariant(c, args)
	case "matchComponents", "matchUtilities":
		return g.matchUtilities(c, args)
	case "matchVariant":
		return g.matchVariant(c, args)
	}
	return call{c.name, args}
}

// withTexts are styles with the texts that JavaScript makes of the functions in them.
func withTexts(x any) any {
	switch x := x.(type) {
	case list:
		for i := range x {
			x[i] = withTexts(x[i])
		}
	case object:
		for i, p := range x {
			if f, ok := p.value.(*goja.Object); ok {
				x[i].value = str(f.String())
			} else {
				x[i].value = withTexts(p.value)
			}
		}
	}
	return x
}

func (g *migration) matchUtilities(c *apiCall, args []any) any {
	fns, ok := args[0].(object)
	if !ok {
		panic(errUnwritable)
	}
	fns = slices.Clone(fns)
	values := valuesOf(c, 1)
	for i, x := range args[1:] {
		args[i+1] = g.withColors(x)
	}
	if needNames(values) {
		names := object{}
		for _, v := range values {
			names = append(names, property{str(v.name), str(v.name)})
		}
		options := slices.Clone(args[1].(object))
		i := slices.IndexFunc(options, func(p property) bool { return p.key == str("values") })
		if i < 0 {
			panic(errUnwritable)
		}
		options[i].value = names
		for i, p := range fns {
			f, _ := p.value.(*goja.Object)
			fns[i].value = g.tableOfNames(f, values)
		}
		return call{c.name, list{fns, options}}
	}
	for i, p := range fns {
		f, ok := p.value.(*goja.Object)
		if !ok {
			panic(errUnwritable)
		}
		js := g.e.vm.NewObject()
		set(js, string(p.key.(str)), f)
		// The call with just this function.
		one := &apiCall{c.name, append([]goja.Value{js}, c.args[1:]...), []any{object{p}}}
		r := g.reference(g.replay(one), one)
		fns[i].value, _ = g.ofValue(f, values, func(x any) int {
			return g.countOthers(call{c.name, append(list{object{{p.key, x}}}, args[1:]...)}, r)
		})
	}
	args[0] = fns
	return call{c.name, args}
}

// withColors are the options of a call with the functions in their values as colours.
func (g *migration) withColors(x any) any {
	switch x := x.(type) {
	case *goja.Object:
		return g.function(x, inColors)
	case object:
		x = slices.Clone(x)
		for i, p := range x {
			x[i].value = g.withColors(p.value)
		}
		return x
	}
	return x
}

func (g *migration) matchVariant(c *apiCall, args []any) any {
	f, ok := at(args, 1).(*goja.Object)
	if !ok {
		panic(errUnwritable)
	}
	r := g.reference(g.replay(c), c)
	with := func(options ...any) (x any, others int) {
		x, others = g.ofValue(f, valuesOf(c, 2), func(x any) int {
			return g.countOthers(call{c.name, append(list{args[0], x}, options...)}, r)
		})
		return call{c.name, append(list{args[0], x}, options...)}, others
	}
	options, _ := at(args, 2).(object)
	i := slices.IndexFunc(options, func(p property) bool { return p.key == str("sort") })
	if i < 0 {
		x, _ := with(args[2:]...)
		return x
	}
	sorts := []any{
		code("(a, z) => parseFloat(a.value) - parseFloat(z.value)"),
		code("(a, z) => parseFloat(z.value) - parseFloat(a.value)"),
		code("(a, z) => parseFloat(a.value) - parseFloat(z.value) || (z.modifier ? 1 : 0) - (a.modifier ? 1 : 0)"),
		code("(a, z) => (a.value < z.value ? -1 : a.value > z.value ? 1 : 0)"),
	}
	if f, ok := options[i].value.(*goja.Object); ok {
		if s := g.source(f); s != nil {
			sorts = slices.Insert(sorts, 0, s)
		}
	}
	var best any
	least := math.MaxInt
	for _, sort := range sorts {
		options = slices.Clone(options)
		options[i].value = sort
		x, others := with(options)
		if others < least {
			best, least = x, others
		}
		if least == 0 {
			break
		}
	}
	return best
}

// countOthers is how many classes have other CSS when a plugin makes the call
// x, or -1 when go4wind can't.
func (g *migration) countOthers(x any, r *reference) int {
	others, ok := g.others(g.pluginFunc(nil, []any{x}), r)
	if !ok {
		return -1
	}
	return len(others)
}

// at is an item of a list that can be shorter.
func at(l []any, i int) any {
	if i < len(l) {
		return l[i]
	}
	return nil
}

// valuesOf are the values that an option of a call has.
func valuesOf(c *apiCall, i int) (values []namedValue) {
	if i >= len(c.args) {
		return nil
	}
	options, ok := c.args[i].(*goja.Object)
	if !ok {
		return nil
	}
	if o, ok := options.Get("values").(*goja.Object); ok {
		for _, k := range o.Keys() {
			values = append(values, namedValue{k, o.Get(k)})
		}
	}
	return values
}

// addVariant is a variant as code, or nil when it does nothing. A function is
// written as the selectors and at-rules that it makes of a class.
func (g *migration) addVariant(c *apiCall, args []any) any {
	defs, ok := at(args, 1).(list)
	if !ok {
		defs = list{at(args, 1)}
	}
	i := slices.IndexFunc(defs, func(x any) bool { _, ok := x.(*goja.Object); return ok })
	if i < 0 {
		return call{c.name, args}
	}
	name, _ := args[0].(str)
	r := g.reference(g.replay(c), c)
	var best any
	least := math.MaxInt
	// It can change the names of some classes in its own way.
	for _, class := range []string{"[--a:b]", g.cfg.Prefix + "underline", ""} {
		var ways list
		if class == "" {
			if text := g.source(defs[i].(*goja.Object)); text != nil && len(defs) == 1 {
				ways = list{text}
			}
		} else if formats := g.formats(c, string(name)+g.cfg.Separator+class); len(formats) == 1 {
			ways = formats
		} else if len(formats) > 1 {
			ways = list{formats, arrow{"() =>", formats}} // which sorts its rules in another way
		}
		for _, def := range ways {
			x := call{c.name, append(list{name, def}, args[min(len(args), 2):]...)}
			if n := g.countOthers(x, r); n >= 0 && n < least {
				best, least = x, n
			}
			if least == 0 {
				return best
			}
		}
	}
	return best
}

// darkVariant is a function in darkMode as the selectors and at-rules that it
// makes of a class, or nil when it does nothing.
func (g *migration) darkVariant(o *goja.Object) any {
	defer func(cfg *tailwind.Config) { g.cfg = cfg }(g.cfg)
	cfg := *g.cfg
	cfg.DarkMode = true // which adds no variant
	g.cfg = &cfg
	c := &apiCall{name: "addVariant", args: []goja.Value{g.e.vm.ToValue("dark"), o}}
	if x, ok := g.addVariant(c, []any{str("dark"), o}).(call); ok {
		return x.args[1]
	}
	return nil
}

// formats are what a variant makes of a class that uses it.
func (g *migration) formats(c *apiCall, class string) (formats list) {
	root := tailwind.ParseCSS(g.build([]tailwind.Plugin{g.replay(c)}, []string{class}))
	selector := "." + escapeClass(class)
	inOneWay := func(s string) string { // a variant can write \_ for a _ in a name, for example
		return className.ReplaceAllStringFunc(s, func(name string) string { return "." + escapeClass(unescape(name[1:])) })
	}
	var walk func(n *tailwind.Node, around []string)
	walk = func(n *tailwind.Node, around []string) {
		for _, n := range n.Nodes {
			switch {
			case n.Type == tailwind.AtRuleNode && n.HasBody:
				walk(n, append(slices.Clone(around), "@"+n.Name+" "+n.Params))
			case n.Type == tailwind.RuleNode && strings.Contains(inOneWay(n.Selector), selector):
				format := strings.ReplaceAll(inOneWay(n.Selector), selector, "&")
				for i := len(around) - 1; i >= 0; i-- {
					if format == "&" {
						format = around[i]
					} else {
						format = around[i] + " { " + format + " }"
					}
				}
				formats = append(formats, str(format))
			}
		}
	}
	walk(root, nil)
	return formats
}

// ---- CSS nodes ----

// styles is a node of CSS as an object with styles, or a list of them.
func styles(n *tailwind.Node) any {
	switch n.Type {
	case tailwind.RuleNode:
		return object{{str(n.Selector), stylesIn(n)}}
	case tailwind.AtRuleNode:
		return object{{str(strings.TrimSpace("@" + n.Name + " " + n.Params)), stylesIn(n)}}
	case tailwind.DeclNode:
		value := n.Value
		if n.Important {
			value += " !important"
		}
		return object{{str(n.Prop), str(value)}}
	case tailwind.CommentNode:
		return list{} // an object can't have one
	}
	// A stylesheet. One object can't have a selector twice.
	var all list
	keys := map[any]bool{}
	for _, n := range n.Nodes {
		if o, ok := styles(n).(object); ok {
			all = append(all, o)
			keys[o[0].key] = true
		}
	}
	if len(keys) < len(all) {
		return all
	}
	return stylesIn(n)
}

// stylesIn are the styles in a node.
func stylesIn(n *tailwind.Node) object {
	x := object{}
	for _, n := range n.Nodes {
		if o, ok := styles(n).(object); ok {
			x = x.with(o[0])
		}
	}
	return x
}

// with adds a style. An at-rule or a property that is there already gets a list
// and a rule gets the styles of both, because it can't have a list.
func (x object) with(p property) object {
	i := slices.IndexFunc(x, func(q property) bool { return q.key == p.key })
	if i < 0 {
		return append(x, p)
	}
	old, ok1 := x[i].value.(object)
	more, ok2 := p.value.(object)
	if ok1 && ok2 && !strings.HasPrefix(string(p.key.(str)), "@") {
		for _, q := range more {
			old = old.with(q)
		}
		x[i].value = old
	} else if l, ok := x[i].value.(list); ok {
		x[i].value = append(l, p.value)
	} else {
		x[i].value = list{x[i].value, p.value}
	}
	return x
}

// ---- packages ----

// preset is a preset as code.
func (g *migration) preset(o *goja.Object) any {
	_, about := g.packageOf(o)
	if f, ok := goja.AssertFunction(o); ok {
		o = g.e.call(f).(*goja.Object)
	}
	if about == "" || about == g.about {
		return g.value(o, inConfig, 0)
	}
	defer func(before string) { g.about = before }(g.about)
	g.about = about
	return commented{about, g.value(o, inConfig, 0)}
}

// packageOf is the name of the package that exports o, and a comment about it.
func (g *migration) packageOf(o *goja.Object) (name, about string) {
	for _, name := range tailwind.PluginNames() {
		if b := g.e.builtins[name]; b != nil && b.exports == goja.Value(o) {
			return name, ""
		}
	}
	// The one that was loaded last is where o is from when others export it too.
	for _, m := range slices.Backward(g.e.files) {
		dir := packageDir(m.file)
		if dir == "" {
			continue
		}
		exports, ok := m.exports().(*goja.Object)
		if !ok || exports != o && exports.Get("default") != goja.Value(o) {
			continue
		}
		b, _ := g.read(filepath.Join(dir, "package.json"))
		var p struct{ Name, Version string }
		var license struct{ License any }
		_ = json.Unmarshal(b, &p)
		_ = json.Unmarshal(b, &license)
		about = strings.TrimSpace(p.Name + " " + p.Version)
		if l, ok := license.License.(string); ok && l != "" {
			about += " (" + l + ")"
		}
		if name = p.Name; name == "flowbite" {
			name += "/plugin" // the package itself is a script for pages
		}
		return name, strings.Join(strings.Fields(about), " ")
	}
	return "", ""
}

// packageDir is the directory of the package in node_modules that a file is in.
func packageDir(file string) string {
	parts := strings.Split(filepath.ToSlash(file), "/")
	for i := len(parts) - 1; i > 0; i-- {
		if parts[i-1] == "node_modules" {
			if strings.HasPrefix(parts[i], "@") {
				i++
			}
			return filepath.FromSlash(strings.Join(parts[:min(i+1, len(parts))], "/"))
		}
	}
	return ""
}
