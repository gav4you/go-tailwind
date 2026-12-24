package nameset

import (
	"fmt"
	"iter"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
)

// letters finds a name for each letter of a word, and each name twice.
func letters(word string) iter.Seq[string] {
	return slices.Values(strings.Split(word+word, ""))
}

func sorted(s *Set) string {
	names := s.Names()
	slices.Sort(names)
	return strings.Join(names, "")
}

// TestParallel: after several goroutines have edited files, the Set has the
// names that are in the files then.
func TestParallel(t *testing.T) {
	s := New()
	words := s.Words(letters)
	texts := make([]string, 40)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rnd := rand.New(rand.NewPCG(1, uint64(g)))
			for range 1000 {
				i := rnd.IntN(5)*8 + g
				file := fmt.Sprint(i)
				texts[i] = ""
				for range rnd.IntN(4) {
					texts[i] += string(rune('a'+rnd.IntN(26))) + string(rune('a'+rnd.IntN(26))) + " "
				}
				switch rnd.IntN(4) {
				case 0:
					texts[i] = ""
					s.Remove(file)
				case 1:
					s.Set(file, letters(strings.ReplaceAll(texts[i], " ", "")))
				default:
					words.Set(file, strings.FieldsSeq(texts[i]))
				}
			}
		}()
	}
	wg.Wait()

	want := strings.Split(strings.ReplaceAll(strings.Join(texts, ""), " ", ""), "")
	slices.Sort(want)
	if got, want := sorted(s), strings.Join(slices.Compact(want), ""); got != want || got == "" {
		t.Errorf("got the names %q, want %q", got, want)
	}
	for i := range texts {
		s.Remove(fmt.Sprint(i))
	}
	if names, words := s.names.all(), words.words.all(); len(names)+len(words)+len(s.files) > 0 {
		t.Errorf("without files, the names %q, the words %q and %d files are left", names, words, len(s.files))
	}
}

// TestWords: names are looked for once in each word, as long as a file has it.
func TestWords(t *testing.T) {
	s := New()
	var found []string
	words := s.Words(func(word string) iter.Seq[string] {
		found = append(found, word)
		if word == "bad" {
			panic(word)
		}
		return letters(word)
	})
	for _, step := range []struct{ file, text, found, names string }{
		{"1", "ab cd ab", "ab cd", "abcd"},
		{"2", "cd ef", "ef", "abcdef"},
		{"1", "ef gh", "gh", "cdefgh"},
		{"1", "xy bad", "xy bad", "cdefgh"}, // still what it had before
		{"2", "", "", "efgh"},
		{"1", "cd ef", "cd", "cdef"},
	} {
		found = nil
		func() {
			defer func() {
				if r := recover(); (r != nil) != strings.Contains(step.text, "bad") {
					t.Errorf("%q: panic %v", step.text, r)
				}
			}()
			words.Set(step.file, strings.FieldsSeq(step.text))
		}()
		if got := strings.Join(found, " "); got != step.found {
			t.Errorf("%q: looked in the words %q, want %q", step.text, got, step.found)
		}
		if got := sorted(s); got != step.names {
			t.Errorf("%q: got the names %q, want %q", step.text, got, step.names)
		}
	}
	if left := words.words.all(); len(left) != 2 {
		t.Errorf("the words %q are kept", left)
	}
}
