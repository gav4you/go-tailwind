package gotw

import (
	"hash/maphash"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gav4you/go-tailwind/tailwind"
)

// entry is a file as the file system lists it. Its size is -1 if there is
// none.
type entry struct {
	path      string
	size, mod int64
}

func stat(path string) entry {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return entry{path: path, size: -1}
	}
	return entry{path: path, size: st.Size(), mod: st.ModTime().UnixNano()}
}

// source is a file as it was last read.
type source struct {
	entry
	sum     uint64
	read    bool  // it could be read
	settled bool  // a later save must show in its time or size
	err     error // why its text could not be used
	rev     int   // the last update that found it
}

var seed = maphash.MakeSeed()

// refresh reads the file again if it may have changed since the last time,
// and reports whether its content did.
func (s *source) refresh(e entry) (data []byte, changed bool, err error) {
	if s.read && s.settled && s.entry == e {
		return nil, false, nil
	}
	now := time.Now()
	data, err = os.ReadFile(e.path)
	if err != nil {
		changed, s.read = s.read, false
		return nil, changed, err
	}
	sum := maphash.Bytes(seed, data)
	changed = !s.read || sum != s.sum
	s.entry, s.sum, s.read, s.settled = e, sum, true, settled(e.mod, now)
	return data, changed, nil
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

// read is os.ReadFile, and remembers the file, also if it cannot be read.
func (d deps) read(path string) ([]byte, error) {
	s := &source{}
	d[path] = s
	data, _, err := s.refresh(stat(path))
	return data, err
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

// found is what a search for the content files gave.
//
// The globs often take in folders that hold no content, such as node_modules,
// and it takes long to go through those. So in between two searches it is
// enough to look at the files found and at the times of the folders near
// them, which change when a file is added there.
type found struct {
	files   []string
	folders map[string]int64 // the times of the folders with content, those above them, and the ones in all of these
	took    time.Duration
}

func search(dir string, globs []string) (*found, error) {
	start := time.Now()
	f := &found{folders: map[string]int64{}}
	err := guard(func() (err error) {
		f.files, err = tailwind.GlobFiles(dir, globs)
		return err
	})
	if err != nil {
		return nil, err
	}
	add := func(folder string) bool {
		if _, ok := f.folders[folder]; ok {
			return false
		}
		mod := folderTime(folder)
		if !settled(mod, start) {
			mod = -1 // a file added since may not show, so search again
		}
		f.folders[folder] = mod
		return true
	}
	add(dir)
	for _, file := range f.files {
		folder := filepath.Dir(filepath.FromSlash(file))
		for add(folder) && strings.HasPrefix(folder, dir+string(filepath.Separator)) {
			folder = filepath.Dir(folder)
		}
	}
	for _, folder := range slices.Collect(maps.Keys(f.folders)) {
		list, _ := os.ReadDir(folder)
		for _, e := range list {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				add(filepath.Join(folder, e.Name()))
			}
		}
	}
	f.took = time.Since(start)
	return f, nil
}

// outdated reports whether a file or folder was added to one of the folders.
func (f *found) outdated() bool {
	for path, mod := range f.folders {
		if folderTime(path) != mod {
			return true
		}
	}
	return false
}

func folderTime(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.ModTime().UnixNano()
}
