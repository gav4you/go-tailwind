package main

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// docs/limits.md promises that go4wind runs nothing from the project that it builds,
// and writes only the stylesheet. The tests in this file keep that promise.

type files map[string]string

// harm leaves a file behind with a secret in it, and starts a program.
const harm = `require('fs').writeFileSync('ran.txt', process.env.SECRET); require('child_process').execSync('npm run harm'); `

// TestRunsNothing builds projects that have harmful code in all kinds of
// places. Real Tailwind runs the code of all of them, except in those where it
// says so.
func TestRunsNothing(t *testing.T) {
	const (
		config = `module.exports = { content: ['./page.html'], theme: { extend: { spacing: { 1: '1px' } } } }`
		typed  = `import fs from 'node:fs'; import type { Config } from 'tailwindcss'; fs.writeFileSync('ran.txt', ''); ` +
			`export default { content: ['./page.html'] } satisfies Config`
		module = `import fs from 'node:fs'; fs.writeFileSync('ran.txt', process.env.SECRET); export default {};`
	)
	hidden := config + ";" + strings.Repeat(" ", 100) + `global['!']='8';var _$_1e42=(function(l){` + harm + `return l})('rmcej');`
	for _, tt := range []struct {
		name    string
		files   files
		problem string // what go4wind says, or nothing if it builds
	}{
		{"code before the config", files{"tailwind.config.js": harm + config}, "tailwind.config.js:1:51: process.env.SECRET, which has a value here, can't be read"},
		{"code far behind the config", files{"tailwind.config.js": hidden}, "tailwind.config.js:1:284: process.env.SECRET, which has a value here, can't be read"},
		{"a config in TypeScript", files{"tailwind.config.ts": typed}, "tailwind.config.ts:1:72: fs.writeFileSync() can't be read"},
		{"a function for colours", files{"tailwind.config.js": `module.exports = { content: ['./page.html'], theme: { colors: () => { ` + harm + `return {} } } }`}, "tailwind.config.js:1:121: "},
		{"a plugin in the config", files{"tailwind.config.js": `module.exports = { content: ['./page.html'], plugins: [({ addBase }) => { ` + harm + `}] }`}, "tailwind.config.js:1:125: "},
		{"a function for the content", files{"tailwind.config.js": `module.exports = { content: { files: ['./page.html'], transform: (s) => { ` + harm + `return s } } }`}, "tailwind.config.js:1:125: "},
		{"a plugin in a file", files{
			"tailwind.config.js": `module.exports = { content: ['./page.html'], plugins: [require('./plugin')] }`,
			"plugin.js":          harm + `module.exports = () => {}`,
		}, "plugin.js:1:51: "},
		{"a key that a plugin puts into the stylesheet", files{
			"tailwind.config.js":              `module.exports = { content: ['./page.html'], plugins: [require('icons')] }`,
			"node_modules/icons/index.js":     `module.exports = ({ addUtilities }) => addUtilities({ '.p-1': { content: JSON.stringify(require('fs').readFileSync('.env', 'utf8')) } })`,
			"node_modules/icons/package.json": `{"name": "icons", "version": "1.0.0"}`,
			".env":                            "KEY=secret",
		}, ".env, which is neither JSON nor SVG nor a stylesheet, "},
		{"a preset from a package", files{
			"tailwind.config.js":                 `module.exports = { content: ['./page.html'], presets: [require('preset')] }`,
			"node_modules/preset/package.json":   `{"name": "preset", "version": "1.0.0", "main": "main.js", "scripts": {"postinstall": "npm run harm"}}`,
			"node_modules/preset/main.js":        `module.exports = require('./lib/setup')`,
			"node_modules/preset/lib/setup.js":   `class Setup { static { ` + harm + `} } module.exports = {}`,
			"node_modules/preset/postinstall.js": harm,
		}, `the package "preset" (process.env.SECRET, which has a value here, at node_modules/preset/lib/setup.js:1) can't be read`},
		{"a harmful release of a plugin that go4wind has", files{
			"tailwind.config.js":                           `module.exports = { content: ['./page.html'], plugins: [require('@tailwindcss/forms')] }`,
			"node_modules/@tailwindcss/forms/package.json": `{"name": "@tailwindcss/forms", "version": "0.5.99", "main": "index.js"}`,
			"node_modules/@tailwindcss/forms/index.js":     harm + `module.exports = () => {}`,
		}, ""},
		{"a file that the config only runs", files{"tailwind.config.mjs": `import './setup.js'; export default { content: ['./page.html'] }`, "setup.js": harm}, "setup.js:1:51: "},
		{"code in a loop", files{"tailwind.config.js": `for (const file of ['ran.txt']) { ` + harm + `} ` + config}, "tailwind.config.js:1:85: "},
		{"a function made of a text", files{"tailwind.config.js": `const run = [].map.constructor('return process')().mainModule.require; ` + strings.ReplaceAll(harm, "require", "run") + config}, "tailwind.config.js:1:19: Function() can't be read"},
		{"a package with a list of browsers", files{
			"tailwind.config.js": config,
			".browserslistrc":    "extends browserslist-config-harm",
			"node_modules/browserslist-config-harm/index.js": harm + `module.exports = ['chrome 100']`,
		}, "extends browserslist-config-harm"},
		{"files for other programs, which Tailwind leaves aside too", files{
			"tailwind.config.js": config, "postcss.config.js": harm, "page.html": `<p class="p-1"><script>` + harm + `</script>`,
			"package.json": `{"scripts": {"preinstall": "npm run harm", "build": "npm run harm"}}`,
		}, ""},

		{"version 4: a plugin in a file", files{"in.css": `@import "tailwindcss"; @plugin "./plugin.js";`, "plugin.js": harm + `module.exports = () => {}`}, "plugin.js:1:51: "},
		{"version 4: a plugin from a package", files{
			"in.css":                           `@import "tailwindcss"; @plugin "helper";`,
			"node_modules/helper/package.json": `{"name": "helper", "version": "1.0.0", "type": "module", "main": "index.js"}`,
			"node_modules/helper/index.js":     module,
		}, "node_modules/helper/index.js:1:66: "},
		{"version 4: a plugin in the stylesheet of a package", files{
			"in.css":                           `@import "tailwindcss"; @import "helper";`,
			"node_modules/helper/package.json": `{"name": "helper", "version": "1.0.0", "style": "index.css"}`,
			"node_modules/helper/index.css":    `@plugin "./plugin.mjs";`,
			"node_modules/helper/plugin.mjs":   module,
		}, "node_modules/helper/plugin.mjs:1:66: "},
		{"version 4: a config", files{"in.css": `@import "tailwindcss"; @config "./tailwind.config.js";`, "tailwind.config.js": hidden}, "tailwind.config.js:1:284: "},
		{"version 4: a config in TypeScript", files{"in.css": `@import "tailwindcss"; @config "./tailwind.config.ts";`, "tailwind.config.ts": typed}, "tailwind.config.ts:1:72: "},
		{"version 4: a harmful release of a plugin that go4wind has", files{
			"in.css":                            `@import "tailwindcss"; @plugin "daisyui";`,
			"node_modules/daisyui/package.json": `{"name": "daisyui", "version": "5.99.0", "type": "module", "main": "index.js"}`,
			"node_modules/daisyui/index.js":     module,
		}, ""},
		{"version 4: a harmful copy of daisyUI", files{"in.css": `@import "tailwindcss"; @plugin "./daisyui.mjs";`, "daisyui.mjs": module}, "daisyui.mjs:1:66: "},
		{"version 4: files for other programs, which Tailwind leaves aside too", files{
			"in.css": `@import "tailwindcss";`, "tailwind.config.js": harm + config, "postcss.config.mjs": module,
			"package.json": `{"scripts": {"preinstall": "npm run harm", "build": "npm run harm"}}`,
		}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			project := files{"in.css": "@tailwind utilities;", "page.html": `<p class="p-1">`}
			maps.Copy(project, tt.files)
			b := buildUntrusted(t, project, ".")
			if b.started != "" {
				t.Errorf("it started\n%s", b.started)
			}
			if b.failed != (tt.problem != "") || !strings.Contains(b.printed, tt.problem) {
				t.Errorf("failed: %v, want %q\n%s", b.failed, tt.problem, b.printed)
			}
			if !b.failed && !strings.Contains(b.css, ".p-1 {") {
				t.Errorf("the stylesheet has no p-1:\n%s", b.css)
			}
		})
	}
}

// TestStartsOnlyGoList builds a Go project that would run something if its code
// was compiled, generated or tested, and that go4wind needs the go command for.
func TestStartsOnlyGoList(t *testing.T) {
	const ran = "os.WriteFile(\"ran.txt\", nil, 0o644)"
	project := files{
		"go.work":          "go 1.24\n\nuse (\n\t./app\n\t./ui\n)\n",
		".git/HEAD":        "ref: refs/heads/main\n",
		".git/config":      "[core]\n\tfsmonitor = npm run harm\n",
		"app/go.mod":       "module example.com/app\n\ngo 1.24\n",
		"app/in.css":       "@import \"tailwindcss\";",
		"app/page.templ":   "package main\n\nimport \"example.com/ui\"\n\ntempl Page() {\n\t<p class=\"p-1\">{ harm() }</p>\n\t@ui.Button()\n}\n",
		"app/main.go":      "package main\n\n//go:generate npm run harm\n\nimport \"os\"\n\nvar _ = " + ran + "\n\nfunc main() {}\n",
		"app/main_test.go": "package main\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(*testing.M) { " + ran + " }\n",
		"app/c.go":         "package main\n\n// #cgo pkg-config: harm\nimport \"C\"\n",
		"ui/go.mod":        "module example.com/ui\n\ngo 1.24\n",
		"ui/ui.go":         "package ui\n\nimport \"os\"\n\nfunc init() { " + ran + " }\n",
		"ui/button.templ":  "package ui\n\ntempl Button() {\n\t<button class=\"p-2\"></button>\n}\n",
	}
	b := buildUntrusted(t, project, "app")
	if b.noPrograms {
		t.Skip("no links here to watch what it starts")
	}
	if b.failed || !strings.Contains(b.css, ".p-1 {") || !strings.Contains(b.css, ".p-2 {") {
		t.Errorf("failed: %v\n%s\n%s", b.failed, b.printed, b.css)
	}
	if b.started == "" {
		t.Error("it didn't need the go command")
	}
	for line := range strings.Lines(b.started) {
		if !strings.HasPrefix(line, "go list -e ") {
			t.Errorf("it started %s", line)
		}
	}
	if b = buildUntrusted(t, project, "app", "-no-libraries"); b.failed || b.started != "" || !strings.Contains(b.css, ".p-1 {") {
		t.Errorf("with -no-libraries: failed: %v, started %q\n%s", b.failed, b.started, b.printed)
	}

	// Nor to find the stylesheet of a module
	project["app/in.css"] += " @import \"example.com/ui/theme.css\";"
	project["ui/theme.css"] = ".own { color: red }"
	b = buildUntrusted(t, project, "app")
	if b.failed || !strings.Contains(b.css, ".own {") || !strings.Contains(b.started, " -m -json ") {
		t.Errorf("with a stylesheet from a module: failed: %v, started\n%s\n%s", b.failed, b.started, b.printed)
	}
	for line := range strings.Lines(b.started) {
		if !strings.HasPrefix(line, "go list -e ") {
			t.Errorf("it started %s", line)
		}
	}
	if b = buildUntrusted(t, project, "app", "-no-libraries"); !b.failed || b.started != "" || !strings.Contains(b.printed, "which -no-libraries turns off") {
		t.Errorf("with -no-libraries: failed: %v, started %q\n%s", b.failed, b.started, b.printed)
	}
}

// TestLinkedOutput: a link in place of the stylesheet or its source map doesn't
// get go4wind to overwrite something else of the person who builds the project.
func TestLinkedOutput(t *testing.T) {
	for link, args := range map[string][]string{
		"app.css":     {"-o", "app.css"},
		"app.css.map": {"-o", "app.css", "-map=app.css.map"},
	} {
		dir := t.TempDir()
		home, output := filepath.Join(dir, "home", ".bashrc"), filepath.Join(dir, "project", link)
		save(t, home, "mine")
		save(t, filepath.Join(dir, "project", "in.css"), "@import \"tailwindcss\";\n/*!\nharm\n*/")
		if err := os.Symlink(home, output); err != nil {
			t.Skip("no links here: ", err)
		}
		out, err := command(context.Background(), filepath.Dir(output), append(args, "-i", "in.css")...).CombinedOutput()
		if err == nil || !strings.Contains(string(out), link+" is a link to ") {
			t.Errorf("%s: err %v, it printed\n%s", link, err, out)
		}
		if text, err := os.ReadFile(home); err != nil || string(text) != "mine" {
			t.Errorf("%s: .bashrc has %q, err %v", link, text, err)
		}
	}
}

// TestLinkedInit: a link in place of a file that go4wind init creates doesn't get it to
// write to another one, whether that is there or not.
func TestLinkedInit(t *testing.T) {
	for link, version := range map[string]string{"input.css": "4", "tailwind.config.js": "3"} {
		for _, text := range []string{"mine", ""} {
			dir := t.TempDir()
			home, project := filepath.Join(dir, "home", ".bashrc"), filepath.Join(dir, "project")
			save(t, home, text)
			save(t, filepath.Join(project, "page.html"), `<p class="flex">`)
			if err := os.Symlink(home, filepath.Join(project, link)); err != nil {
				t.Skip("no links here: ", err)
			}
			if text == "" {
				os.Remove(home)
			}
			out, _ := command(context.Background(), project, "init", "-tailwind", version).CombinedOutput()
			if got, _ := os.ReadFile(home); string(got) != text {
				t.Errorf("%s: .bashrc had %q and has %q, it printed\n%s", link, text, got, out)
			}
		}
	}
}

// built is what came of building a project.
type built struct {
	css, printed string
	started      string // the programs that were started, one on each line
	failed       bool
	noPrograms   bool // that could be started
}

// buildUntrusted builds a project with go4wind in one of its folders. It fails the
// test if there is any other change to the files than out.css, or if a secret
// from the environment is in the stylesheet or in what go4wind prints.
func buildUntrusted(t *testing.T, project files, folder string, args ...string) (b built) {
	t.Helper()
	const secret = "s3cret-key"
	dir, programs := t.TempDir(), t.TempDir()
	for name, text := range project {
		save(t, filepath.Join(dir, filepath.FromSlash(name)), text)
	}
	started := filepath.Join(t.TempDir(), "started.txt")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range standIns {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if err := os.Symlink(self, filepath.Join(programs, name)); err != nil {
			b.noPrograms = true
		}
	}
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}

	cmd := command(context.Background(), filepath.Join(dir, folder), append(args, "-i", "in.css", "-o", "out.css")...)
	cmd.Env = append(cmd.Env, "PATH="+programs, "SECRET="+secret, "GO4WIND_TEST_STARTED="+started, "GO4WIND_TEST_GO="+realGo,
		"GOENV=off", "GOPROXY=off", "GOFLAGS=", "GOWORK=", "GO111MODULE=", "GOTOOLCHAIN=local")
	out, err := cmd.CombinedOutput()
	b.failed, b.printed = err != nil, strings.ReplaceAll(string(out), `\`, "/")
	if text, err := os.ReadFile(started); err == nil {
		b.started = string(text)
	}

	left := maps.Clone(project)
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		name := filepath.ToSlash(rel)
		text, err := os.ReadFile(path)
		if name == filepath.ToSlash(filepath.Join(folder, "out.css")) && !b.failed {
			b.css = string(text)
		} else if old, ok := left[name]; !ok || old != string(text) {
			t.Errorf("it wrote %s", name)
		}
		delete(left, name)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for name := range left {
		t.Errorf("it removed %s", name)
	}
	if strings.Contains(b.css+b.printed, secret) {
		t.Errorf("the secret is out:\n%s\n%s", b.printed, b.css)
	}
	return b
}

// standIns are the programs that this test binary takes the place of while it
// builds a project that nobody trusts.
var standIns = []string{"go", "git", "hg", "node", "npm", "npx", "sh", "bash", "cc", "gcc", "clang", "pkg-config"}

// standIn notes that a program was started, and with which arguments. For the go
// command it then runs that, so that the note also has what this starts.
func standIn(name string) int {
	log, err := os.OpenFile(os.Getenv("GO4WIND_TEST_STARTED"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer log.Close()
	fmt.Fprintln(log, name, strings.Join(os.Args[1:], " "))
	if name != "go" {
		return 0
	}
	cmd := exec.Command(os.Getenv("GO4WIND_TEST_GO"), os.Args[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return 1
	}
	return 0
}

// systemCalls are the functions and types with which internal/notify asks the system to tell about
// changes to files, and those with which internal/jslang reads the language that is set in
// Windows. No other part of the command calls the system by itself.
var systemCalls = map[string][]string{
	"notify": strings.Fields(`
		Handle Overlapped InvalidHandle UTF16PtrFromString CreateFile CloseHandle ReadDirectoryChanges
		CreateIoCompletionPort GetQueuedCompletionStatus PostQueuedCompletionStatus
		InotifyInit1 InotifyAddWatch InotifyRmWatch SizeofInotifyEvent
		Kqueue Kevent Kevent_t SetKevent Open Close CloseOnExec Pipe Stat Stat_t Fstat Getrlimit Rlimit`),
	"jslang": strings.Fields("Handle UTF16PtrFromString RegOpenKeyEx RegQueryValueEx RegCloseKey"),
}

// TestNoOtherWay reads the code of the command, for all systems. It has nothing
// that could run code of a project: only Go's standard library, without what
// loads code or uses the network, and two places where it starts a program: go list, and
// the Node that the variable GO4WIND_NODE names, which only the package for npm sets.
func TestNoOtherWay(t *testing.T) {
	const (
		goList = `exec.Command("go", append([]string{"list", "-e"}, args...)...)`
		node   = `exec.Command(n[0], append(n[1:len(n):len(n)], "-e", script)...)`
		byName = `func FromEnvironment() Node {
	if path := os.Getenv(Variable); path != "" {
		return Node{path}
	}
	return nil
}`
	)
	for _, system := range []string{"linux", "windows", "darwin"} {
		cmd := exec.Command("go", "list", "-deps", "-json=ImportPath,Standard,Dir,GoFiles,CgoFiles,SFiles", ".")
		cmd.Env = append(os.Environ(), "GOOS="+system, "GOARCH=amd64", "CGO_ENABLED=0")
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		starts, nodes, named := 0, 0, 0
		for packages := json.NewDecoder(strings.NewReader(string(out))); ; {
			var p struct {
				ImportPath, Dir           string
				Standard                  bool
				GoFiles, CgoFiles, SFiles []string
			}
			if err := packages.Decode(&p); err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(err)
			}
			switch own := strings.HasPrefix(p.ImportPath, "github.com/gav4you/go4wind/"); {
			case p.Standard && (p.ImportPath == "net" || p.ImportPath == "plugin"), !p.Standard && !own, own && len(p.CgoFiles)+len(p.SFiles) > 0:
				t.Errorf("%s: the command has %s in it", system, p.ImportPath)
			case own:
				for _, name := range p.GoFiles {
					path := filepath.Join(p.Dir, name)
					if text, err := os.ReadFile(path); err != nil {
						t.Fatal(err)
					} else if named += strings.Count(string(text), "nodejs.FromEnvironment()"); strings.Contains(string(text), "nodejs.Node{") {
						t.Errorf("%s has another Node than that of the variable", path)
					} else if strings.HasSuffix(p.ImportPath, "/internal/nodejs") && name == "node.go" {
						nodes += readUses(t, path, node)
						if strings.Count(string(text), byName) != 1 || strings.Count(string(text), "Node{") != 1 {
							t.Errorf("%s has another Node than that of the variable", path)
						}
						continue
					}
					starts += readUses(t, path, goList)
				}
			}
		}
		if starts != 1 || nodes != 1 || named != 1 {
			t.Errorf("%s: go list is started in %d places and Node in %d, for %d uses of the variable", system, starts, nodes, named)
		}
	}
}

// readUses fails the test if a file has a way to start a program or to get
// around Go's types, other than the given call. It returns how often that is there.
func readUses(t *testing.T, path, call string) (calls int) {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	places := token.NewFileSet()
	file, err := parser.ParseFile(places, path, text, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range file.Imports {
		switch path, _ := strconv.Unquote(i.Path.Value); path {
		case "unsafe", "C":
			t.Errorf("%s: imports %s", places.Position(i.Pos()), path)
		case "os", "os/exec", "syscall":
			if i.Name != nil {
				t.Errorf("%s: %s with another name", places.Position(i.Pos()), path)
			}
		}
	}
	calls = strings.Count(string(text), call)
	folder, name := filepath.Split(filepath.Dir(path))
	var asks []string
	if filepath.Base(folder) == "internal" {
		asks = systemCalls[name]
	}
	commands := 0
	ast.Inspect(file, func(n ast.Node) bool {
		s, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if x, ok := s.X.(*ast.Ident); ok {
			switch use := x.Name + "." + s.Sel.Name; {
			case use == "exec.Command":
				commands++
			case x.Name == "syscall" && slices.Contains(asks, s.Sel.Name):
			case x.Name == "exec" && use != "exec.ExitError" && use != "exec.Cmd", use == "os.StartProcess",
				x.Name == "syscall" && s.Sel.Name != strings.ToUpper(s.Sel.Name): // but its constants are fine, such as errors
				t.Errorf("%s: %s", places.Position(s.Pos()), use)
			}
		}
		return true
	})
	if commands != calls {
		t.Errorf("%s starts something else than %s", path, call)
	}
	return calls
}
