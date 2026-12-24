package gotw_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go-tailwind/gotw"
	"github.com/gav4you/go-tailwind/tailwind"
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

	res, err := gotw.Build(gotw.Options{Dir: folder, Input: css})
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
func readProject(t *testing.T, path string) (folder string, options gotw.Options, want map[string]string) {
	t.Helper()
	content, err := os.ReadFile(path)
	must(t, err)
	text := strings.ReplaceAll(string(content), "\r\n", "\n")
	starts := regexp.MustCompile(`(?m)^-- (.+) --\n`).FindAllStringSubmatchIndex(text, -1)
	folder = t.TempDir()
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
			res, err := gotw.Build(options)
			if err != nil {
				got := filepath.ToSlash(strings.ReplaceAll(err.Error(), folder, "/ROOT")) + "\n"
				if got != want["error"] {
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

func TestVersion(t *testing.T) {
	folder := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(folder, "node_modules/ui"), 0o755))
	for name, content := range map[string]string{
		"node_modules/ui/index.css": `@theme { --color-a: red; }`,
		"circle.css":                strings.Repeat(`@import "./circle.css"; `, 9),
		"tailwind.config.json":      `{ "prefix": "x-" }`, // Tailwind 4 leaves it aside
	} {
		must(t, os.WriteFile(filepath.Join(folder, name), []byte(content), 0o644))
	}
	input := filepath.Join(folder, "app.css")
	build := func(css string, options gotw.Options) string {
		must(t, os.WriteFile(input, []byte(css), 0o644))
		options.Dir, options.Input, options.Candidates = folder, input, []string{"flex", "x-flex"}
		res, err := gotw.Build(options)
		switch {
		case err != nil:
			return err.Error()
		case strings.HasPrefix(res.CSS, "/*! tailwindcss v4.3.5 "):
			return "4"
		default:
			return "3"
		}
	}

	for css, want := range map[string]string{
		`@import "tailwindcss";`:                                                "4",
		`@import 'tailwindcss/theme.css' layer(theme);`:                         "4",
		"@import\n\"tailwindcss/preflight\";":                                   "4",
		"@tailwind utilities; @theme { --color-a: red }":                        "4",
		"@tailwind utilities; @utility a { color: red }":                        "4",
		`@import "tailwindcss/utilities" source(none);`:                         "4",
		"@tailwind utilities source(none);":                                     "4",
		`@import "ui"; @tailwind utilities;`:                                    "4",
		`@import "./circle.css"; @tailwind utilities; .a { b: source(c) }`:      "3",
		`@tailwind utilities;`:                                                  "3",
		`@import "tailwindcss/utilities";`:                                      "3",
		`/* @import "tailwindcss"; */ @tailwind base;`:                          "3",
		`@import "./circle.css"; @tailwind utilities; @variants hover { a {} }`: "3",
	} {
		if got := build(css, gotw.Options{}); got != want {
			t.Errorf("%s: %s, want %s", css, got, want)
		}
	}

	config := "../testdata/default-resolved-config.json"
	for _, test := range []struct {
		css     string
		options gotw.Options
		want    string
	}{
		{"@tailwind utilities; @theme {}", gotw.Options{ConfigPath: config}, "3"},
		{"@tailwind utilities; @theme {}", gotw.Options{Config: tailwind.NewObj()}, "3"},
		{"@tailwind utilities; @theme {}", gotw.Options{Version: 3}, "3"},
		{"@tailwind utilities;", gotw.Options{ConfigPath: config, Version: 3}, "3"},
		{"@tailwind utilities;", gotw.Options{Version: 4}, "4"},
		{"", gotw.Options{Version: 5}, "gotw: Version must be 3 or 4, not 5"},
	} {
		if got := build(test.css, test.options); got != test.want {
			t.Errorf("%s with %+v: %s, want %s", test.css, test.options, got, test.want)
		}
	}

	for _, version := range []int{0, 3, 4} {
		if _, err := gotw.Build(gotw.Options{Version: version, Input: filepath.Join(folder, "missing.css")}); !os.IsNotExist(err) {
			t.Errorf("without a file: %v", err)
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
		_, err := gotw.Build(gotw.Options{Input: input})
		want := ""
		if !exists {
			want = "The `source(" + source + ")` does not exist or is not a directory."
		}
		if got := fmt.Sprint(err); exists != (err == nil) || !exists && got != want {
			t.Errorf("%s: %s, want %s", source, got, want)
		}
	}

	must(t, os.WriteFile(input, []byte(`@import "tailwindcss"; @source "./src/{a";`), 0o644))
	if _, err := gotw.Build(gotw.Options{Input: input}); err == nil || !strings.Contains(err.Error(), "a `{` without a `}`") {
		t.Errorf("with a pattern that is not valid: %v", err)
	}
}

// Options that are for Tailwind 3 must not go unnoticed.
func TestTailwind4Options(t *testing.T) {
	input := filepath.Join(t.TempDir(), "app.css")
	must(t, os.WriteFile(input, []byte(`@import "tailwindcss";`), 0o644))
	for _, test := range []struct {
		want    string
		options gotw.Options
	}{
		{"ConfigPath", gotw.Options{Version: 4, ConfigPath: "tailwind.config.js"}},
		{"Config", gotw.Options{Version: 4, Config: tailwind.NewObj()}},
		{"Plugins", gotw.Options{Input: input, Plugins: []string{"@tailwindcss/typography"}}},
		{"Content", gotw.Options{Input: input, Content: gotw.TemplContent}},
		{"pipeline next", gotw.Options{Input: input, Pipeline: gotw.Next}},
		{"pipeline postcss", gotw.Options{Version: 4, Pipeline: gotw.PostCSS}},
	} {
		if _, err := gotw.Build(test.options); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%+v: %v", test.options, err)
		}
	}
	res, err := gotw.Build(gotw.Options{Version: 4, Pipeline: gotw.CLI, NoAutoprefixer: true, Candidates: []string{"flex", "nope"}})
	must(t, err)
	if !strings.Contains(res.CSS, ".flex {") || res.Files != nil || res.Candidates != 2 {
		t.Errorf("%d candidates and files %v", res.Candidates, res.Files)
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
	res, err := gotw.Build(gotw.Options{Version: 4, Dir: folder})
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
