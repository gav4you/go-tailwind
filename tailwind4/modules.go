package tailwind4

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/tailwind"
)

// This file reads the plugins and configs that a stylesheet names.

// LoadModule reads a plugin or a config the way the Tailwind CLI finds it. It is
// for [Options.LoadModule]. The files can be JavaScript, TypeScript or JSON, but
// there is no JavaScript engine: it reads values, short functions and what those
// import, and returns a [*tailwind.UnsupportedError] for more. Package go4windjs has a
// LoadModule for all of them.
//
// The plugins in [PluginNames] are written in Go. It takes those when a stylesheet
// or a config names them, even if they are installed. It also takes them for the
// files with daisyUI that projects without Node download.
func LoadModule(r ModuleRequest) (Module, error) {
	if plugin := goPlugin(r.ID); plugin != nil && r.Kind == PluginModule {
		return Module{Base: r.Base, PluginWithOptions: plugin}, nil
	}
	path, err := FindModule(r.ID, r.Base)
	if r.Kind == PluginModule {
		if module, ok := daisyUIFile(r, path); ok {
			return module, nil
		}
	}
	if err != nil {
		return Module{}, err
	}
	return readModule(path, r)
}

// LoadGoPlugin is [LoadModule] without the disk: it has only the plugins that are
// written in Go, also for the files with daisyUI. ok is false for any other plugin
// and for configs.
func LoadGoPlugin(r ModuleRequest) (module Module, ok bool) {
	if r.Kind != PluginModule {
		return Module{}, false
	}
	if plugin := goPlugin(r.ID); plugin != nil {
		return Module{Base: r.Base, PluginWithOptions: plugin}, true
	}
	if module, ok = daisyUIFile(r, ""); ok {
		module.Warnings = []string{fmt.Sprintf("go4wind uses its own port of daisyUI %s in place of %s.", daisyUIVersion, r.ID)}
	}
	return module, ok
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

// JSModule returns what a module of Tailwind 4 exports, for plugins and configs
// in JavaScript that import it: tailwindcss/colors, /defaultTheme and
// /lib/util/flattenColorPalette. It has the plugins in [PluginNames] too, as a
// [tailwind.PluginWithOptions]. Values are as for [tailwind.JSFunc].
//
// tailwindcss/plugin is not here: the function in it takes other functions, which
// is the business of a JavaScript engine.
func JSModule(name string) (exports any, ok bool) {
	if plugin := goPlugin(name); plugin != nil {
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
			out.Set(key, copyValue(value))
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
