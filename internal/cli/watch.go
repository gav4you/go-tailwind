package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	said := "" // the last message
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
		// The project can have what it wrote too
		changed := slices.DeleteFunc(e.Changed, func(file string) bool {
			return isSameFile(file, to.stylesheet) || isSameFile(file, to.sourceMap) || endsWith(file, said)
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
		if !wrote && e.Changed != nil && len(changed) == 0 && (err == nil || message(err) == said) {
			return // it only saw what it wrote itself
		}
		switch took := max(e.Took.Round(time.Millisecond), time.Millisecond); {
		case err != nil:
			said = message(err)
			fmt.Fprintln(stderr, said)
			return
		case wrote:
			said = fmt.Sprintf("%s: %s: wrote %s in %v", command, about, to.stylesheet, took)
		default:
			said = fmt.Sprintf("%s: %s: %s is up to date (%v)", command, about, to.stylesheet, took)
		}
		if update != "" {
			said += fmt.Sprintf("\n%s: %s", command, update)
		}
		fmt.Fprintln(news, said)
	})
}

// endsWith reports whether the end of a file has the last line of a message. That is so
// when what the command prints goes into this file, as with nohup. Then a line about the
// change of the file would be the next change.
func endsWith(file, message string) bool {
	if message == "" {
		return false
	}
	f, err := os.Open(filepath.FromSlash(file))
	if err != nil {
		return false
	}
	defer f.Close()
	f.Seek(-4096, io.SeekEnd) // in a shorter file it stays at the start
	end, _ := io.ReadAll(io.LimitReader(f, 4096))
	return strings.Contains(string(end), message[strings.LastIndexByte(message, '\n')+1:])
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
