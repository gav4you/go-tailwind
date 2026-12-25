package tailwind

import (
	_ "embed"
	"strings"
)

// flowbite/plugin.js is the file of Flowbite 2.5.2 (MIT, Bergside Inc.), as it
// is: ReadConfigFile can read it like a config. flowbite/classes.txt has the
// classes of Tailwind and of the plugin that the other scripts of Flowbite use.
// Both are written by reference/export-flowbite.cjs.
var (
	//go:embed flowbite/plugin.js
	flowbiteJS []byte
	//go:embed flowbite/classes.txt
	flowbiteClasses string
)

const flowbiteName = "flowbite/plugin"

// The table of plugins can't have this one from the start, because the config
// reader, which this one needs, needs the table.
func init() { namedPlugins[flowbiteName] = flowbitePlugin }

func flowbitePlugin(options *Obj) (*PluginDef, error) {
	reader := &JSReader{
		ReadFile: func(string) ([]byte, error) { return flowbiteJS, nil },
		Module:   JSModule,
	}
	p, err := reader.Plugin(flowbiteName + ".js")
	if err != nil {
		return nil, err
	}
	d, err := p.(PluginWithOptions)(options)
	if err != nil {
		return nil, err
	}
	// Most projects have ./node_modules/flowbite/**/*.js in their content.
	// Without the package there are no files, but its classes are needed.
	d.configured = func(cfg *Config) {
		for _, pattern := range cfg.Content {
			if strings.Contains(slashGlob(pattern), "node_modules/flowbite/") && pattern[0] != '!' {
				cfg.RawContent = append(cfg.RawContent, RawContent{Raw: flowbiteClasses})
				return
			}
		}
	}
	return d, nil
}
