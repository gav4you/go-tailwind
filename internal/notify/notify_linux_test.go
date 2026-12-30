package notify

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// TestFollowLimits: a Listener leaves room for other programs, and listens to the folder
// above what isn't a folder.
func TestFollowLimits(t *testing.T) {
	l, dir := listener(t), t.TempDir()
	defer l.Close()
	for n, want := range map[int]bool{maxFolders: true, maxFolders + 1: false} {
		if all, _ := l.Follow(Files{Folders: slices.Repeat([]string{dir}, n)}); all != want {
			t.Errorf("Follow listens to all of %d folders: %v, want %v", n, all, want)
		}
	}

	file := filepath.Join(dir, "a.html")
	write(t, file, "one")
	if all, _ := l.Follow(Files{Folders: []string{filepath.Join(file, "in")}}); !all {
		t.Error("Follow does not listen to the folder above a file")
	}
	for l.tells(100 * time.Millisecond) {
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if !l.tells(10 * time.Second) {
		t.Error("nothing was told about a file that was to be a folder, and is gone")
	}

	l.full = true // the system had no more numbers, and may have some for others now
	if all, isNew := l.Follow(Files{Folders: []string{dir}}); all || isNew || len(l.folders) > 0 {
		t.Errorf("after the system was full, Follow listens to all: %v, to something new: %v, to %d folders", all, isNew, len(l.folders))
	}
}
