//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package notify

import (
	"maps"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
)

const (
	// maxOpen is how many files and folders a Listener keeps open.
	maxOpen = 8192

	changes = syscall.NOTE_WRITE | syscall.NOTE_EXTEND | syscall.NOTE_ATTRIB | syscall.NOTE_DELETE | syscall.NOTE_RENAME | syscall.NOTE_REVOKE
)

// system listens with kqueue, which tells about files and folders that are open: about a
// folder when a name comes or goes in it, and about a file when a program writes to it.
type system struct {
	queue int
	stop  int // the end of a pipe. Closing it ends listen
	*opened
}

// opened are the files and folders by their paths, and the other way round.
type opened struct {
	sync.Mutex
	numbers map[string]int
	paths   map[int]string
	folders map[int]bool
	full    bool // no more can be opened
}

func open() (system, bool) {
	queue, err := syscall.Kqueue()
	if err != nil {
		return system{}, false
	}
	syscall.CloseOnExec(queue)
	s := system{queue: queue, opened: &opened{numbers: map[string]int{}, paths: map[int]string{}, folders: map[int]bool{}}}
	var pipe [2]int
	if err := syscall.Pipe(pipe[:]); err != nil {
		syscall.Close(queue)
		return system{}, false
	}
	syscall.CloseOnExec(pipe[0])
	syscall.CloseOnExec(pipe[1])
	s.stop = pipe[1]
	if err := s.add(pipe[0], syscall.EVFILT_READ, 0); err != nil {
		syscall.Close(pipe[0])
		syscall.Close(pipe[1])
		syscall.Close(queue)
		return system{}, false
	}
	return s, true
}

func (s *system) add(number, filter int, about uint32) error {
	var k syscall.Kevent_t
	syscall.SetKevent(&k, number, filter, syscall.EV_ADD|syscall.EV_CLEAR)
	k.Fflags = about
	_, err := syscall.Kevent(s.queue, []syscall.Kevent_t{k}, nil, nil)
	return err
}

func (l *Listener) listen() {
	events := make([]syscall.Kevent_t, 64)
	for {
		n, err := syscall.Kevent(l.queue, nil, events, nil)
		if err == syscall.EINTR {
			continue
		}
		l.Lock()
		for _, e := range events[:max(n, 0)] {
			number := int(e.Ident)
			if path, ok := l.paths[number]; e.Filter == syscall.EVFILT_READ {
				syscall.Close(number)
				err = syscall.EBADF
			} else if ok { // or it was closed meanwhile
				l.check(path)
			}
		}
		if err != nil {
			for number := range l.paths {
				syscall.Close(number)
			}
			clear(l.numbers)
			clear(l.paths)
			syscall.Close(l.queue)
			l.Unlock()
			return
		}
		l.Unlock()
		l.told(true)
	}
}

// check closes a file or folder if its path leads to another one now, and all in it. When
// something came or went in a folder, that can be so for each that is in it.
func (o *opened) check(path string) {
	var gone []string
	if !o.isAt(path) {
		gone = append(gone, path)
	} else if o.folders[o.numbers[path]] {
		for other := range o.numbers {
			if other != path && filepath.Dir(other) == path && !o.isAt(other) {
				gone = append(gone, other)
			}
		}
	}
	for _, path := range gone {
		in := strings.TrimSuffix(path, "/") + "/"
		for other := range maps.Clone(o.numbers) {
			if other == path || strings.HasPrefix(other, in) {
				o.close(other)
			}
		}
	}
}

// isAt reports whether what is open for a path is still there.
func (o *opened) isAt(path string) bool {
	var is, was syscall.Stat_t
	return syscall.Stat(path, &is) == nil && syscall.Fstat(o.numbers[path], &was) == nil && is.Dev == was.Dev && is.Ino == was.Ino
}

func (o *opened) close(path string) {
	number := o.numbers[path]
	syscall.Close(number) // which takes it out of the queue
	delete(o.numbers, path)
	delete(o.paths, number)
	delete(o.folders, number)
}

// Follow says what to listen to from now on, in place of what was before. It reports
// whether the system tells about all of it, and whether anything of it is new. A change
// there before Follow returns can go by without a word.
func (s *system) Follow(f Files) (all, isNew bool) {
	s.Lock()
	defer s.Unlock()
	if s.full {
		return false, false
	}
	all = true
	most := maxOpen
	var r syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &r); err == nil {
		most = int(min(uint64(r.Cur)/2, maxOpen))
	}
	folders, wanted := map[string]bool{}, map[string]bool{}
	want := func(path string) {
		if len(wanted) < most {
			wanted[path] = true
		} else if !wanted[path] {
			all = false
		}
	}
	for _, path := range f.Folders {
		if _, ok := s.numbers[path]; !ok {
			path = nearest(path)
		}
		folders[path] = true
		want(path)
	}
	for _, path := range f.Files {
		want(path)
	}
	for path := range maps.Clone(s.numbers) {
		if !wanted[path] {
			s.close(path)
		}
	}
	for path := range wanted {
		if _, ok := s.numbers[path]; ok {
			continue
		}
		switch err := s.open(path, folders[path]); err {
		case nil:
			isNew = true
		case syscall.ENOENT: // and then it can only come in a folder that is open
		case syscall.EMFILE, syscall.ENFILE: // other parts of the program, or other programs, need some
			for path := range maps.Clone(s.numbers) {
				s.close(path)
			}
			s.full = true
			return false, false
		default:
			all = false
		}
	}
	return all, isNew
}

func (s *system) open(path string, isFolder bool) error {
	flags := syscall.O_RDONLY | syscall.O_NONBLOCK | syscall.O_CLOEXEC
	if runtime.GOOS == "darwin" {
		flags |= 0x8000 // O_EVTONLY: the drive can be taken out all the same
	}
	number, err := syscall.Open(path, flags, 0)
	if err != nil {
		return err
	}
	if err := s.add(number, syscall.EVFILT_VNODE, changes); err != nil {
		syscall.Close(number)
		return err
	}
	s.numbers[path], s.paths[number] = number, path
	if isFolder {
		s.folders[number] = true
	}
	return nil
}

func (s *system) end() { syscall.Close(s.stop) }
