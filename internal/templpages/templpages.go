// Package templpages puts pages of a project together from its components in templ, as far
// as that goes without running any of its code. A component alone doesn't say what is
// around it, nor which classes it gets:
//
//	templ Button(class string) {
//		<button class={ "px-3", class }>
//			{ children... }
//		</button>
//	}
//
//	templ Page(name string) {
//		<main class="flex">
//			@Button("px-2") {
//				<span class="truncate">{ name }</span>
//			}
//		</main>
//	}
//
// The page of these two has the button in the flex row, with both classes. It is written
// like one of html/template: {{.}} stands for what isn't known, and {{template "Button" .}}
// for such a component.
package templpages

import (
	"cmp"
	"go/ast"
	"go/parser"
	"path/filepath"
	"slices"
	"strings"
)

// Project is the code of a project.
type Project struct {
	read     func(name string) ([]byte, error)
	sources  map[string]string // the texts of files of Go
	views    []*view
	folders  map[string]*folder
	names    map[string]string // of the packages, by their folders
	modules  []module
	searched map[string]bool // for a go.mod
	byPath   map[string]*folder
	parsed   map[code]ast.Expr
	stmts    map[code][]ast.Stmt
	choices  map[ast.Stmt]choice
	calls    map[ast.Node][]ast.Expr // see inOrder
	results  map[ast.Expr]string     // the names of what they give back
	quiet    map[ast.Expr]bool
	about    map[string]bool // the folders whose code has templ.Component in it
	methods  map[string][]*view
	embeds   map[string]bool             // see folder
	types    map[*ast.CallExpr]*function // see typeOfCall
	runs     map[*ast.CallExpr]callees
	flat     map[*ast.StructType]bool
	literals map[*ast.FuncLit]*function
	open     []*function // see setIn
	low      int
	looked   *function
	files    int
}

// New reads the components in the files of a project. read returns the text of a file.
func New(files []string, read func(name string) ([]byte, error)) *Project {
	p := &Project{
		read: read, sources: map[string]string{},
		folders: map[string]*folder{}, names: map[string]string{}, searched: map[string]bool{},
		byPath: map[string]*folder{}, parsed: map[code]ast.Expr{}, stmts: map[code][]ast.Stmt{}, choices: map[ast.Stmt]choice{},
		calls: map[ast.Node][]ast.Expr{}, results: map[ast.Expr]string{}, quiet: map[ast.Expr]bool{}, about: map[string]bool{},
		methods: map[string][]*view{}, embeds: map[string]bool{}, flat: map[*ast.StructType]bool{}, literals: map[*ast.FuncLit]*function{},
		types: map[*ast.CallExpr]*function{}, runs: map[*ast.CallExpr]callees{},
	}
	for _, name := range files {
		if !strings.HasSuffix(name, ".templ") {
			continue
		}
		if src, err := read(name); err == nil && len(src) < maxFile {
			p.findModule(filepath.Dir(name))
			p.add(name, string(src))
		}
	}
	return p
}

// Page is a page, or a part of one.
type Page struct {
	Text  string
	Tags  []Tag // in the order of the page
	files []*file
	parts []part
}

// Tag is an element of a page.
type Tag struct {
	Name       string // "" for a component that isn't known
	Start, End int    // of its start tag
	Inside     int    // where what is in it ends
	Around     int    // the element that it is in, or -1
	Class      [2]int // where the value of its class attribute is
	IsOther    bool   // it may have other classes in place of these
	IsOpen     bool   // it may have more attributes than these
	IsMixed    bool   // not all of its classes are written in it
}

// part is where a part of a page is from.
type part struct {
	at       int // in the page
	file     int
	from     int
	isPlain  bool // it is as it is in the file
	isMerged bool
	isChosen bool
}

func (p *Page) part(at int) (one part, ok bool) {
	i, ok := slices.BinarySearchFunc(p.parts, at, func(one part, at int) int { return cmp.Compare(one.at, at) })
	if !ok {
		i--
	}
	if i < 0 {
		return part{}, false
	}
	return p.parts[i], true
}

// Source returns where the byte at a place in the page is from. For what isn't in any file
// as it is here, that is where the element or the text with it starts.
func (p *Page) Source(at int) (file string, from int) {
	one, ok := p.part(at)
	if !ok {
		return "", 0
	}
	if one.isPlain {
		one.from += at - one.at
	}
	return p.files[one.file].name, one.from
}

// IsMerged reports whether a function like tailwind-merge has the class at a place. It takes
// away those that a later one contradicts, which are still here.
func (p *Page) IsMerged(at int) bool { one, _ := p.part(at); return one.isMerged }

// HasMerged reports whether there is one in the page.
func (p *Page) HasMerged() bool {
	return slices.ContainsFunc(p.parts, func(one part) bool { return one.isMerged })
}

// IsChosen reports whether the class at a place is there because of a condition that holds
// here, such as one for the size of a button.
func (p *Page) IsChosen(at int) bool { one, _ := p.part(at); return one.isChosen }

// Component returns the name of the component that has what is at a place in its own text,
// and where that starts. The name is "" for what is elsewhere, as in a constant.
func (p *Page) Component(at int) (name string, start int) {
	one, ok := p.part(at)
	if !ok {
		return "", 0
	}
	for _, v := range p.files[one.file].views {
		if v.start <= one.from && one.from < v.end {
			return v.name, v.start
		}
	}
	return "", 0
}

// Files returns the names of the files that something in the page is from.
func (p *Page) Files() (names []string) {
	for _, f := range p.files {
		names = append(names, f.name)
	}
	return names
}

const (
	maxText = 16 << 20 // of all pages
	maxPage = 1 << 20  // of one, which is that long because of its many conditions
)

// Pages calls visit with each page. What a page has in common with one before it can be
// missing in it.
func (p *Project) Pages(visit func(*Page)) {
	left := maxText
	seen := map[uint64]bool{}
	write := func(c *call) {
		w := &writer{Page: &Page{}, evaluator: evaluator{Project: p, left: maxSteps}, known: map[*file]int{}, seen: seen, times: map[uint64]int{}, most: min(left, maxPage), in: -1}
		w.view(c, w.childrenOf(c))
		if w.Text = w.buf.String(); w.Text != "" {
			left -= len(w.Text)
			visit(w.Page)
		}
	}
	for _, v := range p.views {
		p.findCalls(v)
	}
	for _, c := range p.inGo() {
		write(c)
	}
	alone := func(v *view) {
		if left > 0 && !v.isAlone {
			v.isAlone = true
			write(p.alone(v))
		}
	}
	for _, v := range p.views {
		if !v.isPart && !v.isDone {
			alone(v)
		}
	}
	for _, v := range p.views {
		if !v.isDone {
			alone(v)
		}
	}
	for _, v := range p.views { // what isn't in the pages so far, because of what the component gets there
		if v.lacks(v.body) {
			alone(v)
		}
	}
}

// lacks reports whether there is an element among these that is in no page.
func (v *view) lacks(all []node) bool {
	return slices.ContainsFunc(all, func(n node) bool {
		return n.kind == anElement && !v.file.written[n.start] || n.name != "svg" && v.lacks(n.nodes) ||
			slices.ContainsFunc(n.branches, func(b branch) bool { return v.lacks(b.nodes) })
	})
}

// alone returns the call of a component of which it isn't known what it gets.
func (p *Project) alone(v *view) *call {
	e := &evaluator{Project: p, left: maxSteps}
	return &call{view: v, scope: e.unbound(v.file, v.recv, v.params)}
}

// findCalls notes which components are a part of this one.
func (p *Project) findCalls(v *view) {
	e := &evaluator{Project: p, left: maxSteps}
	s := p.alone(v).scope
	in := func(c code) {
		x, _ := parser.ParseExpr(c.text)
		if x == nil {
			return
		}
		ast.Inspect(x, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				var all []*view
				if to := e.view(c.Fun, s); to != nil {
					all = append(all, to)
				} else if f, ok := c.Fun.(*ast.SelectorExpr); ok { // of the item of a loop, for example
					all = p.methods[f.Sel.Name]
				}
				for _, to := range all {
					to.isPart = to.isPart || to != v
				}
			}
			return true
		})
	}
	var visit func(all []node)
	visit = func(all []node) {
		for _, n := range all {
			if n.kind == aView {
				in(n.code)
			}
			visit(n.nodes)
			for _, b := range n.branches {
				visit(b.nodes)
			}
		}
	}
	visit(v.body)
}
