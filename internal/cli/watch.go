package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/outfile"
)

// watch builds the stylesheet, and again after each save, until ctx is done. It
// prints a line about every build to news, and the version of Tailwind CSS and
// the warnings if the one before did not have them. After an error it goes on.
func watch(ctx context.Context, o go4wind.Options, to target, news, stderr io.Writer) error {
	version := 0
	var warnings []string
	return go4wind.Watch(ctx, o, func(e go4wind.Event) {
		if e.Version != version {
			fmt.Fprintln(news, chosen(e.Result))
			version = e.Version
		}
		for _, w := range e.Warnings {
			if !slices.Contains(warnings, w) {
				fmt.Fprintln(news, warning(w))
			}
		}
		warnings = e.Warnings
		about := scanned(e.Result)
		// Tailwind 4 may scan what it wrote too
		changed := slices.DeleteFunc(e.Changed, func(file string) bool {
			return isSameFile(file, to.stylesheet) || isSameFile(file, to.sourceMap)
		})
		if len(changed) > 0 {
			about = nameFiles(changed)
		}
		wrote, err := false, e.Err
		css, update := "", ""
		if err == nil {
			css, err = to.addSourceMap(e.Result)
		}
		if err == nil {
			wrote, update, err = outfile.WriteStylesheet(to.stylesheet, css)
		}
		if err == nil && !wrote && e.Changed != nil && len(changed) == 0 {
			return // it only saw what it wrote itself
		}
		switch took := max(e.Took.Round(time.Millisecond), time.Millisecond); {
		case err != nil:
			fmt.Fprintln(stderr, message(err))
			return
		case wrote:
			about += fmt.Sprintf(": wrote %s in %v", to.stylesheet, took)
		default:
			about += fmt.Sprintf(": %s is up to date (%v)", to.stylesheet, took)
		}
		fmt.Fprintf(news, "%s: %s\n", command, about)
		if update != "" {
			fmt.Fprintf(news, "%s: %s\n", command, update)
		}
	})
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
