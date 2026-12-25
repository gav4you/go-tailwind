package go4wind

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// TestWordIndex compares it with a search for each word.
func TestWordIndex(t *testing.T) {
	type place struct {
		word string
		pos  int
	}
	isPart := func(c byte) bool { return strings.IndexByte("p2-_\xc3\xa4", c) >= 0 }
	search := func(text, word string) (places []place) {
		for pos := 0; pos+len(word) <= len(text); pos++ {
			end := pos + len(word)
			if text[pos:end] == word &&
				(pos == 0 || !isPart(word[0]) || !isPart(text[pos-1])) &&
				(end == len(text) || !isPart(word[len(word)-1]) || !isPart(text[end])) {
				places = append(places, place{word, pos})
			}
		}
		return places
	}

	pieces := []string{"p", "2", "-", ":", "_", "ä", "p-2", "p-2.2", " ", " ", ".", "[", "]", "!", "/", "\""}
	random := rand.New(rand.NewPCG(1, 2))
	some := func(n int) string {
		var out strings.Builder
		for range n {
			out.WriteString(pieces[random.IntN(len(pieces))])
		}
		return out.String()
	}
	found := 0
	for range 20000 {
		text, words := some(random.IntN(60)), wordIndex{}
		var got, want []place
		for _, word := range []string{some(1), some(2), some(3)} {
			if start, end := run(word, 0); start < end && len(search(word+" ", word)) == 1 && !slices.Contains(words[word[start:end]], word) {
				words.add(word)
				want = append(want, search(text, word)...)
			}
		}
		words.find(text, func(word string, pos int) { got = append(got, place{word, pos}) })
		order := func(a, b place) int { return cmp.Or(a.pos-b.pos, strings.Compare(a.word, b.word)) }
		slices.SortFunc(got, order)
		slices.SortFunc(want, order)
		if !slices.Equal(got, want) {
			t.Fatalf("%q in %q: got %v, want %v", words, text, got, want)
		}
		found += len(got)
	}
	if found < 5000 {
		t.Errorf("only %d words in the texts", found)
	}
}
