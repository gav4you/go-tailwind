package go4windjs

// Plugins and configs for Tailwind 4.

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// LoadModule runs a plugin or a config that a stylesheet for Tailwind 4 names,
// in JavaScript or TypeScript. It finds the file the way the Tailwind CLI does
// and is meant for go4wind.Options.LoadModule or [tailwind4.Options.LoadModule].
//
// A JSON file, and a plugin that is not installed but that go4wind has in Go
// ([tailwind4.PluginNames]), is what [tailwind4.LoadModule] makes of it.
func LoadModule(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
	path, err := tailwind4.FindModule(r.ID, r.Base)
	if err != nil || strings.EqualFold(filepath.Ext(path), ".json") {
		module, err := tailwind4.LoadModule(r)
		module.Repeatable = func() bool { return !tailwind4.HasRegistered() } // a program's own plugins can do anything
		return module, err
	}
	readFile := r.ReadFile
	if readFile == nil {
		readFile = jsmodule.FromDisk
	}
	src, err := readFile(path)
	if err != nil {
		return tailwind4.Module{}, err
	}
	e := newEngine4(readFile)
	module, err := e.module(path, src, r.Kind)
	if err != nil && e.missing {
		if module, err := tailwind4.LoadModule(r); err == nil {
			return module, nil
		}
	}
	return module, err
}

func newEngine4(readFile func(string) ([]byte, error)) *engine {
	e := newEngine(readFile)
	e.v4, e.natives, e.twins = true, map[string]*module{}, tailwind.NewTwins(twinValues{e}, true)
	e.proxied, e.namespaces = map[*goja.Object]*goja.Object{}, map[*goja.Object]bool{}
	e.links, e.failed = map[string]*linkedFile{}, map[string]error{}
	return e
}

func (e *engine) module(path string, src []byte, kind tailwind4.ModuleKind) (module tailwind4.Module, err error) {
	defer inFile(path, &err)
	defer e.finder.Forget()
	module.Base, module.Repeatable = filepath.Dir(path), func() bool { return !e.isUnsteady }
	e.run(func() {
		v := e.main(path, src)
		if kind == tailwind4.ConfigModule {
			module.Config = e.configFile(exported(v, isConfig))
			return
		}
		o, ok := exported(v, isPlugin).(*goja.Object)
		if !ok {
			fail("the file exports no plugin (module.exports = plugin(...) or export default plugin(...))")
		}
		if f, ok := goja.AssertFunction(o); ok && isTrue(o.Get("__isOptionsFunction")) {
			module.PluginWithOptions = func(options *tailwind.Obj) (d *tailwind.PluginDef, err error) {
				defer inFile(path, &err)
				e.run(func() {
					var args []goja.Value
					if options != nil {
						args = append(args, e.toJS(options))
					}
					d, _ = e.plugin(e.call(f, args...)).(*tailwind.PluginDef)
				})
				return d, nil
			}
			return
		}
		module.Plugin, _ = e.plugin(o).(*tailwind.PluginDef)
	})
	return module, nil
}

// exported returns the plugin or the config in what a file exports. In a file that
// was compiled to CommonJS, such as daisyui.js, it is exports.default. Node has all
// exports as the default there, so npm's Tailwind stops at such a plugin and finds
// no setting in such a config. Its standalone program takes them.
func exported(exports goja.Value, isIt func(*goja.Object) bool) goja.Value {
	o, ok := exports.(*goja.Object)
	if ok && !isIt(o) && isTrue(o.Get("__esModule")) {
		if v, ok := o.Get("default").(*goja.Object); ok {
			return v
		}
	}
	return exports
}

func isPlugin(o *goja.Object) bool { return isFunction(o) || isFunction(o.Get("handler")) }

func isConfig(o *goja.Object) bool {
	settings := []string{"blocklist", "content", "darkMode", "important", "plugins", "prefix", "presets", "theme"}
	return slices.ContainsFunc(settings, func(name string) bool { return o.Get(name) != nil })
}

// builtin4 is newBuiltin for Tailwind 4.
func (e *engine) builtin4(name string) goja.Value {
	switch strings.TrimSuffix(name, ".js") {
	case "tailwindcss/plugin":
		return e.pluginModule()
	case "mini-svg-data-uri":
		return e.svgModule()
	case "postcss":
		return e.newPostCSS()
	}
	switch v, _ := tailwind4.JSModule(name); v := v.(type) {
	case nil:
		return nil
	case tailwind.PluginWithOptions:
		return e.goPlugin(name, v)
	case tailwind.JSFunc:
		return e.flattenColors(v)
	default:
		return e.toJS(v)
	}
}

// themeArgument is what a function in the theme of a config is called with: the
// function theme(), which has itself and the colors as properties.
func (e *engine) themeArgument(a *tailwind.FuncArgs) goja.Value {
	theme := e.themeFunction("theme", a)
	set(theme, "theme", theme)
	set(theme, "colors", e.builtin(nil, "tailwindcss/colors").exports)
	return theme
}
