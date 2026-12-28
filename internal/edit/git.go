package edit

import (
	"bytes"
	"crypto/sha1" // #nosec: git names what it stores with it
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Lost says why git could not bring back what is in the files now, for each one that this
// is true for: it is not in git, it has changes since the last commit or git add, or there
// is no repository. It only reads the files of git, and starts no program: a repository
// from others can name some that git would run.
func Lost(files []File) map[string]string {
	lost := map[string]string{}
	repositories := map[string]*repository{}
	for _, f := range files {
		if f.Created {
			continue
		}
		path, err := filepath.Abs(f.Path)
		if err == nil {
			path, err = filepath.EvalSymlinks(path) // git doesn't follow them
		}
		if err != nil {
			lost[f.Path] = err.Error()
			continue
		}
		top := RepositoryOf(filepath.Dir(path))
		if top == "" {
			lost[f.Path] = "it is not in a git repository"
			continue
		}
		r := repositories[top]
		if r == nil {
			r = openRepository(top)
			repositories[top] = r
		}
		name, err := filepath.Rel(top, path)
		if err != nil {
			lost[f.Path] = err.Error()
		} else if why := r.lost(filepath.ToSlash(name), f.Old); why != "" {
			lost[f.Path] = why
		}
	}
	return lost
}

// RepositoryOf returns the folder of a git repository that a folder is in, or "".
func RepositoryOf(folder string) string {
	for {
		if _, err := os.Lstat(filepath.Join(folder, ".git")); err == nil {
			return folder
		}
		parent := filepath.Dir(folder)
		if parent == folder {
			return ""
		}
		folder = parent
	}
}

// repository is a git repository with what it has of each file since the last commit or
// git add.
type repository struct {
	stored map[string]string // by the names of the files
	hash   func() hash.Hash
	err    error
}

func openRepository(top string) *repository {
	r := &repository{hash: sha1.New}
	folder := filepath.Join(top, ".git")
	if info, err := os.Stat(folder); err == nil && !info.IsDir() { // a worktree or a submodule
		text, err := os.ReadFile(folder)
		name, ok := strings.CutPrefix(strings.TrimSpace(string(text)), "gitdir: ")
		if err != nil || !ok {
			r.err = errors.Join(err, errors.New("its .git is no folder and names none"))
			return r
		}
		if folder = filepath.FromSlash(name); !filepath.IsAbs(folder) {
			folder = filepath.Join(top, folder)
		}
	}
	index, err := os.ReadFile(filepath.Join(folder, "index"))
	if errors.Is(err, fs.ErrNotExist) {
		return r // nothing was ever added
	}
	if err != nil {
		r.err = err
		return r
	}
	// The repository's config says which hash it has, but the last one in the file does too
	if len(index) > sha256.Size {
		if sum := sha256.Sum256(index[:len(index)-sha256.Size]); bytes.Equal(sum[:], index[len(index)-sha256.Size:]) {
			r.hash = sha256.New
		}
	}
	r.stored, r.err = readIndex(index, r.hash().Size())
	return r
}

func (r *repository) lost(name, text string) string {
	if r.err != nil {
		return "git's list of files can't be read: " + r.err.Error()
	}
	stored, ok := r.stored[name]
	switch {
	case !ok:
		return "it is not in git"
	case r.blob(text) == stored, r.blob(strings.ReplaceAll(text, "\r\n", "\n")) == stored: // core.autocrlf
		return ""
	}
	return "it has changes that are not in git"
}

// blob is the name that git gives to a text.
func (r *repository) blob(text string) string {
	h := r.hash()
	fmt.Fprintf(h, "blob %d\x00%s", len(text), text)
	return string(h.Sum(nil))
}

var errIndex = errors.New("it is not as expected")

// readIndex reads the file index of a repository, with the format that
// https://git-scm.com/docs/index-format describes. size is that of a hash.
func readIndex(b []byte, size int) (stored map[string]string, err error) {
	if len(b) < 12 || string(b[:4]) != "DIRC" {
		return nil, errIndex
	}
	version, count := binary.BigEndian.Uint32(b[4:]), binary.BigEndian.Uint32(b[8:])
	if version < 2 || version > 4 {
		return nil, fmt.Errorf("it has version %d", version)
	}
	stored = map[string]string{}
	b = b[12:]
	name := []byte{}
	for range count {
		const times = 40 // the bytes before the hash
		length := times + size + 2
		if len(b) < length+2 {
			return nil, errIndex
		}
		id := string(b[times : times+size])
		flags := binary.BigEndian.Uint16(b[times+size:])
		if flags&0x4000 != 0 {
			length += 2 // more flags
		}
		if version == 4 { // the name has only what differs from the one before
			cut, n := offset(b[length:])
			if n == 0 || cut > len(name) {
				return nil, errIndex
			}
			length += n
			name = name[:len(name)-cut]
		} else {
			name = name[:0]
		}
		end := bytes.IndexByte(b[length:], 0)
		if end < 0 {
			return nil, errIndex
		}
		name = append(name, b[length:length+end]...)
		length += end + 1
		if version < 4 { // up to seven more zeros
			length = (length + 7) / 8 * 8
		}
		if length > len(b) {
			return nil, errIndex
		}
		b = b[length:]
		if flags&0x3000 == 0 { // otherwise it is one side of a conflict
			stored[string(name)] = id
		}
	}
	return stored, nil
}

// offset reads a number with seven bits in each byte.
func offset(b []byte) (value, n int) {
	for i := 0; i < len(b) && i < 5; i++ {
		value = value<<7 | int(b[i]&0x7f)
		if b[i]&0x80 == 0 {
			return value, i + 1
		}
		value++
	}
	return 0, 0
}
