package osfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestRead(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err := Read(file); string(b) != "a\n" || err != nil {
		t.Errorf("a file: %q, %v", b, err)
	}
	if b, err := Read(filepath.Join(dir, "b.txt")); b != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no file: %q, %v", b, err)
	}
	var pathErr *fs.PathError
	if b, err := Read(dir); len(b) > 0 || !errors.As(err, &pathErr) {
		t.Errorf("a folder: %q, %v", b, err)
	}
}
