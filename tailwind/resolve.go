package tailwind

// Port of tailwindcss 3 (MIT) src/util/resolveConfig.js,
// src/util/getAllConfigs.js, src/util/configurePlugins.js and
// src/util/normalizeConfig.js: from a config as a project writes it to the
// resolved config the engine runs on. The default config is Tailwind's own
// (default_config.json, exported by reference/export-default-config.cjs).

import (
	_ "embed"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

//go:embed default_config.json
var defaultConfigJSON []byte

// ConfigFunc is a function in a config: a theme section such as
// `({ theme }) => ({ ...theme('spacing') })`. A colour can be one too, and is
// a [ColorFunc] in the resolved theme.
type ConfigFunc func(a *FuncArgs) any

// FuncArgs are the arguments Tailwind passes to a function in a config.
type FuncArgs struct {
	// Theme looks up a theme value, or returns def when it does not exist.
	// It is nil when the function is called as a colour.
	Theme func(path string, def any) any
	// ColorOptions are what a colour is called with.
	ColorOptions
}

// PluginDef is a plugin together with the config it contributes, like
// plugin(handler, config) in JavaScript. Handler may be nil.
type PluginDef struct {
	Handler Plugin
	Config  *Obj

	// Warning, if not empty, is what a user of the plugin has to know.
	Warning string
	// Port, when set, returns the plugin that takes the place of this one if Handler
	// stops with err, or an error if there is none.
	Port func(err error) (*PluginDef, error)

	// warnings, when set, says what is wrong in the resolved config.
	warnings func(config *Obj) []string
	// configured, when set, can add to the config when it is resolved.
	configured func(cfg *Config)
}

// RegExp is a JavaScript regular expression in a config (safelist patterns).
type RegExp struct{ Source, Flags string }

func (r *RegExp) String() string { return "/" + r.Source + "/" + r.Flags }

// ---- default config ----

type defaultData struct {
	config       *Obj // stubs/config.full.js
	theme        *Obj // that of the config, with expressions in place of functions
	colors       *Obj // tailwindcss/colors
	colorAliases *Obj // deprecated name -> current name
}

var loadDefaults = sync.OnceValue(func() *defaultData {
	v, err := ParseJSON(defaultConfigJSON)
	if err != nil {
		panic("default_config.json: " + err.Error())
	}
	o := v.(*Obj)
	d := &defaultData{config: o.lookup("config").(*Obj), colors: o.lookup("colors").(*Obj), colorAliases: o.lookup("colorAliases").(*Obj)}
	for _, k := range d.colorAliases.names {
		d.colors.Set(k, d.colors.lookup(d.colorAliases.lookup(k).(string)))
	}
	d.theme = o.lookup("theme").(*Obj)
	theme := NewObj()
	for k, v := range d.theme.All() {
		theme.Set(k, decodeThemeExpr(v))
	}
	d.config.Set("theme", theme)
	return d
})

// decodeThemeExpr turns the {"$theme": ...}, {"$breakpoints": ...} and
// {"$merge": ...} expressions of default_config.json into functions.
func decodeThemeExpr(v any) any {
	switch x := v.(type) {
	case []any:
		out := makeList(len(x))
		for i, e := range x {
			out[i] = decodeThemeExpr(e)
		}
		return out
	case *Obj:
		if isThemeExpr(x) {
			return ConfigFunc(func(a *FuncArgs) any { return evalThemeExpr(x, a) })
		}
		out := NewObj()
		for k, e := range x.All() {
			out.Set(k, decodeThemeExpr(e))
		}
		return out
	}
	return v
}

func isThemeExpr(o *Obj) bool {
	return o.Len() == 1 && (o.Has("$theme") || o.Has("$breakpoints") || o.Has("$merge"))
}

func hasThemeExpr(v any) bool {
	switch x := v.(type) {
	case []any:
		return slices.ContainsFunc(x, hasThemeExpr)
	case *Obj:
		if isThemeExpr(x) {
			return true
		}
		for _, e := range x.All() {
			if hasThemeExpr(e) {
				return true
			}
		}
	}
	return false
}

func evalThemeExpr(v any, a *FuncArgs) any {
	if !hasThemeExpr(v) {
		return v
	}
	switch x := v.(type) {
	case []any:
		out := makeList(len(x))
		for i, e := range x {
			out[i] = evalThemeExpr(e, a)
		}
		return out
	case *Obj:
		if !isThemeExpr(x) {
			out := NewObj()
			for k, e := range x.All() {
				out.Set(k, evalThemeExpr(e, a))
			}
			return out
		}
		if a.Theme == nil {
			fail("config: %s can only be used in a theme section", x.names[0])
		}
		if e, ok := x.Get("$breakpoints"); ok {
			return Breakpoints(evalThemeExpr(e, a))
		}
		args, ok := x.lookup(x.names[0]).([]any)
		if !ok {
			fail("config: %s needs a list", x.names[0])
		}
		if x.Has("$merge") {
			out := NewObj()
			for _, e := range args {
				for _, kv := range forIn(evalThemeExpr(e, a)) {
					out.Set(kv.k, kv.v)
				}
			}
			return out
		}
		path, ok := "", false
		if len(args) == 1 || len(args) == 2 {
			path, ok = args[0].(string)
		}
		if !ok {
			fail(`config: $theme needs ["path"] or ["path", default]`)
		}
		var def any
		if len(args) == 2 {
			def = args[1]
		}
		return a.Theme(path, def)
	}
	return v
}

// DefaultConfig returns a copy of Tailwind's default config
// (require('tailwindcss/defaultConfig')).
func DefaultConfig() *Obj { return cloneDeep(loadDefaults().config).(*Obj) }

// DefaultTheme returns a copy of Tailwind's default theme
// (require('tailwindcss/defaultTheme')). Sections that follow other sections
// are [ConfigFunc] values.
func DefaultTheme() *Obj { return cloneDeep(loadDefaults().config.lookup("theme")).(*Obj) }

// Colors returns a copy of Tailwind's colour palette
// (require('tailwindcss/colors')).
func Colors() *Obj { return cloneDeep(loadDefaults().colors).(*Obj) }

// Breakpoints turns screens into "screen-*" widths, as the breakpoints()
// helper of a theme function does.
func Breakpoints(screens any) *Obj {
	out := NewObj()
	for _, kv := range forIn(goValue(screens)) {
		if s, ok := kv.v.(string); ok {
			out.Set("screen-"+kv.k, s)
		}
	}
	return out
}

// Negative returns the negated entries of a scale under "-" keys, as the
// negative() helper of a theme function does.
func Negative(scale any) *Obj {
	out := NewObj()
	for _, kv := range forIn(goValue(scale)) {
		if kv.v == "0" {
			continue
		}
		if s, ok := negateValue(kv.v); ok {
			out.Set("-"+kv.k, s)
		}
	}
	return out
}

func cloneDeep(v any) any {
	switch x := v.(type) {
	case []any:
		out := makeList(len(x))
		for i, e := range x {
			out[i] = cloneDeep(e)
		}
		return out
	case *Obj:
		out := x.Clone()
		for i, e := range out.few {
			out.few[i] = cloneDeep(e)
		}
		for k, e := range out.many {
			out.many[k] = cloneDeep(e)
		}
		return out
	}
	return v
}

// ---- merging ----

type keyVal struct {
	k string
	v any
}

// forIn lists what a JavaScript for...in loop visits: the keys of an object,
// the indexes of an array or a string, nothing for the rest.
func forIn(v any) []keyVal {
	var out []keyVal
	switch x := v.(type) {
	case *Obj:
		keys := x.keys()
		out = make([]keyVal, 0, len(keys))
		for _, k := range keys {
			out = append(out, keyVal{k, x.lookup(k)})
		}
	case []any:
		for i, e := range x {
			out = append(out, keyVal{fmt.Sprint(i), e})
		}
	case *jsList:
		for i, e := range x.items {
			if !x.left[i] {
				out = append(out, keyVal{fmt.Sprint(i), e})
			}
		}
	case string:
		for i, u := range utf16Encode(x) {
			out = append(out, keyVal{fmt.Sprint(i), utf16Decode([]uint16{u})})
		}
	}
	return out
}

// objOf makes an object of what forIn finds in v.
func objOf(v any) *Obj {
	o := NewObj()
	for _, kv := range forIn(v) {
		o.Set(kv.k, kv.v)
	}
	return o
}

// mergeExtensions is mergeWith({}, ...sources, mergeExtensionCustomizer).
func mergeExtensions(sources ...any) *Obj {
	target := NewObj()
	for _, s := range sources {
		for _, kv := range forIn(s) {
			old := target.lookup(kv.k)
			target.Set(kv.k, mergeExtension(old, kv.v))
		}
	}
	return target
}

func mergeExtension(merged, value any) any {
	ml, mergedIsList := merged.([]any)
	vl, valueIsList := value.([]any)
	switch {
	case mergedIsList && len(ml) > 0 && isPlainObject(ml[0]):
		// an array of objects is added to
		out := append([]any{}, ml...)
		if valueIsList {
			return append(out, vl...)
		}
		return append(out, value)
	case valueIsList && len(vl) > 0 && isPlainObject(vl[0]) && isPlainObject(merged):
		return append([]any{merged}, vl...)
	case valueIsList:
		return value
	case isPlainObject(merged) && isPlainObject(value):
		return mergeExtensions(merged, value)
	}
	return value
}

// mergeThemes combines the themes of all configs (the first one wins, per
// section) and their `extend`s. own has the sections without functions of a config.
func mergeThemes(themes []*Obj) (theme *Obj, own map[string]bool) {
	theme, own = NewObj(), map[string]bool{}
	extend := NewObj()
	for _, t := range themes {
		for k, v := range t.All() {
			if !theme.Has(k) {
				theme.Set(k, v)
				own[k] = t == loadDefaults().config.lookup("theme")
			}
		}
		e, _ := t.Get("extend")
		for _, kv := range forIn(e) {
			list, _ := extend.lookup(kv.k).([]any)
			extend.Set(kv.k, append([]any{kv.v}, list...))
		}
	}
	theme.Delete("extend")
	for k, v := range extend.All() {
		sources := append([]any{theme.lookup(k)}, v.([]any)...)
		hasFn := false
		for i, s := range sources {
			if _, ok := s.(ConfigFunc); ok {
				hasFn = true
				own[k] = own[k] && i == 0
			}
		}
		if !hasFn {
			theme.Set(k, mergeExtensions(sources...))
			continue
		}
		theme.Set(k, ConfigFunc(func(a *FuncArgs) any {
			values := make([]any, len(sources))
			for i, s := range sources {
				values[i] = s
				if f, ok := s.(ConfigFunc); ok {
					values[i] = goValue(f(a))
				}
			}
			return mergeExtensions(values...)
		}))
	}
	return theme, own
}

// ---- resolving functions ----

// maxThemeDepth stops theme sections that refer to each other in a circle
// (JavaScript runs out of stack there).
const maxThemeDepth = 500

type themeResolver struct {
	theme *Obj
	args  *FuncArgs
	depth int

	// Tailwind's own functions take all colours or spacings from another section, 40 of
	// them. It is the same for each, unless a function of the config runs in between.
	own   map[string]bool        // see mergeThemes
	inOwn bool                   // a function of one of these is running
	made  map[string]madeSection // nil when all are resolved
	runs  int                    // of functions of the config, and of parts of them
}

type madeSection struct {
	value any
	runs  int // when it was made
}

// resolveThemeFunctions calls every section that is a function.
func resolveThemeFunctions(theme *Obj, own map[string]bool) *Obj {
	r := &themeResolver{theme: theme, own: own, made: map[string]madeSection{}}
	r.args = &FuncArgs{Theme: r.resolvePath}
	out := NewObj()
	for k, v := range theme.All() {
		if f, ok := v.(ConfigFunc); ok {
			v = r.section(f, k, k)
		}
		out.Set(k, v)
	}
	r.made = nil
	return out
}

// section calls the function of a section, or returns what it gave before.
func (r *themeResolver) section(f ConfigFunc, name, path string) any {
	if m, ok := r.made[name]; ok && m.runs == r.runs {
		return m.value
	}
	runs := r.runs
	v := r.call(f, path, r.own[name])
	if r.runs == runs && r.made != nil {
		r.made[name] = madeSection{v, runs}
	}
	return v
}

func (r *themeResolver) call(f ConfigFunc, path string, own bool) any {
	if r.depth++; r.depth > maxThemeDepth {
		fail("config: theme('%s') refers to itself", path)
	}
	defer func(before bool) {
		r.depth--
		r.inOwn = before
	}(r.inOwn)
	r.inOwn = own
	v := goValue(f(r.args))
	if !own {
		r.runs++
	}
	return v
}

// callColor calls a colour that is a function; ok is false for other values.
func callColor(v any, o ColorOptions) (result any, ok bool) {
	switch f := v.(type) {
	case ConfigFunc:
		return f(&FuncArgs{ColorOptions: o}), true
	case ColorFunc:
		return f.call(o), true
	}
	return nil, false
}

// colorFuncs makes ColorFuncs of the functions left in a resolved theme. The
// objects around them are copied, because configs and the defaults share them.
// copied, if it is not nil, gets to know each copy.
func colorFuncs(v any, copied func(from, to any)) (out any, changed bool) {
	switch x := v.(type) {
	case []any:
		list := append([]any{}, x...)
		for i, e := range x {
			if f, ok := colorFuncs(e, copied); ok {
				list[i], changed = f, true
			}
		}
		if changed {
			if copied != nil {
				copied(x, list)
			}
			return list, true
		}
	case *Obj:
		o := x
		for k, e := range x.All() {
			if f, ok := colorFuncs(e, copied); ok {
				if !changed {
					o, changed = x.Clone(), true
				}
				o.Set(k, f)
			}
		}
		if changed && copied != nil {
			copied(x, o)
		}
		return o, changed
	case ConfigFunc:
		return ColorFunc(func(o ColorOptions) (c any, err error) {
			defer catchBuildError(&err)
			return x(&FuncArgs{ColorOptions: o}), nil
		}), true
	}
	return v, false
}

var themePathAlphaRe = lazyregexp.New(jsRe(`^(.*?)\s*/\s*([^/]+)$`))

// resolvePath is theme(key, def) in a function of the theme.
func (r *themeResolver) resolvePath(key string, def any) any {
	if !r.inOwn {
		r.runs++
	}
	type themePath struct {
		parts    []string
		alpha    string
		hasAlpha bool
	}
	parts := toPath(key)
	if len(parts) == 0 {
		return def
	}
	paths := []themePath{{parts: parts}}
	// A path that was a list has no opacity. It starts with a bracket.
	if strings.Contains(key, "/") && key[0] != '[' {
		if m := themePathAlphaRe.FindStringSubmatch(key); m != nil {
			paths = append(paths, themePath{toPath(m[1]), m[2], true})
		}
	}
	for _, p := range paths {
		var val any = r.theme
		for i := 0; val != nil && i < len(p.parts); i++ {
			val, _ = lookupPath(val, p.parts[i:i+1])
			if p.hasAlpha && i == len(p.parts)-1 {
				continue
			}
			if f, ok := val.(ConfigFunc); ok && i == 0 {
				val = r.section(f, p.parts[0], key)
			} else if ok {
				val = r.call(f, key, false)
			} else if c, ok := callColor(val, ColorOptions{}); ok {
				val = c
				r.runs++
			}
		}
		if val == nil {
			continue
		}
		if p.hasAlpha {
			if c, ok := callColor(val, ColorOptions{OpacityValue: p.alpha}); ok {
				r.runs++
				return c
			}
			color := parseColorFormat(val)
			return withAlphaValue(color, p.alpha, toColorValue(color))
		}
		if o, ok := val.(*Obj); ok {
			return cloneDeep(o)
		}
		return val
	}
	return def
}

// ---- resolveConfig ----

type configResolver struct {
	configs  []*Obj // that of the user and its presets
	plugins  map[*Obj][]*PluginDef
	entries  map[*Obj][]any     // the plugins as JavaScript has them, see Config.JS
	withPort []*PluginDef       // those of the plugins that have a port
	copied   func(from, to any) // see colorFuncs
	warnings []string
	known    []string // the warnings before the config is resolved
}

func (r *configResolver) warn(format string, a ...any) {
	s := fmt.Sprintf(format, a...)
	if !containsStr(r.warnings, s) {
		r.warnings = append(r.warnings, s)
	}
}

// ResolveConfig resolves a config as written in tailwind.config.js
// (resolveConfig in Tailwind): presets, the default theme, `extend`, plugin
// configs, theme functions and defaults. Values are the ones [Obj] documents,
// plus [ConfigFunc] and [ColorFunc] for functions, [*RegExp] in the safelist, and
// for plugins [Plugin], [*PluginDef], the name of a Go plugin ([PluginNames]) or
// ["name", options]. plugins are enabled besides the config's own.
func ResolveConfig(user *Obj, plugins ...any) (cfg *Config, err error) {
	return resolveConfig(user, nil, plugins...)
}

func resolveConfig(user *Obj, copied func(from, to any), plugins ...any) (cfg *Config, err error) {
	defer catchBuildError(&err)
	if user == nil {
		user = NewObj()
	}
	if len(plugins) > 0 {
		list, ok := user.lookup("plugins").([]any)
		if !ok && user.lookup("plugins") != nil {
			fail("config: plugins is not a list")
		}
		user = user.Clone()
		user.Set("plugins", append(list[:len(list):len(list)], plugins...))
	}
	r := &configResolver{configs: getAllConfigs(user, 0), plugins: map[*Obj][]*PluginDef{}, entries: map[*Obj][]any{}, copied: copied}
	r.withPluginConfigs(r.configs, 0) // to find all plugins
	r.known = r.warnings
	for {
		cfg, failed, err := r.try()
		if err == nil {
			return cfg, nil
		}
		if failed == nil {
			failed = r.guilty(err)
		}
		if failed == nil {
			return nil, err
		}
		port, err := failed.Port(err)
		if err != nil {
			return nil, err
		}
		r.replace(failed, port)
	}
}

// try resolves the config, and runs the plugins that have a port: only then the reader of
// configs gets to code in them that it can't run. failed is the one that stopped with err.
func (r *configResolver) try() (cfg *Config, failed *PluginDef, err error) {
	defer catchBuildError(&err)
	cfg, defs := r.resolve()
	for _, failed = range defs {
		if failed.Port != nil && failed.Handler != nil {
			failed.Handler(&PluginAPI{ctx: emptyContext(cfg, true)})
		}
	}
	return cfg, nil, nil
}

// guilty finds the plugin whose part of the theme is the reason for err: with its port in
// its place there is no error, or another one that comes later.
func (r *configResolver) guilty(err error) *PluginDef {
	for _, d := range r.withPort {
		port, err := d.Port(err)
		if err != nil {
			continue
		}
		r.replace(d, port)
		_, failed, err := r.try()
		r.replace(port, d)
		if err == nil || failed != nil {
			return d
		}
	}
	return nil
}

func (r *configResolver) replace(old, by *PluginDef) {
	for _, defs := range r.plugins {
		for i := range defs {
			if defs[i] == old {
				defs[i] = by
			}
		}
	}
}

// resolve returns the config and its plugins, in the order in which they run.
func (r *configResolver) resolve() (cfg *Config, defs []*PluginDef) {
	r.warnings = slices.Clone(r.known)
	all := append(r.withPluginConfigs(r.configs, 0), NewObj("prefix", "", "important", false, "separator", ":"))

	var themes []*Obj
	for _, c := range all {
		t, _ := c.lookup("theme").(*Obj)
		if v, ok := c.Get("theme"); ok && v != nil && t == nil {
			fail("config: theme is not an object")
		}
		if t != nil {
			themes = append(themes, t)
		}
	}
	theme, _ := colorFuncs(resolveThemeFunctions(mergeThemes(themes)), r.copied)
	resolved := NewObj("theme", theme)
	enabled, changed := corePluginList, false
	for i := len(all) - 1; i >= 0; i-- {
		if v := all[i].lookup("corePlugins"); v != nil {
			enabled, changed = configurePlugins(v, enabled), true
		}
	}
	corePlugins := make([]any, len(enabled))
	for i, name := range enabled {
		corePlugins[i] = name
	}
	resolved.Set("corePlugins", nil)
	resolved.Set("plugins", nil)
	for _, c := range all {
		for k, v := range c.All() {
			if !resolved.Has(k) {
				resolved.Set(k, v)
			}
		}
	}
	if changed {
		resolved.Set("corePlugins", corePlugins)
	}
	cfg = r.newConfig(resolved)
	// Preset plugins run before the plugins of the config that uses them.
	entries := []any{}
	for i := len(r.configs) - 1; i >= 0; i-- {
		entries = append(entries, r.entries[r.configs[i]]...)
		for _, p := range r.pluginsOf(r.configs[i]) {
			defs = append(defs, p)
			if p.Handler != nil {
				cfg.Plugins = append(cfg.Plugins, p.Handler)
			}
			if p.Warning != "" {
				r.warn("%s", p.Warning)
			}
			if p.warnings != nil {
				for _, w := range p.warnings(resolved) {
					r.warn("%s", w)
				}
			}
			if p.configured != nil {
				p.configured(cfg)
			}
		}
	}
	cfg.Warnings = r.warnings
	cfg.js = resolved.Clone()
	cfg.js.Set("plugins", entries)
	cfg.js.Set("corePlugins", corePlugins)
	return cfg, defs
}

func getAllConfigs(config *Obj, depth int) []*Obj {
	if depth > 100 {
		fail("config: a preset includes itself")
	}
	presets := []any{loadDefaults().config}
	if v := config.lookup("presets"); v != nil {
		list, ok := v.([]any)
		if !ok {
			fail("config: presets is not a list")
		}
		presets = list
	}
	out := []*Obj{config}
	if future, all := flags(config.lookup("future")); true {
		if all || future["respectDefaultRingColorOpacity"] {
			out = append(out, NewObj("theme", NewObj("ringColor", ConfigFunc(func(a *FuncArgs) any {
				o := NewObj("DEFAULT", "#3b82f67f")
				for _, kv := range forIn(a.Theme("colors", nil)) {
					o.Set(kv.k, kv.v)
				}
				return o
			}))))
		}
		if all || future["disableColorOpacityUtilitiesByDefault"] {
			out = append(out, NewObj("corePlugins", NewObj("backgroundOpacity", false, "borderOpacity", false,
				"divideOpacity", false, "placeholderOpacity", false, "ringOpacity", false, "textOpacity", false)))
		}
	}
	for i := len(presets) - 1; i >= 0; i-- {
		preset := presets[i]
		if f, ok := preset.(ConfigFunc); ok {
			preset = goValue(f(&FuncArgs{}))
		}
		o, ok := preset.(*Obj)
		if !ok {
			if isNullish(preset) {
				fail("config: presets[%d] is not a config", i)
			}
			o = NewObj() // such as the false in [isProduction && preset]
		}
		out = append(out, getAllConfigs(o, depth+1)...)
	}
	return out
}

// withPluginConfigs is extractPluginConfigs: each config is followed by the
// configs its plugins contribute.
func (r *configResolver) withPluginConfigs(configs []*Obj, depth int) []*Obj {
	if depth > 100 {
		fail("config: a plugin includes itself")
	}
	var out []*Obj
	for _, c := range configs {
		out = append(out, c)
		for _, p := range r.pluginsOf(c) {
			if p.Config != nil {
				out = append(out, r.withPluginConfigs([]*Obj{p.Config}, depth+1)...)
			}
		}
	}
	return out
}

func (r *configResolver) pluginsOf(c *Obj) []*PluginDef {
	if defs, ok := r.plugins[c]; ok {
		return defs
	}
	var defs []*PluginDef
	var entries []any
	switch list := c.lookup("plugins").(type) {
	case nil, float64: // a resolved config exported as JSON holds a count
	case []any:
		for i, v := range list {
			d := r.pluginDef(v, i)
			if d == nil {
				if name, ok := v.(jsread.PluginName); ok {
					v = string(name)
				}
				entries = append(entries, v)
				continue
			}
			if d.Handler == nil && d.Config == nil && d.Warning == "" {
				r.warn("plugins[%d] in your Tailwind CSS configuration has neither a function nor a config, so it adds nothing.", i)
			}
			defs, entries = append(defs, d), append(entries, d)
			if d.Port != nil {
				r.withPort = append(r.withPort, d)
			}
		}
	default:
		fail("config: plugins is not a list")
	}
	r.plugins[c], r.entries[c] = defs, entries
	return defs
}

func (r *configResolver) pluginDef(v any, i int) *PluginDef {
	switch x := v.(type) {
	case *PluginDef:
		return x
	case PluginDef:
		return &x
	case Plugin:
		return &PluginDef{Handler: x}
	case func(*PluginAPI):
		return &PluginDef{Handler: x}
	case bool: // `condition && plugin`
		if !x {
			return nil
		}
	case string:
		return r.namedPlugin(x, nil)
	case jsread.PluginName:
		var hint string
		if _, ok := namedPlugins[string(x)]; ok {
			hint = fmt.Sprintf(" The plugin itself is require(%q).", x)
		}
		r.warn("plugins[%d] in your Tailwind CSS configuration is the text %q and not a plugin, so it adds nothing.%s", i, x, hint)
		return nil
	case []any:
		if len(x) == 0 || len(x) > 2 {
			break
		}
		if name, ok := x[0].(string); ok {
			var opts *Obj
			if len(x) == 2 && x[1] != nil {
				if opts, ok = x[1].(*Obj); !ok {
					fail("config: the options of plugin %q are not an object", name)
				}
			}
			return r.namedPlugin(name, opts)
		}
	case *Obj:
		h, _ := x.Get("handler")
		d := &PluginDef{}
		d.Config, _ = x.lookup("config").(*Obj)
		switch f := h.(type) {
		case Plugin:
			d.Handler = f
		case func(*PluginAPI):
			d.Handler = f
		}
		return d
	}
	fail("config: plugins[%d] is not a plugin", i)
	return nil
}

func (r *configResolver) namedPlugin(name string, options *Obj) *PluginDef {
	d, err := NewPlugin(name, options)
	if err != nil {
		fail("config: %v", err)
	}
	return d
}

// configurePlugins applies a corePlugins setting (a list, or an object or
// false switching plugins off) to the plugins enabled so far.
func configurePlugins(setting any, plugins []string) []string {
	switch x := setting.(type) {
	case []any:
		out := []string{}
		for _, v := range x {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case bool:
		if x {
			return plugins
		}
		return []string{}
	case *Obj:
		out := []string{}
		for _, p := range plugins {
			if v, ok := x.Get(p); !ok || v != false {
				out = append(out, p)
			}
		}
		for k, v := range x.All() {
			if v != false && !containsStr(out, k) {
				out = append(out, k)
			}
		}
		return out
	}
	fail("config: corePlugins must be a list, an object or false")
	return nil
}

// ---- normalizeConfig ----

var bogusBracesRe = lazyregexp.New(`\{([^,]*?)\}`)

// newConfig makes the engine's config of a resolved one (normalizeConfig):
// everything but the plugins.
func (r *configResolver) newConfig(o *Obj) *Config {
	c := &Config{Important: false, Separator: ":", DarkMode: "media", resolved: o}
	c.Theme, _ = o.lookup("theme").(*Obj)
	switch p := o.lookup("prefix").(type) {
	case nil:
	case string:
		c.Prefix = p
	case ConfigFunc:
		r.warn("As of Tailwind CSS v3.0, `prefix` cannot be a function. Update `prefix` in your configuration to be a string to eliminate this warning.")
	default:
		fail("config: prefix is not a string")
	}
	switch s := o.lookup("separator").(type) {
	case nil:
	case string:
		if s == "-" {
			fail("The '-' character cannot be used as a custom separator in JIT mode due to parsing ambiguity. Please use another character like '_' instead.")
		}
		if s != "" {
			c.Separator = s
		}
	default:
		fail("config: separator is not a string")
	}
	switch i := o.lookup("important").(type) {
	case nil:
	case bool, string:
		c.Important = i
	default:
		fail("config: important must be true, false or a selector")
	}
	if d := o.lookup("darkMode"); d != nil {
		c.DarkMode = d
	}
	switch mode, selector := c.darkMode(); mode {
	case false:
		r.warn("The `darkMode` option in your Tailwind CSS configuration is set to `false`, which now behaves the same as `media`. Change `darkMode` to `media` or remove it entirely.")
	case "variant":
		formats, ok := selector.([]any)
		if !ok {
			formats = []any{selector}
		}
		for _, f := range formats {
			if f == ".dark" {
				r.warn("When using `variant` for `darkMode`, you must provide a selector. Example: `darkMode: [\"variant\", \".your-selector &\"]`")
			} else if s, ok := f.(string); ok && !strings.Contains(s, "&") {
				r.warn("When using `variant` for `darkMode`, your selector must contain `&`. Example `darkMode: [\"variant\", \".your-selector &\"]`")
			}
		}
	}
	c.future, c.allFuture = flags(o.lookup("future"))
	c.experimental, c.allExperimental = flags(o.lookup("experimental"))
	if on := experimentalFlags(o.lookup("experimental")); len(on) > 0 {
		r.warn("You have enabled experimental features: %s. Experimental features in Tailwind CSS are not covered by semver, may introduce breaking changes, and can change at any time.", strings.Join(on, ", "))
	}
	if list, ok := o.lookup("corePlugins").([]any); ok {
		c.CorePlugins = configurePlugins(list, nil)
	}

	content, _ := o.lookup("content").(*Obj)
	purge, _ := o.lookup("purge").(*Obj)
	purgeOptions, _ := purge.lookup("options").(*Obj)
	r.checkContent(o)
	firstList := func(vs ...any) []any {
		for _, v := range vs {
			if l, ok := v.([]any); ok {
				return l
			}
		}
		return nil
	}
	safelist := firstList(o.lookup("safelist"), content.lookup("safelist"), purge.lookup("safelist"), purgeOptions.lookup("safelist"))
	r.addSafelist(c, safelist)
	blocklist, ok := o.lookup("blocklist").([]any)
	for _, v := range blocklist {
		s, isStr := v.(string)
		ok = ok && isStr
		c.Blocklist = append(c.Blocklist, s)
	}
	if !ok && o.lookup("blocklist") != nil {
		c.Blocklist, blocklist = nil, nil
		r.warn("The `blocklist` option must be an array of strings.")
	}
	c.contentRelative = content.lookup("relative") == true || c.flagEnabled("relativeContentPathsByDefault")
	files := firstList(o.lookup("purge"), purge.lookup("content"), o.lookup("content"), content.lookup("content"), content.lookup("files"))
	for _, f := range files {
		switch x := f.(type) {
		case string:
			c.Content = append(c.Content, x)
			if bogusBracesRe.MatchString(x) {
				r.warn("The glob pattern %s in your Tailwind CSS configuration is invalid. Update it to %s to silence this warning.", x, bogusBracesRe.ReplaceAllString(x, "$1"))
			}
		case *Obj:
			if raw, ok := x.lookup("raw").(string); ok {
				ext, _ := x.lookup("extension").(string)
				c.RawContent = append(c.RawContent, RawContent{raw, ext})
			}
		}
	}
	firstOf := func(vs ...any) any {
		for _, v := range vs {
			if truthy(v) {
				return v
			}
		}
		return nil
	}
	contentOptions, _ := content.lookup("options").(*Obj)
	extract, transform := NewObj(), NewObj()
	c.addContentFuncs("extract", extract, firstOf(purgeOptions.lookup("defaultExtractor"), contentOptions.lookup("defaultExtractor")))
	c.addContentFuncs("extract", extract, firstOf(purge.lookup("extract"), content.lookup("extract"), purgeOptions.lookup("extractors"), contentOptions.lookup("extractors")))
	c.addContentFuncs("transform", transform, firstOf(purge.lookup("transform"), content.lookup("transform")))
	// For config() in a plugin, which has these in one form, however they are written.
	o.Set("safelist", safelist)
	o.Set("blocklist", blocklist)
	o.Set("prefix", c.Prefix)
	o.Set("content", NewObj("relative", c.contentRelative, "files", files, "extract", extract, "transform", transform))
	return c
}

// addContentFuncs reads content.extract and content.transform: a function, or
// an object of functions by file extension. The extractors of Tailwind 2 are a
// list of { extractor, extensions }. They are in all by their extensions then.
func (c *Config) addContentFuncs(name string, all *Obj, v any) {
	add := func(ext string, f any) {
		all.Set(ext, f)
		if isNullish(f) {
			return
		}
		switch f := f.(type) {
		case func(string) []string:
			if name == "extract" {
				if c.Extract == nil {
					c.Extract = map[string]func(string) []string{}
				}
				c.Extract[ext] = f
				return
			}
		case func(string) string:
			if name == "transform" {
				if c.Transform == nil {
					c.Transform = map[string]func(string) string{}
				}
				c.Transform[ext] = f
				return
			}
		}
		fail("config: content.%s is not a function go4wind can call", name)
	}
	list, isList := v.([]any)
	for _, e := range list {
		o, _ := e.(*Obj)
		extensions, ok := o.lookup("extensions").([]any)
		if !ok {
			fail("config: an extractor in a list needs extensions, such as ['html']")
		}
		for _, ext := range extensions {
			add(jsString(ext), o.lookup("extractor"))
		}
	}
	if o, ok := v.(*Obj); ok {
		for ext, f := range o.All() {
			add(ext, f)
		}
	} else if !isList && v != nil {
		add("DEFAULT", v)
	}
}

func (r *configResolver) addSafelist(c *Config, list []any) {
	for i, v := range list {
		switch x := v.(type) {
		case string:
			if x != "" {
				c.Safelist = append(c.Safelist, x)
			}
			continue
		case nil, bool:
			continue
		case SafelistPattern:
			c.SafelistPatterns = append(c.SafelistPatterns, x)
			continue
		case *RegExp:
			r.warn("Regular expressions in `safelist` work differently in Tailwind CSS v3.0: %s is ignored, write { pattern: %s } instead.", x, x)
			continue
		case *Obj:
			if re, ok := x.lookup("pattern").(*RegExp); ok {
				p := SafelistPattern{Pattern: re.Source, Flags: re.Flags}
				vs, _ := x.lookup("variants").([]any)
				for _, v := range vs {
					p.Variants = append(p.Variants, jsString(v))
				}
				c.SafelistPatterns = append(c.SafelistPatterns, p)
				continue
			}
		}
		fail("config: safelist[%d] is neither a class nor a { pattern } object", i)
	}
}

// checkContent warns about a content option Tailwind 3 does not expect.
func (r *configResolver) checkContent(o *Obj) {
	fileOK := func(v any) bool {
		if _, ok := v.(string); ok {
			return true
		}
		f, _ := v.(*Obj)
		if _, ok := f.lookup("raw").(string); !ok {
			return false
		}
		ext := f.lookup("extension")
		_, isStr := ext.(string)
		return ext == nil || isStr
	}
	allOK := func(list []any) bool {
		for _, f := range list {
			if !fileOK(f) {
				return false
			}
		}
		return true
	}
	valid := o.lookup("purge") == nil
	switch x := o.lookup("content").(type) {
	case []any:
		valid = valid && allOK(x)
	case *Obj:
		for _, k := range x.names {
			valid = valid && containsStr([]string{"files", "relative", "extract", "transform"}, k)
		}
		if files, ok := x.lookup("files").([]any); ok {
			rel, hasRel := x.Get("relative")
			_, isBool := rel.(bool)
			valid = valid && allOK(files) && (!hasRel || rel == nil || isBool)
		}
	default:
		valid = false
	}
	if !valid {
		r.warn("The `purge`/`content` options have changed in Tailwind CSS v3.0. Update your configuration file to eliminate this warning.")
	}
}

// lookup returns the value at key, nil when o or the key is missing.
func (o *Obj) lookup(key string) any {
	v, _ := o.Get(key)
	return v
}

// PluginNames lists the Go plugins that can be enabled by name.
func PluginNames() []string {
	var out []string
	for k := range namedPlugins {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// NewPlugin returns a Go plugin by name, with options as its JavaScript
// original takes them (nil for none), such as
// NewPlugin("@tailwindcss/forms", NewObj("strategy", "class")).
func NewPlugin(name string, options *Obj) (*PluginDef, error) {
	f, ok := namedPlugins[name]
	if !ok {
		return nil, fmt.Errorf("plugin %q is not available in Go (available: %s)", name, strings.Join(PluginNames(), ", "))
	}
	return f(options)
}
