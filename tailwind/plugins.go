package tailwind

// Go ports of Tailwind plugins: @tailwindcss/forms (forms.go),
// @tailwindcss/typography (typography.go), and here those of the first target
// config.
//
//   - tailwind-scrollbar 3.1.0 (MIT, Graham Still): default options
//     (preferredStrategy "standard", nocompatible false).
//   - tailwindcss-rtl 0.9.0 (MIT, 20lives).
//   - postiz-child: the inline plugin in Postiz's tailwind.config.cjs, which
//     adds the `child` and `child-hover` variants.

import (
	"fmt"
	"strings"
)

// namedPlugins makes each Go plugin from the options of its JavaScript
// original.
var namedPlugins = map[string]func(options *Obj) (*PluginDef, error){
	"@tailwindcss/forms":      formsPlugin,
	"@tailwindcss/typography": typographyPlugin,
	"tailwind-scrollbar":      handlerOnly(ScrollbarPlugin),
	"tailwindcss-rtl":         handlerOnly(RTLPlugin),
	"postiz-child":            handlerOnly(ChildVariantsPlugin),
	lineClampPlugin:           handlerOnly(nil),
}

// lineClampPlugin is part of Tailwind since 3.3, which drops it from the
// plugins with a warning.
const lineClampPlugin = "@tailwindcss/line-clamp"

func handlerOnly(p Plugin) func(*Obj) (*PluginDef, error) {
	return func(options *Obj) (*PluginDef, error) {
		if options.Len() > 0 {
			return nil, fmt.Errorf("the options of this plugin are not supported in Go: %s", strings.Join(options.Keys, ", "))
		}
		return &PluginDef{Handler: p}, nil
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

// ScrollbarPlugin ports tailwind-scrollbar 3.1.0 with default options.
func ScrollbarPlugin(api *PluginAPI) {
	api.AddBase(NewObj("*", NewObj("scrollbar-color", "initial", "scrollbar-width", "initial")))

	sb := emptyObj()
	scrollbarBaseUtilities(sb)
	sb.Set("scrollbar-width", "auto")
	sb.Set("scrollbar-color", "var(--scrollbar-thumb, initial) var(--scrollbar-track, initial)")
	sb.Set("&::-webkit-scrollbar", NewObj("display", "block", "width", "var(--scrollbar-width, 16px)", "height", "var(--scrollbar-height, 16px)"))
	thin := emptyObj()
	scrollbarBaseUtilities(thin)
	thin.Set("scrollbar-width", "thin")
	thin.Set("scrollbar-color", "var(--scrollbar-thumb, initial) var(--scrollbar-track, initial)")
	thin.Set("&::-webkit-scrollbar", NewObj("display", "block", "width", "8px", "height", "8px"))
	none := NewObj("scrollbar-width", "none", "&::-webkit-scrollbar", NewObj("display", "none"))
	api.AddUtilities(NewObj(".scrollbar", sb, ".scrollbar-thin", thin, ".scrollbar-none", none), nil)

	themeColors := flattenColorPalette(api.Theme("colors"))
	colors := emptyObj()
	for _, k := range themeColors.Keys {
		colors.Set(k, toColorValue(themeColors.M[k]))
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
		api.AddVariantFunc(variant, nil, func(v *VariantCtx) (string, []string, bool) {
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
		out = append(out, gen(k, th.M[k]))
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

// RTLPlugin ports tailwindcss-rtl 0.9.0.
func RTLPlugin(api *PluginAPI) {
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

// ChildVariantsPlugin is the inline plugin of Postiz's tailwind.config.cjs.
func ChildVariantsPlugin(api *PluginAPI) {
	api.AddVariant("child", "& > *")
	api.AddVariant("child-hover", "& > *:hover")
}
