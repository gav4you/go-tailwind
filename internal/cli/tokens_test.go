package cli

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

func TestTokens(t *testing.T) {
	const (
		light = `{"color": {"$type": "color", "page": {"$value": "#fff"}, "ink": {"$value": "{color.page}"}}}`
		dark  = `{"color": {"$type": "color", "page": {"$value": "#000"}}}`

		usage = "\nRun go4wind theme -h for the options.\n"
		see   = ". For how to use it, see go4wind docs themes#colors-from-a-design-program\n"
	)
	// Eight themes, of which core is the usual one
	studio := `{"core": {"page": {"$type": "color", "$value": "#fff"}}, "$themes": [{"name": "Core", "group": "Mode", "selectedTokenSets": {"core": "enabled"}}`
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		studio += `, {"name": "` + name + `", "group": "Mode", "selectedTokenSets": {"core": "source", "` + name + `": "enabled"}}`
	}
	studio += `]`
	for i, name := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		studio += `, "` + name + `": {"page": {"$type": "color", "$value": "#` + strings.Repeat(string("1234567"[i]), 3) + `"}}`
	}
	studio += `}`
	wrong := func(n int) string { // that many colors without a value for one
		text := `{"$type": "color", "a": {"$value": "#fff"}`
		for i := range n {
			text += fmt.Sprintf(`, "b%d": {"$value": "nice"}`, i)
		}
		return text + "}"
	}
	dir := projects(t,
		"light.json", light, "dark.json", dark, "one more.json", light, "a=b.json", light, "studio.json", studio,
		"design/light.json", light, "design/dark.json", dark,
		"night.json", `{"color": {"$type": "color", "page": {"$value": "#000"}, "ink": {"$value": "#eee"}}}`,
		"grey.json", `{"color": {"$type": "color", "page": {"$value": "#111"}, "ink": {"$value": "#ddd"}}}`,
		"one.json", `{"color": {"$type": "color", "page": {"$value": "#eee"}}, "space": {"$type": "dimension", "4": {"$value": "4px"}}, "is": {"$type": "boolean", "$value": true}}`,
		"more.json", `{"color": {"$type": "color", "page": {"$value": "#eee"}, "ink": {"$value": "#111"}},
			"space": {"$type": "dimension", "4": {"$value": "4px"}, "6": {"$value": "1rem"}, "8": {"$value": "8px"}},
			"copy": {"$type": "string", "a": {"$value": "Hello"}, "b": {"$value": "More"}}, "is": {"$type": "boolean", "$value": true}, "line": {"$type": "border", "$value": {"color": "#111", "width": "1px", "style": "solid"}}}`,
		"ten.json", wrong(10), "eleven.json", wrong(11), "twelve.json", wrong(12),
		"wrong.json", `{"color": {"$type": "color", "a": {"$value": "#fff"}, "b": {"$value": "{color.x}"}, "c": {"$value": "{color.c}"}, "d": {"$value": "nice"}, "e": {"$value": 4}}}`,
		"empty.json", `{}`,
		"main.css", `body { color: red }`, "new.css", "\n",
	)
	run := func(status int, stdout, stderr string, args ...string) {
		t.Helper()
		if s, out, err := answers(t, dir, nil, append([]string{"theme", "-tokens"}, args...)...); s != status || out != stdout || filepath.ToSlash(err) != stderr {
			t.Errorf("%q: status %d, %s, %s, want %d, %s, %s", args, s, out, err, status, stdout, stderr)
		}
	}
	has := func(name, want string) {
		t.Helper()
		if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != want {
			t.Errorf("%s has %s, %v, want %s", name, b, err, want)
		}
	}
	css := func(args, theme string) string {
		return `/* Made by "go4wind theme -tokens ` + args + "\".\n   Values of your own belong in another file, because this one is made again when the design changes. */\n" + theme
	}
	const (
		usual  = "@theme {\n  --color-page: #fff;\n  --color-ink: var(--color-page);\n}\n"
		both   = "@import \"go4wind/theme.css\";\n\n" + usual + "\n@theme dark {\n  --color-page: #000;\n}\n"
		asJSON = "{\n  \"colors\": {\n    \"page\": \"#ffffff\",\n    \"ink\": \"#ffffff\"\n  }\n}\n"
	)

	// It prints the theme, or writes it into a file
	run(0, css("light.json", usual), "", "light.json")
	run(0, css("light.json dark.json", both), "", "light.json", "dark.json")
	run(0, css("light.json dark=dark.json", both), "", "light.json", "dark=dark.json")
	run(0, css("design", both), "", "design")
	run(0, css("'one more.json' dark.json", both), "", "one more.json", "dark.json")
	run(0, css("a=b.json", usual), "", "a=b.json")
	run(0, css("../"+filepath.Base(dir)+"/light.json", usual), "", "../"+filepath.Base(dir)+"/light.json")
	run(0, asJSON, "", "light.json", "-json")
	run(0, "", "go4wind: wrote css/tokens.css with 2 values"+see, "light.json", "-o", "css/tokens.css")
	has("css/tokens.css", css("light.json", usual))
	run(0, "", "go4wind: css/tokens.css is up to date\n", "light.json", "-o", "css/tokens.css")
	run(0, "", "go4wind: wrote css/tokens.css with 2 values. 1 of them is different in dark"+see, "-o", "css/tokens.css", "light.json", "dark.json")
	has("css/tokens.css", css("light.json dark.json", both))
	run(0, "", "go4wind: wrote new.css with 2 values. 2 of them are different in ocean and 1 in dark"+see, "light.json", "ocean=night.json", "dark.json", "-o", "new.css")
	run(0, "", "go4wind: wrote new.css with 2 values. 1 of them is different in dark, 2 in ocean and 2 in ocean:dark"+see, "light.json", "dark.json", "ocean=night.json", "ocean:dark=grey.json", "-o", "new.css")
	run(0, "", "go4wind: wrote theme/tokens.json with 2 values"+see, "light.json", "-o", "theme/tokens.json")
	has("theme/tokens.json", asJSON)
	run(0, "", "go4wind: theme/tokens.json is up to date\n", "light.json", "-o", "theme/tokens.json")
	run(0, "", "go4wind: wrote design/tokens.css with 2 values. 1 of them is different in dark"+see, "design", "-o", "design/tokens.css")
	run(0, "", "go4wind: design/tokens.css is up to date\n", "design", "-o", "design/tokens.css")

	// With -cwd all paths begin there
	t.Run("cwd", func(t *testing.T) {
		if s, out, err := answers(t, filepath.Dir(dir), nil, "theme", "-tokens", "-cwd", filepath.Base(dir), "light.json", "dark=night.json", "-o", "cwd.css"); s != 0 || out != "" || filepath.ToSlash(err) != "go4wind: wrote "+filepath.Base(dir)+"/cwd.css with 2 values. 2 of them are different in dark"+see {
			t.Errorf("status %d, %s, %s", s, out, err)
		}
	})

	// It says what somebody could miss
	run(0, asJSON, "go4wind: Tailwind 3 has one value for each name, so those for dark aren't in it\n", "light.json", "dark.json", "-json")
	run(0, "", "go4wind: wrote x.json with 2 values"+see+"go4wind: Tailwind 3 has one value for each name, so those for dark and ocean aren't in it\n", "light.json", "dark.json", "ocean=night.json", "-o", "x.json")
	run(0, css("light.json dark=light.json", usual), "go4wind: there is nothing for dark, because light.json has the same values as without it\n", "light.json", "dark=light.json")
	run(0, css("light=light.json", usual), "", "light=light.json")
	run(0, css("one.json", "@theme {\n  --color-page: #eee;\n\n  --spacing-4: 0.25rem; /* 4px */\n}\n"),
		"go4wind: p-4 is 4px with these sizes, and not 16px\ngo4wind: 1 design token has no place in a theme: 1 boolean\n", "one.json")
	run(0, css("light.json one.json", "@theme {\n  --color-page: #eee;\n  --color-ink: var(--color-page);\n\n  --spacing-4: 0.25rem; /* 4px */\n}\n"),
		"go4wind: p-4 is 4px with these sizes, and not 16px\n"+
			"go4wind: one.json has other values for 1 token of the files before it, and they count. If they are for a theme, write which one, as in dark=one.json\n"+
			"go4wind: 1 design token has no place in a theme: 1 boolean\n", "light.json", "one.json")
	run(0, "", "go4wind: wrote y.css with 5 values"+see+
		"go4wind: p-4 is 4px with these sizes, and not 16px. 2 other numbers in classes like this one mean something else too\n"+
		"go4wind: more.json has other values for 2 tokens of the files before it, and they count. If they are for a theme, write which one, as in dark=more.json\n"+
		"go4wind: 4 design tokens have no place in a theme: 2 texts, 1 boolean and 1 border\n", "light.json", "more.json", "-o", "y.css")
	run(0, css("studio.json", "@theme {\n  --color-page: #fff;\n}\n"),
		"go4wind: studio.json has other themes too: a, b, c, d, e and 2 more. To have one as well, write a=studio.json\n", "studio.json")
	run(0, "", "go4wind: wrote z.css with 1 value. 1 of them is different in a and 1 in c"+see+"go4wind: studio.json has other themes too: b, d, e, f and g. To have one as well, write b=studio.json\n", "studio.json", "a=studio.json", "c=studio.json", "-o", "z.css")
	run(0, css("wrong.json", "@theme {\n  --color-a: #fff;\n}\n"),
		"go4wind: left out color/b: it needs color.x, which isn't there\n"+
			"go4wind: left out color/c: it needs itself\n"+
			"go4wind: left out color/d: \"nice\" is no value for a color\n"+
			"go4wind: left out color/e: \"4\" is no value for a color\n", "wrong.json")
	ten := ""
	for i := range 10 {
		ten += fmt.Sprintf("go4wind: left out b%d: \"nice\" is no value for a color\n", i)
	}
	run(0, css("ten.json", "@theme {\n  --color-a: #fff;\n}\n"), ten, "ten.json")
	run(0, css("eleven.json", "@theme {\n  --color-a: #fff;\n}\n"), ten+"go4wind: left out 1 more token for such reasons\n", "eleven.json")
	run(0, css("twelve.json", "@theme {\n  --color-a: #fff;\n}\n"), ten+"go4wind: left out 2 more tokens for such reasons\n", "twelve.json")

	// No file gets lost
	run(1, "", "go4wind: main.css isn't from this command, so it stays as it is. Write into a file of its own, and import that one in main.css\n", "light.json", "-o", "main.css")
	has("main.css", `body { color: red }`)
	run(1, "", "go4wind: light.json has the design tokens. Write the theme into another file\n", "light.json", "-o", "light.json")
	run(1, "", "go4wind: ./dark.json has the design tokens. Write the theme into another file\n", "light.json", "dark=dark.json", "-o", "./dark.json")
	has("light.json", light)
	has("dark.json", dark)
	run(1, "", "go4wind: design/tokens.json would be read as design tokens the next time, because it is in design. Write it into another folder\n", "design", "-o", "design/tokens.json")
	run(1, "", "go4wind: tokens.json would be read as design tokens the next time, because it is in dark=.. Write it into another folder\n", "light.json", "dark=.", "-o", "tokens.json")

	run(1, "", "go4wind: there is no file missing.json\n", "missing.json")
	run(1, "", "go4wind: there are no design tokens for a theme in it\n", "empty.json")
	run(1, "", "go4wind: main.css:1:6: this is not JSON\n", "main.css")
	const alone = "-tokens reads files of a design program and no project, so it goes with no other option than -o, -json and -cwd"
	for args, want := range map[string]string{
		"":                             "-tokens needs what your design program has saved, such as tokens.json. It can be a folder or a .zip file too",
		"4x=light.json":                `"4x" can't be the name of a theme. It has to be like dark or ocean`,
		"=light.json":                  `"" can't be the name of a theme. It has to be like dark or ocean`,
		"light.json dark=":             "there is no file behind dark=. Write it as in dark=dark.json",
		"light.json -o theme.go":       "with -tokens the option -o takes a file for a stylesheet or a config, such as tokens.css or tokens.json, not theme.go",
		"light.json -o a.json -json":   "-json prints the values and -o writes them, so only one of them can be there",
		"light.json -i main.css":       alone,
		"light.json -c config.js":      alone,
		"light.json -file page.html":   alone,
		"light.json -css main.css":     alone,
		"light.json -plugins forms":    alone,
		"light.json -tailwind 3":       alone,
		"light.json -shades":           alone,
		"-switch -o theme.js":          "-switch is for a script that is the same for all themes, so it goes with no other option than -o and those for the stylesheet",
		"light.json -shades -o go.css": alone,
	} {
		run(2, "", "go4wind theme: "+want+usage, strings.Fields(args)...)
	}
}

// TestTokensDocs does what the documentation says, for both versions of Tailwind.
func TestTokensDocs(t *testing.T) {
	b, err := os.ReadFile("../../docs/themes.md")
	if err != nil {
		t.Fatal(err)
	}
	_, page, _ := strings.Cut(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n## Colors from a design program\n")
	page, _, _ = strings.Cut(page, "\n## ")
	find := func(pattern string) string {
		t.Helper()
		m := regexp.MustCompile(pattern).FindStringSubmatch(page)
		if m == nil {
			t.Fatalf("%s is not on the page", pattern)
		}
		return m[1]
	}

	// The first ones are as Figma saves them, and the last ones as other programs do
	figma := func(hex string) string {
		return `{"$type": "color", "$value": {"colorSpace": "srgb", "components": [], "alpha": 1, "hex": "` + hex + `"}}`
	}
	light := `{"surface": ` + figma("#FFFFFF") + `, "brand": {"500": ` + figma("#3F3CBB") + `}, "link": {"$type": "color", "$value": "{brand.500}"},
		"text": {"muted": ` + figma("#666666") + `}, "bg": {"page": ` + figma("#EEEEEE") + `}, "unused": ` + figma("#123456") + `,
		"space": {"md": {"$type": "number", "$value": 12}, "4": {"$type": "number", "$value": 4}}, "radius": {"card": {"$type": "number", "$value": 10}},
		"font": {"heading": {"$type": "string", "$value": "Inter"}},
		"heading": {"h1": {"$type": "typography", "$value": {"fontSize": "20px", "lineHeight": 1.2, "fontWeight": 700}}},
		"shadow": {"card": {"$type": "shadow", "$value": {"color": "#0003", "offsetX": "0px", "offsetY": "1px", "blur": "2px", "spread": "0px"}}}}`
	dark, ocean := `{"surface": `+figma("#0B0B0F")+`}`, `{"surface": `+figma("#E0F2FE")+`}`
	classes := []struct{ class, value, css, css3 string }{ // value is that of the variable
		{"bg-surface", "--color-surface: #ffffff", "background-color: var(--color-surface)", "background-color: rgb(255 255 255 /"},
		{"border-brand-500/20", "--color-brand-500: #3f3cbb", "in oklab, var(--color-brand-500) 20%", "border-color: rgb(63 60 187 / 0.2)"},
		{"text-muted", "--color-text-muted: #666666", "color: var(--color-text-muted)", "color: rgb(102 102 102 /"},
		{"bg-page", "--color-bg-page: #eeeeee", "background-color: var(--color-bg-page)", "background-color: rgb(238 238 238 /"},
		{"p-md", "--spacing-md: 0.75rem", "padding: var(--spacing-md)", "padding: 0.75rem"},
		{"gap-md", "--spacing-md: 0.75rem", "gap: var(--spacing-md)", "gap: 0.75rem"},
		{"rounded-card", "--radius-card: 0.625rem", "border-radius: var(--radius-card)", "border-radius: 0.625rem"},
		{"text-heading-h1", "--text-heading-h1--line-height: 1.2", "font-size: var(--text-heading-h1);\n    line-height: var(--tw-leading, var(--text-heading-h1--line-height));\n    font-weight: var(--tw-font-weight, var(--text-heading-h1--font-weight))",
			"font-size: 1.25rem;\n  line-height: 1.2;\n  font-weight: 700"},
		{"font-heading", "--font-heading: Inter, sans-serif", "font-family: var(--font-heading)", "font-family: Inter, sans-serif"},
		{"shadow-card", "", "--tw-shadow: 0 1px 2px 0 var(--tw-shadow-color, #0003)", "--tw-shadow: 0 1px 2px 0 #0003"},

		{"p-4", "--spacing-4: 0.25rem", "padding: var(--spacing-4)", "padding: 0.25rem"},
		{"text-link", find("`(--color-link: [^`]*);`"), "color: var(--color-link)", "color: rgb(63 60 187 /"},
	}
	var used, inTable []string
	for _, c := range classes {
		used = append(used, c.class)
	}
	for _, row := range regexp.MustCompile(`(?m)^\| The .*$`).FindAllString(page, -1) {
		for _, m := range regexp.MustCompile("`([^`]*)`").FindAllStringSubmatch(row, -1) {
			inTable = append(inTable, m[1])
		}
	}
	if got, want := strings.Join(inTable, " "), "surface brand/500 bg-surface border-brand-500/20 text/muted bg/page text-muted bg-page space/md radius/card p-md gap-md rounded-card heading/h1 text-heading-h1 font/heading shadow/card font-heading shadow-card"; got != want {
		t.Errorf("the table has %s, and the test %s", got, want)
	}

	files := []string{"Light.tokens.json", light, "Dark.tokens.json", dark, "Ocean.tokens.json", ocean, "design/Light.tokens.json", light, "design/Dark.tokens.json", dark,
		"design.zip", zipped(t, "Light.tokens.json", light, "Dark.tokens.json", dark), "page.html", `<p class="` + strings.Join(used, " ") + `">`}
	dir := ""
	build := func(args ...string) string {
		t.Helper()
		if status, stdout, stderr := answers(t, dir, nil, args...); status != 0 || stdout != "" || !strings.Contains(stderr, "go4wind: p-4 is 4px with these sizes, and not 16px\n") {
			t.Fatalf("%q: %d, %s, %s", args, status, stdout, stderr)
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
	has := func(css string, want ...string) {
		t.Helper()
		for _, want := range want {
			if !strings.Contains(css, want) {
				t.Errorf("no %s in %s", want, css)
			}
		}
	}

	dir = projects(t, append(files, "in.css", find("(?s)```css\n(.*?)```")+find("`(@custom-variant ocean [^`]*)`"))...)
	command := strings.Fields(find(`(?m)^    go4wind (theme -tokens .*)$`))
	css := build(append(command, find("`(ocean=[^`]*)`"))...)
	for _, c := range classes {
		has(css, c.value, "."+strings.ReplaceAll(c.class, "/", `\/`)+" {\n", c.css)
	}
	has(css, "@media (prefers-color-scheme: dark) {\n    :root, :host {\n      --color-surface: #0b0b0f;", "[data-theme=ocean] {\n    --color-surface: #e0f2fe;")
	if strings.Contains(css, "unused") {
		t.Errorf("a color that no page uses is in %s", css)
	}
	// A folder and a .zip file are the same as all files in them
	want := build(command...)
	inFolder := strings.Fields(find("`//go:generate go tool go4wind ([^`]*)`"))
	for _, end := range []string{"", ".zip"} {
		inFolder[2] = "design" + end
		if css := build(inFolder...); css != want {
			t.Errorf("with design%s it is %s, want %s", end, css, want)
		}
	}

	dir = projects(t, append(files, "in.css", "@tailwind utilities;", "tailwind.config.js", "module.exports = { content: ['page.html'], "+find("`(theme: { extend: [^`]*)`")+" }")...)
	css = build(append(command[:len(command)-1:len(command)-1], find("`-o (tokens.json)`"))...)
	for _, c := range classes {
		has(css, "."+strings.ReplaceAll(c.class, "/", `\/`)+" {\n", c.css3)
	}
}

// zipped returns a .zip file with these files, whose names and texts are in turn.
func zipped(t *testing.T, files ...string) string {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		w, err := z.Create(files[i])
		if err == nil {
			_, err = io.WriteString(w, files[i+1])
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}
