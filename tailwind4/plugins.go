package tailwind4

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/tailwind"
)

// This file has the plugins that are written in Go.

// ports are those from npm, by their names.
var ports = func() map[string]*tailwind.Port {
	ports := map[string]*tailwind.Port{}
	for _, port := range []*tailwind.Port{
		withoutOptions("@tailwindcss/aspect-ratio"),
		withoutOptions("@tailwindcss/container-queries"),
		tailwind.FindPort("@tailwindcss/forms"),
		typography(),
		{Name: "daisyui", Version: daisyUIVersion, Plugin: daisyUI},
		{Name: "daisyui/theme", Version: daisyUIVersion, Plugin: daisyUITheme},
		withoutOptions("tailwindcss-animate"),
		tailwind.FindPort("tailwindcss-rtl"),
	} {
		ports[port.Name] = port
	}
	return ports
}()

var (
	pluginsLock sync.RWMutex
	registered  = map[string]tailwind.PluginWithOptions{}
)

// RegisterPlugin gives a plugin that is written in Go a name, which stylesheets
// and configs can use as if it were a package from npm:
//
//	func init() {
//		tailwind4.RegisterPlugin("bars", func(options *tailwind.Obj) (*tailwind.PluginDef, error) {
//			return &tailwind.PluginDef{Handler: func(api *tailwind.PluginAPI) {
//				api.AddUtilities(tailwind.NewObj(".bars-none", tailwind.NewObj("scrollbar-width", "none")), nil)
//			}}, nil
//		})
//	}
//
// With `@plugin "bars" { width: 2px; }` options has the value 2px for the key
// width. It is nil when there are none.
func RegisterPlugin(name string, plugin tailwind.PluginWithOptions) {
	pluginsLock.Lock()
	defer pluginsLock.Unlock()
	registered[name] = plugin
}

// HasRegistered reports whether a program has called RegisterPlugin.
func HasRegistered() bool {
	pluginsLock.RLock()
	defer pluginsLock.RUnlock()
	return len(registered) > 0
}

// PluginNames returns the names of the plugins that are written in Go.
func PluginNames() []string {
	pluginsLock.RLock()
	defer pluginsLock.RUnlock()
	names := slices.AppendSeq(slices.Collect(maps.Keys(ports)), maps.Keys(registered))
	slices.Sort(names)
	return slices.Compact(names)
}

// registeredPlugin returns what RegisterPlugin has for a name, or nil.
func registeredPlugin(name string) tailwind.PluginWithOptions {
	pluginsLock.RLock()
	defer pluginsLock.RUnlock()
	return registered[name]
}

// goPlugin returns the plugin with a name, or nil.
func goPlugin(name string) tailwind.PluginWithOptions {
	if plugin := registeredPlugin(name); plugin != nil {
		return plugin
	}
	if port := ports[name]; port != nil {
		return port.Plugin
	}
	return nil
}

// findPort returns the port with a name, or nil. One that RegisterPlugin has replaced is no
// port any more: the project wants that one.
func findPort(name string) *tailwind.Port {
	if registeredPlugin(name) != nil {
		return nil
	}
	return ports[name]
}

// namedPlugin makes a plugin that a config has by its name.
func namedPlugin(name string, options *tailwind.Obj) *tailwind.PluginDef {
	plugin := goPlugin(name)
	if plugin == nil {
		throw("There is no plugin %q in Go, only %s", name, strings.Join(PluginNames(), ", "))
	}
	d, err := plugin(options)
	if err != nil {
		panic(thrown{err: err})
	}
	return d
}

// withoutOptions is a port that package tailwind has, of a plugin that takes no
// options.
func withoutOptions(name string) *tailwind.Port {
	port := tailwind.FindPort(name)
	plugin := port.Plugin
	port.Plugin = func(options *tailwind.Obj) (*tailwind.PluginDef, error) {
		if options != nil {
			return nil, &Error{Message: fmt.Sprintf("The plugin %q does not accept options", name)}
		}
		return plugin(nil)
	}
	return port
}

// typography is the port that package tailwind has, with other colors: its
// styles have those of Tailwind 3.
func typography() *tailwind.Port {
	port := tailwind.FindPort("@tailwindcss/typography")
	plugin := port.Plugin
	port.Plugin = func(options *tailwind.Obj) (*tailwind.PluginDef, error) {
		d, err := plugin(options)
		if err == nil {
			useNewColors(d)
		}
		return d, err
	}
	return port
}

func useNewColors(d *tailwind.PluginDef) {
	theme, _ := d.Config.Get("theme")
	styles, _ := own(theme, "typography")
	before := tailwind.Colors()
	for name, style := range entries(styles) {
		if name == "DEFAULT" {
			name = "gray"
		}
		shades, _ := before.Get(name) // the other styles are sizes
		now, _ := defaults().colors.Get(name)
		colors := map[any]any{}
		for shade, color := range entries(shades) {
			colors[color], _ = own(now, shade)
			var r, g, b int
			fmt.Sscanf(color.(string), "#%02x%02x%02x", &r, &g, &b)
			colors[fmt.Sprintf("rgb(%d %d %d / 10%%)", r, g, b)] = fmt.Sprintf("color-mix(in oklab, %s 10%%, transparent)", colors[color])
		}
		css, _ := own(style, "css")
		list, ok := css.([]any)
		if !ok {
			list = []any{css}
		}
		for _, css := range list {
			for property, value := range entries(css) {
				if _, ok := value.(string); ok && colors[value] != nil {
					css.(*tailwind.Obj).Set(property, colors[value])
				}
			}
		}
	}
}
