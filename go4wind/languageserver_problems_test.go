package go4wind

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/internal/lsp"
)

// editor starts a server for a folder with files.
func editor(t *testing.T, files string, settings string) *editorClient {
	t.Helper()
	o := writeProject(t, files)
	return startEditor(t, Options{}, o.Dir, allCapabilities, map[string]json.RawMessage{"tailwindCSS": json.RawMessage(settings)})
}

// read returns a file of the project.
func (c *editorClient) file(name string) string {
	c.t.Helper()
	text, err := os.ReadFile(filepath.Join(c.dir, name))
	if err != nil {
		c.t.Fatal(err)
	}
	return string(text)
}

// openFile opens a file as it is on the disk.
func (c *editorClient) openFile(name string) {
	c.t.Helper()
	c.open(name, editorLanguages[filepath.Ext(name)], c.file(name))
}

// write replaces the text of an open document. The editor does not save it.
func (c *editorClient) write(name, text string) {
	c.versions[name]++
	raw, _ := json.Marshal(map[string]any{"textDocument": map[string]any{"uri": c.uri(name), "version": c.versions[name] + 1}, "contentChanges": []any{map[string]any{"text": text}}})
	c.tell("textDocument/didChange", string(raw))
}

// insert writes a text at a place of a document, as an editor does that sends changes only.
func (c *editorClient) insert(name string, line, character int, text string) {
	c.versions[name]++
	at := lsp.Position{Line: line - 1, Character: character - 1}
	raw, _ := json.Marshal(map[string]any{
		"textDocument":   map[string]any{"uri": c.uri(name), "version": c.versions[name] + 1},
		"contentChanges": []any{map[string]any{"text": text, "range": lsp.Range{Start: at, End: at}}},
	})
	c.tell("textDocument/didChange", string(raw))
}

// save writes a file to the disk. The editor says that it did that if the document is open,
// and that the file has changed if not.
func (c *editorClient) save(name, text string, isOpen bool) {
	c.t.Helper()
	if err := os.WriteFile(filepath.Join(c.dir, name), []byte(text), 0o644); err != nil {
		c.t.Fatal(err)
	}
	if isOpen {
		c.tell("textDocument/didSave", c.about(name))
	} else {
		c.tell("workspace/didChangeWatchedFiles", fmt.Sprintf(`{"changes": [{"uri": %q, "type": 2}]}`, c.uri(name)))
	}
}

// problemsIn writes problems down, one a line.
func problemsIn(p lsp.PublishDiagnosticsParams) string {
	var b strings.Builder
	for _, d := range p.Diagnostics {
		fmt.Fprintf(&b, "%d:%d-%d %s: %s\n", d.Range.Start.Line+1, d.Range.Start.Character+1, d.Range.End.Character+1, d.Code, d.Message)
	}
	return b.String()
}

// shows waits until the editor shows the problems of a file.
func (c *editorClient) shows(name, want string) {
	c.t.Helper()
	want = strings.ReplaceAll(strings.TrimPrefix(want, "\n"), "KIT", filepath.Join(c.dir, "kit"))
	c.mu.Lock()
	problems := c.problemsOf(c.uri(name))
	c.mu.Unlock()
	got, timeout := "nothing", time.After(2*time.Minute)
	for {
		select {
		case p := <-problems:
			if got = problemsIn(p); got == want {
				c.last = p
				return
			}
		case <-timeout:
			c.t.Fatalf("problems of %s: got\n%s\nwant\n%s", name, got, want)
		}
	}
}

// TestEditorThroughLink opens a page that nobody has saved yet, in a folder by the name of a link
// to it.
func TestEditorThroughLink(t *testing.T) {
	dir := folderWith(t, map[string]string{"app.css": `@import "tailwindcss";`, "a.html": `<p class="flex">`})
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip(err)
	}
	c := startEditor(t, Options{}, link, allCapabilities, nil)
	c.open("new.html", "html", `<p class="flexx">`)
	c.shows("new.html", "1:11-16 unknownClass: unknown class \"flexx\"; did you mean \"flex\"?\n")
}

// repairs returns what the editor offers for a part of a document with the given text: each
// with the kind and with the text that it leaves. "1:12-14" is the part.
func (c *editorClient) repairs(name, text, part string, only ...string) string {
	c.t.Helper()
	var line, start, end int
	if n, _ := fmt.Sscanf(part, "%d:%d-%d", &line, &start, &end); n != 3 {
		c.t.Fatalf("%q is no part of a text", part)
	}
	raw, _ := json.Marshal(map[string]any{
		"textDocument": map[string]any{"uri": c.uri(name)}, "context": map[string]any{"diagnostics": []any{}, "only": only},
		"range": lsp.Range{Start: lsp.Position{Line: line - 1, Character: start - 1}, End: lsp.Position{Line: line - 1, Character: end - 1}},
	})
	var actions []lsp.CodeAction
	if err := json.Unmarshal(c.request("textDocument/codeAction", string(raw)), &actions); err != nil {
		c.t.Fatal(err)
	}
	var b strings.Builder
	for _, a := range actions {
		after, lines := text, lsp.NewText(text, false)
		edits := a.Edit.Changes[c.uri(name)]
		for _, e := range slices.Backward(edits) {
			after = after[:lines.Offset(e.Range.Start)] + e.NewText + after[lines.Offset(e.Range.End):]
		}
		fmt.Fprintf(&b, "%s: %s\n%s\n", a.Kind, a.Title, after)
	}
	return b.String()
}

func TestEditorProblems(t *testing.T) {
	t.Parallel()
	c := editor(t, `
-- go.mod --
module example.com/app
-- main.go --
package main

import "html/template"

var pages = template.Must(template.ParseFiles("views/a.html", "views/b.html", "views/pulled.html", "other/c.html"))

func main() {}
-- css/input.css --
@import "tailwindcss" source("../views");
@theme {
  --color-brand: #123456;
}
-- views/a.html --
<p class="flex p-4 p-6 flx w-[16px]"></p>
-- views/b.html --
<p class="mt-4 text-brand"></p>
-- other/c.html --
<p class="mt-9 px-3 pb-1"></p>
`, `{}`)

	c.openFile("views/a.html")
	c.shows("views/a.html", `
1:16-19 cssConflict: "p-4" has no effect next to "p-6", which comes later in Tailwind's CSS
1:24-27 unknownClass: unknown class "flx"; did you mean "flex"?
1:28-36 suggestCanonicalClasses: "w-[16px]" can be written as "w-4"
`)

	// A class that no file has yet
	c.openFile("views/b.html")
	c.shows("views/b.html", "")
	c.write("views/b.html", `<p class="mt-7 text-brand"></p>`)
	c.shows("views/b.html", "")

	// A file that is new
	c.open("views/new.html", "html", `<p class="mt-11 grd"></p>`)
	c.shows("views/new.html", `
1:17-20 unknownClass: unknown class "grd"; did you mean "grid"?
`)
	c.save("views/new.html", `<p class="mt-11 grid"></p>`, true)
	c.write("views/new.html", `<p class="mt-11 grid"></p>`)
	c.shows("views/new.html", "")

	// One that no source has
	c.openFile("other/c.html")
	c.shows("other/c.html", `
1:11-15 pageNotScanned: no @source has this file, so "mt-9" and 2 more of its classes are not in the CSS
`)

	// Others have added files, and nobody says so
	const page = `<p class="mt-13 px-13 pb-13"></p>`
	addFiles(t, c.dir, "\n-- views/pulled.html --\n"+page+"\n-- main_test.go --\npackage main\n")
	c.openFile("views/pulled.html")
	c.shows("views/pulled.html", "")

	// The stylesheet gets the class, a color goes, and the pages follow
	c.save("css/input.css", `@import "tailwindcss" source("../views");
@utility flx {
  display: flex;
}
@theme {
  --color-brnd: #123456;
}
`, false)
	c.shows("views/a.html", `
1:16-19 cssConflict: "p-4" has no effect next to "p-6", which comes later in Tailwind's CSS
1:28-36 suggestCanonicalClasses: "w-[16px]" can be written as "w-4"
`)
	c.shows("views/b.html", `
1:16-26 unknownClass: unknown class "text-brand": the theme has no color "brand"
`)

	// A mistake in it is shown there, and the pages go on with what was known
	c.save("css/input.css", `@import "tailwindcss" source("../views");
.a {
  @apply nope;
}
`, false)
	c.shows("css/input.css", `
3:10-14 buildError: Cannot apply unknown utility class `+"`nope`"+`
`)
	c.write("views/b.html", `<p class="mt-8 text-brand"></p>`)
	c.shows("views/b.html", `
1:16-26 unknownClass: unknown class "text-brand": the theme has no color "brand"
`)
	c.save("css/input.css", `@import "tailwindcss" source("../views");
@theme { --color-brand: red; }
`, false)
	c.shows("css/input.css", "")
	c.shows("views/b.html", "")
}

// TestEditorProblemsInPages has something for each rule that looks at a whole page.
func TestEditorProblemsInPages(t *testing.T) {
	c := editor(t, `
-- css/input.css --
@import "tailwindcss" source("../views");
-- views/a.html --
<select class="rounded-md border-gray-300 focus:ring-indigo-500"></select>
<div class="flex items-center"><div class="flex-1"><p class="truncate">{{.Name}}</p></div><b>1</b></div>
<div class="group"><button class="opacity-0 group-hover:opacity-100">Delete</button></div>
<a class="outline-none" href="/">Home</a>
<div><div class="overflow-hidden rounded-lg"><h2 class="sticky top-0">Name</h2></div></div>
<p class="w-[500] h-[100vh-4rem]"></p>
<div class="bg-gray-900 text-white"><select class="rounded-md bg-white/5"><option>1</option></select></div>
`, `{}`)
	c.openFile("views/a.html")
	c.shows("views/a.html", `
1:27-42 needsFormsPlugin: "border-gray-300" and "focus:ring-indigo-500" have no effect, because nothing gives this <select> a border or a ring; add "border" and "focus:ring-2", or load the plugin @tailwindcss/forms
2:32-36 textNotCut: "truncate" in line 2 cuts nothing off, because this <div> is never narrower than the text in it; add "min-w-0"
3:45-68 needsMouse: "group-hover:opacity-100" needs a mouse, so nobody sees this <button> on a phone or with the keyboard; add "pointer-coarse:opacity-100 focus-visible:opacity-100"
4:11-23 noFocusOutline: "outline-none" hides the keyboard focus on this <a>; leave it out, since a click shows no outline anyway
5:6-10 neverSticks: "sticky" in line 5 never sticks, because "overflow-hidden" keeps it to this <div>, which never scrolls; write "overflow-clip" in its place
6:11-18 invalidValue: "w-[500]" has a value that browsers ignore, because 500 has no unit; did you mean "w-[500px]"?
6:19-33 invalidValue: "h-[100vh-4rem]" has a value that browsers ignore, because they only calculate in calc(); did you mean "h-[calc(100vh-4rem)]"?
7:37-44 noColorScheme: the list of this <select> has light text on white in Chrome and Edge on Windows and Linux, because its options have no dark background; give it the class "*:bg-gray-800"
`)
}

func TestEditorProblemsInStylesheets(t *testing.T) {
	t.Parallel()
	c := editor(t, `
-- package.json --
{}
-- app.css --
@import "tailwindcss";
@import "./more.css";
.a { @apply p-4; }
-- more.css --
@theme {
  --color-brand: #123456;
}
-- page.html --
<p class="text-brand"></p>
`, `{}`)

	c.openFile("app.css")
	c.shows("app.css", "")
	c.openFile("page.html")
	c.shows("page.html", "")
	c.write("app.css", `@import "tailwindcss";
@import "./more.css";
.a { @apply p-4 p-6 flx text-brnd w-[1rem]; }
.b { color: --theme(--color-brnd); }
.c { @variant hovr { color: red; } }
@source "./views";
`)
	c.shows("app.css", `
3:13-16 cssConflict: "p-4" has no effect next to "p-6", which comes later in Tailwind's CSS
3:21-24 invalidApply: can't apply the unknown class "flx"; did you mean "flex"?
3:25-34 invalidApply: can't apply the unknown class "text-brnd"; did you mean "text-brand"?
3:35-43 suggestCanonicalClasses: "w-[1rem]" can be written as "w-4"
4:21-33 invalidConfigPath: the theme has no "--color-brnd"; did you mean "--color-brand"?
5:15-19 invalidVariant: unknown variant "hovr"; did you mean "hover"?
6:9-18 missingSource: there is no "./views", so Tailwind finds no classes there
`)

	// What only a build finds, with another stylesheet as it is in the editor
	c.openFile("more.css")
	c.shows("more.css", "")
	c.write("more.css", "@theme {\n  color: red;\n}\n")
	c.shows("more.css", `
2:3-13 buildError: `+"`@theme` blocks must only contain custom properties or `@keyframes`."+`
`)
	c.write("app.css", "@import \"tailwindcss\";\n.a {\n  color: red;\n")
	c.shows("app.css", `
2:1-3 buildError: Missing closing } at .a
`)

	// The page goes by what is saved
	c.write("page.html", `<p class="text-brand flex"></p>`)
	c.shows("page.html", "")
	c.save("more.css", "@theme {\n  --color-other: red;\n}\n", false)
	c.shows("page.html", `
1:11-21 unknownClass: unknown class "text-brand": the theme has no color "brand"
`)
}

// TestEditorShorterInUtilities: what a class is made of is all that it does, so it could be
// written as the class itself, and then nothing builds.
func TestEditorShorterInUtilities(t *testing.T) {
	t.Parallel()
	c := editor(t, `
-- package.json --
{}
-- more.css --
@utility box { @apply p-2 flex; }
@utility pad { padding: 5px; }
@utility tab-* { tab-size: --value(integer); }
-- app.css --
`, `{}`)
	c.save("app.css", `@import "tailwindcss";
@import "./more.css";
.a { @apply flex p-2; }
.b { @apply hover:p-[5px] [tab-size:4]; }
@utility c { @apply p-2 flex; }
@utility d { &:focus { @apply hover:p-[5px] md:[tab-size:4]!; } }
@utility e { @apply w-[1rem] flex; }
.f { /* @utility */ @apply p-[5px]; }
`, false)
	c.openFile("app.css")
	c.shows("app.css", `
3:13-17 suggestFewerClasses: "flex p-2" can be written as "box"
4:13-26 suggestCanonicalClasses: "hover:p-[5px]" can be written as "hover:pad"
4:27-39 suggestCanonicalClasses: "[tab-size:4]" can be written as "tab-4"
7:21-29 suggestCanonicalClasses: "w-[1rem]" can be written as "w-4"
8:28-35 suggestCanonicalClasses: "p-[5px]" can be written as "pad"
`)
	c.openFile("more.css")
	c.shows("more.css", "")
}

func TestEditorProblemsWithTailwind3(t *testing.T) {
	t.Parallel()
	c := editor(t, `
-- package.json --
{}
-- tailwind.config.js --
module.exports = {content: ['./views/*.html'], theme: {extend: {colors: {brand: '#123456'}}}}
-- in.css --
@tailwind base;
@tailwind components;
@tailwind utilities;
.a { @apply p-4; }
-- views/page.html --
<p class="text-brand p-4 p-6 text-brnd w-[16px]"></p>
`, `{}`)
	c.openFile("views/page.html")
	c.shows("views/page.html", `
1:22-25 cssConflict: "p-4" has no effect next to "p-6", which comes later in Tailwind's CSS
1:30-39 unknownClass: unknown class "text-brnd"; did you mean "text-brand"?
`)
	c.openFile("in.css")
	c.shows("in.css", "")
	c.write("in.css", "@tailwind base;\n@tailwind utilities;\n.a { @apply p-4 nope; color: theme('colors.brnd'); }\n@screen mid { .b { color: red } }\n")
	c.shows("in.css", `
3:17-21 invalidApply: can't apply the unknown class "nope"
3:37-48 invalidConfigPath: the theme has no "colors.brnd"; did you mean "colors.brand"?
4:9-12 invalidScreen: the theme has no screen "mid"; did you mean "md"?
`)

	c.save("tailwind.config.js", "module.exports = {content: ['./views/*.html'], theme: foo}\n", false)
	c.shows("tailwind.config.js", `
1:55-58 buildError: foo is not defined
`)
	c.save("tailwind.config.js", "module.exports = {content: ['./views/*.html'], theme: {extend: {colors: {brnd: '#123456'}}}}\n", false)
	c.shows("tailwind.config.js", "")
	c.shows("views/page.html", `
1:11-21 unknownClass: unknown class "text-brand": the theme has no color "brand"
1:22-25 cssConflict: "p-4" has no effect next to "p-6", which comes later in Tailwind's CSS
`)
}

// TestEditorGoesOn: with a mistake in one rule of a stylesheet, all else that it defines counts.
func TestEditorGoesOn(t *testing.T) {
	t.Parallel()
	const flexx = "invalidApply: can't apply the unknown class \"flexx\"; did you mean \"flex\"?"
	for name, tt := range map[string]struct{ files, sheet, inSheet, page, inPage string }{
		"Tailwind 4": {
			"\n-- app.css --\n@import \"tailwindcss\";\n",
			`@import "tailwindcss";
@theme { --color-navy: navy; --spacing-bay: 9px; }
@utility tab { @apply flexx; }
@utility box { color: theme(colors.none); top: 0; }
@utility row-* { @apply p-bay flexx; width: --value(integer); }
.btn { @variant nope { @apply p-bay; } }
`,
			"3:23-28 " + flexx + `
4:29-40 invalidConfigPath: the theme has no "colors.none"
5:31-36 ` + flexx + `
6:17-21 invalidVariant: unknown variant "nope"
`,
			`<p class="hover:tab hover:box row-2 hover:btn text-navy text-navyy m-bay">`,
			`1:37-46 unknownClass: "hover:btn" does nothing, because "btn" is not a @utility
1:57-67 unknownClass: unknown class "text-navyy"; did you mean "text-navy"?
`,
		},
		"Tailwind 3": {
			"\n-- tailwind.config.js --\nmodule.exports = {content: ['./page.html'], theme: {extend: {colors: {navy: 'navy'}}}}\n-- app.css --\n@tailwind utilities;\n",
			`@tailwind components;
@tailwind utilities;
@layer components { .tab { @apply flexx; } .box { color: theme('colors.none'); top: 0; } }
@layer utilities { @screen nope { .row { @apply p-4 flexx; } } }
.btn { top: 0; }
`,
			"3:35-40 " + flexx + `
3:65-76 invalidConfigPath: the theme has no "colors.none"
4:28-32 invalidScreen: the theme has no screen "nope"
4:53-58 ` + flexx + `
`,
			`<p class="hover:tab hover:box hover:row btn text-navy text-navyy">`,
			`1:55-65 unknownClass: unknown class "text-navyy"; did you mean "text-navy"?
`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := editor(t, "\n-- package.json --\n{}\n-- page.html --\n"+tt.page+tt.files, `{}`)
			c.save("app.css", tt.sheet, false)
			c.openFile("page.html")
			c.shows("page.html", "\n"+tt.inPage)
			c.openFile("app.css")
			c.shows("app.css", "\n"+tt.inSheet)
		})
	}
}

// TestEditorTypedTheme: what somebody adds to a stylesheet counts in it before it is saved, and in
// others that are open.
func TestEditorTypedTheme(t *testing.T) {
	t.Parallel()
	const page = `<p class="hover:tab text-navy"></p>`
	c := editor(t, `
-- package.json --
{}
-- app.css --
@import "tailwindcss";
@import "./more.css";
-- more.css --
.a { top: 0; }
-- page.html --
`+page, `{}`)
	c.openFile("page.html")
	c.shows("page.html", `
1:11-20 unknownClass: unknown class "hover:tab"
`)
	c.openFile("app.css")
	c.shows("app.css", "")
	c.openFile("more.css")
	c.shows("more.css", "")
	const text = `@import "tailwindcss";
@import "./more.css";
@theme { --color-navy: navy; }
@utility tab { color: theme(colors.navy); @apply text-navy text-navyy; }
.b { color: theme(colors.navyy); @apply tab hover:tabb; }
`
	c.write("app.css", text)
	c.shows("app.css", `
4:60-70 invalidApply: can't apply the unknown class "text-navyy"; did you mean "text-navy"?
5:19-31 invalidConfigPath: the theme has no "colors.navyy"; did you mean "--color-navy"?
5:45-55 invalidApply: can't apply the unknown class "hover:tabb"; did you mean "hover:tab"?
`)
	c.write("more.css", ".a { @apply tab text-navy text-navyy; }\n")
	c.shows("more.css", `
1:27-37 invalidApply: can't apply the unknown class "text-navyy"; did you mean "text-navy"?
`)
	c.save("app.css", text, true)
	c.shows("page.html", "")
}

func TestFinderKeepsProjects(t *testing.T) {
	f := newProblemFinder(nil)
	a, b := &editorProject{}, &editorProject{}
	f.projects[a], f.projects[b] = &checkedProject{}, &checkedProject{}
	f.keep([]*editorProject{a})
	f.want(&toLook{project: b})
	if f.next(); len(f.projects) != 2 {
		t.Error("forgot a project that is newer than the list")
	}
	f.keep([]*editorProject{b})
	if f.next(); f.projects[a] != nil || f.projects[b] == nil {
		t.Error("only the other project is still there")
	}
}

// A project that has only a stylesheet yet
func TestEditorProblemsWithoutPages(t *testing.T) {
	t.Parallel()
	for name, files := range map[string]string{
		"Tailwind 4": `
-- package.json --
{}
-- in.css --
@import "tailwindcss";
`,
		"Tailwind 3": `
-- tailwind.config.js --
module.exports = {content: ['./*.html']}
-- in.css --
@tailwind utilities;
`,
		"Tailwind 3 without a config": `
-- in.css --
@tailwind utilities;
`,
	} {
		t.Run(name, func(t *testing.T) {
			c := editor(t, files, `{}`)
			c.openFile("in.css")
			c.shows("in.css", "")
			c.open("page.html", "html", `<p class="p-4 p-6 flx"></p>`)
			c.shows("page.html", `
1:11-14 cssConflict: "p-4" has no effect next to "p-6", which comes later in Tailwind's CSS
1:19-22 unknownClass: unknown class "flx"; did you mean "flex"?
`)
		})
	}
}

func TestEditorRepairs(t *testing.T) {
	t.Parallel()
	c := editor(t, `
-- package.json --
{}
-- in.css --
@import "tailwindcss";
-- page.html --
<p class="p-4 p-6 flx"></p>
`, `{}`)
	want := func(got, want string) {
		t.Helper()
		if want = strings.TrimPrefix(want, "\n"); got != want {
			t.Errorf("got\n%s\nwant\n%s", got, want)
		}
	}
	c.openFile("page.html")

	// Asked for at once, before anything is known
	text := `<p class="p-4 p-6 flx w-[16px] h-[1rem] md:h-[4px]"></p>` + "\n" + `<p class="flex p-2"></p>`
	c.write("page.html", text)
	want(c.repairs("page.html", text, "1:20-20"), `
quickfix: Replace with 'flex'
<p class="p-4 p-6 flex w-[16px] h-[1rem] md:h-[4px]"></p>
<p class="flex p-2"></p>
refactor.rewrite.sortClasses: Sort the class names
<p class="flx h-[1rem] w-[16px] p-4 p-6 md:h-[4px]"></p>
<p class="flex p-2"></p>
`)
	for _, part := range []string{"1:19-19", "1:22-22"} { // right before the word, and right behind it
		want(c.repairs("page.html", text, part, "quickfix"), `
quickfix: Replace with 'flex'
<p class="p-4 p-6 flex w-[16px] h-[1rem] md:h-[4px]"></p>
<p class="flex p-2"></p>
`)
	}
	want(c.repairs("page.html", text, "1:12-12", "quickfix"), `
quickfix: Delete 'p-4'
<p class="p-6 flx w-[16px] h-[1rem] md:h-[4px]"></p>
<p class="flex p-2"></p>
quickfix: Delete 'p-6'
<p class="p-4 flx w-[16px] h-[1rem] md:h-[4px]"></p>
<p class="flex p-2"></p>
`)
	want(c.repairs("page.html", text, "1:42-42", "quickfix"), `
quickfix: Replace with 'md:h-1'
<p class="p-4 p-6 flx w-[16px] h-[1rem] md:h-1"></p>
<p class="flex p-2"></p>
quickfix: Repair all of this kind in the file (suggestCanonicalClasses)
<p class="p-4 p-6 flx w-4 h-4 md:h-1"></p>
<p class="flex p-2"></p>
`)

	// When it saves the file
	want(c.repairs("page.html", text, "1:1-1", "source.fixAll"), `
source.fixAll.go4wind: Repair all that is safe to repair
<p class="p-4 p-6 flx w-4 h-4 md:h-1"></p>
<p class="flex p-2"></p>
`)
	want(c.repairs("page.html", text, "1:1-1", "source.sortClasses.go4wind"), `
source.sortClasses.go4wind: Sort all class names
<p class="flx h-[1rem] w-[16px] p-4 p-6 md:h-[4px]"></p>
<p class="flex p-2"></p>
`)

	// Nothing to do
	want(c.repairs("page.html", text, "2:12-12"), "")
	c.write("page.html", `<p class="flex p-2"></p>`)
	want(c.repairs("page.html", text, "1:1-1", "source"), "")

	// With lines of at most 20 characters
	c = startEditor(t, Options{}, c.dir, allCapabilities, nil, EditorOptions{Sort: SortOptions{Wrap: 20}})
	text = "templ A() {\n\t<p class=\"flex p-2\"></p>\n\t<p class=\"p-2 flex\"></p>\n}\n"
	c.open("a.templ", "templ", text)
	want(c.repairs("a.templ", text, "2:13-13", "refactor"), `
refactor.rewrite.sortClasses: Wrap the class names
templ A() {
	<p
		class="
			flex p-2
		"></p>
	<p class="p-2 flex"></p>
}

`)
	want(c.repairs("a.templ", text, "3:13-13", "refactor"), `
refactor.rewrite.sortClasses: Sort the class names
templ A() {
	<p class="flex p-2"></p>
	<p
		class="
			flex p-2
		"></p>
}

`)
	want(c.repairs("a.templ", text, "1:1-1", "source"), `
source.sortClasses.go4wind: Sort and wrap all class names
templ A() {
	<p
		class="
			flex p-2
		"></p>
	<p
		class="
			flex p-2
		"></p>
}

`)
}

func TestEditorLevels(t *testing.T) {
	t.Parallel()
	c := editor(t, `
-- package.json --
{}
-- in.css --
@import "tailwindcss" prefix(tw);
-- page.html --
<p class="tw:p-4 tw:p-6 tw:flx tw:w-[16px] tw:h-1 tw:w-1 card"></p>
<p class="tw:h-4 tw:w-4 tw:nope-2"></p>
`, `{"lint": {"cssConflict": "error", "suggestCanonicalClasses": "ignore", "unknownClass": "info", "suggestFewerClasses": "warning"}}`)
	c.openFile("page.html")
	c.shows("page.html", `
1:11-17 cssConflict: "tw:p-4" has no effect next to "tw:p-6", which comes later in Tailwind's CSS
1:25-31 unknownClass: unknown class "tw:flx"; did you mean "tw:flex"?
1:51-57 cssConflict: "tw:w-1" has no effect next to "tw:w-[16px]", which comes later in Tailwind's CSS
2:11-17 suggestFewerClasses: "tw:h-4 tw:w-4" can be written as "tw:size-4"
2:25-34 unknownClass: unknown class "tw:nope-2"
`)
	var got []int
	for _, d := range c.last.Diagnostics {
		got = append(got, d.Severity)
	}
	if want := []int{1, 3, 1, 2, 3}; !slices.Equal(got, want) {
		t.Errorf("the levels are %v, want %v", got, want)
	}
}

// A word at the cursor isn't wrong yet
func TestEditorWhileTyping(t *testing.T) {
	c := openTyped(t, time.Hour)
	// after inserts something and returns the problems then.
	after := func(line, character int, text string) string {
		t.Helper()
		c.insert("page.html", line, character, text)
		for {
			if p := c.nextProblems("page.html"); p.Version == c.versions["page.html"]+1 {
				return "\n" + problemsIn(p)
			}
		}
	}
	c.insert("page.html", 1, 16, "blo")
	if got, want := after(1, 19, "c"), `
2:11-15 unknownClass: unknown class "blok"; did you mean "block"?
`; got != want {
		t.Errorf("bloc: got%swant%s", got, want)
	}
	if got, want := after(1, 16, "md:"), `
2:11-15 unknownClass: unknown class "blok"; did you mean "block"?
`; got != want {
		t.Errorf("md:bloc: got%swant%s", got, want)
	}
	if got, want := after(2, 3, " id=a"), `
1:16-23 unknownClass: unknown class "md:bloc"; did you mean "md:block"?
2:16-20 unknownClass: unknown class "blok"; did you mean "block"?
`; got != want {
		t.Errorf("another line: got%swant%s", got, want)
	}
}

// … until nobody has written anything for a while
func TestEditorAfterTyping(t *testing.T) {
	c := openTyped(t, 2*time.Second) // longer than the first build of the stylesheet takes
	c.insert("page.html", 1, 16, "bloc")
	c.shows("page.html", `
1:16-20 unknownClass: unknown class "bloc"; did you mean "block"?
2:11-15 unknownClass: unknown class "blok"; did you mean "block"?
`)
}

// openTyped opens a page in which somebody writes, with stillWriting set.
func openTyped(t *testing.T, while time.Duration) *editorClient {
	was := stillWriting
	t.Cleanup(func() { stillWriting = was })
	stillWriting = while
	c := editor(t, `
-- package.json --
{}
-- in.css --
@import "tailwindcss";
-- page.html --
<p class="flex "></p>
<p class="blok"></p>
`, `{}`)
	c.openFile("page.html")
	c.shows("page.html", `
2:11-15 unknownClass: unknown class "blok"; did you mean "block"?
`)
	return c
}

// The config is open too
func TestEditorProblemsInConfig(t *testing.T) {
	c := editor(t, `
-- package.json --
{}
-- tailwind.config.js --
module.exports = {content: ['./*.html']}
-- in.css --
@tailwind utilities;
-- page.html --
<p class="text-brand"></p>
`, `{}`)
	c.openFile("page.html")
	c.shows("page.html", `
1:11-21 unknownClass: unknown class "text-brand": the theme has no color "brand"
`)
	c.openFile("tailwind.config.js")
	c.shows("tailwind.config.js", "")
	text := "module.exports = {content: ['./*.html'], theme: {extend: {colors: {brand: colour}}}}\n"
	c.write("tailwind.config.js", text)
	c.save("tailwind.config.js", text, true)
	c.shows("tailwind.config.js", `
1:75-81 buildError: colour is not defined
`)
	text = strings.Replace(text, "colour", "'#123456'", 1)
	c.write("tailwind.config.js", text)
	c.save("tailwind.config.js", text, true)
	c.shows("tailwind.config.js", "")
	c.shows("page.html", "")
}

// TestEditorGoModules: a stylesheet that names files of a Go module by their path in Go.
func TestEditorGoModules(t *testing.T) {
	c := editor(t, `
-- app/go.mod --
module example.com/app

go 1.24

require example.com/kit v1.0.0

replace example.com/kit => ../kit
-- app/app.css --
@import "tailwindcss";
@import "example.com/kit/css/theme.css";
@source "example.com/kit/views";
@source "example.com/kit/nothing";
@source "./nothing";
-- app/a.html --
<p class="text-kit"></p>
-- kit/go.mod --
module example.com/kit

go 1.24
-- kit/css/theme.css --
@theme { --color-kit: #123456; }
-- kit/views/a.html --
<p></p>
`, `{}`)
	c.openFile("app/app.css")
	c.shows("app/app.css", `
4:9-34 missingSource: classes from example.com/kit/nothing may be missing: there is no nothing in KIT, the folder of the module example.com/kit
5:9-20 missingSource: there is no "./nothing", so Tailwind finds no classes there
`)
	c.openFile("app/a.html")
	if got := c.hovers("app/a.html", `<p class="¦text-kit"></p>`); !strings.Contains(got, "#123456") {
		t.Errorf("got %s", got)
	}
	var links []lsp.DocumentLink
	json.Unmarshal(c.request("textDocument/documentLink", c.about("app/app.css")), &links)
	got := ""
	for _, l := range links {
		got += fmt.Sprintf("%d: %s\n", l.Range.Start.Line+1, strings.TrimPrefix(l.Target, lsp.URIOf(c.dir)))
	}
	if want := "2: /kit/css/theme.css\n3: /kit/views\n4: /kit/nothing\n5: /app/nothing\n"; got != want {
		t.Errorf("links: got\n%s\nwant\n%s", got, want)
	}
}
