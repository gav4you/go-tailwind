package go4wind

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// nodeBuild asks a Stdio for stylesheets, as the PostCSS plugin does.
type nodeBuild struct {
	t   *testing.T
	in  chan<- []byte // written while the answers are read, as Node does it
	out *bufio.Reader
}

// startStdio starts a Stdio. It changes the folder of the whole program while it builds. So a test
// that runs next to others reads what is in ../testdata before its t.Parallel().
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
	lines, written := make(chan []byte, 1000), make(chan error)
	go func() {
		var err error
		for line := range lines {
			_, e := requests.Write(line)
			err = cmp.Or(err, e)
		}
		requests.Close()
		written <- err
	}()
	t.Cleanup(func() {
		close(lines)
		if err := cmp.Or(<-done, <-written); err != nil {
			t.Error(err)
		}
		answers.Close()
	})
	return &nodeBuild{t, lines, bufio.NewReader(answers)}
}

func (b *nodeBuild) ask(req stdioRequest) (a stdioAnswer) {
	b.t.Helper()
	return b.askWith(req, nil)
}

// askWith is ask for a request that Stdio can have questions about.
func (b *nodeBuild) askWith(req stdioRequest, find func(fileQuestion) string) (a stdioAnswer) {
	b.t.Helper()
	req.ID = rand.Int()
	b.write(req)
	if a = b.answer(find); a.ID != req.ID {
		b.t.Fatalf("answer %d to request %d", a.ID, req.ID)
	}
	return a
}

// askAtOnce asks for all of the stylesheets at once.
func (b *nodeBuild) askAtOnce(requests []stdioRequest, find func(fileQuestion) string) []stdioAnswer {
	b.t.Helper()
	for i, req := range requests {
		req.ID = i
		b.write(req)
	}
	answers := make([]stdioAnswer, len(requests))
	for range requests {
		a := b.answer(find)
		answers[a.ID] = a
	}
	return answers
}

// answer returns the next answer, after it has answered the questions before that.
func (b *nodeBuild) answer(find func(fileQuestion) string) (a stdioAnswer) {
	b.t.Helper()
	for {
		line := b.read()
		var q stdioQuestion
		if err := json.Unmarshal(line, &q); err != nil {
			b.t.Fatal(err)
		}
		if q.Find == (fileQuestion{}) {
			if err := json.Unmarshal(line, &a); err != nil {
				b.t.Fatal(err)
			}
			return a
		}
		if find == nil {
			b.t.Fatalf("asks for %+v", q.Find)
		}
		b.write(stdioRequest{ID: q.ID, Found: find(q.Find)})
	}
}

func (b *nodeBuild) write(req stdioRequest) {
	b.t.Helper()
	line, err := json.Marshal(req)
	if err != nil {
		b.t.Fatal(err)
	}
	b.in <- append(line, '\n')
}

func (b *nodeBuild) read() []byte {
	b.t.Helper()
	line, err := b.out.ReadBytes('\n')
	if err != nil {
		b.t.Fatal(err)
	}
	return line
}

// TestStdio: the PostCSS plugin gets what tailwindcss makes of the same
// stylesheets, with the same places and files to watch
// (reference/make-postcss-plugin-fixtures.cjs).
func TestStdio(t *testing.T) {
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
		Files  map[string]string
		Sheets []struct{ Name, File, CSS string }
		Cases  []struct {
			Name, Config, File string
			PostCSS            string
			NoFile             bool
			After              []string // the names of the sheets that are built before it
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
	var nodes map[string]any
	read("nodes.json", &nodes)
	t.Parallel()

	p := newProject(t, in.Files)
	b := startStdio(t, Options{})
	for _, c := range in.Cases {
		want := expected[c.Name]
		want.CSS = strings.TrimPrefix(want.CSS, "\ufeff") // the plugin keeps it
		if len(c.After) > 0 {
			p = newProject(t, in.Files)
		}
		for _, name := range c.After {
			for _, sheet := range in.Sheets {
				if sheet.Name == name {
					b.ask(stdioRequest{CSS: sheet.CSS, From: p.path(sheet.File), Dir: p.dir, Config: c.Config})
				}
			}
		}
		req := stdioRequest{CSS: want.Request, From: p.path(cmp.Or(c.File, "styles/app.css")), Dir: p.dir, Config: c.Config, PostCSS: c.PostCSS}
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
		// The plugin of 1.0 and 1.1 asks for that. Newer ones want the nodes.
		req.Nodes = true
		var root any
		if a := b.ask(req); a.CSS != "" || a.Sources == nil || len(a.Sources) > 0 {
			t.Errorf("%s: the CSS comes with the nodes", c.Name)
		} else if err := json.Unmarshal(a.Root, &root); err != nil {
			t.Error(err)
		} else if !reflect.DeepEqual(root, nodes[c.Name]) {
			t.Errorf("%s: nodes\n%s\nwant\n%s", c.Name, asJSON(root), asJSON(nodes[c.Name]))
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

// TestStdioLayers: with Tailwind 3, the stylesheet of a component can use the classes
// in the @layer rules of the main one, when a build asks for all at once and after
// each edit in a dev server.
func TestStdioLayers(t *testing.T) {
	t.Parallel()
	config := func(brand string) string {
		return "module.exports = { theme: { colors: { brand: '" + brand + "' } } }"
	}
	p := newProject(t, map[string]string{"tailwind.config.js": config("red")})
	request := func(name, css string) stdioRequest {
		return stdioRequest{CSS: css, From: p.path(name), Dir: p.dir}
	}
	main := func(rules string) stdioRequest {
		return request("app.css", "@tailwind components;\n@layer components { .btn { @apply fill-brand; "+rules+" } }")
	}
	component := func(i int) stdioRequest {
		return request(fmt.Sprintf("%d.vue?vue&type=style&index=0&lang.css", i), ".title { @apply btn }")
	}
	b := startStdio(t, Options{})
	requests := []stdioRequest{main("top: 0")}
	for i := range 40 {
		requests = append(requests, component(i))
	}
	check := func(what string, got stdioAnswer, want string) {
		t.Helper()
		if css := strings.Join(strings.Fields(got.CSS), " "); got.Error != nil || css != want {
			t.Errorf("%s: error %+v, CSS %s, want %s", what, got.Error, css, want)
		}
	}
	for i, got := range b.askAtOnce(requests, nil)[1:] {
		check(fmt.Sprintf("component %d", i), got, ".title { fill: red; top: 0 }")
	}

	b.ask(main("left: 0"))
	check("after an edit", b.ask(component(1)), ".title { fill: red; left: 0 }")
	if got := b.ask(main("bottom: 0 } } .a { .b { @apply nope")); got.Error == nil {
		t.Error("no error for an unknown class")
	}
	check("after a mistake", b.ask(component(1)), ".title { fill: red; left: 0 }")
	p.write("tailwind.config.js", config("blue"))
	check("after an edit of the config, before the main stylesheet", b.ask(component(1)), ".title { fill: blue; left: 0 }")
	b.ask(main("right: 0"))
	check("after the main stylesheet", b.ask(component(1)), ".title { fill: blue; right: 0 }")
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
					if (got.Error != nil) != (err != nil) || err != nil && !strings.HasSuffix(withoutReason(err), got.Error.Reason) || got.CSS != want.CSS {
						t.Fatalf("after edit %d (%s), %s: error %+v, want %v; CSS\n%s\nwant\n%s", i, did, sheet, got.Error, err, got.CSS, want.CSS)
					}
					for _, w := range got.Warnings {
						if w != tailwind.NoUtilities && !slices.Contains(want.Warnings, w) {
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
	p.write("tailwind.config.js", "module.exports = { content: ['./*.html'] }")
	ask("@tailwind utilities;", tailwind.NoUtilities)
	ask("@tailwind utilities;")
	p.write("a.html", "p-1")
	ask("@tailwind utilities;")
	p.write("tailwind.config.js", "module.exports = { content: ['./*.html'], plugins: [() => console.warn('An old plugin')] }")
	ask("@tailwind utilities;", "An old plugin")
	ask("@tailwind utilities; @layer utilities { .own { top: 0 } }")
	p.write("tailwind.config.js", "module.exports = { content: ['./*.html'] }")
	ask("@tailwind utilities;")
}

// TestStdioOptions: a program can give a Node build what it wrote in Go, and a
// config that needs a JavaScript engine is an error that says what has one.
func TestStdioOptions(t *testing.T) {
	p := newProject(t, map[string]string{"a.html": "p-1", "tailwind.config.js": "module.exports = { content: require('os').homedir() }"})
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
	vite := asJSON(stdioRequest{CSS: "@import './b.css'; @tailwind utilities;", Dir: p.dir, Vite: &viteRequest{File: p.path("app.css")}})
	var out bytes.Buffer
	if err := Stdio(Options{}, strings.NewReader(vite), &out); err != nil || !strings.Contains(out.String(), "unexpected EOF") {
		t.Errorf("error %v when the Node build ends before it answers a question, after\n%s", err, &out)
	}
	in, full := io.Pipe()
	in.CloseWithError(errors.New("no more room"))
	if err := Stdio(Options{}, strings.NewReader(asJSON(req)), full); err == nil || err.Error() != "no more room" {
		t.Errorf("error %v when an answer can't be written", err)
	}
}

// TestStdioUnread: Stdio goes on to read requests while an answer waits for the Node
// build, which may write all of them first.
func TestStdioUnread(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"a.html": "p-[1px]"})
	in, requests := io.Pipe()
	answers, out := io.Pipe()
	go func() { out.CloseWithError(Stdio(Options{}, in, out)) }()
	defer time.AfterFunc(time.Minute, func() { requests.Close() }).Stop()
	var first [1]byte
	for id := range 3 {
		req := stdioRequest{ID: id, CSS: "@tailwind utilities;", From: p.path("app.css"), Dir: p.dir, Vite: &viteRequest{File: p.path("app.css")}}
		if _, err := io.WriteString(requests, asJSON(req)); err != nil {
			t.Fatalf("request %d: %v", id, err)
		}
		if id == 0 {
			io.ReadFull(answers, first[:]) // the rest of the answer waits now
		}
	}
	requests.Close()
	if rest, err := io.ReadAll(answers); err != nil || bytes.Count(rest, []byte("padding: 1px")) != 3 {
		t.Errorf("error %v, after %s%s", err, first, rest)
	}
}

// TestStdioFolders: each stylesheet is made in the folder that its request names, also
// when several are made at the same time.
func TestStdioFolders(t *testing.T) {
	p := newProject(t, map[string]string{"a/x": "", "b/x": "", "start/x": ""})
	t.Chdir(p.path("start"))
	folder := func() string {
		dir, err := os.Getwd()
		if err != nil {
			t.Error(err)
		}
		return filepath.Base(dir)
	}
	o := Options{LoadModule: func(tailwind4.ModuleRequest) (tailwind4.Module, error) {
		return tailwind4.Module{Plugin: &tailwind.PluginDef{Handler: func(api *tailwind.PluginAPI) {
			before := folder()
			time.Sleep(time.Millisecond)
			api.AddUtilities(tailwind.NewObj(".in-"+before+"-"+folder(), tailwind.NewObj("top", "0")), nil)
		}}}, nil
	}}
	var requests []stdioRequest
	var classes []string
	for range 10 {
		for _, dir := range []string{"a", "b", "start"} {
			class := "in-" + dir + "-" + dir
			req := stdioRequest{CSS: "@plugin '@tailwindcss/forms'; .x { @apply " + class + " }", Dir: p.dir, Vite: &viteRequest{File: p.path("app.css")}}
			if dir != "start" { // where the program is without a name
				req.Cwd = p.path(dir)
			}
			requests, classes = append(requests, req), append(classes, class)
		}
	}
	for i, got := range startStdio(t, o).askAtOnce(requests, nil) {
		if got.Error != nil {
			t.Errorf("%s: %s", classes[i], got.Error.Reason)
		}
	}
	if got := folder(); got != "start" {
		t.Errorf("the program is in %s at the end", got)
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

	// What is wrong with them is said once
	p.write("app/views/more.templ", "package views\n\nimport \"example.com/app/db\"\n\ntempl More(u db.User) {}\n")
	for _, want := range []string{"classes from example.com/app/db may be missing: the project has no Go files there", ""} {
		if got := b.ask(req); got.Error != nil || !strings.HasPrefix(strings.Join(got.Warnings, "\n"), want) || want == "" && len(got.Warnings) > 0 {
			t.Errorf("error %+v, warnings %q, want %q", got.Error, got.Warnings, want)
		}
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
	slices.Sort(lines[:2])                          // they start with the ID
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
