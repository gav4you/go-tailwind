// Package outfile writes the files that the commands make.
package outfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Write writes a file unless it has this text already, so that what watches it
// has nothing to do then. It creates the file's folder if there is none, as
// Tailwind's commands do.
func Write(path, text string) (wrote bool, err error) {
	_, wrote, err = replace(path, text)
	return wrote, err
}

// WriteStylesheet is Write for a finished stylesheet. If the one that was there is
// from another version of Tailwind CSS, update says so: then the file can have
// changes that nobody expects.
func WriteStylesheet(path, css string) (wrote bool, update string, err error) {
	old, wrote, err := replace(path, css)
	if err != nil || !wrote {
		return wrote, "", err
	}
	if before, now := TailwindVersion(old), TailwindVersion(css); before != "" && now != "" && before != now {
		update = fmt.Sprintf("%s was from Tailwind %s, and now it is from %s. So lines that you didn't touch can be different", path, before, now)
	}
	return true, update, nil
}

// TailwindVersion returns the version of Tailwind CSS that a finished stylesheet is
// from, or "" if it does not say.
func TailwindVersion(css string) string {
	if m := versionRe.FindStringSubmatch(css); m != nil {
		return m[1]
	}
	return ""
}

var versionRe = lazyregexp.New(`! tailwindcss v(\d\S*) \|`)

// replace is Write, and returns what the file had before.
func replace(path, text string) (old string, wrote bool, err error) {
	// To read a pipe, such as /dev/stdout can be, would never end
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		if b, err := os.ReadFile(path); err == nil {
			if old = string(b); old == text {
				return old, false, nil
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return old, false, err
	}
	if err := checkLink(path); err != nil {
		return old, false, err
	}
	return old, true, overwrite(path, text)
}

// overwrite is os.WriteFile for a file that others read at the same time, such as a server or
// what reloads the browser. That empties the file first, and then a page can get a stylesheet
// without any rules. Here the new text goes over the old one, and what is left of that is cut
// off after it. A second file that is renamed would be whole at any time, but a link, a file
// that is mounted into a container and what watches the file would all keep the old one.
func overwrite(path, text string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if err == nil {
		// Only a file has a rest to cut off. A pipe or a terminal, such as /dev/stdout, can't
		if info, e := f.Stat(); e == nil && info.Mode().IsRegular() && info.Size() > int64(len(text)) {
			err = f.Truncate(int64(len(text)))
		}
	}
	return errors.Join(err, f.Close())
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
