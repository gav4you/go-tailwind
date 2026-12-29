package go4wind

import (
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestMarks compares nextMark with a regular expression that says the same and that takes
// 25 times as long.
func TestMarks(t *testing.T) {
	markRe := regexp.MustCompile(`(<([a-zA-Z.:][\w.:-]*))|(</([a-zA-Z.:][\w.:-]*))|(@[a-zA-Z_][\w.]*)|((?m:^templ [^\n]*\{)|\{\{-?\s*define\b)`)
	pieces := strings.Split("<|</|a|div|Card|x-y|.|:|-|_|7|é|@|@card.|{{|{{-|{| |\n|define|templ |templ A() {|>|=|\"", "|")
	rnd := rand.New(rand.NewPCG(1, 2))
	for range 30_000 {
		var b strings.Builder
		for range 1 + rnd.IntN(16) {
			b.WriteString(pieces[rnd.IntN(len(pieces))])
		}
		src := b.String()
		var want, got []mark
		for _, m := range markRe.FindAllStringSubmatchIndex(src, -1) {
			one := mark{start: m[0], end: m[1]}
			switch {
			case m[2] >= 0:
				one.kind, one.name = startTag, src[m[4]:m[5]]
			case m[6] >= 0:
				one.kind, one.name = endTag, src[m[8]:m[9]]
			case m[10] >= 0:
				one.kind = component
			default:
				one.kind = template
			}
			want = append(want, one)
		}
		for m := nextMark(src, 0); m.kind > 0; m = nextMark(src, m.end) {
			got = append(got, m)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%q: got %v, want %v", src, got, want)
		}
	}
}
