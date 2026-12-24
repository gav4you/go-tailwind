package tailwind

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"
)

// TestIndex: Index finds every child, whatever was added, moved and removed
// since it found another one.
func TestIndex(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	other := NewRule(".other", NewDecl("x", "y"))
	n := NewAtRule("media", "print")
	var want []*Node // n's children
	for round := range 3000 {
		var nodes []*Node
		for range rnd.Intn(4) {
			if len(want) > 0 && rnd.Intn(3) == 0 {
				// One that n has already moves.
				c := want[rnd.Intn(len(want))]
				want = slices.DeleteFunc(want, func(w *Node) bool { return w == c })
				nodes = append(nodes, c)
			} else {
				nodes = append(nodes, NewDecl("a", fmt.Sprint(round)))
			}
		}
		at := rnd.Intn(len(want) + 1)
		switch kind := rnd.Intn(5); {
		case kind == 0:
			n.Append(nodes...)
			at = len(want)
		case kind == 1:
			n.Prepend(nodes...)
			at = 0
		case at == len(want):
			for _, c := range nodes {
				c.Remove()
			}
			nodes = nil
		case kind == 2:
			n.InsertBefore(want[at], nodes...)
		case kind == 3:
			n.InsertAfter(want[at], nodes...)
			at++
		default:
			for _, c := range nodes {
				c.Remove()
			}
			nodes = nil
			want[at].Remove()
			want = slices.Delete(want, at, at+1)
		}
		want = slices.Insert(want, at, nodes...)

		if !slices.Equal(n.Nodes, want) {
			t.Fatalf("round %d: the children are wrong", round)
		}
		for range rnd.Intn(5) {
			c := other.Nodes[0]
			if len(want) > 0 && rnd.Intn(8) > 0 {
				c = want[rnd.Intn(len(want))]
			}
			if got := n.Index(c); got != slices.Index(want, c) {
				t.Fatalf("round %d: got %d, want %d", round, got, slices.Index(want, c))
			}
		}
	}
	if len(want) < 100 {
		t.Errorf("only %d children", len(want))
	}
}
