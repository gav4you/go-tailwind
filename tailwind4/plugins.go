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

var (
	pluginsLock sync.RWMutex
	plugins     = map[string]tailwind.PluginWithOptions{
		"@tailwindcss/aspect-ratio":      withoutOptions("@tailwindcss/aspect-ratio"),
		"@tailwindcss/container-queries": withoutOptions("@tailwindcss/container-queries"),
		"@tailwindcss/forms":             forms,
		"@tailwindcss/typography":        typography,
		"daisyui":                        daisyUI,
		"daisyui/theme":                  daisyUITheme,
		"tailwindcss-animate":            withoutOptions("tailwindcss-animate"),
	}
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
	plugins[name] = plugin
}

// PluginNames returns the names of the plugins that are written in Go.
func PluginNames() []string {
	pluginsLock.RLock()
	defer pluginsLock.RUnlock()
	return slices.Sorted(maps.Keys(plugins))
}

// goPlugin returns the plugin with a name, or nil.
func goPlugin(name string) tailwind.PluginWithOptions {
	pluginsLock.RLock()
	defer pluginsLock.RUnlock()
	return plugins[name]
}

// namedPlugin makes a plugin that a config has by its name.
func namedPlugin(name string, options *tailwind.Obj) *tailwind.PluginDef {
	plugin := goPlugin(name)
	if plugin == nil {
		throw("There is no plugin %q in Go, only %s", name, strings.Join(PluginNames(), ", "))
	}
	d, err := plugin(options)
	if err != nil {
		panic(thrown{err})
	}
	return d
}

// withoutOptions is a port that package tailwind has, of a plugin that takes no
// options.
func withoutOptions(name string) tailwind.PluginWithOptions {
	return func(options *tailwind.Obj) (*tailwind.PluginDef, error) {
		if options != nil {
			return nil, &Error{Message: fmt.Sprintf("The plugin %q does not accept options", name)}
		}
		return tailwind.NewPlugin(name, nil)
	}
}

func forms(options *tailwind.Obj) (*tailwind.PluginDef, error) {
	return tailwind.NewPlugin("@tailwindcss/forms", options)
}

// typography is the port that package tailwind has, with other colors: its
// styles have those of Tailwind 3.
func typography(options *tailwind.Obj) (*tailwind.PluginDef, error) {
	d, err := tailwind.NewPlugin("@tailwindcss/typography", options)
	if err != nil {
		return nil, err
	}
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
	return d, nil
}
