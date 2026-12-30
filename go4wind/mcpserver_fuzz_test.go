//go:build go1.25

package go4wind

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gav4you/go4wind/internal/intellisense"
)

// FuzzAssistant: whatever happens to the files of a project, the server for assistants gives
// the same answers as one that is started then, also right after a change. The choices say what
// happens and what it is asked. reference/fuzz/hunt.mjs looks for some that make a difference,
// and so does this with
//
//	ASSISTANT_SEED=any ASSISTANT_COUNT=1000 go test ./go4wind -run FuzzAssistant
//
// The time stands still while the server works, see FuzzEditor.
func FuzzAssistant(f *testing.F) {
	sessions := 3
	seed := [32]byte{0, 2}
	if s := os.Getenv("ASSISTANT_SEED"); s != "" {
		copy(seed[2:31], s)
		sessions, _ = strconv.Atoi(os.Getenv("ASSISTANT_COUNT"))
	}
	for i := range sessions {
		choices := make([]byte, 200)
		seed[0], seed[31] = byte(i), byte(i>>8)
		rand.NewChaCha8(seed).Read(choices)
		f.Add(choices)
	}
	f.Fuzz(func(t *testing.T, choices []byte) {
		t.Parallel()
		dir, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		synctest.Test(t, func(t *testing.T) {
			newAssistantSession(t, dir, choices[:min(len(choices), 1000)]).run()
		})
	})
}

// assistantSession is an assistant that works on a project.
type assistantSession struct {
	*changingProject
	server *mcpServer
}

func newAssistantSession(t *testing.T, dir string, choices []byte) *assistantSession {
	s := &assistantSession{changingProject: newChangingProject(t, dir, choices)}
	s.server = newMCPServer(Options{Dir: dir}, CheckOptions{})
	s.did("Tailwind %d, after these steps:", s.version)
	return s
}

func (s *assistantSession) run() {
	for len(s.choices) > 0 {
		for range 1 + s.next(3) {
			s.change()
		}
		for range 1 + s.next(3) {
			s.question()
		}
		if s.next(3) == 0 {
			time.Sleep(time.Duration(s.next(256)) * 100 * time.Millisecond)
		}
	}
}

// change writes or removes a file.
func (s *assistantSession) change() {
	if s.next(2) == 0 {
		name := s.pick(editorPages...)
		text := s.page(name)
		s.did("%s is %q now", name, text)
		s.save(name, text)
		return
	}
	file := s.files[s.next(len(s.files))]
	text := s.pick(file.texts...)
	s.did("%s is %q now", file.name, text)
	s.save(file.name, text)
}

// question asks something, and compares the answer with that of a new server.
func (s *assistantSession) question() {
	about := map[string]any{}
	name := s.pick(append(slices.Clone(editorPages), "views", "web", ".", "app.css", "parts/button.css")...)
	if _, err := os.Stat(s.path(name)); err != nil {
		name = "."
	}
	tool := s.pick("explain_classes", "explain_classes", "explain_classes", "show_theme", "show_theme", "check_files", "check_files", "find_classes")
	switch tool {
	case "explain_classes":
		about["classes"] = s.classes()
	case "find_classes": // for which a new server needs a second
		about["query"] = s.pick("color: #112233", "color: #445566; padding: 16px", "top: 0", ".a:hover { display: flex }", "brand", "card", "own", "left", "background: red; margin: 9px")
	case "show_theme":
		if s.next(2) == 0 {
			about["about"] = s.pick(intellisense.Parts...)
		}
	case "check_files":
		if s.next(3) > 0 {
			about["files"] = []string{name}
		}
	}
	if tool != "check_files" && name != "." && s.next(3) > 0 {
		about["file"] = name
	}
	raw, _ := json.Marshal(about)
	s.did("asks %s %s", tool, raw)
	ask := func(server *mcpServer) string {
		answer, err := askServer(s.t, server, tool, string(raw))
		if err != nil {
			answer = "error: " + err.Error()
		}
		return answer
	}
	fresh := newMCPServer(Options{Dir: s.dir}, CheckOptions{})
	got, want := ask(s.server), ask(fresh)
	if got == want || fresh.isBroken() && (tool != "check_files" || len(fresh.projects) > 1) {
		return // with a mistake in a project it goes by what it knows from before
	}
	s.t.Fatalf("%s\n%s\nwant\n%s", s.story(), strings.ReplaceAll(got, s.dir, ""), strings.ReplaceAll(want, s.dir, ""))
}

// isBroken reports whether a server knows a project with a mistake that stops all of it.
func (s *mcpServer) isBroken() bool {
	return slices.ContainsFunc(s.allProjects(), func(p *editorProject) bool {
		c := s.checked[p]
		return p.isBefore || c != nil && c.isBefore
	})
}
