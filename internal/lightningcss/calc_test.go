package lightningcss

import (
	"strings"
	"testing"
)

// TestSums adds sums with nothing in common. Version 1.33.0 of lightningcss
// crashes on them, so what is expected here is from the tests of the version
// after it.
func TestSums(t *testing.T) {
	for value, want := range map[string]string{
		"calc((100dvh - 10.5rem) + (4vh + 230px))": "calc(100dvh - 10.5rem + 4vh + 230px)",
		"calc((1px + 1%) - (2em + 3vw))":           "calc(1px + 1% - 2em - 3vw)",
		// Version 1.33.0 reads these, too
		"calc((1em - 2px) + (3px - 4em))":                     "calc(1px - 3em)",
		"calc((1 + 2px) + (3 + 4px))":                         "calc(4 + 6px)",
		"calc((2px + max(1em, 2vw)) - (2px + min(1px, 1vw)))": "calc(max(1em,2vw) - min(1px,1vw))",
	} {
		got, err := Optimize(".a { width: "+value+" }", true, Browsers{})
		if err != nil {
			t.Fatal(err)
		}
		if want := ".a{width:" + want + "}"; strings.TrimSpace(got) != want {
			t.Errorf("%s:\ngot  %s\nwant %s", value, got, want)
		}
	}
}
