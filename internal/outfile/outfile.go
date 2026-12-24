// Package outfile writes the files that the commands make.
package outfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Write writes a file unless it has this text already, so that what watches it
// has nothing to do then. It creates the file's folder if there is none, as
// Tailwind's commands do.
func Write(path, text string) (wrote bool, err error) {
	// Reading a pipe, such as /dev/stdout, would wait for what comes only now
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		if b, err := os.ReadFile(path); err == nil && string(b) == text {
			return false, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := checkLink(path); err != nil {
		return false, err
	}
	return true, os.WriteFile(path, []byte(text), 0o644)
}

// checkLink keeps a project from choosing another file to write to. With a
// symbolic link in place of its app.css it could put text of its own into a
// script that the person runs, such as ~/.bashrc. A link to another stylesheet
// is fine.
func checkLink(path string) error {
	ext := filepath.Ext(path)
	if ext == "" {
		return nil // such as /dev/stdout
	}
	target, err := filepath.EvalSymlinks(path)
	var missing *fs.PathError
	if errors.Is(err, fs.ErrNotExist) && errors.As(err, &missing) {
		target = missing.Path // the file that writing would create
	} else if err != nil {
		return nil // writing says what is wrong
	}
	if strings.EqualFold(filepath.Ext(target), ext) {
		return nil
	}
	return fmt.Errorf("nothing written, because %s is a link to %s, which is not a %s file", path, target, ext)
}
