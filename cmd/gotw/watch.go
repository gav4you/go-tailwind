package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gav4you/go-tailwind/gotw"
)

// watch builds the stylesheet into output, and again after each save, until
// ctx is done. It prints a line about every build. After an error it goes on.
func watch(ctx context.Context, o gotw.Options, output string, log io.Writer) error {
	return gotw.Watch(ctx, o, func(e gotw.Event) {
		about := fmt.Sprintf("%d files, %d candidates", len(e.Files), e.Candidates)
		if e.Changed != nil {
			about = nameFiles(e.Changed)
		}
		wrote, err := false, e.Err
		if err == nil {
			wrote, err = write(output, e.CSS)
		}
		switch took := max(e.Took.Round(time.Millisecond), time.Millisecond); {
		case err != nil:
			about = strings.TrimPrefix(err.Error(), "gotw: ")
		case wrote:
			about += fmt.Sprintf(": wrote %s in %v", output, took)
		default:
			about += fmt.Sprintf(": %s is up to date (%v)", output, took)
		}
		fmt.Fprintln(log, "gotw:", about)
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
