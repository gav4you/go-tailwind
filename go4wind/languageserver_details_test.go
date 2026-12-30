package go4wind

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/internal/lsp"
)

// TestEditorAbilities: an editor only asks for what the server says that it can do. One that hears
// of folds or colors doesn't use its own any more, so they are only there if somebody wants them.
func TestEditorAbilities(t *testing.T) {
	const (
		all = `{"capabilities":{"positionEncoding":"%s","textDocumentSync":{"openClose":true,"change":2,"save":true},"hoverProvider":true,"colorProvider":true,` +
			`"completionProvider":{"triggerCharacters":["\"","'","` + "`" + `"," ",".","[","(","]",")","!","/",":","-","@","_"],"resolveProvider":true},` +
			`"documentLinkProvider":{},"codeLensProvider":{},"codeActionProvider":{"codeActionKinds":["quickfix","source.fixAll.go4wind","refactor.rewrite.sortClasses","source.sortClasses.go4wind"]},%s` +
			`"workspace":{"workspaceFolders":{"supported":true,"changeNotifications":true}}},"serverInfo":{"name":"go4wind"}}`
		folds  = `"foldingRangeProvider":true,`
		colors = `"semanticTokensProvider":{"legend":{"tokenTypes":["keyword","property","number","operator","class"],"tokenModifiers":[]},"full":true},`
	)
	dir := writeProject(t, "\n-- app.css --\n@import \"tailwindcss\";\n").Dir
	for _, x := range []struct {
		eo                  EditorOptions
		can, encoding, more string
	}{
		{EditorOptions{}, `{}`, "utf-16", ""},
		{EditorOptions{Fold: 1}, `{}`, "utf-16", folds},
		{EditorOptions{Colors: true}, `{"general": {"positionEncodings": ["utf-16", "utf-8"]}}`, "utf-8", colors},
	} {
		c := connectEditor(t, Options{}, dir, nil, x.eo)
		got := string(c.request("initialize", fmt.Sprintf(`{"rootUri": %q, "capabilities": %s}`, lsp.URIOf(dir), x.can)))
		c.stop()
		if want := fmt.Sprintf(all, x.encoding, x.more); got != want {
			t.Errorf("%+v: got\n%s\nwant\n%s", x.eo, got, want)
		}
	}
}

// TestEditorTags: an editor greys out what has no effect, and strikes through what is old.
func TestEditorTags(t *testing.T) {
	t.Parallel()
	c := editor(t, `
-- package.json --
{}
-- app.css --
@import "tailwindcss";
@variant dark (&:is(.dark *));
.a { @apply w-4 w-[1rem] flx; }
`, `{}`)
	c.openFile("app.css")
	c.shows("app.css", `
2:1-9 deprecatedAtRule: @variant is the older name of @custom-variant for a variant of your own
3:17-25 suggestCanonicalClasses: "w-[1rem]" is there twice, also in its shorter form
3:26-29 invalidApply: can't apply the unknown class "flx"; did you mean "flex"?
`)
	var got []string
	for _, d := range c.last.Diagnostics {
		got = append(got, fmt.Sprint(d.Tags))
	}
	if want := "[2] [1] []"; strings.Join(got, " ") != want {
		t.Errorf("got the tags %s, want %s", got, want)
	}
}

// TestEditorSassInApply: values of a preprocessor in @apply are no class names.
func TestEditorSassInApply(t *testing.T) {
	t.Parallel()
	c := editor(t, "\n-- package.json --\n{}\n-- tailwind.config.js --\nmodule.exports = { content: ['*.html'] }\n-- app.scss --\n@tailwind utilities;\n.a { @apply $some #{$more} flx; }\n", `{}`)
	c.openFile("app.scss")
	c.shows("app.scss", `
2:28-31 invalidApply: can't apply the unknown class "flx"; did you mean "flex"?
`)
}

// TestEditorNotes: next to a problem an editor shows which other classes it is about.
func TestEditorNotes(t *testing.T) {
	t.Parallel()
	c := editor(t, "\n-- package.json --\n{}\n-- app.css --\n@import \"tailwindcss\";\n-- a.html --\n<p class=\"h-4 flex w-4 mx-2 block my-2\"></p>\n", `{}`)
	c.openFile("a.html")
	c.shows("a.html", `
1:11-14 suggestFewerClasses: "h-4 w-4" can be written as "size-4"
1:24-28 suggestFewerClasses: "mx-2 my-2" can be written as "m-2"
`)
	var got []string
	for _, d := range c.last.Diagnostics {
		for _, r := range d.Related {
			got = append(got, fmt.Sprintf("%d-%d %s", r.Location.Range.Start.Character+1, r.Location.Range.End.Character+1, r.Message))
		}
	}
	if want := "20-23 \"w-4\" goes\n35-39 \"my-2\" goes"; strings.Join(got, "\n") != want {
		t.Errorf("got the notes\n%s\nwant\n%s", strings.Join(got, "\n"), want)
	}
}

// TestEditorAppliesOld: why a class can't be used in @apply, also if it is not simply unknown.
func TestEditorAppliesOld(t *testing.T) {
	t.Parallel()
	c := editor(t, "\n-- package.json --\n{}\n-- app.css --\n@import \"tailwindcss\";\n.a { @apply bg-opacity-50 hoverr:flex flx; }\n", `{}`)
	c.openFile("app.css")
	c.shows("app.css", `
2:13-26 invalidApply: "bg-opacity-50" is not in Tailwind 4, where opacities are written as in "bg-black/50"
2:27-38 invalidApply: can't apply the unknown variant "hoverr" in "hoverr:flex"; did you mean "hover:flex"?
2:39-42 invalidApply: can't apply the unknown class "flx"; did you mean "flex"?
`)
}

// TestEditorRootFontSize: how many pixels a rem has decides which names are the same, also when
// somebody changes that while the editor runs.
func TestEditorRootFontSize(t *testing.T) {
	t.Parallel()
	c := editor(t, "\n-- package.json --\n{}\n-- app.css --\n@import \"tailwindcss\";\n-- a.html --\n<p class=\"w-[16px] h-[10px]\"></p>\n", `{}`)
	c.openFile("a.html")
	c.shows("a.html", `
1:11-19 suggestCanonicalClasses: "w-[16px]" can be written as "w-4"
1:20-28 suggestCanonicalClasses: "h-[10px]" can be written as "h-2.5"
`)
	c.mu.Lock()
	c.settings["tailwindCSS"] = json.RawMessage(`{"rootFontSize": 10}`)
	c.mu.Unlock()
	c.tell("workspace/didChangeConfiguration", `{"settings": null}`)
	c.shows("a.html", `
1:20-28 suggestCanonicalClasses: "h-[10px]" can be written as "h-4"
`)
}

// TestEditorOwnShorter: a class with a name of Tailwind's that the project has rules for stays as
// it is.
func TestEditorOwnShorter(t *testing.T) {
	t.Parallel()
	c := editor(t, "\n-- package.json --\n{}\n-- app.css --\n@import \"tailwindcss\";\n-- site.css --\n.flex-shrink-0 { color: red }\n-- a.html --\n<p class=\"flex-shrink-0 flex-grow-0\"></p>\n", `{}`)
	c.openFile("a.html")
	c.shows("a.html", `
1:25-36 suggestCanonicalClasses: "flex-grow-0" can be written as "grow-0"
`)
}

// TestEditorPagesApart: pages in a folder such as docs can have styles that nobody sees here.
func TestEditorPagesApart(t *testing.T) {
	t.Parallel()
	const page = `<div class="flex items-center"><div class="flex-1"><p class="truncate">{{.Name}}</p></div><b>1</b></div>`
	c := editor(t, "\n-- package.json --\n{}\n-- app.css --\n@import \"tailwindcss\";\n-- docs/a.html --\n"+page+"\n-- views/a.html --\n"+page+"\n", `{}`)
	c.openFile("views/a.html")
	c.shows("views/a.html", `
1:32-36 textNotCut: "truncate" in line 1 cuts nothing off, because this <div> is never narrower than the text in it; add "min-w-0"
`)
	c.openFile("docs/a.html")
	c.shows("docs/a.html", "")
}

// TestEditorTypedReference: a stylesheet that names another one with @reference is a project of its
// own once that is saved. Until then it goes with those around it.
func TestEditorTypedReference(t *testing.T) {
	t.Parallel()
	c := editor(t, `
-- package.json --
{}
-- app.css --
@import "tailwindcss";
@theme { --color-own: #111111; }
-- parts/button.css --
.a { color: red; }
`, `{}`)
	c.openFile("parts/button.css")
	c.shows("parts/button.css", "")
	const text = "@reference \"../app.css\";\n.a { @apply text-own; }\n"
	for _, isSaved := range []bool{false, true} {
		c.write("parts/button.css", text)
		if isSaved {
			c.save("parts/button.css", text, true)
		}
		if got := c.hovers("parts/button.css", strings.Replace(text, "text-own", "¦text-own", 1)); !strings.Contains(got, "#111111") {
			t.Errorf("saved %t: got %q", isSaved, got)
		}
	}
	c.shows("parts/button.css", "")
}

// TestEditorShowsMistakes: what stops a build is shown where it is, whether that file is open or
// not. A mistake that names no place is at the start of the file that it names, or else of the
// stylesheet.
func TestEditorShowsMistakes(t *testing.T) {
	const (
		config  = "module.exports = {\n  content: ['*.html'],\n  plugins: [({ addVariant }) => addVariant('a', '&:hover}')],\n}\n"
		charset = "-- app.css --\n@charset \"utf-8\";\n@import \"./b.css\";\n@tailwind base;\n-- b.css --\n@charset \"utf-16\";\n"
	)
	for _, x := range []struct{ files, file, want string }{
		{"-- app.css --\n@import \"tailwindcss\";\n@import \"./none.css\";\n", "app.css", "2:1-21 buildError: Can't resolve './none.css' in 'DIR'"},
		{"-- app.css --\n@import \"tailwindcss\";\n\n@plugin \"./none.js\";\n", "app.css", "3:1-20 buildError: Can't resolve './none.js' in 'DIR'"},
		{"-- app.css --\n@import \"tailwindcss\";\n@import \"./b.css\";\n-- b.css --\n.b { top: 0 }\n@reference \"./none.css\";\n", "b.css", "2:1-24 buildError: Can't resolve './none.css' in 'DIR'"},
		{"-- app.css --\n/* */\n@import \"./none.css\";\n@tailwind base;\n", "app.css", "2:1-21 buildError: Failed to find './none.css'\n  in [\n    DIR\n  ]"},
		{"-- app.css --\n@import \"./b.css\";\n@tailwind base;\n-- b.css --\n\n@import \"./none.css\";\n", "b.css", "2:1-21 buildError: Failed to find './none.css'\n  in [\n    DIR\n  ]"},
		{"-- tailwind.config.js --\n\nmodule.exports = { presets: 1 }\n-- app.css --\n@tailwind base;\n", "tailwind.config.js", "1:1-1 buildError: config: presets is not a list"},
		{"-- tailwind.config.js --\n" + config + "-- app.css --\n\n.a { top: 0 }\n@tailwind base;\n", "app.css", "1:1-1 buildError: Your { and } are unbalanced."},
		{charset, "app.css", "1:1-17 buildError: Incompatable @charset statements:\n  \"utf-16\" specified in DIR/b.css\n  \"utf-8\" specified in DIR/app.css"},
	} {
		t.Run(x.want, func(t *testing.T) {
			t.Parallel()
			for _, open := range []string{"a.html", "app.css", x.file} {
				c := editor(t, "\n-- package.json --\n{}\n"+x.files+"-- a.html --\n<p class=\"flex\"></p>\n", `{}`)
				c.openFile(open)
				c.shows(x.file, strings.ReplaceAll("\n"+x.want+"\n", "DIR", c.dir))
			}
		})
	}
}

// TestEditorNamedTwice: a page that two projects name goes with the one whose folder it is in.
func TestEditorNamedTwice(t *testing.T) {
	t.Parallel()
	c := editor(t, `
-- shop/package.json --
{}
-- shop/css/app.css --
@import "tailwindcss" source("../views");
@theme { --color-own: #111111; }
-- shop/views/a.html --
<p></p>
-- admin/package.json --
{}
-- admin/app.css --
@import "tailwindcss" source("../shop/views");
@theme { --color-own: #222222; }
`, `{}`)
	c.open("shop/views/a.html", "html", `<p class="text-own"></p>`)
	if got := c.hovers("shop/views/a.html", `<p class="¦text-own"></p>`); !strings.Contains(got, "#111111") {
		t.Errorf("got %s", got)
	}
}

// TestEditorSavedWords: a class that is put together at run time is in the CSS once a page was saved
// that has its whole name.
func TestEditorSavedWords(t *testing.T) {
	t.Parallel()
	c := editor(t, `
-- app.css --
@import "tailwindcss";
-- views/tone.go --
package views

const color = "rose"
-- views/home.templ --
package views

templ Home() {
	<p class={ "text-" + color + "-400" }>x</p>
}
-- views/b.html --
<p></p>
`, `{}`)
	text := c.file("views/home.templ")
	c.openFile("views/home.templ")
	c.shows("views/home.templ", `
4:14-19 classNotInCSS: "text-rose-400" is put together at run time, so Tailwind does not see it; write it out in full
`)
	c.openFile("views/b.html")
	const whole = `<p class="text-rose-400"></p>`
	c.write("views/b.html", whole)
	c.save("views/b.html", whole, true)
	c.write("views/home.templ", text+"\n")
	c.shows("views/home.templ", "")
}

// TestEditorResolves: an editor gets the CSS of a suggestion when it shows it.
func TestEditorResolves(t *testing.T) {
	t.Parallel()
	c := editor(t, "\n-- package.json --\n{}\n-- app.css --\n@import \"tailwindcss\";\n-- a.html --\n<p class=\"\"></p>\n", `{}`)
	c.openFile("a.html")
	c.completions("a.html", `<p class="fle¦"></p>`)
	for _, x := range [][2]string{
		{`{"label":"flex","data":"flex"}`, `{"data":"flex","detail":"display: flex;","documentation":{"kind":"markdown","value":"` + "```css\\n.flex {\\n  display: flex;\\n}\\n```" + `"},"label":"flex"}`},
		{`{"label":"flex","data":"flex","documentation":"mine"}`, `{"data":"flex","detail":"display: flex;","documentation":"mine","label":"flex"}`},
		{`{"label":"nothing","data":"nothing"}`, `{"data":"nothing","label":"nothing"}`},
	} {
		if got := string(c.request("completionItem/resolve", x[0])); got != x[1] {
			t.Errorf("%s: got\n%s\nwant\n%s", x[0], got, x[1])
		}
	}
}

// TestEditorLinksToPackages: what a stylesheet names of a package of npm. For an @import the editor
// has links of its own.
func TestEditorLinksToPackages(t *testing.T) {
	t.Parallel()
	c := editor(t, `
-- package.json --
{}
-- app.css --
@import "tailwindcss";
@plugin "@acme/plugin";
@reference "@acme/ui/theme.css";
@reference "@acme/ui";
@import "@acme/ui";
-- node_modules/@acme/plugin/package.json --
{"main": "./plugin.js"}
-- node_modules/@acme/plugin/plugin.js --
module.exports = () => {}
-- node_modules/@acme/ui/package.json --
{"style": "./index.css"}
-- node_modules/@acme/ui/index.css --
@theme { --color-own: red; }
-- node_modules/@acme/ui/theme.css --
@theme { --color-own: red; }
`, `{}`)
	c.openFile("app.css")
	var links []lsp.DocumentLink
	json.Unmarshal(c.request("textDocument/documentLink", c.about("app.css")), &links)
	got := ""
	for _, l := range links {
		got += fmt.Sprintf("%d: %s\n", l.Range.Start.Line+1, strings.TrimPrefix(l.Target, lsp.URIOf(realFile(c.dir))))
	}
	if want := "2: /node_modules/@acme/plugin/plugin.js\n3: /node_modules/@acme/ui/theme.css\n4: /node_modules/@acme/ui/index.css\n"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// TestEditorFoldersGo: a folder that the editor closes takes its project with it, and no other.
func TestEditorFoldersGo(t *testing.T) {
	t.Parallel()
	const sheet = "@import \"tailwindcss\";\n@theme { --color-own: %s; }\n"
	dir := writeProject(t, "\n-- one/app.css --\n"+fmt.Sprintf(sheet, "#111111")+"-- one/a.html --\n<p></p>\n-- two/app.css --\n"+fmt.Sprintf(sheet, "#222222")+"-- two/b.html --\n<p></p>\n").Dir
	c := connectEditor(t, Options{}, dir, nil)
	c.request("initialize", fmt.Sprintf(`{"workspaceFolders": [{"uri": %q, "name": "one"}, {"uri": %q, "name": "two"}], "capabilities": {}}`, c.uri("one"), c.uri("two")))
	c.tell("initialized", `{}`)
	shows := func(name, color string) {
		t.Helper()
		if got := c.hovers(name, `<p class="¦text-own"></p>`); !strings.Contains(got, color) {
			t.Errorf("%s: no %s in %q", name, color, got)
		}
	}
	for _, name := range []string{"one/a.html", "two/b.html"} {
		c.open(name, "html", `<p class="text-own"></p>`)
	}
	shows("one/a.html", "#111111")
	shows("two/b.html", "#222222")
	c.tell("workspace/didChangeWorkspaceFolders", fmt.Sprintf(`{"event": {"added": [], "removed": [{"uri": %q, "name": "two"}]}}`, c.uri("two")))
	shows("one/a.html", "#111111")
	shows("two/b.html", "#111111") // the only project that is left
	c.stop()
}

// TestProjectFolder: a project ends at the folder that is open, also if there is a package.json
// further up.
func TestProjectFolder(t *testing.T) {
	t.Parallel()
	dir := writeProject(t, "\n-- package.json --\n{}\n-- other/site.css --\n.outside { top: 0 }\n-- app/css/app.css --\n@import \"tailwindcss\";\n-- app/site.css --\n.inside { top: 0 }\n").Dir
	s := newMCPServer(Options{Dir: filepath.Join(dir, "app")}, CheckOptions{})
	answer, err := askServer(t, s, "explain_classes", `{"classes": ["inside", "outside"]}`)
	if err != nil || !strings.Contains(answer, "inside { top: 0; }\n") || !strings.Contains(answer, "outside: there is no such class") {
		t.Errorf("got %s %v", answer, err)
	}
}

// TestTwoConfigs: Tailwind 3 reads one of the configs in a folder, so they are one project.
func TestTwoConfigs(t *testing.T) {
	t.Parallel()
	const config = "module.exports = { content: ['*.html'] }\n"
	dir := writeProject(t, "\n-- package.json --\n{}\n-- tailwind.config.ts --\n"+config+"-- tailwind.config.js --\n"+config+"-- admin/tailwind.config.js --\n"+config).Dir
	s := newMCPServer(Options{Dir: dir}, CheckOptions{})
	s.findProjects()
	var got []string
	for _, p := range s.projects {
		config, _ := filepath.Rel(realFile(dir), realFile(p.o.ConfigPath))
		got = append(got, filepath.ToSlash(config))
	}
	if want := "admin/tailwind.config.js tailwind.config.js"; strings.Join(got, " ") != want {
		t.Errorf("got %q, want %s", got, want)
	}
}

// TestSearchesForProjects: a file that belongs to no project is no reason to go through all folders
// again with each question, which can take long.
func TestSearchesForProjects(t *testing.T) {
	t.Parallel()
	dir := writeProject(t, "\n-- a.html --\n<p></p>\n-- .git/HEAD --\nref: refs/heads/main\n").Dir
	s := newMCPServer(Options{Dir: dir}, CheckOptions{})
	d := &editorDoc{file: filepath.Join(dir, "a.html"), text: lsp.NewText("", false)}
	for i := range 3 {
		if p := s.projectOf(d); p != nil || s.searches != 1 {
			t.Fatalf("question %d: got %v after %d searches", i, p, s.searches)
		}
	}
	s.searched = s.searched.Add(-time.Hour)
	if s.projectOf(d); s.searches != 2 {
		t.Errorf("%d searches after an hour", s.searches)
	}
}

// TestChangedProjects: a file that was saved has only its own project checked again, and those that
// name it.
func TestChangedProjects(t *testing.T) {
	t.Parallel()
	dir := writeProject(t, `
-- one/package.json --
{}
-- one/app.css --
@import "tailwindcss";
-- one/a.html --
<p></p>
-- two/package.json --
{}
-- two/app.css --
@import "tailwindcss" source(none);
@source "../shared";
-- two/b.html --
<p></p>
-- shared/c.html --
<p></p>
`).Dir
	s := newEditorServer(Options{}, EditorOptions{}, strings.NewReader(""), io.Discard)
	s.addFolder(dir)
	s.findProjects()
	for _, p := range s.projects {
		s.load(p)
	}
	for _, x := range [][2]string{{"one/a.html", "one"}, {"two/b.html", "two"}, {"shared/c.html", "two"}, {"none/d.html", ""}} {
		clear(s.finder.old)
		s.filesChanged([]string{filepath.Join(dir, filepath.FromSlash(x[0]))})
		var got []string
		for p := range s.finder.old {
			got = append(got, filepath.Base(p.dir))
		}
		if strings.Join(got, " ") != x[1] {
			t.Errorf("%s: %q are checked again, want %q", x[0], got, x[1])
		}
	}
}

// TestOwnProjectStays: a new look for projects keeps those that are loaded, also that of a single
// stylesheet with @reference.
func TestOwnProjectStays(t *testing.T) {
	t.Parallel()
	dir := writeProject(t, "\n-- app.css --\n@import \"tailwindcss\";\n-- b.css --\n@reference \"./app.css\";\n.b { @apply flex; }\n").Dir
	s := newMCPServer(Options{Dir: dir}, CheckOptions{})
	d := &editorDoc{file: filepath.Join(dir, "b.css"), text: lsp.NewText("@reference \"./app.css\";\n", false)}
	first := s.projectOf(d)
	if first == nil || !first.isOwn {
		t.Fatalf("got %+v", first)
	}
	s.findProjects()
	if s.projectOf(d) != first {
		t.Error("the project is a new one")
	}
	if err := os.Remove(d.file); err != nil {
		t.Fatal(err)
	}
	if s.findProjects(); len(s.own) != 0 {
		t.Error("the project of a file that is gone is still there")
	}
}
