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
	"github.com/gav4you/go4wind/internal/mcp"
)

// askServer asks a server for assistants, as the command go4wind mcp has it, with arguments in
// JSON.
func askServer(t *testing.T, s *mcpServer, tool, arguments string) (answer string, err error) {
	t.Helper()
	var given map[string]any
	if err := json.Unmarshal([]byte(arguments), &given); err != nil {
		t.Fatalf("%s: %v", arguments, err)
	}
	for _, known := range s.tools() {
		if known.Name != tool {
			continue
		}
		read := mcp.Arguments{}
		for name, value := range given {
			switch value := value.(type) {
			case string:
				read[name] = value
			case float64:
				read[name] = int(value)
			case bool:
				read[name] = value
			case []any:
				list := []string{}
				for _, one := range value {
					list = append(list, one.(string))
				}
				read[name] = list
			}
		}
		return known.Call(read)
	}
	t.Fatalf("there is no tool %s", tool)
	return "", nil
}

// TestMCPServer asks the questions in testdata/assistants.txt in the projects there, and
// compares the answers.
func TestMCPServer(t *testing.T) {
	const file = "../testdata/assistants.txt"
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.ReplaceAll(string(raw), "\r\n", "\n")
	projects := strings.Split(want, "\n== ")
	got := slices.Clone(projects)
	if *updateEditors {
		t.Cleanup(func() {
			if err := os.WriteFile(file, []byte(strings.Join(got, "\n== ")), 0o666); err != nil {
				t.Fatal(err)
			}
		})
	}
	for i, project := range projects[1:] {
		name, _, _ := strings.Cut(project, " ==\n")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			parts := strings.Split(project, "\n>> ")
			s := newMCPServer(Options{Dir: writeProject(t, parts[0]).Dir}, CheckOptions{})
			var b strings.Builder
			b.WriteString(parts[0])
			for _, part := range parts[1:] {
				asked, _, _ := strings.Cut(part, "\n")
				tool, arguments, _ := strings.Cut(asked, " ")
				answer, err := askServer(t, s, tool, arguments)
				if err != nil {
					answer = "error: " + err.Error()
				}
				answer = strings.ReplaceAll(answer, s.folders[0], "FOLDER")
				answer = asked + "\n" + strings.TrimSuffix(answer, "\n") + "\n"
				b.WriteString("\n>> " + answer)
				if answer != part && !*updateEditors {
					t.Errorf("got\n%s\nwant\n%s", answer, part)
				}
			}
			got[i+1] = b.String()
		})
	}
}

// TestMCPServerAfterChanges: an assistant changes the files that it asks about.
func TestMCPServerAfterChanges(t *testing.T) {
	t.Parallel()
	const sheet = "@import \"tailwindcss\";\n@theme { --color-brand: #112233; --color-main: #112233; }\n"
	dir := writeProject(t, `
-- app.css --
`+sheet+`
-- a.html --
<p class="bg-main">One</p>
-- tailwind.config.js --
module.exports = { theme: { colors: { other: 'red' } } }
`).Dir
	s := newMCPServer(Options{Dir: dir}, CheckOptions{})
	asks := func(tool, arguments, want string) {
		t.Helper()
		answer, err := askServer(t, s, tool, arguments)
		if err != nil {
			answer = "error: " + err.Error()
		}
		if answer = strings.TrimSpace(answer); answer != strings.TrimSpace(want) {
			t.Errorf("%s %s: got\n%s\nwant\n%s", tool, arguments, answer, want)
		}
	}
	const explain, class = "explain_classes", `{"classes": ["bg-brand"]}`
	const find, css = "find_classes", `{"query": "background: #112233"}`
	asks(explain, class, "bg-brand { background-color: #112233; }")
	asks(find, css, "bg-main\n\nbg-main { background-color: #112233; }\n  the same: bg-brand")

	addFiles(t, dir, "\n-- app.css --\n"+strings.ReplaceAll(sheet, "112233", "445566")+"\n-- b.html --\n<p class=\"bg-brand\">\n-- c.html --\n<p class=\"hover:bg-brand/50\">")
	asks(explain, class, "bg-brand { background-color: #445566; }")
	asks(find, `{"query": "background: #445566"}`, "bg-brand\n\nbg-brand { background-color: #445566; }\n  the same: bg-main")

	addFiles(t, dir, "\n-- b.html --\n<p class=\"bg-main\">\n-- c.html --\n<p class=\"hover:bg-main/50\">")
	asks(find, `{"query": "background: #445566"}`, "bg-main\n\nbg-main { background-color: #445566; }\n  the same: bg-brand")

	const wrong, flexx = "@theme { color: red }", `a.html:1:11: unknown class "flexx"; did you mean "flex"?`
	const mistake = "app.css:3:10: `@theme` blocks must only contain custom properties or `@keyframes`.\n\n  @theme {\n>   color: red;\n  }"
	addFiles(t, dir, "\n-- a.html --\n<p class=\"flexx p-4 px-2\">")
	asks("check_files", `{"files": ["a.html"]}`, flexx)
	addFiles(t, dir, "\n-- app.css --\n"+sheet+wrong)
	if err := os.Remove(filepath.Join(dir, "tailwind.config.js")); err != nil { // which the check has looked at
		t.Fatal(err)
	}
	asks(explain, class, "There is a mistake in the project now, so this is from before it: "+mistake+"\n\nbg-brand { background-color: #445566; }")
	asks("check_files", `{}`, mistake+"\nThe class names can only be checked once that is corrected.")
	asks("check_files", `{"files": ["a.html", "b.html"]}`, mistake+"\nThe class names in a.html, b.html can only be checked once that is corrected.")

	// A mistake in one rule changes nothing for what else is in the stylesheet
	const inRule = "app.css:3:15: Cannot apply unknown utility class `flexx`. Did you mean `flex`?"
	addFiles(t, dir, "\n-- app.css --\n"+sheet+".btn { @apply flexx; }\n.box { @apply mt-2 mb-2 p-4 px-2; }")
	asks(explain, `{"classes": ["bg-brand", "btn"]}`, "There is a mistake in the project now: "+inRule+"\n\nbg-brand { background-color: #112233; }\nbtn { @apply flexx; }\n  It is a class of the project, with rules in app.css")
	asks("check_files", `{}`, inRule+"\n"+flexx)
	asks("check_files", `{"files": ["a.html", "b.html"]}`, flexx+"\n"+inRule)
	asks("check_files", `{"files": ["app.css"]}`, "app.css:3:15: can't apply the unknown class \"flexx\"; did you mean \"flex\"?\n\nThese are no mistakes, but there is a shorter form:\napp.css:4:15: \"mt-2 mb-2\" can be written as \"my-2\"")

	addFiles(t, dir, "\n-- app.css --\n"+sheet+".btn { @apply flex; }\n-- a.html --\n<p class=\"flexx bg-main btn\">")
	asks(explain, `{"classes": ["bg-brand", "btn"]}`, "bg-brand { background-color: #112233; }\nbtn { display: flex; }\n  It is a class of the project, with rules in app.css")
	asks("check_files", `{"files": ["a.html", "b.html"]}`, flexx)

	if err := os.Remove(filepath.Join(dir, "app.css")); err != nil {
		t.Fatal(err)
	}
	addFiles(t, dir, "\n-- new.css --\n@import \"tailwindcss\" prefix(tw);")
	asks(explain, `{"classes": ["bg-brand", "tw:flex"]}`, "bg-brand: there is no such class, neither in Tailwind CSS nor in the project's stylesheets\ntw:flex { display: flex; }")
	if len(s.checked) != 1 {
		t.Errorf("it still has %d projects", len(s.checked))
	}

	// Files of the project that are in another folder. All have a time of their own that is long
	// ago, and only that shows whether they have changed
	dir = writeProject(t, "").Dir
	at := time.Now().Add(-24 * time.Hour)
	write := func(name, text string) {
		t.Helper()
		addFiles(t, dir, "\n-- "+name+" --\n"+text)
		at = at.Add(time.Minute)
		if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(name)), at, at); err != nil {
			t.Fatal(err)
		}
	}
	const theme = "@theme { --color-brand: #112233; --color-main: #112233; }\n"
	write("app/app.css", "@import \"tailwindcss\";\n@import \"../shared/theme.css\";\n@import \"../more.css\";\n@plugin \"../plugin.js\";\n@source \"../shared\";\n")
	write("more.css", ".tray { top: 0 }")
	write("plugin.js", "module.exports = () => {}")
	write("app/site.css", "")
	write("shared/theme.css", theme)
	write("shared/a.html", `<p class="bg-main">`)
	write("shared/b.html", `<p class="bg-navy">`)
	write("shared/c.html", `<p class="bg-navy">`)
	s = newMCPServer(Options{Dir: filepath.Join(dir, "app")}, CheckOptions{})
	asks(find, css, "bg-main\n\nbg-main { background-color: #112233; }\n  the same: bg-brand")
	write("shared/a.html", `<p class="bg-brand">`)
	asks(find, css, "bg-brand\n\nbg-brand { background-color: #112233; }\n  the same: bg-main")
	write("plugin.js", "module.exports = ({ addUtilities }) => addUtilities({ '.bg-navy': { 'background-color': '#112233' } })")
	asks(find, css, "bg-navy\n\nbg-navy { background-color: #112233; }\n  the same: bg-brand bg-main")
	const noCart = "cart: there is no such class, neither in Tailwind CSS nor in the project's stylesheets"
	asks(explain, `{"classes": ["cart"]}`, noCart)
	write("app/site.css", ".cart { top: 0 }")
	asks(explain, `{"classes": ["cart"]}`, "cart { top: 0; }\n  It is a class of the project, with rules in site.css")
	write("app/site.css", ".car { top: 0 }")
	asks(explain, `{"classes": ["cart"]}`, noCart)
	write("more.css", ".trays { top: 0 }")
	asks(explain, `{"classes": ["tray"]}`, strings.Replace(noCart, "cart", "tray", 1))
	write("shared/theme.css", theme+".cart { left: 0 }")
	if answer, err := askServer(t, s, explain, `{"classes": ["cart"]}`); err != nil || !strings.HasPrefix(answer, "cart { left: 0; }\n") || !strings.HasSuffix(answer, "/shared/theme.css\n") {
		t.Errorf("a class in another folder: got %s %v", answer, err)
	}

	// Another project that had a mistake when somebody asked about it
	dir = writeProject(t, "\n-- app.css --\n@import \"tailwindcss\";\n-- docs/app.css --\n"+sheet+wrong).Dir
	s = newMCPServer(Options{Dir: dir}, CheckOptions{})
	asks(explain, `{"classes": ["flex"], "file": "docs/app.css"}`, "error: go4wind can't load docs/app.css: docs/"+mistake)
	addFiles(t, dir, "\n-- docs/app.css --\n"+sheet)
	asks(explain, `{"classes": ["flex"]}`, "For app.css. There is also docs/app.css: name a file to ask about its project.\n\nflex { display: flex; }")
}

// TestMCPServerSlowLooks: where a look at the files takes long, there isn't one for each
// question. But an assistant that has changed something can always ask about that.
func TestMCPServerSlowLooks(t *testing.T) {
	t.Parallel()
	dir := writeProject(t, `
-- one/app.css --
@import "tailwindcss";
@theme { --color-own: #111111; }
-- one/a.html --
<p class="card flexx text-own">
`).Dir
	s := newMCPServer(Options{Dir: dir}, CheckOptions{})
	says := func(tool, arguments, want string) {
		t.Helper()
		answer, err := askServer(t, s, tool, arguments)
		if err != nil {
			answer = "error: " + err.Error()
		}
		if !strings.Contains(answer, want) {
			t.Errorf("%s %s: no %q in\n%s", tool, arguments, want, answer)
		}
		s.took = time.Hour // as if it had taken so long each time
		for _, c := range s.checked {
			c.took = time.Hour
		}
	}
	const card = `{"classes": ["card"]}`
	says("explain_classes", card, "card: there is no such class")
	addFiles(t, dir, "\n-- one/site.css --\n.card { top: 0 }\n-- two/app.css --\n@import \"tailwindcss\";\n@theme { --color-own: #222222; }")
	says("explain_classes", card, "card: there is no such class") // from before
	says("check_files", `{"files": ["one/a.html"]}`, "one/a.html:1:16: unknown class \"flexx\"")
	says("explain_classes", card, "card { top: 0; }\n  It is a class of the project, with rules in one/site.css")
	says("explain_classes", `{"classes": ["text-own"]}`, "text-own { color: #111111; }")
	says("explain_classes", `{"classes": ["text-own"], "file": "two/app.css"}`, "For two/app.css.\n\ntext-own { color: #222222; }")

	addFiles(t, dir, "\n-- three/app.css --\n@import \"tailwindcss\";\n@theme { --color-own: #333333; }\n-- three/c.html --\n<p class=\"blokc\">")
	says("check_files", `{}`, "\nOf three/app.css:\n")
	addFiles(t, dir, "\n-- one/a.html --\n<p class=\"hiden\">")
	says("check_files", `{"files": ["one"]}`, `one/a.html:1:11: unknown class "hiden"`)
	addFiles(t, dir, "\n-- four/app.css --\n@import \"tailwindcss\";\n@theme { color: red }")
	says("check_files", `{"files": ["four/app.css"]}`, "four/app.css:2:10: `@theme` blocks must only contain custom properties")

	// Later there is a new look
	for _, name := range []string{"one", "two", "three", "four"} {
		if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	addFiles(t, dir, "\n-- five/app.css --\n@import \"tailwindcss\";\n@theme { --color-own: #555555; }")
	s.searched = s.searched.Add(-20 * time.Hour)
	says("explain_classes", `{"classes": ["text-own"]}`, "text-own { color: #555555; }")
}

// TestMCPServerKeeps: while no file changes, a question doesn't load the project again, which
// can take long.
func TestMCPServerKeeps(t *testing.T) {
	t.Parallel()
	dir := writeProject(t, "\n-- app.css --\n@import \"tailwindcss\";\n-- a.html --\n<p class=\"flexx\">").Dir
	old := time.Now().Add(-time.Hour)
	for _, name := range []string{"app.css", "a.html", "."} {
		if err := os.Chtimes(filepath.Join(dir, name), old, old); err != nil {
			t.Fatal(err)
		}
	}
	s := newMCPServer(Options{Dir: dir}, CheckOptions{})
	loaded := func(want string) time.Time {
		t.Helper()
		if answer, err := askServer(t, s, "check_files", `{"files": ["a.html"]}`); err != nil || !strings.Contains(answer, want) {
			t.Fatalf("no %q in %s %v", want, answer, err)
		}
		return s.checked[s.projects[0]].loaded
	}
	first := loaded("flexx")
	if !loaded("flexx").Equal(first) {
		t.Error("loads everything again although no file has changed")
	}
	addFiles(t, dir, "\n-- a.html --\n<p class=\"blokc\">")
	if loaded("blokc").Equal(first) {
		t.Error("does not load a page that has changed")
	}
}

// TestMCPServerNotes: an answer also says what the server could not look at. The next one does
// not say it again.
func TestMCPServerNotes(t *testing.T) {
	t.Parallel()
	s := newMCPServer(Options{Dir: writeProject(t, "\n-- app.css --\n@import \"tailwindcss\";\n-- later/b.css --\n@import \"tailwindcss\";").Dir}, CheckOptions{})
	s.longest = -1
	const note = "\nNote: go4wind has not looked for projects in all of "
	for _, want := range []bool{true, false} {
		answer, err := askServer(t, s, "explain_classes", `{"classes": ["flex"]}`)
		if err != nil || !strings.Contains(answer, "flex { display: flex; }\n") || strings.Contains(answer, note) != want {
			t.Errorf("got %s %v, with a note: %v", answer, err, want)
		}
		s.longest, s.searched = time.Hour, time.Time{}
	}
}

// TestMCPServerSaid: a message names a file as an assistant does.
func TestMCPServerSaid(t *testing.T) {
	t.Parallel()
	dir := writeProject(t, "").Dir
	in := func(name string) string { return filepath.Join(dir, filepath.FromSlash(name)) }
	s := newMCPServer(Options{Dir: dir}, CheckOptions{})
	for message, want := range map[string]string{
		"there is no " + in("a/b.css"):                          "there is no a/b.css",
		in("a/b.css") + ":1:2: wrong, and so is " + in("c.css"): "a/b.css:1:2: wrong, and so is c.css",
		"nothing to do with a file":                             "nothing to do with a file",
	} {
		if got := s.said(message); got != want {
			t.Errorf("%s: got %s, want %s", message, got, want)
		}
	}
}

// TestMistakesWrite: a list of mistakes says how much it leaves out.
func TestMistakesWrite(t *testing.T) {
	const line = "a mistake\n" // of 10 bytes
	list := func(n int) (m mistakes) {
		for range n {
			m = append(m, mistakes{{places: []saidAt{{}}, text: "a mistake"}}...)
		}
		return m
	}
	for _, x := range []struct {
		n, longest int
		want       string
	}{
		{3, 1000, line + line + line},
		{3, 15, line + line + "… and 1 more\n"}, // it stops after what is too long
		{mostProblems, 100_000, strings.Repeat(line, mostProblems)},
		{mostProblems + 2, 100_000, strings.Repeat(line, mostProblems) + "… and 2 more\n"},
	} {
		for _, before := range []string{"", strings.Repeat("What it says before does not count.\n", 5)} {
			var b strings.Builder
			b.WriteString(before)
			if list(x.n).write(&b, x.longest); b.String() != before+x.want {
				t.Errorf("%d with %d bytes: got %q", x.n, x.longest, b.String())
			}
		}
	}

	// The places of one mistake
	for n, want := range map[int]string{
		1:  "a.html:1: a mistake\n",
		2:  "a.html:1: a mistake (also at 2)\n",
		11: "a.html:1: a mistake (also at 2 3 4 5 6 7 8 9 10 11)\n",
		12: "a.html:1: a mistake (also at 2 3 4 5 6 7 8 9 10 11 and 1 more)\n",
	} {
		var m mistakes
		for i := range n {
			m.add(saidAt{file: "a.html", at: fmt.Sprintf(":%d", i+1)}, "a mistake")
		}
		var b strings.Builder
		if m.write(&b, 1000); b.String() != want {
			t.Errorf("%d places: got %q", n, b.String())
		}
	}
}

// TestMCPServerSameTime: two files that are saved one right after the other can have the same
// time and size.
func TestMCPServerSameTime(t *testing.T) {
	dir := writeProject(t, `
-- app.css --
@import "tailwindcss";
@theme { --color-one: #112233; --color-two: #112233; }
`).Dir
	s := newMCPServer(Options{Dir: dir}, CheckOptions{})
	now := time.Now()
	defer func(old func() time.Time) { clock = old }(clock)
	clock = func() time.Time { return now }
	for _, x := range []struct{ page, sheet, wantClass, wantCard string }{
		{"bg-one", ".card { top: 0 }", "bg-one\n", "card { top: 0; }"},
		{"bg-two", ".cart { top: 0 }", "bg-two\n", "card: there is no such class"},
	} {
		addFiles(t, dir, "\n-- a.html --\n<p class=\""+x.page+"\">\n-- site.css --\n"+x.sheet)
		for _, name := range []string{"a.html", "site.css"} {
			if err := os.Chtimes(filepath.Join(dir, name), now, now); err != nil {
				t.Fatal(err)
			}
		}
		for tool, asked := range map[string][2]string{
			"find_classes":    {`{"query": "background: #112233"}`, x.wantClass},
			"explain_classes": {`{"classes": ["card"]}`, x.wantCard},
		} {
			if answer, err := askServer(t, s, tool, asked[0]); err != nil || !strings.HasPrefix(answer, asked[1]) {
				t.Errorf("%s in a page, %s: got %s %v, want %s", x.page, tool, answer, err, asked[1])
			}
		}
	}
}

// TestMCPServerNamesFile: of several stylesheets with rules for a class, the answer always
// names the main one, or else the one that it imports first.
func TestMCPServerNamesFile(t *testing.T) {
	const imports = "@import './z.css'; @import './a.css'; @import './b.css'; @import './c.css'; @import './d.css'; @import './e.css'; @import './f.css';"
	files := map[string]string{}
	for _, name := range strings.Fields("a b c d e f z") {
		files[name+".css"] = ".card { color: red } .box { color: red }"
	}
	for version, start := range map[int]string{3: imports + " @tailwind utilities;", 4: "@import 'tailwindcss'; " + imports} {
		files["main.css"] = start + " .card { top: 0 }"
		if version == 3 {
			files["tailwind.config.js"] = "module.exports = { content: [] }"
		} else {
			delete(files, "tailwind.config.js")
		}
		dir := folderWith(t, files)
		for range 3 {
			answer, err := askServer(t, newMCPServer(Options{Dir: dir}, CheckOptions{}), "explain_classes", `{"classes": ["card", "box"]}`)
			if err != nil {
				t.Fatal(err)
			}
			var named []string
			for _, line := range strings.Split(answer, "\n") {
				if _, file, ok := strings.Cut(line, "with rules in "); ok {
					named = append(named, file)
				}
			}
			if want := []string{"main.css", "z.css"}; !slices.Equal(named, want) {
				t.Errorf("Tailwind %d: it names %q, want %q, in\n%s", version, named, want, answer)
			}
		}
	}
}

// TestMCPServerFolders: where a server looks for projects.
func TestMCPServerFolders(t *testing.T) {
	dir := writeProject(t, `
-- one/.git/HEAD --
ref: refs/heads/main
-- one/package.json --
{}
-- one/app.css --
@import "tailwindcss";
@theme { --color-own: #111111; }
-- one/views/a.html --
<p></p>
-- two/app.css --
@import "tailwindcss";
@theme { --color-own: #222222; }
-- secret.css --
.secret { color: red }
`).Dir
	in := func(name string) string { return filepath.Join(dir, filepath.FromSlash(name)) }
	// says reports whether the color in an answer is the one of a project
	says := func(s *mcpServer, want string) {
		t.Helper()
		answer, err := askServer(t, s, "explain_classes", `{"classes": ["text-own"]}`)
		if err != nil {
			answer = err.Error()
		}
		if !strings.Contains(answer, want) {
			t.Errorf("no %q in %s", want, answer)
		}
	}

	// The current folder, or what the assistant has open
	t.Chdir(in("two"))
	s := newMCPServer(Options{}, CheckOptions{})
	says(s, "#222222")
	s.open([]string{lsp.URIOf(in("one"))})
	says(s, "#111111")
	s.open([]string{"https://example.com/", "untitled:1"}) // are no folders
	says(s, "#111111")
	s.open([]string{lsp.URIOf(in("two")), lsp.URIOf(in("one"))})
	says(s, "For "+filepath.ToSlash(realFile(in("one/app.css")))+". There is also "+filepath.ToSlash(realFile(in("two/app.css")))+": name a file")

	// A part of a project
	s.open([]string{lsp.URIOf(in("one/views"))})
	says(s, "#111111")
	if s := newMCPServer(Options{Dir: in("one/views")}, CheckOptions{}); true { // somebody wants no other one
		says(s, "no stylesheet in "+in("one/views")+" loads Tailwind CSS")
	}

	// All that somebody has
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	s.open([]string{lsp.URIOf(dir)})
	says(s, "go4wind does not look for projects in "+dir+", because all that somebody has can be there")
	root := filepath.VolumeName(dir) + string(filepath.Separator)
	s.open([]string{lsp.URIOf(root)})
	says(s, "go4wind does not look for projects in "+root)
	says(newMCPServer(Options{Dir: dir}, CheckOptions{}), "one/app.css") // unless somebody asks for it

	// Files outside of the folder
	s = newMCPServer(Options{Dir: in("one")}, CheckOptions{})
	names := []string{"../secret.css", in("secret.css"), "views/../../secret.css", lsp.URIOf(in("secret.css"))}
	os.Symlink(in("secret.css"), in("one/link.css"))
	if _, err := os.ReadFile(in("one/link.css")); err == nil { // Windows may not have links
		names = append(names, "link.css")
	}
	for _, name := range names {
		for _, question := range []string{`check_files {"files": [%q]}`, `explain_classes {"classes": ["flex"], "file": %q}`} {
			tool, arguments, _ := strings.Cut(fmt.Sprintf(question, name), " ")
			if answer, err := askServer(t, s, tool, arguments); err == nil || !strings.Contains(err.Error(), "go4wind only looks at what is there") {
				t.Errorf("%s of %s: %s %v", tool, name, answer, err)
			}
		}
	}
	for _, name := range []string{"views/a.html", in("one/views/a.html"), lsp.URIOf(in("one/views/a.html")), "./views/../views/a.html"} {
		if _, err := askServer(t, s, "explain_classes", fmt.Sprintf(`{"classes": ["flex"], "file": %q}`, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestMCPServerInstructions: what an assistant hears before it asks anything.
func TestMCPServerInstructions(t *testing.T) {
	for _, x := range []struct {
		name, files string
		saysFolders bool
		want        string
	}{
		{"one project", `
-- app.css --
@import "tailwindcss" prefix(tw);
@theme { --color-brand: red; --color-brand-dark: darkred; --spacing-gutter: 18px; --breakpoint-3xl: 1920px; }
@utility content-auto { content-visibility: auto; }
`, false, `
The project has Tailwind CSS 4.3.5 with app.css, and class names start with tw:, as in tw:flex.
colors: brand brand-dark
breakpoints: 3xl
spacing: gutter
classes from its stylesheets and plugins: tw:content-auto
`},
		{"several", `
-- a/app.css --
@import "tailwindcss";
@theme { --color-brand: red; }
-- b/app.css --
@import "tailwindcss";
`, false, `
The folder has 2 projects with Tailwind CSS. Name a file to ask about its project. This is the first one: Tailwind CSS 4.3.5 with a/app.css.
colors: brand
`},
		{"a config that nothing names", `
-- package.json --
{}
-- tailwind.config.js --
module.exports = { content: ['*.html'], theme: { extend: { colors: { brand: 'red' } } } }
-- app.css --
@tailwind utilities;
`, false, `
The project has Tailwind CSS 3.4.19 with app.css and tailwind.config.js.
colors: brand
`},
		{"a mistake", "\n-- app.css --\n@import \"tailwindcss\";\n@theme { color: red; }", false, `
This is wrong now: app.css:2:10: '@theme' blocks must only contain custom properties or '@keyframes'.
`},
		{"none", "\n-- app.css --\np { color: red; }", false, ""},
		{"a mistake that can be somewhere else", "\n-- app.css --\n@import \"tailwindcss\";\n@theme { color: red; }", true, ""},
	} {
		s := newMCPServer(Options{Dir: writeProject(t, x.files).Dir}, CheckOptions{})
		got := s.instructions(x.saysFolders)
		about, ok := strings.CutPrefix(got, mcpInstructions)
		if !ok || strings.ReplaceAll(about, "`", "'") != x.want {
			t.Errorf("%s: got %s", x.name, got)
		}
	}

	// Many names
	var theme strings.Builder
	for i := range 40 {
		for _, value := range []string{"--color-%s: red;\n", "--spacing-%s: 1px;\n", "--radius-%s: 1px;\n"} {
			fmt.Fprintf(&theme, value, strings.Repeat(string(rune('a'+i%26)), 40+i/26))
		}
	}
	s := newMCPServer(Options{Dir: writeProject(t, "\n-- app.css --\n@import \"tailwindcss\";\n@theme {\n"+theme.String()+"}").Dir}, CheckOptions{})
	got := s.instructions(false)
	if !strings.Contains(got, "\ncolors: ") || !strings.HasSuffix(got, "\n…\n") || len(got) > longestInstructions+len("…\n") {
		t.Errorf("many names: got %d characters: %s", len(got), got)
	}

	// Many files: the server does not look at all of them before the first question
	defer func(longest time.Duration) { longestAtStart = longest }(longestAtStart)
	longestAtStart = -1
	s = newMCPServer(Options{Dir: writeProject(t, "\n-- a.html --\n<p>\n-- app.css --\n@import \"tailwindcss\";\n@theme { --color-brand: red; }").Dir}, CheckOptions{})
	if got := s.instructions(false); got != mcpInstructions {
		t.Errorf("many files: got %s", got)
	}
	if answer, err := askServer(t, s, "show_theme", `{"about": "colors"}`); err != nil || !strings.Contains(answer, "brand: red") || strings.Contains(answer, "Note:") {
		t.Errorf("many files, then a question: %s %v", answer, err)
	}
}

// TestMCPServerManyProjects: an answer names some of the others, and says how many more there are.
func TestMCPServerManyProjects(t *testing.T) {
	t.Parallel()
	for n, want := range map[int]string{
		1:  "",
		2:  "For a/app.css. There is also b/app.css: name",
		11: "f/app.css, g/app.css, h/app.css, i/app.css, j/app.css, k/app.css: name",
		12: "i/app.css, j/app.css, k/app.css and 1 more: name",
		13: "i/app.css, j/app.css, k/app.css and 2 more: name",
	} {
		files := ""
		for i := range n {
			files += fmt.Sprintf("\n-- %c/app.css --\n@import \"tailwindcss\";", 'a'+i)
		}
		answer, err := askServer(t, newMCPServer(Options{Dir: writeProject(t, files).Dir}, CheckOptions{}), "explain_classes", `{"classes": ["flex"]}`)
		if err != nil || !strings.Contains(answer, want) || want == "" && strings.HasPrefix(answer, "For ") {
			t.Errorf("%d projects: got %s %v", n, answer, err)
		}
	}
}

// TestMCPServerLongAnswers: an assistant pays for each word of an answer.
func TestMCPServerLongAnswers(t *testing.T) {
	t.Parallel()
	var page strings.Builder
	for i := range 80 {
		fmt.Fprintf(&page, "<p class=\"flex p-4 flex%d\"></p>\n<p class=\"flex p-4 blokc\"></p>\n", i)
	}
	long := ""
	for i := range 200 {
		long += fmt.Sprintf("--variable-%d: 1px; ", i)
	}
	files := "\n-- app.css --\n@import \"tailwindcss\";\n@utility long { " + long + "}\n-- a.html --\n" + page.String()
	for i := range 12 { // each mistake is in all of them
		files += fmt.Sprintf("-- views/%d-%s.html --\n", i, strings.Repeat("a-long-name-", 10))
		for k := range 40 {
			files += fmt.Sprintf("<p class=\"flex p-4 gap-%dx\"></p>\n", k)
		}
	}
	s := newMCPServer(Options{Dir: writeProject(t, files).Dir}, CheckOptions{})
	var classes []string
	for i := range 3000 {
		classes = append(classes, fmt.Sprintf("p-%d", i))
	}
	list, _ := json.Marshal(map[string]any{"classes": classes})
	whole, _ := json.Marshal(map[string]any{"classes": classes, "whole": true})
	for _, x := range []struct {
		tool, arguments string
		longest         int
		wants           []string
	}{
		{"explain_classes", string(list), longestAnswer + 500, []string{"p-1 {", "more class names. Ask about fewer at once"}},
		{"explain_classes", string(whole), 400_000, []string{"p-1 {", "\np-2999 { padding: 749.75rem /* 11996px */; }\n"}},
		{"explain_classes", `{"classes": ["long"]}`, longestRule + 100, []string{"long { --variable-0: 1px; ", " more characters)\n"}},
		{"explain_classes", `{"classes": ["long"], "whole": true}`, len(long) + 100, []string{"long { " + long + "}\n"}},
		{"find_classes", `{"query": "border", "limit": 1000}`, longestList + 6_000, []string{"border {", " more: "}},
		{"check_files", `{"files": ["a.html"]}`, 10_000, []string{"a.html:2:20: unknown class \"blokc\"", "(also at 4:20 6:20", "and 69 more)", "… and 31 more\n"}},
		{"check_files", `{"files": ["views"]}`, longestAnswer + 2_000, []string{"/0-a-long-name-", "gap-0x", " and 1 more)", "… and "}},
		{"check_files", `{}`, longestAnswer + 2_000, []string{"a.html:2:20: unknown class \"blokc\"", "(also at 4:20 6:20", "and 69 more)", "… and "}},
	} {
		answer, err := askServer(t, s, x.tool, x.arguments)
		if err != nil {
			t.Fatal(err)
		}
		if len(answer) > x.longest {
			t.Errorf("%s %.40s: %d characters", x.tool, x.arguments, len(answer))
		}
		for _, want := range x.wants {
			if !strings.Contains(answer, want) {
				t.Errorf("%s %.40s: no %q in %s", x.tool, x.arguments, want, answer[max(0, len(answer)-1500):])
			}
		}
	}
}

// TestMCPServerDocs asks the questions in the documentation about the project there.
func TestMCPServerDocs(t *testing.T) {
	const page = "../docs/assistants.md"
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	if !*updateEditors {
		t.Parallel()
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	code := func(language, part string) string {
		for block := range strings.SplitSeq(text, "\n```"+language+"\n") {
			if block, _, _ = strings.Cut(block, "```\n"); strings.Contains(block, part) {
				return block
			}
		}
		t.Fatalf("%s has no code in %s with %s", page, language, part)
		return ""
	}
	dir := writeProject(t, "\n-- input.css --\n"+code("css", "--spacing-gutter")+"-- views/home.templ --\n"+code("templ", "templ Home()")).Dir
	s := newMCPServer(Options{Dir: dir}, CheckOptions{})

	lines := strings.SplitAfter(text, "\n")
	isCode := func(i int) bool {
		return i < len(lines) && strings.HasPrefix(lines[i], "    ") && !strings.HasPrefix(lines[i], "    > ")
	}
	var now strings.Builder
	questions := 0
	for i := 0; i < len(lines); {
		line := lines[i]
		now.WriteString(line)
		i++
		question, ok := strings.CutPrefix(line, "    > ")
		if !ok {
			continue
		}
		questions++
		start := i
		for isCode(i) || i < len(lines) && lines[i] == "\n" && isCode(i+1) {
			i++
		}
		tool, about, _ := strings.Cut(strings.TrimSpace(question), ": ")
		arguments := map[string]any{}
		switch tool {
		case "explain_classes":
			arguments["classes"] = strings.Fields(about)
		case "check_files":
			arguments["files"] = strings.Fields(about)
		case "find_classes":
			arguments["query"] = about
		}
		asked, _ := json.Marshal(arguments)
		answer, err := askServer(t, s, tool, string(asked))
		if err != nil {
			t.Errorf("%s: %v", line, err)
		}
		var want strings.Builder
		for line := range strings.Lines(strings.TrimSpace(answer) + "\n") {
			if line != "\n" {
				line = "    " + line
			}
			want.WriteString(line)
		}
		now.WriteString(want.String())
		if got := strings.Join(lines[start:i], ""); got != want.String() && !*updateEditors {
			t.Errorf("%s has for %s\n%s\nwant\n%s", page, question, got, &want)
		}
	}
	if questions < 5 {
		t.Errorf("%s has only %d questions", page, questions)
	}
	if *updateEditors && now.String() != text {
		if err := os.WriteFile(page, []byte(now.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
