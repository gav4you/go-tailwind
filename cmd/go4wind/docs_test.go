package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

// inDocs returns the code in the documentation that is in the language lang and
// has part in it.
func inDocs(t *testing.T, lang, part string) string {
	t.Helper()
	pages, err := filepath.Glob("../../docs/*.md")
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile("(?s)\n```" + lang + "\n(.*?\n)```\n")
	for _, page := range append(pages, "../../README.md") {
		for _, code := range block.FindAllStringSubmatch(read(t, page), -1) {
			if strings.Contains(code[1], part) {
				return code[1]
			}
		}
	}
	t.Fatalf("the documentation has no code in %s with %q", lang, part)
	return ""
}

// read returns the text of a file, without the line ends of Windows.
func read(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(text), "\r\n", "\n")
}

// goMod is the go.mod of a new project that has go4wind as a tool.
func goMod(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return "module app\n\ngo 1.24\n\ntool github.com/gav4you/go4wind/cmd/go4wind\n\nrequire github.com/gav4you/go4wind v0.0.0\n\n" +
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

// wordsOf splits a command as a shell does, where some of them are in quotes.
func wordsOf(command string) (words []string) {
	for _, word := range regexp.MustCompile(`"[^"]*"|\S+`).FindAllString(command, -1) {
		words = append(words, strings.Trim(word, `"`))
	}
	return words
}

// TestDocs makes a new project with the Go code in the documentation, and builds it
// with both versions of Tailwind. The generator, the command and the server for
// development all have to give the same stylesheet, also with a vendor folder.
func TestDocs(t *testing.T) {
	with := func(part string) string { return inDocs(t, "go", part) }
	variable, lines, _ := strings.Cut(with(`go4windhttp.New("/static/"`), "\n\n")
	// Go's router ends the app at the start when two routes don't go together.
	// Many apps have this one.
	app := strings.Replace(with("styles := go4windhttp.New("), "// ...", `mux.HandleFunc("GET /", http.NotFound)
	folder(mux)`, 1)
	project := files{
		"go.mod":                  goMod(t),
		"templates/index.html":    `<body class="p-4 md:flex"><p class="card">`,
		"internal/gencss/main.go": with("go4wind.Write("),
		"generate.go":             "package main\n\n" + with("//go:generate go run ./internal/gencss"),
		"main.go": `package main

import (
	"net/http"

	"github.com/gav4you/go4wind/go4windhttp"
)

` + app,
		"folder.go": `package main

import (
	"embed"
	"net/http"

	"github.com/gav4you/go4wind/go4windhttp"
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

// TestDocsInApp runs the two pieces of code in the documentation that build a
// stylesheet inside an app.
func TestDocsInApp(t *testing.T) {
	styles, build, _ := strings.Cut(inDocs(t, "go", "var styles embed.FS"), "\n\n")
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

	"github.com/gav4you/go4wind/go4wind"
)

` + inDocs(t, "go", "func stylesheet() (string, error)") + styles + `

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

// TestDocsDeploy runs the commands in the Dockerfiles and in the GitHub workflow of
// the documentation, without Docker and GitHub.
func TestDocsDeploy(t *testing.T) {
	programs := t.TempDir()
	// run starts the commands of a line in dir. A Dockerfile puts the programs into /.
	run := func(t *testing.T, dir, line string) {
		for part := range strings.SplitSeq(line, " && ") {
			words := strings.Fields(part)
			if i := slices.Index(words, "-o"); i >= 0 && words[i+1][0] == '/' {
				words[i+1] = filepath.Join(programs, words[i+1]+".exe")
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
	for name, tt := range map[string]struct{ lines, command string }{
		"Dockerfile": {inDocs(t, "dockerfile", "-o /app"), "RUN "},
		"workflow":   {inDocs(t, "yaml", "- run: "), "- run: "},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for path, text := range (files{
				"go.mod":               goMod(t),
				"input.css":            `@import "tailwindcss";`,
				"templates/index.html": `<body class="p-4 md:flex">`,
				"main.go":              "package main\n\nimport _ \"embed\"\n\n//go:embed static/app.css\nvar css string\n\nfunc main() { println(css) }\n",
			}) {
				save(t, filepath.Join(dir, path), text)
			}
			for line := range strings.Lines(tt.lines) {
				_, line, _ = strings.Cut(strings.TrimSpace(line), tt.command)
				run(t, dir, line)
			}
			css, err := os.ReadFile(filepath.Join(dir, "static", "app.css"))
			if err != nil || !strings.Contains(string(css), `.md\:flex{display:flex}`) {
				t.Errorf("err %v, the stylesheet is\n%s", err, css)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(programs, "app.exe")); err != nil {
		t.Error("the Dockerfile builds no program:", err)
	}

	// Of that for a front end, the stage without Node, which has only go.mod
	dir := t.TempDir()
	save(t, filepath.Join(dir, "go.mod"), goMod(t))
	lines, _, _ := strings.Cut(inDocs(t, "dockerfile", "npm run build"), "\nFROM node:")
	_, line, _ := strings.Cut(lines, "\nRUN ")
	run(t, dir, line)
	output(t, dir, nil, filepath.Join(programs, "go4wind.exe"), "-version")
}

// TestDocsAssistants runs the commands in the text for AI assistants, and the test
// of a finished stylesheet, which has to have the same options. Tailwind 4 also
// looks for class names in the text, and has to find none.
func TestDocsAssistants(t *testing.T) {
	text := inDocs(t, "md", "go tool go4wind")
	commands := regexp.MustCompile("go tool go4wind (check )?-[^`\n]+").FindAllString(text, -1)
	if len(commands) != 3 || !strings.HasSuffix(commands[2], " -diff") {
		t.Fatalf("the text has the commands %q; want one that builds, one that checks and one that compares", commands)
	}
	dir := t.TempDir()
	run := func(command string) {
		words := wordsOf(command)
		output(t, dir, nil, words[0], words[1:]...)
	}
	for path, text := range (files{
		"go.mod":               goMod(t),
		"input.css":            `@import "tailwindcss";`,
		"templates/index.html": `<body class="p-4 md:flex">`,
		"stylesheet_test.go": `package app

import (
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

` + inDocs(t, "go", "func TestStylesheet("),
	}) {
		save(t, filepath.Join(dir, path), text)
	}
	for _, command := range commands {
		run(command)
	}
	run("go test .")
	for _, about := range []string{"docs", "theme", `find "padding: 18px"`} {
		if about = "go tool go4wind " + about; !strings.Contains(text, "`"+about+"`") {
			t.Errorf("the text doesn't name %s", about)
		}
		run(about)
	}
	save(t, filepath.Join(dir, "AGENTS.md"), text)
	run(commands[2]) // fails if the stylesheet would be another one now
}

// TestDocsSkill puts the skill for AI assistants into a project as the documentation says, and runs
// the commands that it has.
func TestDocsSkill(t *testing.T) {
	dir := t.TempDir()
	for path, text := range (files{
		"go.mod":               goMod(t),
		"input.css":            `@import "tailwindcss";`,
		"templates/index.html": `<body class="p-4 md:flex">`,
	}) {
		save(t, filepath.Join(dir, path), text)
	}
	run := func(command string) string {
		words := wordsOf(command)
		return output(t, dir, nil, words[0], words[1:]...)
	}
	lines := regexp.MustCompile(`(?m)^    (go tool go4wind docs skill -o (\S+))`).FindAllStringSubmatch(read(t, "../../docs/assistants.md"), -1)
	if len(lines) != 2 {
		t.Fatalf("the documentation has the commands %q; want two", lines)
	}
	var skill string
	for _, line := range lines {
		run(line[1])
		if skill = read(t, filepath.Join(dir, line[2])); !strings.HasPrefix(skill, "---\nname: go4wind\n") {
			t.Errorf("%s wrote %.99q", line[1], skill)
		}
	}
	commands := regexp.MustCompile("go tool go4wind [^`\n#]+(#\\S+)?").FindAllString(skill, -1)
	if len(commands) != 9 {
		t.Errorf("the skill has the commands %q", commands)
	}
	for _, command := range commands {
		run(command)
	}
	if css := read(t, filepath.Join(dir, "static/app.css")); !strings.Contains(css, ".md\\:flex") {
		t.Errorf("the commands wrote the stylesheet %.99q", css)
	}

	// What the skill says about a project that has go4wind, or gets it
	line := regexp.MustCompile("if `go.mod` has the line `([^`]+)`").FindStringSubmatch(skill)
	if line == nil || !strings.Contains(goMod(t), "\n"+line[1]+"\n") {
		t.Errorf("the go.mod of a project hasn't the line %q", line)
	}
	add := regexp.MustCompile("run `(go get -tool [^`]+)`").FindStringSubmatch(skill)
	if add == nil || !strings.Contains(read(t, "../../README.md"), "\n    "+add[1]+"\n") {
		t.Errorf("the README hasn't the command %q", add)
	}
}

// TestDocsAssistantServer starts the server for AI assistants as the files for them say.
func TestDocsAssistantServer(t *testing.T) {
	type server struct {
		Command string
		Args    []string
	}
	var claude struct{ MCPServers map[string]server }
	var code struct{ Servers map[string]server }
	for part, to := range map[string]any{`"mcpServers"`: &claude, `"servers"`: &code} {
		if err := json.Unmarshal([]byte(inDocs(t, "json", part)), to); err != nil {
			t.Fatal(err)
		}
	}
	s := claude.MCPServers["go4wind"]
	command := strings.Join(append([]string{s.Command}, s.Args...), " ")
	if other := code.Servers["go4wind"]; command != strings.Join(append([]string{other.Command}, other.Args...), " ") {
		t.Errorf("the files start %q and %q", s, other)
	}
	var args []string
	for _, arg := range s.Args {
		args = append(args, strconv.Quote(arg))
	}
	if got, want := inDocs(t, "toml", "[mcp_servers.go4wind]"), "[mcp_servers.go4wind]\ncommand = "+strconv.Quote(s.Command)+"\nargs = ["+strings.Join(args, ", ")+"]\n"; got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
	if text := read(t, "../../docs/assistants.md"); !strings.Contains(text, "\n    claude mcp add --scope project go4wind -- "+command+"\n") {
		t.Errorf("the line for Claude Code doesn't end with %q", command)
	}

	dir := t.TempDir()
	save(t, filepath.Join(dir, "go.mod"), goMod(t))
	save(t, filepath.Join(dir, "input.css"), "@import \"tailwindcss\";\n@theme { --color-brand: #123456; }")
	cmd := exec.Command(s.Command, s.Args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	cmd.Stdin = strings.NewReader(`{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-11-25", "capabilities": {}, "clientInfo": {"name": "test", "version": "1"}}}
{"jsonrpc": "2.0", "method": "notifications/initialized"}
{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": {"name": "explain_classes", "arguments": {"classes": ["bg-brand"]}}}
{"jsonrpc": "2.0", "id": 3, "method": "tools/list"}
`)
	out, err := cmd.Output()
	if err != nil || !strings.Contains(string(out), "background-color: #123456") {
		t.Errorf("%v\n%s", err, out)
	}
	tools := regexp.MustCompile(`"name":"(\w+)","(?:title|description)"`).FindAllStringSubmatch(string(out), -1)
	if len(tools) != 4 {
		t.Errorf("the server has the questions %q", tools)
	}
	for _, tool := range tools {
		if name := "`" + tool[1] + "`"; !strings.Contains(read(t, "../../docs/assistants.md"), "\n| "+name+" | ") || !strings.Contains(read(t, "../../skills/go4wind/SKILL.md"), name) {
			t.Errorf("the documentation or the skill doesn't name the question %s", name)
		}
	}
}

// TestDocsCommand asks the command for all pages, in the order of the README, and for all
// of their parts, by the names that GitHub gives them.
func TestDocsCommand(t *testing.T) {
	run := func(names ...string) string {
		out, err := command(context.Background(), t.TempDir(), append([]string{"docs"}, names...)...).CombinedOutput()
		if err != nil {
			t.Errorf("%v\n%s", err, out)
		}
		return string(out)
	}
	list, all := run(), run("all")
	files, err := filepath.Glob("../../docs/*.md")
	if err != nil {
		t.Fatal(err)
	}
	readme := read(t, "../../README.md")
	rows := regexp.MustCompile(`(?m)^\| \[(.+?)\]\(docs/(.+?)\.md\) \|`).FindAllStringSubmatch(readme, -1)
	if len(rows) != len(files) {
		t.Errorf("the README has %d pages, and docs has %d", len(rows), len(files))
	}
	var parts []string
	last := 0
	for _, row := range rows {
		page := read(t, "../../docs/"+row[2]+".md")
		title, text, _ := strings.Cut(page, "\n")
		if at := strings.Index(list, "\n\n"+row[2]+": "+strings.TrimPrefix(title, "# ")+"\n"); at < last {
			t.Errorf("the page %s is not in its place in the list", row[2])
		} else {
			last = at
		}
		_, text, _ = strings.Cut(text, "(../README.md#documentation)\n")
		if end := text[strings.LastIndex(strings.TrimSpace(text), "\n"):]; !strings.Contains(all, "\n\n"+title+"\n") || !strings.Contains(end, "](") && !strings.Contains(all, end) {
			t.Errorf("the page %s is not in the text with all pages", row[2])
		}
		for part := range anchors(page) {
			parts = append(parts, row[2]+"#"+part)
		}
	}
	run(parts...) // fails if there is none with that name
	if line := "    go get -tool github.com/gav4you/go4wind/cmd/go4wind@latest\n"; !strings.Contains(all, line) || !strings.Contains(readme, line) {
		t.Errorf("the README and the text with all pages don't both have %q", line)
	}
}

// TestDocsBaseStyles builds with the config that keeps Tailwind's base styles in a part of
// the page.
func TestDocsBaseStyles(t *testing.T) {
	dir := t.TempDir()
	for path, text := range (files{
		"tailwind.config.js": inDocs(t, "js", "preflight.css"),
		"input.css":          "@tailwind base;\n@tailwind utilities;",
		"views/index.html":   `<main class="app p-4">`,
	}) {
		save(t, filepath.Join(dir, path), text)
	}
	res, err := go4wind.Build(go4wind.Options{Dir: dir, Input: filepath.Join(dir, "input.css")})
	if err != nil {
		t.Fatal(err)
	}
	css := string(res.CSS)
	for _, want := range []string{".app h1,\n", ".app ::before,\n", ".app {\n", ".p-4 {\n"} {
		if !strings.Contains(css, want) {
			t.Errorf("the stylesheet lacks %q", want)
		}
	}
	if all := regexp.MustCompile(`(?m)^\s*(html|:host|body|h1)\b.*[,{]$`).FindString(css); all != "" {
		t.Errorf("a base style is for the whole page: %q", all)
	}
}
