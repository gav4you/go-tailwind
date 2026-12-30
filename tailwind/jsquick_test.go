package tailwind

import (
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// TestQuickSearch looks for random regular expressions in random texts of ASCII, and expects what
// the machine for all expressions finds.
func TestQuickSearch(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	pick := func(from string) string {
		list := strings.Fields(from)
		return list[r.IntN(len(list))]
	}
	unit := func() string {
		return pick(`a a a b b A < \. \/ \n \0 \x61 \s \S \d \w \W . [ab] [^a] [a-c1] [^] [] é [é]`)
	}
	var part func(depth int) string
	row := func(depth int) (out string) {
		for range 1 + r.IntN(3) {
			out += part(depth)
		}
		return out
	}
	part = func(depth int) string {
		out := unit()
		switch what := r.IntN(12); {
		case depth == 0 || what < 7:
		case what < 9:
			out = "(" + row(depth-1) + ")"
		case what < 11:
			out = "(?:" + row(depth-1) + ")"
		case r.IntN(3) == 0:
			out = "(?:" + row(depth-1) + "|" + row(depth-1) + ")"
		default:
			return pick(`(?=a) (?!a) (?<=a) (?<!a) \b \B ^ $`)
		}
		if r.IntN(3) == 0 {
			out += pick(`+ + + * ? +? *? {2} {1,} {1,2} {0,1} {2,3}`)
		}
		return out
	}
	letters := []byte("aaaabbbAcc<.1 \n\x00/")
	quick, sure, found := 0, 0, 0
	for range 20_000 {
		src, flags := row(2), pick("g g g i m s u y gi")
		re, err := compileJSRegexFlags(src, flags)
		if err != nil {
			t.Fatalf("/%s/%s: %v", src, flags, err)
		}
		if re.quick == nil && re.text == "" {
			continue
		}
		text := make([]byte, r.IntN(12))
		for i := range text {
			text[i] = letters[r.IntN(len(letters))]
		}
		state := re.newState()
		state.begin(utf16Encode(string(text)))
		for start := range len(text) + 2 {
			want := re.find(state, start)
			if re.text != "" && !strings.Contains(string(text), re.text) {
				if sure++; want {
					t.Fatalf("/%s/%s is in %q, which doesn't have the text %q", src, flags, text, re.text)
				}
			}
			if re.quick == nil {
				continue
			}
			quick++
			from, to := re.quick.find(string(text), start)
			if (from >= 0) != want || want && (from != state.caps[0] || to != state.caps[1] || len(state.caps) != 2) {
				t.Fatalf("/%s/%s in %q from %d on: %d to %d, want %v %v", src, flags, text, start, from, to, want, state.caps)
			}
			if want {
				found++
			}
		}
	}
	if quick < 10_000 || sure < 10_000 || found < 5_000 {
		t.Errorf("only %d and %d of these searches are quicker, and %d find something", quick, sure, found)
	}
}

// TestQuickReplace replaces in random texts, and expects what strings.Replace makes of them.
func TestQuickReplace(t *testing.T) {
	m := &jsModule{run: &jsRun{checkAt: math.MaxInt}}
	r := rand.New(rand.NewPCG(3, 4))
	for range 5_000 {
		text := func(most int) string {
			b := make([]byte, r.IntN(most+1))
			for i := range b {
				b[i] = "aab"[r.IntN(3)]
			}
			return string(b)
		}
		s, with := text(12), text(3)
		if r.IntN(4) == 0 {
			with = "äb"
		}
		q, all := jsQuick{text: "a" + text(1)}, r.IntN(2) == 0
		n := 1
		if all {
			n = -1
		}
		want := strings.Replace(s, q.text, with, n)
		if got, ok := q.replace(m, nil, s, with, all); got != want || ok != strings.Contains(s, q.text) {
			t.Fatalf("%q in %q by %q: %q, %v, want %q", q.text, s, with, got, ok, want)
		}
		for _, one := range []string{"a", "b"} { // the same with letters that follow each other
			q := jsQuick{set: asciiSet{}.with(uint16(one[0])), many: true}
			want := s
			for i := 0; ; {
				at := strings.Index(want[i:], one)
				if at < 0 {
					break
				}
				rest := strings.TrimLeft(want[i+at:], one)
				want = want[:i+at] + with + rest
				if i = len(want) - len(rest); !all {
					break
				}
			}
			if got, ok := q.replace(m, nil, s, with, all); got != want || ok != strings.Contains(s, one) {
				t.Fatalf("%s+ in %q by %q: %q, %v, want %q", one, s, with, got, ok, want)
			}
		}
	}
}

// TestGrowingText joins texts in any order, with those that came before too, and looks whether all
// of them stay what they are.
func TestGrowingText(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	var sum jsSum
	type text struct {
		got  string
		want []byte
	}
	start := strings.Repeat("ab", 20)
	texts := []text{{start, []byte(start)}, {start[:39] + "c", []byte(start[:39] + "c")}, {"", nil}}
	grown := 0
	for range 20_000 {
		one := texts[r.IntN(len(texts))]
		if r.IntN(3) > 0 { // mostly the last one goes on, as in a loop
			one = texts[len(texts)-1]
		}
		more := []string{"", "x", "y", "ä", "long " + start}[r.IntN(5)]
		next := text{sum.add(one.got, more), append(one.want[:len(one.want):len(one.want)], more...)}
		if sum.room != nil {
			grown++
		}
		if next.got != string(next.want) {
			t.Fatalf("%q and %q make %q", one.want, more, next.got)
		}
		if texts = append(texts, next); len(texts) > 60 || len(next.got) > 3_000 {
			for _, old := range texts {
				if old.got != string(old.want) {
					t.Fatalf("%q became %q", old.want, old.got)
				}
			}
			texts = texts[:3]
		}
	}
	if grown < 5_000 {
		t.Errorf("only %d texts grew in their place", grown)
	}
}

// TestInAll: whoever asks an object for a property that it doesn't have gets undefined at once,
// except for these.
func TestInAll(t *testing.T) {
	names := append([]string{iteratorName, tagName}, objectMethods...)
	for _, sets := range librarySets() {
		names = slices.AppendSeq(names, maps.Keys(sets["Object.prototype"]))
	}
	for _, name := range names {
		if !inAll(name) {
			t.Errorf("all objects have %q", name)
		}
	}
	if len(names) < 12 || inAll("x") {
		t.Errorf("only %d names, or any", len(names))
	}
}
