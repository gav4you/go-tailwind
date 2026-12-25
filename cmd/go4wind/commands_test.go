package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCommands gives go4wind the options of Tailwind's own commands, and requires
// what these do with them: the same stylesheet in the same place, or an error.
// The scripts make-command-fixtures in reference and reference/tailwind4 recorded
// it.
func TestCommands(t *testing.T) {
	// Where go4wind does something else on purpose
	differs := map[string]string{
		"3 -i in.css -o -":                   "a dash is standard output, as for version 4",
		"3 -i in.css -o in.css":              "an error, as for version 4: it would be the end of the input file",
		"3 --cwd web -i in.css -o out.css":   "only version 4 has this option of its own",
		"4 in.css -o out.css":                "the input file can come without -i, as for version 3",
		"4 build in.css -o out.css":          "the same",
		"4 build -o out.css in.css --minify": "the same",
	}
	for _, version := range []int{3, 4} {
		text, err := os.ReadFile(fmt.Sprintf("../../testdata/commands/tailwind%d.json", version))
		if err != nil {
			t.Fatal(err)
		}
		var recorded struct {
			Project  map[string]string
			Commands []commandLine
		}
		if err := json.Unmarshal(text, &recorded); err != nil {
			t.Fatal(err)
		}
		for _, c := range recorded.Commands {
			name := fmt.Sprint(version, " ", c.Line)
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				why, ok := differs[name]
				if got, same := c.run(t, version, recorded.Project); same == ok {
					t.Errorf("%s\ngot  %s\nwant %v %q %q", why, got, c.Failed, c.Stdout, c.Files)
				}
			})
		}
	}
}

// commandLine is one that Tailwind's command was run with, and what came out.
type commandLine struct {
	Line, Stdout string
	Failed       bool
	Files        map[string]string
}

// run runs go4wind in a project, and says whether that gives the same.
func (c commandLine) run(t *testing.T, version int, project map[string]string) (got string, same bool) {
	dir := t.TempDir()
	for name, text := range project {
		save(t, filepath.Join(dir, name), text)
	}
	var stdout, stderr strings.Builder
	cmd := command(context.Background(), dir, strings.Fields(c.Line)...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	failed := cmd.Run() != nil
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		text, err := os.ReadFile(path)
		rel, _ := filepath.Rel(dir, path)
		if rel = filepath.ToSlash(rel); project[rel] != string(text) {
			files[rel] = string(text)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	got = fmt.Sprintf("%v %q %q\n%s", failed, &stdout, files, &stderr)
	if version == 3 && strings.Contains(c.Line, "-m") {
		// Tailwind's also leaves out the unit of a zero
		for name, text := range files {
			if strings.ReplaceAll(text, ":0px", ":0") == c.Files[name] {
				files[name] = c.Files[name]
			}
		}
	}
	// Version 4 adds a line end for the terminal
	return got, failed == c.Failed && strings.TrimRight(stdout.String(), "\n") == strings.TrimRight(c.Stdout, "\n") && maps.Equal(files, c.Files)
}

func save(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestPipes: the stylesheet can go into a pipe. It can't come from one, because a
// build reads the input CSS more than once.
func TestPipes(t *testing.T) {
	if _, err := os.Stat("/dev/stdout"); err != nil {
		t.Skip("there is no /dev/stdout here")
	}
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	dir := t.TempDir()
	for version, input := range map[int]string{3: "@tailwind components; .a { b: c }", 4: "@import 'tailwindcss/utilities'; .a { b: c }"} {
		save(t, filepath.Join(dir, "in.css"), input)
		out, err := command(ctx, dir, "-i", "in.css", "-o", "/dev/stdout").Output()
		if err != nil || !strings.Contains(string(out), "b: c") {
			t.Errorf("Tailwind %d, to /dev/stdout: %v, %s", version, err, out)
		}
		cmd := command(ctx, dir, "-i", "/dev/stdin")
		cmd.Stdin = strings.NewReader(input)
		text, err := cmd.CombinedOutput()
		if err == nil || string(text) != "go4wind: the input CSS has to be a file, not standard input or a pipe\n" {
			t.Errorf("Tailwind %d, from /dev/stdin: %v, %s", version, err, text)
		}
	}
}

// TestMessages checks what go4wind says about the options.
func TestMessages(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	save(t, filepath.Join(dir, "in.css"), "@tailwind components; .a { b: c }")
	save(t, filepath.Join(dir, "v4.css"), "@import 'tailwindcss/utilities'; @theme {}")
	save(t, filepath.Join(dir, "a.html"), "flex")
	save(t, filepath.Join(dir, "tailwind.config.js"), "module.exports = { content: ['*.html'] }")
	const built = "go4wind: Tailwind 3, because in.css has @tailwind components\ngo4wind: 1 files, 1 candidates\n"
	for _, test := range []struct {
		line, want string
		status     int
	}{
		{"--clean -i in.css -o out.css", "go4wind: warning: ignoring --clean, because there is no such option\n" + built, 0},
		{"build in.css -o out.css", "go4wind: warning: taking in.css for the input CSS, but it is better with -i before it\n" + built, 0},
		{"-i in.css out.css", "go4wind: warning: ignoring out.css, because a file needs -i or -o before it, and a glob quotes around it\n" + built, 0},
		{"-i in.css a b c d e", "go4wind: warning: ignoring a, b, c and 2 more, because a file needs -i or -o before it, and a glob quotes around it\n" + built, 0},
		{"-i in.css -o out.css --map", "go4wind: warning: there is no source map, because go4wind does not write them yet\n" + built, 0},
		{"-i in.css -o out.css --map out.css.map -silent --clean", "", 0},
		{"-i in.css -o out.css --optimize", "go4wind: Tailwind 3, because in.css has @tailwind components\ngo4wind: warning: the option to optimize without minifying has no effect, because only Tailwind 4 has it\ngo4wind: 1 files, 1 candidates\n", 0},
		{"-i v4.css -o out.css --postcss ./postcss.config.js -c tailwind.config.js -silent", "", 0},
		{"-i in.css -o out.css --postcss", "go4wind: the plugins of a PostCSS config are written in JavaScript, which go4wind does not run. Without -postcss it inlines imports and adds vendor prefixes by itself\n", 2},
		{"-i in.css -o ./in.css -silent", "go4wind: the input CSS and the output are the same file, ./in.css\n", 2},
		{"-i -", "go4wind: the input CSS has to be a file, not standard input\n", 2},
		{"-i in.css -watch", "go4wind: -watch needs -o and cannot be used with -candidates\n", 2},
		{"-i in.css --mimify", "go4wind: there is no option --mimify; did you mean -minify?\nRun go4wind -h for the options.\n", 2},
		{"init", "go4wind: there is no command init\nRun go4wind -h for the options.\n", 2},
		{"-candidates missing.txt", "go4wind: open missing.txt: ", 1},
	} {
		cmd := command(context.Background(), dir, strings.Fields(test.line)...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		cmd.Run()
		if status := cmd.ProcessState.ExitCode(); status != test.status || !strings.HasPrefix(stderr.String(), test.want) || strings.HasSuffix(test.want, "\n") && stderr.String() != test.want {
			t.Errorf("%s: status %d\n%swant %d\n%s", test.line, status, &stderr, test.status, test.want)
		}
	}
	for _, line := range []string{"-h", "help", "build -i in.css --help"} {
		out, err := command(context.Background(), dir, strings.Fields(line)...).Output()
		if err != nil || !strings.HasPrefix(string(out), "Usage: go4wind [build] -i input.css -o output.css [options]\n") {
			t.Errorf("%s: %v, %s", line, err, out)
		}
	}
}
