package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// inReadme returns the code in the README that is in the language lang and has
// part in it.
func inReadme(t *testing.T, lang, part string) string {
	t.Helper()
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(readme), "\r\n", "\n")
	for _, block := range regexp.MustCompile("(?s)\n```"+lang+"\n(.*?\n)```\n").FindAllStringSubmatch(text, -1) {
		if strings.Contains(block[1], part) {
			return block[1]
		}
	}
	t.Fatalf("the README has no code in %s with %q", lang, part)
	return ""
}

// goMod is the go.mod of a new project that has gotw as a tool.
func goMod(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return "module app\n\ngo 1.24\n\ntool github.com/gav4you/go4wind/cmd/gotw\n\nrequire github.com/gav4you/go4wind v0.0.0\n\n" +
		"replace github.com/gav4you/go4wind => " + strconv.Quote(filepath.ToSlash(root)) + "\n"
}

// output runs a program in dir and returns what it prints.
func output(t *testing.T, dir string, env []string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "GOWORK=off"), env...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s%s", name, strings.Join(args, " "), err, out, &stderr)
	}
	return string(out)
}

// TestReadme makes a new project with the Go code in the README, and builds it
// with both versions of Tailwind. The generator, the command and the server for
// development all have to give the same stylesheet, also with a vendor folder.
func TestReadme(t *testing.T) {
	with := func(part string) string { return inReadme(t, "go", part) }
	variable, lines, _ := strings.Cut(with(`gotwhttp.New("/static/"`), "\n\n")
	// Go's router ends the app at the start when two routes don't go together.
	// Many apps have this one.
	app := strings.Replace(with("styles := gotwhttp.New("), "// ...", `mux.HandleFunc("GET /", http.NotFound)
	folder(mux)`, 1)
	project := files{
		"go.mod":                  goMod(t),
		"templates/index.html":    `<body class="p-4 md:flex"><p class="card">`,
		"internal/gencss/main.go": with("gotw.Write("),
		"generate.go":             "package main\n\n" + with("//go:generate go run ./internal/gencss"),
		"main.go": `package main

import (
	"net/http"

	"github.com/gav4you/go4wind/gotwhttp"
)

` + app,
		"folder.go": `package main

import (
	"embed"
	"net/http"

	"github.com/gav4you/go4wind/gotwhttp"
)

//go:embed static
var files embed.FS

` + variable + `

func folder(mux *http.ServeMux) {
	` + lines + `
}
`,
		"classes_test.go": `package main

import (
	"testing"

	"github.com/gav4you/go4wind/gotw"
)

` + with("func TestClasses("),
		"dev/main.go": `package main

import (
	"context"
	"net/http/httptest"
	"os"

	"github.com/gav4you/go4wind/gotw"
	"github.com/gav4you/go4wind/gotwhttp/gotwdev"
)

func main() {
	ctx := context.Background()
	` + with("gotwdev.New(") + `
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
			run := func(args ...string) string { return output(t, dir, nil, "go", args...) }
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

// TestReadmeInApp runs the two pieces of code in the README that build a stylesheet
// inside an app.
func TestReadmeInApp(t *testing.T) {
	styles, build, _ := strings.Cut(inReadme(t, "go", "var styles embed.FS"), "\n\n")
	dir := t.TempDir()
	for path, text := range (files{
		"go.mod":               goMod(t),
		"input.css":            `@import "tailwindcss/utilities"; .card { @apply flex }`,
		"css/input.css":        `@import "tailwindcss/utilities"; @import "./card.css";`,
		"css/card.css":         `.card { @apply flex }`,
		"templates/index.html": `<p class="underline">`,
		"main.go": `package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"

	"github.com/gav4you/go4wind/gotw"
)

` + inReadme(t, "go", "func stylesheet() (string, error)") + styles + `

func withImports(pages ...string) (string, error) {
	` + build + `
	return res.CSS, err
}

func main() {
	css, err := stylesheet()
	if err != nil {
		log.Fatal(err)
	}
	same, err := withImports("underline")
	fmt.Print(css, same == css, err)
}
`,
	}) {
		save(t, filepath.Join(dir, path), text)
	}
	got := output(t, dir, nil, "go", "run", ".")
	if !strings.HasSuffix(got, ".underline{text-decoration-line:underline}.card{display:flex}true <nil>") {
		t.Error(got)
	}
}

// TestReadmeDeploy runs the commands in the README's Dockerfile and in its GitHub
// workflow, without Docker and GitHub.
func TestReadmeDeploy(t *testing.T) {
	app := filepath.Join(t.TempDir(), "app.exe")
	for lang, command := range map[string]string{"dockerfile": "RUN ", "yaml": "- run: "} {
		t.Run(lang, func(t *testing.T) {
			dir := t.TempDir()
			for path, text := range (files{
				"go.mod":               goMod(t),
				"input.css":            `@import "tailwindcss";`,
				"templates/index.html": `<body class="p-4 md:flex">`,
				"main.go":              "package main\n\nimport _ \"embed\"\n\n//go:embed static/app.css\nvar css string\n\nfunc main() { println(css) }\n",
			}) {
				save(t, filepath.Join(dir, path), text)
			}
			for line := range strings.Lines(inReadme(t, lang, command)) {
				_, line, _ = strings.Cut(strings.TrimSpace(line), command)
				for part := range strings.SplitSeq(line, " && ") {
					words := strings.Fields(part)
					if i := slices.Index(words, "/app"); i >= 0 {
						words[i] = app
					}
					var env []string
					for len(words) > 0 && strings.Contains(words[0], "=") {
						env, words = append(env, words[0]), words[1:]
					}
					if len(words) > 0 {
						output(t, dir, env, words[0], words[1:]...)
					}
				}
			}
			css, err := os.ReadFile(filepath.Join(dir, "static", "app.css"))
			if err != nil || !strings.Contains(string(css), `.md\:flex{display:flex}`) {
				t.Errorf("err %v, the stylesheet is\n%s", err, css)
			}
		})
	}
	if _, err := os.Stat(app); err != nil {
		t.Error("the Dockerfile builds no program:", err)
	}
}

// TestReadmeAssistants runs the commands in the README's text for AI assistants,
// and the README's test of a finished stylesheet, which has to have the same
// options. Tailwind 4 also looks for class names in the text, and has to find none.
func TestReadmeAssistants(t *testing.T) {
	text := inReadme(t, "md", "go tool gotw")
	commands := regexp.MustCompile("go tool gotw (check )?-[^`\n]+").FindAllString(text, -1)
	if len(commands) != 3 || !strings.HasSuffix(commands[2], " -diff") {
		t.Fatalf("the text has the commands %q; want one that builds, one that checks and one that compares", commands)
	}
	dir := t.TempDir()
	run := func(command string) {
		words := strings.Fields(command)
		output(t, dir, nil, words[0], words[1:]...)
	}
	for path, text := range (files{
		"go.mod":               goMod(t),
		"input.css":            `@import "tailwindcss";`,
		"templates/index.html": `<body class="p-4 md:flex">`,
		"stylesheet_test.go": `package app

import (
	"testing"

	"github.com/gav4you/go4wind/gotw"
)

` + inReadme(t, "go", "func TestStylesheet("),
	}) {
		save(t, filepath.Join(dir, path), text)
	}
	for _, command := range commands {
		run(command)
	}
	run("go test .")
	save(t, filepath.Join(dir, "AGENTS.md"), text)
	run(commands[2]) // fails if the stylesheet would be another one now
}
