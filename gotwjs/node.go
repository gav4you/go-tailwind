package gotwjs

// The parts of Node that configs and plugins use while they are set up: paths,
// reading files, the environment. Everything else that Node has is an error,
// but only when it is used, because packages import more than they need for a
// config.

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/dop251/goja"

	"github.com/gav4you/go-tailwind/internal/jsmodule"
	"github.com/gav4you/go-tailwind/tailwind"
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
			b, err := base64.StdEncoding.DecodeString(c.Argument(0).String())
			if err != nil {
				e.throw("The string to be decoded is not correctly encoded.")
			}
			return e.vm.ToValue(latin1(b))
		}),
		"btoa": e.function("btoa", func(c goja.FunctionCall) goja.Value {
			b, ok := fromLatin1(c.Argument(0).String())
			if !ok {
				e.throw("Invalid character")
			}
			return e.vm.ToValue(base64.StdEncoding.EncodeToString(b))
		}),
	} {
		e.hide(g, name, v)
	}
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
	case "process":
		return e.process()
	case "buffer":
		o := e.vm.NewObject()
		set(o, "Buffer", e.vm.Get("Buffer"))
		return o
	}
	if jsmodule.IsNode(name) {
		o := e.vm.NewObject()
		_ = o.SetPrototype(e.vm.NewDynamicObject(&missing{e, name}))
		return o
	}
	return nil
}

// missing is where a module of Node looks for what this package does not have.
type missing struct {
	e      *engine
	module string
}

func (m *missing) Get(key string) goja.Value {
	switch key {
	case "default", "__esModule", "then", "constructor", "toString", "valueOf", "toJSON":
		return nil
	}
	m.e.throw("Node's %s.%s is not available in go-tailwind's JavaScript engine", m.module, key)
	return nil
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

// unavailable defines functions that a module of Node has, for code that looks
// whether they are there. Calling one is an error.
func (e *engine) unavailable(o *goja.Object, module string, names string) {
	for _, name := range strings.Fields(names) {
		set(o, name, e.function(name, func(goja.FunctionCall) goja.Value {
			e.throw("Node's %s.%s is not available in go-tailwind's JavaScript engine", module, name)
			return nil
		}))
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
			panic(e.vm.NewTypeError("The \"path\" argument must be of type string or an instance of Buffer or URL. Received %s", v))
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
		code, text := "EIO", err.Error()
		if os.IsNotExist(err) {
			code, text = "ENOENT", "no such file or directory"
		}
		x := e.newError(fmt.Sprintf("%s: %s, %s '%s'", code, text, call, file))
		set(x, "code", code)
		panic(x)
	}
	stat := func(call string, f func(string) (os.FileInfo, error)) func(c goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			i, err := f(name(c))
			if err != nil {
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
			_, err := os.Stat(name(c))
			return e.vm.ToValue(err == nil)
		},
		"statSync":  stat("stat", os.Stat),
		"lstatSync": stat("lstat", os.Lstat),
		"readdirSync": func(c goja.FunctionCall) goja.Value {
			if o, ok := c.Argument(1).(*goja.Object); ok {
				if v := o.Get("recursive"); v != nil && v.ToBoolean() {
					e.throw("Node's fs.readdirSync with recursive is not available in go-tailwind's JavaScript engine")
				}
			}
			entries, err := os.ReadDir(name(c))
			if err != nil {
				fsError(err, "scandir", name(c))
			}
			types := false
			if o, ok := c.Argument(1).(*goja.Object); ok {
				v := o.Get("withFileTypes")
				types = v != nil && v.ToBoolean()
			}
			items := make([]any, len(entries))
			for i, d := range entries {
				items[i] = d.Name()
				if types {
					entry := e.fileType(d.Type())
					set(entry, "name", d.Name())
					set(entry, "parentPath", name(c))
					items[i] = entry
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
	e.unavailable(o, "fs", `access accessSync appendFile appendFileSync chmod chmodSync chown chownSync close closeSync copyFile
		copyFileSync cp cpSync createReadStream createWriteStream exists fchmod fstat fstatSync fsync ftruncate futimes glob globSync
		link linkSync lstat mkdir mkdirSync mkdtemp mkdtempSync open openSync opendir opendirSync read readFile readSync readdir
		readlink readlinkSync realpath rename renameSync rm rmSync rmdir rmdirSync stat statfs symlink symlinkSync truncate
		truncateSync unlink unlinkSync unwatchFile utimes utimesSync watch watchFile write writeFile writeFileSync writeSync`)
	promises := e.vm.NewObject()
	e.unavailable(promises, "fs/promises", `access appendFile chmod copyFile cp lstat mkdir mkdtemp open opendir readFile readdir
		readlink realpath rename rm rmdir stat symlink unlink utimes watch writeFile`)
	set(o, "promises", promises)
	return o
}

func (e *engine) fileType(mode os.FileMode) *goja.Object {
	o := e.vm.NewObject()
	for name, is := range map[string]bool{
		"isFile": mode.IsRegular(), "isDirectory": mode.IsDir(), "isSymbolicLink": mode&os.ModeSymlink != 0,
	} {
		set(o, name, e.function(name, func(goja.FunctionCall) goja.Value { return e.vm.ToValue(is) }))
	}
	return o
}

func (e *engine) fileInfo(i os.FileInfo) goja.Value {
	o := e.fileType(i.Mode())
	set(o, "size", i.Size())
	set(o, "mtimeMs", float64(i.ModTime().UnixNano())/1e6)
	return o
}

// ---- url ----

func (e *engine) urlModule() goja.Value {
	o := e.vm.NewObject()
	set(o, "URL", e.vm.Get("URL"))
	e.functions(o, map[string]func(c goja.FunctionCall) goja.Value{
		"fileURLToPath": func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(e.filePath(c.Argument(0).String())) },
		"pathToFileURL": func(c goja.FunctionCall) goja.Value {
			p, err := jsmodule.Resolve(e.text(c, 0))
			if err != nil {
				e.throw("%v", err)
			}
			return e.newURL(fileURL(p))
		},
	})
	e.unavailable(o, "url", "parse format resolve domainToASCII domainToUnicode urlToHttpOptions")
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
			"href": u.String(), "protocol": u.Scheme + ":", "username": u.User.Username(), "password": password, "host": u.Host,
			"hostname": u.Hostname(), "port": u.Port(), "pathname": u.EscapedPath(), "search": search, "hash": hash, "origin": origin,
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
		if !filepath.IsAbs(p) {
			e.throw("createRequire() needs an absolute path or a file: URL, not %q", p)
		}
		return e.requireFunc(&module{file: filepath.FromSlash(p), name: jsmodule.RelPath(p)})
	}))
	set(o, "builtinModules", e.toJS([]string{"fs", "module", "os", "path", "process", "url", "util"}))
	return o
}

// platform is Node's name of the operating system.
func platform() string {
	if runtime.GOOS == "windows" {
		return "win32"
	}
	return runtime.GOOS
}

func (e *engine) osModule() goja.Value {
	o := e.vm.NewObject()
	set(o, "EOL", "\n")
	constant := func(name, v string) {
		set(o, name, e.function(name, func(goja.FunctionCall) goja.Value { return e.vm.ToValue(v) }))
	}
	home, _ := os.UserHomeDir()
	constant("homedir", filepath.ToSlash(home))
	constant("platform", platform())
	constant("release", "")
	constant("tmpdir", filepath.ToSlash(os.TempDir()))
	constant("arch", map[string]string{"amd64": "x64", "386": "ia32"}[runtime.GOARCH])
	e.unavailable(o, "os", "cpus endianness freemem hostname loadavg networkInterfaces totalmem type uptime userInfo version")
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
		"deprecate": func(c goja.FunctionCall) goja.Value { return c.Argument(0) },
		"format":    func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(e.format(c.Arguments)) },
		"inherits": func(c goja.FunctionCall) goja.Value {
			child, parent := c.Argument(0).ToObject(e.vm), c.Argument(1).ToObject(e.vm)
			set(child, "super_", parent)
			if err := child.Get("prototype").ToObject(e.vm).SetPrototype(parent.Get("prototype").ToObject(e.vm)); err != nil {
				panic(err)
			}
			return goja.Undefined()
		},
	})
	e.unavailable(o, "util", "callbackify debuglog isDeepStrictEqual parseArgs promisify stripVTControlCharacters styleText")
	return o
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
	set(o, "platform", platform())
	set(o, "version", "v22.0.0")
	set(o, "versions", e.toJS(tailwind.NewObj("node", "22.0.0")))
	set(o, "stdout", e.vm.NewObject())
	set(o, "stderr", e.vm.NewObject())
	nothing := func(c goja.FunctionCall) goja.Value { return goja.Undefined() }
	e.functions(o, map[string]func(c goja.FunctionCall) goja.Value{
		"cwd": func(goja.FunctionCall) goja.Value {
			wd, err := os.Getwd()
			if err != nil {
				e.throw("%v", err)
			}
			return e.vm.ToValue(filepath.ToSlash(wd))
		},
		"on": nothing, "once": nothing, "off": nothing,
		"emitWarning": func(c goja.FunctionCall) goja.Value {
			e.console("Warning: " + e.message(c.Argument(0)))
			return goja.Undefined()
		},
	})
	e.unavailable(o, "process", "abort chdir exit hrtime kill nextTick")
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
			case 's', 'd', 'i', 'f', 'j', 'o', 'O':
				b.WriteString(e.show(args[0]))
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
	stringify, _ := goja.AssertFunction(e.vm.Get("JSON").ToObject(e.vm).Get("stringify"))
	s, err := stringify(goja.Undefined(), o, goja.Null(), e.vm.ToValue(2))
	if err != nil || isNullish(s) {
		return o.String()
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
			e.throw("go-tailwind's JavaScript engine can't clone a %s", class)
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
		e.throw("Node's Buffer() is not available in go-tailwind's JavaScript engine: use Buffer.from()")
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
	e.unavailable(class, "Buffer", "alloc allocUnsafe concat compare")
	return class
}

func (e *engine) buffer(b []byte) goja.Value {
	o, err := e.vm.New(e.vm.Get("Uint8Array"), e.vm.ToValue(e.vm.NewArrayBuffer(b)))
	if err != nil {
		panic(err)
	}
	if err := o.SetPrototype(e.vm.Get("Buffer").(*goja.Object).Get("prototype").(*goja.Object)); err != nil {
		panic(err)
	}
	return o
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
		return string(b)
	case "base64":
		return base64.StdEncoding.EncodeToString(b)
	case "base64url":
		return base64.RawURLEncoding.EncodeToString(b)
	case "hex":
		return hex.EncodeToString(b)
	case "latin1", "binary", "ascii":
		return latin1(b)
	}
	e.throw("go-tailwind's JavaScript engine does not have the encoding %q", encoding)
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
		e.throw("go-tailwind's JavaScript engine does not have the encoding %q", encoding)
	}
	if err != nil {
		e.throw("%v", err)
	}
	return b
}
