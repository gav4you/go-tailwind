package lightningcss

import (
	"testing"

	"github.com/gav4you/go4wind/internal/culori"
)

// TestPlainColor has colors as Chrome 159 draws them, also where Lightning CSS works them out in
// another way. TestThemeColorsInBrowser in the package go4wind compares random ones.
func TestPlainColor(t *testing.T) {
	for value, want := range map[string]string{
		"#3f3cbb":                                "#3f3cbb",
		"white":                                  "#ffffff",
		"oklch(0.43 0.19 279)":                   "#4135b3",
		"oklch(1.4 0.1 20)":                      "#ffe5e3",
		"rgb(63 60 187 / 50%)":                   "#3f3cbb80",
		"color(display-p3 1 0 0)":                "#ff0000",
		"currentcolor":                           "",
		"light-dark(white, black)":               "",
		"var(--color-brand)":                     "",
		"1rem":                                   "",
		"#3f3cbb, #3f3cbb":                       "",
		"color-mix(in oklab, red)":               "",
		"color-mix(in oklab, currentcolor, red)": "",

		// Lightning CSS writes #352dac for this one
		"color-mix(in oklab, #3f3cbb 90%, black)":              "#3533a2",
		"color-mix(in lab, blue 60%, black)":                   "#231091",
		"color-mix(in oklch, #3f3cbb, black)":                  "#121146",
		"color-mix(in oklch, #3f3cbb, white)":                  "#95a0e2",
		"color-mix(in hsl, #3f3cbb, white)":                    "#adacce",
		"color-mix(in hsl, #3f3cbb 20%, #777)":                 "#6c6c84",
		"color-mix(in hwb, #3f3cbb 20%, #777)":                 "#6c6b85",
		"color-mix(in lch, #3f3cbb 20%, #777)":                 "#716b85",
		"color-mix(in srgb, #3f3cbb 20%, #fff8)":               "#c2c1e9a0",
		"color-mix(in oklab, #3f3cbb 20%, transparent)":        "#3f3cbb33",
		"color-mix(in oklab, #3f3cbb 20%, red 30%)":            "#b3497080",
		"color-mix(in oklch longer hue, #3f3cbb 20%, #3f3cbb)": "#006c85",
		"color-mix(in oklch longer hue, #3f3cbb 20%, red)":     "#c75d00",
		"color-mix(in srgb, oklch(0.9 0.3 150) 50%, black)":    "#008830",
		"color-mix(in hsl, oklch(0.9 0.3 150) 50%, red)":       "#baff00",
		"color-mix(in hsl, oklch(0.5 0.1 none) 50%, blue)":     "#2828c4",

		"oklch(from #3f3cbb l c h)":                          "#3f3cbb",
		"oklch(from #3f3cbb80 l c h)":                        "#3f3cbb80",
		"oklch(from #3f3cbb80 l c h / calc(alpha / 2))":      "#3f3cbb40",
		"oklch(from #3f3cbb calc(l * 3) c h)":                "#ddf1ff",
		"hsl(from #3f3cbb calc(h + 40) s l)":                 "#943cbb",
		"hsl(from oklch(0.9 0.3 150) h s l)":                 "#00ff60",
		"hsl(from oklch(0.919 0.382 39.6) calc(h + 40) s l)": "#ffff00",
		"hwb(from oklab(0.893 -0.103 -0.177) h w b / 40%)":   "#00eaff66",
		"rgb(from red calc(r + 40) 300 b)":                   "#ffff00",
		"rgb(from oklch(0.9 0.3 150) r g b)":                 "#00ff60",
		"lab(from #3f3cbb l a calc(b * -1))":                 "#843300",
		"color(from #3f3cbb80 display-p3 r g b)":             "#3f3cbb80",
	} {
		plain, ok := PlainColor(value)
		is := ""
		if c, read := culori.Parse(plain); read {
			is = c.Hex()
		}
		if ok != (is != "") || is != want {
			t.Errorf("%q: %q, // %s, want %s", value, is, plain, want)
		}
	}
}
