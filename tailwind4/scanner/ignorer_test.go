package scanner

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// An Ignorer says of each file what git says.
func TestIgnorer(t *testing.T) {
	files := map[string]string{
		".gitignore":                   "node_modules/\n/dist\n*.log\n!keep.log\nbuilt/*\n!built/own.css\n# a comment\n",
		".ignore":                      "src/\n", // of other programs
		"web/.gitignore":               "out\n/only-here.css\n",
		"web/deep/.gitignore":          "!out\n",
		"a.css":                        "",
		"x.log":                        "",
		"keep.log":                     "",
		"dist/a.css":                   "",
		"src/dist/a.css":               "",
		"built/a.css":                  "",
		"built/own.css":                "",
		"node_modules/a/a.css":         "",
		"web/node_modules/a.x":         "",
		"web/out/a.css":                "",
		"web/only-here.css":            "",
		"web/deep/out/a.css":           "",
		"web/deep/only-here.css/a.css": "",
		"excluded/a.css":               "",
	}
	for _, inRepository := range []bool{true, false} {
		dir, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		for name, text := range files {
			full := filepath.Join(dir, "project", filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		project := filepath.Join(dir, "project")
		want := map[string]bool{"x.log": true, "dist/a.css": true, "built/a.css": true, "node_modules/a/a.css": true, "web/node_modules/a.x": true, "web/out/a.css": true, "web/only-here.css": true}
		folder := project
		if inRepository {
			if _, err := exec.LookPath("git"); err != nil {
				t.Skip("needs git")
			}
			git := func(args ...string) string {
				cmd := exec.Command("git", args...)
				cmd.Dir = project
				cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
				out, err := cmd.Output()
				if err != nil {
					t.Fatal(args, err)
				}
				return string(out)
			}
			git("init", "-q")
			if err := os.WriteFile(filepath.Join(project, ".git", "info", "exclude"), []byte("excluded/\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			want["excluded/a.css"] = true
			of := strings.Fields(git("ls-files", "--others", "--ignored", "--exclude-standard"))
			if len(of) != len(want) || slices.ContainsFunc(of, func(name string) bool { return !want[name] }) {
				t.Errorf("git ignores %q", of)
			}
			folder = filepath.Join(project, "web", "deep")
		}
		i, err := NewIgnorer(folder)
		if err != nil {
			t.Fatal(err)
		}
		if i.Root != project || i.InRepository != inRepository {
			t.Errorf("the repository is %s, %v", i.Root, i.InRepository)
		}
		for name := range files {
			if got := i.Ignores(filepath.Join(project, filepath.FromSlash(name)), false); got != want[name] {
				t.Errorf("in a repository: %v, %s: %v", inRepository, name, got)
			}
		}
		if outside := filepath.Join(dir, "x.log"); i.Has(outside) || i.Ignores(outside, false) {
			t.Error("a file next to the project is not in it")
		}
		if !i.Ignores(filepath.Join(project, "dist"), true) || i.Ignores(project, true) {
			t.Error("wrong for folders")
		}
	}
}
