// Package osfile reads files in the same way on every system.
package osfile

import (
	"io/fs"
	"os"
	"runtime"
	"syscall"
)

// Read is os.ReadFile, but for a folder it is an error on every system. On
// NetBSD os.ReadFile returns the bytes in which the disk keeps the folder.
func Read(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err == nil && runtime.GOOS == "netbsd" {
		if st, err := os.Stat(path); err == nil && st.IsDir() {
			return nil, &fs.PathError{Op: "read", Path: path, Err: syscall.EISDIR}
		}
	}
	return b, err
}
