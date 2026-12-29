package scanner

import (
	"strings"
	"unicode/utf8"
)

// Position is a class name and where it is in a text.
type Position struct {
	Name string `json:"candidate"`
	At   int    `json:"position"` // as JavaScript counts, in UTF-16
}

// Positions finds what looks like a class name in a text, with its place each time. Nothing
// is prepared for the language of the text first, because that could move it. It is
// getCandidatesWithPositions in npm @tailwindcss/oxide.
func Positions(text string) []Position {
	// That one finds `group-[]` too, a name from Tailwind 3 for its tool that upgrades
	in := strings.ReplaceAll(text, "-[]", "XYZ")
	found := []Position{}
	var spans []span
	var m memo
	start, at, done := 0, 0, 0 // of the line, and how far UTF-16 is counted
	for line := range strings.SplitSeq(in, "\n") {
		spans = candidates(line, spans[:0], &m)
		for _, s := range spans {
			from, to := start+s.start, start+s.end+1
			if from < done {
				at, done = 0, 0 // a name can be inside another one
			}
			at, done = at+lengthInUTF16(text[done:from]), from
			if utf8.ValidString(text[from:to]) {
				found = append(found, Position{text[from:to], at})
			}
		}
		start += len(line) + 1
	}
	return found
}

func lengthInUTF16(text string) int {
	n := 0
	for _, r := range text {
		n++
		if r > 0xffff {
			n++
		}
	}
	return n
}
