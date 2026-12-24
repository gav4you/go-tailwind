package tailwind

import (
	"encoding/json"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestCandidates compares what the search in words finds with ExtractLine,
// which other tests compare with Tailwind: in the lines of those tests, and in
// words of random pieces that the patterns treat in their own ways.
func TestCandidates(t *testing.T) {
	var random struct{ Lines []string }
	var recorded []struct{ Input string }
	for file, v := range map[string]any{"extractor-random": &random, "tailwind-extractor-tests": &recorded} {
		b, err := os.ReadFile("../testdata/" + file + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	lines := random.Lines
	for _, r := range recorded {
		lines = append(lines, strings.Split(r.Input, "\n")...)
	}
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
		lines = append(lines, word)
	}
	for _, prefix := range []string{"", "tw-", "é", "-"} {
		e := NewExtractor(&Config{Prefix: prefix})
		wrong := 0
		for _, line := range lines {
			got, want := map[string]bool{}, map[string]bool{}
			for c := range e.candidates(line) {
				got[c] = true
			}
			for _, c := range e.ExtractLine(line) {
				if c != "!*" {
					want[c] = true
				}
			}
			if !maps.Equal(got, want) {
				if wrong++; wrong <= 3 {
					t.Errorf("prefix %q, line %q:\n got %q\nwant %q", prefix, line, slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
				}
			}
		}
		if wrong > 0 {
			t.Errorf("prefix %q: %d of %d lines differ", prefix, wrong, len(lines))
		}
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
