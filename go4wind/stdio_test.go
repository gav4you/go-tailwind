package go4wind

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
)

// nodeBuild asks a Stdio for stylesheets, as the PostCSS plugin does.
type nodeBuild struct {
	t   *testing.T
	in  *json.Encoder
	out *bufio.Reader
}

func startStdio(t *testing.T, o Options) *nodeBuild {
	t.Helper()
	in, requests, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	answers, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error)
	go func() {
		err := Stdio(o, in, out)
		in.Close()
		out.Close()
		done <- err
	}()
	t.Cleanup(func() {
		requests.Close()
		if err := <-done; err != nil {
			t.Error(err)
		}
		answers.Close()
	})
	return &nodeBuild{t, json.NewEncoder(requests), bufio.NewReader(answers)}
}

func (b *nodeBuild) ask(req stdioRequest) (a stdioAnswer) {
	b.t.Helper()
	req.ID = rand.Int()
	if err := b.in.Encode(req); err != nil {
		b.t.Fatal(err)
	}
	line, err := b.out.ReadBytes('\n')
	if err != nil {
		b.t.Fatal(err)
	}
	if err := json.Unmarshal(line, &a); err != nil {
		b.t.Fatal(err)
	}
	if a.ID != req.ID {
		b.t.Fatalf("answer %d to request %d", a.ID, req.ID)
	}
	return a
}

// TestStdio: the PostCSS plugin gets what tailwindcss makes of the same
// stylesheets, with the same places and files to watch
// (reference/make-postcss-plugin-fixtures.cjs).
func TestStdio(t *testing.T) {
	t.Parallel()
	read := func(name string, v any) {
		b, err := os.ReadFile("../testdata/postcss-plugin/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	var in struct {
		Files map[string]string
		Cases []struct {
			Name, Config string
			NoFile       bool
		}
	}
	read("cases.json", &in)
	var expected map[string]struct {
		Request, CSS, Reason string
		Sources              []int
		Offset               int
		Files                []string
		Globs                []stdioGlob
	}
	read("expected.json", &expected)

	p := newProject(t, in.Files)
	b := startStdio(t, Options{})
	for _, c := range in.Cases {
		want := expected[c.Name]
		want.CSS = strings.TrimPrefix(want.CSS, "\ufeff") // the plugin keeps it
		req := stdioRequest{CSS: want.Request, From: p.path("styles/app.css"), Dir: p.dir, Config: c.Config}
		if c.NoFile {
			req.From = ""
		}
		got := b.ask(req)
		if got.Error != nil || want.Reason != "" {
			if got.Error == nil || got.Error.Reason != want.Reason || got.Error.Offset != want.Offset {
				t.Errorf("%s: error %+v, want %q at %d", c.Name, got.Error, want.Reason, want.Offset)
			}
			continue
		}
		if got.CSS != want.CSS {
			t.Errorf("%s: CSS\n%s\nwant\n%s", c.Name, got.CSS, want.CSS)
		} else if !slices.Equal(got.Sources, want.Sources) {
			t.Errorf("%s: the nodes come from %v, want %v, in\n%s", c.Name, got.Sources, want.Sources, want.Request)
		}
		inDir := func(path string) string { return p.path(strings.TrimPrefix(path, "DIR/")) }
		for i := range want.Files {
			want.Files[i] = inDir(want.Files[i])
		}
		for i := range want.Globs {
			want.Globs[i].Dir = inDir(want.Globs[i].Dir)
		}
		slices.Sort(want.Files)
		slices.Sort(got.Files)
		byGlob := func(a, b stdioGlob) int { return strings.Compare(a.Glob, b.Glob) }
		slices.SortFunc(want.Globs, byGlob)
		slices.SortFunc(got.Globs, byGlob)
		if !slices.Equal(got.Files, want.Files) || !slices.Equal(got.Globs, want.Globs) {
			t.Errorf("%s: watches %v %v, want %v %v", c.Name, got.Files, got.Globs, want.Files, want.Globs)
		}
	}
}

// TestStdioEdits: a Stdio that builds several stylesheets while the project is
// edited gives each of them the CSS of a clean build, or its error.
func TestStdioEdits(t *testing.T) {
	t.Parallel()
	type group struct {
		often  int
		files  []string
		texts  []string // for one of the files
		broken string   // for one of them, for a short time
	}
	configs := group{1, []string{"tailwind.config.js", "other.config.js"}, []string{
		"module.exports = { content: ['./src/**/*.html'], theme: { extend: { colors: require('./colors') } } }",
		"module.exports = { content: ['./src/**/*.html'], theme: { extend: { colors: require('./colors') } }, separator: '_', important: true }",
		"module.exports = { content: ['./src/*.html'], theme: { colors: require('./colors') }, plugins: [({ addUtilities }) => addUtilities({ '.own': { top: 0 } })] }",
		"module.exports = { content: ['./src/*.html'], prefix: 'tw-' }",
		"module.exports = { theme: { extend: { colors: require('./colors') } } }",
	}, "module.exports = {"}
	colors := group{1, []string{"colors.js"}, []string{"module.exports = { brand: 'red' }", "module.exports = { brand: '#123456', other: 'blue' }"}, "nope"}
	sheets := group{2, []string{"app.css", "admin.css"}, []string{
		"@tailwind base;\n@tailwind components;\n@tailwind utilities;\n@layer components { .card { @apply p-3 } }\n",
		"@tailwind components;\n@tailwind utilities;\n@layer components { .card { color: theme('colors.brand', red) } }\n@layer utilities { .own { left: 0 } }\n",
		"@tailwind utilities;\n.card { color: theme('colors.brand', blue) }\n",
		"@config './other.config.js';\n@tailwind utilities;\n",
	}, "@tailwind utilities;\n.card { @apply nope }\n"}
	module := group{1, []string{"card.module.css"}, []string{
		".card { @apply p-1 hover:underline }", ".card { color: theme('colors.brand', red) }", "@config './other.config.js';\n.card { @apply text-brand }", "a { top: 0 }",
	}, ".card {"}
	content := group{5, []string{"src/a.html", "src/b.html", "src/deep/c.html"}, []string{
		"p-1 text-brand", "p-1 hover:p-2 own", "tw-p-1 card md:card", "md_own ring-2 sm:tw-own", "text-other prose dark:hover:underline", "p-1 text-brand", "",
	}, ""}
	for seed := range 4 {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			rnd := rand.New(rand.NewSource(int64(seed)))
			pick := func(from []string) string { return from[rnd.Intn(len(from))] }
			var groups []group
			p := newProject(t, nil)
			for _, g := range []group{configs, colors, sheets, module, content} {
				for range g.often {
					groups = append(groups, g)
				}
				for _, name := range g.files {
					p.write(name, g.texts[0])
				}
			}
			b := startStdio(t, Options{})
			did, repair := "nothing", func() {}
			for i := range 80 {
				for _, sheet := range append(module.files, sheets.files...) {
					css, err := os.ReadFile(p.path(sheet))
					if err != nil {
						t.Fatal(err)
					}
					got := b.ask(stdioRequest{CSS: string(css), From: p.path(sheet), Dir: p.dir})
					want, err := Build(Options{Dir: p.dir, Input: p.path(sheet), Pipeline: PostCSS})
					if (got.Error != nil) != (err != nil) || err != nil && !strings.HasSuffix(err.Error(), got.Error.Reason) || got.CSS != want.CSS {
						t.Fatalf("after edit %d (%s), %s: error %+v, want %v; CSS\n%s\nwant\n%s", i, did, sheet, got.Error, err, got.CSS, want.CSS)
					}
					for _, w := range got.Warnings {
						if !slices.Contains(want.Warnings, w) {
							t.Fatalf("after edit %d (%s), %s: warning %q, want one of %q", i, did, sheet, w, want.Warnings)
						}
					}
				}
				repair()
				repair = func() {}
				g := groups[rnd.Intn(len(groups))]
				name := pick(g.files)
				switch {
				case rnd.Intn(6) > 0:
					p.write(name, pick(g.texts))
				case g.broken != "":
					p.write(name, g.broken)
					repair = func() { p.write(name, pick(g.texts)) }
				default:
					os.Remove(p.path(name))
				}
				did = fmt.Sprintf("%s in %s", g.files, name)
			}
		})
	}
}

// TestStdioWarnings: a warning about the config is given once for each version
// of it, and one about the stylesheet with every answer.
func TestStdioWarnings(t *testing.T) {
	p := newProject(t, map[string]string{"tailwind.config.js": "module.exports = {}"})
	b := startStdio(t, Options{})
	ask := func(css string, want ...string) {
		t.Helper()
		got := b.ask(stdioRequest{CSS: css, From: p.path("app.css"), Dir: p.dir})
		if got.Error != nil || !slices.Equal(got.Warnings, want) {
			t.Errorf("%s: error %+v, warnings %q, want %q", css, got.Error, got.Warnings, want)
		}
	}
	ask(".a { @apply p-1 }")
	if got := b.ask(stdioRequest{CSS: "@tailwind utilities; .a { @apply nope }", Dir: p.dir}); got.Error == nil {
		t.Error("no error")
	}
	ask("@tailwind utilities;", noContent)
	ask("@tailwind utilities;")
	p.write("tailwind.config.js", "module.exports = { darkMode: 'media' }")
	ask("@tailwind utilities;", noContent)
}

// TestStdioTailwind4: a stylesheet for Tailwind 4 is an error that says so and
// where, unless the config is named.
func TestStdioTailwind4(t *testing.T) {
	p := newProject(t, map[string]string{"tailwind.config.js": "module.exports = { content: ['./*.html'] }"})
	b := startStdio(t, Options{})
	for css, at := range map[string]int{
		"@import 'tailwindcss';\n":                                       0,
		"/* é, not @source */\n@theme { --color-brand: red }":            22,
		"@layer theme, base;\n@tailwind utilities source(none);":         20,
		"/* @theme */ @import 'tailwindcss/base';\n@tailwind utilities;": -1,
		"a { content: '@theme' }":                                        -1,
		"@tailwind base;\n@custom-variant dark (&:where(.dark));":        -1,
	} {
		req := stdioRequest{CSS: css, From: p.path("app.css"), Dir: p.dir}
		got := b.ask(req)
		if isError := got.Error != nil; isError != (at >= 0) || isError && (*got.Error != stdioError{isTailwind4, at}) {
			t.Errorf("%s: error %+v, want one at %d", css, got.Error, at)
		}
		req.Config = "tailwind.config.js"
		if got := b.ask(req); got.Error != nil {
			t.Errorf("%s with a named config: error %+v", css, got.Error)
		}
	}
	if err := Stdio(Options{Version: 4}, strings.NewReader(""), io.Discard); err == nil {
		t.Error("no error for Version 4")
	}
}

// TestStdioOptions: a program can give a Node build what it wrote in Go, and a
// config that needs a JavaScript engine is an error that says what has one.
func TestStdioOptions(t *testing.T) {
	p := newProject(t, map[string]string{"a.html": "p-1", "tailwind.config.js": "module.exports = { content: require('fs').readdirSync('.') }"})
	req := stdioRequest{CSS: "@tailwind utilities;\n.a { @apply prose-xl }", From: p.path("app.css"), Dir: p.dir}
	for _, test := range []struct {
		o   Options
		css []string
	}{
		{Options{Config: tailwind.NewObj("content", []any{"./*.html"}), Plugins: []string{"@tailwindcss/typography"}}, []string{".p-1 {", ".a {"}},
		{Options{Config: tailwind.NewObj(), Candidates: []string{"p-2"}, Plugins: []string{"@tailwindcss/typography"}}, []string{".p-2 {", ".a {"}},
	} {
		got := startStdio(t, test.o).ask(req)
		for _, css := range test.css {
			if got.Error != nil || !strings.Contains(got.CSS, css) {
				t.Errorf("error %+v, want %s in the CSS\n%s", got.Error, css, got.CSS)
			}
		}
	}
	got := startStdio(t, Options{}).ask(req)
	if got.Error == nil || !strings.Contains(got.Error.Reason, "tailwind.config.js:1:29: ") || !strings.Contains(got.Error.Reason, "The command go4windjs") {
		t.Errorf("error %+v", got.Error)
	}
	if err := Stdio(Options{Plugins: []string{"nope"}}, strings.NewReader(""), io.Discard); err == nil {
		t.Error("no error for an unknown plugin")
	}
	if err := Stdio(Options{}, strings.NewReader("{\"id\": 1}\nnope"), io.Discard); err == nil {
		t.Error("no error for a request that is no JSON")
	}
}

// TestStdioLibraries: a Node build gets the classes of the component libraries
// that the Go files in its content import, and watches the files of these
// libraries that can change, with go.mod.
func TestStdioLibraries(t *testing.T) {
	offline(t)
	p := newProject(t, nil)
	tree(t, p.dir, "ui", ui)
	tree(t, p.dir, "templ", templStub)
	besideFrontEnd(t, p.dir)
	p.write("web/tailwind.config.js", "module.exports = { content: ['./*.html', '../app/**/*.templ'] }")
	req := stdioRequest{CSS: "@tailwind utilities;", From: p.path("web/app.css"), Dir: p.path("web")}
	b := startStdio(t, Options{})
	for _, class := range []string{"p-1", "p-10"} {
		p.write("ui/button/button.templ", strings.Replace(ui["button/button.templ"], "p-1", class, 1))
		got := b.ask(req)
		if got.Error != nil || len(got.Warnings) > 0 || !strings.Contains(got.CSS, "."+class+" {") || !strings.Contains(got.CSS, ".p-7 {") {
			t.Errorf("answered %+v, want classes %s and p-7", got, class)
		}
		for _, file := range []string{"app/go.mod", "ui/go.mod", "ui/button/button.templ", "ui/internal/styles/styles.go"} {
			if !slices.Contains(got.Files, p.path(file)) {
				t.Errorf("files %q, want %s among them", got.Files, file)
			}
		}
	}
	if got := startStdio(t, Options{NoLibraries: true}).ask(req); got.Error != nil || strings.Contains(got.CSS, ".p-7 {") || !strings.Contains(got.CSS, ".m-1 {") {
		t.Errorf("without libraries: answered %+v", got)
	}
}

// TestPostCSSPluginTypes: the plugin lies in the folder of a front end, where a project
// can have TypeScript and ESLint read all JavaScript. Next.js stops a build at what they
// find.
func TestPostCSSPluginTypes(t *testing.T) {
	before, _, found := strings.Cut(PostCSSPlugin, "/* eslint-disable */\n// @ts-nocheck\n'use strict'\n")
	if !found {
		t.Error("it doesn't say that they should leave it out")
	}
	for line := range strings.Lines(before) {
		if !strings.HasPrefix(line, "//") && line != "\n" {
			t.Errorf("it says so after %q, where TypeScript doesn't look", line)
		}
	}
}

// TestStdioRelease1: projects keep the PostCSS plugin that an older go4wind wrote,
// so what the one of version 1.0 sends has to get answers that it understands.
func TestStdioRelease1(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{
		"tailwind.config.js": `module.exports = { content: ['./*.html'] }`,
		"a.html":             `<p class="flex">`,
	})
	var in, out bytes.Buffer
	for id, css := range []string{"@tailwind utilities;", "b{} a{@apply flx}"} {
		b, err := json.Marshal(map[string]any{"css": css, "from": p.path("app.css"), "config": "", "dir": p.dir, "id": id})
		if err != nil {
			t.Fatal(err)
		}
		in.Write(append(b, '\n'))
	}
	if err := Stdio(Options{}, &in, &out); err != nil {
		t.Fatal(err)
	}

	files := []any{p.path("tailwind.config.js")}
	lines := strings.SplitAfter(out.String(), "\n") // one answer in each
	for i, want := range []map[string]any{
		{
			"id": 0.0, "css": ".flex {\n    display: flex\n}", "sources": []any{0.0, 0.0}, "warnings": []any{},
			"files": files, "globs": []any{map[string]any{"dir": p.dir, "glob": "*.html"}},
		},
		{
			"id": 1.0, "css": "", "sources": []any{}, "warnings": []any{}, "files": files, "globs": []any{},
			"error": map[string]any{
				"reason": "The `flx` class does not exist. If `flx` is a custom class, make sure it is defined within a `@layer` directive.",
				"offset": 6.0,
			},
		},
	} {
		var got map[string]any
		if err := json.Unmarshal([]byte(lines[i]), &got); err != nil {
			t.Fatal(err)
		}
		for key, value := range want { // others may be there too
			if !reflect.DeepEqual(got[key], value) {
				t.Errorf("answer %d, %s:\n want %v\n got  %v", i, key, value, got[key])
			}
		}
	}
}
