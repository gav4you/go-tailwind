package go4wind

import (
	"maps"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/upgrade"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file moves the options and themes of daisyUI 4, which are in the config for Tailwind 3,
// to daisyUI 5, which has them in the stylesheet.

// daisyUIVariables are the variables of a theme in version 4 and in version 5.
var daisyUIVariables = map[string]string{
	"--p": "--color-primary", "--pc": "--color-primary-content",
	"--s": "--color-secondary", "--sc": "--color-secondary-content",
	"--a": "--color-accent", "--ac": "--color-accent-content",
	"--n": "--color-neutral", "--nc": "--color-neutral-content",
	"--b1": "--color-base-100", "--b2": "--color-base-200", "--b3": "--color-base-300", "--bc": "--color-base-content",
	"--in": "--color-info", "--inc": "--color-info-content",
	"--su": "--color-success", "--suc": "--color-success-content",
	"--wa": "--color-warning", "--wac": "--color-warning-content",
	"--er": "--color-error", "--erc": "--color-error-content",
	"--rounded-box": "--radius-box", "--rounded-btn": "--radius-field", "--rounded-badge": "--radius-selector",
	"--border-btn": "--border",
}

// daisyUIDefaults are what a theme of version 4 has when it says nothing of it.
var daisyUIDefaults = map[string]string{
	"--radius-box": "1rem", "--radius-field": "0.5rem", "--radius-selector": "1.9rem", "--border": "1px",
}

var themeSelector = lazyregexp.New(`^\[data-theme="?([^"\]]+)"?\]$`)

// daisyUI returns the rules for daisyUI 5 with the options of the config. css is what Tailwind 3
// has made, with the colours of all themes.
func (u *upgrader) daisyUI(c *upgradeConfig, css string) (rules []upgrade.Plugin) {
	options, _ := c.user.Get("daisyui")
	o, _ := options.(*tailwind.Obj)
	if o == nil {
		o = tailwind.NewObj()
	}
	main := upgrade.Plugin{Name: "daisyui"}
	builtIn := tailwind4.DaisyUIThemes()
	dark, _ := orDefault(o, "darkTheme", "dark").(string)
	var names []string // in their order
	own := map[string]bool{}
	switch themes := orDefault(o, "themes", false).(type) {
	case bool:
		names = []string{"light", "dark"}
		if themes {
			names = nil
			main.Options = append(main.Options, upgrade.Option{Name: "themes", Value: upgrade.Word("all")})
		}
	case []any:
		for _, theme := range themes {
			switch theme := theme.(type) {
			case string:
				names = append(names, theme)
			case *tailwind.Obj:
				for name := range theme.All() {
					if !slices.Contains(names, name) {
						names = append(names, name)
					}
					own[name] = true
				}
			}
		}
	}
	isDark := func(i int) bool { return names[i] == dark && i > 0 }

	var named []any
	var custom []string
	for i, name := range names {
		if own[name] {
			custom = append(custom, name)
			continue
		}
		if !slices.Contains(builtIn, name) {
			u.note(c.file, 0, 0, "names the theme %s, which daisyUI 5 does not have", name)
			continue
		}
		if i == 0 {
			name += " --default"
		} else if isDark(i) {
			name += " --prefersdark"
		}
		named = append(named, upgrade.Word(name))
	}
	switch {
	case len(names) > 0 && len(named) == 0:
		main.Options = append(main.Options, upgrade.Option{Name: "themes", Value: false})
	case len(names) > 0 && !(len(named) == 2 && named[0] == upgrade.Word("light --default") && named[1] == upgrade.Word("dark --prefersdark")):
		main.Options = append(main.Options, upgrade.Option{Name: "themes", Value: named})
	}
	if prefix, _ := orDefault(o, "prefix", "").(string); prefix != "" {
		main.Options = append(main.Options, upgrade.Option{Name: "prefix", Value: prefix})
	}
	if root, _ := orDefault(o, "themeRoot", ":root").(string); root != ":root" {
		main.Options = append(main.Options, upgrade.Option{Name: "root", Value: root})
	}
	if logs, ok := o.Get("logs"); ok && logs == false {
		main.Options = append(main.Options, upgrade.Option{Name: "logs", Value: false})
	}
	for _, name := range []string{"base", "styled", "utils"} {
		if v, ok := o.Get(name); ok && v == false {
			u.note(c.file, 0, 0, "turns off a part of daisyUI with %s: false. In daisyUI 5 the option exclude names each part to leave out", name)
		}
	}
	rules = append(rules, main)

	values := themesIn(css)
	for i, name := range names {
		if !slices.Contains(custom, name) {
			continue
		}
		p := upgrade.Plugin{Name: "daisyui/theme", Options: []upgrade.Option{{Name: "name", Value: name}, {Name: "default", Value: i == 0}, {Name: "prefersdark", Value: isDark(i) || i == 0 && name == dark}}}
		theme := values[name]
		if i == 0 && theme == nil {
			theme = values[":root"]
		}
		if theme == nil {
			u.note(c.file, 0, 0, "has the theme %s, whose colors can't be read", name)
			continue
		}
		seen := map[string]bool{}
		for _, d := range theme {
			prop, value := d[0], d[1]
			now, ok := daisyUIVariables[prop]
			switch {
			case prop == "color-scheme":
				now = prop
			case ok && strings.HasPrefix(now, "--color-"):
				value = "oklch(" + value + ")"
			case !ok && (strings.HasPrefix(prop, "--animation-") || strings.HasPrefix(prop, "--btn-") || strings.HasPrefix(prop, "--tab-") || !strings.HasPrefix(prop, "--")):
				continue // which version 5 doesn't have
			case !ok:
				now = prop
			}
			if !seen[now] {
				seen[now] = true
				p.Options = append(p.Options, upgrade.Option{Name: now, Value: upgrade.Word(value)})
			}
		}
		for _, prop := range slices.Sorted(maps.Keys(daisyUIDefaults)) {
			if !seen[prop] {
				p.Options = append(p.Options, upgrade.Option{Name: prop, Value: upgrade.Word(daisyUIDefaults[prop])})
			}
		}
		rules = append(rules, p)
	}
	return rules
}

func orDefault(o *tailwind.Obj, name string, def any) any {
	if v, ok := o.Get(name); ok && v != nil {
		return v
	}
	return def
}

// themesIn reads the themes of daisyUI in a stylesheet, as lists of declarations.
func themesIn(css string) map[string][][2]string {
	themes := map[string][][2]string{}
	tailwind.ParseCSS(css).WalkRules(func(n *tailwind.Node) {
		for _, selector := range n.Selectors() {
			name := ":root"
			if m := themeSelector.FindStringSubmatch(strings.TrimSpace(selector)); m != nil {
				name = m[1]
			} else if strings.TrimSpace(selector) != name || !slices.ContainsFunc(n.Nodes, func(d *tailwind.Node) bool { return d.Prop == "--b1" }) {
				continue
			}
			for _, d := range n.Nodes {
				if d.Type == tailwind.DeclNode {
					themes[name] = append(themes[name], [2]string{d.Prop, d.Value})
				}
			}
		}
	})
	return themes
}

var daisyUIColor = lazyregexp.New(`var\((--fallback-(\w+)), ?oklch\(var\((--\w+)\) ?/ ?(var\([^()]*\)|[\d.]+%?)\)\)`)

// daisyUIColors returns CSS with the colours of version 4 as version 5 has them, to compare the
// two.
func daisyUIColors(css string) string {
	return daisyUIColor.ReplaceAllStringFunc(css, func(text string) string {
		m := daisyUIColor.FindStringSubmatch(text)
		name := daisyUIVariables[m[3]]
		if name == "" {
			return text
		}
		return "color-mix(in oklab, var(" + name + ") calc(" + m[4] + " * 100%), transparent)"
	})
}

var colored = lazyregexp.New(`^(?:accent|bg|border(?:-[xytrblse])?|caret|decoration|divide|fill|from|outline|placeholder|ring|ring-offset|shadow|stroke|text|to|via)-(.+?)(?:/.*)?$`)

// isThemeColor reports whether a class sets a color of a theme.
func isThemeColor(name string) bool {
	m := colored.FindStringSubmatch(name)
	if m == nil {
		return false
	}
	for _, variable := range daisyUIVariables {
		if variable == "--color-"+m[1] {
			return true
		}
	}
	return false
}
