package prettiercss

import (
	"slices"
	"strings"
)

// Port of src/document: what is to be printed, with the places where a line may break, and
// the printer that decides where one does.

// A doc is a string, a list of docs, or a command. nil is nothing.
type doc = any

type list = []doc

type command struct {
	kind     kind
	contents doc
	parts    list // of a fill: contents, and in between what separates them
	breaks   bool // of a group: it breaks also if it would fit
}

type kind uint8

const (
	groupDoc kind = iota
	indentDoc
	dedentDoc // align(-1)
	fillDoc   // as much on each line as fits
	lineSuffixDoc
	lineDoc     // a space, or a new line if the group breaks
	softlineDoc // nothing, or a new line if the group breaks
	hardlineDoc // hardlineWithoutBreakParent
	literallineDoc
	lineSuffixBoundaryDoc
	breakParentDoc
)

var (
	line               = &command{kind: lineDoc}
	softline           = &command{kind: softlineDoc}
	hardline           = list{&command{kind: hardlineDoc}, breakParent}
	literalline        = &command{kind: literallineDoc} // literallineWithoutBreakParent
	lineSuffixBoundary = &command{kind: lineSuffixBoundaryDoc}
	breakParent        = &command{kind: breakParentDoc}
)

func group(contents doc) *command  { return &command{kind: groupDoc, contents: contents} }
func indent(contents doc) *command { return &command{kind: indentDoc, contents: contents} }
func dedent(contents doc) *command { return &command{kind: dedentDoc, contents: contents} }
func fill(parts list) *command     { return &command{kind: fillDoc, parts: parts} }

// lineSuffix is put at the end of the line.
func lineSuffix(contents doc) *command { return &command{kind: lineSuffixDoc, contents: contents} }

func join(separator doc, docs list) list {
	var parts list
	for i, d := range docs {
		if i > 0 {
			parts = append(parts, separator)
		}
		parts = append(parts, d)
	}
	return parts
}

// removeLines makes spaces of the places where a line may break.
func removeLines(d doc) doc {
	switch d := d.(type) {
	case list:
		parts := make(list, len(d))
		for i, part := range d {
			parts[i] = removeLines(part)
		}
		return parts
	case *command:
		switch d.kind {
		case lineDoc:
			return " "
		case softlineDoc:
			return ""
		case fillDoc:
			return fill(removeLines(d.parts).(list))
		case groupDoc, indentDoc, dedentDoc, lineSuffixDoc:
			return &command{kind: d.kind, contents: removeLines(d.contents), breaks: d.breaks}
		}
	}
	return d
}

// propagateBreaks has a group break if something in it does. It says whether the group
// around d has to.
func propagateBreaks(d doc) bool {
	breaks := false
	switch d := d.(type) {
	case list:
		for _, part := range d {
			breaks = propagateBreaks(part) || breaks
		}
	case *command:
		switch d.kind {
		case breakParentDoc:
			return true
		case groupDoc:
			d.breaks = propagateBreaks(d.contents) || d.breaks
			return d.breaks
		case fillDoc:
			return propagateBreaks(d.parts)
		case indentDoc, dedentDoc, lineSuffixDoc:
			return propagateBreaks(d.contents)
		}
	}
	return breaks
}

const (
	printWidth = 80
	tabWidth   = 2
)

// todo is a doc that is still to be printed, how far it is indented, and whether it goes
// on one line.
type todo struct {
	indent int
	flat   bool
	doc    doc
}

// fits says whether next fits in what is left of the line. rest is what follows it.
func fits(next todo, rest []todo, width int, hasLineSuffix, mustBeFlat bool) bool {
	todos := []todo{next}
	space := false
	for width >= 0 {
		if len(todos) == 0 {
			if len(rest) == 0 {
				return true
			}
			todos = append(todos, rest[len(rest)-1])
			rest = rest[:len(rest)-1]
			continue
		}
		t := todos[len(todos)-1]
		todos = todos[:len(todos)-1]
		switch d := t.doc.(type) {
		case string:
			if d != "" {
				if space {
					width--
					space = false
				}
				width -= textWidth(d)
			}
		case list:
			for _, part := range slices.Backward(d) {
				todos = append(todos, todo{flat: t.flat, doc: part})
			}
		case *command:
			switch d.kind {
			case fillDoc:
				todos = append(todos, todo{flat: t.flat, doc: d.parts})
			case indentDoc, dedentDoc:
				todos = append(todos, todo{flat: t.flat, doc: d.contents})
			case groupDoc:
				if mustBeFlat && d.breaks {
					return false
				}
				todos = append(todos, todo{flat: t.flat && !d.breaks, doc: d.contents})
			case lineDoc, softlineDoc:
				if !t.flat {
					return true
				}
				space = space || d.kind == lineDoc
			case hardlineDoc, literallineDoc:
				return true
			case lineSuffixDoc:
				hasLineSuffix = true
			case lineSuffixBoundaryDoc:
				if hasLineSuffix {
					return false
				}
			}
		}
	}
	return false
}

// printDoc is printDocToString.
func printDoc(d doc) string {
	propagateBreaks(d)
	var out []byte
	settled := 0 // what is before this keeps its spaces
	position := 0
	remeasure := false
	todos := []todo{{doc: d}}
	var suffixes []todo
	for len(todos) > 0 {
		t := todos[len(todos)-1]
		todos = todos[:len(todos)-1]
		push := func(flat bool, d doc) { todos = append(todos, todo{t.indent, flat, d}) }
		switch d := t.doc.(type) {
		case string:
			out = append(out, d...)
			position += textWidth(d)
		case list:
			for _, part := range slices.Backward(d) {
				push(t.flat, part)
			}
		case *command:
			switch d.kind {
			case indentDoc:
				todos = append(todos, todo{t.indent + 1, t.flat, d.contents})
			case dedentDoc:
				todos = append(todos, todo{max(t.indent-1, 0), t.flat, d.contents})
			case groupDoc:
				if t.flat && !remeasure {
					push(!d.breaks, d.contents)
					break
				}
				remeasure = false
				flat := todo{t.indent, true, d.contents}
				push(!d.breaks && fits(flat, todos, printWidth-position, len(suffixes) > 0, false), d.contents)
			case fillDoc:
				if len(d.parts) == 0 {
					break
				}
				fit := func(d doc) bool {
					return fits(todo{t.indent, true, d}, nil, printWidth-position, len(suffixes) > 0, true)
				}
				content := d.parts[0]
				contentFits := fit(content)
				if len(d.parts) == 1 {
					push(contentFits, content)
					break
				}
				space := d.parts[1]
				spaceFlat := contentFits
				if len(d.parts) > 2 {
					spaceFlat = fit(d.parts[:3])
					push(t.flat, fill(d.parts[2:]))
				}
				push(spaceFlat, space)
				push(contentFits || spaceFlat, content)
			case lineSuffixDoc:
				suffixes = append(suffixes, todo{t.indent, t.flat, d.contents})
			case lineSuffixBoundaryDoc:
				if len(suffixes) > 0 {
					push(t.flat, hardline[0])
				}
			case lineDoc, softlineDoc, hardlineDoc, literallineDoc:
				if t.flat {
					if d.kind == lineDoc {
						out = append(out, ' ')
						position++
					}
					if d.kind == lineDoc || d.kind == softlineDoc {
						break
					}
					remeasure = true
				}
				if len(suffixes) > 0 {
					todos = append(todos, t)
					todos = append(todos, reversed(suffixes)...)
					suffixes = nil
					break
				}
				if d.kind == literallineDoc {
					out = append(out, '\n')
					position = 0
					break
				}
				for len(out) > settled && (out[len(out)-1] == ' ' || out[len(out)-1] == '\t') {
					out = out[:len(out)-1]
				}
				settled = len(out)
				position = t.indent * tabWidth
				out = append(append(out, '\n'), strings.Repeat(" ", position)...)
			}
		}
		if len(todos) == 0 && len(suffixes) > 0 {
			todos = reversed(suffixes)
			suffixes = nil
		}
	}
	return string(out)
}

func reversed(todos []todo) []todo {
	todos = slices.Clone(todos)
	slices.Reverse(todos)
	return todos
}
