package main

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestMain lets the test binary stand in for the command, and for the programs
// that it could start.
func TestMain(m *testing.M) {
	if name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe"); slices.Contains(standIns, name) {
		os.Exit(standIn(name))
	}
	if os.Getenv("GO4WIND_TEST_MAIN") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

func command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GO4WIND_TEST_MAIN=1")
	return cmd
}

// watched is a small project that go4wind -watch runs on.
type watched struct {
	t   *testing.T
	dir string
	cmd *exec.Cmd
	log *bufio.Scanner
}

func newWatched(t *testing.T) *watched {
	if runtime.GOOS == "windows" {
		t.Skip("cannot send the signal that stops it")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir()) // messages have it like this
	if err != nil {
		t.Fatal(err)
	}
	return &watched{t: t, dir: dir}
}

func (w *watched) save(name, text string) {
	w.t.Helper()
	if err := os.WriteFile(filepath.Join(w.dir, name), []byte(text), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func (w *watched) start(args ...string) {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	w.t.Cleanup(cancel)
	w.cmd = command(ctx, w.dir, append([]string{"-watch", "-o", "app.css"}, args...)...)
	stderr, err := w.cmd.StderrPipe()
	if err != nil {
		w.t.Fatal(err)
	}
	if err := w.cmd.Start(); err != nil {
		w.t.Fatal(err)
	}
	w.log = bufio.NewScanner(stderr)
}

var took = regexp.MustCompile(`(\d+m)?\d[\d.]*m?s`)

// want checks the next line that the command prints, and app.css, unless css is
// "".
func (w *watched) want(line, css string) {
	w.t.Helper()
	if !w.log.Scan() {
		w.t.Fatalf("go4wind stopped, want %q: %v", line, w.cmd.Wait())
	}
	if got := took.ReplaceAllString(w.log.Text(), "TIME"); got != line {
		w.t.Errorf("printed %q, want %q", got, line)
	}
	if css == "" {
		return // not written yet
	}
	got, err := os.ReadFile(filepath.Join(w.dir, "app.css"))
	if err != nil {
		w.t.Fatal(err)
	}
	if string(got) != css {
		w.t.Errorf("app.css is %q, want %q", got, css)
	}
}

// stop stops the command as a terminal or a process manager does.
func (w *watched) stop() {
	w.t.Helper()
	if err := w.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		w.t.Fatal(err)
	}
	for w.log.Scan() {
		w.t.Errorf("printed %q after the signal", w.log.Text())
	}
	if err := w.cmd.Wait(); err != nil {
		w.t.Errorf("stopped with %v", err)
	}
}

// TestWatch runs go4wind -watch on a small project, edits it, and stops the
// command.
func TestWatch(t *testing.T) {
	w := newWatched(t)
	save, want := w.save, w.want
	config, err := os.ReadFile("../../testdata/default-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	save("tailwind.json", string(config))
	save("input.css", "@tailwind utilities;")
	save("a.templ", "p-1")

	w.start("-c", "tailwind.json", "-content", "./*.templ", "-i", "input.css", "-pipeline", "next")
	want("go4wind: Tailwind 3, because nothing in input.css is only for Tailwind 4", "")
	want("go4wind: 1 files, 1 candidates: wrote app.css. Done in TIME", ".p-1{padding:.25rem}")
	save("a.templ", "p-2")
	want("go4wind: a.templ: wrote app.css. Done in TIME", ".p-2{padding:.5rem}")
	save("a.templ", "p-2 text")
	want("go4wind: a.templ: app.css is up to date. Done in TIME", ".p-2{padding:.5rem}")
	save("input.css", ".x{@apply nope}")
	want("go4wind: input.css:1:4: The `nope` class does not exist. If `nope` is a custom class, make sure it is defined within a `@layer` directive.", "")
	want("go4wind: app.css stays as it was. Done in TIME", ".p-2{padding:.5rem}")
	save("input.css", "@tailwind utilities;")
	want("go4wind: input.css: app.css is up to date. Done in TIME", ".p-2{padding:.5rem}")
	save("tailwind.json", "{")
	want("go4wind: tailwind.json:1:1: unexpected end of JSON input", "")
	want("go4wind: app.css stays as it was. Done in TIME", ".p-2{padding:.5rem}")
	save("tailwind.json", `{ "important": true }`)
	want("go4wind: tailwind.json: wrote app.css. Done in TIME", ".p-2{padding:.5rem!important}")

	// A warning is printed when it is new.
	save("input.css", "@import './x.css';@tailwind utilities;")
	want("go4wind: warning: input.css:1:1: `@import './x.css'` is not inlined, so the output lacks the styles of that file. Set InlineImports (go4wind -inline-imports) to include them.", "")
	want("go4wind: input.css: wrote app.css. Done in TIME", "@import \"./x.css\";.p-2{padding:.5rem!important}")
	save("a.templ", "p-1")
	want("go4wind: a.templ: wrote app.css. Done in TIME", "@import \"./x.css\";.p-1{padding:.25rem!important}")
	w.stop()
}

// TestWatchMissingInput starts the command before there is an input CSS. The path of the
// output has a folder that is not there either, which makes no difference in front of "..".
func TestWatchMissingInput(t *testing.T) {
	w := newWatched(t)
	w.save("a.html", "p-1")
	w.start("-i", "input.css", "-o", "./gone/../app.css", "-pipeline", "next")
	w.want("go4wind: Specified input file input.css does not exist.", "")
	w.want("go4wind: app.css is not there yet. Done in TIME", "")
	w.save("input.css", "@tailwind utilities;")
	w.want("go4wind: Tailwind 3, because nothing in input.css is only for Tailwind 4", "")
	w.want("go4wind: input.css: wrote app.css. Done in TIME", ".p-1{padding:.25rem}")
	w.stop()
}

// TestWatchLog: what the command prints can go into a file of the project, as with
// nohup. With Tailwind 4 that is one of the files that it watches.
func TestWatchLog(t *testing.T) {
	w := newWatched(t)
	w.save("input.css", "@import 'tailwindcss';")
	w.save("a.html", "p-1")
	log, err := os.Create(filepath.Join(w.dir, "nohup.out"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	w.cmd = command(ctx, w.dir, "-watch", "-i", "input.css", "-o", "app.css")
	w.cmd.Stdout, w.cmd.Stderr = log, log
	if err := w.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	want := "go4wind: Tailwind 4, because input.css has @import \"tailwindcss\"\n"
	for _, step := range []struct{ file, text, line string }{
		{"", "", "go4wind: 3 files, 1 candidates: wrote app.css. Done in TIME"},
		{"a.html", "p-1 text", "go4wind: a.html: app.css is up to date. Done in TIME"},
		{"a.html", "p-2", "go4wind: a.html: wrote app.css. Done in TIME"},
		{"input.css", "@import 'tailwindcss'; .x { @apply nope }", "go4wind: input.css:1:36: Cannot apply unknown utility class `nope`\ngo4wind: app.css stays as it was. Done in TIME"},
		{"input.css", "@import 'tailwindcss';", "go4wind: input.css: app.css is up to date. Done in TIME"},
	} {
		if step.file != "" {
			w.save(step.file, step.text)
		}
		want += step.line + "\n"
		got := ""
		for range 50 { // it prints the line soon, and then nothing more
			time.Sleep(100 * time.Millisecond)
			text, err := os.ReadFile(log.Name())
			if err != nil {
				t.Fatal(err)
			}
			before := got
			if got = took.ReplaceAllString(string(text), "TIME"); strings.HasPrefix(got, want) && got == before {
				break
			}
		}
		if got != want {
			t.Fatalf("printed\n%s\nwant\n%s", got[:min(len(got), 2000)], want)
		}
	}
	if err := w.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := w.cmd.Wait(); err != nil {
		t.Errorf("stopped with %v", err)
	}
}

func TestWatchFlags(t *testing.T) {
	for _, args := range []string{"-c x.json -watch", "-c x.json -w -o app.css -candidates list.txt", "-postcss-plugin -o go4wind.cjs -w", "-vite-plugin -o go4wind.js -w", "-webpack-loader -o go4wind-loader.cjs -w", "-bun-plugin -o go4wind-tailwind.js -w"} {
		out, err := command(context.Background(), t.TempDir(), strings.Fields(args)...).CombinedOutput()
		if err == nil || string(out) != "go4wind: -watch needs -o and cannot be used with -candidates, -postcss-plugin, -vite-plugin, -webpack-loader or -bun-plugin\n" {
			t.Errorf("go4wind %s: err %v, printed %q", args, err, out)
		}
	}
}
