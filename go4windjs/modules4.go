package go4windjs

// Loading files the way Tailwind 4 does: it imports a plugin or a config as Node
// does, and when that fails with its loader, jiti 2. The loader leaves to Node
// what needs no compiler.

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/dop251/goja"
	"github.com/dop251/goja/parser"
)

// main4 runs the file of a plugin or a config and returns what it exports.
func (e *engine) main4(file string, src []byte) goja.Value {
	if m := e.tryNode(file, src); m == nil {
		return e.defaultExport(e.interop4(e.load(file, src, jiti).exports()))
	} else if m.compiled {
		return e.defaultExport(m.exports())
	} else {
		return m.exports()
	}
}

// require4 is require for Tailwind 4. statement says that the file has an import
// statement and not a call of require().
func (e *engine) require4(from *module, name string, statement bool) goja.Value {
	by := jiti
	if from.loader == jitiRequire {
		statement = false // it is one of require() then
	}
	if !statement {
		by = jitiRequire
	}
	if b := e.builtin(from, name); b != nil {
		switch {
		case from.loader == node:
			if statement {
				e.checkImports(from, name, b.exports)
			}
			return b.exports
		case statement:
			return e.interop4(e.namespace(b.exports))
		}
		return e.interop4(b.exports)
	}
	file, src := e.find(from, name, statement)
	if src == nil {
		e.notFound(from, name)
	}
	ext := filepath.Ext(file)
	if from.loader == node {
		if ext == ".json" && statement {
			e.throw("Module %q needs an import attribute of \"type: json\"", name)
		}
		exports := e.nodeExports(e.byNode(file, src), statement)
		if statement {
			e.checkImports(from, name, exports)
		}
		return exports
	}

	m := e.modules[file]
	if ext == ".json" {
		if m == nil {
			m = e.load(file, src, by)
			e.jsonDefault(m)
		}
		return m.exports()
	}
	if m != nil {
		return e.interop4(m.exports())
	}
	forNode := ext == ".cjs" || ext == ".js" && !esModule.Match(src)
	if ext == ".mjs" || ext == ".js" && e.packageType(file) == "module" {
		forNode = statement // because require() can't wait for an ES module
	}
	if forNode {
		if m := e.tryNode(file, src); m != nil {
			exports := e.nodeExports(m, statement)
			if statement {
				exports = e.namespace(exports)
			}
			return e.interop4(exports)
		}
	}
	return e.interop4(e.load(file, src, by).exports())
}

func (e *engine) byNode(file string, src []byte) *module {
	if m := e.natives[file]; m != nil {
		return m
	}
	return e.load(file, src, node)
}

// tryNode is byNode for a file that Node may not be able to run: it is nil then.
func (e *engine) tryNode(file string, src []byte) (m *module) {
	e.vm.Try(func() {
		defer e.rethrow()
		m = e.byNode(file, src)
	})
	return m
}

// importedNames lists what an ES module imports by name from others, by module.
// It reads that in the source, because esbuild leaves out what is not used, such
// as a type that an import statement in TypeScript names like a value.
func importedNames(src string) map[string][]string {
	names := map[string][]string{}
	for _, m := range importStatement.FindAllStringSubmatch(src, -1) {
		if m[1] != "" { // import type
			continue
		}
		from := m[4]
		if m[2] != "" {
			names[from] = append(names[from], "default")
		}
		for _, item := range strings.Split(comment.ReplaceAllString(m[3], ""), ",") {
			words := strings.Fields(item)
			if len(words) > 0 && (words[0] != "type" || len(words) == 1 || words[1] == "as") {
				names[from] = append(names[from], strings.Trim(words[0], `"'`))
			}
		}
	}
	return names
}

var (
	importStatement = regexp.MustCompile(`(?:^|[\s;}])(?:import|export)\b\s*(type\s)?\s*([\pL_$][\pL\pN_$]*)?\s*,?\s*(?:\{([^{}]*)\}|\*\s*as\s[^'"]*?)?\s*from\s*["']([^"'\n]+)["']`)
	comment         = regexp.MustCompile(`//.*|/\*(?s:.*?)\*/`)
	enum            = regexp.MustCompile(`(?m)^[ \t]*(?:export\s+)?(?:const\s+)?enum\s+[\pL_$][\pL\pN_$]*\s*\{`)
)

// checkImports stops with an error if a file imports something from a module that
// this does not export, as Node does. The loader then finds more: the default
// export of a module without one is all of it.
func (e *engine) checkImports(from *module, name string, exports goja.Value) {
	o, ok := exports.(*goja.Object)
	for _, k := range from.imports[name] {
		if k != "default" && (!ok || o.Get(k) == nil) || k == "default" && e.isNodeModule(exports) && o.Get(k) == nil {
			e.throw("The requested module %q does not provide an export named %q", name, k)
		}
	}
}

// isNodeModule reports whether exports are those of an ES module in Node.
func (e *engine) isNodeModule(exports goja.Value) bool {
	for _, m := range e.natives {
		if m.compiled && m.exports() == exports {
			return true
		}
	}
	return false
}

// nodeExports is what Node gives for an import statement, or for require().
func (e *engine) nodeExports(m *module, statement bool) goja.Value {
	exports := m.exports()
	if statement || !m.compiled {
		return exports
	}
	o := exports.(*goja.Object)
	if v := o.Get("module.exports"); v != nil {
		return v
	}
	if m.required == nil {
		m.required = o
		if o.Get("default") != nil {
			// For files that import statements were compiled to CommonJS in
			m.required = e.listExports(o, o.Keys(), "__esModule", e.vm.ToValue(true))
		}
	}
	return m.required
}

// isNodeES reports whether a file is an ES module for Node.
func (e *engine) isNodeES(m *module, src string) bool {
	if isTypeScript(m.file) && (strings.Contains(filepath.ToSlash(m.file), "/node_modules/") || enum.MatchString(src)) {
		e.throw("Node does not run TypeScript in a package, or more than types")
	}
	switch filepath.Ext(m.file) {
	case ".mjs", ".mts":
		return true
	case ".cjs", ".cts":
		return false
	}
	if t := e.packageType(m.file); t != "" || !esModule.MatchString(src) {
		return t == "module"
	}
	_, err := goja.Parse("", wrapper+src+"\n})", parser.WithDisableSourceMaps)
	return err != nil // the pattern is not only in a comment or a text
}

// namespace is what `import * as` gives in Node: of a CommonJS module the
// exports, and all of them together as the default.
func (e *engine) namespace(exports goja.Value) goja.Value {
	if e.isNodeModule(exports) {
		return exports
	}
	var keys []string
	o, ok := exports.(*goja.Object)
	if ok && o.ClassName() != "Array" {
		keys = o.Keys()
		if o.Get("__esModule") != nil {
			keys = append(keys, "__esModule")
		}
	}
	return e.listExports(o, keys, "default", exports)
}

// listExports returns an object with the exports in o by these names and one
// more, in the order that Node has them in.
func (e *engine) listExports(o *goja.Object, keys []string, name string, v goja.Value) *goja.Object {
	list := e.vm.NewObject()
	keys = append(keys, name)
	slices.Sort(keys)
	for _, k := range slices.Compact(keys) {
		if k == name {
			set(list, k, v)
		} else {
			set(list, k, o.Get(k))
		}
	}
	return list
}

// interop4 is what jiti 2 makes of the exports of a module: an object that has
// what the default export has, too.
func (e *engine) interop4(exports goja.Value) goja.Value {
	o, ok := exports.(*goja.Object)
	if !ok {
		return exports
	}
	def := o.Get("default")
	if def == nil || isNullish(def) {
		def = o
	}
	d, isObject := def.(*goja.Object)
	known := map[string]goja.Value{}
	proxy := e.vm.ToValue(e.vm.NewProxy(o, &goja.ProxyTrapConfig{
		Get: func(_ *goja.Object, key string, _ goja.Value) goja.Value {
			v, ok := known[key]
			if ok {
				return v
			}
			switch {
			case key == "__esModule":
				v = e.vm.ToValue(true)
			case key == "default":
				v = def
				if isObject && isFunction(d.Get("default")) && isTrue(o.Get("__esModule")) {
					v = d.Get("default")
				}
			default:
				v = o.Get(key)
				if v == nil && isObject {
					v = d.Get(key)
					if isFunction(v) {
						bind, _ := goja.AssertFunction(v.(*goja.Object).Get("bind"))
						var err error
						if v, err = bind(v, d); err != nil {
							panic(err)
						}
					}
				}
				if v == nil {
					v = goja.Undefined()
				}
			}
			known[key] = v
			return v
		},
	})).(*goja.Object)
	e.proxied[proxy] = o
	return proxy
}
