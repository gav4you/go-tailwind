package tailwind_test

import (
	"fmt"

	"github.com/gav4you/go-tailwind/tailwind"
)

// A config can be written in Go. It has the keys and values of
// tailwind.config.js, with Go functions where that has functions.
func ExampleResolveConfig() {
	obj := tailwind.NewObj
	cfg, err := tailwind.ResolveConfig(obj(
		"darkMode", "class",
		"theme", obj("extend", obj(
			"colors", obj("brand", "#0f766e"),
			"spacing", tailwind.ConfigFunc(func(a *tailwind.FuncArgs) any {
				return obj("gutter", a.Theme("borderRadius.lg", nil))
			}),
		)),
		"plugins", []any{
			"@tailwindcss/forms",
			[]any{"@tailwindcss/typography", obj("className", "text")},
			tailwind.Plugin(func(api *tailwind.PluginAPI) {
				api.AddVariant("open", "&[open]")
			}),
		},
	))
	if err != nil {
		panic(err)
	}
	css, err := tailwind.Build(cfg, "@tailwind utilities;", []string{"open:p-gutter", "dark:text-brand"})
	if err != nil {
		panic(err)
	}
	fmt.Println(css)
	// Output:
	// .open\:p-gutter[open] {
	//   padding: 0.5rem
	// }
	//
	// .dark\:text-brand:is(.dark *) {
	//   --tw-text-opacity: 1;
	//   color: rgb(15 118 110 / var(--tw-text-opacity, 1))
	// }
}
