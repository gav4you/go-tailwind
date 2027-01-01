package notify

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
)

const (
	// maxFolders is how many folders a Listener listens to. Older systems have 8,192 for
	// all programs of a person, and editors need some of them.
	maxFolders = 4096

	writes  = syscall.IN_MODIFY | syscall.IN_CLOSE_WRITE | syscall.IN_ATTRIB
	changes = writes | syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_MOVE | syscall.IN_DELETE_SELF | syscall.IN_MOVE_SELF | syscall.IN_ONLYDIR
)

// system listens with inotify, which tells about the names in a folder and about the files
// in it. It has a number for each folder, and not for its path: a folder that was moved
// keeps its number.
type system struct {
	inotify *os.File
	fd      int
	folders map[int]bool
	files   *atomic.Pointer[map[file]bool] // those that matter
	full    bool                           // the system had no more numbers
}

type file struct {
	folder int
	name   string
}

func open() (system, bool) {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return system{}, false
	}
	s := system{inotify: os.NewFile(uintptr(fd), "inotify"), fd: fd, files: &atomic.Pointer[map[file]bool]{}}
	s.files.Store(&map[file]bool{})
	return s, true
}

func (l *Listener) listen() {
	buf := make([]byte, 64<<10)
	for {
		n, err := l.inotify.Read(buf)
		if err != nil {
			return
		}
		l.told(l.matters(buf[:n]))
	}
}

// matters reports whether one of these messages says more than that a program has written to
// a file that doesn't matter.
func (s *system) matters(messages []byte) bool {
	files, number := *s.files.Load(), binary.NativeEndian.Uint32
	for len(messages) >= syscall.SizeofInotifyEvent {
		folder, what, end := int(int32(number(messages))), number(messages[4:]), syscall.SizeofInotifyEvent+int(number(messages[12:]))
		name, _, _ := bytes.Cut(messages[syscall.SizeofInotifyEvent:end], []byte{0})
		if what&^writes != 0 || len(name) == 0 || files[file{folder, string(name)}] {
			return true
		}
		messages = messages[end:]
	}
	return false
}

// Follow says what to listen to from now on, in place of what was before. It reports
// whether the system tells about all of it, and whether anything of it is new. A change
// there before Follow returns can go by without a word.
func (s *system) Follow(f Files) (all, isNew bool) {
	all = true
	folders, numbers := map[int]bool{}, map[string]int{}
	for i, folder := range f.Folders {
		if i == maxFolders || s.full {
			all = false
			break
		}
		n, err := syscall.InotifyAddWatch(s.fd, folder, changes)
		if err == syscall.ENOENT || err == syscall.ENOTDIR {
			n, err = syscall.InotifyAddWatch(s.fd, nearest(folder), changes)
		}
		if err != nil {
			all, s.full = false, err == syscall.ENOSPC
			continue
		}
		folders[n], numbers[folder] = true, n
		isNew = isNew || !s.folders[n]
	}
	files, before := map[file]bool{}, *s.files.Load()
	for _, path := range f.Files {
		if n, ok := numbers[filepath.Dir(path)]; ok {
			is := file{n, filepath.Base(path)}
			files[is] = true
			isNew = isNew || !before[is]
		}
	}
	s.files.Store(&files)
	if s.full {
		folders, isNew = nil, false // other programs need theirs
	}
	for n := range s.folders {
		if !folders[n] {
			syscall.InotifyRmWatch(s.fd, uint32(n))
		}
	}
	s.folders = folders
	return all, isNew
}

func (s *system) end() { s.inotify.Close() }
