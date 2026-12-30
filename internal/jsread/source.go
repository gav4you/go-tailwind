package jsread

import (
	"encoding/json"
	"slices"
)

// Record is what a compiler has to know of a file that the tree doesn't say: where the syntax
// of TypeScript and of ES modules is.
type Record struct {
	Cuts    []Cut
	Inserts []Insert // in the order in which they were found
	Modules []ModuleStatement
	Metas   []Range // import.meta
	Imports []Range // the word import of import(...)
	Awaits  bool    // there is an await outside of all functions

	// Unread is set for syntax that has more than types, and that this package only reads
	// over: namespaces and what it doesn't know in a class.
	Unread *Unsupported
}

// Cut is a part of a file that has no value: a type, or a word such as private.
type Cut struct {
	Start, End int
	// Mark is 0, or a semicolon that has to come in its place, because without the type the
	// lines before and after would be one statement.
	Mark    byte
	OneLine bool // there can be no line break in its place
}

// Insert is code that TypeScript has at a place, in the place of the source up to End.
type Insert struct {
	At, End int
	Code    string
}

// ModuleStatement is a statement with import or export. Stmts has what it declares, and
// otherwise the Import, ExportNames or ExportDefault.
type ModuleStatement struct {
	Start, End int
	Stmts      []Stmt
	// The declaration or expression that is exported, if there is one. InnerEnd is 0 for a
	// declaration, which can stay as it is.
	Inner, InnerEnd int
}

// ParseSource is Parse for a compiler.
func ParseSource(name, src string) (*File, *Record, error) { return parse(name, src, nil, true) }

func (p *parser) cut(start, end int, mark byte) {
	if p.records && end > start {
		p.source.Cuts = append(p.source.Cuts, Cut{Start: start, End: end, Mark: mark})
	}
}

// cutType cuts a type that ends before the current token. A bracket on the next line begins a
// statement then, and would go on with the one before without the type.
func (p *parser) cutType(start int) {
	var mark byte
	if p.tok.newline && (p.tok.is("(") || p.tok.is("[") || p.tok.is("`")) {
		mark = ';'
	}
	p.cut(start, p.last, mark)
}

// eatType moves over a character that only TypeScript has, if it comes next.
func (p *parser) eatType(text string) {
	if start := p.tok.start; p.eat(text) {
		p.types = true
		p.cut(start, p.last, 0)
	}
}

func (p *parser) insert(at, end int, code string) {
	if p.records {
		p.source.Inserts = append(p.source.Inserts, Insert{at, end, code})
	}
}

func (p *parser) recordModule(at At, inner, innerEnd int, stmts ...Stmt) {
	if p.records {
		p.source.Modules = append(p.source.Modules, ModuleStatement{int(at), p.last, stmts, inner, innerEnd})
	}
}

func (p *parser) unread(at At, what string) {
	if p.records && !p.ambient && p.source.Unread == nil {
		p.source.Unread = &Unsupported{at, what}
	}
}

// setFields gives the instance the parameters of its constructor that are properties too, as in
// constructor(private name: string). body is where the code of the constructor begins.
func (p *parser) setFields(names []string, body int) {
	for _, name := range names {
		if p.super != nil {
			p.insert(p.superEnd, p.superEnd, ", this."+name+" = "+name)
		} else {
			p.insert(body, body, " this."+name+" = "+name+";")
		}
	}
}

// enum parses `enum X { ... }`. Who asked for the source gets the code for it, and others know
// only that there is one.
func (p *parser) enum(at At, what string) []Stmt {
	if !p.records || p.ambient {
		return p.skipDeclaration(at, what)
	}
	start := p.tok.start
	p.next()
	name, open := p.name(), p.tok
	p.expect("{")
	p.insert(start, open.end, "var "+name+" = ((e) => { let $ = -1;")
	for !p.closes(open, "}") {
		member := p.tok
		key, computed := p.propertyName()
		if computed != nil {
			p.unread(At(member.start), "the name of this member of an enum")
		}
		code := " "
		if member.kind == tokName && !slices.Contains(reserved, key) {
			code = " const " + key + " = "
		}
		if equals := p.tok; p.eat("=") {
			p.insert(member.start, equals.end, code+"$ = (")
			p.assignment()
		} else {
			p.insert(member.start, member.end, code+"$ = ($ + 1")
		}
		end := p.last
		if p.tok.is(",") {
			end = p.tok.end
		}
		p.insert(p.last, end, "); e["+Quote(key)+"] = $; if (typeof $ === 'number') e[$] = "+Quote(key)+";")
		p.comma("}")
	}
	p.insert(p.last-1, p.last, "return e })("+name+" || {});")
	return one(&VarDecl{At: at, Kind: "var", Target: p.namePattern(at, name), Init: &Unsupported{at, "an enum"}})
}

// Quote writes a text as JavaScript has it.
func Quote(s string) string {
	b, _ := json.Marshal(s) // JSON is a part of JavaScript
	return string(b)
}
