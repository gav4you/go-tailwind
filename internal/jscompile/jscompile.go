// Package jscompile makes JavaScript that every version of Node can run of TypeScript and of ES
// modules, for the configs and plugins of a project. It takes out the types and makes calls of
// the import and export statements. Everything else stays in its line and column, so that an
// error says the right place without a source map.
package jscompile

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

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

// Compile compiles a file. name is used in errors.
func Compile(name, src string) (*Code, error) {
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
	c := &compiler{src: src}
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
	src    string
	edits  []edit
	froms  []*from
	places []*place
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
	for _, s := range statements {
		remove := func() { c.edit(s.Start, s.End, ";"+blank(c.src[s.Start+1:s.End], false)) }
		switch d := s.Stmts[0].(type) {
		case *jsread.Import:
			remove()
			c.importFrom(d)
		case *jsread.ExportNames:
			remove()
			c.exportNames(d)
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

func (c *compiler) from(name string) (*from, string) {
	for i, f := range c.froms {
		if f.name == name {
			return f, fmt.Sprintf("$%d", i)
		}
	}
	c.places = append(c.places, &place{})
	c.froms = append(c.froms, &from{name: name, place: c.places[len(c.places)-1]})
	return c.froms[len(c.froms)-1], fmt.Sprintf("$%d", len(c.froms)-1)
}

func (c *compiler) importFrom(d *jsread.Import) {
	hasNames := d.Default != "" || d.Namespace != "" || d.Names != nil
	if hasNames && !d.Used {
		return // these are types
	}
	f, at := c.from(d.From)
	if d.Default != "" {
		f.names = append(f.names, d.Default+" = $go4wind.default("+at+")")
	}
	if d.Namespace != "" {
		f.names = append(f.names, d.Namespace+" = $go4wind.all("+at+")")
	}
	for _, n := range d.Names {
		f.names = append(f.names, n.Local+" = "+value(at, n.Name))
	}
}

func value(module, name string) string {
	switch name {
	case "module.exports": // of import x = require("y")
		return module
	case "default":
		return "$go4wind.default(" + module + ")"
	}
	return module + "[" + jsread.Quote(name) + "]"
}

func (c *compiler) exportNames(d *jsread.ExportNames) {
	at := ""
	var f *from
	if d.From != "" {
		f, at = c.from(d.From)
	}
	for _, n := range d.Names {
		switch {
		case at == "":
			c.export(n.Local, n.Name)
		case n.Name != "*":
			f.exports = append(f.exports, export{n.Local, value(at, n.Name)})
		case n.Local != "*":
			f.modules = append(f.modules, export{n.Local, "$go4wind.all(" + at + ")"})
		default:
			f.star = at
		}
	}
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
	b.WriteString("]);")
	if c.hasDefault {
		b.WriteString("let $d;")
	}
	for i, f := range c.froms {
		fmt.Fprintf(&b, "const $%d = $go4wind.require(%s);", i, jsread.Quote(f.name))
		if len(f.names) == 0 {
			continue
		}
		var names []string
		for _, set := range f.names {
			name, _, _ := strings.Cut(set, " ")
			names = append(names, name)
		}
		// Files that import each other can get a value only when the other one has run
		fmt.Fprintf(&b, "let %s;$go4wind.names($%d, () => { %s });", strings.Join(names, ", "), i, strings.Join(f.names, "; "))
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
