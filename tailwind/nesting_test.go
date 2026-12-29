package tailwind

import (
	"cmp"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestNest compares with what tailwindcss/nesting made: see reference/make-nesting-fixtures.cjs.
func TestNest(t *testing.T) {
	b, err := os.ReadFile("../testdata/nesting.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		CSS     string
		Want    *string
		Sources []int
		Before  string
		Error   string
		Failed  string // a mistake in JavaScript, where Nest goes on
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		root, err := Nest(c.CSS, NestOptions{})
		if c.Want == nil {
			if c.Failed == "" && (err == nil || err.Error() != c.Error) {
				t.Errorf("%s\ngot  %v\nwant %s", c.CSS, err, c.Error)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s\n%v", c.CSS, err)
			continue
		}
		if got := root.String(); got != *c.Want {
			t.Errorf("%s\ngot\n%s\nwant\n%s", c.CSS, got, *c.Want)
		}
		sources := []int{}
		root.Walk(func(n *Node) bool {
			sources = append(sources, n.SourceOffset())
			return true
		})
		if !slices.Equal(sources, c.Sources) {
			t.Errorf("%s\nthe nodes come from %v, want %v", c.CSS, sources, c.Sources)
		}
		before, err := Nest(c.CSS, NestOptions{Step: NestBefore})
		if want := cmp.Or(c.Before, c.CSS); err != nil || before.String() != want {
			t.Errorf("%s\nbefore another plugin\n%s, %v\nwant\n%s", c.CSS, before, err, want)
		}
		after, err := Nest(before.String(), NestOptions{Step: NestAfter})
		if want := strings.ReplaceAll(before.String(), "__apply: ", "@apply "); err != nil || after.String() != want {
			t.Errorf("%s\nafter another plugin\n%s, %v\nwant\n%s", c.CSS, after, err, want)
		}
	}
	// The error says where
	_, err = Nest(".a { x: y } .b { :: { d: e } }", NestOptions{From: "x.css"})
	var mistake *BuildError
	if !errors.As(err, &mistake) {
		t.Fatal(err)
	}
	if reason, at := mistake.Place(); at != 17 || reason != "Missed semicolon" {
		t.Errorf("%s at %d", reason, at)
	}
}
