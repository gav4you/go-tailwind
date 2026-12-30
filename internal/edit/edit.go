// Package edit changes files that people wrote. It writes all of them or none, and tells
// which ones git could not bring back.
package edit

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// A File is one with its text before and after a change.
type File struct {
	Path     string
	Old, New string
	Created  bool // there was none
	Removed  bool // there is none any more
}

// Write writes the files. If one of them has another text by now, or can't be written, it
// changes back those that it wrote and returns an error.
func Write(files []File) (err error) {
	for _, f := range files {
		now, err := os.ReadFile(f.Path)
		switch {
		case f.Created && err == nil:
			return fmt.Errorf("%s: there is such a file by now, so nothing was changed", f.Path)
		case f.Created && errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return fmt.Errorf("%w, so nothing was changed", err)
		case string(now) != f.Old:
			return fmt.Errorf("%s: somebody changed it in the meantime, so nothing was changed", f.Path)
		}
	}
	for i, f := range files {
		if f.Removed {
			err = os.Remove(f.Path)
		} else {
			err = replace(f.Path, f.New)
		}
		if err != nil {
			for _, f := range slices.Backward(files[:i]) {
				if f.Created {
					err = errors.Join(err, os.Remove(f.Path))
				} else {
					err = errors.Join(err, replace(f.Path, f.Old))
				}
			}
			return err
		}
	}
	return nil
}

// replace puts a new file in the place of one, so that nobody finds half of it. Its
// permissions stay the same.
func replace(path, text string) error {
	mode := fs.FileMode(0o644)
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	} else if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	_, err = temporary.WriteString(text)
	if err := errors.Join(err, temporary.Chmod(mode), temporary.Close()); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}
