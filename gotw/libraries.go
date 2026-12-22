package gotw

// Component libraries: the classes of templ components the app imports from
// another Go package.
//
// Such a package is outside the app's content globs, and where it lies depends
// on its version and on the machine: the module cache, vendor, a go.work
// workspace or the directory of a replace directive. The go command knows, so
// it is asked what the app imports (go list -deps), and the packages that
// components come from are scanned like the app's own files. The library and
// the config need nothing for this.

import (
	"bytes"
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// templModule is the templ runtime. Every package of templ components imports
// it; it has no components itself.
const templModule = "github.com/a-h/templ"

// goModule and goPackage are the parts of go list's output used here.
type goModule struct{ Path, Dir string }

type goPackage struct {
	ImportPath string
	Dir        string // empty when the go command cannot find the package
	Module     *goModule
	Standard   bool
	Imports    []string
	Error      *struct{ Err string }

	templates bool // has .templ files
}

func (p *goPackage) hasComponents() bool {
	return p.templates || slices.Contains(p.Imports, templModule)
}

// notApp matches the path, relative to Dir, of a module that content globs can
// reach but that is no app: in an npm package, test data or the module cache.
var notApp = regexp.MustCompile(`(^|/)(node_modules|testdata)/|@v\d`)

// findLibraries returns the files of the component packages that the Go and
// templ files among files import, and the modules those packages are in. files
// are the content files of dir. An import that cannot be found is a warning:
// it stops the app from compiling as well, and the rest can still be built.
func findLibraries(dir string, files []string) (modules, found, warnings []string) {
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
		if ext := filepath.Ext(f); ext != ".go" && ext != ".templ" {
			continue
		}
		d, base := filepath.Split(filepath.FromSlash(f))
		if realDirs[d] == "" {
			realDirs[d] = realPath(d)
		}
		root := rootOf(realDirs[d])
		apps[root] = append(apps[root], filepath.Join(realDirs[d], base))
	}
	for root, files := range apps {
		if root == "" { // no go.mod
			if slices.ContainsFunc(files, func(f string) bool { return isTemplate(f) && slices.ContainsFunc(importsOf(f), isRemote) }) {
				warnings = append(warnings, notScanned("packages that templates import", "there is no go.mod to find them with"))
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
		m, f, w := moduleLibraries(dir, root, files)
		modules, found, warnings = append(modules, m...), append(found, f...), append(warnings, w...)
	}
	return sorted(modules), sorted(found), sorted(warnings)
}

// moduleLibraries is findLibraries for the content files of the module at root.
func moduleLibraries(dir, root string, files []string) (modules, found, warnings []string) {
	// The app is what is below dir, so that one app of a repository does not
	// get the libraries of another, unless its code is elsewhere.
	app := root
	if within(root, dir) && slices.ContainsFunc(files, func(f string) bool { return within(dir, f) }) {
		app = dir
	}
	home, pkgs, err := importedPackages(app, files)
	if err != nil {
		warnings = append(warnings, notScanned("packages imported in "+app, err.Error()))
	}
	libraries := map[string]bool{}
	for path, p := range pkgs {
		if p.Dir == "" || p.Module == nil {
			if p.Error != nil {
				warnings = append(warnings, notScanned(path, p.Error.Err))
			}
			delete(pkgs, path)
		} else if p.Module.Path != home && p.hasComponents() {
			libraries[p.Module.Path] = true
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
		modules = append(modules, p.Module.Path)
		found = append(found, packageFiles(p.Dir)...)
		for _, path := range p.Imports {
			if q := pkgs[path]; q != nil && q.Module.Path == p.Module.Path {
				pick(q)
			}
		}
	}
	for _, p := range pkgs {
		if libraries[p.Module.Path] || p.Module.Path == home && p.hasComponents() {
			pick(p)
		}
	}
	return modules, found, warnings
}

// importedPackages lists the packages below app and all they import, by import
// path, without the standard library and templ. home is the path of app's
// module. files are the app's content files.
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
	maps.DeleteFunc(pkgs, func(path string, p *goPackage) bool { return p.Standard || isTempl(path) })
	return home, pkgs, err
}

func isTempl(path string) bool { return strings.HasPrefix(path+"/", templModule+"/") }

// isRemote reports whether an import path is one of another module than the
// standard library and templ, going by its first element, a domain name.
func isRemote(path string) bool {
	host, _, _ := strings.Cut(path, "/")
	return strings.Contains(host, ".") && !isTempl(path)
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
			if dir := filepath.Join(m.Dir, filepath.FromSlash(rest)); len(templatesIn(dir)) > 0 {
				p.Dir, p.Module = dir, m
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

// importsOf returns the import paths of a Go file or a template, which starts
// like a Go file.
func importsOf(file string) []string {
	f, _ := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
	if f == nil {
		return nil
	}
	var out []string
	for _, s := range f.Imports {
		if path, err := strconv.Unquote(s.Path.Value); err == nil && path != "C" {
			out = append(out, path)
		}
	}
	return out
}

// packageFiles returns the files in a package's directory that can hold its
// class names: templates, Go code, and scripts, which some components build
// markup with. Of a file and one generated from it, the source is enough.
func packageFiles(dir string) []string {
	names := fileNames(dir)
	generated := func(name, suffix, source string) bool {
		base, ok := strings.CutSuffix(name, suffix)
		return ok && slices.Contains(names, base+source)
	}
	var out []string
	for _, name := range names {
		switch filepath.Ext(name) {
		case ".templ", ".go", ".js":
			if !strings.HasSuffix(name, "_test.go") && !generated(name, "_templ.go", ".templ") && !generated(name, ".min.js", ".js") {
				out = append(out, filepath.ToSlash(filepath.Join(dir, name)))
			}
		}
	}
	return out
}

func templatesIn(dir string) []string {
	var out []string
	for _, name := range fileNames(dir) {
		if isTemplate(name) {
			out = append(out, filepath.Join(dir, name))
		}
	}
	return out
}

// fileNames lists the files in dir that the go command would not ignore.
func fileNames(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		if name := e.Name(); !e.IsDir() && name[0] != '.' && name[0] != '_' {
			out = append(out, name)
		}
	}
	return out
}

func isTemplate(file string) bool { return filepath.Ext(file) == ".templ" }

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

// notScanned is the warning for packages that could not be looked at.
func notScanned(what, why string) string {
	return "classes from " + what + " may be missing: " + strings.Join(strings.Fields(why), " ")
}
