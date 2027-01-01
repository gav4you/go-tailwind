// Package jsread parses the JavaScript and TypeScript that config files are
// written in. It does not run anything: it returns a syntax tree. TypeScript
// types are read over and left out. Syntax a config has no use for (decorators,
// async generators, ...) is parsed far enough to go on after it and kept as an
// Unsupported node, so whoever walks the tree can say what and where it is.
package jsread

import (
	"fmt"
	"maps"
	"slices"
)

// Error is a syntax error.
type Error struct {
	File      string
	Line, Col int
	Msg       string
}

func (e *Error) Error() string { return fmt.Sprintf("%s:%d:%d: %s", e.File, e.Line, e.Col, e.Msg) }

// Node is an expression.
type Node interface{ Offset() int }

// At is a byte offset in the source.
type At int

// Offset returns the offset where the node starts.
func (a At) Offset() int { return int(a) }

// Null is the value of the literal null.
type Null struct{}

// BigInt is the value of a literal such as 10n: its digits.
type BigInt string

// PluginName is an entry of plugins in a JavaScript config that is text. Tailwind
// passes over it. In a JSON config, a string there is the name of a Go plugin.
type PluginName string

// PluginPromise is what to say about an entry of plugins that is a promise. Tailwind 3 passes
// over it, and for Tailwind 4 it is a mistake.
const PluginPromise = "One of the plugins in your Tailwind CSS configuration is a promise, for which Tailwind doesn't wait. " +
	"If it comes from import(), use require() in its place."

// Scope has the names that a piece of code declares for itself, each of them once.
type Scope struct {
	Names []string
	// Those from Late up to Early are of let, const and class: they have no value before that
	// statement ran.
	Late, Early int
	// First are the functions and imports, which give their names a value before all else runs.
	First []Stmt
	// Kept is set if something can use the names when the code has come to its end: a function
	// or a class in it, or the object arguments.
	Kept bool
	// Sloppy is the same Scope for code that is not in strict mode, if there it has more names:
	// Hoisted of a Func.
	Sloppy *Scope
	index  map[string]int // where the names are, once somebody has asked for one of many
}

// manyNames is from how many names on a Scope has an index.
const manyNames = 9

// Find is where a name is in the Scope, or -1.
func (s *Scope) Find(name string) int {
	if s.index != nil {
		if i, ok := s.index[name]; ok {
			return i
		}
		return -1
	}
	return slices.Index(s.Names, name)
}

// add gives the Scope a name, if it has not got it, and returns where it is.
func (s *Scope) add(name string) int {
	i := s.Find(name)
	if i >= 0 {
		return i
	}
	i, s.Names = len(s.Names), append(s.Names, name)
	switch {
	case s.index != nil:
		s.index[name] = i
	case len(s.Names) >= manyNames:
		s.index = make(map[string]int, len(s.Names))
		for i, name := range s.Names {
			s.index[name] = i
		}
	}
	return i
}

// With is the Scope with some more names that it lacks. The others stay where they are.
func (s *Scope) With(names ...string) *Scope {
	more := *s
	more.Names, more.index = slices.Clone(s.Names), maps.Clone(s.index)
	for _, name := range names {
		more.add(name)
	}
	return &more
}

// Body is a list of statements. Stmts is nil if there is none, as for an If without else. Scope is
// nil if they declare nothing.
type Body struct {
	Stmts []Stmt
	Scope *Scope
}

type (
	// Ident is a name. No is a number that nothing else has in the file, from 1 on, for who runs
	// the code and wants to keep something for each name.
	Ident struct {
		At
		Name string
		No   int32
	}
	// This is the word this.
	This struct{ At }
	// Super is the word super in super(x), super.x and super[x].
	Super struct{ At }
	// NewTarget is new.target.
	NewTarget struct{ At }
	// Private is the name in `#x in y`. In y.#x it is the Name of a Member.
	Private struct {
		At
		Name string // begins with #
	}
	// Literal is a string, float64, bool, BigInt or Null.
	Literal struct {
		At
		Value any
	}
	// Regexp is a regular expression literal.
	Regexp struct {
		At
		Source, Flags string
	}
	// Template is `a${x}b`: Exprs sit between Strings.
	Template struct {
		At
		Strings []string
		Exprs   []Node
	}
	// TemplateStrings are the strings of a template with a function before it: f`a${x}b` is a
	// Call of f with them and x. Raw has them as they are in the file. Bad tells for each
	// whether there is an escape in it that means nothing, so that there is only the raw one.
	TemplateStrings struct {
		At
		Strings, Raw []string
		Bad          []bool
	}
	// Array is a list; elements can be *Spread, or nil for a hole.
	Array struct {
		At
		Elems []Node
	}
	// Object is an object literal.
	Object struct {
		At
		Props []Prop
	}
	// Spread is ...X in an array, an object or arguments.
	Spread struct {
		At
		X Node
	}
	// Unary is a prefix operator: ! - + ~ typeof void delete.
	Unary struct {
		At
		Op string
		X  Node
	}
	// Binary is an infix operator, && || ?? and the comma included.
	Binary struct {
		At
		Op   string
		L, R Node
	}
	// Cond is Test ? Then : Else.
	Cond struct {
		At
		Test, Then, Else Node
	}
	// Member is X.Name, or X[Index] when Index is set. Name can be a private one: #x.
	Member struct {
		At
		X        Node
		Name     string
		Index    Node
		Optional bool // ?.
	}
	// Call is Fn(Args). No is a number that no other Call has in the file, from 1 on.
	Call struct {
		At
		Fn       Node
		Args     []Node
		Optional bool // ?.()
		No       int32
	}
	// Assign is Target Op Value, Op being "=", "+=", ... Target is an Ident, a Member
	// or, in [a, b] = c, a *Pattern.
	Assign struct {
		At
		Op            string
		Target, Value Node
	}
	// Update is ++X or --X, or with Postfix set X++ or X--.
	Update struct {
		At
		Op      string
		X       Node // an *Ident or a *Member
		Postfix bool
	}
	// New is new Fn(Args).
	New struct {
		At
		Fn   Node
		Args []Node
	}
	// Func is a function, a method or an arrow function. Name is what a
	// function calls itself (methods have none). Result is set instead of Body
	// for an arrow function without a block.
	Func struct {
		At
		Name   string
		Params []*Pattern
		Rest   *Pattern
		Body   Body
		Result Node
		// Scope has the names of the parameters, and those of Body as well if Defaults is not set.
		// Otherwise they are in the Scope of Body.
		Scope *Scope
		Self  *Scope   // for an expression with a Name: that name
		Vars  []string // what the var statements in Body declare
		// Hoisted are the functions in the blocks of Body that the code around the block
		// can use as well. That is so only without strict mode.
		Hoisted   []string
		Defaults  bool // a parameter has an expression: a default value or a computed name
		Simple    bool // the parameters are nothing but different names, the first ones in Scope
		Arguments bool // the word arguments is in it, for its own ones
		Arrow     bool
		Plain     bool // made with the word function, and neither async nor a generator
		Method    bool // a method, getter or setter, which can use super
		Async     bool
		Yields    bool // a generator. The Body of an async one is an Unsupported node
		Class     bool // the constructor of a class. Without one, there is no Body
		Super     Node // the first super() in the constructor of a class, a *Call
		Unread    bool // a class that can't be read, as Body says
		Strict    bool // Body begins with "use strict", or it is in a class
		// Given is the name that a function or class without one of its own gets from where
		// it is, such as f in `const f = () => {}`. If it is Unsure, a loader that compiles
		// the file can take it away: it makes this.a = () => {} of a field of a class.
		Given  string
		Unsure bool
		text   Range
	}
	// Class is `class Name extends Extends { ... }`.
	Class struct {
		At
		Name        string
		Extends     Node // nil without
		Constructor *Func
		Members     []ClassMember // without the constructor
		Scope       *Scope        // Name, if there is one, and the private names
	}
	// Yield is `yield X` in a generator, or `yield* X` with All set. X can be nil.
	Yield struct {
		At
		X   Node
		All bool
	}
	// Unsupported is syntax that is only read over.
	Unsupported struct {
		At
		What string
	}
)

// giveName gives x a name if it is a function or a class without one of its own.
func giveName(x Node, name string, unsure bool) {
	if c, ok := x.(*Class); ok {
		x = c.Constructor
	}
	if f, ok := x.(*Func); ok && f.Name == "" {
		f.Given, f.Unsure = name, unsure
	}
}

// Named is x with a name that is known only now, such as that of the property [a + b]. It
// returns x itself if that is no function or class, or has a name of its own.
func Named(x Node, name string) Node {
	switch old := x.(type) {
	case *Class:
		c := *old
		c.Constructor = Named(old.Constructor, name).(*Func)
		return &c
	case *Func:
		if old.Name == "" {
			f := *old
			f.Given = name
			return &f
		}
	}
	return x
}

// stops makes a function that ends when it is called.
func (f *Func) stops(body []Stmt) { f.Body, f.Result, f.Plain = Body{Stmts: body}, nil, false }

// Prop is a property of an object literal: Name or Computed is the key. With
// Spread set there is neither. With Getter or Setter set, Value is the function in
// { get name() {} } or { set name(x) {} }. With Proto set, Value is the prototype: { __proto__: x }.
type Prop struct {
	Name     string
	Computed Node // the name, in brackets or a number
	Number   bool
	Value    Node
	Default  Node // in { a = 1 }, which can only be the left side of an assignment
	Spread   bool
	Getter   bool
	Setter   bool
	Proto    bool
}

// given is the name that the function gets which is the value of a property.
func (p *Prop) given(name string) string {
	switch {
	case p.Getter:
		return "get " + name
	case p.Setter:
		return "set " + name
	}
	return name
}

// Function is Value for a property whose name is known only now.
func (p *Prop) Function(name string) Node { return Named(p.Value, p.given(name)) }

// FieldNamed is Value for a field of a class whose name is known only now.
func (d *ClassMember) FieldNamed(name string) Node {
	f, ok := d.Value.(*Func)
	if !ok {
		return d.Value
	}
	named := *f
	named.Result = Named(f.Result, name)
	return &named
}

// ClassMember is a part of a class. Value is the function of a method, a getter or a
// setter. For a field and for static { ... } it is a function that works out the value,
// or nil for a field without one.
type ClassMember struct {
	At
	Prop
	Static  bool
	Private bool // Name begins with #
	Field   bool
	Block   bool // static { ... }
}

// Pattern is what a value is bound to: a name, { a, b: c = 1, ...rest } or
// [a, , b]. No is for a name what it is for an Ident. Where the pattern declares the name, in a
// parameter and with let, const and catch, that is the one at Index in the Scope.
type Pattern struct {
	At
	Name    string
	No      int32
	Index   int32
	Member  *Member       // in an assignment, a property that gets the value
	Props   []PatternProp // object pattern
	Elems   []*Pattern    // array pattern, nil for a hole
	Rest    *Pattern
	Kind    PatternKind
	Default Node // the value for undefined
}

// Names returns the names that p binds. p can be nil.
func (p *Pattern) Names() []string {
	if p == nil {
		return nil
	}
	switch p.Kind {
	case NamePattern:
		return []string{p.Name}
	case MemberPattern:
		return nil
	}
	var out []string
	for _, prop := range p.Props {
		out = append(out, prop.Target.Names()...)
	}
	for _, e := range p.Elems {
		out = append(out, e.Names()...)
	}
	return append(out, p.Rest.Names()...)
}

// PatternKind says which form a Pattern has.
type PatternKind int

// The forms of a Pattern.
const (
	NamePattern PatternKind = iota
	MemberPattern
	ObjectPattern
	ArrayPattern
)

// PatternProp is one property of an object pattern.
type PatternProp struct {
	Name     string
	Computed Node
	Target   *Pattern
}

// Stmt is a statement.
type Stmt interface{ Offset() int }

type (
	// VarDecl is one variable of a const, let or var statement (Kind).
	VarDecl struct {
		At
		Kind   string
		Target *Pattern
		Init   Node
		Export bool
	}
	// FuncDecl is a function declaration.
	FuncDecl struct {
		At
		Func    *Func
		Index   int // where its name is in the Scope
		Export  bool
		Hoisted bool // see Hoisted of Func
	}
	// ExprStmt is an expression on its own.
	ExprStmt struct {
		At
		X Node
	}
	// If is an if statement.
	If struct {
		At
		Test       Node
		Then, Else Body
	}
	// Loop is for (Init; Test; Step), while (Test) or, with Do set, do ... while
	// (Test). Test and Step can be nil.
	Loop struct {
		At
		Init       []Stmt
		Scope      *Scope // what Init declares with let and const, nil for nothing
		Test, Step Node
		Body       Body
		Do         bool
		Labels     []int // of the Labeled around it, for Continue
	}
	// ForOf is for (Kind Target of X), or with Keys set for (Kind Target in X).
	ForOf struct {
		At
		Kind   string // const, let or var, or empty for a variable that is there
		Target *Pattern
		Scope  *Scope // what Target declares with let and const, nil for the others
		X      Node
		Keys   bool
		Body   Body
		Labels []int // as in Loop
	}
	// Switch is a switch statement.
	Switch struct {
		At
		X     Node
		Cases []Case
		Scope *Scope // what all Cases declare, nil for nothing
	}
	// Labeled is name: Body. Label is a number that nothing else in the file has.
	Labeled struct {
		At
		Label int
		Body  Body
	}
	// Break ends the loop or switch around it, or if Label is not 0 the Labeled with that
	// number.
	Break struct {
		At
		Label int
	}
	// Continue goes on with the next run of the loop around it, or if Label is not 0 of the
	// one with that number among its Labels.
	Continue struct {
		At
		Label int
	}
	// Throw is a throw statement.
	Throw struct {
		At
		X Node
	}
	// Try is a try statement. Param is nil when catch does not name the error, and so is Scope,
	// which has its names.
	Try struct {
		At
		Body    Body
		Param   *Pattern
		Scope   *Scope
		Catch   Body
		Finally Body
	}
	// Block is { ... }.
	Block struct {
		At
		Body Body
	}
	// Return is a return statement; X can be nil.
	Return struct {
		At
		X Node
	}
	// Import is an import declaration, or `import x = require("from")`.
	Import struct {
		At
		Source
		Default     string
		Namespace   string
		Names       []ImportName
		Used        bool // the code uses one of these names, and not only as a type
		UsedEarlier bool // the code before the first import does. Only ParseSource says so
		Types       bool // it also names types: `import { type a } from`
		Requires    bool // it is `import x = require("from")`
	}
	// ExportDefault is `export default X` or `export = X`.
	ExportDefault struct {
		At
		X Node
	}
	// ExportNames is `export { a as b }`, from another module when From is
	// set. A single name "*" exports everything.
	ExportNames struct {
		At
		Source
		Names []ImportName
		Types bool // see Import
	}
	// Source is the file that a statement names.
	Source struct {
		From  string
		With  bool  // it has attributes, as in `with { type: 'json' }`
		Place Range // of the name, with its quotes, up to the end of the statement
	}
)

// SourceOf returns the file that a statement names, or nil.
func SourceOf(s Stmt) *Source {
	switch d := s.(type) {
	case *Import:
		return &d.Source
	case *ExportNames:
		if d.From != "" {
			return &d.Source
		}
	}
	return nil
}

// OnlyRuns reports whether a statement has no names, as in import "x". It is there to run x.
func (d *Import) OnlyRuns() bool { return d.Default == "" && d.Namespace == "" && d.Names == nil }

// Locals are the names that an import declares.
func (d *Import) Locals() (names []string) {
	for _, name := range []string{d.Default, d.Namespace} {
		if name != "" {
			names = append(names, name)
		}
	}
	for _, n := range d.Names {
		names = append(names, n.Local)
	}
	return names
}

// Case is one case of a switch statement. Test is nil for default.
type Case struct {
	Test Node
	Body []Stmt
}

// ImportName is `Name as Local`.
type ImportName struct{ Name, Local string }

// File is a parsed file.
type File struct {
	Name    string
	Body    []Stmt
	Scope   *Scope
	Numbers int      // the No of each name in the file is below it
	Calls   int      // and the No of each Call is below this
	Vars    []string // what its var statements declare, also those in loops and blocks
	Hoisted []string // as that of a Func
	Types   bool     // it has syntax that only TypeScript has
	Modules bool     // it has import or export statements, or import.meta
	Strict  bool     // it begins with "use strict"
	src     string
}

// Text is the text of a function in the file. For the constructor of a class it is that of
// the class.
func (f *File) Text(fn *Func) string { return f.src[fn.text.Start:fn.text.End] }

// Layout is where the parts of a file are in its text, for a program that
// changes it.
type Layout struct {
	// Stmts are the statements of the file, types included.
	Stmts []StmtRange
	// Exprs has the expressions that a comma or a bracket ends: the values of
	// variables and properties, the items of lists, arguments, what a file
	// exports.
	Exprs map[Node]Range
	// Names has the names in the file by where they are, except those of
	// properties: variables where they are declared and used, keywords and types.
	Names map[int]string
}

// Range is the part of a file from byte Start to End.
type Range struct {
	Start, End int
	// Prop is where the property starts that has the expression as its value: at
	// its name, or at the dots of { ...a }.
	Prop int
	// Key is the name before the value of a property when Start is that of the
	// name, because no colon comes between them: { a } and { a() {} }.
	Key string
}

// StmtRange is a statement with its semicolon. Stmts has a VarDecl for each
// variable of `const a = 1, b = 2`, and is empty for a type.
type StmtRange struct {
	Start, End int
	Stmts      []Stmt
}

// Position returns the line and column (from 1) of an offset.
func (f *File) Position(offset int) (line, col int) { return position(f.src, offset) }

func position(src string, offset int) (line, col int) {
	line, col = 1, 1
	if offset > len(src) {
		offset = len(src)
	}
	for _, c := range src[:offset] {
		if c == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
	}
	return line, col
}
