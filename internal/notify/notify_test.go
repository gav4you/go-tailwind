package notify

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

// listener starts a Listener, or skips the test on a system that can't tell about changes.
func listener(t *testing.T) *Listener {
	t.Helper()
	ctx := Early(t.Context())
	l := New(ctx)
	if l != New(ctx) {
		t.Fatal("New does not return the Listener that Early opened")
	}
	if l == nil {
		if slices.Contains([]string{"linux", "windows", "darwin", "freebsd", "netbsd", "openbsd", "dragonfly"}, runtime.GOOS) {
			t.Fatal("the system should tell about changes, and New returned nil")
		}
		t.Skip("nothing tells about changes on " + runtime.GOOS)
	}
	return l
}

// tells reports whether something is told within this time.
func (l *Listener) tells(d time.Duration) bool {
	select {
	case <-l.C:
		return true
	case <-time.After(d):
		return false
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestListener(t *testing.T) {
	t.Run("in the tree", func(t *testing.T) { testListener(t, true) })
	t.Run("outside of the tree", func(t *testing.T) { testListener(t, false) })
}

func testListener(t *testing.T, inTree bool) {
	t.Parallel()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	far, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pages, page, other := filepath.Join(dir, "web", "pages"), filepath.Join(dir, "web", "pages", "a.html"), filepath.Join(far, "b.html")
	logs := []string{filepath.Join(dir, "a.html"), filepath.Join(pages, "a.log"), filepath.Join(far, "b.log")}
	if err := os.MkdirAll(pages, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range append(logs, page, other) {
		write(t, path, "one")
	}

	l := listener(t)
	defer l.Close()
	files := Files{Tree: far, Folders: []string{dir, filepath.Join(dir, "web"), pages, far, filepath.Join(dir, "later", "on")}, Files: []string{page, other}}
	if inTree {
		files.Tree = dir
	}
	follow := func(news bool) {
		t.Helper()
		if all, isNew := l.Follow(files); !all || isNew != news {
			t.Fatalf("Follow listens to all: %v, to something new: %v, want true, %v", all, isNew, news)
		}
	}
	// each waits until all is told that others did, and then for what change does
	each := func(name string, change func() error) {
		t.Helper()
		for l.tells(100 * time.Millisecond) {
		}
		if err := change(); err != nil {
			t.Fatal(err)
		}
		if !l.tells(10 * time.Second) {
			t.Errorf("nothing was told about %s", name)
		}
	}
	into := func(path, text string) func() error {
		return func() error { return os.WriteFile(path, []byte(text), 0o644) }
	}
	follow(true)
	follow(false)

	for l.tells(100 * time.Millisecond) {
	}
	for _, path := range logs {
		write(t, path, "two")
	}
	if l.tells(300 * time.Millisecond) {
		t.Error("something was told about files that don't matter")
	}

	each("a file with another text", into(page, "two"))
	each("the same in another folder", into(other, "two"))
	each("a longer text at the end of a file", func() error {
		f, err := os.OpenFile(page, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = f.WriteString(" and three")
		return err
	})
	each("a new file", into(filepath.Join(pages, "new.html"), "new"))
	each("a file that is put in the place of another", func() error {
		return os.Rename(filepath.Join(pages, "new.html"), page)
	})
	l.Follow(files)
	each("an edit of it", into(page, "four"))
	each("a file with another time", func() error { return os.Chtimes(page, time.Now(), time.Now().Add(time.Hour)) })
	each("a file that is gone", func() error { return os.Remove(page) })
	each("a file that is back", into(page, "five"))

	// The folder later/on isn't there yet
	each("a folder that comes", func() error { return os.Mkdir(filepath.Join(dir, "later"), 0o755) })
	l.Follow(files)
	each("another in it", func() error { return os.Mkdir(filepath.Join(dir, "later", "on"), 0o755) })
	l.Follow(files)
	each("a file there", into(filepath.Join(dir, "later", "on", "c.html"), "one"))

	// Another folder with the same name. On Windows a folder keeps its name while a program
	// listens to one in it, unless that is for the tree.
	if inTree || runtime.GOOS != "windows" {
		each("a folder with another name", func() error {
			return os.Rename(filepath.Join(dir, "web"), filepath.Join(dir, "old"))
		})
		if err := os.MkdirAll(pages, 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, page, "one")
		for l.tells(100 * time.Millisecond) {
		}
		l.Follow(files)
		each("a file in the folder that has its name now", into(page, "two"))
	}

	// What nobody wants any more
	files = Files{Tree: files.Tree, Folders: files.Folders[:1]}
	last := other
	if !inTree {
		last = page
	}
	follow(false)
	for l.tells(100 * time.Millisecond) {
	}
	write(t, last, "three")
	if l.tells(300 * time.Millisecond) {
		t.Error("something was told about a folder that nobody listens to any more")
	}
}

// TestListenerClose checks that nothing is left of a Listener.
func TestListenerClose(t *testing.T) {
	listener(t).Close()
	before := runtime.NumGoroutine()
	dir := t.TempDir()
	for range 20 {
		l := listener(t)
		if all, _ := l.Follow(Files{Tree: dir, Folders: []string{dir}}); !all {
			t.Fatal("does not listen to the folder")
		}
		write(t, filepath.Join(dir, "a.html"), "one")
		l.Close()
		select {
		case <-l.done:
		default:
			t.Fatal("Close returns before all has ended")
		}
	}
	for start := time.Now(); runtime.NumGoroutine() > before; time.Sleep(time.Millisecond) {
		if time.Since(start) > 5*time.Second {
			t.Fatalf("%d goroutines, and %d after 20 Listeners were closed", before, runtime.NumGoroutine())
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Error(err)
	}
}
