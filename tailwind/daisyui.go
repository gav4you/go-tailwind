package tailwind

// Port of daisyUI 4.12.24 (MIT, Pouya Saadeghi), the version for Tailwind 3.
// Its styles and themes are in daisyui/, exported by
// reference/export-daisyui.cjs.

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/culori"
	"github.com/gav4you/go4wind/internal/jsmath"
)

//go:embed daisyui/*.json
var daisyuiFiles embed.FS

// daisyuiData reads a file of daisyui/. Where it has a mark for the option
// prefix, the prefix goes in: § in class names, ¶ in attribute selectors.
func daisyuiData(name, prefix string) *Obj {
	data, err := daisyuiFiles.ReadFile("daisyui/" + name + ".json")
	if err != nil {
		panic(err)
	}
	quoted := func(s string) string {
		q, _ := json.Marshal(s)
		return string(q[1 : len(q)-1])
	}
	v, err := ParseJSON([]byte(strings.NewReplacer("§", quoted(daisyuiEscape(prefix)), "¶", quoted(prefix)).Replace(string(data))))
	if err != nil {
		panic(err)
	}
	return v.(*Obj)
}

// daisyuiEscape writes the prefix as the start of a class name in a selector,
// like css-selector-tokenizer, which daisyUI uses for that.
func daisyuiEscape(prefix string) string {
	rest, dashes := strings.CutPrefix(prefix, "--")
	var b strings.Builder
	if dashes {
		b.WriteString(`\--`)
	}
	for i, r := range rest {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || r == '-' || r >= 0xa0
		if digit := r >= '0' && r <= '9'; !letter && (!digit || i == 0 && !dashes) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// daisyuiColors are the colours of a theme and the variables they are in.
var daisyuiColors = []struct{ name, variable string }{
	{"primary", "p"}, {"primary-content", "pc"},
	{"secondary", "s"}, {"secondary-content", "sc"},
	{"accent", "a"}, {"accent-content", "ac"},
	{"neutral", "n"}, {"neutral-content", "nc"},
	{"base-100", "b1"}, {"base-200", "b2"}, {"base-300", "b3"}, {"base-content", "bc"},
	{"info", "in"}, {"info-content", "inc"},
	{"success", "su"}, {"success-content", "suc"},
	{"warning", "wa"}, {"warning-content", "wac"},
	{"error", "er"}, {"error-content", "erc"},
}

func daisyuiPlugin(options *Obj) (*PluginDef, error) {
	if options.Len() > 0 {
		return nil, errors.New("it takes no options here; they go in the config, under the key daisyui")
	}
	colors := NewObj("transparent", "transparent", "current", "currentColor")
	for _, c := range daisyuiColors {
		colors.Set(c.name, "var(--fallback-"+c.variable+",oklch(var(--"+c.variable+")/<alpha-value>))")
	}
	// The shades of Tailwind's own neutral, which the one above would hide.
	for shade, color := range Colors().lookup("neutral").(*Obj).All() {
		colors.Set("neutral-"+shade, color)
	}
	return &PluginDef{Handler: daisyui, Config: NewObj("theme", NewObj("extend", NewObj(
		"colors", colors,
		"borderRadius", NewObj(
			"badge", "var(--rounded-badge, 1.9rem)",
			"btn", "var(--rounded-btn, 0.5rem)",
			"box", "var(--rounded-box, 1rem)"),
	))), warnings: daisyuiWarnings}, nil
}

func daisyui(api *PluginAPI) {
	option := func(name string) any { return api.ConfigValue("daisyui."+name, nil) }
	prefix, _ := option("prefix").(string)
	if option("base") != false {
		api.AddBase(daisyuiData("base", ""))
	}
	if option("styled") != false {
		api.AddComponents(daisyuiData("styled", prefix), nil)
	} else {
		api.AddComponents(daisyuiData("unstyled", prefix), nil)
	}
	api.AddBase(daisyuiThemes(option))
	if option("utils") != false {
		api.AddComponents(daisyuiData("utilities", ""), nil)
		api.AddComponents(daisyuiData("utilities-unstyled", prefix), nil)
		api.AddComponents(daisyuiData("utilities-styled", prefix), nil)
	}
}

// daisyuiWarnings names the themes that daisyUI leaves out. It says so itself
// for a colour that it can't read.
func daisyuiWarnings(config *Obj) (out []string) {
	options, _ := config.lookup("daisyui").(*Obj)
	all, names, unknown := daisyuiThemeNames(options.lookup("themes"))
	for _, name := range unknown {
		out = append(out, fmt.Sprintf("daisyUI has no theme %q, so it is left out.", name))
	}
	for _, name := range names {
		theme, _ := all.lookup(name).(*Obj)
		for _, c := range daisyuiColors {
			if v, ok := theme.Get(c.name); ok {
				s, _ := v.(string)
				if _, ok := culori.Parse3(s); !ok {
					out = append(out, fmt.Sprintf("The daisyUI theme %q is left out: its color %s is %q, which daisyUI can't read.", name, c.name, jsString(v)))
					break
				}
			}
		}
	}
	return out
}

// daisyuiThemeNames returns the themes that the option themes asks for, and
// all that there are then. unknown are names of none.
func daisyuiThemeNames(option any) (all *Obj, names, unknown []string) {
	all = daisyuiData("themes", "")
	names = []string{"light", "dark"}
	switch list := option.(type) {
	case bool:
		if list {
			names = []string{"light", "dark", "cupcake", "bumblebee", "emerald", "corporate", "synthwave", "retro", "cyberpunk",
				"valentine", "halloween", "garden", "forest", "aqua", "lofi", "pastel", "fantasy", "wireframe", "black", "luxury",
				"dracula", "cmyk", "autumn", "business", "acid", "lemonade", "night", "coffee", "winter", "dim", "nord", "sunset"}
		}
	case []any:
		for _, item := range list {
			if custom, ok := item.(*Obj); ok {
				for name, theme := range custom.All() {
					all.Set(name, theme)
				}
			}
		}
		names = nil
		for _, item := range list {
			if custom, ok := item.(*Obj); ok {
				names = append(names, custom.names...)
			} else if name := jsString(item); all.Has(name) {
				names = append(names, name)
			} else {
				unknown = append(unknown, name)
			}
		}
	}
	return all, names, unknown
}

// daisyuiThemes is the CSS of the themes that the config asks for
// (injectThemes).
func daisyuiThemes(option func(name string) any) *Obj {
	all, names, _ := daisyuiThemeNames(option("themes"))
	root := ":root"
	if v := option("themeRoot"); v != nil {
		root = jsString(v)
	}
	css := map[string]any{}
	theme := func(name string) any {
		v, ok := css[name]
		if !ok {
			v = daisyuiTheme(all.lookup(name))
			css[name] = v
		}
		return v
	}
	out := NewObj()
	named := func(name string) {
		out.Set("[data-theme="+name+"]", theme(name))
		out.Set(root+":has(input.theme-controller[value="+name+"]:checked)", theme(name))
	}
	for i, name := range names {
		switch i {
		case 0:
			out.Set(root, theme(name))
		case 1:
			dark := option("darkTheme")
			if dark != false {
				if !truthy(dark) {
					dark = "dark"
				}
				if dark := jsString(dark); names[0] != dark && slices.Contains(names, dark) {
					out.Set("@media (prefers-color-scheme: dark)", NewObj(root, theme(dark)))
				}
			}
			named(names[0])
			named(name)
		default:
			named(name)
		}
	}
	return out
}

// daisyuiTheme makes the variables of a theme from its colours and other
// settings (convertColorFormat). It gives false for a theme with a colour that
// it can't read, which leaves the theme out.
func daisyuiTheme(theme any) any {
	in, ok := theme.(*Obj)
	if !ok {
		return theme
	}
	derived := daisyuiDerived(in)
	out := NewObj()
	for name, v := range in.All() {
		i := slices.IndexFunc(daisyuiColors, func(c struct{ name, variable string }) bool { return c.name == name })
		if i < 0 {
			out.Set(name, v)
		} else {
			s, _ := v.(string)
			color, ok := culori.Parse3(s)
			if !ok {
				return false
			}
			out.Set("--"+daisyuiColors[i].variable, oklchString(color.OKLCH()))
		}
		// daisyUI does this for each setting, so a variable that the theme sets
		// itself only wins from a derived one if it is the last.
		for name, v := range derived.All() {
			out.Set(name, v)
		}
		if i < 0 {
			out.Set(name, v)
		}
	}
	return out
}

// daisyuiDerived is what daisyUI adds to a theme that doesn't have it.
func daisyuiDerived(theme *Obj) *Obj {
	out := NewObj()
	// add sets a variable unless the theme has the colour for it. false stands
	// for no value: the colour that it comes from is missing.
	add := func(name, variable string, value func() any) {
		if !theme.Has(name) {
			out.Set("--"+variable, value())
		}
	}
	fixed := func(s string) func() any { return func() any { return s } }
	darker := func(from string, amount float64) func() any {
		return func() any {
			if c, ok := daisyuiColor(theme, from); ok {
				return oklchString(c.OKLCH().Toward(daisyuiBlack.OKLCH(), amount))
			}
			return false
		}
	}
	content := func(from string) func() any {
		return func() any {
			c, ok := daisyuiColor(theme, from)
			if !ok {
				return false
			}
			end, l := daisyuiBlack, c.Luminance()
			if culori.Contrast(l, daisyuiBlack.Luminance()) < culori.Contrast(l, daisyuiWhite.Luminance()) {
				end = daisyuiWhite
			}
			return oklchString(c.OKLCH().Toward(end.OKLCH(), 0.8))
		}
	}
	add("base-100", "b1", fixed("100% 0 0"))
	add("base-200", "b2", darker("base-100", 0.07))
	if theme.Has("base-200") {
		add("base-300", "b3", darker("base-200", 0.07))
	} else {
		add("base-300", "b3", darker("base-100", 0.14))
	}
	add("info", "in", fixed("72.06% 0.191 231.6"))
	add("success", "su", fixed("64.8% 0.150 160"))
	add("warning", "wa", fixed("84.71% 0.199 83.87"))
	add("error", "er", fixed("71.76% 0.221 22.18"))
	add("base-content", "bc", content("base-100"))
	add("primary-content", "pc", content("primary"))
	add("secondary-content", "sc", content("secondary"))
	add("accent-content", "ac", content("accent"))
	add("neutral-content", "nc", content("neutral"))
	for _, c := range daisyuiColors {
		switch c.name {
		case "info", "success", "warning", "error":
			if theme.Has(c.name) {
				add(c.name+"-content", c.variable+"c", content(c.name))
			} else {
				add(c.name+"-content", c.variable+"c", fixed("0% 0 0"))
			}
		}
	}
	for _, v := range [][2]string{
		{"--rounded-box", "1rem"}, {"--rounded-btn", "0.5rem"}, {"--rounded-badge", "1.9rem"},
		{"--animation-btn", "0.25s"}, {"--animation-input", ".2s"}, {"--btn-focus-scale", "0.95"},
		{"--border-btn", "1px"}, {"--tab-border", "1px"}, {"--tab-radius", "0.5rem"},
	} {
		if !theme.Has(v[0]) {
			out.Set(v[0], v[1])
		}
	}
	return out
}

var (
	daisyuiBlack = culori.Color{Space: "rgb"}
	daisyuiWhite = culori.Color{Space: "rgb", Ch: culori.Channels{1, 1, 1}}
)

func daisyuiColor(theme *Obj, name string) (culori.Color, bool) {
	s, _ := theme.lookup(name).(string)
	return culori.Parse3(s)
}

// oklchString is how daisyUI writes a colour in a theme, such as
// "49.12% 0.3096 275.75".
func oklchString(c culori.Channels) string {
	return jsmath.Format(toFixed6(toFixed6(c[0])*100)) + "% " + jsmath.Format(toFixed6(c[1])) + " " + jsmath.Format(toFixed6(c[2]))
}

// toFixed6 is Number(x.toFixed(6)) in JavaScript, and 0 for NaN.
func toFixed6(x float64) float64 {
	if x != x {
		return 0
	}
	return jsmath.Fixed(x, 6)
}
