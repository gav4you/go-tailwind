package go4wind

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// themeOf returns the values of the theme in a folder with these files.
func themeOf(t *testing.T, files map[string]string, o Options) (ThemeResult, error) {
	t.Helper()
	o.Dir = t.TempDir()
	for name, text := range files {
		file := filepath.Join(o.Dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Theme(o)
}

func TestTheme(t *testing.T) {
	const four = `@import "tailwindcss"; @custom-variant dark (&:where(.dark, .dark *));
@theme { --color-brand: oklch(0.43 0.19 279); --width-page: 60rem; --color-ink: var(--ink); }
:root { --ink: black } .dark { --ink: white }`
	three := map[string]string{
		"tailwind.config.js": `module.exports = { theme: { extend: { colors: { brand: "hsl(241 50% 48%)", ink: "var(--ink)" } } } }`,
		"in.css":             "@tailwind base; :root { --ink: black } .dark { --ink: white }",
	}
	for name, tt := range map[string]struct {
		files map[string]string
		o     Options
		want  ThemeResult // without values
	}{
		"4":                      {map[string]string{"css/in.css": four}, Options{}, ThemeResult{Version: 4, Input: "css/in.css"}},
		"3":                      {three, Options{}, ThemeResult{Version: 3, Input: "in.css", Config: "tailwind.config.js"}},
		"Tailwind's own theme":   {nil, Options{Version: 4}, ThemeResult{Version: 4}},
		"Tailwind's own theme 3": {nil, Options{Version: 3}, ThemeResult{Version: 3}},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := themeOf(t, tt.files, tt.o)
			if err != nil {
				t.Fatal(err)
			}
			slashed := func(file string) string {
				if i := strings.LastIndex(filepath.ToSlash(file), "/css/"); i >= 0 {
					return filepath.ToSlash(file)[i+1:]
				}
				return filepath.Base(file)
			}
			if file := slashed(res.Input); res.Version != tt.want.Version || file != tt.want.Input && res.Input != tt.want.Input {
				t.Errorf("version %d of %q", res.Version, res.Input)
			}
			if res.Config != tt.want.Config && slashed(res.Config) != tt.want.Config {
				t.Errorf("config %q", res.Config)
			}
			own := map[string]string{"--color-red-500": map[int]string{3: "#ef4444", 4: "#fb2c36"}[res.Version], "--text-sm": "14px", "--breakpoint-md": map[int]string{3: "768px", 4: "48rem"}[res.Version]}
			if tt.files != nil {
				own["--color-ink"] = "#000000"
				own["--color-brand"] = map[int]string{3: "#3f3db8", 4: "#4135b3"}[res.Version]
				var dark []ThemeValue
				for _, v := range res.Values {
					if v.Theme != "" {
						dark = append(dark, v)
					}
				}
				if want := (ThemeValue{Variable: "--color-ink", Group: "color", Name: "ink", Theme: "dark", Value: "#ffffff", CSS: "white"}); len(dark) != 1 || dark[0] != want {
					t.Errorf("for dark there is %+v", dark)
				}
			}
			for variable, want := range own {
				if got := res.ValueOf(variable); got != want {
					t.Errorf("%s is %q, want %q", variable, got, want)
				}
			}
			if got := res.ValueOf("--nothing"); got != "" {
				t.Errorf("--nothing is %q", got)
			}
		})
	}
}

func TestThemeErrors(t *testing.T) {
	for want, files := range map[string]map[string]string{
		"go4wind: there is no project: no stylesheet in":                             nil,
		"go4wind can't load in.css: in.css:1:24: Can't resolve './nowhere.css'":      {"in.css": `@import "tailwindcss"; @import "./nowhere.css";`},
		`go4wind can't load in.css: tailwind.config.js:1:18: this "{" is not closed`: {"tailwind.config.js": "module.exports = {", "in.css": "@tailwind utilities;"},
		"go4wind: Version must be":                                                   {"in.css": "@tailwind utilities;"},
	} {
		o := Options{}
		if strings.Contains(want, "Version") {
			o.Version = 5
		}
		if _, err := themeOf(t, files, o); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%v: %v, want %q", files, err, want)
		}
	}
}

// TestThemeErrorsBehindLink has a project in a folder that is a link, where the path of the real
// folder ends with that of the link. On a Mac this is so in /tmp and /var, which are in /private.
func TestThemeErrorsBehindLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no path ends with another one, because each starts with a drive")
	}
	link := filepath.Join(t.TempDir(), "app")
	folder := filepath.Join(t.TempDir(), "private", link)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "in.css"), []byte(`@import "tailwindcss"; @import "./nowhere.css";`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(folder, link); err != nil {
		t.Fatal(err)
	}
	const want = "go4wind can't load in.css: in.css:1:24: Can't resolve './nowhere.css'"
	for _, dir := range []string{link, folder} {
		if _, err := Theme(Options{Dir: dir}); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("in %s: %v, want %q", dir, err, want)
		}
	}
}

// TestThemeColorsInBrowser compares the colors that Theme returns with those that Chrome draws. It
// runs only when CHROME names a browser.
func TestThemeColorsInBrowser(t *testing.T) {
	if os.Getenv("CHROME") == "" {
		t.Skip("there is no browser in CHROME")
	}
	r := rand.New(rand.NewPCG(3, 4))
	n := func(from, to float64) string { return fmt.Sprintf("%.3g", from+r.Float64()*(to-from)) }
	pick := func(all ...string) string { return all[r.IntN(len(all))] }
	var color func(depth int) string
	color = func(depth int) string {
		kinds := []func() string{
			func() string { return fmt.Sprintf("oklch(%s %s %s)", n(0, 1), n(0, .4), n(0, 360)) },
			func() string {
				return fmt.Sprintf("oklch(%s%% %s %sdeg / %s)", n(0, 100), n(0, .3), n(0, 360), n(0, 1))
			},
			func() string { return fmt.Sprintf("oklab(%s %s %s)", n(0, 1), n(-.3, .3), n(-.3, .3)) },
			func() string { return fmt.Sprintf("hsl(%s %s%% %s%%)", n(0, 360), n(0, 100), n(0, 100)) },
			func() string { return fmt.Sprintf("hwb(%s %s%% %s%%)", n(0, 360), n(0, 70), n(0, 70)) },
			func() string {
				return fmt.Sprintf("rgb(%d %d %d / %s%%)", r.IntN(256), r.IntN(256), r.IntN(256), n(0, 100))
			},
			func() string { return fmt.Sprintf("#%06x", r.IntN(1<<24)) },
			func() string { return fmt.Sprintf("lab(%s%% %s %s)", n(0, 100), n(-90, 90), n(-90, 90)) },
			func() string { return fmt.Sprintf("lch(%s%% %s %s)", n(0, 100), n(0, 120), n(0, 360)) },
			func() string { return fmt.Sprintf("color(display-p3 %s %s %s)", n(0, 1), n(0, 1), n(0, 1)) },
			func() string {
				return pick("black", "white", "teal", "#777", "#fff8", "oklch(0 0 0)", "oklch(1 0 0)", "hsl(0 0% 50%)", "hsl(200 50% 0%)")
			},
		}
		if depth < 2 {
			from := func(function, channels string) func() string {
				return func() string { return function + "(from " + color(depth+1) + " " + channels + ")" }
			}
			kinds = append(kinds,
				func() string {
					space := pick("oklab", "oklab", "srgb", "oklch", "hsl", "hwb", "lab", "lch", "srgb-linear", "xyz", "xyz-d50", "oklch longer hue", "hsl increasing hue", "lch decreasing hue")
					return fmt.Sprintf("color-mix(in %s, %s %s%%, %s)", space, color(depth+1), n(0, 100), color(depth+1))
				},
				func() string {
					return fmt.Sprintf("color-mix(in oklab, %s %s%%, transparent)", color(depth+1), n(1, 100))
				},
				func() string { return fmt.Sprintf("--alpha(%s / %s%%)", color(depth+1), n(1, 100)) },
				from("oklch", "l c h / 0.4"), from("oklch", "calc(l * 0.8) c h"), from("oklab", "calc(l + 0.1) a b"), from("lch", "l calc(c / 2) calc(h + 180)"),
				from("rgb", "r g calc(b * 0.5)"), from("hsl", "calc(h + 40) s l"), from("hwb", "h w b / 40%"), from("color", "display-p3 r g b"))
		}
		return kinds[r.IntN(len(kinds))]()
	}
	var css strings.Builder
	css.WriteString(`@import "tailwindcss"; @theme {`)
	for i := range 3000 {
		fmt.Fprintf(&css, "--color-x%d: %s;\n", i, color(0))
	}
	res, err := themeOf(t, map[string]string{"in.css": css.String() + "}"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var values []ThemeValue
	var colors []string
	for _, v := range res.Values {
		if v.Group == "color" {
			// The browser gets the color as it is in the finished stylesheet, where --alpha() is no more
			values, colors = append(values, v), append(colors, withoutAlphaFunction(v.CSS))
		}
	}
	off := map[int]int{}
	answers := (question{Look: "colors", Groups: [][]string{colors}}).ask(t)[0]
	for i, drawn := range answers {
		var r, g, b, alpha int
		if _, err := fmt.Sscanf(drawn, "%d,%d,%d,%d", &r, &g, &b, &alpha); err != nil {
			t.Fatalf("Chrome doesn't know %s", colors[i])
		}
		is := values[i].Value + "ff"
		var r2, g2, b2, alpha2 int
		if _, err := fmt.Sscanf(is, "#%02x%02x%02x%02x", &r2, &g2, &b2, &alpha2); err != nil {
			t.Errorf("%s is %s", values[i].CSS, values[i].Value)
			continue
		}
		most := math.Abs(float64(alpha - alpha2))
		for _, pair := range [][2]int{{r, r2}, {g, g2}, {b, b2}} {
			most = max(most, math.Abs(float64(pair[0])-float64(pair[1]*alpha2)/255))
		}
		if off[int(math.Round(most))]++; most > 2.5 {
			t.Logf("%s is %s, and Chrome draws %s", values[i].CSS, values[i].Value, drawn)
		}
	}
	// In Chrome 159 a color that is almost gray has no hue in oklch, so what is made from it gets a
	// little red. That is why a few are left.
	if near := off[0] + off[1] + off[2]; len(answers) < 3200 || len(answers)-near > 10 {
		t.Errorf("of %d colors only %d are those that Chrome draws: %v", len(answers), near, off)
	}
	t.Logf("%d colors, by how much they are off: %v", len(answers), off)
}

// withoutAlphaFunction has oklch(from … l c h / 20%) for --alpha(… / 20%), which is the same for
// colors without variables.
func withoutAlphaFunction(css string) string {
	for {
		start := strings.LastIndex(css, "--alpha(")
		if start < 0 {
			return css
		}
		depth, end := 1, start+len("--alpha(")
		for ; depth > 0; end++ {
			switch css[end] {
			case '(':
				depth++
			case ')':
				depth--
			}
		}
		inner := css[start+len("--alpha(") : end-1]
		slash := strings.LastIndex(inner, "/")
		css = css[:start] + "color-mix(in oklab, " + inner[:slash] + inner[slash+1:] + ", transparent)" + css[end:]
	}
}
