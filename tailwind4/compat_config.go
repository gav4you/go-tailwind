package tailwind4

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/tailwind"
)

// Port of compat/config and compat/default-theme.ts: what all configs together
// come to, those of plugins and presets included.

// configFile is a config and where it comes from.
type configFile struct {
	config    *tailwind.Obj
	base      string // the folder that the paths in it start from
	reference bool   // from a `@reference`: it adds no CSS of its own
	src       *Place // the rule in the stylesheet that names it, or the plugin with it
}

type configPlugin struct {
	*tailwind.PluginDef
	reference bool
	src       *Place
}

// contentFile is an entry of the `content` of a config: a pattern, or an object
// with a base and a pattern.
type contentFile struct {
	base    string
	pattern string
	raw     *tailwind.Obj // when it is not a pattern
}

type resolvedConfig struct {
	configs  []*tailwind.Obj // the ones that count most come last
	plugins  []configPlugin
	replaced map[int]*tailwind.PluginDef // some of the plugins, see usePort
	content  []contentFile
	theme    *mergedTheme
	fixed    *tailwind.Obj // see fixSettings
}

func resolveConfig(t *theme, replaced map[int]*tailwind.PluginDef, files ...configFile) *resolvedConfig {
	c := &resolvedConfig{replaced: replaced}
	for _, file := range files {
		c.extract(file)
	}
	c.theme = mergeThemes(t, c.configs)
	return c
}

// extract adds a config, after its presets and the configs of its plugins.
func (c *resolvedConfig) extract(file configFile) {
	get := func(key string) any { v, _ := file.config.Get(key); return orNil(v) }

	var plugins []configPlugin
	for _, p := range listAt("plugins", get("plugins")) {
		plugins = append(plugins, configPlugin{asPlugin(p), file.reference, file.src})
	}

	presets := listAt("presets", get("presets"))
	if presets != nil && len(presets) == 0 {
		throw("Error in the config file/plugin/preset. An empty preset (`preset: []`) is not currently supported.")
	}
	for _, preset := range presets {
		switch preset.(type) {
		case nil, tailwind.Null, bool, int, float64, string:
			throw("Error in the config file/plugin/preset. The `presets` key contains something that is not a config: %s", jsString(preset))
		}
		config, _ := preset.(*tailwind.Obj) // a list or a function has no settings
		c.extract(configFile{config, file.base, file.reference, file.src})
	}

	for _, p := range plugins {
		if port := c.replaced[len(c.plugins)]; port != nil {
			p.PluginDef = port
		}
		c.plugins = append(c.plugins, p)
		if p.Config != nil {
			c.extract(configFile{p.Config, file.base, file.reference, file.src})
		}
	}

	content := get("content")
	isGiven := content != nil
	if o, ok := content.(*tailwind.Obj); ok {
		content, _ = o.Get("files")
	}
	files, ok := content.([]any)
	if !ok && isGiven {
		notFiles()
	}
	for _, entry := range files {
		switch entry := entry.(type) {
		case string:
			c.content = append(c.content, contentFile{base: file.base, pattern: entry})
		case *tailwind.Obj:
			base, _ := entry.Get("base")
			pattern, ok := entry.Get("pattern")
			if f := (contentFile{raw: entry}); entry.Has("raw") || !ok {
				c.content = append(c.content, f)
			} else {
				c.content = append(c.content, contentFile{base: jsString(base), pattern: jsString(pattern)})
			}
		default:
			notFiles()
		}
	}

	c.configs = append(c.configs, file.config)
}

// listAt returns the `plugins` or the `presets` of a config.
func listAt(key string, v any) []any {
	list, ok := v.([]any)
	if !ok && v != nil && v != "" {
		throw("Error in the config file/plugin/preset. The `%s` key must be a list.", key)
	}
	return list
}

func notFiles() {
	throw("Error in the config file/plugin/preset. The `content` key must be a list of files.")
}

// asPlugin reads an entry of the `plugins` of a config.
func asPlugin(entry any) *tailwind.PluginDef {
	switch p := entry.(type) {
	case *tailwind.PluginDef:
		return p
	case tailwind.Plugin:
		return &tailwind.PluginDef{Handler: p}
	case func(*tailwind.PluginAPI):
		return &tailwind.PluginDef{Handler: p}
	case string: // in a JSON file, the name of a plugin that is written in Go
		return namedPlugin(p, nil)
	case jsread.PluginName:
		var hint string
		if slices.Contains(PluginNames(), string(p)) {
			hint = fmt.Sprintf(" The plugin itself is require(%q).", p)
		}
		throw("Error in the config file/plugin/preset. The `plugins` key contains the text %q and not a plugin.%s", p, hint)
	case []any: // or that and its options
		name, _ := arguments(p).at(0).(string)
		options, ok := arguments(p).at(1).(*tailwind.Obj)
		if ok && name != "" {
			return namedPlugin(name, options)
		}
	}
	throw("Error in the config file/plugin/preset. The `plugins` key contains something that is not a plugin: %s", jsString(entry))
	return nil
}

// fixSettings puts the settings that a plugin can change in one place.
func (c *resolvedConfig) fixSettings() {
	c.fixed = tailwind.NewObj("blocklist", c.setting("blocklist"), "darkMode", c.setting("darkMode"))
}

// setting returns one of the settings at the top level, nil when no config has
// it.
func (c *resolvedConfig) setting(key string) any {
	if v, ok := c.fixed.Get(key); ok {
		return orNil(v)
	}
	for _, config := range slices.Backward(c.configs) {
		if v, _ := config.Get(key); v != nil {
			return orNil(v)
		}
	}
	return nil
}

// values is the config as an object, for plugins that ask for it.
func (c *resolvedConfig) values() *tailwind.Obj {
	or := func(v, other any) any {
		if v == nil {
			return other
		}
		return v
	}
	var plugins, files []any
	for _, p := range c.plugins {
		plugins = append(plugins, p.PluginDef)
	}
	for _, f := range c.content {
		if f.raw != nil {
			files = append(files, f.raw)
		} else {
			files = append(files, tailwind.NewObj("base", f.base, "pattern", f.pattern))
		}
	}
	return tailwind.NewObj(
		"blocklist", or(c.setting("blocklist"), []any{}),
		"future", tailwind.NewObj(),
		"experimental", tailwind.NewObj(),
		"prefix", or(c.setting("prefix"), ""),
		"important", or(c.setting("important"), false),
		"darkMode", or(c.setting("darkMode"), tailwind.Null{}),
		"theme", c.theme.object(),
		"plugins", plugins,
		"content", tailwind.NewObj("files", files),
	)
}

// ---- the theme ----

// mergedTheme is the theme of all configs together.
type mergedTheme struct {
	sections *tailwind.Obj
	replaced []string // the sections that a config has outside `extend`

	// While the sections are worked out, one after the other, those that come
	// later are still functions.
	order map[string]int
	turn  int
	fn    *themeFunction
	depth int
}

// sectionFunc makes a section of the theme.
type sectionFunc struct {
	make func(theme func(path string, def any) any) any
	// lazy means that it calls nothing of the user's, except for the sections that
	// it reads. When it is called makes no difference then, so that is when something
	// needs the section.
	lazy  bool
	reads []string
}

func mergeThemes(t *theme, configs []*tailwind.Obj) *mergedTheme {
	m := &mergedTheme{sections: tailwind.NewObj(), order: map[string]int{}}
	m.fn = &themeFunction{theme: t, config: m, call: m.resolve}

	extensions := tailwind.NewObj()
	for _, config := range configs {
		sections, _ := config.Get("theme")
		for key, section := range entries(sections) {
			if key != "extend" {
				if !slices.Contains(m.replaced, key) {
					m.replaced = append(m.replaced, key)
				}
				m.sections.Set(key, section)
				continue
			}
			for key, section := range entries(section) {
				list, _ := extensions.Get(key)
				others, _ := list.([]any)
				extensions.Set(key, append(others, section))
			}
		}
	}
	for key, list := range extensions.All() {
		section, _ := m.sections.Get(key)
		parts := append([]any{section}, list.([]any)...)
		var reads []string
		for _, part := range parts {
			if f, ok := part.(sectionFunc); ok {
				reads = append(reads, f.reads...)
			}
		}
		m.sections.Set(key, sectionFunc{
			lazy:  !slices.ContainsFunc(parts, isEager),
			reads: reads,
			make: func(func(string, any) any) any {
				values := make([]any, len(parts))
				for i, part := range parts {
					values[i] = m.resolve(part)
				}
				return deepMerge(values...)
			},
		})
	}

	eager := false
	for key, section := range m.sections.All() {
		m.order[key] = len(m.order)
		eager = eager || isEager(section)
	}
	if eager {
		for key, section := range m.sections.All() {
			m.turn = m.order[key]
			if m.callsUser(section) {
				m.sections.Set(key, m.resolve(section))
			}
		}
	}
	m.turn = m.sections.Len()

	// `{ min: '640px' }` is the same as `640px`
	if section, _ := m.section("screens"); section != nil {
		if screens, ok := section.(*tailwind.Obj); ok {
			simple := screens
			for key, value := range screens.All() {
				screen, _ := value.(*tailwind.Obj)
				min, ok := screen.Get("min")
				if !ok || screen.Has("raw") || screen.Has("max") || tailwind.Simplify(screens, key, "min") {
					continue
				}
				if simple == screens {
					simple = screens.Clone()
				}
				simple.Set(key, min)
			}
			m.sections.Set("screens", simple)
		}
	}
	return m
}

// callsUser reports whether something of the user's is called when a section is
// worked out now. `borderColor` does if `colors` is a function: that is a later one,
// so Tailwind calls the function for each section that reads it before.
func (m *mergedTheme) callsUser(section any) bool {
	f, _ := section.(sectionFunc)
	return isEager(section) || slices.ContainsFunc(f.reads, func(key string) bool {
		other, _ := m.sections.Get(key)
		return m.order[key] > m.turn && m.callsUser(other)
	})
}

// isEager reports whether a section is a function of the user's, which has to be
// called when it is its turn.
func isEager(section any) bool {
	switch section := section.(type) {
	case tailwind.JSFunc, tailwind.ConfigFunc:
		return true
	case sectionFunc:
		return !section.lazy
	}
	return false
}

// section returns a section as it is now: a function while it is not its turn.
func (m *mergedTheme) section(key string) (any, bool) {
	section, ok := m.sections.Get(key)
	if f, isFunc := section.(sectionFunc); isFunc && f.lazy && m.order[key] < m.turn {
		section = m.resolve(f)
		m.sections.Set(key, section)
	}
	return section, ok
}

// resolve calls a section that is a function.
func (m *mergedTheme) resolve(section any) any {
	if m.depth++; m.depth > 500 {
		throw("Maximum call stack size exceeded: the theme of the config refers to itself")
	}
	defer func() { m.depth-- }()
	switch f := section.(type) {
	case tailwind.JSFunc:
		section = f(&tailwind.FuncArgs{Theme: m.fn.get})
	case tailwind.ConfigFunc:
		// written in Go, so that it can give a map, which an Obj has as another one
		section, _ = tailwind.NewObj("", f(&tailwind.FuncArgs{Theme: m.fn.get})).Get("")
	case sectionFunc:
		section = f.make(m.fn.get)
	}
	return orNil(section)
}

// object returns the theme with all of its sections.
func (m *mergedTheme) object() *tailwind.Obj {
	for key := range m.sections.All() {
		m.section(key)
	}
	return m.sections
}

// deepMerge merges objects into a new one. The last one that has a value counts.
func deepMerge(objects ...any) *tailwind.Obj {
	most := 0
	for _, object := range objects {
		if o, ok := object.(*tailwind.Obj); ok {
			most = max(most, o.Len())
		}
	}
	merged := tailwind.SizedObj(most)
	for _, object := range objects {
		switch object.(type) {
		case nil:
			continue
		case *tailwind.Obj, []any:
		default:
			throw("Error in the config file/plugin/preset. A section of the theme is not an object: %s", jsString(object))
		}
		for key, value := range ownEntries(object) {
			before, _ := merged.Get(key)
			if list := mergeList(before, value); list != nil {
				merged.Set(key, list)
				continue
			}
			a, isObject := before.(*tailwind.Obj)
			z, isAlso := value.(*tailwind.Obj)
			if isObject && isAlso {
				merged.Set(key, deepMerge(a, z))
			} else {
				merged.Set(key, value)
			}
		}
	}
	return merged
}

// mergeList is mergeThemeExtension: lists of objects are added to, other lists
// replace what was there. It returns nil when there is no list.
func mergeList(before, value any) any {
	isObject := func(v any) bool { _, ok := v.(*tailwind.Obj); return ok }
	list, isList := value.([]any)
	if before, ok := before.([]any); ok && len(before) > 0 && isObject(before[0]) {
		if !isList {
			list = []any{value}
		}
		return slices.Concat(before, list)
	}
	switch {
	case !isList:
		return nil
	case len(list) > 0 && isObject(list[0]) && isObject(before):
		return slices.Concat([]any{before}, list)
	}
	return list
}

// ---- the theme of Tailwind 3 ----

//go:embed default_theme.json
var defaultThemeJSON []byte

// defaults are compat/default-theme.ts and compat/colors.ts. The sections that
// are functions there are functions here too.
var defaults = sync.OnceValue(func() (d struct {
	theme, colors *tailwind.Obj
	reads         map[string][]string // the section that a function copies
}) {
	v, err := tailwind.ParseJSON(defaultThemeJSON)
	if err != nil {
		panic(err)
	}
	get := func(key string) *tailwind.Obj { v, _ := own(v, key); return v.(*tailwind.Obj) }
	d.colors, d.theme, d.reads = get("colors"), get("theme"), map[string][]string{}
	for name, section := range d.theme.All() {
		values := section.(*tailwind.Obj)
		if format, ok := values.Get("__BARE_VALUE__"); ok {
			values.Set("__BARE_VALUE__", bareValue(format.(string)))
		}
		if other, ok := values.Get("..."); ok {
			d.reads[name] = []string{other.(string)}
			d.theme.Set(name, copySection(values))
		}
	}
	d.theme.Set("colors", tailwind.JSFunc(func(...any) any { return d.colors.Clone() }))
	return d
})

// copySection makes the function for a section that has the values of another
// one, which `...` names, in between its own.
func copySection(values *tailwind.Obj) tailwind.JSFunc {
	return func(args ...any) any {
		theme := themeArgument(arguments(args).at(0))
		name, _ := values.Get("...")
		others := theme(name.(string), nil)
		n := values.Len()
		if o, ok := others.(*tailwind.Obj); ok {
			n += o.Len()
		}
		section := tailwind.SizedObj(n)
		for key, value := range values.All() {
			if key != "..." {
				section.Set(key, value)
				continue
			}
			for key, value := range entries(others) {
				section.Set(key, value)
			}
		}
		return section
	}
}

// themeArgument finds theme() in what a section of a theme is called with. A
// config in JavaScript can call one itself, with the function or with an object
// that has it.
func themeArgument(v any) func(path string, def any) any {
	switch args := v.(type) {
	case *tailwind.FuncArgs:
		return args.Theme
	case *tailwind.Obj:
		v, _ = args.Get("theme")
	}
	return func(path string, def any) any { return call(v, path, def) }
}

// bareValue makes the function for the values that a section does not have, such
// as the 10 in `z-10`. The `#` in the format stands for the value.
func bareValue(format string) tailwind.JSFunc {
	return func(args ...any) any {
		value, _ := arguments(args).at(0).(*tailwind.Obj)
		named, _ := value.Get("value")
		name := jsString(named)
		switch {
		case format == "#/#":
			fraction, _ := value.Get("fraction")
			text, _ := fraction.(string)
			parts := segment(text, '/')
			if len(parts) < 2 || !isPositiveInteger(parts[0]) || !isPositiveInteger(parts[1]) {
				return nil
			}
			return fraction
		case strings.HasPrefix(format, "repeat("):
			// Here Tailwind takes everything that JavaScript reads as an integer
			if !isPositiveInteger(numberString(toNumber(name))) {
				return nil
			}
		case !isPositiveInteger(name):
			return nil
		}
		return strings.Replace(format, "#", name, 1)
	}
}

// compatConfig is create-compat-config.ts: the theme of Tailwind 3 with the
// values of the stylesheet.
func compatConfig(t *theme) *tailwind.Obj {
	sections := defaults().theme.Clone()
	for name, section := range sections.All() {
		if f, ok := section.(tailwind.JSFunc); ok {
			sections.Set(name, sectionFunc{lazy: true, reads: defaults().reads[name], make: func(theme func(string, any) any) any {
				return f(&tailwind.FuncArgs{Theme: theme})
			}})
		}
	}
	namespace := func(name string) sectionFunc {
		return sectionFunc{lazy: true, reads: []string{name}, make: func(theme func(string, any) any) any {
			return theme(name, tailwind.NewObj())
		}}
	}
	variable := func(name string) *tailwind.Obj {
		if value, ok := t.get(name); ok {
			return tailwind.NewObj("DEFAULT", value)
		}
		return tailwind.NewObj("DEFAULT", tailwind.Null{})
	}
	sections.Set("colors", namespace("color")) // only those of the stylesheet
	sections.Set("extend", tailwind.NewObj(
		"fontSize", namespace("text"),
		"boxShadow", namespace("shadow"),
		"animation", namespace("animate"),
		"aspectRatio", namespace("aspect"),
		"borderRadius", namespace("radius"),
		"screens", namespace("breakpoint"),
		"letterSpacing", namespace("tracking"),
		"lineHeight", namespace("leading"),
		"transitionDuration", variable("--default-transition-duration"),
		"transitionTimingFunction", variable("--default-transition-timing-function"),
		"maxWidth", namespace("container"),
	))
	return tailwind.NewObj("theme", sections)
}
