package tailwind4

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/tailwind"
)

// Port of compat/apply-compat-hooks.ts: `@plugin` and `@config`.

// ModuleKind says what a module is loaded for.
type ModuleKind string

const (
	PluginModule ModuleKind = "plugin" // `@plugin "…"`
	ConfigModule ModuleKind = "config" // `@config "…"`
)

// ModuleRequest is what a `@plugin` or `@config` asks for.
type ModuleRequest struct {
	Kind ModuleKind
	ID   string // such as "@tailwindcss/typography" or "./tailwind.config.js"
	Base string // the folder of the stylesheet with the rule

	// ReadFile is what the files of the module are read with, by their absolute
	// path. nil means os.ReadFile.
	ReadFile func(string) ([]byte, error)

	// Shared is the same for all modules of one stylesheet. Whoever loads them can keep
	// something in it that they have in common, such as a JavaScript engine. It can be nil.
	Shared *sync.Map
}

// Module is a plugin or a config.
type Module struct {
	// Base is the folder that the paths in the module start from.
	Base string

	// Config is the config, for a ConfigModule. Its values are those that
	// tailwind.ParseJSON returns. A function in it is a tailwind.JSFunc, and a
	// plugin a *tailwind.PluginDef.
	Config *tailwind.Obj

	// Plugin or PluginWithOptions is the plugin, for a PluginModule.
	Plugin            *tailwind.PluginDef
	PluginWithOptions tailwind.PluginWithOptions

	// Warnings are for Compiler.Warnings.
	Warnings []string

	// Repeatable reports whether the module, as far as it has run, depends on nothing but
	// what ReadFile returned, so that loading it again would give the same as long as that
	// does. For a folder whose names it has listed, ReadFile gets the path with a separator
	// at the end. nil means no.
	Repeatable func() bool
}

// moduleRule is a `@plugin` or `@config` in a stylesheet.
type moduleRule struct {
	kind      ModuleKind
	id        string
	base      string
	reference bool
	options   *tailwind.Obj // nil when there are none
	src       *Place
	module    Module
}

// loadModules replaces the `@plugin` and `@config` rules by what they add.
func (s *stylesheet) loadModules(load loaders) {
	var plugins, configs []moduleRule
	walk(&s.ast, func(n *node, at *visit[*node]) nodeAction {
		if n.kind != atRuleNode {
			return nodeAction{}
		}
		defer locate(n.src)
		switch n.name {
		case "@plugin":
			if cssParent(at) != nil {
				throw("`@plugin` cannot be nested.")
			}
			path := inner(n.params, 1)
			if path == "" {
				throw("`@plugin` must have a path.")
			}
			context := cssContext(at)
			plugins = append(plugins, moduleRule{
				kind: PluginModule, id: path, base: context.base, reference: context.reference, options: s.pluginOptions(n), src: n.src,
			})
			return nodeAction{kind: walkReplace}

		case "@config":
			if len(n.nodes) > 0 {
				throw("`@config` cannot have a body.")
			}
			if cssParent(at) != nil {
				throw("`@config` cannot be nested.")
			}
			path, context := inner(n.params, 1), cssContext(at)
			configs = append(configs, moduleRule{
				kind: ConfigModule, id: path, base: context.base, reference: context.reference, src: n.src,
			})
			return nodeAction{kind: walkReplace}
		}
		return nodeAction{}
	}, nil)
	if len(plugins)+len(configs) == 0 {
		return
	}
	s.features |= usesPlugins
	if load.beforeModules != nil && s.utilities != nil {
		load.beforeModules(s.root.clone(), slices.Clone(s.sources))
	}

	shared := new(sync.Map)
	for _, rules := range [][]moduleRule{configs, plugins} {
		for i := range rules {
			s.budget.spend(pluginSize)
			rules[i].load(load.module, shared)
			for _, warning := range rules[i].module.Warnings {
				if !slices.Contains(s.warnings, warning) {
					s.warnings = append(s.warnings, warning)
				}
			}
		}
	}
	if s.on.typography && slices.ContainsFunc(plugins, func(r moduleRule) bool {
		return r.id == "@tailwindcss/typography" && !r.options.Has("className")
	}) {
		s.warnings = append(s.warnings, "`@plugin \"@tailwindcss/typography\"` and `@import \"go4wind/typography.css\"` have the same classes, so each of them is there twice. Remove the plugin")
	}
	var files []configFile
	for _, rule := range slices.Concat(plugins, configs) {
		files = append(files, rule.configFile())
	}
	s.applyConfigs(files)
}

func (r *moduleRule) load(load func(ModuleRequest) (Module, error), shared *sync.Map) {
	defer locate(r.src)
	if load == nil {
		throw("No `LoadModule` option to load `@%s \"%s\"` with", r.kind, r.id)
	}
	module, err := load(ModuleRequest{Kind: r.kind, ID: r.id, Base: r.base, Shared: shared})
	if err != nil {
		panic(thrown{err: err})
	}
	r.module = module
}

// configFile returns the config that the rule adds. For a plugin that is one with
// only the plugin.
func (r *moduleRule) configFile() configFile {
	defer locate(r.src)
	config := r.module.Config
	if r.kind == PluginModule {
		config = tailwind.NewObj("plugins", []any{r.plugin()})
	} else if config == nil {
		throw("The module \"%s\" is not a config", r.id)
	}
	return configFile{config, r.module.Base, r.reference, r.src}
}

func (r *moduleRule) plugin() *tailwind.PluginDef {
	if r.module.PluginWithOptions != nil {
		plugin, err := r.module.PluginWithOptions(r.options)
		if err != nil {
			panic(thrown{err: err})
		}
		return plugin
	}
	if r.module.Plugin == nil {
		throw("The module \"%s\" is not a plugin", r.id)
	}
	if r.options != nil {
		throw("The plugin \"%s\" does not accept options", r.id)
	}
	return r.module.Plugin
}

// pluginOptions reads the options in the body of a `@plugin`.
func (s *stylesheet) pluginOptions(n *node) *tailwind.Obj {
	s.budget.spend(objectSize(func(yield func(string, *node) bool) {
		for _, option := range n.nodes {
			if !yield(option.property, option) {
				return
			}
		}
	}, 0))
	options := tailwind.NewObj()
	for _, option := range n.nodes {
		css := toCSS([]*node{option})
		if option.kind != declarationNode {
			throw("Unexpected `@plugin` option:\n\n%s\n\n`@plugin` options must be a flat list of declarations.", css)
		}
		var values []any
		for _, value := range segment(option.value, ',') {
			value = trim(value)
			quoted := !isUnquoted(value)
			switch {
			case value == "null":
				values = append(values, tailwind.Null{})
			case value == "true", value == "false":
				values = append(values, value == "true")
			case toNumber(value) == toNumber(value):
				values = append(values, toNumber(value))
			case quoted:
				values = append(values, slice(value, 1, len(value)-1))
			case strings.HasPrefix(value, "{") && strings.HasSuffix(value, "}"):
				throw("Unexpected `@plugin` option: Value of declaration `%s` is not supported.\n\nUsing an object as a plugin option is currently only supported in JavaScript configuration files.", trim(css))
			default:
				values = append(values, value)
			}
		}
		if len(values) == 1 {
			options.Set(option.property, values[0])
		} else {
			options.Set(option.property, values)
		}
	}
	if options.Len() == 0 {
		return nil
	}
	return options
}

// applyConfigs adds plugins and configs to the design system.
func (s *stylesheet) applyConfigs(files []configFile) {
	ds := s.ds
	user, config, err := ds.resolveConfigs(files, s.replaced)
	if err != nil {
		ds.findGuilty(files, s.replaced, err)
		panic(thrown{err: err})
	}
	places := tailwind.NewPlaces(config.theme.sections, func() []*tailwind.Obj {
		config.fixSettings()
		return []*tailwind.Obj{config.theme.object(), user.theme.object(), config.fixed}
	})
	for i, p := range config.plugins {
		if p.Warning != "" && !slices.Contains(s.warnings, p.Warning) {
			s.warnings = append(s.warnings, p.Warning)
		}
		if p.Handler != nil {
			s.runPlugin(i, p, config, places)
		}
	}
	warn := func(text string) { s.warnings = append(s.warnings, text) }
	dark := pluginAPI{ds: ds, config: config}
	dark.addDarkVariant(warn)

	// Of the theme only what the project has itself: the core utilities would
	// read namespaces of Tailwind 3 such as `--background-color`
	ds.theme.applyConfig(user.theme)
	section := func(name string) any { v, _ := user.theme.section(name); return v }
	for name, steps := range entries(section("keyframes")) {
		ds.theme.addKeyframes(atRule("@keyframes", name, ds.cssInJS(ds.budget, steps)...))
	}
	ds.applyVariantValues(user.theme)
	ds.applyScreens(section("screens"))
	ds.applyContainer(section("container"))

	if prefix := config.setting("prefix"); ds.theme.prefix == "" && truthy(prefix) {
		name := jsString(prefix)
		if fixed, ok := strings.CutSuffix(name, "-"); ok {
			name = fixed
			warn("The prefix \"" + name + "\" is invalid. Prefixes must be lowercase ASCII letters (a-z) only and is written as a variant before all utilities. We have fixed up the prefix for you. Remove the trailing `-` to silence this warning.")
		}
		checkPrefix(name)
		ds.theme.prefix = name
	}

	switch important := config.setting("important").(type) {
	case bool:
		ds.important = ds.important || important
	case string:
		s.scope = important
		walk(&s.ast, func(n *node, at *visit[*node]) nodeAction {
			// With `source(…)` in the params it is the same rule: #20826
			if n.kind != atRuleNode || n.name != "@tailwind" ||
				n.params != "utilities" && !(ds.corrected && strings.HasPrefix(n.params, "utilities")) {
				return nodeAction{}
			}
			if parent := cssParent(at); parent != nil && parent.kind == ruleNode && parent.selector == important {
				return nodeAction{kind: walkStop}
			}
			return nodeAction{kind: walkReplaceStop, nodes: []*node{styleRule(important, n)}}
		}, nil)
	}

	blocklist, _ := config.setting("blocklist").([]any)
	for _, class := range blocklist {
		if class, ok := class.(string); ok {
			ds.invalid[class] = true
		}
	}

	for _, file := range config.content {
		if file.raw != nil {
			var b bytes.Buffer
			text, _ := file.raw.MarshalJSON()
			_ = json.Indent(&b, text, "", "  ")
			throw("Error in the config file/plugin/preset. The `content` key contains a `raw` entry:\n\n%s\n\nThis feature is not currently supported.", b.String())
		}
		pattern, negated := strings.CutPrefix(file.pattern, "!")
		s.sources = append(s.sources, Source{Base: file.base, Pattern: pattern, Negated: negated})
	}
}

// runPlugin runs plugin number i of the config. It can change what is in places.
func (s *stylesheet) runPlugin(i int, p configPlugin, config *resolvedConfig, places *tailwind.Places) {
	defer locate(p.src)
	s.budget.spend(pluginSize)
	api := pluginAPI{s.ds, &s.ast, config, &s.features, p.reference, p.src}
	warn := func(message string) {
		if !slices.Contains(s.warnings, message) {
			s.warnings = append(s.warnings, message)
		}
	}
	err := func() (err error) {
		if p.Port != nil {
			defer catch(&err)
		}
		a := tailwind.NewPluginAPI(api.functions(), defaults().colors, warn)
		tailwind.SetPlaces(a, places)
		p.Handler(a)
		return nil
	}()
	if err == nil {
		return
	}
	port, err := p.Port(err)
	if err != nil {
		panic(thrown{err: err})
	}
	panic(usePort{i, port})
}

// usePort is a panic for a plugin that can't be run, but that go4wind has in Go too. The
// stylesheet has to be compiled again from the start with that one: the first can have
// added some of its CSS, and to the theme.
type usePort struct {
	index int // in resolvedConfig.plugins
	port  *tailwind.PluginDef
}

// resolveConfigs returns what the project's configs come to, alone and with the theme of
// Tailwind 3 and of the stylesheet.
func (ds *designSystem) resolveConfigs(files []configFile, replaced map[int]*tailwind.PluginDef) (user, all *resolvedConfig, err error) {
	defer catch(&err)
	all = ds.useConfigs(files, replaced)
	return resolveConfig(ds.theme, replaced, files...), all, nil
}

// findGuilty ends the compilation with usePort if a plugin's part of the theme is the
// reason for err: with its port in its place there is none.
func (ds *designSystem) findGuilty(files []configFile, replaced map[int]*tailwind.PluginDef, err error) {
	c := &resolvedConfig{replaced: replaced}
	for _, file := range files {
		c.extract(file)
	}
	for i, p := range c.plugins {
		if p.Port == nil {
			continue
		}
		port, err := p.Port(err)
		if err != nil {
			continue
		}
		with := maps.Clone(replaced)
		with[i] = port
		if _, _, err := ds.resolveConfigs(files, with); err == nil {
			panic(usePort{i, port})
		}
	}
}

// useConfigs makes theme() read configs, besides the theme of Tailwind 3 and
// the stylesheet.
func (ds *designSystem) useConfigs(files []configFile, replaced map[int]*tailwind.PluginDef) *resolvedConfig {
	theme := ds.theme.clone() // a config sees the theme as it is before configs change it
	config := resolveConfig(theme, replaced, append([]configFile{{config: compatConfig(theme)}}, files...)...)
	ds.legacy = &themeFunction{theme: ds.theme, config: config.theme}
	return config
}
