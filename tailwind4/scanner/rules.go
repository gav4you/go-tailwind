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
	name        string // if it is for all files and folders with this name
}

// rules are the lines of an ignore file. The last one that matches decides.
type rules []rule

// An ignoreList is an ignore file that was read. Many have hundreds of lines, and each file
// of a project is checked. So the lines that only are a name are found by that.
type ignoreList struct {
	rules  rules
	names  map[string][]int // the lines for a name
	others []int            // the other ones
}

func (r rules) list() *ignoreList {
	l := &ignoreList{rules: r, names: map[string][]int{}}
	for i, rule := range r {
		if rule.name != "" {
			l.names[rule.name] = append(l.names[rule.name], i)
		} else {
			l.others = append(l.others, i)
		}
	}
	return l
}

// check returns what the lines say about a path, which starts from the folder of the file.
func (l *ignoreList) check(path string, folder bool) verdict {
	if l == nil {
		return undecided
	}
	last := -1
	for _, i := range slices.Backward(l.names[path[strings.LastIndexByte(path, '/')+1:]]) {
		if folder || !l.rules[i].onlyFolders {
			last = i
			break
		}
	}
	for _, i := range slices.Backward(l.others) {
		if i < last {
			break
		}
		if v := l.rules[i].check(path, folder); v != undecided {
			return v
		}
	}
	if last < 0 {
		return undecided
	}
	return l.rules[last].verdict
}

// ignoreLists remembers the last ones, by what is in the file, for the next search.
var ignoreLists struct {
	sync.Mutex
	read map[string]*ignoreList
}

// maxIgnoreLists is how many it remembers. Projects have one in each package, at most.
const maxIgnoreLists = 500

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

// readRules reads an ignore file. One that cannot be read has no rules, and
// lines that are not valid are skipped.
func readRules(file string, read readFile) *ignoreList {
	content, err := read(file)
	if err != nil {
		return nil
	}
	ignoreLists.Lock()
	defer ignoreLists.Unlock()
	if list := ignoreLists.read[string(content)]; list != nil {
		return list
	}
	if len(ignoreLists.read) >= maxIgnoreLists || ignoreLists.read == nil {
		ignoreLists.read = map[string]*ignoreList{}
	}
	list := parseRules(string(content)).list()
	ignoreLists.read[string(content)] = list
	return list
}

func parseRules(text string) (r rules) {
	text = strings.TrimLeft(text, "\ufeff")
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
		if !strings.ContainsAny(glob, `*?[]{}\`) {
			next.name = glob
		}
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

// checkParents is like check for a folder that can also be in one that the
// rules are about.
func (l *ignoreList) checkParents(path string) verdict {
	for {
		if v := l.check(path, true); v != undecided || path == "" {
			return v
		}
		path = path[:max(strings.LastIndexByte(path, '/'), 0)]
	}
}
