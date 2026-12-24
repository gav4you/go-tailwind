package gotw_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gav4you/go4wind/gotw"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

func ExampleBuildText() {
	pages := []string{`<h1 class="mt-2 text-brand">Welcome</h1>`} // from a database, for example

	res, err := gotw.BuildText(gotw.TextOptions{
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
`

var textPages = []string{
	`<p class="flex wide:p-4 tab-4"><a class='btn dark:text-brand prose'>`,
	`before:content-['</style>'] [--a:</STYLE>] text-[13px] test`,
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
	for _, o := range []gotw.TextOptions{{}, {CSS: textCSS}, {CSS: textCSS, Minify: true}, {CSS: textCSS, Optimize: true}} {
		css := `@import "tailwindcss";`
		if o.CSS != "" {
			css = strings.Replace(textCSS, "source(none)", "", 1)
		}
		must(t, os.WriteFile(input, []byte(css), 0o644))
		want, err := gotw.Build(gotw.Options{Dir: folder, Input: input, Minify: o.Minify, Optimize: o.Optimize})
		must(t, err)
		if n := strings.Count(strings.ToLower(want.CSS), "</style"); n < 2 {
			t.Fatalf("the CSS from files has %d ends of a style element:\n%s", n, want.CSS)
		}
		// The slash after a backslash is only a slash in CSS
		want.CSS = regexp.MustCompile(`(?i)</style`).ReplaceAllStringFunc(want.CSS, func(end string) string { return `<\` + end[1:] })

		o.Content = textPages
		res, err := gotw.BuildText(o)
		must(t, err)
		if res.CSS != want.CSS {
			t.Errorf("%+v:\n%s\nwant\n%s", o, res.CSS, want.CSS)
		}
		if res.Candidates != want.Candidates || res.Version != 4 || res.Files != nil || res.SourceMap != "" || res.Warnings != nil {
			t.Errorf("%+v: %d candidates, version %d, files %v, warnings %q, want %d candidates", o, res.Candidates, res.Version, res.Files, res.Warnings, want.Candidates)
		}
	}
}

func TestBuildTextErrors(t *testing.T) {
	const noFiles = ", because BuildText reads no files"
	plugins := ". The plugins that are written in Go are " + strings.Join(tailwind4.PluginNames(), ", ")
	for _, test := range []struct{ css, err, warnings string }{
		{css: ""},
		{css: "a { b: c }"},
		{css: "@tailwind utilities;"},
		{css: "@tailwind base; @tailwind utilities;", err: "gotw: the stylesheet is for Tailwind 3, because it has @tailwind base, and BuildText is only for Tailwind 4"},
		{css: "@import 'tailwindcss/base';", err: `gotw: the stylesheet is for Tailwind 3, because it has @import "tailwindcss/base", and BuildText is only for Tailwind 4`},
		{css: ".a {\n  @apply nothing; }", err: "input.css:2:10: Cannot apply unknown utility class `nothing`. Are you using CSS modules or similar and missing `@reference`? https://tailwindcss.com/docs/functions-and-directives#reference-directive"},
		{css: ".a { b: c", err: "input.css:1:1: Missing closing } at .a"},

		{css: "\n@import './a.css';", err: `input.css:2:1: Cannot import "./a.css"` + noFiles},
		{css: "@reference 'tailwindcss/a';", err: `input.css:1:1: Cannot import "tailwindcss/a"` + noFiles},
		{css: "@import 'file:///a.css';", err: `input.css:1:1: Cannot import "file:///a.css"` + noFiles},
		{css: "@import 'https://a.b/c.css'; @import url(a.css); @reference 'tailwindcss/theme.css';"}, // the browser does the first two
		{css: "@config './a.js';", err: `input.css:1:1: Cannot load the config "./a.js"` + noFiles},
		{css: "@plugin './a.js';", err: `input.css:1:1: Cannot load the plugin "./a.js"` + noFiles + plugins},
		{css: "@plugin 'flowbite/plugin';", err: `input.css:1:1: Cannot load the plugin "flowbite/plugin"` + noFiles + plugins},
		{css: "@plugin './daisyui.mjs';", warnings: "go4wind uses its own port of daisyUI 5.8.3 in place of ./daisyui.mjs."},

		{css: "@import 'tailwindcss' source('./a'); @source '../b/*.html'; @source not './c'; @source inline('p-1');",
			warnings: `source("./a") has no effect` + noFiles + `|@source "../b/*.html" has no effect` + noFiles},
	} {
		res, err := gotw.BuildText(gotw.TextOptions{CSS: test.css, Content: []string{"flex"}})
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
	if folder := os.Getenv("GOTW_TEST_FOLDER"); folder != "" {
		for _, name := range []string{"./a.css", "a.css", "./a", folder + "/a.css", "ui", "./daisyui.mjs", "./a.js", folder + "/a.js", "./a.json"} {
			for _, rule := range []string{"@import %q;", "@reference %q;", "@plugin %q;", "@config %q;", "@import 'tailwindcss' source(%q);", "@source %q;"} {
				css := textCSS + fmt.Sprintf(rule, filepath.ToSlash(name))
				if strings.HasPrefix(rule, "@import") {
					css = fmt.Sprintf(rule, filepath.ToSlash(name)) + textCSS
				}
				gotw.BuildText(gotw.TextOptions{CSS: css, Content: append(textPages, "b"), Minify: true})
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
	cmd.Dir, cmd.Env = folder, append(os.Environ(), "GOTW_TEST_FOLDER="+folder)
	if out, err := cmd.CombinedOutput(); err != nil || !bytes.HasPrefix(out, []byte("PASS")) {
		t.Fatalf("%v: %s", err, out)
	}
	log, err := os.ReadFile(file)
	must(t, err)
	if !bytes.Contains(log, []byte("getenv GOTW_TEST_FOLDER\n")) {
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
	for name, test := range map[string]struct{ css, page, err string }{
		"rules":     {css: strings.Repeat("a{", deep), err: "nested more than 1000 levels deep"},
		"value":     {css: "a { b: " + strings.Repeat("(", deep) + strings.Repeat(")", deep) + " }", err: "nested more than 1000 levels deep"},
		"selector":  {css: strings.Repeat(":is(", deep) + "a" + strings.Repeat(")", deep) + " { b: c }", err: "nested more than 1000 levels deep"},
		"utilities": {css: double(40), page: "u40", err: "too large"},
		"sizes":     {css: "@tailwind utilities; @utility a-* {" + strings.Repeat("b: --value(integer);", 3000) + "}", page: numbered("a-%d ", 3000), err: "too large"},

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
				res, err := gotw.BuildText(gotw.TextOptions{CSS: css, Content: []string{test.page, "flex"}, Minify: minify})
				if (err != nil) != (test.err != "") || err != nil && !strings.Contains(err.Error(), test.err) {
					t.Errorf("minify %t: error %.300v, want %q", minify, err, test.err)
				}
				if len(res.CSS) > 10_000_000 {
					t.Errorf("minify %t: %d bytes of CSS", minify, len(res.CSS))
				}
			}
		})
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
	var options []gotw.TextOptions
	for i := range 12 {
		o := gotw.TextOptions{CSS: textCSS, Content: slices.Concat(textPages, []string{fmt.Sprintf("p-%d btn-primary", i+20)}), Minify: i%2 == 0}
		if i%3 == 0 {
			o.CSS = strings.Replace(o.CSS, "#663399", fmt.Sprintf("#66339%d", i%10), 1)
		}
		if i%4 == 0 {
			o.CSS += "@apply" // an error
		}
		options = append(options, o)
	}
	build := func(o gotw.TextOptions) string {
		res, err := gotw.BuildText(o)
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
