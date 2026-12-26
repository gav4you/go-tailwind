package tailwind

// Port of the utility plugins in tailwindcss src/corePlugins.js (MIT).
// Plugins whose output does not depend on the config are embedded as data in
// static_plugins.json (exported by reference/export-static-plugins.cjs); the
// rest are ported by hand below.

import (
	"cmp"
	_ "embed"
	"maps"
	"strconv"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/jssort"
	"github.com/gav4you/go4wind/internal/jsstyle"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

//go:embed preflight.css
var preflightCSS string

// Preflight returns Tailwind's base styles, the file preflight.css in its package.
func Preflight() string { return preflightCSS }

//go:embed static_plugins.json
var staticPluginsJSON []byte

const tailwindVersion = "3.4.19"

var corePluginList = []string{
	"preflight", "container", "accessibility", "pointerEvents", "visibility", "position", "inset", "isolation",
	"zIndex", "order", "gridColumn", "gridColumnStart", "gridColumnEnd", "gridRow", "gridRowStart", "gridRowEnd",
	"float", "clear", "margin", "boxSizing", "lineClamp", "display", "aspectRatio", "size", "height", "maxHeight",
	"minHeight", "width", "minWidth", "maxWidth", "flex", "flexShrink", "flexGrow", "flexBasis", "tableLayout",
	"captionSide", "borderCollapse", "borderSpacing", "transformOrigin", "translate", "rotate", "skew", "scale",
	"transform", "animation", "cursor", "touchAction", "userSelect", "resize", "scrollSnapType", "scrollSnapAlign",
	"scrollSnapStop", "scrollMargin", "scrollPadding", "listStylePosition", "listStyleType", "listStyleImage",
	"appearance", "columns", "breakBefore", "breakInside", "breakAfter", "gridAutoColumns", "gridAutoFlow",
	"gridAutoRows", "gridTemplateColumns", "gridTemplateRows", "flexDirection", "flexWrap", "placeContent",
	"placeItems", "alignContent", "alignItems", "justifyContent", "justifyItems", "gap", "space", "divideWidth",
	"divideStyle", "divideColor", "divideOpacity", "placeSelf", "alignSelf", "justifySelf", "overflow",
	"overscrollBehavior", "scrollBehavior", "textOverflow", "hyphens", "whitespace", "textWrap", "wordBreak",
	"borderRadius", "borderWidth", "borderStyle", "borderColor", "borderOpacity", "backgroundColor",
	"backgroundOpacity", "backgroundImage", "gradientColorStops", "boxDecorationBreak", "backgroundSize",
	"backgroundAttachment", "backgroundClip", "backgroundPosition", "backgroundRepeat", "backgroundOrigin", "fill",
	"stroke", "strokeWidth", "objectFit", "objectPosition", "padding", "textAlign", "textIndent", "verticalAlign",
	"fontFamily", "fontSize", "fontWeight", "textTransform", "fontStyle", "fontVariantNumeric", "lineHeight",
	"letterSpacing", "textColor", "textOpacity", "textDecoration", "textDecorationColor", "textDecorationStyle",
	"textDecorationThickness", "textUnderlineOffset", "fontSmoothing", "placeholderColor", "placeholderOpacity",
	"caretColor", "accentColor", "opacity", "backgroundBlendMode", "mixBlendMode", "boxShadow", "boxShadowColor",
	"outlineStyle", "outlineWidth", "outlineOffset", "outlineColor", "ringWidth", "ringColor", "ringOpacity",
	"ringOffsetWidth", "ringOffsetColor", "blur", "brightness", "contrast", "dropShadow", "grayscale", "hueRotate",
	"invert", "saturate", "sepia", "filter", "backdropBlur", "backdropBrightness", "backdropContrast",
	"backdropGrayscale", "backdropHueRotate", "backdropInvert", "backdropOpacity", "backdropSaturate",
	"backdropSepia", "backdropFilter", "transitionProperty", "transitionDelay", "transitionDuration",
	"transitionTimingFunction", "willChange", "contain", "content", "forcedColorAdjust",
}

var corePlugins = sync.OnceValue(func() map[string]Plugin {
	v, err := ParseJSON(staticPluginsJSON)
	if err != nil {
		panic("static_plugins.json: " + err.Error())
	}
	plugins := map[string]Plugin{}
	static := v.(*Obj).lookup("static").(*Obj)
	for _, name := range static.names {
		calls := static.lookup(name).([]any)
		plugins[name] = staticPlugin(calls)
	}
	maps.Copy(plugins, dynamicPlugins())
	return plugins
})

func staticPlugin(calls []any) Plugin {
	return func(api *PluginAPI) {
		for _, c := range calls {
			call := c.(*Obj)
			styles := call.lookup("styles")
			switch call.lookup("type") {
			case "addDefaults":
				api.AddDefaults(call.lookup("group").(string), styles.(*Obj))
			case "addBase":
				api.AddBase(styles)
			case "addComponents":
				api.AddComponents(objList(styles), nil)
			case "addUtilities":
				api.AddUtilities(objList(styles), nil)
			}
		}
	}
}

func objList(v any) any {
	if a, ok := v.([]any); ok {
		var out []*Obj
		for _, x := range a {
			out = append(out, x.(*Obj))
		}
		return out
	}
	return v
}

// ---- createUtilityPlugin ----

// fixed is a property with a fixed value in createUtilityPlugin.
type fixed struct {
	k string
	v any
}

type cupItem struct {
	prefix string
	props  []any // string (gets the value) or fixed
}

type cupOpts struct {
	types                  []TypeSpec
	supportsNegativeValues bool
	filterDefault          bool
}

var emptyObj = func() *Obj { return &Obj{} }

func defaultsRef(group string) fixed { return fixed{"@defaults " + group, nil} }

func createUtilityPlugin(themeKey string, groups [][]cupItem, o cupOpts) Plugin {
	if groups == nil {
		groups = [][]cupItem{{{themeKey, []any{themeKey}}}}
	}
	return func(api *PluginAPI) {
		for _, group := range groups {
			var utils []NamedUtility
			for _, item := range group {
				item := item
				utils = append(utils, NamedUtility{Name: item.prefix, Fn: func(value any, _ any) []*Obj {
					out := emptyObj()
					for _, p := range item.props {
						switch x := p.(type) {
						case string:
							out.Set(x, api.ctx.postcss().transformThemeValue(themeKey, value, ColorOptions{}))
						case fixed:
							if x.v == nil {
								out.Set(x.k, emptyObj())
							} else {
								out.Set(x.k, x.v)
							}
						}
					}
					return []*Obj{out}
				}})
			}
			values := api.ThemeObj(themeKey)
			if o.filterDefault {
				values = objOf(api.Theme(themeKey))
				values.Delete("DEFAULT")
			}
			api.MatchUtilities(utils, MatchOptions{Types: o.types, Values: values, SupportsNegativeValues: o.supportsNegativeValues})
		}
	}
}

func withoutKey(o *Obj, key string) *Obj {
	c := emptyObj()
	for _, k := range o.names {
		if k != key {
			c.Set(k, o.lookup(k))
		}
	}
	return c
}

func one(prefix string, props ...any) [][]cupItem {
	return [][]cupItem{{{prefix, props}}}
}

func it(prefix string, props ...any) cupItem { return cupItem{prefix, props} }

func t(names ...string) []TypeSpec { return typesOf(names...) }

const (
	cssTransformValue      = "translate(var(--tw-translate-x), var(--tw-translate-y)) rotate(var(--tw-rotate)) skewX(var(--tw-skew-x)) skewY(var(--tw-skew-y)) scaleX(var(--tw-scale-x)) scaleY(var(--tw-scale-y))"
	cssFilterValue         = "var(--tw-blur) var(--tw-brightness) var(--tw-contrast) var(--tw-grayscale) var(--tw-hue-rotate) var(--tw-invert) var(--tw-saturate) var(--tw-sepia) var(--tw-drop-shadow)"
	cssBackdropFilterValue = "var(--tw-backdrop-blur) var(--tw-backdrop-brightness) var(--tw-backdrop-contrast) var(--tw-backdrop-grayscale) var(--tw-backdrop-hue-rotate) var(--tw-backdrop-invert) var(--tw-backdrop-opacity) var(--tw-backdrop-saturate) var(--tw-backdrop-sepia)"
)

var neg = cupOpts{supportsNegativeValues: true}

func transformItem(prefix, variable string) cupItem {
	return it(prefix, defaultsRef("transform"), variable, fixed{"transform", cssTransformValue})
}

// colorUtility registers matchUtilities with flattened colors.
func colorUtility(api *PluginAPI, themeKey string, dropDefault bool, types []TypeSpec, utils ...NamedUtility) {
	values := api.palette(api.colorsOf(themeKey), func(colors any) *Obj {
		values := flattenColorPalette(colors)
		if dropDefault {
			return withoutKey(values, "DEFAULT")
		}
		return values
	})
	if types == nil {
		types = t("color", "any")
	}
	api.MatchUtilities(utils, MatchOptions{values: values, Types: types})
}

// palette returns flatten(colors), the values of a utility, for when a class first asks
// for one: each of 20 utilities has all colours, and most stylesheets use few of them.
func (a *PluginAPI) palette(colors any, flatten func(colors any) *Obj) func() *Obj {
	if len(a.ctx.cfg.Plugins) > 0 { // one of these could change the colours before that
		colors = cloneDeep(colors)
	}
	return sync.OnceValue(func() *Obj { return flatten(colors) })
}

func (a *PluginAPI) corePluginEnabled(name string) bool {
	if a.ctx.cfg.CorePlugins == nil {
		return true
	}
	return containsStr(a.ctx.cfg.CorePlugins, name)
}

func alphaColor(api *PluginAPI, opacityPlugin, variable string, props ...string) UtilityFn {
	return func(value any, _ any) []*Obj {
		if !api.corePluginEnabled(opacityPlugin) {
			o := emptyObj()
			for _, p := range props {
				o.Set(p, toColorValue(value))
			}
			return []*Obj{o}
		}
		return []*Obj{withAlphaVariable(value, props, variable)}
	}
}

func simpleColor(prop string) UtilityFn {
	return func(value any, _ any) []*Obj { return []*Obj{NewObj(prop, toColorValue(value))} }
}

func filterUtil(variable, fn string) UtilityFn {
	return func(value any, _ any) []*Obj {
		return []*Obj{NewObj(variable, fn+"("+jsString(value)+")", "@defaults filter", emptyObj(), "filter", cssFilterValue)}
	}
}

func backdropUtil(variable, fn string) UtilityFn {
	return func(value any, _ any) []*Obj {
		return []*Obj{NewObj(variable, fn+"("+jsString(value)+")", "@defaults backdrop-filter", emptyObj(),
			"-webkit-backdrop-filter", cssBackdropFilterValue, "backdrop-filter", cssBackdropFilterValue)}
	}
}

func dynamicPlugins() map[string]Plugin {
	p := map[string]Plugin{}

	p["preflight"] = func(api *PluginAPI) {
		root := ParseCSS(preflightCSS)
		nodes := append([]*Node{{Type: CommentNode, NoRaws: true, Text: "! tailwindcss v" + tailwindVersion + " | MIT License | https://tailwindcss.com"}}, root.Nodes...)
		for _, n := range nodes {
			n.Parent = nil
		}
		api.AddBase(nodes)
	}
	p["container"] = containerPlugin

	p["inset"] = createUtilityPlugin("inset", [][]cupItem{
		{it("inset", "inset")},
		{it("inset-x", "left", "right"), it("inset-y", "top", "bottom")},
		{it("start", "inset-inline-start"), it("end", "inset-inline-end"), it("top", "top"), it("right", "right"), it("bottom", "bottom"), it("left", "left")},
	}, neg)
	p["zIndex"] = createUtilityPlugin("zIndex", one("z", "zIndex"), neg)
	p["order"] = createUtilityPlugin("order", nil, neg)
	p["gridColumn"] = createUtilityPlugin("gridColumn", one("col", "gridColumn"), cupOpts{})
	p["gridColumnStart"] = createUtilityPlugin("gridColumnStart", one("col-start", "gridColumnStart"), neg)
	p["gridColumnEnd"] = createUtilityPlugin("gridColumnEnd", one("col-end", "gridColumnEnd"), neg)
	p["gridRow"] = createUtilityPlugin("gridRow", one("row", "gridRow"), cupOpts{})
	p["gridRowStart"] = createUtilityPlugin("gridRowStart", one("row-start", "gridRowStart"), neg)
	p["gridRowEnd"] = createUtilityPlugin("gridRowEnd", one("row-end", "gridRowEnd"), neg)
	p["margin"] = createUtilityPlugin("margin", [][]cupItem{
		{it("m", "margin")},
		{it("mx", "margin-left", "margin-right"), it("my", "margin-top", "margin-bottom")},
		{it("ms", "margin-inline-start"), it("me", "margin-inline-end"), it("mt", "margin-top"), it("mr", "margin-right"), it("mb", "margin-bottom"), it("ml", "margin-left")},
	}, neg)
	p["lineClamp"] = func(api *PluginAPI) {
		api.MatchUtilities([]NamedUtility{{"line-clamp", func(v any, _ any) []*Obj {
			return []*Obj{NewObj("overflow", "hidden", "display", "-webkit-box", "-webkit-box-orient", "vertical", "-webkit-line-clamp", jsString(v))}
		}}}, MatchOptions{Values: api.ThemeObj("lineClamp")})
		api.AddUtilities(NewObj(".line-clamp-none", NewObj("overflow", "visible", "display", "block", "-webkit-box-orient", "horizontal", "-webkit-line-clamp", "none")), nil)
	}
	p["aspectRatio"] = createUtilityPlugin("aspectRatio", one("aspect", "aspect-ratio"), cupOpts{})
	p["size"] = createUtilityPlugin("size", one("size", "width", "height"), cupOpts{})
	p["height"] = createUtilityPlugin("height", one("h", "height"), cupOpts{})
	p["maxHeight"] = createUtilityPlugin("maxHeight", one("max-h", "maxHeight"), cupOpts{})
	p["minHeight"] = createUtilityPlugin("minHeight", one("min-h", "minHeight"), cupOpts{})
	p["width"] = createUtilityPlugin("width", one("w", "width"), cupOpts{})
	p["minWidth"] = createUtilityPlugin("minWidth", one("min-w", "minWidth"), cupOpts{})
	p["maxWidth"] = createUtilityPlugin("maxWidth", one("max-w", "maxWidth"), cupOpts{})
	p["flex"] = createUtilityPlugin("flex", nil, cupOpts{})
	p["flexShrink"] = createUtilityPlugin("flexShrink", [][]cupItem{{it("flex-shrink", "flex-shrink")}, {it("shrink", "flex-shrink")}}, cupOpts{})
	p["flexGrow"] = createUtilityPlugin("flexGrow", [][]cupItem{{it("flex-grow", "flex-grow")}, {it("grow", "flex-grow")}}, cupOpts{})
	p["flexBasis"] = createUtilityPlugin("flexBasis", one("basis", "flex-basis"), cupOpts{})
	p["borderSpacing"] = func(api *PluginAPI) {
		api.AddDefaults("border-spacing", NewObj("--tw-border-spacing-x", 0.0, "--tw-border-spacing-y", 0.0))
		bs := "var(--tw-border-spacing-x) var(--tw-border-spacing-y)"
		api.MatchUtilities([]NamedUtility{
			{"border-spacing", func(v any, _ any) []*Obj {
				return []*Obj{NewObj("--tw-border-spacing-x", v, "--tw-border-spacing-y", v, "@defaults border-spacing", emptyObj(), "border-spacing", bs)}
			}},
			{"border-spacing-x", func(v any, _ any) []*Obj {
				return []*Obj{NewObj("--tw-border-spacing-x", v, "@defaults border-spacing", emptyObj(), "border-spacing", bs)}
			}},
			{"border-spacing-y", func(v any, _ any) []*Obj {
				return []*Obj{NewObj("--tw-border-spacing-y", v, "@defaults border-spacing", emptyObj(), "border-spacing", bs)}
			}},
		}, MatchOptions{Values: api.ThemeObj("borderSpacing")})
	}
	p["transformOrigin"] = createUtilityPlugin("transformOrigin", one("origin", "transformOrigin"), cupOpts{})
	p["translate"] = createUtilityPlugin("translate", [][]cupItem{{transformItem("translate-x", "--tw-translate-x"), transformItem("translate-y", "--tw-translate-y")}}, neg)
	p["rotate"] = createUtilityPlugin("rotate", [][]cupItem{{transformItem("rotate", "--tw-rotate")}}, neg)
	p["skew"] = createUtilityPlugin("skew", [][]cupItem{{transformItem("skew-x", "--tw-skew-x"), transformItem("skew-y", "--tw-skew-y")}}, neg)
	p["scale"] = createUtilityPlugin("scale", [][]cupItem{
		{it("scale", defaultsRef("transform"), "--tw-scale-x", "--tw-scale-y", fixed{"transform", cssTransformValue})},
		{transformItem("scale-x", "--tw-scale-x"), transformItem("scale-y", "--tw-scale-y")},
	}, neg)
	p["animation"] = animationPlugin
	p["cursor"] = createUtilityPlugin("cursor", nil, cupOpts{})
	p["scrollMargin"] = createUtilityPlugin("scrollMargin", [][]cupItem{
		{it("scroll-m", "scroll-margin")},
		{it("scroll-mx", "scroll-margin-left", "scroll-margin-right"), it("scroll-my", "scroll-margin-top", "scroll-margin-bottom")},
		{it("scroll-ms", "scroll-margin-inline-start"), it("scroll-me", "scroll-margin-inline-end"), it("scroll-mt", "scroll-margin-top"), it("scroll-mr", "scroll-margin-right"), it("scroll-mb", "scroll-margin-bottom"), it("scroll-ml", "scroll-margin-left")},
	}, neg)
	p["scrollPadding"] = createUtilityPlugin("scrollPadding", [][]cupItem{
		{it("scroll-p", "scroll-padding")},
		{it("scroll-px", "scroll-padding-left", "scroll-padding-right"), it("scroll-py", "scroll-padding-top", "scroll-padding-bottom")},
		{it("scroll-ps", "scroll-padding-inline-start"), it("scroll-pe", "scroll-padding-inline-end"), it("scroll-pt", "scroll-padding-top"), it("scroll-pr", "scroll-padding-right"), it("scroll-pb", "scroll-padding-bottom"), it("scroll-pl", "scroll-padding-left")},
	}, cupOpts{})
	p["listStyleType"] = createUtilityPlugin("listStyleType", one("list", "listStyleType"), cupOpts{})
	p["listStyleImage"] = createUtilityPlugin("listStyleImage", one("list-image", "listStyleImage"), cupOpts{})
	p["columns"] = createUtilityPlugin("columns", one("columns", "columns"), cupOpts{})
	p["gridAutoColumns"] = createUtilityPlugin("gridAutoColumns", one("auto-cols", "gridAutoColumns"), cupOpts{})
	p["gridAutoRows"] = createUtilityPlugin("gridAutoRows", one("auto-rows", "gridAutoRows"), cupOpts{})
	p["gridTemplateColumns"] = createUtilityPlugin("gridTemplateColumns", one("grid-cols", "gridTemplateColumns"), cupOpts{})
	p["gridTemplateRows"] = createUtilityPlugin("gridTemplateRows", one("grid-rows", "gridTemplateRows"), cupOpts{})
	p["gap"] = createUtilityPlugin("gap", [][]cupItem{{it("gap", "gap")}, {it("gap-x", "columnGap"), it("gap-y", "rowGap")}}, cupOpts{})

	const notHidden = "& > :not([hidden]) ~ :not([hidden])"
	zeroPx := func(v any) string {
		s := jsString(v)
		if s == "0" {
			return "0px"
		}
		return s
	}
	p["space"] = func(api *PluginAPI) {
		api.MatchUtilities([]NamedUtility{
			{"space-x", func(v any, _ any) []*Obj {
				s := zeroPx(v)
				return []*Obj{NewObj(notHidden, NewObj("--tw-space-x-reverse", "0", "margin-right", "calc("+s+" * var(--tw-space-x-reverse))", "margin-left", "calc("+s+" * calc(1 - var(--tw-space-x-reverse)))"))}
			}},
			{"space-y", func(v any, _ any) []*Obj {
				s := zeroPx(v)
				return []*Obj{NewObj(notHidden, NewObj("--tw-space-y-reverse", "0", "margin-top", "calc("+s+" * calc(1 - var(--tw-space-y-reverse)))", "margin-bottom", "calc("+s+" * var(--tw-space-y-reverse))"))}
			}},
		}, MatchOptions{Values: api.ThemeObj("space"), SupportsNegativeValues: true})
		api.AddUtilities(NewObj(
			".space-y-reverse > :not([hidden]) ~ :not([hidden])", NewObj("--tw-space-y-reverse", "1"),
			".space-x-reverse > :not([hidden]) ~ :not([hidden])", NewObj("--tw-space-x-reverse", "1"),
		), nil)
	}
	p["divideWidth"] = func(api *PluginAPI) {
		api.MatchUtilities([]NamedUtility{
			{"divide-x", func(v any, _ any) []*Obj {
				s := zeroPx(v)
				return []*Obj{NewObj(notHidden, NewObj("@defaults border-width", emptyObj(), "--tw-divide-x-reverse", "0", "border-right-width", "calc("+s+" * var(--tw-divide-x-reverse))", "border-left-width", "calc("+s+" * calc(1 - var(--tw-divide-x-reverse)))"))}
			}},
			{"divide-y", func(v any, _ any) []*Obj {
				s := zeroPx(v)
				return []*Obj{NewObj(notHidden, NewObj("@defaults border-width", emptyObj(), "--tw-divide-y-reverse", "0", "border-top-width", "calc("+s+" * calc(1 - var(--tw-divide-y-reverse)))", "border-bottom-width", "calc("+s+" * var(--tw-divide-y-reverse))"))}
			}},
		}, MatchOptions{Values: api.ThemeObj("divideWidth"), Types: t("line-width", "length", "any")})
		api.AddUtilities(NewObj(
			".divide-y-reverse > :not([hidden]) ~ :not([hidden])", NewObj("@defaults border-width", emptyObj(), "--tw-divide-y-reverse", "1"),
			".divide-x-reverse > :not([hidden]) ~ :not([hidden])", NewObj("@defaults border-width", emptyObj(), "--tw-divide-x-reverse", "1"),
		), nil)
	}
	p["divideColor"] = func(api *PluginAPI) {
		colorUtility(api, "divideColor", true, nil, NamedUtility{"divide", func(v any, _ any) []*Obj {
			if !api.corePluginEnabled("divideOpacity") {
				return []*Obj{NewObj(notHidden, NewObj("border-color", toColorValue(v)))}
			}
			return []*Obj{NewObj(notHidden, withAlphaVariable(v, []string{"border-color"}, "--tw-divide-opacity"))}
		}})
	}
	p["divideOpacity"] = func(api *PluginAPI) {
		api.MatchUtilities([]NamedUtility{{"divide-opacity", func(v any, _ any) []*Obj {
			return []*Obj{NewObj(notHidden, NewObj("--tw-divide-opacity", v))}
		}}}, MatchOptions{Values: api.ThemeObj("divideOpacity")})
	}
	p["borderRadius"] = createUtilityPlugin("borderRadius", [][]cupItem{
		{it("rounded", "border-radius")},
		{it("rounded-s", "border-start-start-radius", "border-end-start-radius"), it("rounded-e", "border-start-end-radius", "border-end-end-radius"),
			it("rounded-t", "border-top-left-radius", "border-top-right-radius"), it("rounded-r", "border-top-right-radius", "border-bottom-right-radius"),
			it("rounded-b", "border-bottom-right-radius", "border-bottom-left-radius"), it("rounded-l", "border-top-left-radius", "border-bottom-left-radius")},
		{it("rounded-ss", "border-start-start-radius"), it("rounded-se", "border-start-end-radius"), it("rounded-ee", "border-end-end-radius"), it("rounded-es", "border-end-start-radius"),
			it("rounded-tl", "border-top-left-radius"), it("rounded-tr", "border-top-right-radius"), it("rounded-br", "border-bottom-right-radius"), it("rounded-bl", "border-bottom-left-radius")},
	}, cupOpts{})
	bw := defaultsRef("border-width")
	p["borderWidth"] = createUtilityPlugin("borderWidth", [][]cupItem{
		{it("border", bw, "border-width")},
		{it("border-x", bw, "border-left-width", "border-right-width"), it("border-y", bw, "border-top-width", "border-bottom-width")},
		{it("border-s", bw, "border-inline-start-width"), it("border-e", bw, "border-inline-end-width"), it("border-t", bw, "border-top-width"),
			it("border-r", bw, "border-right-width"), it("border-b", bw, "border-bottom-width"), it("border-l", bw, "border-left-width")},
	}, cupOpts{types: t("line-width", "length")})
	p["borderColor"] = func(api *PluginAPI) {
		bc := func(name string, props ...string) NamedUtility {
			return NamedUtility{name, alphaColor(api, "borderOpacity", "--tw-border-opacity", props...)}
		}
		colorUtility(api, "borderColor", true, nil, bc("border", "border-color"))
		colorUtility(api, "borderColor", true, nil, bc("border-x", "border-left-color", "border-right-color"), bc("border-y", "border-top-color", "border-bottom-color"))
		colorUtility(api, "borderColor", true, nil, bc("border-s", "border-inline-start-color"), bc("border-e", "border-inline-end-color"),
			bc("border-t", "border-top-color"), bc("border-r", "border-right-color"), bc("border-b", "border-bottom-color"), bc("border-l", "border-left-color"))
	}
	p["borderOpacity"] = createUtilityPlugin("borderOpacity", one("border-opacity", "--tw-border-opacity"), cupOpts{})
	p["backgroundColor"] = func(api *PluginAPI) {
		colorUtility(api, "backgroundColor", false, nil, NamedUtility{"bg", alphaColor(api, "backgroundOpacity", "--tw-bg-opacity", "background-color")})
	}
	p["backgroundOpacity"] = createUtilityPlugin("backgroundOpacity", one("bg-opacity", "--tw-bg-opacity"), cupOpts{})
	p["backgroundImage"] = createUtilityPlugin("backgroundImage", one("bg", "background-image"), cupOpts{types: t("lookup", "image", "url")})
	p["gradientColorStops"] = gradientPlugin
	p["backgroundSize"] = createUtilityPlugin("backgroundSize", one("bg", "background-size"), cupOpts{types: t("lookup", "length", "percentage", "size")})
	p["backgroundPosition"] = createUtilityPlugin("backgroundPosition", one("bg", "background-position"), cupOpts{types: []TypeSpec{{Type: "lookup"}, {Type: "position", PreferOnConflict: true}}})
	p["fill"] = func(api *PluginAPI) { colorUtility(api, "fill", false, nil, NamedUtility{"fill", simpleColor("fill")}) }
	p["stroke"] = func(api *PluginAPI) {
		colorUtility(api, "stroke", false, t("color", "url", "any"), NamedUtility{"stroke", simpleColor("stroke")})
	}
	p["strokeWidth"] = createUtilityPlugin("strokeWidth", one("stroke", "stroke-width"), cupOpts{types: t("length", "number", "percentage")})
	p["objectPosition"] = createUtilityPlugin("objectPosition", one("object", "object-position"), cupOpts{})
	p["padding"] = createUtilityPlugin("padding", [][]cupItem{
		{it("p", "padding")},
		{it("px", "padding-left", "padding-right"), it("py", "padding-top", "padding-bottom")},
		{it("ps", "padding-inline-start"), it("pe", "padding-inline-end"), it("pt", "padding-top"), it("pr", "padding-right"), it("pb", "padding-bottom"), it("pl", "padding-left")},
	}, cupOpts{})
	p["textIndent"] = createUtilityPlugin("textIndent", one("indent", "text-indent"), neg)
	p["verticalAlign"] = func(api *PluginAPI) {
		corePluginsStaticOnly["verticalAlign"](api)
		api.MatchUtilities([]NamedUtility{{"align", func(v any, _ any) []*Obj { return []*Obj{NewObj("vertical-align", v)} }}}, MatchOptions{})
	}
	p["fontFamily"] = func(api *PluginAPI) {
		api.MatchUtilities([]NamedUtility{{"font", func(value any, _ any) []*Obj {
			families := value
			var opts *Obj
			if a, ok := value.([]any); ok && len(a) > 1 && isPlainObject(a[1]) {
				families, opts = a[0], a[1].(*Obj)
			}
			out := emptyObj()
			if a, ok := families.([]any); ok {
				parts := make([]string, len(a))
				for i, x := range a {
					parts[i] = jsString(x)
				}
				out.Set("font-family", strings.Join(parts, ", "))
			} else {
				out.Set("font-family", families)
			}
			if v, ok := opts.Get("fontFeatureSettings"); ok {
				out.Set("font-feature-settings", v)
			}
			if v, ok := opts.Get("fontVariationSettings"); ok {
				out.Set("font-variation-settings", v)
			}
			return []*Obj{out}
		}}}, MatchOptions{Values: api.ThemeObj("fontFamily"), Types: t("lookup", "generic-name", "family-name")})
	}
	p["fontSize"] = func(api *PluginAPI) {
		api.MatchUtilities([]NamedUtility{{"text", func(value any, modifier any) []*Obj {
			fontSize, options := value, any(nil)
			if a, ok := value.([]any); ok {
				fontSize = nil
				if len(a) > 0 {
					fontSize = a[0]
				}
				if len(a) > 1 {
					options = a[1]
				}
			}
			if modifier != nil && jsString(modifier) != "" {
				return []*Obj{NewObj("font-size", fontSize, "line-height", modifier)}
			}
			out := NewObj("font-size", fontSize)
			if o, ok := options.(*Obj); ok {
				for _, k := range []string{"lineHeight", "letterSpacing", "fontWeight"} {
					if v, ok := o.Get(k); ok {
						out.Set(jsstyle.Dashify(k), v)
					}
				}
			} else if options != nil {
				out.Set("line-height", options)
			}
			return []*Obj{out}
		}}}, MatchOptions{Values: api.ThemeObj("fontSize"), Modifiers: modifiers(api.Theme("lineHeight")), Types: t("absolute-size", "relative-size", "length", "percentage")})
	}
	p["fontWeight"] = createUtilityPlugin("fontWeight", one("font", "fontWeight"), cupOpts{types: t("lookup", "number", "any")})
	p["lineHeight"] = createUtilityPlugin("lineHeight", one("leading", "lineHeight"), cupOpts{})
	p["letterSpacing"] = createUtilityPlugin("letterSpacing", one("tracking", "letterSpacing"), neg)
	p["textColor"] = func(api *PluginAPI) {
		colorUtility(api, "textColor", false, nil, NamedUtility{"text", alphaColor(api, "textOpacity", "--tw-text-opacity", "color")})
	}
	p["textOpacity"] = createUtilityPlugin("textOpacity", one("text-opacity", "--tw-text-opacity"), cupOpts{})
	p["textDecorationColor"] = func(api *PluginAPI) {
		colorUtility(api, "textDecorationColor", false, nil, NamedUtility{"decoration", simpleColor("text-decoration-color")})
	}
	p["textDecorationThickness"] = createUtilityPlugin("textDecorationThickness", one("decoration", "text-decoration-thickness"), cupOpts{types: t("length", "percentage")})
	p["textUnderlineOffset"] = createUtilityPlugin("textUnderlineOffset", one("underline-offset", "text-underline-offset"), cupOpts{types: t("length", "percentage", "any")})
	p["placeholderColor"] = func(api *PluginAPI) {
		colorUtility(api, "placeholderColor", false, nil, NamedUtility{"placeholder", func(v any, _ any) []*Obj {
			if !api.corePluginEnabled("placeholderOpacity") {
				return []*Obj{NewObj("&::placeholder", NewObj("color", toColorValue(v)))}
			}
			return []*Obj{NewObj("&::placeholder", withAlphaVariable(v, []string{"color"}, "--tw-placeholder-opacity"))}
		}})
	}
	p["placeholderOpacity"] = func(api *PluginAPI) {
		api.MatchUtilities([]NamedUtility{{"placeholder-opacity", func(v any, _ any) []*Obj {
			return []*Obj{NewObj("&::placeholder", NewObj("--tw-placeholder-opacity", v))}
		}}}, MatchOptions{Values: api.ThemeObj("placeholderOpacity")})
	}
	p["caretColor"] = func(api *PluginAPI) {
		colorUtility(api, "caretColor", false, nil, NamedUtility{"caret", simpleColor("caret-color")})
	}
	p["accentColor"] = func(api *PluginAPI) {
		colorUtility(api, "accentColor", false, nil, NamedUtility{"accent", simpleColor("accent-color")})
	}
	p["opacity"] = createUtilityPlugin("opacity", one("opacity", "opacity"), cupOpts{})
	p["boxShadow"] = func(api *PluginAPI) {
		api.AddDefaults("box-shadow", NewObj("--tw-ring-offset-shadow", "0 0 #0000", "--tw-ring-shadow", "0 0 #0000", "--tw-shadow", "0 0 #0000", "--tw-shadow-colored", "0 0 #0000"))
		def := "var(--tw-ring-offset-shadow, 0 0 #0000), var(--tw-ring-shadow, 0 0 #0000), var(--tw-shadow)"
		api.MatchUtilities([]NamedUtility{{"shadow", func(value any, _ any) []*Obj {
			s := jsString(api.ctx.postcss().transformThemeValue("boxShadow", value, ColorOptions{}))
			ast := parseBoxShadowValue(s)
			for _, sh := range ast {
				if sh.valid {
					sh.color = "var(--tw-shadow-color)"
				}
			}
			shadow, colored := s, formatBoxShadowValue(ast)
			if s == "none" {
				shadow, colored = "0 0 #0000", "0 0 #0000"
			}
			return []*Obj{NewObj("@defaults box-shadow", emptyObj(), "--tw-shadow", shadow, "--tw-shadow-colored", colored, "box-shadow", def)}
		}}}, MatchOptions{Values: api.ThemeObj("boxShadow"), Types: t("shadow")})
	}
	p["boxShadowColor"] = func(api *PluginAPI) {
		colorUtility(api, "boxShadowColor", false, nil, NamedUtility{"shadow", func(v any, _ any) []*Obj {
			return []*Obj{NewObj("--tw-shadow-color", toColorValue(v), "--tw-shadow", "var(--tw-shadow-colored)")}
		}})
	}
	p["outlineWidth"] = createUtilityPlugin("outlineWidth", one("outline", "outline-width"), cupOpts{types: t("length", "number", "percentage")})
	p["outlineOffset"] = createUtilityPlugin("outlineOffset", one("outline-offset", "outline-offset"), cupOpts{types: t("length", "number", "percentage", "any"), supportsNegativeValues: true})
	p["outlineColor"] = func(api *PluginAPI) {
		colorUtility(api, "outlineColor", false, nil, NamedUtility{"outline", simpleColor("outline-color")})
	}
	p["ringWidth"] = ringWidthPlugin
	p["ringColor"] = func(api *PluginAPI) {
		colorUtility(api, "ringColor", true, nil, NamedUtility{"ring", alphaColor(api, "ringOpacity", "--tw-ring-opacity", "--tw-ring-color")})
	}
	p["ringOpacity"] = func(api *PluginAPI) {
		createUtilityPlugin("ringOpacity", one("ring-opacity", "--tw-ring-opacity"), cupOpts{filterDefault: !api.ctx.cfg.flagEnabled("respectDefaultRingColorOpacity")})(api)
	}
	p["ringOffsetWidth"] = createUtilityPlugin("ringOffsetWidth", one("ring-offset", "--tw-ring-offset-width"), cupOpts{types: t("length")})
	p["ringOffsetColor"] = func(api *PluginAPI) {
		colorUtility(api, "ringOffsetColor", false, nil, NamedUtility{"ring-offset", simpleColor("--tw-ring-offset-color")})
	}
	single := func(name, theme string, fn UtilityFn, negative bool) Plugin {
		return func(api *PluginAPI) {
			api.MatchUtilities([]NamedUtility{{name, fn}}, MatchOptions{Values: api.ThemeObj(theme), SupportsNegativeValues: negative})
		}
	}
	p["blur"] = single("blur", "blur", func(v any, _ any) []*Obj {
		s := jsString(v)
		b := "blur(" + s + ")"
		if jsTrim(s) == "" {
			b = " "
		}
		return []*Obj{NewObj("--tw-blur", b, "@defaults filter", emptyObj(), "filter", cssFilterValue)}
	}, false)
	p["brightness"] = single("brightness", "brightness", filterUtil("--tw-brightness", "brightness"), false)
	p["contrast"] = single("contrast", "contrast", filterUtil("--tw-contrast", "contrast"), false)
	p["dropShadow"] = single("drop-shadow", "dropShadow", func(v any, _ any) []*Obj {
		var ds string
		if a, ok := v.([]any); ok {
			parts := make([]string, len(a))
			for i, x := range a {
				parts[i] = "drop-shadow(" + jsString(x) + ")"
			}
			ds = strings.Join(parts, " ")
		} else {
			ds = "drop-shadow(" + jsString(v) + ")"
		}
		return []*Obj{NewObj("--tw-drop-shadow", ds, "@defaults filter", emptyObj(), "filter", cssFilterValue)}
	}, false)
	p["grayscale"] = single("grayscale", "grayscale", filterUtil("--tw-grayscale", "grayscale"), false)
	p["hueRotate"] = single("hue-rotate", "hueRotate", filterUtil("--tw-hue-rotate", "hue-rotate"), true)
	p["invert"] = single("invert", "invert", filterUtil("--tw-invert", "invert"), false)
	p["saturate"] = single("saturate", "saturate", filterUtil("--tw-saturate", "saturate"), false)
	p["sepia"] = single("sepia", "sepia", filterUtil("--tw-sepia", "sepia"), false)
	p["backdropBlur"] = single("backdrop-blur", "backdropBlur", func(v any, _ any) []*Obj {
		s := jsString(v)
		b := "blur(" + s + ")"
		if jsTrim(s) == "" {
			b = " "
		}
		return []*Obj{NewObj("--tw-backdrop-blur", b, "@defaults backdrop-filter", emptyObj(),
			"-webkit-backdrop-filter", cssBackdropFilterValue, "backdrop-filter", cssBackdropFilterValue)}
	}, false)
	p["backdropBrightness"] = single("backdrop-brightness", "backdropBrightness", backdropUtil("--tw-backdrop-brightness", "brightness"), false)
	p["backdropContrast"] = single("backdrop-contrast", "backdropContrast", backdropUtil("--tw-backdrop-contrast", "contrast"), false)
	p["backdropGrayscale"] = single("backdrop-grayscale", "backdropGrayscale", backdropUtil("--tw-backdrop-grayscale", "grayscale"), false)
	p["backdropHueRotate"] = single("backdrop-hue-rotate", "backdropHueRotate", backdropUtil("--tw-backdrop-hue-rotate", "hue-rotate"), true)
	p["backdropInvert"] = single("backdrop-invert", "backdropInvert", backdropUtil("--tw-backdrop-invert", "invert"), false)
	p["backdropOpacity"] = single("backdrop-opacity", "backdropOpacity", backdropUtil("--tw-backdrop-opacity", "opacity"), false)
	p["backdropSaturate"] = single("backdrop-saturate", "backdropSaturate", backdropUtil("--tw-backdrop-saturate", "saturate"), false)
	p["backdropSepia"] = single("backdrop-sepia", "backdropSepia", backdropUtil("--tw-backdrop-sepia", "sepia"), false)
	p["transitionProperty"] = func(api *PluginAPI) {
		tf := api.Theme("transitionTimingFunction.DEFAULT")
		du := api.Theme("transitionDuration.DEFAULT")
		api.MatchUtilities([]NamedUtility{{"transition", func(v any, _ any) []*Obj {
			o := NewObj("transition-property", v)
			if jsString(v) != "none" {
				o.Set("transition-timing-function", tf)
				o.Set("transition-duration", du)
			}
			return []*Obj{o}
		}}}, MatchOptions{Values: api.ThemeObj("transitionProperty")})
	}
	p["transitionDelay"] = createUtilityPlugin("transitionDelay", one("delay", "transitionDelay"), cupOpts{})
	p["transitionDuration"] = createUtilityPlugin("transitionDuration", one("duration", "transitionDuration"), cupOpts{filterDefault: true})
	p["transitionTimingFunction"] = createUtilityPlugin("transitionTimingFunction", one("ease", "transitionTimingFunction"), cupOpts{filterDefault: true})
	p["willChange"] = createUtilityPlugin("willChange", one("will-change", "will-change"), cupOpts{})
	p["content"] = createUtilityPlugin("content", one("content", "--tw-content", fixed{"content", "var(--tw-content)"}), cupOpts{})
	return p
}

// corePluginsStaticOnly holds static parts of plugins that also match
// utilities (verticalAlign's addUtilities block).
var corePluginsStaticOnly = map[string]Plugin{
	"verticalAlign": func(api *PluginAPI) {
		o := emptyObj()
		for _, v := range []string{"baseline", "top", "middle", "bottom", "text-top", "text-bottom", "sub", "super"} {
			o.Set(".align-"+v, NewObj("vertical-align", v))
		}
		api.AddUtilities(o, nil)
	},
}

func containerPlugin(api *PluginAPI) {
	screens := normalizeScreens(api.Theme("container.screens", api.Theme("screens")))
	var minWidths []any
	for _, s := range screens {
		for _, v := range s.values {
			if v.min != nil {
				minWidths = append(minWidths, v.min)
			}
		}
	}
	type padding struct{ minWidth, value any }
	var paddings []padding
	switch p := api.Theme("container.padding"); p.(type) {
	case nil:
	case *Obj, []any:
		of := func(name string) any { v, _ := lookupPath(p, []string{name}); return v }
		if d := of("DEFAULT"); truthy(d) {
			paddings = append(paddings, padding{0.0, d})
		}
		for _, width := range minWidths {
			for _, s := range screens {
				for _, v := range s.values {
					if v.min == width {
						paddings = append(paddings, padding{width, of(s.name)})
					}
				}
			}
		}
	default:
		paddings = append(paddings, padding{0.0, p})
	}
	// add sets the padding from a width on.
	add := func(o *Obj, minWidth any) {
		for _, p := range paddings {
			if p.minWidth == minWidth {
				o.Set("paddingRight", p.value)
				o.Set("paddingLeft", p.value)
				return
			}
		}
	}
	base := NewObj("width", "100%")
	if truthy(api.Theme("container.center", false)) {
		base.Set("marginRight", "auto")
		base.Set("marginLeft", "auto")
	}
	add(base, 0.0)
	objs := []*Obj{NewObj(".container", base)}
	seen := map[any]bool{}
	for _, width := range jssort.Sort(minWidths, func(a, b any) int {
		x, okX := parseIntJS(jsString(a))
		y, okY := parseIntJS(jsString(b))
		if !okX || !okY {
			return 0
		}
		return cmp.Compare(x, y)
	}) {
		if seen[width] {
			continue
		}
		seen[width] = true
		inner := NewObj("max-width", width)
		add(inner, width)
		objs = append(objs, NewObj("@media (min-width: "+jsString(width)+")", NewObj(".container", inner)))
	}
	api.AddComponents(objs, nil)
}

var leadingIntRe = lazyregexp.New(jsRe(`^\s*[+-]?\d+`))

func parseIntJS(s string) (int, bool) {
	m := leadingIntRe.FindString(s)
	if m == "" {
		return 0, false
	}
	n, err := strconv.Atoi(jsTrim(m))
	return n, err == nil
}

func animationPlugin(api *PluginAPI) {
	prefixName := func(name string) string { return escapeClassName(api.ctx.cfg.Prefix + name) }
	keyframes := map[string]*Obj{}
	if kf := api.ThemeObj("keyframes"); kf != nil {
		for _, k := range kf.names {
			keyframes[k] = NewObj("@keyframes "+prefixName(k), kf.lookup(k))
		}
	}
	api.MatchUtilities([]NamedUtility{{"animate", func(value any, _ any) []*Obj {
		anims := parseAnimationValue(jsString(value))
		var out []*Obj
		for _, a := range anims {
			if kf, ok := keyframes[a.name]; ok && a.hasName {
				out = append(out, kf)
			}
		}
		parts := make([]string, len(anims))
		for i, a := range anims {
			if !a.hasName || keyframes[a.name] == nil {
				parts[i] = a.value
			} else {
				parts[i] = strings.Replace(a.value, a.name, prefixName(a.name), 1)
			}
		}
		out = append(out, NewObj("animation", strings.Join(parts, ", ")))
		return out
	}}}, MatchOptions{Values: api.ThemeObj("animation")})
}

type animation struct {
	value, name string
	hasName     bool
}

var animTimeRe = lazyregexp.New(`^(-?[\d.]+m?s)$`)
var animDigitRe = lazyregexp.New(`^(\d+)$`)

// splitOutsideParens splits on sep when not followed by `[^(]*\)` (JS lookahead).
func splitOutsideParens(input string, sep byte, run bool) []string {
	var parts []string
	start := 0
	for i := 0; i < len(input); i++ {
		if input[i] != sep {
			continue
		}
		j := i
		if run {
			for j+1 < len(input) && input[j+1] == sep {
				j++
			}
		}
		// lookahead (?![^(]*\)): after the match, the next ')' before any '('
		rest := input[j+1:]
		inside := false
		for k := 0; k < len(rest); k++ {
			if rest[k] == '(' {
				break
			}
			if rest[k] == ')' {
				inside = true
				break
			}
		}
		if inside {
			if run {
				// the regex could match a shorter run; JS tries from i with greedy then backtracks
				// to shorter runs, all followed by more spaces then same lookahead; treat as no match
			}
			i = j
			continue
		}
		parts = append(parts, input[start:i])
		start = j + 1
		i = j
	}
	return append(parts, input[start:])
}

func parseAnimationValue(input string) []animation {
	var out []animation
	directions := map[string]bool{"normal": true, "reverse": true, "alternate": true, "alternate-reverse": true}
	playStates := map[string]bool{"running": true, "paused": true}
	fillModes := map[string]bool{"none": true, "forwards": true, "backwards": true, "both": true}
	timings := map[string]bool{"linear": true, "ease": true, "ease-in": true, "ease-out": true, "ease-in-out": true, "step-start": true, "step-end": true}
	for _, anim := range splitOutsideParens(input, ',', false) {
		value := jsTrim(anim)
		res := animation{value: value}
		seen := map[string]bool{}
		for _, part := range splitOutsideParens(value, ' ', true) {
			switch {
			case !seen["D"] && directions[part]:
				seen["D"] = true
			case !seen["P"] && playStates[part]:
				seen["P"] = true
			case !seen["F"] && fillModes[part]:
				seen["F"] = true
			case !seen["I"] && (part == "infinite" || animDigitRe.MatchString(part)):
				seen["I"] = true
			case !seen["T"] && timings[part]:
				seen["T"] = true
			case !seen["T"] && (strings.HasPrefix(part, "cubic-bezier(") || strings.HasPrefix(part, "steps(")):
				seen["T"] = true
			case !seen["DU"] && animTimeRe.MatchString(part):
				seen["DU"] = true
			case !seen["DE"] && animTimeRe.MatchString(part):
				seen["DE"] = true
			case !seen["N"]:
				res.name, res.hasName = part, true
				seen["N"] = true
			}
		}
		out = append(out, res)
	}
	return out
}

func gradientPlugin(api *PluginAPI) {
	api.AddDefaults("gradient-color-stops", NewObj("--tw-gradient-from-position", " ", "--tw-gradient-via-position", " ", "--tw-gradient-to-position", " "))
	transparentTo := func(v any) string {
		return jsString(withAlphaValue(v, float64(0), "rgb(255 255 255 / 0)"))
	}
	opts := MatchOptions{values: api.palette(api.Theme("gradientColorStops"), flattenColorPalette), Types: t("color", "any")}
	posOpts := MatchOptions{Values: api.ThemeObj("gradientColorStopPositions"), Types: t("length", "percentage")}
	api.MatchUtilities([]NamedUtility{{"from", func(v any, _ any) []*Obj {
		return []*Obj{NewObj("@defaults gradient-color-stops", emptyObj(),
			"--tw-gradient-from", jsString(toColorValue(v))+" var(--tw-gradient-from-position)",
			"--tw-gradient-to", transparentTo(v)+" var(--tw-gradient-to-position)",
			"--tw-gradient-stops", "var(--tw-gradient-from), var(--tw-gradient-to)")}
	}}}, opts)
	api.MatchUtilities([]NamedUtility{{"from", func(v any, _ any) []*Obj {
		return []*Obj{NewObj("--tw-gradient-from-position", v)}
	}}}, posOpts)
	api.MatchUtilities([]NamedUtility{{"via", func(v any, _ any) []*Obj {
		return []*Obj{NewObj("@defaults gradient-color-stops", emptyObj(),
			"--tw-gradient-to", transparentTo(v)+"  var(--tw-gradient-to-position)",
			"--tw-gradient-stops", "var(--tw-gradient-from), "+jsString(toColorValue(v))+" var(--tw-gradient-via-position), var(--tw-gradient-to)")}
	}}}, opts)
	api.MatchUtilities([]NamedUtility{{"via", func(v any, _ any) []*Obj {
		return []*Obj{NewObj("--tw-gradient-via-position", v)}
	}}}, posOpts)
	api.MatchUtilities([]NamedUtility{{"to", func(v any, _ any) []*Obj {
		return []*Obj{NewObj("@defaults gradient-color-stops", emptyObj(),
			"--tw-gradient-to", jsString(toColorValue(v))+" var(--tw-gradient-to-position)")}
	}}}, opts)
	api.MatchUtilities([]NamedUtility{{"to", func(v any, _ any) []*Obj {
		return []*Obj{NewObj("--tw-gradient-to-position", v)}
	}}}, posOpts)
}

func ringWidthPlugin(api *PluginAPI) {
	var ringColorDefault any
	if api.ctx.cfg.flagEnabled("respectDefaultRingColorOpacity") {
		ringColorDefault = api.Theme("ringColor.DEFAULT")
	} else {
		var op any = "0.5"
		if v := api.Theme("ringOpacity.DEFAULT"); v != nil {
			op = v
		}
		ringColorDefault = "rgb(147 197 253 / " + jsString(op) + ")"
		if d, _ := api.ThemeObj("ringColor").Get("DEFAULT"); d != nil && d != "" {
			ringColorDefault = withAlphaValue(d, op, ringColorDefault)
		}
	}
	orDefault := func(path, def string) any {
		if v := api.Theme(path); v != nil {
			return v
		}
		return def
	}
	api.AddDefaults("ring-width", NewObj(
		"--tw-ring-inset", " ",
		"--tw-ring-offset-width", orDefault("ringOffsetWidth.DEFAULT", "0px"),
		"--tw-ring-offset-color", orDefault("ringOffsetColor.DEFAULT", "#fff"),
		"--tw-ring-color", ringColorDefault,
		"--tw-ring-offset-shadow", "0 0 #0000",
		"--tw-ring-shadow", "0 0 #0000",
		"--tw-shadow", "0 0 #0000",
		"--tw-shadow-colored", "0 0 #0000",
	))
	api.MatchUtilities([]NamedUtility{{"ring", func(v any, _ any) []*Obj {
		return []*Obj{NewObj("@defaults ring-width", emptyObj(),
			"--tw-ring-offset-shadow", "var(--tw-ring-inset) 0 0 0 var(--tw-ring-offset-width) var(--tw-ring-offset-color)",
			"--tw-ring-shadow", "var(--tw-ring-inset) 0 0 0 calc("+jsString(v)+" + var(--tw-ring-offset-width)) var(--tw-ring-color)",
			"box-shadow", "var(--tw-ring-offset-shadow), var(--tw-ring-shadow), var(--tw-shadow, 0 0 #0000)")}
	}}}, MatchOptions{Values: api.ThemeObj("ringWidth"), Types: t("length")})
	api.AddUtilities(NewObj(".ring-inset", NewObj("@defaults ring-width", emptyObj(), "--tw-ring-inset", "inset")), nil)
}
