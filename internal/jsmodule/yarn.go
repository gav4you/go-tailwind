package jsmodule

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file reads the packages of a project that has them from Yarn's Plug'n'Play. There
// is no node_modules then: the file .pnp.cjs says which package a name means, and most
// packages stay in zip files. It is a script for Node, but all of this is data in it.
// https://yarnpkg.com/advanced/pnp-spec describes both.

// plugAndPlay is what a .pnp.cjs says.
type plugAndPlay struct {
	versions map[locator]*yarnPackage
	users    []*yarnPackage // those whose files look for others
	fallback []any          // like yarnPackage.uses, for all of them
}

// locator is a version of a package, as Yarn names it. Both are empty for the project.
type locator struct{ name, reference string }

type yarnPackage struct {
	folder string
	uses   []any // pairs of a name and a reference, or of a name and a locator
}

// FromYarn returns the path of a module of a package, or of the package itself, for the
// files of dir: ~/.yarn/berry/cache/ui-npm-1.0.0-3b1f.zip/node_modules/ui/button.css. It
// can be read with [FromDisk] and [Stat]. The path is "" if Yarn has no such package for
// them. r is asked for each file that decides about this, also for those that are not there.
// So a build hears of a new version of the package. It can be nil.
func (r ReadFile) FromYarn(dir, name string) (path string) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	p, user := r.plugAndPlayOf(dir)
	if p == nil {
		return ""
	}
	pkg, sub := packageOf(name)
	for _, uses := range [][]any{user.uses, p.versions[locator{}].uses, p.fallback} {
		for _, use := range uses {
			if text(use, 0) != pkg {
				continue
			}
			found := locator{pkg, text(use, 1)}
			if other, ok := item(use, 1).([]any); ok { // it has another name there
				found = locator{text(other, 0), text(other, 1)}
			}
			if to := p.versions[found]; to != nil {
				return filepath.Join(to.folder, filepath.FromSlash(sub))
			}
		}
	}
	return ""
}

// lastProject is the folder of the .pnp.cjs that was used last.
var lastProject atomic.Value

// plugAndPlayOf returns the .pnp.cjs for the files of dir, and the package that dir is in. It
// returns nil if there is none.
func (r ReadFile) plugAndPlayOf(dir string) (*plugAndPlay, *yarnPackage) {
	starts := []string{dir}
	if strings.Contains(filepath.ToSlash(dir), ".zip/") {
		// All projects of a computer can share a folder for the zip files. So the project is
		// the one that asked for this package just before, or the one that go4wind runs in
		last, _ := lastProject.Load().(string)
		wd, _ := os.Getwd()
		starts = []string{last, dir, wd}
	}
	for _, start := range starts {
		for folder := start; start != ""; folder = filepath.Dir(folder) {
			// The second one is there if Yarn's option pnpEnableInlining is off
			for _, name := range []string{".pnp.cjs", ".pnp.data.json"} {
				file := filepath.Join(folder, name)
				if r != nil {
					if _, err := r(file); err != nil {
						break
					}
				}
				p := readPlugAndPlay(file)
				if p == nil {
					break
				}
				if user := p.packageOf(dir); user != nil {
					lastProject.Store(folder)
					return p, user
				}
			}
			if folder == filepath.Dir(folder) {
				break
			}
		}
	}
	return nil, nil
}

// packageOf returns the package that a folder is in, or nil. Of two in the same folder it is
// the later one, as in Yarn.
func (p *plugAndPlay) packageOf(dir string) (user *yarnPackage) {
	for _, pkg := range p.users {
		rest, isIn := strings.CutPrefix(dir, pkg.folder)
		if isIn && (rest == "" || os.IsPathSeparator(rest[0])) && (user == nil || len(pkg.folder) >= len(user.folder)) {
			user = pkg
		}
	}
	return user
}

var plugAndPlays memo[plugAndPlay]

// readPlugAndPlay reads a .pnp.cjs. It returns nil if there is none.
func readPlugAndPlay(file string) *plugAndPlay {
	return plugAndPlays.of(file, func(int64) *plugAndPlay {
		data, _ := FromDisk(file)
		if filepath.Ext(file) != ".json" {
			data = plugAndPlayData(data)
		}
		var state struct{ PackageRegistryData, FallbackPool []any }
		_ = json.NewDecoder(bytes.NewReader(data)).Decode(&state) // without the data there are no packages
		p := &plugAndPlay{versions: map[locator]*yarnPackage{{}: {}}, fallback: state.FallbackPool}
		for _, versions := range state.PackageRegistryData {
			list, _ := item(versions, 1).([]any)
			for _, version := range list {
				about, _ := item(version, 1).(map[string]any)
				folder, _ := about["packageLocation"].(string)
				if folder == "" {
					continue
				}
				uses, _ := about["packageDependencies"].([]any)
				pkg := &yarnPackage{native(path.Join(portable(filepath.Dir(file)), folder)), uses}
				p.versions[locator{text(versions, 0), text(version, 0)}] = pkg
				if about["discardFromLookup"] != true { // or it is a link to a folder of another project
					p.users = append(p.users, pkg)
				}
			}
		}
		return p
	})
}

// plugAndPlayData returns the JSON in the script. It starts with the name __info, and is in a
// string since Yarn 3.2.
func plugAndPlayData(script []byte) []byte {
	start := bytes.LastIndex(script[:max(0, bytes.Index(script, []byte(`"__info"`)))], []byte("'{"))
	if start < 0 {
		return nil
	}
	script = script[start+1:]
	var data bytes.Buffer
	for i := 0; i < len(script) && script[i] != '\''; i++ {
		if script[i] == '\\' {
			if i++; i < len(script) && (script[i] == '\n' || script[i] == '\r') {
				continue // the string goes on in the next line
			}
		}
		if i < len(script) {
			data.WriteByte(script[i])
		}
	}
	return data.Bytes()
}

// item returns a value of a list in JSON, or nil.
func item(list any, i int) any {
	if list, ok := list.([]any); ok && i < len(list) {
		return list[i]
	}
	return nil
}

// text returns a string of a list in JSON, or "".
func text(list any, i int) string {
	s, _ := item(list, i).(string)
	return s
}

// Stat is os.Stat, and also finds what [ReadFile.FromYarn] returns.
func Stat(path string) (fs.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		if f := openFromYarn(path); f != nil {
			defer f.Close()
			return f.Stat()
		}
	}
	return info, err
}

// ReadDir is os.ReadDir, and also lists the folders that [Stat] finds.
func ReadDir(dir string) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if f, ok := openFromYarn(dir).(fs.ReadDirFile); ok {
			defer f.Close()
			entries, err = f.ReadDir(-1)
			slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
		}
	}
	return entries, err
}

// readFromYarn reads what openFromYarn has opened.
func readFromYarn(f fs.File, path string) ([]byte, error) {
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, &fs.PathError{Op: "read", Path: path, Err: syscall.EISDIR}
	}
	return newStream(path, f)()
}

// openFromYarn opens a file or folder that is in a zip file or has a virtual path. It
// returns nil if there is none.
func openFromYarn(file string) fs.File {
	real := OnDisk(file)
	if real != file {
		if f, err := os.Open(real); err == nil {
			return f
		}
	}
	archive, inside, ok := strings.Cut(filepath.ToSlash(real), ".zip/")
	if !ok {
		return nil
	}
	if packed := readZip(filepath.FromSlash(archive + ".zip")); packed != nil {
		if f, err := packed.Open(path.Clean(inside)); err == nil {
			return f
		}
	}
	return nil
}

// virtualPath matches the path of a package that depends on what each project has beside
// it, such as a plugin on tailwindcss. So it has a path of its own for each of them:
// app/.yarn/__virtual__/ui-virtual-3b1f/1/packages/ui for app/packages/ui. The number says
// how far up that starts.
var virtualPath = lazyregexp.New(`^(.*?)/(?:__virtual__|\$\$virtual)/[^/]+/(\d+)(/.*)?$`)

// OnDisk returns the path that a virtual one of Yarn stands for. Others stay as they are.
func OnDisk(file string) string {
	if !strings.Contains(file, "virtual") {
		return file // to save time
	}
	p := portable(file)
	for m := virtualPath.FindStringSubmatch(p); m != nil; m = virtualPath.FindStringSubmatch(p) {
		up, err := strconv.Atoi(m[2])
		if err != nil || up > strings.Count(m[1], "/") {
			return file
		}
		p = path.Join(m[1], strings.Repeat("../", up), m[3])
	}
	if os.IsPathSeparator(file[len(file)-1]) {
		p += "/" // it means the names in a folder in go4wind
	}
	return native(p)
}

// portable returns a path as Yarn has it. A drive of Windows is a folder at the top there,
// so that a relative path can lead from a project to packages on another one: /C:/Users.
func portable(p string) string {
	if len(filepath.VolumeName(p)) == len("C:") {
		p = "/" + p
	}
	return filepath.ToSlash(p)
}

// native returns such a path as the system has it.
func native(p string) string {
	if filepath.VolumeName(strings.TrimPrefix(p, "/")) != "" {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

var zipFiles memo[zip.Reader]

// readZip reads the list of what is in a zip file. It returns nil if there is none.
func readZip(file string) *zip.Reader {
	return zipFiles.of(file, func(size int64) *zip.Reader {
		r, err := zip.NewReader(closedFile(file), size)
		if err != nil {
			return nil
		}
		return r
	})
}

// closedFile is a file that is open only while something is read from it. So Yarn can
// remove a package while go4wind watches the project.
type closedFile string

func (name closedFile) ReadAt(p []byte, offset int64) (int, error) {
	f, err := os.Open(string(name))
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return f.ReadAt(p, offset)
}

// memo has what was made of files, by path, as long as their size and time stay the same.
type memo[T any] struct{ files sync.Map }

type made[T any] struct {
	of   *T
	size int64
	mod  time.Time
}

// of returns what read makes of a file, or nil if there is none.
func (m *memo[T]) of(file string, read func(size int64) *T) *T {
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	if last, ok := m.files.Load(file); ok {
		if last := last.(made[T]); last.size == info.Size() && last.mod.Equal(info.ModTime()) {
			return last.of
		}
	}
	now := made[T]{read(info.Size()), info.Size(), info.ModTime()}
	m.files.Store(file, now)
	return now.of
}
