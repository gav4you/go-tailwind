package go4windjs

// Plugins as code that go4wind can read: the calls that they make to the plugin
// API. A function in such a call is written as what it returns, with the value
// and the modifier of a class in their places.

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path"
	"path/filepath"
	"regexp"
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
	// If the plugin has to run with all of them: its function, which number this call has in it,
	// and the only one of the utilities in it that counts, or "".
	plugin tailwind.Plugin
	number int
	only   string
}

// adds reports whether a function of the plugin API adds something.
func adds(name string) bool {
	return strings.HasPrefix(name, "add") || strings.HasPrefix(name, "match")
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
	name, about, file := g.packageOf(from)
	if slices.Contains(tailwind.PluginNames(), name) {
		var x any = code(g.require(name))
		if options := o.Get("__options"); !isNullish(options) {
			x = call{g.require(name), list{g.value(options, inCall, 0)}}
		}
		same := func() bool { return g.reads(g.style.text(x, "", 0), o, inPlugin) }
		if same() {
			return x
		}
		if why := g.otherVersion(o, inPlugin); why != "" {
			packages := g.usedBy(file, "")
			packages[packageDir(file)] = true
			if needed, ok := g.tryWith(packages, same); ok {
				return noted{note: fmt.Sprintf("%s, so it needs %s in node_modules", why, needed), of: x, minor: true}
			}
		}
	}
	if name == "" {
		name, about = g.aboutPackage(g.makers[o])
	}
	def, ok := g.e.plugin(o).(*tailwind.PluginDef)
	if !ok {
		panic(errUnwritable)
	}
	var config any
	if c, ok := o.Get("config").(*goja.Object); ok && !isFunction(c) && len(c.Keys()) > 0 {
		config = g.value(c, inConfig, 0)
	}
	if def.Handler == nil {
		if config == nil {
			return arrow{"() =>", code("{}")} // it adds nothing
		}
		return object{{str("config"), config}}
	}
	what := "the plugin"
	if name != "" {
		what = "the plugin " + name
	}
	calls, changing := g.record(def)
	defer func() { g.among = 0 }()
	if n := len(g.allNames(calls)); n > quickNames && !g.patient {
		g.tooMuch = fmt.Sprintf("adds more than %d classes", quickNames)
		panic(errors.New(what + " " + g.tooMuch))
	}
	var theme, settings, body []any
	if changing && !g.plain {
		err := g.try(func() { theme, settings = g.changes(def.Handler) }) // there is a note if it fails
		if err == nil && g.runs(theme) {
			g.changer = g.replayAmong(&apiCall{plugin: def.Handler}) // which makes none of its calls
			defer func() { g.changer = nil }()
		} else {
			theme = nil
		}
	}
	for _, c := range calls {
		x := g.apiCall(c)
		if c, ok := x.(call); ok && g.typed {
			x = typedCall(c)
		}
		if x != nil {
			body = append(body, x)
		}
	}
	r := g.reference(def.Handler, calls...)
	others, ok := g.others(g.pluginFunc(o, body), r)
	var x any = g.pluginFunc(o, slices.Concat(theme, settings, body))
	if !ok {
		panic(errors.New(what + " does something that needs a JavaScript engine"))
	}
	if f := x.(function); g.typed && (strings.Contains(f.head, "addDefaults") || strings.Contains(f.head, "prefix")) {
		x = commented{"@ts-ignore: the types of Tailwind lack a function that is used here", x}
	}
	if config != nil {
		x = call{g.require("tailwindcss/plugin"), list{x, config}}
	} else if g.typed {
		x = call{g.require("tailwindcss/plugin"), list{x}} // which has the types of the function's arguments
	}
	if about != "" && about != g.about {
		x = commented{about, x}
	}
	if len(others) > 0 {
		n := noted{note: what + " " + differ(others), of: x, minor: !slices.ContainsFunc(others, isPlain)}
		if g.tooMuch != "" {
			n.note = what + " " + g.tooMuch
		}
		if g.among > 0 { // the others here were still the old ones, which don't see all that this one changes
			n.now = func(m *Migration) string {
				if left := g.stillOther(m, others, r.classes); len(left) > 0 {
					return what + " " + differ(left)
				}
				return ""
			}
		}
		x = n
	}
	if changing {
		note := what + " changes the theme or something else in the config, and the new one doesn't do all of it"
		n := noted{of: x, now: func(m *Migration) string {
			same, err := g.sameInTheEnd(m)
			if err != nil && !g.plain {
				panic(errChanges)
			} else if same {
				return ""
			}
			return note
		}}
		if g.changer == nil {
			n.note = note // as far as can be said now
		}
		x = n
	}
	return x
}

// isPlain reports whether a class has a selector with nothing but its name, and a name without
// brackets for a property. Many functions for variants only work for those: they drop the rest of
// the selector of space-x-1, or escape a name twice. No page needs that from the new config.
func isPlain(class string) bool {
	return !strings.HasSuffix(class, "space-x-1") && !strings.HasSuffix(class, "[--a:b]") && !strings.ContainsAny(class, `\ `)
}

// runs reports whether go4wind can run these statements in the plugin that is being written. Those
// that come after it are still the engine's, which don't see what go4wind's changes.
func (g *migration) runs(statements []any) bool {
	css := failed
	err := catch(func() {
		plugin := g.asWritten(g.pluginFunc(nil, statements))
		css = g.build(append(slices.Clone(g.cfg.Plugins[:g.among-1]), plugin), nil)
	})
	return err == nil && !strings.HasPrefix(css, failed)
}

// differ says which classes get other CSS.
func differ(classes []string) string {
	short := slices.DeleteFunc(slices.Clone(classes), func(c string) bool {
		return strings.HasPrefix(c, "hover:") || strings.Contains(c, "!") || strings.Contains(c, "[--a:b]")
	})
	if len(short) == 0 {
		short = classes
	}
	return "gives other CSS for " + someOf(short)
}

// someOf are the first of these names, and how many there are besides them.
func someOf(names []string) string {
	some := strings.Join(names[:min(3, len(names))], ", ")
	switch n := len(names) - 3; {
	case n == 1:
		some += " and another one"
	case n > 1:
		some += fmt.Sprintf(" and %d more", n)
	}
	return some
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
	// ofPlugins are the names that pluginFunc makes for the calls that use them.
	ofPlugins = slices.Concat(pluginAPI, helpers)
)

// calledName is the name that the text of a function starts with, such as config<any>.
var calledName = regexp.MustCompile(`^\w+`)

// pluginFunc is a plugin that makes these calls. o is the old one, or nil.
func (g *migration) pluginFunc(o *goja.Object, calls []any) function {
	names := map[string]bool{}
	in := func(text string) {
		for _, n := range ofPlugins {
			names[n] = names[n] || uses(text, n) > 0
		}
	}
	for _, c := range calls {
		each(c, func(x any) {
			switch x := x.(type) {
			case call:
				names[calledName.FindString(x.fn)] = true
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
		if !names[n] {
			continue
		}
		module := "tailwindcss/lib/util/" + n
		made := g.requireCall(module) + ".default"
		if g.esm && !g.typed { // there is no require() if Node loads it, and no type for an import
			made = g.require(module)
		}
		if made != n {
			body = append(body, code("const "+n+" = "+made))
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

// placeAmong returns the place of a plugin among those of the config, counted from 1, if it has to
// run with all of them: one that comes before it can change what the plugin gets, and one that
// comes after it what the functions of its utilities get. If none does that, it returns 0.
func (g *migration) placeAmong(def *tailwind.PluginDef) int {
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
	handler := g.e.handlers[def]
	if handler == nil || !slices.ContainsFunc(g.ran, func(p ranPlugin) bool { return p.changes }) {
		return 0
	}
	return 1 + slices.IndexFunc(g.ran, func(p ranPlugin) bool { return p.handler == handler })
}

// with returns the plugins for a build with this one: only that, or if it needs them all of the
// config, with this one in its place.
func (g *migration) with(plugin tailwind.Plugin) []tailwind.Plugin {
	if g.among == 0 || g.among > len(g.cfg.Plugins) {
		return []tailwind.Plugin{plugin}
	}
	all := slices.Clone(g.cfg.Plugins)
	all[g.among-1] = plugin
	return all
}

// inTheEnd calls f when all plugins of the config have run, if they change it. A function of a
// utility sees the config like this.
func (g *migration) inTheEnd(f func()) {
	if g.among == 0 || g.ended {
		f()
		return
	}
	g.ended = true
	defer func() { g.ended = false }()
	last := func(*tailwind.PluginAPI) { g.e.run(f) }
	if _, err := g.buildCSS("", append(slices.Clone(g.cfg.Plugins), last), nil); err != nil {
		panic(err)
	}
}

// record runs a plugin and returns its calls, and whether it changes the config too. It sets
// g.among, which is for what comes next.
func (g *migration) record(def *tailwind.PluginDef) (calls []*apiCall, changes bool) {
	g.among = g.placeAmong(def)
	g.changing = g.among > 0 && g.ran[g.among-1].changes
	g.themes = nil
	watch := func(name string, args []goja.Value, result goja.Value) {
		if name == "theme" || name == "config" {
			g.keepTheme(name, args, result)
		}
		if !adds(name) {
			return
		}
		c := &apiCall{name: name, args: slices.Clone(args), number: len(calls) + 1} // the engine reuses args
		if g.among > 0 {
			c.plugin = def.Handler
		}
		for i, a := range args {
			if o, ok := a.(*goja.Object); ok && i == 1 && looksLater(name) {
				c.args[i] = g.shallow(o)
			}
			c.x = append(c.x, g.value(a, inCall, 0))
		}
		calls = append(calls, c)
	}
	defer func() { g.e.watch = ignoreCalls }()
	plugins := append(g.with(func(api *tailwind.PluginAPI) {
		g.e.watch = watch
		def.Handler(api)
		g.e.watch = ignoreCalls
		if g.changing {
			g.e.run(func() { g.forgetReplaced(api) })
		}
	}), func(*tailwind.PluginAPI) {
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
	})
	if _, err := g.buildCSS("", plugins, nil); err != nil {
		panic(err)
	}
	return calls, g.changing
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
	if name == "config" && !strings.HasPrefix(path, "theme.") || len(o.Keys()) == 0 || len(args) > 1 && args[1] == goja.Value(o) {
		return // the last one is the default that the plugin has
	}
	t := themeValue{x: call{name, list{str(path)}}, object: o}
	if g.changing { // others can have had the same values before a change only
		g.themes = append(g.themes, t)
		return
	}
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

// forgetReplaced removes what theme() no longer returns when the plugin has run, because it put
// something else in its place. Its new code does that before anything else.
func (g *migration) forgetReplaced(api *tailwind.PluginAPI) {
	functions := g.e.pluginAPI(api).(*goja.Object)
	g.themes = slices.DeleteFunc(g.themes, func(t themeValue) bool {
		x := t.x.(call)
		f, _ := goja.AssertFunction(functions.Get(x.fn))
		return g.e.call(f, g.e.vm.ToValue(string(x.args[0].(str)))) != goja.Value(t.object)
	})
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

// isOfTheme reports whether theme() gave the plugin this very object.
func (g *migration) isOfTheme(o *goja.Object) bool {
	return slices.ContainsFunc(g.themes, func(t themeValue) bool { return t.object == o })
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
		args = list{g.styles(args[0])}
	case "addComponents", "addUtilities":
		args[0] = g.styles(args[0])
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

// styles are what addBase() and the like get. Tailwind calls a function in their place, and that
// always with the same: one that uses theme as its argument fails there.
func (g *migration) styles(x any) any {
	switch x := x.(type) {
	case list:
		for i := range x {
			x[i] = g.styles(x[i])
		}
	case *goja.Object:
		made := g.result(x, g.e.vm.ToValue("DEFAULT"), nil)
		if made == nil {
			panic(errUnwritable)
		}
		return arrow{"() =>", g.styles(made)}
	}
	return withTexts(x)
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
	values, references := valuesOf(c, 1), make([]*reference, len(fns))
	for i, p := range fns {
		f, ok := p.value.(*goja.Object)
		if !ok {
			panic(errUnwritable)
		}
		js := g.e.vm.NewObject()
		set(js, string(p.key.(str)), f)
		// The call with just this function.
		one := &apiCall{
			name: c.name, args: append([]goja.Value{js}, c.args[1:]...), x: []any{object{p}},
			plugin: c.plugin, number: c.number, only: string(p.key.(str)),
		}
		references[i] = g.reference(g.replay(one), one)
	}
	for i, x := range args[1:] {
		args[i+1] = g.withColors(x)
	}
	return inBestWay(values, func(named bool) (x any, others int) {
		options, written := args[1:], slices.Clone(fns)
		if named {
			options = list{withNames(options[0], values)}
		}
		for i, p := range fns {
			var n int
			written[i].value, n = g.ofValue(p.value.(*goja.Object), values, named, func(x any) int {
				return g.countOthers(call{c.name, append(list{object{{p.key, x}}}, options...)}, references[i])
			})
			others += min(n, 1<<20) // it can be more than there are classes
		}
		return call{c.name, append(list{written}, options...)}, others
	})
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
	r, values := g.reference(g.replay(c), c), valuesOf(c, 2)
	return inBestWay(values, func(named bool) (any, int) {
		options := args[2:]
		if named {
			options = list{withNames(options[0], values)}
		}
		return g.sorted(options, func(options []any) (x any, others int) {
			x, others = g.ofValue(f, values, named, func(x any) int {
				return g.countOthers(call{c.name, append(list{args[0], x}, options...)}, r)
			})
			return call{c.name, append(list{args[0], x}, options...)}, others
		})
	})
}

// sorted is what with returns for the options of a variant, with the function in them that sorts
// written in the best way.
func (g *migration) sorted(args []any, with func(options []any) (x any, others int)) (best any, least int) {
	options, _ := at(args, 0).(object)
	i := slices.IndexFunc(options, func(p property) bool { return p.key == str("sort") })
	if i < 0 {
		return with(args)
	}
	sorts := []any{
		code("(a, z) => parseFloat(a.value) - parseFloat(z.value)"),
		code("(a, z) => parseFloat(z.value) - parseFloat(a.value)"),
		code("(a, z) => parseFloat(a.value) - parseFloat(z.value) || (z.modifier ? 1 : 0) - (a.modifier ? 1 : 0)"),
		code("(a, z) => (a.value < z.value ? -1 : a.value > z.value ? 1 : 0)"),
	}
	if f, ok := options[i].value.(*goja.Object); ok {
		if s := g.source(f, ofPlugins...); s != nil {
			sorts = slices.Insert(sorts, 0, s)
		}
	}
	least = math.MaxInt
	for _, sort := range sorts {
		options = slices.Clone(options)
		options[i].value = sort
		x, others := with([]any{options})
		if others < least {
			best, least = x, others
		}
		if least == 0 {
			break
		}
	}
	return best, least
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
		taken := map[string]bool{} // by the other values
		for _, k := range o.Keys() {
			v := namedValue{name: k, value: o.Get(k)}
			if text := v.value.String(); !isFunction(v.value) && strings.Contains(text, "[object ") {
				if v.as = k; isColor(k) {
					taken[k] = true // blue is one that can have an opacity
				}
			} else {
				taken[text] = true
			}
			values = append(values, v)
		}
		for i := range values {
			for v := &values[i]; v.as != "" && taken[v.as]; {
				v.as += "_"
			}
		}
	}
	return values
}

// isColor reports whether Tailwind takes a text for a colour.
func isColor(text string) bool {
	m, _ := tailwind.JSModule("tailwindcss/lib/util/color")
	parse, _ := m.(*tailwind.Obj).Get("parseColor")
	_, ok := parse.(tailwind.JSFunc)(text).(*tailwind.Obj)
	return ok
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
			if text := g.source(defs[i].(*goja.Object), ofPlugins...); text != nil && len(defs) == 1 {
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
	css := g.build(g.with(g.replay(c)), []string{class})
	var root *tailwind.Node
	if catch(func() { root = tailwind.ParseCSS(css) }) != nil {
		return nil // the function puts a declaration outside of a rule, for example
	}
	selector, prefix := "."+escapeClass(class), g.cfg.Prefix
	withNames := func(s string, change func(name string) string) string {
		return className.ReplaceAllStringFunc(s, func(name string) string { return "." + escapeClass(change(unescape(name[1:]))) })
	}
	formatOf := func(s string) string {
		s = withNames(s, func(name string) string { return name }) // a variant can write \_ for a _, for example
		s = strings.ReplaceAll(s, selector, "&")
		// Tailwind has put the prefix in front of the other names, and does it again. Of a name
		// with a \_ it doesn't see that it is the class itself.
		s = withNames(s, func(name string) string {
			if rest, ok := strings.CutPrefix(name, "-"+prefix); ok {
				return "-" + rest
			}
			return strings.TrimPrefix(name, prefix)
		})
		return strings.ReplaceAll(s, selector, "&")
	}
	var walk func(n *tailwind.Node, around []string)
	walk = func(n *tailwind.Node, around []string) {
		for _, n := range n.Nodes {
			if n.Type == tailwind.AtRuleNode && n.HasBody {
				walk(n, append(slices.Clone(around), "@"+n.Name+" "+n.Params))
			} else if n.Type == tailwind.RuleNode {
				format := formatOf(n.Selector)
				if !strings.Contains(format, "&") {
					continue
				}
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
	_, about, _ := g.packageOf(o)
	if about == "" {
		_, about = g.aboutPackage(g.makers[o])
	}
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

// packageOf is the name of the package that exports o, a comment about it, and the file that o is
// from. A plugin that go4wind has itself has only a name.
func (g *migration) packageOf(o *goja.Object) (name, about, file string) {
	for _, name := range tailwind.PluginNames() {
		if b := g.e.builtins[name]; b != nil && b.exports == goja.Value(o) {
			return name, "", ""
		}
	}
	// The one that was loaded last is where o is from when others export it too.
	for _, m := range slices.Backward(g.e.files) {
		if packageDir(m.file) == "" {
			continue
		}
		exports, ok := m.exports().(*goja.Object)
		if ok && (exports == o || slices.ContainsFunc(exports.Keys(), func(k string) bool { return exports.Get(k) == goja.Value(o) })) {
			name, about = g.aboutPackage(m.file)
			return name, about, m.file
		}
	}
	return "", "", ""
}

// aboutPackage is the name of the package that a file is in, and a comment about it.
func (g *migration) aboutPackage(file string) (name, about string) {
	dir := packageDir(file)
	if dir == "" {
		return "", ""
	}
	b, _ := g.read(filepath.Join(dir, "package.json"))
	var p struct{ Name, Version string }
	var license struct{ License any }
	_ = json.Unmarshal(b, &p)
	_ = json.Unmarshal(b, &license)
	name = cmp.Or(p.Name, folderName(dir))
	about = strings.TrimSpace(name + " " + p.Version)
	if l, ok := license.License.(string); ok && l != "" {
		about += " (" + l + ")"
	}
	if name == "flowbite" {
		name += "/plugin" // the package itself is a script for pages
	}
	return name, strings.Join(strings.Fields(about), " ")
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

// madeBy is the file of the module whose function gives what n, a call, gives. For tabs({ … }) that
// is tw-tabs with const tabs = require('tw-tabs') and with import { tabs } from 'tw-tabs'.
func (g *migration) madeBy(n jsread.Node) string {
	if _, ok := n.(*jsread.Call); !ok || isImport(n) {
		return ""
	}
	for range 20 { // const a = a.b has no end
		switch x := n.(type) {
		case *jsread.Member:
			n = x.X
		case *jsread.Ident:
			n = g.origins[x.Name]
		case *jsread.Call:
			if !isImport(x) {
				n = x.Fn
				continue
			}
			if len(x.Args) != 1 {
				return ""
			}
			name, _ := x.Args[0].(*jsread.Literal)
			for _, m := range g.e.files {
				if name != nil && m.file == g.file && m.uses[fmt.Sprint(name.Value)] != "" {
					return m.uses[fmt.Sprint(name.Value)]
				}
			}
			return ""
		default:
			return ""
		}
	}
	return ""
}
