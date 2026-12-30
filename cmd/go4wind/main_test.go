package main

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	out, err := command(context.Background(), t.TempDir(), "-version").CombinedOutput()
	if !regexp.MustCompile(`^go4wind \S+, a port of Tailwind CSS 3\.\d+\.\d+ and 4\.\d+\.\d+\n$`).Match(out) || err != nil {
		t.Errorf("go4wind -version: err %v, printed %q", err, out)
	}
}

// TestLibraries: the command says which component libraries it scanned, and
// -no-libraries leaves them out.
func TestLibraries(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"app/go.mod":  "module example.com/app\n\ngo 1.24\n\nrequire example.com/ui v1.0.0\n\nreplace example.com/ui => ../ui\n",
		"app/a.templ": "package app\n\nimport \"example.com/ui\"\n\ntempl A() {\n\t<p class=\"p-1\">@ui.B()</p>\n}\n",
		"ui/go.mod":   "module example.com/ui\n\ngo 1.24\n",
		"ui/b.templ":  "package ui\n\ntempl B() {\n\t<p class=\"p-2\"></p>\n}\n",
	} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const version = "go4wind: Tailwind 3, because there are options that are only for Tailwind 3\n"
	candidates := regexp.MustCompile(`\d+ candidates`)
	for _, tt := range []struct {
		flags, line string
		class       bool
	}{
		{"", version + "go4wind: 2 files, N candidates, with components from example.com/ui. Done in TIME\n", true},
		{"-no-libraries", version + "go4wind: 1 files, N candidates. Done in TIME\n", false},
	} {
		args := append(strings.Fields(tt.flags), "-content", "./*.templ", "-o", "app.css")
		out, err := command(context.Background(), filepath.Join(dir, "app"), args...).CombinedOutput()
		if line := took.ReplaceAllString(candidates.ReplaceAllString(string(out), "N candidates"), "TIME"); err != nil || line != tt.line {
			t.Errorf("go4wind %s: err %v, printed %q, want %q", tt.flags, err, line, tt.line)
		}
		css, err := os.ReadFile(filepath.Join(dir, "app", "app.css"))
		if err != nil || strings.Contains(string(css), ".p-2 {") != tt.class {
			t.Errorf("go4wind %s: err %v, the library's class is in the CSS: %v", tt.flags, err, !tt.class)
		}
	}
}
