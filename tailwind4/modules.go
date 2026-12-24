package tailwind4

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go-tailwind/tailwind"
)

// This file reads the plugins and configs that a stylesheet names.

// LoadModule reads a plugin or a config the way the Tailwind CLI finds it. It is
// for Options.LoadModule. The files can be JavaScript, TypeScript or JSON, but
// there is no JavaScript engine: it reads values, short functions and what those
// import, and returns a *tailwind.UnsupportedError for more. Package gotwjs has a
// LoadModule for all of them.
//
// The plugins in PluginNames are written in Go. It takes those when a stylesheet
// or a config names them, even if they are installed.
func LoadModule(r ModuleRequest) (Module, error) {
	if plugin, ok := plugins[r.ID]; ok && r.Kind == PluginModule {
		return Module{Base: r.Base, PluginWithOptions: plugin}, nil
	}
	path, err := FindModule(r.ID, r.Base)
	if err != nil {
		return Module{}, err
	}
	return readModule(path, r)
}

func readModule(path string, r ModuleRequest) (module Module, err error) {
	reader := tailwind.JSReader{ReadFile: r.ReadFile, Module: JSModule}
	module.Base = filepath.Dir(path)
	if r.Kind == ConfigModule {
		module.Config, err = reader.Config(path)
		return module, err
	}
	plugin, err := reader.Plugin(path)
	module.Plugin, _ = plugin.(*tailwind.PluginDef)
	module.PluginWithOptions, _ = plugin.(tailwind.PluginWithOptions)
	return module, err
}

// plugins are those that are written in Go, by their names in npm.
var plugins = map[string]tailwind.PluginWithOptions{}

// PluginNames returns the names of the plugins that LoadModule has in Go.
func PluginNames() []string {
	names := make([]string, 0, len(plugins))
	for name := range plugins {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func namedPlugin(name string, options *tailwind.Obj) *tailwind.PluginDef {
	plugin, ok := plugins[name]
	if !ok {
		throw("The plugin %q is not one that exists in Go: %s", name, strings.Join(PluginNames(), ", "))
	}
	d, err := plugin(options)
	if err != nil {
		throw("%s: %v", name, err)
	}
	return d
}

// JSModule returns what a module of Tailwind 4 exports, for plugins and configs
// in JavaScript that import it: tailwindcss/colors, /defaultTheme and
// /lib/util/flattenColorPalette. It has the plugins in PluginNames too, as a
// tailwind.PluginWithOptions. Values are as for tailwind.JSFunc.
//
// tailwindcss/plugin is not here: the function in it takes other functions, which
// is the business of a JavaScript engine.
func JSModule(name string) (exports any, ok bool) {
	if plugin, ok := plugins[name]; ok {
		return plugin, true
	}
	switch strings.TrimSuffix(name, ".js") {
	case "tailwindcss/colors":
		return copyValue(defaults().colors), true
	case "tailwindcss/defaultTheme":
		return copyValue(defaults().theme), true
	case "tailwindcss/lib/util/flattenColorPalette":
		return tailwind.JSFunc(func(args ...any) any { return flattenColors(arguments(args).at(0)) }), true
	case "tailwindcss/package.json":
		return tailwind.NewObj("name", "tailwindcss", "version", Version), true
	case "mini-svg-data-uri":
		return tailwind.JSModule(name)
	}
	return nil, false
}

// copyValue copies the objects and lists in a value: JavaScript can change them.
func copyValue(v any) any {
	switch v := v.(type) {
	case *tailwind.Obj:
		out := v.Clone()
		for key, value := range v.All() {
			out.M[key] = copyValue(value)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, value := range v {
			out[i] = copyValue(value)
		}
		return out
	}
	return v
}

// flattenColors is flatten-color-palette.ts: { red: { 500: … } } becomes
// { 'red-500': … }.
func flattenColors(colors any) *tailwind.Obj {
	flat := tailwind.NewObj()
	for name, value := range entries(colors) {
		if name == cssValues {
			continue
		}
		switch value.(type) {
		case *tailwind.Obj, []any:
			for shade, value := range flattenColors(value).All() {
				if shade != "DEFAULT" {
					shade = name + "-" + shade
				} else {
					shade = name
				}
				flat.Set(shade, value)
			}
		default:
			flat.Set(name, value)
		}
	}
	if options, ok := own(colors, cssValues); ok {
		for name, option := range entries(options) {
			if !isDefault(option) {
				value, _ := own(colors, name)
				flat.Set(name, value)
			}
		}
	}
	return flat
}
