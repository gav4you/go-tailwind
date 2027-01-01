package cli

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/go4windcolor"
)

func TestShades(t *testing.T) {
	const (
		about = `/* Text can be read on a shade that is 500 away, such as brand-600 on brand-100. For large text and
   icons 400 are enough. White counts as 0, and black as 1000.
`
		blue = `  --color-brand: #3f3cbb; /* counts as 746 */
  --color-brand-50: #f7f9ff;
  --color-brand-100: #edf1fd;
  --color-brand-200: #d9e1fc;
  --color-brand-300: #bac8fa;
  --color-brand-400: #7d8bf3;
  --color-brand-500: #5f66eb;
  --color-brand-600: #5354e3;
  --color-brand-700: #4643cd;
  --color-brand-800: #3736a2;
  --color-brand-900: #25245c;
  --color-brand-950: #16133f;
`
		gray = `  --color-a_gray: #888888; /* counts as 436 */
  --color-a_gray-50: #f9f9f9;
  --color-a_gray-100: #f1f1f1;
  --color-a_gray-200: #e2e2e2;
  --color-a_gray-300: #c9c9c9;
  --color-a_gray-400: #939393;
  --color-a_gray-500: #757575;
  --color-a_gray-600: #686868;
  --color-a_gray-700: #585858;
  --color-a_gray-800: #464646;
  --color-a_gray-900: #2b2b2b;
  --color-a_gray-950: #191919;
`
		json = `{
  "brand": {
    "DEFAULT": "#3f3cbb",
    "50": "#f7f9ff",
    "100": "#edf1fd",
    "200": "#d9e1fc",
    "300": "#bac8fa",
    "400": "#7d8bf3",
    "500": "#5f66eb",
    "600": "#5354e3",
    "700": "#4643cd",
    "800": "#3736a2",
    "900": "#25245c",
    "950": "#16133f"
  }
}
`
		usage = "\nRun go4wind theme -h for the options.\n"
		see   = ". For how to use it, see go4wind docs themes#shades-of-a-color\n"
	)
	run := func(dir string, status int, stdout, stderr string, args ...string) {
		t.Helper()
		if s, out, err := answers(t, dir, nil, append([]string{"theme", "-shades"}, args...)...); s != status || out != stdout || filepath.ToSlash(err) != stderr {
			t.Errorf("%q: status %d, %s, %s, want %d, %s, %s", args, s, out, err, status, stdout, stderr)
		}
	}
	read := func(dir, name, want string) {
		t.Helper()
		if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != want {
			t.Errorf("%s has %s, %v, want %s", name, b, err, want)
		}
	}
	css := func(args, colors string) string {
		return about + "   Made by \"go4wind theme -shades " + args + "\" */\n@theme {\n" + colors + "}\n"
	}

	// With a color it needs no project
	none := t.TempDir()
	run(none, 0, css("brand=#3f3cbb", blue), "", "brand=#3F3CBB")
	run(none, 0, css("brand=#3f3cbb a_gray=#888888", blue+"\n"+gray), "", "brand=rgb(63 60 187)", "a_gray=hsl(0, 0%, 53.3%)")
	run(none, 0, json, "", "brand=#3f3cbb", "-json")
	run(none, 0, strings.TrimSuffix(json, "\n}\n")+strings.Replace(json, "{\n  \"brand", ",\n  \"b", 1), "", "brand=#3f3cbb", "b=#3f3cbb", "-json")
	run(none, 0, "", "go4wind: wrote css/brand.css"+see, "brand=#3f3cbb", "-o", "css/brand.css")
	read(none, "css/brand.css", css("brand=#3f3cbb", blue))
	run(none, 0, "", "go4wind: css/brand.css is up to date\n", "-o", "css/brand.css", "brand=#3f3cbb")
	run(none, 0, "", "go4wind: wrote brand.json"+see, "brand=#3f3cbb", "-o", "brand.json")
	read(none, "brand.json", json)
	run(none, 1, "", "go4wind: there is no project: no stylesheet in "+filepath.ToSlash(none)+` loads Tailwind CSS, as with @import "tailwindcss", and there is no tailwind.config.js. Start go4wind in the folder of the project, or with the option -cwd and that folder, if it is another one`+"\n", "brand")

	// Without one it takes it from the theme, also when that has the shades
	dir := projects(t, "in.css", `@import "tailwindcss"; @import "./shades.css"; @theme { --color-brand: var(--own); --color-page: var(--missing); --color-glass: #0008; --text-huge: 9rem; } :root { --own: #3f3cbb; } .dark { --own: red; --color-night: navy; }`, "shades.css", "")
	for range 2 {
		run(dir, 0, css("brand", blue), "", "brand")
		run(dir, 0, "", map[bool]string{true: "go4wind: wrote shades.css" + see, false: "go4wind: shades.css is up to date\n"}[fileSize(t, dir, "shades.css") == 0], "brand", "-o", "shades.css")
	}
	run(filepath.Dir(dir), 0, css("brand", blue), "", "brand", "-cwd", filepath.Base(dir))
	run(dir, 1, "", "go4wind: in.css isn't from this command, so it stays as it is. Write into a file of its own, and import that one in in.css\n", "brand", "-o", "in.css")
	run(dir, 1, "", "go4wind: the theme has no color accent. Write which one it is, as in accent=#3f3cbb\n", "brand", "accent")
	run(dir, 1, "", "go4wind: the theme has no color huge. Write which one it is, as in huge=#3f3cbb\n", "huge")
	run(dir, 1, "", "go4wind: \"var(--missing)\", which is for page, is no color\n", "page")
	run(dir, 1, "", "go4wind: one can see through #00000088, which is for glass. Take a color without that\n", "glass")

	for args, want := range map[string]string{
		"":                          "-shades needs a name and a color, such as brand=#3f3cbb, or the name of a color in the theme",
		"#3f3cbb":                   "#3f3cbb needs a name, as in brand=#3f3cbb",
		"rgb(1,2,3)":                "rgb(1,2,3) needs a name, as in brand=rgb(1,2,3)",
		"brand=":                    `"", which is for brand, is no color`,
		"brand=foo":                 `"foo", which is for brand, is no color`,
		"brand=currentcolor":        `"currentcolor", which is for brand, is no color`,
		"brand=transparent":         `"transparent", which is for brand, is no color`,
		"brand=#3f3cbb80":           "one can see through #3f3cbb80, which is for brand. Take a color without that",
		"brand-=red":                `"brand-" can't be the name of a color. It has to be like brand or brand-dark`,
		"--color-brand=red":         `"--color-brand" can't be the name of a color. It has to be like brand or brand-dark`,
		"a=red b=red a=blue":        "a is there twice",
		"brand=red -o theme.go":     "with -shades the option -o takes a file for a stylesheet or a config, such as brand.css or brand.json, not theme.go",
		"brand=red -o x.json -json": "-json prints the values and -o writes them, so only one of them can be there",
		"brand=red -tailwind 4":     "-shades is for a color of a project, so it goes with no other option than -o, -json and those for the stylesheet",
		"brand=red -file x.html":    "-shades is for a color of a project, so it goes with no other option than -o, -json and those for the stylesheet",
		"-switch -o theme.js":       "-switch is for a script that is the same for all themes, so it goes with no other option than -o and those for the stylesheet",
	} {
		run(dir, 2, "", "go4wind theme: "+want+usage, strings.Fields(args)...)
	}
}

func fileSize(t *testing.T, dir, name string) int64 {
	info, err := os.Stat(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

// TestShadesDocs does what the documentation says, for both versions of Tailwind, and measures each
// contrast that it names.
func TestShadesDocs(t *testing.T) {
	b, err := os.ReadFile("../../docs/themes.md")
	if err != nil {
		t.Fatal(err)
	}
	_, page, _ := strings.Cut(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n## Shades of a color\n")
	page, _, _ = strings.Cut(page, "\n## ")
	find := func(pattern string) string {
		t.Helper()
		m := regexp.MustCompile(pattern).FindStringSubmatch(page)
		if m == nil {
			t.Fatalf("%s is not on the page", pattern)
		}
		return m[1]
	}
	classes := strings.Join(regexp.MustCompile(`(?:dark:)?(?:bg|text)-(?:brand|gray|accent)[\w-]*`).FindAllString(page, -1), " ")
	command := strings.Fields(find(`(?m)^    go4wind (theme -shades .*)$`))

	build := func(files ...string) string {
		dir := projects(t, append(files, "page.html", `<p class="`+classes+`">`)...)
		for _, args := range [][]string{command, strings.Fields(find("`go4wind (theme -shades [^`]* -o colors.css)`")), {"theme", "-shades", command[2], "-o", "brand.json"}} {
			if status, _, stderr := answers(t, dir, nil, args...); status != 0 {
				t.Fatal(stderr)
			}
		}
		res, err := go4wind.Build(go4wind.Options{Dir: dir, Input: filepath.Join(dir, "in.css")})
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range res.Warnings {
			t.Error(w)
		}
		return res.CSS
	}
	css4 := build("in.css", find("(?s)```css\n(.*?)```")+`@import "./colors.css";`)
	css3 := build("in.css", "@tailwind utilities;", "tailwind.config.js", "module.exports = { content: ['page.html'], "+find("`(theme: { extend: [^`]*)`")+" }")

	number := regexp.MustCompile(`(\d) : 1`)
	colors := map[string]string{"white": "#ffffff", "black": "#000000"}
	for _, m := range regexp.MustCompile(`--color-([\w-]+): (#\w{6});`).FindAllStringSubmatch(css4, -1) {
		colors[m[1]] = m[2]
	}
	on := func(text, behind string) float64 {
		if colors[text] == "" || colors[behind] == "" {
			t.Fatalf("%s or %s has no color: %q", text, behind, colors)
		}
		a, b := luminance(t, colors[text])+0.05, luminance(t, colors[behind])+0.05
		return max(a, b) / min(a, b)
	}
	rows := regexp.MustCompile("(?m)^\\| (\\d+) or more \\| ([\\d.]+) : 1 or more \\| [^|]* \\| `bg-([\\w-]+) text-([\\w-]+)[^`]*` \\|$").FindAllStringSubmatch(page, -1)
	for _, m := range rows {
		want, _ := strconv.ParseFloat(m[2], 64)
		if got := on(m[4], m[3]); got < want {
			t.Errorf("%s on %s has %.2f, not %v", m[4], m[3], got, want)
		}
	}
	for text, behind := range map[string]string{"white": "brand-500", "black": "brand-500", "brand-700": "brand-100", "brand-300": "brand-900", "accent-600": "gray-100", "brand": "brand-200"} {
		if got := on(text, behind); got < 4.5 {
			t.Errorf("%s on %s has %.2f", text, behind, got)
		}
	}
	if on("white", "brand") < 4.5 || len(rows) != 3 || !strings.Contains(find("`(counts as [^`]*)`"), "746") || number == nil {
		t.Errorf("found %d rows", len(rows))
	}
	for _, class := range []string{"bg-brand-50", "text-brand-600", "bg-brand", "text-brand"} {
		name := strings.TrimPrefix(strings.TrimPrefix(class, "bg-"), "text-")
		if !strings.Contains(css4, "."+class+" {") || !strings.Contains(css3, "."+class+" {") {
			t.Errorf("%s is missing: %s, %s", class, css4, css3)
		}
		if !strings.Contains(css4, "var(--color-"+name+")") {
			t.Errorf("%s has no variable", class)
		}
	}

	// A page can set each variable of the stylesheet to the color of a customer
	shades, err := go4windcolor.Shades("brand", "#3f3cbb")
	if err != nil {
		t.Fatal(err)
	}
	for name, color := range colors {
		if (name == "brand" || strings.HasPrefix(name, "brand-")) && !strings.Contains(string(shades)+";", "--color-"+name+":"+color+";") {
			t.Errorf("%s is %s, but the shades are %s", name, color, shades)
		}
	}
}

func luminance(t *testing.T, color string) float64 {
	n, err := strconv.ParseUint(color[1:], 16, 32)
	if err != nil {
		t.Fatal(err)
	}
	channel := func(n uint64) float64 {
		if v := float64(n&255) / 255; v > 0.04045 {
			return math.Pow((v+0.055)/1.055, 2.4)
		} else {
			return v / 12.92
		}
	}
	return 0.2126*channel(n>>16) + 0.7152*channel(n>>8) + 0.0722*channel(n)
}
