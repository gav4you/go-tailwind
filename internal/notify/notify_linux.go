package notify

import (
	"os"
	"syscall"
)

const (
	// maxFolders is how many folders a Listener listens to. Older systems have 8,192 for
	// all programs of a person, and editors need some of them.
	maxFolders = 4096

	changes = syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_MOVE | syscall.IN_MODIFY | syscall.IN_CLOSE_WRITE |
		syscall.IN_ATTRIB | syscall.IN_DELETE_SELF | syscall.IN_MOVE_SELF | syscall.IN_ONLYDIR
)

// system listens with inotify, which tells about the names in a folder and about the files
// in it. It has a number for each folder, and not for its path: a folder that was moved
// keeps its number.
type system struct {
	inotify *os.File
	fd      int
	folders map[int]bool
	full    bool // the system had no more numbers
}

func open() (system, bool) {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return system{}, false
	}
	return system{inotify: os.NewFile(uintptr(fd), "inotify"), fd: fd}, true
}

func (l *Listener) listen() {
	buf := make([]byte, 64<<10)
	for {
		if _, err := l.inotify.Read(buf); err != nil {
			return
		}
		l.told()
	}
}

// Follow says what to listen to from now on, in place of what was before. It reports
// whether the system tells about all of it, and whether anything of it is new. A change
// there before Follow returns can go by without a word.
func (s *system) Follow(f Files) (all, isNew bool) {
	all = true
	folders := map[int]bool{}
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
		folders[n] = true
		isNew = isNew || !s.folders[n]
	}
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
