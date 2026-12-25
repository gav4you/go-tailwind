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

// TestSetSelectors: what is between the new selectors is what PostCSS puts there.
func TestSetSelectors(t *testing.T) {
	for css, want := range map[string]string{
		".a{}":            ".x,.y",
		".a {}":           ".x, .y",
		".a\n{}":          ".x,\n.y",
		".a, .b{}":        ".x, .y",
		".a,.b {}":        ".x,.y",
		".a\n,\n  .b {}":  ".x,\n  .y",
		".a  /* x */ {}":  ".x,  /* x */ .y",
		".z{} .a, .b\n{}": ".x, .y",
	} {
		root := ParseCSS(css)
		n := root.Nodes[len(root.Nodes)-1]
		if n.SetSelectors([]string{".x", ".y"}); n.Selector != want {
			t.Errorf("%q: %q, want %q", css, n.Selector, want)
		}
	}
	for css, want := range map[string]string{"": ".x, .y", ".z{}": ".x,.y", ".z {}": ".x, .y", ".z  {}": ".x,  .y"} {
		n := NewRule(".a") // made for this stylesheet
		ParseCSS(css).Append(n)
		if n.SetSelectors([]string{".x", ".y"}); n.Selector != want {
			t.Errorf("after %q: %q, want %q", css, n.Selector, want)
		}
	}
}

// TestSettleOrphans: nodes that a plugin put into a rule by hand, without telling
// them so, are printed as before when they are nodes like the others.
func TestSettleOrphans(t *testing.T) {
	found := 0
	configFixtures(t, func(t *testing.T, dir, file string) {
		cfg, err := LoadConfigFile(file, nil)
		if err != nil {
			t.Fatal(err)
		}
		check := func(root *Node) {
			want := Format(root)
			root.Walk(func(n *Node) bool {
				if n.orphan {
					found++
				}
				return true
			})
			root.SettleOrphans()
			root.Walk(func(n *Node) bool {
				if n.orphan {
					t.Errorf("%s%s is still an orphan", n.Selector, n.Prop)
				}
				return true
			})
			root.cache = nil
			if got := Format(root); got != want {
				t.Error(firstDiff(got, want))
			}
		}
		if _, err := BuildWith(cfg, "@tailwind base; @tailwind components; @tailwind utilities;", []string{"app", "page", "card"}, Options{PostCSS: true, Tree: check}); err != nil {
			t.Fatal(err)
		}
	})
	if found == 0 {
		t.Error("no project has an orphan")
	}
}
