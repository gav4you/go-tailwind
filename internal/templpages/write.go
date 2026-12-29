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
	open   []uint64        // the elements around, each one with those around it
	in     int             // the innermost one of them in Tags, or -1
	unsure int             // in how many branches of a tag that may not be the one
}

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
)

// view writes a component. children writes what is in the brackets behind the call, and is
// nil without them.
func (w *writer) view(c *call, children func()) {
	n := 0
	for _, v := range w.stack {
		if v == c.view {
			n++
		}
	}
	if n > 1 || len(w.stack) > maxViews {
		return
	}
	c.view.isDone = true
	h := fnv.New64a()
	fmt.Fprint(h, c.view.file.name, c.view.name)
	if len(w.open) > 0 {
		fmt.Fprint(h, w.open[len(w.open)-1])
	}
	sign(h, c.scope.vars, 0)
	if children == nil && w.seen[h.Sum64()] {
		w.buf.WriteString(c.view.name + "\n")
		return
	}
	w.seen[h.Sum64()] = true
	s := *c.scope
	s.vars = maps.Clone(s.vars)
	outer := w.stack
	w.stack = append(slices.Clip(outer), c.view)
	if children != nil {
		s.children = func() {
			inner := w.stack
			w.stack = outer
			children()
			w.stack = inner
		}
	}
	w.nodes(c.view.body, &s)
	w.stack = outer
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
		for _, one := range v {
			sign(h, one, depth+1)
		}
	case *object:
		sign(h, v.fields, depth+1)
	case *call:
		io.WriteString(h, v.view.file.name+v.view.name)
		sign(h, v.scope.vars, depth+1)
	default:
		fmt.Fprintf(h, "%T%v", v, v)
	}
	io.WriteString(h, ";")
}

func (w *writer) nodes(all []node, s *scope) {
	s = s.inner()
	for _, n := range all {
		if w.buf.Len() > w.most || w.left < 0 {
			return
		}
		w.node(n, s)
	}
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
		w.steps(w.statements(n.code.text), s.at(n.code.at-len(inFunction)))
	case aView:
		w.from(s.file, n.start, false)
		var children func()
		if n.name != "" {
			children = func() { w.nodes(n.nodes, s) }
		}
		switch c, ok := w.code(n.code, s).(*call); {
		case ok:
			if children == nil && c.children != nil {
				children = func() { w.value(c.children) }
			}
			w.view(c, children)
		case strings.HasPrefix(n.code.text, "templ.Fragment(") || strings.HasSuffix(n.code.text, ".Once()"):
			w.nodes(n.nodes, s)
		case children != nil: // it is in another module, or in a variable
			start := w.start("")
			w.buf.WriteString("<div " + other(n.code) + ">")
			w.inside(start, children)
			w.buf.WriteString("</div>\n")
		default:
			w.buf.WriteString(other(n.code) + "\n")
		}
	case theChildren:
		if s.children != nil {
			s.children()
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

func (e *evaluator) statements(text string) []ast.Stmt {
	all, ok := e.stmts[text]
	if !ok {
		if f, err := parser.ParseFile(token.NewFileSet(), "", inFunction+text+"\n}", parser.SkipObjectResolution); err == nil {
			all = f.Decls[0].(*ast.FuncDecl).Body.List
		}
		e.stmts[text] = all
	}
	return all
}

// branches calls write for each branch of an if or a switch that can be the one.
func (w *writer) branches(all []branch, isSwitch bool, c code, s *scope, write func(b branch, s *scope)) {
	s = s.inner()
	var on value = true
	if init, tag, ok := strings.Cut(c.text, ";"); ok { // switch size := sizeOf(p); size {
		w.steps(w.statements(init), s)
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
		in := s.inner().inner() // what changes for the code behind it is in the outer one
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
				w.steps(w.statements(init), in.at(b.code.at-len(inFunction)))
				b.code.text, b.code.at = cond, b.code.at+len(init)+1
			}
			is, ok = isTrue(w.code(b.code, in))
		}
		if ok && !is {
			continue
		}
		open = append(open, one{b, in})
		if isSure = ok; ok {
			break
		}
	}
	if isSure && len(open) == 1 {
		open[0].scope.choice = choice{}
		write(open[0].branch, open[0].scope)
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
		write(one.branch, one.scope)
		scopes = append(scopes, one.scope.up)
	}
	if len(open) > 0 {
		w.buf.WriteString("{{end}}\n")
	}
	s.join(scopes, isSure)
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
	if all := w.statements("for " + n.code.text + " {}"); len(all) == 1 {
		switch one := all[0].(type) {
		case *ast.RangeStmt:
			key, item = one.Key, one.Value
			on = w.eval(one.X, s.at(n.code.at-len(inFunction+"for ")))
		case *ast.ForStmt:
			if set, ok := one.Init.(*ast.AssignStmt); ok {
				key = set.Lhs[0]
			}
		}
	}
	each := func(k, v value, isMaybe bool) {
		out := s.inner()
		out.isMaybe = isMaybe
		in := out.inner()
		if name, ok := key.(*ast.Ident); ok {
			in.vars[name.Name] = k
		}
		if name, ok := item.(*ast.Ident); ok {
			in.vars[name.Name] = v
		}
		if w.nodes(n.nodes, in); isMaybe {
			s.join([]*scope{out}, false)
		}
	}
	all, isAll := itemsOf(on)
	for _, one := range all[:min(len(all), maxCopies)] {
		each(one.key, one.value, false)
	}
	if !isAll {
		w.buf.WriteString("{{range .}}")
		each(nil, nil, true)
		w.buf.WriteString("{{end}}\n")
	}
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
			w.nodes(n.nodes, s)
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
			w.spread(w.code(code{strings.TrimSuffix(a.code.text, "..."), a.code.at}, s), s.file, a.start)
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
	for _, key := range o.keys {
		name := key.String()
		switch v := o.fields[name].(type) {
		case bool:
			if v {
				w.buf.WriteString(" " + name)
			}
		default:
			if strings.EqualFold(name, "class") {
				w.classes(words([]value{v}), f, at, at)
				continue
			}
			if strings.Contains(name, "class") { // as in :class
				w.Tags[len(w.Tags)-1].IsMixed = true
			}
			w.buf.WriteString(" " + name + `="`)
			w.text(asText(v), f, at, inAttr)
			w.buf.WriteString(`"`)
		}
	}
	if !o.isWhole {
		w.others()
	}
}

// value writes a component that Go code has given to another one.
func (w *writer) value(v value) {
	switch v := v.(type) {
	case *call:
		var children func()
		if v.children != nil {
			children = func() { w.value(v.children) }
		}
		w.view(v, children)
	case nil:
		w.buf.WriteString("{{.}}\n")
	}
}
