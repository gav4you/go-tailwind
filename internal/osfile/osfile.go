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

// Reader returns what to read files with when a user can set a function that
// takes the place of os.ReadFile: Read if that is nil. Otherwise it is read,
// which often calls os.ReadFile, so on NetBSD folders are kept from it.
func Reader(read func(path string) ([]byte, error)) func(path string) ([]byte, error) {
	if read == nil {
		return Read
	}
	if runtime.GOOS != "netbsd" {
		return read
	}
	return func(path string) ([]byte, error) {
		if st, err := os.Stat(path); err == nil && st.IsDir() {
			return Read(path)
		}
		return read(path)
	}
}
