package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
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
		"3 -i in.css -o -":                                       "a dash is standard output, as for version 4",
		"3 -i in.css -o in.css":                                  "an error, as for version 4: it would be the end of the input file",
		"3 --cwd web -i in.css -o out.css":                       "only version 4 has this option of its own",
		"3 --cwd web -i in.css -o css/out.css --map out.css.map": "the same",
		"3 --cwd web -i - -o out.css < web/in.css":               "the same",
		"3 --cwd web -i - -o out.css < imports.css":              "the same",
		"3 -i in.css -o out.css --map -":                         "an error, as for version 4",
		"4 -i in.css -o out.css --map --minify":                  "the source map has the same places, but none twice, and the whole paths of the files",
		"4 -i - -o out.css --map < in.css":                       "the name of the input in the source map has its folder, as for a file",
		"4 -i in.css -oout.css":                                  "an error, as for version 3. Version 4 takes each letter for an option, and writes a file true",
		"4 in.css -o out.css":                                    "the input file can come without -i, as for version 3",
		"4 build in.css -o out.css":                              "the same",
		"4 build -o out.css in.css --minify":                     "the same",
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
				if got, same := c.run(t, recorded.Project); same == ok {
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
func (c commandLine) run(t *testing.T, project map[string]string) (got string, same bool) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range project {
		save(t, filepath.Join(dir, name), text)
	}
	var stdout, stderr strings.Builder
	line, stdin, _ := strings.Cut(c.Line, " < ")
	cmd := command(context.Background(), dir, strings.Fields(line)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(project[stdin]), &stdout, &stderr
	failed := cmd.Run() != nil
	files := map[string]string{}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		text, err := os.ReadFile(path)
		rel, _ := filepath.Rel(dir, path)
		if rel = filepath.ToSlash(rel); project[rel] != string(text) {
			files[rel] = readable(string(text), dir)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	printed := readable(stdout.String(), dir)
	got = fmt.Sprintf("%v %q %q\n%s", failed, printed, files, &stderr)
	// Version 4 adds a line end for the terminal
	return got, failed == c.Failed && strings.TrimRight(printed, "\n") == strings.TrimRight(c.Stdout, "\n") && maps.Equal(files, c.Files)
}

// readable returns what go4wind wrote in the folder dir as the scripts have it:
// source maps are not in Base64, and the files in them are in /ROOT.
func readable(text, dir string) string {
	const start = ";base64,"
	if before, rest, ok := strings.Cut(text, start); ok {
		encoded, after, _ := strings.Cut(rest, " ")
		if sourceMap, err := base64.StdEncoding.DecodeString(encoded); err == nil {
			text = before + start + string(sourceMap) + " " + after
		}
	}
	inJSON, _ := json.Marshal(dir)
	name := regexp.MustCompile(regexp.QuoteMeta(strings.Trim(string(inJSON), `"`)) + `[^"]+`)
	return name.ReplaceAllStringFunc(text, func(name string) string {
		return "/ROOT" + strings.ReplaceAll(name[len(inJSON)-2:], `\\`, "/")
	})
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

// TestMessages checks what go4wind says about the options.
func TestMessages(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	save(t, filepath.Join(dir, "in.css"), "@tailwind components; .a { b: c }")
	save(t, filepath.Join(dir, "v4.css"), "@import 'tailwindcss/utilities'; @theme {}")
	save(t, filepath.Join(dir, "wrong.css"), "@import 'tailwindcss/utilities';\n@utility a { @apply b; }")
	save(t, filepath.Join(dir, "a.html"), "flex")
	save(t, filepath.Join(dir, "tailwind.config.js"), "module.exports = { content: ['*.html'] }")
	const built = "go4wind: Tailwind 3, because in.css has @tailwind components\ngo4wind: 1 files, 1 candidates. Done in TIME\n"
	for _, test := range []struct {
		line, want string
		status     int
	}{
		{"--clean -i in.css -o out.css", "go4wind: warning: ignoring --clean, because there is no such option\n" + built, 0},
		{"build in.css -o out.css", "go4wind: warning: taking in.css for the input CSS, but it is better with -i before it\n" + built, 0},
		{"-i in.css out.css", "go4wind: warning: ignoring out.css, because a file needs -i or -o before it, and a glob quotes around it\n" + built, 0},
		{"-i in.css a b c d e", "go4wind: warning: ignoring a, b, c and 2 more, because a file needs -i or -o before it, and a glob quotes around it\n" + built, 0},
		{"-i in.css -o out.css --map", "go4wind: Tailwind 3, because in.css has @tailwind components\ngo4wind: warning: there is no source map, because only Tailwind 4 has them\ngo4wind: 1 files, 1 candidates. Done in TIME\n", 0},
		{"-i v4.css -o out.css -m --map", "go4wind: Tailwind 4, because v4.css has @theme\ngo4wind: warning: tailwind.config.js is not used, because Tailwind 4 needs @config in the input CSS for that. If your pages look right, delete it\ngo4wind: 6 files, 4 candidates. Done in TIME\n", 0},
		{"-i in.css -o out.css --map out.css.map -silent --clean", "", 0},
		{"-i v4.css --map -", "go4wind: -map needs the name of a file, or nothing for a source map in the stylesheet\n", 2},
		{"-o out.css --map v4.css", "go4wind: -map=v4.css would write the source map in place of the stylesheet. Write -map=v4.css.map, or only -map to have it at the end of the output\n", 2},
		{"-i in.css -o out.css --optimize", "go4wind: Tailwind 3, because in.css has @tailwind components\ngo4wind: warning: the option to optimize without minifying has no effect, because only Tailwind 4 has it\ngo4wind: 1 files, 1 candidates. Done in TIME\n", 0},
		{"-i v4.css -o out.css --postcss ./postcss.config.js -c tailwind.config.js -silent", "", 0},
		{"-i in.css -o out.css --postcss", "go4wind: the plugins of a PostCSS config are written in JavaScript, which go4wind does not run. Without -postcss it inlines imports and adds vendor prefixes by itself\n", 2},
		{"-i in.css -o ./in.css -silent", "go4wind: Specified input file in.css and output file ./in.css are identical.\n", 2},
		{"-i in.css -o ./gone/../in.css -silent", "go4wind: Specified input file in.css and output file in.css are identical.\n", 2},
		{"-i none.css -o out.css", "go4wind: Specified input file none.css does not exist.\n", 1},
		{"-i sub/none.css -diff -o out.css", "go4wind: Specified input file sub/none.css does not exist.\n", 2},
		{"-i - < in.css", "go4wind: Tailwind 3, because stdin.css has @tailwind components\ngo4wind: 1 files, 1 candidates. Done in TIME\n", 0},
		{"-i -", "go4wind: Tailwind 3, because stdin.css has no @import \"tailwindcss\" and nothing else of Tailwind\n" +
			"go4wind: warning: stdin.css is empty, so the stylesheet is too. For Tailwind 4, write @import \"tailwindcss\"; in it\ngo4wind: 1 files, 1 candidates. Done in TIME\n", 0},
		{"-i - -silent < wrong.css", "go4wind: stdin.css:2:21: Cannot apply unknown utility class `b`", 1},
		{"-i in.css -watch", "go4wind: -watch needs -o and cannot be used with -candidates, -postcss-plugin, -vite-plugin, -webpack-loader or -bun-plugin\n", 2},
		{"-i in.css --mimify", "go4wind: there is no option --mimify; did you mean -minify?\nRun go4wind -h for the options.\n", 2},
		{"start", "go4wind: there is no command start\nRun go4wind -h for the options.\n", 2},
		{"init -p", "go4wind: warning: ignoring -postcss, because go4wind needs no PostCSS config\n", 0},
		{"-candidates missing.txt", "go4wind: open missing.txt: ", 1},
	} {
		line, stdin, _ := strings.Cut(test.line, " < ")
		cmd := command(context.Background(), dir, strings.Fields(line)...)
		if stdin != "" {
			file, err := os.Open(filepath.Join(dir, stdin))
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			cmd.Stdin = file
		}
		var stderr strings.Builder
		cmd.Stderr = &stderr
		cmd.Run()
		said := took.ReplaceAllString(filepath.ToSlash(stderr.String()), "TIME")
		if status := cmd.ProcessState.ExitCode(); status != test.status || !strings.HasPrefix(said, test.want) || strings.HasSuffix(test.want, "\n") && said != test.want {
			t.Errorf("%s: status %d\n%swant %d\n%s", test.line, status, said, test.status, test.want)
		}
	}
	for _, line := range []string{"-h", "help", "build -i in.css --help"} {
		out, err := command(context.Background(), dir, strings.Fields(line)...).Output()
		if err != nil || !strings.HasPrefix(string(out), "Usage: go4wind [build] -i input.css -o output.css [options]\n") {
			t.Errorf("%s: %v, %s", line, err, out)
		}
	}
}

// TestPipes takes the input CSS from standard input and writes to a pipe. Neither
// can be read again, and a build must not wait for that.
func TestPipes(t *testing.T) {
	t.Parallel()
	for version, css := range map[int]string{
		3: "@tailwind utilities; .a { @apply grid }",
		4: "@import 'tailwindcss/utilities'; @theme { --color-a: red } .a { @apply grid; color: var(--color-a) }",
	} {
		dir := t.TempDir()
		save(t, filepath.Join(dir, "in.css"), css)
		save(t, filepath.Join(dir, "a.html"), "flex")
		file, err := os.Open(filepath.Join(dir, "in.css"))
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		run := func(line string, stdin io.Reader) (stdout, stderr string, err error) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			var out, news strings.Builder
			cmd := command(ctx, dir, strings.Fields(line)...)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, &news
			err = cmd.Run()
			return out.String(), news.String(), err
		}
		want, _, err := run("-i in.css", nil)
		if err != nil || !strings.Contains(want, "flex") {
			t.Fatalf("version %d: %v\n%s", version, err, want)
		}
		tests := map[string]io.Reader{"-i -": strings.NewReader(css), "-o - -i - -silent": file}
		if _, err := os.Stat("/dev/stdin"); err == nil { // not on Windows
			tests["-o /dev/stdout -i in.css"] = nil
			tests["-i /dev/stdin"] = strings.NewReader(css)
			tests["-i /dev/stdin -o /dev/stdout"] = file
		}
		for line, stdin := range tests {
			file.Seek(0, io.SeekStart)
			if got, news, err := run(line, stdin); err != nil || got != want {
				t.Errorf("version %d: %s: %v\n%s%s\nwant\n%s", version, line, err, news, got, want)
			}
		}
		const same = "go4wind: Specified input file in.css and output file in.css are identical.\n"
		if _, news, err := run("-i - -o in.css", file); err == nil || news != same {
			t.Errorf("version %d: from and to in.css: %v\n%s", version, err, news)
		}
		if _, news, err := run("check -i - a.html", strings.NewReader(css)); err != nil || !strings.Contains(news, "0 problems in 1 file") {
			t.Errorf("version %d: check -i -: %v\n%s", version, err, news)
		}
	}
}
