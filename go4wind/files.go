package go4wind

import (
	"hash/maphash"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/workers"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// entry is a file as the file system lists it. Its size is less than 0 if there
// is none.
type entry struct {
	path      string
	size, mod int64
}

// The size of an entry that is not there, or where a folder is in place of a file.
const (
	notThere   = -1
	otherThing = -2
)

// Tests replace these, to save a file at a certain moment and to stop the
// clock.
var (
	stat  = statFile
	clock = time.Now
)

func statFile(path string) entry {
	st, err := jsmodule.Stat(path)
	if err != nil {
		return entry{path: path, size: notThere}
	}
	if st.IsDir() != endsInSlash(path) {
		return entry{path: path, size: otherThing}
	}
	if st.IsDir() {
		return entry{path: path, size: 1, mod: st.ModTime().UnixNano()} // not every system has a size for it
	}
	return entry{path: path, size: st.Size(), mod: st.ModTime().UnixNano()}
}

// statAll does it for many files, several at a time. Files that are not there are left out.
func statAll(paths []string) []entry {
	entries := make([]entry, len(paths))
	const some = 100 // for one goroutine
	workers.Each((len(paths)+some-1)/some, func(part int) {
		for i := part * some; i < min((part+1)*some, len(paths)); i++ {
			entries[i] = stat(paths[i])
		}
	})
	return slices.DeleteFunc(entries, func(e entry) bool { return e.size < 0 })
}

// endsInSlash reports whether a path means the names in a folder. The reader of configs
// asks for a folder with a slash at the end when a plugin lists it.
func endsInSlash(path string) bool { return path != "" && os.IsPathSeparator(path[len(path)-1]) }

// readNames lists what is in a folder, as the content that it has for refresh.
func readNames(folder string) (names []byte, err error) {
	entries, err := jsmodule.ReadDir(folder)
	for _, e := range entries {
		names = append(append(names, e.Name()...), 0)
	}
	return names, err
}

// source is a file as it was last read.
type source struct {
	entry
	sum     uint64
	read    bool  // it could be read
	settled bool  // a later save must show in its time or size
	err     error // why its text could not be used
	rev     int   // the last update that found it
	loads3  bool  // it is a page that loads Tailwind 3 in the browser
}

var seed = maphash.MakeSeed()

// same reports whether the file cannot have changed since the last time.
func (s *source) same(e entry) bool { return s.read && s.settled && s.entry == e }

// refresh reads the file again if it may have changed since the last time,
// and reports whether its content did.
func (s *source) refresh(e entry) (data []byte, changed bool, err error) {
	if s.same(e) {
		return nil, false, nil
	}
	now, read := clock(), jsmodule.FromDisk
	if endsInSlash(e.path) {
		read = readNames
	}
	data, err = read(e.path)
	if err != nil {
		changed = s.read || s.size+e.size == notThere+otherThing // a folder has come or gone
		s.read, s.entry = false, e
		return nil, changed, err
	}
	sum := maphash.Bytes(seed, data)
	changed = !s.read || sum != s.sum
	s.entry, s.sum, s.read, s.settled = e, sum, true, settled(e.mod, now)
	return data, changed, nil
}

// isForServer reports whether a dev server should watch the file, which a build has read.
// That is not so for packages, nor for the list that Yarn has of them.
func (s *source) isForServer(path string) bool {
	return s.read && !endsInSlash(path) && !strings.Contains(filepath.ToSlash(path), "/node_modules/") && !strings.HasPrefix(filepath.Base(path), ".pnp.")
}

// settled reports whether a file last written at mod and read at now gets a
// different time when it is written again. File systems keep times in steps,
// and two saves within one step can look the same. Whole seconds hint at
// steps of one or two seconds (FAT, HFS+). Others are well under 0.1 s.
func settled(mod int64, now time.Time) bool {
	step := 100 * time.Millisecond
	if mod%int64(time.Second) == 0 {
		step = 2 * time.Second
	}
	return now.Sub(time.Unix(0, mod)).Abs() > step
}

// deps are the files that something was read from, by path.
type deps map[string]*source

// read reads a file, and remembers it, also if it cannot be read.
func (d deps) read(path string) ([]byte, error) {
	s := &source{}
	d[path] = s
	data, _, err := s.refresh(stat(path))
	if err == nil && endsInSlash(path) {
		return nil, &fs.PathError{Op: "read", Path: path, Err: syscall.EISDIR}
	}
	return data, err
}

// clone returns a copy, which can find out about other changes.
func (d deps) clone() deps {
	c := make(deps, len(d))
	for path, s := range d {
		own := *s
		c[path] = &own
	}
	return c
}

// has reports whether a file is one of these, also when they have it by another
// path: Tailwind 4 finds files by their real paths.
func (d deps) has(path string) bool {
	if d[path] != nil {
		return true
	}
	file, err := os.Stat(path)
	if err != nil {
		return false
	}
	for other := range d {
		if info, err := os.Stat(other); err == nil && os.SameFile(info, file) {
			return true
		}
	}
	return false
}

// changed calls note for each file that is no longer as it was read, and
// reports whether there is one.
func (d deps) changed(note func(path string)) bool {
	any := false
	for path, s := range d {
		if _, changed, _ := s.refresh(stat(path)); changed {
			note(path)
			any = true
		}
	}
	return any
}

// isOld reports whether one of the files is no longer as it was read. Unlike
// changed, it says so again until they are read again.
func (d deps) isOld() bool {
	for path, s := range d {
		now := *s
		if _, changed, _ := now.refresh(stat(path)); changed {
			return true
		}
	}
	return false
}

// sums returns the checksums of the files, 0 for one that could not be read.
func (d deps) sums() map[string]uint64 {
	sums := map[string]uint64{}
	for path, s := range d {
		sums[path] = s.sum
	}
	return sums
}

// found is what a search for the content files gave.
//
// The globs often take in folders that hold no content, such as node_modules,
// and it takes long to go through those. So in between two searches Watch
// looks at the files found, at the folders near them and at the ignore files,
// and searches again when there is something new in one.
type found struct {
	files   []string           // some may be gone
	missed  map[string]bool    // those that the last search did not find, and whether they were there
	ignore  deps               // the ignore files, such as .gitignore, as the search read them
	folders map[string]*folder // with content, above those, and in all of these; nil if they were not listed
	scan    *scanner.Search    // the same as Tailwind 4's scanner has it, or nil if it did not search
	took    time.Duration
}

// A finder finds the content files. It says which ignore files it read, and has the scan if
// it is Tailwind 4's.
type finder func() (*found, error)

// folder is a folder as it was last listed. It is not changed afterwards.
type folder struct {
	mod   int64           // its time, or -1 to list it again
	names map[string]bool // what is or was in it: true for a folder
}

// search finds the content files.
func search(find finder) (f *found, err error) {
	start := time.Now()
	err = guard(func() (err error) {
		f, err = find()
		return err
	})
	if err != nil {
		f = &found{}
	}
	f.took = time.Since(start)
	return f, err
}

// again searches again for Watch, and lists the folders near the files. It
// keeps files that are gone and names of others: many editors take a file
// away before they save it, or put another one next to it each time, and
// these are not news when they come back. A file that is there although two
// searches did not find it is not content any more: it is in .gitignore now.
func (f *found) again(dir string, find finder) (*found, error) {
	now := &found{folders: map[string]*folder{}}
	maps.Copy(now.folders, f.folders)
	now.hasNews()
	rules := f.ignore.sums()
	for {
		s, err := search(find)
		if err != nil {
			return nil, err
		}
		now.files, now.missed, now.ignore, now.scan = s.files, map[string]bool{}, s.ignore, s.scan
		if sums := s.ignore.sums(); !maps.Equal(sums, rules) {
			// A file that comes back can be content now, although it was not
			// when its name was new.
			rules, now.folders = sums, map[string]*folder{}
		}
		for _, file := range f.files {
			if _, isFound := slices.BinarySearch(s.files, file); isFound {
				continue
			}
			isThere := stat(file).size >= 0
			if isThere && f.missed[file] {
				continue
			}
			now.files = append(now.files, file)
			now.missed[file] = isThere
		}
		slices.Sort(now.files)
		now.took = s.took
		// A file added after the search is news only if its folder was listed
		// before the search.
		if !now.addFolders(dir) {
			return now, nil
		}
	}
}

// isOld reports whether another search could find other files: something is
// new in a folder, an ignore file is not as it was, or a file is there that the
// last search did not find.
func (f *found) isOld() bool {
	old := f.hasNews() || f.ignore.isOld()
	for file := range f.missed {
		old = old || stat(file).size >= 0
	}
	return old
}

// namesChanged reports whether a name can have come or gone since the search, which began
// at that time, in one of the folders that it went through.
func (f *found) namesChanged(since time.Time) bool {
	for path := range f.scan.Folders() {
		st, err := os.Stat(path)
		if err != nil || st.ModTime().After(since) || !settled(st.ModTime().UnixNano(), since) {
			return true
		}
	}
	return false
}

// hasNews lists the folders again and reports whether there is anything in
// them that was not there before.
func (f *found) hasNews() bool {
	news := false
	for path, last := range f.folders {
		now, isNew := last.list(path)
		f.folders[path] = now
		news = news || isNew
	}
	return news
}

// addFolders lists the folders near the files that are not listed yet, and
// reports whether there are any.
func (f *found) addFolders(dir string) bool {
	near := map[string]bool{}
	mark := func(path string) {
		for !near[path] {
			near[path] = true
			if strings.HasPrefix(path, dir+string(filepath.Separator)) {
				path = filepath.Dir(path)
			}
		}
	}
	mark(dir)
	for _, file := range f.files {
		mark(filepath.Dir(filepath.FromSlash(file)))
	}
	before := len(f.folders)
	add := func(path string) *folder {
		if f.folders[path] == nil {
			f.folders[path], _ = (&folder{mod: -1}).list(path)
		}
		return f.folders[path]
	}
	for path := range near {
		for name, isFolder := range add(path).names {
			if isFolder && !strings.HasPrefix(name, ".") {
				add(filepath.Join(path, name))
			}
		}
	}
	return len(f.folders) > before
}

// list returns the folder as it is now, and whether there is anything in it
// that was not there before.
func (d *folder) list(path string) (now *folder, isNew bool) {
	start := clock()
	mod := int64(0)
	if st, err := os.Stat(path); err == nil {
		mod = st.ModTime().UnixNano()
	}
	if mod == d.mod {
		return d, false
	}
	now = &folder{mod, map[string]bool{}}
	maps.Copy(now.names, d.names)
	entries, _ := os.ReadDir(path)
	for _, e := range entries {
		if _, ok := now.names[e.Name()]; !ok {
			now.names[e.Name()] = e.IsDir()
			isNew = true
		}
	}
	if !settled(mod, start) {
		now.mod = -1
	}
	return now, isNew
}
