package go4wind

import (
	"slices"

	"github.com/gav4you/go4wind/tailwind"
)

// withPresets returns a config with its presets in it, put together as Tailwind 3 does it. It
// returns the config as it is when it has none, or some that can't be read.
func withPresets(config *tailwind.Obj) *tailwind.Obj {
	configs, ok := presetsOf(config)
	if !ok || len(configs) < 2 {
		return config
	}
	out := config.Clone()
	out.Delete("presets")
	var plugins []any
	theme, extend := objectOf(config, "theme").Clone(), tailwind.NewObj()
	for i, c := range configs { // the first one counts most
		plugins = append(plugins, listOf(c, "plugins")...)
		if i > 0 {
			addMissing(out, c, "presets", "plugins", "theme")
			addMissing(theme, objectOf(c, "theme"), "extend")
		}
	}
	for _, c := range slices.Backward(configs) {
		for name, v := range objectOf(objectOf(c, "theme"), "extend").All() {
			was, isThere := extend.Get(name)
			value, isObject := v.(*tailwind.Obj)
			old, wasObject := was.(*tailwind.Obj)
			switch {
			case !isThere:
				extend.Set(name, v)
			case isObject && wasObject:
				extend.Set(name, mergeInto(old, value))
			default:
				return config // a function for one part of a section
			}
		}
	}
	if len(plugins) > 0 {
		out.Set("plugins", plugins)
	}
	if extend.Len() > 0 {
		theme.Set("extend", extend)
	}
	out.Set("theme", theme)
	return out
}

// presetsOf returns a config and its presets, the last one first. ok is false when one isn't an
// object.
func presetsOf(config *tailwind.Obj) (all []*tailwind.Obj, ok bool) {
	all = []*tailwind.Obj{config}
	for _, p := range slices.Backward(listOf(config, "presets")) {
		preset, isObject := p.(*tailwind.Obj)
		if !isObject {
			return nil, false
		}
		more, ok := presetsOf(preset)
		if !ok {
			return nil, false
		}
		all = append(all, more...)
	}
	return all, true
}

// addMissing sets what an object doesn't have, but for some names.
func addMissing(to, from *tailwind.Obj, but ...string) {
	for name, v := range from.All() {
		if !to.Has(name) && !slices.Contains(but, name) {
			to.Set(name, v)
		}
	}
}

// mergeInto returns an object with the values of another one, which count more.
func mergeInto(old, more *tailwind.Obj) *tailwind.Obj {
	out := old.Clone()
	for name, v := range more.All() {
		was, _ := out.Get(name)
		a, isObject := was.(*tailwind.Obj)
		b, areBoth := v.(*tailwind.Obj)
		if isObject && areBoth {
			v = mergeInto(a, b)
		}
		out.Set(name, v)
	}
	return out
}
