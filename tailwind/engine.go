package tailwind

// Port of tailwindcss src/lib/setupContextUtils.js (plugin API and registration).

import (
	"slices"
	"strings"
)

// notOnDemand is the key for rules that are always generated (JS NOT_ON_DEMAND).
const notOnDemand = "\x00*"

// TypeSpec is a matchUtilities value type ("color", "length", "any" ...).
type TypeSpec struct {
	Type             string
	PreferOnConflict bool
}

// UtilOptions are the options of AddUtilities and AddComponents.
type UtilOptions struct {
	// RespectPrefix puts the config's prefix before the class names.
	RespectPrefix bool
	// RespectImportant applies the config's important setting to the styles.
	RespectImportant bool

	preserveSource bool // the space of the input stylesheet stays
	// Those of MatchUtilities and MatchComponents, see MatchOptions
	types                  []TypeSpec
	given                  *Obj // what values returns, unless it works them out
	values                 func() *Obj
	supportsNegativeValues bool
	modifiers              any
}

type pluginEntry struct {
	sort    ruleOffset
	layer   string
	options *UtilOptions
	static  *Node
	fn      func(modifier string, isOnlyPlugin bool) []*Obj
}

// UtilityFn builds declarations for a matched value. modifier is nil when absent.
type UtilityFn func(value any, modifier any) []*Obj

// NamedUtility is one entry of a matchUtilities call (kept ordered).
type NamedUtility struct {
	Name string
	Fn   UtilityFn
}

// VariantOptions are the options of MatchVariant.
type VariantOptions struct {
	// Values are the names that values have: with "wide": "1200px", a class can
	// be written with wide in place of [1200px].
	Values *Obj
	// Sort says which of two values comes first in the stylesheet: a negative
	// number for a, a positive one for b.
	Sort func(a, b VariantValue) int

	// Variants with the same id are sorted together, by their value.
	id, value any
	// Variants that this one comes before in the stylesheet, if they are there
	// already. By default a variant comes after all of them.
	before       []string
	noPrefix     bool // the config's prefix is not put before the classes in the selector
	matchVariant bool
	isValue      bool // it is another variant with one of its values
}

// VariantValue is what [VariantOptions.Sort] compares: in supports-[grid]/name,
// the value "grid" with the modifier "name".
type VariantValue struct {
	Value    any
	Modifier any // nil if there is none
}

type variantTuple struct {
	sort      ruleOffset
	fn        variantFn
	container *Node
}

// Context holds everything registered by plugins for one config.
type Context struct {
	cfg              *Config
	candidateRuleMap map[string][]*pluginEntry
	offs             *offsets
	variantList      []string
	variantFns       map[string][]variantFn
	variantFnOrder   []string
	variantMap       map[string][]*variantTuple
	variantOptions   map[string]*VariantOptions
	variantID        int

	notClassCache      map[string]bool
	ambiguous          map[string]bool // classes that could be from several plugins, which have no rules
	classCache         map[string]bool
	classMatches       map[string][]*match
	opts               Options
	command            bool // see emptyContext
	applyClassCache    map[string][]applyEntry
	candidateRuleCache map[string][]*sortedRule
	ruleCache          []*sortedRule
	classList          []classEntry
	notValues          map[*Obj]string // see PluginAPI.values
	builder            *Builder        // what the Context builds for, if it is one
	changed            *ownTheme       // if a plugin changed the theme: cfg is a copy of changed.cfg then
	isShared           bool            // it has maps of another Context, see ownVariants
	asking             **Context       // which one asks the plugins, among this one and its forks
	asksCommand        bool            // a plugin of the config wants to know command
}

// PluginAPI is what plugins receive.
type PluginAPI struct {
	ctx  *Context
	warn func(string) // gets what a plugin in JavaScript writes with console.warn and console.error
	// Those of another engine, from NewPluginAPI
	functions *Obj
	colors    *Obj

	places *Places // for Tailwind 4, see SetPlaces

	added *[]func(js *Obj) // what a plugin adds with JS, or nil; see once
}

// NewContext registers core plugins, variants and the config's plugins.
func NewContext(cfg *Config) *Context { return newContext(cfg, Options{}, false) }

// emptyContext is a Context without any plugins. command is for a build like that of the
// command tailwindcss.
func emptyContext(cfg *Config, command bool) *Context {
	ctx := &Context{
		cfg:                cfg,
		command:            command,
		candidateRuleMap:   map[string][]*pluginEntry{},
		offs:               newOffsets(),
		variantFns:         map[string][]variantFn{},
		variantMap:         map[string][]*variantTuple{},
		variantOptions:     map[string]*VariantOptions{},
		notClassCache:      map[string]bool{},
		ambiguous:          map[string]bool{},
		classCache:         map[string]bool{},
		classMatches:       map[string][]*match{},
		candidateRuleCache: map[string][]*sortedRule{},
		notValues:          map[*Obj]string{},
		asking:             new(*Context),
	}
	for _, b := range cfg.Blocklist {
		ctx.notClassCache[b] = true
	}
	return ctx
}

// newContext is NewContext with the options of a build.
func newContext(cfg *Config, opts Options, command bool) *Context {
	ctx := emptyContext(cfg, command)
	ctx.opts = opts
	api := ctx.api()

	enabled := map[string]bool{}
	if cfg.CorePlugins == nil {
		for _, n := range corePluginList {
			enabled[n] = true
		}
	} else {
		for _, n := range cfg.CorePlugins {
			enabled[n] = true
		}
	}
	for _, name := range corePluginList {
		if enabled[name] {
			if p := corePlugins()[name]; p != nil {
				p(api)
			}
		}
	}
	for _, name := range []string{"childVariant", "pseudoElementVariants", "pseudoClassVariants", "hasVariants", "ariaVariants", "dataVariants"} {
		variantPlugins[name](api)
	}
	for _, p := range cfg.Plugins {
		p(api)
	}
	after := []string{"supportsVariants", "reducedMotionVariants", "prefersContrastVariants", "screenVariants", "orientationVariants", "directionVariants", "darkVariants", "forcedColorsVariants", "printVariant"}
	if isLegacyDarkMode(cfg.DarkMode) {
		after = []string{"supportsVariants", "reducedMotionVariants", "prefersContrastVariants", "darkVariants", "screenVariants", "orientationVariants", "directionVariants", "forcedColorsVariants", "printVariant"}
	}
	for _, name := range after {
		variantPlugins[name](api)
	}

	ctx.offs.recordVariants(ctx.variantList, func(v string) int { return len(ctx.variantFns[v]) })
	for _, name := range ctx.variantFnOrder {
		fns := ctx.variantFns[name]
		tuples := make([]*variantTuple, len(fns))
		for i, f := range fns {
			tuples[i] = &variantTuple{sort: ctx.offs.forVariant(name, i), fn: f}
		}
		ctx.variantMap[name] = tuples
	}
	return ctx
}

// api is what plugins get that add something to the Context. What they warn about later is for
// the fork that needs a rule of them.
func (c *Context) api() *PluginAPI {
	*c.asking = c
	return &PluginAPI{ctx: c, warn: func(message string) { (*c.asking).warn(message) }}
}

// isCommand reports whether the build is like that of the command tailwindcss.
func (a *PluginAPI) isCommand() bool {
	a.ctx.asksCommand = true
	return a.ctx.command
}

func isLegacyDarkMode(d any) bool {
	if s, ok := d.(string); ok {
		return s == "class"
	}
	if a, ok := d.([]any); ok && len(a) > 0 {
		return a[0] == "class"
	}
	return false
}

// ---- theme / config access ----

// Theme returns theme(path) with the section's value transform applied. A
// missing value is def when given, else nil. The empty path is the whole theme.
func (a *PluginAPI) Theme(path string, def ...any) any {
	var d any
	if len(def) > 0 {
		d = def[0]
	}
	if a.functions != nil {
		return a.call("theme", path, d)
	}
	return a.theme(toPath(path), d)
}

func (a *PluginAPI) theme(path []string, def any) any {
	if len(path) == 0 {
		return a.ctx.cfg.Theme
	}
	v, _ := lookupPath(a.ctx.cfg.Theme, path)
	if v == nil {
		if v = def; v == nil {
			return nil
		}
	}
	return a.ctx.postcss().transformThemeValue(path[0], v, ColorOptions{})
}

// colorsOf returns theme(section) for the colours of a utility. When that is a list,
// Tailwind makes one text of it for backgroundColor, and bg-0 has the first letter
// of that. A function is in the text as its source, which is not known here: the
// text ends in front of it.
func (a *PluginAPI) colorsOf(section string) any {
	if section == "backgroundColor" {
		list, _ := a.ctx.cfg.Theme.lookup(section).([]any)
		if i := slices.IndexFunc(list, hasFunction); i >= 0 {
			return a.ctx.postcss().transformThemeValue(section, append(slices.Clone(list[:i]), ""), ColorOptions{})
		}
	}
	return a.Theme(section)
}

// hasFunction reports whether v is a colour that is a function, or a list with one.
func hasFunction(v any) bool {
	if list, ok := v.([]any); ok {
		return slices.ContainsFunc(list, hasFunction)
	}
	_, ok := v.(ColorFunc)
	return ok
}

// ThemeObj returns theme(path) as the values of a utility or a variant.
func (a *PluginAPI) ThemeObj(path string) *Obj {
	return a.values(a.Theme(path))
}

// themeEntries is ThemeObj for a plugin that goes through the section, which JavaScript can't
// do with nothing.
func (a *PluginAPI) themeEntries(section string) *Obj {
	v := a.Theme(section)
	if isNullish(v) {
		fail("a plugin needs theme('%s'), which is not there", section)
	}
	return a.values(v)
}

// values returns v the way JavaScript finds values in it: a list has them under
// their indexes. Nothing is found in a text or a number either, but there
// Tailwind stops at the first class that asks for one.
func (a *PluginAPI) values(v any) *Obj {
	switch v := v.(type) {
	case *Obj:
		return v
	case []any:
		return objOf(v)
	case string, float64, bool:
		if truthy(v) {
			o := NewObj()
			a.ctx.notValues[o] = jsString(v)
			return o
		}
	}
	return nil
}

// Config returns the config of Tailwind 3. With Tailwind 4 it is empty:
// ConfigValue works with both.
func (a *PluginAPI) Config() *Config {
	if a.functions != nil {
		return &Config{}
	}
	return a.ctx.cfg
}

// ConfigValue returns config(path), or def when it does not exist: a value of
// the resolved config, keys Tailwind does not know included. The empty path
// is the whole config.
func (a *PluginAPI) ConfigValue(path string, def any) any {
	if a.functions != nil {
		return a.call("config", path, def)
	}
	if path == "" {
		return a.configValue(nil, def)
	}
	return a.configValue(strings.Split(path, "."), def)
}

func (a *PluginAPI) configValue(path []string, def any) any {
	if v, _ := lookupPath(a.ctx.cfg.Object(), path); v != nil {
		return v
	}
	return def
}

// Prefix applies the configured prefix to a selector.
func (a *PluginAPI) Prefix(sel string) string {
	if a.functions != nil {
		return jsString(a.call("prefix", sel))
	}
	if a.ctx.cfg.Prefix == "" {
		return sel
	}
	return prefixSelector(a.ctx.cfg.Prefix, sel, false)
}

// prefixSelector puts the prefix on every class of a selector
// (util/prefixSelector.js). With prependNegative a class that starts with a
// minus keeps it in front: ".-mt-1" becomes ".-tw-mt-1", not ".tw--mt-1".
func prefixSelector(prefix, sel string, prependNegative bool) string {
	if prefix == "" {
		return sel
	}
	r := parseSelector(sel)
	r.prefixClasses(prefix, prependNegative)
	return r.String()
}

func (r *selRoot) prefixClasses(prefix string, prependNegative bool) {
	r.walk(func(n *selNode) bool {
		if n.kind == selClass {
			if prependNegative && strings.HasPrefix(n.value, "-") {
				n.setClassValue("-" + prefix + n.value[1:])
			} else {
				n.setClassValue(prefix + n.value)
			}
		}
		return true
	})
}

// ---- registration ----

// withIdentifiers pairs every node with each candidate it contains.
func (v postcssVersion) withIdentifiers(nodes []*Node) [][2]any {
	var out [][2]any
	for _, node := range nodes {
		nonOnDemand := false
		var classes []string
		read := func(r *Node) {
			if plainClass(r.Selector) {
				classes = append(classes, r.Selector[1:])
				return
			}
			r.readSelector(func() {
				for _, s := range r.selectors(v) {
					c := getClassesIgnoringNot(s)
					if len(c) == 0 {
						nonOnDemand = true
					}
					classes = append(classes, c...)
				}
			})
		}
		if node.Type == RuleNode {
			read(node)
		} else if node.Type == AtRuleNode {
			node.WalkRules(read)
		}
		if nonOnDemand || len(classes) == 0 {
			classes = append([]string{notOnDemand}, classes...)
		}
		for _, c := range classes {
			out = append(out, [2]any{c, node})
		}
	}
	return out
}

func (v postcssVersion) toNodes(styles []any) []*Node {
	var out []*Node
	for _, s := range styles {
		switch x := s.(type) {
		case *Node:
			out = append(out, x)
		case *Obj:
			out = append(out, v.parseObjectStyles(x)...)
		case []*Obj:
			out = append(out, v.parseObjectStyles(x...)...)
		case []*Node:
			out = append(out, x...)
		default:
			switch x := goValue(s).(type) {
			case *Obj:
				out = append(out, v.parseObjectStyles(x)...)
			case []any:
				out = append(out, v.toNodes(x)...)
			}
		}
	}
	return out
}

// identified are the nodes of styles, each with the candidates that it contains.
func (c *Context) identified(styles []any) [][2]any {
	v := c.postcss()
	return v.withIdentifiers(v.toNodes(styles))
}

// postcss is the version of PostCSS that the build is as with.
func (c *Context) postcss() postcssVersion { return parsePostCSSVersion(c.opts.PostCSSVersion) }

func (c *Context) addEntry(key string, e *pluginEntry) {
	c.candidateRuleMap[key] = append(c.candidateRuleMap[key], e)
}

func (c *Context) prefixIdentifier(id string, respect bool) string {
	if id == notOnDemand || !respect {
		return id
	}
	return c.cfg.Prefix + id
}

// AddBase registers base styles ([*Obj], []*Obj or [*Node] values).
func (a *PluginAPI) AddBase(styles ...any) {
	if a.functions != nil {
		for _, s := range styles {
			a.call("addBase", styleValue(s))
		}
		return
	}
	for _, p := range a.ctx.identified(styles) {
		id := a.ctx.prefixIdentifier(p[0].(string), false)
		a.ctx.addEntry(id, &pluginEntry{sort: a.ctx.offs.create("base"), layer: "base", options: &UtilOptions{}, static: p[1].(*Node)})
	}
}

// AddDefaults registers @defaults declarations.
func (a *PluginAPI) AddDefaults(group string, decls *Obj) {
	if a.functions != nil {
		a.call("addDefaults")
	}
	for _, p := range a.ctx.identified([]any{NewObj("@defaults "+group, decls)}) {
		id := a.ctx.prefixIdentifier(p[0].(string), false)
		a.ctx.addEntry(id, &pluginEntry{sort: a.ctx.offs.create("defaults"), layer: "defaults", options: &UtilOptions{}, static: p[1].(*Node)})
	}
}

// AddComponents registers component styles. Without opts the config's prefix is
// put before their classes, and its important setting does not apply to them.
func (a *PluginAPI) AddComponents(styles any, opts *UtilOptions) {
	if a.functions != nil {
		a.call("addComponents", styleValue(styles))
		return
	}
	if opts == nil {
		opts = &UtilOptions{RespectPrefix: true}
	}
	for _, p := range a.ctx.identified([]any{styles}) {
		id := a.ctx.prefixIdentifier(p[0].(string), opts.RespectPrefix)
		a.ctx.classList = append(a.ctx.classList, classEntry{name: id})
		a.ctx.addEntry(id, &pluginEntry{sort: a.ctx.offs.create("components"), layer: "components", options: opts, static: p[1].(*Node)})
	}
}

// AddUtilities registers static utilities. Without opts the config's prefix is
// put before their classes, and its important setting applies to them.
func (a *PluginAPI) AddUtilities(styles any, opts *UtilOptions) {
	if a.functions != nil {
		a.call("addUtilities", styleValue(styles))
		return
	}
	if opts == nil {
		opts = &UtilOptions{RespectPrefix: true, RespectImportant: true}
	}
	for _, p := range a.ctx.identified([]any{styles}) {
		id := a.ctx.prefixIdentifier(p[0].(string), opts.RespectPrefix)
		a.ctx.classList = append(a.ctx.classList, classEntry{name: id})
		a.ctx.addEntry(id, &pluginEntry{sort: a.ctx.offs.create("utilities"), layer: "utilities", options: opts, static: p[1].(*Node)})
	}
}

// MatchOptions are the options of MatchUtilities and MatchComponents.
type MatchOptions struct {
	// Types are the kinds of values that can stand in brackets, any if empty.
	Types []TypeSpec
	// Values are the names that values have: "lg": "24px".
	Values *Obj
	values func() *Obj // makes them when a class first asks, or nil
	// SupportsNegativeValues allows a minus before a class with a named value.
	SupportsNegativeValues bool
	// Modifiers are the names of what can follow after a slash, as an *Obj,
	// "any" for what the function itself accepts, or nil for none.
	Modifiers any
	// NoRespectPrefix leaves the config's prefix out of the class names.
	NoRespectPrefix bool
	// NoRespectImportant keeps the config's important setting off utilities.
	// It never applies to components.
	NoRespectImportant bool
}

func typesOf(names ...string) []TypeSpec {
	out := make([]TypeSpec, len(names))
	for i, n := range names {
		out[i] = TypeSpec{Type: n}
	}
	return out
}

// MatchUtilities registers dynamic utilities.
func (a *PluginAPI) MatchUtilities(utils []NamedUtility, mo MatchOptions) {
	a.matchLayer("utilities", utils, mo, !mo.NoRespectImportant)
}

// MatchComponents registers dynamic components.
func (a *PluginAPI) MatchComponents(utils []NamedUtility, mo MatchOptions) {
	a.matchLayer("components", utils, mo, false)
}

func (a *PluginAPI) matchLayer(layer string, utils []NamedUtility, mo MatchOptions, respectImportant bool) {
	if a.functions != nil {
		a.callMatch(layer, utils, mo)
		return
	}
	types := mo.Types
	if len(types) == 0 {
		types = []TypeSpec{{Type: "any"}}
	}
	var opts *UtilOptions
	values := mo.values
	if values == nil {
		values = func() *Obj { return opts.given }
	}
	opts = &UtilOptions{
		RespectPrefix:          !mo.NoRespectPrefix,
		RespectImportant:       respectImportant,
		types:                  types,
		given:                  mo.Values,
		values:                 values,
		supportsNegativeValues: mo.SupportsNegativeValues,
		modifiers:              goValue(mo.Modifiers),
	}
	text, notValues := a.ctx.notValues[mo.Values]
	offset := a.ctx.offs.create(layer)
	for _, u := range utils {
		identifier := u.Name
		rule := u.Fn
		id := a.ctx.prefixIdentifier(identifier, opts.RespectPrefix)
		a.ctx.classList = append(a.ctx.classList, classEntry{id, opts})
		wrapped := func(modifier string, isOnlyPlugin bool) []*Obj {
			if notValues {
				fail("Cannot use 'in' operator to search for '%s' in %s\nThe values for `%s` in the config must be an object.", modifier, text, identifier)
			}
			value, coercedType, utilModifier, ok := coerceValue(opts.types, modifier, opts, a.ctx.cfg)
			if !ok || value == nil {
				return nil
			}
			found := false
			for _, t := range opts.types {
				if t.Type == coercedType {
					found = true
				}
			}
			if !found && !isOnlyPlugin {
				return nil
			}
			if s, isStr := value.(string); isStr && !isSyntacticallyValidPropertyValue(s) {
				return nil
			}
			var out []*Obj
			for _, decl := range rule(value, utilModifier) {
				if decl == nil {
					continue
				}
				out = append(out, NewObj(nameClass(identifier, modifier), decl))
			}
			return out
		}
		a.ctx.addEntry(id, &pluginEntry{sort: offset, layer: layer, options: opts, fn: wrapped})
	}
}

// ---- variants ----

// AddVariant registers a variant made of format strings.
func (a *PluginAPI) AddVariant(name string, formats ...string) {
	if a.functions != nil && len(formats) == 1 {
		a.call("addVariant", name, formats[0])
		return
	} else if a.functions != nil {
		a.callVariant(name, formats)
		return
	}
	var fns []variantFn
	for _, f := range formats {
		fns = append(fns, parseVariant(f, nil))
	}
	a.addVariantFns(name, fns, &VariantOptions{})
}

// VariantFunc computes a variant. It returns a format string, a list of
// format strings (parallel variants), or skip=true (JS null).
type VariantFunc func(v *VariantCtx) (format string, list []string, skip bool)

// AddVariantFunc registers a variant computed by functions (one per entry,
// like addVariant(name, [fn1, fn2])).
func (a *PluginAPI) AddVariantFunc(name string, fns ...VariantFunc) {
	a.addVariantFuncs(name, &VariantOptions{}, fns)
}

func (a *PluginAPI) addVariantFuncs(name string, opts *VariantOptions, fns []VariantFunc) {
	if a.functions != nil {
		fail("The variant %s is a function, which Tailwind 4 has no support for", name)
	}
	var vf []variantFn
	for _, f := range fns {
		vf = append(vf, wrapUserVariant(f))
	}
	a.addVariantFns(name, vf, opts)
}

// addVariantOpts is AddVariant for variants that are sorted together.
func (a *PluginAPI) addVariantOpts(name string, opts *VariantOptions, formats ...string) {
	if a.functions != nil {
		a.callVariant(name, formats)
		return
	}
	var fns []variantFn
	for _, f := range formats {
		fns = append(fns, parseVariant(f, nil))
	}
	a.addVariantFns(name, fns, opts)
}

func wrapUserVariant(fn VariantFunc) variantFn {
	return func(api *variantAPI) variantRet {
		format, list, skip := fn(&VariantCtx{api: api})
		if skip {
			return variantRet{null: true}
		}
		if list != nil {
			var ps []variantFn
			for _, l := range list {
				p := parseVariant(l, api.args)
				if p == nil {
					return variantRet{null: true}
				}
				ps = append(ps, p)
			}
			return variantRet{list: ps, isList: true}
		}
		if format != "" {
			p := parseVariant(format, api.args)
			if p == nil {
				return variantRet{null: true}
			}
			return p(api)
		}
		return variantRet{}
	}
}

func (a *PluginAPI) addVariantFns(name string, fns []variantFn, opts *VariantOptions) {
	c := a.ctx
	at := len(c.variantList)
	if len(opts.before) > 0 { // insertInto: one place from the end, if none of them is there
		at = max(at-1, 0)
	}
	for _, other := range opts.before {
		if i := slices.Index(c.variantList, other); i >= 0 {
			at = min(at, i)
		}
	}
	c.variantList = slices.Insert(c.variantList, at, name)
	if _, ok := a.ctx.variantFns[name]; !ok {
		a.ctx.variantFnOrder = append(a.ctx.variantFnOrder, name)
	}
	a.ctx.variantFns[name] = fns
	a.ctx.variantOptions[name] = opts
}

// MatchVariant registers a dynamic variant. fn receives the value and the
// modifier (nil when absent) and returns a format string, a list, or skip.
func (a *PluginAPI) MatchVariant(name string, fn func(value any, modifier any, v *VariantCtx) (string, []string, bool), opts *VariantOptions) {
	if opts == nil {
		opts = &VariantOptions{}
	}
	if a.functions != nil {
		a.callMatchVariant(name, fn, opts)
		return
	}
	id := opts.id
	if id == nil {
		a.ctx.variantID++
		id = a.ctx.variantID
	}
	isSpecial := name == "@"
	values := opts.Values
	for _, key := range values.keys() {
		if key == "DEFAULT" {
			continue
		}
		value := values.lookup(key)
		vname := name + "-" + key
		if isSpecial {
			vname = name + key
		}
		o := *opts
		o.value = value
		o.id = id
		o.matchVariant, o.isValue = true, true
		a.addVariantFns(vname, []variantFn{wrapUserVariant(func(v *VariantCtx) (string, []string, bool) {
			return fn(value, v.api.args.modifier, v)
		})}, &o)
	}
	_, hasDefault := values.Get("DEFAULT")
	o := *opts
	o.id = id
	o.matchVariant = true
	a.addVariantFns(name, []variantFn{wrapUserVariant(func(v *VariantCtx) (string, []string, bool) {
		args := v.api.args
		if !args.hasValue && !hasDefault {
			return "", nil, true
		}
		var value any = args.value
		if !args.hasValue {
			value, _ = values.Get("DEFAULT")
		}
		return fn(value, args.modifier, v)
	})}, &o)
}

func (o *Obj) keys() []string {
	if o == nil {
		return nil
	}
	return o.names
}
