package tailwind

import (
	"os"
	"path/filepath"

	"github.com/gav4you/go-tailwind/internal/jsmodule"
)

// PluginWithOptions is what plugin.withOptions() makes in JavaScript: a function
// that makes a plugin. options is nil when there are none.
type PluginWithOptions func(options *Obj) (*PluginDef, error)

// JSReader reads plugins and configs in JavaScript or TypeScript for another
// version of Tailwind than ReadConfigFile, with the same limits: what needs a
// JavaScript engine is an *UnsupportedError. Package tailwind4 uses it.
//
// Values are as for JSFunc. A function in the theme of a config gets a *FuncArgs
// with Theme as its only argument.
type JSReader struct {
	// ReadFile reads a file by its absolute path. nil means os.ReadFile.
	ReadFile func(string) ([]byte, error)

	// Module returns what a module exports that is built in, such as
	// tailwindcss/colors. A plugin is a *PluginDef or a PluginWithOptions.
	// tailwindcss/plugin is not asked for.
	Module func(name string) (exports any, ok bool)
}

// Config reads a config file. The plugins in it are *PluginDef, or what a JSON
// file has: their names.
func (reader *JSReader) Config(name string) (config *Obj, err error) {
	defer inFile(name, &err)
	defer catchBuildError(&err)
	r, v, err := reader.load(name)
	if err != nil {
		return nil, err
	}
	o, ok := v.(*Obj)
	if !ok {
		fail("the file exports no config (module.exports = {...} or export default {...})")
	}
	return r.config(o), nil
}

// Plugin reads the file of a plugin. The result is a *PluginDef or a
// PluginWithOptions.
func (reader *JSReader) Plugin(name string) (plugin any, err error) {
	defer inFile(name, &err)
	defer catchBuildError(&err)
	r, v, err := reader.load(name)
	if err != nil {
		return nil, err
	}
	switch p := v.(type) {
	case *jsNamedPlugin:
		return p.make, nil
	case *jsPluginWithOptions:
		return PluginWithOptions(func(options *Obj) (d *PluginDef, err error) {
			defer inFile(name, &err)
			defer catchBuildError(&err)
			var args []any
			if options != nil {
				args = []any{r.fromGo(options)}
			}
			return p.make(p.m, p.at, args).(*PluginDef), nil
		}), nil
	}
	d, ok := r.plugin(v).(*PluginDef)
	if !ok {
		fail("the file exports no plugin (module.exports = plugin(...) or export default plugin(...))")
	}
	return d, nil
}

// load runs a file. v is what it exports.
func (reader *JSReader) load(name string) (r *jsRun, v any, err error) {
	readFile := reader.ReadFile
	if readFile == nil {
		readFile = os.ReadFile
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, nil, err
	}
	src, err := readFile(abs)
	if err != nil {
		return nil, nil, err
	}
	r = &jsRun{readFile: readFile, modules: map[string]*jsModule{}, reader: reader}
	return r, r.load(jsmodule.RealPath(abs), jsmodule.RelPath(name), src).value(), nil
}

// theme is the argument for a function in the theme of a config: the function
// theme(), which has itself and the colors as properties.
func (reader *JSReader) theme(r *jsRun, a *FuncArgs) any {
	theme := r.native("theme", func(args ...any) any {
		path := jsArgs{"theme", args}
		return a.Theme(path.str(0), path.at(1))
	})
	theme.props = NewObj("theme", theme)
	if colors, ok := reader.Module("tailwindcss/colors"); ok {
		theme.props.Set("colors", r.fromGo(colors))
	}
	return theme
}
