package go4wind

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// TestStdioTailwind4: the PostCSS plugin gets what npm @tailwindcss/postcss makes
// of the same stylesheets, with the places that the rules come from and the files
// to watch (reference/tailwind4/make-postcss-fixtures.mjs).
func TestStdioTailwind4(t *testing.T) {
	var recorded struct {
		Version string
		Cases   []struct {
			Name     string
			Files    map[string]string
			Requests []stdioRequest
			Want     struct {
				Unchanged bool
				CSS       string
				Nodes     []string // if the CSS is not optimized
				Error, At string
				Files     []string
				Globs     []string
			}
		}
	}
	ReadRecorded(t, "postcss", &recorded)
	if recorded.Version != tailwind4.Version || len(recorded.Cases) == 0 {
		t.Fatalf("%d cases of Tailwind %s", len(recorded.Cases), recorded.Version)
	}
	t.Parallel()

	b := startStdio(t, Options{})
	for _, c := range recorded.Cases {
		t.Run(c.Name, func(t *testing.T) {
			p := newProject(t, c.Files)
			full := func(name string) string {
				if name == "DIR" {
					return p.dir
				}
				if name, ok := strings.CutPrefix(name, "DIR/"); ok {
					return p.path(name)
				}
				return name
			}
			var got stdioAnswer
			files := []*tailwind4.File{}
			for i, req := range c.Requests {
				req.Dir, req.From = full(req.Dir), full(req.From)
				if req.Tree != nil {
					var tree tailwind4.Tree
					if err := json.Unmarshal(req.Tree, &tree); err != nil {
						t.Fatal(err)
					}
					for _, file := range tree.Files {
						file.Path = full(file.Path)
					}
					req.Tree, files = json.RawMessage(asJSON(tree)), tree.Files
				}
				got = b.ask(req)
				if i == 0 && got.Version != 4 {
					t.Fatalf("version %d", got.Version)
				}
			}

			short := func(path string) string {
				if name, err := filepath.Rel(p.dir, path); err == nil {
					path = filepath.ToSlash(name)
				}
				return strings.Replace(path, "node_modules/tailwindcss/", "tailwindcss/", 1) // go4wind has its own
			}
			if got.Tree != nil {
				files = append(files, got.Tree.Files...)
			}
			if got.Error != nil || c.Want.Error != "" {
				reason, at := "", ""
				if got.Error != nil {
					reason = filepath.ToSlash(strings.ReplaceAll(got.Error.Reason, p.dir, "DIR"))
					if place := got.Error.Place; place != nil {
						file := files[place[0]]
						line, column := (&tailwind4.Place{File: file, Start: place[1]}).Position()
						at = fmt.Sprintf("%s:%d:%d", short(file.Path), line, column)
					}
				}
				if reason != c.Want.Error || at != c.Want.At {
					t.Errorf("error %q at %s\nwant  %q at %s", reason, at, c.Want.Error, c.Want.At)
				}
			}
			if got.Unchanged != c.Want.Unchanged {
				t.Errorf("unchanged: %v, want %v", got.Unchanged, c.Want.Unchanged)
			}
			// PostCSS keeps the byte order mark and the end of the stylesheet
			if want := strings.TrimSpace(strings.TrimPrefix(c.Want.CSS, "\ufeff")); strings.TrimSpace(got.CSS) != want {
				t.Errorf("CSS\n%s\nwant\n%s", got.CSS, want)
			}
			var nodes []string
			if got.Tree != nil {
				nodes = describe(got.Tree.Nodes, files, short, "")
			}
			if !slices.Equal(nodes, c.Want.Nodes) {
				t.Errorf("nodes\n%s\nwant\n%s", strings.Join(nodes, "\n"), strings.Join(c.Want.Nodes, "\n"))
			}
			var watched, globs []string
			for _, file := range got.Files {
				watched = append(watched, short(file))
			}
			for _, g := range got.Globs {
				globs = append(globs, short(g.Dir)+": "+g.Glob)
			}
			slices.Sort(watched)
			slices.Sort(globs)
			if !slices.Equal(watched, c.Want.Files) || !slices.Equal(globs, c.Want.Globs) {
				t.Errorf("watches %q %q\nwant    %q %q", watched, globs, c.Want.Files, c.Want.Globs)
			}
			if len(got.Warnings) > 0 {
				t.Errorf("warnings %q", got.Warnings)
			}
		})
	}
}

// ReadRecorded reads what a script in reference/tailwind4 has written.
func ReadRecorded(t *testing.T, name string, to any) {
	t.Helper()
	readRecording(t, "../testdata/tailwind4/"+name+".json.gz", to)
}

func readRecording(t *testing.T, path string, to any) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(z).Decode(to); err != nil {
		t.Fatal(err)
	}
}

// describe returns a line for each node, as the script does.
func describe(nodes []*tailwind4.TreeNode, files []*tailwind4.File, short func(string) string, indent string) (lines []string) {
	for _, n := range nodes {
		var words []string
		switch n.Type {
		case "rule":
			words = []string{n.Selector}
		case "atrule":
			words = []string{n.Name, n.Params}
		case "decl":
			if words = []string{n.Prop, n.Value}; n.Important {
				words = append(words, "!important")
			}
		case "comment":
			words = []string{n.Text}
		}
		place := "nowhere"
		if n.Source != nil {
			file := files[n.Source[0]]
			at := func(offset int) string {
				line, column := (&tailwind4.Place{File: file, Start: offset}).Position()
				return fmt.Sprintf("%d:%d(%d)", line, column, offset)
			}
			end := ""
			if !strings.Contains(n.Value, "url(") { // where npm has another one
				end = at(n.Source[2])
			}
			name := short(file.Path)
			if file.Path == "" {
				name = "<no file>"
			}
			place = fmt.Sprintf("%s %s-%s", name, at(n.Source[1]), end)
		}
		lines = append(lines, fmt.Sprintf("%s%s %s | %s", indent, n.Type, strings.Join(words, " "), place))
		lines = append(lines, describe(n.Nodes, files, short, indent+"  ")...)
	}
	return lines
}

// treeOf is what the PostCSS plugin sends for a stylesheet.
func treeOf(t *testing.T, css, path string) json.RawMessage {
	t.Helper()
	var convert func(nodes []*tailwind.Node) []*tailwind4.TreeNode
	convert = func(nodes []*tailwind.Node) (out []*tailwind4.TreeNode) {
		for _, n := range nodes {
			to := &tailwind4.TreeNode{Selector: n.Selector, Name: n.Name, Params: n.Params, Prop: n.Prop, Value: n.Value, Important: n.Important, Nodes: convert(n.Nodes)}
			to.Type = map[tailwind.NodeType]string{tailwind.RuleNode: "rule", tailwind.AtRuleNode: "atrule", tailwind.DeclNode: "decl"}[n.Type]
			at := strings.Index(css, n.Selector+n.Prop) // not the right one if there are two, which is no matter
			if n.Type == tailwind.AtRuleNode {
				at = strings.Index(css, "@"+n.Name)
			}
			to.Source = []int{0, at, at + 1}
			out = append(out, to)
		}
		return out
	}
	tree := tailwind4.Tree{Files: []*tailwind4.File{{Path: path, Text: css}}, Nodes: convert(tailwind.ParseCSS(css).Nodes)}
	text, err := json.Marshal(tree)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func asJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return err.Error()
	}
	return string(b)
}

// TestStdioOldPlugin: a project can have the PostCSS plugin of an older go4wind,
// which only builds with Tailwind 3. A stylesheet for Tailwind 4 is an error then
// that says what to do.
func TestStdioOldPlugin(t *testing.T) {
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
		if isError := got.Error != nil; isError != (at >= 0) || isError && (got.Error.Reason != needsNewPlugin || got.Error.Offset != at) {
			t.Errorf("%s: error %+v, want one at %d", css, got.Error, at)
		}
		req.Config = "tailwind.config.js"
		if got := b.ask(req); got.Error != nil {
			t.Errorf("%s with a named config: error %+v", css, got.Error)
		}
	}
	got := startStdio(t, Options{Version: 4}).ask(stdioRequest{CSS: "a { top: 0 }", From: p.path("app.css"), Dir: p.dir})
	if got.Error == nil || got.Error.Reason != needsNewPlugin || got.Error.Offset != -1 {
		t.Errorf("with Version 4: error %+v", got.Error)
	}
}

// TestStdioTailwind4Options: the options of a program that runs a Node build with
// Stdio count for Tailwind 4 too.
func TestStdioTailwind4Options(t *testing.T) {
	p := newProject(t, map[string]string{"a.html": "p-[1px]", "plugin.js": "module.exports = ({ addUtilities }) => addUtilities(eval('({})'))"})
	ask := func(o Options, css string) stdioAnswer {
		t.Helper()
		return startStdio(t, o).ask(stdioRequest{Tree: treeOf(t, css, p.path("app.css")), From: p.path("app.css"), Dir: p.dir})
	}
	const css = "@tailwind utilities;"
	if got := ask(Options{Candidates: []string{"p-[2px]"}}, css); got.Tree == nil || len(got.Files)+len(got.Globs) > 0 || !strings.Contains(asJSON(got.Tree), `"2px"`) || strings.Contains(asJSON(got.Tree), `"1px"`) {
		t.Errorf("with Candidates: %s", asJSON(got))
	}
	if got := ask(Options{Minify: true}, css); got.Tree != nil || !strings.HasSuffix(got.CSS, "\n.p-\\[1px\\]{padding:1px}") {
		t.Errorf("with Minify: %s", asJSON(got))
	}
	if got := ask(Options{Browsers: []string{"chrome 99"}}, css+"@theme { --color-a: oklch(60% .2 250) } .a { color: var(--color-a) }"); got.Tree != nil || !strings.Contains(got.CSS, "--color-a: #0083e3;") {
		t.Errorf("with Browsers: %s", asJSON(got))
	}
	if got := ask(Options{}, "@plugin './plugin.js';"+css); got.Error == nil || !strings.Contains(got.Error.Reason, "plugin.js:1:") || !strings.Contains(got.Error.Reason, "The command go4windjs") {
		t.Errorf("with a plugin that needs a JavaScript engine: %s", asJSON(got))
	}
	loads := Options{LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
		return tailwind4.Module{Plugin: &tailwind.PluginDef{}}, nil
	}}
	if got := ask(loads, "@plugin './plugin.js';"+css); got.Error != nil {
		t.Errorf("with LoadModule: %+v", got.Error)
	}
	if got := startStdio(t, Options{}).ask(stdioRequest{Tree: json.RawMessage(`{"nodes": 1}`), Dir: p.dir}); got.Error == nil {
		t.Error("no error for a tree that is none")
	}
	p.write("a.html", "")
	if got := ask(Options{}, css); got.Error != nil || len(got.Warnings) > 0 {
		t.Errorf("without classes, where Tailwind says nothing: %s", asJSON(got))
	}
	if got := ask(Options{}, "a { top: 0 } @import url('https://example.com/a.css');"+css); got.Error != nil || len(got.Warnings) > 0 {
		t.Errorf("with a late @import, which bundlers move: %s", asJSON(got))
	}
}

// TestStdioTailwind4Modules: the stylesheets of a Node build share a plugin, because loading
// it can take seconds. It is loaded again when one of its files has changed, and unless it
// says that this is all it depends on, also when a stylesheet has.
func TestStdioTailwind4Modules(t *testing.T) {
	for _, repeatable := range []func() bool{nil, func() bool { return false }, func() bool { return true }} {
		p := newProject(t, map[string]string{"plugin.js": "1", "late.txt": "a", "sub/x.css": ""})
		loaded := 0
		b := startStdio(t, Options{LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
			loaded++
			_, err := r.ReadFile(p.path("plugin.js"))
			return tailwind4.Module{Repeatable: repeatable, Plugin: &tailwind.PluginDef{Handler: func(api *tailwind.PluginAPI) {
				text, _ := r.ReadFile(p.path("late.txt")) // when a stylesheet runs it
				api.AddUtilities(tailwind.NewObj(".late", tailwind.NewObj("content", string(text))), nil)
			}}}, err
		}})
		ask := func(file, css string) {
			t.Helper()
			text, _ := os.ReadFile(p.path("late.txt"))
			got := b.ask(stdioRequest{Tree: treeOf(t, css, p.path(file)), From: p.path(file), Dir: p.dir})
			if got.Error != nil || !strings.Contains(asJSON(got.Tree), `"value":"`+string(text)+`"`) || !slices.Equal(got.Files, []string{p.path("late.txt"), p.path("plugin.js")}) {
				t.Errorf("%s: answered %s", file, asJSON(got))
			}
		}
		for i, c := range []struct {
			edit func()
			want int
		}{
			{func() {}, 1},
			{func() {}, 1},
			{func() { p.write("plugin.js", "2") }, 2},
			{func() { p.write("late.txt", "b") }, 3},
		} {
			c.edit()
			ask("a.css", "@plugin './plugin.js'; .a { @apply late }")
			ask("sub/b.css", "@plugin '../plugin.js'; .b { @apply late }")
			ask("sub/c.css", "@plugin '../plugin.js'; .c { @apply late }")
			if loaded != c.want {
				t.Errorf("after step %d it was loaded %d times, want %d", i, loaded, c.want)
			}
		}
		ask("a.css", "@plugin './plugin.js'; .new { @apply late }")
		ask("sub/b.css", "@plugin '../plugin.js'; .new { @apply late }")
		want := 4
		if repeatable != nil && repeatable() {
			want = 3
		}
		if loaded != want {
			t.Errorf("after an edit of two stylesheets it was loaded %d times, want %d", loaded, want)
		}
	}
}

// TestStdioTailwind4Missing: the plugins hear which folders and files a stylesheet names that
// are not there yet, so that a build starts when they come.
func TestStdioTailwind4Missing(t *testing.T) {
	p := newProject(t, map[string]string{"web/src/there/a.html": "flex", "web/src/b.html": "grid"})
	const css = `@import "tailwindcss";
		@source "../../views";
		@source "../a/{b,c}/*.html";
		@source "./one.html";
		@source "./there";
		@source "./b.html";
		@source "./there/**/*.none";
		@source not "./nobody";
		@source inline("m-1");`
	file, dir := p.path("web/src/app.css"), p.path("web")
	b := startStdio(t, Options{})
	expect := func(css, reason string, names ...string) {
		t.Helper()
		want := []string{}
		for _, name := range names {
			want = append(want, p.path(name))
		}
		for tool, req := range map[string]stdioRequest{
			"PostCSS": {Tree: treeOf(t, css, file), From: file, Dir: dir},
			"webpack": {CSS: css, From: file, Dir: dir, Webpack: &webpackRequest{File: file}},
		} {
			got := b.ask(req)
			if (got.Error == nil) != (reason == "") || got.Error != nil && got.Error.Reason != reason {
				t.Errorf("%s: error %v, want %q", tool, got.Error, reason)
			}
			if !slices.Equal(got.Missing, want) {
				t.Errorf("%s: missing %q, want %q", tool, got.Missing, want)
			}
		}
	}
	expect(css, "", "views", "web/a/b", "web/a/c", "web/src/one.html")
	expect(`@import "tailwindcss" source("../../views/**/*.html");`, "The `source(../../views/**/*.html)` does not exist or is not a directory.", "views")
	expect(`@import "tailwindcss" source("./there");`, "")
}

// TestStdioAwaited: when a name leads to no file, webpack hears which files can end that.
// esbuild waits for a file that is not there like for any other, but for a folder only in the
// one that it is in.
func TestStdioAwaited(t *testing.T) {
	const css = "@import 'tailwindcss/utilities' source(none);\n"
	p := newProject(t, map[string]string{"web/plugin.js": "module.exports = require('./values.js')", "web/a.html": "flex"})
	file, dir := p.path("web/app.css"), realPath(p.dir)
	b := startStdio(t, Options{})
	for _, tt := range []struct{ css, want, folder string }{
		{"@import './late.css';", "web/late.css", ""},
		{"@import '../parts/late';", "parts/late.css", ""},
		{"@import 'ui/late.css';", "node_modules/ui/package.json", ""},
		{"@plugin './late';", "web/late.ts", ""},
		{"@config './plugin.js';", "web/values.js", ""},
		{"@source '../views/late';", "views/late", "."},
		{"@source './**/*.html';", "", "web"},
	} {
		req := stdioRequest{CSS: css + tt.css, From: file, Dir: p.dir, Webpack: &webpackRequest{File: file}}
		got := b.ask(req)
		if isLate := slices.Contains(got.Missing, filepath.Join(dir, tt.want)); isLate != (tt.want != "") || (got.Error != nil) != (tt.folder == "") {
			t.Errorf("%s: webpack waits for %q, error %v", tt.css, got.Missing, got.Error)
		}
		if there := filepath.Join(dir, "web/plugin.js"); slices.Contains(got.Missing, there) {
			t.Errorf("%s: webpack waits for %s to come, which is there", tt.css, there)
		}
		req.Webpack, req.Bundler = nil, &bundlerRequest{}
		got = b.ask(req)
		if tt.folder == "" {
			if !slices.Contains(got.Files, filepath.Join(dir, tt.want)) || got.Missing != nil {
				t.Errorf("%s: esbuild waits for %q, and %q is missing", tt.css, got.Files, got.Missing)
			}
		} else if !slices.Contains(got.Globs, stdioGlob{filepath.Join(dir, tt.folder), "*"}) {
			t.Errorf("%s: esbuild looks at %q", tt.css, got.Globs)
		}
	}
}

// TestStdioTailwind4Places: PostCSS counts the places in a file from after its
// byte order mark.
func TestStdioTailwind4Places(t *testing.T) {
	p := newProject(t, map[string]string{"b.css": "\ufeff.b { top: 0 }"})
	got := startStdio(t, Options{}).ask(stdioRequest{Tree: treeOf(t, "@import './b.css';", p.path("app.css")), From: p.path("app.css"), Dir: p.dir})
	want := `{"files":[{"path":` + asJSON(p.path("b.css")) + `,"text":".b { top: 0 }"}],"nodes":[` +
		`{"type":"comment","text":"! tailwindcss v` + tailwind4.Version + ` | MIT License | https://tailwindcss.com "},` +
		`{"type":"rule","selector":".b","nodes":[{"type":"decl","prop":"top","value":"0","source":[1,5,12]}],"source":[1,0,3]}]}`
	if asJSON(got.Tree) != want {
		t.Errorf("tree %s\nwant %s", asJSON(got.Tree), want)
	}
}

// TestPluginWords: Tailwind 4 looks for class names in all files of a project. The
// ones with the plugins for Node are left out, because a project's own utilities can
// have any name. npm's Tailwind doesn't leave them out, so no word in them is a class.
func TestPluginWords(t *testing.T) {
	const css = "@theme { --spacing: 1px }\n@tailwind utilities;\n"
	for name, tt := range map[string]struct{ start, css string }{
		"left out":     {"", css + "@utility program { top: 0 }"},
		"not left out": {"\n", css},
	} {
		p := newProject(t, map[string]string{"app.css": tt.css})
		for file, plugin := range map[string]string{"go4wind.cjs": PostCSSPlugin, "go4wind.js": VitePlugin, "go4wind-loader.cjs": WebpackLoader, "go4wind-tailwind.js": BunPlugin} {
			p.write(file, tt.start+plugin)
		}
		res, err := Build(Options{Dir: p.dir, Input: p.path("app.css")})
		if err != nil || strings.Contains(res.CSS, "{") {
			t.Errorf("%s: error %v, stylesheet:\n%s", name, err, res.CSS)
		}
	}
}

// TestStdioTailwind4Many: a build can have any number of stylesheets, but only
// the last ones stay in memory.
func TestStdioTailwind4Many(t *testing.T) {
	p := newProject(t, nil)
	s := newStdio(Options{}, io.Discard)
	for i := range 3 * maxSheets {
		if i%3 == 0 {
			i = 0
		}
		css := fmt.Sprintf(".a%d { @variant hover { top: 0 } }", i)
		path := p.path(fmt.Sprintf("%d.module.css", i))
		got := s.answer(stdioRequest{Tree: treeOf(t, css, path), From: path, Dir: p.dir})
		if got.Error != nil || !strings.Contains(asJSON(got.Tree), fmt.Sprintf(".a%d:hover", i)) && !strings.Contains(asJSON(got.Tree), fmt.Sprintf(".a%d", i)) {
			t.Fatalf("%s: %s", css, asJSON(got))
		}
	}
	if len(s.sheets) != maxSheets || !strings.HasSuffix(s.sheets[maxSheets-1].from, "149.module.css") || !slices.ContainsFunc(s.sheets, func(b sheetBuilder) bool { return filepath.Base(b.from) == "0.module.css" }) {
		t.Errorf("%d stylesheets are in memory", len(s.sheets))
	}
}

// TestStdioTailwind4Libraries: a Node build with Tailwind 4 gets the classes of
// the component libraries that Go files in the project import, and watches those
// of their files that can change.
func TestStdioTailwind4Libraries(t *testing.T) {
	offline(t)
	p := newProject(t, nil)
	tree(t, p.dir, "ui", ui)
	tree(t, p.dir, "templ", templStub)
	besideFrontEnd(t, p.dir)
	css := "@tailwind utilities;\n@theme { --spacing: 1px }\n@source '../app';"
	req := stdioRequest{Tree: treeOf(t, css, p.path("web/app.css")), From: p.path("web/app.css"), Dir: p.path("web")}
	b := startStdio(t, Options{})
	for _, class := range []string{"p-1", "p-10"} {
		p.write("ui/button/button.templ", strings.Replace(ui["button/button.templ"], "p-1", class, 1))
		got := b.ask(req)
		if out := asJSON(got.Tree); got.Error != nil || len(got.Warnings) > 0 || !strings.Contains(out, `".`+class+`"`) || !strings.Contains(out, `".p-7"`) {
			t.Errorf("answered %s, want classes %s and p-7", asJSON(got), class)
		}
		for _, file := range []string{"app/go.mod", "ui/go.mod", "ui/button/button.templ", "ui/internal/styles/styles.go"} {
			if !slices.Contains(got.Files, p.path(file)) {
				t.Errorf("files %q, want %s among them", got.Files, file)
			}
		}
	}
	if got := startStdio(t, Options{NoLibraries: true}).ask(req); got.Error != nil || strings.Contains(asJSON(got.Tree), `".p-7"`) {
		t.Errorf("without libraries: answered %s", asJSON(got))
	}

	// What is wrong with the libraries is said once for all stylesheets, and what is wrong
	// with a stylesheet each time
	p.write("app/views/more.templ", "package views\n\nimport \"example.com/app/db\"\n\ntempl More(u db.User) {}\n")
	const noEffect = "\n* { padding: 0 }"
	for _, c := range []struct {
		file, css string
		warnings  int
	}{{"app.css", css, 1}, {"app.css", css, 0}, {"more.css", css + noEffect, 1}, {"more.css", css + noEffect + " ", 1}} {
		from := p.path("web/" + c.file)
		got := b.ask(stdioRequest{Tree: treeOf(t, strings.Replace(c.css, "@tailwind utilities;", "@layer utilities { @tailwind utilities; }", 1), from), From: from, Dir: p.path("web")})
		if got.Error != nil || len(got.Warnings) != c.warnings {
			t.Errorf("%s: error %v, warnings %q, want %d", c.file, got.Error, got.Warnings, c.warnings)
		}
	}
}
