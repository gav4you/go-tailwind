// Package modules reads public Go modules from pkg.go.dev and the Go module
// proxy: the list of their files, and only those files that are asked for.
package modules

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

var client = &http.Client{Timeout: time.Minute}

var errNotFound = errors.New("not found")

// Get reads an address, and tries again when the server is busy.
func Get(address string) ([]byte, error) {
	var data []byte
	err := retry(func() error {
		response, err := client.Get(address)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if data, err = io.ReadAll(response.Body); err != nil {
			return err
		}
		return checkStatus(address, response.StatusCode, data)
	})
	return data, err
}

func checkStatus(address string, status int, body []byte) error {
	switch status {
	case http.StatusOK, http.StatusPartialContent:
		return nil
	case http.StatusNotFound, http.StatusGone, http.StatusForbidden:
		// The module proxy also answers so while it is still fetching a module,
		// then without a reason.
		if reason := strings.TrimSpace(strings.TrimPrefix(string(body), "not found:")); reason != "" && reason != "temporarily unavailable" {
			return errNotFound
		}
	}
	return fmt.Errorf("%s: status %d", address, status)
}

func retry(try func() error) error {
	var err error
	for i := range 5 {
		time.Sleep(time.Duration(i*i) * 2 * time.Second)
		if err = try(); err == nil || errors.Is(err, errNotFound) {
			return err
		}
	}
	return err
}

// A Module is a version of a Go module, as the module proxy has it.
type Module struct {
	Path    string
	Version string
	Time    time.Time
	Files   []*zip.File
}

// Name gives the path of a file inside the module.
func (m *Module) Name(file *zip.File) string {
	return strings.TrimPrefix(file.Name, m.Path+"@"+m.Version+"/")
}

const proxy = "https://proxy.golang.org/"

// Open finds the module of a package and reads the list of its files.
func Open(packagePath string) (*Module, error) {
	data, err := Get("https://pkg.go.dev/v1/package/" + packagePath)
	if err != nil {
		return nil, err
	}
	var found struct{ ModulePath, Version string }
	if err := json.Unmarshal(data, &found); err != nil {
		return nil, err
	}
	return Load(found.ModulePath, found.Version)
}

// Newest finds the newest version of a module. It works for every public
// repository, also for one without Go code.
func Newest(path string) (*Module, error) {
	data, err := Get(proxy + escape(path) + "/@latest")
	if err != nil {
		return nil, err
	}
	var found struct{ Version string }
	if err := json.Unmarshal(data, &found); err != nil {
		return nil, err
	}
	return Load(path, found.Version)
}

// Load reads the list of the files in a version of a module.
func Load(path, version string) (*Module, error) {
	m := &Module{Path: path, Version: version}
	address := proxy + escape(m.Path) + "/@v/" + escape(m.Version)
	data, err := Get(address + ".info")
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, m); err != nil {
		return nil, err
	}
	archive, err := openRemote(address + ".zip")
	if err != nil {
		return nil, err
	}
	reader, err := zip.NewReader(archive, archive.size)
	if err != nil {
		return nil, err
	}
	m.Files = reader.File
	return m, nil
}

// escape writes a path the way the module proxy wants it, with !a for A.
func escape(path string) string {
	var b strings.Builder
	for _, r := range path {
		if unicode.IsUpper(r) {
			b.WriteByte('!')
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// A remoteFile reads a file on a web server in blocks, only those it needs. The
// end of the file, where a zip archive has its list of files, comes first.
type remoteFile struct {
	address string
	size    int64
	mu      sync.Mutex
	blocks  map[int64][]byte
	end     []byte
}

const blockSize = 256 << 10

func openRemote(address string) (*remoteFile, error) {
	f := &remoteFile{address: address, blocks: map[int64][]byte{}}
	var err error
	f.end, f.size, err = f.fetch("-" + strconv.Itoa(blockSize))
	return f, err
}

func (f *remoteFile) ReadAt(p []byte, offset int64) (int, error) {
	n := 0
	for n < len(p) {
		at := offset + int64(n)
		if at >= f.size {
			return n, io.EOF
		}
		if start := f.size - int64(len(f.end)); at >= start {
			n += copy(p[n:], f.end[at-start:])
			continue
		}
		block, err := f.block(at / blockSize)
		if err != nil {
			return n, err
		}
		n += copy(p[n:], block[at%blockSize:])
	}
	return n, nil
}

func (f *remoteFile) block(i int64) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if block, ok := f.blocks[i]; ok {
		return block, nil
	}
	last := min((i+1)*blockSize, f.size) - 1
	block, _, err := f.fetch(strconv.FormatInt(i*blockSize, 10) + "-" + strconv.FormatInt(last, 10))
	if err == nil && int64(len(block)) != last-i*blockSize+1 {
		err = io.ErrUnexpectedEOF
	}
	if err == nil {
		f.blocks[i] = block
	}
	return block, err
}

// fetch gets a part of the file, and the size of the whole.
func (f *remoteFile) fetch(part string) (data []byte, size int64, err error) {
	err = retry(func() error {
		request, err := http.NewRequest("GET", f.address, nil)
		if err != nil {
			return err
		}
		request.Header.Set("Range", "bytes="+part)
		response, err := client.Do(request)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if data, err = io.ReadAll(response.Body); err != nil {
			return err
		}
		if response.StatusCode != http.StatusPartialContent {
			// A file shorter than the part that was asked for comes whole.
			size = int64(len(data))
			return checkStatus(f.address, response.StatusCode, data)
		}
		_, total, _ := strings.Cut(response.Header.Get("Content-Range"), "/")
		size, err = strconv.ParseInt(total, 10, 64)
		return err
	})
	return data, size, err
}

// Read gives the first bytes of a file, limit at most.
func Read(file *zip.File, limit int64) string {
	r, err := file.Open()
	if err != nil {
		return ""
	}
	defer r.Close()
	data, _ := io.ReadAll(io.LimitReader(r, limit))
	return string(data)
}
