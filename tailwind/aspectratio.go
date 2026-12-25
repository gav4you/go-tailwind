package tailwind

import "strconv"

// aspectRatioPlugin is a port of @tailwindcss/aspect-ratio 0.4.2 (MIT,
// Tailwind Labs, Inc.). Its aspect-w-16 and aspect-h-9 are for browsers without
// the property aspect-ratio.
func aspectRatioPlugin(options *Obj) (*PluginDef, error) {
	d, err := handlerOnly(aspectRatio)(options)
	if err != nil {
		return nil, err
	}
	sizes := NewObj()
	for i := 1; i <= 16; i++ {
		sizes.Set(strconv.Itoa(i), strconv.Itoa(i))
	}
	d.Config = NewObj("theme", NewObj("aspectRatio", sizes), "variants", NewObj("aspectRatio", []any{"responsive"}))
	return d, nil
}

func aspectRatio(api *PluginAPI) {
	box := func(position, size, inset string) *Obj {
		return NewObj("position", position, "height", size, "width", size,
			"top", inset, "right", inset, "bottom", inset, "left", inset)
	}
	api.MatchComponents([]NamedUtility{
		{Name: "aspect-w", Fn: func(value, _ any) []*Obj {
			return []*Obj{
				NewObj(
					"position", "relative",
					"paddingBottom", "calc(var(--tw-aspect-h) / var(--tw-aspect-w) * 100%)",
					"--tw-aspect-w", value,
				),
				NewObj("> *", box("absolute", "100%", "0")),
			}
		}},
		{Name: "aspect-h", Fn: func(value, _ any) []*Obj {
			return []*Obj{NewObj("--tw-aspect-h", value)}
		}},
	}, MatchOptions{Values: api.ThemeObj("aspectRatio")})
	api.AddComponents(NewObj(
		".aspect-none", NewObj("position", "static", "paddingBottom", "0"),
		".aspect-none > *", box("static", "auto", "auto"),
	), nil)
}
