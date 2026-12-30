package tailwind4

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
)

// This file finds the stylesheets, plugins and configs that a stylesheet names.
// It is a port of loadStylesheet and loadModule in
// @tailwindcss/node/src/compile.ts, and of what those use of enhanced-resolve
// 5.27.3.

// LoadFile reads a stylesheet that another one imports, the way the Tailwind CLI
// does. It is for [Options.LoadStylesheet].
//
// base is the folder of the other stylesheet. "./button.css" starts from there.
// "ui" and "ui/button.css" are in the package ui, in a node_modules folder there
// or above, or where Yarn's Plug'n'Play has it. When there is none, LoadFile returns
// the one of [PackageStylesheet], if that has it.
func LoadFile(id, base string) (sheet Stylesheet, err error) {
	path, err := stylesheets.find(id, base)
	if err != nil {
		if builtIn, ok := PackageStylesheet(id); ok && isNotFound(err) {
			return builtIn, nil
		}
		return sheet, err
	}
	content, err := jsmodule.FromDisk(path)
	return Stylesheet{Content: jsmodule.Text(content), Base: filepath.Dir(path), Path: path}, err
}

// FindStylesheet returns the file that [LoadFile] reads. There is none for a stylesheet
// that go4wind has itself.
func FindStylesheet(id, base string) (path string, err error) { return stylesheets.find(id, base) }

// FindModule returns the file of a plugin or config that a stylesheet names, the
// way the Tailwind CLI finds it. base is the folder of the stylesheet.
func FindModule(id, base string) (path string, err error) {
	path, noImport := esModules.find(id, base)
	if noImport == nil {
		return path, nil
	}
	path, err = commonJS.find(id, base)
	var tried, more *jsmodule.Tried
	if errors.As(err, &tried) && errors.As(noImport, &more) {
		tried.Files = append(tried.Files, more.Files...)
	}
	return path, err
}

// fileKind is a kind of files, and where a package.json has them.
type fileKind struct {
	extensions []string // that a name can be without
	main       string   // the field for the main file
	conditions []string // of `exports` and `imports`, besides "default"
}

var (
	stylesheets = fileKind{[]string{".css"}, "style", []string{"style"}}
	esModules   = fileKind{[]string{".js", ".json", ".node", ".ts"}, "main", []string{"node", "import"}}
	commonJS    = fileKind{esModules.extensions, "main", []string{"node", "require"}}
)

// find looks for the file that a stylesheet in the folder base names.
func (kind fileKind) find(id, base string) (path string, err error) {
	base, err = filepath.Abs(base)
	if err != nil {
		return "", err
	}
	r := &resolver{fileKind: kind, folders: []string{base}}
	defer func() {
		if e := (*Error)(nil); errors.As(err, &e) && e.Err == nil {
			e.Err = &jsmodule.Tried{Files: r.tried}
		}
	}()
	defer catch(&err)
	for folder := base; folder != filepath.Dir(folder); {
		folder = filepath.Dir(folder)
		r.folders = append(r.folders, folder)
	}
	path = r.find(id, false)
	if path == "" {
		return "", &Error{Message: fmt.Sprintf("Can't resolve '%s' in '%s'", id, base), NotFound: true}
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	return path + r.suffix, nil
}

// A resolver looks for one file. Its methods return the path, or "" when there
// is none.
type resolver struct {
	fileKind
	folders []string // that of the stylesheet, and those above
	suffix  string   // what follows the name: `?inline` or `#part`
	mains   []string // the folders whose main file was looked for
	tried   []string // the files that the result depends on, unless there is one
}

// find looks for what an `@import` names, or for what the `imports` of a
// package have instead.
func (r *resolver) find(id string, isTarget bool) string {
	name, suffix := splitSuffix(id)
	if strings.HasPrefix(suffix, "#") {
		// It can be a part of the name
		r.suffix = ""
		if path := r.named(id, isTarget); path != "" {
			return path
		}
	}
	r.suffix = suffix
	return r.named(name, isTarget)
}

// splitSuffix splits `./a.css?inline` before the `?`, or before a `#`.
func splitSuffix(id string) (name, suffix string) {
	for i, c := range id {
		if c == '?' || c == '#' && i > 0 {
			return id[:i], id[i:]
		}
	}
	return id, ""
}

func (r *resolver) named(name string, isTarget bool) string {
	name, isFolder := strings.CutSuffix(name, "/")
	first, _, _ := strings.Cut(name, "/")
	isPrivate := strings.HasPrefix(name, "#")
	switch {
	case strings.HasPrefix(name, "/") || filepath.IsAbs(name):
		return r.file(filepath.Clean(name), isFolder)
	case isPrivate && !isTarget:
		return r.private(name, isFolder)
	case name == "" || first == "." || first == ".." || isPrivate:
		return r.file(filepath.Join(r.folders[0], name), isFolder)
	default:
		return r.module(name, isFolder)
	}
}

// file looks for a file at a path, or with an extension added to it, and for the
// main one of a folder.
func (r *resolver) file(path string, isFolder bool) string {
	if !isFolder {
		if found := r.fileAt(path); found != "" {
			return found
		}
	}
	if p := r.readPackage(path); p != nil && !slices.Contains(r.mains, path) {
		if main, _ := p.field(r.main).(string); main != "" && main != "." {
			r.mains = append(r.mains, path)
			if found := r.file(filepath.Join(path, main), strings.HasSuffix(main, "/")); found != "" {
				return found
			}
		}
	}
	return r.fileAt(filepath.Join(path, "index"))
}

func (r *resolver) fileAt(path string) string {
	for _, name := range r.names(path) {
		r.tried = append(r.tried, name)
		if info, err := jsmodule.Stat(name); err == nil && info.Mode().IsRegular() {
			return name
		}
	}
	return ""
}

// names returns the paths that a file can have, with an extension added to it or none.
func (kind fileKind) names(path string) []string {
	names := []string{path}
	for _, extension := range kind.extensions {
		names = append(names, path+extension)
	}
	return names
}

// lacks is for a package that is not there. It adds what would be looked for first.
func (r *resolver) lacks(folder, name string) string {
	r.tried = append(r.tried, filepath.Join(folder, "package.json"))
	r.tried = append(r.tried, r.names(filepath.Join(folder, name))...)
	return ""
}

func isFolderAt(path string) bool {
	info, err := jsmodule.Stat(path)
	return err == nil && info.IsDir()
}

// module looks for a file of a package: `ui`, `@org/ui/button.css`.
func (r *resolver) module(name string, isFolder bool) string {
	// A package can use its own name
	if p := r.nearestPackage(); p != nil && p.field("exports") != nil {
		if own, ok := p.field("name").(string); ok && (name == own || strings.HasPrefix(name, own+"/")) {
			return r.inPackage(p.folder, "."+name[len(own):], isFolder)
		}
	}

	parts := strings.SplitN(name, "/", 3)
	if strings.HasPrefix(name, "@") {
		parts = parts[:min(2, len(parts))]
	} else {
		parts = parts[:1]
	}
	pkg := strings.Join(parts, "/")
	var folders []string
	for _, folder := range r.folders {
		folders = append(folders, filepath.Join(folder, "node_modules"))
	}
	for _, folder := range filepath.SplitList(os.Getenv("NODE_PATH")) {
		if filepath.IsAbs(folder) {
			folders = append(folders, folder)
		}
	}
	for _, folder := range folders {
		if !isFolderAt(folder) { // to save looking for each name that the package can have
			r.lacks(filepath.Join(folder, pkg), "."+name[len(pkg):])
			continue
		}
		if path := r.inPackage(filepath.Join(folder, pkg), "."+name[len(pkg):], isFolder); path != "" {
			return path
		}
	}
	if folder := jsmodule.ReadFile(nil).FromYarn(r.folders[0], pkg); folder != "" {
		return r.inPackage(folder, "."+name[len(pkg):], isFolder)
	}
	return ""
}

// inPackage looks for a file in the folder of a package. name is `.` for the
// main one, or starts with `./`.
func (r *resolver) inPackage(folder, name string, isFolder bool) string {
	if name == "." && !isFolder {
		if found := r.fileAt(folder); found != "" {
			return found
		}
	}
	if !isFolderAt(folder) {
		return r.lacks(folder, name) // even if there is a `/../` in the name
	}
	p := r.readPackage(folder)
	if p == nil || p.field("exports") == nil {
		return r.file(filepath.Join(folder, name), isFolder)
	}
	if name == "." && r.suffix != "" {
		name = "./"
	}
	name += r.suffix
	target := r.paths(p, "exports").target(name, isFolder)
	file, suffix := splitSuffix(target)
	r.suffix = suffix
	path := r.file(filepath.Join(folder, file), strings.HasSuffix(file, "/"))
	if path == "" || target == "" {
		throw("Package path %s is exported from package %s, but no valid target file was found (see exports field in %s)", name, folder, p.path)
	}
	return path
}

// private looks for what a package calls `#button` in its own files.
func (r *resolver) private(name string, isFolder bool) string {
	p := r.nearestPackage()
	if p == nil || p.field("imports") == nil {
		return ""
	}
	target := r.paths(p, "imports").target(name+r.suffix, isFolder)
	if target == "" {
		return ""
	}
	if !strings.HasPrefix(target, ".") {
		return r.find(target, true)
	}
	file, suffix := splitSuffix(target)
	r.suffix = suffix
	return r.file(filepath.Join(p.folder, file), false)
}

// packageJSON is a package.json.
type packageJSON struct {
	folder, path string
	fields       *jsonObject
}

type jsonObject = orderedMap[string, any]

// readPackage returns the package.json in a folder, or nil.
func (r *resolver) readPackage(folder string) *packageJSON {
	path := filepath.Join(folder, "package.json")
	r.tried = append(r.tried, path)
	content, err := jsmodule.FromDisk(path)
	if err != nil {
		return nil
	}
	if err := json.Unmarshal(content, new(any)); err != nil {
		throw("%s: %v", path, err)
	}
	fields, ok := readJSON(json.NewDecoder(bytes.NewReader(content))).(*jsonObject)
	if !ok {
		fields = &jsonObject{}
	}
	return &packageJSON{folder: folder, path: path, fields: fields}
}

// readJSON reads a value of a valid file. The order of the keys in an object
// matters, so it does not make a map.
func readJSON(d *json.Decoder) any {
	token, _ := d.Token()
	switch token {
	case json.Delim('{'):
		object := &jsonObject{}
		for d.More() {
			key, _ := d.Token()
			object.set(key.(string), readJSON(d))
		}
		d.Token()
		return object
	case json.Delim('['):
		list := []any{}
		for d.More() {
			list = append(list, readJSON(d))
		}
		d.Token()
		return list
	}
	return token
}

// nearestPackage returns the package that the stylesheet is in, or nil.
func (r *resolver) nearestPackage() *packageJSON {
	for _, folder := range r.folders {
		if p := r.readPackage(folder); p != nil {
			return p
		}
	}
	return nil
}

// field returns the value of a field, or nil. For JavaScript there is also none
// when it is "", 0 or false.
func (p *packageJSON) field(name string) any {
	value, _ := p.fields.get(name)
	if value == "" || value == 0.0 || value == false {
		return nil
	}
	return value
}

// packagePaths is `exports` or `imports` of a package.json, which has the files
// for names such as `./button.css`, `./icons/*` and `#button`.
type packagePaths struct {
	*jsonObject
	name       string
	p          *packageJSON
	conditions []string
}

func (kind fileKind) paths(p *packageJSON, name string) *packagePaths {
	value := p.field(name)
	object, ok := value.(*jsonObject)
	if !ok {
		object = &jsonObject{}
	}
	paths := &packagePaths{object, name, p, kind.conditions}
	if name == "imports" {
		return paths
	}

	keys := object.keys()
	isCondition := func(key string) bool { return !strings.HasPrefix(key, ".") && !strings.HasPrefix(key, "/") }
	conditions := !ok || len(keys) > 0 && isCondition(keys[0])
	for _, key := range keys {
		if isCondition(key) != conditions || !conditions && key != "." && !strings.HasPrefix(key, "./") {
			if conditions {
				key = keys[0]
			}
			paths.fail(`Exports field key should be relative path and start with "." (key: %q)`, key)
		}
	}
	if conditions {
		// It has only the main file
		paths.jsonObject = &jsonObject{}
		paths.set(".", value)
	}
	return paths
}

func (paths *packagePaths) fail(format string, args ...any) {
	throw(format+" (see %s field in %s)", append(args, paths.name, paths.p.path)...)
}

// target returns the file for a name, or the package that has it. It is "" when
// that is all the package.json has for the name.
func (paths *packagePaths) target(name string, isFolder bool) string {
	if isFolder {
		throw("Resolving to directories is not possible with the %s field (request was %s/)", paths.name, name)
	}
	key, rest := paths.match(name)
	var targets []string
	if key != "" {
		value, _ := paths.get(key)
		targets = paths.fill(paths.pick(value), key, rest)
	}
	for i, target := range targets {
		switch {
		case target == "":
		case paths.allow(target):
			return target
		case i == len(targets)-1:
			throw(`Invalid "%s" target "%s" defined for "%s" in the package config %s, targets must start with "./"`, paths.name, target, key, paths.p.path)
		}
	}
	if len(targets) > 0 {
		return ""
	}
	if paths.name == "imports" {
		paths.fail("Package import %s is not imported from package %s", name, paths.p.folder)
	}
	conditions := `the condition "` + paths.conditions[0] + `"`
	if len(paths.conditions) > 1 {
		conditions = `the conditions ["` + strings.Join(paths.conditions, `","`) + `"]`
	}
	paths.fail(`"%s" is not exported under %s from package %s`, name, conditions, paths.p.folder)
	return ""
}

// allow tells whether a target is one that a package may have: a file in it, or
// another package for `imports`.
func (paths *packagePaths) allow(target string) bool {
	target, _ = splitSuffix(target)
	isImports := paths.name == "imports"
	if isImports && !strings.HasPrefix(target, ".") {
		return true
	}
	if !isImports && !strings.HasPrefix(target, "./") {
		return false
	}
	target = strings.ReplaceAll(target[min(2, len(target)):], `\`, "/")
	for part := range strings.SplitSeq(target, "/") {
		if decoded, err := url.PathUnescape(part); err == nil {
			part = decoded
		}
		if part == "." || part == ".." || part == "" && isImports || asciiLower(part) == "node_modules" {
			return false
		}
	}
	return true
}

// match returns the key for a name: the name itself, or the best one with a `*`
// for the rest of the name or a `/` before it, or "".
func (paths *packagePaths) match(name string) (key, rest string) {
	if paths.has(name) && !strings.Contains(name, "*") {
		return name, ""
	}
	for k := range paths.all() {
		start, end, isPattern := strings.Cut(k, "*")
		if !isPattern && !strings.HasSuffix(k, "/") || strings.Contains(end, "*") {
			continue
		}
		if len(name) >= len(k) && strings.HasPrefix(name, start) && strings.HasSuffix(name, end) && isMoreSpecific(k, key) {
			key, rest = k, name[len(start):len(name)-len(end)]
		}
	}
	return key, rest
}

// isMoreSpecific tells whether a key goes before another one: the one with more
// before its `*` does.
func isMoreSpecific(a, b string) bool {
	startA, _, isPatternA := strings.Cut(a, "*")
	startB, _, isPatternB := strings.Cut(b, "*")
	lengthA, lengthB := len(startA), len(startB)
	if isPatternA {
		lengthA++
	}
	if isPatternB {
		lengthB++
	}
	if lengthA != lengthB {
		return lengthA > lengthB
	}
	return !isPatternB || isPatternA && len(a) > len(b)
}

// pick returns what a value has for this kind of files. It can depend on
// conditions: { "import": "./index.js", "style": "./index.css" }.
func (paths *packagePaths) pick(value any) any {
	picked, _ := paths.firstCondition(value)
	return picked
}

func (paths *packagePaths) firstCondition(value any) (picked any, ok bool) {
	conditions, isObject := value.(*jsonObject)
	if !isObject {
		return value, true
	}
	for name, value := range conditions.all() {
		if name == "default" || slices.Contains(paths.conditions, name) {
			if picked, ok := paths.firstCondition(value); ok {
				return picked, true
			}
		}
	}
	return nil, false
}

// fill puts the rest of a name in the targets of its key.
func (paths *packagePaths) fill(value any, key, rest string) (targets []string) {
	switch value := value.(type) {
	case string:
		isFolder := strings.HasSuffix(key, "/")
		if target, _ := splitSuffix(value); target != "" && strings.HasSuffix(target, "/") != isFolder {
			if isFolder {
				paths.fail(`Expecting folder to folder mapping. %q should end with "/"`, value)
			}
			paths.fail(`Expecting file to file mapping. %q should not end with "/"`, value)
		}
		if isFolder {
			value += rest
		} else if strings.Contains(key, "*") {
			value = strings.ReplaceAll(value, "*", rest)
		}
		targets = append(targets, value)
	case []any:
		for _, item := range value {
			switch item := item.(type) {
			case string:
				targets = append(targets, paths.fill(item, key, rest)...)
			case *jsonObject:
				if picked := paths.pick(item); picked != "" { // as if no condition was met
					targets = append(targets, paths.fill(picked, key, rest)...)
				}
			}
		}
	}
	return targets
}
