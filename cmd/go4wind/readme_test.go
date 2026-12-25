package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestReadme makes a new project with the Go code in the README, and builds it
// with both versions of Tailwind. The generator, the command and the server for
// development all have to give the same stylesheet, also with a vendor folder.
func TestReadme(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(readme), "\r\n", "\n")
	code := regexp.MustCompile("(?s)\n```go\n(.*?\n)```\n").FindAllStringSubmatch(text, -1)
	with := func(part string) string {
		for _, block := range code {
			if strings.Contains(block[1], part) {
				return block[1]
			}
		}
		t.Fatalf("the README has no Go code with %q", part)
		return ""
	}
	// Go's router ends the app at the start when two routes don't go together.
	// Many apps have this one.
	app := strings.Replace(with("go4windhttp.New("), "// ...", `mux.HandleFunc("GET /", http.NotFound)`, 1)
	project := files{
		"go.mod": "module app\n\ngo 1.24\n\ntool github.com/gav4you/go4wind/cmd/go4wind\n\nrequire github.com/gav4you/go4wind v0.0.0\n\n" +
			"replace github.com/gav4you/go4wind => " + strconv.Quote(filepath.ToSlash(root)) + "\n",
		"templates/index.html":    `<body class="p-4 md:flex"><p class="card">`,
		"internal/gencss/main.go": with("go4wind.Write("),
		"generate.go":             "package main\n\n" + with("//go:generate go run ./internal/gencss"),
		"main.go": `package main

import (
	"net/http"

	"github.com/gav4you/go4wind/go4windhttp"
)

` + app,
		"classes_test.go": `package main

import (
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

` + with("func TestClasses("),
		"dev/main.go": `package main

import (
	"context"
	"net/http/httptest"
	"os"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/go4windhttp/go4winddev"
)

func main() {
	ctx := context.Background()
	` + with("go4winddev.New(") + `
	w := httptest.NewRecorder()
	styles.ServeHTTP(w, httptest.NewRequest("GET", styles.Href(), nil))
	os.Stdout.Write(w.Body.Bytes())
}
`,
	}
	for name, own := range map[string]files{
		"Tailwind 3": {
			"input.css":          "@tailwind utilities;\n.card { @apply p-2 }",
			"tailwind.config.js": "module.exports = { content: ['./templates/*.html'] }",
		},
		"Tailwind 4": {
			"input.css": "@import \"tailwindcss\";\n.card { @apply p-2 }",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for _, files := range []files{project, own} {
				for path, text := range files {
					save(t, filepath.Join(dir, path), text)
				}
			}
			run := func(args ...string) string {
				cmd := exec.Command("go", args...)
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "GOWORK=off")
				var stderr strings.Builder
				cmd.Stderr = &stderr
				out, err := cmd.Output()
				if err != nil {
					t.Fatalf("go %s: %v\n%s%s", strings.Join(args, " "), err, out, &stderr)
				}
				return string(out)
			}
			run("generate")
			run("run", ".")
			run("test", ".")
			css := run("run", "./dev")
			if !strings.Contains(css, `.md\:flex{display:flex}`) || !strings.Contains(css, ".card{") {
				t.Errorf("the stylesheet lacks classes:\n%s", css)
			}
			same := func() {
				t.Helper()
				for _, path := range []string{"static/app.css", "app.css"} {
					if got, err := os.ReadFile(filepath.Join(dir, path)); err != nil || string(got) != css {
						t.Errorf("%s is not the stylesheet of the server for development: %v\n%s\nwant\n%s", path, err, got, css)
					}
				}
			}
			same()
			if name == "Tailwind 4" { // finds the files to scan by itself
				run("mod", "vendor")
				run("generate")
				same()
			}
		})
	}
}
