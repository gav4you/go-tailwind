package edit

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// git runs git in a folder, or skips the test without it.
func git(t *testing.T, folder string, args ...string) {
	t.Helper()
	program, err := exec.LookPath("git")
	if err != nil {
		t.Skip("needs git")
	}
	cmd := exec.Command(program, append([]string{"-c", "user.name=a", "-c", "user.email=a@example.com", "-c", "init.defaultBranch=main"}, args...)...)
	cmd.Dir = folder
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// Files that git has are safe to change, and all others are not.
func TestLost(t *testing.T) {
	for _, o := range []struct {
		name string
		init []string
		more [][]string // after everything is committed
	}{
		{name: "version 2", init: []string{"init"}, more: [][]string{{"update-index", "--index-version", "2"}}},
		{name: "version 3", init: []string{"init"}, more: [][]string{{"update-index", "--index-version", "3"}, {"update-index", "--skip-worktree", "a/b/kept.html"}}},
		{name: "version 4", init: []string{"init"}, more: [][]string{{"update-index", "--index-version", "4"}}},
		{name: "SHA-256", init: []string{"init", "--object-format=sha256"}},
	} {
		t.Run(o.name, func(t *testing.T) {
			dir := t.TempDir()
			git(t, dir, o.init...)
			file := func(name string) string { return filepath.Join(dir, filepath.FromSlash(name)) }
			long := strings.Repeat("a long name ", 11) + "too/1.html" // in version 4 it takes two bytes to say how long
			for _, name := range []string{"a/b/kept.html", "a/b/lines.html", "a/changed.html", "a/added.html", long, "ä b.html", "z.html"} {
				write(t, file(name), "text of "+name+"\nline\n")
			}
			write(t, file(".gitignore"), "ignored.html\n")
			git(t, dir, "add", ".")
			git(t, dir, "commit", "-q", "-m", "all")
			write(t, file("a/added.html"), "later\n")
			git(t, dir, "add", "a/added.html")
			for _, args := range o.more {
				git(t, dir, args...)
			}
			write(t, file("a/changed.html"), "changed\n")
			write(t, file("a/new.html"), "new\n")
			write(t, file("ignored.html"), "ignored\n")
			write(t, file("a/b/lines.html"), "text of a/b/lines.html\r\nline\r\n") // as with core.autocrlf

			want := map[string]string{
				"a/b/kept.html":  "",
				"a/b/lines.html": "",
				"a/added.html":   "",
				long:             "",
				"ä b.html":       "",
				"z.html":         "",
				"a/changed.html": "it has changes that are not in git",
				"a/new.html":     "it is not in git",
				"ignored.html":   "it is not in git",
			}
			elsewhere := filepath.Join(t.TempDir(), "a.html")
			write(t, elsewhere, "a")
			files := []File{{Path: file("created.html"), Created: true}, {Path: file("missing.html")}, {Path: elsewhere, Old: "a"}}
			if err := os.Symlink("a", file("link")); err == nil { // not on every Windows
				want["link/b/kept.html"], want["link/new.html"] = want["a/b/kept.html"], want["a/new.html"]
			}
			for name := range want {
				files = append(files, File{Path: file(name), Old: read(t, file(name))})
			}
			lost := Lost(files)
			for name, why := range want {
				if got := lost[file(name)]; got != why {
					t.Errorf("%s: %q, want %q", name, got, why)
				}
			}
			if lost[file("created.html")] != "" || lost[file("missing.html")] == "" || lost[elsewhere] == "" {
				t.Error(lost)
			}
		})
	}
}

// A worktree and a submodule have a file that names the folder of git.
func TestLostInWorktree(t *testing.T) {
	dir := t.TempDir()
	main, other := filepath.Join(dir, "main"), filepath.Join(dir, "other")
	write(t, filepath.Join(main, "a.html"), "a\n")
	git(t, main, "init")
	git(t, main, "add", ".")
	git(t, main, "commit", "-q", "-m", "all")
	git(t, main, "worktree", "add", "-q", other)
	file := filepath.Join(other, "a.html")
	if lost := Lost([]File{{Path: file, Old: "a\n"}}); len(lost) != 0 {
		t.Error(lost)
	}
	write(t, filepath.Join(other, ".git"), "gitdir: ../main/.git/worktrees/other\n")
	if lost := Lost([]File{{Path: file, Old: "a\n"}}); len(lost) != 0 {
		t.Error(lost)
	}
	write(t, filepath.Join(other, ".git"), "something else\n")
	if lost := Lost([]File{{Path: file, Old: "a\n"}}); !strings.Contains(lost[file], "names none") {
		t.Error(lost)
	}
}

// A side of a conflict is not what git would bring back.
func TestLostInConflict(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.html")
	git(t, dir, "init")
	for _, branch := range []string{"main", "other"} {
		if branch == "main" {
			write(t, file, "start\n")
			git(t, dir, "add", ".")
			git(t, dir, "commit", "-q", "-m", "start")
			git(t, dir, "branch", "other")
		} else {
			git(t, dir, "checkout", "-q", "other")
		}
		write(t, file, branch+"\n")
		git(t, dir, "commit", "-q", "-am", branch)
	}
	cmd := exec.Command("git", "-c", "user.name=a", "-c", "user.email=a@example.com", "merge", "main")
	cmd.Dir = dir
	if err := cmd.Run(); err == nil {
		t.Fatal("there is no conflict")
	}
	for _, version := range []string{"2", "4"} {
		git(t, dir, "update-index", "--index-version", version)
		if lost := Lost([]File{{Path: file, Old: read(t, file)}}); lost[file] != "it is not in git" {
			t.Errorf("version %s: %v", version, lost)
		}
	}
}

func TestLostWithoutGit(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.html")
	write(t, file, "a")
	if repositoryOf(dir) != "" {
		t.Skip("the folder for temporary files is in a repository")
	}
	if lost := Lost([]File{{Path: file, Old: "a"}}); lost[file] != "it is not in a git repository" {
		t.Error(lost)
	}
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if lost := Lost([]File{{Path: file, Old: "a"}}); lost[file] != "it is not in git" {
		t.Error(lost) // nothing was added yet
	}
}

// A list of files that is cut off, or that has another format, is an error.
func TestReadIndex(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a/one.html"), "1")
	write(t, filepath.Join(dir, "a/two.html"), "2")
	git(t, dir, "init")
	git(t, dir, "add", ".")
	for _, version := range []string{"2", "4"} {
		git(t, dir, "update-index", "--index-version", version)
		index := []byte(read(t, filepath.Join(dir, ".git", "index")))
		if stored, err := readIndex(index, 20); err != nil || len(stored) != 2 || stored["a/two.html"] == "" {
			t.Fatal(stored, err)
		}
		end := strings.LastIndex(string(index), "two.html") + 4 // in the name
		if version == "4" {
			end = strings.LastIndex(string(index), "wo.html") + 3
		}
		for i := range end {
			if _, err := readIndex(index[:i], 20); err == nil {
				t.Errorf("version %s: no error with %d of %d bytes", version, i, len(index))
			}
		}
		for i := range index { // damaged, which can give any result but must not stop the program
			for _, b := range []byte{0, 1, 0x7f, 0x80, 0xff} {
				damaged := slices.Clone(index)
				damaged[i] = b
				readIndex(damaged, 20)
			}
		}
		for _, other := range []byte{1, 5} { // that git has no more, or not yet
			index[7] = other
			if _, err := readIndex(index, 20); err == nil || err.Error() != fmt.Sprint("it has version ", other) {
				t.Error(err)
			}
		}
	}
	write(t, filepath.Join(dir, ".git", "index"), "nonsense")
	file := filepath.Join(dir, "a/one.html")
	if lost := Lost([]File{{Path: file, Old: "1"}}); !strings.Contains(lost[file], "can't be read") {
		t.Error(lost)
	}
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	file := func(name string) string { return filepath.Join(dir, name) }
	start := func() []File {
		write(t, file("a.html"), "a")
		write(t, file("b.html"), "b")
		os.RemoveAll(file("new"))
		return []File{
			{Path: file("a.html"), Old: "a", New: "A"},
			{Path: file("new/c.css"), New: "C", Created: true},
			{Path: file("b.html"), Old: "b", Removed: true},
		}
	}
	files := start()
	if runtime.GOOS != "windows" {
		if err := os.Chmod(file("a.html"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := Write(files); err != nil {
		t.Fatal(err)
	}
	if read(t, file("a.html")) != "A" || read(t, file("new/c.css")) != "C" {
		t.Error("the files are not as they should be")
	}
	if _, err := os.Stat(file("b.html")); err == nil {
		t.Error("b.html is still there")
	}
	if info, err := os.Stat(file("a.html")); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Error("other permissions", info.Mode(), err)
	}

	// Nothing is changed when a file isn't as it was
	unchanged := func(why string) {
		t.Helper()
		err := Write(files)
		if err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("the error is %v, not %q", err, why)
		}
		if text := read(t, file("a.html")); text == "A" {
			t.Error("a.html was changed")
		}
	}
	files = start()
	write(t, file("b.html"), "other")
	unchanged("somebody changed it")
	files = start()
	write(t, file("new/c.css"), "other")
	unchanged("there is such a file by now")
	files = start()
	os.Remove(file("b.html"))
	unchanged("nothing was changed")

	// Nor when one can't be written: here its folder is a file
	files = start()
	files = append(files, File{Path: file("new/c.css/d.css"), Created: true})
	files[0], files[2] = files[2], files[0]
	if err := Write(files); err == nil {
		t.Error("no error")
	}
	if read(t, file("a.html")) != "a" || read(t, file("b.html")) != "b" {
		t.Error("the files were not changed back")
	}
	if _, err := os.Stat(file("new/c.css")); err == nil {
		t.Error("c.css is still there")
	}
}

// A link stays one, and what it leads to is changed.
func TestWriteLink(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "real.html"), "a")
	link := filepath.Join(dir, "link.html")
	if err := os.Symlink("real.html", link); err != nil {
		t.Skip(err)
	}
	if err := Write([]File{{Path: link, Old: "a", New: "b"}}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Error("the link is a file now")
	}
	if text := read(t, filepath.Join(dir, "real.html")); text != "b" {
		t.Error(text)
	}
}
