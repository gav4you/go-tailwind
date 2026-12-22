package jsmodule

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// testdata/find.json has the files of a project, and what Tailwind's loader
// finds in it for each import (reference/make-module-cases.cjs).
func TestFind(t *testing.T) {
	b, err := os.ReadFile("testdata/find.json")
	if err != nil {
		t.Fatal(err)
	}
	var project struct {
		Files, Links map[string]string
		Cases        [][3]string // directory, name, file
	}
	if err := json.Unmarshal(b, &project); err != nil {
		t.Fatal(err)
	}
	root := RealPath(t.TempDir())
	at := func(p string) string { return filepath.Join(root, filepath.FromSlash(p)) }
	for p, text := range project.Files {
		if err := os.MkdirAll(filepath.Dir(at(p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at(p), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	links := true
	for p, to := range project.Links {
		_ = os.Symlink(filepath.FromSlash(to), at(p))
	}
	for p := range project.Links {
		if _, err := os.Stat(at(p)); err != nil {
			if runtime.GOOS != "windows" {
				t.Fatal(err)
			}
			links = false // Windows allows it only to some users
		}
	}
	for _, c := range project.Cases {
		dir, name, want := c[0], c[1], c[2]
		got, src := ReadFile(os.ReadFile).Find(at(dir), name)
		if src == nil && !links && (name == "linked" || name == "dep" || name == "./link" || name == "./link.js") {
			continue
		}
		if src != nil {
			got, _ = filepath.Rel(root, got)
		}
		if got = filepath.ToSlash(got); got != want {
			t.Errorf("in %q, %q is %q; Tailwind finds %q", dir, name, got, want)
		}
	}
}
