package go4wind

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/internal/lsp"
)

// hovers returns what the editor shows under the mouse, at the place where text has a mark.
func (c *editorClient) hovers(name, marked string) string {
	c.t.Helper()
	before, _, ok := strings.Cut(marked, editorMark)
	if !ok {
		c.t.Fatalf("no mark in %q", marked)
	}
	var h struct{ Contents lsp.Markup }
	json.Unmarshal(c.request("textDocument/hover", c.at(name, strings.Count(before, "\n"), len(before)-strings.LastIndexByte(before, '\n')-1)), &h)
	return h.Contents.Value
}

// completions returns the suggestions at the place where text has a mark.
func (c *editorClient) completions(name, marked string) (list lsp.CompletionList) {
	c.t.Helper()
	before, after, ok := strings.Cut(marked, editorMark)
	if !ok {
		c.t.Fatalf("no mark in %q", marked)
	}
	c.write(name, before+after)
	json.Unmarshal(c.request("textDocument/completion", c.at(name, strings.Count(before, "\n"), len(before)-strings.LastIndexByte(before, '\n')-1)), &list)
	return list
}

// suggests returns the first names of completions.
func (c *editorClient) suggests(name, marked string, n int) string {
	c.t.Helper()
	var labels []string
	list := c.completions(name, marked)
	for _, item := range list.Items[:min(len(list.Items), n)] {
		labels = append(labels, item.Label)
	}
	return strings.Join(labels, " ")
}

// TestEditorProjects: which stylesheet a file goes with if there are several.
func TestEditorProjects(t *testing.T) {
	const files = `
-- go.mod --
module example.com/app
-- shop/app.css --
@import "tailwindcss";
@theme { --color-own: #111111; }
-- shop/a.html --
<p></p>
-- shop/parts/button.css --
@reference "../app.css";
-- blog/app.css --
@import "tailwindcss" source("./views");
@source "../shared/blog.html";
@theme { --color-own: #222222; }
-- blog/admin.css --
@import "tailwindcss" source("./admin");
@theme { --color-own: #333333; }
-- blog/views/b.html --
<p></p>
-- blog/admin/c.html --
<p></p>
-- shared/blog.html --
<p></p>
-- old/tailwind.config.js --
module.exports = { content: ['./*.html'], theme: { extend: { colors: { own: '#444444' } } } }
-- old/styles.css --
@tailwind utilities;
-- old/d.html --
<p></p>
-- legacy/app.css --
@import "tailwindcss";
@theme { --color-own: #555555; }
-- legacy/e.html --
<p></p>
-- near/config/package.json --
{}
-- near/config/tailwind.config.js --
module.exports = { content: ['../*.html'], theme: { extend: { colors: { own: '#666666' } } } }
-- near/config/styles.css --
@tailwind utilities;
-- near/f.html --
<p></p>
-- near/page/g.html --
<p></p>
`
	for _, test := range []struct{ name, settings, want string }{
		{"found", `{}`, `
shop/a.html #111111
blog/views/b.html #222222
blog/admin/c.html #333333
shared/blog.html #222222
old/d.html #444444
legacy/e.html #555555
`},
		{"with one left out", `{"files": {"exclude": ["**/legacy/**", "**/admin.css"]}}`, `
shop/a.html #111111
blog/views/b.html #222222
blog/admin/c.html #111111
shared/blog.html #222222
old/d.html #444444
legacy/e.html #111111
`},
		{"one named", `{"experimental": {"configFile": "legacy/app.css"}}`, `
shop/a.html #555555
blog/views/b.html #555555
blog/admin/c.html #555555
shared/blog.html #555555
old/d.html #555555
legacy/e.html #555555
`},
		{"named with their files", `{"experimental": {"configFile": {"old/tailwind.config.js": "old/**", "./blog/admin.css": ["blog/**/*.html", "shared/**"], "shop/app.css": "**/{a,b}.html"}}}`, `
shop/a.html #111111
blog/views/b.html #333333
blog/admin/c.html #333333
shared/blog.html #333333
old/d.html #444444
legacy/e.html none
`},
		{"in the folder of another project", `{"files": {"exclude": ["old/tailwind.config.js"]}}`, `
shop/a.html #111111
blog/views/b.html #222222
blog/admin/c.html #333333
shared/blog.html #222222
old/d.html #555555
legacy/e.html #555555
near/f.html #666666
near/page/g.html #555555
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := editor(t, files, test.settings)
			var b strings.Builder
			b.WriteByte('\n')
			for line := range strings.Lines(strings.TrimSpace(test.want)) {
				name, _, _ := strings.Cut(line, " ")
				c.open(name, "html", `<p class="text-own"></p>`)
				_, color, ok := strings.Cut(c.hovers(name, `<p class="¦text-own"></p>`), "#")
				if ok {
					fmt.Fprintf(&b, "%s #%.6s\n", name, color)
				} else {
					fmt.Fprintf(&b, "%s none\n", name)
				}
			}
			if got := b.String(); got != test.want {
				t.Errorf("got%s\nwant%s", got, test.want)
			}
			for _, message := range c.logged {
				t.Error(message)
			}
		})
	}
}

// TestEditorNewPages: a page that isn't saved yet goes with those next to it, also outside of
// the project's folder.
func TestEditorNewPages(t *testing.T) {
	t.Parallel()
	c := editor(t, `
-- web/site/package.json --
{}
-- web/app/tailwind.config.js --
module.exports = { content: ['../pages/*.html'], theme: { extend: { colors: { own: '#111111' } } } }
-- web/app/in.css --
@tailwind utilities;
-- web/pages/a.html --
<p class="flex p-4"></p>
-- web/site/in.css --
@import "tailwindcss" source(none);
@source "../parts";
@theme { --color-own: #222222; }
-- web/parts/a.html --
<p class="flex p-4"></p>
-- web/other/a.html --
<p></p>
`, `{}`)
	const unknown = "1:11-14 unknownClass: unknown class \"flx\"; did you mean \"flex\"?\n"
	for _, x := range []struct{ name, color, problems string }{
		{"web/pages/new.html", "#111111", unknown},
		{"web/pages/a.html", "#111111", unknown},
		{"web/parts/new.html", "#222222", unknown},
		{"web/site/new.html", "#222222", unknown}, // it is in the folder of the project
		{"web/other/new.html", "#111111", ""},     // no pattern finds those there
	} {
		c.open(x.name, "html", `<p class="flx text-own"></p>`)
		if got := c.hovers(x.name, `<p class="flx ¦text-own"></p>`); !strings.Contains(got, x.color) {
			t.Errorf("%s: no %s in %s", x.name, x.color, got)
		}
		c.shows(x.name, x.problems)
	}
}

// TestEditorOwnClasses: classes that a project has without Tailwind are suggested too, and an
// editor shows their rules.
func TestEditorOwnClasses(t *testing.T) {
	t.Parallel()
	const others = `
-- go.mod --
module example.com/app
-- static/site.css --
.card { margin: 3px; .card-title { font-weight: bold } }
@media print { .card, .cards > li { margin: 0 } }
.sm\:card-6 { margin: 4px }
-- static/icons.scss --
$name: "home";
.card-icon { &-small { width: 1rem } }
-- static/built.css --
.card-built { --tw-ring-color: red }
-- views/layout.html --
<style>.hero-box { color: green }</style>
<script>document.querySelector(".card-looked-up")</script>
-- views/part.vue --
<style scoped>.hero-only { color: blue }</style>
-- views/a.html --
<p></p>
-- tailwind.config.js --
module.exports = { content: ['views/*'] }
-- app.css --
`
	const rules = `
.btn-main { color: red }
@layer components {
  .btn-large { padding: 1rem }
}
.container { max-width: 50rem }
`
	for _, x := range []struct{ name, sheet, suggests, shows string }{
		{"with Tailwind 4", `@import "tailwindcss";` + rules, `
btn -> btn-large btn-main
card -> card card-icon card-icon-small cards card-title
hero -> hero-box
contain -> 
hover:btn -> 
!btn -> 
`, `
btn-main -> .btn-main { color: red; } In app.css
btn-large -> .btn-large { padding: 1rem /* 16px */; } In app.css
card -> .card { margin: 3px; .card-title { font-weight: bold; } } @media print { .card, .cards > li { margin: 0; } } In static/site.css
card-title -> .card { .card-title { font-weight: bold; } } In static/site.css
card-icon-small -> In static/icons.scss
hero-box -> .hero-box { color: green; } In views/layout.html
hero-only -> 
card-looked-up -> 
hover:btn-main -> 
`},
		{"with a prefix", `@import "tailwindcss" prefix(tw);` + rules, `
btn -> btn-large btn-main
contain -> container
tw:btn -> 
tw:contain -> 
`, `
container -> .container { max-width: 50rem /* 800px */; } In app.css
`},
		// The classes in @layer are Tailwind's here
		{"with Tailwind 3", `@tailwind components; @tailwind utilities;` + rules, `
btn -> btn-main
hover:btn -> 
`, `
btn-main -> .btn-main { color: red; } In app.css
btn-large -> .btn-large { padding: 1rem /* 16px */; }
`},
	} {
		t.Run(x.name, func(t *testing.T) {
			t.Parallel()
			c := editor(t, others+x.sheet, `{}`)
			c.openFile("views/a.html")
			c.write("views/a.html", `<p class="underlin"></p>`)
			c.nextProblems("views/a.html") // the files are read now
			lines := func(want string, answer func(asked string) string) {
				t.Helper()
				var got strings.Builder
				for line := range strings.Lines(strings.TrimPrefix(want, "\n")) {
					asked, _, _ := strings.Cut(line, " -> ")
					fmt.Fprintf(&got, "%s -> %s\n", asked, answer(asked))
				}
				if got.String() != strings.TrimPrefix(want, "\n") {
					t.Errorf("got\n%s\nwant%s", got.String(), want)
				}
			}
			lines(x.suggests, func(written string) string {
				var own []string
				for _, item := range c.completions("views/a.html", `<p class="`+written+`¦"></p>`).Items {
					if item.Kind == int(intellisense.OwnClass) {
						own = append(own, item.Label)
					}
				}
				return strings.Join(own, " ")
			})
			lines(x.shows, func(class string) string {
				text := `<p class="` + class + `"></p>`
				c.write("views/a.html", text)
				shown := c.hovers("views/a.html", strings.Replace(text, class, "¦"+class, 1))
				return strings.Join(strings.Fields(strings.NewReplacer("```css", "", "`", "").Replace(shown)), " ")
			})

			if x.name != "with Tailwind 4" {
				return
			}
			// Another program changes a stylesheet
			c.write("views/a.html", `<p class="flexx"></p>`)
			c.shows("views/a.html", "1:11-16 unknownClass: unknown class \"flexx\"; did you mean \"flex\"?\n")
			c.save("static/site.css", ".flexx { margin: 0 }", false)
			c.shows("views/a.html", "")
			if got := c.completions("views/a.html", `<p class="flexx¦"></p>`); len(got.Items) != 1 || got.Items[0].Label != "flexx" || got.Items[0].Detail != "site.css" {
				t.Errorf("flexx is not suggested after its rule was written: %+v", got.Items)
			}
		})
	}
}

// TestEditorFolders: the editor has only a folder open that is inside of the project.
func TestEditorFolders(t *testing.T) {
	dir := writeProject(t, `
-- .git/HEAD --
ref: refs/heads/main
-- styles/app.css --
@import "tailwindcss";
@theme { --color-own: #111111; }
-- shop/go.mod --
module example.com/shop
-- shop/app.css --
@import "tailwindcss";
@theme { --color-own: #222222; }
-- shop/views/parts/a.html --
<p></p>
-- site/package.json --
{}
-- site/pages/b.html --
<p></p>
-- half/package.json --
{ "devDependencies": { "tailwindcss": "^3.4.0" } }
-- half/tailwind.config.js --
module.exports = { content: ["./*.html"], theme: { extend: { colors: { own: "#444444" } } } }
-- half/css/app.css --
@import "tailwindcss";
@theme { --color-own: #333333; }
-- half/c.html --
<p></p>
`).Dir
	for _, x := range []struct{ folder, page, color string }{
		{"shop/views/parts", "a.html", "#222222"},
		{"shop", "views/parts/a.html", "#222222"},
		{"site/pages", "b.html", "#111111"}, // the folder with package.json has no stylesheet
		{".", "site/pages/b.html", "#111111"},
		{"half", "c.html", "#333333"}, // the config is left over from version 3
		{".", "half/c.html", "#333333"},
	} {
		c := startEditor(t, Options{}, filepath.Join(dir, x.folder), `{}`, nil)
		c.open(x.page, "html", `<p class="text-own"></p>`)
		if got := c.hovers(x.page, `<p class="¦text-own"></p>`); !strings.Contains(got, x.color) {
			t.Errorf("%s in %s: no %s in %s", x.page, x.folder, x.color, got)
		}
	}
}

// TestEditorProjectWithMistake: a page stays with its project, because the classes of another one
// would not be right for it.
func TestEditorProjectWithMistake(t *testing.T) {
	const theme = "@import \"tailwindcss\";\n@theme { --color-own: #222222; }\n"
	c := editor(t, `
-- site/app.css --
@import "tailwindcss";
@theme { --color-own: #111111; }
-- docs/css/app.css --
`+theme+`
-- docs/css/a.html --
<p></p>
-- docs/b.html --
<p></p>
-- docs/c.html --
<p></p>
-- broken/app.css --
@import "tailwindcss";
@theme { color: red; }
-- broken/d.html --
<p></p>
`, `{}`)
	shows := func(name, color string) {
		t.Helper()
		c.open(name, "html", `<p class="text-own"></p>`)
		if got := c.hovers(name, `<p class="¦text-own"></p>`); color == "" && got != "" || !strings.Contains(got, color) {
			t.Errorf("%s: no %q in %q", name, color, got)
		}
	}
	shows("docs/b.html", "#222222")
	shows("broken/d.html", "")
	c.save("docs/css/app.css", theme+".btn { @apply flexx; }", false)
	c.save("site/new.css", "@import \"tailwindcss\";", false) // which is a reason to look for projects again
	shows("docs/css/a.html", "#222222")
	shows("docs/c.html", "#222222")
	shows("broken/d.html", "")
	c.save("broken/app.css", strings.Replace(theme, "222222", "333333", 1), false)
	shows("broken/d.html", "#333333")
}

// TestEditorSettings: what can't be used in them, and settings that change.
func TestEditorSettings(t *testing.T) {
	t.Parallel()
	c := editor(t, `
-- package.json --
{"dependencies": {"tailwindcss": "4.3.5"}}
-- app.css --
@import "tailwindcss";
-- a.html --
<p class="p-4" look="flx"></p>
`, `{
	"classAttributes": ["(", "look"], "classFunctions": 3, "rootFontSize": 10,
	"experimental": {"classRegex": ["no group", ["(a)", "b"], ["(a)", "(b)", "(c)"], "Class\\((.*?)\\)"], "configFile": ["app.css", "*.html"]},
	"files": {"exclude": ["{1..3}"]}
}`)
	c.openFile("a.html")
	c.shows("a.html", `
1:22-25 unknownClass: unknown class "flx"; did you mean "flex"?
`)
	if got, want := c.hovers("a.html", `<p class="¦p-4"`), "/* 1rem = 10px */"; !strings.Contains(got, want) {
		t.Errorf("no %s in %s", want, got)
	}
	c.mu.Lock()
	logged := strings.Join(c.logged, "\n")
	c.mu.Unlock()
	for _, want := range []string{
		"can't use ( in the setting tailwindCSS.classAttributes: error parsing regexp",
		`can't use \"no group\" in the setting tailwindCSS.experimental.classRegex: it needs a group`,
		`can't use [\"(a)\",\"b\"] in the setting tailwindCSS.experimental.classRegex: it needs a group`,
		`can't use [\"(a)\",\"(b)\",\"(c)\"] in the setting tailwindCSS.experimental.classRegex: it is a regular expression, or a list of two`,
		`can't use [\"app.css\",\"*.html\"] in the setting tailwindCSS.experimental.configFile: it is the path`,
	} {
		if !strings.Contains(logged, want) {
			t.Errorf("no %q in the log:\n%s", want, logged)
		}
	}

	// Without the attribute, and with everything off
	set := func(settings string) {
		c.mu.Lock()
		c.settings["tailwindCSS"] = json.RawMessage(settings)
		c.mu.Unlock()
		c.tell("workspace/didChangeConfiguration", `{"settings": null}`)
	}
	set(`{}`)
	c.shows("a.html", "")
	set(`{"classAttributes": ["look"], "lint": {"cssConflict": "ignore"}}`)
	c.write("a.html", `<p look="flx"></p>`)
	c.shows("a.html", `
1:10-13 unknownClass: unknown class "flx"; did you mean "flex"?
`)
	set(`{"validate": false, "hovers": false, "suggestions": false, "colorDecorators": false, "codeLens": false, "codeActions": false}`)
	c.shows("a.html", "")
	c.write("a.html", `<p class="text-red-500 p-4"></p>`)
	for _, method := range []string{"hover", "completion"} {
		if got := c.request("textDocument/"+method, c.at("a.html", 0, 12)); string(got) != "null" {
			t.Errorf("%s: got %s, want null", method, got)
		}
	}
	for _, method := range []string{"documentColor", "codeLens"} {
		if got := c.request("textDocument/"+method, c.about("a.html")); string(got) != "[]" {
			t.Errorf("%s: got %s, want []", method, got)
		}
	}
	if got := c.repairs("a.html", `<p class="text-red-500 p-4"></p>`, "1:12-12"); got != "" {
		t.Errorf("repairs that nobody wants: %s", got)
	}
}

// TestEditorWithFewAbilities: one that does not know much, as most were some years ago.
func TestEditorWithFewAbilities(t *testing.T) {
	const files = `
-- app/go.mod --
module example.com/app
-- app/app.css --
@import "tailwindcss";
-- app/a.html --
<p></p>
-- other/app.css --
@import "tailwindcss";
@theme { --color-own: #111111; }
-- other/b.html --
<p></p>
`
	dir := writeProject(t, files).Dir
	c := connectEditor(t, Options{}, dir, nil)
	// Nothing is open but a file, so there is no folder
	c.request("initialize", `{"rootUri": null, "rootPath": null, "capabilities": {}, "initializationOptions": {"rootFontSize": 20, "userLanguages": {"mine": "html"}}}`)
	c.tell("initialized", `{}`)
	const text = `Grüße <p class="p-4 flx"></p>`
	c.open("app/a.mine", "mine", text)
	p := c.nextProblems("app/a.mine")
	if got, want := problemsIn(p), "1:21-24 unknownClass: unknown class \"flx\"; did you mean \"flex\"?\n"; got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	if got, want := string(c.request("textDocument/hover", c.at("app/a.mine", 0, 17))), `"kind":"markdown"`; !strings.Contains(got, want) || !strings.Contains(got, "20px") {
		t.Errorf("no %s or 20px in %s", want, got)
	}
	// It sends the settings itself
	c.tell("workspace/didChangeConfiguration", `{"settings": {"tailwindCSS": {"rootFontSize": 10}, "editor": {"tabSize": 8}}}`)
	if got, want := string(c.request("textDocument/hover", c.at("app/a.mine", 0, 17))), `\n        padding: `; !strings.Contains(got, want) || !strings.Contains(got, "10px") {
		t.Errorf("no %s or 10px in %s", want, got)
	}
	// It opens a folder
	c.tell("workspace/didChangeWorkspaceFolders", fmt.Sprintf(`{"event": {"added": [{"uri": %q, "name": "other"}], "removed": []}}`, c.uri("other")))
	c.open("other/b.html", "html", `<p class="text-own"></p>`)
	if got := c.hovers("other/b.html", `<p class="¦text-own"></p>`); !strings.Contains(got, "#111111") {
		t.Errorf("got %s", got)
	}
	c.tell("workspace/didChangeWorkspaceFolders", fmt.Sprintf(`{"event": {"added": [], "removed": [{"uri": %q, "name": "other"}]}}`, c.uri("other")))

	// A file is closed, so its problems go
	c.tell("textDocument/didClose", c.about("app/a.mine"))
	c.shows("app/a.mine", "")
	if got := c.request("textDocument/hover", c.at("app/a.mine", 0, 17)); string(got) != "null" {
		t.Errorf("a closed file has %s", got)
	}
	c.stop()
}

// TestEditorInBytes: an editor that counts columns in bytes, and shows no Markdown.
func TestEditorInBytes(t *testing.T) {
	c := startEditor(t, Options{}, writeProject(t, `
-- package.json --
{}
-- app.css --
@import "tailwindcss";
-- a.html --
<p title="ä€😀" class="p-4 flx"></p>
`).Dir, `{
	"general": {"positionEncodings": ["utf-8", "utf-16"]},
	"textDocument": {"hover": {"contentFormat": ["plaintext"]}, "completion": {"completionItem": {"insertReplaceSupport": true, "documentationFormat": ["plaintext"]}}}
}`, nil)
	c.openFile("a.html")
	text := c.file("a.html")
	at := strings.Index(text, "flx")
	c.shows("a.html", fmt.Sprintf("1:%d-%d unknownClass: unknown class \"flx\"; did you mean \"flex\"?\n", at+1, at+4))

	hover := string(c.request("textDocument/hover", c.at("a.html", 0, strings.Index(text, "p-4"))))
	if want := `"contents":{"kind":"plaintext","value":".p-4 {\n  padding: var(--spacing-4, calc(var(--spacing) * 4)) /* 1rem = 16px */;\n}"}`; !strings.Contains(hover, `"kind":"plaintext"`) || strings.Contains(hover, "`") {
		t.Errorf("got %s, want such as %s", hover, want)
	}

	// What a suggestion takes the place of, up to the cursor and up to the end of the word
	var list struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	json.Unmarshal(c.request("textDocument/completion", c.at("a.html", 0, strings.Index(text, "p-4")+2)), &list)
	i := slices.IndexFunc(list.Items, func(item map[string]json.RawMessage) bool { return string(item["label"]) == `"p-4"` })
	if i < 0 {
		t.Fatalf("no p-4 in %d suggestions", len(list.Items))
	}
	start := strings.Index(text, "p-4")
	part := func(end int) string {
		return fmt.Sprintf(`{"start":{"line":0,"character":%d},"end":{"line":0,"character":%d}}`, start, end)
	}
	if got, want := string(list.Items[i]["textEdit"]), `{"newText":"p-4","insert":`+part(start+2)+`,"replace":`+part(start+3)+`}`; got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}

	// Its CSS comes when the editor asks for it
	item, _ := json.Marshal(list.Items[i])
	var full struct {
		Detail        string
		Documentation lsp.Markup
	}
	json.Unmarshal(c.request("completionItem/resolve", string(item)), &full)
	if !strings.HasPrefix(full.Detail, "padding: ") || full.Documentation.Kind != "plaintext" || !strings.HasPrefix(full.Documentation.Value, ".p-4 {") {
		t.Errorf("got %+v", full)
	}
	if got := string(c.request("completionItem/resolve", `{"label": "hover:"}`)); got != `{"label":"hover:"}` {
		t.Errorf("got %s", got)
	}
}

// TestEditorVSCode: it orders suggestions by how well their names fit in its own view. So each
// class name has to fit in the same way, and it has to ask again at each letter.
func TestEditorVSCode(t *testing.T) {
	dir := writeProject(t, `
-- package.json --
{}
-- app.css --
@import "tailwindcss";
-- a.html --
<p class="hover:ic"></p>
`).Dir
	for _, name := range []string{"Visual Studio Code", "Neovim"} {
		c := connectEditor(t, Options{}, dir, nil)
		c.request("initialize", fmt.Sprintf(`{"rootUri": %q, "clientInfo": {"name": %q}, "capabilities": {}}`, lsp.URIOf(dir), name))
		c.tell("initialized", `{}`)
		c.openFile("a.html")
		c.openFile("app.css")
		for _, x := range []struct{ file, text, label, filter string }{
			{"a.html", `<p class="hover:ic¦"></p>`, "items-center", "ic"},
			{"a.html", `<p class="mt4¦"></p>`, "mt-4", "mt4"},
			{"a.html", `<p class="¦"></p>`, "flex", ""},
			{"app.css", "@th¦", "@theme", ""}, // its program for CSS suggests something too
		} {
			before, after, _ := strings.Cut(x.text, editorMark)
			c.write(x.file, before+after)
			var list lsp.CompletionList
			json.Unmarshal(c.request("textDocument/completion", c.at(x.file, 0, len(before))), &list)
			i := slices.IndexFunc(list.Items, func(item lsp.CompletionItem) bool { return item.Label == x.label })
			if i < 0 {
				t.Errorf("%s, %s: no %s in %d suggestions", name, x.text, x.label, len(list.Items))
				continue
			}
			want := x.filter
			if name == "Neovim" {
				want = ""
			}
			if got := list.Items[i].FilterText; got != want || want != "" && !list.IsIncomplete {
				t.Errorf("%s, %s: %s has %q, want %q. The list is a part: %t", name, x.text, x.label, got, want, list.IsIncomplete)
			}
		}
		c.stop()
	}
}

// TestEditorRequests: what Tailwind's server answers besides the protocol.
func TestEditorRequests(t *testing.T) {
	c := editor(t, `
-- four/package.json --
{}
-- four/app.css --
@import "tailwindcss" prefix(tw);
-- four/a.html --
<p></p>
-- three/package.json --
{}
-- three/tailwind.config.js --
module.exports = { content: ['./*.html'] }
-- three/b.html --
<p></p>
`, `{}`)
	c.openFile("four/a.html")
	c.openFile("three/b.html")
	for _, r := range [][3]string{
		{"getProject", `{"uri": "URI/four/a.html"}`, `{"version":"4.3.5"}`},
		{"getProject", `{"uri": "URI/three/b.html"}`, `{"version":"3.4.19"}`},
		{"getProject", `{"uri": "URI/three/c.html"}`, `null`},
		{"sortSelection", `{"uri": "URI/four/a.html", "classLists": ["tw:p-4 own tw:flex", "tw:m-1"]}`, `{"classLists":["own tw:flex tw:p-4","tw:m-1"]}`},
		{"sortSelection", `{"uri": "URI/three/b.html", "classLists": ["p-4  hover:flex own flex"]}`, `{"classLists":["own flex p-4 hover:flex"]}`},
		{"sortSelection", `{"uri": "URI/three/c.html", "classLists": ["p-4 flex"]}`, `{"error":"no-project"}`},
	} {
		if got := string(c.request("@/tailwindCSS/"+r[0], strings.ReplaceAll(r[1], "URI", c.uri("")))); got != r[2] {
			t.Errorf("%s %s: got %s, want %s", r[0], r[1], got, r[2])
		}
	}
}

// TestEditorMistakes: what an editor can do wrong.
func TestEditorMistakes(t *testing.T) {
	dir := writeProject(t, "\n-- app.css --\n@import \"tailwindcss\";\n").Dir
	c := connectEditor(t, Options{}, dir, nil)
	wants := func(method, params string, code int, message string) {
		t.Helper()
		answer := <-c.send(method, params)
		if e := answer.Error; e == nil || e.Code != code || !strings.Contains(e.Message, message) {
			t.Errorf("%s: got %s %v, want %d %s", method, answer.Result, e, code, message)
		}
	}
	wants("textDocument/hover", `{}`, lsp.NotInitialized, "initialize comes first")
	c.tell("textDocument/didOpen", `{}`) // is passed over
	c.request("initialize", fmt.Sprintf(`{"rootUri": %q, "capabilities": {}}`, lsp.URIOf(dir)))
	wants("initialize", `{}`, lsp.InvalidRequest, "too late")
	c.tell("initialized", `{}`)
	wants("textDocument/rename", `{}`, lsp.MethodNotFound, "textDocument/rename")
	wants("textDocument/hover", `[1]`, lsp.InvalidParams, "")
	c.tell("$/setTrace", `{"value": "off"}`)
	c.tell("textDocument/didChange", c.about("nothing.html"))
	c.tell("textDocument/didClose", c.about("nothing.html"))
	c.tell("textDocument/didSave", c.about("nothing.html"))
	c.tell("textDocument/didOpen", `[]`)
	if got := c.request("textDocument/codeAction", c.about("nothing.html")); string(got) != "[]" {
		t.Errorf("got %s", got)
	}
	c.request("shutdown", `null`)
	wants("textDocument/hover", c.at("a.html", 0, 0), lsp.InvalidRequest, "too late")
	c.tell("exit", `null`)
	if err := <-c.ended; err != nil {
		t.Error(err)
	}

	// An end without a goodbye
	c = connectEditor(t, Options{}, dir, nil)
	c.request("initialize", `{"capabilities": {}}`)
	c.tell("exit", `null`)
	if err := <-c.ended; err == nil || !strings.Contains(err.Error(), "without shutdown") {
		t.Errorf("got %v", err)
	}
}

// TestEditorCancels: a request that the editor does not want any more before its turn comes.
func TestEditorCancels(t *testing.T) {
	c := connectEditor(t, Options{}, writeProject(t, "\n-- app.css --\n@import \"tailwindcss\";\n-- a.html --\n<p class=\"flex\"></p>\n").Dir, nil)
	c.hold = make(chan struct{})
	c.request("initialize", fmt.Sprintf(`{"rootUri": %q, "capabilities": {"workspace": {"configuration": true}}}`, lsp.URIOf(c.dir)))
	c.tell("initialized", `{}`)
	c.openFile("a.html")
	// The server answers once it has the settings
	first, second := c.send("textDocument/hover", c.at("a.html", 0, 12)), c.send("textDocument/hover", c.at("a.html", 0, 12))
	c.tell("$/cancelRequest", fmt.Sprintf(`{"id": %d}`, c.next))
	c.tell("$/cancelRequest", `{"id": "none"}`) // is only read after the line before it
	close(c.hold)
	for i, answer := range []chan *lsp.Message{first, second} {
		select {
		case m := <-answer:
			switch {
			case i == 0 && (m.Error != nil || string(m.Result) == "null"):
				t.Errorf("got %s %v", m.Result, m.Error)
			case i == 1 && (m.Error == nil || m.Error.Code != lsp.RequestCancelled):
				t.Errorf("the one that nobody waits for: got %s %v", m.Result, m.Error)
			}
		case <-time.After(2 * time.Minute):
			t.Fatal("no answer")
		}
	}
	c.stop()
}

// TestEditorSuggestionsOfFiles: names of files, packages, groups and opacities.
func TestEditorSuggestionsOfFiles(t *testing.T) {
	c := editor(t, `
-- package.json --
{}
-- css/app.css --
@import "tailwindcss";
-- css/more.css --
.a { color: red }
-- css/config.js --
export default {}
-- views/a.html --
<p></p>
-- views/parts/b.html --
<p></p>
-- .hidden/c.html --
<p></p>
`, `{}`)
	c.openFile("css/app.css")
	c.openFile("views/a.html")
	const load = "@import \"tailwindcss\";\n"
	for _, s := range [][3]string{
		{"css/app.css", load + `@import "./¦";`, "app.css more.css"},
		{"css/app.css", load + `@import "¦";`, "tailwindcss tailwindcss/theme.css tailwindcss/preflight.css"},
		{"css/app.css", load + `@config "./¦";`, "config.js"},
		{"css/app.css", load + `@source "../¦";`, "css/ views/"},
		{"css/app.css", load + `@source "../views/¦";`, "a.html parts/"},
		{"css/app.css", load + `@source "¦";`, "./ ../"},
		{"css/app.css", load + `@plugin "@tail¦";`, "@tailwindcss/aspect-ratio @tailwindcss/container-queries @tailwindcss/forms"},
		{"css/app.css", load + `@utility a { @apply bg-red-500/¦ }`, "bg-red-500/0 bg-red-500/5"},
		{"views/a.html", `<p class="bg-[#ff0000]/¦"></p>`, "bg-[#ff0000]/0 bg-[#ff0000]/5"},
		{"views/a.html", `<p class="group/menu"><b class="group-hover/¦"></b></p>`, "group-hover/menu:"},
		{"views/a.html", `<p class="peer/one peer/two"></p><b class="peer-checked/¦"></b>`, "peer-checked/one: peer-checked/two:"},
		{"views/a.html", `<p class="@container/main"><b class="@md/¦"></b></p>`, "@md/main:"},
		{"views/a.html", `<p class="dark:¦"></p>`, "hover: text-white"},
		{"views/a.html", `<p class="focus:¦"></p>`, "outline-none"},
	} {
		if got := c.suggests(s[0], s[1], len(strings.Fields(s[2]))); got != s[2] {
			t.Errorf("%s: got %q, want %q", s[1], got, s[2])
		}
	}
}
