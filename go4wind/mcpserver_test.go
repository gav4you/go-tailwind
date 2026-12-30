package go4wind

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
	got := projects[:1:1]
	for _, project := range projects[1:] {
		name, _, _ := strings.Cut(project, " ==\n")
		t.Run(name, func(t *testing.T) {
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
			got = append(got, b.String())
		})
	}
	if *updateEditors {
		if err := os.WriteFile(file, []byte(strings.Join(got, "\n== ")), 0o666); err != nil {
			t.Fatal(err)
		}
	}
}

// forget lets a server look at all files again, as it does after a while.
func (s *mcpServer) forget() {
	for _, p := range s.projects {
		p.looked = time.Time{}
	}
	for _, c := range s.checked {
		c.loaded = time.Time{}
	}
	for _, u := range s.used {
		u.read = time.Time{}
	}
	s.searched = time.Time{}
}

// TestMCPServerAfterChanges: an assistant changes the files that it asks about.
func TestMCPServerAfterChanges(t *testing.T) {
	const sheet = "@import \"tailwindcss\";\n@theme { --color-brand: #112233; --color-main: #112233; }\n"
	dir := writeProject(t, `
-- app.css --
`+sheet+`
-- a.html --
<p class="bg-main">One</p>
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
	s.forget()
	asks(explain, class, "bg-brand { background-color: #445566; }")
	asks(find, `{"query": "background: #445566"}`, "bg-brand\n\nbg-brand { background-color: #445566; }\n  the same: bg-main")

	addFiles(t, dir, "\n-- b.html --\n<p class=\"bg-main\">\n-- c.html --\n<p class=\"hover:bg-main/50\">")
	s.forget()
	asks(find, `{"query": "background: #445566"}`, "bg-main\n\nbg-main { background-color: #445566; }\n  the same: bg-brand")

	const mistake = "app.css:3:15: Cannot apply unknown utility class `flexx`. Did you mean `flex`?"
	addFiles(t, dir, "\n-- app.css --\n"+sheet+".btn { @apply flexx; }")
	s.forget()
	asks(explain, class, "There is a mistake in the project now, so this is from before it: "+mistake+"\n\nbg-brand { background-color: #445566; }")
	asks("check_files", `{}`, mistake+"\nThe class names can only be checked once that is corrected.")
	asks("check_files", `{"files": ["a.html", "b.html"]}`, mistake+"\nThe class names in a.html, b.html can only be checked once that is corrected.")

	addFiles(t, dir, "\n-- app.css --\n"+sheet+".btn { @apply flex; }\n-- a.html --\n<p class=\"flexx bg-main btn\">")
	s.forget()
	asks(explain, `{"classes": ["bg-brand", "btn"]}`, "bg-brand { background-color: #112233; }\nbtn { display: flex; }\n  It is a class of the project, with rules in app.css")
	asks("check_files", `{"files": ["a.html", "b.html"]}`, `a.html:1:11: unknown class "flexx"; did you mean "flex"?`)

	if err := os.Remove(filepath.Join(dir, "app.css")); err != nil {
		t.Fatal(err)
	}
	addFiles(t, dir, "\n-- new.css --\n@import \"tailwindcss\" prefix(tw);")
	s.forget()
	asks(explain, `{"classes": ["bg-brand", "tw:flex"]}`, "bg-brand: there is no such class, neither in Tailwind CSS nor in the project's stylesheets\ntw:flex { display: flex; }")
	if len(s.checked) != 1 || len(s.used) != 0 {
		t.Errorf("it still has %d and %d projects", len(s.checked), len(s.used))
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

// TestMCPServerLongAnswers: an assistant pays for each word of an answer.
func TestMCPServerLongAnswers(t *testing.T) {
	var page strings.Builder
	for i := range 80 {
		fmt.Fprintf(&page, "<p class=\"flex p-4 flex%d\"></p>\n<p class=\"flex p-4 blokc\"></p>\n", i)
	}
	files := "\n-- app.css --\n@import \"tailwindcss\";\n-- a.html --\n" + page.String()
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
	for _, x := range []struct {
		tool, arguments string
		longest         int
		wants           []string
	}{
		{"explain_classes", string(list), longestAnswer + 500, []string{"p-1 {", "more class names. Ask about fewer at once"}},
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
