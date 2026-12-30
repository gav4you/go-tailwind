//go:build go1.25

package go4wind

import (
	"cmp"
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gav4you/go4wind/internal/lsp"
)

// TestQuestions asks about random projects whatever somebody can ask: with the command, in an
// editor at places all over the files, and through an assistant. Other tests say which answers are
// right. Here none may be a crash. The projects are a few of those that other tests compare with
// Tailwind. TAILWIND3_CASES and TAILWIND4_STYLESHEETS name recordings of others, of which it takes
// up to QUESTIONS, or 60.
func TestQuestions(t *testing.T) {
	three, four := os.Getenv("TAILWIND3_CASES"), os.Getenv("TAILWIND4_STYLESHEETS")
	most, _ := strconv.Atoi(cmp.Or(os.Getenv("QUESTIONS"), "60"))
	if three == "" && four == "" {
		three, four, most = "../testdata/random/tailwind3.json.gz", "../testdata/tailwind4/stylesheets.json.gz", 3
	}
	type project struct {
		name    string
		version int
		files   map[string]string
	}
	var projects []project
	if three != "" {
		var data struct{ Cases []randomProject }
		readRecording(t, three, &data)
		for i := 0; i < len(data.Cases); i += len(data.Cases)/most + 1 {
			projects = append(projects, project{data.Cases[i].Name, 3, data.Cases[i].files()})
		}
	}
	if four != "" {
		var data struct {
			Cases []struct {
				CSS    string
				Builds []struct{ Candidates []string }
			}
		}
		readRecording(t, four, &data)
		for i := 0; i < len(data.Cases); i += len(data.Cases)/most + 1 {
			c := data.Cases[i]
			var page, code strings.Builder
			for _, b := range c.Builds {
				for some := range slices.Chunk(b.Candidates, 6) {
					list := strings.Join(some, " ")
					fmt.Fprintf(&page, "<div class=\"%s\">text</div>\n", html.EscapeString(list))
					quoted, _ := json.Marshal(list)
					fmt.Fprintf(&code, "<p className={cn(%s, isOpen && %[1]s)} />\n", quoted)
				}
			}
			projects = append(projects, project{strconv.Itoa(i), 4, map[string]string{"input.css": c.CSS, "index.html": page.String(), "page.tsx": code.String()}})
		}
	}
	t.Parallel()
	for _, p := range projects {
		t.Run(fmt.Sprintf("Tailwind %d, %s", p.version, p.name), func(t *testing.T) {
			t.Parallel()
			askAll(t, p.version, p.files)
		})
	}
}

// askAll asks everything about a project.
func askAll(t *testing.T, version int, files map[string]string) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	names := slices.Sorted(maps.Keys(files))
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(files[name]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	see := func(t *testing.T, question string, answer any) {
		if text := fmt.Sprint(answer); crashRe.MatchString(text) {
			for _, name := range names {
				t.Logf("-- %s --\n%s", name, files[name])
			}
			t.Fatalf("%s: %s", question, text)
		}
	}

	o := Options{Dir: dir, Input: filepath.Join(dir, "input.css"), Version: version}
	_, err = Check(o, CheckOptions{Strict: true})
	see(t, "check", err)
	_, err = Sort(o, SortOptions{Wrap: 40})
	see(t, "sort", err)
	if version == 4 {
		_, err = Canonicalize(o, CanonicalizeOptions{})
		see(t, "canonicalize", err)
	}
	synctest.Test(t, func(t *testing.T) { askEditor(t, dir, names, files, see) })

	s := newMCPServer(Options{Dir: dir}, CheckOptions{Strict: true})
	css := files["input.css"]
	for _, tool := range s.tools() {
		var questions []map[string]any
		switch tool.Name {
		case "explain_classes":
			for _, name := range names {
				questions = append(questions, map[string]any{"classes": strings.SplitAfter(files[name][:min(len(files[name]), 3000)], "\n")})
			}
		case "find_classes":
			for _, rule := range append(strings.SplitAfterN(css, "}", 6), css[:min(len(css), 1500)], "print") {
				questions = append(questions, map[string]any{"query": rule})
			}
		case "show_theme", "check_files":
			questions = append(questions, map[string]any{})
		default:
			t.Fatalf("what to ask %s?", tool.Name)
		}
		for _, q := range questions {
			about, _ := json.Marshal(q)
			answer, err := askServer(t, s, tool.Name, string(about))
			see(t, tool.Name+" "+string(about), answer+fmt.Sprint(err))
		}
	}
}

// askEditor opens all files of a project in an editor, which asks everything about them.
func askEditor(t *testing.T, dir string, names []string, files map[string]string, see func(t *testing.T, question string, answer any)) {
	s := &editorSession{changingProject: &changingProject{t: t, dir: dir}, open: map[string]*openText{}, settings: `{"lint": {}}`}
	s.client, s.server = s.start()
	for _, name := range names {
		s.open[name] = &openText{files[name], 1}
		s.openIn(s.client, name)
	}
	time.Sleep(20 * time.Second)

	ask := func(method, params string) json.RawMessage {
		answer := <-s.client.send(method, params)
		if answer.Error != nil {
			see(t, method+" "+params, answer.Error.Message)
		}
		return answer.Result
	}
	for _, name := range names {
		text := lsp.NewText(files[name], false)
		lists, _ := json.Marshal(strings.SplitAfter(text.Content, "\n"))
		whole, _ := json.Marshal(text.Range(0, len(text.Content)))
		for _, method := range slices.Sorted(maps.Keys(requests)) {
			switch method {
			case "initialize", "shutdown", "completionItem/resolve":
			case "textDocument/hover", "textDocument/completion":
				for at := 0; at <= len(text.Content); at += len(text.Content)/40 + 1 {
					place := text.Position(at)
					var found struct{ Items []json.RawMessage }
					json.Unmarshal(ask(method, s.client.at(name, place.Line, place.Character)), &found)
					if len(found.Items) > 0 {
						ask("completionItem/resolve", string(found.Items[at%len(found.Items)]))
					}
				}
			default: // each takes what it needs of this
				for _, only := range []string{``, `"quickfix"`, `"source"`} {
					ask(method, fmt.Sprintf(`{"textDocument": {"uri": %[1]q}, "uri": %[1]q, "range": %s, "context": {"diagnostics": [], "only": [%s]}, "classLists": %s}`,
						s.client.uri(name), whole, only, lists))
				}
			}
		}
	}
	synctest.Wait()
	s.client.mu.Lock()
	defer s.client.mu.Unlock()
	see(t, "the log", s.client.logged)
}
