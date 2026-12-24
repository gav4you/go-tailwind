package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/gav4you/go-tailwind/gotw"
)

// watch builds the stylesheet into output, and again after each save, until
// ctx is done. It prints a line about every build, and the version of Tailwind
// CSS and the warnings if the one before did not have them. After an error it
// goes on.
func watch(ctx context.Context, o gotw.Options, output string, log io.Writer) error {
	version := 0
	var warnings []string
	return gotw.Watch(ctx, o, func(e gotw.Event) {
		if e.Version != version {
			fmt.Fprintln(log, chosen(e.Result))
			version = e.Version
		}
		for _, w := range e.Warnings {
			if !slices.Contains(warnings, w) {
				fmt.Fprintln(log, warning(w))
			}
		}
		warnings = e.Warnings
		about := scanned(e.Result)
		// Tailwind 4 may scan the output file too
		changed := slices.DeleteFunc(e.Changed, func(file string) bool { return isSameFile(file, output) })
		if len(changed) > 0 {
			about = nameFiles(changed)
		}
		wrote, err := false, e.Err
		if err == nil {
			wrote, err = write(output, e.CSS)
		}
		if err == nil && !wrote && e.Changed != nil && len(changed) == 0 {
			return // it only saw what it wrote itself
		}
		switch took := max(e.Took.Round(time.Millisecond), time.Millisecond); {
		case err != nil:
			fmt.Fprintln(log, message(err))
			return
		case wrote:
			about += fmt.Sprintf(": wrote %s in %v", output, took)
		default:
			about += fmt.Sprintf(": %s is up to date (%v)", output, took)
		}
		fmt.Fprintf(log, "%s: %s\n", command, about)
	})
}

// write writes the stylesheet unless the file holds it already, so that what
// watches the file does not reload for nothing.
func write(path, css string) (bool, error) {
	if b, err := os.ReadFile(path); err == nil && string(b) == css {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(css), 0o644)
}

func isSameFile(a, b string) bool {
	infoA, errA := os.Stat(filepath.FromSlash(a))
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// nameFiles names the first of the files, relative to the working directory,
// and counts the rest.
func nameFiles(files []string) string {
	name := files[0]
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(wd, filepath.FromSlash(name)); err == nil {
			name = rel
		}
	}
	if n := len(files) - 1; n > 0 {
		return fmt.Sprintf("%s and %d more", name, n)
	}
	return name
}
