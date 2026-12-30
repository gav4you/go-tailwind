package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

func TestMCPOptions(t *testing.T) {
	for _, c := range []struct {
		args           []string
		stdin          string
		isTerminal     bool
		status         int
		stdout, stderr string
	}{
		{args: []string{"-h"}, isTerminal: true, stdout: "Usage: go4wind mcp [options]\n"},
		{args: []string{"-nope"}, status: 2, stderr: "-nope"},
		{args: []string{"a.css"}, status: 2, stderr: "go4wind mcp: it takes no arguments besides options, but there is a.css"},
		{isTerminal: true, status: 2, stderr: "go4wind mcp: it is for an AI assistant to start, not for a terminal"},
		{stdin: ""}, // the assistant has gone
		{stdin: "What?\n", stdout: `"code":-32700`},
	} {
		var out, err bytes.Buffer
		status := serveAssistant(go4wind.Options{Dir: t.TempDir()}, c.args, strings.NewReader(c.stdin), c.isTerminal, &out, &err)
		if status != c.status || !strings.Contains(out.String(), c.stdout) || !strings.Contains(err.String(), c.stderr) || c.stderr == "" && err.Len() > 0 {
			t.Errorf("%q: status %d, output %q, errors %q", c.args, status, out.String(), err.String())
		}
	}
}

// TestMCP starts the server for one of two stylesheets, or for a folder, as an assistant does.
func TestMCP(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"a.css":    `@import "tailwindcss"; @theme { --color-own: #112233 }`,
		"b.css":    `@import "tailwindcss" prefix(tw);`,
		"more.css": `.from-more { color: red }`,
		"a.html":   `<p class="p-4 flx js-a from-more mine text-own">`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// ask starts the server with some options, and returns its answers to questions.
	ask := func(args []string, questions ...string) (answers []string) {
		t.Helper()
		var in strings.Builder
		in.WriteString(`{"jsonrpc": "2.0", "id": 0, "method": "initialize", "params": {"protocolVersion": "2025-11-25", "capabilities": {}, "clientInfo": {"name": "test", "version": "1"}}}` + "\n")
		in.WriteString(`{"jsonrpc": "2.0", "method": "notifications/initialized"}` + "\n")
		for i, question := range questions {
			tool, arguments, _ := strings.Cut(question, " ")
			fmt.Fprintf(&in, `{"jsonrpc": "2.0", "id": %d, "method": "tools/call", "params": {"name": %q, "arguments": %s}}`+"\n", i+1, tool, arguments)
		}
		var out, err bytes.Buffer
		if status := serveAssistant(go4wind.Options{}, args, strings.NewReader(in.String()), false, &out, &err); status != 0 || err.Len() > 0 {
			t.Fatalf("status %d, errors %q", status, err.String())
		}
		for line := range strings.Lines(out.String()) {
			var m struct {
				Result struct {
					Instructions string
					Content      []struct{ Text string }
				}
			}
			if err := json.Unmarshal([]byte(line), &m); err != nil {
				t.Fatalf("%v in %s", err, line)
			}
			text := m.Result.Instructions
			for _, c := range m.Result.Content {
				text += c.Text
			}
			answers = append(answers, text)
		}
		if len(answers) != len(questions)+1 {
			t.Fatalf("got %q", answers)
		}
		return answers
	}

	args := []string{"-cwd", dir, "-i", "a.css", "-css", "more.css", "-ignore", "flx,js-*", "-forbid", "p-4", "-strict"}
	answers := ask(args, `check_files {"files": ["a.html"]}`, `explain_classes {"classes": ["text-own", "from-more"]}`)
	for i, want := range [][]string{
		{"The project has Tailwind CSS 4", " with a.css.\n", "own", `"go4wind docs"`},
		{"a.html:1:11: \"p-4\" is forbidden", "\na.html:1:34: unknown class \"mine\"\n"},
		{"text-own { color: #112233; }\n", "from-more { color: red; }\n  It is a class of the project, with rules in more.css\n"},
	} {
		for _, want := range want {
			if !strings.Contains(answers[i], want) {
				t.Errorf("no %q in %s", want, answers[i])
			}
		}
	}
	if strings.Contains(answers[1], "flx") || strings.Contains(answers[1], "js-a") || strings.Contains(answers[1], "from-more") {
		t.Errorf("got %s", answers[1])
	}

	answers = ask([]string{"-cwd", dir}, `show_theme {}`)
	if want := "There is also b.css"; !strings.Contains(answers[1], want) {
		t.Errorf("no %q in %s", want, answers[1])
	}
	t.Chdir(dir)
	answers = ask(nil, `show_theme {}`)
	if want := "There is also b.css"; !strings.Contains(answers[1], want) {
		t.Errorf("no %q in %s", want, answers[1])
	}
}
