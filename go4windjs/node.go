package go4windjs

// The parts of Node that configs and plugins use while they are set up: paths,
// reading files, the environment. Everything else that Node has is an error,
// but only when it is used, because packages import more than they need for a
// config.

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsuri"
	"github.com/gav4you/go4wind/tailwind"
)

// setGlobals defines Node's global names that goja does not have.
func (e *engine) setGlobals() {
	g := e.vm.GlobalObject()
	for name, v := range map[string]any{
		"global":          g,
		"console":         e.consoleObject(),
		"process":         e.process(),
		"Buffer":          e.bufferClass(),
		"URL":             e.urlClass(),
		"structuredClone": e.function("structuredClone", func(c goja.FunctionCall) goja.Value { return e.clone(c.Argument(0)) }),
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
		"performance": e.performance(),
		"TextEncoder": e.textEncoder(),
		"TextDecoder": e.textDecoder(),
	} {
		e.hide(g, name, v)
	}
	for _, name := range strings.Fields(`AbortController AbortSignal Blob BroadcastChannel ByteLengthQueuingStrategy
		CompressionStream CountQueuingStrategy Crypto CryptoKey CustomEvent DOMException DecompressionStream Event EventTarget
		File FormData Headers MessageChannel MessageEvent MessagePort Navigator Performance PerformanceEntry PerformanceObserver
		ReadableStream Request Response SubtleCrypto TextDecoderStream TextEncoderStream TransformStream URLSearchParams
		WebAssembly WebSocket WritableStream crypto fetch navigator`) {
		// Made when a package asks for it, which few do
		get := func(goja.FunctionCall) goja.Value {
			v := e.unavailable(name)
			e.hide(g, name, v)
			return v
		}
		set := func(c goja.FunctionCall) goja.Value {
			e.hide(g, name, c.Argument(0))
			return goja.Undefined()
		}
		_ = g.DefineAccessorProperty(name, e.vm.ToValue(get), e.vm.ToValue(set), goja.FLAG_TRUE, goja.FLAG_FALSE)
	}
}

func (e *engine) performance() goja.Value {
	o := e.vm.NewObject()
	set(o, "now", e.function("now", func(goja.FunctionCall) goja.Value {
		return e.vm.ToValue(float64(time.Since(e.start).Nanoseconds()) / 1e6)
	}))
	e.lacks(o, "performance", "getEntries getEntriesByName getEntriesByType mark measure timerify timeOrigin toJSON")
	return o
}

func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

func fromLatin1(s string) ([]byte, bool) {
	var b []byte
	for _, r := range s {
		if r > 0xff {
			return nil, false
		}
		b = append(b, byte(r))
	}
	return b, true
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
			if base == "" {
				base = part("name") + part("ext")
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
	set(o, "win32", o)
	e.builtins["path"] = &builtin{o}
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
	encoding := func(v goja.Value) string {
		if o, ok := v.(*goja.Object); ok {
			v = o.Get("encoding")
		}
		if isNullish(v) {
			return ""
		}
		return v.String()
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
	o := e.vm.NewObject()
	e.functions(o, map[string]func(c goja.FunctionCall) goja.Value{
		"readFileSync": func(c goja.FunctionCall) goja.Value {
			abs, err := filepath.Abs(name(c))
			if err != nil {
				e.throw("%v", err)
			}
			b, err := e.readFile(abs)
			if err != nil && !e.v4 && e.readFile.IsBaseStyles(abs) {
				b, err = []byte(tailwind.Preflight()), nil
			}
			if err != nil {
				fsError(err, "open", name(c))
			}
			if enc := encoding(c.Argument(1)); enc != "" {
				return e.vm.ToValue(e.decode(b, enc))
			}
			return e.buffer(b)
		},
		"existsSync": func(c goja.FunctionCall) goja.Value {
			if isNullish(c.Argument(0)) {
				return e.vm.ToValue(false)
			}
			_, err := jsmodule.Stat(name(c))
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
			return e.vm.ToValue(filepath.ToSlash(p))
		},
	})
	e.lacks(o, "fs", `access accessSync appendFile appendFileSync chmod chmodSync chown chownSync close closeSync copyFile
		copyFileSync cp cpSync createReadStream createWriteStream exists fchmod fstat fstatSync fsync ftruncate futimes glob globSync
		link linkSync lstat mkdir mkdirSync mkdtemp mkdtempSync open openSync opendir opendirSync read readFile readSync readdir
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
	set(o, "size", i.Size())
	ms := float64(i.ModTime().UnixNano()) / 1e6
	set(o, "mtimeMs", ms)
	date, err := e.vm.New(e.vm.Get("Date"), e.vm.ToValue(math.Round(ms)))
	if err != nil {
		panic(err)
	}
	set(o, "mtime", date)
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
	return o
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
	set(o, "cpus", e.function("cpus", func(goja.FunctionCall) goja.Value {
		list := make([]any, runtime.NumCPU())
		for i := range list {
			list[i] = tailwind.NewObj("model", "", "speed", 0)
		}
		return e.toJS(list)
	}))
	e.lacks(o, "os", "constants endianness freemem hostname loadavg networkInterfaces totalmem type uptime userInfo version")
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
	set(o, "env", env)
	set(o, "argv", e.vm.NewArray("node", "tailwindcss"))
	set(o, "execArgv", e.vm.NewArray())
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
			t := time.Since(e.start)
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
	for _, name := range []string{"debug", "dir", "error", "info", "log", "table", "trace", "warn"} {
		set(o, name, e.function(name, func(c goja.FunctionCall) goja.Value {
			e.console(e.format(c.Arguments))
			return goja.Undefined()
		}))
	}
	for _, name := range []string{"group", "groupCollapsed", "groupEnd", "time", "timeEnd"} {
		set(o, name, e.function(name, func(goja.FunctionCall) goja.Value { return goja.Undefined() }))
	}
	return o
}

// format is util.format without its directives other than %s and the like.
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
			switch f[i+1] {
			case 's', 'd', 'i', 'f', 'o', 'O':
				b.WriteString(e.show(args[0]))
				args = args[1:]
			case 'j':
				b.WriteString(e.json(args[0], 0))
				args = args[1:]
			case 'c':
				args = args[1:]
			case '%':
				b.WriteByte('%')
			default:
				b.WriteString(f[i : i+2])
			}
			f = f[i+2:]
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
	if !ok || isFunction(o) || o.ClassName() == "Error" {
		return v.String()
	}
	return e.json(o, 2)
}

func (e *engine) json(v goja.Value, indent int) string {
	stringify, _ := goja.AssertFunction(e.vm.Get("JSON").ToObject(e.vm).Get("stringify"))
	s, err := stringify(goja.Undefined(), v, goja.Null(), e.vm.ToValue(indent))
	if err != nil || isNullish(s) {
		return v.String()
	}
	return s.String()
}

// clone is structuredClone for data.
func (e *engine) clone(v goja.Value) goja.Value {
	seen := map[*goja.Object]*goja.Object{}
	var clone func(v goja.Value) goja.Value
	clone = func(v goja.Value) goja.Value {
		o, ok := v.(*goja.Object)
		if !ok {
			return v
		}
		if c, ok := seen[o]; ok {
			return c
		}
		if isFunction(o) {
			e.throw("%s could not be cloned.", o)
		}
		var c *goja.Object
		switch class := o.ClassName(); class {
		case "Array":
			c = e.vm.NewArray()
		case "Object":
			c = e.vm.NewObject()
		case "Date", "RegExp":
			c, err := e.vm.New(e.vm.Get(class), o)
			if err != nil {
				panic(err)
			}
			return c
		default:
			e.throw("go4wind's JavaScript engine can't clone a %s", class)
		}
		seen[o] = c
		for _, k := range o.Keys() {
			set(c, k, clone(o.Get(k)))
		}
		return c
	}
	return clone(v)
}

// ---- Buffer ----

// bufferClass is the part of Buffer that reads files and makes base64 of
// images: Buffer.from() and toString().
func (e *engine) bufferClass() goja.Value {
	bytes := e.vm.Get("Uint8Array").(*goja.Object)
	class := e.function("Buffer", func(goja.FunctionCall) goja.Value {
		e.throw("Node's Buffer() is not available in go4wind's JavaScript engine: use Buffer.from()")
		return nil
	})
	proto := e.vm.CreateObject(bytes.Get("prototype").(*goja.Object))
	e.hide(proto, "constructor", class)
	e.hide(proto, "toString", e.function("toString", func(c goja.FunctionCall) goja.Value {
		enc := "utf8"
		if v := c.Argument(0); !isNullish(v) {
			enc = v.String()
		}
		return e.vm.ToValue(e.decode(e.bytes(c.This), enc))
	}))
	set(class, "prototype", proto)
	e.functions(class, map[string]func(c goja.FunctionCall) goja.Value{
		"from": func(c goja.FunctionCall) goja.Value {
			v := c.Argument(0)
			if !goja.IsString(v) {
				return e.buffer(e.bytes(v))
			}
			enc := "utf8"
			if x := c.Argument(1); !isNullish(x) {
				enc = x.String()
			}
			return e.buffer(e.encode(v.String(), enc))
		},
		"isBuffer": func(c goja.FunctionCall) goja.Value {
			o, ok := c.Argument(0).(*goja.Object)
			return e.vm.ToValue(ok && o.Prototype() == proto)
		},
		"byteLength": func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(len(c.Argument(0).String())) },
	})
	e.lacks(class, "Buffer", "alloc allocUnsafe concat compare")
	return class
}

func (e *engine) uint8Array(b []byte) *goja.Object {
	o, err := e.vm.New(e.vm.Get("Uint8Array"), e.vm.ToValue(e.vm.NewArrayBuffer(b)))
	if err != nil {
		panic(err)
	}
	return o
}

func (e *engine) buffer(b []byte) goja.Value {
	o := e.uint8Array(b)
	if err := o.SetPrototype(e.vm.Get("Buffer").(*goja.Object).Get("prototype").(*goja.Object)); err != nil {
		panic(err)
	}
	return o
}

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
		encoding := "utf-8"
		if v := c.Argument(0); !goja.IsUndefined(v) {
			encoding = strings.ToLower(v.String())
		}
		e.hide(c.This, "encoding", encoding)
		return nil
	}).(*goja.Object)
	e.hide(class.Get("prototype").(*goja.Object), "decode", e.function("decode", func(c goja.FunctionCall) goja.Value {
		var text string
		if v := c.Argument(0); !goja.IsUndefined(v) {
			text = e.decode(e.bytes(v), c.This.ToObject(e.vm).Get("encoding").String())
		}
		return e.vm.ToValue(strings.TrimPrefix(text, "\ufeff"))
	}))
	return class
}

func (e *engine) bytes(v goja.Value) []byte {
	switch b := v.Export().(type) {
	case []byte:
		return b
	case goja.ArrayBuffer:
		return b.Bytes()
	case []any:
		out := make([]byte, len(b))
		for i, x := range b {
			n, _ := x.(int64)
			out[i] = byte(n)
		}
		return out
	}
	e.throw("The first argument of Buffer.from() must be text, a list or a buffer")
	return nil
}

func (e *engine) decode(b []byte, encoding string) string {
	switch strings.ToLower(encoding) {
	case "utf8", "utf-8":
		return jsmodule.Decode(string(b))
	case "base64":
		return base64.StdEncoding.EncodeToString(b)
	case "base64url":
		return base64.RawURLEncoding.EncodeToString(b)
	case "hex":
		return hex.EncodeToString(b)
	case "latin1", "binary", "ascii":
		return latin1(b)
	}
	e.throw("go4wind's JavaScript engine does not have the encoding %q", encoding)
	return ""
}

func (e *engine) encode(s, encoding string) (b []byte) {
	var err error
	switch strings.ToLower(encoding) {
	case "utf8", "utf-8":
		return []byte(s)
	case "base64", "base64url":
		s = strings.NewReplacer("-", "+", "_", "/", "=", "", "\n", "", "\r", "", " ", "").Replace(s)
		b, err = base64.RawStdEncoding.DecodeString(s)
	case "hex":
		b, err = hex.DecodeString(s)
	case "latin1", "binary", "ascii":
		b, _ = fromLatin1(s)
	default:
		e.throw("go4wind's JavaScript engine does not have the encoding %q", encoding)
	}
	if err != nil {
		e.throw("%v", err)
	}
	return b
}
