package upgrade

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// Port of codemods/config/migrate-js-config.ts: a config becomes CSS, or it stays as it is.

// config is a config file of the project.
type config struct {
	path   string // the whole one
	text   string
	values *tailwind.Obj
	u      *tailwind4.Upgrader
	css    *configCSS // nil if the config stays
	stays  string     // why it does
}

// readConfig reads a config and works out what it is as CSS. base is the folder of the project.
func readConfig(path, base string, from3 bool, load func(path string) (*tailwind.Obj, error)) (*config, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c := &config{path: path, text: string(text)}
	if c.values, err = load(path); err != nil {
		return nil, err
	}
	if c.u, err = tailwind4.UpgraderForConfig(c.values, filepath.Dir(path), from3); err != nil {
		return nil, err
	}
	plugins, stays := c.canMove()
	if stays != "" {
		c.stays = stays
		return c, nil
	}
	for i := range plugins {
		plugins[i].base = filepath.Dir(path)
	}
	c.css = &configCSS{plugins: plugins}
	var parts []string
	if c.values.Has("darkMode") {
		mode, _ := c.values.Get("darkMode")
		parts = append(parts, tailwind4.DarkModeCSS(mode))
	}
	if c.values.Has("content") {
		if c.css.sources, err = c.sources(base); err != nil {
			return nil, err
		}
	}
	if c.values.Has("theme") {
		theme, err := c.u.ThemeCSS()
		if err != nil {
			return nil, err
		}
		if theme != "" {
			parts = append(parts, theme)
		}
	}
	c.css.css = strings.Join(parts, "\n")
	return c, nil
}

// canMove is canMigrateConfig: whether CSS can have all that is in the config. If it can't,
// stays says why.
func (c *config) canMove() (plugins []plugin, stays string) {
	for key, value := range c.values.All() {
		if key != "plugins" && key != "theme" && !isSimple(value) {
			return nil, "`" + key + "` has more in it than text and numbers"
		}
		switch key {
		case "darkMode", "content", "theme", "plugins", "presets", "prefix", "corePlugins", "future", "experimental":
		default:
			return nil, "there is nothing like `" + key + "` in CSS"
		}
	}

	list, _ := c.values.Get("plugins")
	entries, _ := list.([]any)
	plugins, ok := staticPlugins(c.path, c.text)
	switch {
	case !ok && len(entries) == 0:
		plugins = nil // there are none, however the file says it
	case !ok, len(plugins) != len(entries):
		return nil, "`plugins` has something else in it than plugins of packages and files, with options that are text and numbers"
	}
	if presets, _ := c.values.Get("presets"); presets != nil {
		if list, ok := presets.([]any); !ok || len(list) > 0 {
			return nil, "it has `presets`"
		}
	}

	for key, known := range knownFlags {
		value, _ := c.values.Get(key)
		if flags, ok := value.(*tailwind.Obj); ok {
			for name := range flags.All() {
				if !slices.Contains(known, name) {
					return nil, "there is nothing like `" + key + "." + name + "` in CSS"
				}
			}
		}
	}

	theme, _ := c.values.Get("theme")
	if theme, ok := theme.(*tailwind.Obj); ok {
		extend, _ := theme.Get("extend")
		if extend, ok := extend.(*tailwind.Obj); ok {
			if stays := unknownInTheme(extend, "theme.extend"); stays != "" {
				return nil, stays
			}
		}
		if stays := unknownInTheme(theme, "theme"); stays != "" {
			return nil, stays
		}
	}
	return plugins, ""
}

// knownFlags are the settings in `future` and `experimental` that version 4 has always on.
var knownFlags = map[string][]string{
	"future":       {"hoverOnlyWhenSupported", "respectDefaultRingColorOpacity", "disableColorOpacityUtilitiesByDefault", "relativeContentPathsByDefault"},
	"experimental": {"generalizedModifiers"},
}

// unknownInTheme says what is in a theme that can't be variables: sections that plugins have
// thought of, and screens with a largest width.
func unknownInTheme(theme *tailwind.Obj, path string) string {
	exports, _ := tailwind4.JSModule("tailwindcss/defaultTheme")
	known := exports.(*tailwind.Obj)
	for key := range theme.All() {
		if key != "containers" && !known.Has(key) && (key != "extend" || path == "theme.extend") {
			return "Tailwind has no `" + path + "." + key + "`"
		}
	}
	screens, _ := theme.Get("screens")
	if screens, ok := screens.(*tailwind.Obj); ok {
		for name, screen := range screens.All() {
			if screen, ok := screen.(*tailwind.Obj); ok && (screen.Has("max") || screen.Has("raw")) {
				return "`" + path + ".screens." + name + "` is more than a smallest width"
			}
		}
	}
	return ""
}

// isSimple reports whether a value of the config has nothing in it but text, numbers and
// true or false.
func isSimple(value any) bool {
	switch value := value.(type) {
	case nil, string, bool, int, float64, *tailwind.RegExp:
		return true
	case []any:
		return !slices.ContainsFunc(value, func(v any) bool { return !isSimple(v) })
	case *tailwind.Obj:
		for _, v := range value.All() {
			if !isSimple(v) {
				return false
			}
		}
		return true
	}
	return false
}

// sources returns the files of the `content` that Tailwind 4 doesn't find by itself. Port of
// migrateContent.
func (c *config) sources(base string) ([]tailwind4.Source, error) {
	content, _ := c.values.Get("content")
	files, ok := content.([]any)
	folder := base
	if options, isObject := content.(*tailwind.Obj); isObject {
		list, _ := options.Get("files")
		files, ok = list.([]any)
		if c.isRelative(options) {
			folder = filepath.Dir(c.path)
		}
	}
	if !ok {
		return nil, nil
	}
	automatic, err := scanner.Files([]tailwind4.Source{{Base: base, Pattern: "**/*"}})
	if err != nil {
		return nil, err
	}
	var sources []tailwind4.Source
	for _, file := range files {
		pattern, ok := file.(string)
		if !ok || strings.HasPrefix(pattern, "!") {
			continue
		}
		found, err := scanner.Files([]tailwind4.Source{{Base: folder, Pattern: pattern}})
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(found, func(file string) bool { _, ok := slices.BinarySearch(automatic, file); return !ok }) {
			sources = append(sources, tailwind4.Source{Base: folder, Pattern: pattern})
		}
	}
	return sources, nil
}

// isRelative reports whether the patterns in `content` start from the folder of the config.
func (c *config) isRelative(content *tailwind.Obj) bool {
	truthy := func(v any) bool { return v != nil && v != false && v != 0.0 && v != 0 && v != "" }
	if relative, _ := content.Get("relative"); truthy(relative) {
		return true
	}
	future, _ := c.values.Get("future")
	flags, _ := future.(*tailwind.Obj)
	relative, _ := flags.Get("relativeContentPathsByDefault")
	return truthy(relative)
}
