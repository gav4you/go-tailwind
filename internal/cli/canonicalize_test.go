package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

func init() { command = "go4wind" }

// runs runs the command canonicalize. stdin is "" for none.
func runs(stdin io.Reader, args ...string) (status int, stdout, stderr string) {
	var out, err bytes.Buffer
	status = canonicalize(go4wind.Options{}, args, stdin, stdin == nil, &out, &err)
	return status, out.String(), err.String()
}

// The tests that Tailwind has for its command, in the order of its canonicalize.test.ts.
func TestCanonicalizeAsTailwind(t *testing.T) {
	css := filepath.Join(t.TempDir(), "input.css")
	if err := os.WriteFile(css, []byte("@import 'tailwindcss';\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, stdin string
		args        []string
		status      int
		stdout      string
		stderr      string
	}{
		{name: "arguments", args: []string{"--css", css, "py-3 p-1 px-3"}, stdout: "p-3\n"},
		{name: "without --css", args: []string{"py-3 p-1 px-3"}, stdout: "p-3\n"},
		{name: "a dash at the start", args: []string{"-mt-2 -mb-2", "-inset-1/2"}, stdout: "-my-2\n-inset-1/2\n"},
		{
			name: "lines", stdin: "[display:_flex_] py-3 p-1 px-3\nmt-2 mr-2 mb-2 ml-2 focus:hover:p-3 hover:p-1 py-3\n",
			args: []string{"--css", css}, stdout: "flex p-3\nm-2 py-3 hover:p-1 focus:hover:p-3\n",
		},
		{name: "together", args: []string{"--css", css, "mt-2 mr-2 mb-2 ml-2"}, stdout: "m-2\n"},
		{
			name: "json", args: []string{"--css", css, "--format", "json", "py-3 p-1 px-3"},
			stdout: "[\n  {\n    \"input\": \"py-3 p-1 px-3\",\n    \"output\": \"p-3\",\n    \"changed\": true\n  }\n]\n",
		},
		{
			name: "a space in brackets", args: []string{"--css", css, "--format", "jsonl", "content-['hello world'] p-1"},
			stdout: `{"input":"content-['hello world'] p-1","output":"p-1 content-['hello_world']","changed":true}` + "\n",
		},
		{name: "nothing to do", args: []string{"--css", css}, status: 1, stdout: "Usage: ", stderr: "go4wind: No candidate groups provided\n"},
		{name: "nothing on standard input", stdin: " \n\n", args: []string{"--css", css}, status: 1, stdout: "Usage: ", stderr: "go4wind: No candidate groups provided\n"},
		{name: "stream", stdin: "py-3 p-1 px-3\nmt-2 mr-2 mb-2 ml-2\n", args: []string{"--stream", "--css", css}, stdout: "p-3\nm-2\n"},
		{name: "stream with an empty line", stdin: "py-3 p-1 px-3\r\n\nmt-2 mr-2 mb-2 ml-2", args: []string{"--stream"}, stdout: "p-3\n\nm-2\n"},
		{
			name: "stream of json", stdin: "py-3 p-1 px-3\nflex\n", args: []string{"--stream", "--format=json"},
			stdout: "[\n  {\n    \"input\": \"py-3 p-1 px-3\",\n    \"output\": \"p-3\",\n    \"changed\": true\n  },\n  {\n    \"input\": \"flex\",\n    \"output\": \"flex\",\n    \"changed\": false\n  }\n]",
		},
		{name: "stream of json without a line", stdin: "", args: []string{"--stream", "--format=json"}, stdout: "[]"},
		{
			name: "stream of jsonl", stdin: "py-3 p-1 px-3\nmt-2 mr-2 mb-2 ml-2\n", args: []string{"--stream", "--format=jsonl"},
			stdout: `{"input":"py-3 p-1 px-3","output":"p-3","changed":true}` + "\n" + `{"input":"mt-2 mr-2 mb-2 ml-2","output":"m-2","changed":true}` + "\n",
		},
		{name: "another format", args: []string{"--format", "xml", "flex"}, status: 1, stderr: "go4wind: Invalid value for --format: xml\n"},
		{name: "no such file", args: []string{"--css", "none.css", "flex"}, status: 1, stderr: "none.css"},

		// What Tailwind's doesn't have
		{name: "rem", args: []string{"-rem", "16", "mt-[16px]"}, stdout: "mt-4\n"},
		{name: "no number", args: []string{"-rem", "16px", "mt-[16px]"}, status: 2, stderr: `can't be "16px"`},
		{name: "characters that JSON can have without escapes", args: []string{"--format=jsonl", "a&b<c>\u2028"}, stdout: "{\"input\":\"a&b<c>\u2028\",\"output\":\"a&b<c>\",\"changed\":true}\n"},
		{name: "-write alone", args: []string{"-write", "flex"}, status: 2, stderr: "-write needs -files"},
		{name: "-force alone", args: []string{"-files", "-force"}, status: 2, stderr: "-force needs -write"},
		{name: "files from a stream", args: []string{"-files", "-stream"}, status: 2, stderr: "can't be together"},
		{name: "an unknown option", args: []string{"-colapse"}, status: 2, stderr: "there is no option -colapse"},
		{name: "one that looks like a class", args: []string{"-files", "-dry-run"}, status: 2, stderr: "there is no option -dry-run"},
		{name: "help", args: []string{"-h"}, stdout: "Usage: go4wind canonicalize"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var stdin io.Reader
			if c.stdin != "" || strings.HasPrefix(c.name, "stream") {
				stdin = strings.NewReader(c.stdin)
			}
			status, stdout, stderr := runs(stdin, c.args...)
			if status != c.status {
				t.Errorf("status %d, want %d", status, c.status)
			}
			if stdout != c.stdout && !(strings.HasPrefix(c.stdout, "Usage: ") && strings.HasPrefix(stdout, c.stdout)) {
				t.Errorf("got\n%s\nwant\n%s", stdout, c.stdout)
			}
			if c.stderr == "" && stderr != "" || !strings.Contains(stderr, c.stderr) {
				t.Errorf("standard error is %q, want %q", stderr, c.stderr)
			}
		})
	}
}

// A plugin can write to the console, which must not end up in the result.
func TestCanonicalizeWithPlugin(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"input.css": "@import 'tailwindcss';\n@plugin './plugin.mjs';\n",
		"plugin.mjs": `export default function ({ matchUtilities }) {
  matchUtilities({ 'plugin-color': (value) => ({ color: value }) }, { values: { red: 'red' } })
}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	status, stdout, stderr := runs(nil, "-cwd", dir, "-css", "input.css", "p-4 px-2 py-2 plugin-color-red")
	if status != 0 || stdout != "p-2 plugin-color-red\n" || stderr != "" {
		t.Errorf("status %d, %q, %q", status, stdout, stderr)
	}
}

type broken struct{}

func (broken) Read([]byte) (int, error)  { return 0, errors.New("it is broken") }
func (broken) Write([]byte) (int, error) { return 0, errors.New("it is broken") }

func TestCanonicalizeBrokenPipe(t *testing.T) {
	if status, _, stderr := runs(broken{}); status != 1 || !strings.Contains(stderr, "it is broken") {
		t.Errorf("status %d, %q", status, stderr)
	}
	lines := strings.NewReader(strings.Repeat("flex\n", 100))
	if status := canonicalize(go4wind.Options{}, []string{"-stream"}, lines, false, broken{}, io.Discard); status != 1 {
		t.Errorf("status %d", status)
	}
	if lines.Len() > 0 && lines.Len() == 500 {
		t.Error("nothing was read")
	}
}

func TestCanonicalizeFiles(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "page.html")
	start := `<p class="mt-2 mb-2 flex-shrink-0">a</p>` + "\n" + `<p class="flex border border-1">b</p>` + "\n"
	for name, text := range map[string]string{"app.css": `@import "tailwindcss";`, "page.html": start} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	check := func(status int, stdout, stderr string, args ...string) {
		t.Helper()
		gotStatus, gotOut, gotErr := runs(nil, append([]string{"-files"}, args...)...)
		if gotStatus != status || gotOut != stdout || !strings.Contains(gotErr, stderr) {
			t.Errorf("%v: status %d\n%s\n%s\nwant %d\n%s\n%s", args, gotStatus, gotOut, gotErr, status, stdout, stderr)
		}
	}
	lines := "page.html:1:11: mt-2 mb-2 flex-shrink-0 can be my-2 shrink-0\npage.html:2:11: border-1 is not needed\n"
	check(1, lines, "go4wind: 2 places in 1 file; -write changes them\n")
	check(1, lines, "2 places", "page.html")
	var changes []go4wind.Change
	_, stdout, _ := runs(nil, "-files", "-format", "json")
	if err := json.Unmarshal([]byte(stdout), &changes); err != nil || len(changes) != 2 || changes[1].Column != 11 || changes[1].Old != "border-1" {
		t.Error(changes, err)
	}
	check(1, `{"file":"page.html","line":1,"column":11,"old":"mt-2 mb-2 flex-shrink-0","new":"my-2 shrink-0"}`+"\n"+
		`{"file":"page.html","line":2,"column":11,"old":"border-1","new":""}`+"\n", "2 places", "-format", "jsonl")
	check(2, lines, "\nCommit them first, or use -force.\n", "-write")
	if text, err := os.ReadFile(page); err != nil || string(text) != start {
		t.Error("the page was changed", err)
	}
	check(0, lines, "go4wind: changed 2 places in 1 file\n", "-write", "-force")
	want := `<p class="my-2 shrink-0">a</p>` + "\n" + `<p class="flex border">b</p>` + "\n"
	if text, err := os.ReadFile(page); err != nil || string(text) != want {
		t.Errorf("got %s, %v", text, err)
	}
	check(0, "", "go4wind: no class names that can be shorter in 1 file\n")
	check(0, "[]\n", "no class names", "-format", "json")
	check(2, "", "none.html", "none.html")
}

func TestAsJSON(t *testing.T) {
	if got, want := asJSON(result{Input: "\u2028<"}, "", ""), "{\"input\":\"\u2028<\",\"output\":\"\",\"changed\":false}"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// The first example in the documentation is what the command prints.
func TestCanonicalizeDocs(t *testing.T) {
	b, err := os.ReadFile("../../docs/canonicalize.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(b), `    $ go4wind canonicalize "`)
	classes, rest, _ := strings.Cut(rest, "\"\n    ")
	want, _, _ := strings.Cut(rest, "\n")
	if status, got, stderr := runs(nil, classes); classes == "" || status != 0 || got != want+"\n" {
		t.Errorf("%s: got %s, want %s\n%s", classes, got, want, stderr)
	}
}
