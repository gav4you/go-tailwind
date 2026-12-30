package templpages

import (
	"crypto/sha256"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file finds what the Go of a project says without running it: its constants, types
// and functions.

// folder is a package.
type folder struct {
	name   string
	views  map[string]*view // a method as "Type.Name"
	values map[string]declared
	vars   map[string]declared    // the types of variables that have one written there
	fixed  map[string]bool        // the constants
	known  map[string]value       // the values that something has asked for
	funcs  map[string]*function   // a method as "Type.Name" and ".Name"
	named  map[string][]*function // the methods by their names alone
	kinds  map[string]typeKind
	types  map[string]declared
	fields map[string]declared // of the structs, as "Type.Name"
	embeds map[string]bool     // the structs in structs as ".Name", of all packages
	files  []*file
	isRead bool               // the files without components too
	users  map[string][]*user // see usersOf
}

// file is one of Go or of templ.
type file struct {
	id      int // 1 for the first one that was read
	name    string
	src     string // without comments
	folder  *folder
	imports map[string]string // the paths of packages by their names here
	views   []*view
	funcs   []*function
	vars    []ast.Expr   // the values of variables
	written map[int]bool // where the elements start that are in a page
}

// view is a component.
type view struct {
	file    *file
	name    string
	head    string    // its name with what is around that, as Go has it
	fn      *function // see function
	recv    param     // of a method
	params  []param
	body    []node
	start   int // in the file
	end     int
	isPart  bool // of another one
	isDone  bool
	isAlone bool // there is a page of it alone
}

type param struct {
	name   string
	typ    ast.Expr
	isRest bool // it stands for any number of them
}

type declared struct {
	ast.Expr
	file *file
}

type function struct {
	name     string
	file     *file
	recv     param
	params   []param
	results  []string   // their names, if they have some
	gets     []ast.Expr // the types of the results
	body     []ast.Stmt
	from     int // where it starts in the file
	start    int // and its body
	end      int
	isView   bool                        // it returns a component
	isShared bool                        // it is a method on a pointer
	ran      map[[sha256.Size]byte]value // what it gave back, by what it got
	set      ways                        // what it changes, see setIn
	puts     map[string][]held           // what it puts into something else
	gives    [][]held                    // what its results can be, or have in them
	at       int                         // its place among the functions of which that isn't known yet
	isOpen   bool                        // it is one of them
	isMixed  bool                        // it puts so much into others that puts is empty
	callers  map[*function]bool          // those of them that call it
}

type typeKind int

const (
	otherType typeKind = iota + 1
	mapType
	listType
	structType
)

func (p *Project) folder(name string) *folder {
	f := p.folders[name]
	if f == nil {
		f = &folder{name: name, views: map[string]*view{}, values: map[string]declared{}, vars: map[string]declared{}, fixed: map[string]bool{}, known: map[string]value{}, funcs: map[string]*function{}, named: map[string][]*function{}, kinds: map[string]typeKind{}, types: map[string]declared{}, fields: map[string]declared{}, embeds: p.embeds}
		p.folders[name] = f
	}
	return f
}

// add reads a file of templ, or one of Go.
func (p *Project) add(name, src string) {
	p.files++
	f := &file{id: p.files, name: name, src: src, folder: p.folder(filepath.Dir(name)), imports: map[string]string{}}
	if strings.HasSuffix(name, ".templ") {
		src = p.addViews(f)
	}
	parsed, _ := parser.ParseFile(token.NewFileSet(), "", src, 0)
	if parsed == nil {
		return
	}
	p.names[f.folder.name] = parsed.Name.Name
	f.folder.files = append(f.folder.files, f)
	for _, d := range parsed.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			f.addFunction(d)
		case *ast.GenDecl:
			f.addValues(d)
		}
	}
}

// addViews reads the components in a file of templ, and returns what is Go in it.
func (p *Project) addViews(f *file) string {
	rest := []byte(f.src)
	for r := (&reader{file: f, src: f.src}); r.pos < len(f.src); {
		start := r.pos
		isView := r.has("templ ")
		if start > 0 && f.src[start-1] != '\n' || !isView && !r.has("css ") && !r.has("script ") {
			r.pos = r.behind()
			continue
		}
		var sign code
		v := &view{file: f}
		ok := false
		if isView {
			sign, v.body, ok = r.component()
		}
		if !ok { // up to a bracket at the start of a line
			r.pos = start
			if n := strings.Index(f.src[start:], "\n}"); n >= 0 {
				r.pos += n
			}
			r.pos += len("\n}")
		}
		for i := start; i < min(r.pos, len(rest)); i++ {
			if rest[i] != '\n' {
				rest[i] = ' '
			}
		}
		if !ok || !v.sign(sign.text) {
			continue
		}
		v.start, v.end = start, r.pos
		f.views = append(f.views, v)
		p.views = append(p.views, v)
		key := v.name
		if v.recv.name != "" {
			p.methods[v.name] = append(p.methods[v.name], v)
			key = nameOf(plain(v.recv.typ)) + "." + key
		}
		if f.folder.views[key] == nil {
			f.folder.views[key] = v
		}
	}
	return string(rest)
}

// sign reads what is between the word templ and the bracket: Card(title string), or
// (c Card) Body().
func (v *view) sign(text string) bool {
	parsed, _ := parser.ParseFile(token.NewFileSet(), "", "package p\nfunc "+text+"{}", parser.SkipObjectResolution)
	if parsed == nil || len(parsed.Decls) == 0 {
		return false
	}
	fn, ok := parsed.Decls[0].(*ast.FuncDecl)
	if !ok {
		return false
	}
	v.head, v.name, v.recv = text, fn.Name.Name, recvOf(fn)
	v.params = paramsOf(fn.Type)
	return true
}

// function returns a component as a function with the same code, for finding out what that
// changes.
func (v *view) function() *function {
	if v.fn != nil {
		return v.fn
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), "", "package p\nfunc "+v.head+"{\n"+asGo(v.body)+"}", 0)
	if err == nil {
		v.fn = v.file.newFunction(parsed.Decls[0].(*ast.FuncDecl))
		return v.fn
	}
	all := map[string]bool{"?": true}
	v.fn = &function{name: v.name, file: v.file, recv: v.recv, params: v.params, set: ways{v.recv.name: all}}
	for _, p := range v.params {
		v.fn.set[p.name] = all
	}
	return v.fn
}

// recvOf returns what a method is on. The name is "_" if it has none, and "" for a function.
func recvOf(fn *ast.FuncDecl) param {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return param{}
	}
	one := fn.Recv.List[0]
	if len(one.Names) == 0 {
		return param{name: "_", typ: one.Type}
	}
	return param{name: one.Names[0].Name, typ: one.Type}
}

// typeName returns the name of a type, as Card for *ui.Card.
func typeName(t ast.Expr) string {
	name := nameOf(plain(t))
	return name[strings.LastIndexByte(name, '.')+1:]
}

func paramsOf(t *ast.FuncType) (all []param) {
	for _, one := range t.Params.List {
		_, isRest := one.Type.(*ast.Ellipsis)
		if len(one.Names) == 0 {
			all = append(all, param{"_", one.Type, isRest})
		}
		for _, n := range one.Names {
			all = append(all, param{n.Name, one.Type, isRest})
		}
	}
	return all
}

// newFunction returns a function that has something in it.
func (f *file) newFunction(d *ast.FuncDecl) *function {
	fn := &function{name: d.Name.Name, file: f, recv: recvOf(d), params: paramsOf(d.Type), body: d.Body.List, from: int(d.Pos()) - 1, start: int(d.Body.Pos()) - 1, end: int(d.Body.End()) - 1}
	_, fn.isShared = fn.recv.typ.(*ast.StarExpr)
	return fn
}

func (f *file) addFunction(d *ast.FuncDecl) {
	if d.Body == nil {
		return
	}
	fn := f.newFunction(d)
	f.funcs = append(f.funcs, fn)
	if d.Type.Results != nil {
		for _, one := range d.Type.Results.List {
			if t, ok := one.Type.(*ast.SelectorExpr); ok && t.Sel.Name == "Component" {
				fn.isView = true
			}
			for _, n := range one.Names {
				fn.results, fn.gets = append(fn.results, n.Name), append(fn.gets, one.Type)
			}
			if one.Names == nil {
				fn.gets = append(fn.gets, one.Type)
			}
		}
	}
	if d.Recv == nil || len(d.Recv.List) == 0 {
		f.folder.funcs[d.Name.Name] = fn
		return
	}
	if name, ok := plain(fn.recv.typ).(*ast.Ident); ok {
		f.folder.funcs[name.Name+"."+d.Name.Name] = fn
	}
	f.folder.named[d.Name.Name] = append(f.folder.named[d.Name.Name], fn)
	if _, ok := f.folder.funcs["."+d.Name.Name]; ok {
		fn = nil // there are several
	}
	f.folder.funcs["."+d.Name.Name] = fn
}

var versionRe = lazyregexp.New(`^v\d+$`)

func (f *file) addValues(d *ast.GenDecl) {
	var last *ast.ValueSpec // that constants without a value of their own repeat
	for n, s := range d.Specs {
		switch s := s.(type) {
		case *ast.ImportSpec:
			at, _ := strconv.Unquote(s.Path.Value)
			name := path.Base(at)
			if versionRe.MatchString(name) {
				name = path.Base(path.Dir(at))
			}
			if s.Name != nil {
				name = s.Name.Name
			}
			f.imports[name] = at
		case *ast.TypeSpec:
			kind := otherType
			switch s.Type.(type) {
			case *ast.MapType:
				kind = mapType
			case *ast.ArrayType:
				kind = listType
			case *ast.StructType:
				kind = structType
				for _, one := range s.Type.(*ast.StructType).Fields.List {
					for _, name := range one.Names {
						f.folder.fields[s.Name.Name+"."+name.Name] = declared{one.Type, f}
					}
					if one.Names == nil {
						f.folder.fields[s.Name.Name+"."+typeName(one.Type)] = declared{one.Type, f}
					}
				}
			}
			f.folder.kinds[s.Name.Name], f.folder.types[s.Name.Name] = kind, declared{s.Type, f}
			ast.Inspect(s.Type, func(n ast.Node) bool {
				if t, ok := n.(*ast.StructType); ok {
					for _, one := range t.Fields.List {
						if one.Names == nil {
							f.folder.embeds["."+typeName(one.Type)] = true
						}
					}
				}
				return true
			})
		case *ast.ValueSpec:
			if len(s.Values) > 0 || last == nil {
				last = s
			}
			t := s.Type
			if d.Tok == token.CONST {
				t = last.Type
			}
			for i, name := range s.Names {
				if t != nil {
					f.folder.vars[name.Name] = declared{t, f}
				}
				var x ast.Expr
				if i < len(s.Values) {
					x = s.Values[i]
				} else if i < len(last.Values) && d.Tok == token.CONST {
					x = last.Values[i]
				}
				if d.Tok == token.CONST {
					f.folder.fixed[name.Name] = true
					x = counted(x, n)
				}
				if x != nil {
					if d.Tok == token.VAR {
						f.vars = append(f.vars, x)
					}
					f.folder.values[name.Name] = declared{x, f}
				}
			}
		}
	}
}

// counted returns the value of a constant with its number in the place of iota.
func counted(x ast.Expr, n int) ast.Expr {
	switch x := x.(type) {
	case *ast.Ident:
		if x.Name == "iota" {
			return &ast.BasicLit{Kind: token.INT, Value: strconv.Itoa(n)}
		}
	case *ast.BinaryExpr:
		return &ast.BinaryExpr{X: counted(x.X, n), Op: x.Op, Y: counted(x.Y, n)}
	case *ast.CallExpr:
		if len(x.Args) == 1 {
			return &ast.CallExpr{Fun: x.Fun, Args: []ast.Expr{counted(x.Args[0], n)}}
		}
	}
	return x
}

// readAll reads the files of a package that have no components in them.
func (f *folder) readAll(p *Project) {
	if f.isRead {
		return
	}
	f.isRead = true
	all, _ := os.ReadDir(f.name)
	for _, d := range all {
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_templ.go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if name = filepath.Join(f.name, name); p.source(name) != "" {
			p.add(name, p.source(name))
		}
	}
}

const maxFile = 1 << 20 // larger ones are data

// source returns the text of a file of Go, or "" for one that can't be read or is too long.
func (p *Project) source(name string) string {
	src, ok := p.sources[name]
	if !ok {
		if all, err := p.read(name); err == nil && len(all) < maxFile {
			src = string(all)
		}
		p.sources[name] = src
	}
	return src
}

// imported returns the package that a name stands for in a file, or nil if it isn't one of
// the project.
func (p *Project) imported(f *file, name string) *folder {
	if at, ok := f.imports[name]; ok {
		return p.at(at)
	}
	for _, at := range f.imports { // a package can have another name than its folder
		if to := p.at(at); to != nil && p.names[to.name] == name {
			return to
		}
	}
	return nil
}

// at returns the package with an import path.
func (p *Project) at(imported string) *folder {
	if f, ok := p.byPath[imported]; ok {
		return f
	}
	var found *folder
	for _, m := range p.modules {
		rest, ok := strings.CutPrefix(imported, m.path)
		if !ok || rest != "" && rest[0] != '/' {
			continue
		}
		name := filepath.Join(m.folder, filepath.FromSlash(rest))
		if s, err := os.Stat(name); err == nil && s.IsDir() {
			found = p.folder(name)
			break
		}
	}
	p.byPath[imported] = found
	return found
}

// module is one of Go.
type module struct{ path, folder string }

var moduleRe = lazyregexp.New(`(?m)^module\s+"?([^\s"]+)`)

// findModule notes the module that a folder is in.
func (p *Project) findModule(name string) {
	for !p.searched[name] {
		p.searched[name] = true
		if src, err := p.read(filepath.Join(name, "go.mod")); err == nil {
			if m := moduleRe.FindStringSubmatch(string(src)); m != nil {
				p.modules = append(p.modules, module{m[1], name})
			}
			return
		}
		name = filepath.Dir(name)
	}
}
