package go4wind

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

// TestInputImportsAndLayers builds an input with a custom layer and two
// imports, one of which holds a layer too. The expected CSS is what the
// Tailwind CLI, postcss([postcss-import, tailwindcss]) and
// postcss([tailwindcss]) print, for Next minified by npm lightningcss.
func TestInputImportsAndLayers(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"in.css": `@import "./buttons.css";
@import "./print.css" print;
@tailwind components;
@tailwind utilities;

@layer utilities {
  .center {
    text-align: center;
  }
}
`,
		"buttons.css": `@layer components {
  .btn {
    @apply px-4 font-bold;
  }
}
`,
		"print.css": ".nav { display: none }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const minified = `@media print{.nav{display:none}}.btn{padding-left:1rem;padding-right:1rem;font-weight:700}.center{text-align:center}@media (min-width:768px){.md\:btn{padding-left:1rem;padding-right:1rem;font-weight:700}}`
	for _, tc := range []struct {
		name     string
		pipeline Pipeline
		inline   bool
		want     string
		warnings int
	}{
		{"cli", CLI, false, `@media print {
  .nav {
    display: none
  }
}

.btn {
  padding-left: 1rem;
  padding-right: 1rem;
  font-weight: 700
}

.center {
  text-align: center;
}

@media (min-width: 768px) {
  .md\:btn {
    padding-left: 1rem;
    padding-right: 1rem;
    font-weight: 700
  }
}
`, 0},
		{"next inlined", Next, true, minified, 0},
		{"next", Next, false, `@import "./buttons.css";@import "./print.css" print;.center{text-align:center}`, 2},
		{"postcss", PostCSS, false, `@import "./buttons.css";
@import "./print.css" print;
  .center {
    text-align: center;
  }
`, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := Build(Options{
				ConfigPath:    "../testdata/default-resolved-config.json",
				Input:         filepath.Join(dir, "in.css"),
				Candidates:    []string{"btn", "md:btn", "center"},
				Pipeline:      tc.pipeline,
				InlineImports: tc.inline,
			})
			if err != nil {
				t.Fatal(err)
			}
			if res.CSS != tc.want {
				t.Errorf("want\n%s\ngot\n%s", tc.want, res.CSS)
			}
			if len(res.Warnings) != tc.warnings {
				t.Errorf("want %d warnings, got %q", tc.warnings, res.Warnings)
			}
			for _, w := range res.Warnings {
				if !strings.Contains(w, "in.css:") || !strings.Contains(w, "InlineImports") {
					t.Errorf("warning %q does not say where or what to do", w)
				}
			}
		})
	}
}

// TestInputCSS builds stylesheets from a text and from a file with the same text.
func TestInputCSS(t *testing.T) {
	p := newProject(t, map[string]string{
		"page.html": "p-1 p-2 btn-big text-brand", "css/page.html": "p-3", "css/other.txt": "p-4",
		"css/parts/buttons.css": ".btn-big { background: url(a.png) }",
		"css/plugin.js":         "module.exports = ({ addUtilities }) => addUtilities({ '.btn': { top: '1px' } })",
		"css/theme.js":          "module.exports = { content: ['./*.html', 'css/*.html'], theme: { extend: { colors: { brand: 'red' } } }, plugins: [require('./plugin.js')] }",
		"css/there.css":         "@import './nothing.css';",
	})
	for version, css := range map[int]string{
		3: `
@import './parts/buttons.css';
@config './theme.js';
@tailwind utilities;
.own { color: theme(colors.red.500); @apply p-1 btn; }`,
		4: `
@import 'tailwindcss/theme';
@import 'tailwindcss/utilities';
@import './parts/buttons.css';
@source './*.txt';
@plugin './plugin.js';
@theme { --color-brand: red; }
.own { color: var(--color-red-500); @apply p-1 btn; }`,
	} {
		for _, o := range []Options{
			{}, {SourceMap: true}, {Minify: true}, {Optimize: true}, {Version: version},
			{Dir: "css"}, {Dir: "css", SourceMap: true}, {Dir: "css", Version: version},
			{Pipeline: PostCSS, InlineImports: true}, {Dir: "css", Pipeline: PostCSS}, {Dir: "css", Pipeline: Next},
		} {
			if version == 4 && o.Pipeline != "" {
				continue
			}
			file := p.path("css/app.css")
			p.write("css/app.css", css)
			o.Dir, o.Input = p.path(o.Dir), file
			want, err := Build(o)
			if err != nil {
				t.Fatal(err)
			}
			p.remove("css/app.css")
			isInput := func(name string) bool { return name == filepath.ToSlash(file) }
			want.Files, want.Inputs = slices.DeleteFunc(want.Files, isInput), slices.DeleteFunc(want.Inputs, isInput)
			if o.Dir == p.dir && !o.Minify && o.Pipeline == "" {
				for _, part := range []string{".btn-big {", ".text-brand {", ".p-1 {", ".p-2 {", ".own {", "top: 1px"} {
					if !strings.Contains(want.CSS, part) {
						t.Errorf("Tailwind %d: no %s in\n%s", version, part, want.CSS)
					}
				}
			}

			o.InputCSS = css
			for _, input := range []string{"css/there.css", "css/missing.css", ""} {
				if input == "" && o.Dir == p.dir {
					continue // the paths in the stylesheet start from another folder
				}
				name, inDir := "input.css", filepath.Join(o.Dir, "input.css")
				if o.Input = ""; input != "" {
					name, o.Input = p.path(input), p.path(input)
				}
				res, err := Build(o)
				if err != nil {
					t.Errorf("Tailwind %d, %+v: %v", version, o, err)
					continue
				}
				got, want := printed(res, inDir, name), printed(want, file, name)
				if got != want {
					t.Errorf("Tailwind %d, %+v: got\n%s\nwant\n%s", version, o, got, want)
				}
			}
		}
	}
}

// printed is all of a result, with another name for a file.
func printed(res Result, file, name string) string {
	res.SourceMap = strings.ReplaceAll(res.SourceMap, `\\`, `\`) // JSON has two of them in a path on Windows
	return strings.ReplaceAll(fmt.Sprintf("%+v", res), file, name)
}

// TestInputCSSErrors: messages name the file that the text stands for.
func TestInputCSSErrors(t *testing.T) {
	p := newProject(t, map[string]string{"css/a.css": "\n.b { @apply nothing; }"})
	const loads3, loads4 = "@tailwind utilities; ", "@import 'tailwindcss/utilities' layer(a); "
	for _, test := range []struct{ input, css, want string }{
		{"", loads4 + ".a { @apply nothing; }", "input.css:1:55: Cannot apply unknown utility class `nothing`"},
		{"css/app.css", loads4 + ".a { @apply nothing; }", "css/app.css:1:55: Cannot apply unknown utility class `nothing`"},
		{"css/app.css", loads4 + "@import './a.css';", "css/a.css:2:13: Cannot apply unknown utility class `nothing`"},
		{"", loads4 + "@import './a.css';", "input.css:1:43: Can't resolve './a.css' in ''"},
		{"css/app.css", loads4 + "@plugin './b.js';", "css/app.css:1:43: Can't resolve './b.js' in 'css'"},
		{"", loads3 + ".a { @apply nothing; }", "input.css:1:27: The `nothing` class does not exist."},
		{"css/app.css", loads3 + ".a { @apply nothing; }", "css/app.css:1:27: The `nothing` class does not exist."},
	} {
		o := Options{Dir: p.dir, InputCSS: test.css, Candidates: []string{"flex"}}
		if test.input != "" {
			o.Input = p.path(test.input)
		}
		_, err := Build(o)
		got := strings.ReplaceAll(fmt.Sprint(err), p.dir+string(filepath.Separator), "")
		if got = strings.ReplaceAll(filepath.ToSlash(got), filepath.ToSlash(p.dir), ""); !strings.HasPrefix(got, test.want) {
			t.Errorf("%s: %s\ngot  %s\nwant %s", test.input, test.css, got, test.want)
		}
	}
}

// TestWatchInputCSS: a watch with a text follows the files that it imports, and not
// the one that it stands for.
func TestWatchInputCSS(t *testing.T) {
	for version, css := range map[int]string{3: "@import './a.css'; @tailwind utilities;", 4: "@import './a.css'; @import 'tailwindcss/utilities' source(none); @source '../*.html'; @theme { --spacing: 1px; }"} {
		p := newProject(t, map[string]string{"a.html": "p-1", "css/a.css": ".p-8 { top: 0 }", "css/app.css": "a {"})
		o := Options{Dir: p.dir, Input: p.path("css/app.css"), InputCSS: css}
		if version == 3 {
			o.Content = []string{"*.html"}
		}
		events := p.watch(NewBuilder(o))
		p.check(next(t, events), "", "", "p-1 p-8")
		p.write("css/a.css", ".p-9 { top: 0 }")
		p.check(next(t, events), "css/a.css", "", "p-1 p-9")
		p.write("css/app.css", ".p-7 { top: 0 }")
		quiet(t, events)
		p.write("a.html", "p-1 p-2")
		e := next(t, events)
		p.check(e, "a.html", "", "p-1 p-2 p-9")
		if e.Version != version {
			t.Errorf("it builds with Tailwind %d, want %d", e.Version, version)
		}
	}
}

// TestCheckInputCSS: the classes that a text styles are known.
func TestCheckInputCSS(t *testing.T) {
	for version, css := range map[int]string{3: "@import './a.css'; @tailwind utilities; .in-text { top: 0 }", 4: "@import './a.css'; @import 'tailwindcss'; @utility in-text { top: 0 }"} {
		p := newProject(t, map[string]string{"a.html": `<p class="flex in-text in-a flx">`, "css/a.css": ".in-a { top: 0 }"})
		o := Options{Version: version, Dir: p.dir, Input: p.path("css/app.css"), InputCSS: css}
		if version == 3 {
			o.Content = []string{"*.html"}
		}
		want(t, problems(t, o, CheckOptions{}), "a.html:1:29: unknown class \"flx\"; did you mean \"flex\"?\n")
	}
}

// TestWrite writes a stylesheet into folders that are not there yet, and then
// leaves the file alone as long as the CSS is the same.
func TestWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "static", "css", "app.css")
	long := time.Now().Add(-time.Hour).Truncate(time.Second)
	for _, tc := range []struct {
		class  string
		writes bool
	}{{"flex", true}, {"flex", false}, {"grid", true}} {
		if err := Write(Options{Dir: t.TempDir(), Candidates: []string{tc.class}}, path); err != nil {
			t.Fatal(err)
		}
		css, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(css), "."+tc.class+" {") {
			t.Fatalf("no .%s in the file, %v", tc.class, err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if wrote := !info.ModTime().Equal(long); wrote != tc.writes {
			t.Errorf("%s: wrote the file: %v, want %v", tc.class, wrote, tc.writes)
		}
		if err := os.Chtimes(path, long, long); err != nil {
			t.Fatal(err)
		}
	}
}

// TestNotUTF8 builds a project whose files are in Windows-1252, as old editors write them.
// The expected CSS is what the Tailwind CLI prints, which reads them as UTF-8.
func TestNotUTF8(t *testing.T) {
	p := newProject(t, map[string]string{
		"src/page.html":      "<p class=\"flex before:content-['\xe9']\">",
		"css/other.css":      "/*! \xa9 */\n.b { color: red }\n",
		"css/v3.css":         "@import './other.css';\n@tailwind utilities;\n.a::before { content: 'caf\xe9' }\n",
		"css/v4.css":         "@import 'tailwindcss/utilities' source('../src');\n@import './other.css';\n.a::before { content: 'caf\xe9' }\n",
		"tailwind.config.js": "module.exports = { content: ['src/*.html'] }",
	})
	for input, want := range map[string]string{
		"css/v3.css": `/*! � */

.b {
  color: red
}

.flex {
  display: flex
}

.a::before {
  content: 'caf�'
}

.before\:content-\[\'\FFFD\'\]::before {
  --tw-content: '�';
  content: var(--tw-content)
}
`,
		"css/v4.css": `/*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */
.flex {
  display: flex;
}
/*! � */
.b {
  color: red;
}
.a::before {
  content: 'caf�';
}
`,
	} {
		o := Options{Dir: p.dir, Input: p.path(input)}
		if input == "css/v3.css" {
			o.ConfigPath = p.path("tailwind.config.js")
		}
		if res, err := Build(o); err != nil || res.CSS != want {
			t.Errorf("%s: got %q and error %v, want %q", input, res.CSS, err, want)
		}
	}
}

// TestUTF16 builds projects whose files are all in UTF-16, as > in the PowerShell of
// Windows writes them. The CSS is the same as in UTF-8.
func TestUTF16(t *testing.T) {
	files := map[string]string{
		"src/page.html":      "<p class=\"flex before:content-['é😀']\">",
		"css/other.css":      ".b { @apply underline }\n",
		"css/v3.css":         "@import './other.css';\n@tailwind utilities;\n.a::before { content: 'café' }\n",
		"css/v4.css":         "@import 'tailwindcss/utilities' source('../src');\n@import './other.css';\n.a::before { content: 'café' }\n",
		"tailwind.config.js": "module.exports = { content: ['src/*.html'], theme: { extend: { content: { x: '\"é\"' } } } }",
	}
	build := func(order binary.AppendByteOrder) (css []string) {
		written := files
		if order != nil {
			written = map[string]string{}
			for name, text := range files {
				var data []byte
				for _, unit := range utf16.Encode([]rune("\ufeff" + text)) {
					data = order.AppendUint16(data, unit)
				}
				written[name] = string(data)
			}
		}
		p := newProject(t, written)
		for _, o := range []Options{
			{Dir: p.dir, Input: p.path("css/v3.css"), ConfigPath: p.path("tailwind.config.js")},
			{Dir: p.dir, Input: p.path("css/v3.css")}, // which looks in all files
			{Dir: p.dir, Input: p.path("css/v4.css")},
		} {
			res, err := Build(o)
			if err != nil {
				t.Fatal(err)
			}
			css = append(css, res.CSS)
		}
		return css
	}
	want := build(nil)
	for _, css := range want {
		if !strings.Contains(css, "'é😀'") || !strings.Contains(css, "'café'") || !strings.Contains(css, "underline") {
			t.Fatalf("this CSS lacks something:\n%s", css)
		}
	}
	for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
		if got := build(order); !slices.Equal(got, want) {
			t.Errorf("%v: got %q, want %q", order, got, want)
		}
	}
}
