package templpages

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"hash/fnv"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file writes the pages.

type writer struct {
	*Page
	evaluator
	buf    strings.Builder
	most   int // how long the page may get
	known  map[*file]int
	stack  []*view
	seen   map[uint64]bool // the components in a place with what they got
	times  map[uint64]int  // how often one is in this page with that, in any place
	open   []uint64        // the elements around, each one with those around it
	in     int             // the innermost one of them in Tags, or -1
	unsure int             // in how many places of a tag or a component that may not be there, or several times
	ways   way             // that the code can have taken in this round of a loop, or in this component
	doubts int             // how often it wasn't sure whether it goes on
}

// way is where the code in a component can go on.
type way int

const (
	goesOnHere way = 1 << iota
	inNextRound
	behindLoop
	behindView
)

// from notes where the text is from that comes next.
func (w *writer) from(f *file, at int, isPlain bool) {
	i, ok := w.known[f]
	if !ok {
		i = len(w.files)
		w.known[f] = i
		w.files = append(w.files, f)
	}
	if n := len(w.parts); n > 0 && w.parts[n-1].at == w.buf.Len() {
		w.parts = w.parts[:n-1]
	}
	w.parts = append(w.parts, part{at: w.buf.Len(), file: i, from: at, isPlain: isPlain})
}

func (w *writer) copy(f *file, start, end int) {
	w.from(f, start, true)
	w.buf.WriteString(f.src[start:end])
	w.from(f, start, false)
}

var (
	inText = strings.NewReplacer("&", "&amp;", "<", "&lt;", "{{", "{ {").Replace
	inAttr = strings.NewReplacer(`"`, "&#34;", "{{", "{ {").Replace
)

// text writes a text that is worked out at a place, with {{.}} for what isn't known of it.
func (w *writer) text(t text, f *file, at int, escaped func(string) string) {
	for _, p := range t {
		switch {
		case p.isMore:
			w.buf.WriteString("{{.}}")
			continue
		case p.oneOf != nil:
			w.oneOf(p.oneOf, f, at, escaped)
			continue
		case p.s == "":
			continue
		}
		s := escaped(p.s)
		if p.file != nil {
			w.from(p.file, p.at, p.isPlain && s == p.s)
		} else {
			w.from(f, at, false)
		}
		last := &w.parts[len(w.parts)-1]
		last.isMerged, last.isChosen = p.isMerged, p.isChosen
		w.buf.WriteString(s)
	}
}

// oneOf writes a text that is one of several.
func (w *writer) oneOf(all []text, f *file, at int, escaped func(string) string) {
	n := len(all)
	all = slices.DeleteFunc(slices.Clone(all), func(t text) bool { is, ok := t.isEmpty(); return is && ok })
	for i, t := range all {
		w.buf.WriteString(ifAt(i, n))
		w.text(t, f, at, escaped)
	}
	if len(all) > 0 {
		w.buf.WriteString("{{end}}")
	}
}

// ifAt returns what a page has in front of a branch. n is how many there are, of which one
// is the one.
func ifAt(i, n int) string {
	switch i {
	case 0:
		return "{{if .}}"
	case n - 1:
		return "{{else}}"
	}
	return "{{else if .}}"
}

const (
	maxViews  = 40 // one in the other
	maxCopies = 20 // of what is in a loop
	maxPlaces = 20 // in a page for the same component with the same in it, as in each branch of a switch
)

// view writes a component, which may have children.
func (w *writer) view(c *call, in *children) {
	n := 0
	for _, v := range w.stack {
		if v == c.view {
			n++
		}
	}
	if n > 1 || len(w.stack) > maxViews {
		w.buf.WriteString(`{{template "` + c.view.name + `" .}}` + "\n")
		return
	}
	c.view.isDone = true
	h := fnv.New64a()
	fmt.Fprint(h, c.view.file.name, c.view.name)
	sign(h, c.scope.vars, 0)
	if in != nil {
		fmt.Fprint(h, in.at)
	}
	same := h.Sum64()
	if len(w.open) > 0 {
		fmt.Fprint(h, w.open[len(w.open)-1])
	}
	here := h.Sum64()
	if w.times[same]++; in == nil && w.seen[here] || w.times[same] > maxPlaces {
		w.buf.WriteString(c.view.name + "\n")
		return
	}
	w.seen[here] = true
	s := *c.scope
	s.vars = maps.Clone(s.vars)
	outer, unsure := w.stack, w.unsure
	w.stack, w.unsure = append(slices.Clip(outer), c.view), 0
	if in != nil {
		s.children = &children{at: in.at, forget: in.forget, write: func() {
			inner, here := w.stack, w.unsure
			w.stack, w.unsure = outer, unsure+here
			if here > 0 {
				w.mayWrite(in)
			} else {
				w.apart(in.write)
			}
			w.stack, w.unsure = inner, here
		}}
	}
	w.apart(func() { w.nodes(c.view.body, &s) })
	w.stack, w.unsure = outer, unsure
}

func hashOf(all ...any) uint64 {
	h := fnv.New64a()
	fmt.Fprint(h, all...)
	return h.Sum64()
}

// mayWrite writes children that may not be there, or be there several times.
func (w *writer) mayWrite(in *children) {
	in.forget()
	w.apart(in.write)
	in.forget()
}

// apart writes something that a return in it only ends itself.
func (w *writer) apart(write func()) {
	ways, doubts := w.ways, w.doubts
	w.ways = goesOnHere
	write()
	w.ways, w.doubts = ways, doubts
}

// sign writes what tells one value from another.
func sign(h io.Writer, v value, depth int) {
	if depth > 8 {
		return
	}
	switch v := v.(type) {
	case map[string]value:
		for _, name := range slices.Sorted(maps.Keys(v)) {
			io.WriteString(h, name+":")
			sign(h, v[name], depth+1)
		}
	case text:
		for _, p := range v {
			at := ""
			if p.file != nil {
				at = p.file.name
			}
			fmt.Fprint(h, p.s, at, p.at, p.isMore, p.isMerged, p.isChosen, len(p.oneOf))
			for _, one := range p.oneOf {
				sign(h, one, depth)
			}
		}
	case list:
		for _, one := range v.all {
			sign(h, one, depth+1)
		}
	case *object:
		fmt.Fprint(h, v.kind, v.isWhole, v.mayBeNil, v.lacks)
		sign(h, v.fields, depth+1)
	case *call:
		io.WriteString(h, v.view.file.name+v.view.name)
		sign(h, v.scope.vars, depth+1)
	default:
		fmt.Fprintf(h, "%T%v", v, v)
	}
	io.WriteString(h, ";")
}

// nodes writes what is in a block of code of its own.
func (w *writer) nodes(all []node, s *scope) { w.inBlock(all, s.inner()) }

// inBlock writes what is in the same block as what comes behind it. An element is no block:
// a variable that is made in it is there behind it too.
func (w *writer) inBlock(all []node, s *scope) {
	for i, n := range all {
		if w.buf.Len() > w.most || w.left < 0 {
			w.buf.WriteString("{{.}}\n") // the rest
			return
		}
		doubts := w.doubts
		w.node(n, s)
		if w.ways&goesOnHere == 0 {
			return
		}
		if w.doubts > doubts && i < len(all)-1 {
			w.buf.WriteString("{{if .}}")
			w.maybe(s, func(s *scope) { w.nodes(all[i+1:], s) })
			w.buf.WriteString("{{end}}\n")
			return
		}
	}
}

// maybe writes what may not be there.
func (w *writer) maybe(s *scope, write func(*scope)) {
	out := s.inner()
	out.isMaybe = true
	w.unsure++
	write(out.inner())
	w.unsure--
	w.join(s, []*scope{out}, false)
}

func (w *writer) node(n node, s *scope) {
	switch n.kind {
	case aText:
		w.copy(s.file, n.start, n.end)
		w.buf.WriteByte('\n')
	case anElement:
		w.element(n, s)
	case aValue:
		w.from(s.file, n.start, false)
		w.text(asText(w.code(n.code, s)), s.file, n.start, inText)
		w.buf.WriteByte('\n')
	case someCode:
		w.goAlong(n.code, s)
	case aView:
		w.from(s.file, n.start, false)
		v := w.code(n.code, s)
		var in *children
		if n.name != "" {
			in = &children{at: hashOf(s.file.name, n.start), write: func() { w.nodes(n.nodes, s) }, forget: func() { w.forget(s, n.nodes...) }}
			if s.children != nil { // which can be in these
				in.at = hashOf(in.at, s.children.at)
			}
		}
		_, isList := v.(list)
		switch c, ok := v.(*call); {
		case ok && in != nil:
			w.view(c, in)
		case in == nil && (isView(v) || isList && hasView(v)):
			w.value(v)
		case strings.HasPrefix(n.code.text, "templ.Fragment("):
			w.apart(in.write)
		case strings.HasSuffix(n.code.text, ".Once()"):
			w.mayWrite(in)
		case in != nil: // it is in another module, or in a variable
			start := w.start("")
			w.buf.WriteString("<div " + other(n.code) + ">")
			w.inside(start, func() { w.mayWrite(in) })
			w.buf.WriteString("</div>\n")
		default:
			w.buf.WriteString(other(n.code) + "\n")
		}
	case theChildren:
		if s.children != nil {
			s.children.write()
		} else {
			w.buf.WriteString("{{.}}\n")
		}
	case anIf:
		w.branches(n.branches, n.name != "", n.code, s, func(b branch, s *scope) { w.nodes(b.nodes, s) })
	case aFor:
		w.loop(n, s)
	}
}

var nameRe = lazyregexp.New(`^(?:\w+\.)*(\w+)(?:[({[]|$)`)

// other returns what stands for a component that isn't known.
func other(c code) string {
	if m := nameRe.FindStringSubmatch(c.text); m != nil {
		return `{{template "` + m[1] + `" .}}`
	}
	return "{{.}}"
}

// inFunction is what makes a file of Go from statements.
const inFunction = "package p\nfunc _() {\n"

func (e *evaluator) statements(c code) []ast.Stmt {
	all, ok := e.stmts[c]
	if !ok {
		if f, err := parser.ParseFile(token.NewFileSet(), "", inFunction+c.text+"\n}", parser.SkipObjectResolution); err == nil {
			all = f.Decls[0].(*ast.FuncDecl).Body.List
		}
		e.stmts[c] = all
	}
	return all
}

// goAlong runs the code in {{ }}.
func (w *writer) goAlong(c code, s *scope) {
	all := w.statements(c)
	s = s.at(c.at - len(inFunction))
	jumps := w.jumps
	_, how := w.steps(all, s)
	ways := goesOnHere
	switch {
	case how == skips:
		ways = inNextRound
	case how == leaves:
		ways = behindLoop
	case how == returns:
		ways = behindView
	case how == ends:
		ways = waysOf(all) &^ goesOnHere
	case how == isUnknown || w.jumps > jumps:
		if ways = waysOf(all); how == isUnknown {
			w.forgetCode(all, s)
		}
		w.doubts += btoi(ways != goesOnHere)
	}
	w.jumps = jumps
	w.ways = w.ways&^goesOnHere | ways
}

// waysOf returns where the code can go on after some of it.
func waysOf(code []ast.Stmt) way {
	ways := goesOnHere
	var visit func(n ast.Node, inLoop, inSwitch bool)
	visit = func(n ast.Node, inLoop, inSwitch bool) {
		ast.Inspect(n, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ForStmt:
				visit(n.Body, true, true)
				return false
			case *ast.RangeStmt:
				visit(n.Body, true, true)
				return false
			case *ast.SwitchStmt:
				visit(n.Body, inLoop, true)
				return false
			case *ast.TypeSwitchStmt:
				visit(n.Body, inLoop, true)
				return false
			case *ast.SelectStmt:
				visit(n.Body, inLoop, true)
				return false
			case *ast.ReturnStmt:
				ways |= behindView
			case *ast.BranchStmt:
				if n.Tok == token.CONTINUE && !inLoop {
					ways |= inNextRound
				} else if n.Tok == token.BREAK && !inSwitch {
					ways |= behindLoop
				}
			}
			return true
		})
	}
	for _, one := range code {
		visit(one, false, false)
	}
	return ways
}

// forgetCode forgets what some code changes or makes that can't be gone through.
func (w *writer) forgetCode(all []ast.Stmt, s *scope) {
	unknown := func(x ast.Expr) {
		if name, ok := x.(*ast.Ident); ok {
			s.let(name.Name, nil)
			s.noteValue(name, nil, 0)
		}
	}
	for _, one := range all {
		w.forgetChanged(one, false, s)
		switch one := one.(type) {
		case *ast.AssignStmt:
			for _, x := range one.Lhs {
				if one.Tok == token.DEFINE {
					unknown(x)
				}
			}
		case *ast.DeclStmt:
			for _, spec := range one.Decl.(*ast.GenDecl).Specs {
				if v, ok := spec.(*ast.ValueSpec); ok {
					for _, name := range v.Names {
						unknown(name)
					}
				}
			}
		}
	}
}

// branches calls write for each branch of an if or a switch that can be the one.
func (w *writer) branches(all []branch, isSwitch bool, c code, s *scope, write func(b branch, s *scope)) {
	s = s.inner()
	var on value = true
	if init, tag, ok := strings.Cut(c.text, ";"); ok { // switch size := sizeOf(p); size {
		w.steps(w.statements(code{init, c.at, c.file}), s)
		c.text, c.at = tag, c.at+len(init)+1
	}
	if isSwitch && strings.TrimSpace(c.text) != "" {
		on = w.code(c, s)
	}
	all = slices.Clone(all)
	slices.SortStableFunc(all, func(a, b branch) int { // a default can be the first one
		return cmp.Compare(btoi(a.isElse), btoi(b.isElse))
	})
	type one struct {
		branch
		scope *scope
	}
	var open []one
	isSure := false
	for _, b := range all {
		in := s.inner().inner()       // what changes for the code behind it is in the outer one
		in.up.isMaybe = len(open) > 0 // its condition runs only if the ones before it don't hold
		is, ok := true, true
		switch {
		case b.isElse:
		case isSwitch:
			is = false
			for _, v := range w.args(b.code, in) {
				same, isKnown := isSame(on, v)
				is, ok = is || same, ok && isKnown
			}
			ok = ok || is
		default:
			if init, cond, has := strings.Cut(b.code.text, ";"); has { // if class := classOf(p); class != "" {
				w.steps(w.statements(code{init, b.code.at, b.code.file}), in.at(b.code.at-len(inFunction)))
				b.code.text, b.code.at = cond, b.code.at+len(init)+1
			}
			is, ok = isTrue(w.code(b.code, in))
		}
		if in.up.isMaybe {
			w.join(s, []*scope{in.up}, false)
		}
		if ok && !is {
			continue
		}
		open = append(open, one{b, in})
		if isSure = ok; ok {
			break
		}
	}
	before, ways := w.ways, way(0)
	in := func(one one) {
		w.ways = goesOnHere
		if write(one.branch, one.scope); isSwitch && w.ways&behindLoop != 0 { // a break ends the switch
			w.ways = w.ways&^behindLoop | goesOnHere
		}
		ways |= w.ways
	}
	if isSure && len(open) == 1 {
		open[0].scope.choice = choice{}
		in(open[0])
		w.ways = before&^goesOnHere | ways
		return
	}
	w.unsure++
	defer func() { w.unsure-- }()
	n := len(open)
	if !isSure {
		n++ // it can also be that none is the one
	}
	var scopes []*scope
	for i, one := range open {
		one.scope.up.isMaybe = true
		w.buf.WriteString(ifAt(i, n))
		if in(one); w.ways&goesOnHere != 0 {
			scopes = append(scopes, one.scope.up)
		}
	}
	if len(open) > 0 {
		w.buf.WriteString("{{end}}\n")
	}
	if !isSure {
		ways |= goesOnHere
	}
	if w.ways = before&^goesOnHere | ways; ways&^goesOnHere != 0 {
		w.doubts++
	}
	w.join(s, scopes, isSure)
}

func btoi(is bool) int {
	if is {
		return 1
	}
	return 0
}

func (w *writer) loop(n node, s *scope) {
	var key, item ast.Expr
	var on value
	var from []ast.Expr
	isNew := true // the variables are the loop's own ones
	all := w.statements(code{"for " + n.code.text + " {}", n.code.at, n.code.file})
	if len(all) == 1 {
		switch one := all[0].(type) {
		case *ast.RangeStmt:
			key, item, isNew = one.Key, one.Value, one.Tok != token.ASSIGN
			on = w.look(one.X, s.at(n.code.at-len(inFunction+"for ")))
			from = []ast.Expr{&ast.UnaryExpr{Op: token.RANGE, X: one.X}}
		case *ast.ForStmt:
			if set, ok := one.Init.(*ast.AssignStmt); ok {
				key, isNew = set.Lhs[0], set.Tok == token.DEFINE
			}
		}
	}
	before, doubts, touched := w.ways, w.doubts, len(w.touched)
	set := func(x ast.Expr, v value, s *scope) {
		if name, ok := x.(*ast.Ident); ok && isNew {
			s.let(name.Name, own(v))
			s.noteValue(x, from, btoi(x == item))
		} else if x != nil && !ok {
			w.spoil(x, s)
		} else if ok {
			w.put(name.Name, nil, s)
		}
	}
	round := func(one round, s *scope) {
		if marks := w.touched[touched:]; len(marks) > 0 { // by the rounds before it
			one.value, _ = (&replacer{marks: marks, lists: map[place]value{}}).in(one.value, 0)
			if slices.ContainsFunc(marksOf(on), func(m *value) bool { return slices.Contains(marks, m) }) {
				one.value = nil
			}
		}
		set(key, one.key, s)
		set(item, one.value, s)
		w.ways = goesOnHere
		w.nodes(n.nodes, s)
	}
	var ways way // of all the rounds
	isSure, isBack := true, false
	for i, one := range roundsOf(on) {
		if isSure && (one.open != "" || i == maxCopies || ways&(behindLoop|behindView) != 0) {
			defer w.forget(s, n)()
			isSure = false
		}
		if i == maxCopies {
			w.buf.WriteString("{{.}}\n") // the rest
			break
		}
		if isSure {
			round(one, s.inner())
			if ways |= w.ways; w.ways&(goesOnHere|inNextRound) == 0 {
				isBack = w.ways == behindView
				break
			}
			continue
		}
		w.buf.WriteString(cmp.Or(one.open, "{{if .}}"))
		w.maybe(s, func(s *scope) { round(one, s) })
		w.buf.WriteString("{{end}}\n")
		ways |= w.ways
	}
	switch w.doubts = doubts; {
	case isBack:
		w.ways = before&^goesOnHere | behindView
	case ways&behindView != 0:
		w.ways = before | behindView
		w.doubts++
	default:
		w.ways = before
	}
}

// round is what a loop has in one round, with what the page has in front of it: "{{if .}}"
// if there may not be this round, and "{{range .}}" if there may be several like that.
type round struct {
	item
	open string
}

// roundsOf returns the rounds of a loop over something.
func roundsOf(on value) (all []round) {
	open := "" // what comes behind andMore may not be there
	switch on := on.(type) {
	case zero:
	case list:
		for i, v := range on.all {
			t, ok := v.(text)
			switch {
			case v == andMore{}:
				open = "{{if .}}"
				all = append(all, round{open: "{{range .}}"})
			case ok && t.mayLack():
				open = "{{if .}}"
				t = text{{oneOf: slices.DeleteFunc(slices.Clone(t[0].oneOf), func(one text) bool { return len(one) == 0 })}}
				all = append(all, round{item{nil, t}, open})
			case open != "":
				all = append(all, round{item{nil, v}, open})
			default:
				all = append(all, round{item{i, v}, open})
			}
		}
	case *object:
		for _, key := range on.keys {
			if name := key.String(); on.lacks[name] {
				all = append(all, round{item{key, on.fields[name]}, "{{if .}}"})
			} else {
				all = append(all, round{item{key, on.fields[name]}, ""})
			}
		}
		if !on.isWhole {
			all = append(all, round{open: "{{range .}}"})
		}
	default:
		all = append(all, round{open: "{{range .}}"})
	}
	return all
}

// forget forgets all that the code in some nodes changes. If that runs in a loop, what it
// returns has to be called behind that.
func (w *writer) forget(s *scope, all ...node) (after func()) {
	if s.children != nil && haveChildren(all) {
		s.children.forget()
	}
	return w.forgetChanged(&ast.BlockStmt{List: w.statements(code{text: asGo(all)})}, false, s)
}

// haveChildren reports whether there is { children... } in some nodes.
func haveChildren(all []node) bool {
	return slices.ContainsFunc(all, func(n node) bool {
		return n.kind == theChildren || haveChildren(n.nodes) || slices.ContainsFunc(n.branches, func(b branch) bool { return haveChildren(b.nodes) })
	})
}

// place returns what stands for the elements around the tag that starts at a place.
func (w *writer) place(start int) uint64 {
	h := fnv.New64a()
	if len(w.open) > 0 {
		fmt.Fprint(h, w.open[len(w.open)-1])
	}
	if n := len(w.parts); n > 0 {
		fmt.Fprint(h, w.files[w.parts[n-1].file].name, w.parts[n-1].from)
	}
	io.WriteString(h, w.buf.String()[start:])
	return h.Sum64()
}

// start notes an element that starts here. Until something else is found out, it can have
// any attributes.
func (w *writer) start(name string) (tag int) {
	w.Tags = append(w.Tags, Tag{Name: name, Start: w.buf.Len(), Around: w.in, IsOther: true, IsOpen: true})
	return len(w.Tags) - 1
}

// inside writes what is in an element whose start tag ends here.
func (w *writer) inside(tag int, write func()) {
	t, in := &w.Tags[tag], w.in
	t.End = w.buf.Len()
	w.open = append(w.open, w.place(t.Start))
	w.in = tag
	write()
	w.in = in
	w.open = w.open[:len(w.open)-1]
	w.Tags[tag].Inside = w.buf.Len()
}

func (w *writer) element(n node, s *scope) {
	if s.file.written == nil {
		s.file.written = map[int]bool{}
	}
	s.file.written[n.start] = true
	tag := w.start(n.name)
	w.Tags[tag].IsOther, w.Tags[tag].IsOpen = false, false
	w.copy(s.file, n.start, n.end)
	of := s.inner()
	of.isWhole = true
	unsure := w.unsure
	w.unsure = 0 // for its attributes this doesn't matter
	w.attrs(n.attrs, of)
	w.unsure = unsure
	w.from(s.file, n.start, false)
	w.buf.WriteString(">")
	w.inside(tag, func() {
		if n.name != "svg" { // whose parts have nothing to do with the others
			w.inBlock(n.nodes, s)
		}
	})
	if !voids[strings.ToLower(n.name)] {
		w.from(s.file, n.start, false)
		w.buf.WriteString("</" + n.name + ">")
	}
	w.buf.WriteByte('\n')
}

func (w *writer) attrs(all []attr, s *scope) {
	for _, a := range all {
		w.from(s.file, a.start, false)
		switch {
		case a.branches != nil:
			w.branches(a.branches, false, code{}, s, func(b branch, s *scope) { w.attrs(b.attrs, s) })
		case a.name == "?":
			w.others()
		case a.name == "":
			w.spread(w.code(code{strings.TrimSuffix(a.code.text, "..."), a.code.at, a.code.file}, s), s.file, a.start)
		case a.code.text == "": // class="p-4"
			w.buf.WriteByte(' ')
			at := w.buf.Len()
			w.copy(s.file, a.start, a.end)
			if strings.EqualFold(a.name, "class") {
				_, value, _ := strings.Cut(s.file.src[a.start:a.end], "=")
				start, end := len(value)-len(strings.TrimLeft(value, " \t\r\n")), len(value)
				if end > start+1 && (value[start] == '"' || value[start] == '\'') {
					start, end = start+1, end-1
				}
				at += a.end - a.start - len(value) // where the value starts
				w.classed(at+start, at+end)
			}
		case a.isIf:
			if is, ok := isTrue(w.code(a.code, s)); !ok {
				w.buf.WriteString(" {{if .}}" + a.name + "{{end}}")
			} else if is {
				w.buf.WriteString(" " + a.name)
			}
		case strings.EqualFold(a.name, "class"):
			w.classes(words(w.args(a.code, s)), s.file, a.start, a.end)
		default:
			w.buf.WriteString(" " + a.name + `="`)
			w.text(asText(w.code(a.code, s)), s.file, a.start, inAttr)
			w.buf.WriteString(`"`)
		}
	}
}

// others writes what stands for attributes that aren't known.
func (w *writer) others() {
	w.buf.WriteString(" {{.}}")
	t := &w.Tags[len(w.Tags)-1]
	t.IsOpen = true
	t.IsOther = t.IsOther || t.Class == [2]int{}
}

// classed notes a class attribute with this value. Of several ones a browser takes the
// first.
func (w *writer) classed(start, end int) {
	switch t := &w.Tags[len(w.Tags)-1]; {
	case t.Class != [2]int{}:
	case w.unsure > 0:
		t.IsOther = true
	default:
		t.Class = [2]int{start, end}
	}
}

// classes writes the class attribute that is at a place in a file.
func (w *writer) classes(all []text, f *file, start, end int) {
	w.buf.WriteString(` class="`)
	at := w.buf.Len()
	tag := &w.Tags[len(w.Tags)-1]
	isFirst := tag.Class == [2]int{}
	for i, t := range all {
		if i > 0 {
			w.buf.WriteByte(' ')
		}
		tag.IsMixed = tag.IsMixed || isFirst && t.has(func(p piece) bool {
			return p.file != nil && (p.file != f || p.at < start || p.at >= end)
		})
		w.text(t, f, start, inAttr)
	}
	w.classed(at, w.buf.Len())
	w.buf.WriteString(`"`)
}

// spread writes { attrs... }.
func (w *writer) spread(v value, f *file, at int) {
	o, ok := v.(*object)
	if !ok {
		if v != (zero{}) {
			w.others()
		}
		return
	}
	for _, name := range slices.Sorted(maps.Keys(o.fields)) { // as templ does it
		v := o.fields[name]
		if v == false {
			continue
		}
		isClass := strings.EqualFold(name, "class")
		mayLack := v == nil && !isClass || v == (zero{}) || o.lacks[name] // it can be false too, which writes nothing
		if mayLack {
			w.unsure++
			w.buf.WriteString("{{if .}}")
		}
		switch {
		case v == true:
			w.buf.WriteString(" " + name)
		case isClass:
			w.classes(words([]value{v}), f, at, at)
		default:
			if strings.Contains(name, "class") { // as in :class
				w.Tags[len(w.Tags)-1].IsMixed = true
			}
			w.buf.WriteString(" " + name + `="`)
			w.text(asText(v), f, at, inAttr)
			w.buf.WriteString(`"`)
		}
		if mayLack {
			w.unsure--
			w.buf.WriteString("{{end}}")
		}
	}
	if !o.isWhole {
		w.others()
	}
}

// value writes a component that Go code has given to another one.
func (w *writer) value(v value) {
	switch v := v.(type) {
	case either:
		w.unsure++
		for i, one := range v {
			w.buf.WriteString(ifAt(i, len(v)))
			w.value(one)
		}
		w.buf.WriteString("{{end}}\n")
		w.unsure--
	case list: // of templ.Join
		for _, one := range roundsOf(v) {
			if one.open == "" {
				w.value(one.value)
				continue
			}
			w.unsure++
			w.buf.WriteString(one.open)
			w.value(one.value)
			w.buf.WriteString("{{end}}\n")
			w.unsure--
		}
	case *call:
		w.view(v, w.childrenOf(v))
	case nil:
		w.buf.WriteString("{{.}}\n")
	}
}

// childrenOf returns the children that Go code gives a component, or nil.
func (w *writer) childrenOf(c *call) *children {
	if c.children == nil {
		return nil
	}
	return &children{at: hashOf(key(c.children, 0)), write: func() { w.value(c.children) }, forget: func() {}}
}
