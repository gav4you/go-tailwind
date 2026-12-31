package go4windjs

// Whether two configs are the same: one that go4wind has read and one from the
// engine. Data is compared, functions are called, and plugins build the classes
// they add.

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/internal/cssdiff"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/tailwind"
)

// sameConfig reports whether got has what want has.
func (g *migration) sameConfig(got, want *tailwind.Obj) bool {
	for k, w := range want.All() {
		v, _ := got.Get(k)
		same := sameData
		switch k {
		case "theme":
			same = func(v, w any) bool { return g.sameTheme(v, w, true) }
		case "plugins":
			same = items(g.samePlugin)
		case "presets":
			same = items(g.samePreset)
		case "content", "purge":
			same = g.sameContent(inContent)
		case "darkMode":
			same = g.sameDarkMode
		}
		if !same(v, w) {
			return false
		}
	}
	return true
}

// items compares lists by their items.
func items(same func(got, want any) bool) func(got, want any) bool {
	return func(got, want any) bool {
		v, ok1 := got.([]any)
		w, ok2 := want.([]any)
		if !ok1 || !ok2 {
			return sameData(got, want)
		}
		return slices.EqualFunc(v, w, same)
	}
}

func (g *migration) samePreset(got, want any) bool {
	config := func(v any) *tailwind.Obj {
		if f, ok := v.(tailwind.ConfigFunc); ok {
			v = f(&tailwind.FuncArgs{})
		}
		o, _ := v.(*tailwind.Obj)
		return o
	}
	v, w := config(got), config(want)
	if v == nil || w == nil {
		return v == w
	}
	return g.sameConfig(v, w)
}

func (g *migration) sameTheme(got, want any, top bool) bool {
	v, ok1 := got.(*tailwind.Obj)
	w, ok2 := want.(*tailwind.Obj)
	if !ok1 || !ok2 {
		return sameData(got, want)
	}
	if !sameKeys(v, w) {
		return false
	}
	args := &tailwind.FuncArgs{Theme: g.theme}
	for k, w := range w.All() {
		v, _ := v.Get(k)
		if k == "extend" && top {
			if !g.sameTheme(v, w, false) {
				return false
			}
			continue
		}
		if f, ok := v.(tailwind.ConfigFunc); ok {
			v = f(args)
		}
		if f, ok := w.(tailwind.ConfigFunc); ok {
			w = f(args)
		}
		if !equal(v, w, sameColor) {
			return false
		}
	}
	return true
}

// sameContent compares the content setting, or its options at the place p, but for the
// functions that are left out.
func (g *migration) sameContent(p place) func(got, want any) bool {
	return func(got, want any) bool {
		v, ok1 := got.(*tailwind.Obj)
		w, ok2 := want.(*tailwind.Obj)
		if !ok1 || !ok2 {
			return sameData(got, want)
		}
		for k, w := range w.All() {
			same := sameData
			switch in := p.in(k); in {
			case inExtract, inTransform:
				same = func(v, w any) bool { return v == nil && g.leftOut || equal(v, w, sameReader) }
			case inOptions:
				same = g.sameContent(in)
			}
			if v, _ := v.Get(k); !same(v, w) {
				return false
			}
		}
		return true
	}
}

// contents are what functions for the content are tried with. An extractor gets one line
// at a time from Tailwind.
var contents = []string{
	"",
	"flex",
	`<a class="flex md:hover:w-1/2 !p-[3px] bg-[url('a.png')]" :class="{ 'm-1': a }" class:p-2={b}>{{ c }}</a>`,
	`#main.flex.sm:underline(class='p-2' @click="a = 1")`,
	"---\ntitle: A\n---\n\n# B\n\nSome `m-1, m-2` and *b*, [c](d) {% if e %} <%= f %>\n\n<p\n  class='p-1\n  p-2'>\r\n</p>\n",
	"<script>\nconst a = ['p-1', \"p-2\", `p-${3}`]\n</script>\n\n<style lang=\"scss\">\n.a { @apply p-4; }\n</style>\n",
}

// sameReader compares two functions for the content.
func sameReader(got, want any) bool {
	for _, content := range contents {
		run := func(f any) (out string) {
			if catch(func() {
				switch f := f.(type) {
				case func(string) []string:
					out = strings.Join(f(content), "\x00")
				case func(string) string:
					out = f(content)
				}
			}) != nil {
				return failed
			}
			return out
		}
		if run(got) != run(want) {
			return false
		}
	}
	return true
}

// sameDarkMode compares what the dark variant makes.
func (g *migration) sameDarkMode(got, want any) bool {
	css := func(darkMode any) string {
		css, err := g.darkCSS(darkMode)
		if err != nil {
			return failed + err.Error()
		}
		return css
	}
	return css(got) == css(want)
}

func (g *migration) darkCSS(darkMode any) (string, error) {
	sep := g.cfg.Separator
	cfg, err := tailwind.ResolveConfig(tailwind.NewObj("darkMode", darkMode, "separator", sep))
	if err != nil {
		return "", err
	}
	var classes []string
	for _, class := range []string{"dark:flex", "hover:dark:flex", "dark:divide-x"} {
		classes = append(classes, strings.ReplaceAll(class, ":", sep))
	}
	return tailwind.Build(cfg, "@tailwind utilities;", classes)
}

// opacities are what Tailwind calls a colour with.
var opacities = []tailwind.ColorOptions{
	{},
	{OpacityValue: "0.5"},
	{OpacityValue: "1"},
	{OpacityValue: "0"},
	{OpacityValue: "75%"},
	{OpacityValue: "var(--a)"},
	{OpacityVariable: "--tw-bg-opacity", OpacityValue: "var(--tw-bg-opacity, 1)"},
}

// sameColor compares functions that are colours.
func sameColor(got, want any) bool {
	color := func(v any, o tailwind.ColorOptions) (any, bool) {
		switch f := v.(type) {
		case tailwind.ConfigFunc:
			return f(&tailwind.FuncArgs{ColorOptions: o}), true
		case tailwind.ColorFunc:
			v, err := f(o)
			return v, err == nil
		}
		return nil, false
	}
	for _, o := range opacities {
		w, _ := color(want, o)
		if v, ok := color(got, o); !ok || !equal(v, w, sameColor) {
			return false
		}
	}
	return true
}

// sameData compares values that are not in the theme. Functions in it are not
// for Tailwind.
func sameData(got, want any) bool {
	return equal(got, want, func(got, _ any) bool {
		_, ok := got.(tailwind.ConfigFunc)
		return ok
	})
}

// sameKeys reports whether two objects have the same keys in the same order.
func sameKeys(v, w *tailwind.Obj) bool {
	keys := func(o *tailwind.Obj) (keys []string) {
		for k := range o.All() {
			keys = append(keys, k)
		}
		return keys
	}
	return slices.Equal(keys(v), keys(w))
}

// equal compares values, with function for the functions in them.
func equal(got, want any, function func(got, want any) bool) bool {
	switch w := want.(type) {
	case tailwind.ConfigFunc, tailwind.ColorFunc:
		return function(got, want)
	case func(string) []string:
		_, ok := got.(func(string) []string)
		return ok && function(got, want)
	case func(string) string:
		_, ok := got.(func(string) string)
		return ok && function(got, want)
	case *tailwind.Obj:
		v, ok := got.(*tailwind.Obj)
		if !ok || !sameKeys(v, w) {
			return false
		}
		for k, w := range w.All() {
			if v, _ := v.Get(k); !equal(v, w, function) {
				return false
			}
		}
		return true
	case []any:
		v, ok := got.([]any)
		return ok && slices.EqualFunc(v, w, func(v, w any) bool { return equal(v, w, function) })
	case *tailwind.RegExp:
		v, ok := got.(*tailwind.RegExp)
		return ok && *v == *w
	case float64:
		v, ok := got.(float64)
		return ok && (v == w || v != v && w != w)
	case string, bool, nil, jsread.PluginName:
		return got == w
	}
	return false
}

// ---- plugins ----

// samePlugin compares the CSS that two plugins give for the classes that the
// second one adds.
func (g *migration) samePlugin(got, want any) bool {
	v, ok1 := got.(*tailwind.PluginDef)
	w, ok2 := want.(*tailwind.PluginDef)
	if !ok1 || !ok2 {
		return sameData(got, want)
	}
	if v.Config == nil {
		v = &tailwind.PluginDef{Handler: v.Handler, Config: tailwind.NewObj()}
	}
	if w.Config != nil && !g.sameConfig(v.Config, w.Config) {
		return false
	}
	if v.Handler == nil || w.Handler == nil {
		return w.Handler == nil
	}
	calls, changing := g.record(w)
	defer func() { g.among = 0 }()
	r := g.reference(w.Handler, calls...)
	var after map[string]any
	if changing {
		after, _ = g.after(g.with(w.Handler))
	}
	if g.asRead != nil { // all of the config has been read, and a plugin can ask for the rest of it
		defer func(cfg *tailwind.Config) { g.cfg = cfg }(g.cfg)
		g.cfg = g.asRead
	}
	if changing {
		if now, _ := g.after(g.with(v.Handler)); !g.sameSettings(now, after) {
			return false
		}
	}
	return g.build(r.with(g, v.Handler), r.classes) == r.css
}

// reference is the CSS of a plugin for some classes.
type reference struct {
	classes []string
	others  bool // it needs classes of the other plugins
	css     string
}

func (r *reference) with(g *migration, plugin tailwind.Plugin) []tailwind.Plugin {
	if r.others && g.among == 0 {
		return append(slices.Clone(g.cfg.Plugins), plugin)
	}
	return g.with(plugin)
}

// reference tries the classes of these calls with a plugin. A plugin can fail
// for some value in brackets, and it can need classes of the other plugins. The
// CSS says so when it fails in the project itself too.
func (g *migration) reference(h tailwind.Plugin, calls ...*apiCall) *reference {
	r := &reference{classes: g.names(calls)}
	if r.css = g.build(r.with(g, h), r.classes); !strings.HasPrefix(r.css, failed) {
		return r
	}
	r.classes = slices.DeleteFunc(r.classes, func(c string) bool { return strings.Contains(strings.ReplaceAll(c, "[--a:b]", ""), "[") })
	if r.css = g.build(r.with(g, h), r.classes); strings.HasPrefix(r.css, failed) {
		r.others = true
		r.css = g.build(r.with(g, h), r.classes)
	}
	return r
}

// others returns which of the classes have other CSS when the plugin is x. ok is
// false when go4wind can't use that.
func (g *migration) others(x any, r *reference) (classes []string, ok bool) {
	var css string
	err := catch(func() { css = g.build(r.with(g, g.inPlace(g.asWritten(x))), r.classes) })
	if err != nil || css != r.css && (strings.HasPrefix(css, failed) || strings.HasPrefix(r.css, failed)) {
		return nil, false
	}
	return otherClasses(css, r.css, r.classes), true
}

// inPlace is what a build has in the place of the plugin that is being written, to try h. What
// that one changes it changes first itself, because the other plugins are still the engine's.
func (g *migration) inPlace(h tailwind.Plugin) tailwind.Plugin {
	change := g.changer
	if change == nil {
		return h
	}
	return func(api *tailwind.PluginAPI) {
		change(api)
		h(api)
	}
}

// asWritten is the plugin x as go4wind reads it.
func (g *migration) asWritten(x any) tailwind.Plugin {
	config, err := g.readConfig(g.withConfig(g.style.text(x, "", 0), inPlugin))
	if err != nil {
		panic(err)
	}
	list, _ := config.Get("plugins")
	plugins, _ := list.([]any)
	return plugins[0].(*tailwind.PluginDef).Handler
}

// otherClasses returns the classes that have rules that are not the same in two
// stylesheets for these classes, or the selectors of such rules. A rule is no use
// with "undefined" in it: that is what a function makes of a text in brackets when
// it needs an object.
func otherClasses(got, want string, of []string) (classes []string) {
	if got == want {
		return nil
	}
	r := cssdiff.Compare(want, got)
	useless := func(b cssdiff.Block) bool { return strings.Contains(b.Body, "undefined") }
	blocks := slices.Concat(slices.DeleteFunc(r.Missing, useless), r.Extra, r.Misordered)
	for _, b := range r.Changed {
		blocks = append(blocks, b[0])
	}
	for _, b := range blocks {
		var names []string
		for _, m := range className.FindAllStringSubmatch(b.Key, -1) {
			names = append(names, unescape(m[1]))
		}
		known := func(c string) bool { return slices.Contains(of, c) }
		if slices.ContainsFunc(names, known) {
			names = slices.DeleteFunc(names, func(c string) bool { return !known(c) })
		} else if names == nil {
			names = []string{b.Key}
		}
		for _, n := range names {
			if !slices.Contains(classes, n) {
				classes = append(classes, n)
			}
		}
	}
	return classes
}

// replay is a plugin that makes one call.
func (g *migration) replay(c *apiCall) tailwind.Plugin {
	if c.plugin != nil {
		return g.replayAmong(c)
	}
	return func(api *tailwind.PluginAPI) {
		g.e.run(func() {
			f, _ := goja.AssertFunction(g.e.pluginAPI(api).(*goja.Object).Get(c.name))
			g.e.call(f, c.args...)
		})
	}
}

// replayAmong is the plugin that makes the call without its other ones. All the rest of it runs,
// as it can change the theme and what is in the call.
func (g *migration) replayAmong(c *apiCall) tailwind.Plugin {
	return func(api *tailwind.PluginAPI) {
		number := 0
		g.e.filter = func(name string, args []goja.Value) []goja.Value {
			if !adds(name) {
				return args
			}
			if number++; number != c.number {
				return nil
			}
			if all, ok := args[0].(*goja.Object); ok && c.only != "" {
				one := g.e.vm.NewObject()
				set(one, c.only, all.Get(c.only))
				return append([]goja.Value{one}, args[1:]...)
			}
			return args
		}
		defer func() { g.e.filter = nil }()
		c.plugin(api)
	}
}

// failed is what the CSS of a build that failed starts with.
const failed = "failed: "

// build is the CSS for classes in the project if it had just these plugins.
func (g *migration) build(plugins []tailwind.Plugin, classes []string) string {
	css, err := g.buildCSS("@tailwind base;\n@tailwind components;\n@tailwind utilities;", plugins, classes)
	if err != nil {
		return failed + err.Error()
	}
	return css
}

func (g *migration) buildCSS(css string, plugins []tailwind.Plugin, classes []string) (string, error) {
	// Math.random() gives the same numbers in each build, for plugins that make names of them.
	g.e.vm.SetRandSource(rand.New(rand.NewPCG(1, 2)).Float64)
	defer g.e.run(func() { g.e.twins.Restore(); g.restore() }) // the config is read after it
	cfg := *g.cfg
	cfg.Plugins = append(slices.Clone(plugins), func(api *tailwind.PluginAPI) {
		if own := api.Config().Object(); own != g.cfg.Object() { // a plugin changed something
			own.Set("safelist", []any{})
		}
	})
	cfg.Safelist, cfg.SafelistPatterns = nil, nil
	if cfg.CorePlugins != nil { // variants are tried with classes of these, see allNames
		cfg.CorePlugins = append(slices.Clone(cfg.CorePlugins), "padding", "space", "textColor", "textDecoration")
	}
	css, err := tailwind.BuildWith(&cfg, css, classes, tailwind.Options{PostCSS: true})
	if err != nil && strings.Contains(err.Error(), needsPostCSS) {
		g.lacking = err
		if at := (*jsread.Error)(nil); errors.As(err, &at) { // its column is that in the instrumented file
			g.lacking = fmt.Errorf("%s:%d: %s", at.File, at.Line, at.Msg)
		}
	}
	return css, err
}

var (
	className = regexp.MustCompile(`\.((?:[\w-]|[^\x00-\x7f]|\\[0-9a-fA-F]{1,6}\s?|\\.)+)`)
	cssEscape = regexp.MustCompile(`\\(?:([0-9a-fA-F]{1,6})\s?|(.))`)
	// inBrackets are values that a class can have besides those of a theme.
	inBrackets = []string{"[1px]", "[50%]", "[0.5]", "[1s]", "[#123456]", "[red]", "[url(a.png)]", "[var(--a)]", "[length:var(--a)]", "[color:var(--a)]", "[a_b]"}
	// inVariants are the same for variants.
	inVariants = []string{"[1px]", "[10rem]", "[&>p]", "[a=b]", "[(width:10px)]", "[1]", "[a]"}
)

const (
	// manyValues is how many values of a utility are tried in each way. Of more, only one in ten is.
	manyValues = 200
	// mostNames is how many classes of a plugin are tried. Of more, these are taken evenly.
	mostNames = 50_000
)

// names are classes that these calls add, with other variants too.
func (g *migration) names(calls []*apiCall) []string {
	names := g.allNames(calls)
	if n := len(names); n > mostNames {
		for i := range mostNames {
			names[i] = names[i*n/mostNames]
		}
		names = names[:mostNames]
	}
	return names
}

func (g *migration) allNames(calls []*apiCall) []string {
	var names, variants []string
	add := func(name string) {
		names = append(names, name, g.cfg.Prefix+name)
		if rest, ok := strings.CutPrefix(name, "-"); ok && g.cfg.Prefix != "" {
			names = append(names, "-"+g.cfg.Prefix+rest)
		}
	}
	for _, c := range calls {
		switch c.name {
		case "addBase", "addUtilities", "addComponents":
			each(c.x[0], func(x any) {
				o, _ := x.(object)
				for _, p := range o {
					key, _ := p.key.(str)
					for _, m := range className.FindAllStringSubmatch(string(key), -1) {
						add(unescape(m[1]))
					}
				}
			})
		case "matchUtilities", "matchComponents":
			fns, _ := c.x[0].(object)
			for _, p := range fns {
				name := string(p.key.(str))
				values, modifiers := valuesOf(c, 1), keysOf(c, 1, "modifiers")
				for i, k := range append(keysOf(c, 1, "values"), inBrackets...) {
					if slices.ContainsFunc(values, func(v namedValue) bool { return isObject(v) && k == "["+v.as+"]" }) {
						continue // this text can stand for v in the new config
					}
					full := name + "-" + k
					if k == "DEFAULT" {
						full = name
					}
					add(full)
					if i > manyValues && i%10 != 0 {
						continue
					}
					for _, n := range []string{"-" + full, full + "/50", full + "/[0.3]"} {
						add(n)
					}
					for _, m := range modifiers[:min(len(modifiers), 1)] {
						add(full + "/" + m)
					}
					if i == 0 {
						for _, m := range modifiers {
							add(full + "/" + m)
						}
					}
				}
			}
		case "addVariant":
			variants = append(variants, c.args[0].String())
		case "matchVariant":
			name := c.args[0].String()
			for _, k := range append(keysOf(c, 2, "values"), inVariants...) {
				full := name + "-" + k
				if name == "@" {
					full = name + k
				}
				if k == "DEFAULT" {
					full = name
				}
				variants = append(variants, full, full+"/a")
			}
		}
	}
	sep := g.cfg.Separator
	for _, v := range variants {
		for _, class := range []string{
			"[--a:b]", g.cfg.Prefix + "underline", g.cfg.Prefix + "p-4", g.cfg.Prefix + "text-current", g.cfg.Prefix + "space-x-1",
			"hover" + sep + "[--a:b]", "group-hover" + sep + "[--a:b]", "before" + sep + "[--a:b]", "md" + sep + "[--a:b]",
		} {
			names = append(names, v+sep+class)
		}
		names = append(names, "hover"+sep+v+sep+"[--a:b]", "md"+sep+v+sep+"[--a:b]")
	}
	for _, n := range names[:min(len(names), 50)] {
		names = append(names, "hover"+sep+n, "!"+n)
	}
	return names
}

// keysOf are the names in one of the options of a call.
func keysOf(c *apiCall, i int, option string) []string {
	if i < len(c.args) {
		if options, ok := c.args[i].(*goja.Object); ok {
			if o, ok := options.Get(option).(*goja.Object); ok {
				return o.Keys()
			}
		}
	}
	return nil
}

// unescape is the name of a class in a selector.
func unescape(s string) string {
	return cssEscape.ReplaceAllStringFunc(s, func(e string) string {
		m := cssEscape.FindStringSubmatch(e)
		if n, err := strconv.ParseInt(m[1], 16, 32); err == nil {
			return string(rune(n))
		}
		return m[2]
	})
}

// escapeClass is a class in a selector.
func escapeClass(name string) string {
	m, _ := tailwind.JSModule("tailwindcss/lib/util/escapeClassName")
	escape, _ := m.(*tailwind.Obj).Get("default")
	return escape.(tailwind.JSFunc)(name).(string)
}
