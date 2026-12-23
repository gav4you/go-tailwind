package main

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestMain lets the test binary stand in for the command.
func TestMain(m *testing.M) {
	if os.Getenv("GOTW_TEST_MAIN") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

func command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOTW_TEST_MAIN=1")
	return cmd
}

// TestWatch runs gotw -watch on a small project, edits it, and stops the
// command as a terminal or a process manager does.
func TestWatch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("cannot send the signal that stops it")
	}
	config, err := os.ReadFile("../../testdata/default-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	save := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	save("tailwind.json", string(config))
	save("input.css", "@tailwind utilities;")
	save("a.templ", "p-1")

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := command(ctx, dir, "-watch", "-c", "tailwind.json", "-content", "./*.templ", "-i", "input.css", "-pipeline", "next", "-o", "app.css")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	log := bufio.NewScanner(stderr)
	took := regexp.MustCompile(`\d+m?s`)
	want := func(line, css string) {
		t.Helper()
		if !log.Scan() {
			t.Fatalf("gotw stopped, want %q: %v", line, cmd.Wait())
		}
		if got := took.ReplaceAllString(log.Text(), "TIME"); got != line {
			t.Errorf("printed %q, want %q", got, line)
		}
		if css == "" {
			return // not written yet
		}
		got, err := os.ReadFile(filepath.Join(dir, "app.css"))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != css {
			t.Errorf("app.css is %q, want %q", got, css)
		}
	}
	want("gotw: 1 files, 1 candidates: wrote app.css in TIME", ".p-1{padding:.25rem}")
	save("a.templ", "p-2")
	want("gotw: a.templ: wrote app.css in TIME", ".p-2{padding:.5rem}")
	save("a.templ", "p-2 text")
	want("gotw: a.templ: app.css is up to date (TIME)", ".p-2{padding:.5rem}")
	save("input.css", ".x{@apply nope}")
	want("gotw: input.css:1:4: The `nope` class does not exist. If `nope` is a custom class, make sure it is defined within a `@layer` directive.", ".p-2{padding:.5rem}")
	save("input.css", "@tailwind utilities;")
	want("gotw: input.css: app.css is up to date (TIME)", ".p-2{padding:.5rem}")
	save("tailwind.json", "{")
	want("gotw: tailwind.json:1:1: unexpected end of JSON input", ".p-2{padding:.5rem}")
	save("tailwind.json", `{ "important": true }`)
	want("gotw: tailwind.json: wrote app.css in TIME", ".p-2{padding:.5rem!important}")

	// A warning is printed when it is new.
	save("input.css", "@import './x.css';@tailwind utilities;")
	want("gotw: warning: input.css:1:1: `@import './x.css'` is not inlined, so the output lacks the styles of that file. Set InlineImports (gotw -inline-imports) to include them.", "")
	want("gotw: input.css: wrote app.css in TIME", "@import \"./x.css\";.p-2{padding:.5rem!important}")
	save("a.templ", "p-1")
	want("gotw: a.templ: wrote app.css in TIME", "@import \"./x.css\";.p-1{padding:.25rem!important}")

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	for log.Scan() {
		t.Errorf("printed %q after the signal", log.Text())
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("stopped with %v", err)
	}
}

func TestWatchFlags(t *testing.T) {
	for _, args := range []string{"-c x.json -watch", "-c x.json -w -o app.css -candidates list.txt"} {
		out, err := command(context.Background(), t.TempDir(), strings.Fields(args)...).CombinedOutput()
		if err == nil || string(out) != "gotw: -watch needs -o and cannot be used with -candidates\n" {
			t.Errorf("gotw %s: err %v, printed %q", args, err, out)
		}
	}
}
