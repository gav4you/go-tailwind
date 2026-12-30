package go4windjs

// The parts of Node that configs and plugins use while they are set up: paths,
// reading files, the environment. Everything else that Node has is an error,
// but only when it is used, because packages import more than they need for a
// config.

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsuri"
	"github.com/gav4you/go4wind/tailwind"
)

// setGlobals defines Node's global names that goja does not have.
func (e *engine) setGlobals() {
	g := e.vm.GlobalObject()
	// later makes the value when a config or a package asks for it.
	later := func(name string, value func() goja.Value) {
		get := func(goja.FunctionCall) goja.Value {
			v := value()
			e.hide(g, name, v)
			return v
		}
		set := func(c goja.FunctionCall) goja.Value {
			e.hide(g, name, c.Argument(0))
			return goja.Undefined()
		}
		_ = g.DefineAccessorProperty(name, e.vm.ToValue(get), e.vm.ToValue(set), goja.FLAG_TRUE, goja.FLAG_FALSE)
	}
	later("console", e.consoleObject)
	later("process", func() goja.Value { return e.process() })
	later("Buffer", func() goja.Value { return e.bufferClass() })
	later("URL", e.urlClass)
	later("TextEncoder", e.textEncoder)
	later("TextDecoder", e.textDecoder)
	later("performance", e.performance)
	later("navigator", e.navigator)
	for name, v := range map[string]any{
		"global": g,
		"structuredClone": e.function("structuredClone", func(c goja.FunctionCall) goja.Value {
			if len(c.Arguments) == 0 {
				e.throwCode("TypeError", "ERR_MISSING_ARGS", `The "value" argument must be specified`)
			}
			return e.clone(c.Argument(0))
		}),
		"atob": e.function("atob", func(c goja.FunctionCall) goja.Value {
			s, ok := jsuri.Atob(c.Argument(0).String())
			if !ok {
				e.throw("The string to be decoded is not correctly encoded.")
			}
			return e.vm.ToValue(s)
		}),
		"btoa": e.function("btoa", func(c goja.FunctionCall) goja.Value {
			s, ok := jsuri.Btoa(c.Argument(0).String())
			if !ok {
				e.throw("Invalid character")
			}
			return e.vm.ToValue(s)
		}),
	} {
		e.hide(g, name, v)
	}
	for _, name := range strings.Fields(`AbortController AbortSignal Blob BroadcastChannel ByteLengthQueuingStrategy
		CompressionStream CountQueuingStrategy Crypto CryptoKey CustomEvent DOMException DecompressionStream Event EventTarget
		File FormData Headers MessageChannel MessageEvent MessagePort Navigator Performance PerformanceEntry PerformanceObserver
		ReadableStream Request Response SubtleCrypto TextDecoderStream TextEncoderStream TransformStream URLSearchParams
		WebAssembly WebSocket WritableStream crypto fetch`) {
		later(name, func() goja.Value { return e.unavailable(name) })
	}
}

func (e *engine) performance() goja.Value {
	o := e.vm.NewObject()
	set(o, "now", e.function("now", func(goja.FunctionCall) goja.Value {
		return e.vm.ToValue(float64(e.now().Sub(e.start).Nanoseconds()) / 1e6)
	}))
	e.lacks(o, "performance", "getEntries getEntriesByName getEntriesByType mark measure timerify timeOrigin toJSON")
	return o
}

// navigator is what Node has under this name from version 21 on. Packages look at it to find
// out if they run in a browser.
func (e *engine) navigator() goja.Value {
	var platform string
	switch arch := jsmodule.Arch(); jsmodule.Platform() {
	case "darwin":
		platform = "MacIntel"
	case "win32":
		platform = "Win32"
	default:
		platform = system() + " " + cmp.Or(map[string]string{"x64": "x86_64", "ia32": "i686"}[arch], arch)
	}
	return e.toJS(tailwind.NewObj("hardwareConcurrency", runtime.NumCPU(), "language", "en-US", "languages", []string{"en-US"},
		"userAgent", "Node.js/22", "platform", platform))
}

// nodeModule returns one of Node's modules by its name without "node:", or nil.
func (e *engine) nodeModule(name string) goja.Value {
	switch name {
	case "path", "path/posix":
		return e.pathModule()
	case "fs":
		return e.fsModule()
	case "url":
		return e.urlModule()
	case "module":
		return e.moduleModule()
	case "os":
		return e.osModule()
	case "util":
		return e.utilModule()
	case "events":
		return e.eventsModule()
	case "assert", "assert/strict":
		return e.assertModule()
	case "process":
		return e.process()
	}
	if !jsmodule.IsNode(name) {
		return nil
	}
	o := e.vm.NewObject()
	_ = o.SetPrototype(e.vm.NewDynamicObject(&missing{e, name, map[string]goja.Value{}}))
	global := func(names ...string) {
		for _, n := range names {
			set(o, n, e.vm.Get(n))
		}
	}
	switch name {
	case "async_hooks":
		set(o, "AsyncLocalStorage", e.asyncLocalStorage())
	case "buffer":
		global("Buffer", "atob", "btoa")
	case "crypto":
		set(o, "createHash", e.function("createHash", e.createHash))
	case "perf_hooks":
		global("performance")
	case "timers":
		global("setTimeout", "setInterval", "setImmediate", "clearTimeout", "clearInterval", "clearImmediate")
	case "tty":
		set(o, "isatty", e.function("isatty", func(goja.FunctionCall) goja.Value { return e.vm.ToValue(false) }))
	}
	return o
}

// missing is where a module of Node looks for what this package does not have.
type missing struct {
	e      *engine
	module string
	values map[string]goja.Value
}

func (m *missing) Get(key string) goja.Value {
	switch key {
	case "default", "__esModule", "then", "constructor", "toString", "valueOf", "toJSON", "hasOwnProperty":
		return m.e.vm.Get("Object").(*goja.Object).Get("prototype").(*goja.Object).Get(key)
	}
	if m.values[key] == nil {
		m.values[key] = m.e.unavailable(m.module + "." + key)
	}
	return m.values[key]
}
func (m *missing) Has(string) bool             { return false }
func (m *missing) Set(string, goja.Value) bool { return false }
func (m *missing) Delete(string) bool          { return true }
func (m *missing) Keys() []string              { return nil }

// functions defines functions on o.
func (e *engine) functions(o *goja.Object, fns map[string]func(c goja.FunctionCall) goja.Value) {
	for _, name := range slices.Sorted(maps.Keys(fns)) {
		set(o, name, e.function(name, fns[name]))
	}
}

// unavailable is the value of something that Node has and this package does
// not. A file may look at it, keep it and derive a class from it, as packages do
// with what they need for other things than a config. Using it is an error.
func (e *engine) unavailable(name string) goja.Value {
	use := func() goja.Value {
		e.throw("Node's %s is not available in go4wind's JavaScript engine", name)
		return nil
	}
	target := e.vm.ToValue(func(goja.ConstructorCall) *goja.Object { use(); return nil }).(*goja.Object)
	primitive := e.vm.Get("Symbol").(*goja.Object).Get("toPrimitive")
	return e.vm.ToValue(e.vm.NewProxy(target, &goja.ProxyTrapConfig{
		Get: func(target *goja.Object, key string, _ goja.Value) goja.Value {
			switch key {
			case "toString", "valueOf", "toJSON":
				return use()
			case "default", "__esModule", "then":
				return goja.Undefined()
			}
			if v := target.Get(key); v != nil {
				return v
			}
			return e.unavailable(name + "." + key)
		},
		GetSym: func(target *goja.Object, key *goja.Symbol, _ goja.Value) goja.Value {
			if primitive.SameAs(key) {
				return use()
			}
			return target.GetSymbol(key)
		},
	}))
}

// lacks defines the names that a module of Node has but not this package.
func (e *engine) lacks(o *goja.Object, module string, names string) {
	for _, name := range strings.Fields(names) {
		set(o, name, e.unavailable(module+"."+name))
	}
}

// text is an argument that must be a string.
func (e *engine) text(c goja.FunctionCall, i int) string {
	v := c.Argument(i)
	if !goja.IsString(v) {
		panic(e.vm.NewTypeError("The argument must be of type string. Received %s", v))
	}
	return v.String()
}

// ---- path ----

func (e *engine) pathModule() goja.Value {
	if b, ok := e.builtins["path"]; ok {
		return b.exports
	}
	texts := func(c goja.FunctionCall) []string {
		out := make([]string, len(c.Arguments))
		for i := range out {
			out[i] = e.text(c, i)
		}
		return out
	}
	fromGo := func(s string, err error) goja.Value {
		if err != nil {
			e.throw("%v", err)
		}
		return e.vm.ToValue(s)
	}
	o := e.vm.NewObject()
	set(o, "sep", "/")
	set(o, "delimiter", ":")
	e.functions(o, map[string]func(c goja.FunctionCall) goja.Value{
		"join":       func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(jsmodule.Join(texts(c)...)) },
		"resolve":    func(c goja.FunctionCall) goja.Value { return fromGo(jsmodule.Resolve(texts(c)...)) },
		"normalize":  func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(jsmodule.Normalize(e.text(c, 0))) },
		"dirname":    func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(jsmodule.Dirname(e.text(c, 0))) },
		"extname":    func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(jsmodule.Extname(e.text(c, 0))) },
		"isAbsolute": func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(jsmodule.IsAbs(e.text(c, 0))) },
		"relative": func(c goja.FunctionCall) goja.Value {
			return fromGo(jsmodule.Relative(e.text(c, 0), e.text(c, 1)))
		},
		"basename": func(c goja.FunctionCall) goja.Value {
			suffix := ""
			if len(c.Arguments) > 1 {
				suffix = e.text(c, 1)
			}
			return e.vm.ToValue(jsmodule.Basename(e.text(c, 0), suffix))
		},
		"parse": func(c goja.FunctionCall) goja.Value {
			p := filepath.ToSlash(e.text(c, 0))
			base := jsmodule.Basename(p, "")
			dir, root := "", ""
			if strings.Contains(strings.TrimRight(p, "/"), "/") {
				dir = jsmodule.Dirname(p)
			}
			if strings.HasPrefix(p, "/") {
				root = "/"
				if dir == "" {
					dir = "/"
				}
			}
			ext := jsmodule.Extname(p)
			return e.toJS(tailwind.NewObj("root", root, "dir", dir, "base", base, "ext", ext, "name", strings.TrimSuffix(base, ext)))
		},
		"format": func(c goja.FunctionCall) goja.Value {
			p, _ := e.toGo(c.Argument(0)).(*tailwind.Obj)
			part := func(k string) string {
				v, _ := p.Get(k)
				s, _ := v.(string)
				return s
			}
			base, dir := part("base"), part("dir")
			if ext := part("ext"); base == "" {
				if ext != "" && ext[0] != '.' {
					ext = "." + ext
				}
				base = part("name") + ext
			}
			switch {
			case dir == "":
				return e.vm.ToValue(part("root") + base)
			case dir == part("root"):
				return e.vm.ToValue(dir + base)
			}
			return e.vm.ToValue(dir + "/" + base)
		},
	})
	set(o, "posix", o)
	e.builtins["path"] = &builtin{o}
	// Paths have slashes here on Windows too, so there the functions for Windows are these.
	windows := o
	if jsmodule.Platform() != "win32" {
		windows = e.vm.NewObject()
		set(windows, "sep", `\`)
		set(windows, "delimiter", ";")
		set(windows, "posix", o)
		set(windows, "win32", windows)
		e.lacks(windows, "path.win32", "basename dirname extname format isAbsolute join normalize parse relative resolve")
	}
	set(o, "win32", windows)
	return o
}

// ---- fs ----

func (e *engine) fsModule() goja.Value {
	// name is a path, a file: URL, or an object of the class URL.
	name := func(c goja.FunctionCall) string {
		v := c.Argument(0)
		if o, ok := v.(*goja.Object); ok {
			v = o.Get("href")
		}
		if isNullish(v) {
			err := e.vm.NewTypeError("The \"path\" argument must be of type string or an instance of Buffer or URL. Received %s", v)
			set(err, "code", "ERR_INVALID_ARG_TYPE")
			panic(err)
		}
		s := v.String()
		if strings.HasPrefix(s, "file:") {
			return e.filePath(s)
		}
		return s
	}
	fsError := func(err error, call, file string) {
		err = jsmodule.Missing(err)
		code, text := "EIO", err.Error()
		switch {
		case err != syscall.ENOTDIR && errors.Is(err, os.ErrNotExist): // on Windows, that is one of these too
			code, text = "ENOENT", "no such file or directory"
		case errors.Is(err, syscall.ENOTDIR):
			code, text = "ENOTDIR", "not a directory"
		case errors.Is(err, syscall.EISDIR):
			code, text = "EISDIR", "illegal operation on a directory"
		case errors.Is(err, os.ErrPermission):
			code, text = "EACCES", "permission denied"
		}
		x := e.newError(fmt.Sprintf("%s: %s, %s '%s'", code, text, call, file))
		set(x, "code", code)
		panic(x)
	}
	stat := func(call string, f func(string) (os.FileInfo, error)) func(c goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			i, err := f(name(c))
			e.look(name(c))
			if err = jsmodule.Missing(err); err != nil {
				if o, ok := c.Argument(1).(*goja.Object); ok && os.IsNotExist(err) {
					if v := o.Get("throwIfNoEntry"); v != nil && !v.ToBoolean() {
						return goja.Undefined()
					}
				}
				fsError(err, call, name(c))
			}
			return e.fileInfo(i)
		}
	}
	read := func(c goja.FunctionCall) []byte {
		abs, err := filepath.Abs(name(c))
		if err != nil {
			e.throw("%v", err)
		}
		b, err := e.readLooked(abs)
		if err != nil && !e.v4 && e.finder.IsBaseStyles(abs) {
			b, err = []byte(tailwind.Preflight()), nil
		}
		if err != nil {
			fsError(err, "open", name(c))
		}
		return b
	}
	// What openSync opened: the first file has the number 3, because Node has 0 to 2 for
	// the standard input and output. A closed file is nil.
	type opened struct {
		name string
		rest []byte // what readSync gives next
		data []byte
	}
	var files []*opened
	file := func(c goja.FunctionCall, call string) (f *opened, i int) {
		fd := c.Argument(0)
		if !goja.IsNumber(fd) {
			e.throwCode("TypeError", "ERR_INVALID_ARG_TYPE", fmt.Sprintf(`The "fd" argument must be of type number. Received %s`, fd))
		}
		if n := fd.ToFloat() - 3; n >= 0 && n < float64(len(files)) {
			f, i = files[int(n)], int(n)
		}
		if f == nil {
			e.throwCode("Error", "EBADF", "EBADF: bad file descriptor, "+call)
		}
		return f, i
	}

	o := e.vm.NewObject()
	e.functions(o, map[string]func(c goja.FunctionCall) goja.Value{
		"openSync": func(c goja.FunctionCall) goja.Value {
			if flags := c.Argument(1).String(); !slices.Contains([]string{"undefined", "r", "rs", "0"}, flags) {
				e.throw("go4wind's JavaScript engine can only open files to read them, not with the flags %q", flags)
			}
			b := read(c)
			files = append(files, &opened{name(c), b, b})
			return e.vm.ToValue(len(files) + 2)
		},
		"readSync": func(c goja.FunctionCall) goja.Value {
			f, _ := file(c, "read")
			b := e.bytes(c.Argument(1))
			from, size, at := c.Argument(2), c.Argument(3), c.Argument(4)
			if o, ok := from.(*goja.Object); ok {
				from, size, at = o.Get("offset"), o.Get("length"), o.Get("position")
			}
			if !isNullish(from) {
				b = b[e.offset(from, "offset", 0, len(b)):]
			}
			if !isNullish(size) {
				b = b[:e.offset(size, "length", 0, len(b))]
			}
			if !isNullish(at) && at.ToInteger() >= 0 {
				return e.vm.ToValue(copy(b, f.data[within(at.ToFloat(), len(f.data)):]))
			}
			n := copy(b, f.rest)
			f.rest = f.rest[n:]
			return e.vm.ToValue(n)
		},
		"fstatSync": func(c goja.FunctionCall) goja.Value {
			f, _ := file(c, "fstat")
			i, err := jsmodule.Stat(f.name)
			if err != nil {
				fsError(err, "fstat", f.name)
			}
			return e.fileInfo(i)
		},
		"closeSync": func(c goja.FunctionCall) goja.Value {
			_, i := file(c, "close")
			files[i] = nil
			return goja.Undefined()
		},
		"accessSync": func(c goja.FunctionCall) goja.Value {
			if e.offset(c.Argument(1), "mode", 0, 7)&^4 != 0 {
				e.throw("go4wind's JavaScript engine can't find out if a file can be written to or run")
			}
			_, err := jsmodule.Stat(name(c))
			e.look(name(c))
			if err != nil {
				fsError(err, "access", name(c))
			}
			return goja.Undefined()
		},
		"readFileSync": func(c goja.FunctionCall) goja.Value {
			var b []byte
			if goja.IsNumber(c.Argument(0)) {
				f, _ := file(c, "read")
				b, f.rest = f.rest, nil
			} else {
				b = read(c)
			}
			encoding := c.Argument(1)
			if o, ok := encoding.(*goja.Object); ok {
				encoding = o.Get("encoding")
			}
			if !isTrue(encoding) {
				return e.buffer(b)
			}
			return e.decode(b, e.encoding(encoding))
		},
		"existsSync": func(c goja.FunctionCall) goja.Value {
			if isNullish(c.Argument(0)) {
				return e.vm.ToValue(false)
			}
			_, err := jsmodule.Stat(name(c))
			e.look(name(c))
			return e.vm.ToValue(err == nil)
		},
		"statSync":  stat("stat", jsmodule.Stat),
		"lstatSync": stat("lstat", os.Lstat),
		"readdirSync": func(c goja.FunctionCall) goja.Value {
			recursive, types := false, false
			if o, ok := c.Argument(1).(*goja.Object); ok {
				recursive, types = isTrue(o.Get("recursive")), isTrue(o.Get("withFileTypes"))
			}
			// Like Node: folder by folder, those in a folder after all of its files,
			// and links to folders too
			root := name(c)
			items := []any{}
			for dirs := []string{root}; len(dirs) > 0; dirs = dirs[1:] {
				dir := dirs[0]
				entries, err := jsmodule.ReadDir(dir)
				e.look(dir + string(filepath.Separator))
				if i, e := os.Stat(dir); err != nil && e == nil && !i.IsDir() {
					err = syscall.ENOTDIR // Windows has several errors for this
				}
				if err != nil {
					fsError(err, "scandir", dir)
				}
				for _, d := range entries {
					file := jsmodule.Join(dir, d.Name())
					if types {
						entry := e.fileType(d.Type())
						set(entry, "name", d.Name())
						set(entry, "parentPath", dir)
						items = append(items, entry)
					} else if dir == root {
						items = append(items, d.Name())
					} else {
						rel, err := jsmodule.Relative(root, file)
						if err != nil {
							e.throw("%v", err)
						}
						items = append(items, rel)
					}
					if recursive {
						if i, err := jsmodule.Stat(file); err == nil && i.IsDir() {
							dirs = append(dirs, file)
						}
					}
				}
			}
			return e.vm.NewArray(items...)
		},
		"realpathSync": func(c goja.FunctionCall) goja.Value {
			p, err := filepath.Abs(name(c))
			if err == nil {
				p, err = filepath.EvalSymlinks(p)
			}
			if err != nil {
				fsError(err, "lstat", name(c))
			}
			e.isUnsteady = true // a link can lead to another place
			return e.vm.ToValue(filepath.ToSlash(p))
		},
	})
	e.lacks(o, "fs", `access appendFile appendFileSync chmod chmodSync chown chownSync close copyFile
		copyFileSync cp cpSync createReadStream createWriteStream exists fchmod fstat fsync ftruncate futimes glob globSync
		link linkSync lstat mkdir mkdirSync mkdtemp mkdtempSync open opendir opendirSync read readFile readdir
		readlink readlinkSync realpath rename renameSync rm rmSync rmdir rmdirSync stat statfs symlink symlinkSync truncate
		truncateSync unlink unlinkSync unwatchFile utimes utimesSync watch watchFile write writeFile writeFileSync writeSync`)
	promises := e.vm.NewObject()
	e.lacks(promises, "fs/promises", `access appendFile chmod copyFile cp lstat mkdir mkdtemp open opendir readFile readdir
		readlink realpath rename rm rmdir stat symlink unlink utimes watch writeFile`)
	set(o, "promises", promises)
	set(o, "constants", e.toJS(tailwind.NewObj(
		"F_OK", 0, "X_OK", 1, "W_OK", 2, "R_OK", 4, "COPYFILE_EXCL", 1, "COPYFILE_FICLONE", 2, "COPYFILE_FICLONE_FORCE", 4,
		"O_RDONLY", 0, "O_WRONLY", 1, "O_RDWR", 2, "O_CREAT", 64, "O_EXCL", 128, "O_TRUNC", 512, "O_APPEND", 1024,
		"S_IFMT", 0o170000, "S_IFREG", 0o100000, "S_IFDIR", 0o40000, "S_IFLNK", 0o120000,
	)))
	return o
}

// lookedAt is what a file has that JavaScript only looked at.
type lookedAt struct {
	path string
	data []byte
	err  error
}

// look lets the reader of the config know of a file or folder that JavaScript looks at
// without reading it. A build follows all that its reader is asked for: see deps.read in
// go4wind, also about a separator at the end of the path.
func (e *engine) look(path string) {
	abs, err := filepath.Abs(path)
	if path == "" || err != nil {
		return
	}
	if os.IsPathSeparator(path[len(path)-1]) {
		abs = strings.TrimSuffix(abs, string(filepath.Separator)) + string(filepath.Separator)
	}
	data, err := e.finder.Read(abs)
	e.looked = lookedAt{abs, data, err}
}

// readLooked reads a file. Many plugins do that right after they have looked at it.
func (e *engine) readLooked(abs string) ([]byte, error) {
	l := e.looked
	if e.looked = (lookedAt{}); l.path == abs {
		return l.data, l.err
	}
	return e.finder.Read(abs)
}

func (e *engine) fileType(mode os.FileMode) *goja.Object {
	o := e.vm.NewObject()
	for name, is := range map[string]bool{
		"isFile": mode.IsRegular(), "isDirectory": mode.IsDir(), "isSymbolicLink": mode&os.ModeSymlink != 0,
		"isFIFO": mode&os.ModeNamedPipe != 0, "isSocket": mode&os.ModeSocket != 0,
		"isCharacterDevice": mode&os.ModeCharDevice != 0, "isBlockDevice": mode&os.ModeDevice != 0 && mode&os.ModeCharDevice == 0,
	} {
		set(o, name, e.function(name, func(goja.FunctionCall) goja.Value { return e.vm.ToValue(is) }))
	}
	return o
}

func (e *engine) fileInfo(i os.FileInfo) goja.Value {
	o := e.fileType(i.Mode())
	kind := map[fs.FileMode]int{0: 0o100000, fs.ModeDir: 0o40000, fs.ModeSymlink: 0o120000}[i.Mode().Type()]
	set(o, "mode", kind|int(i.Mode().Perm()))
	set(o, "size", i.Size())
	e.isUnsteady = e.isUnsteady || i.Mode()&fs.ModeSymlink != 0
	ms := float64(i.ModTime().UnixNano()) / 1e6
	for name, value := range map[string]func() goja.Value{
		"mtimeMs": func() goja.Value { return e.vm.ToValue(ms) },
		"mtime": func() goja.Value {
			date, err := e.vm.New(e.vm.Get("Date"), e.vm.ToValue(math.Round(ms)))
			if err != nil {
				panic(err)
			}
			return date
		},
	} {
		get := e.function("get", func(goja.FunctionCall) goja.Value {
			e.isUnsteady = true // a file can get another time and stay as it is
			return value()
		})
		_ = o.DefineAccessorProperty(name, get, nil, goja.FLAG_TRUE, goja.FLAG_TRUE)
	}
	return o
}

// ---- url ----

func (e *engine) urlModule() goja.Value {
	o := e.vm.NewObject()
	set(o, "URL", e.vm.Get("URL"))
	e.functions(o, map[string]func(c goja.FunctionCall) goja.Value{
		"fileURLToPath": func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(e.filePath(c.Argument(0).String())) },
		"pathToFileURL": func(c goja.FunctionCall) goja.Value {
			href, err := jsmodule.PathToFileURL(e.text(c, 0))
			if err != nil {
				e.throw("%v", err)
			}
			return e.newURL(href)
		},
	})
	e.lacks(o, "url", "parse format resolve domainToASCII domainToUnicode urlToHttpOptions")
	return o
}

func (e *engine) newURL(href string) goja.Value {
	o, err := e.vm.New(e.vm.Get("URL"), e.vm.ToValue(href))
	if err != nil {
		panic(err)
	}
	return o
}

// urlClass is the class URL. The properties of a URL can be read but not set.
func (e *engine) urlClass() goja.Value {
	class := e.vm.ToValue(func(c goja.ConstructorCall) *goja.Object {
		s := c.Argument(0).String()
		u, err := url.Parse(s)
		if base := c.Argument(1); err == nil && !isNullish(base) {
			var b *url.URL
			if b, err = url.Parse(base.String()); err == nil {
				u = b.ResolveReference(u)
			}
		}
		if err != nil || u.Scheme == "" {
			x := e.vm.NewTypeError("Invalid URL")
			set(x, "code", "ERR_INVALID_URL")
			panic(x)
		}
		if u.Path == "" && u.Host != "" {
			u.Path = "/"
		}
		href, pathname := u.String(), u.EscapedPath()
		if path, ok := strings.CutPrefix(s, "file:"); ok {
			if file, ok := jsmodule.NewURL(path); ok {
				href, pathname = file, strings.TrimPrefix(file, "file://")
			}
		}
		password, _ := u.User.Password()
		search, hash, origin := "", "", "null"
		if u.RawQuery != "" {
			search = "?" + u.RawQuery
		}
		if u.Fragment != "" {
			hash = "#" + u.EscapedFragment()
		}
		if u.Scheme != "file" && u.Host != "" {
			origin = u.Scheme + "://" + u.Host
		}
		for k, v := range map[string]string{
			"href": href, "protocol": u.Scheme + ":", "username": u.User.Username(), "password": password, "host": u.Host,
			"hostname": u.Hostname(), "port": u.Port(), "pathname": pathname, "search": search, "hash": hash, "origin": origin,
		} {
			_ = c.This.DefineDataProperty(k, e.vm.ToValue(v), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_TRUE)
		}
		return nil
	}).(*goja.Object)
	href := e.function("toString", func(c goja.FunctionCall) goja.Value { return c.This.ToObject(e.vm).Get("href") })
	proto := class.Get("prototype").(*goja.Object)
	e.hide(proto, "toString", href)
	e.hide(proto, "toJSON", href)
	return class
}

// ---- module, os, util ----

func (e *engine) moduleModule() goja.Value {
	o := e.vm.NewObject()
	set(o, "createRequire", e.function("createRequire", func(c goja.FunctionCall) goja.Value {
		v := c.Argument(0)
		if u, ok := v.(*goja.Object); ok {
			v = u.Get("href")
		}
		p := v.String()
		if strings.HasPrefix(p, "file:") {
			p = e.filePath(p)
		}
		if !jsmodule.IsAbs(p) {
			e.throw("createRequire() needs an absolute path or a file: URL, not %q", p)
		}
		file, err := jsmodule.Resolve(p)
		if err != nil {
			e.throw("%v", err)
		}
		if strings.HasSuffix(filepath.ToSlash(p), "/") {
			file += "/noop.js" // the name that Node takes for a file in the folder
		}
		file = filepath.Clean(file)
		return e.requireFunc(&module{file: file, name: jsmodule.RelPath(file), loader: node})
	}))
	set(o, "builtinModules", e.toJS([]string{"fs", "module", "os", "path", "process", "url", "util"}))
	set(o, "globalPaths", e.vm.NewArray()) // folders that Node also looks in, and this engine doesn't
	return o
}

// system is the name that the operating system has for itself.
func system() string {
	name := jsmodule.Platform()
	return cmp.Or(map[string]string{"win32": "Windows_NT", "darwin": "Darwin", "linux": "Linux",
		"freebsd": "FreeBSD", "netbsd": "NetBSD", "openbsd": "OpenBSD", "sunos": "SunOS"}[name], name)
}

func (e *engine) osModule() goja.Value {
	o := e.vm.NewObject()
	set(o, "EOL", "\n")
	constant := func(name, v string) {
		set(o, name, e.function(name, func(goja.FunctionCall) goja.Value { return e.vm.ToValue(v) }))
	}
	home, _ := os.UserHomeDir()
	constant("homedir", filepath.ToSlash(home))
	constant("platform", jsmodule.Platform())
	constant("release", "")
	constant("tmpdir", filepath.ToSlash(os.TempDir()))
	constant("arch", jsmodule.Arch())
	constant("type", system())
	set(o, "cpus", e.function("cpus", func(goja.FunctionCall) goja.Value {
		list := make([]any, runtime.NumCPU())
		for i := range list {
			list[i] = tailwind.NewObj("model", "", "speed", 0)
		}
		return e.toJS(list)
	}))
	e.lacks(o, "os", "constants endianness freemem hostname loadavg networkInterfaces totalmem uptime userInfo version")
	return o
}

func (e *engine) utilModule() goja.Value {
	o := e.vm.NewObject()
	inspect := e.function("inspect", func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(e.show(c.Argument(0))) })
	custom := e.vm.Get("Symbol").(*goja.Object)
	symbolFor, _ := goja.AssertFunction(custom.Get("for"))
	set(inspect, "custom", e.call(symbolFor, e.vm.ToValue("nodejs.util.inspect.custom")))
	set(o, "inspect", inspect)
	e.functions(o, map[string]func(c goja.FunctionCall) goja.Value{
		"debuglog": func(goja.FunctionCall) goja.Value {
			return e.function("debuglog", func(goja.FunctionCall) goja.Value { return goja.Undefined() })
		},
		"promisify": e.promisify,
		"deprecate": func(c goja.FunctionCall) goja.Value { return c.Argument(0) },
		"format":    func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(e.format(c.Arguments)) },
		"inherits": func(c goja.FunctionCall) goja.Value {
			child, parent := c.Argument(0).ToObject(e.vm), c.Argument(1).ToObject(e.vm)
			e.hide(child, "super_", parent)
			if err := child.Get("prototype").ToObject(e.vm).SetPrototype(parent.Get("prototype").ToObject(e.vm)); err != nil {
				panic(err)
			}
			return goja.Undefined()
		},
	})
	set(o, "TextEncoder", e.vm.Get("TextEncoder"))
	set(o, "TextDecoder", e.vm.Get("TextDecoder"))
	e.lacks(o, "util", "callbackify isDeepStrictEqual parseArgs stripVTControlCharacters styleText types")
	return o
}

// promisify is util.promisify: a function that ends with a callback(error,
// value) as one that returns a promise.
func (e *engine) promisify(c goja.FunctionCall) goja.Value {
	f, ok := goja.AssertFunction(c.Argument(0))
	if !ok {
		panic(e.vm.NewTypeError("The \"original\" argument must be of type function. Received %s", c.Argument(0)))
	}
	return e.function("promisified", func(c goja.FunctionCall) goja.Value {
		p, resolve, reject := e.vm.NewPromise()
		done := e.function("callback", func(c goja.FunctionCall) goja.Value {
			if err := c.Argument(0); isTrue(err) {
				_ = reject(err)
			} else {
				_ = resolve(c.Argument(1))
			}
			return goja.Undefined()
		})
		if _, err := f(c.This, append(slices.Clone(c.Arguments), done)...); err != nil {
			panic(err)
		}
		return e.vm.ToValue(p)
	})
}

// ---- process and console ----

func (e *engine) process() *goja.Object {
	if b, ok := e.builtins["process"]; ok {
		return b.exports.(*goja.Object)
	}
	o := e.vm.NewObject()
	env := e.vm.NewObject()
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
			set(env, k, v)
		}
	}
	// What a config writes to the environment is a text there.
	set(o, "env", e.vm.NewProxy(env, &goja.ProxyTrapConfig{
		Set: func(env *goja.Object, name string, v, _ goja.Value) bool {
			if _, ok := v.(*goja.Symbol); ok {
				panic(e.vm.NewTypeError("Cannot convert a Symbol value to a string"))
			}
			set(env, name, v.String())
			return true
		},
	}))
	set(o, "argv", e.vm.NewArray("node", "tailwindcss"))
	set(o, "argv0", "node")
	set(o, "title", "node")
	set(o, "release", e.toJS(tailwind.NewObj("name", "node")))
	set(o, "execArgv", e.vm.NewArray())
	program, _ := os.Executable()
	set(o, "execPath", filepath.ToSlash(program))
	set(o, "platform", jsmodule.Platform())
	set(o, "version", "v22.0.0")
	set(o, "versions", e.toJS(tailwind.NewObj("node", "22.0.0")))
	set(o, "arch", jsmodule.Arch())
	set(o, "pid", os.Getpid())
	// The CSS may go to the standard output, so all that a config prints goes
	// to the other one.
	for _, name := range []string{"stdout", "stderr"} {
		out := e.vm.NewObject()
		set(out, "isTTY", false)
		set(out, "write", e.function("write", func(c goja.FunctionCall) goja.Value {
			e.console(strings.TrimSuffix(c.Argument(0).String(), "\n"))
			return e.vm.ToValue(true)
		}))
		set(o, name, out)
	}
	nothing := func(c goja.FunctionCall) goja.Value { return goja.Undefined() }
	e.functions(o, map[string]func(c goja.FunctionCall) goja.Value{
		"cwd": func(goja.FunctionCall) goja.Value {
			wd, err := jsmodule.Cwd()
			if err != nil {
				e.throw("%v", err)
			}
			return e.vm.ToValue(wd)
		},
		"on": nothing, "once": nothing, "off": nothing, "removeListener": nothing,
		"hrtime": func(c goja.FunctionCall) goja.Value {
			t := e.now().Sub(e.start)
			if from, ok := c.Argument(0).(*goja.Object); ok {
				t -= time.Duration(from.Get("0").ToInteger())*time.Second + time.Duration(from.Get("1").ToInteger())
			}
			return e.vm.NewArray(int64(t/time.Second), int64(t%time.Second))
		},
		"nextTick": func(c goja.FunctionCall) goja.Value {
			if !isFunction(c.Argument(0)) {
				panic(e.vm.NewTypeError("The \"callback\" argument must be of type function. Received %s", c.Argument(0)))
			}
			e.later(c.Argument(0), c.Arguments[1:]...)
			return goja.Undefined()
		},
		"emitWarning": func(c goja.FunctionCall) goja.Value {
			e.console("Warning: " + e.message(c.Argument(0)))
			return goja.Undefined()
		},
	})
	e.lacks(o, "process", "abort binding chdir cpuUsage exit kill memoryUsage umask uptime")
	e.builtins["process"] = &builtin{o}
	return o
}

func (e *engine) consoleObject() goja.Value {
	o := e.vm.NewObject()
	for _, name := range []string{"debug", "dir", "dirxml", "error", "info", "log", "table", "trace", "warn"} {
		set(o, name, e.function(name, func(c goja.FunctionCall) goja.Value {
			e.console(e.format(c.Arguments))
			return goja.Undefined()
		}))
	}
	for _, name := range []string{"clear", "count", "countReset", "group", "groupCollapsed", "groupEnd", "time", "timeEnd", "timeLog"} {
		set(o, name, e.function(name, func(goja.FunctionCall) goja.Value { return goja.Undefined() }))
	}
	set(o, "assert", e.function("assert", func(c goja.FunctionCall) goja.Value {
		if !isTrue(c.Argument(0)) {
			text := "Assertion failed"
			if len(c.Arguments) > 1 {
				text += ": " + e.format(c.Arguments[1:])
			}
			e.console(text)
		}
		return goja.Undefined()
	}))
	return o
}

// format is util.format, but it writes objects as show does.
func (e *engine) format(args []goja.Value) string {
	var b strings.Builder
	if len(args) > 0 && goja.IsString(args[0]) {
		f := args[0].String()
		args = args[1:]
		for {
			i := strings.IndexByte(f, '%')
			if i < 0 || i+1 == len(f) || len(args) == 0 {
				break
			}
			b.WriteString(f[:i])
			next := true
			switch v := args[0]; f[i+1] {
			case 's', 'o', 'O':
				b.WriteString(e.show(v))
			case 'd', 'i', 'f':
				convert := map[byte]string{'d': "Number", 'i': "parseInt", 'f': "parseFloat"}[f[i+1]]
				if _, isBig := v.Export().(*big.Int); !isBig || convert == "parseFloat" {
					number, _ := goja.AssertFunction(e.vm.Get(convert))
					if _, isSymbol := v.(*goja.Symbol); isSymbol {
						v = goja.NaN()
					} else {
						v = e.call(number, v)
					}
				}
				b.WriteString(e.show(v))
			case 'j':
				b.WriteString(e.json(v, 0))
			case 'c':
			case '%':
				b.WriteByte('%')
				next = false
			default:
				b.WriteString(f[i : i+2])
				next = false
			}
			if f = f[i+2:]; next {
				args = args[1:]
			}
		}
		b.WriteString(f)
		if len(args) > 0 {
			b.WriteByte(' ')
		}
	}
	for i, a := range args {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(e.show(a))
	}
	return b.String()
}

// show is a value for a person to read.
func (e *engine) show(v goja.Value) string {
	o, ok := v.(*goja.Object)
	switch {
	case ok && o.ClassName() == "Date":
		return strings.Trim(e.json(o, 0), `"`)
	case ok && !isFunction(o) && o.ClassName() != "Error" && o.ClassName() != "RegExp":
		return e.json(o, 2)
	case ok:
	case v.ExportType() == reflect.TypeFor[*big.Int]():
		return v.String() + "n"
	case goja.IsNumber(v) && v.ToFloat() == 0 && math.Signbit(v.ToFloat()):
		return "-0"
	default:
		if s, isSymbol := v.(*goja.Symbol); isSymbol {
			return "Symbol(" + s.String() + ")"
		}
	}
	return v.String()
}

func (e *engine) json(v goja.Value, indent int) string {
	stringify, _ := goja.AssertFunction(e.vm.Get("JSON").ToObject(e.vm).Get("stringify"))
	s, err := stringify(goja.Undefined(), v, goja.Null(), e.vm.ToValue(indent))
	if err != nil || isNullish(s) {
		return v.String()
	}
	return s.String()
}

// clone is structuredClone().
func (e *engine) clone(v goja.Value) goja.Value {
	seen := map[*goja.Object]*goja.Object{}
	made := func(class string, args ...goja.Value) *goja.Object {
		o, err := e.vm.New(e.vm.Get(class), args...)
		if err != nil {
			panic(err)
		}
		return o
	}
	wrong := func(v goja.Value) {
		err := e.newError(v.String() + " could not be cloned.")
		set(err, "name", "DataCloneError")
		panic(err)
	}
	var clone func(v goja.Value) goja.Value
	clone = func(v goja.Value) goja.Value {
		o, ok := v.(*goja.Object)
		if _, isSymbol := v.(*goja.Symbol); isSymbol || isFunction(v) {
			wrong(v)
		}
		if !ok {
			return v
		}
		if c, ok := seen[o]; ok {
			return c
		}
		var c *goja.Object
		switch class := e.classOf(o); class {
		case "Array", "Object":
			if c = e.vm.NewObject(); class == "Array" {
				c = made(class, o.Get("length"))
			}
			seen[o] = c
			for _, k := range o.Keys() {
				set(c, k, clone(o.Get(k)))
			}
			return c
		case "Map", "Set":
			c = made(class)
			seen[o] = c
			add, _ := goja.AssertFunction(c.Get(map[string]string{"Map": "set", "Set": "add"}[class]))
			e.vm.ForOf(o, func(item goja.Value) bool {
				if class == "Set" {
					e.callAs(c, add, []goja.Value{clone(item)})
				} else {
					e.callAs(c, add, []goja.Value{clone(item.(*goja.Object).Get("0")), clone(item.(*goja.Object).Get("1"))})
				}
				return true
			})
			return c
		case "Date", "RegExp":
			c = made(class, o)
		case "Number", "String", "Boolean":
			valueOf, _ := goja.AssertFunction(o.Get("valueOf"))
			c = made(class, e.callAs(o, valueOf, nil))
		case "Error":
			name := o.Get("name").String()
			if !slices.Contains([]string{"EvalError", "RangeError", "ReferenceError", "SyntaxError", "TypeError", "URIError"}, name) {
				name = "Error"
			}
			c = e.newErrorOf(name, o.Get("message").String())
			e.hide(c, "stack", o.Get("stack"))
		case "ArrayBuffer":
			c = e.vm.ToValue(e.vm.NewArrayBuffer(slices.Clone(e.bytes(o)))).(*goja.Object)
		case "DataView":
			c = made(class, clone(o.Get("buffer")), o.Get("byteOffset"), o.Get("byteLength"))
		default:
			if !strings.HasSuffix(class, "Array") {
				wrong(v)
			}
			c = made(class, o)
		}
		seen[o] = c
		return c
	}
	return clone(v)
}

// classOf is ClassName, but it also knows the classes of JavaScript that goja calls "Object",
// such as Map and Uint8Array.
func (e *engine) classOf(o *goja.Object) string {
	name := o.ClassName()
	if tag := o.GetSymbol(goja.SymToStringTag); name == "Object" && goja.IsString(tag) {
		if class := e.vm.Get(tag.String()); class != nil && isFunction(class) && e.vm.InstanceOf(o, class.(*goja.Object)) {
			return tag.String()
		}
	}
	return name
}

// ---- texts and bytes ----

func (e *engine) textEncoder() goja.Value {
	class := e.vm.ToValue(func(goja.ConstructorCall) *goja.Object { return nil }).(*goja.Object)
	proto := class.Get("prototype").(*goja.Object)
	e.hide(proto, "encoding", "utf-8")
	e.hide(proto, "encode", e.function("encode", func(c goja.FunctionCall) goja.Value {
		var text string
		if v := c.Argument(0); !goja.IsUndefined(v) {
			text = v.String()
		}
		return e.uint8Array([]byte(text))
	}))
	return class
}

func (e *engine) textDecoder() goja.Value {
	class := e.vm.ToValue(func(c goja.ConstructorCall) *goja.Object {
		name := "utf-8"
		if v := c.Argument(0); !goja.IsUndefined(v) {
			name = strings.ToLower(strings.TrimSpace(v.String()))
		}
		switch name {
		case "utf-8", "utf8":
			name = "utf-8"
		case "utf-16le", "utf-16", "ucs-2", "unicode":
			name = "utf-16le"
		case "windows-1252", "latin1", "iso-8859-1", "ascii", "us-ascii":
			name = "windows-1252"
		default:
			e.throw("go4wind's JavaScript engine does not have the encoding %q", name)
		}
		e.hide(c.This, "encoding", name)
		for _, name := range []string{"fatal", "ignoreBOM"} {
			o, ok := c.Argument(1).(*goja.Object)
			e.hide(c.This, name, ok && isTrue(o.Get(name)))
		}
		return nil
	}).(*goja.Object)
	e.hide(class.Get("prototype").(*goja.Object), "decode", e.function("decode", func(c goja.FunctionCall) goja.Value {
		this := c.This.ToObject(e.vm)
		if o, ok := c.Argument(1).(*goja.Object); ok && isTrue(o.Get("stream")) {
			e.throw("go4wind's JavaScript engine can't decode a text in parts")
		}
		var b []byte
		if v := c.Argument(0); !goja.IsUndefined(v) {
			b = e.bytes(v)
		}
		text, wrong := "", false
		switch this.Get("encoding").String() {
		case "utf-8":
			text, wrong = e.decode(b, "utf8").String(), !utf8.Valid(b)
		case "utf-16le":
			text, wrong = fromUTF16(b)
		default:
			text = fromWindows1252(b)
		}
		if wrong && isTrue(this.Get("fatal")) {
			e.throwCode("TypeError", "ERR_ENCODING_INVALID_ENCODED_DATA", "The encoded data was not valid for encoding "+this.Get("encoding").String())
		}
		if !isTrue(this.Get("ignoreBOM")) {
			text = strings.TrimPrefix(text, "\ufeff")
		}
		return e.vm.ToValue(text)
	}))
	return class
}

// fromUTF16 also says if b has a half of a character.
func fromUTF16(b []byte) (text string, wrong bool) {
	units := make([]uint16, len(b)/2, len(b)/2+1)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	if n := len(units); len(b)%2 != 0 {
		wrong = true
		if n == 0 || units[n-1]&^0x3ff != 0xd800 { // else the end is one mistake with that half
			units = append(units, utf8.RuneError)
		}
	}
	runes := utf16.Decode(units)
	return string(runes), wrong || !slices.Equal(utf16.Encode(runes), units)
}

// fromWindows1252 decodes what the web calls latin1 too.
func fromWindows1252(b []byte) string {
	const from0x80 = "€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ"
	own := []rune(from0x80)
	runes := make([]rune, len(b))
	for i, c := range b {
		if runes[i] = rune(c); c >= 0x80 && c < 0xa0 {
			runes[i] = own[c-0x80]
		}
	}
	return string(runes)
}
