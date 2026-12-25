package go4wind_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/tailwind"
)

func ExampleBuild_tailwind4() {
	folder, err := os.MkdirTemp("", "")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(folder)
	css := filepath.Join(folder, "app.css")
	os.WriteFile(css, []byte(`
		@layer theme, utilities;
		@import "tailwindcss/theme" layer(theme);
		@import "tailwindcss/utilities" layer(utilities);
		@theme { --color-brand: #663399; }
	`), 0o644)
	os.WriteFile(filepath.Join(folder, "page.templ"), []byte(`
		templ page() {
			<p class={ "mt-2", templ.KV("text-brand", true) }>Hello</p>
		}
	`), 0o644)

	res, err := go4wind.Build(go4wind.Options{Dir: folder, Input: css})
	if err != nil {
		panic(err)
	}
	fmt.Print(res.CSS)
	// Output:
	// /*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */
	// @layer theme, utilities;
	// @layer theme {
	//   :root, :host {
	//     --spacing: 0.25rem;
	//     --color-brand: #663399;
	//   }
	// }
	// @layer utilities {
	//   .mt-2 {
	//     margin-top: calc(var(--spacing) * 2);
	//   }
	//   .text-brand {
	//     color: var(--color-brand);
	//   }
	// }
}

// readProject writes the files of a project in testdata/tailwind4/projects to a
// new folder, and returns it with the options for the build and what npm
// @tailwindcss/cli makes of the project: want.css, or the file error. See
// reference/tailwind4/make-cli-fixtures.mjs.
func readProject(t *testing.T, path string) (folder string, options go4wind.Options, want map[string]string) {
	t.Helper()
	content, err := os.ReadFile(path)
	must(t, err)
	text := strings.ReplaceAll(string(content), "\r\n", "\n")
	starts := regexp.MustCompile(`(?m)^-- (.+) --\n`).FindAllStringSubmatchIndex(text, -1)
	folder, err = filepath.EvalSymlinks(t.TempDir()) // messages have it like this
	must(t, err)
	want = map[string]string{}
	for i, at := range starts {
		end := len(text)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		name, content := text[at[2]:at[3]], text[at[1]:end]
		if name == "want.css" || name == "error" {
			want[name] = content
			continue
		}
		file := filepath.Join(folder, name)
		must(t, os.MkdirAll(filepath.Dir(file), 0o755))
		must(t, os.WriteFile(file, []byte(content), 0o644))
	}

	options.Dir = folder
	for _, line := range strings.Split(text[:starts[0][0]], "\n") {
		if dir, ok := strings.CutPrefix(line, "dir: "); ok {
			options.Dir = filepath.Join(folder, dir)
		}
		if input, ok := strings.CutPrefix(line, "input: "); ok {
			options.Input = filepath.Join(folder, input)
		}
		options.Minify = options.Minify || line == "flag: --minify"
		options.Optimize = options.Optimize || line == "flag: --optimize"
	}
	return folder, options, want
}

func TestTailwind4Projects(t *testing.T) {
	paths, err := filepath.Glob("../testdata/tailwind4/projects/*.txtar")
	must(t, err)
	if len(paths) == 0 {
		t.Fatal("no projects")
	}
	for _, path := range paths {
		t.Run(strings.TrimSuffix(filepath.Base(path), ".txtar"), func(t *testing.T) {
			folder, options, want := readProject(t, path)
			if options.Input == "" {
				options.Version = 4
			}
			res, err := go4wind.Build(options)
			if err != nil {
				got := filepath.ToSlash(strings.ReplaceAll(err.Error(), folder, "/ROOT")) + "\n"
				// TestApplyReasons and TestMissingPackages have the rest
				got = regexp.MustCompile("(unknown utility class `[^`]+`)\\. .*|(Can't resolve '[^']+' in '[^']+'): .*").ReplaceAllString(got, "$1$2")
				// npm's command says only for a mistake in the syntax where it is
				place := regexp.MustCompile(`^/ROOT/\S+\.css:\d+:\d+: `).FindString(got)
				if place == "" || got != want["error"] && got != place+want["error"] {
					t.Errorf("error: %swant:  %s", got, want["error"])
				}
				return
			}
			if res.CSS != want["want.css"] {
				t.Errorf("wrong CSS:\n%s\n%s", res.CSS, want["error"])
			}
		})
	}
}

// TestTailwind4Pipelines: what npm @tailwindcss/postcss makes of these projects, and
// Next.js of that (reference/tailwind4/make-postcss-fixtures.mjs).
func TestTailwind4Pipelines(t *testing.T) {
	var recorded struct {
		Pipelines []struct{ Project, PostCSS, Next string }
	}
	go4wind.ReadRecorded(t, "pipelines", &recorded)
	if len(recorded.Pipelines) == 0 {
		t.Fatal("no projects")
	}
	for _, want := range recorded.Pipelines {
		t.Run(strings.TrimSuffix(want.Project, ".txtar"), func(t *testing.T) {
			_, options, _ := readProject(t, "../testdata/tailwind4/projects/"+want.Project)
			options.Minify, options.Optimize = false, false
			input, err := os.ReadFile(options.Input)
			must(t, err)
			for pipeline, css := range map[go4wind.Pipeline]string{go4wind.PostCSS: want.PostCSS, go4wind.Next: want.Next} {
				options.Pipeline = pipeline
				for _, options.InputCSS = range []string{"", string(input)} {
					res, err := go4wind.Build(options)
					must(t, err)
					// PostCSS keeps the empty lines at the end of the input CSS
					if strings.TrimSpace(res.CSS) != strings.TrimSpace(css) {
						t.Errorf("wrong CSS for %s:\n%s\nwant\n%s", pipeline, res.CSS, css)
					}
				}
			}
		})
	}
}

// The comparison of whole maps with npm's is in package tailwind4.
func TestSourceMap(t *testing.T) {
	folder, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	input, output := filepath.Join(folder, "app.css"), filepath.Join(folder, "out.css")
	must(t, os.WriteFile(input, []byte("@import 'tailwindcss/utilities';\n@import './b.css';"), 0o644))
	must(t, os.WriteFile(filepath.Join(folder, "b.css"), []byte("\n.b { color: red; }"), 0o644))
	o := go4wind.Options{Version: 4, Input: input, SourceMap: true, Candidates: []string{"flex"}}
	res, err := go4wind.Build(o)
	must(t, err)
	var sourceMap struct {
		Sources  []string
		Mappings string
	}
	must(t, json.Unmarshal([]byte(res.SourceMap), &sourceMap))
	if want := []string{"tailwindcss/utilities.css", filepath.Join(folder, "b.css")}; !slices.Equal(sourceMap.Sources, want) || sourceMap.Mappings != ";AAAA,MAAmB;EAAnB,aAAmB;;ACCnB,GAAG;EAAE,UAAU" {
		t.Errorf("%s\nwant files %s", res.SourceMap, want)
	}
	must(t, go4wind.Write(o, output))
	css, err := os.ReadFile(output)
	must(t, err)
	if want := res.CSS + "\n/*# sourceMappingURL=data:application/json;base64,"; string(css) != res.WithSourceMap() || !strings.HasPrefix(string(css), want) {
		t.Errorf("Write: %s", css)
	}
	for _, o := range []go4wind.Options{{Version: 4, Input: input}, {Version: 3, SourceMap: true}} {
		if res, err := go4wind.Build(o); err != nil || res.SourceMap != "" || res.WithSourceMap() != res.CSS {
			t.Errorf("%+v: %v, %s", o, err, res.SourceMap)
		}
	}

	// Each step after Tailwind itself keeps the places where rules start
	const minified, optimized = ";AAAA,mBCCA", ";AAAA;;;;ACCA"
	for _, test := range []struct {
		options go4wind.Options
		want    string
	}{
		{go4wind.Options{Minify: true}, minified},
		{go4wind.Options{Optimize: true}, optimized},
		{go4wind.Options{Browsers: []string{"chrome 100"}}, optimized},
		{go4wind.Options{Minify: true, Browsers: []string{"chrome 100"}}, minified},
		{go4wind.Options{Pipeline: go4wind.Next}, minified},
		{go4wind.Options{Pipeline: go4wind.Next, Optimize: true, Minify: true}, minified},
	} {
		o := test.options
		o.Version, o.Input, o.SourceMap, o.Candidates = 4, input, true, []string{"flex"}
		later, err := go4wind.Build(o)
		must(t, err)
		if want := strings.Replace(res.SourceMap, sourceMap.Mappings, test.want, 1); later.SourceMap != want {
			t.Errorf("%+v: %s\n%s\nwant %s", test.options, later.CSS, later.SourceMap, want)
		}
	}
}

func TestSourceFolder(t *testing.T) {
	folder := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(folder, "src/views"), 0o755))
	must(t, os.WriteFile(filepath.Join(folder, "src/file"), nil, 0o644))
	input := filepath.Join(folder, "app.css")
	for source, exists := range map[string]bool{
		"src":                               true,
		"./src/views/":                      true,
		"src/file":                          false,
		"src/missing":                       false,
		"src/views/*.a":                     true,
		"src/vie*/a":                        true,
		"src/no/*.a":                        false,
		"*.a":                               true,
		"{src,no}/*.a":                      true,
		"no/{a,b}":                          false,
		filepath.ToSlash(folder) + "/src/*": true,
		filepath.ToSlash(folder) + "/no/*":  false,
	} {
		must(t, os.WriteFile(input, []byte(`@import "tailwindcss" source("`+source+`");`), 0o644))
		_, err := go4wind.Build(go4wind.Options{Input: input})
		want := ""
		if !exists {
			want = input + ":1:1: The `source(" + source + ")` does not exist or is not a directory."
		}
		if got := fmt.Sprint(err); exists != (err == nil) || !exists && got != want {
			t.Errorf("%s: %s, want %s", source, got, want)
		}
	}

	must(t, os.WriteFile(input, []byte(`@import "tailwindcss"; @source "./src/{a";`), 0o644))
	if _, err := go4wind.Build(go4wind.Options{Input: input}); err == nil || !strings.Contains(err.Error(), "a `{` without a `}`") {
		t.Errorf("with a pattern that is not valid: %v", err)
	}
}

// Options that are for the other version of Tailwind must not go unnoticed. Those
// that its own command takes without a word give only a warning.
func TestTailwind4Options(t *testing.T) {
	folder := t.TempDir()
	file := func(name, content string) string {
		path := filepath.Join(folder, name)
		must(t, os.WriteFile(path, []byte(content), 0o644))
		return path
	}
	input, input3 := file("app.css", `@import "tailwindcss";`), file("app3.css", `@tailwind base;`)
	config := file("tailwind.config.js", `module.exports = { content: ["*.html"] }`)
	withConfig := file("config.css", `@import "tailwindcss"; @config "./tailwind.config.js";`)
	for _, test := range []struct {
		err, warning string
		options      go4wind.Options
	}{
		{"Config", "", go4wind.Options{Version: 4, Config: tailwind.NewObj()}},
		{"Plugins", "", go4wind.Options{Input: input, Plugins: []string{"@tailwindcss/typography"}}},
		{"", config + " is not used", go4wind.Options{Input: input, ConfigPath: config}},
		{"", "nowhere.js is not used", go4wind.Options{Input: withConfig, ConfigPath: "nowhere.js"}},
		{"", "", go4wind.Options{Input: withConfig, ConfigPath: config}},
		{"", "content globs are not used", go4wind.Options{Input: input, Content: go4wind.TemplContent}},
		{"", "no autoprefixer", go4wind.Options{Input: input, NoAutoprefixer: true}},
		{"", "only Tailwind 4 has it", go4wind.Options{Input: input3, ConfigPath: config, Optimize: true}},
		{"", "only Tailwind 4 has them", go4wind.Options{Input: input3, ConfigPath: config, SourceMap: true}},
		{"", "", go4wind.Options{Input: input, SourceMap: true, Minify: true}},
		{"", "", go4wind.Options{Input: input, SourceMap: true, Pipeline: go4wind.Next}},
		{"", "", go4wind.Options{Input: input, SourceMap: true, Pipeline: go4wind.PostCSS}},
		{"", "", go4wind.Options{Input: input, SourceMap: true}},
	} {
		res, err := go4wind.Build(test.options)
		if test.err == "" {
			must(t, err)
		} else if err == nil || !strings.Contains(err.Error(), test.err) {
			t.Errorf("%+v: %v", test.options, err)
		}
		if got := strings.Join(res.Warnings, "\n"); (got == "") != (test.warning == "") || !strings.Contains(got, test.warning) {
			t.Errorf("%+v: warnings %q, want %q", test.options, got, test.warning)
		}
	}
	// The stylesheet names the config, and has it by its real path
	if link := filepath.Join(t.TempDir(), "link"); os.Symlink(folder, link) == nil {
		res, err := go4wind.Build(go4wind.Options{Input: filepath.Join(link, "config.css"), ConfigPath: filepath.Join(link, "tailwind.config.js")})
		must(t, err)
		if len(res.Warnings) > 0 {
			t.Errorf("a linked folder: %s", res.Warnings)
		}
	}
	res, err := go4wind.Build(go4wind.Options{Version: 4, Pipeline: go4wind.CLI, Candidates: []string{"flex", "nope"}})
	must(t, err)
	if !strings.Contains(res.CSS, ".flex {") || res.Files != nil || res.Candidates != 2 {
		t.Errorf("%d candidates and files %v", res.Candidates, res.Files)
	}
}

// The minifier loses CSS that is not valid. Tailwind's command shows that part of the
// output, and go4wind says where it is in the project.
func TestLeftOut(t *testing.T) {
	folder := t.TempDir()
	file := func(name, content string) string {
		name = filepath.Join(folder, name)
		must(t, os.WriteFile(name, []byte(content), 0o644))
		return name
	}
	input := file("app.css", `@import "tailwindcss";
@import "./fonts.css" layer(base);
@theme static { --color-a: var(...); }
@layer components {
	.a { @apply flex; color: var(...); }
}
[data-theme=90s] { --color-b: red; }
@utility b { color: var(...); }
`)
	file("fonts.css", `/* ä */ @media print { a { @font-face { src: url(a); } @font-face { src: url(b); } } }`)
	page := file("app.html", `<p class="b top-[var(...)]">`)
	want := []string{
		"app.css:3:17: left out `--color-a: var(...)`, because it is not valid CSS, and with it the declarations before it: --font-sans, --font-mono and 2 more",
		"app.css:8:14: left out `color: var(...)`, because it is not valid CSS",
		"fonts.css:1:28: left out `@font-face`, because it is not valid there (and 1 more like it in this file)",
		"app.css:5:20: left out `color: var(...)`, because it is not valid CSS, and with it the declarations before it: display",
		"app.css:7:1: left out `[data-theme=90s]`, because this selector is not valid",
	}
	for _, o := range []go4wind.Options{{Minify: true}, {Optimize: true}, {Browsers: []string{"chrome 99"}}, {}} {
		if !o.Minify && !o.Optimize && o.Browsers == nil {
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
			var got []string
			for _, w := range res.Warnings {
				name, rest, _ := strings.Cut(w, ".css:")
				got = append(got, path.Base(filepath.ToSlash(name))+".css:"+rest)
			}
			if !slices.Equal(got, want) {
				t.Errorf("%+v, %s:\ngot  %q\nwant %q", o, text, got, want)
			}
		}
		if css[0] != css[1] || css[1] == css[2] {
			t.Errorf("%+v: the second text should give the same stylesheet as the first, and the third another one", o)
		}
	}
	res, err := go4wind.BuildText(go4wind.TextOptions{CSS: `@import "tailwindcss"; a { color: red; top: var(...) }`, Content: []string{"flex"}, Minify: true})
	must(t, err)
	if want := []string{"input.css:1:40: left out `top: var(...)`, because it is not valid CSS, and with it the declarations before it: color"}; !slices.Equal(res.Warnings, want) {
		t.Errorf("BuildText: warnings %q, want %q", res.Warnings, want)
	}
	// Nothing in it is Tailwind's
	res, err = go4wind.BuildText(go4wind.TextOptions{CSS: `a { color: red } b,, i { color: red }`, Content: []string{"flex"}, Minify: true})
	must(t, err)
	if want := []string{"input.css:1:18: left out `b,, i`, because this selector is not valid"}; !slices.Equal(res.Warnings, want) {
		t.Errorf("a plain stylesheet: warnings %q, want %q", res.Warnings, want)
	}
	// The rules of class names have the place of this @tailwind
	res, err = go4wind.BuildText(go4wind.TextOptions{CSS: `@tailwind utilities;`, Content: []string{"top-[var(...)]"}, Minify: true})
	must(t, err)
	if res.Candidates != 1 || res.Warnings != nil {
		t.Errorf("BuildText: %d class names and the warnings %q, want 1 and none", res.Candidates, res.Warnings)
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
	files := fstest.MapFS{"b.css": {Data: []byte("/* ä */ a:is(b:not(i) { color: red }")}, "c.css": {Data: []byte("a { color: red }")}}
	for _, c := range []struct {
		css  string
		want []string
	}{
		{"@import \"tailwindcss\";\n" + plain, []string{"input.css:3:8: Missing closing ), so this rule and all that comes after it in the file are not in the stylesheet"}},
		{`@import "tailwindcss"; @import "./b.css"; @import "./b.css" layer(b); @import "./c.css"; b { color: blue }`,
			[]string{"b.css:1:13: Missing closing ), so this rule and all that comes after it in the file are not in the stylesheet"}},
		{plain, nil}, // it stays as it is
	} {
		for _, minify := range []bool{false, true} {
			res, err := go4wind.BuildText(go4wind.TextOptions{CSS: c.css, FS: files, Content: []string{"flex"}, Minify: minify})
			must(t, err)
			want := c.want
			if want == nil {
				if !minify && res.CSS != plain {
					t.Errorf("a plain stylesheet has changed: %q", res.CSS)
				} else if minify {
					want = []string{"input.css:2:1: left out `@media (width >= 640px { b { color: red } }`, because it is not valid there"}
				}
			}
			if !slices.Equal(res.Warnings, want) {
				t.Errorf("%s, minify %v:\ngot  %q\nwant %q", c.css, minify, res.Warnings, want)
			}
		}
	}
}

// A program that is built in the folder of the project is not a file to scan.
func TestProgramIsNotScanned(t *testing.T) {
	program, err := os.Executable()
	must(t, err)
	folder := filepath.Dir(program)
	page := filepath.Join(folder, "page.html")
	must(t, os.WriteFile(page, []byte("flex"), 0o644))
	defer os.Remove(page)
	res, err := go4wind.Build(go4wind.Options{Version: 4, Dir: folder})
	must(t, err)
	if !slices.ContainsFunc(res.Files, func(file string) bool { return filepath.Base(file) == "page.html" }) {
		t.Errorf("page.html is not in %v", res.Files)
	}
	if slices.ContainsFunc(res.Files, func(file string) bool { return filepath.Base(file) == filepath.Base(program) }) {
		t.Errorf("it scanned %s", program)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
