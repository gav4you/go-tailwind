package classcheck

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// A class can be right and still unknown, because the stylesheet lacks what it
// needs. That happens above all when somebody copies a component without its
// theme and its plugins.

// lacking returns what the theme would have to have for a class: `color "muted"`
// for bg-muted. It is "" for a class that does not get its value from the theme
// by a name, and when the theme has the colour for some other utility.
func (c *Checker) lacking(bare string) string {
	root, value := bare, ""
	for fromTheme[root] == "" || value == "" {
		i := strings.LastIndexByte(root, '-') // the longest root comes first: ring-offset, ring
		if i < 0 {
			return ""
		}
		root, value = root[:i], bare[i+1:]
	}
	what := fromTheme[root]
	first, _, _ := strings.Cut(value, "-")
	kind, _ := parseValue(value)
	isName := kind == word || value == "base" && root != "text"
	if !isName || strings.ContainsAny(value, "[]()") {
		return ""
	}
	if strings.Contains(what, "color") {
		family := func(root string) bool { return c.roots[c.full("", root+"-"+first)] != nil }
		if family(root) && !family("fill") {
			return "" // bg-blend is a utility of its own
		}
		for _, other := range [...]string{"bg", "text", "border", "ring", "from", "fill"} {
			if c.has(c.full("", other+"-"+value)) && (other != "text" || kind == word) { // text-base is a size
				return ""
			}
		}
		if root != "shadow" && isColorName(value) { // shadow-primary can be either
			what = "color"
		}
	}
	return what + ` "` + value + `"`
}

var shadeOfRe = lazyregexp.New(`^(.+)-\d{2,3}$`)

// isColorName reports whether a name can only be that of a colour, going by its
// parts: sidebar-accent, surface-300.
func isColorName(name string) bool {
	return shadeOfRe.MatchString(name) || slices.ContainsFunc(strings.Split(name, "-"), func(part string) bool {
		return palette[part] || tokens[part] || colors[part]
	})
}

// withoutShade returns text-primary for text-primary-600 when the theme has the
// colour in one shade only, or "".
func (c *Checker) withoutShade(class string) string {
	if m := shadeOfRe.FindStringSubmatch(class); m != nil && c.isColor(m[1]) {
		return m[1]
	}
	return ""
}

// plugins are those that components need and that go4wind has. starts says how
// their classes start. sign is one that there is whenever the plugin is loaded,
// or how one of its variants ends: typography has an option for the word prose.
var plugins = [...]struct{ name, starts, sign string }{
	{"tailwindcss-animate", "animate-in animate-out fade- zoom- spin- slide- fill-mode- direction- repeat- running paused", "animate-in"},
	{"@tailwindcss/typography", "prose", "-headings"},
	{Forms, "form-input form-textarea form-select form-multiselect form-checkbox form-radio", "form-input"},
	{"@tailwindcss/aspect-ratio", "aspect-w- aspect-h- aspect-none", "aspect-none"},
	{"@tailwindcss/container-queries", "@", "@container"},
}

// Forms is the plugin that gives form fields a look.
const Forms = "@tailwindcss/forms"

// plugin returns the plugin that has a class and that is not loaded, or "". The
// class is without variants and prefix.
func (c *Checker) plugin(class string) string {
	for _, p := range plugins {
		fits := slices.ContainsFunc(strings.Fields(p.starts), func(start string) bool { return strings.HasPrefix(class, start) })
		if fits && !c.isLoaded(p.sign) && c.withPlugin(p.name)(class) {
			return p.name
		}
	}
	return ""
}

func (c *Checker) isLoaded(sign string) bool {
	return c.has(c.full("", sign)) || slices.ContainsFunc(c.variants, func(v string) bool { return strings.HasSuffix(v, sign) })
}

// variantPlugin is plugin for a variant: prose-headings, @lg.
func (c *Checker) variantPlugin(variant string) string { return c.plugin(variant + ":flex") }

// withPlugin returns HasClass for the default theme with a plugin, or without one if
// name is "".
func (c *Checker) withPlugin(name string) func(class string) bool {
	if c.plugins[name] == nil {
		has, css, names := func(string) bool { return false }, `@import "tailwindcss";`, []any(nil)
		if c.corrected { // bg-red-500/150 is no class of the default theme then
			css += ` @import "go4wind/fixes.css";`
		}
		if name != "" {
			css, names = css+` @plugin "`+name+`";`, []any{name}
		}
		if c.version == 4 {
			if compiled, err := tailwind4.Compile(css, tailwind4.Options{LoadModule: tailwind4.LoadModule}); err == nil {
				has = compiled.HasClass
			}
		} else if cfg, err := tailwind.ResolveConfig(nil, names...); err == nil {
			has = tailwind.NewContext(cfg).HasClass
		}
		c.plugins[name] = has
	}
	return c.plugins[name]
}
