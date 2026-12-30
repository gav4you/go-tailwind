package lsp

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Position is a place in a document. Line counts from 0, and so does Character, in the units
// that server and client agreed on: UTF-16 code units, unless the client knows bytes.
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// Range is a part of a document. End is after it.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// Text is the text of a document that knows where its lines are. It does not change.
type Text struct {
	Content string
	bytes   bool  // a Character is a byte
	lines   []int // where each starts
}

// NewText returns a [Text]. With inBytes, positions count bytes, not UTF-16 code units.
func NewText(content string, inBytes bool) *Text {
	t := &Text{Content: content, bytes: inBytes, lines: []int{0}}
	for i := 0; i < len(content); i++ {
		switch content[i] {
		case '\n':
			t.lines = append(t.lines, i+1)
		case '\r':
			if i+1 == len(content) || content[i+1] != '\n' {
				t.lines = append(t.lines, i+1)
			}
		}
	}
	return t
}

// lineEnd returns where a line ends, without the characters that end it.
func (t *Text) lineEnd(line int) int {
	if line+1 == len(t.lines) {
		return len(t.Content)
	}
	return t.lines[line] + len(strings.TrimRight(t.Content[t.lines[line]:t.lines[line+1]], "\r\n"))
}

// Offset returns the place of a position in bytes. A position after the end of its line is
// that end, and one after the last line is the end of the text.
func (t *Text) Offset(p Position) int {
	if p.Line < 0 {
		return 0
	}
	if p.Line >= len(t.lines) {
		return len(t.Content)
	}
	start, end := t.lines[p.Line], t.lineEnd(p.Line)
	if p.Character <= 0 {
		return start
	}
	if t.bytes {
		return t.start(start + min(p.Character, end-start))
	}
	units := 0
	for i, r := range t.Content[start:end] {
		if units >= p.Character {
			return start + i
		}
		if units++; r > 0xffff {
			units++
		}
	}
	return end
}

// start returns where the character starts that a byte is in.
func (t *Text) start(offset int) int {
	for offset > 0 && offset < len(t.Content) && !utf8.RuneStart(t.Content[offset]) {
		offset--
	}
	return offset
}

// Position returns the position of a place in bytes.
func (t *Text) Position(offset int) Position {
	offset = max(0, min(offset, len(t.Content)))
	line, found := slices.BinarySearch(t.lines, offset)
	if !found {
		line--
	}
	before := t.Content[t.lines[line]:offset]
	if t.bytes {
		return Position{line, len(before)}
	}
	units := 0
	for _, r := range before {
		if units++; r > 0xffff {
			units++
		}
	}
	return Position{line, units}
}

// Range returns the range between two places in bytes.
func (t *Text) Range(start, end int) Range { return Range{t.Position(start), t.Position(end)} }

// With returns the text after a change.
func (t *Text) With(change TextChange) *Text {
	if change.Range == nil {
		return NewText(change.Text, t.bytes)
	}
	start, end := t.Offset(change.Range.Start), t.Offset(change.Range.End)
	if start > end {
		start, end = end, start
	}
	return NewText(t.Content[:start]+change.Text+t.Content[end:], t.bytes)
}

// TextChange is a change to a document: the text for a range, or for all of it.
type TextChange struct {
	Range *Range `json:"range"`
	Text  string `json:"text"`
}
