package go4wind

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// TestStdioVite: the Vite plugin gets what npm @tailwindcss/vite makes of the same
// stylesheets, with a source map and the files to watch
// (reference/tailwind4/make-vite-fixtures.mjs).
func TestStdioVite(t *testing.T) { testRecordedTexts(t, "vite") }

// TestStdioWebpack: the loader for webpack gets what npm @tailwindcss/webpack makes of
// them (reference/tailwind4/make-webpack-fixtures.mjs).
func TestStdioWebpack(t *testing.T) { testRecordedTexts(t, "webpack") }

// TestStdioBun: the plugin for Bun and esbuild gets what bun-plugin-tailwind makes of them
// (reference/tailwind4/make-bun-fixtures.mjs).
func TestStdioBun(t *testing.T) { testRecordedTexts(t, "bun") }

// testRecordedTexts asks for the stylesheets in the record of a tool that has their text.
func testRecordedTexts(t *testing.T, tool string) {
	var recorded struct {
		Version string
		Cases   []struct {
			Name  string
			Files map[string]string
			Edits []map[string]string // saved one after the other
			Talk  []json.RawMessage
			Want  []struct {
				Unchanged bool
				CSS, Map  string
				Error, At string
				Files     []string
				Globs     []string // for Vite
				Folders   []string // for webpack
			}
		}
	}
	ReadRecorded(t, tool, &recorded)
	if recorded.Version != tailwind4.Version || len(recorded.Cases) == 0 {
		t.Fatalf("%d cases of Tailwind %s", len(recorded.Cases), recorded.Version)
	}
	t.Parallel()

	b := startStdio(t, Options{})
	for _, c := range recorded.Cases {
		t.Run(c.Name, func(t *testing.T) {
			p := newProject(t, c.Files)
			dir := filepath.ToSlash(p.dir) // as in Vite
			short := func(name string) string {
				if runtime.GOOS == "windows" && strings.Contains(name, `\`) == (tool == "vite") {
					t.Errorf("%s has other slashes in the names of files than %s", tool, name)
				}
				if name, err := filepath.Rel(p.dir, name); err == nil {
					return filepath.ToSlash(name)
				}
				return name
			}
			// What was said, without that of the plugin after its request
			var requests []stdioRequest
			var questions []fileQuestion
			answers := map[fileQuestion]string{}
			for _, line := range c.Talk {
				line = []byte(strings.ReplaceAll(string(line), "DIR", strings.Trim(asJSON(dir), `"`)))
				var q stdioQuestion
				var req stdioRequest
				if err := errors.Join(json.Unmarshal(line, &q), json.Unmarshal(line, &req)); err != nil {
					t.Fatal(err)
				}
				switch {
				case q.Find != fileQuestion{}:
					questions = append(questions, q.Find)
				case req.Vite != nil:
					requests = append(requests, req)
				case req.Webpack != nil:
					req.From, req.Dir, req.Webpack.File = filepath.FromSlash(req.From), filepath.FromSlash(req.Dir), filepath.FromSlash(req.Webpack.File)
					requests = append(requests, req)
				case req.Bundler != nil:
					req.From, req.Dir = filepath.FromSlash(req.From), filepath.FromSlash(req.Dir)
					for i, name := range req.Bundler.Loaded {
						req.Bundler.Loaded[i] = filepath.FromSlash(name)
					}
					requests = append(requests, req)
				default:
					answers[questions[len(questions)-1]] = req.Found
				}
			}
			for i, want := range c.Want {
				if i > 0 {
					for name, text := range c.Edits[i-1] {
						p.write(name, text)
					}
				}
				if len(requests) == 0 { // for ids that are not for the plugin
					if !want.Unchanged {
						t.Error("there was no request")
					}
					break
				}
				got := b.askWith(requests[i], func(q fileQuestion) string {
					q.Base = filepath.ToSlash(q.Base)
					found, ok := answers[q]
					if !ok {
						t.Errorf("asks for %+v", q)
					}
					return found
				})

				reason, at := "", ""
				if e := got.Error; e != nil {
					if reason = strings.ReplaceAll(filepath.ToSlash(e.Reason), dir, "DIR"); e.Line > 0 {
						file := e.File
						if req := requests[i]; file == req.From && req.Vite != nil {
							file = req.Vite.File
						} else if file == req.From && req.Webpack != nil {
							file = req.Webpack.File
						}
						at = fmt.Sprintf("%s:%d:%d", short(file), e.Line, e.Column)
					}
				}
				isOfSystem := strings.HasPrefix(want.Error, "open ") && runtime.GOOS == "windows"
				if reason != want.Error && !isOfSystem || at != want.At {
					t.Errorf("error %q at %s\nwant  %q at %s", reason, at, want.Error, want.At)
				}
				if got.Unchanged != want.Unchanged || got.CSS != want.CSS {
					t.Errorf("unchanged %v, CSS\n%s\nwant %v\n%s", got.Unchanged, got.CSS, want.Unchanged, want.CSS)
				}
				if want.Map == "" || strings.HasPrefix(want.Map, "{") { // or npm has it for a text that it changed
					var gotMap, wantMap map[string]any
					if got.Map != "" {
						if err := json.Unmarshal([]byte(got.Map), &gotMap); err != nil {
							t.Error(err)
						}
						for i, name := range gotMap["sources"].([]any) {
							if name := name.(string); filepath.IsAbs(name) {
								gotMap["sources"].([]any)[i] = short(name)
							}
						}
					}
					if want.Map != "" {
						json.Unmarshal([]byte(want.Map), &wantMap)
					}
					if !reflect.DeepEqual(gotMap, wantMap) {
						t.Errorf("source map %s\nwant %s", got.Map, want.Map)
					}
				}
				files, globs := []string{}, []string{}
				for _, file := range got.Files {
					files = append(files, short(file))
				}
				if tool == "bun" { // TestStdioBundlerFolders is about the folders
					got.Globs = nil
					if want.Files == nil {
						files = nil // Bun has no use for them
					}
				}
				for _, g := range got.Globs {
					if tool == "webpack" { // which has only folders
						if name := short(g.Dir); !slices.Contains(globs, name) {
							globs = append(globs, name)
						}
						continue
					}
					folder, err := filepath.Rel(filepath.FromSlash(requests[i].Dir), g.Dir)
					if err != nil {
						t.Error(err)
					}
					globs = append(globs, path.Join(filepath.ToSlash(folder), g.Glob))
				}
				slices.Sort(files)
				slices.Sort(globs)
				if wantGlobs := slices.Concat(want.Globs, want.Folders); !slices.Equal(files, want.Files) || !slices.Equal(globs, wantGlobs) {
					t.Errorf("watches %q %q\nwant    %q %q", files, globs, want.Files, wantGlobs)
				}
				if len(got.Warnings) > 0 {
					t.Errorf("warnings %q", got.Warnings)
				}
			}
		})
	}
}

// TestStdioWebpackMap: webpack and esbuild can have the source map that Vite gets, and one
// for optimized CSS too. npm @tailwindcss/webpack has none.
func TestStdioWebpackMap(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"colors.css": ".b {\n  color: red;\n}", "a.html": "flex"})
	name := p.path("app.css")
	req := stdioRequest{CSS: "@import './colors.css';\n@tailwind utilities;\n.a {\n  @apply p-[1px];\n}", From: name, Dir: p.dir}
	b := startStdio(t, Options{})
	ofVite := req
	ofVite.Vite = &viteRequest{File: name, Environment: "client", SourceMap: true}
	want := b.askWith(ofVite, func(fileQuestion) string { return "" })
	if want.Map == "" {
		t.Fatalf("Vite gets no source map: %s", asJSON(want))
	}
	want.Map = strings.ReplaceAll(want.Map, filepath.ToSlash(p.dir)+"/", strings.Trim(asJSON(p.dir+string(filepath.Separator)), `"`))

	optimized := regexp.MustCompile(`"mappings":"[^"]+`).ReplaceAllString(want.Map, `"mappings":";AAAA;;;;ACCA;;;;AACA`)
	for tool, with := range map[string]func(sourceMap bool) stdioRequest{
		"webpack": func(sourceMap bool) stdioRequest {
			req.Webpack, req.Bundler = &webpackRequest{File: name, SourceMap: sourceMap}, nil
			return req
		},
		"esbuild": func(sourceMap bool) stdioRequest {
			req.Webpack, req.Bundler = nil, &bundlerRequest{SourceMap: sourceMap}
			return req
		},
	} {
		if got := b.ask(with(true)); got.CSS != want.CSS || got.Map != want.Map {
			t.Errorf("%s: CSS\n%s\nmap  %s\nwant %s", tool, got.CSS, got.Map, want.Map)
		}
		if got := b.ask(with(false)); got.CSS != want.CSS || got.Map != "" {
			t.Errorf("%s, when none is asked for: %s", tool, asJSON(got))
		}
		req := with(true)
		req.Optimize = true
		if got := b.ask(req); got.CSS == want.CSS || got.Map != optimized {
			t.Errorf("%s, for optimized CSS: %s\nmap  %s\nwant %s", tool, got.CSS, got.Map, optimized)
		}
	}
	ofVite.Optimize = true
	if got := b.askWith(ofVite, func(fileQuestion) string { return "" }); got.CSS == want.CSS || got.Error != nil || got.Map != "" {
		t.Errorf("for a build with Vite: %s", asJSON(got))
	}
}

// TestStdioBundlerFolders: esbuild only notices a new file in a folder that it was told, and
// not in those below it. So it gets each one in which a new file could have classes. Bun
// says which files a bundle has: they count until they are gone.
func TestStdioBundlerFolders(t *testing.T) {
	t.Parallel()
	const css = "@import 'tailwindcss/utilities';\n@theme { --spacing: 1px }\n"
	p := newProject(t, map[string]string{
		".gitignore": "out", "app.css": css, "a/b/c/x.html": "p-1", "a/.x/y": "p-2", "out/z.html": "p-3", "node_modules/ui/button.js": "p-4",
	})
	if err := os.Mkdir(p.path("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	b := startStdio(t, Options{})
	req := stdioRequest{CSS: css, From: p.path("app.css"), Dir: p.dir, Bundler: &bundlerRequest{}}
	for _, tt := range []struct{ css, folders, classes string }{
		{css, ". a a/.x a/b a/b/c new", "1 2"},
		{css + "@source './out';", ". a a/.x a/b a/b/c new out", "1 2 3"},
		{strings.Replace(css, ";", " source('./a/b');", 1), "a/b a/b/c", "1"},
		{strings.Replace(css, ";", " source(none);", 1), "", ""},
	} {
		req.CSS, req.Bundler.Loaded = tt.css, nil
		got := b.ask(req)
		var folders []string
		for _, g := range got.Globs {
			folder, err := filepath.Rel(realPath(p.dir), g.Dir)
			if err != nil || g.Glob != "*" {
				t.Errorf("%s: error %v, glob %q", tt.css, err, g.Glob)
			}
			folders = append(folders, filepath.ToSlash(folder))
		}
		if list := strings.Join(folders, " "); list != tt.folders || got.Globs == nil || classNumbers(got.CSS) != tt.classes {
			t.Errorf("%s: folders %s, classes %s", tt.css, list, classNumbers(got.CSS))
		}
		// Nothing else tells esbuild that other files are left out now
		if knows := slices.Contains(got.Files, filepath.Join(realPath(p.dir), ".gitignore")); knows != (tt.folders != "") {
			t.Errorf("%s: files %q", tt.css, got.Files)
		}
	}

	req.CSS = css
	button := p.path("node_modules/ui/button.js")
	req.Bundler.Loaded = []string{button, p.path("a/b/c/x.html"), p.path("gone.js"), p.path("app.css")}
	if got := b.ask(req); got.Error != nil || classNumbers(got.CSS) != "1 2 4" {
		t.Errorf("with loaded files: %+v, classes %s", got.Error, classNumbers(got.CSS))
	}
	if err := os.Remove(button); err != nil {
		t.Fatal(err)
	}
	if got := b.ask(req); got.Error != nil || classNumbers(got.CSS) != "1 2" {
		t.Errorf("when one is gone: %+v, classes %s", got.Error, classNumbers(got.CSS))
	}
}

// classNumbers returns the n of the classes p-n in a stylesheet.
func classNumbers(css string) string {
	var numbers []string
	for _, m := range regexp.MustCompile(`(?m)^ *\.p-(\d+) `).FindAllStringSubmatch(css, -1) {
		numbers = append(numbers, m[1])
	}
	return strings.Join(numbers, " ")
}

// TestStdioViteQuestions: Vite says where the files are that a stylesheet names. It
// gets another stylesheet meanwhile.
func TestStdioViteQuestions(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"theme.css": "@theme { --spacing: 1px }", "own/b.css": ".b { top: 0 }"})
	request := func(name, css string) stdioRequest {
		return stdioRequest{CSS: css, From: p.path(name), Dir: p.dir, Vite: &viteRequest{File: p.path(name), Environment: "client"}}
	}
	b := startStdio(t, Options{})
	first, second := request("a.css", "@import '#theme';\n@tailwind utilities;\n.a { @apply p-1 }"), request("c.css", "@tailwind utilities;\n.c { top: 0 }")
	first.ID, second.ID = 1, 2
	b.write(first)
	if got, want := string(b.read()), `{"id":1,"find":{"kind":"css","name":"#theme","base":`+asJSON(p.dir)+"}}\n"; got != want {
		t.Errorf("asked %s\nwant  %s", got, want)
	}
	answered := func(id int, css string) {
		t.Helper()
		var got stdioAnswer
		if err := json.Unmarshal(b.read(), &got); err != nil || got.ID != id || got.Error != nil || !strings.Contains(got.CSS, css) {
			t.Errorf("%v, answered %s", err, asJSON(got))
		}
	}
	b.write(second)
	answered(2, ".c {")
	b.write(stdioRequest{ID: 1, Found: p.path("theme.css")})
	answered(1, "padding: var(--spacing)")

	// It can fail to look
	first.ID = 3
	first.CSS = "\n@import '#other';"
	b.write(first)
	b.read()
	b.write(stdioRequest{ID: 3, Error: "no more files"})
	var got stdioAnswer
	want := stdioError{Reason: "no more files", Offset: -1, File: first.From, Line: 2, Column: 1}
	if err := json.Unmarshal(b.read(), &got); err != nil || got.Error == nil || !reflect.DeepEqual(*got.Error, want) {
		t.Errorf("an error of Vite: %v, answered %s", err, asJSON(got))
	}

	// What it doesn't know is looked for as with the command, also later
	asked := 0
	find := func(q fileQuestion) string { asked++; return "" }
	missing := request("d.css", "@import './own/b.css';\n@import './own/late.css';\n@tailwind utilities;")
	if got := b.askWith(missing, find); got.Error == nil || !strings.HasPrefix(got.Error.Reason, "Can't resolve './own/late.css'") || got.Error.Line != 2 || asked != 2 {
		t.Errorf("a missing file: %s, after %d questions", asJSON(got), asked)
	}
	p.write("own/late.css", ".late { top: 0 }")
	if got := b.askWith(missing, find); got.Error != nil || !strings.Contains(got.CSS, ".b {") || !strings.Contains(got.CSS, ".late {") {
		t.Errorf("when it is there: %s", asJSON(got))
	}

	// Plugins that are written in Go need no file, and Tailwind's stylesheets neither
	asked = 0
	if got := b.askWith(request("e.css", "@import 'tailwindcss';\n@plugin '@tailwindcss/typography';\n.e { @apply prose }"), find); got.Error != nil || asked != 0 {
		t.Errorf("with a plugin in Go: %+v, after %d questions", got.Error, asked)
	}
}

// TestStdioViteOnce: in one build of Vite, the environments share the finished CSS of a
// stylesheet, but no mistakes.
func TestStdioViteOnce(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"a.html": "flex", "a.css": "", "more.css": ".a { color: red }"})
	b := startStdio(t, Options{})
	ask := func(build, environment, css string, minify bool) stdioAnswer {
		req := stdioRequest{CSS: css, From: p.path("a.css"), Dir: p.dir, Minify: minify, Vite: &viteRequest{File: p.path("a.css"), Environment: environment, Build: build}}
		return b.askWith(req, func(q fileQuestion) string {
			if q.Name[0] != '.' {
				return "" // go4wind has it itself
			}
			return p.path(q.Name)
		})
	}
	const css = "@import './more.css'; @import 'tailwindcss/utilities';"
	first := ask("1", "client", css, false)
	p.write("more.css", ".a { color: blue }") // nobody reads it again
	if got := ask("1", "ssr", css, false); got.CSS != first.CSS || !reflect.DeepEqual(got.Files, first.Files) || !strings.Contains(got.CSS, "red") {
		t.Error("the server has another stylesheet:", got.CSS)
	}
	for name, got := range map[string]stdioAnswer{
		"with other options": ask("1", "ssr", css, true),
		"with other CSS":     ask("1", "ssr", css+"\n", false),
		"in the next build":  ask("2", "client", css, false),
		"without a build":    ask("", "client", css, false),
	} {
		if !strings.Contains(got.CSS, "blue") && !strings.Contains(got.CSS, "#00f") {
			t.Errorf("%s it is still the old one: %s", name, got.CSS)
		}
	}

	if got := ask("3", "client", "@import './late.css'; "+css, false); got.Error == nil {
		t.Error("no error for a file that is missing")
	}
	p.write("late.css", ".late { color: green }")
	if got := ask("3", "ssr", "@import './late.css'; "+css, false); got.Error != nil || !strings.Contains(got.CSS, ".late") {
		t.Error("the mistake is still there:", asJSON(got))
	}
}

// TestStdioViteBuild: in one build of Vite, the stylesheets for the browser and for the
// server have the same classes, also when the first ones are written into the project.
func TestStdioViteBuild(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"a.html": "flex", "ui/a.html": "block", "a.css": ""})
	b := startStdio(t, Options{})
	classes := func(build, environment, css string) string {
		t.Helper()
		got := b.ask(stdioRequest{CSS: css, From: p.path("a.css"), Dir: p.dir, Vite: &viteRequest{File: p.path("a.css"), Environment: environment, Build: build}})
		if got.Error != nil {
			t.Fatal(asJSON(got))
		}
		return strings.Join(regexp.MustCompile(`(?m)^\.\S+`).FindAllString(got.CSS, -1), " ")
	}
	const app, ui = "@tailwind utilities;", "@import 'tailwindcss/utilities' source('./ui');"
	for _, step := range []struct{ write, build, environment, css, want string }{
		{"", "1", "client", app, ".block .flex"},
		{"underline", "1", "ssr", app, ".block .flex"},
		{"", "1", "ssr", ui, ".block"}, // other folders
		{"", "1", "ssr", app, ".block .flex"},
		{"", "2", "client", app, ".block .flex .underline"},
		{"italic", "2", "ssr", app, ".block .flex .underline"},
		{"", "", "client", app, ".block .flex .italic"}, // the dev server, and older plugins
		{"underline", "", "client", app, ".block .flex .underline"},
		{"", "", "ssr", app, ".block .flex .underline"},
	} {
		if step.write != "" {
			p.write("out/a.js", step.write)
		}
		if got := classes(step.build, step.environment, step.css); got != step.want {
			t.Errorf("%+v: got %s", step, got)
		}
	}
}

// TestStdioAtOnce: a Node build can ask for many stylesheets at once, and gets the
// same as one after the other. A plugin that needs a JavaScript engine is loaded
// once, and only one build at a time uses it.
func TestStdioAtOnce(t *testing.T) {
	t.Parallel()
	const app = "@import 'tailwindcss';\n@import '@/theme/colors.css';\n@plugin '@/plugin.js';"
	p := newProject(t, map[string]string{
		"src/theme/colors.css": "@theme { --color-brand: #663399 }",
		"src/plugin.js": `let n = 0
module.exports = ({ addUtilities, matchUtilities }) => {
  n++
  addUtilities({ '.of-plugin': { top: '1px' } })
  matchUtilities({ num: (value) => { n++; return { order: value } } }, { values: { one: '1' } })
}`,
		"src/app.css":        app,
		"src/page.html":      "of-plugin num-one text-brand",
		"tailwind.config.js": "module.exports = { content: ['./src/*.html'], theme: { colors: { brand: '#639' } } }",
	})
	find := func(q fileQuestion) string {
		if name, ok := strings.CutPrefix(q.Name, "@/"); ok {
			return p.path("src/" + name)
		}
		return ""
	}
	var requests []stdioRequest
	for i := range 30 {
		name := p.path(fmt.Sprintf("src/%d.module.css", i))
		css := fmt.Sprintf("@reference './app.css';\n.a%d { @apply of-plugin num-one md:text-brand }", i)
		if i%10 == 0 {
			css = app
		}
		requests = append(requests,
			stdioRequest{CSS: css, From: name, Dir: p.dir, Vite: &viteRequest{File: name, Environment: "client"}},
			stdioRequest{Tree: treeOf(t, strings.ReplaceAll(css, "./app.css", "./theme/colors.css")+"\n@plugin './plugin.js';", name), From: name, Dir: p.dir},
			stdioRequest{CSS: "@tailwind utilities; .b { @apply text-brand }", From: name, Dir: p.dir})
	}
	requests = append(requests, requests[:12]...) // while the first ones are being built

	one, wants := startStdio(t, Options{}), []stdioAnswer{}
	for _, req := range requests {
		wants = append(wants, one.askWith(req, find))
	}
	loaded, isUsed := atomic.Int32{}, atomic.Bool{}
	withEngine := Options{LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
		loaded.Add(1)
		m, err := tailwind4.LoadModule(r)
		if err != nil {
			return m, err
		}
		run := m.Plugin.Handler
		m.Plugin = &tailwind.PluginDef{Handler: func(api *tailwind.PluginAPI) {
			if isUsed.Swap(true) {
				t.Error("two builds use the plugin at the same time")
			}
			time.Sleep(time.Millisecond)
			run(api)
			isUsed.Store(false)
		}}
		return m, nil
	}}
	for name, o := range map[string]Options{"go4wind": {}, "engine": withEngine} {
		t.Run(name, func(t *testing.T) {
			for i, got := range startStdio(t, o).askAtOnce(requests, find) {
				want := wants[i]
				if got.ID, want.ID = 0, 0; !reflect.DeepEqual(got, want) {
					t.Errorf("%s\nanswered %s\nwant     %s", asJSON(requests[i]), asJSON(got), asJSON(want))
				}
			}
		})
	}
	if n := loaded.Load(); n != 1 {
		t.Errorf("the plugin was loaded %d times", n)
	}
}

// TestStdioViteOptions: the options of a program that runs a Node build with Stdio
// count in Vite too.
func TestStdioViteOptions(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"a.html": "p-[1px]"})
	ask := func(o Options, req stdioRequest) stdioAnswer {
		t.Helper()
		req.From, req.Dir = p.path("app.css"), p.dir
		req.Vite = &viteRequest{File: req.From, Environment: "client", SourceMap: true}
		return startStdio(t, o).askWith(req, func(fileQuestion) string { return "" })
	}
	const css = "@tailwind utilities;"
	if got := ask(Options{Candidates: []string{"p-[2px]"}}, stdioRequest{CSS: css}); len(got.Files)+len(got.Globs) > 0 || !strings.Contains(got.CSS, "2px") || strings.Contains(got.CSS, "1px") || got.Map == "" {
		t.Errorf("with Candidates: %s", asJSON(got))
	}
	if got := ask(Options{Minify: true}, stdioRequest{CSS: css}); !strings.HasSuffix(got.CSS, "\n.p-\\[1px\\]{padding:1px}") || got.Map != "" {
		t.Errorf("with Minify: %s", asJSON(got))
	}
	if got := ask(Options{Version: 3}, stdioRequest{CSS: css}); !strings.Contains(got.CSS, "1px") {
		t.Errorf("with Version 3, which Vite has no plugin for: %s", asJSON(got))
	}
	loads := Options{LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
		return tailwind4.Module{Plugin: &tailwind.PluginDef{}}, nil
	}}
	if got := ask(loads, stdioRequest{CSS: "@plugin 'any';" + css}); got.Error != nil {
		t.Errorf("with LoadModule: %+v", got.Error)
	}
	p.write("a.html", "")
	if got := ask(Options{}, stdioRequest{CSS: css}); got.Error != nil || len(got.Warnings) > 0 {
		t.Errorf("without classes, where Tailwind says nothing: %s", asJSON(got))
	}
}
