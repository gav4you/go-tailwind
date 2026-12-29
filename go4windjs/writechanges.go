package go4windjs

// What plugins change in the config, as code: in the theme, the safelist, the blocklist and the
// dark mode. A plugin does it to the objects themselves, so what they have before it is compared
// with what they have after it.

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/tailwind"
)

// errChanges says that go4wind can't run the statements for what plugins change.
var errChanges = errors.New("go4wind can't change the config like the plugins")

// changeable are the settings that Tailwind still reads when the plugins have run.
var changeable = []string{"theme", "safelist", "blocklist", "darkMode"}

// snapshot is what an object or a list had.
type snapshot struct {
	of     *goja.Object
	names  []string
	values []any // a *snapshot or another goja.Value of each
}

// maxSnapshot is how many values there can be in one.
const maxSnapshot = 50000

func (g *migration) snapshot(v goja.Value) any {
	left := maxSnapshot
	var take func(v goja.Value) any
	take = func(v goja.Value) any {
		o, ok := v.(*goja.Object)
		if !ok || !isData(o) {
			return v
		}
		if left -= len(o.Keys()); left < 0 {
			panic(errUnwritable)
		}
		s := &snapshot{of: o, names: o.Keys()}
		for _, k := range s.names {
			s.values = append(s.values, take(o.Get(k)))
		}
		return s
	}
	return take(v)
}

// keep remembers what the objects and lists of the file have when it has been loaded.
func (g *migration) keep() {
	seen := map[*goja.Object]bool{}
	var take func(v goja.Value)
	take = func(v goja.Value) {
		o, ok := v.(*goja.Object)
		if !ok || seen[o] || !isData(o) {
			return
		}
		seen[o] = true
		s := &snapshot{of: o, names: o.Keys()}
		for _, k := range s.names {
			v := o.Get(k)
			take(v)
			s.values = append(s.values, v)
		}
		g.loaded = append(g.loaded, s)
	}
	for _, s := range g.sites {
		if s.value != nil {
			take(s.value)
		}
	}
}

// restore gives them that again. A plugin can have changed them, also those that are not in the
// config.
func (g *migration) restore() {
	for _, s := range g.loaded {
		now := s.of.Keys()
		if slices.Equal(now, s.names) {
			for i, k := range s.names {
				if was := s.values[i].(goja.Value); !was.SameAs(s.of.Get(k)) {
					_ = s.of.Set(k, was)
				}
			}
			continue
		}
		for _, k := range now {
			_ = s.of.Delete(k)
		}
		if s.of.ClassName() == "Array" {
			_ = s.of.Set("length", len(s.names))
		}
		for i, k := range s.names {
			_ = s.of.Set(k, s.values[i])
		}
	}
}

// unchanged reports whether v has what was in a snapshot, or is the same value.
func unchanged(was any, v goja.Value) bool {
	s, ok := was.(*snapshot)
	if !ok {
		was := was.(goja.Value)
		return was.StrictEquals(v) || was.SameAs(v)
	}
	o, ok := v.(*goja.Object)
	if !ok || !isData(o) || o.ClassName() != s.of.ClassName() || !slices.Equal(o.Keys(), s.names) {
		return false
	}
	for i, k := range s.names {
		if !unchanged(s.values[i], o.Get(k)) {
			return false
		}
	}
	return true
}

// changes are statements for what a plugin changes in the theme, and in the other settings.
func (g *migration) changes(h tailwind.Plugin) (theme, others []any) {
	var before []any
	each := func(f func(i int, name string, v goja.Value)) tailwind.Plugin {
		return func(api *tailwind.PluginAPI) {
			g.e.run(func() {
				config, _ := goja.AssertFunction(g.e.pluginAPI(api).(*goja.Object).Get("config"))
				for i, name := range changeable {
					f(i, name, g.e.call(config, g.e.vm.ToValue(name)))
				}
			})
		}
	}
	first := each(func(_ int, _ string, v goja.Value) { before = append(before, g.snapshot(v)) })
	last := each(func(i int, name string, v goja.Value) {
		statements := g.changesOf(g.askFor("config", name), before[i], v, inConfig.in(name))
		if name == "theme" {
			theme = statements
		} else {
			others = append(others, statements...)
		}
	})
	plugins := append(slices.Clone(g.cfg.Plugins[:g.among-1]), first, h, last)
	if _, err := g.buildCSS("", plugins, nil); err != nil {
		panic(err)
	}
	return theme, others
}

// askFor is a call of theme() or config().
func (g *migration) askFor(fn, path string) any {
	if g.typed {
		fn += "<any>" // the type has only what is in Tailwind's own theme
	}
	return call{fn, list{str(path)}}
}

var (
	index     = regexp.MustCompile(`^(0|[1-9]\d{0,8})$`)
	plainPath = regexp.MustCompile(`^[\w-]+$`)
)

// changesOf are statements that make now of an object or a list at the place p, of which there is
// a snapshot. x is code for it.
func (g *migration) changesOf(x, before any, now goja.Value, p place) (out []any) {
	if unchanged(before, now) {
		return nil
	}
	was, ok := before.(*snapshot)
	if !ok || was.of != now {
		panic(errUnwritable) // another value of config(), which Tailwind passes over
	}
	names := was.of.Keys()
	if was.of.ClassName() == "Array" && len(names) != len(was.names) {
		items, fn := g.value(now, p, 0).(list), g.style.text(x, "", 0)
		if n := len(was.names); len(names) > n && unchanged(was, g.firstOf(was.of, n)) {
			return []any{call{fn + ".push", items[n:]}}
		} else if len(names) == 0 {
			return []any{assign{member{x, "length"}, code("0")}}
		}
		return []any{call{fn + ".splice", append(list{code("0"), code(strconv.Itoa(len(was.names)))}, items...)}}
	}
	// The names that are where they were. JavaScript puts new ones after them, and numbers in front.
	stay := map[string]any{}
	from, moved := 0, false
	for _, k := range names {
		i := slices.Index(was.names[from:], k)
		if index.MatchString(k) {
			i = slices.Index(was.names, k) - from
		} else if moved = moved || i < 0; moved {
			continue
		}
		if i += from; i >= 0 {
			stay[k] = was.values[i]
			if !index.MatchString(k) {
				from = i + 1
			}
		}
	}
	// What was in it can have been changed too, before something else took its place. Utilities
	// can still have it.
	for i, k := range was.names {
		if s, ok := was.values[i].(*snapshot); ok {
			var in any = member{x, k}
			if p == inTheme && plainPath.MatchString(k) {
				in = g.askFor("theme", k)
			}
			out = append(out, g.changesOf(in, s, s.of, p.in(k))...)
		}
	}
	for _, k := range was.names {
		if stay[k] == nil {
			out = append(out, remove{member{x, k}})
		}
	}
	var more object
	for _, k := range names {
		v := was.of.Get(k)
		if s, ok := stay[k].(*snapshot); ok && s.of == v || stay[k] != nil && unchanged(stay[k], v) {
			continue
		}
		more = append(more, property{str(k), g.value(v, p.in(k), 0)})
	}
	switch len(more) {
	case 0:
	case 1:
		out = append(out, assign{member{x, string(more[0].key.(str))}, more[0].value})
	default:
		out = append(out, call{"Object.assign", list{x, more}})
	}
	return out
}

// firstOf is a list of the first n items of another one.
func (g *migration) firstOf(l *goja.Object, n int) goja.Value {
	items := make([]any, n)
	for i := range items {
		items[i] = l.GetIdx(int64(i))
	}
	return g.e.vm.NewArray(items...)
}

// after are these settings when plugins have run, as Tailwind has them.
func (g *migration) after(plugins []tailwind.Plugin) (settings map[string]any, err error) {
	settings = map[string]any{}
	last := func(api *tailwind.PluginAPI) {
		for _, name := range changeable {
			settings[name] = copied(api.ConfigValue(name, nil))
		}
	}
	_, err = g.buildCSS("", append(slices.Clone(plugins), last), nil)
	return settings, err
}

func copied(v any) any {
	switch x := v.(type) {
	case *tailwind.Obj:
		to := tailwind.NewObj()
		for k, e := range x.All() {
			to.Set(k, copied(e))
		}
		return to
	case []any:
		to := make([]any, len(x))
		for i, e := range x {
			to[i] = copied(e)
		}
		return to
	}
	return v
}

// sameSettings compares what after returned.
func (g *migration) sameSettings(got, want map[string]any) bool {
	for _, name := range changeable {
		same := func(v, w any) bool { return equal(v, w, sameColor) }
		if name == "darkMode" {
			same = g.sameDarkMode
		}
		if !same(got[name], want[name]) {
			return false
		}
	}
	return true
}

// sameInTheEnd reports whether the plugins of the new config leave the same settings behind as
// those of the old one. err says that go4wind can't run them.
func (g *migration) sameInTheEnd(m *Migration) (same bool, err error) {
	want, err := g.after(g.cfg.Plugins)
	if err != nil {
		return false, nil // the old one stops too
	}
	err = g.inNew(m, func() {
		got, err := g.after(g.cfg.Plugins)
		if err != nil {
			panic(err)
		}
		same = g.sameSettings(got, want)
	})
	return same, err
}

// inNew calls f with the new config as g.cfg, as go4wind reads it.
func (g *migration) inNew(m *Migration, f func()) error {
	defer func(cfg *tailwind.Config) { g.cfg = cfg }(g.cfg)
	return catch(func() {
		config, err := m.ReadConfig("", g.read)
		if err == nil {
			g.cfg, err = tailwind.ResolveConfigFile(g.name, config)
		}
		if err != nil {
			panic(err)
		}
		f()
	})
}

// stillOther returns which of the classes other have other CSS in the new config as a whole. all
// are the classes of the plugin that they are from.
func (g *migration) stillOther(m *Migration, other, all []string) []string {
	want := g.build(g.cfg.Plugins, all)
	var got string
	err := g.inNew(m, func() { got = g.build(g.cfg.Plugins, all) })
	if err != nil || strings.HasPrefix(got, failed) || strings.HasPrefix(want, failed) {
		return other
	}
	now := otherClasses(got, want, all)
	return slices.DeleteFunc(slices.Clone(other), func(c string) bool { return !slices.Contains(now, c) })
}
