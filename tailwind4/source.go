package tailwind4

import (
	"slices"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"
)

// Where the nodes of a tree come from. Port of source-maps/source.ts.

// File is a stylesheet: the one that is built, or one that it imports.
type File struct {
	Path string `json:"path"`
	Text string `json:"text"`

	// imported is where another stylesheet imports it. Only those that are built in
	// have it: a mistake cannot be in them, but in their import.
	imported *Place

	js func() *text // nil in a file that is not from newFile
}

// IsBuiltIn reports whether the stylesheet is a part of this package. Then Path is only
// a name for it.
func (f *File) IsBuiltIn() bool { return f.imported != nil }

// newFile returns a file that reads its text only once for all places in it.
func newFile(path, css string) *File {
	return &File{Path: path, Text: css, js: sync.OnceValue(func() *text { return newText(css) })}
}

// text returns the text as JavaScript has it.
func (f *File) text() *text {
	if f.js == nil {
		return newText(f.Text)
	}
	return f.js()
}

// Place is a part of a file. Like JavaScript it counts UTF-16 code units, not
// bytes.
type Place struct {
	File       *File
	Start, End int
}

// Position returns the line and the column where the place starts. Both count
// from 1.
func (p *Place) Position() (line, column int) {
	line, column = p.File.text().find(p.Start)
	return line + 1, column + 1
}

// ofUser returns the place, or where the stylesheet with it is imported, when that is
// built in.
func (p *Place) ofUser() *Place {
	for p != nil && p.File.imported != nil {
		p = p.File.imported
	}
	return p
}

// word returns the place of a word, or the place itself when the word is not in
// it.
func (p *Place) word(word string) *Place {
	if p == nil || word == "" {
		return p
	}
	text := string(utf16.Decode(p.File.text().code[p.Start:p.End]))
	for start := 0; ; {
		i := strings.Index(text[start:], word)
		if i < 0 {
			return p
		}
		start += i
		end := start + len(word)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if (start == 0 || isJSSpace(before)) && (end == len(text) || isJSSpace(after) || after == ';') {
			at := p.Start + utf16Len(text[:start])
			return &Place{p.File, at, at + utf16Len(word)}
		}
		start = end
	}
}

// text is a text as JavaScript has it.
type text struct {
	code  []uint16
	lines []int // where each line starts
}

func newText(s string) *text {
	t := &text{utf16.Encode([]rune(s)), []int{0}}
	for i, c := range t.code {
		if c == '\n' {
			t.lines = append(t.lines, i+1)
		}
	}
	return t
}

// find returns the line and the column of an offset. Both count from 0.
func (t *text) find(offset int) (line, column int) {
	line, found := slices.BinarySearch(t.lines, offset)
	if !found {
		line--
	}
	return line, offset - t.lines[line]
}

// utf16Len is the length that a string has in JavaScript.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// setSource says for nodes and all in them where they come from.
func setSource(nodes []*node, src *Place) {
	for _, n := range nodes {
		n.src = src
		setSource(n.nodes, src)
	}
}

// addSource does it only for those that do not know it.
func addSource(nodes []*node, src *Place) {
	if src == nil {
		return
	}
	for _, n := range nodes {
		if n.src == nil {
			n.src = src
		}
		addSource(n.nodes, src)
	}
}
