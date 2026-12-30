package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/nodejs"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// A stand-in has the same files under the same names as one of Tailwind's packages, and
// only hands over to go4wind. A project takes it with an alias in its package.json, so
// that nothing else in it changes:
//
//	"@tailwindcss/vite": "npm:@go4wind/vite@^4.3.5"
//
// It has the version of Tailwind that it stands in for, because other packages ask for
// that in their peerDependencies.

type standIn struct {
	name, of string
	about    []field
	files    map[string]string // the file in the package, and what it has: a file in npm/, or a text after "="
}

// both is a package that `import` and `require` load, as most of Tailwind's.
func both(types string) object {
	return object{{"types", types}, {"import", "./index.mjs"}, {"require", "./index.js"}}
}

func (m *maker) standIns() ([]*pack, error) {
	plugin := func(part, exported string) map[string]string {
		return map[string]string{
			"index.js":   "='use strict'\n\nmodule.exports = require('go4wind/" + part + "')\n",
			"index.mjs":  "=export { default } from 'go4wind/" + part + "'\n",
			"index.d.ts": "=" + exported,
		}
	}
	loader := func(name string, peers ...field) standIn {
		about := []field{{"main", "./index.js"}, {"exports", object{{".", both("./index.d.ts")}}}}
		return standIn{name, "@tailwindcss/" + name, append(about, peers...), plugin("webpack", "import loader = require('go4wind/webpack')\nexport = loader\n")}
	}
	v4, err := m.data(4)
	if err != nil {
		return nil, err
	}
	v3, err := m.data(3)
	if err != nil {
		return nil, err
	}
	var packs []*pack
	for _, s := range []standIn{
		{"tailwindcss", "tailwindcss", []field{{"exports", exportsOf4()}, {"style", "index.css"}}, v4},
		{"tailwindcss", "tailwindcss 3", []field{
			{"main", "index.js"}, {"types", "types/index.d.ts"}, {"bin", object{{"tailwind", "lib/cli.js"}, {"tailwindcss", "lib/cli.js"}}},
		}, v3},
		{"vite", "@tailwindcss/vite", []field{
			{"exports", object{{".", object{{"types", "./index.d.mts"}, {"default", "./index.mjs"}}}}},
			{"peerDependencies", object{{"vite", "^5.2.0 || ^6 || ^7 || ^8"}}},
		}, map[string]string{"index.mjs": "=export { default } from 'go4wind/vite'\n", "index.d.mts": "=export { default, type PluginOptions } from 'go4wind/vite'\n"}},
		{"postcss", "@tailwindcss/postcss", []field{{"exports", object{{".", both("./index.d.ts")}}}},
			plugin("postcss", "import tailwindcss = require('go4wind/postcss')\nexport = tailwindcss\n")},
		loader("webpack", field{"peerDependencies", object{{"@rspack/core", "^1.0.0 || ^2.0.0"}, {"webpack", "^5.0.0"}}}, field{"peerDependenciesMeta", object{{"@rspack/core", optional}, {"webpack", optional}}}),
		loader("turbopack"),
		{"bun-plugin-tailwind", "bun-plugin-tailwind", []field{{"exports", object{{".", object{{"types", "./index.d.mts"}, {"default", "./index.mjs"}}}}}},
			map[string]string{"index.mjs": "=export { default } from 'go4wind/bun-tailwind'\n", "index.d.mts": "=export { default } from 'go4wind/bun-tailwind'\n"}},
		{"cli", "@tailwindcss/cli", []field{{"bin", object{{"tailwindcss", "dist/index.mjs"}}}, {"exports", object{{"./package.json", "./package.json"}}}},
			map[string]string{"dist/index.mjs": "cli/index.mjs"}},
		{"node", "@tailwindcss/node", []field{{"exports", object{
			{".", both("./index.d.ts")},
			{"./require-cache", object{{"types", "./require-cache.d.ts"}, {"default", "./require-cache.js"}}},
			{"./esm-cache-loader", "./esm-cache.loader.mjs"},
		}}}, map[string]string{
			"index.js": "node/index.js", "index.mjs": "node/index.mjs", "index.d.ts": "node/index.d.ts", "constants.js": "constants.js",
			"require-cache.js": "node/require-cache.js", "require-cache.d.ts": "=export declare function clearRequireCache(files: string[]): void\n",
			"esm-cache.loader.mjs": "node/esm-cache.loader.mjs",
		}},
		{"oxide", "@tailwindcss/oxide", []field{{"main", "index.js"}, {"types", "index.d.ts"}}, map[string]string{"index.js": "oxide/index.js", "index.d.ts": "oxide/index.d.ts"}},
	} {
		version, tag, of := tailwind4.Version, "latest", s.of
		if s.of == "tailwindcss 3" {
			version, tag, of = tailwind.Version, "v3", "tailwindcss"
		}
		if s.name == "bun-plugin-tailwind" {
			version = "0.1.2" // of its own, with Tailwind 4.1.14 inside
		}
		p := &pack{name: "@go4wind/" + s.name, version: version, tag: tag}
		p.about = append(always("Stands in for "+s.of+", with go4wind behind it, which is written in Go"), s.about...)
		needs := object{{"go4wind", "^" + m.version}}
		if s.name == "node" {
			needs = append(needs, field{"tailwindcss", "npm:@go4wind/tailwindcss@" + tailwind4.Version}) // for its types
		}
		if tag == "v3" {
			needs = append(needs, field{"postcss", "^8.4.47"}) // plugins use it without a word, as Tailwind's package has it
		}
		p.about = append(p.about, field{"dependencies", needs})
		for name, from := range s.files {
			text, isText := strings.CutPrefix(from, "=")
			if !isText {
				text = m.read("npm/" + from)
			}
			p.files = append(p.files, file{name, []byte(text), strings.HasPrefix(text, "#!")})
		}
		p.add("README.md", fmt.Sprintf(standInReadme, of, of, p.name, version, of, strings.TrimPrefix(site, "https://")))
		p.add("LICENSE", m.read("LICENSE"))
		p.add("NOTICE", m.read("NOTICE"))
		packs = append(packs, p)
	}
	return packs, nil
}

const standInReadme = "This package stands in for `%s`: it has the same files, and hands everything over to go4wind, which is Tailwind CSS written in Go. In `package.json`:\n\n    \"%s\": \"npm:%s@^%s\"\n\nWith npm, run `npm uninstall %s` before that, because npm keeps Tailwind's own if it is there and has the same version.\n\nMore about it: https://%s\n"

// typed is a file that has other types for `import`, because TypeScript wants to know which kind
// of module they are of.
func typed(file, imported string) object {
	return object{
		{"import", object{{"types", file + ".d.mts"}, {"default", imported}}},
		{"require", object{{"types", file + ".d.ts"}, {"default", file + ".js"}}},
	}
}

func exportsOf4() object {
	exports := object{{".", append(object{{"style", "./index.css"}}, typed("./index", "./index.mjs")...)}}
	for _, name := range []string{"plugin", "defaultTheme", "colors", "lib/util/flattenColorPalette"} {
		file := "./" + filepath.Base(name)
		for _, ending := range []string{"", ".js"} {
			exports = append(exports, field{"./" + name + ending, typed(file, file+".js")})
		}
	}
	exports = append(exports, field{"./package.json", "./package.json"})
	for _, name := range []string{"index", "preflight", "theme", "utilities"} {
		exports = append(exports, field{"./" + name + ".css", "./" + name + ".css"}, field{"./" + name, "./" + name + ".css"})
	}
	return exports
}

// data returns the files that stand in for the package tailwindcss, with those that have
// Tailwind's colors and its default theme.
func (m *maker) data(version int) (map[string]string, error) {
	files := map[string]string{"plugin.js": "plugin.js", "flattenColorPalette.js": "flattenColorPalette.js"}
	folder := fmt.Sprintf("npm/tailwindcss-%d", version)
	root := filepath.Join(m.root, filepath.FromSlash(folder))
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			name, _ := filepath.Rel(root, path)
			files[filepath.ToSlash(name)] = strings.TrimPrefix(folder, "npm/") + "/" + filepath.ToSlash(name)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	name := "tailwind/default_config.json"
	if version == 4 {
		name = "tailwind4/default_theme.json"
		files["constants.js"] = "constants.js"
		for _, css := range []string{"index", "theme", "preflight", "utilities"} {
			files[css+".css"] = "=" + m.read("tailwind4/css/"+css+".css")
		}
	}
	parsed, err := tailwind.ParseJSON([]byte(m.read(name)))
	if err != nil {
		return nil, err
	}
	all := parsed.(*tailwind.Obj)
	part := func(name string) *tailwind.Obj {
		v, _ := all.Get(name)
		o, _ := v.(*tailwind.Obj)
		return o
	}
	files["colors.js"] = "=" + colorsFile(part("colors"), part("colorAliases"))
	files["defaultTheme.js"] = "=" + themeFile(part("theme"), version)
	if version == 4 {
		files["colors.d.ts"] = "=" + typesFile(part("colors"))
		files["defaultTheme.d.ts"] = "=" + typesFile(part("theme"))
		for name, from := range files {
			if name, ok := strings.CutSuffix(name, ".d.ts"); ok {
				text, isText := strings.CutPrefix(from, "=")
				if !isText {
					text = m.read("npm/" + from)
				}
				files[name+".d.mts"] = "=" + strings.ReplaceAll(text, "'./types'", "'./types.mjs'")
			}
		}
	}
	if version == 3 {
		for module, names := range tailwind.JSHelpers() {
			module = strings.TrimPrefix(module, "tailwindcss/")
			if _, has := files[module+".js"]; !has {
				files[module+".js"] = "=" + helperFile(module, names)
			}
		}
		// The files that programs find these in as well
		for file, to := range map[string]string{
			"lib/public/colors": "colors", "lib/public/create-plugin": "plugin", "lib/util/createPlugin": "plugin", "lib/public/default-config": "defaultConfig",
			"lib/public/default-theme": "defaultTheme", "lib/public/load-config": "loadConfig", "lib/public/resolve-config": "resolveConfig", "lib/lib/load-config": "loadConfig",
		} {
			files[file+".js"] = "='use strict'\n\nexports.__esModule = true\nexports.default = require('../../" + to + ".js')\n"
			if file == "lib/lib/load-config" {
				files[file+".js"] = "='use strict'\n\nexports.loadConfig = require('../../loadConfig.js')\n"
			}
		}
		files["lib/css/preflight.css"] = "=" + m.read("tailwind/preflight.css")
		files["stubs/config.full.js"] = "=module.exports = require('../defaultConfig.js')\n"
		files["defaultConfig.js"] = "='use strict'\n\nmodule.exports = { content: [], presets: [], darkMode: 'media', theme: require('./defaultTheme.js'), plugins: [] }\n"
	}
	return files, nil
}

// helperFile returns a file with functions from inside of Tailwind, which are in Go here.
func helperFile(module string, names []string) string {
	text := "// Tailwind has this for itself, but there are plugins that use it.\n'use strict'\n\nconst { helper } = require('go4wind/tailwind3')\n\nexports.__esModule = true\n"
	for _, name := range names {
		text += fmt.Sprintf("exports.%s = helper('tailwindcss/%s', '%s')\n", name, module, name)
	}
	return text
}

// script writes values as JavaScript.
type script struct {
	strings.Builder
	depth   int
	section string // of the theme
}

var identifier = regexp.MustCompile(`^([a-zA-Z_$][\w$]*|0|[1-9]\d*)$`)

func key(name string) string {
	if identifier.MatchString(name) {
		return name
	}
	return text(name)
}

func text(s string) string {
	if !strings.ContainsAny(s, "'\\\n") {
		return "'" + s + "'"
	}
	return strconv.Quote(s)
}

// value writes a value. In a theme for version 3, an object with one key that starts with
// `$` is an expression, see reference/export-default-config.cjs.
func (w *script) value(v any) {
	switch v := v.(type) {
	case string:
		w.WriteString(text(v))
	case []any:
		w.WriteString("[")
		for i, item := range v {
			if i > 0 {
				w.WriteString(", ")
			}
			w.value(item)
		}
		w.WriteString("]")
	case *tailwind.Obj:
		if args, ok := v.Get("$theme"); ok {
			w.WriteString("theme(")
			for i, arg := range args.([]any) {
				if i > 0 {
					w.WriteString(", ")
				}
				w.value(arg)
			}
			w.WriteString(")")
			return
		}
		if of, ok := v.Get("$breakpoints"); ok {
			w.WriteString("breakpoints(")
			w.value(of)
			w.WriteString(")")
			return
		}
		w.WriteString("{\n")
		w.depth++
		w.fields(v)
		w.depth--
		w.line("}", "")
	default:
		text, _ := json.Marshal(v)
		w.Write(text)
	}
}

func (w *script) line(text, end string) {
	w.WriteString(strings.Repeat("  ", w.depth) + text + end)
}

func (w *script) fields(o *tailwind.Obj) {
	if parts, ok := o.Get("$merge"); ok {
		for _, part := range parts.([]any) {
			if literal, ok := part.(*tailwind.Obj); ok && !isExpression(literal) {
				w.fields(literal)
				continue
			}
			w.line("...", "")
			w.value(part)
			w.WriteString(",\n")
		}
		return
	}
	for name, v := range o.All() {
		switch name {
		case "__BARE_VALUE__": // go4wind knows it by the section
			w.line("__BARE_VALUE__: bare("+text(w.section)+", "+text(tailwind.BareValueText(nodejs.BareValueOf(w.section)))+"),", "\n")
		case "...":
			w.line("...theme("+text(v.(string))+"),", "\n")
		default:
			w.line(key(name)+": ", "")
			w.value(v)
			w.WriteString(",\n")
		}
	}
}

func keys(o *tailwind.Obj) (names []string) {
	for name := range o.All() {
		names = append(names, name)
	}
	return names
}

func isExpression(v any) bool {
	o, ok := v.(*tailwind.Obj)
	return ok && slices.ContainsFunc(keys(o), func(key string) bool { return strings.HasPrefix(key, "$") })
}

// typesFile returns the types of the colors or of a theme for Tailwind 4.
func typesFile(values *tailwind.Obj) string {
	w := new(script)
	w.WriteString("// What Tailwind has here.\nimport type { NamedUtilityValue, PluginUtils } from './types'\n\ndeclare const values: ")
	w.typeOf(values)
	w.WriteString("\nexport { values as default }\n")
	return w.String()
}

func (w *script) typeOf(v any) {
	switch v := v.(type) {
	case string:
		w.WriteString("string")
	case []any:
		var types []string
		for _, item := range v {
			t := &script{depth: w.depth}
			if t.typeOf(item); !slices.Contains(types, t.String()) {
				types = append(types, t.String())
			}
		}
		w.WriteString("(" + strings.Join(types, " | ") + ")[]")
	case *tailwind.Obj:
		if _, ok := v.Get("..."); ok || isExpression(v) {
			w.WriteString("(utils: PluginUtils) => any")
			return
		}
		w.WriteString("{\n")
		w.depth++
		for name, v := range v.All() {
			w.line(key(name)+": ", "")
			if name == "__BARE_VALUE__" {
				w.WriteString("(value: NamedUtilityValue) => string | undefined")
			} else {
				w.typeOf(v)
			}
			w.WriteString("\n")
		}
		w.depth--
		w.line("}", "")
	default:
		fmt.Fprintf(w, "%s", map[bool]string{true: "number", false: "any"}[isNumber(v)])
	}
}

func isNumber(v any) bool {
	_, ok := v.(float64)
	return ok
}

func colorsFile(colors, aliases *tailwind.Obj) string {
	w := new(script)
	w.WriteString("// Tailwind's colors.\n'use strict'\n")
	for name, color := range colors.All() {
		w.WriteString("\nexports." + name + " = ")
		w.value(color)
	}
	w.WriteString("\n")
	if aliases != nil {
		w.WriteString("\n// Names of before\nfor (const [old, name] of Object.entries(")
		w.value(aliases)
		w.WriteString(")) {\n  Object.defineProperty(exports, old, { get: () => exports[name], enumerable: true })\n}\n")
	}
	return w.String()
}

func themeFile(theme *tailwind.Obj, version int) string {
	w := new(script)
	w.WriteString("// Tailwind's default theme.\n'use strict'\n")
	if version == 4 {
		w.WriteString(bareValues)
	}
	for name, section := range theme.All() {
		w.section = name
		w.WriteString("\nexports." + name + " = ")
		o, _ := section.(*tailwind.Obj)
		spreads := ""
		if o != nil {
			if v, ok := o.Get("..."); ok {
				spreads = v.(string)
			}
		}
		onlySpreads := spreads != "" && !slices.ContainsFunc(keys(o), func(key string) bool { return key != "..." })
		switch {
		case name == "colors" && version == 4:
			w.WriteString("() => ({ ...require('./colors.js') })")
		case onlySpreads:
			w.WriteString("({ theme }) => theme(" + text(spreads) + ")")
		case version == 3 && isExpression(o):
			names := "{ theme }"
			if data, _ := json.Marshal(o); strings.Contains(string(data), "$breakpoints") {
				names = "{ theme, breakpoints }"
			}
			if _, isMerge := o.Get("$merge"); isMerge {
				w.WriteString("(" + names + ") => (")
				w.value(o)
				w.WriteString(")")
			} else {
				w.WriteString("(" + names + ") => ")
				w.value(o)
			}
		case spreads != "":
			w.WriteString("({ theme }) => (")
			w.value(o)
			w.WriteString(")")
		default:
			w.value(section)
		}
		w.WriteString("\n")
	}
	return w.String()
}

const bareValues = `
// The function for numbers that a section does not have, such as the 7 in border-7. What it
// does is in go4wind, which knows it by the section
const bare = (section, text) => Object.defineProperties(() => {}, { bareValueOf: { value: section }, toString: { value: () => text } })
`
