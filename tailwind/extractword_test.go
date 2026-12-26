package tailwind

import (
	"math/rand/v2"
	"strings"
	"testing"
)

// TestCandidates compares what the search in words finds with ExtractLine,
// which other tests compare with Tailwind, in words of random pieces that the
// patterns treat in their own ways.
func TestCandidates(t *testing.T) {
	var words []string
	rnd := rand.New(rand.NewPCG(1, 2))
	pieces := strings.Fields("[ [ ] ] : : - - / a a 1 _ \" ' ` \\ { ( ) } $ = < > @ ! ! . % # * & , é 😀 tw- a- a:b -[ ]: ]/ @[ [' '] [` `] () []")
	some := make([]string, 8)
	for i := range 30000 {
		if i%30 == 0 {
			for i := range some {
				some[i] = pieces[rnd.IntN(len(pieces))]
			}
		}
		word := ""
		for range 1 + rnd.IntN(16) {
			word += some[rnd.IntN(len(some))]
		}
		words = append(words, word)
	}
	for _, prefix := range []string{"", "tw-", "é", "-"} {
		t.Run(prefix, func(t *testing.T) {
			e := NewExtractor(&Config{Prefix: prefix})
			for _, word := range words {
				if checkFound(t, e, word, e.ExtractLine(word)); t.Failed() {
					break
				}
			}
		})
	}
}

// TestCandidatesLongWord: the search takes minutes for one of these words when
// it reads the rest of the word again and again.
func TestCandidatesLongWord(t *testing.T) {
	e := NewExtractor(&Config{Prefix: "tw-"})
	for _, piece := range []string{"a", "<", "[", "[a:", "[a:[]", "@[a]/", "<-[a]:", "a:<", "a-['", "a-[a[a]", "a-", "'a:"} {
		for _, end := range []string{"", "\"", "]:['"} {
			n := 0
			for range e.candidates(strings.Repeat(piece, 1<<20/len(piece)) + end) {
				n++
			}
			t.Logf("%q and then %q: %d candidates", piece, end, n)
		}
	}
}
