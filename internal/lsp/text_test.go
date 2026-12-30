package lsp

import (
	"math"
	"testing"
)

func TestPositions(t *testing.T) {
	// ä has two bytes and one UTF-16 code unit, 😀 has four and two
	const content = "aä😀b\r\n\rlast\n"
	for _, inBytes := range []bool{false, true} {
		text := NewText(content, inBytes)
		for offset, want := range map[int][2]Position{ // in UTF-16, and in bytes
			0:  {{0, 0}, {0, 0}},
			1:  {{0, 1}, {0, 1}},
			3:  {{0, 2}, {0, 3}},
			7:  {{0, 4}, {0, 7}},
			8:  {{0, 5}, {0, 8}},
			10: {{1, 0}, {1, 0}},
			11: {{2, 0}, {2, 0}},
			13: {{2, 2}, {2, 2}},
			16: {{3, 0}, {3, 0}},
		} {
			p := want[0]
			if inBytes {
				p = want[1]
			}
			if got := text.Position(offset); got != p {
				t.Errorf("in bytes %v: %d is at %v, want %v", inBytes, offset, got, p)
			}
			if got := text.Offset(p); got != offset {
				t.Errorf("in bytes %v: %v is %d, want %d", inBytes, p, got, offset)
			}
		}
	}
}

func TestFirstAndLastLine(t *testing.T) {
	for _, inBytes := range []bool{false, true} {
		for content, last := range map[string]Position{"": {0, 0}, "\n": {1, 0}, "\nb\r": {2, 0}, "\nb\nc": {2, 1}} {
			text := NewText(content, inBytes)
			if p, offset := text.Position(len(content)), text.Offset(last); p != last || offset != len(content) {
				t.Errorf("in bytes %v: %q ends at %v and %d, want %v and %d", inBytes, content, p, offset, last, len(content))
			}
		}
	}
}

func TestOffsetOutside(t *testing.T) {
	text := NewText("a😀b\nc", false)
	for p, want := range map[Position]int{
		{0, 2}:   5, // in the middle of a character
		{0, 99}:  6,
		{1, 99}:  8,
		{2, 0}:   8,
		{-1, 3}:  0,
		{0, -5}:  0,
		{99, 99}: 8,
	} {
		if got := text.Offset(p); got != want {
			t.Errorf("%v is %d, want %d", p, got, want)
		}
	}
	for content, want := range map[string]int{"a😀b": 1, "😀": 0, "\x80\x80\x80\x80": 0} {
		if got := NewText(content, true).Offset(Position{0, 3}); got != want {
			t.Errorf("the middle of a character in %q is %d, want its start %d", content, got, want)
		}
	}
	for _, inBytes := range []bool{false, true} { // what some editors send for the end of a line
		if got := NewText("one\ntwo\n", inBytes).Offset(Position{1, math.MaxInt}); got != 7 {
			t.Errorf("in bytes %v: the end of a line is %d, want 7", inBytes, got)
		}
	}
	if got := text.Position(99); got != (Position{1, 1}) {
		t.Errorf("a place after the end is at %v", got)
	}
}

func TestWith(t *testing.T) {
	text := NewText("one two\nthree", false)
	at := func(line, from, to int) *Range { return &Range{Position{line, from}, Position{line, to}} }
	for _, change := range []struct {
		TextChange
		want string
	}{
		{TextChange{at(0, 4, 7), "2"}, "one 2\nthree"},
		{TextChange{at(1, 5, 5), "!"}, "one 2\nthree!"},
		{TextChange{&Range{Position{1, 0}, Position{0, 5}}, " "}, "one 2 three!"}, // the wrong way round
		{TextChange{nil, "new"}, "new"},
	} {
		if text = text.With(change.TextChange); text.Content != change.want {
			t.Errorf("got %q, want %q", text.Content, change.want)
		}
	}
}
