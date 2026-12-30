package tailwind

// Which plugin a config or a stylesheet gets when go4wind has it in Go too.
//
// A port is of one version of its plugin. A project that has another one installed gets
// that, read like any plugin, so that its CSS is the same as with npm's Tailwind. The port is
// for all others: those that have the same version, and those without the package. It also
// takes the place of an installed plugin that can't be read or that stops with an error.
// Then there is a warning, because some styles can differ.

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port is a plugin from npm that is written in Go.
type Port struct {
	Name    string // of the module, such as "flowbite/plugin"
	Version string // of its package, such as "2.5.2"
	Plugin  PluginWithOptions
}

// FindPort returns the port with a name, or nil.
func FindPort(name string) *Port {
	if plugin, ok := namedPlugins[name]; ok {
		return &Port{name, pluginVersions[name], plugin}
	}
	return nil
}

// Other returns the version of the plugin that is installed for the files in a folder. ok
// reports whether the project gets that one, and not the port. readFile is as for
// [LoadConfigFile].
func (p *Port) Other(readFile func(string) ([]byte, error), dir string) (version string, ok bool) {
	return p.other(jsmodule.New(readFile), dir)
}

func (p *Port) other(finder *jsmodule.Finder, dir string) (version string, ok bool) {
	version, ok = finder.Installed(dir, p.Name)
	// The port of Flowbite's plugin also has the classes in its scripts, for projects
	// without the package.
	return version, ok && (version != p.Version || p.Name == flowbiteName)
}

// IsPluginObject reports whether the package with a name exports a plugin as the object that
// Tailwind's plugin() returns, and not as a function of its options. v4 is for Tailwind 4.
func IsPluginObject(name string, v4 bool) bool {
	return slices.Contains(npmPluginObjects, name) && !(v4 && name == "daisyui") // a function since version 5
}

// SameCalls reports whether the port calls the functions of the plugin API with the same
// arguments as the plugin on npm, so that a config can give it functions of its own.
func (p *Port) SameCalls() bool {
	switch p.Name {
	case "@tailwindcss/aspect-ratio", "@tailwindcss/container-queries", "@tailwindcss/forms", "@tailwindcss/typography",
		"flowbite/plugin", "tailwindcss-animate":
		return true
	}
	return false
}

// InProject is how a warning names the plugin that a project has installed.
func (p *Port) InProject(version string) string {
	name := strings.TrimSuffix(p.Name, "/plugin")
	if version != "" {
		name += " " + version
	}
	return "the " + name + " of this project"
}

// InsteadOf makes the port for a project that has another version of the plugin, which can't
// be used because of err. That is the error if the port can't be made either. other says
// what the project has, for the warning. Where Node can run the plugin, it is an
// UnsupportedError in place of a warning.
func (p *Port) InsteadOf(other string, options *Obj, err error) (*PluginDef, error) {
	u := (*UnsupportedError)(nil)
	if errors.As(err, &u) && jsmodule.HasNode.Load() {
		return nil, err
	}
	d, portErr := p.Plugin(options)
	if portErr != nil {
		return nil, err
	}
	own := *d
	own.Warning = fmt.Sprintf("go4wind can't use %s: %v. So it uses its own port of %s, and some styles can differ.", other, err, p.Version)
	if u != nil {
		own.Warning += " The add-on go4windjs runs the plugin itself."
	}
	return &own, nil
}

// PluginOr reads the file of a plugin, like Plugin. The port takes its place when it can't
// be read or stops with an error. other is as for InsteadOf.
func (reader *JSReader) PluginOr(port *Port, other, file string) PluginWithOptions {
	plugin, readErr := reader.Plugin(file)
	return func(options *Obj) (*PluginDef, error) {
		var own PluginDef
		err := readErr
		switch p := plugin.(type) {
		case *PluginDef:
			if own = *p; options != nil {
				err = fmt.Errorf("The plugin %q does not accept options", port.Name)
			}
		case PluginWithOptions:
			var d *PluginDef
			if d, err = p(options); err == nil {
				own = *d
			}
		}
		instead := func(err error) (*PluginDef, error) { return port.InsteadOf(other, options, err) }
		if err != nil {
			return instead(err)
		}
		own.Port = instead
		return &own, nil
	}
}

// ---- what configs import ----

// otherPlugin is a plugin in node_modules that go4wind has in Go too, but from another
// version.
type otherPlugin struct {
	*Port
	name   string // for warnings
	folder string // of its package
	file   string // that has the plugin
}

// port returns the port for a module that a file imports, or nil.
func (r *jsRun) port(name string) *Port {
	switch {
	case r.reader == nil:
		return FindPort(name)
	case r.reader.Port != nil:
		return r.reader.Port(name)
	}
	return nil
}

// importOther imports a plugin that go4wind has in Go too, if the project has another
// version of it, and returns nil if not. When that version can't be used, port is what
// stands for the plugin.
func (m *jsModule) importOther(name string, at jsread.Node) (i *jsImported, port any) {
	r := m.run
	own := r.port(name)
	if own == nil {
		return nil, nil
	}
	dir := filepath.Dir(m.path)
	version, ok := own.other(r.finder, dir)
	if !ok {
		return nil, nil
	}
	p := &otherPlugin{Port: own, name: own.InProject(version), folder: r.finder.Folder(dir, name)}
	err := r.orPort(func() {
		p.file, _ = m.findFile(name, at)
		r.others = append(r.others, p)
		i = m.importFile(name, at, false)
	})
	if err != nil {
		return nil, p.instead(r, err)
	}
	return i, nil
}

// instead is the port as what the package exports.
func (p *otherPlugin) instead(r *jsRun, err error) any {
	return r.portValue(p.Name, p.name, p.insteadOf(err))
}

func (p *otherPlugin) insteadOf(err error) PluginWithOptions {
	return func(options *Obj) (*PluginDef, error) { return p.InsteadOf(p.name, options, err) }
}

// portValue is a plugin that is written in Go as what its package exports: the same each time,
// since a config can change it.
func (r *jsRun) portValue(name, version string, make PluginWithOptions) (v any) {
	key := name + "@" + version
	if v = r.ports[key]; v != nil {
		return v
	}
	if IsPluginObject(name, r.is4()) {
		d, err := make(nil)
		v = r.portObject(&jsPort{name: name, plugin: d, err: err}, nil)
	} else {
		names := npmPluginNames[name]
		if r.is4() && (name == "daisyui" || name == "daisyui/theme") {
			names = optionsPlugin
		}
		v = &jsNamedPlugin{name, make, names}
	}
	if r.ports == nil {
		r.ports = map[string]any{}
	}
	r.ports[key] = v
	return v
}

// orPort calls f, which runs code of such a plugin. It returns the error if the port can take
// its place, and lets all others go on. A mistake is no reason yet when Node stops at it
// and Tailwind's loader comes next.
func (r *jsRun) orPort(f func()) (err error) {
	level, steps, checkAt := r.level, r.steps, r.checkAt
	defer func() {
		switch e := recover().(type) {
		case nil:
			return
		case *UnsupportedError:
			err = e
		case *BuildError:
			err = e
		case *jsread.Error:
			if r.nodeOnly {
				panic(e)
			}
			err = e
		case *posError:
			if r.nodeOnly || r.trying > 0 {
				panic(e)
			}
			err = e
		default:
			panic(e)
		}
		r.level, r.steps, r.checkAt = level, steps, checkAt
	}()
	f()
	return nil
}

// otherOf returns the plugin that the package of the file is, if it is one of those.
func (m *jsModule) otherOf() *otherPlugin {
	for _, p := range m.run.others {
		if strings.HasPrefix(m.path, p.folder+string(filepath.Separator)) {
			return p
		}
	}
	return nil
}

// exportedOther returns the plugin that v is, if v is what one of those exports.
func (r *jsRun) exportedOther(v any) *otherPlugin {
	id := identity(v)
	if id == nil {
		return nil
	}
	for _, p := range r.others {
		for _, m := range []*jsModule{r.modules[p.file], r.natives[p.file]} {
			if m == nil {
				continue
			}
			exports := m.exported()
			if id == identity(exports) {
				return p
			}
			if o, ok := exports.(*Obj); ok && id == identity(r.get(o, "default")) {
				return p
			}
		}
	}
	return nil
}

// withPort gives a plugin that a file of such a package made the port that can take its
// place. v is the entry in the plugins of the config.
func (r *jsRun) withPort(v any, m *jsModule, d *PluginDef) *PluginDef {
	p := m.otherOf()
	if p == nil {
		return d
	}
	if r.reader == nil && d.Handler != nil {
		d.Handler = once(d.Handler)
	}
	if p.Name == lineClampName {
		d = LineClamp(d)
	}
	options, ok := r.pluginOptions[v]
	if !ok && r.exportedOther(v) != p {
		return d // the options are not known
	}
	own, _ := r.value(options).(*Obj)
	d.Port = func(err error) (*PluginDef, error) { return p.InsteadOf(p.name, own, err) }
	return d
}

// once makes a handler that runs the first time for a config, and after that only adds again
// what it added then. The config is resolved with a run of it that shows whether it needs
// its port, and that of daisyUI 4 is most of the work for a small stylesheet.
func once(handler Plugin) Plugin {
	var ran *Config
	var added []func(js *Obj)
	return func(api *PluginAPI) {
		if ran == api.ctx.cfg {
			js := api.JS()
			for _, add := range added {
				add(js)
			}
			return
		}
		ran, added = nil, nil
		first := *api
		first.added = &added
		handler(&first)
		ran = api.ctx.cfg
	}
}

// ---- without the package ----

// inPackageJSON is the port for a project that does not have the plugin installed. It warns
// if the project's package.json asks for a version that can differ: another major version,
// or for 0.x another minor one.
func (p *Port) inPackageJSON(version string) PluginWithOptions {
	have, want := versionRe.FindStringSubmatch(p.Version), versionRe.FindStringSubmatch(version)
	if have == nil || want == nil || have[1] == want[1] && (have[1] != "0" || have[2] == want[2] || want[2] == "") {
		return p.Plugin
	}
	return func(options *Obj) (*PluginDef, error) {
		d, err := p.Plugin(options)
		if err != nil {
			return nil, err
		}
		own := *d
		own.Warning = fmt.Sprintf("This project has %s %s, but go4wind uses its own port of %s, so some styles can differ. It uses the plugin itself if that is installed.", strings.TrimSuffix(p.Name, "/plugin"), version, p.Version)
		return &own, nil
	}
}

var versionRe = lazyregexp.New(`(\d+)(?:\.(\d+))?`)
