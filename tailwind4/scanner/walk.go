package scanner

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file is a port of how Tailwind's scanner finds files: create_walker in
// crates/oxide/src/scanner/mod.rs, and the parts of the Rust libraries ignore
// and walkdir that it uses.

// A walk finds the files that sources name.
type walk struct {
	entries []entry
	rules   []sourceRule
	read    readFile // for the ignore files
	skips   func(folder string) bool

	inRepository bool      // only the ignore files of a git repository count
	rulesIn      readRules // as the ignore files are now

	// Folders are searched at the same time, as many as there are processors
	others  chan struct{} // the goroutines besides the first
	running sync.WaitGroup

	mu      sync.Mutex // for what follows
	files   []string
	links   map[string]string      // the real paths of the files that have another one
	folders map[string][]subfolder // what is in the folders that the walk went through
	circles []string               // the links to a folder that they are in
}

// A folder is one that the walk goes through.
type folder struct {
	path, real string      // real is the path without links
	above      ignoreFiles // those of the folders that it is in
	parent     *folder     // nil for the base of a source
}

// A subfolder is a folder in another one, or a link to one. The walk can have left
// it out.
type subfolder struct {
	path   string
	isLink bool
}

// A sourceRule is a rule from a source. It is about what is in the base.
type sourceRule struct {
	base string
	rule rule
}

// newWalk fails when a pattern is not valid.
func newWalk(sources []tailwind4.Source, read readFile) (*walk, error) {
	w := &walk{entries: readSources(sources, rulesOnce(read)), read: read, skips: filekind.FoldersToSkip()}
	for _, e := range w.entries {
		lines, err := e.rules()
		if err != nil {
			return nil, fmt.Errorf("the pattern %q of a source is not valid: %w", e.pattern, err)
		}
		for _, line := range lines {
			w.rules = append(w.rules, sourceRule{e.base, line})
		}
	}
	return w, nil
}

// rules returns the rules that an entry stands for. They go before those of
// ignore files and those that are built in.
func (e entry) rules() (rules, error) {
	switch {
	case e.kind == ignoring:
		return rules{}.add(e.pattern)
	case e.kind == external:
		r, err := rules{}.add("!" + allFiles)
		return append(r, rule{matches: isBinary, verdict: ignored}), err
	case e.kind == matching && !strings.Contains(e.pattern, "**"):
		return rules{}.add("!" + e.pattern)
	case e.kind == matching:
		// Files that are ignored stay so, but their type can be one that is not
		// searched otherwise
		if extension, ok := extensionOf(e.pattern); ok {
			return rules{}.add("!*." + extension)
		}
	}
	return nil, nil
}

// find returns the files, sorted.
func (w *walk) find() []string {
	var bases []string
	for _, e := range w.entries {
		if e.kind != ignoring && !slices.Contains(bases, e.base) {
			bases = append(bases, e.base)
		}
	}
	if len(bases) > 0 {
		w.inRepository = inRepository(bases[0])
	}

	w.rulesIn = rulesOnce(w.read)
	w.files, w.links, w.folders, w.circles = nil, map[string]string{}, map[string][]subfolder{}, nil
	slices.SortStableFunc(bases, func(a, b string) int { return len(a) - len(b) }) // see search
	for _, base := range bases {
		w.search(base)
	}
	slices.Sort(w.files)
	w.files = slices.Compact(w.files)
	return w.files
}

// search goes through the base of a source.
func (w *walk) search(base string) {
	info, err := os.Stat(base)
	if err != nil {
		return
	}
	if !info.IsDir() {
		if info.Mode().IsRegular() {
			w.files = append(w.files, base)
		}
		return
	}
	resolved, err := resolve(base)
	if err != nil {
		return
	}
	if _, done := w.folders[base]; done && resolved == base && !slices.ContainsFunc(w.circles, func(link string) bool { return isIn(link, base) }) {
		return // it is in the base of another source, and there is no more to find from here
	}

	// The ignore files in the folders above the base count too
	files := ignoreFiles{count: !w.inRepository}
	above := slices.Collect(upwards(resolved))[1:]
	for _, folder := range slices.Backward(above) {
		could := func(string) bool { return true } // w.read learns where new ones would count
		files = w.enter(files, folder, could, base, relative(resolved, folder)+"/")
	}
	w.others = make(chan struct{}, runtime.GOMAXPROCS(0)-1)
	w.folder(&folder{path: base, real: resolved, above: files})
	w.running.Wait()
}

// folder goes through a folder.
func (w *walk) folder(f *folder) {
	items, _ := os.ReadDir(f.path) // on an error it returns those that it could read
	has := func(name string) bool {
		_, found := slices.BinarySearchFunc(items, name, func(item os.DirEntry, name string) int {
			return strings.Compare(item.Name(), name)
		})
		return found
	}
	ignored := w.enter(f.above, f.path, has, f.path, "")

	var files, circles []string
	var search []*folder
	links, subfolders := map[string]string{}, []subfolder{}
	for _, item := range items {
		path := filepath.Join(f.path, item.Name())
		realPath := path
		if f.real != f.path {
			realPath = filepath.Join(f.real, item.Name())
		}
		mode, isLink := item.Type(), item.Type()&os.ModeSymlink != 0
		inCircle := false
		if isLink {
			target, err := os.Stat(path)
			if err != nil {
				continue
			}
			if resolved, err := filepath.EvalSymlinks(path); err == nil {
				realPath = resolved
			}
			mode = target.Mode()
			if inCircle = target.IsDir() && f.isIn(target); inCircle {
				circles = append(circles, path)
			}
		}
		switch {
		case mode.IsDir():
			subfolders = append(subfolders, subfolder{path, isLink})
			if !inCircle && !w.ignores(path, true, ignored) && !w.skips(path) {
				search = append(search, &folder{path, realPath, ignored, f})
			}
		case mode.IsRegular():
			if !w.ignores(path, false, ignored) && w.isWanted(path) {
				files = append(files, path)
				if realPath != path {
					links[path] = realPath
				}
			}
		}
	}

	w.mu.Lock()
	w.files = append(w.files, files...)
	maps.Copy(w.links, links)
	w.folders[f.path] = subfolders
	w.circles = append(w.circles, circles...)
	w.mu.Unlock()

	for _, f := range search {
		select {
		case w.others <- struct{}{}:
			w.running.Add(1)
			go func() {
				defer w.running.Done()
				w.folder(f)
				<-w.others
			}()
		default:
			w.folder(f)
		}
	}
}

// isIn tells whether a folder is this one or one that it is in, so that a link
// to it would lead in a circle.
func (f *folder) isIn(folder os.FileInfo) bool {
	for ; f != nil; f = f.parent {
		if info, err := os.Stat(f.path); err == nil && os.SameFile(info, folder) {
			return true
		}
	}
	return false
}

// ignores tells whether to leave out a file or folder.
func (w *walk) ignores(path string, folder bool, files ignoreFiles) bool {
	for _, r := range slices.Backward(w.rules) {
		if isIn(path, r.base) {
			if v := r.rule.check(relative(path, r.base), folder); v != undecided {
				return v == ignored
			}
		}
	}
	return ignoredByDefault(filepath.Base(path), folder) || files.ignore(path, folder)
}

// isWanted tells whether a file that is not ignored is one of a source.
func (w *walk) isWanted(path string) bool {
	return slices.ContainsFunc(w.entries, func(e entry) bool {
		return e.kind != ignoring && isIn(path, e.base) &&
			(e.kind != matching || matchPattern(e.pattern, "/"+relative(path, e.base)))
	})
}

// ignoreFiles are the ignore files that count in a folder.
type ignoreFiles struct {
	count bool // whether those of git do
	lists [3]*ignoreFile
}

// The lists of ignoreFiles. What the first one says goes before the others.
const (
	dotIgnore = iota
	dotGitignore
	gitExclude
)

// An ignoreFile is an ignore file in a folder, followed by those in the
// folders above.
type ignoreFile struct {
	rules rules
	above *ignoreFile

	// The path that the rules are about is this prefix and the path from this
	// folder.
	folder, prefix string
}

// enter returns the ignore files that count in a folder: those in it, and the
// ones that count in the folder above.
func (w *walk) enter(files ignoreFiles, folder string, has func(name string) bool, from, prefix string) ignoreFiles {
	git, jujutsu := filepath.Join(folder, ".git"), filepath.Join(folder, ".jj")
	if w.inRepository && (has(".git") && exists(git) || has(".jj") && exists(jujutsu)) {
		// Those above the repository do not count
		files.count = true
		files.lists[dotGitignore], files.lists[gitExclude] = nil, nil
	}

	add := func(list int, name string) {
		if rules := w.rulesIn(name); rules != nil {
			files.lists[list] = &ignoreFile{rules, files.lists[list], from, prefix}
		}
	}
	if has(".ignore") {
		add(dotIgnore, filepath.Join(folder, ".ignore"))
	}
	if files.count && has(".gitignore") {
		add(dotGitignore, filepath.Join(folder, ".gitignore"))
	}
	if files.count && has(".git") {
		if w.inRepository {
			git = repository(git)
		}
		add(gitExclude, filepath.Join(git, "info", "exclude"))
	}
	return files
}

// ignore tells whether the ignore files leave out a file or folder.
func (f ignoreFiles) ignore(path string, folder bool) bool {
	for _, file := range f.lists {
		for ; file != nil; file = file.above {
			if v := file.rules.check(file.prefix+relative(path, file.folder), folder); v != undecided {
				return v == ignored
			}
		}
	}
	return false
}

// inRepository tells whether a folder is in a git repository.
func inRepository(folder string) bool {
	for path := range upwards(folder) {
		if exists(filepath.Join(path, ".git")) {
			return true
		}
	}
	return false
}

// repository returns the folder of a git repository. In a worktree the .git is
// not a folder but a file, which says where the repository is. A relative path in
// it should start from there, but in Tailwind it starts from the current folder.
func repository(git string) string {
	line, _ := firstLine(git) // none if it is a folder
	worktree, ok := strings.CutPrefix(line, "gitdir: ")
	if !ok {
		return git
	}
	common, ok := firstLine(filepath.Join(worktree, "commondir"))
	if !ok {
		return git
	}
	if strings.HasPrefix(common, ".") {
		common = filepath.Join(worktree, common)
	}
	return common
}

// firstLine returns the first line of a file, if it has one.
func firstLine(file string) (line string, ok bool) {
	content, err := jsmodule.FromDisk(file)
	line, _, _ = strings.Cut(string(content), "\n")
	return strings.TrimSuffix(line, "\r"), err == nil && len(content) > 0 && utf8.ValidString(line)
}

// extensionOf returns what is after the last dot in the name of a file. A name
// that starts with its only dot has no extension.
func extensionOf(path string) (extension string, ok bool) {
	name := filepath.Base(path)
	dot := strings.LastIndexByte(name, '.')
	if dot <= 0 || name == ".." {
		return "", false
	}
	return name[dot+1:], true
}
