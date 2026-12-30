package go4wind

import (
	"cmp"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/internal/lsp"
)

// editorClient is an editor for tests.
type editorClient struct {
	t        testing.TB
	conn     *lsp.Conn
	dir      string
	settings map[string]json.RawMessage // by section

	mu       sync.Mutex
	next     int
	waiting  map[string]chan *lsp.Message
	problems map[string]chan lsp.PublishDiagnosticsParams // by URI
	logged   []string
	ended    chan error
	versions map[string]int               // of the documents, by name
	last     lsp.PublishDiagnosticsParams // that shows waited for

	shown     map[string]lsp.PublishDiagnosticsParams // that lastProblems has seen, by name
	close     func()                                  // ends the connection
	isClosed  bool
	recolored chan struct{} // gets one each time the server wants to be asked for the colors again
	hold      chan struct{} // the settings are only sent once this is closed, if it is there
}

func init() {
	longestWait = time.Minute // for slow computers
	freeMemory = func() {}    // it takes a quarter of a second next to other tests
}

// connectEditor starts a language server without saying anything to it.
func connectEditor(t testing.TB, o Options, dir string, settings map[string]json.RawMessage, eo ...EditorOptions) *editorClient {
	eo = append(eo, EditorOptions{})
	return connectEditorTo(t, dir, settings, func(in io.Reader, out io.Writer) error { return LanguageServer(o, eo[0], in, out) })
}

func connectEditorTo(t testing.TB, dir string, settings map[string]json.RawMessage, serve func(in io.Reader, out io.Writer) error) *editorClient {
	toServer, fromClient := io.Pipe()
	toClient, fromServer := io.Pipe()
	c := &editorClient{
		t: t, conn: lsp.NewConn(toClient, fromClient), dir: dir, settings: settings, waiting: map[string]chan *lsp.Message{},
		problems: map[string]chan lsp.PublishDiagnosticsParams{}, ended: make(chan error, 1), versions: map[string]int{},
		shown: map[string]lsp.PublishDiagnosticsParams{}, recolored: make(chan struct{}, 100), close: func() { fromClient.Close(); toClient.Close() },
	}
	go func() {
		c.ended <- serve(toServer, fromServer)
		fromServer.Close()
	}()
	go c.read()
	return c
}

// startEditor starts a language server for a folder. It ends with the test.
func startEditor(t testing.TB, o Options, dir string, capabilities string, settings map[string]json.RawMessage, eo ...EditorOptions) *editorClient {
	c := connectEditor(t, o, dir, settings, eo...)
	uri := lsp.URIOf(dir)
	c.request("initialize", fmt.Sprintf(`{"rootUri": %q, "workspaceFolders": [{"uri": %q, "name": "project"}], "capabilities": %s}`, uri, uri, capabilities))
	c.tell("initialized", `{}`)
	t.Cleanup(c.stop)
	return c
}

func (c *editorClient) stop() {
	if c.isClosed {
		return
	}
	c.isClosed = true
	c.request("shutdown", `null`)
	c.tell("exit", `null`)
	if err := <-c.ended; err != nil {
		c.t.Error(err)
	}
	c.close()
}

var (
	globPatternRe = regexp.MustCompile(`"globPattern":"([^"]*)"`)
	simpleGlobRe  = regexp.MustCompile(`^(?:\*\*/?|\*|\?|\{[^\[\]*{}]+\}|[^\[\],*?{}]+)+$`)
)

func (c *editorClient) read() {
	for {
		m, err := c.conn.Read()
		if err != nil {
			return
		}
		switch {
		case m.Method == "":
			c.mu.Lock()
			answer := c.waiting[string(m.ID)]
			delete(c.waiting, string(m.ID))
			c.mu.Unlock()
			answer <- m
		case m.Method == "textDocument/publishDiagnostics":
			var p lsp.PublishDiagnosticsParams
			json.Unmarshal(m.Params, &p)
			c.mu.Lock()
			problems := c.problemsOf(p.URI)
			c.mu.Unlock()
			problems <- p
		case m.Method == "window/logMessage":
			c.mu.Lock()
			c.logged = append(c.logged, string(m.Params))
			c.mu.Unlock()
		case m.ID != nil:
			result := json.RawMessage("null")
			if m.Method == "client/registerCapability" {
				for _, glob := range globPatternRe.FindAllStringSubmatch(string(m.Params), -1) {
					if !simpleGlobRe.MatchString(glob[1]) {
						c.t.Errorf("Emacs doesn't know a pattern such as %s", glob[1])
					}
				}
			}
			if m.Method == "workspace/configuration" {
				var p struct {
					Items []struct {
						Section string `json:"section"`
					} `json:"items"`
				}
				json.Unmarshal(m.Params, &p)
				var sections []json.RawMessage
				c.mu.Lock()
				for _, item := range p.Items {
					sections = append(sections, orNull(c.settings[item.Section]))
				}
				c.mu.Unlock()
				result, _ = json.Marshal(sections)
			}
			answer := &lsp.Message{ID: m.ID, Result: result}
			if m.Method == "workspace/configuration" && c.hold != nil {
				go func() { <-c.hold; c.conn.Write(answer) }()
				continue
			}
			c.conn.Write(answer)
			if m.Method == "workspace/semanticTokens/refresh" {
				c.recolored <- struct{}{}
			}
		}
	}
}

// problemsOf returns where the problems of a document come. The caller has the lock.
func (c *editorClient) problemsOf(uri string) chan lsp.PublishDiagnosticsParams {
	if c.problems[uri] == nil {
		c.problems[uri] = make(chan lsp.PublishDiagnosticsParams, 100)
	}
	return c.problems[uri]
}

// request sends a request and returns the answer.
func (c *editorClient) request(method, params string) json.RawMessage {
	c.t.Helper()
	answer := <-c.send(method, params)
	if answer.Error != nil {
		c.t.Fatalf("%s %s: %v", method, params, answer.Error)
	}
	return answer.Result
}

func (c *editorClient) send(method, params string) chan *lsp.Message {
	c.mu.Lock()
	c.next++
	id, answer := fmt.Sprint(c.next), make(chan *lsp.Message, 1)
	c.waiting[id] = answer
	c.mu.Unlock()
	c.conn.Write(&lsp.Message{ID: json.RawMessage(id), Method: method, Params: json.RawMessage(params)})
	return answer
}

func (c *editorClient) tell(method, params string) {
	c.conn.Write(&lsp.Message{Method: method, Params: json.RawMessage(params)})
}

func (c *editorClient) uri(name string) string { return lsp.URIOf(filepath.Join(c.dir, name)) }

func (c *editorClient) open(name, language, text string) {
	raw, _ := json.Marshal(map[string]any{"textDocument": map[string]any{"uri": c.uri(name), "languageId": language, "version": 1, "text": text}})
	c.tell("textDocument/didOpen", string(raw))
}

// nextProblems waits for the problems of a document.
func (c *editorClient) nextProblems(name string) lsp.PublishDiagnosticsParams {
	c.t.Helper()
	c.mu.Lock()
	problems := c.problemsOf(c.uri(name))
	c.mu.Unlock()
	select {
	case p := <-problems:
		return p
	case <-time.After(2 * time.Minute):
		c.t.Fatalf("no problems of %s", name)
		panic("not reached")
	}
}

// at is the parameters of a request about a place in a document.
func (c *editorClient) at(name string, line, character int) string {
	return fmt.Sprintf(`{"textDocument": {"uri": %q}, "position": {"line": %d, "character": %d}}`, c.uri(name), line, character)
}

func (c *editorClient) about(name string) string {
	return fmt.Sprintf(`{"textDocument": {"uri": %q}}`, c.uri(name))
}

// ---- compared with Tailwind's server ----

var updateEditors = flag.Bool("update", false, "write testdata/editors.txt")

// recordedEditors is what Tailwind's server answers in some small projects, see
// reference/make-editor-fixtures.mjs.
type recordedEditors struct {
	Server   string            `json:"server"`
	Projects []recordedProject `json:"projects"`
}

type recordedProject struct {
	Name     string                     `json:"name"`
	Version  int                        `json:"version"`
	Settings json.RawMessage            `json:"settings"`
	Files    map[string]string          `json:"files"`
	Saved    map[string]string          `json:"saved"`
	Answers  map[string]recordedAnswers `json:"answers"`
	Variants []struct {
		Label  string `json:"label"`
		Detail string `json:"detail"`
	} `json:"variants"`
	Classes [][4]*string `json:"classes"` // each with its color, its detail and its CSS
}

type recordedAnswers struct {
	Problems []struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Range   [4]int `json:"range"`
	} `json:"problems"`
	Repairs [][]struct {
		Edits [][]any `json:"edits"`
	} `json:"repairs"`
	Hovers []struct {
		Range    [4]int          `json:"range"`
		Contents json.RawMessage `json:"contents"`
	} `json:"hovers"`
	Colors      [][8]float64 `json:"colors"`
	Links       [][]any      `json:"links"`
	Lenses      [][]any      `json:"lenses"`
	Suggestions []struct {
		At    [2]int           `json:"at"`
		Range *[4]int          `json:"range"`
		Count int              `json:"count"`
		Items []map[string]any `json:"items"`
	} `json:"suggestions"`
}

// readEditors returns the recording. The variable EDITORS can name another one.
func readEditors(t *testing.T) (recorded recordedEditors) {
	t.Helper()
	file, err := os.Open(cmp.Or(os.Getenv("EDITORS"), "../testdata/editors.json.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	unpacked, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(unpacked).Decode(&recorded); err != nil {
		t.Fatal(err)
	}
	return recorded
}

// write writes the files of the project as they are on the disk, and returns their folder.
func (p recordedProject) write(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range p.Files {
		if saved, ok := p.Saved[name]; ok {
			text = saved
		}
		file := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(file), 0o755)
		if err := os.WriteFile(file, []byte(strings.ReplaceAll(text, editorMark, "")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const editorMark = "¦" // where suggestions are asked for

var editorLanguages = map[string]string{
	".css": "css", ".html": "html", ".tsx": "typescriptreact", ".vue": "vue", ".svelte": "svelte", ".templ": "templ", ".go": "go", ".js": "javascript",
}

const allCapabilities = `{
	"general": {"positionEncodings": ["utf-16"]},
	"workspace": {"configuration": true, "didChangeConfiguration": {"dynamicRegistration": true}, "didChangeWatchedFiles": {"dynamicRegistration": true}},
	"textDocument": {
		"completion": {"completionItem": {"snippetSupport": true, "insertReplaceSupport": false, "documentationFormat": ["markdown", "plaintext"]}},
		"hover": {"contentFormat": ["markdown", "plaintext"]},
		"publishDiagnostics": {"relatedInformation": true},
		"codeAction": {"codeActionLiteralSupport": {}}
	}
}`

func ranged(r lsp.Range) [4]int {
	return [4]int{r.Start.Line, r.Start.Character, r.End.Line, r.End.Character}
}

// TestLanguageServerAsTailwinds compares what the server answers with what Tailwind's does.
// testdata/editors.txt has all problems that it finds, in its own words, and each answer that
// is another one. Those are on purpose.
func TestLanguageServerAsTailwinds(t *testing.T) {
	const file = "../testdata/editors.txt"
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	projects := readEditors(t).Projects
	if !*updateEditors {
		t.Parallel()
	}
	var all strings.Builder
	all.WriteString(aboutEditors)
	for _, project := range projects {
		c := startEditor(t, Options{}, project.write(t), allCapabilities, map[string]json.RawMessage{"tailwindCSS": project.Settings, "editor": json.RawMessage(`{"tabSize": 2}`)})
		// A stylesheet with @reference is a project of its own, but only for itself
		names := slices.SortedFunc(maps.Keys(project.Answers), func(a, b string) int {
			return cmp.Or(cmp.Compare(filepath.Ext(b), filepath.Ext(a)), cmp.Compare(a, b))
		})
		for _, name := range names {
			fmt.Fprintf(&all, "\n==== %s/%s ====\n", project.Name, name)
			all.WriteString(c.compare(name, project.Files[name], project.Answers[name]))
		}
		for _, message := range c.logged {
			t.Errorf("%s: %s", project.Name, message)
		}
	}
	if *updateEditors {
		if err := os.WriteFile(file, []byte(all.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if got := all.String(); got != string(want) {
		t.Errorf("the answers are not as in %s:\n%s", file, changedLines(string(want), got))
	}
}

const aboutEditors = `This file is from go test ./go4wind -run TestLanguageServerAsTailwinds -update.

It has what go4wind's language server answers in the projects of testdata/editors.json.gz where
Tailwind's answers something else. For the problems it has all that go4wind finds, since the
words are always its own. The numbers are lines and columns that count from 1.
`

// compare opens a document, and returns what the server answers in another way than Tailwind's.
func (c *editorClient) compare(name, marked string, want recordedAnswers) string {
	c.t.Helper()
	text := strings.ReplaceAll(marked, editorMark, "")
	c.open(name, editorLanguages[filepath.Ext(name)], text)
	lines := lsp.NewText(text, false)
	part := func(r [4]int) string {
		return text[lines.Offset(lsp.Position{Line: r[0], Character: r[1]}):lines.Offset(lsp.Position{Line: r[2], Character: r[3]})]
	}
	at := func(r [4]int) string { // with the words there
		return fmt.Sprintf("%d:%d-%d %q", r[0]+1, r[1]+1, r[3]+1, part(r))
	}
	neutral := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(s, lsp.URIOf(c.dir), "file:///project"), c.dir, "/project")
	}
	var b strings.Builder

	// ---- problems and repairs ----
	problems := c.allProblems(name, lines)
	for _, p := range problems.Diagnostics {
		fmt.Fprintf(&b, "%d:%d-%d %s: %s\n", p.Range.Start.Line+1, p.Range.Start.Character+1, p.Range.End.Character+1, p.Code, neutral(p.Message))
	}
	for i, w := range want.Problems {
		var found []lsp.Diagnostic
		for _, p := range problems.Diagnostics {
			// Tailwind's has a conflict at each of the classes, and ours only at the one that loses
			if p.Code == w.Code && (ranged(p.Range) == w.Range || w.Code == noEffect && slices.ContainsFunc(p.Related, func(r lsp.Related) bool { return ranged(r.Location.Range) == w.Range })) {
				found = append(found, p)
			}
		}
		if len(found) == 0 {
			fmt.Fprintf(&b, "Only Tailwind's: %d:%d-%d %s: %s\n", w.Range[0]+1, w.Range[1]+1, w.Range[3]+1, w.Code, w.Message)
			continue
		}
		results := map[string]bool{}
		for _, p := range found {
			for _, a := range c.actionsFor(name, p) {
				after := text
				for _, e := range slices.Backward(a.Edit.Changes[c.uri(name)]) {
					after = after[:lines.Offset(e.Range.Start)] + e.NewText + after[lines.Offset(e.Range.End):]
				}
				results[after] = true
			}
		}
		for _, repair := range want.Repairs[i] {
			after := text
			for _, e := range slices.Backward(repair.Edits) {
				r := [4]int{int(e[1].(float64)), int(e[2].(float64)), int(e[3].(float64)), int(e[4].(float64))}
				after = after[:lines.Offset(lsp.Position{Line: r[0], Character: r[1]})] + e[0].(string) + after[lines.Offset(lsp.Position{Line: r[2], Character: r[3]}):]
			}
			if !results[after] {
				line := w.Range[0]
				fmt.Fprintf(&b, "    Tailwind's repairs %s in another way: %s\n", at(w.Range), strings.TrimSpace(strings.Split(after, "\n")[line]))
			}
		}
	}

	// ---- what is under the mouse ----
	for _, h := range want.Hovers {
		var got lsp.Hover
		json.Unmarshal(c.request("textDocument/hover", c.at(name, h.Range[0], h.Range[1])), &got)
		theirs := string(h.Contents)
		var plain string
		var markup lsp.Markup
		var marked struct{ Language, Value string }
		switch {
		case json.Unmarshal(h.Contents, &plain) == nil:
			theirs = plain
		case json.Unmarshal(h.Contents, &markup) == nil && markup.Kind != "":
			theirs = markup.Value
		case json.Unmarshal(h.Contents, &marked) == nil:
			theirs = "```" + marked.Language + "\n" + marked.Value + "\n```"
		}
		theirs = propertyRuleRe.ReplaceAllString(theirs, "") // ours leaves them out, because they say nothing
		if m := expansionRe.FindStringSubmatch(theirs); m != nil {
			theirs = fmt.Sprintf("**Stands for %d**%s", strings.Count(m[1], "\n- "), m[1])
		}
		if ours := neutral(got.Contents.Value); ranged(got.Range) != h.Range || ours != theirs {
			fmt.Fprintf(&b, "Under the mouse at %s:\n%sTailwind's:\n%s", at(h.Range), indented(ours), indented(theirs))
		}
	}

	// ---- colors, links and lenses ----
	var colors []lsp.ColorInformation
	json.Unmarshal(c.request("textDocument/documentColor", c.about(name)), &colors)
	var ours, theirs []string
	for _, m := range colors {
		ours = append(ours, fmt.Sprintf("color of %s: %.4f %.4f %.4f %.4f", at(ranged(m.Range)), m.Color.Red, m.Color.Green, m.Color.Blue, m.Color.Alpha))
	}
	for _, m := range want.Colors {
		theirs = append(theirs, fmt.Sprintf("color of %s: %.4f %.4f %.4f %.4f", at([4]int{int(m[0]), int(m[1]), int(m[2]), int(m[3])}), m[4], m[5], m[6], m[7]))
	}
	placed := func(place []any) string {
		return at([4]int{int(place[0].(float64)), int(place[1].(float64)), int(place[2].(float64)), int(place[3].(float64))})
	}
	var links []lsp.DocumentLink
	json.Unmarshal(c.request("textDocument/documentLink", c.about(name)), &links)
	for _, l := range links {
		ours = append(ours, "link of "+at(ranged(l.Range))+": "+neutral(l.Target))
	}
	for _, l := range want.Links {
		theirs = append(theirs, "link of "+placed(l[1:])+": "+l[0].(string))
	}
	var lenses []lsp.CodeLens
	json.Unmarshal(c.request("textDocument/codeLens", c.about(name)), &lenses)
	for _, l := range lenses {
		ours = append(ours, "above "+at(ranged(l.Range))+": "+l.Command.Title)
	}
	for _, l := range want.Lenses {
		theirs = append(theirs, "above "+placed(l[1:])+": "+strings.Replace(l[0].(string), "Generates", "Stands for", 1))
	}
	for _, one := range ours {
		if !slices.Contains(theirs, one) {
			fmt.Fprintf(&b, "Only ours: %s\n", one)
		}
	}
	for _, one := range theirs {
		if !slices.Contains(ours, one) {
			fmt.Fprintf(&b, "Only Tailwind's: %s\n", one)
		}
	}

	// ---- suggestions ----
	for _, w := range want.Suggestions {
		var got lsp.CompletionList
		json.Unmarshal(c.request("textDocument/completion", c.at(name, w.At[0], w.At[1])), &got)
		line := strings.Split(text, "\n")[w.At[0]]
		where := fmt.Sprintf("Suggestions at %d:%d in %q", w.At[0]+1, w.At[1]+1, strings.TrimSpace(line))
		if len(got.Items) == 0 || w.Count == 0 {
			if len(got.Items) != w.Count {
				fmt.Fprintf(&b, "%s: %d, Tailwind's has %d\n", where, len(got.Items), w.Count)
			}
			continue
		}
		if r := ranged(*got.Items[0].TextEdit.Range); w.Range != nil && r != *w.Range {
			fmt.Fprintf(&b, "%s: they take the place of %s, Tailwind's of %s\n", where, at(r), at(*w.Range))
		}
		if w.Count > 5000 {
			continue // ours are the ones that fit best
		}
		items, isTheirs := map[string]lsp.CompletionItem{}, map[string]bool{}
		for _, item := range got.Items {
			items[item.Label] = item
		}
		var only, more, kinds, other []string
		for _, item := range w.Items {
			label := item["label"].(string)
			isTheirs[label] = true
			g, ok := items[label]
			if !ok {
				only = append(only, label)
				continue
			}
			if kind, _ := item["kind"].(float64); int(kind) != g.Kind {
				kinds = append(kinds, label)
			}
			if detail, _ := item["detail"].(string); strings.Join(strings.Fields(detail), " ") != g.Detail && detail != "" {
				other = append(other, fmt.Sprintf("%s says %q and not %q", label, g.Detail, detail))
			}
			if color, ok := item["documentation"].(string); ok && color != g.Documentation {
				other = append(other, fmt.Sprintf("%s has %v and not %v", label, g.Documentation, color))
			}
			for _, key := range []string{"textEditText", "insertText"} {
				if text, ok := item[key].(string); ok && text != g.TextEdit.NewText {
					other = append(other, fmt.Sprintf("%s writes %q and not %q", label, g.TextEdit.NewText, text))
				}
			}
		}
		for _, item := range got.Items {
			if !isTheirs[item.Label] {
				more = append(more, item.Label)
			}
		}
		for _, d := range []struct {
			what string
			list []string
		}{{"only ours has", more}, {"only Tailwind's has", only}, {"with another picture", kinds}, {"different", other}} {
			if len(d.list) > 0 {
				fmt.Fprintf(&b, "%s: %s %s\n", where, d.what, some(d.list))
			}
		}
	}
	return b.String()
}

var (
	propertyRuleRe = regexp.MustCompile(`(?ms)^@property [^{]*\{.*?^\}\n`)
	expansionRe    = regexp.MustCompile("(?s)\\*\\*Expansion\\*\\*(.*)")
)

// allProblems waits until the server has looked at a document, and returns its problems.
func (c *editorClient) allProblems(name string, text *lsp.Text) (last lsp.PublishDiagnosticsParams) {
	c.t.Helper()
	c.actionsIn(name, text.Range(0, len(text.Content))) // it has to know all for that
	c.mu.Lock()
	problems := c.problemsOf(c.uri(name))
	c.mu.Unlock()
	for len(problems) > 0 {
		last = <-problems
	}
	return last
}

func (c *editorClient) actionsIn(name string, r lsp.Range) (actions []lsp.CodeAction) {
	c.t.Helper()
	raw, _ := json.Marshal(map[string]any{"textDocument": map[string]any{"uri": c.uri(name)}, "context": map[string]any{"diagnostics": []any{}, "only": []string{"quickfix"}}, "range": r})
	if err := json.Unmarshal(c.request("textDocument/codeAction", string(raw)), &actions); err != nil {
		c.t.Fatal(err)
	}
	return actions
}

// actionsFor returns the repairs for one problem.
func (c *editorClient) actionsFor(name string, p lsp.Diagnostic) []lsp.CodeAction {
	c.t.Helper()
	return slices.DeleteFunc(c.actionsIn(name, p.Range), func(a lsp.CodeAction) bool {
		return !slices.ContainsFunc(a.Diagnostics, func(d lsp.Diagnostic) bool { return d.Code == p.Code && d.Range == p.Range })
	})
}

func indented(text string) string {
	return "    " + strings.ReplaceAll(strings.TrimRight(text, "\n"), "\n", "\n    ") + "\n"
}

func some(list []string) string {
	const most = 40
	if len(list) > most {
		return strings.Join(list[:most], "  ") + fmt.Sprintf("  … (%d)", len(list))
	}
	return strings.Join(list, "  ")
}

// changedLines returns the lines that only one of two texts has.
func changedLines(old, now string) string {
	count := map[string]int{}
	for _, line := range strings.Split(old, "\n") {
		count[line]--
	}
	for _, line := range strings.Split(now, "\n") {
		count[line]++
	}
	var b strings.Builder
	for _, one := range []struct {
		sign string
		text string
		n    int
	}{{"-", old, -1}, {"+", now, 1}} {
		for _, line := range strings.Split(one.text, "\n") {
			if count[line]*one.n > 0 {
				count[line] -= one.n
				b.WriteString(one.sign + line + "\n")
			}
		}
	}
	return b.String()
}

// TestEditorClasses compares what an editor shows for classes and variants with what Tailwind's
// server does: their order, colors, properties and CSS.
func TestEditorClasses(t *testing.T) {
	for _, project := range readEditors(t).Projects {
		if len(project.Classes) == 0 {
			continue
		}
		t.Run(project.Name, func(t *testing.T) {
			o := Options{Dir: project.write(t), Version: project.Version}
			o.Input = filepath.Join(o.Dir, "input.css")
			if project.Name == "sheets" { // it is the one of the stylesheet that was open
				o.Input = filepath.Join(o.Dir, "part.css")
			}
			sys, err := NewBuilder(o).loadSystem()
			if err != nil {
				t.Fatal(err)
			}
			bad := 0
			compare := func(what, name, got, want string) {
				t.Helper()
				if got != want {
					if bad++; bad <= 20 {
						t.Errorf("%s of %s:\n%s\nwant\n%s", what, name, got, want)
					}
				}
			}
			str := func(s *string) string {
				if s == nil {
					return ""
				}
				return *s
			}
			place := map[string]int{}
			for i, class := range sys.Classes() {
				if sys.Version == 4 {
					class.Name = sys.Prefix + class.Name
				}
				place[class.Name] = i
			}
			last := -1
			for _, class := range project.Classes {
				name := *class[0]
				if sys.Version == 4 && !strings.HasPrefix(name, sys.Prefix) {
					name = sys.Prefix + name
				}
				i, ok := place[name]
				if !ok || i <= last {
					t.Errorf("%s is at %d, want it after %d", name, i, last)
				}
				last = i
				css, color := sys.CSS(name), ""
				if found, ok := sys.Color(name); ok && found.Keyword == "" {
					color = found.Color.Hex()
				}
				compare("color", name, color, str(class[1]))
				compare("properties", name, sys.Detail(css), str(class[2]))
				compare("CSS", name, "```css\n"+sys.Values.CSS(sys.Rules(css), "  ")+"\n```", cmp.Or(str(class[3]), "```css\n\n```"))
			}

			names := sys.Variants()
			for _, v := range project.Variants {
				if v.Label == sys.Prefix { // with Tailwind 4, where it is no variant for us
					continue
				}
				label := strings.TrimSuffix(v.Label, sys.Separator)
				i := slices.IndexFunc(names, func(name intellisense.Variant) bool { return name.Written == strings.TrimPrefix(label, sys.Prefix) })
				if i < 0 {
					t.Errorf("there is no variant %s, or not after the last one", v.Label)
					continue
				}
				got := strings.Join(sys.Selectors(names[i]), ", ")
				if !strings.Contains(v.Detail, "/*") {
					got = pixelsRe.ReplaceAllString(got, "")
				}
				compare("selectors", v.Label, got, v.Detail)
				names = names[i:]
			}
			t.Logf("%d classes and %d variants", len(project.Classes), len(project.Variants))
		})
	}
}

var pixelsRe = regexp.MustCompile(` /\*.*?\*/`)
