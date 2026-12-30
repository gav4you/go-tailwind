// Package jsmodule finds the file that an import or require() in a config file
// means, with Node's rules and those that Tailwind's loader adds.
package jsmodule

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"iter"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// ReadFile reads a file by its absolute path.
type ReadFile func(path string) ([]byte, error)

// A Finder finds modules. It remembers the files that it has read, those that are not there, and
// where links lead to, because the modules of a package ask for the same ones again and again.
// It is not for several goroutines at a time.
type Finder struct {
	Read        ReadFile
	files       map[string]readFile
	packages    map[string]*packageJSON // by their folders, nil for one that has none
	real, shown map[string]string       // see RealPath and RelPath
}

// New returns a Finder that reads with this function.
func New(read ReadFile) *Finder {
	return &Finder{read, map[string]readFile{}, map[string]*packageJSON{}, map[string]string{}, map[string]string{}}
}

// readFile is what a Finder knows of a file.
type readFile struct {
	text   []byte // nil if there is no such file
	isLong bool   // there is one, but its text is too long to keep
}

// Forget is for the time after a config or a plugin has loaded: what a function in it asks for
// later is as the files are then, and the memory is free for something else.
func (r *Finder) Forget() { *r = *New(r.Read) }

// endless is after how much FromDisk gives up on what is no regular file.
const endless = 64 << 20

// streams has a function for each path that can be read only once, such as that of
// a pipe. It returns the text again each time.
var streams sync.Map

func newStream(path string, r io.Reader) func() ([]byte, error) {
	read := sync.OnceValues(func() ([]byte, error) {
		var text bytes.Buffer
		_, err := text.ReadFrom(io.LimitReader(r, endless))
		if text.Len() == endless {
			err = &fs.PathError{Op: "read", Path: path, Err: errors.New("this is not a file, and it has no end")}
		}
		return text.Bytes(), err
	})
	return func() ([]byte, error) {
		text, err := read()
		if err != nil {
			return nil, err
		}
		return bytes.Clone(text), nil
	}
}

// FromDisk is os.ReadFile, but gives up on what goes on and on, such as /dev/zero
// or a link to it. The input CSS or a config can still come from a pipe or be
// /dev/null. A build reads them more than once, and a pipe that is opened again is
// empty or makes the program wait, so then they have the same text as before. A
// folder is an error on every system: NetBSD would give its bytes on the disk.
func FromDisk(path string) ([]byte, error) {
	if read, ok := streams.Load(path); ok {
		return read.(func() ([]byte, error))()
	}
	f, err := os.Open(path)
	if err != nil {
		if f := openFromYarn(path); f != nil {
			return readFromYarn(f, path)
		}
		return nil, Missing(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, &fs.PathError{Op: "read", Path: path, Err: syscall.EISDIR}
	}
	if !info.Mode().IsRegular() {
		read, _ := streams.LoadOrStore(path, newStream(path, f))
		return read.(func() ([]byte, error))()
	}
	var text bytes.Buffer
	text.Grow(int(info.Size()) + bytes.MinRead)
	// From its start: on a Mac, /dev/stdin is not opened again, but goes on where
	// it was read to
	if _, err = text.ReadFrom(io.NewSectionReader(f, 0, math.MaxInt64)); err != nil {
		return nil, err
	}
	return text.Bytes(), nil
}

// Tried is why there is no file for a name: the files that decide about that, most of
// which are not there. A build that watches starts again when one of them comes or changes.
type Tried struct{ Files []string }

func (t *Tried) Error() string { return "tried " + strings.Join(t.Files, ", ") }

// Missing makes the error about a name that Windows does not allow, such as one with a ? or a
// line break, one about a file that does not exist: there can be none with that name, and
// Node says so too.
func Missing(err error) error {
	isRefused := func(c rune) bool { return c < ' ' || strings.ContainsRune(`<>:"|?*`, c) }
	var e *fs.PathError
	if runtime.GOOS == "windows" && errors.As(err, &e) && strings.ContainsFunc(e.Path[len(filepath.VolumeName(e.Path)):], isRefused) {
		return &fs.PathError{Op: e.Op, Path: e.Path, Err: fs.ErrNotExist}
	}
	return err
}

// Text returns the text of a file: see [FromUTF16] and [Decode].
func Text(data []byte) string { return Decode(string(FromUTF16(data))) }

// Decode returns the text that bytes are in UTF-8, as Node decodes them. Those that are
// something else, such as an é of Windows-1252, become "\ufffd", and so do those at the
// start of a character that has no end, all together.
func Decode(data string) string {
	if utf8.ValidString(data) {
		return data
	}
	var b strings.Builder
	for data != "" {
		r, n := utf8.DecodeRuneInString(data)
		if r == utf8.RuneError {
			for n < len(data) && !utf8.FullRuneInString(data[:n+1]) {
				n++
			}
		}
		b.WriteRune(r)
		data = data[n:]
	}
	return b.String()
}

// FromUTF16 returns the text of a file in UTF-8 if it is in UTF-16 and starts with the mark
// that says so, like what > writes in the PowerShell of Windows. A browser reads such a file
// too, but Tailwind doesn't. Everything else stays as it is.
func FromUTF16(data []byte) []byte {
	var order binary.ByteOrder = binary.LittleEndian
	if bytes.HasPrefix(data, []byte("\xfe\xff")) {
		order = binary.BigEndian
	} else if !bytes.HasPrefix(data, []byte("\xff\xfe")) {
		return data
	}
	units := make([]uint16, len(data)/2-1)
	for i := range units {
		units[i] = order.Uint16(data[2*i+2:])
	}
	return []byte(string(utf16.Decode(units)))
}

// IsLocal reports whether name is a path and not the name of a package.
func IsLocal(name string) bool {
	return strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../") || name == "." || name == ".." || IsAbs(name)
}

// IsNode reports whether name is a module that Node has itself.
func IsNode(name string) bool {
	return strings.HasPrefix(name, "node:") || slices.Contains(nodeModules, name)
}

var nodeModules = strings.Fields(`assert assert/strict async_hooks buffer child_process cluster console constants crypto
	dgram diagnostics_channel dns dns/promises domain events fs fs/promises http http2 https inspector inspector/promises
	module net os path path/posix path/win32 perf_hooks process punycode querystring readline readline/promises repl stream
	stream/consumers stream/promises stream/web string_decoder sys timers timers/promises tls trace_events tty url util
	util/types v8 vm wasi worker_threads zlib`)

// IsPostCSSPlugin reports whether name is one of the plugins of PostCSS that
// Tailwind's documentation sets up next to it. In the plugins of a Tailwind
// config, where some projects have them as well, they do nothing.
func IsPostCSSPlugin(name string) bool {
	switch name {
	case "autoprefixer", "cssnano", "postcss-import", "tailwindcss", "tailwindcss/nesting":
		return true
	}
	return false
}

// rules are those of Node for looking for a file.
type rules struct {
	conditions []string // those of "exports", besides "default"
	exact      bool     // a path must have the extension, and be that of a file
}

var (
	forRequire = rules{conditions: []string{"node", "require", "module-sync"}}
	forImport  = rules{conditions: []string{"node", "import", "module-sync"}, exact: true}
	forOlder   = rules{conditions: []string{"node", "require"}}
	onlyImport = rules{conditions: []string{"node", "import"}}
)

// Require returns the file that require(name) means for Node itself in a file of
// the directory dir, and its content, like Find.
func (r *Finder) Require(dir, name string) (string, []byte) {
	return r.find(dir, name, forRequire)
}

// RequireOlder is Require for the versions of Node before 20.19 and 22.10, with which
// Tailwind 3 is compared. They don't know the condition "module-sync".
func (r *Finder) RequireOlder(dir, name string) (string, []byte) {
	return r.find(dir, name, forOlder)
}

// Import does the same for an import statement.
func (r *Finder) Import(dir, name string) (string, []byte) {
	if u, err := url.Parse(name); err == nil && IsLocal(name) {
		name = u.Path
	}
	return r.find(dir, name, forImport)
}

// DependsOnNode reports whether versions of Node find different files. From 22.10 on it
// knows the condition "module-sync" for the "exports" of a package.
func (r *Finder) DependsOnNode(dir, name string, isRequire bool) bool {
	if IsLocal(name) {
		return false
	}
	how := forImport
	if isRequire {
		how = forRequire
	}
	file, _ := r.find(dir, name, how)
	how.conditions = how.conditions[:2]
	older, _ := r.find(dir, name, how)
	return file != older
}

func (r *Finder) find(dir, name string, how rules) (string, []byte) {
	f, b := r.resolve(dir, name, how)
	if b == nil {
		return "", nil
	}
	return r.realPath(f), b
}

// Find returns the file that name means for the loader of Tailwind 3 in a file of
// the directory dir, and its content. The content is nil when there is no such
// file. A package that is only for import statements counts too, which that loader
// does not find.
func (r *Finder) Find(dir, name string) (string, []byte) {
	names := []string{name}
	for _, ext := range []string{".mjs", ".cjs", ".ts", ".mts", ".cts"} { // added by the loader
		names = append(names, name+ext, name+"/index"+ext)
	}
	if js, ok := strings.CutSuffix(name, "js"); ok {
		names = append(names, js+"ts") // TypeScript files import each other as ./x.js
	}
	if f, b := r.findAny(dir, names, forOlder); b != nil {
		return f, b
	}
	return r.findAny(dir, names, onlyImport)
}

// Find4 is Find for the loader of Tailwind 4. In a package with files for both,
// an import statement prefers the ES module, and require() the other one.
func (r *Finder) Find4(dir, name string, isImport bool) (string, []byte) {
	names := []string{name}
	for _, folder := range []string{"", "/index"} {
		for _, ext := range []string{".js", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts"} {
			names = append(names, name+folder+ext)
		}
	}
	conditions := []string{"import", "require"}
	if !isImport {
		slices.Reverse(conditions)
	}
	for _, c := range conditions {
		if f, b := r.findAny(dir, names, rules{conditions: []string{"node", c}, exact: true}); b != nil {
			return f, b
		}
	}
	names = []string{name}
	if js, ok := strings.CutSuffix(name, "js"); ok {
		names = append(names, js+"ts")
	}
	return r.findAny(dir, names, forRequire)
}

func (r *Finder) findAny(dir string, names []string, how rules) (string, []byte) {
	for _, n := range names {
		if f, b := r.find(dir, n, how); b != nil {
			return f, b
		}
	}
	return "", nil
}

// RealPath is the path that a module has in Node: where it is when a link
// leads to it. That decides which packages it finds: pnpm makes a link of each
// package that a project has, and puts what the package needs next to the real
// one.
func RealPath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return p
}

// realPath is RealPath, and looks at each path only once.
func (r *Finder) realPath(p string) string { return once(r.real, p, RealPath) }

func once(known map[string]string, p string, find func(string) string) string {
	found, ok := known[p]
	if !ok {
		found = find(p)
		known[p] = found
	}
	return found
}

// RelPath shortens a path for messages when it is below the working directory.
func RelPath(p string) string {
	wd, err := os.Getwd()
	if err != nil {
		return p
	}
	for _, dir := range []string{wd, RealPath(wd)} {
		if rel, err := filepath.Rel(dir, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return rel
		}
	}
	return p
}

// RelPath is RelPath, and looks at each path only once.
func (r *Finder) RelPath(p string) string { return once(r.shown, p, RelPath) }

// resolve is Node's require.resolve(). The names of the steps below are those
// in its documentation.
func (r *Finder) resolve(dir, name string, how rules) (string, []byte) {
	if IsLocal(name) {
		p := From(dir, name)
		if how.exact {
			return p, r.read(p)
		}
		return r.fileOrDirectory(p, name)
	}
	if strings.HasPrefix(name, "#") { // LOAD_PACKAGE_IMPORTS
		root, p := r.scope(dir)
		if p == nil {
			return "", nil
		}
		target := how.entry(p.Imports, name)
		if target == "" || strings.HasPrefix(target, "#") {
			return "", nil
		}
		return r.resolve(root, target, how)
	}
	pkg, sub := packageOf(name)
	if pkg == "" {
		return "", nil
	}
	if root, p := r.scope(dir); p != nil && p.Name == pkg && p.Exports.set() {
		return r.export(root, p, sub, how)
	}
	for root := range r.places(dir, pkg) {
		p := r.packageJSON(root)
		if p != nil && p.Exports.set() {
			return r.export(root, p, sub, how)
		}
		file := filepath.Join(root, filepath.FromSlash(sub))
		if how.exact && sub != "" {
			if b := r.read(file); b != nil || p != nil { // require() goes on to the next one
				return file, b
			}
		} else if f, b := r.fileOrDirectory(file, name); b != nil {
			return f, b
		}
	}
	return "", nil
}

// places are the folders where a package can be for the files in dir, the nearest one first.
func (r *Finder) places(dir, pkg string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for up := dir; ; up = filepath.Dir(up) {
			if filepath.Base(up) != "node_modules" && !yield(filepath.Join(up, "node_modules", filepath.FromSlash(pkg))) {
				return
			}
			if up == filepath.Dir(up) {
				break
			}
		}
		if folder := ReadFile(r.lookFor).FromYarn(dir, pkg); folder != "" {
			yield(folder)
		}
	}
}

// packageOf splits the name of a module into that of its package and the rest. The
// package is "" if it can't be one.
func packageOf(name string) (pkg, sub string) {
	parts := strings.SplitN(name, "/", 3)
	n := 1
	if strings.HasPrefix(name, "@") {
		n = 2
	}
	if len(parts) < n || strings.Contains(name, `\`) {
		return "", ""
	}
	return strings.Join(parts[:n], "/"), strings.Join(parts[n:], "/")
}

// HasPackage reports whether the package of a module is installed for the files in dir.
func (r *Finder) HasPackage(dir, name string) bool {
	pkg, _ := packageOf(name)
	_, p := r.folder(dir, pkg)
	return pkg != "" && p != nil
}

// baseStyles are the names of the file with Tailwind 3's base styles in its package.
var baseStyles = []string{"tailwindcss/lib/css/preflight.css", "tailwindcss/src/css/preflight.css"}

// IsBaseStyles reports whether a path is that of this file, in a project that does not
// have the package. Configs read the file to change the styles, and go4wind has it.
func (r *Finder) IsBaseStyles(path string) bool {
	const folder = "/node_modules/"
	p := filepath.ToSlash(path)
	i := strings.LastIndex(p, folder)
	return i >= 0 && slices.Contains(baseStyles, p[i+len(folder):]) && !r.HasPackage(path[:i+1], "tailwindcss")
}

// BaseStyles returns such a path for require.resolve(name) in a file of the folder dir.
func (r *Finder) BaseStyles(dir, name string) (path string, ok bool) {
	path = filepath.Join(dir, "node_modules", filepath.FromSlash(name))
	return path, slices.Contains(baseStyles, name) && r.IsBaseStyles(path)
}

// maxKept is the length from which on a Finder does not keep the text of a file.
const maxKept = 1 << 20

// read returns the text of a file, or nil if there is none.
func (r *Finder) read(p string) []byte {
	if f, ok := r.files[p]; ok && !f.isLong {
		return f.text
	}
	b, err := r.Read(p)
	switch {
	case err != nil:
		b = nil
	case b == nil:
		b = []byte{}
	case len(b) >= maxKept:
		r.files[p] = readFile{isLong: true}
		return b
	}
	r.files[p] = readFile{text: b}
	return b
}

// lookFor is for [ReadFile.FromYarn], which only wants to know whether a file is there.
func (r *Finder) lookFor(p string) ([]byte, error) {
	if !r.files[p].isLong && r.read(p) == nil {
		return nil, fs.ErrNotExist
	}
	return nil, nil
}

// fileOrDirectory is LOAD_AS_FILE and LOAD_AS_DIRECTORY. name is what was
// imported: one that ends in a slash can't be a file.
func (r *Finder) fileOrDirectory(p, name string) (string, []byte) {
	switch name[strings.LastIndex(name, "/")+1:] {
	case "", ".", "..":
	default:
		if f, b := r.file(p); b != nil {
			return f, b
		}
	}
	if pkg := r.packageJSON(p); pkg != nil {
		if main, _ := pkg.Main.(string); main != "" {
			main = filepath.Join(p, filepath.FromSlash(main))
			if f, b := r.file(main); b != nil {
				return f, b
			}
			if f, b := r.index(main); b != nil {
				return f, b
			}
		}
	}
	return r.index(p)
}

// file is LOAD_AS_FILE.
func (r *Finder) file(p string) (string, []byte) {
	for _, ext := range []string{"", ".js", ".json"} {
		if b := r.read(p + ext); b != nil {
			return p + ext, b
		}
	}
	return "", nil
}

// index is LOAD_INDEX.
func (r *Finder) index(dir string) (string, []byte) {
	for _, name := range []string{"index.js", "index.json"} {
		if b := r.read(filepath.Join(dir, name)); b != nil {
			return filepath.Join(dir, name), b
		}
	}
	return "", nil
}

// Version returns the version of the package that the files of the directory dir
// find in node_modules for a module. If it is not installed, it returns what the
// nearest package.json asks for, such as "^4.12.0", or "".
func (r *Finder) Version(dir, name string) string {
	if v, ok := r.Installed(dir, name); ok {
		return v
	}
	pkg, _ := packageOf(name)
	for ; ; dir = filepath.Dir(dir) {
		if p := r.packageJSON(dir); p != nil {
			for _, d := range []any{p.Dependencies, p.DevDependencies} {
				d, _ := d.(map[string]any)
				if v, ok := d[pkg].(string); ok {
					return v
				}
			}
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}

// Installed returns the version of that package. ok is false if it is not installed.
func (r *Finder) Installed(dir, name string) (version string, ok bool) {
	pkg, _ := packageOf(name)
	_, p := r.folder(dir, pkg)
	if p == nil {
		return "", false
	}
	version, _ = p.Version.(string)
	return version, true
}

// Folder is where that package is, links followed, or "" if it is not installed.
func (r *Finder) Folder(dir, name string) string {
	pkg, _ := packageOf(name)
	folder, p := r.folder(dir, pkg)
	if p == nil {
		return ""
	}
	return r.realPath(folder)
}

func (r *Finder) folder(dir, pkg string) (string, *packageJSON) {
	for folder := range r.places(dir, pkg) {
		if p := r.packageJSON(folder); p != nil {
			return folder, p
		}
	}
	return "", nil
}

// HasOtherTailwind reports whether name is a module of Tailwind that a file has
// from another major version than the one given. That is so in a package that
// needs the other one and brings it along: the modules that are built in are not
// for it.
func (r *Finder) HasOtherTailwind(file, name, major string) bool {
	if name != "tailwindcss" && !strings.HasPrefix(name, "tailwindcss/") ||
		!strings.Contains(filepath.ToSlash(file), "/node_modules/") {
		return false
	}
	v, _ := r.Installed(filepath.Dir(file), "tailwindcss")
	return v != "" && !strings.HasPrefix(v, major+".")
}

// words are regular expressions that each begin with a word. Files can have megabytes, and
// looking for the word first is many times as fast.
type words []struct {
	word   string
	after  func(byte) bool // whether the word can come after this. The start of the text is fine too
	regexp *lazyregexp.Regexp
}

func (w words) isIn(src []byte) bool {
	for _, w := range w {
		for at := 0; ; at++ {
			i := bytes.Index(src[at:], []byte(w.word))
			if i < 0 {
				break
			}
			at += i
			if (at == 0 || w.after(src[at-1])) && w.regexp.Match(src[at:]) {
				return true
			}
		}
	}
	return false
}

func afterAll(byte) bool { return true }

// afterOther is \b in front of a letter.
func afterOther(c byte) bool {
	return c != '_' && (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z')
}

func afterStatement(c byte) bool { return strings.IndexByte("; \t\n\f\r", c) >= 0 }

// moduleSyntax is what the loader of Tailwind 3 takes for the syntax of an ES module.
var moduleSyntax = words{
	{"import", afterStatement, lazyregexp.New(`^import(?:[\s\w*,{}]*from|\s*["'*{]|\.meta\b)`)},
	{"export", afterStatement, lazyregexp.New(`^export\b\s*(?:[*{]|default|class|type|function|const|var|let|async function)`)},
}

// IsTypeScript reports whether a file is in TypeScript.
func IsTypeScript(file string) bool {
	return slices.Contains([]string{".ts", ".mts", ".cts"}, filepath.Ext(file))
}

// HasModuleSyntax reports whether a file looks like an ES module to the loader of
// Tailwind 3.
func HasModuleSyntax(src []byte) bool { return moduleSyntax.isIn(src) }

// saysES is what Node looks for in the text of a CommonJS file to find the export __esModule,
// or those of another file that this one passes on.
var saysES = words{
	{"exports", afterOther, lazyregexp.New(`^exports\s*(?:\.\s*|\[\s*["']|,\s*["'])__esModule`)},
	{"module.exports", afterOther, lazyregexp.New(`^module\.exports\s*=\s*(?:require\b|\{[^{}]*__esModule)`)},
	{"__export", afterAll, lazyregexp.New(`^__export(?:Star)?\(\s*require\b`)},
	{"...", afterAll, lazyregexp.New(`^\.\.\.\s*require\b`)},
}

// SaysES reports whether an import of a CommonJS file can have the name __esModule in Node. It
// does not if the file only gets that export when it runs, such as one that esbuild has made.
func SaysES(src []byte) bool { return saysES.isIn(src) }

// passesOn is where Node finds that a CommonJS file has the exports of another one.
var passesOn = words{
	{"module.exports", afterOther, lazyregexp.New(`^module\.exports\s*=\s*require\b`)},
	{"__export", afterAll, lazyregexp.New(`^__export(?:Star)?\(\s*require\b`)},
	{"...", afterAll, lazyregexp.New(`^\.\.\.\s*require\b`)},
	{"Object.keys", afterOther, lazyregexp.New(`^Object\.keys\(`)}, // as Babel writes it
}

// LacksExport reports whether it is certain that Node finds no export with this name in the
// text of a CommonJS file.
func LacksExport(src []byte, name string) bool {
	return !bytes.Contains(src, []byte(name)) && !passesOn.isIn(src)
}

// IsForNode reports whether the loader of Tailwind 3 lets Node run a file, and
// compiles it only if that fails.
func (r *Finder) IsForNode(file string, src []byte) bool {
	switch filepath.Ext(file) {
	case ".cjs", ".json":
		return true
	case ".js":
		return !HasModuleSyntax(src) && r.PackageType(file) != "module"
	}
	return false
}

// PackageType is the "type" in the nearest package.json: "module" when files with the
// extension .js are ES modules.
func (r *Finder) PackageType(file string) string {
	for dir := filepath.Dir(file); ; dir = filepath.Dir(dir) {
		if p := r.packageJSON(dir); p != nil {
			s, _ := p.Type.(string)
			return s
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}

// packageJSON is what matters here of the package.json of a package.
type packageJSON struct {
	Name, Main, Version, Type     any
	Dependencies, DevDependencies any
	Exports, Imports              value
}

func (r *Finder) packageJSON(dir string) *packageJSON {
	p, ok := r.packages[dir]
	if !ok {
		if b := r.read(filepath.Join(dir, "package.json")); b != nil {
			p = &packageJSON{}
			_ = json.Unmarshal(b, p)
		}
		r.packages[dir] = p
	}
	return p
}

// scope finds the package that a directory is in.
func (r *Finder) scope(dir string) (string, *packageJSON) {
	for ; filepath.Base(dir) != "node_modules"; dir = filepath.Dir(dir) {
		if p := r.packageJSON(dir); p != nil {
			return dir, p
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	return "", nil
}

// export is LOAD_PACKAGE_EXPORTS.
func (r *Finder) export(root string, p *packageJSON, sub string, how rules) (string, []byte) {
	target := how.packageExport(p.Exports, sub)
	if target == "" {
		return "", nil
	}
	target = filepath.Join(root, filepath.FromSlash(target))
	return target, r.read(target)
}

// value is a part of the "exports" or "imports" of a package.json: a string, a
// list, or an object, whose keys have an order that matters.
type value struct {
	str  string
	list []value
	keys []string
	vals []value
}

func (v value) set() bool { return v.str != "" || v.list != nil || v.keys != nil }

func (v *value) UnmarshalJSON(b []byte) error {
	switch b[0] {
	case '"':
		return json.Unmarshal(b, &v.str)
	case '[':
		v.list = []value{}
		return json.Unmarshal(b, &v.list)
	case '{':
		v.keys = []string{}
		d := json.NewDecoder(bytes.NewReader(b))
		if _, err := d.Token(); err != nil {
			return err
		}
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return err
			}
			var e value
			if err := d.Decode(&e); err != nil {
				return err
			}
			v.keys, v.vals = append(v.keys, k.(string)), append(v.vals, e)
		}
	}
	return nil
}

// packageExport looks a subpath up in the "exports" of a package.json.
func (how rules) packageExport(e value, sub string) string {
	if len(e.keys) == 0 || !strings.HasPrefix(e.keys[0], ".") {
		if sub != "" {
			return ""
		}
		return how.target(e, "")
	}
	key := "."
	if sub != "" {
		key = "./" + sub
	}
	return how.entry(e, key)
}

// entry looks up a key, which can also match one with a *.
func (how rules) entry(e value, key string) string {
	if i := slices.Index(e.keys, key); i >= 0 {
		return how.target(e.vals[i], "")
	}
	found, longest := "", -1
	for i, k := range e.keys {
		before, after, ok := strings.Cut(k, "*")
		if ok && len(before) > longest && len(key) >= len(k) && strings.HasPrefix(key, before) && strings.HasSuffix(key, after) {
			found, longest = how.target(e.vals[i], key[len(before):len(key)-len(after)]), len(before)
		}
	}
	return found
}

// target is what an entry leads to; star is what its * stands for.
func (how rules) target(v value, star string) string {
	if v.str != "" {
		return strings.ReplaceAll(v.str, "*", star)
	}
	for _, e := range v.list {
		if t := how.target(e, star); t != "" {
			return t
		}
	}
	for i, k := range v.keys {
		if k == "default" || slices.Contains(how.conditions, k) {
			if t := how.target(v.vals[i], star); t != "" {
				return t
			}
		}
	}
	return ""
}
