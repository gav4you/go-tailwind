package go4windjs

// Loading files the way Tailwind 4 does: it imports a plugin or a config as Node
// does, and when that fails with its loader, jiti 2. The loader leaves to Node
// what needs no compiler.

import (
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/dop251/goja"
	"github.com/dop251/goja/parser"
	"github.com/evanw/esbuild/pkg/api"

	"github.com/gav4you/go4wind/internal/jsmodule"
)

// main4 runs the file of a plugin or a config and returns what it exports.
func (e *engine) main4(file string, src []byte) goja.Value {
	m := e.tryNode(file, src)
	switch {
	case m == nil:
		// Tailwind loads ES modules under a name of its own ("?id="), so jiti doesn't get the same ones
		maps.DeleteFunc(e.natives, func(_ string, m *module) bool { return m.compiled })
		return e.defaultExport(e.interop4(e.load(file, src, jiti).exports()))
	case m.compiled:
		return e.defaultExport(m.exports())
	}
	return m.exports()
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
		case from.loader == node && statement:
			return e.imported(from, name, b.exports)
		case from.loader == node:
			return b.exports
		case statement:
			return e.interop4(e.namespace(b.exports))
		}
		return e.interop4(b.exports)
	}
	file, src := e.find(from, name, statement)
	if src == nil {
		e.unlinked = from.loader == node && statement
		e.notFound(from, name)
	}
	ext := filepath.Ext(file)
	switch {
	case from.loader == node && !statement:
		return e.required(e.linked(file, src))
	case from.loader == node:
		if ext == ".json" && !slices.Contains(from.json, name) {
			e.unlinked = true
			e.throw("Module %q needs an import attribute of \"type: json\"", name)
		}
		return e.imported(from, name, e.namespaceOf(e.byNode(file, src)))
	}

	if ext == ".json" { // jiti has the object from Node, so Node's files have the same one
		m := e.byNode(file, src)
		e.jsonDefault(m)
		return m.exports()
	}
	if m := e.modules[file]; m != nil {
		return e.interop4(m.exports())
	}
	forNode := ext == ".cjs" || ext == ".js" && !jsmodule.HasModuleSyntax(src)
	if ext == ".mjs" || ext == ".js" && e.packageType(file) == "module" {
		forNode = statement // because require() can't wait for an ES module
	}
	if forNode {
		if m := e.tryNode(file, src); m != nil {
			if statement {
				return e.interop4(e.namespaceOf(m))
			}
			return e.interop4(e.required(m))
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
	e.trying++
	defer func() { e.trying-- }()
	e.vm.Try(func() {
		defer e.rethrow()
		m = e.linked(file, src)
	})
	return m
}

// linked is byNode for a file that is not there because of an import statement. Node first
// looks for all that these statements name, in the file and in what it imports, and only then
// runs the files. So if it stops at one of the statements, it has run none of them.
func (e *engine) linked(file string, src []byte) *module {
	n := len(e.files)
	e.unlinked = false
	defer func() {
		if e.unlinked {
			for _, m := range e.files[n:] {
				if m.loader == node {
					delete(e.natives, m.file)
				}
			}
		}
		e.unlinked = false
	}()
	return e.byNode(file, src)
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
	jsonAttribute   = regexp.MustCompile(`[\s}]from\s*["']([^"'\n]+)["']\s*with\s*\{\s*["']?type["']?\s*:\s*["']json["']\s*,?\s*\}`)
	comment         = regexp.MustCompile(`//.*|/\*(?s:.*?)\*/`)
	enum            = regexp.MustCompile(`(?m)^[ \t]*(?:export\s+)?(?:const\s+)?enum\s+[\pL_$][\pL\pN_$]*\s*\{`)
)

// imported is what an import statement gets in Node. It stops with an error if the
// file imports something that the module does not export. The loader then finds
// more: the default export of a module without one is all of it.
func (e *engine) imported(from *module, name string, exports goja.Value) goja.Value {
	all := e.namespace(exports)
	for _, k := range from.imports[name] {
		if all.Get(k) == nil {
			e.unlinked = true
			e.throw("The requested module %q does not provide an export named %q", name, k)
		}
	}
	return all
}

// required is what require() gives in Node.
func (e *engine) required(m *module) goja.Value {
	exports := m.exports()
	if !m.compiled {
		return exports
	}
	// An ES module can say with this name what require() gives. It also has the name
	// from a CommonJS module of which it passes everything on.
	o := exports.(*goja.Object)
	if v := o.Get("module.exports"); v != nil {
		return v
	}
	if m.forRequire == nil {
		m.forRequire = o
		if o.Get("default") != nil {
			// For files that import statements were compiled to CommonJS in
			m.forRequire = e.listExports(o, o.Keys(), map[string]goja.Value{"__esModule": e.vm.ToValue(true)})
		}
	}
	return m.forRequire
}

// isNodeES reports whether a file is an ES module for Node.
func (e *engine) isNodeES(m *module, src string) bool {
	if isTypeScript(m.file) && (strings.Contains(filepath.ToSlash(m.file), "/node_modules/") || enum.MatchString(src)) {
		e.throw("Node does not run TypeScript in a package, or more than types")
	}
	t := e.packageType(m.file)
	switch filepath.Ext(m.file) {
	case ".mjs", ".mts":
		return true
	case ".cjs", ".cts":
		t = "commonjs"
	}
	if t != "" || !looksES(src) {
		if t == "commonjs" && isTypeScript(m.file) && looksES(withoutTypes(src)) {
			e.throw("Cannot use import statement outside a module")
		}
		return t == "module"
	}
	_, err := goja.Parse("", wrapper+src+"\n})", parser.WithDisableSourceMaps)
	return err != nil // the pattern is not only in a comment or a text
}

// withoutTypes is what Node runs of a file in TypeScript, without its comments.
func withoutTypes(src string) string {
	r := api.Transform(src, api.TransformOptions{Loader: api.LoaderTS, Target: api.ES2022, TsconfigRaw: onlyTypes, LogLevel: api.LogLevelSilent})
	return string(r.Code)
}

// onlyTypes has esbuild take nothing but the types out of a file, as Node does.
const onlyTypes = `{"compilerOptions": {"verbatimModuleSyntax": true}}`

// namespace is what `import * as` gives in Node: of a CommonJS module the
// exports, and all of them together as default and as module.exports.
func (e *engine) namespace(exports goja.Value) *goja.Object {
	o, ok := exports.(*goja.Object)
	if ok && e.isNamespace(o) {
		return o
	}
	names := ok && o.ClassName() != "Array"
	more := map[string]goja.Value{"default": exports, "module.exports": exports}
	for name, b := range e.builtins {
		if ok && b.exports == exports {
			isNode := jsmodule.IsNode(name) || name == "postcss"
			names = isNode
			if isNode || strings.HasPrefix(name, "tailwindcss/") || strings.HasPrefix(name, "daisyui") {
				delete(more, "module.exports") // it is an ES module
			}
		}
	}
	var keys []string
	if names {
		keys = o.Keys()
		if o.Get("__esModule") != nil {
			keys = append(keys, "__esModule")
		}
	}
	all := e.listExports(o, keys, more)
	e.namespaces[all] = true
	return all
}

// namespaceOf is namespace for a file. A JSON file has only a default export, and of one in
// CommonJS Node finds the name __esModule only in the text.
func (e *engine) namespaceOf(m *module) *goja.Object {
	exports := m.exports()
	if filepath.Ext(m.file) == ".json" {
		all := e.listExports(nil, nil, map[string]goja.Value{"default": exports})
		e.namespaces[all] = true
		return all
	}
	all := e.namespace(exports)
	if !m.compiled && !m.saysES && exports != goja.Value(all) {
		_ = all.Delete("__esModule")
	}
	return all
}

// isNamespace reports whether o has the exports of a module in the way that an
// import statement sees them in Node.
func (e *engine) isNamespace(o *goja.Object) bool {
	if e.namespaces[o] {
		return true
	}
	for _, m := range e.natives {
		if m.compiled && m.exports() == goja.Value(o) {
			return true
		}
	}
	return false
}

// tagModule makes o what the exports of an ES module are in a text: [object Module].
func (e *engine) tagModule(o *goja.Object) {
	_ = o.DefineDataPropertySymbol(goja.SymToStringTag, e.vm.ToValue("Module"), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_FALSE)
}

// listExports returns an object with the exports in o by these names and some
// more, in the order that Node has them in.
func (e *engine) listExports(o *goja.Object, keys []string, more map[string]goja.Value) *goja.Object {
	list := e.vm.NewObject()
	e.tagModule(list)
	keys = slices.AppendSeq(keys, maps.Keys(more))
	slices.Sort(keys)
	for _, k := range slices.Compact(keys) {
		v := more[k]
		if v == nil {
			v = o.Get(k)
		}
		set(list, k, v)
	}
	return list
}

// dropConflicts takes out of the exports of an ES module in Node what it passes on
// from two others (export * from) that both have the name, but not for the same.
func (e *engine) dropConflicts(m *module) {
	type export struct {
		value goja.Value
		file  string
		own   bool // and not something that the file has from yet another one
	}
	passedOn := map[string]export{}
	exports := m.exports().(*goja.Object)
	for _, name := range m.order {
		from, all := strings.CutPrefix(name, "* ")
		if !all {
			continue
		}
		file, _ := e.find(m, from, true)
		other := e.natives[file]
		names := e.require4(m, from, true).(*goja.Object)
		for _, k := range names.Keys() {
			now := export{names.Get(k), file, other == nil || !other.compiled || slices.Contains(other.own, k)}
			if o, ok := now.value.(*goja.Object); ok && e.isNamespace(o) {
				now.own = false // export * as k from
			}
			was, again := passedOn[k]
			isSame := again && now.value.StrictEquals(was.value) && (now.file == was.file || !now.own || !was.own)
			if again && !isSame && !slices.Contains(m.order, k) {
				_ = exports.Delete(k)
			}
			passedOn[k] = now
		}
	}
}

// ownExports lists what an ES module that esbuild compiled exports and does not
// have from another one.
func ownExports(code string) (names []string) {
	for _, m := range exportGetter.FindAllStringSubmatch(exportGetters.FindString(code), -1) {
		if m[2] == "" {
			names = append(names, m[1])
		}
	}
	return names
}

var (
	exportGetters = regexp.MustCompile(`(?s)\n__export\([\w$]+, \{\n.*?\n\}\);`)
	exportGetter  = regexp.MustCompile(`(?m)^  "?(.+?)"?: \(\) => (import_\w+\.)?`)
)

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
