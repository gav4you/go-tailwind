// Package jscompile makes JavaScript that every version of Node can run of TypeScript and of ES
// modules, for the configs and plugins of a project. It takes out the types and makes calls of
// the import and export statements. Everything else stays in its line and column, so that an
// error says the right place without a source map.
//
// A file runs what it imports when the one of Tailwind's loader does, see tailwind/jsimport.go.
package jscompile

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
)

// Code is a compiled file. It is the body of a function with the parameters exports, require,
// module, __filename and __dirname, and with one more, $go4wind, that has the functions that
// run.cjs gives it.
type Code struct {
	Text  string `json:"text"`
	Shift int    `json:"shift"` // how many characters are before the file's own on its first line
	Async bool   `json:"async"` // it waits for something, so its function must be async
	ES    bool   `json:"es"`    // it was an ES module
}

// Compile compiles a file, for the loader of Tailwind 4 or for that of Tailwind 3. name is used in
// errors, and tells whether it is in TypeScript.
func Compile(name, src string, v4 bool) (*Code, error) {
	src = strings.TrimPrefix(src, "\ufeff")
	if strings.HasPrefix(src, "#!") {
		src = "//" + src[2:] // as long as before
	}
	file, source, err := jsread.ParseSource(name, src)
	if err != nil {
		return nil, err
	}
	if source.Unread != nil {
		line, col := position(src, source.Unread.Offset())
		return nil, &jsread.Error{File: name, Line: line, Col: col, Msg: "go4wind can't compile " + source.Unread.What}
	}
	c := &compiler{src: src, v4: v4, inPlace: !v4 && len(source.Metas) == 0, isTypeScript: jsmodule.IsTypeScript(name)}
	for _, cut := range source.Cuts {
		text := blank(src[cut.Start:cut.End], cut.OneLine)
		if cut.Mark != 0 {
			text = string(cut.Mark) + text[1:]
		}
		c.edit(cut.Start, cut.End, text)
	}
	for _, insert := range source.Inserts {
		c.edit(insert.At, insert.End, insert.Code+lines(src[insert.At:insert.End]))
	}
	code := &Code{Async: source.Awaits, ES: file.Modules}
	before, after := "\"use strict\";", ""
	if file.Modules {
		for _, meta := range source.Metas {
			c.edit(meta.Start, meta.End, "$go4wind.meta"+lines(src[meta.Start:meta.End]))
		}
		c.modules(source.Modules)
		// The file may have names of its own that the function has too, most often __dirname
		before += "{" + c.start()
		after = "\n}"
	}
	for _, i := range source.Imports {
		c.edit(i.Start, i.End, "$go4wind.import")
	}
	code.Shift = utf8.RuneCountInString(before)
	code.Text = before + c.text() + after
	return code, nil
}

type compiler struct {
	src          string
	v4           bool
	inPlace      bool // what the file imports runs where the statement is, as Sucrase has it. Babel puts that first
	isTypeScript bool
	edits        []edit
	froms        []*from
	places       []*place
	// hasDefault says that the file exports a value without a name, which is $d.
	hasDefault bool
}

type edit struct {
	start, end int
	text       string
}

// from is a module that the file imports.
type from struct {
	*place
	name  string
	at    string   // what it exports, in the compiled file
	names []string // code that sets names, such as `a = $1.a`
}

// place is for the order of the exports, which some configs depend on: that of the export
// statements. What comes from another module has the place of the first statement for that.
type place struct {
	exports, modules []export // modules are those of export * as
	star             string   // a module of which all is passed on
}

type export struct{ name, value string }

func (c *compiler) export(name, value string) {
	c.places = append(c.places, &place{exports: []export{{name, value}}})
}

func (c *compiler) edit(start, end int, text string) {
	c.edits = append(c.edits, edit{start, end, text})
}

// text applies the edits. What is inside of another edit is a part of it.
func (c *compiler) text() string {
	slices.SortStableFunc(c.edits, func(a, b edit) int {
		isInsert := func(e edit) int { return min(e.end-e.start, 1) }
		return cmp.Or(cmp.Compare(a.start, b.start), cmp.Compare(isInsert(a), isInsert(b)), cmp.Compare(b.end, a.end))
	})
	var b strings.Builder
	at := 0
	for _, e := range c.edits {
		if e.start < at {
			continue
		}
		b.WriteString(c.src[at:e.start])
		b.WriteString(e.text)
		at = e.end
	}
	b.WriteString(c.src[at:])
	return b.String()
}

// modules takes the import and export statements out of the file.
func (c *compiler) modules(statements []jsread.ModuleStatement) {
	needed := map[string]bool{} // there is more of this file than names that nothing uses
	for _, s := range statements {
		switch d := s.Stmts[0].(type) {
		case *jsread.Import:
			needed[d.From] = needed[d.From] || !d.Requires && (isUsed(d) || len(d.Locals()) == 0)
		case *jsread.ExportNames:
			needed[d.From] = needed[d.From] || len(d.Names) > 0
		}
	}
	for _, s := range statements {
		// replace puts a call in the place of the statement
		replace := func(call string) {
			old := c.src[s.Start:s.End]
			c.edit(s.Start, s.End, call+";"+blank(old[min(len(call)+1, len(old)):], false)+lines(old[:min(len(call)+1, len(old))]))
		}
		from := func(name string) *from {
			f, isNew := c.from(name)
			if isNew && c.inPlace {
				replace(fmt.Sprintf("$r[%d]()", len(c.froms)-1))
			} else {
				replace("")
			}
			return f
		}
		switch d := s.Stmts[0].(type) {
		case *jsread.Import:
			switch {
			case d.Requires && (isUsed(d) || c.isOldBabel()):
				replace("const " + d.Names[0].Local + " = require(" + jsread.Quote(d.From) + ")")
			case d.Requires || c.leavesOut(d, needed[d.From]):
				replace("")
			default:
				from(d.From).imports(d)
			}
		case *jsread.ExportNames:
			switch {
			case d.From == "":
				replace("")
				for _, n := range d.Names {
					c.export(n.Local, n.Name)
				}
			case !c.leavesOut(d, needed[d.From]):
				from(d.From).passesOn(d)
			default:
				replace("")
			}
		case *jsread.ExportDefault:
			if s.InnerEnd == 0 { // a function or a class with a name
				c.edit(s.Start, s.Inner, blank(c.src[s.Start:s.Inner], false))
				c.export("default", d.X.(*jsread.Ident).Name)
				continue
			}
			// A function without a name gets the name default from this, which is as long as
			// `export default ` or shorter
			const set = "$d={default:"
			before := c.src[s.Start:s.Inner]
			c.edit(s.Start, s.Inner, set+strings.Repeat(" ", max(0, len(before)-len(set)-len(lines(before))))+lines(before))
			c.edit(s.InnerEnd, s.InnerEnd, "}.default;")
			c.export("default", "$d")
			c.hasDefault = true
		default:
			c.edit(s.Start, s.Inner, blank(c.src[s.Start:s.Inner], false))
			for _, st := range s.Stmts {
				switch d := st.(type) {
				case *jsread.VarDecl:
					for _, name := range d.Target.Names() {
						c.export(name, name)
					}
				case *jsread.FuncDecl:
					c.export(d.Func.Name, d.Func.Name)
				}
			}
		}
	}
}

// isOldBabel reports whether it is the Babel in Tailwind 3's loader, which gets what Sucrase
// does not know.
func (c *compiler) isOldBabel() bool { return !c.v4 && !c.inPlace }

// leavesOut reports whether the compiler of Tailwind's loader leaves out a statement, because it
// takes what that names for types. isNeeded says whether any statement for the same file needs it.
func (c *compiler) leavesOut(s jsread.Stmt, isNeeded bool) bool {
	switch d := s.(type) {
	case *jsread.Import:
		isEmpty := len(d.Locals()) == 0 // import {} from, or import { type a } from
		switch {
		case d.OnlyRuns():
			return false
		case c.inPlace:
			return isEmpty || !isNeeded
		case isEmpty:
			return d.Types
		}
		return !isUsed(d) && c.isTypeScript
	case *jsread.ExportNames:
		if !c.inPlace {
			return len(d.Names) == 0 && d.Types
		}
	}
	return !isNeeded
}

func isUsed(d *jsread.Import) bool { return d.Used || d.UsedEarlier }

func (c *compiler) from(name string) (f *from, isNew bool) {
	for _, f := range c.froms {
		if f.name == name {
			return f, false
		}
	}
	f = &from{name: name, at: fmt.Sprintf("$%d", len(c.froms)), place: &place{}}
	c.places, c.froms = append(c.places, f.place), append(c.froms, f)
	return f, true
}

// imports adds the names of an import statement.
func (f *from) imports(d *jsread.Import) {
	if d.Default != "" {
		f.names = append(f.names, d.Default+" = $go4wind.default("+f.at+")")
	}
	if d.Namespace != "" {
		f.names = append(f.names, d.Namespace+" = $go4wind.all("+f.at+")")
	}
	for _, n := range d.Names {
		f.names = append(f.names, n.Local+" = "+value(f.at, n.Name))
	}
}

// passesOn adds the names of `export ... from`.
func (f *from) passesOn(d *jsread.ExportNames) {
	for _, n := range d.Names {
		switch {
		case n.Name != "*":
			f.exports = append(f.exports, export{n.Local, value(f.at, n.Name)})
		case n.Local != "*":
			f.modules = append(f.modules, export{n.Local, "$go4wind.all(" + f.at + ")"})
		default:
			f.star = f.at
		}
	}
}

func value(module, name string) string {
	switch name {
	case "default":
		return "$go4wind.default(" + module + ")"
	}
	return module + "[" + jsread.Quote(name) + "]"
}

// start is what comes before the code of the file: its exports, which are there before their
// values for files that import each other, and then its imports.
func (c *compiler) start() string {
	var b strings.Builder
	b.WriteString("$go4wind.exports([")
	for _, p := range c.places {
		for _, e := range append(p.exports, p.modules...) {
			fmt.Fprintf(&b, "[%s, () => %s], ", jsread.Quote(e.name), e.value)
		}
		if p.star != "" {
			fmt.Fprintf(&b, "() => %s, ", p.star)
		}
	}
	if b.WriteString("]"); !c.inPlace {
		b.WriteString(", true") // Babel stops at an export that the file doesn't have
	}
	b.WriteString(");")
	if c.hasDefault {
		b.WriteString("let $d;")
	}
	var runs []string // what each file is for
	for _, f := range c.froms {
		run := fmt.Sprintf("%s = $go4wind.require(%s);", f.at, jsread.Quote(f.name))
		names := []string{f.at}
		for _, set := range f.names {
			name, _, _ := strings.Cut(set, " ")
			names = append(names, name)
		}
		if len(f.names) > 0 {
			// Files that import each other can get a value only when the other one has run
			run += fmt.Sprintf("$go4wind.names(() => { %s });", strings.Join(f.names, "; "))
		}
		fmt.Fprintf(&b, "let %s;", strings.Join(names, ", "))
		runs = append(runs, run)
	}
	switch {
	case !c.inPlace:
		b.WriteString(strings.Join(runs, ""))
	case len(runs) > 0:
		fmt.Fprintf(&b, "const $r = [() => { %s }];", strings.Join(runs, " }, () => { "))
	}
	return b.String()
}

// blank is a text with spaces for all characters but line breaks. Without them, a break is a
// space too.
func blank(s string, oneLine bool) string {
	return strings.Map(func(r rune) rune {
		if isLineBreak(r) && !oneLine {
			return r
		}
		return ' '
	}, s)
}

// lines are the line breaks in a text.
func lines(s string) string {
	return strings.Map(func(r rune) rune {
		if isLineBreak(r) {
			return r
		}
		return -1
	}, s)
}

func isLineBreak(r rune) bool { return r == '\n' || r == '\r' || r == 0x2028 || r == 0x2029 }

func position(src string, offset int) (line, col int) {
	before := src[:offset]
	start := strings.LastIndexByte(before, '\n') + 1
	return strings.Count(before, "\n") + 1, utf8.RuneCountInString(before[start:]) + 1
}
