package scanner

import (
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// This file is a port of the parts of the Rust library ignore that Tailwind's
// scanner uses to read .gitignore files. Tailwind also writes its sources as
// lines of such a file.

// A verdict is what rules say about a file or folder.
type verdict int

const (
	undecided verdict = iota
	ignored
	kept
)

// A rule is a line of an ignore file.
type rule struct {
	matches     func(path string) bool
	verdict     verdict
	onlyFolders bool
}

// rules are the lines of an ignore file. The last one that matches decides.
type rules []rule

// A readFile is os.ReadFile, or takes the place of it.
type readFile = func(name string) ([]byte, error)

// once returns a function that reads each file only the first time.
func once(read readFile) readFile {
	type file struct {
		text []byte
		err  error
	}
	files := map[string]file{}
	return func(name string) ([]byte, error) {
		f, ok := files[name]
		if !ok {
			f.text, f.err = read(name)
			files[name] = f
		}
		return f.text, f.err
	}
}

// A readRules returns the rules of an ignore file. It can be called by several
// goroutines, and reads each file only the first time.
type readRules = func(file string) rules

func rulesOnce(read readFile) readRules {
	files := map[string]rules{}
	var mu sync.Mutex
	return func(file string) rules {
		mu.Lock()
		defer mu.Unlock()
		r, ok := files[file]
		if !ok {
			r = rulesIn(file, read)
			files[file] = r
		}
		return r
	}
}

// rulesIn reads an ignore file. One that cannot be read has no rules, and
// lines that are not valid are skipped.
func rulesIn(file string, read readFile) rules {
	content, err := read(file)
	if err != nil {
		return nil
	}
	var r rules
	text := strings.TrimLeft(string(content), "\ufeff")
	for text != "" {
		line, rest, ended := strings.Cut(text, "\n")
		if !utf8.ValidString(line) {
			break
		}
		if ended {
			line = strings.TrimSuffix(line, "\r")
		}
		r, _ = r.add(line)
		text = rest
	}
	return r
}

// add returns the rules with those of a line.
func (r rules) add(line string) (rules, error) {
	if strings.HasPrefix(line, "#") {
		return r, nil
	}
	if !strings.HasSuffix(line, `\ `) {
		line = strings.TrimRightFunc(line, unicode.IsSpace)
	}
	if line == "" {
		return r, nil
	}

	next := rule{verdict: ignored}
	glob, ok := strings.CutPrefix(line, "!")
	if ok {
		next.verdict = kept
	}
	glob, anchored := strings.CutPrefix(glob, "/")
	if rest, ok := strings.CutSuffix(glob, "/"); ok {
		next.onlyFolders = true
		glob = strings.TrimSuffix(rest, `\`)
	}

	// Without a `/` it can be in any folder
	if !anchored && !strings.Contains(glob, "/") && glob != "**" {
		glob = "**/" + glob
	}

	var err error
	if next.matches, err = compileGlob(glob); err != nil {
		return r, err
	}
	return append(r, next), nil
}

// check returns what a rule says about a path, which starts from the folder
// that the rule is for.
func (r rule) check(path string, folder bool) verdict {
	if (folder || !r.onlyFolders) && r.matches(path) {
		return r.verdict
	}
	return undecided
}

func (r rules) check(path string, folder bool) verdict {
	for _, rule := range slices.Backward(r) {
		if v := rule.check(path, folder); v != undecided {
			return v
		}
	}
	return undecided
}

// checkParents is like check for a folder that can also be in one that the
// rules are about.
func (r rules) checkParents(path string) verdict {
	for {
		if v := r.check(path, true); v != undecided || path == "" {
			return v
		}
		path = path[:max(strings.LastIndexByte(path, '/'), 0)]
	}
}
