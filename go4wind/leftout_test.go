package go4wind_test

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/go4wind"
)

// project writes files to a new folder.
func project(t *testing.T, files map[string]string) (folder string) {
	t.Helper()
	folder = t.TempDir()
	for name, content := range files {
		must(t, os.WriteFile(filepath.Join(folder, name), []byte(content), 0o644))
	}
	return folder
}

// shortened returns the warnings without the folders of the files.
func shortened(warnings []string) (short []string) {
	for _, w := range warnings {
		if name, rest, ok := strings.Cut(w, ".css:"); ok {
			w = path.Base(filepath.ToSlash(name)) + ".css:" + rest
		}
		short = append(short, w)
	}
	return short
}

// The minifier loses CSS that is not valid. Tailwind's command shows that part of the
// output, and go4wind says where it is in the project.
func TestLeftOut(t *testing.T) {
	folder := project(t, map[string]string{
		"app.css": `@import "tailwindcss";
@import "./fonts.css" layer(base);
@theme static { --color-a: var(...); }
@layer components {
	.a { @apply flex; color: var(...); }
}
[data-theme=90s] { --color-b: red; }
@utility b { color: var(...); }
`,
		"fonts.css": `/* ä */ @font-face { src: url(c); } @media print { a { @font-face { src: url(a); } @font-face { src: url(b); } } }`,
	})
	input, page := filepath.Join(folder, "app.css"), filepath.Join(folder, "app.html")
	want := []string{
		"app.css:3:17: left out `--color-a: var(...)`, because it is not valid CSS, and with it the declarations before it: --font-sans, --font-mono and 2 more",
		"app.css:8:14: left out `color: var(...)`, because it is not valid CSS",
		"fonts.css:1:56: left out `@font-face`, because it is not valid there (and 1 more like it in this file)",
		"app.css:5:20: left out `color: var(...)`, because it is not valid CSS, and with it the declarations before it: display",
		"app.css:7:1: left out `[data-theme=90s]`, because this selector is not valid",
	}
	for _, o := range []go4wind.Options{{Minify: true}, {Optimize: true}, {}} {
		if !o.Minify && !o.Optimize {
			want = nil
		}
		o.Dir, o.Input = folder, input
		b := go4wind.NewBuilder(o)
		var css []string
		for _, text := range []string{`<p class="b top-[var(...)]">`, `<p class="b top-[var(...)]"> and more`, `<p class="b flex">`} {
			must(t, os.WriteFile(page, []byte(text), 0o644))
			res, err := b.Build()
			must(t, err)
			css = append(css, res.CSS)
			if got := shortened(res.Warnings); !slices.Equal(got, want) {
				t.Errorf("%+v, %s:\ngot  %q\nwant %q", o, text, got, want)
			}
		}
		if css[0] != css[1] || css[1] == css[2] {
			t.Errorf("%+v: the second text should give the same stylesheet as the first, and the third another one", o)
		}
	}
}

// The place is where the same text is, with the same CSS around it.
func TestLeftOutPlaces(t *testing.T) {
	const notValid = ", because it is not valid CSS"
	for _, c := range []struct {
		css  string
		want []string
	}{
		{"a { top: 0 }\r\n\r\nb {\r\n  /* ä 𝄞 */ left : 0; top\t:\r\n var( ... ) ; }", []string{"app.css:5:24: left out `top: var( ... )`" + notValid + ", and with it the declarations before it: left"}},
		{"\ufeff.a { top: var(...) } @import 'tailwindcss';", []string{"app.css:1:6: left out `top: var(...)`" + notValid}},
		// The same text, also in a longer one
		{".a { margin-top: var(...) } .b { top: var(...) } .c { content: 'top: var(...)'; } .d { left: 0; top: var(...) }", []string{
			"app.css:2:6: left out `margin-top: var(...)`" + notValid,
			"app.css:2:34: left out `top: var(...)`" + notValid,
			"app.css:2:97: left out `top: var(...)`" + notValid + ", and with it the declarations before it: left"}},
		// It is another text in the stylesheet
		{".a { [data-theme=90s] { top: 0 } }", []string{"app.css: left out `.a [data-theme=90s]`, because this selector is not valid"}},
		{".a { left: 0; @apply top-[var(...)] right-[var(...)]; }", []string{
			"app.css: left out `top: var(...)`" + notValid + ", and with it the declarations before it: left",
			"app.css: left out `right: var(...)`" + notValid}},
		// With a class name too, and only with that
		{".a { top: var(...); }\n.b { bottom: 0; }", []string{"app.css:2:6: left out `top: var(...)`" + notValid}},
		{"@utility c-* { color: --value([*]); }", nil},
		{"@utility du { @apply right-[var(...)]; }", []string{"app.css:2:1: left out `right: var(...)`" + notValid + " (and 1 more like it in this file)"}},
		{"@import 'tailwindcss' prefix(tw); @theme static { --color-a: var(...); }", []string{
			"app.css:1:51: left out `--tw-color-a: var(...)`" + notValid + ", and with it the declarations before it: --tw-font-sans, --tw-font-mono and 2 more"}},
		{"@import url(//example.com/a.css); .a { top: 0 }", []string{"app.css:2:1: browsers pass over this @import, because other rules come before it. Move it to the top of the input CSS"}},
	} {
		css := c.css
		if !strings.Contains(css, "'tailwindcss'") {
			css = "@import 'tailwindcss';\n" + css
		}
		folder := project(t, map[string]string{"app.css": css, "a.html": `<p class="top-[var(...)] left-[var(...)] c-[var(...)] du md:hover:du!">`})
		res, err := go4wind.Build(go4wind.Options{Dir: folder, Input: filepath.Join(folder, "app.css"), Minify: true})
		must(t, err)
		if got := shortened(res.Warnings); !slices.Equal(got, c.want) {
			t.Errorf("%s:\ngot  %q\nwant %q", c.css, got, c.want)
		}
	}
	// Without a stylesheet of the project there is nothing to say
	folder := project(t, map[string]string{"a.html": `<p class="top-[var(...)]">`})
	res, err := go4wind.Build(go4wind.Options{Dir: folder, Minify: true})
	must(t, err)
	if res.Candidates == 0 || res.Warnings != nil {
		t.Errorf("without an input: %d class names and the warnings %q, want none", res.Candidates, res.Warnings)
	}
}

// Next.js minifies the CSS of Tailwind 3 in the same way.
func TestLeftOutForNext(t *testing.T) {
	folder := t.TempDir()
	file := func(name, content string) {
		must(t, os.WriteFile(filepath.Join(folder, name), []byte(content), 0o644))
	}
	file("tailwind.config.js", `module.exports = {
		content: ["app.html"],
		plugins: [({ addComponents }) => addComponents({ ".plug": { color: "var(...)" } })],
	}`)
	file("app.css", "\ufeff@tailwind base;\r\n@tailwind components;\r\n@tailwind utilities;\r\n"+`@layer components {
	.card { color: var(...); margin: 0; }
	.unused { color: var(...); }
}
/* ä */ .a { margin: 0; @apply top-[var(...)] hover:left-[var(...)]; }
.b,, .c { margin: 0; }
@media print { a { b: c; } @supports { a { b: c; } } }
.d { margin: 0; }
@import url(//example.com/font.css); @import "./other.css";
@media (width > 1px { .e { margin: 0; } }
`)
	want := []string{
		"app.css:12:38: `@import \"./other.css\"` is not inlined, so the output lacks the styles of that file. Set InlineImports (go4wind -inline-imports) to include them.",
		"app.css:5:10: left out `color: var(...)`, because it is not valid CSS",
		"app.css:8:25: left out `top: var(...)`, because it is not valid CSS, and with it the declarations before it: margin (and 1 more like it in this file)",
		"app.css:9:1: left out `.b,, .c`, because this selector is not valid",
		"app.css:10:28: left out `@supports`, because it is not valid there",
		"app.css:12:1: browsers pass over this @import, because other rules come before it. Move it to the top of the input CSS",
		"app.css:13:1: left out `@media (width > 1px { .e { margin: 0; } }`, because it is not valid there",
	}
	b := go4wind.NewBuilder(go4wind.Options{Dir: folder, Input: filepath.Join(folder, "app.css"), Pipeline: go4wind.Next})
	for _, page := range []string{`<p class="card plug top-[var(...)]">`, `<p class="card plug top-[var(...)]"> and more`, `<p class="card plug p-1">`} {
		file("app.html", page)
		res, err := b.Build()
		must(t, err)
		var got []string
		for _, w := range res.Warnings {
			got = append(got, strings.TrimPrefix(w, folder+string(filepath.Separator)))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s:\ngot  %q\nwant %q", page, got, want)
		}
		if !strings.Contains(res.CSS, ".card{margin:0}") || !strings.Contains(res.CSS, ".d{margin:0}") || strings.Contains(res.CSS, "var(...)") {
			t.Errorf("%s: CSS %s", page, res.CSS)
		}
	}
}

// What comes after a bracket that nothing closes is missing in the CSS, with Tailwind's
// own command too.
func TestUnclosed(t *testing.T) {
	const plain = "a { color: red }\n@media (width >= 640px {\n\tb { color: red }\n}\n"
	folder := project(t, map[string]string{"b.css": "/* ä */ a:is(b:not(i) { color: red }", "c.css": "a { color: red }", "a.html": `<p class="flex">`})
	input := filepath.Join(folder, "app.css")
	for _, c := range []struct {
		css  string
		want []string
	}{
		{"@import \"tailwindcss\";\n" + plain, []string{"app.css:3:8: Missing closing ), so this rule and all that comes after it in the file are not in the stylesheet"}},
		{`@import "tailwindcss"; @import "./b.css"; @import "./b.css" layer(b); @import "./c.css"; b { color: blue }`,
			[]string{"b.css:1:13: Missing closing ), so this rule and all that comes after it in the file are not in the stylesheet"}},
		{plain, nil}, // it stays as it is
	} {
		must(t, os.WriteFile(input, []byte(c.css), 0o644))
		for _, minify := range []bool{false, true} {
			b := go4wind.NewBuilder(go4wind.Options{Version: 4, Dir: folder, Input: input, Minify: minify})
			for range 2 {
				res, err := b.Build()
				must(t, err)
				want := c.want
				if want == nil {
					if !minify && res.CSS != plain {
						t.Errorf("a plain stylesheet has changed: %q", res.CSS)
					} else if minify {
						want = []string{"app.css:2:1: left out `@media (width >= 640px { b { color: red } }`, because it is not valid there"}
					}
				}
				if got := shortened(res.Warnings); !slices.Equal(got, want) {
					t.Errorf("%s, minify %v:\ngot  %q\nwant %q", c.css, minify, got, want)
				}
			}
		}
	}
}

// TestManyWarnings: to find the place of each one must not take the square of their number.
func TestManyWarnings(t *testing.T) {
	const many = 10_000
	numbered := func(format string) string {
		var b strings.Builder
		for i := range many {
			b.WriteString(strings.ReplaceAll(format, "#", fmt.Sprint(i)) + " ")
		}
		return b.String()
	}
	for name, o := range map[string]go4wind.Options{"@import 'tailwindcss';": {Minify: true}, "@tailwind base;": {Pipeline: go4wind.Next, Content: []string{"*.html"}}} {
		took := func(declaration string, warnings int) time.Duration {
			folder := project(t, map[string]string{"app.css": name + "a {" + numbered(declaration) + "}"})
			o.Dir, o.Input = folder, filepath.Join(folder, "app.css")
			start := time.Now()
			res, err := go4wind.Build(o)
			if err != nil || len(res.Warnings) != warnings {
				t.Fatalf("%s, %s: %d warnings, want %d, error %v", name, declaration, len(res.Warnings), warnings, err)
			}
			return time.Since(start)
		}
		valid := took("color#: red;", 0)
		for declaration, warnings := range map[string]int{"color#: red !ie;": many, "color: red !ie;": 1} {
			if wrong := took(declaration, warnings); wrong > 20*valid {
				t.Errorf("%s took %v, and without a warning %v", name+declaration, wrong, valid)
			} else {
				t.Logf("%s took %v, and without a warning %v", name+declaration, wrong, valid)
			}
		}
	}
}
