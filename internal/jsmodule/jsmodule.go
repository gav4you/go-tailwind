// Package jsmodule finds the file that an import or require() in a config file
// means, with Node's rules and those that Tailwind's loader adds.
package jsmodule

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
)

// ReadFile reads a file by its absolute path.
type ReadFile func(path string) ([]byte, error)

// Extensions are the extensions of files that can be imported, in the order
// in which they are tried for a name without one.
var Extensions = []string{".js", ".cjs", ".mjs", ".ts", ".cts", ".mts", ".json"}

// IsLocal reports whether name is a path and not the name of a package.
func IsLocal(name string) bool {
	return strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../") || name == "." || name == ".." || filepath.IsAbs(name)
}

// IsNode reports whether name is a module that Node has itself.
func IsNode(name string) bool {
	return strings.HasPrefix(name, "node:") || slices.Contains(nodeModules, strings.SplitN(name, "/", 2)[0])
}

var nodeModules = strings.Fields(`assert async_hooks buffer child_process cluster console constants crypto dgram
	diagnostics_channel dns domain events fs http http2 https inspector module net os path perf_hooks process punycode
	querystring readline repl stream string_decoder sys timers tls trace_events tty url util v8 vm wasi worker_threads zlib`)

// Find returns the file that name means in a file of the directory dir, and
// its content. The content is nil when there is no such file.
func (r ReadFile) Find(dir, name string) (string, []byte) {
	if !IsLocal(name) {
		return r.findPackage(dir, name)
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(dir, filepath.FromSlash(name))
	}
	return r.findFile(filepath.Clean(name))
}

// findFile reads p itself, p with an extension, or the index of a directory.
func (r ReadFile) findFile(p string) (string, []byte) {
	read := func(p string) []byte {
		if b, err := r(p); err == nil {
			return append([]byte{}, b...) // not nil, even when empty
		}
		return nil
	}
	if slices.Contains(Extensions, filepath.Ext(p)) {
		if b := read(p); b != nil {
			return p, b
		}
		// TypeScript files import each other as ./x.js.
		if ts := strings.TrimSuffix(p, "js") + "ts"; strings.HasSuffix(p, "js") {
			if b := read(ts); b != nil {
				return ts, b
			}
		}
	}
	for _, ext := range Extensions {
		if b := read(p + ext); b != nil {
			return p + ext, b
		}
	}
	for _, ext := range Extensions {
		f := filepath.Join(p, "index"+ext)
		if b := read(f); b != nil {
			return f, b
		}
	}
	return "", nil
}

// findPackage looks in the node_modules directories at and above dir.
func (r ReadFile) findPackage(dir, name string) (string, []byte) {
	parts := strings.SplitN(name, "/", 3)
	n := 1
	if strings.HasPrefix(name, "@") {
		n = 2
	}
	if len(parts) < n || strings.Contains(name, `\`) {
		return "", nil
	}
	pkg, sub := strings.Join(parts[:n], "/"), strings.Join(parts[n:], "/")
	for {
		root := filepath.Join(dir, "node_modules", filepath.FromSlash(pkg))
		if b, err := r(filepath.Join(root, "package.json")); err == nil {
			var p struct {
				Main    any
				Exports value
			}
			_ = json.Unmarshal(b, &p)
			if p.Exports.set() {
				target := packageExport(p.Exports, sub)
				if target == "" {
					return "", nil
				}
				return r.findFile(filepath.Join(root, filepath.FromSlash(target)))
			}
			if main, _ := p.Main.(string); sub == "" && main != "" {
				if f, b := r.findFile(filepath.Join(root, filepath.FromSlash(main))); b != nil {
					return f, b
				}
			}
			return r.findFile(filepath.Join(root, filepath.FromSlash(sub)))
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", nil
		}
		dir = up
	}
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
