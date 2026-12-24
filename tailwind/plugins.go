package tailwind

// Go ports of Tailwind plugins. Most have a file of their own: forms.go,
// typography.go, aspectratio.go, containerqueries.go, animate.go, daisyui.go and
// flowbite.go. Here are
//
//   - tailwind-scrollbar 3.1.0 (MIT, Graham Still).
//   - tailwindcss-rtl 0.9.0 (MIT, 20lives).
//   - @tailwindcss/line-clamp 0.4.4 (MIT, Tailwind Labs).
//   - postiz-child: the inline plugin in Postiz's tailwind.config.cjs, which
//     adds the `child` and `child-hover` variants.

import (
	"errors"
	"fmt"
	"strings"
)

// namedPlugins makes each Go plugin from the options of its JavaScript
// original.
var namedPlugins = map[string]func(options *Obj) (*PluginDef, error){
	"@tailwindcss/aspect-ratio":      aspectRatioPlugin,
	"@tailwindcss/container-queries": containerQueriesPlugin,
	"@tailwindcss/forms":             formsPlugin,
	"@tailwindcss/line-clamp":        lineClampPlugin,
	"@tailwindcss/typography":        typographyPlugin,
	"daisyui":                        daisyuiPlugin,
	"tailwind-scrollbar":             scrollbarPlugin,
	"tailwindcss-animate":            animatePlugin,
	"tailwindcss-rtl":                handlerOnly(rtlPlugin),
	"postiz-child":                   handlerOnly(postizChildPlugin),
}

// pluginVersions are the versions on npm of the Go plugins.
var pluginVersions = map[string]string{
	"@tailwindcss/aspect-ratio":      "0.4.2",
	"@tailwindcss/container-queries": "0.1.1",
	"@tailwindcss/forms":             "0.5.11",
	"@tailwindcss/line-clamp":        "0.4.4",
	"@tailwindcss/typography":        "0.5.20",
	"daisyui":                        "4.12.24",
	"flowbite/plugin":                "2.5.2",
	"tailwind-scrollbar":             "3.1.0",
	"tailwindcss-animate":            "1.0.7",
	"tailwindcss-rtl":                "0.9.0",
}

func handlerOnly(p Plugin) func(*Obj) (*PluginDef, error) {
	return func(options *Obj) (*PluginDef, error) {
		if options.Len() > 0 {
			return nil, fmt.Errorf("the options of this plugin are not supported in Go: %s", strings.Join(options.names, ", "))
		}
		return &PluginDef{Handler: p}, nil
	}
}

// ---- @tailwindcss/line-clamp ----

func lineClampPlugin(options *Obj) (*PluginDef, error) {
	d, err := handlerOnly(func(api *PluginAPI) {
		api.MatchUtilities([]NamedUtility{{"line-clamp", func(v any, _ any) []*Obj {
			return []*Obj{NewObj("overflow", "hidden", "display", "-webkit-box", "-webkit-box-orient", "vertical", "-webkit-line-clamp", jsString(v))}
		}}}, MatchOptions{Values: api.ThemeObj("lineClamp")})
		api.AddUtilities(NewObj(".line-clamp-none", NewObj("-webkit-line-clamp", "unset")), nil)
	})(options)
	if err != nil {
		return nil, err
	}
	d.Config = NewObj("theme", NewObj("lineClamp", NewObj("1", "1", "2", "2", "3", "3", "4", "4", "5", "5", "6", "6")))
	return LineClamp(d), nil
}

// LineClamp makes the plugin @tailwindcss/line-clamp work as it does since
// Tailwind 3.3, which has its classes itself. The command tailwindcss runs it
// like any other plugin, so that there are two of each class, and none of those
// like line-clamp-[7], which are ambiguous then. As a PostCSS plugin, Tailwind
// leaves it out. That is where the warning is from, but it helps in both.
func LineClamp(d *PluginDef) *PluginDef {
	return &PluginDef{
		Handler: func(api *PluginAPI) {
			if d.Handler != nil && api.ctx.command {
				d.Handler(api)
			}
		},
		Config: d.Config,
		warnings: func(*Obj) []string {
			return []string{"As of Tailwind CSS v3.3, the `@tailwindcss/line-clamp` plugin is now included by default. Remove it from the `plugins` array in your configuration to eliminate this warning."}
		},
	}
}

// ---- tailwind-scrollbar ----

var scrollbarComponents = []string{"track", "thumb", "corner"}

func scrollbarBaseUtilities(o *Obj) {
	for _, c := range scrollbarComponents {
		base := "&::-webkit-scrollbar-" + c
		o.Set(base, NewObj("background-color", "var(--scrollbar-"+c+")", "border-radius", "var(--scrollbar-"+c+"-radius)"))
		o.Set(base+":hover", NewObj("background-color", "var(--scrollbar-"+c+"-hover, var(--scrollbar-"+c+"))"))
		o.Set(base+":active", NewObj("background-color", "var(--scrollbar-"+c+"-active, var(--scrollbar-"+c+"-hover, var(--scrollbar-"+c+")))"))
	}
}

func scrollbarPlugin(options *Obj) (*PluginDef, error) {
	strategy, _ := options.Get("preferredStrategy")
	if strategy != nil && strategy != "standard" && strategy != "pseudoelements" {
		return nil, errors.New("preferredStrategy should be 'standard' or 'pseudoelements'")
	}
	nocompatible, _ := options.Get("nocompatible")
	return &PluginDef{Handler: func(api *PluginAPI) {
		scrollbar(api, strategy == "pseudoelements", truthy(nocompatible))
	}}, nil
}

// scrollbar ports tailwind-scrollbar 3.1.0. With pseudoElements, only browsers
// without ::-webkit-scrollbar get the standard properties. webkitOnly adds the
// utilities that work nowhere else (the option nocompatible).
func scrollbar(api *PluginAPI, pseudoElements, webkitOnly bool) {
	standard := func(o *Obj, props ...any) {
		if pseudoElements {
			o.Set("@supports (-moz-appearance:none)", NewObj(props...))
			return
		}
		for i := 0; i < len(props); i += 2 {
			o.Set(props[i].(string), props[i+1])
		}
	}
	reset := emptyObj()
	standard(reset, "scrollbar-color", "initial", "scrollbar-width", "initial")
	api.AddBase(NewObj("*", reset))

	size := func(name, width, height string) *Obj {
		o := emptyObj()
		scrollbarBaseUtilities(o)
		standard(o, "scrollbar-width", name, "scrollbar-color", "var(--scrollbar-thumb, initial) var(--scrollbar-track, initial)")
		o.Set("&::-webkit-scrollbar", NewObj("display", "block", "width", width, "height", height))
		return o
	}
	none := emptyObj()
	standard(none, "scrollbar-width", "none")
	none.Set("&::-webkit-scrollbar", NewObj("display", "none"))
	api.AddUtilities(NewObj(
		".scrollbar", size("auto", "var(--scrollbar-width, 16px)", "var(--scrollbar-height, 16px)"),
		".scrollbar-thin", size("thin", "8px", "8px"),
		".scrollbar-none", none), nil)

	themeColors := flattenColorPalette(api.Theme("colors"))
	colors := emptyObj()
	for _, k := range themeColors.names {
		colors.Set(k, toColorValue(themeColors.values[k]))
	}
	for _, c := range scrollbarComponents {
		c := c
		api.MatchUtilities([]NamedUtility{{"scrollbar-" + c, func(v any, _ any) []*Obj {
			return []*Obj{NewObj("--scrollbar-"+c, jsString(toColorValue(v))+" !important")}
		}}}, MatchOptions{Values: colors, Types: t("color")})
	}

	hoverOnly := api.ctx.cfg.flagEnabled("hoverOnlyWhenSupported")
	for _, variant := range []string{"hover", "focus", "focus-visible", "active", "enabled", "disabled"} {
		variant := variant
		api.AddVariantFunc(variant, func(v *VariantCtx) (string, []string, bool) {
			suffix := "-" + variant
			found := false
			v.api.clone.WalkRules(func(r *Node) {
				r.WalkDecls(func(d *Node) {
					if !strings.HasPrefix(d.Prop, "--scrollbar-") {
						return
					}
					found = true
					if !strings.HasSuffix(d.Prop, suffix) {
						d.Prop += suffix
					}
				})
			})
			if found {
				if variant == "hover" && hoverOnly {
					return "@media (hover: hover) and (pointer: fine) { & }", nil, false
				}
				return "&", nil, false
			}
			if variant == "hover" && hoverOnly {
				return "@media (hover: hover) and (pointer: fine) { &:hover }", nil, false
			}
			return "&:" + variant, nil, false
		})
	}

	if !webkitOnly {
		return
	}
	property := func(class, name, section string) {
		api.MatchUtilities([]NamedUtility{{class, func(v any, _ any) []*Obj {
			return []*Obj{NewObj(name, v)}
		}}}, MatchOptions{Values: api.ThemeObj(section)})
	}
	for _, c := range scrollbarComponents {
		property("scrollbar-"+c+"-rounded", "--scrollbar-"+c+"-radius", "borderRadius")
	}
	property("scrollbar-w", "--scrollbar-width", "width")
	property("scrollbar-h", "--scrollbar-height", "height")
}

// ---- tailwindcss-rtl ----

func rtlNameClass(prefix, key string) string {
	switch {
	case key == "default" || key == "DEFAULT":
		return "." + escapeClassName(prefix)
	case key == "-":
		return "." + escapeClassName("-"+prefix)
	case strings.HasPrefix(key, "-"):
		return "." + escapeClassName("-"+prefix+key)
	}
	return "." + escapeClassName(prefix+"-"+key)
}

func rtlEach(api *PluginAPI, themeKey string, gen func(mod string, v any) *Obj) []*Obj {
	var out []*Obj
	th := api.ThemeObj(themeKey)
	for _, k := range th.keys() {
		out = append(out, gen(k, th.values[k]))
	}
	return out
}

func zeroToPx(v any) string {
	s := jsString(v)
	if s == "0" {
		return "0px"
	}
	return s
}

// rtlPlugin ports tailwindcss-rtl 0.9.0.
func rtlPlugin(api *PluginAPI) {
	add := func(objs []*Obj) { api.AddUtilities(objs, nil) }
	const ltr, rtl = `[dir="ltr"] `, `[dir="rtl"] `
	add(rtlEach(api, "padding", func(m string, v any) *Obj {
		return NewObj(rtlNameClass("ps", m), NewObj("paddingInlineStart", v), rtlNameClass("pe", m), NewObj("paddingInlineEnd", v))
	}))
	add(rtlEach(api, "margin", func(m string, v any) *Obj {
		return NewObj(rtlNameClass("ms", m), NewObj("marginInlineStart", v), rtlNameClass("me", m), NewObj("marginInlineEnd", v))
	}))
	add(rtlEach(api, "inset", func(m string, v any) *Obj {
		return NewObj(rtl+rtlNameClass("start", m), NewObj("right", v), rtl+rtlNameClass("end", m), NewObj("left", v),
			ltr+rtlNameClass("end", m), NewObj("right", v), ltr+rtlNameClass("start", m), NewObj("left", v))
	}))
	radius := rtlEach(api, "borderRadius", func(m string, v any) *Obj {
		return NewObj(
			ltr+rtlNameClass("rounded-e", m), NewObj("borderTopRightRadius", v, "borderBottomRightRadius", v),
			ltr+rtlNameClass("rounded-s", m), NewObj("borderTopLeftRadius", v, "borderBottomLeftRadius", v),
			rtl+rtlNameClass("rounded-e", m), NewObj("borderTopLeftRadius", v, "borderBottomLeftRadius", v),
			rtl+rtlNameClass("rounded-s", m), NewObj("borderTopRightRadius", v, "borderBottomRightRadius", v))
	})
	radius = append(radius, rtlEach(api, "borderRadius", func(m string, v any) *Obj {
		return NewObj(
			ltr+rtlNameClass("rounded-ts", m), NewObj("borderTopLeftRadius", v),
			ltr+rtlNameClass("rounded-te", m), NewObj("borderTopRightRadius", v),
			ltr+rtlNameClass("rounded-be", m), NewObj("borderBottomRightRadius", v),
			ltr+rtlNameClass("rounded-bs", m), NewObj("borderBottomLeftRadius", v),
			rtl+rtlNameClass("rounded-te", m), NewObj("borderTopLeftRadius", v),
			rtl+rtlNameClass("rounded-ts", m), NewObj("borderTopRightRadius", v),
			rtl+rtlNameClass("rounded-bs", m), NewObj("borderBottomRightRadius", v),
			rtl+rtlNameClass("rounded-be", m), NewObj("borderBottomLeftRadius", v))
	})...)
	add(radius)
	api.AddUtilities(NewObj(
		ltr+".clear-start", NewObj("clear", "left"), ltr+".clear-end", NewObj("clear", "right"),
		rtl+".clear-start", NewObj("clear", "right"), rtl+".clear-end", NewObj("clear", "left")), nil)
	api.AddUtilities(NewObj(
		rtl+".float-start", NewObj("float", "right"), rtl+".float-end", NewObj("float", "left"),
		ltr+".float-end", NewObj("float", "right"), ltr+".float-start", NewObj("float", "left")), nil)
	add(rtlEach(api, "borderWidth", func(m string, v any) *Obj {
		return NewObj(rtlNameClass("border-e", m), NewObj("borderInlineEndWidth", v), rtlNameClass("border-s", m), NewObj("borderInlineStartWidth", v))
	}))
	api.AddUtilities(NewObj(
		rtl+".text-start", NewObj("text-align", "right"), rtl+".text-end", NewObj("text-align", "left"),
		ltr+".text-end", NewObj("text-align", "right"), ltr+".text-start", NewObj("text-align", "left")), nil)
	api.AddUtilities(NewObj(
		ltr+".origin-top-start", NewObj("transform-origin", "top left"),
		ltr+".origin-top-end", NewObj("transform-origin", "top right"),
		ltr+".origin-bottom-start", NewObj("transform-origin", "bottom left"),
		ltr+".origin-bottom-end", NewObj("transform-origin", "bottom right"),
		ltr+".origin-start", NewObj("transform-origin", "left"),
		ltr+".origin-end", NewObj("transform-origin", "right"),
		rtl+".origin-top-start", NewObj("transform-origin", "top right"),
		rtl+".origin-top-end", NewObj("transform-origin", "top left"),
		rtl+".origin-bottom-start", NewObj("transform-origin", "bottom right"),
		rtl+".origin-bottom-end", NewObj("transform-origin", "bottom left"),
		rtl+".origin-start", NewObj("transform-origin", "right"),
		rtl+".origin-end", NewObj("transform-origin", "left")), nil)
	const nh = " > :not([hidden]) ~ :not([hidden])"
	space := rtlEach(api, "space", func(m string, v any) *Obj {
		s := zeroToPx(v)
		return NewObj(rtlNameClass("space-s", m)+nh, NewObj("--tw-space-s-reverse", "0",
			"marginInlineEnd", "calc("+s+" * var(--tw-space-s-reverse))",
			"marginInlineStart", "calc("+s+" * calc(1 - var(--tw-space-s-reverse)))"))
	})
	add(append(space, NewObj(".space-s-reverse"+nh, NewObj("--tw-space-s-reverse", "1"))))
	divide := rtlEach(api, "divideWidth", func(m string, v any) *Obj {
		s := zeroToPx(v)
		return NewObj(rtlNameClass("divide-s", m)+nh, NewObj("--tw-divide-s-reverse", "0",
			"borderInlineEndWidth", "calc("+s+" * var(--tw-divide-s-reverse))",
			"borderInlineStartWidth", "calc("+s+" * calc(1 - var(--tw-divide-s-reverse)))"))
	})
	add(append(divide, NewObj(".divide-s-reverse"+nh, NewObj("--tw-divide-s-reverse", "1"))))
}

// postizChildPlugin is the inline plugin of Postiz's tailwind.config.cjs.
func postizChildPlugin(api *PluginAPI) {
	api.AddVariant("child", "& > *")
	api.AddVariant("child-hover", "& > *:hover")
}
