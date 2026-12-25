package go4windjs_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/evanw/esbuild/pkg/api"
	"github.com/gav4you/go4wind/go4wind"
)

// This is in docs/front-ends.md.
var stylesheets = api.Plugin{Name: "go4wind", Setup: func(build api.PluginBuild) {
	build.OnLoad(api.OnLoadOptions{Filter: `app\.css$`}, func(file api.OnLoadArgs) (api.OnLoadResult, error) {
		res, err := go4wind.Build(go4wind.Options{Dir: "web", Input: file.Path, Pipeline: go4wind.PostCSS})
		return api.OnLoadResult{Contents: &res.CSS, Loader: api.LoaderCSS, WatchFiles: append(res.Inputs, res.Files...)}, err
	})
}}

// TestEsbuild builds a front end with esbuild and this plugin, and edits it while
// esbuild watches the files.
func TestEsbuild(t *testing.T) {
	source, err := os.ReadFile("esbuild_test.go")
	if err != nil {
		t.Fatal(err)
	}
	docs, err := os.ReadFile("../docs/front-ends.md") // not there in the module's own files
	_, code, _ := strings.Cut(strings.ReplaceAll(string(docs), "\r\n", "\n"), "\n```go\nvar stylesheets")
	code, _, _ = strings.Cut(code, "\n```\n")
	if err == nil && (code == "" || !strings.Contains(strings.ReplaceAll(string(source), "\r\n", "\n"), "\nvar stylesheets"+code+"\n")) {
		t.Errorf("docs/front-ends.md has other code:\n%s", code)
	}

	for name, project := range map[string]map[string]string{
		"Tailwind 4": {"web/css/app.css": "@import 'tailwindcss';\n@import './fonts/font.css';\n@theme { --color-brand: red }\n"},
		"Tailwind 3": {"web/css/app.css": "@import './fonts/font.css';\n@tailwind utilities;\n", "web/tailwind.config.js": "module.exports = { content: ['app.tsx', 'button.tsx'], theme: { colors: { brand: 'red' } } }"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			write := func(name, text string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for name, text := range project {
				write(name, text)
			}
			const font = "@font-face { font-family: F; src: url(./f.woff2) }\n"
			write("web/css/fonts/font.css", font)
			write("web/css/fonts/f.woff2", "a font")
			write("web/app.tsx", "import './css/app.css'\nimport { Button } from './button'\nconsole.log(<Button />)\n")
			write("web/button.tsx", "export const Button = () => <button className=\"hover:bg-brand\">Go</button>\n")

			results := make(chan api.BuildResult, 10)
			ctx, contextErr := api.Context(api.BuildOptions{
				EntryPoints: []string{"web/app.tsx"}, Outdir: "static", Bundle: true, Write: true,
				JSX: api.JSXAutomatic, External: []string{"react/*"}, Loader: map[string]api.Loader{".woff2": api.LoaderFile},
				Plugins: []api.Plugin{stylesheets, {Name: "results", Setup: func(build api.PluginBuild) {
					build.OnEnd(func(res *api.BuildResult) (api.OnEndResult, error) {
						results <- *res
						return api.OnEndResult{}, nil
					})
				}}},
			})
			if contextErr != nil {
				t.Fatal(contextErr)
			}
			defer ctx.Dispose()
			if err := ctx.Watch(api.WatchOptions{}); err != nil {
				t.Fatal(err)
			}
		steps:
			for _, step := range []struct{ file, text, css, err string }{
				{"", "", `.hover\:bg-brand`, ""},
				{"web/button.tsx", "export const Button = () => <button className=\"text-brand\">Go</button>\n", ".text-brand {", ""},
				{"web/css/fonts/font.css", font + ".b { color: red }\n", "\n.b {", ""},
				{"web/css/app.css", project["web/css/app.css"] + ".a { @apply nothing }\n", "", "nothing"},
				{"web/css/app.css", project["web/css/app.css"] + ".a { @apply p-4 }\n", ".a {\n  padding:", ""},
			} {
				if step.file != "" {
					write(step.file, step.text)
				}
				// esbuild can see a file that is half written, and builds once more then
				for last, end := "none", time.After(20*time.Second); ; {
					select {
					case res := <-results:
						css, _ := os.ReadFile("static/app.css")
						if step.err != "" && len(res.Errors) == 1 && strings.Contains(res.Errors[0].Text, step.err) ||
							step.err == "" && len(res.Errors) == 0 && strings.Contains(string(css), step.css) && strings.Contains(string(css), `src: url("./f-`) {
							continue steps
						}
						last = fmt.Sprintf("errors %v, and the CSS\n%s", res.Errors, css)
					case <-end:
						t.Fatalf("after an edit of %q there is no %q%q. The last build had %s", step.file, step.css, step.err, last)
					}
				}
			}
		})
	}
}
