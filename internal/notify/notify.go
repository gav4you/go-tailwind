// Package notify has the system tell when files change, with nothing but the standard
// library: inotify on Linux, kqueue on macOS and the BSDs, change notifications on
// Windows.
//
// It only says that something changed, and not what. A program has to look at its files
// from time to time anyway: the system tells nothing about changes that another
// computer makes on a network drive, and little in some containers and in WSL.
package notify

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

// A Listener hears of changes to files. All but C is for one goroutine at a time.
type Listener struct {
	// C gets a value when something changed since the last value was taken.
	C    chan struct{}
	done chan struct{}
	system
}

type early struct{}

// Early opens the Listener that New returns for this context. A server has to call it
// before it listens on its port. When a program is killed, Linux ends first what the
// program opened last, and takes some 15 ms for a Listener. If the port has to wait for
// that, the next run of the program can find it taken.
func Early(ctx context.Context) context.Context { return context.WithValue(ctx, early{}, New(ctx)) }

// New returns nil if the system can't tell about changes.
func New(ctx context.Context) *Listener {
	if l, ok := ctx.Value(early{}).(*Listener); ok {
		return l
	}
	s, ok := open()
	if !ok {
		return nil
	}
	l := &Listener{make(chan struct{}, 1), make(chan struct{}), s}
	go func() {
		l.listen()
		close(l.done)
	}()
	return l
}

// Close ends the Listener. It can't be used any more then.
func (l *Listener) Close() {
	l.end()
	<-l.done
}

// Files are what a Listener listens to, as full paths. If they are too many for the
// system, it listens to the first ones.
type Files struct {
	// Tree is a folder with most of them in it. On Windows the Listener listens to all
	// that is in it, because a program that listens to a folder in it keeps others from
	// renaming that.
	Tree string
	// Folders are those to listen to. That is for the names in them and for the files in
	// them, but not for what is in the folders in them. One that isn't there counts from
	// when it comes.
	Folders []string
	// Files are the files in them that matter. When a program writes to another one, such
	// as a log, the Listener says nothing.
	Files []string
}

// nearest returns a folder, or the first one above it that is there: it can come in that.
func nearest(folder string) string {
	for folder != filepath.Dir(folder) {
		if info, err := os.Stat(folder); err == nil && info.IsDir() {
			break
		}
		folder = filepath.Dir(folder)
	}
	return folder
}

// told says that something changed, if it matters. More changes often follow at once, and
// are worth nothing more.
func (l *Listener) told(matters bool) {
	if matters {
		select {
		case l.C <- struct{}{}:
		default:
		}
	}
	time.Sleep(10 * time.Millisecond)
}
