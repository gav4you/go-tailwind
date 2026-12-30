package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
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

// TestHeadroom expects the garbage collector to be as usual from its first run on, and as
// someone chose it with GOGC.
func TestHeadroom(t *testing.T) {
	percent := func() uint64 {
		s := []metrics.Sample{{Name: "/gc/gogc:percent"}}
		metrics.Read(s)
		return s[0].Value.Uint64()
	}
	wait := func(is func() bool) {
		t.Helper()
		for start := time.Now(); !is(); time.Sleep(time.Millisecond) {
			if runtime.GC(); time.Since(start) > time.Minute {
				t.Fatalf("GOGC is still %d", percent())
			}
		}
	}
	// A command that another test ran may have left it at 1600, until the next collection.
	wait(func() bool { return percent() != 1600 })
	defer debug.SetGCPercent(debug.SetGCPercent(50))
	head := headroom()
	if got := percent(); got != 50 {
		t.Errorf("GOGC is %d after it was 50", got)
	}
	debug.SetGCPercent(100)
	head = headroom()
	wait(func() bool { return percent() == 100 })
	runtime.KeepAlive(head)

	// Nor does it stay at 1600 if a command starts just when the one before puts it back
	stop := make(chan bool)
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
				runtime.GC()
			}
		}
	}()
	for start := time.Now(); time.Since(start) < 100*time.Millisecond; {
		collectLater()
	}
	close(stop)
	wait(func() bool { return percent() == 100 })
}

func TestMessage(t *testing.T) {
	command = "go4wind"
	if got, want := message(errors.New("no file")), "go4wind: no file"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	err := fmt.Errorf("config: %w", &tailwind.UnsupportedError{File: "a.js", Line: 1, Col: 2, What: ".map"})
	got := message(err)
	if want := "go4wind: config: a.js:1:2: .map can't be read without a JavaScript engine\n"; !strings.HasPrefix(got, want) || !strings.Contains(got, "go4windjs") {
		t.Errorf("got %q, want %q and where to find go4windjs", got, want)
	}

	dir := t.TempDir()
	for file, text := range map[string]string{"tailwind.config.js": "module.exports = { plugins: [require('tailwindcss-more')] }", "4.css": "@plugin 'tailwindcss-more';"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range []go4wind.Options{{Version: 3, Dir: dir}, {Version: 4, Dir: dir, Input: filepath.Join(dir, "4.css")}} {
		_, err := go4wind.Build(o)
		if err == nil {
			t.Fatalf("Tailwind %d builds with a plugin that isn't there", o.Version)
		}
		if got := message(err); !strings.Contains(got, "'tailwindcss-more'") && !strings.Contains(got, `"tailwindcss-more"`) || !strings.HasSuffix(got, "\nHow to get it, with npm or without: https://github.com/gav4you/go4wind/blob/main/docs/config.md#plugins-from-npm") {
			t.Errorf("Tailwind %d: got %q, want how to get the plugin", o.Version, got)
		}
	}
}

// TestOlderStylesheet replaces stylesheets that an older Tailwind made. The first
// time a line says so, and then they are from this one.
func TestOlderStylesheet(t *testing.T) {
	command = "go4wind"
	t.Chdir(t.TempDir())
	const old = "/*! tailwindcss v4.1.18 | MIT License | https://tailwindcss.com */\n.flex{display:flex}\n"
	if err := os.WriteFile("classes.txt", []byte("flex"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, options := range []string{"-o app.css", "-o app.css -tailwind 3 -minify", "-o app.css -silent", ""} {
		if err := os.WriteFile("app.css", []byte(old), 0o644); err != nil {
			t.Fatal(err)
		}
		want := "\ngo4wind: app.css was from Tailwind 4.1.18, and now it is from " + tailwind4.Version + ". So lines that you didn't touch can be different\ngo4wind: Done in "
		if strings.Contains(options, "3") {
			want = strings.Replace(want, tailwind4.Version, tailwind.Version, 1)
		}
		for i := range 2 {
			var out, errs bytes.Buffer
			status := runBuild(go4wind.Options{}, append([]string{"-candidates", "classes.txt"}, strings.Fields(options)...), &out, &errs)
			if stderr, says := errs.String(), i == 0 && !strings.Contains(options, "silent") && options != ""; status != 0 || strings.Contains(stderr, want) != says || strings.Contains(stderr, "4.1.18") != says {
				t.Errorf("%q, build %d: status %d, stderr\n%s\nshould it say %q: %v", options, i+1, status, stderr, want, says)
			}
		}
	}
}

// TestRunDiff compares stylesheets that are in the project with what a build makes.
func TestRunDiff(t *testing.T) {
	command = "go4wind"
	t.Chdir(t.TempDir())
	if err := os.Mkdir("views", 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files := func() string {
		var all strings.Builder
		if err := filepath.WalkDir(".", func(path string, _ fs.DirEntry, err error) error {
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
		status = runBuild(go4wind.Options{}, strings.Fields(line), &out, &errs)
		return status, filepath.ToSlash(out.String()), errs.String()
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
	save("in.css", "@import 'tailwindcss' source('./views'); .card { color: red }")
	save("views/b.html", `<p class="p-5 flex"></p>`)
	before := files()
	const (
		version   = "go4wind: Tailwind 4, because in.css has @import \"tailwindcss\"\n"
		lacking   = "in.css:1:43: \"card\" is not in out.css\nviews/b.html:1:11: \"p-5\" is not in out.css\n"
		outOfDate = "go4wind: out.css is out of date; without -diff, this command writes it again\n"
		misused   = "go4wind: -diff needs -o and cannot be used with -watch, -stdio, -postcss-plugin, -vite-plugin, -webpack-loader or -bun-plugin\n"
	)
	for _, tt := range []struct {
		line           string
		status         int
		stdout, stderr string
	}{
		{"-i in.css -o out.css -diff", 1, lacking, version + "go4wind: 3 files, 4 candidates\n" + outOfDate},
		{"-i in.css -o out.css --diff --silent", 1, lacking, outOfDate},
		{"-i in.css -o new.css -diff -silent", 1, "new.css:1:1: there is no such file\n", strings.Replace(outOfDate, "out.css", "new.css", 1)},
		{"-i in.css -o out.css -diff -candidates classes.txt", 1, "in.css:1:43: \"card\" is not in out.css\nout.css:1:1: \"p-4\" is not needed any more\n", version + outOfDate},
		{"-i none.css -o out.css -diff -silent", 2, "", "go4wind: none.css:1:35: Cannot apply unknown utility class `none`\n"},
		{"-i in.css -o out.css -diff -candidates none.txt -silent", 2, "", "go4wind: open none.txt"},
		{"-i in.css -diff", 2, "", misused},
		{"-i in.css -o out.css -diff -watch", 2, "", misused},
		{"-i in.css -o out.css -diff -stdio", 2, "", misused},
		{"-o go4wind.cjs -diff -postcss-plugin", 2, "", misused},
		{"-o go4wind.js -diff -vite-plugin", 2, "", misused},
		{"-o go4wind-loader.cjs -diff -webpack-loader", 2, "", misused},
		{"-o go4wind-tailwind.js -diff -bun-plugin", 2, "", misused},
	} {
		if status, stdout, stderr := run(tt.line); status != tt.status || stdout != tt.stdout || !strings.HasPrefix(stderr, tt.stderr) {
			t.Errorf("%s: status %d, stdout\n%s\nstderr\n%s\nwant %d,\n%s\nand\n%s", tt.line, status, stdout, stderr, tt.status, tt.stdout, tt.stderr)
		}
	}
	if after := files(); after != before {
		t.Errorf("before\n%s\nafter\n%s", before, after)
	}

	save("in.css", "@import 'tailwindcss' source('./views');")
	if err := os.Remove("views/b.html"); err != nil {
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

	t.Setenv("GITHUB_ACTIONS", "true")
	save("views/b.html", `<p class="p-5 flex"></p>`)
	if _, _, stderr := run("-i in.css -o out.css -diff -silent"); !strings.Contains(stderr, `b.html,line=1,col=11::"p-5" is not in out.css`+"\n") {
		t.Errorf("in a workflow it prints\n%s", stderr)
	}
}

// TestInputMissing: only an input that isn't there gets the words of Tailwind's commands.
func TestInputMissing(t *testing.T) {
	full, err := filepath.Abs("in.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		err   error
		input string
		want  string // "" for err as it is
	}{
		{&fs.PathError{Op: "open", Path: full, Err: fs.ErrNotExist}, "in.css", "Specified input file in.css does not exist."},
		{&fs.PathError{Op: "open", Path: full, Err: fs.ErrPermission}, "in.css", ""},
		{&fs.PathError{Op: "open", Path: full + ".js", Err: fs.ErrNotExist}, "in.css", ""},
		{&fs.PathError{Op: "open", Path: full, Err: fs.ErrNotExist}, "", ""},
		{fs.ErrNotExist, "in.css", ""},
	} {
		if tt.want == "" {
			tt.want = tt.err.Error()
		}
		if got := inputMissing(tt.err, tt.input).Error(); got != tt.want {
			t.Errorf("%v for %q: got %s, want %s", tt.err, tt.input, got, tt.want)
		}
	}
}

// TestStarted has a command crash outside of what package go4wind looks after.
func TestStarted(t *testing.T) {
	defer func(was string) { command = was }(command)
	command = "go4wind"
	var out strings.Builder
	if status := started(func() int { return []int{1}[len(os.Args)] }, &out); status != 2 {
		t.Errorf("status %d", status)
	}
	if !regexp.MustCompile(`^go4wind: runtime error: index out of range \[\d+\] with length 1\nThis is a mistake in go4wind, .*: internal/cli/cli_test\.go:\d+, internal/cli/cli\.go:\d+\n$`).MatchString(out.String()) {
		t.Error(out.String())
	}
	if status := started(func() int { return 1 }, &out); status != 1 {
		t.Errorf("status %d", status)
	}
}
