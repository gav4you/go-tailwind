package osfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestReader(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, read := range map[string]func(string) ([]byte, error){"Read": Reader(nil), "os.ReadFile": Reader(os.ReadFile)} {
		if b, err := read(file); string(b) != "a\n" || err != nil {
			t.Errorf("%s, a file: %q, %v", name, b, err)
		}
		if b, err := read(filepath.Join(dir, "b.txt")); b != nil || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s, no file: %q, %v", name, b, err)
		}
		var pathErr *fs.PathError
		if b, err := read(dir); len(b) > 0 || !errors.As(err, &pathErr) {
			t.Errorf("%s, a folder: %q, %v", name, b, err)
		}
	}
}
