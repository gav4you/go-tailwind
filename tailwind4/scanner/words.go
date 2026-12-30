package scanner

import (
	"strings"
	"unicode/utf8"
)

// A Word is what looks like a class name, at one place in a text.
type Word struct {
	Text  string
	Start int // the byte that it starts with
}

// Words returns what looks like a class name in a text, in the order of the text. It is
// Extract with positions and without CSS variables. Other than that it finds names with
// empty brackets, such as `group-[]:flex`, which only Tailwind 3 has.
func Words(text []byte, extension string) []Word {
	in := string(preprocess(text, extension))
	// Port of get_candidates_with_positions, which puts another text of the same length there
	hasEmpty := strings.Contains(in, "-[]")
	search := in
	if hasEmpty {
		search = strings.ReplaceAll(in, "-[]", "XYZ")
	}
	isValid := utf8.ValidString(in)

	var words []Word
	var spans []span
	var m memo
	start := 0
	for line := range strings.SplitSeq(search, "\n") {
		spans = candidates(line, spans[:0], &m)
		for _, s := range spans {
			from, to := start+s.start, start+s.end+1
			if name := in[from:to]; isValid || utf8.ValidString(name) {
				words = append(words, Word{name, from})
			}
		}
		start += len(line) + 1
	}
	return words
}
