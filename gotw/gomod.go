package gotw

// Where the packages are that an app imports, without the go command, which
// takes longer than the rest of a small build. For most apps go.mod says it all:
// a package is in the app's own folder, in that of a replace directive, or in the
// module cache, whose layout is documented (go.dev/ref/mod#module-cache).
//
// Most of these packages are of no interest. Since Go 1.17 a go.mod file names
// every module that the packages of its module need. So a module whose go.mod
// does not name templ has no components and imports none.

import (
	"errors"
	"go/version"
	"os"
	slash "path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/gav4you/go4wind/internal/jsmodule"
)

// goApp is an app whose go.mod says where its packages are.
type goApp struct {
	dir     string // the packages below it are the app's
	root    string // the folder of go.mod
	home    *module
	modules map[string]*module // home and those it requires, by path
	ignore  []string           // folders that ./... leaves out
}

// module is one that an app uses.
type module struct {
	goModule
	needs      []string // the modules that its go.mod names
	components answer   // whether its packages can be components, or import any
}

type answer int

const (
	unknown answer = iota // its go.mod is not in the module cache
	no
	yes
)

// newGoApp returns the app below dir in the module at root. It returns nil when
// more than go.mod counts, so that the go command has to be asked.
func newGoApp(dir, root string, readFile func(string) ([]byte, error)) *goApp {
	text, err := readFile(filepath.Join(root, "go.mod"))
	readFile(filepath.Join(root, "go.sum"))
	_, notVendored := readFile(filepath.Join(root, "vendor", "modules.txt"))
	work := readUpwards(root, "go.work", readFile)
	if work != "" {
		readFile(filepath.Join(work, "go.work.sum"))
		readFile(filepath.Join(work, "vendor", "modules.txt"))
	}
	setting := goSettings()
	file, ok := parseGoMod(text)
	if err != nil || !ok || notVendored == nil || version.Compare(file.version, "go1.17") < 0 || setting("GO111MODULE") == "off" {
		return nil
	}
	if in := setting("GOWORK"); in != "off" && (in != "" || work != "") {
		return nil
	}
	for _, flag := range []string{"-mod=", "-modfile", "-overlay", "-tags"} {
		if strings.Contains(setting("GOFLAGS"), flag) {
			return nil
		}
	}

	cache := setting("GOMODCACHE")
	if cache == "" {
		path, _, _ := strings.Cut(setting("GOPATH"), string(filepath.ListSeparator))
		if path == "" {
			path, _ = os.UserHomeDir()
			path = filepath.Join(path, "go")
		}
		cache = filepath.Join(path, "pkg", "mod")
	}
	a := &goApp{dir: dir, root: root, modules: map[string]*module{}, ignore: file.ignore}
	for _, r := range file.requires {
		m := &module{goModule: goModule{Path: r.name, Version: r.version}}
		if r.version != "" {
			path, v := filepath.FromSlash(escaped(r.path)), escaped(r.version)
			m.Dir = filepath.Join(cache, path+"@"+v)
			m.GoMod = filepath.Join(cache, "cache", "download", path, "@v", v+".mod")
		} else if m.Dir = filepath.FromSlash(r.path); !filepath.IsAbs(m.Dir) {
			m.Dir = filepath.Join(root, m.Dir)
		}
		a.modules[r.name] = m
	}
	a.home = &module{goModule: goModule{Path: file.path, Dir: root}}
	a.modules[file.path] = a.home
	return a
}

// packages lists the packages of the app, and those that they import and that
// can have to do with components, by import path. files are the app's content
// files. Their templates can import more than its Go code does, because templ
// generate may have yet to run.
//
// What is not in the module cache, or in no module that go.mod names, is left to
// the go command: it downloads that, or says what is wrong.
func (a *goApp) packages(files []string) map[string]*goPackage {
	pkgs := map[string]*goPackage{}
	if !slices.ContainsFunc(runtimes, func(path string) bool { return a.modules[path] != nil }) && !slices.ContainsFunc(files, isTemplate) {
		return pkgs
	}
	a.rate()
	var todo []string // import paths
	add := func(p *goPackage) {
		pkgs[p.ImportPath] = p
		todo = append(todo, p.Imports...)
	}
	listed := map[string]bool{}
	if a.dir != a.root || a.requiresComponents() {
		for _, p := range a.list() {
			add(p)
			listed[p.Dir] = true
		}
	}
	files = slices.DeleteFunc(slices.Clone(files), func(f string) bool {
		dir, name := filepath.Dir(f), filepath.Base(f)
		return within(a.dir, f) && (!isTemplate(f) || listed[dir] && isSource(name))
	})
	imports := make([][]string, len(files))
	parallel(len(files), func(i int) { imports[i] = importsOf(files[i]) })
	todo = append(todo, slices.Concat(imports...)...)

	for len(todo) > 0 {
		var missing, waiting []string
		for len(todo) > 0 {
			path := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if pkgs[path] != nil || ofRuntime(path) {
				continue
			}
			m := a.moduleOf(path)
			switch {
			case m == nil && !isRemote(path): // in the standard library
			case m != nil && m.components == no:
			case m != nil && m.components == unknown:
				waiting = append(waiting, path)
			default:
				if p := m.find(path); p != nil {
					add(p)
				} else {
					missing = append(missing, path)
				}
			}
		}
		if len(waiting) > 0 {
			why := a.lookUp(waiting)
			for _, path := range waiting {
				if m := a.moduleOf(path); m.components != unknown {
					todo = append(todo, path)
				} else if why != nil {
					add(a.failed(path, why))
				} else {
					missing = append(missing, path)
				}
			}
		}
		if len(missing) > 0 {
			list, err := goList[goPackage](a.dir, append([]string{"-find", "-json=ImportPath,Dir,Module,Error", "--"}, sorted(missing)...)...)
			for _, p := range list {
				if p.Dir != "" {
					p.read()
				} else if p.Error != nil {
					p = a.failed(p.ImportPath, errors.New(p.Error.Err))
				}
				add(p)
			}
			for _, path := range missing {
				if pkgs[path] == nil {
					add(a.failed(path, err))
				}
			}
		}
	}
	return pkgs
}

// failed returns a package that could not be found.
func (a *goApp) failed(path string, why error) *goPackage {
	p := &goPackage{ImportPath: path}
	if why != nil {
		p.Error = &goError{why.Error()}
	}
	if m := a.moduleOf(path); m != nil && !m.fixed() {
		p.missing = m.folder(path)
	}
	return p
}

// rate finds the modules that can have to do with components, going by the go.mod
// files that are there. A module whose path is below that of such a module counts
// too: a package with a path like that can be in either.
func (a *goApp) rate() {
	for _, m := range a.modules {
		if m.components != unknown {
			continue
		}
		if !m.fixed() {
			m.components = yes // its go.mod can be behind its code
			continue
		}
		text, err := jsmodule.FromDisk(m.GoMod)
		if err != nil {
			continue
		}
		m.components = no
		file, _ := parseGoMod(text)
		for _, r := range file.requires {
			m.needs = append(m.needs, r.name)
		}
	}
	for again := true; again; {
		again = false
		for _, m := range a.modules {
			if m.components != no {
				continue
			}
			has := func(m *module) bool { return m != nil && m.components == yes }
			if slices.ContainsFunc(m.needs, func(path string) bool { return slices.Contains(runtimes, path) || has(a.modules[path]) }) ||
				has(a.moduleOf(slash.Dir(m.Path))) {
				m.components, again = yes, true
			}
		}
	}
}

func (a *goApp) requiresComponents() bool {
	for _, m := range a.modules {
		if m != a.home && m.components != no {
			return true
		}
	}
	return false
}

// lookUp has the go command get the go.mod files of the modules that packages are
// in. It downloads only these. The error says why it could not get one.
func (a *goApp) lookUp(packages []string) error {
	args := []string{"-m", "-json", "--"}
	for _, path := range packages {
		args = append(args, a.moduleOf(path).Path)
	}
	slices.Sort(args[3:])
	list, err := goList[goModule](a.dir, slices.Compact(args)...)
	for _, q := range list {
		if m := a.modules[q.Path]; m != nil && q.GoMod != "" {
			m.GoMod = q.GoMod
		} else if q.Error != nil && err == nil {
			err = errors.New(q.Error.Err)
		}
	}
	a.rate()
	return err
}

// list reads the packages of the app, those of ./... for the go command.
func (a *goApp) list() []*goPackage {
	var pkgs []*goPackage
	var visit func(dir string)
	visit = func(dir string) {
		entries, _ := os.ReadDir(dir)
		if dir != a.dir && slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == "go.mod" }) {
			return // a module of its own
		}
		if rel, err := filepath.Rel(a.root, dir); err == nil {
			path := slash.Join(a.home.Path, filepath.ToSlash(rel))
			pkgs = append(pkgs, &goPackage{ImportPath: path, Dir: dir, Module: &a.home.goModule, sources: sourcesAmong(entries)})
		}
		for _, e := range entries {
			if below := filepath.Join(dir, e.Name()); e.IsDir() && canHavePackages(e.Name()) && !a.ignores(below) {
				visit(below)
			}
		}
	}
	visit(a.dir)
	parallel(len(pkgs), func(i int) {
		if !pkgs[i].read() {
			pkgs[i] = nil
		}
	})
	return slices.DeleteFunc(pkgs, func(p *goPackage) bool { return p == nil })
}

func (a *goApp) ignores(dir string) bool {
	rel, err := filepath.Rel(a.root, dir)
	return err == nil && slices.ContainsFunc(a.ignore, func(name string) bool {
		if name, ok := strings.CutPrefix(name, "./"); ok {
			return name == filepath.ToSlash(rel)
		}
		return strings.HasSuffix("/"+filepath.ToSlash(rel), "/"+name)
	})
}

// moduleOf returns the module that a package is in going by its path, or nil.
func (a *goApp) moduleOf(path string) *module {
	for ; path != "." && path != "/"; path = slash.Dir(path) {
		if m := a.modules[path]; m != nil {
			return m
		}
	}
	return nil
}

// folder is where a package of the module is, if there is one with this path.
func (m *module) folder(path string) string {
	return filepath.Join(m.Dir, filepath.FromSlash(strings.TrimPrefix(path, m.Path)))
}

// inOtherModule reports whether a folder below that of a module is in another one.
func inOtherModule(dir, module string) bool {
	for ; len(dir) > len(module); dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return true
		}
	}
	return false
}

// find reads the package with this path. It returns nil if there is none.
func (m *module) find(path string) *goPackage {
	if m == nil {
		return nil
	}
	p := &goPackage{ImportPath: path, Dir: m.folder(path), Module: &m.goModule}
	p.sources = sourcesIn(p.Dir)
	if !slices.ContainsFunc(p.sources, isImporter) {
		return nil
	}
	if !m.fixed() && inOtherModule(p.Dir, m.Dir) {
		return nil
	}
	// The go command keeps this file while it unpacks a module.
	if _, err := os.Stat(strings.TrimSuffix(m.GoMod, ".mod") + ".partial"); m.fixed() && err == nil {
		return nil
	}
	p.read()
	return p
}

// read finds out what the files in the package's folder import. It returns false
// if there is no Go file among them that is for this computer.
func (p *goPackage) read() (hasGo bool) {
	if p.sources == nil {
		p.sources = sourcesIn(p.Dir)
	}
	names := slices.DeleteFunc(slices.Clone(p.sources), func(name string) bool { return !isImporter(name) })
	heads := make([]goHead, len(names))
	parallel(len(names), func(i int) { heads[i] = readHead(filepath.Join(p.Dir, names[i])) })
	seen := map[string]bool{}
	for i, h := range heads {
		if isTemplate(names[i]) {
			p.templates = true
		} else if isBuilt(names[i], h.constraints) {
			hasGo = true
		} else {
			continue
		}
		for _, path := range h.imports {
			if !seen[path] {
				seen[path] = true
				p.Imports = append(p.Imports, path)
			}
		}
	}
	return hasGo
}

// goMod is what a go.mod file says.
type goMod struct {
	path     string // of its module
	version  string // of Go, such as go1.24.0
	requires []requirement
	ignore   []string
}

// requirement is a module that go.mod names.
type requirement struct {
	name          string // its path in imports
	path, version string // after the replace directives; a folder has no version
}

// parseGoMod reads a go.mod file. It returns false if there is something in it
// that takes more to understand, such as a path with a space. The rest is still
// read.
func parseGoMod(text []byte) (m goMod, ok bool) {
	type key struct{ path, version string }
	replaced, excluded := map[key]key{}, map[key]bool{}
	block := ""
	ok = true
	for line := range strings.Lines(string(text)) {
		line, _, _ = strings.Cut(line, "//")
		words := strings.Fields(line)
		for i, w := range words {
			if w[0] == '"' || w[0] == '`' {
				words[i], _ = strconv.Unquote(w)
				ok = ok && words[i] != ""
			}
		}
		switch {
		case len(words) == 0:
			continue
		case block != "" && words[0] == ")":
			block = ""
			continue
		case block != "":
			words = slices.Insert(words, 0, block)
		case len(words) == 2 && words[1] == "(":
			block = words[0]
			continue
		}
		switch n := len(words); {
		case words[0] == "module" && n == 2:
			m.path = words[1]
		case words[0] == "go" && n == 2:
			m.version = "go" + words[1]
		case words[0] == "require" && n == 3:
			m.requires = append(m.requires, requirement{words[1], words[1], words[2]})
		case words[0] == "exclude" && n == 3:
			excluded[key{words[1], words[2]}] = true
		case words[0] == "replace": // path [version] => path [version]
			i := slices.Index(words, "=>")
			if i != 2 && i != 3 || n-i != 2 && n-i != 3 {
				ok = false
				continue
			}
			from, to := append(words[1:i:i], ""), append(words[i+1:], "")
			replaced[key{from[0], from[1]}] = key{to[0], to[1]}
		case words[0] == "ignore" && n == 2:
			m.ignore = append(m.ignore, words[1])
		case slices.Contains([]string{"toolchain", "godebug", "tool", "retract"}, words[0]):
		default:
			ok = false
		}
	}
	seen := map[string]bool{}
	for i := range m.requires {
		r := &m.requires[i]
		if seen[r.name] || excluded[key{r.path, r.version}] {
			ok = false // the go command picks a version
		}
		seen[r.name] = true
		to, isReplaced := replaced[key{r.path, r.version}]
		if !isReplaced {
			to, isReplaced = replaced[key{r.path, ""}]
		}
		if isReplaced {
			r.path, r.version = to.path, to.version
		}
	}
	return m, ok && m.path != "" && block == ""
}

// escaped writes a module's path or version as the module cache does, for file
// systems that do not tell A from a.
func escaped(s string) string {
	var out strings.Builder
	for _, c := range s {
		if unicode.IsUpper(c) {
			out.WriteByte('!')
			c = unicode.ToLower(c)
		}
		out.WriteRune(c)
	}
	return out.String()
}

// goSettings returns the settings of the go command: environment variables, or
// what "go env -w" wrote.
func goSettings() func(name string) string {
	file := os.Getenv("GOENV")
	if file == "" {
		if dir, err := os.UserConfigDir(); err == nil {
			file = filepath.Join(dir, "go", "env")
		}
	}
	written := map[string]string{}
	if file != "" && file != "off" {
		text, _ := jsmodule.FromDisk(file)
		for line := range strings.Lines(string(text)) {
			if name, value, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "="); ok {
				written[name] = value
			}
		}
	}
	return func(name string) string {
		if value := os.Getenv(name); value != "" {
			return value
		}
		return written[name]
	}
}
