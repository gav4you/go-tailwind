package jsread

import (
	"strings"
	"testing"
)

// TestLabels: break and continue can only name a label that is around them in the same
// function, and continue only that of a loop.
func TestLabels(t *testing.T) {
	const none, twice, noLoop = "there is no label a around this", "the label a is there twice", "the label a is not one of a loop"
	for _, c := range [][2]string{
		{"a: for (;;) { for (const x of []) { continue a } }"},
		{"a: b: do { for (const x in {}) continue a } while (1)"},
		{"a: { b: while (1) { break a } }"},
		{"a: if (1) { break a } else break a"},
		{"a: ; a: x = 1"},
		{"a: { (() => { a: ; })() }"},
		{"a: { x = { a: 1 } }"},
		{"let: async: of: for (;;) { continue\nof }"},
		{"for (;;) break §a", none},
		{"a: ; break §a", none},
		{"a: { (() => { break §a })() }", none},
		{"a: { continue §a }", noLoop},
		{"a: { for (;;) continue §a }", noLoop},
		{"a: if (1) for (;;) continue §a", noLoop},
		{"a: §a: ;", twice},
		{"a: { b: for (;;) { §a: ; } }", twice},
	} {
		before, after, _ := strings.Cut(c[0], "§")
		_, err := Parse("a.js", before+after)
		var got string
		if err != nil {
			got = err.Error()
		}
		want := c[1]
		if want != "" {
			want = (&Error{File: "a.js", Line: 1, Col: len(before) + 1, Msg: want}).Error()
		}
		if got != want {
			t.Errorf("%s: %q, want %q", c[0], got, want)
		}
	}
}
