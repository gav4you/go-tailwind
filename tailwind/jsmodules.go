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
	"lib/lib/defaultExtractor":     {{"defaultExtractor", jsExtractor}},
	"lib/util/color":               {{"parseColor", jsParseColor}, {"formatColor", jsFormatColor}},
	"lib/util/escapeClassName":     {{"default", func(a jsArgs) any { return escapeClassName(a.str(0)) }}},
	"lib/util/flattenColorPalette": {{"default", func(a jsArgs) any { return flattenColorPalette(a.at(0)) }}},
	"lib/util/toColorValue":        {{"default", jsToColorValue}},
	"lib/util/withAlphaVariable":   {{"default", jsWithAlphaVariable}, {"withAlphaValue", jsWithAlphaValue}},
}

type jsHelper struct {
	name string
	call func(a jsArgs) any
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
