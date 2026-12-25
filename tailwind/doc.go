// Package tailwind is a port of Tailwind CSS 3: it makes the stylesheet for a
// config, an input stylesheet and class names.
//
// To build the stylesheet of a project, use package go4wind, which finds the
// config and the files and calls this one. Import this package to write a
// config or a plugin in Go:
//
//	cfg := tailwind.NewObj(
//		"content", []string{"./views/**/*.templ"},
//		"theme", tailwind.NewObj("extend", tailwind.NewObj(
//			"colors", tailwind.NewObj("brand", "#0f766e"),
//		)),
//		"plugins", []any{
//			"@tailwindcss/forms",
//			tailwind.Plugin(func(api *tailwind.PluginAPI) {
//				api.AddVariant("open", "&[open]")
//			}),
//		},
//	)
//	res, err := go4wind.Build(go4wind.Options{Config: cfg, Input: "input.css"})
//
// # Compatibility
//
// Releases of version 1 keep what a config and a plugin in Go are written with:
//
//   - [ResolveConfig], [LoadConfigFile] and [ReadConfigFile], and [Config] with
//     [RawContent] and [SafelistPattern];
//   - the values of a config: [Obj] and [NewObj], [ConfigFunc], [FuncArgs], [JSFunc],
//     [ColorFunc], [ColorOptions] and [RegExp], and the functions [Breakpoints], [Colors],
//     [DefaultConfig], [DefaultTheme] and [Negative] that help to write one;
//   - [Plugin], [PluginDef], [PluginWithOptions], [NewPlugin] and [PluginNames];
//   - [PluginAPI] and the types that its methods take, except JS, Container and
//     [Node].
//
// The rest is for package go4wind and the module go4windjs, and any release can
// change it.
package tailwind
