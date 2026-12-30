package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

func TestDocs(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, tt := range []struct {
		args       []string
		status     int
		start, has string // what is printed, or the message for an error
		hasNot     string
	}{
		{args: []string{"-h"}, start: "Usage: go4wind docs [-o file] [pages]\n", has: "  go4wind docs config#plugins "},
		{start: "These are the pages", has: "\"go4wind docs skill\".\n\nmoving: Moving to go4wind\n  #in-place-of-tailwinds-command\n", hasNot: "#plugins-from-npm"},
		{args: []string{"config"}, start: "# Config and plugins\n\n", has: "](https://github.com/gav4you/go4wind/blob/main/NOTES.md#", hasNot: "[All pages]"},
		{args: []string{"docs/config.md"}, start: "# Config and plugins\n\n"},
		{args: []string{"config#plugins"}, start: "## Plugins\n\n", has: "\n### Plugins from npm\n", hasNot: "\n## "},
		{args: []string{"config#plugins-from-npm"}, start: "### Plugins from npm\n\n", hasNot: "\n### "},
		{args: []string{"https://github.com/gav4you/go4wind/blob/main/docs/config.md#plugins"}, start: "## Plugins\n\n"},
		{args: []string{"plugins"}, start: "## Plugins\n\n"},
		{args: []string{"#plugins"}, start: "## Plugins\n\n"},
		{args: []string{"check", "sort"}, start: "# Check class names\n\n", has: "\n\n# Sort class names\n\n"},
		{args: []string{"all"}, start: "# go4wind\n\n", has: "\n  #known-limits\n\n# Moving to go4wind\n\n", hasNot: "](../"},
		{args: []string{"nope"}, status: 2, start: `go4wind docs: there is no page "nope". The pages are moving, command, `},
		{args: []string{"config", "nope"}, status: 2, start: `go4wind docs: there is no page "nope"`},
		{args: []string{"config#nope"}, status: 2, start: "go4wind docs: the page config has no part #nope. Its parts are #tailwind-3-or-4, ", has: ", #plugins, #plugins-from-npm, "},
		{args: []string{"set-it-up"}, status: 2, start: "go4wind docs: several pages have that part: editors#set-it-up, assistants#set-it-up\n"},
		{args: []string{"config-and-plugins"}, status: 2, start: `go4wind docs: there is no page "config-and-plugins"`},
		{args: []string{"-nope"}, status: 2, start: "go4wind docs: there is no option -nope\n"},
	} {
		var out, errs bytes.Buffer
		status := runDocs(go4wind.Options{}, tt.args, &out, &errs)
		got, other := &out, &errs
		if tt.status != 0 {
			got, other = other, got
		}
		text := got.String()
		if status != tt.status || other.Len() > 0 || !strings.HasPrefix(text, tt.start) || !strings.Contains(text, tt.has) || tt.hasNot != "" && strings.Contains(text, tt.hasNot) {
			t.Errorf("%q: status %d, output %.500q, errors %q", tt.args, status, out.String(), errs.String())
		}
	}
}

// TestDocsFile writes what would be printed to a file.
func TestDocsFile(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"skill"}, {"all"}, {"sort", "check"}, nil} {
		var printed, out, errs bytes.Buffer
		runDocs(go4wind.Options{}, args, &printed, &errs)
		status := runDocs(go4wind.Options{}, append(args, "-o", "a/b/text.md"), &out, &errs)
		text, err := os.ReadFile("a/b/text.md")
		if err != nil {
			t.Fatal(err)
		}
		if status != 0 || out.Len() > 0 || errs.Len() > 0 || string(text) != printed.String() || len(text) < 1000 {
			t.Errorf("%q: status %d, output %q, errors %q, and the file has %.99q in place of %.99q", args, status, out.String(), errs.String(), text, printed.String())
		}
		if strings.TrimSpace(string(text))+"\n" != string(text) {
			t.Errorf("%q: the text ends with %q and not with the end of one line", args, text[len(text)-20:])
		}
	}
	var out, errs bytes.Buffer
	if status := runDocs(go4wind.Options{}, []string{"-o", "a/b/text.md/c.md", "skill"}, &out, &errs); status != 1 || out.Len() > 0 || !strings.HasPrefix(errs.String(), "go4wind docs: ") {
		t.Errorf("a file in a file: status %d, output %q, errors %q", status, out.String(), errs.String())
	}
}
