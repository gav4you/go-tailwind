package tailwind4

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/tailwind"
)

// This file reads the plugins and configs that a stylesheet names.

// LoadModule reads a plugin or a config the way the Tailwind CLI finds it. It is
// for [Options.LoadModule]. The files can be JavaScript, TypeScript or JSON, but
// there is no JavaScript engine: it reads values, functions and what those
// import, and returns a [*tailwind.UnsupportedError] for more. Package go4windjs has a
// LoadModule for all of them.
//
// The plugins in [PluginNames] are written in Go. A stylesheet or a config that names
// one of them gets it when the package is not installed, or in the same version. Another
// version is read like any plugin, and only when that fails, the one in Go takes its
// place, with a warning. This is also so for the files with daisyUI that projects without
// Node download.
func LoadModule(r ModuleRequest) (Module, error) {
	if r.Kind == PluginModule {
		if plugin := registeredPlugin(r.ID); plugin != nil {
			return Module{Base: r.Base, PluginWithOptions: plugin}, nil
		}
		if port := ports[r.ID]; port != nil {
			return loadPort(r, port), nil
		}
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

func readModule(path string, r ModuleRequest) (module Module, err error) {
	module.Base = filepath.Dir(path)
	if r.Kind == ConfigModule {
		module.Config, err = r.reader().Config(path)
		return module, err
	}
	plugin, err := r.reader().Plugin(path)
	module.Plugin, _ = plugin.(*tailwind.PluginDef)
	module.PluginWithOptions, _ = plugin.(tailwind.PluginWithOptions)
	return module, err
}

func (r ModuleRequest) reader() *tailwind.JSReader {
	return &tailwind.JSReader{ReadFile: r.ReadFile, Module: r.JSModule, Port: findPort}
}

// JSModule is what the function JSModule returns, for the version of Tailwind that the
// project has.
func (r ModuleRequest) JSModule(name string) (exports any, ok bool) {
	if r.Tailwind3 && strings.HasPrefix(name, "tailwindcss/") {
		return tailwind.JSModule(name)
	}
	return JSModule(name)
}

// readFile is r.ReadFile, or reads from the disk without it.
func (r ModuleRequest) readFile() jsmodule.ReadFile {
	if r.ReadFile == nil {
		return jsmodule.FromDisk
	}
	return r.ReadFile
}

// HasOtherVersion reports whether the plugin is one that is written in Go, and the project
// has another version of it installed. Then LoadModule reads that one.
func HasOtherVersion(r ModuleRequest) bool {
	port := findPort(r.ID)
	if port == nil || r.Kind != PluginModule {
		return false
	}
	_, ok := port.Other(r.readFile(), r.Base)
	return ok
}

// loadPort loads a plugin that go4wind has in Go.
func loadPort(r ModuleRequest, port *tailwind.Port) Module {
	version, ok := port.Other(r.readFile(), r.Base)
	if !ok {
		return Module{Base: r.Base, PluginWithOptions: port.Plugin}
	}
	other := port.InProject(version)
	path, err := FindModule(r.ID, r.Base)
	if err != nil {
		return Module{Base: r.Base, PluginWithOptions: func(options *tailwind.Obj) (*tailwind.PluginDef, error) {
			return port.InsteadOf(other, options, err)
		}}
	}
	return Module{Base: filepath.Dir(path), PluginWithOptions: r.reader().PluginOr(port, other, path)}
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
