// Command api writes down what version 1 of go4wind promises to keep, in
// tools/api/v1.txt: the exported names of its packages, the options of its commands
// and the names of its plugins. Its test fails when one of them is gone or has
// changed. New ones can come with any release. This adds them to the file, which is
// a step of a release:
//
//	go run ./tools/api
package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

const file = "tools/api/v1.txt"

const header = `# What version 1 of go4wind keeps in every release. "go run ./tools/api" adds what
# is new. Nothing here can be changed or taken out: that would be version 2.
`

// packages are those that version 1 keeps. Of one with a section "Compatibility" in
// its documentation it keeps what that names.
var packages = []string{"go4wind", "go4windcolor", "go4windhttp", "go4windhttp/go4winddev", "go4windjs", "go4windmerge", "tailwind", "tailwind4"}

// commands are the functions that read the options of a command, without a name for one
// that has none. go4windjs has those of go4wind too.
var commands = []struct{ name, dir, function string }{
	{"go4wind", "internal/cli", "runBuild"},
	{"go4wind canonicalize", "internal/cli", "canonicalize"},
	{"go4wind check", "internal/cli", "runCheck"},
	{"go4wind docs", "internal/cli", ""},
	{"go4wind init", "internal/cli", "runInit"},
	{"go4wind lsp", "internal/cli", "serveEditor"},
	{"go4wind mcp", "internal/cli", "serveAssistant"},
	{"go4wind sort", "internal/cli", "sortNames"},
	{"go4wind upgrade", "internal/cli", "runUpgrade"},
	{"go4windjs migrate", "go4windjs/cmd/go4windjs", "migrate"},
}

func main() {
	if err := update("."); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func update(root string) error {
	broken, now, err := compare(root)
	if err != nil {
		return err
	}
	if len(broken) > 0 {
		return errors.New("version 1 has to keep these as they were:\n" + strings.Join(broken, "\n"))
	}
	return os.WriteFile(filepath.Join(root, file), []byte(header+"\n"+strings.Join(now, "\n")+"\n"), 0o644)
}

// compare returns what there is now, and what of the file is not in it.
func compare(root string) (broken, now []string, err error) {
	if now, err = list(root); err != nil {
		return nil, nil, err
	}
	text, err := os.ReadFile(filepath.Join(root, file))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(text), "\r\n", "\n"), "\n") {
		if line != "" && line[0] != '#' && !slices.Contains(now, line) {
			broken = append(broken, line)
		}
	}
	return broken, now, nil
}

// list returns all that version 1 keeps, from now on, a line for each.
func list(root string) ([]string, error) {
	var lines []string
	for _, c := range commands {
		if c.function == "" {
			lines = append(lines, "command "+c.name)
			continue
		}
		options, err := optionsOf(filepath.Join(root, c.dir), c.function)
		if err != nil {
			return nil, err
		}
		for _, option := range options {
			lines = append(lines, "command "+c.name+", "+option)
		}
	}
	for _, name := range tailwind.PluginNames() {
		lines = append(lines, "plugin "+name+" for Tailwind 3")
	}
	for _, name := range tailwind4.PluginNames() {
		lines = append(lines, "plugin "+name+" for Tailwind 4")
	}

	all := map[string]*pkg{}
	var todo []string // names such as tailwind.Obj
	for _, dir := range packages {
		p, err := readPackage(filepath.Join(root, dir))
		if err != nil {
			return nil, err
		}
		all[filepath.Base(dir)] = p
		for _, name := range p.promised {
			todo = append(todo, filepath.Base(dir)+"."+name)
		}
	}
	done := map[string]bool{}
	for len(todo) > 0 {
		name := todo[0]
		todo = todo[1:]
		in, short, _ := strings.Cut(name, ".")
		if p := all[in]; p != nil && !done[name] {
			for _, d := range p.names[short] {
				lines = append(lines, "package "+in+", "+d.line)
				todo = append(todo, d.uses...)
			}
			done[name] = true
		}
	}
	slices.Sort(lines)
	return slices.Compact(lines), nil
}

// optionKinds are the methods of cli.Flags that define an option.
var optionKinds = map[string]string{"Bool": "bool", "Int": "int", "Optional": "optional", "String": "string"}

// optionsOf finds the options that a function reads, such as "-input string".
func optionsOf(dir, function string) (options []string, err error) {
	files, _, err := parse(dir)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		for _, d := range f.Decls {
			if d, ok := d.(*ast.FuncDecl); ok && d.Name.Name == function {
				ast.Inspect(d, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok || len(call.Args) == 0 {
						return true
					}
					method, ok := call.Fun.(*ast.SelectorExpr)
					names, isText := call.Args[0].(*ast.BasicLit)
					if ok && isText && types.ExprString(method.X) == "f" && optionKinds[method.Sel.Name] != "" {
						text, _ := strconv.Unquote(names.Value)
						for _, name := range strings.Split(text, ", ") {
							options = append(options, "-"+name+" "+optionKinds[method.Sel.Name])
						}
					}
					return true
				})
			}
		}
	}
	if options == nil {
		return nil, fmt.Errorf("%s has no function %s that reads options", dir, function)
	}
	return options, nil
}

// pkg is a package with its exported names.
type pkg struct {
	names    map[string][]declaration // that of a type has its fields and methods too
	promised []string                 // the names that version 1 keeps, but for those that they use
}

type declaration struct {
	line string
	uses []string // the names of types in it, such as tailwind.Obj
}

// parse reads the Go files of a folder, but for tests.
func parse(dir string) ([]*ast.File, *token.FileSet, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, nil, err
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
		if err != nil {
			return nil, nil, err
		}
		files = append(files, f)
	}
	return files, fset, nil
}

var exportedRe = regexp.MustCompile(`\b[A-Z]\w*`)

func readPackage(dir string) (*pkg, error) {
	files, fset, err := parse(dir)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			if f, ok := n.(*ast.FuncType); ok { // the names of parameters can change
				f.Params, f.Results = withoutNames(f.Params), withoutNames(f.Results)
			}
			return true
		})
	}
	d, err := doc.NewFromFiles(fset, files, dir)
	if err != nil {
		return nil, err
	}
	p := &pkg{names: map[string][]declaration{}}
	// "Compatibility" ends with the names that it leaves out, after "except".
	_, section, partly := strings.Cut(d.Doc, "\n# Compatibility\n")
	section, _, _ = strings.Cut(section, "\nThe rest ")
	section, except, _ := strings.Cut(section, "except ")
	left := exportedRe.FindAllString(except, -1)

	add := func(name, line string, used ...ast.Expr) {
		var uses []string
		for _, e := range used {
			ast.Inspect(e, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.SelectorExpr:
					uses = append(uses, types.ExprString(n))
					return false
				case *ast.Ident:
					if n.IsExported() && !slices.Contains(left, n.Name) {
						uses = append(uses, d.Name+"."+n.Name)
					}
				}
				return true
			})
		}
		p.names[name] = append(p.names[name], declaration{line, uses})
	}
	values := func(of string, list []*doc.Value) {
		for _, v := range list {
			for _, s := range v.Decl.Specs {
				s := s.(*ast.ValueSpec)
				for i, id := range s.Names {
					if !id.IsExported() {
						continue
					}
					line, name := v.Decl.Tok.String()+" "+id.Name, of
					if name == "" {
						name = id.Name
					}
					var value ast.Expr
					if i < len(s.Values) {
						value = s.Values[i]
					}
					if literal, ok := value.(*ast.CompositeLit); ok && s.Type == nil {
						s.Type = literal.Type
					}
					if s.Type != nil {
						line += " " + types.ExprString(s.Type)
					} else if v.Decl.Tok == token.VAR {
						err = fmt.Errorf("%s: the variable %s has to be declared with its type, which this program can't tell from the value", dir, id.Name)
					}
					if v.Decl.Tok == token.CONST && value != nil {
						line += " = " + types.ExprString(value)
					}
					add(name, line)
				}
			}
		}
	}
	function := func(f *doc.Func, of, start string) {
		signature := strings.TrimPrefix(types.ExprString(f.Decl.Type), "func")
		add(of, start+f.Name+signature, f.Decl.Type)
	}

	values("", d.Consts)
	values("", d.Vars)
	for _, f := range d.Funcs {
		function(f, f.Name, "func ")
	}
	for _, t := range d.Types {
		values(t.Name, t.Consts)
		values(t.Name, t.Vars)
		for _, f := range t.Funcs {
			function(f, f.Name, "func ")
		}
		for _, f := range t.Methods {
			if !slices.Contains(left, f.Name) {
				function(f, t.Name, "method ("+f.Recv+") ")
			}
		}
		for _, s := range t.Decl.Specs {
			if s := s.(*ast.TypeSpec); s.Name.Name == t.Name {
				line := "type " + t.Name + " "
				if s.Assign.IsValid() {
					line += "= "
				}
				fields, ok := s.Type.(*ast.StructType)
				if !ok {
					add(t.Name, line+types.ExprString(s.Type), s.Type)
					break
				}
				line += "struct"
				add(t.Name, line)
				for _, f := range fields.Fields.List {
					end := " " + types.ExprString(f.Type)
					if f.Tag != nil {
						tag, _ := strconv.Unquote(f.Tag.Value)
						end += " with " + strings.Join(strings.Fields(string(reflect.StructTag(tag))), " ")
					}
					if len(f.Names) == 0 {
						add(t.Name, line+", embedded"+end, f.Type)
					}
					for _, id := range f.Names {
						add(t.Name, line+", "+id.Name+end, f.Type)
					}
				}
			}
		}
	}
	if err != nil {
		return nil, err
	}
	for name := range p.names {
		if !partly || slices.Contains(exportedRe.FindAllString(section, -1), name) {
			p.promised = append(p.promised, name)
		}
	}
	return p, nil
}

// withoutNames lists the types of parameters or results.
func withoutNames(list *ast.FieldList) *ast.FieldList {
	if list == nil {
		return nil
	}
	short := &ast.FieldList{Opening: list.Opening, Closing: list.Closing}
	for _, f := range list.List {
		for range max(1, len(f.Names)) {
			short.List = append(short.List, &ast.Field{Type: f.Type})
		}
	}
	return short
}
