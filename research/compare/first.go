package main

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/cssdiff"
)

// first says what somebody sees in "git diff" after they built their
// stylesheet with go4wind for the first time, for the projects that publish it.
// The new one is minified if the old one is.
func first(root string, show int) error {
	dirs, err := os.ReadDir(filepath.Join(root, "p"))
	if err != nil {
		return err
	}
	temp, err := os.MkdirTemp("", "first")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	type change struct {
		project, version       string
		minified               bool
		kind                   string
		lines, was             int // changed lines, and those in the old file
		gone, added, different int // rules
		about                  []string
	}
	var changes []change
	for _, dir := range dirs {
		source := filepath.Join(root, "p", dir.Name())
		commands, _, err := ownCommands(source)
		if err != nil {
			return err
		}
		css, res := published(source, commands, true)
		if res == nil {
			continue
		}
		c := change{project: dir.Name(), version: "unknown", was: bytes.Count(css, []byte("\n")), minified: isMinified(css)}
		if m := firstLine.FindSubmatch(css); m != nil {
			c.version = string(m[1])
		}
		old, now := string(css), res.CSS
		switch {
		case old == now:
			c.kind = "nothing"
		case strings.TrimSpace(old) == strings.TrimSpace(now), strings.ReplaceAll(old, "\r\n", "\n") == now:
			c.kind = "line ends"
		case spelling(old) == spelling(now):
			c.kind = "quotes or the version's name"
		default:
			c.kind = "rules"
		}
		if c.kind != "nothing" {
			if c.lines, err = changedLines(temp, old, now); err != nil {
				return err
			}
			before, after := rules(old), rules(now)
			for key, body := range before {
				if b, ok := after[key]; !ok {
					c.gone++
				} else if b != body {
					c.different++
					c.about = append(c.about, key)
				}
			}
			for key := range after {
				if _, ok := before[key]; !ok {
					c.added++
				}
			}
			slices.Sort(c.about)
		}
		changes = append(changes, c)
	}
	slices.SortFunc(changes, func(a, b change) int {
		return cmp.Or(cmp.Compare(a.version, b.version), cmp.Compare(a.project, b.project))
	})
	for _, c := range changes {
		fmt.Printf("%s\t%s\t%t\t%s\t%d\t%d\t%d\t%d\t%d\t%s\n", c.project, c.version, c.minified, c.kind, c.lines, c.was, c.gone, c.added, c.different, strings.Join(c.about[:min(show, len(c.about))], " | "))
	}
	return nil
}

// published returns the first of the stylesheets that a project publishes and
// go4wind builds, as it is and as go4wind writes it. It is nil if there is none.
func published(source string, commands []ownCommand, asItIs bool) ([]byte, *go4wind.Result) {
	for _, c := range commands {
		css, err := os.ReadFile(filepath.Join(source, c.output))
		if err != nil || len(css) < 200 || !bytes.Contains(css, []byte("{")) {
			continue
		}
		// Build takes the names of files from where this program runs.
		folder := filepath.Join(source, c.folder)
		o := go4wind.Options{Dir: folder, Input: filepath.Join(folder, optionValue(c.words, "-i", "--input")), NoLibraries: true}
		if config := optionValue(c.words, "-c", "--config"); config != "" {
			o.ConfigPath = filepath.Join(folder, config)
		}
		o.Minify = asItIs && isMinified(css)
		if res, err := go4wind.Build(o); err == nil {
			return css, &res
		}
	}
	return nil, nil
}

func isMinified(css []byte) bool { return bytes.Count(css, []byte("\n")) < 10 }

// spelling takes out what differs between two versions of Tailwind, or between
// its npm package and its standalone program, and means the same.
func spelling(css string) string {
	css = strings.ReplaceAll(css, "\r\n", "\n")
	return strings.TrimSpace(strings.ReplaceAll(anyVersion.ReplaceAllString(css, "tailwindcss"), `'`, `"`))
}

var anyVersion = regexp.MustCompile(`tailwindcss v\d+\.\d+\.\d+`)

func rules(css string) map[string]string {
	out := map[string]string{}
	for _, b := range cssdiff.Flatten(spelling(css)) {
		out[b.Key] = b.Body
	}
	return out
}

// changedLines counts the lines that git diff shows, taken away and new ones.
func changedLines(folder, old, now string) (int, error) {
	a, b := filepath.Join(folder, "old.css"), filepath.Join(folder, "new.css")
	if err := errors.Join(os.WriteFile(a, []byte(old), 0o666), os.WriteFile(b, []byte(now), 0o666)); err != nil {
		return 0, err
	}
	out, err := exec.Command("git", "diff", "--no-index", "--numstat", "--", a, b).Output()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		return 0, err
	}
	n := 0
	for _, f := range strings.Fields(string(out))[:min(2, len(strings.Fields(string(out))))] {
		if v, err := strconv.Atoi(f); err == nil {
			n += v
		}
	}
	return n, nil
}
