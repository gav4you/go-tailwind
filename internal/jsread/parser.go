package jsread

import (
	"fmt"
	"slices"
	"strings"
)

type parser struct {
	lexer
	noReturnType int             // > 0: arrow functions have no return type
	ambient      bool            // in a `declare`, which gives no values
	layout       *Layout         // nil: nobody asked for it
	placed       []Node          // the expressions in it, in the order in which they came
	vars         *[]string       // Vars of the function or file
	inner        int             // how many statements of the function or file are around this place
	labels       []label         // those around this place in the function or file
	before       int             // how many of them are directly before this statement
	numbered     int             // how many labels got a number
	hoists       bool            // there was a function in one of them
	super        Node            // the first super() in this part of a class
	generator    bool            // in a generator function, where yield is an operator
	async        bool            // in an async function, where await is one
	types        bool            // there is syntax of TypeScript
	modules      bool            // there is syntax of ES modules
	accessible   bool            // a parameter with a word like private came, which makes it a property
	fields       []string        // the names of such parameters
	superEnd     int             // where that ends
	numbers      int32           // the last one that a name got
	calls        int32           // and that a Call got
	closures     int             // how many functions and classes there were
	ownArguments bool            // the word arguments was in this function, or in an arrow function in it
	used         map[string]bool // the variables that the code uses, from the first import on
	usedEarlier  map[string]bool // and before it, if there may be one

	records bool   // somebody asked for source
	source  Record // without what try gave up

	depth  int              // of what is around the current token
	height int              // of the tree that was read last, in this place of its parent
	failed map[attempt]bool // what try gave up
	isOver bool             // the file is too deep, so try gives up as well
}

// attempt is something that try may find at a place.
type attempt struct {
	what         string
	start        int
	noReturnType bool
}

// How deep a file can go. The parser needs stack for all that is in something else,
// as those who walk the tree do for each node, and Go ends the process when a stack
// gets larger than 1 GB. Node's own limit is about 3,000 brackets or blocks in each
// other. Here it is 5,000, since each of them counts as four.
const (
	maxDepth = 20_000
	maxChain = 100_000 // as in a + b + c, which is as deep as it is long
)

// nesting is how deep the parser was at the beginning of something.
type nesting struct{ depth, height int }

// enter goes n levels deeper. All that can be inside of itself begins with
// `defer p.leave(p.enter(1))`.
func (p *parser) enter(n int) nesting {
	around := nesting{p.depth, p.height}
	if p.depth += n; p.depth > maxDepth {
		p.tooDeep()
	}
	p.height = 0
	return around
}

func (p *parser) leave(around nesting) {
	p.depth = around.depth
	p.height = max(around.height, p.height+1)
}

// link counts a node around the one before, in loops such as those for a + b + c
// and a.b.c.
func (p *parser) link() {
	if p.height++; p.height > maxChain {
		p.tooDeep()
	}
}

const tooDeep = "this is nested too deeply"

func (p *parser) tooDeep() {
	p.isOver = true
	panic(&failure{offset: p.tok.start, msg: tooDeep})
}

// TooDeep returns the error that Parse has for a file whose brackets, blocks or
// chains are too deep, and nil for all others, even if Parse can't read them. It is
// for those who give the file to a parser without a limit.
func TooDeep(name, src string) error {
	if len(src) < maxDepth/4 {
		return nil // there are not as many brackets in it
	}
	_, err := Parse(name, src)
	if e, ok := err.(*Error); ok && e.Msg == tooDeep {
		return e
	}
	return nil
}

// Parse parses a file. name is used in errors, and its extension does not
// matter: types are read over in JavaScript files too.
func Parse(name, src string) (*File, error) {
	f, _, err := parse(name, src, nil, false)
	return f, err
}

// ParseLayout is Parse, and also says where everything is.
func ParseLayout(name, src string) (*File, *Layout, error) {
	l := &Layout{Exprs: map[Node]Range{}, Names: map[int]string{}}
	f, _, err := parse(name, src, l, false)
	return f, l, err
}

func parse(name, src string, layout *Layout, records bool) (f *File, source *Record, err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(*failure)
			if !ok {
				panic(r)
			}
			line, col := position(src, e.offset)
			f, source, err = nil, nil, &Error{name, line, col, e.msg}
		}
	}()
	p := &parser{lexer: lexer{src: src}, layout: layout, failed: map[attempt]bool{}, used: map[string]bool{}, records: records}
	if records && strings.Contains(src, "import") {
		p.usedEarlier = map[string]bool{}
	}
	if layout != nil {
		p.names = layout.Names
	}
	p.next()
	f = &File{Name: name, src: src}
	p.vars = &f.Vars
	for p.tok.kind != tokEOF {
		start := p.tok.start
		stmts := p.statement()
		f.Body = append(f.Body, stmts...)
		if layout != nil {
			layout.Stmts = append(layout.Stmts, StmtRange{start, p.last, stmts})
		}
	}
	p.declaredOnce(nil, f.Body)
	p.markUsed(f.Body)
	if p.hoists {
		f.Hoisted = hoisted(f.Body, "exports", "require", "module", "__filename", "__dirname")
	}
	f.Scope, f.Numbers = scopeOf(true, nil, f.Vars, f.Body).and(f.Hoisted), int(p.numbers)+1
	f.Calls = int(p.calls) + 1
	f.Types, f.Modules, f.Strict = p.types, p.modules, p.strict(f.Body)
	return f, &p.source, nil
}

// markUsed sets Used of the import statements in a file.
func (p *parser) markUsed(body []Stmt) {
	if !p.modules {
		return
	}
	for _, s := range body {
		if d, ok := s.(*ExportNames); ok && d.From == "" {
			for _, n := range d.Names {
				p.used[n.Name] = true
			}
		}
	}
	for _, s := range body {
		if d, ok := s.(*Import); ok {
			isIn := func(used map[string]bool) bool {
				return used[d.Default] || used[d.Namespace] || slices.ContainsFunc(d.Names, func(n ImportName) bool { return used[n.Local] })
			}
			d.Used, d.UsedEarlier = isIn(p.used), isIn(p.usedEarlier)
		}
	}
}

// strict reports whether the body of a file or function begins with the directive
// "use strict".
func (p *parser) strict(body []Stmt) bool {
	for _, s := range body {
		x, ok := s.(*ExprStmt)
		if !ok {
			return false
		}
		l, ok := x.X.(*Literal)
		if !ok || l.At != x.At { // in brackets
			return false
		}
		if _, ok := l.Value.(string); !ok {
			return false
		}
		if text := p.src[l.At+1:]; strings.HasPrefix(text, `use strict"`) || strings.HasPrefix(text, "use strict'") {
			return true
		}
	}
	return false
}

func describe(t token) string {
	switch t.kind {
	case tokEOF:
		return "the end of the file"
	case tokString:
		return "a string"
	case tokNumber:
		return "a number"
	}
	return `"` + t.text + `"`
}

func (p *parser) unexpected() {
	p.fail(p.tok.start, "unexpected "+describe(p.tok))
}

// eat moves over the punctuator or keyword if it comes next.
func (p *parser) eat(text string) bool {
	if !p.tok.is(text) {
		return false
	}
	p.next()
	return true
}

func (p *parser) expect(text string) {
	if !p.eat(text) {
		p.fail(p.tok.start, `expected "`+text+`", found `+describe(p.tok))
	}
}

func (p *parser) at() At { return At(p.tok.start) }

// closes moves over the bracket that closes open, if it comes next.
func (p *parser) closes(open token, closer string) bool {
	if p.tok.kind == tokEOF {
		p.fail(open.start, `this "`+open.text+`" is not closed`)
	}
	return p.eat(closer)
}

// comma moves over the comma after an item of a list in brackets, which the
// last one can go without.
func (p *parser) comma(closer string) {
	if !p.tok.is(closer) && p.tok.kind != tokEOF {
		p.expect(",")
	}
}

// try runs fn, which reads what, and goes back to where it was when fn finds a
// syntax error. It doesn't run fn at the same place again: the time would double
// with each level of brackets that is read in two ways.
func (p *parser) try(what string, fn func()) (ok bool) {
	at := attempt{what, p.tok.start, p.noReturnType > 0}
	if p.failed[at] {
		return false
	}
	saved := *p
	defer func() {
		if p.isOver {
			return // To stop a panic and start it anew at each level takes minutes with Go 1.24
		}
		if r := recover(); r != nil {
			if _, isFailure := r.(*failure); !isFailure {
				panic(r)
			}
			for _, x := range p.placed[len(saved.placed):] {
				delete(p.layout.Exprs, x)
			}
			*p, ok = saved, false
			p.failed[at] = true
		}
	}()
	fn()
	return true
}

// peek returns the token after the current one.
func (p *parser) peek() token {
	saved := p.lexer
	defer func() { p.lexer = saved }()
	p.next()
	return p.tok
}

// skipBalanced moves over a bracket and everything up to its partner.
func (p *parser) skipBalanced() {
	open := p.tok
	p.next()
	p.skipTo(open)
	p.next()
}

var closers = map[string]string{"(": ")", "[": "]", "{": "}"}

// skipTo moves to the partner of a bracket, which was before the current token.
func (p *parser) skipTo(open token) {
	want := []string{closers[open.text]}
	defer p.leave(p.enter(4))
	operand := false // a "/" after an operand divides
	for {
		if p.tok.kind == tokEOF {
			p.fail(open.start, `this "`+open.text+`" is not closed`)
		}
		if p.tok.is("`") { // with values or types
			inside := token{kind: tokPunct, text: "{", start: p.tok.start}
			p.templateParts(false, func() { p.skipTo(inside) })
			operand = true
			continue
		}
		if !operand && (p.tok.is("/") || p.tok.is("/=")) {
			p.readRegexp()
			operand = true
			continue
		}
		operand = p.tok.kind == tokNumber || p.tok.kind == tokString || p.tok.is(")") || p.tok.is("]") || p.tok.is("}") ||
			p.tok.kind == tokName && (!slices.Contains(reserved, p.tok.text) || slices.Contains([]string{"false", "null", "super", "this", "true"}, p.tok.text))
		if p.tok.kind == tokPunct {
			if c, ok := closers[p.tok.text]; ok {
				want = append(want, c)
				if p.depth += 4; p.depth > maxDepth {
					p.tooDeep()
				}
			} else if p.tok.text == want[len(want)-1] {
				if want = want[:len(want)-1]; len(want) == 0 {
					return
				}
				p.depth -= 4
			}
		}
		p.next()
	}
}

func (p *parser) semicolon() {
	if p.eat(";") || p.tok.newline || p.tok.is("}") || p.tok.kind == tokEOF {
		return
	}
	p.unexpected()
}

// ---- statements ----

func (p *parser) statements() []Stmt {
	open := p.tok
	p.expect("{")
	out := []Stmt{}
	for !p.closes(open, "}") {
		out = append(out, p.statement()...)
	}
	p.declaredOnce(nil, out)
	return out
}

// block parses { ... } with a scope of its own.
func (p *parser) block() Body {
	before := p.closures
	return p.bodyOf(before, p.statements())
}

// single parses the statement after if (...) and the like.
func (p *parser) single() Body {
	before := p.closures
	return p.bodyOf(before, p.statement())
}

// bodyOf makes a Body. before is how many functions and classes there were before it.
func (p *parser) bodyOf(before int, body []Stmt) Body {
	if !slices.ContainsFunc(body, declares) {
		return Body{Stmts: body}
	}
	return Body{body, scopeOf(p.closures > before, nil, nil, body)}
}

// declares reports whether a statement gives the scope around it a name.
func declares(st Stmt) bool {
	switch d := st.(type) {
	case *VarDecl:
		return d.Kind != "var"
	case *FuncDecl, *Import:
		return true
	}
	return false
}

// scopeOf makes the Scope for parameters, the names of var statements and what bodies declare.
func scopeOf(kept bool, params []*Pattern, vars []string, bodies ...[]Stmt) *Scope {
	s := &Scope{Kept: kept}
	for _, p := range params {
		s.declare(p)
	}
	s.Late = len(s.Names)
	for _, body := range bodies {
		for _, st := range body {
			if d, ok := st.(*VarDecl); ok && d.Kind != "var" {
				s.declare(d.Target)
			}
		}
	}
	s.Early = len(s.Names)
	for _, name := range vars {
		s.add(name)
	}
	for _, body := range bodies {
		for _, st := range body {
			switch d := st.(type) {
			case *FuncDecl:
				d.Index = s.add(d.Func.Name)
				s.First = append(s.First, d)
			case *Import:
				for _, name := range d.Locals() {
					s.add(name)
				}
				s.First = append(s.First, d)
			}
		}
	}
	return s
}

// and gives s its Sloppy.
func (s *Scope) and(hoisted []string) *Scope {
	if hoisted != nil {
		s.Sloppy = s.With(hoisted...)
	}
	return s
}

// declare adds the names of a pattern, and tells it where they are.
func (s *Scope) declare(p *Pattern) {
	if p == nil {
		return
	}
	if p.Kind == NamePattern {
		p.Index = int32(s.add(p.Name))
		return
	}
	for _, prop := range p.Props {
		s.declare(prop.Target)
	}
	for _, e := range p.Elems {
		s.declare(e)
	}
	s.declare(p.Rest)
}

// declaredOnce stops at a name that the statements of a block declare twice. Only var
// statements and functions can do that. taken are names that parameters have.
func (p *parser) declaredOnce(taken []string, blocks ...[]Stmt) {
	declared, own := len(taken), false // about how many names, and whether one can't be there twice
	for _, body := range blocks {
		for _, st := range body {
			switch d := st.(type) {
			case *VarDecl:
				if declared++; d.Target.Kind != NamePattern {
					declared++
				}
				own = own || d.Kind != "var"
			case *FuncDecl:
				declared++
			}
		}
	}
	if !own || declared < 2 {
		return
	}
	shared := map[string]bool{}
	for _, name := range taken {
		shared[name] = true
	}
	declare := func(at At, name string, share bool) {
		if before, ok := shared[name]; ok && !(before && share) {
			p.fail(int(at), fmt.Sprintf("%q is declared twice", name))
		}
		shared[name] = share
	}
	for _, body := range blocks {
		for _, st := range body {
			switch d := st.(type) {
			case *VarDecl:
				for _, name := range d.Target.Names() {
					declare(d.At, name, d.Kind == "var")
				}
			case *FuncDecl:
				declare(d.At, d.Func.Name, true)
			}
		}
	}
}

// body parses what a function runs.
func (p *parser) body(f *Func, generator bool) {
	if f.Yields = generator; f.Yields && f.Async {
		defer func() { f.stops(p.unsupported(f.At, "an async generator function")) }()
	}
	defer func(vars *[]string, generator, async, hoists bool, inner int, labels []label) {
		p.vars, p.generator, p.async, p.hoists, p.inner, p.labels = vars, generator, async, hoists, inner, labels
	}(p.vars, p.generator, p.async, p.hoists, p.inner, p.labels)
	p.vars, p.generator, p.async, p.hoists, p.inner, p.labels = &f.Vars, generator, f.Async, false, 0, nil
	f.Body.Stmts = p.statements()
	p.declaredOnce(f.names(), f.Body.Stmts)
	if p.hoists {
		f.Hoisted = hoisted(f.Body.Stmts, f.names()...)
	}
	f.Strict = p.strict(f.Body.Stmts)
}

// outside is what the parser knew before a function.
type outside struct {
	closures  int
	arguments bool
}

// begin is for the start of a function, with its parameters.
func (p *parser) begin() outside {
	around := outside{p.closures, p.ownArguments}
	p.ownArguments = false
	return around
}

// end gives a function its scopes.
func (p *parser) end(f *Func, around outside) {
	f.Arguments = p.ownArguments && !f.Arrow
	p.ownArguments = around.arguments || p.ownArguments && f.Arrow
	kept := p.closures > around.closures || f.Arguments || f.Yields
	p.closures++
	params := f.Params
	if f.Rest != nil {
		params = append(slices.Clip(params), f.Rest)
	}
	if f.Defaults {
		f.Scope = scopeOf(kept, params, nil)
		f.Body.Scope = scopeOf(kept, nil, f.Vars, f.Body.Stmts).and(f.Hoisted)
		return
	}
	f.Scope = scopeOf(kept, params, f.Vars, f.Body.Stmts).and(f.Hoisted)
	f.Simple = f.Rest == nil && f.Scope.Late == len(f.Params) && !slices.ContainsFunc(f.Params, func(p *Pattern) bool { return p.Kind != NamePattern })
}

// names are those of the parameters.
func (f *Func) names() (names []string) {
	for _, p := range f.Params {
		names = append(names, p.Names()...)
	}
	if f.Rest != nil {
		names = append(names, f.Rest.Names()...)
	}
	return names
}

// hoisted finds the functions in the blocks of a body that belong to the whole body as well,
// and marks them. Browsers did so before there were functions in blocks: a function is there
// for all if a var statement with its name could stand in its place, and if no parameter has
// the name.
func hoisted(body []Stmt, params ...string) (names []string) {
	var block func(body []Stmt, taken []string, inner bool)
	block = func(body []Stmt, taken []string, inner bool) {
		around := taken // what the blocks around this one declare for themselves
		taken = slices.Clip(taken)
		for _, st := range body {
			switch d := st.(type) {
			case *VarDecl:
				if d.Kind != "var" {
					taken = append(taken, d.Target.Names()...)
				}
			case *FuncDecl:
				if inner && !d.Func.Plain { // Node lets other functions with the same name take the place
					taken = append(taken, d.Func.Name)
				}
			}
		}
		taken = slices.Clip(taken)
		for _, st := range body {
			switch d := st.(type) {
			case *FuncDecl:
				if name := d.Func.Name; inner && d.Func.Plain && !slices.Contains(around, name) && !slices.Contains(params, name) {
					d.Hoisted = true
					names = append(names, name)
				}
			case *Block:
				block(d.Body.Stmts, taken, true)
			case *Labeled:
				block(d.Body.Stmts, taken, true)
			case *If:
				block(d.Then.Stmts, taken, true)
				block(d.Else.Stmts, taken, true)
			case *Loop:
				taken := taken
				for _, st := range d.Init {
					if v, ok := st.(*VarDecl); ok && v.Kind != "var" {
						taken = append(taken, v.Target.Names()...)
					}
				}
				block(d.Body.Stmts, taken, true)
			case *ForOf:
				if d.Kind == "" || d.Kind == "var" {
					block(d.Body.Stmts, taken, true)
				} else {
					block(d.Body.Stmts, append(taken, d.Target.Names()...), true)
				}
			case *Switch:
				var all []Stmt
				for _, c := range d.Cases {
					all = append(all, c.Body...)
				}
				block(all, taken, true)
			case *Try:
				block(d.Body.Stmts, taken, true)
				if d.Param != nil && d.Param.Kind != NamePattern {
					block(d.Catch.Stmts, append(taken, d.Param.Names()...), true)
				} else {
					block(d.Catch.Stmts, taken, true)
				}
				block(d.Finally.Stmts, taken, true)
			}
		}
	}
	block(body, nil, false)
	return names
}

// hoist notes what a var statement declares.
func (p *parser) hoist(kind string, target *Pattern) {
	if kind == "var" && !p.ambient {
		*p.vars = append(*p.vars, target.Names()...)
	}
}

func one(s Stmt) []Stmt { return []Stmt{s} }

// statement parses one statement; a const statement gives one VarDecl per
// variable, a type declaration nothing.
func (p *parser) statement() []Stmt {
	defer p.leave(p.enter(4))
	p.inner++
	defer func() { p.inner-- }()
	labels := p.labels[len(p.labels)-p.before:]
	p.before = 0
	at := p.at()
	if p.tok.kind == tokPunct {
		switch p.tok.text {
		case ";":
			p.next()
			return nil
		case "{":
			return one(&Block{at, p.block()})
		case "@":
			p.fail(p.tok.start, "decorators are not supported")
		}
	}
	if p.tok.kind != tokName {
		return p.expressionStatement()
	}
	switch p.tok.text {
	case "const", "let", "var":
		if p.tok.text == "const" && p.peek().is("enum") {
			p.types = true
			p.next()
			p.cut(int(at), p.tok.start, 0)
			return p.enum(at, "an enum")
		}
		if next := p.peek(); p.tok.text != "let" || next.kind == tokName || next.is("{") || next.is("[") {
			return p.variables()
		}
	case "function", "async":
		if p.atFunction() {
			return p.functionDeclaration()
		}
	case "debugger": // nothing listens to it here
		p.next()
		p.semicolon()
		return nil
	case "return":
		p.next()
		r := &Return{At: at}
		if !p.tok.is(";") && !p.tok.is("}") && !p.tok.newline && p.tok.kind != tokEOF {
			r.X = p.expression()
		}
		p.semicolon()
		return one(r)
	case "if":
		p.next()
		s := &If{At: at, Test: p.condition()}
		s.Then = p.single()
		if p.eat("else") {
			s.Else = p.single()
		}
		return one(s)
	case "import":
		if next := p.peek(); !next.is("(") && !next.is(".") {
			return p.importDeclaration()
		}
	case "export":
		return p.exportDeclaration()
	case "for":
		return p.forStatement(ofLoop(labels))
	case "while":
		p.next()
		l := &Loop{At: at, Labels: ofLoop(labels), Test: p.condition()}
		l.Body = p.single()
		return one(l)
	case "do":
		p.next()
		l := &Loop{At: at, Labels: ofLoop(labels), Do: true, Body: p.single()}
		p.expect("while")
		l.Test = p.condition()
		p.eat(";")
		return one(l)
	case "with":
		p.next()
		p.condition()
		p.statement()
		return p.unsupported(at, "a with statement")
	case "switch":
		return p.switchStatement()
	case "try":
		p.next()
		t := &Try{At: at, Body: p.block()}
		if before := p.closures; p.eat("catch") {
			if p.eat("(") {
				t.Param = p.pattern()
				p.typeAnnotation()
				p.expect(")")
			}
			t.Catch = p.block()
			if t.Param != nil {
				p.declaredOnce(t.Param.Names(), t.Catch.Stmts)
				t.Scope = scopeOf(p.closures > before, []*Pattern{t.Param}, nil)
			}
		}
		if t.Catch.Stmts == nil && !p.tok.is("finally") {
			p.unexpected()
		}
		if p.eat("finally") {
			t.Finally = p.block()
		}
		return one(t)
	case "throw":
		p.next()
		t := &Throw{at, p.expression()}
		p.semicolon()
		return one(t)
	case "break", "continue":
		goesOn, to := p.tok.is("continue"), 0
		p.next()
		if p.tok.kind == tokName && !p.tok.newline && !slices.Contains(reserved, p.tok.text) {
			i := slices.IndexFunc(p.labels, func(l label) bool { return l.name == p.tok.text })
			if i < 0 {
				p.fail(p.tok.start, "there is no label "+p.tok.text+" around this")
			}
			if goesOn && !p.labels[i].loop {
				p.fail(p.tok.start, "the label "+p.tok.text+" is not one of a loop")
			}
			to = p.labels[i].number
			p.next()
		}
		p.semicolon()
		if goesOn {
			return one(&Continue{at, to})
		}
		return one(&Break{at, to})
	case "class":
		c, name := p.class()
		if name != "" {
			return one(&VarDecl{At: at, Kind: "let", Target: p.namePattern(at, name), Init: c})
		}
		return one(&ExprStmt{at, c})
	case "abstract":
		if p.atClass() {
			return p.statement()
		}
	case "enum", "namespace", "module":
		if next := p.peek(); next.kind == tokName && !next.newline {
			p.types = true
			if p.tok.text == "enum" {
				return p.enum(at, "TypeScript's enum")
			}
			return p.skipDeclaration(at, "TypeScript's "+p.tok.text)
		}
	case "type", "interface", "declare":
		if p.typeDeclaration() {
			p.cut(int(at), p.last, ';')
			return nil
		}
	}
	if p.tok.kind == tokName && p.peek().is(":") {
		return p.labeled(len(labels))
	}
	return p.expressionStatement()
}

// label is a name before a statement, for break and continue.
type label struct {
	name   string
	number int
	loop   bool // the statement is a loop
}

// ofLoop notes that labels are those of a loop, and returns their numbers.
func ofLoop(labels []label) (numbers []int) {
	for i := range labels {
		labels[i].loop = true
		numbers = append(numbers, labels[i].number)
	}
	return numbers
}

// labeled parses `name: statement`. before is how many other labels are before that one.
func (p *parser) labeled(before int) []Stmt {
	p.numbered++
	l := &Labeled{At: p.at(), Label: p.numbered}
	name := p.tok.text
	if slices.ContainsFunc(p.labels, func(l label) bool { return l.name == name }) {
		p.fail(p.tok.start, "the label "+name+" is there twice")
	}
	p.next()
	p.next()
	p.labels = append(p.labels, label{name: name, number: l.Label})
	p.before = before + 1
	l.Body = p.single()
	p.labels = p.labels[:len(p.labels)-1]
	if len(l.Body.Stmts) == 1 {
		if _, ok := l.Body.Stmts[0].(*FuncDecl); ok {
			return p.unsupported(l.At, "a function after a label")
		}
	}
	return one(l)
}

func (p *parser) unsupported(at At, what string) []Stmt {
	return one(&ExprStmt{at, &Unsupported{at, what}})
}

// skipBalancedAt is skipBalanced for a bracket that must come next.
func (p *parser) skipBalancedAt(open string) {
	if !p.tok.is(open) {
		p.expect(open)
	}
	p.skipBalanced()
}

// condition parses the ( ... ) after if, while and switch.
func (p *parser) condition() Node {
	p.expect("(")
	x := p.expression()
	p.expect(")")
	return x
}

func (p *parser) forStatement(labels []int) []Stmt {
	at, before := p.at(), p.closures
	p.next()
	await := p.eat("await")
	p.source.Awaits = p.source.Awaits || await && !p.async
	p.expect("(")
	l := &Loop{At: at, Labels: labels}
	if p.tok.is("const") || p.tok.is("let") || p.tok.is("var") {
		kind := p.tok.text
		p.next()
		first := p.at()
		target := p.pattern()
		if p.tok.is("of") || p.tok.is("in") {
			f := &ForOf{At: at, Labels: labels, Kind: kind, Target: target, Keys: p.tok.is("in")}
			p.hoist(kind, target)
			p.next()
			f.X = p.expression()
			p.expect(")")
			f.Body = p.single()
			if kind != "var" {
				f.Scope = scopeOf(p.closures > before, []*Pattern{target}, nil)
			}
			if await {
				return p.unsupported(at, "for await")
			}
			return one(f)
		}
		l.Init = p.declarations(kind, first, target)
	} else if !p.tok.is(";") {
		f := &ForOf{At: at, Labels: labels}
		if p.try("a loop with variables that are there", func() {
			f.Target = assigned(p.postfix(p.primary()))
			if f.Target == nil || !p.tok.is("of") && !p.tok.is("in") {
				p.unexpected()
			}
		}) {
			f.Keys = p.tok.is("in")
			p.next()
			f.X = p.expression()
			p.expect(")")
			f.Body = p.single()
			if await {
				return p.unsupported(at, "for await")
			}
			return one(f)
		}
		x := p.expression()
		l.Init = one(&ExprStmt{At(x.Offset()), x})
	}
	p.expect(";")
	if !p.tok.is(";") {
		l.Test = p.expression()
	}
	p.expect(";")
	if !p.tok.is(")") {
		l.Step = p.expression()
	}
	p.expect(")")
	l.Body = p.single()
	l.Scope = p.bodyOf(before, l.Init).Scope
	return one(l)
}

func (p *parser) switchStatement() []Stmt {
	s := &Switch{At: p.at()}
	p.next()
	s.X = p.condition()
	open, before := p.tok, p.closures
	p.expect("{")
	for !p.closes(open, "}") {
		var c Case
		if !p.eat("default") {
			p.expect("case")
			c.Test = p.expression()
		}
		p.expect(":")
		for !p.tok.is("case") && !p.tok.is("default") && !p.tok.is("}") {
			c.Body = append(c.Body, p.statement()...)
		}
		s.Cases = append(s.Cases, c)
	}
	bodies, own := make([][]Stmt, len(s.Cases)), false
	for i, c := range s.Cases {
		bodies[i] = c.Body
		own = own || slices.ContainsFunc(c.Body, declares)
	}
	p.declaredOnce(nil, bodies...)
	if own {
		s.Scope = scopeOf(p.closures > before, nil, nil, bodies...)
	}
	return one(s)
}

// skipDeclaration moves over `enum X { ... }` and the like.
func (p *parser) skipDeclaration(at At, what string) []Stmt {
	for !p.tok.is("{") {
		if p.tok.kind == tokEOF || p.tok.is(";") {
			p.unexpected()
		}
		p.next()
	}
	p.skipBalanced()
	p.unread(at, what)
	return p.unsupported(at, what)
}

func (p *parser) expressionStatement() []Stmt {
	s := &ExprStmt{At: p.at()}
	s.X = p.expression()
	p.semicolon()
	return one(s)
}

// variables parses `const a = 1, { b } = c;`.
func (p *parser) variables() []Stmt {
	kind := p.tok.text
	p.next()
	at := p.at()
	out := p.declarations(kind, at, p.pattern())
	p.semicolon()
	return out
}

// declarations parses the rest of `const a = 1, { b } = c`, after the first name
// or pattern.
func (p *parser) declarations(kind string, at At, target *Pattern) (out []Stmt) {
	for {
		d := &VarDecl{At: at, Kind: kind, Target: target}
		p.eatType("!")
		p.typeAnnotation()
		if p.eat("=") {
			d.Init = p.assignment()
			if target.Kind == NamePattern {
				giveName(d.Init, target.Name, false)
			}
		} else if (kind == "const" || d.Target.Kind != NamePattern) && !p.ambient {
			p.expect("=")
		}
		p.hoist(kind, d.Target)
		out = append(out, d)
		if !p.eat(",") {
			return out
		}
		at, target = p.at(), p.pattern()
	}
}

func (p *parser) name() string {
	if p.tok.kind != tokName {
		p.fail(p.tok.start, "expected a name, found "+describe(p.tok))
	}
	n := p.tok.text
	p.next()
	return n
}

// moduleName reads the string after `from`, and its attributes.
func (p *parser) moduleName() Source {
	if p.tok.kind != tokString {
		p.fail(p.tok.start, "expected a module name in quotes, found "+describe(p.tok))
	}
	s := Source{From: p.tok.text, Place: Range{Start: p.tok.start}}
	p.next()
	if (p.tok.is("with") || p.tok.is("assert")) && !p.tok.newline {
		p.next()
		p.skipBalancedAt("{")
		s.With = true
	}
	s.Place.End = p.last
	return s
}

func (p *parser) importDeclaration() []Stmt {
	p.modules = true
	d := &Import{At: p.at()}
	p.next()
	if p.tok.kind == tokString {
		d.Source = p.moduleName()
		p.semicolon()
		p.recordModule(d.At, 0, 0, d)
		return one(d)
	}
	typeOnly := false
	defer func() {
		if typeOnly {
			p.cut(int(d.At), p.last, ';')
		} else {
			p.recordModule(d.At, 0, 0, d)
		}
	}()
	if p.tok.is("type") {
		if next := p.peek(); next.is("{") || next.is("*") || next.kind == tokName && next.text != "from" {
			typeOnly, p.types = true, true
			p.next()
		}
	}
	if p.tok.kind == tokName {
		d.Default = p.name()
		if p.eat("=") { // import x = require("y")
			p.types = true
			p.expect("require")
			p.expect("(")
			d.Source = p.moduleName()
			p.expect(")")
			d.Place.End = p.last
			p.semicolon()
			d.Names, d.Requires = []ImportName{{"module.exports", d.Default}}, true
			d.Default = ""
			if typeOnly {
				return nil
			}
			return one(d)
		}
		if !p.tok.is("from") {
			p.expect(",")
		}
	}
	if p.eat("*") {
		p.expect("as")
		d.Namespace = p.name()
	} else if p.tok.is("{") {
		d.Names, d.Types = p.importNames()
	}
	p.expect("from")
	d.Source = p.moduleName()
	p.semicolon()
	if typeOnly {
		return nil
	}
	return one(d)
}

// importNames parses { a, b as c, type D }. The types are not among the names.
func (p *parser) importNames() (names []ImportName, types bool) {
	p.expect("{")
	names = []ImportName{}
	for !p.eat("}") {
		typeOnly := false
		if p.tok.is("type") {
			if next := p.peek(); (next.kind == tokName || next.kind == tokString) && next.text != "as" {
				typeOnly, p.types = true, true
				p.next()
			}
		}
		var n ImportName
		read := func() string {
			if p.tok.kind == tokString {
				s := p.tok.text
				p.next()
				return s
			}
			return p.name()
		}
		n.Name = read()
		n.Local = n.Name
		if p.eat("as") {
			n.Local = read()
		}
		if !typeOnly {
			names = append(names, n)
		}
		types = types || typeOnly
		if !p.tok.is("}") {
			p.expect(",")
		}
	}
	return names, types
}

func (p *parser) exportDeclaration() (out []Stmt) {
	p.modules = true
	at := p.at()
	p.next()
	inner := p.tok.start
	defer func() {
		if len(out) == 0 {
			p.cut(int(at), p.last, ';')
		}
	}()
	switch {
	case p.eat("default"):
		inner = p.tok.start
		switch {
		case p.atFunction():
			f := p.function(true)
			switch {
			case f.Body.Stmts == nil:
				return nil
			case f.Name == "":
				giveName(f, "default", true)
				d := &ExportDefault{at, f}
				p.recordModule(at, inner, p.last, d)
				return one(d)
			}
			d := &ExportDefault{at, p.ident(at, f.Name)}
			p.recordModule(at, inner, 0, d)
			return []Stmt{&FuncDecl{At: f.At, Func: f}, d}
		case p.atClass():
			start := p.at()
			c, name := p.class()
			if name == "" {
				giveName(c, "default", true)
				d := &ExportDefault{at, c}
				p.recordModule(at, inner, p.last, d)
				return one(d)
			}
			d := &ExportDefault{at, p.ident(at, name)}
			p.recordModule(at, inner, 0, d)
			return []Stmt{&VarDecl{At: start, Kind: "let", Target: p.namePattern(start, name), Init: c}, d}
		case p.tok.is("interface"):
			p.typeDeclaration()
			return nil
		}
		d := &ExportDefault{at, p.assignment()}
		giveName(d.X, "default", true)
		end := p.last
		p.semicolon()
		p.recordModule(at, inner, end, d)
		return one(d)
	case p.eat("="):
		p.types = true
		inner = p.tok.start
		d := &ExportDefault{at, p.expression()}
		end := p.last
		p.semicolon()
		p.recordModule(at, inner, end, d)
		return one(d)
	case p.eat("*"):
		d := &ExportNames{At: at, Names: []ImportName{{"*", "*"}}}
		if p.eat("as") {
			d.Names[0].Local = p.name()
		}
		p.expect("from")
		d.Source = p.moduleName()
		p.semicolon()
		p.recordModule(at, 0, 0, d)
		return one(d)
	case p.tok.is("{"), p.tok.is("type") && (p.peek().is("{") || p.peek().is("*")):
		typeOnly := p.eat("type")
		p.types = p.types || typeOnly
		d := &ExportNames{At: at}
		if p.eat("*") {
			if p.eat("as") {
				p.name()
			}
		} else {
			d.Names, d.Types = p.importNames()
		}
		if p.eat("from") {
			d.Source = p.moduleName()
		}
		p.semicolon()
		if typeOnly {
			return nil
		}
		p.recordModule(at, 0, 0, d)
		return one(d)
	}
	out = p.statement()
	for _, s := range out {
		switch d := s.(type) {
		case *VarDecl:
			d.Export = true
			if d.Target.Kind == NamePattern {
				giveName(d.Init, d.Target.Name, true)
			}
		case *FuncDecl:
			d.Export = true
		}
	}
	if len(out) > 0 {
		p.recordModule(at, inner, 0, out...)
	}
	return out
}

// ---- functions and patterns ----

// atFunction reports whether a function starts here with that word, or with async.
func (p *parser) atFunction() bool {
	if p.tok.is("async") {
		next := p.peek()
		return next.is("function") && !next.newline
	}
	return p.tok.is("function")
}

// functionDeclaration parses a function statement. It gives nothing for one
// that has only types: an overload, or a function in a `declare`.
func (p *parser) functionDeclaration() []Stmt {
	d := &FuncDecl{At: p.at(), Func: p.function(true)}
	if d.Func.Body.Stmts == nil {
		p.cut(int(d.At), p.last, ';')
		return nil
	}
	p.hoists = p.hoists || p.inner > 1
	return one(d)
}

// function parses from the keyword on: async function* name(params) { body }. With
// bodyless set the body can be missing, and is nil then.
func (p *parser) function(bodyless bool) *Func {
	f, around := &Func{At: p.at()}, p.begin()
	f.Async = p.eat("async")
	p.expect("function")
	generator := p.eat("*")
	f.Plain = !f.Async && !generator
	if p.tok.kind == tokName {
		f.Name = p.name()
	}
	p.signature(f)
	if bodyless && !p.tok.is("{") {
		p.ownArguments = around.arguments
		p.semicolon()
		return f
	}
	p.body(f, generator)
	p.end(f, around)
	f.text = Range{Start: int(f.At), End: p.last}
	return f
}

// signature parses <T>(params): type.
func (p *parser) signature(f *Func) {
	p.parameters(f)
	p.typeAnnotation()
}

func (p *parser) parameters(f *Func) {
	if p.tok.is("<") {
		p.skipTypeBrackets()
	}
	p.expect("(")
	for !p.eat(")") {
		if p.eat("...") {
			f.Rest = p.pattern()
			p.typeAnnotation()
			p.eat(",")
			p.expect(")")
			break
		}
		if p.tok.is("this") { // a type-only parameter
			start := p.tok.start
			p.types = true
			p.next()
			p.typeAnnotation()
			end := p.last
			if p.tok.is(",") {
				end = p.tok.end
			}
			p.cut(start, end, 0)
		} else {
			start, accessible := p.tok.start, false
			for slices.Contains(memberWords, p.tok.text) && p.tok.kind == tokName && p.peek().kind == tokName {
				p.types, p.accessible, accessible = true, true, true
				p.next()
			}
			p.cut(start, p.tok.start, 0)
			param := p.pattern()
			if accessible {
				p.fields = append(p.fields, param.Name)
			}
			p.eatType("?")
			p.typeAnnotation()
			p.defaultValue(param)
			f.Params = append(f.Params, param)
		}
		if !p.tok.is(")") {
			p.expect(",")
		}
	}
	f.Defaults = slices.ContainsFunc(f.Params, (*Pattern).computes) || f.Rest.computes()
}

// computes reports whether there is an expression in a pattern.
func (pt *Pattern) computes() bool {
	return pt != nil && (pt.Default != nil || pt.Rest.computes() || slices.ContainsFunc(pt.Elems, (*Pattern).computes) ||
		slices.ContainsFunc(pt.Props, func(p PatternProp) bool { return p.Computed != nil || p.Target.computes() }))
}

// defaultValue parses what a pattern has after an =, if there is one.
func (p *parser) defaultValue(pt *Pattern) {
	if p.eat("=") {
		pt.Default = p.assignment()
		if pt.Kind == NamePattern {
			giveName(pt.Default, pt.Name, false)
		}
	}
}

// ident makes the name that stands at a place.
func (p *parser) ident(at At, name string) *Ident {
	p.numbers++
	p.ownArguments = p.ownArguments || name == "arguments"
	if p.modules {
		p.used[name] = true
	} else if p.usedEarlier != nil {
		p.usedEarlier[name] = true
	}
	return &Ident{at, name, p.numbers}
}

// namePattern makes a pattern of a name.
func (p *parser) namePattern(at At, name string) *Pattern {
	p.numbers++
	p.ownArguments = p.ownArguments || name == "arguments"
	return &Pattern{At: at, Name: name, No: p.numbers}
}

func (p *parser) pattern() *Pattern {
	defer p.leave(p.enter(1))
	pt := &Pattern{At: p.at()}
	switch {
	case p.eat("{"):
		pt.Kind = ObjectPattern
		for !p.eat("}") {
			if p.eat("...") {
				pt.Rest = p.pattern()
				p.eat(",")
				p.expect("}")
				break
			}
			var prop PatternProp
			at := p.at()
			shorthand := p.tok.kind == tokName
			prop.Name, prop.Computed = p.propertyName()
			if p.eat(":") {
				prop.Target = p.pattern()
			} else if shorthand {
				prop.Target = p.namePattern(at, prop.Name)
			} else {
				p.expect(":")
			}
			p.defaultValue(prop.Target)
			pt.Props = append(pt.Props, prop)
			if !p.tok.is("}") {
				p.expect(",")
			}
		}
	case p.eat("["):
		pt.Kind = ArrayPattern
		for !p.eat("]") {
			if p.eat(",") {
				pt.Elems = append(pt.Elems, nil)
				continue
			}
			if p.eat("...") {
				pt.Rest = p.pattern()
				p.expect("]")
				break
			}
			e := p.pattern()
			p.defaultValue(e)
			pt.Elems = append(pt.Elems, e)
			if !p.tok.is("]") {
				p.expect(",")
			}
		}
	default:
		if p.tok.kind == tokName && slices.Contains(reserved, p.tok.text) {
			p.unexpected()
		}
		return p.namePattern(pt.At, p.name())
	}
	return pt
}

// propertyName parses the key of a property: a name, a string, a number or
// [expression].
func (p *parser) propertyName() (string, Node) {
	switch p.tok.kind {
	case tokName, tokString:
		if at, half := p.at(), p.tok.half; half {
			p.next()
			return "", &Unsupported{at, halfCharacter}
		}
		s := p.tok.text
		p.next()
		return s, nil
	case tokNumber:
		return "", p.number()
	}
	if !p.eat("[") {
		p.fail(p.tok.start, "expected the name of a property, found "+describe(p.tok))
	}
	x := p.assignment()
	p.expect("]")
	return "", x
}

// number parses a number.
func (p *parser) number() Node {
	at, t := p.at(), p.tok
	p.next()
	if t.text != "" {
		return &Literal{at, BigInt(t.text)}
	}
	return &Literal{at, t.num}
}

// ---- expressions ----

var reserved = []string{
	"break", "case", "catch", "class", "const", "continue", "debugger", "default", "delete", "do", "else", "enum", "export",
	"extends", "false", "finally", "for", "function", "if", "import", "in", "instanceof", "new", "null", "return", "super",
	"switch", "this", "throw", "true", "try", "typeof", "var", "void", "while", "with",
}

// expression parses a list of expressions joined with commas.
func (p *parser) expression() Node {
	x := p.assignment()
	for p.tok.is(",") {
		at := p.at()
		p.next()
		p.link()
		x = &Binary{at, ",", x, p.assignment()}
	}
	return x
}

// place notes where an expression is.
func (p *parser) place(x Node, r Range) {
	p.layout.Exprs[x] = r
	p.placed = append(p.placed, x)
}

// assignment parses one expression.
func (p *parser) assignment() (x Node) {
	defer p.leave(p.enter(1))
	if p.layout != nil {
		start := p.tok.start
		defer func() {
			if x != nil { // there was no mistake
				p.place(x, Range{Start: start, End: p.last})
			}
		}()
	}
	if f := p.arrow(); f != nil {
		return f
	}
	at := p.at()
	if p.generator && p.tok.is("yield") {
		p.next()
		y := &Yield{At: at, All: p.eat("*")}
		if y.All || !p.tok.newline && (p.tok.kind == tokString || !slices.Contains([]string{")", "]", "}", ",", ";", ":", "in", "of"}, p.tok.text)) && p.tok.kind != tokEOF {
			y.X = p.assignment()
		}
		return y
	}
	x = p.conditional()
	if p.tok.kind == tokPunct && strings.HasSuffix(p.tok.text, "=") && !slices.Contains([]string{"==", "===", "!=", "!==", "<=", ">="}, p.tok.text) {
		switch x.(type) {
		case *Ident, *Member:
		case *Object, *Array:
			t := assigned(x)
			if t == nil || !p.tok.is("=") {
				p.unexpected()
			}
			x = t
		default:
			p.unexpected()
		}
		op := p.tok.text
		p.next()
		a := &Assign{at, op, x, p.assignment()}
		if id, ok := x.(*Ident); ok && id.At == at && slices.Contains([]string{"=", "&&=", "||=", "??="}, op) {
			giveName(a.Value, id.Name, true)
		}
		return a
	}
	return x
}

// assigned makes a pattern of what is to the left of = or in a loop. It returns nil
// if x can't be there.
func assigned(x Node) *Pattern {
	switch x := x.(type) {
	case *Ident:
		return &Pattern{At: x.At, Name: x.Name, No: x.No}
	case *Member:
		return &Pattern{At: x.At, Kind: MemberPattern, Member: x}
	case *Pattern:
		return x
	case *Assign:
		t := assigned(x.Target)
		if x.Op != "=" || t == nil {
			return nil
		}
		t.Default = x.Value
		return t
	case *Array:
		t := &Pattern{At: x.At, Kind: ArrayPattern}
		for i, e := range x.Elems {
			var elem *Pattern
			rest, isRest := e.(*Spread)
			if isRest {
				e = rest.X
			}
			if e != nil {
				if elem = assigned(e); elem == nil {
					return nil
				}
			}
			if !isRest {
				t.Elems = append(t.Elems, elem)
				continue
			}
			if i < len(x.Elems)-1 {
				return nil
			}
			t.Rest = elem
		}
		return t
	case *Object:
		t := &Pattern{At: x.At, Kind: ObjectPattern}
		for i, prop := range x.Props {
			elem := assigned(prop.Value)
			if elem == nil || prop.Spread && i < len(x.Props)-1 {
				return nil
			}
			if prop.Default != nil {
				elem.Default = prop.Default
			}
			if prop.Spread {
				t.Rest = elem
			} else {
				t.Props = append(t.Props, PatternProp{Name: prop.Name, Computed: prop.Computed, Target: elem})
			}
		}
		return t
	}
	return nil
}

// arrow parses an arrow function, or returns nil when none starts here.
func (p *parser) arrow() Node {
	at := p.at()
	f := &Func{At: at}
	async := false
	var around outside
	head := func() {
		if p.tok.is("async") && !p.peek().is("=>") {
			async = true
			p.next()
			if p.tok.newline {
				p.unexpected()
			}
		}
		if p.tok.kind == tokName {
			f.Params = []*Pattern{p.pattern()}
		} else {
			p.parameters(f)
			if p.noReturnType == 0 {
				cuts := len(p.source.Cuts)
				p.typeAnnotation()
				for i := range p.source.Cuts[cuts:] {
					p.source.Cuts[cuts+i].OneLine = true // no line break can come before =>
				}
			}
		}
		if p.tok.newline {
			p.unexpected()
		}
		p.expect("=>")
	}
	switch {
	case p.tok.is("(") || p.tok.is("<"):
	case p.tok.kind == tokName && (p.tok.text == "async" || p.peek().is("=>")):
	default:
		return nil
	}
	around = p.begin()
	if !p.try("an arrow function", head) {
		p.ownArguments = around.arguments
		return nil
	}
	f.Arrow, f.Async = true, async
	if p.tok.is("{") {
		p.body(f, false)
	} else {
		generator, outside := p.generator, p.async
		p.generator, p.async = false, async
		f.Result = p.assignment()
		p.generator, p.async = generator, outside
	}
	f.text = Range{Start: int(at), End: p.last}
	p.end(f, around)
	return f
}

func (p *parser) conditional() Node {
	at := p.at()
	x := p.binary(1)
	if !p.eat("?") {
		return x
	}
	c := &Cond{At: at, Test: x}
	then := func() {
		c.Then = p.assignment()
		p.expect(":")
	}
	// In `a ? (b) : c => d` the ":" does not start the type of an arrow
	// function (b), which shows only when no other ":" follows.
	if !p.try("the middle of ? :", then) {
		p.noReturnType++
		then()
		p.noReturnType--
	}
	c.Else = p.assignment()
	return c
}

var precedence = map[string]int{
	"??": 1, "||": 2, "&&": 3, "|": 4, "^": 5, "&": 6,
	"==": 7, "!=": 7, "===": 7, "!==": 7,
	"<": 8, ">": 8, "<=": 8, ">=": 8, "in": 8, "instanceof": 8, "as": 8, "satisfies": 8,
	"<<": 9, ">>": 9, ">>>": 9, "+": 10, "-": 10, "*": 11, "/": 11, "%": 11, "**": 12,
}

func (p *parser) binary(min int) Node {
	defer p.leave(p.enter(1))
	x := p.unary()
	for {
		if p.tok.kind != tokPunct && p.tok.kind != tokName {
			return x
		}
		op, at := p.tok.text, p.at()
		prec := precedence[op]
		if prec < min || prec == 0 {
			return x
		}
		if op == "as" || op == "satisfies" {
			if p.tok.newline {
				return x
			}
			p.next()
			p.skipType()
			p.cutType(int(at))
			continue
		}
		p.next()
		p.link()
		next := prec + 1
		if op == "**" {
			next = prec
		}
		x = &Binary{at, op, x, p.binary(next)}
	}
}

func (p *parser) unary() Node {
	defer p.leave(p.enter(1))
	at := p.at()
	if p.tok.kind == tokPunct || p.tok.kind == tokName {
		switch op := p.tok.text; op {
		case "!", "-", "+", "~", "typeof", "void", "delete":
			p.next()
			return &Unary{at, op, p.unary()}
		case "++", "--":
			p.next()
			return &Update{At: at, Op: op, X: p.updated(p.unary())}
		case "await":
			if next := p.peek(); p.async || !next.newline && (next.kind != tokPunct || next.text == "(" || next.text == "[" || next.text == "{") {
				p.source.Awaits = p.source.Awaits || !p.async
				p.next()
				p.unary()
				return &Unsupported{at, "await"}
			}
		}
	}
	x := p.postfix(p.primary())
	if (p.tok.is("++") || p.tok.is("--")) && !p.tok.newline {
		x = &Update{At: at, Op: p.tok.text, X: p.updated(x), Postfix: true}
		p.next()
	}
	return x
}

// updated is what ++ and -- change: a variable or a property.
func (p *parser) updated(x Node) Node {
	switch x.(type) {
	case *Ident, *Member:
		return x
	}
	p.unexpected()
	return nil
}

// postfix parses what follows an operand: .name, [index], (arguments), ...
func (p *parser) postfix(x Node) Node {
	for {
		at := p.at()
		switch {
		case p.tok.is(".") || p.tok.is("["):
			x = p.member(x)
		case p.eat("?."):
			switch {
			case p.tok.is("("):
				x = p.call(x, p.arguments())
				x.(*Call).Optional = true
			case p.eat("["):
				x = &Member{At: at, X: x, Index: p.expression(), Optional: true}
				p.expect("]")
			default:
				x = &Member{At: at, X: x, Name: p.memberName(), Optional: true}
			}
		case p.tok.is("("):
			_, super := x.(*Super)
			x = p.call(x, p.arguments())
			if super && p.super == nil {
				p.super, p.superEnd = x, p.last
			}
		case p.tok.is("`"):
			x = p.call(x, p.tagged())
		case p.tok.is("!") && !p.tok.newline: // x!: TypeScript's non-null
			p.eatType("!")
		case p.atAngle(): // f<T>(...)
			if !p.try("type arguments", func() {
				p.skipTypeBrackets()
				if !p.afterTypes() {
					p.unexpected()
				}
			}) {
				return x
			}
		default:
			return x
		}
		p.link()
	}
}

func (p *parser) call(fn Node, args []Node) Node {
	p.calls++
	return &Call{At: At(fn.Offset()), Fn: fn, Args: args, No: p.calls}
}

// member parses .name or [index] after x.
func (p *parser) member(x Node) Node {
	m := &Member{At: p.at(), X: x}
	if p.eat("[") {
		m.Index = p.expression()
		p.expect("]")
		return m
	}
	p.expect(".")
	m.Name = p.memberName()
	return m
}

// memberName parses the name after a dot, which can be a private one.
func (p *parser) memberName() string {
	if p.eat("#") {
		return "#" + p.name()
	}
	return p.name()
}

func (p *parser) arguments() []Node {
	open := p.tok
	p.expect("(")
	args := []Node{}
	for !p.closes(open, ")") {
		args = append(args, p.element())
		p.comma(")")
	}
	return args
}

// element parses an argument or an array element: an expression or ...x.
func (p *parser) element() Node {
	at := p.at()
	if p.eat("...") {
		return &Spread{at, p.assignment()}
	}
	return p.assignment()
}

func (p *parser) primary() Node {
	defer p.leave(p.enter(1))
	at := p.at()
	switch p.tok.kind {
	case tokString:
		s, half := p.tok.text, p.tok.half
		p.next()
		if half {
			return &Unsupported{at, halfCharacter}
		}
		return &Literal{at, s}
	case tokNumber:
		return p.number()
	case tokName:
		switch p.tok.text {
		case "true", "false":
			b := p.tok.text == "true"
			p.next()
			return &Literal{at, b}
		case "null":
			p.next()
			return &Literal{at, Null{}}
		case "function", "async":
			if p.atFunction() {
				f := p.function(false)
				f.callsItself()
				return f
			}
		case "class":
			c, _ := p.class()
			return c
		case "new":
			p.next()
			if p.eat(".") {
				if !p.tok.is("target") {
					p.unexpected()
				}
				p.next()
				return &NewTarget{at}
			}
			n := &New{At: at, Fn: p.primary()}
			for p.tok.is(".") || p.tok.is("[") {
				p.link()
				n.Fn = p.member(n.Fn)
			}
			if p.atAngle() {
				p.skipTypeBrackets()
			}
			if p.tok.is("(") {
				n.Args = p.arguments()
			}
			return n
		case "import":
			p.next()
			if p.eat(".") {
				p.modules = true
				p.name()
				if p.records {
					p.source.Metas = append(p.source.Metas, Range{Start: int(at), End: p.last})
				}
				return p.ident(at, "import.meta")
			}
			if p.records {
				p.source.Imports = append(p.source.Imports, Range{Start: int(at), End: p.last})
			}
			args := p.arguments()
			if p.tok.is(".") || p.tok.is("?.") || p.tok.is("[") { // it wants more than to begin it
				return &Unsupported{at, "a dynamic import"}
			}
			p.calls++
			return &Call{At: at, Fn: p.ident(at, "import"), Args: args, No: p.calls}
		case "this":
			p.next()
			return &This{at}
		case "super":
			p.next()
			if !p.tok.is("(") && !p.tok.is(".") && !p.tok.is("[") {
				p.unexpected()
			}
			return &Super{at}
		}
		if slices.Contains(reserved, p.tok.text) {
			p.unexpected()
		}
		return p.ident(at, p.name())
	case tokPunct:
		switch p.tok.text {
		case "(":
			p.next()
			x := p.expression()
			p.expect(")")
			return x
		case "[":
			open := p.tok
			p.next()
			a := &Array{At: at}
			for !p.closes(open, "]") {
				if p.eat(",") {
					a.Elems = append(a.Elems, nil)
					continue
				}
				a.Elems = append(a.Elems, p.element())
				p.comma("]")
			}
			return a
		case "{":
			return p.object()
		case "`":
			return p.template()
		case "/", "/=":
			return p.readRegexp()
		case "<": // <T>x: a type assertion
			p.skipTypeBrackets()
			return p.unary()
		case "#": // #x in y
			x := &Private{at, p.memberName()}
			if !p.tok.is("in") {
				p.unexpected()
			}
			return x
		}
	}
	p.unexpected()
	return nil
}

func (p *parser) object() Node {
	o := &Object{At: p.at()}
	open := p.tok
	p.expect("{")
	for !p.closes(open, "}") {
		at := p.at()
		if p.eat("...") {
			o.Props = append(o.Props, Prop{Spread: true, Value: p.assignment()})
		} else {
			o.Props = append(o.Props, p.property(at))
		}
		if p.layout != nil {
			x := o.Props[len(o.Props)-1].Value
			r := p.layout.Exprs[x]
			r.Prop = int(at)
			p.layout.Exprs[x] = r
		}
		p.comma("}")
	}
	return o
}

func (p *parser) property(at At) Prop {
	what := ""
	if next := p.peek(); (p.tok.is("get") || p.tok.is("set") || p.tok.is("async")) &&
		!next.is(":") && !next.is("(") && !next.is(",") && !next.is("}") {
		what = p.tok.text
		p.next()
	}
	generator := what != "get" && what != "set" && p.eat("*")
	shorthand := p.tok.kind == tokName
	var prop Prop
	start := p.tok.start
	prop.Number = p.tok.kind == tokNumber
	prop.Name, prop.Computed = p.propertyName()
	key := p.src[start:p.last]
	switch {
	case p.tok.is("(") || p.tok.is("<"):
		f, around := &Func{At: at, Method: true, Async: what == "async"}, p.begin()
		p.signature(f)
		p.body(f, generator)
		p.end(f, around)
		f.text = Range{Start: int(at), End: p.last}
		prop.Value, prop.Getter, prop.Setter = f, what == "get", what == "set"
	case p.eat(":"):
		prop.Value = p.assignment()
		prop.Proto = prop.Name == "__proto__"
	case shorthand && !slices.Contains(reserved, prop.Name):
		prop.Value = p.ident(at, prop.Name)
		if p.eat("=") {
			prop.Default = p.assignment()
			giveName(prop.Default, prop.Name, true)
		}
	default:
		p.unexpected()
	}
	if prop.Computed == nil && !prop.Proto {
		giveName(prop.Value, prop.given(prop.Name), false)
	}
	if p.layout != nil {
		if _, ok := p.layout.Exprs[prop.Value]; !ok {
			p.place(prop.Value, Range{Start: int(at), End: p.last, Key: key})
		}
	}
	return prop
}

// halfCharacter is a surrogate without the other one.
const halfCharacter = "half of a character"

// template parses a template literal; the current token is its first "`".
func (p *parser) template() Node {
	var exprs []Node
	t, half := p.templateParts(false, func() { exprs = append(exprs, p.expression()) })
	if half {
		return &Unsupported{t.At, halfCharacter}
	}
	return &Template{t.At, t.Strings, exprs}
}

// tagged is template for one after a function. It returns the arguments for that.
func (p *parser) tagged() []Node {
	var exprs []Node
	t, half := p.templateParts(true, func() { exprs = append(exprs, p.expression()) })
	if half {
		return []Node{&Unsupported{t.At, halfCharacter}}
	}
	return append([]Node{t}, exprs...)
}

// templateParts parses a template with fn for what is inside each ${...}. It also returns
// whether there is half of a character in it.
func (p *parser) templateParts(tagged bool, fn func()) (t *TemplateStrings, half bool) {
	t = &TemplateStrings{At: p.at()}
	open := p.tok.start
	p.pos = p.tok.end
	from, bad := p.pos, false
	var b strings.Builder
	end := func() {
		t.Strings = append(t.Strings, b.String())
		if tagged {
			t.Raw = append(t.Raw, strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(p.src[from:p.pos]))
			t.Bad = append(t.Bad, bad)
		}
		b.Reset()
		bad = false
	}
	for {
		if p.pos >= len(p.src) {
			p.fail(open, "this template string is not closed")
		}
		switch c := p.src[p.pos]; {
		case c == '`':
			end()
			p.pos++
			p.next()
			return t, half
		case c == '\\':
			p.half = false
			if !tagged {
				p.readEscape(&b)
			} else if !p.try("an escape", func() { p.readEscape(&b) }) {
				bad = true
				p.pos += 2
			}
			half = half || p.half
		case strings.HasPrefix(p.src[p.pos:], "${"):
			end()
			p.pos += 2
			p.next()
			fn()
			if !p.tok.is("}") {
				p.expect("}")
			}
			p.pos = p.tok.end
			from = p.pos
		case c == '\r':
			b.WriteByte('\n')
			p.pos++
			if p.pos < len(p.src) && p.src[p.pos] == '\n' {
				p.pos++
			}
		default:
			b.WriteByte(c)
			p.pos++
		}
	}
}

// ---- classes ----

// atClass reports whether a class starts here, and moves over the word abstract before it.
func (p *parser) atClass() bool {
	if start := p.tok.start; p.tok.is("abstract") && p.peek().is("class") {
		p.types = true
		p.next()
		p.cut(start, p.tok.start, 0)
	}
	return p.tok.is("class")
}

// class parses a class, and also returns its name. One with syntax that is not known
// here, such as decorators, is a function that stops when it is used. If it has static
// parts, which can do anything when the class is made, it stops at once.
func (p *parser) class() (c Node, name string) {
	if p.try("a class", func() {
		x := &Class{At: p.at()}
		x.Name, x.Extends = p.classHead()
		p.classBody(x)
		x.Constructor.text = Range{Start: int(x.At), End: p.last}
		x.Scope = x.scope()
		p.closures++
		c, name = x, x.Name
	}) {
		return c, name
	}
	p.unread(p.at(), "this class")
	f := &Func{At: p.at(), Class: true, Unread: true, Scope: &Scope{Kept: true}}
	f.Name, _ = p.classHead()
	start := p.tok.start
	p.skipBalancedAt("{")
	f.text = Range{Start: int(f.At), End: p.last}
	f.stops(p.unsupported(f.At, "a class"))
	f.callsItself()
	p.closures++
	if strings.Contains(p.src[start:p.last], "static") {
		return &Unsupported{f.At, "a class"}, ""
	}
	return f, f.Name
}

// classHead parses `class Name<T> extends X<T> implements Y`.
func (p *parser) classHead() (name string, extends Node) {
	p.expect("class")
	if p.tok.kind == tokName && !p.tok.is("extends") && !p.tok.is("implements") {
		name = p.name()
	}
	if p.tok.is("<") {
		p.skipTypeBrackets()
	}
	if p.eat("extends") {
		extends = p.postfix(p.primary())
		if p.atAngle() {
			p.skipTypeBrackets()
		}
	}
	if start := p.tok.start; p.eat("implements") {
		p.types = true
		p.skipTypeList()
		p.cut(start, p.last, 0)
	}
	return name, extends
}

func (p *parser) classBody(c *Class) {
	defer func(generator, async bool) { p.generator, p.async = generator, async }(p.generator, p.async)
	open := p.tok
	p.expect("{")
	for !p.closes(open, "}") {
		if p.eat(";") {
			continue
		}
		p.generator, p.async = false, false
		p.classMember(c)
	}
	if c.Constructor == nil {
		c.Constructor = &Func{At: c.At, Name: c.Name, Class: true, Strict: true, Scope: &Scope{}, Simple: true}
	}
}

// scope has the name of a class, and its private names.
func (c *Class) scope() *Scope {
	s := &Scope{Kept: true}
	if c.Name != "" {
		s.add(c.Name)
	}
	for _, d := range c.Members {
		if d.Private {
			s.add(d.Name)
		}
	}
	return s
}

// callsItself lets a function expression know its own name.
func (f *Func) callsItself() {
	if f.Name != "" {
		f.Self = &Scope{Names: []string{f.Name}, Kept: true}
	}
}

// memberWords are TypeScript's words before a part of a class.
var memberWords = []string{"abstract", "declare", "override", "private", "protected", "public", "readonly"}

// classMember parses one part of a class. It leaves out what has only types.
func (p *parser) classMember(c *Class) {
	defer p.leave(p.enter(4))
	m := ClassMember{At: p.at()}
	typeOnly := false
words:
	for p.tok.kind == tokName {
		next := p.peek()
		named := next.kind == tokName || next.kind == tokString || next.kind == tokNumber || next.is("[") || next.is("#") || next.is("*")
		switch {
		case p.tok.is("static") && !m.Static && (named || next.is("{")):
			m.Static = true
		case slices.Contains(memberWords, p.tok.text) && named && !next.newline:
			p.types = true
			typeOnly = typeOnly || p.tok.is("abstract") || p.tok.is("declare")
			if p.tok.start == int(m.At) {
				p.cut(p.tok.start, p.tok.end, ';')
			} else {
				p.cut(p.tok.start, p.tok.end, 0)
			}
		case p.tok.is("accessor") && named && !next.newline:
			p.unexpected()
		default:
			break words
		}
		p.next()
	}
	if m.Static && p.tok.is("{") {
		f, around := &Func{At: p.at(), Method: true}, p.begin()
		p.body(f, false)
		p.end(f, around)
		f.Strict = true
		m.Block, m.Value = true, f
		c.Members = append(c.Members, m)
		return
	}
	f := &Func{At: m.At, Method: true, text: Range{Start: p.tok.start}}
	what := ""
	if next := p.peek(); next.kind == tokName || next.kind == tokString || next.kind == tokNumber || next.is("[") || next.is("#") {
		m.Getter, m.Setter = p.tok.is("get"), p.tok.is("set")
		f.Async = p.tok.is("async") && !next.newline
	} else if next.is("*") {
		f.Async = p.tok.is("async") && !next.newline
	}
	if m.Getter || m.Setter || f.Async {
		what = p.tok.text
		p.next()
	}
	generator := p.eat("*")
	if p.tok.is("[") && p.indexSignature() {
		p.cut(int(m.At), p.last, ';')
		return
	}
	if p.tok.is("#") {
		m.Private, m.Name = true, p.memberName()
	} else {
		m.Number = p.tok.kind == tokNumber
		m.Prop.Name, m.Computed = p.propertyName()
	}
	p.eatType("?")
	p.eatType("!")
	named := func(name string) bool { return m.Name == name && m.Computed == nil }
	if !p.tok.is("(") && !p.tok.is("<") {
		if what != "" || generator || named("constructor") || m.Static && named("prototype") || m.Name == "#constructor" {
			p.unexpected()
		}
		p.typeAnnotation()
		m.Field = true
		if p.eat("=") {
			around := p.begin()
			f.At, f.Strict = p.at(), true
			f.Result = p.assignment()
			p.end(f, around)
			if m.Computed == nil {
				giveName(f.Result, m.Name, !m.Private)
			}
			m.Value = f
		}
		p.semicolon()
		if typeOnly {
			p.cut(int(m.At), p.last, ';')
		} else {
			c.Members = append(c.Members, m)
		}
		return
	}
	constructor := named("constructor") && !m.Static
	if constructor && (what != "" || generator || c.Constructor != nil && !typeOnly) || m.Static && named("prototype") || m.Name == "#constructor" {
		p.unexpected()
	}
	p.accessible, p.fields = false, nil
	defer func(outside Node) { p.super = outside }(p.super)
	p.super = nil
	around := p.begin()
	p.signature(f)
	fields := p.fields
	if p.accessible && !p.records {
		p.unexpected() // the parameter would be a property too
	}
	if !p.tok.is("{") { // only its type
		p.types, p.ownArguments = true, around.arguments
		p.semicolon()
		p.cut(int(m.At), p.last, ';')
		return
	}
	start := p.tok.end
	if m.Getter && (len(f.Params) > 0 || f.Rest != nil) || m.Setter && (len(f.Params) != 1 || f.Rest != nil) {
		p.unexpected()
	}
	p.body(f, generator)
	p.end(f, around)
	f.Strict, f.text.End = true, p.last
	if constructor {
		p.setFields(fields, start)
		f.Name, f.Method, f.Class, f.Super = c.Name, false, true, p.super
		c.Constructor = f
		return
	}
	m.Value = f
	if m.Computed == nil {
		f.Given = m.given(m.Name)
	}
	c.Members = append(c.Members, m)
}

// indexSignature moves over TypeScript's `[name: string]: type;`, if that is next.
func (p *parser) indexSignature() bool {
	saved := p.lexer
	p.next()
	p.next()
	is := p.tok.is(":")
	if p.lexer = saved; !is {
		return false
	}
	p.types = true
	p.skipBalanced()
	p.typeAnnotation()
	p.semicolon()
	return true
}

// ---- types ----

// typeAnnotation moves over `: type`.
func (p *parser) typeAnnotation() {
	if start := p.tok.start; p.eat(":") {
		p.skipType()
		p.cutType(start)
	}
}

// typeDeclaration moves over `type X = ...`, `interface X { ... }` and
// `declare ...`; it returns false when the word is an ordinary name.
func (p *parser) typeDeclaration() bool {
	next := p.peek()
	if next.newline || next.kind != tokName {
		return false
	}
	p.types = true
	switch p.tok.text {
	case "type":
		p.next()
		p.name()
		if p.tok.is("<") {
			p.skipTypeBrackets()
		}
		p.expect("=")
		p.skipType()
		p.semicolon()
	case "interface":
		p.next()
		p.name()
		if p.tok.is("<") {
			p.skipTypeBrackets()
		}
		if p.eat("extends") {
			p.skipTypeList()
		}
		p.skipBalancedAt("{")
	case "declare":
		p.next()
		if p.tok.is("global") || p.tok.is("module") || p.tok.is("namespace") {
			for p.tok.kind != tokEOF && !p.tok.is("{") && !p.tok.is(";") {
				p.next()
			}
			if p.tok.is("{") {
				p.skipBalanced()
			}
		} else {
			p.ambient = true
			p.statement()
			p.ambient = false
		}
	}
	return true
}

// atAngle reports whether type arguments start here. Those that start with a function
// type, as in Array<<T>(x: T) => T>, have the token "<<" there.
func (p *parser) atAngle() bool { return p.tok.is("<") || p.tok.is("<<") }

// closeAngle moves over one ">", splitting tokens such as ">>" and ">=".
func (p *parser) closeAngle() bool {
	if p.tok.kind != tokPunct || p.tok.text[0] != '>' {
		return false
	}
	p.pos = p.tok.start + 1
	p.next()
	return true
}

// afterTypes reports whether type arguments in an expression can end in front of the
// current token, by TypeScript's rule. If they can't, "<" and ">" compare.
func (p *parser) afterTypes() bool {
	if p.tok.kind == tokPunct && p.tok.start == p.last && (p.tok.text[0] == '>' || p.tok.text[0] == '=') {
		return false // it was ">>" or ">="
	}
	switch p.tok.kind {
	case tokPunct:
		switch p.tok.text {
		case "(", "`": // f<T>(x) and f<T>`x`
			return true
		case "<", ">", "+", "-":
			return false
		case "[", "{", "!", "~", "++", "--", "#", "@":
			return p.tok.newline
		}
		return true // as in [f<T>, f<U>] and f<T> || g
	case tokName:
		starts := !slices.Contains(reserved, p.tok.text) && precedence[p.tok.text] == 0 ||
			slices.Contains([]string{"class", "delete", "false", "function", "import", "new", "null", "super", "this", "true", "typeof", "void"}, p.tok.text)
		return p.tok.newline || !starts
	}
	return p.tok.newline || p.tok.kind == tokEOF
}

// skipTypeBrackets moves over <T, U extends V = W>.
func (p *parser) skipTypeBrackets() {
	p.types = true
	defer func(start int) { p.cut(start, p.last, 0) }(p.tok.start)
	if !p.atAngle() {
		p.expect("<")
	}
	p.pos = p.tok.start + 1
	p.next()
	for !p.closeAngle() {
		for (p.tok.is("const") || p.tok.is("in") || p.tok.is("out")) && p.peek().kind == tokName {
			p.next()
		}
		p.skipType()
		if p.eat("=") {
			p.skipType()
		}
		if p.tok.kind != tokPunct || p.tok.text[0] != '>' {
			p.expect(",")
		}
	}
}

// skipType moves over a type.
func (p *parser) skipType() {
	defer p.leave(p.enter(1))
	p.types = true
	p.eat("asserts")
	p.eat("|")
	p.eat("&")
	for {
		p.skipTypeOperand()
		if !p.eat("|") && !p.eat("&") {
			break
		}
	}
	if p.tok.is("is") && !p.tok.newline { // x is T
		p.next()
		p.skipType()
	}
	if p.tok.is("extends") && !p.tok.newline { // T extends U ? V : W, or <T extends U>
		p.next()
		p.skipType()
		if p.eat("?") {
			p.skipType()
			p.expect(":")
			p.skipType()
		}
	}
}

// functionType reports whether the "(" that comes next starts the parameters
// of a function type, by TypeScript's rule for it.
func (p *parser) functionType() bool {
	saved := *p
	defer func() { *p = saved }()
	p.next()
	switch {
	case p.tok.is(")") || p.tok.is("..."):
		return true
	case p.tok.kind == tokName && (p.tok.text == "this" || !slices.Contains(reserved, p.tok.text)):
		p.next()
	case (p.tok.is("{") || p.tok.is("[")) && p.try("a pattern", func() { p.pattern() }):
	default:
		return false
	}
	if p.eat(")") {
		return p.tok.is("=>")
	}
	return p.tok.is(":") || p.tok.is(",") || p.tok.is("?") || p.tok.is("=")
}

// skipTypeList moves over types with commas between them.
func (p *parser) skipTypeList() {
	p.skipType()
	for p.eat(",") {
		p.skipType()
	}
}

// plainTypes take no type arguments: in `x as number < 6` the "<" compares.
var plainTypes = []string{"any", "bigint", "boolean", "false", "never", "null", "number", "object", "string", "symbol", "this", "true", "undefined", "unknown", "void"}

func (p *parser) skipTypeOperand() {
	defer p.leave(p.enter(1))
	switch {
	case p.tok.kind == tokString || p.tok.kind == tokNumber:
		p.next()
	case p.eat("-"):
		p.next()
	case p.tok.is("`"): // `a-${type}`
		p.templateParts(false, p.skipType)
	case p.tok.is("("): // (type), or (a: type) => type
		function := p.functionType()
		p.skipBalanced()
		if function {
			p.expect("=>")
			p.skipType()
			return
		}
	case p.tok.is("<"):
		p.skipTypeBrackets()
		p.skipBalancedAt("(")
		p.expect("=>")
		p.skipType()
		return
	case p.tok.is("{") || p.tok.is("["):
		p.skipBalanced()
	case p.tok.kind == tokName:
		word := p.tok.text
		p.next()
		if slices.Contains([]string{"keyof", "unique", "readonly", "infer", "typeof", "new", "abstract"}, word) &&
			!p.tok.newline && (p.tok.kind == tokName || p.tok.is("(") || p.tok.is("[") || p.tok.is("{") || p.tok.is("<")) {
			p.skipTypeOperand()
			break
		}
		if word == "import" {
			p.skipBalancedAt("(")
		}
		plain := slices.Contains(plainTypes, word)
		for p.eat(".") {
			p.name()
			plain = false
		}
		if p.atAngle() && !p.tok.newline && !plain {
			p.skipTypeBrackets()
		}
	default:
		p.unexpected()
	}
	for p.tok.is("[") && !p.tok.newline { // T[], T[K]
		p.skipBalanced()
	}
}
