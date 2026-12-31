package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/lsp"
)

func TestLSPOptions(t *testing.T) {
	for _, c := range []struct {
		args           []string
		stdin          string
		isTerminal     bool
		status         int
		stdout, stderr string
	}{
		{args: []string{"-h"}, isTerminal: true, stdout: "Usage: go4wind lsp [options]\n"},
		{args: []string{"-nope"}, status: 2, stderr: "-nope"},
		{args: []string{"a.css"}, status: 2, stderr: "go4wind lsp: it takes no arguments besides options, but there is a.css"},
		{args: []string{"-wrap=-1"}, status: 2, stderr: "go4wind lsp: the option -wrap can't be -1: it is how many characters a line can have"},
		{args: []string{"-fold=-1"}, status: 2, stderr: "go4wind lsp: the option -fold can't be -1: it is how many characters a list needs to be hidden"},
		{args: []string{"-stdio"}, isTerminal: true, status: 2, stderr: "go4wind lsp: it is for an editor to start, not for a terminal"},
		{stdin: ""}, // the editor has gone
		{stdin: "What?\r\n\r\n", status: 1, stderr: "a message without its Content-Length"},
	} {
		var out, err bytes.Buffer
		status := serveEditor(go4wind.Options{}, c.args, strings.NewReader(c.stdin), c.isTerminal, &out, &err)
		if status != c.status || !strings.Contains(out.String(), c.stdout) || !strings.Contains(err.String(), c.stderr) || c.stderr == "" && err.Len() > 0 {
			t.Errorf("%q: status %d, output %q, errors %q", c.args, status, out.String(), err.String())
		}
	}
}

// TestLSP starts the server for one of two stylesheets, as an editor does.
func TestLSP(t *testing.T) {
	debug.SetGCPercent(100)
	defer debug.SetGCPercent(100) // what it was can be the 1600 of a command, see headroom
	dir := t.TempDir()
	for name, text := range map[string]string{
		"a.css":    `@import "tailwindcss"; @theme { --color-own: #112233 }`,
		"b.css":    `@import "tailwindcss";`,
		"more.css": `.from-more { color: red }`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"-cwd", dir, "-i", "a.css", "-css", "more.css", "-ignore", "flx,js-*", "-forbid", "p-4", "-strict", "-wrap", "20", "-fold", "30", "-colors"}

	in, toServer := io.Pipe()
	fromServer, out := io.Pipe()
	ended := make(chan int, 1)
	var stderr bytes.Buffer
	go func() {
		status := serveEditor(go4wind.Options{}, args, in, false, out, &stderr)
		out.Close()
		ended <- status
	}()
	c := lsp.NewConn(fromServer, toServer)
	send := func(id, method, params string) {
		m := &lsp.Message{Method: method, Params: json.RawMessage(params)}
		if id != "" {
			m.ID = json.RawMessage(id)
		}
		if err := c.Write(m); err != nil {
			t.Fatal(err)
		}
	}
	// until returns the next message that fits.
	until := func(fits func(m *lsp.Message) bool) *lsp.Message {
		for {
			m, err := c.Read()
			if err != nil {
				t.Fatalf("%v; the server says %s", err, stderr.String())
			}
			if fits(m) {
				return m
			}
		}
	}
	page := lsp.URIOf(filepath.Join(dir, "a.html"))
	send("1", "initialize", fmt.Sprintf(`{"rootUri": %q, "capabilities": {}}`, lsp.URIOf(dir)))
	until(func(m *lsp.Message) bool { return string(m.ID) == "1" })
	send("", "initialized", `{}`)
	send("", "textDocument/didOpen", fmt.Sprintf(`{"textDocument": {"uri": %q, "languageId": "html", "version": 1, "text": %q}}`, page,
		`<p class="p-4 flx js-a from-more mine text-own">`))
	m := until(func(m *lsp.Message) bool {
		return m.Method == "textDocument/publishDiagnostics" && strings.Contains(string(m.Params), "mine")
	})
	var p lsp.PublishDiagnosticsParams
	if err := json.Unmarshal(m.Params, &p); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range p.Diagnostics {
		got = append(got, fmt.Sprintf("%d %s", d.Range.Start.Character, d.Code))
	}
	if got, want := strings.Join(got, ", "), "10 forbiddenClass, 33 unknownClass"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	send("2", "textDocument/codeAction", fmt.Sprintf(`{"textDocument": {"uri": %q}, "range": {"start": {"line": 0, "character": 0}, "end": {"line": 0, "character": 0}}, "context": {"diagnostics": [], "only": ["source.sortClasses"]}}`, page))
	m = until(func(m *lsp.Message) bool { return string(m.ID) == "2" })
	if want := `"newText":"\n  flx js-a from-more\n  mine p-4 text-own\n"`; !strings.Contains(string(m.Result), want) {
		t.Errorf("got %s, want %s in it", m.Result, want)
	}
	for i, x := range []struct{ method, want string }{
		{"textDocument/foldingRange", `[{"startLine":0,"startCharacter":10,"endLine":0,"endCharacter":46,"kind":"region"}]`},
		{"textDocument/semanticTokens/full", `"data":[`},
	} {
		id := fmt.Sprint(3 + i)
		send(id, x.method, fmt.Sprintf(`{"textDocument": {"uri": %q}}`, page))
		m = until(func(m *lsp.Message) bool { return string(m.ID) == id })
		if !strings.Contains(string(m.Result), x.want) {
			t.Errorf("%s: got %s, want %s", x.method, m.Result, x.want)
		}
	}
	send("5", "shutdown", `null`)
	until(func(m *lsp.Message) bool { return string(m.ID) == "5" })
	send("", "exit", `null`)
	for { // what it still says
		if _, err := c.Read(); err != nil {
			break
		}
	}
	if status := <-ended; status != 0 || stderr.Len() > 0 {
		t.Errorf("status %d, errors %q", status, stderr.String())
	}
}
