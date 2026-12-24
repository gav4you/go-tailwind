// Package jsmodule finds the file that an import or require() in a config file
// means, with Node's rules and those that Tailwind's loader adds.
package jsmodule

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ReadFile reads a file by its absolute path.
type ReadFile func(path string) ([]byte, error)

// IsLocal reports whether name is a path and not the name of a package.
func IsLocal(name string) bool {
	return strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../") || name == "." || name == ".." || filepath.IsAbs(name)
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

// Find returns the file that name means in a file of the directory dir, and
// its content. The content is nil when there is no such file.
func (r ReadFile) Find(dir, name string) (string, []byte) {
	names := []string{name}
	for _, ext := range []string{".mjs", ".cjs", ".ts", ".mts", ".cts"} { // added by the loader
		names = append(names, name+ext, name+"/index"+ext)
	}
	if js, ok := strings.CutSuffix(name, "js"); ok {
		names = append(names, js+"ts") // TypeScript files import each other as ./x.js
	}
	for _, n := range names {
		if f, b := r.resolve(dir, n); b != nil {
			return RealPath(f), b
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

// resolve is Node's require.resolve(). The names of the steps below are those
// in its documentation.
func (r ReadFile) resolve(dir, name string) (string, []byte) {
	if IsLocal(name) {
		p := filepath.FromSlash(name)
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		return r.fileOrDirectory(filepath.Clean(p), name)
	}
	parts := strings.SplitN(name, "/", 3)
	n := 1
	if strings.HasPrefix(name, "@") {
		n = 2
	}
	if len(parts) < n || strings.Contains(name, `\`) {
		return "", nil
	}
	pkg, sub := strings.Join(parts[:n], "/"), strings.Join(parts[n:], "/")
	if root, p := r.scope(dir); p != nil && p.Name == pkg && p.Exports.set() {
		return r.export(root, p, sub)
	}
	for ; ; dir = filepath.Dir(dir) {
		if filepath.Base(dir) != "node_modules" {
			root := filepath.Join(dir, "node_modules", filepath.FromSlash(pkg))
			if p := r.packageJSON(root); p != nil && p.Exports.set() {
				return r.export(root, p, sub)
			}
			if f, b := r.fileOrDirectory(filepath.Join(root, filepath.FromSlash(sub)), name); b != nil {
				return f, b
			}
		}
		if dir == filepath.Dir(dir) {
			return "", nil
		}
	}
}

func (r ReadFile) read(p string) []byte {
	if b, err := r(p); err == nil {
		return append([]byte{}, b...) // not nil, even when empty
	}
	return nil
}

// fileOrDirectory is LOAD_AS_FILE and LOAD_AS_DIRECTORY. name is what was
// imported: one that ends in a slash can't be a file.
func (r ReadFile) fileOrDirectory(p, name string) (string, []byte) {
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
func (r ReadFile) file(p string) (string, []byte) {
	for _, ext := range []string{"", ".js", ".json"} {
		if b := r.read(p + ext); b != nil {
			return p + ext, b
		}
	}
	return "", nil
}

// index is LOAD_INDEX.
func (r ReadFile) index(dir string) (string, []byte) {
	for _, name := range []string{"index.js", "index.json"} {
		if b := r.read(filepath.Join(dir, name)); b != nil {
			return filepath.Join(dir, name), b
		}
	}
	return "", nil
}

// Version returns the version of a package that the files of the directory dir
// find in node_modules. If it is not installed, it returns what the nearest
// package.json asks for, such as "^4.12.0", or "".
func (r ReadFile) Version(dir, pkg string) string {
	asked := ""
	for ; ; dir = filepath.Dir(dir) {
		if filepath.Base(dir) != "node_modules" {
			if p := r.packageJSON(filepath.Join(dir, "node_modules", filepath.FromSlash(pkg))); p != nil {
				v, _ := p.Version.(string)
				return v
			}
		}
		if asked == "" {
			if p := r.packageJSON(dir); p != nil {
				for _, d := range []any{p.Dependencies, p.DevDependencies} {
					d, _ := d.(map[string]any)
					if v, ok := d[pkg].(string); ok {
						asked = v
					}
				}
			}
		}
		if dir == filepath.Dir(dir) {
			return asked
		}
	}
}

// packageJSON is what matters here of the package.json of a package.
type packageJSON struct {
	Name, Main, Version           any
	Dependencies, DevDependencies any
	Exports                       value
}

func (r ReadFile) packageJSON(dir string) *packageJSON {
	b := r.read(filepath.Join(dir, "package.json"))
	if b == nil {
		return nil
	}
	p := &packageJSON{}
	_ = json.Unmarshal(b, p)
	return p
}

// scope finds the package that a directory is in.
func (r ReadFile) scope(dir string) (string, *packageJSON) {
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
func (r ReadFile) export(root string, p *packageJSON, sub string) (string, []byte) {
	target := packageExport(p.Exports, sub)
	if target == "" {
		return "", nil
	}
	target = filepath.Join(root, filepath.FromSlash(target))
	return target, r.read(target)
}

// value is a part of the "exports" of a package.json: a string, a list, or an
// object, whose keys have an order that matters.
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
func packageExport(e value, sub string) string {
	if len(e.keys) == 0 || !strings.HasPrefix(e.keys[0], ".") {
		if sub != "" {
			return ""
		}
		return e.target("")
	}
	key := "."
	if sub != "" {
		key = "./" + sub
	}
	if i := slices.Index(e.keys, key); i >= 0 {
		return e.vals[i].target("")
	}
	found, longest := "", -1
	for i, k := range e.keys {
		before, after, ok := strings.Cut(k, "*")
		if ok && len(before) > longest && len(key) >= len(k) && strings.HasPrefix(key, before) && strings.HasSuffix(key, after) {
			found, longest = e.vals[i].target(key[len(before):len(key)-len(after)]), len(before)
		}
	}
	return found
}

// target is the file that an entry of "exports" leads to; star is what its *
// stands for.
func (v value) target(star string) string {
	if v.str != "" {
		return strings.ReplaceAll(v.str, "*", star)
	}
	for _, e := range v.list {
		if t := e.target(star); t != "" {
			return t
		}
	}
	for _, conditions := range [][]string{{"node", "require", "default"}, {"node", "import", "default"}} {
		for i, k := range v.keys {
			if slices.Contains(conditions, k) {
				if t := v.vals[i].target(star); t != "" {
					return t
				}
			}
		}
	}
	return ""
}
