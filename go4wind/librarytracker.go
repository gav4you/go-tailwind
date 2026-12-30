package go4wind

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// libraryTracker keeps the component libraries of a Builder up to date while
// files change.
//
// To look for them takes longer than the rest of a small build. So that is done
// only when the answer can be another one: when a Go file or template is new or
// gone or imports something else, and when go.mod or a file like it changes.
// The files that count are the content, and what is in the folders of the
// packages that the app uses and in the folders right below. A new package
// farther away counts once one of these imports it.
type libraryTracker struct {
	last    *libraries                // nil before the first search
	deps    deps                      // go.mod and files like it
	folders map[string]*packageFolder // by path
	sources map[string]*importer      // the files that count, by path
}

// packageFolder is a folder in which files count, as it was last listed.
type packageFolder struct {
	*folder
	sources []string // the paths of these files; some may be gone
	below   []string // the paths of the folders right below
}

// importer is a file that counts, as it was last looked at.
type importer struct {
	entry
	settled bool // a later save must show in its time or size
	known   bool // its imports are known
	imports []string
}

// changed looks at the file again if it may have changed since the last time,
// and reports whether it imports something else.
func (f *importer) changed(e entry) bool {
	if f.entry == e && f.settled {
		return false
	}
	now := clock()
	imports := importsOf(e.path)
	// The first save of a file counts as a change: to read what every file
	// imports in case it is saved later would slow the first build down.
	changed := !f.known || !slices.Equal(imports, f.imports)
	*f = importer{entry: e, settled: settled(e.mod, now), known: true, imports: imports}
	return changed
}

// list adds the files of the libraries to the content of a listing, and lists
// the files that count.
func (t *libraryTracker) list(l *listing) {
	l.content, l.sources = l.found, nil
	if t.last == nil {
		return
	}
	listed := map[string]entry{}
	for _, e := range l.found {
		listed[e.path] = e
		if isImporter(e.path) {
			l.sources = append(l.sources, e)
		}
	}
	var added []entry
	for _, file := range t.last.files {
		if _, ok := listed[file]; !ok {
			if e := stat(file); e.size >= 0 {
				listed[file] = e
				added = append(added, e)
			}
		}
	}
	if added != nil {
		l.content = byPath(slices.Concat(l.found, added))
	}
	seen := map[string]bool{}
	visit := func(dir string) (below []string) {
		f := t.folders[dir]
		if f == nil {
			f = &packageFolder{folder: &folder{mod: -1}}
			t.folders[dir] = f
		}
		if seen[dir] {
			return f.below
		}
		seen[dir] = true
		if now, _ := f.list(dir); now != f.folder {
			*f = packageFolder{folder: now}
			for name, isFolder := range now.names {
				file := filepath.Join(dir, name)
				if isFolder && canHavePackages(name) {
					f.below = append(f.below, file)
				} else if !isFolder && (isSource(name) || name == "go.mod") {
					f.sources = append(f.sources, filepath.ToSlash(file))
				}
			}
		}
		for _, file := range f.sources {
			e, ok := listed[file]
			if !ok {
				e = stat(file)
			}
			if e.size >= 0 {
				l.sources = append(l.sources, e)
			}
		}
		return f.below
	}
	for _, dir := range t.last.folders {
		for _, dir := range visit(dir) {
			visit(dir)
		}
	}
	maps.DeleteFunc(t.folders, func(dir string, _ *packageFolder) bool { return !seen[dir] })
	l.sources = slices.Compact(byPath(l.sources))
}

// canHavePackages reports whether ./... goes into a folder by this name, or
// nearly: npm packages are of no interest.
func canHavePackages(name string) bool {
	return name[0] != '.' && name[0] != '_' && name != "testdata" && name != "vendor" && name != "node_modules"
}

func byPath(list []entry) []entry {
	slices.SortFunc(list, func(x, y entry) int { return strings.Compare(x.path, y.path) })
	return list
}

// search looks for the libraries again if need be, while the caller goes on.
// finish waits for the answer and brings the listing up to date. If the answer is
// another one, it calls note with each file that led to it, and returns the
// library files that came or went. Otherwise it returns nil.
func (t *libraryTracker) search(dir string, l *listing) (finish func(note func(path string)) (moved map[string]bool)) {
	last, looked := t.last, l.sources
	var changed, unsure []string
	if last == nil {
		last = &libraries{}
		t.folders = map[string]*packageFolder{}
	} else if changed, unsure = t.changed(looked); changed == nil && unsure == nil {
		return func(func(string)) map[string]bool { return nil }
	}
	start, folders, before := clock(), maps.Clone(t.folders), t.deps
	isNew := func(path string) bool { // in a folder that was listed at the look
		return folders[filepath.Dir(filepath.FromSlash(path))] != nil && !slices.ContainsFunc(looked, func(e entry) bool { return e.path == path })
	}
	var files []string
	for _, e := range l.found {
		files = append(files, e.path)
	}
	t.deps = deps{}
	read := t.deps.read
	find := sync.OnceValue(func() *libraries { return findLibraries(dir, files, read) })
	go func() {
		defer func() { recover() }() // it panics again below, where that ends no program
		find()
	}()

	return func(note func(path string)) (moved map[string]bool) {
		t.last = find()
		t.list(l)

		// A file can also have been saved since the look at it, before the search read it or
		// after. If it came or went, the next look has to notice that once more.
		sources := map[string]*importer{}
		for _, e := range looked {
			now, f := stat(e.path), t.sources[e.path]
			if now.size < 0 {
				sources[e.path] = &importer{entry: e}
			}
			if f != nil && now != e {
				if f := *f; slices.Contains(unsure, e.path) || f.changed(now) {
					changed = append(changed, e.path)
				}
			}
		}
		for _, e := range l.sources {
			f := t.sources[e.path]
			if f == nil {
				if isNew(e.path) {
					changed = append(changed, e.path)
					continue
				}
				// Saved during the search, it may have changed.
				f = &importer{entry: e, settled: e.mod < start.UnixNano() && settled(e.mod, start), known: !isImporter(e.path)}
			}
			sources[e.path] = f
		}
		t.sources = sources

		if slices.Equal(last.modules, t.last.modules) && slices.Equal(last.files, t.last.files) && slices.Equal(last.warnings, t.last.warnings) {
			return nil
		}
		before.changed(func(file string) { changed = append(changed, file) })
		if changed == nil {
			changed = unsure
		}
		for _, file := range changed {
			note(file)
		}
		moved = map[string]bool{}
		for _, file := range last.files {
			moved[file] = true
		}
		for _, file := range t.last.files {
			moved[file] = !moved[file]
		}
		return moved
	}
}

// changed returns the files whose change since the last search can give another
// answer. The unsure ones were last saved so shortly before that search that a save
// after it might not show.
func (t *libraryTracker) changed(sources []entry) (sure, unsure []string) {
	t.deps.changed(func(file string) { sure = append(sure, file) })
	listed := map[string]bool{}
	for _, e := range sources {
		listed[e.path] = true
		f := t.sources[e.path]
		saved := f == nil || f.entry != e
		known := f == nil || f.known
		// What was missing can be there at the next save of any file.
		retry := saved && len(t.last.warnings) > 0
		if f != nil && !f.changed(e) && !retry {
			continue
		}
		if saved || known {
			sure = append(sure, e.path)
		} else {
			unsure = append(unsure, e.path)
		}
	}
	for file := range t.sources {
		if !listed[file] {
			sure = append(sure, file)
		}
	}
	return sure, unsure
}

// watched returns what a program that watches files itself has to look at
// besides the content: the files of the libraries that can change, and go.mod
// and the files like it.
func (t *libraryTracker) watched() []string {
	var out []string
	for path, s := range t.deps {
		if s.read {
			out = append(out, path)
		}
	}
	for _, file := range t.last.files {
		file = filepath.FromSlash(file)
		if _, ok := slices.BinarySearch(t.last.folders, filepath.Dir(file)); ok {
			out = append(out, file)
		}
	}
	return sorted(out)
}
