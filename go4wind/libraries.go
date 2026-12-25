package go4wind

// Component libraries: the classes of the components, made with templ or
// gomponents, that the app imports from another Go package.
//
// Such a package is outside the app's content globs, and where it lies depends
// on its version and on the machine: the module cache, vendor, a go.work
// workspace or the directory of a replace directive. So a build follows what the
// app imports (see gomod.go), and scans the packages that components come from
// like the app's own files. The library and the config need nothing for this.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// runtimes are the modules that components are made with: templ, and gomponents
// under its new and its old path. Every package of components imports one of
// them. They have no components themselves.
var runtimes = []string{"github.com/a-h/templ", "maragu.dev/gomponents", "github.com/maragudk/gomponents"}

// libraries is what the component packages that an app imports add to its
// content, and what that depends on.
type libraries struct {
	modules  []string // of the packages
	files    []string // of the packages, to scan
	warnings []string // imported packages that could not be looked at, and why

	// folders are those of the app's content, up to its go.mod, and of all
	// packages it uses, besides the ones that cannot change because the module
	// cache has them.
	folders []string
}

// errNoFiles is why a package of the app's own module is not there. The go
// command says to add its module with go get, as for all other packages.
var errNoFiles = errors.New("the project has no Go files there. If a tool such as sqlc writes them, run that first")

// goModule and goPackage are the parts of go list's output used here.
type goModule struct {
	Path, Dir string
	Version   string // empty for a module being worked on
	Replace   *goModule
	GoMod     string // its go.mod file, if it is there
	Error     *goError
}

type goError struct{ Err string }

// fixed reports whether the module is a version in the module cache, which
// does not change.
func (m *goModule) fixed() bool {
	if m.Replace != nil {
		m = m.Replace
	}
	return m.Version != ""
}

type goPackage struct {
	ImportPath string
	Dir        string // empty when the go command cannot find the package
	Module     *goModule
	Standard   bool
	Imports    []string
	Error      *goError

	sources   []string // the names of its files that isSource, in order, if they are listed
	templates bool     // has .templ files
	missing   string   // the folder it would be in, if it is not there
}

func (p *goPackage) hasComponents() bool {
	return p.templates || slices.ContainsFunc(p.Imports, func(path string) bool { return slices.Contains(runtimes, path) })
}

// notApp matches the path, relative to Dir, of a module that content globs can
// reach but that is no app: in an npm package, test data or the module cache.
var notApp = lazyregexp.New(`(^|/)(node_modules|testdata)/|@v\d`)

// findLibraries looks for the component packages that the Go and templ files
// among files import. files are the content files of dir. An import that
// cannot be found is a warning: it stops the app from compiling as well, and
// the rest can still be built. readFile is called with go.mod and the other
// files that decide where packages are, also where there is none.
func findLibraries(dir string, files []string, readFile func(string) ([]byte, error)) *libraries {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	dir = realPath(dir)

	// The apps are the modules that the Go and templ files belong to.
	roots := map[string]string{}
	var rootOf func(dir string) string
	rootOf = func(dir string) string {
		root, ok := roots[dir]
		if !ok {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				root = dir
			} else if up := filepath.Dir(dir); up != dir {
				root = rootOf(up)
			}
			roots[dir] = root
		}
		return root
	}
	apps := map[string][]string{}
	realDirs := map[string]string{}
	for _, f := range files {
		if !isImporter(f) {
			continue
		}
		d, base := filepath.Split(filepath.FromSlash(f))
		if realDirs[d] == "" {
			realDirs[d] = realPath(d)
		}
		root := rootOf(realDirs[d])
		apps[root] = append(apps[root], filepath.Join(realDirs[d], base))
	}
	l := &libraries{}
	if len(apps) > 0 {
		readUpwards(dir, "go.mod", readFile)
	}
	for d, root := range roots {
		if root != "" || within(dir, d) {
			l.folders = append(l.folders, d)
		}
	}
	for root, files := range apps {
		if root == "" { // no go.mod
			if slices.ContainsFunc(files, func(f string) bool { return isTemplate(f) && slices.ContainsFunc(importsOf(f), isRemote) }) {
				l.warnings = append(l.warnings, notScanned("packages that templates import", "there is no go.mod to find them with"))
			}
			continue
		}
		rel, err := filepath.Rel(dir, root)
		if err != nil { // another drive
			rel = root
		}
		if notApp.MatchString(filepath.ToSlash(rel) + "/") {
			continue
		}
		// A module inside another one that has no templates is tooling.
		inside := false
		for other := range apps {
			inside = inside || other != "" && other != root && within(other, root)
		}
		if inside && !slices.ContainsFunc(files, isTemplate) {
			continue
		}
		l.addFor(dir, root, files, readFile)
	}
	for _, list := range []*[]string{&l.modules, &l.files, &l.warnings, &l.folders} {
		*list = sorted(*list)
	}
	return l
}

// readUpwards reads the first file by this name in dir or above it, and
// returns the folder it is in, or "".
func readUpwards(dir, name string, readFile func(string) ([]byte, error)) string {
	for {
		if _, err := readFile(filepath.Join(dir, name)); err == nil {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			return ""
		}
		dir = up
	}
}

// addFor adds what the content files of the module at root import.
func (l *libraries) addFor(dir, root string, files []string, readFile func(string) ([]byte, error)) {
	// The app is what is below dir, so that one app of a repository does not
	// get the libraries of another, unless its code is elsewhere.
	app := root
	if within(root, dir) && slices.ContainsFunc(files, func(f string) bool { return within(dir, f) }) {
		app = dir
	}
	var home string
	var pkgs map[string]*goPackage
	var err error
	if a := newGoApp(app, root, readFile); a != nil {
		home = a.home.Path
		pkgs = a.packages(files)
	} else {
		home, pkgs, err = importedPackages(app, files)
	}
	if err != nil {
		l.warnings = append(l.warnings, notScanned("packages imported in "+app, err.Error()))
	}
	hasComponents := map[string]bool{} // by module
	local := map[string]bool{}         // the folders of modules that can change
	missing := map[string][]string{}   // packages, by the reason
	for path, p := range pkgs {
		if p.Dir == "" || p.Module == nil {
			if p.Error != nil {
				missing[p.Error.Err] = append(missing[p.Error.Err], path)
			}
			if p.missing != "" {
				l.folders = append(l.folders, p.missing)
			}
			delete(pkgs, path)
			continue
		}
		if !p.Module.fixed() {
			l.folders = append(l.folders, p.Dir)
			local[p.Module.Dir] = true
		}
		if p.Module.Path != home && p.hasComponents() {
			hasComponents[p.Module.Path] = true
		}
	}
	for why, paths := range missing {
		l.warnings = append(l.warnings, notScanned(enumerate(sorted(paths)), why))
	}
	for dir := range local {
		if dir != "" && dir != root {
			readFile(filepath.Join(dir, "go.mod"))
		}
	}

	// Of another module that has components, everything the app uses is
	// scanned: class names can be in a helper package. In the app's own module
	// that would be most of its code, so there it is the packages with
	// components and what they import. Those below app have content globs.
	picked := map[*goPackage]bool{}
	var pick func(p *goPackage)
	pick = func(p *goPackage) {
		if picked[p] || p.Module.Path == home && within(app, p.Dir) {
			return
		}
		picked[p] = true
		l.modules = append(l.modules, p.Module.Path)
		l.files = append(l.files, p.toScan()...)
		for _, path := range p.Imports {
			if q := pkgs[path]; q != nil && q.Module.Path == p.Module.Path {
				pick(q)
			}
		}
	}
	for _, p := range pkgs {
		if hasComponents[p.Module.Path] || p.Module.Path == home && p.hasComponents() {
			pick(p)
		}
	}
}

// importedPackages asks the go command for the packages below app and all they
// import, by import path, without the standard library and runtimes. home is the
// path of app's module. files are the app's content files.
//
// The go command does not read templates, and does not see a package at all
// while templ generate has yet to write its Go files. So the imports of the
// templates are read here and asked for by name, until nothing new turns up.
func importedPackages(app string, files []string) (home string, pkgs map[string]*goPackage, err error) {
	mains, err := goList[goModule](app, "-m", "-json") // one, or those of a workspace
	if err != nil {
		return "", nil, err
	}
	// Of nested modules the inner one counts.
	slices.SortFunc(mains, func(a, b *goModule) int { return len(b.Dir) - len(a.Dir) })
	if i := slices.IndexFunc(mains, func(m *goModule) bool { return within(m.Dir, app) }); i >= 0 {
		home = mains[i].Path
	}

	asked := map[string]bool{}
	for _, f := range files {
		if isTemplate(f) || !within(app, f) {
			for _, path := range importsOf(f) {
				asked[path] = true
			}
		}
	}
	for more := true; more && err == nil; {
		more = false
		var list []*goPackage
		args := []string{"-deps", "-json=ImportPath,Dir,Module,Standard,Imports,Error", "--", "./..."}
		list, err = goList[goPackage](app, append(args, slices.Sorted(maps.Keys(asked))...)...)
		locate(app, list)
		pkgs = map[string]*goPackage{}
		for _, p := range list {
			pkgs[p.ImportPath] = p
		}
		for _, p := range list {
			if p.Module == nil {
				continue
			}
			for _, f := range templatesIn(p.Dir) {
				p.templates = true
				for _, path := range importsOf(f) {
					p.Imports = append(p.Imports, path)
					if pkgs[path] == nil && !asked[path] {
						asked[path], more = true, true
					}
				}
			}
		}
	}
	maps.DeleteFunc(pkgs, func(path string, p *goPackage) bool { return p.Standard || ofRuntime(path) })
	return home, pkgs, err
}

// ofRuntime reports whether an import path is that of a package in one of runtimes.
func ofRuntime(path string) bool {
	return slices.ContainsFunc(runtimes, func(module string) bool { return strings.HasPrefix(path+"/", module+"/") })
}

// isRemote reports whether an import path is one of another module than the
// standard library and runtimes, going by its first element, a domain name.
func isRemote(path string) bool {
	host, _, _ := strings.Cut(path, "/")
	return strings.Contains(host, ".") && !ofRuntime(path)
}

// locate fills in the packages that the go command does not find because they
// have templates but no Go files yet.
func locate(app string, pkgs []*goPackage) {
	var missing []*goPackage
	var paths []string // of the modules they can be in
	for _, p := range pkgs {
		if p.Dir != "" {
			continue
		}
		missing = append(missing, p)
		for path := p.ImportPath; path != ""; path = path[:max(strings.LastIndexByte(path, '/'), 0)] {
			paths = append(paths, path)
		}
	}
	if len(missing) == 0 {
		return
	}
	mods, _ := goList[goModule](app, append([]string{"-m", "-json", "--"}, sorted(paths)...)...)
	// The longest path that fits is the module's.
	slices.SortFunc(mods, func(a, b *goModule) int { return len(b.Path) - len(a.Path) })
	for _, p := range missing {
		for _, m := range mods {
			rest, ok := strings.CutPrefix(p.ImportPath+"/", m.Path+"/")
			if !ok || m.Dir == "" {
				continue
			}
			dir := filepath.Join(m.Dir, filepath.FromSlash(rest))
			if !m.fixed() && inOtherModule(dir, m.Dir) {
				continue
			}
			if len(templatesIn(dir)) > 0 {
				p.Dir, p.Module = dir, m
			} else if !m.fixed() {
				p.missing = dir
				if m.Replace == nil {
					p.Error = &goError{errNoFiles.Error()}
				}
			}
			break
		}
	}
}

// goList runs go list in dir and returns the modules or packages it prints as
// JSON, those with a problem included. Its error is what the command printed.
func goList[T goModule | goPackage](dir string, args ...string) (list []*T, err error) {
	cmd := exec.Command("go", append([]string{"list", "-e"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		err = errors.New(string(exit.Stderr))
	}
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		v := new(T)
		if e := dec.Decode(v); e == io.EOF {
			return list, err
		} else if e != nil {
			return list, errors.Join(err, e)
		}
		list = append(list, v)
	}
}

// toScan returns the files of the package to scan. Of a file and one generated
// from it, the source is enough.
func (p *goPackage) toScan() []string {
	names := p.sources
	if names == nil {
		names = sourcesIn(p.Dir)
	}
	generated := func(name, suffix, source string) bool {
		base, ok := strings.CutSuffix(name, suffix)
		if ok {
			_, ok = slices.BinarySearch(names, base+source)
		}
		return ok
	}
	var out []string
	for _, name := range names {
		if !generated(name, "_templ.go", ".templ") && !generated(name, ".min.js", ".js") {
			out = append(out, filepath.ToSlash(filepath.Join(p.Dir, name)))
		}
	}
	return out
}

func templatesIn(dir string) []string {
	var out []string
	for _, name := range sourcesIn(dir) {
		if isTemplate(name) {
			out = append(out, filepath.Join(dir, name))
		}
	}
	return out
}

func sourcesIn(dir string) []string {
	entries, _ := os.ReadDir(dir)
	return sourcesAmong(entries)
}

func sourcesAmong(entries []os.DirEntry) []string {
	var out []string
	for _, e := range entries {
		if !e.IsDir() && isSource(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out
}

// isSource reports whether a file by this name in a package's directory can
// hold class names: templates, Go code, and scripts, which some components
// build markup with. The go command ignores names that start with . or _.
func isSource(name string) bool {
	return (isImporter(name) || filepath.Ext(name) == ".js") && name[0] != '.' && name[0] != '_' && !strings.HasSuffix(name, "_test.go")
}

func isTemplate(file string) bool { return filepath.Ext(file) == ".templ" }

// isImporter reports whether a file is one that imports Go packages.
func isImporter(file string) bool { return isTemplate(file) || filepath.Ext(file) == ".go" }

// within reports whether path is dir or below it.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

func realPath(path string) string {
	if p, err := filepath.EvalSymlinks(path); err == nil {
		return p
	}
	return filepath.Clean(path)
}

func sorted(s []string) []string {
	slices.Sort(s)
	return slices.Compact(s)
}

// enumerate joins names for a message, up to three.
func enumerate(names []string) string {
	last := len(names) - 1
	switch {
	case last < 1:
		return strings.Join(names, "")
	case last > 2:
		names, last = append(names[:2:2], fmt.Sprint(last-1, " more")), 2
	}
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// notScanned is the warning for packages that could not be looked at.
func notScanned(what, why string) string {
	return "classes from " + what + " may be missing: " + strings.Join(strings.Fields(why), " ")
}
