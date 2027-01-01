package tailwind

// Tailwind's own modules, as a config or a plugin written in JavaScript
// imports them.

import "strings"

// JSModule returns what require(name) gives for a module of Tailwind: its
// colours, its default theme and config, and the helpers in lib/util that
// plugins use. It has mini-svg-data-uri and the themes of daisyUI too. Values
// are as for [JSFunc]. A module with a default export is an object with the key
// "default".
// tailwindcss/plugin and tailwindcss/resolveConfig are not here: they take
// functions and configs, which are the business of the JavaScript engine.
func JSModule(name string) (exports any, ok bool) {
	if name == "mini-svg-data-uri" {
		return NewObj(
			"default", JSFunc(func(args ...any) any { return svgToDataURI((jsArgs{name, args}).str(0)) }),
			"toSrcset", JSFunc(func(args ...any) any {
				return strings.ReplaceAll(svgToDataURI((jsArgs{"toSrcset", args}).str(0)), " ", "%20")
			}),
		), true
	}
	name = strings.TrimSuffix(name, ".js")
	if name == daisyuiThemesFile {
		return daisyuiData("themes", ""), true
	}
	name, ok = strings.CutPrefix(name, "tailwindcss/")
	if !ok {
		return nil, false
	}
	switch name {
	case "colors":
		return Colors(), true
	case "defaultTheme":
		return DefaultTheme(), true
	case "defaultConfig":
		return DefaultConfig(), true
	case "package.json":
		return NewObj("name", "tailwindcss", "version", "3.4.19"), true
	case "lib/public/colors":
		return NewObj("default", Colors()), true
	}
	exported, ok := jsHelpers[name]
	if !ok {
		return nil, false
	}
	o := NewObj()
	for _, f := range exported {
		o.Set(f.name, JSFunc(func(args ...any) any { return f.call(jsArgs{f.name, args}) }))
	}
	return o, true
}

// daisyuiThemesFile is the file from which many configs take a theme of daisyUI to change it.
const daisyuiThemesFile = "daisyui/src/theming/themes"

// jsHelpers are the functions that modules of Tailwind export.
var jsHelpers = map[string][]jsHelper{
	"lib/featureFlags":             {{"flagEnabled", jsFlagEnabled}},
	"lib/lib/defaultExtractor":     {{"defaultExtractor", jsExtractor}},
	"lib/util/color":               {{"parseColor", jsParseColor}, {"formatColor", jsFormatColor}},
	"lib/util/createUtilityPlugin": {{"default", jsUtilityPlugin}},
	"lib/util/escapeClassName":     {{"default", func(a jsArgs) any { return escapeClassName(a.str(0)) }}},
	"lib/util/flattenColorPalette": {{"default", func(a jsArgs) any { return flattenColorPalette(a.at(0)) }}},
	"lib/util/nameClass": {
		{"default", func(a jsArgs) any { return nameClass(a.str(0), a.str(1)) }},
		{"asClass", func(a jsArgs) any { return asClass(a.str(0)) }},
		{"formatClass", func(a jsArgs) any { return formatClass(a.str(0), a.str(1)) }},
	},
	"lib/util/parseBoxShadowValue": {{"parseBoxShadowValue", jsParseShadow}, {"formatBoxShadowValue", jsFormatShadow}},
	"lib/util/prefixSelector":      {{"default", func(a jsArgs) any { return prefixSelector(a.str(0), a.str(1), truthy(a.at(2))) }}},
	"lib/util/splitAtTopLevelOnly": {{"splitAtTopLevelOnly", func(a jsArgs) any { return anyList(splitAtTopLevelOnly(a.str(0), a.str(1))) }}},
	"lib/util/toColorValue":        {{"default", jsToColorValue}},
	"lib/util/toPath":              {{"toPath", jsToPath}},
	"lib/util/transformThemeValue": {{"default", func(a jsArgs) any { return JSFunc(jsThemeValue(a.str(0))) }}},
	"lib/util/withAlphaVariable":   {{"default", jsWithAlphaVariable}, {"withAlphaValue", jsWithAlphaValue}},
}

type jsHelper struct {
	name string
	call func(a jsArgs) any
}

// JSHelpers returns the names of the modules with Tailwind's own helpers that [JSModule] has,
// each with what it exports.
func JSHelpers() map[string][]string {
	names := map[string][]string{}
	for module, helpers := range jsHelpers {
		for _, h := range helpers {
			names["tailwindcss/"+module] = append(names["tailwindcss/"+module], h.name)
		}
	}
	return names
}

func anyList(list []string) []any {
	out := make([]any, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}

func jsToPath(a jsArgs) any {
	if list, ok := a.at(0).([]any); ok {
		return list
	}
	path := a.str(0)
	if strings.Count(path, "[") != strings.Count(path, "]") {
		fail("Path is invalid. Has unbalanced brackets: %s", path)
	}
	return anyList(toPath(path))
}

// jsThemeValue is transformThemeValue(section), a function for a value of a plugin.
func jsThemeValue(section string) func(args ...any) any {
	return func(args ...any) any {
		a := jsArgs{"transformThemeValue", args}
		v := a.at(0)
		if f, ok := v.(JSFunc); ok {
			options := a.at(1)
			if _, ok := options.(*Obj); !ok || transformsTheme(section) {
				options = NewObj()
			}
			v = f(options)
		}
		return postcssVersion(0).transformThemeValue(section, v, ColorOptions{}) // as the newest one
	}
}

// jsUtilityPlugin is createUtilityPlugin(section, variations, options), which makes a plugin.
func jsUtilityPlugin(a jsArgs) any {
	section := a.str(0)
	variations, ok := a.at(1).([]any)
	if !ok {
		variations = []any{[]any{section, []any{section}}}
	}
	transform := jsThemeValue(section)
	return JSFunc(func(args ...any) any {
		api := (jsArgs{"plugin", args}).options(0)
		matchUtilities, _ := api.lookup("matchUtilities").(JSFunc)
		theme, _ := api.lookup("theme").(JSFunc)
		if matchUtilities == nil || theme == nil {
			fail("the plugin for %q needs Tailwind's functions", section)
		}
		for _, v := range variations {
			group, _ := v.([]any)
			if len(group) > 0 {
				if _, isGroup := group[0].([]any); !isGroup {
					group = []any{group}
				}
			}
			utilities, options := NewObj(), NewObj()
			for _, v := range group {
				v, _ := v.([]any)
				pair := jsArgs{"createUtilityPlugin", v}
				properties, _ := pair.at(1).([]any)
				utilities.Set(pair.str(0), JSFunc(func(args ...any) any {
					value, out := (jsArgs{pair.str(0), args}).at(0), NewObj()
					for _, p := range properties {
						if fixed, ok := p.([]any); ok {
							of := jsArgs{pair.str(0), fixed}
							out.Set(of.str(0), of.at(1))
							continue
						}
						out.Set(jsString(p), transform(value))
					}
					return out
				}))
			}
			for name, v := range a.options(2).All() {
				if name != "filterDefault" {
					options.Set(name, v)
				}
			}
			values := theme(section)
			if o, ok := values.(*Obj); ok && a.options(2).flag("filterDefault", false) {
				named := NewObj()
				for name, v := range o.All() {
					if name != "DEFAULT" {
						named.Set(name, v)
					}
				}
				values = named
			}
			options.Set("values", values)
			matchUtilities(utilities, options)
		}
		return nil
	})
}

func jsFlagEnabled(a jsArgs) any {
	config := a.options(0)
	c := new(Config)
	c.future, c.allFuture = flags(config.lookup("future"))
	c.experimental, c.allExperimental = flags(config.lookup("experimental"))
	return c.flagEnabled(a.str(1))
}

func jsParseShadow(a jsArgs) any {
	shadows := []any{}
	for _, s := range parseBoxShadowValue(a.str(0)) {
		o := NewObj("raw", s.raw)
		for _, part := range []struct{ name, value string }{
			{"keyword", s.keyword}, {"x", s.x}, {"y", s.y}, {"blur", s.blur}, {"spread", s.spread}, {"color", s.color},
		} {
			if part.value != "" || part.name == "color" && s.raw == "" {
				o.Set(part.name, part.value)
			}
		}
		if s.unknown != nil {
			o.Set("unknown", anyList(s.unknown))
		}
		o.Set("valid", s.valid)
		shadows = append(shadows, o)
	}
	return shadows
}

func jsFormatShadow(a jsArgs) any {
	list, _ := a.at(0).([]any)
	shadows := make([]*boxShadow, len(list))
	for i, v := range list {
		o, _ := v.(*Obj)
		text := func(name string) string {
			if v := o.lookup(name); truthy(v) {
				return jsString(v)
			}
			return ""
		}
		shadows[i] = &boxShadow{raw: text("raw"), keyword: text("keyword"), x: text("x"), y: text("y"),
			blur: text("blur"), spread: text("spread"), color: text("color"), valid: truthy(o.lookup("valid"))}
	}
	return formatBoxShadowValue(shadows)
}

func jsToColorValue(a jsArgs) any {
	v := a.at(0)
	if f, ok := v.(JSFunc); ok {
		return f(NewObj())
	}
	if c, ok := callColor(v, ColorOptions{}); ok {
		return c
	}
	return v
}

// jsColor makes a colour from JavaScript one for the functions of the engine.
func jsColor(v any) any {
	c, _ := colorFuncs(fromJS(v), nil)
	return c
}

func jsWithAlphaValue(a jsArgs) any {
	v := withAlphaValue(jsColor(a.at(0)), fromJS(a.at(1)), nil)
	if v == nil {
		return a.at(2)
	}
	return v
}

func jsWithAlphaVariable(a jsArgs) any {
	o := a.options(0)
	properties, ok := o.lookup("property").([]any)
	if !ok {
		properties = []any{o.lookup("property")}
	}
	names := make([]string, len(properties))
	for i, p := range properties {
		names[i] = jsString(p)
	}
	return withAlphaVariable(jsColor(o.lookup("color")), names, jsString(o.lookup("variable")))
}

func jsParseColor(a jsArgs) any {
	s, ok := a.at(0).(string)
	if !ok {
		return Null{}
	}
	c := parseColor(s, a.options(1).flag("loose", false))
	if c == nil {
		return Null{}
	}
	color := make([]any, len(c.color))
	for i, x := range c.color {
		color[i] = x
	}
	o := NewObj("mode", c.mode, "color", color)
	if c.hasAlpha {
		o.Set("alpha", c.alpha)
	}
	return o
}

func jsFormatColor(a jsArgs) any {
	o := a.options(0)
	c := &parsedColor{mode: jsString(o.lookup("mode"))}
	color, _ := o.lookup("color").([]any)
	for _, x := range color {
		c.color = append(c.color, jsString(x))
	}
	if alpha := o.lookup("alpha"); alpha != nil {
		c.alpha, c.hasAlpha = jsString(alpha), true
	}
	return formatColor(c)
}

// jsExtractor is defaultExtractor(context), a function that finds the class
// names in text.
func jsExtractor(a jsArgs) any {
	cfg, _ := a.options(0).lookup("tailwindConfig").(*Obj)
	c := &Config{Separator: ":"}
	if s, ok := cfg.lookup("separator").(string); ok {
		c.Separator = s
	}
	c.Prefix, _ = cfg.lookup("prefix").(string)
	e := NewExtractor(c)
	return JSFunc(func(args ...any) any {
		found := []any{}
		for _, s := range e.ExtractLine((jsArgs{"defaultExtractor", args}).str(0)) {
			found = append(found, s)
		}
		return found
	})
}
