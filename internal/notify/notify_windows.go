package notify

import (
	"strings"
	"sync"
	"syscall"
)

const (
	// maxFolders is how many folders outside of the tree a Listener listens to.
	maxFolders = 1024

	changes = syscall.FILE_NOTIFY_CHANGE_FILE_NAME | syscall.FILE_NOTIFY_CHANGE_DIR_NAME | syscall.FILE_NOTIFY_CHANGE_ATTRIBUTES |
		syscall.FILE_NOTIFY_CHANGE_SIZE | syscall.FILE_NOTIFY_CHANGE_LAST_WRITE
)

// system listens with ReadDirectoryChangesW, which tells about the names in a folder and
// about the files in it, and also about the folders in it if one wants that.
type system struct{ *opened }

type opened struct {
	sync.Mutex
	port    syscall.Handle     // where the messages come in
	folders map[string]*folder // what to listen to, by path
	numbers map[uint32]*folder // these, and closed ones that the system still has to let go
	last    uint32             // of the numbers
}

// folder is an open folder. Until the system lets go of it, it writes to overlapped and
// names whenever it wants, so it has to stay in opened.numbers.
type folder struct {
	overlapped syscall.Overlapped
	names      []byte // that changed. There is no use for them, but the system insists
	handle     syscall.Handle
	number     uint32
	tree       bool // with all that is in it
	closed     bool
}

// kept are Listeners that the system doesn't let go.
var kept struct {
	sync.Mutex
	list []*opened
}

func open() (system, bool) {
	port, err := syscall.CreateIoCompletionPort(syscall.InvalidHandle, 0, 0, 0)
	if err != nil {
		return system{}, false
	}
	return system{&opened{port: port, folders: map[string]*folder{}, numbers: map[uint32]*folder{}}}, true
}

func (l *Listener) listen() {
	wait, isClosed := uint32(syscall.INFINITE), false
	for {
		var size, number uint32
		var overlapped *syscall.Overlapped
		err := syscall.GetQueuedCompletionStatus(l.port, &size, &number, &overlapped, wait)
		l.Lock()
		f := l.numbers[number]
		switch {
		case err == nil && number == 0: // from Close
			for path := range l.folders {
				l.close(path)
			}
			isClosed, wait = true, 1000
		case overlapped == nil: // nothing came, but it has to
			kept.Lock()
			kept.list = append(kept.list, l.opened)
			kept.Unlock()
			l.Unlock()
			return
		case f == nil:
		case f.closed:
			delete(l.numbers, number)
		case err != nil || l.next(f) != nil: // the folder is gone, and stays until it is closed here
			delete(l.numbers, number)
			for path, other := range l.folders {
				if other == f {
					l.close(path)
				}
			}
		}
		if isClosed && len(l.numbers) == 0 {
			syscall.CloseHandle(l.port)
			l.Unlock()
			return
		}
		l.Unlock()
		if !isClosed {
			l.told()
		}
	}
}

// next asks for one more message about a folder.
func (o *opened) next(f *folder) error {
	return syscall.ReadDirectoryChanges(f.handle, &f.names[0], uint32(len(f.names)), f.tree, changes, nil, &f.overlapped, 0)
}

func (o *opened) close(path string) {
	f := o.folders[path]
	f.closed = true
	syscall.CloseHandle(f.handle) // which gives a last message
	delete(o.folders, path)
}

func (o *opened) open(path string, tree bool) error {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	const share = syscall.FILE_SHARE_READ | syscall.FILE_SHARE_WRITE | syscall.FILE_SHARE_DELETE
	handle, err := syscall.CreateFile(name, syscall.FILE_LIST_DIRECTORY, share, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return err
	}
	o.last++
	f := &folder{names: make([]byte, 4096), handle: handle, number: o.last, tree: tree}
	if _, err = syscall.CreateIoCompletionPort(handle, o.port, f.number, 0); err == nil {
		err = o.next(f)
	}
	if err != nil {
		syscall.CloseHandle(handle)
		return err
	}
	o.folders[path], o.numbers[f.number] = f, f
	return nil
}

// Follow says what to listen to from now on, in place of what was before. It reports
// whether the system tells about all of it, and whether anything of it is new. A change
// there before Follow returns can go by without a word.
func (s *system) Follow(f Files) (all, isNew bool) {
	s.Lock()
	defer s.Unlock()
	all = true
	wanted := map[string]bool{f.Tree: true}
	in := strings.TrimSuffix(f.Tree, `\`) + `\`
	for _, path := range f.Folders {
		path = nearest(path)
		if path == f.Tree || strings.HasPrefix(path, in) {
			continue
		}
		if len(wanted) <= maxFolders {
			wanted[path] = true
		} else if !wanted[path] {
			all = false
		}
	}
	for path := range s.folders {
		if !wanted[path] {
			s.close(path)
		}
	}
	for path := range wanted {
		if s.folders[path] != nil {
			continue
		}
		if err := s.open(path, path == f.Tree); err != nil {
			all = false
		} else {
			isNew = true
		}
	}
	return all, isNew
}

func (s *system) end() { syscall.PostQueuedCompletionStatus(s.port, 0, 0, nil) }
