package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/gotw"
	"github.com/gav4you/go4wind/tailwind"
)

func TestSplitGlobs(t *testing.T) {
	for in, want := range map[string]string{
		"./**/*.{templ,go}":                   "./**/*.{templ,go}",
		"./**/*.templ,./**/*.go":              "./**/*.templ|./**/*.go",
		"./a/**/*.{ts,tsx}, ../b/*.{html,js}": "./a/**/*.{ts,tsx}|../b/*.{html,js}",
	} {
		if got := strings.Join(SplitGlobs(in), "|"); got != want {
			t.Errorf("SplitGlobs(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMessage(t *testing.T) {
	command = "gotw"
	if got, want := message(errors.New("no file")), "gotw: no file"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	err := fmt.Errorf("config: %w", &tailwind.UnsupportedError{File: "a.js", Line: 1, Col: 2, What: ".map"})
	got := message(err)
	if want := "gotw: config: a.js:1:2: .map can't be read without a JavaScript engine\n"; !strings.HasPrefix(got, want) || !strings.Contains(got, "gotwjs") {
		t.Errorf("got %q, want %q and where to find gotwjs", got, want)
	}
}

// TestRunDiff compares stylesheets that are in the project with what a build makes.
func TestRunDiff(t *testing.T) {
	command = "gotw"
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "views"), 0o755); err != nil {
		t.Fatal(err)
	}
	in := func(name string) string { return filepath.Join(dir, filepath.FromSlash(name)) }
	save := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(in(name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files := func() string {
		var all strings.Builder
		if err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
			text, _ := os.ReadFile(path)
			fmt.Fprintf(&all, "%s: %s\n", path, text)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return all.String()
	}
	run := func(line string) (status int, stdout, stderr string) {
		var out, errs bytes.Buffer
		status = runBuild(gotw.Options{}, append([]string{"-cwd", dir}, strings.Fields(line)...), &out, &errs)
		return status, out.String(), errs.String()
	}

	save("in.css", "@import 'tailwindcss' source('./views');")
	save("none.css", "@import 'tailwindcss'; a { @apply none }")
	save("views/a.html", `<p class="flex p-4"></p>`)
	save("classes.txt", "flex")
	for _, line := range []string{"-i in.css -o out.css", "-i in.css -o map.css -map=map.css.map"} {
		if status, _, stderr := run(line); status != 0 {
			t.Fatal(stderr)
		}
	}
	save("views/b.html", `<p class="p-5 flex"></p>`)
	before := files()
	outOfDate := func(name string) string {
		return "gotw: " + in(name) + " is out of date; without -diff, this command writes it again\n"
	}
	version := "gotw: Tailwind 4, because " + in("in.css") + " has @import \"tailwindcss\"\n"
	for _, tt := range []struct {
		line           string
		status         int
		stdout, stderr string
	}{
		{"-i in.css -o out.css -diff", 1, in("views/b.html") + `:1:11: "p-5" is not in ` + in("out.css") + "\n", version + "gotw: 3 files, 4 candidates\n" + outOfDate("out.css")},
		{"-i in.css -o out.css --diff --silent", 1, in("views/b.html") + `:1:11: "p-5" is not in ` + in("out.css") + "\n", outOfDate("out.css")},
		{"-i in.css -o new.css -diff -silent", 1, in("new.css") + ":1:1: there is no such file\n", outOfDate("new.css")},
		{"-i in.css -o out.css -diff -candidates classes.txt", 1, in("out.css") + `:1:1: "p-4" is not needed any more` + "\n", version + outOfDate("out.css")},
		{"-i none.css -o out.css -diff -silent", 2, "", "gotw: " + in("none.css") + ":1:35: Cannot apply unknown utility class `none`\n"},
		{"-i in.css -o out.css -diff -candidates none.txt -silent", 2, "", "gotw: open " + in("none.txt")},
		{"-i in.css -diff", 2, "", "gotw: -diff needs -o and cannot be used with -watch, -stdio or -postcss-plugin\n"},
		{"-i in.css -o out.css -diff -watch", 2, "", "gotw: -diff needs -o and cannot be used with -watch, -stdio or -postcss-plugin\n"},
		{"-i in.css -o out.css -diff -stdio", 2, "", "gotw: -diff needs -o and cannot be used with -watch, -stdio or -postcss-plugin\n"},
		{"-o gotw.cjs -diff -postcss-plugin", 2, "", "gotw: -diff needs -o and cannot be used with -watch, -stdio or -postcss-plugin\n"},
	} {
		if status, stdout, stderr := run(tt.line); status != tt.status || stdout != tt.stdout || !strings.HasPrefix(stderr, tt.stderr) {
			t.Errorf("%s: status %d, stdout\n%s\nstderr\n%s\nwant %d,\n%s\nand\n%s", tt.line, status, stdout, stderr, tt.status, tt.stdout, tt.stderr)
		}
	}
	if after := files(); after != before {
		t.Errorf("before\n%s\nafter\n%s", before, after)
	}

	if err := os.Remove(in("views/b.html")); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"-i in.css -o out.css -diff", "-i in.css -o map.css -map=map.css.map -diff"} {
		if status, stdout, stderr := run(line); status != 0 || stdout != "" || !strings.HasSuffix(stderr, " is up to date\n") {
			t.Errorf("%s: status %d, stdout\n%s\nstderr\n%s", line, status, stdout, stderr)
		}
	}
	if status, stdout, stderr := run("-i in.css -o out.css -diff -silent"); status != 0 || stdout+stderr != "" {
		t.Errorf("-silent: status %d, %s%s", status, stdout, stderr)
	}
}
