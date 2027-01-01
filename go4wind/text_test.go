package go4wind_test

import (
	"bytes"
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

func ExampleBuildText() {
	pages := []string{`<h1 class="mt-2 text-brand">Welcome</h1>`} // from a database, for example

	res, err := go4wind.BuildText(go4wind.TextOptions{
		CSS: `
			@import "tailwindcss/theme" layer(theme);
			@import "tailwindcss/utilities" layer(utilities);
			@theme { --color-brand: #663399; }
		`,
		Content: pages,
	})
	if err != nil {
		panic(err)
	}
	fmt.Print(res.CSS)
	// Output:
	// /*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */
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

// The input CSS and what it imports can be files in the program.
func ExampleBuildText_embedded() {
	styles := filesIn(map[string]string{ // or an embed.FS, with //go:embed css
		"css/input.css":   `@import "tailwindcss/utilities"; @import "./buttons.css";`,
		"css/buttons.css": `.button { @apply underline; }`,
	})

	res, err := go4wind.BuildText(go4wind.TextOptions{
		CSS:     `@import "./css/input.css";`,
		FS:      styles,
		Content: []string{`<p class="flex">`},
	})
	if err != nil {
		panic(err)
	}
	fmt.Print(res.CSS)
	// Output:
	// /*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */
	// .flex {
	//   display: flex;
	// }
	// .button {
	//   text-decoration-line: underline;
	// }
}

func filesIn(texts map[string]string) fstest.MapFS {
	files := fstest.MapFS{}
	for name, text := range texts {
		files[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return files
}

// textCSS has some of everything that a stylesheet for BuildText can have.
const textCSS = `@import "tailwindcss" source(none);
@plugin "@tailwindcss/typography";
@plugin "daisyui" { themes: light --default; }
@plugin "test-plugin" { size: 3px; }
@theme { --color-brand: #663399; --breakpoint-wide: 100rem; }
@utility tab-* { tab-size: --value(integer); }
@custom-variant dark (&:where(.dark, .dark *));
@source inline("underline");
.own { color: var(--color-red-500); @apply p-3 hover:italic; }
.ends::after { content: '</style>'; --a: '</STYLE>'; }
`

var textPages = []string{
	`<p class="flex wide:p-4 tab-4"><a class='btn dark:text-brand prose'>`,
	`before:content-['</style>'] [--a:</STYLE>] text-[13px] test`, // the first two are left out
	"",
}

func init() {
	tailwind4.RegisterPlugin("test-plugin", func(options *tailwind.Obj) (*tailwind.PluginDef, error) {
		size, _ := options.Get("size")
		return &tailwind.PluginDef{Handler: func(api *tailwind.PluginAPI) {
			api.AddUtilities(tailwind.NewObj(".test", tailwind.NewObj("margin", size)), nil)
		}}, nil
	})
}

// TestBuildText compares it with a build from files.
func TestBuildText(t *testing.T) {
	folder := t.TempDir()
	for i, page := range textPages {
		must(t, os.WriteFile(filepath.Join(folder, fmt.Sprint(i, ".html")), []byte(page), 0o644))
	}
	input := filepath.Join(folder, "app.css")
	for _, o := range []go4wind.TextOptions{{}, {CSS: textCSS}, {CSS: textCSS, Minify: true}, {CSS: textCSS, Optimize: true}} {
		css := `@import "tailwindcss";`
		if o.CSS != "" {
			css = strings.Replace(textCSS, "source(none)", "", 1)
		}
		must(t, os.WriteFile(input, []byte(css), 0o644))
		want, err := go4wind.Build(go4wind.Options{Dir: folder, Input: input, Minify: o.Minify, Optimize: o.Optimize})
		must(t, err)
		ends := 2 * strings.Count(css, ".ends")
		if n := strings.Count(strings.ToLower(want.CSS), "</style"); n != ends {
			t.Fatalf("the CSS from files has %d ends of a style element, want %d:\n%s", n, ends, want.CSS)
		}
		// The slash after a backslash is only a slash in CSS
		want.CSS = regexp.MustCompile(`(?i)</style`).ReplaceAllStringFunc(want.CSS, func(end string) string { return `<\` + end[1:] })

		o.Content = textPages
		res, err := go4wind.BuildText(o)
		must(t, err)
		if res.CSS != want.CSS {
			t.Errorf("%+v:\n%s\nwant\n%s", o, res.CSS, want.CSS)
		}
		if res.Candidates != want.Candidates || res.Version != 4 || res.Files != nil || res.SourceMap != "" || res.Warnings != nil {
			t.Errorf("%+v: %d candidates, version %d, files %v, warnings %q, want %d candidates", o, res.Candidates, res.Version, res.Files, res.Warnings, want.Candidates)
		}
	}
}

// TestBuildTextImports compares imports from an FS with those from files.
func TestBuildTextImports(t *testing.T) {
	texts := map[string]string{
		"web/css/app.css": `@import "tailwindcss";
			@import "./parts/buttons.css" layer(components);
			@import "../theme" theme(static);
			@import './print.css' print;
			@import "./parts";
			.own { background: url(./own.png); @apply button-like tab-3; }`,
		"web/css/parts/buttons.css": `@import "../../more.css"; .button { @apply px-4 text-brand; }`,
		"web/css/parts/index.css":   `@reference "./none.css"; @utility button-like { @apply underline; }`,
		"web/css/parts/none.css":    `.none { color: red; }`,
		"web/css/print.css":         `a::after { content: attr(href); }`,
		"web/more.css":              `.more { color: var(--color-more); } /* var(--color-blue-500) */`,
		"web/theme.css":             `@theme { --color-brand: var(--color-red-500); --color-more: red; } @utility tab-* { tab-size: --value(integer); }`,
		"web/other.css":             `.other { color: red; }`,
	}
	const page = `<p class="text-brand button flex mt-[3px]">`
	folder := t.TempDir()
	for name, text := range texts {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(folder, name)), 0o755))
		must(t, os.WriteFile(filepath.Join(folder, name), []byte(text), 0o644))
	}
	must(t, os.WriteFile(filepath.Join(folder, "web/page.html"), []byte(page), 0o644))

	for _, minify := range []bool{false, true} {
		want, err := go4wind.Build(go4wind.Options{Dir: filepath.Join(folder, "web"), Input: filepath.Join(folder, "web/css/app.css"), Minify: minify})
		must(t, err)
		for _, part := range []string{".button", "underline", "tab-size", "attr(href)", ".more", "--color-blue-500"} {
			if !strings.Contains(want.CSS, part) {
				t.Errorf("no %s in the CSS from files:\n%s", part, want.CSS)
			}
		}

		log := &openLog{FS: filesIn(texts)}
		res, err := go4wind.BuildText(go4wind.TextOptions{CSS: `@import "./web/css/app.css";`, FS: log, Content: []string{page}, Minify: minify})
		must(t, err)
		if res.CSS != want.CSS || res.Warnings != nil {
			t.Errorf("minify %t:\n%s\nwant\n%s\nwarnings %q", minify, res.CSS, want.CSS, res.Warnings)
		}
		slices.Sort(log.names)
		if got, want := strings.Join(log.names, " "), "web/css/app.css web/css/parts web/css/parts.css web/css/parts/buttons.css "+
			"web/css/parts/index.css web/css/parts/none.css web/css/print.css web/more.css web/theme web/theme.css"; got != want {
			t.Errorf("it opened %s, want %s", got, want)
		}
	}
}

// openLog records the files that somebody opens.
type openLog struct {
	fs.FS
	names []string
}

func (l *openLog) Open(name string) (fs.File, error) {
	l.names = append(l.names, name)
	return l.FS.Open(name)
}

func TestBuildTextImportErrors(t *testing.T) {
	files := filesIn(map[string]string{
		"css/apply.css":   "a {\n  @apply nothing; }",
		"css/open.css":    "a {",
		"css/round.css":   "@import './round2';",
		"css/round2.css":  "@import '../css/round.css';",
		"css/old.css":     "@tailwind base;",
		"css/config.css":  "@config './a.js';",
		"css/sources.css": "@source './*.html';",
		"css/deep.css":    "\n@import './missing.css';",
		"a.js":            "module.exports = {}",
	})
	for _, test := range []struct{ css, err, warnings string }{
		{css: "@import './css/apply.css';", err: "css/apply.css:2:10: Cannot apply unknown utility class `nothing`. Are you using CSS modules or similar and missing `@reference`? https://tailwindcss.com/docs/functions-and-directives#reference-directive"},
		{css: "@import './css/open.css';", err: "css/open.css:1:1: Missing closing } at a"},
		{css: "@import './css/round.css';", err: "css/round.css:1:1: Exceeded maximum recursion depth while resolving `./round2` in `css`)"},
		{css: "@import './css/old';", err: `input.css:1:1: Cannot import "./css/old", because it is for Tailwind 3: it has @tailwind base`},
		{css: "@import './css/config.css';", err: `css/config.css:1:1: Cannot load the config "./a.js", because BuildText reads no JavaScript`},
		{css: "@import './css/sources.css';", warnings: `@source "./*.html" has no effect, because BuildText looks for class names only in Content`},
		{css: "@import './css/deep.css';", err: `css/deep.css:2:1: Cannot import "./missing.css": open css/missing.css: file does not exist`},
		{css: "@import './css';", err: `input.css:1:1: Cannot import "./css": read css: invalid argument`},
		{css: "@import './';", err: `input.css:1:1: Cannot import "./": read .: invalid argument`},
		{css: "@import '../a.css';", err: `input.css:1:1: Cannot import "../a.css", because it is outside of TextOptions.FS`},
		{css: "@import './css/../../css/apply.css';", err: `input.css:1:1: Cannot import "./css/../../css/apply.css", because it is outside of TextOptions.FS`},
		{css: "@import 'css/apply.css';", err: `input.css:1:1: Cannot import "css/apply.css", because BuildText only has go4wind's own stylesheets and the packages tailwindcss, shadcn and tw-animate-css. The name of a file starts with ./ or ../`},
		{css: "@import '/css/apply.css';", err: `input.css:1:1: Cannot import "/css/apply.css", because BuildText only has go4wind's own stylesheets and the packages tailwindcss, shadcn and tw-animate-css. The name of a file starts with ./ or ../`},
	} {
		res, err := go4wind.BuildText(go4wind.TextOptions{CSS: test.css, FS: files})
		if got := fmt.Sprint(err); err == nil && test.err != "" || err != nil && got != test.err {
			t.Errorf("%s\nerror %v, want %s", test.css, err, test.err)
		}
		if got := strings.Join(res.Warnings, "|"); got != test.warnings {
			t.Errorf("%s\nwarnings %s, want %s", test.css, got, test.warnings)
		}
	}
}

func TestBuildTextErrors(t *testing.T) {
	const noFiles = ", because TextOptions.FS is not set"
	const noPackage = ", because BuildText only has go4wind's own stylesheets and the packages tailwindcss, shadcn and tw-animate-css. The name of a file starts with ./ or ../"
	const noScript = ", because BuildText reads no JavaScript"
	const noSearch = ", because BuildText looks for class names only in Content"
	plugins := ". The plugins that are written in Go are " + strings.Join(tailwind4.PluginNames(), ", ")
	for _, test := range []struct{ css, err, warnings string }{
		{css: ""},
		{css: "a { b: c }"},
		{css: "@tailwind utilities;"},
		{css: "@tailwind base; @tailwind utilities;", err: "go4wind: the stylesheet is for Tailwind 3, because it has @tailwind base, and BuildText is only for Tailwind 4"},
		{css: "@import 'tailwindcss/base';", err: `go4wind: the stylesheet is for Tailwind 3, because it has @import "tailwindcss/base", and BuildText is only for Tailwind 4`},
		{css: ".a {\n  @apply nothing; }", err: "input.css:2:10: Cannot apply unknown utility class `nothing`. Are you using CSS modules or similar and missing `@reference`? https://tailwindcss.com/docs/functions-and-directives#reference-directive"},
		{css: ".a { b: c", err: "input.css:1:1: Missing closing } at .a"},

		{css: "\n@import './a.css';", err: `input.css:2:1: Cannot import "./a.css"` + noFiles},
		{css: "@reference 'tailwindcss/a';", err: `input.css:1:1: Cannot import "tailwindcss/a"` + noPackage},
		{css: "@import 'file:///a.css';", err: `input.css:1:1: Cannot import "file:///a.css"` + noPackage},
		{css: "@import 'https://a.b/c.css'; @import url(a.css); @reference 'tailwindcss/theme.css';"}, // the browser does the first two
		{css: "@config './a.js';", err: `input.css:1:1: Cannot load the config "./a.js"` + noScript},
		{css: "@plugin './a.js';", err: `input.css:1:1: Cannot load the plugin "./a.js"` + noScript + plugins},
		{css: "@plugin 'flowbite/plugin';", err: `input.css:1:1: Cannot load the plugin "flowbite/plugin"` + noScript + plugins},
		{css: "@plugin './daisyui.mjs';", warnings: "go4wind uses its own port of daisyUI 5.8.3 in place of ./daisyui.mjs."},

		{css: "@import 'tailwindcss' source('./a'); @source '../b/*.html'; @source not './c'; @source inline('p-1');",
			warnings: `source("./a") has no effect` + noSearch + `|@source "../b/*.html" has no effect` + noSearch},
	} {
		res, err := go4wind.BuildText(go4wind.TextOptions{CSS: test.css, Content: []string{"flex"}})
		if got := fmt.Sprint(err); err == nil && test.err != "" || err != nil && got != test.err {
			t.Errorf("%s\nerror %v, want %s", test.css, err, test.err)
		}
		if err != nil && (res.CSS != "" || res.Version != 4) {
			t.Errorf("%s\nwith an error it returns %+v", test.css, res)
		}
		if got := strings.Join(res.Warnings, "|"); got != test.warnings {
			t.Errorf("%s\nwarnings %s, want %s", test.css, got, test.warnings)
		}
	}
}

// TestBuildTextReadsNoFiles starts this test program again, where it only builds
// from texts, with names of files that are there. A log for the go command, which
// has to know what the result of a test depends on, says what the program opened or
// looked at.
func TestBuildTextReadsNoFiles(t *testing.T) {
	t.Parallel()
	if folder := os.Getenv("GO4WIND_TEST_FOLDER"); folder != "" {
		for _, name := range []string{"./a.css", "a.css", "./a", folder + "/a.css", "ui", "./daisyui.mjs", "./a.js", folder + "/a.js", "./a.json"} {
			for _, rule := range []string{"@import %q;", "@reference %q;", "@plugin %q;", "@config %q;", "@import 'tailwindcss' source(%q);", "@source %q;"} {
				css := textCSS + fmt.Sprintf(rule, filepath.ToSlash(name))
				if strings.HasPrefix(rule, "@import") {
					css = fmt.Sprintf(rule, filepath.ToSlash(name)) + textCSS
				}
				for _, files := range []fs.FS{nil, filesIn(map[string]string{"b.css": "a {}", "b/a.css": "a {}"})} {
					go4wind.BuildText(go4wind.TextOptions{CSS: css, FS: files, Content: append(textPages, "b"), Minify: true})
				}
			}
		}
		return
	}

	folder := t.TempDir()
	for name, text := range map[string]string{
		"a.css": "b {}", "a.js": "module.exports = {}", "a.json": "{}", "a.html": "flex", "daisyui.mjs": "/** 🌼",
		"go.mod": "module a", "package.json": "{}", "node_modules/ui/index.css": "a {}", "node_modules/ui/index.js": "",
	} {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(folder, name)), 0o755))
		must(t, os.WriteFile(filepath.Join(folder, name), []byte(text), 0o644))
	}
	program, err := os.Executable()
	must(t, err)
	file := filepath.Join(t.TempDir(), "log")
	cmd := exec.Command(program, "-test.run=^TestBuildTextReadsNoFiles$", "-test.testlogfile="+file)
	cmd.Dir, cmd.Env = folder, append(os.Environ(), "GO4WIND_TEST_FOLDER="+folder)
	if out, err := cmd.CombinedOutput(); err != nil || !bytes.HasPrefix(out, []byte("PASS")) {
		t.Fatalf("%v: %s", err, out)
	}
	log, err := os.ReadFile(file)
	must(t, err)
	if !bytes.Contains(log, []byte("getenv GO4WIND_TEST_FOLDER\n")) {
		t.Fatalf("not a log of what the program did: %s", log)
	}
	for line := range strings.Lines(string(log)) {
		if strings.HasPrefix(line, "open ") || strings.HasPrefix(line, "stat ") {
			t.Errorf("the program did this: %s", line)
		}
	}
}

// TestBuildTextLimits has texts that somebody could write to stop an app. Package
// tailwind4 tests its limits with many more.
func TestBuildTextLimits(t *testing.T) {
	double := func(times int) string {
		var css strings.Builder
		css.WriteString("@import 'tailwindcss/utilities'; @utility u0 { color: red }")
		for i := range times {
			fmt.Fprintf(&css, "@utility u%d { &:hover { @apply u%d; } &:focus { @apply u%[2]d; } }", i+1, i)
		}
		return css.String()
	}
	const deep = 1_000_000
	files := filesIn(map[string]string{
		"many.css":     strings.Repeat("a { b: c }", 10_000),
		"comments.css": "/*" + strings.Repeat("a b ", 250_000) + "*/",
		"deep.css":     strings.Repeat("a{", deep),
	})
	for name, test := range map[string]struct {
		css, page, err string
		errMinify      string // if there is no other
	}{
		"rules":     {css: strings.Repeat("a{", deep), err: "nested more than 1000 levels deep"},
		"value":     {css: "a { b: " + strings.Repeat("(", deep) + strings.Repeat(")", deep) + " }", err: "nested more than 1000 levels deep"},
		"selector":  {css: strings.Repeat(":is(", deep) + "a" + strings.Repeat(")", deep) + " { b: c }", err: "nested more than 1000 levels deep"},
		"utilities": {css: double(40), page: "u40", err: "too large"},
		"imports":   {css: strings.Repeat("@import './many.css';", 5000), err: "too large"},
		"comments":  {css: strings.Repeat("@import './comments.css';", 5000), err: "too large"},
		"import":    {css: "@import './deep.css';", err: "nested more than 1000 levels deep"},
		"sizes":     {css: "@tailwind utilities; @utility a-* {" + strings.Repeat("b: --value(integer);", 3000) + "}", page: numbered("a-%d ", 3000), err: "too large"},

		"variants, nested": {css: "a {" + strings.Repeat("@variant not-hover { b { ", 40) + "c: d" + strings.Repeat("}}", 40) + "}", err: "too large"},

		"long value":     {css: "@tailwind utilities; @utility u { b: " + strings.Repeat("a ", 10_000) + "}" + numbered(".a%d { @apply u }", 300), errMinify: "too large to minify"},
		"rules, doubled": {css: "a {" + strings.Repeat("& & {", 30) + "b: c" + strings.Repeat("}", 30) + "}", errMinify: "more than 3 MB"},
		"lists, copied":  {css: "@media print {" + strings.Repeat("a, b::-moz-c {", 30) + "top: 0" + strings.Repeat("}", 30) + "}" + strings.Repeat("@media print { d { top: 0 } }", 3), errMinify: "more than 500000 copies"},

		"class":          {page: "[&" + strings.Repeat(":not(", deep) + "a" + strings.Repeat(")", deep) + "]:flex"},
		"class, open":    {page: "w-[" + strings.Repeat("calc(", deep)},
		"variants":       {page: strings.Repeat("hover:", deep) + "flex"},
		"tags":           {page: strings.Repeat("<p class='flex'>", deep/10)},
		"invalid UTF-8":  {css: "a::before { content: '\xff\xfe' }", page: "content-['\xff']"},
		"zero bytes":     {css: "a { b: '\x00' }\x00", page: "\x00flex\x00"},
		"classes":        {page: numbered("p-%d ", 20_000)},
		"nested, closed": {css: strings.Repeat("a{", 900) + "b:c" + strings.Repeat("}", 900)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			css := test.css
			if css == "" {
				css = "@tailwind utilities;"
			}
			for _, minify := range []bool{false, true} {
				res, err := go4wind.BuildText(go4wind.TextOptions{CSS: css, FS: files, Content: []string{test.page, "flex"}, Minify: minify})
				want := test.err
				if minify {
					want = cmp.Or(want, test.errMinify)
				}
				if (err != nil) != (want != "") || err != nil && !strings.Contains(err.Error(), want) {
					t.Errorf("minify %t: error %.300v, want %q", minify, err, want)
				}
				if len(res.CSS) > 10_000_000 {
					t.Errorf("minify %t: %d bytes of CSS", minify, len(res.CSS))
				}
			}
		})
	}
}

// TestManyWarnings: to find its line, each of these read the whole stylesheet again at
// first, which took 8 seconds.
func TestManyWarnings(t *testing.T) {
	const many = 10_000
	folder := t.TempDir()
	for name, build := range map[string]func(css string) (go4wind.Result, error){
		"a text": func(css string) (go4wind.Result, error) {
			return go4wind.BuildText(go4wind.TextOptions{CSS: css, Minify: true})
		},
		"Tailwind 3, for Next.js": func(css string) (go4wind.Result, error) {
			return go4wind.Build(go4wind.Options{Dir: folder, InputCSS: "@tailwind base;" + css, Content: []string{"*.html"}, Pipeline: go4wind.Next})
		},
	} {
		took := func(declaration string, warnings int) time.Duration {
			start := time.Now()
			res, err := build("a {" + numbered(declaration, many) + "}")
			if err != nil || len(res.Warnings) != warnings {
				t.Fatalf("%s, %s: %d warnings, want %d, error %v", name, declaration, len(res.Warnings), warnings, err)
			}
			return time.Since(start)
		}
		valid := took("color%d: red;", 0)
		if wrong := took("color%d: red !ie;", many); wrong > 20*valid {
			t.Errorf("%s took %v, and without a warning %v", name, wrong, valid)
		}
	}
}

// numbered repeats a text with the numbers from 1.
func numbered(format string, times int) string {
	var b strings.Builder
	for i := range times {
		fmt.Fprintf(&b, format, i+1)
	}
	return b.String()
}

// TestBuildTextAtOnce: any number of builds can run at the same time.
func TestBuildTextAtOnce(t *testing.T) {
	var options []go4wind.TextOptions
	for i := range 12 {
		o := go4wind.TextOptions{CSS: textCSS, Content: slices.Concat(textPages, []string{fmt.Sprintf("p-%d btn-primary", i+20)}), Minify: i%2 == 0}
		if i%3 == 0 {
			o.CSS = strings.Replace(o.CSS, "#663399", fmt.Sprintf("#66339%d", i%10), 1)
		}
		if i%4 == 0 {
			o.CSS += "@apply" // an error
		}
		options = append(options, o)
	}
	build := func(o go4wind.TextOptions) string {
		res, err := go4wind.BuildText(o)
		return fmt.Sprint(res, err)
	}
	var want []string
	for _, o := range options {
		want = append(want, build(o))
	}
	var wait sync.WaitGroup
	for i, o := range options {
		for range 3 {
			wait.Add(1)
			go func() {
				defer wait.Done()
				if got := build(o); got != want[i] {
					t.Errorf("%+v: got\n%s\nand alone\n%s", o, got, want[i])
				}
			}()
		}
	}
	wait.Wait()
}
