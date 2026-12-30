package go4wind

// Files of Go modules in a stylesheet for Tailwind 4. A library can have a stylesheet
// that its components need, for example with their colours. The folder it is in depends
// on the version of the library and on the computer. So the guides of such libraries
// have a script that asks the go command for the folder and writes a stylesheet with
// it. Here a stylesheet names the file by its path in Go, as Go code names a package:
//
//	@import "github.com/acme/ui/css/theme.css";
//	@source "github.com/acme/ui/views";
//
// For Tailwind the first is an npm package, and the second a folder next to the
// stylesheet. What is there goes first, so nothing changes for a project that Tailwind
// can build.

import (
	"cmp"
	"errors"
	"fmt"
	"hash/maphash"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gav4you/go4wind/internal/goenv"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// goFiles finds files by their paths in Go, in the modules of a project.
type goFiles struct {
	folders []string          // the go.mod that counts is in one of these or above it
	read    jsmodule.ReadFile // is called with it, and with what else says where modules are
	noGo    bool              // the go command must not be started
}

// goFiles is for the stylesheets of a project, of which the main one is in a folder.
func (o Options) goFiles(folder string, read jsmodule.ReadFile) *goFiles {
	return &goFiles{[]string{folder, o.Dir}, read, o.NoLibraries}
}

// find looks for a file or a folder with a path in Go. has reports whether it is in a
// folder, by what is left of the path there. When it is nowhere, the error says why, and
// folder is that of the module where it should be. There is no error if the path is
// rather the name of an npm package.
//
// The nearest go.mod decides, or one above it if that one names no such module: some
// projects have one in the folder of the front end, to keep the go command out of it.
func (g *goFiles) find(path string, has func(folder, rest string) bool) (folder, rest string, err error) {
	var roots []string // the folders with a go.mod
	for _, dir := range g.folders {
		if abs, err := filepath.Abs(dir); err == nil {
			dir = realPath(abs)
		}
		for {
			root := readUpwards(dir, "go.mod", g.read)
			if root == "" || slices.Contains(roots, root) {
				break
			}
			roots = append(roots, root)
			vendor := g.vendor(root)
			if vendor != "" && has(vendor, path) {
				return vendor, path, nil
			}
			modules, why := g.modules(root, path)
			for _, m := range modules {
				if rest := m.rest(path); has(m.Dir, rest) {
					return m.Dir, rest, nil
				}
			}
			if len(modules) > 0 {
				m := modules[0]
				rest := m.rest(path)
				return m.Dir, rest, fmt.Errorf("there is no %s in %s, the folder of the module %s", cmp.Or(rest, "index.css"), m.Dir, m.Path)
			}
			if why != nil && vendor != "" {
				why = fmt.Errorf("go mod vendor copies only the folders of packages that are imported, and %w", why)
			}
			err = cmp.Or(err, why)
			dir = filepath.Dir(root)
		}
	}
	switch {
	case !isGoPath(path):
		err = nil
	case err != nil:
	case len(roots) == 0:
		err = errors.New("there is no go.mod to find its module with")
	default:
		for i := range roots {
			roots[i] = filepath.Join(roots[i], "go.mod")
		}
		err = fmt.Errorf("no module in %s has such a path. Add it with go get", enumerate(roots))
	}
	return "", "", err
}

// vendor returns the folder with copies of what a project uses of its modules, or "".
func (g *goFiles) vendor(root string) string {
	if work := readUpwards(root, "go.work", g.read); work != "" && goenv.Settings()("GOWORK") != "off" {
		root = work
	}
	vendor := filepath.Join(root, "vendor")
	if _, err := g.read(filepath.Join(vendor, "modules.txt")); err != nil {
		return ""
	}
	return vendor
}

// rest returns what is left of a path in Go in the folder of the module.
func (m *goModule) rest(path string) string { return strings.TrimPrefix(path[len(m.Path):], "/") }

// modules returns the modules in which something with a path in Go can be, going by the
// go.mod in the folder root. The one with the longest path is the first, as for the go
// command.
func (g *goFiles) modules(root, path string) (modules []*goModule, err error) {
	var state maphash.Hash
	state.SetSeed(seed)
	a, _ := readGoApp(root, root, func(name string) ([]byte, error) {
		text, err := g.read(name)
		fmt.Fprintf(&state, "%s\n%v %d\n%s", name, err == nil, len(text), text)
		return text, err
	})
	paths := goPaths(path)
	if a != nil {
		areHere := true
		for _, p := range paths {
			if m := a.modules[p]; m != nil {
				modules = append(modules, &m.goModule)
				areHere = areHere && (!m.fixed() || isDir(m.Dir) && !m.isUnpacking())
			}
		}
		if areHere {
			return modules, nil
		}
	}
	if g.noGo {
		return nil, errors.New("finding its module takes the go command, which -no-libraries turns off")
	}
	return askForModules(root, paths, state.Sum64())
}

// goPaths returns the paths of the modules in which something with a path in Go can be,
// the longest first.
func goPaths(path string) (paths []string) {
	for i := len(path); i > 0; i = strings.LastIndexByte(path[:i], '/') {
		if goPathRe.MatchString(path[:i]) {
			paths = append(paths, path[:i])
		}
	}
	return paths
}

// goPathRe matches the path of a module (golang.org/x/mod/module.CheckImportPath).
var goPathRe = lazyregexp.New(`^[\w~+-][\w.~+-]*(/[\w~+-][\w.~+-]*)*$`)

// goAnswers has what the go command said last. It takes longer than the rest of a small
// build, and while a stylesheet is missing, watch mode tries again at each look.
var goAnswers struct {
	sync.Mutex
	last map[goQuestion]goAnswer
}

type goQuestion struct{ root, path string }

type goAnswer struct {
	state   uint64 // of go.mod and what else counts, when the go command was asked
	modules []*goModule
	err     error
	until   time.Time // when to ask again after an error, because what is missing can be there then
}

func (a goAnswer) holds(state uint64) bool {
	if a.err != nil {
		return a.state == state && time.Now().Before(a.until)
	}
	return a.state == state && !slices.ContainsFunc(a.modules, func(m *goModule) bool { return !isDir(m.Dir) })
}

// askForModules has the go command say which modules have one of these paths. It downloads
// those that are not in the module cache.
func askForModules(root string, paths []string, state uint64) ([]*goModule, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	goAnswers.Lock()
	defer goAnswers.Unlock()
	q, start := goQuestion{root, paths[0]}, time.Now()
	if a := goAnswers.last[q]; a.holds(state) {
		return a.modules, a.err
	}
	// With this flag it changes nothing, and it also knows where modules are that vendor
	// has a part of
	const readonly = "-mod=readonly"
	list := func() (modules []*goModule, missing []string, err error) {
		modules, err = goList[goModule](root, append([]string{readonly, "-m", "-json", "--"}, paths...)...)
		modules = slices.DeleteFunc(modules, func(m *goModule) bool {
			return m.Version == "" && m.Dir == "" || !slices.Contains(paths, m.Path) // the project doesn't use it
		})
		for _, m := range modules {
			if m.Dir == "" {
				missing = append(missing, m.Path)
			}
		}
		return modules, missing, err
	}
	modules, missing, err := list()
	if len(missing) > 0 {
		// To see whether there is a package by this path it has to download the module
		packages, why := goList[goPackage](root, append([]string{readonly, "-find", "-json=ImportPath,Error", "--"}, missing...)...)
		if modules, missing, err = list(); err == nil && len(missing) > 0 {
			err = cmp.Or(why, errors.New("the go command doesn't say where the module "+missing[0]+" is"))
			for _, p := range packages {
				if p.Error != nil && p.ImportPath == missing[0] {
					err = errors.New(p.Error.Err)
				}
			}
		}
	}
	if err != nil {
		modules, err = nil, errors.New(strings.Join(strings.Fields(err.Error()), " "))
	}
	slices.SortFunc(modules, func(a, b *goModule) int { return len(b.Path) - len(a.Path) })
	if goAnswers.last == nil {
		goAnswers.last = map[goQuestion]goAnswer{}
	}
	goAnswers.last[q] = goAnswer{state, modules, err, time.Now().Add(rest(time.Since(start), 5*time.Second, time.Minute))}
	return modules, err
}

// isDir reports whether there is a folder by this path.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// sheet returns the stylesheet with a path in Go, and how to find it again without a
// look at go.mod.
func (g *goFiles) sheet(name string) (path string, again func() (string, error), err error) {
	in := func(folder, rest string) (string, error) { return tailwind4.FindStylesheet("./"+rest, folder) }
	folder, rest, err := g.find(name, func(folder, rest string) bool {
		path, _ = in(folder, rest)
		return path != ""
	})
	return path, func() (string, error) { return in(folder, rest) }, err
}

// canHaveSheet reports whether a name in an `@import` can be a path in Go.
func canHaveSheet(name string) bool { return !jsmodule.IsLocal(name) && !strings.HasPrefix(name, "#") }

// load finds the stylesheet that another one in the folder base imports as id, and
// says how to find it again.
func (g *goFiles) load(id, base string) (sheet tailwind4.Stylesheet, n named, err error) {
	n.find = func() (string, error) { return tailwind4.FindStylesheet(id, base) }
	sheet, err = tailwind4.LoadFile(id, base)
	var e *tailwind4.Error
	if errors.As(err, &e) && e.NotFound && canHaveSheet(id) {
		if path, again, _ := g.sheet(id); path != "" {
			sheet, err = tailwind4.Stylesheet{Base: filepath.Dir(path), Path: path}, nil
			first := n.find
			n.find = func() (string, error) {
				if path, err := first(); err == nil {
					return path, nil
				}
				return again()
			}
		}
	}
	if err == nil && !sheet.IsBuiltIn() {
		n.path = sheet.Path
	}
	return sheet, n, err
}

// isGoPath reports whether a name that leads to no file looks like a path in Go. The
// first part is a domain then. So is that of some npm packages, such as highlight.js.
func isGoPath(name string) bool {
	host, _, isLonger := strings.Cut(name, "/")
	return isLonger && domainRe.MatchString(host) && !slices.Contains([]string{".js", ".mjs", ".ts", ".css"}, filepath.Ext(host))
}

var domainRe = lazyregexp.New(`^[a-z\d-]+(\.[a-z\d-]+)*\.[a-z]{2,}$`)

// sources returns the sources of a stylesheet, and those among them that are named by
// their path in Go start in the folder of their module. Tailwind looks for them next to
// the stylesheet and says nothing when there is no such folder. problems has the reasons
// why classes can be missing.
func (g *goFiles) sources(list []tailwind4.Source) (moved []tailwind4.Source, problems []string) {
	for _, s := range list {
		name := s.Pattern
		if host, _, _ := strings.Cut(name, "/"); isGoPath(name) && !isDir(filepath.Join(s.Base, host)) {
			folder, rest, err := g.find(name, func(folder, rest string) bool {
				if i := strings.IndexAny(rest, "*?[]{}!"); i >= 0 {
					rest = rest[:strings.LastIndexByte(rest[:i], '/')+1] // above the first placeholder
				}
				_, err := os.Stat(filepath.Join(folder, filepath.FromSlash(rest)))
				return err == nil
			})
			if folder != "" {
				s.Base, s.Pattern = folder, "./"+rest
			}
			if err != nil && !s.Negated {
				problems = append(problems, notScanned(name, err.Error()))
			}
		}
		moved = append(moved, s)
	}
	return moved, problems
}
