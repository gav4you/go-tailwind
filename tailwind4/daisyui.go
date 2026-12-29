package tailwind4

// Port of daisyUI 5.8.3 (MIT, Pouya Saadeghi), the version for Tailwind 4. Its
// styles and themes are in daisyui/, written by
// reference/tailwind4/export-daisyui.mjs.

import (
	"embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
)

// DaisyUIVersion is the version of daisyUI that go4wind has a port of.
const DaisyUIVersion = "5.8.3"

//go:embed daisyui/*.json
var daisyUIFiles embed.FS

// daisyUIData reads a file of daisyui/ and puts the prefix where its marks are.
func daisyUIData(name, prefix string) *tailwind.Obj {
	text, err := daisyUIFiles.ReadFile("daisyui/" + name + ".json")
	if err != nil {
		panic(err)
	}
	quoted, _ := json.Marshal(prefix)
	space := ""
	if prefix != "" {
		space = " "
	}
	marks := strings.NewReplacer("§", string(quoted[1:len(quoted)-1]), "¶", space)
	data, err := tailwind.ParseJSON([]byte(marks.Replace(string(text))))
	if err != nil {
		panic(err)
	}
	return data.(*tailwind.Obj)
}

// daisyUIOption returns an option of daisyUI, or def when it is not there.
func daisyUIOption(options *tailwind.Obj, name string, def any) any {
	if v, _ := options.Get(name); v != nil {
		return v
	}
	return def
}

// daisyUI is `@plugin "daisyui"`.
func daisyUI(options *tailwind.Obj) (*tailwind.PluginDef, error) {
	colors := tailwind.NewObj("base-100", "", "base-200", "", "base-300", "", "base-content", "")
	for _, name := range []string{"primary", "secondary", "accent", "neutral", "info", "success", "warning", "error"} {
		colors.Set(name, "")
		colors.Set(name+"-content", "")
	}
	for name := range colors.All() {
		colors.Set(name, "var(--color-"+name+")")
	}
	return &tailwind.PluginDef{
		Config: tailwind.NewObj("theme", tailwind.NewObj("extend", tailwind.NewObj(
			"colors", colors,
			"borderRadius", tailwind.NewObj(
				"selector", "var(--radius-selector)",
				"field", "var(--radius-field)",
				"box", "var(--radius-box)"),
		))),
		Handler: func(api *tailwind.PluginAPI) {
			prefix := ""
			if v := daisyUIOption(options, "prefix", nil); truthy(v) {
				prefix = jsString(v)
			}
			include, exclude := daisyUIParts(options, "include"), daisyUIParts(options, "exclude")
			has := func(part string) bool {
				return (include == nil || slices.Contains(include, part)) && !slices.Contains(exclude, part)
			}
			addDaisyUIThemes(api, options, prefix, slices.Contains(exclude, "themecontroller"))

			for part, styles := range daisyUIData("base", prefix).All() {
				if has(part) {
					api.AddBase(styles)
				}
			}
			components := daisyUIData("components", prefix)
			if !has("rootscrolllock") && !has("rootscrollgutter") {
				for part, styles := range daisyUIData("components-no-scroll-lock", prefix).All() {
					components.Set(part, styles)
				}
			}
			for part, styles := range components.All() {
				if has(part) {
					api.AddComponents(styles, nil)
				}
			}
			for part, styles := range daisyUIData("utilities", prefix).All() {
				if has(part) {
					api.AddUtilities(styles, nil)
				}
			}

			for name, toggle := range tailwind.NewObj("close", ":not(:checked)", "open", ":checked").All() {
				side := fmt.Sprintf(".%[1]sdrawer-toggle%[2]s ~ .%[1]sdrawer-side", prefix, toggle)
				api.AddVariant(prefix+"is-drawer-"+name, "&:where("+side+", "+side+" *)")
			}
		},
	}, nil
}

// daisyUIParts returns the parts of daisyUI that the option include or exclude
// names, or nil without the option.
func daisyUIParts(options *tailwind.Obj, name string) []string {
	parts := []string{}
	switch v := daisyUIOption(options, name, nil).(type) {
	case string:
		for _, part := range strings.Split(v, ",") {
			parts = append(parts, trim(part))
		}
	case []any:
		for _, part := range v {
			if part, ok := part.(string); ok {
				parts = append(parts, part)
			}
		}
	default:
		if truthy(v) {
			throw("The option `%s` of daisyUI has to be a list of its parts, not %s", name, jsString(v))
		}
		return nil
	}
	return parts
}

// addDaisyUIThemes adds the variables of the themes that the options name.
func addDaisyUIThemes(api *tailwind.PluginAPI, options *tailwind.Obj, prefix string, noController bool) {
	root := jsString(daisyUIOption(options, "root", ":root"))
	all := daisyUIData("themes", "")
	add := func(name string, isDefault bool) {
		theme, ok := all.Get(name)
		if !ok { // one of the project, from the plugin daisyui/theme
			return
		}
		selector := "[data-theme=" + name + "]"
		if !noController {
			selector = fmt.Sprintf("%s:has(input.%stheme-controller[value=%s]:checked),%s", root, prefix, name, selector)
		}
		if isDefault {
			selector = ":where(" + root + ")," + selector
		}
		api.AddBase(tailwind.NewObj(selector, theme))
	}
	addDark := func(name string) {
		theme, _ := all.Get(name)
		api.AddBase(tailwind.NewObj("@media (prefers-color-scheme: dark)", tailwind.NewObj(root+":not([data-theme])", theme)))
	}

	option := daisyUIOption(options, "themes", []any{"light --default", "dark --prefersdark"})
	if option == "all" {
		add("light", true)
		addDark("dark")
		for name := range all.All() {
			add(name, false)
		}
		return
	}
	if !truthy(option) {
		return
	}
	list, ok := option.([]any)
	if !ok {
		list = []any{option}
	}
	type named struct {
		name              string
		isDefault, isDark bool
	}
	var themes []named
	for _, theme := range list {
		text, ok := theme.(string)
		if !ok {
			throw("The option `themes` of daisyUI has %s where the name of a theme has to be", jsString(theme))
		}
		words := strings.Split(text, " ")
		themes = append(themes, named{words[0], slices.Contains(words[1:], "--default"), slices.Contains(words[1:], "--prefersdark")})
	}
	if len(themes) == 1 && strings.Contains(list[0].(string), "--default") {
		t := themes[0]
		add(t.name, t.isDefault)
		if t.isDark && all.Has(t.name) {
			addDark(t.name)
		}
		return
	}
	for _, t := range themes {
		if t.isDefault {
			add(t.name, true)
		}
	}
	for _, t := range themes {
		if t.isDark {
			addDark(t.name)
		}
	}
	for _, t := range themes {
		add(t.name, false)
	}
}

// daisyUITheme is `@plugin "daisyui/theme"`, which makes a theme or changes one
// of daisyUI.
func daisyUITheme(options *tailwind.Obj) (*tailwind.PluginDef, error) {
	return &tailwind.PluginDef{Handler: func(api *tailwind.PluginAPI) {
		name := jsString(daisyUIOption(options, "name", "custom-theme"))
		root := jsString(daisyUIOption(options, "root", ":root"))

		theme := tailwind.NewObj("color-scheme", "normal")
		builtIn, _ := own(daisyUIData("themes", ""), name)
		for key, value := range entries(builtIn) {
			theme.Set(key, value)
		}
		for key, value := range entries(options) {
			switch key {
			case "name", "default", "prefersdark", "root", "themecontroller":
			case "color-scheme":
				if !isNullish(value) {
					theme.Set(key, value)
				}
			default:
				theme.Set(key, value)
			}
		}

		var escaped strings.Builder
		for _, r := range name {
			if r < 0x80 && isIdentByte(byte(r)) {
				escaped.WriteRune(r)
			} else {
				fmt.Fprintf(&escaped, `\%x `, r)
			}
		}
		selector := fmt.Sprintf(`[data-theme="%s"]`, &escaped)
		if c := daisyUIOption(options, "themecontroller", true); c != false && c != "false" {
			selector = fmt.Sprintf(`%s:has(input.theme-controller[value="%s"]:checked),%s`, root, &escaped, selector)
		}
		if truthy(daisyUIOption(options, "default", false)) {
			selector = ":where(" + root + ")," + selector
		}
		if truthy(daisyUIOption(options, "prefersdark", false)) {
			api.AddBase(tailwind.NewObj("@media (prefers-color-scheme: dark)", tailwind.NewObj(root+":not([data-theme])", theme)))
		}
		api.AddBase(tailwind.NewObj(selector, theme))
	}}, nil
}

var (
	daisyUIFileName = lazyregexp.New(`(?:^|[/\\])daisyui(-theme)?\.m?js$`)
	daisyUIFileVer  = lazyregexp.New(`(?m)^var version = "([^"]+)";`)
)

// daisyUIFile loads one of the files daisyui.mjs and daisyui-theme.mjs, which daisyUI
// offers to projects without Node. If it is of the same version as the port, that is the
// one to take. The second file does not say which version it is. path is "" when the
// file is not there, which is so after a checkout: projects download it when they build.
func daisyUIFile(r ModuleRequest, path string) (module Module, ok bool) {
	name := daisyUIFileName.FindStringSubmatch(r.ID)
	if name == nil {
		return Module{}, false
	}
	port, part := ports["daisyui"], "// packages/daisyui/index.js"
	if name[1] != "" {
		port, part = ports["daisyui/theme"], "// packages/daisyui/theme/index.js"
	}
	module = Module{Base: r.Base, PluginWithOptions: port.Plugin}
	if path == "" {
		module.Warnings = []string{fmt.Sprintf("There is no %s. go4wind uses its own port of daisyUI %s instead.", r.ID, DaisyUIVersion)}
		return module, true
	}
	text, err := r.readFile()(path)
	if err != nil || !strings.HasPrefix(string(text), "/** 🌼") || !strings.Contains(string(text), part) {
		return Module{}, false
	}
	other := r.ID
	if version := daisyUIFileVer.FindSubmatch(text); version != nil {
		if string(version[1]) == DaisyUIVersion {
			return module, true
		}
		other = fmt.Sprintf("%s (daisyUI %s)", r.ID, version[1])
	}
	module.PluginWithOptions = r.reader().PluginOr(port, other, path)
	return module, true
}

// DaisyUIThemes returns the names of the themes that daisyUI has itself.
func DaisyUIThemes() (names []string) {
	for name := range daisyUIData("themes", "").All() {
		names = append(names, name)
	}
	return names
}
