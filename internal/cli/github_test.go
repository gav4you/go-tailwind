package cli

import (
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

// TestMain: the tests run in GitHub's workflows too, and most compare what the
// commands print elsewhere.
func TestMain(m *testing.M) {
	os.Unsetenv("GITHUB_ACTIONS")
	// Those of canonicalize go through all class names, many of them at the same time. Without
	// a limit, Go lets the garbage of that grow to more than 9 GB
	debug.SetMemoryLimit(1 << 30)
	os.Exit(m.Run())
}

// TestMark: in a workflow, GitHub gets a command for each problem, except in a Go
// file, and standard output stays as it is.
func TestMark(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"input.css":     `@import "tailwindcss";`,
		"wrong.css":     "@import \"tailwindcss\";\n.x { @apply flx }",
		"web/home.html": "<p class=\"flx p-4\"></p>\n<b class=\"bg-rde-500\"></b>",
		"home.go":       "package app\n\nconst page = `<p class=\"flx\">`",
	} {
		name = filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	home, code := filepath.Join(dir, "web", "home.html"), filepath.Join(dir, "home.go")
	problems := code + `:3:25: unknown class "flx"; did you mean "flex"?` + "\n" +
		home + `:1:11: unknown class "flx"; did you mean "flex"?` + "\n" +
		home + `:2:11: unknown class "bg-rde-500"; did you mean "bg-red-500"?` + "\n"
	marks := "::error file=" + inProperty.Replace(home) + `,line=1,col=11::unknown class "flx"; did you mean "flex"?` + "\n" +
		"::error file=" + inProperty.Replace(home) + `,line=2,col=11::unknown class "bg-rde-500"; did you mean "bg-red-500"?` + "\n"
	check := []string{"-cwd", dir, "-i", "input.css", code, home}

	_, stdout, stderr := checkWith(check...)
	if stdout != problems || strings.Contains(stderr, "::") {
		t.Errorf("elsewhere it prints\n%s\nand\n%s\nwant\n%s", stdout, stderr, problems)
	}
	t.Setenv("GITHUB_ACTIONS", "true")
	_, stdout, stderr = checkWith(check...)
	if stdout != problems || !strings.Contains(stderr, marks) || strings.Contains(stderr, "home.go") {
		t.Errorf("in a workflow it prints\n%s\nand\n%s\nwant\n%s\nand\n%s", stdout, stderr, problems, marks)
	}
	if _, _, stderr = checkWith(append(check, "-json")...); strings.Contains(stderr, "::") {
		t.Errorf("with -json it prints\n%s", stderr)
	}
	want := "::error file=" + inProperty.Replace(filepath.Join(dir, "wrong.css")) + ",line=2,col=13::Cannot apply unknown utility class `flx`"
	if _, _, stderr = checkWith("-cwd", dir, "-i", "wrong.css", home); !strings.Contains(stderr, want) {
		t.Errorf("for a mistake in the stylesheet it prints\n%s\nwant\n%s", stderr, want)
	}
}

func TestMarkLines(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	file, err := filepath.Abs("home.html")
	if err != nil {
		t.Fatal(err)
	}
	// Twelve problems: GitHub shows only ten.
	many := make([]go4wind.Problem, 12)
	for i := range many {
		many[i] = go4wind.Problem{File: "home.html", Line: i + 1, Column: 2, Message: "no"}
	}
	var out strings.Builder
	mark(&out, many)
	if lines := strings.Split(out.String(), "\n"); len(lines) != 11 || lines[9] != "::error file="+inProperty.Replace(file)+",line=10,col=2::no" {
		t.Errorf("%d lines:\n%s", len(lines)-1, &out)
	}

	for _, tt := range []struct{ err, want string }{
		{"go4wind: home.html:3:13: 100% wrong,\nin 2:3: lines", "::error file=" + inProperty.Replace(file) + ",line=3,col=13::100%25 wrong,%0Ain 2:3: lines\n"},
		{"home.html:3: no column", ""},
		{"go4wind: no place\nhome.html:3:13: not here", ""},
	} {
		out.Reset()
		if markError(&out, errors.New(tt.err)); out.String() != tt.want {
			t.Errorf("%q prints\n%s\nwant\n%s", tt.err, &out, tt.want)
		}
	}
}
