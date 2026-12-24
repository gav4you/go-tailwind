package jsread

import (
	"strings"
	"testing"
)

// TestNames: a name can have escapes, but only for characters that names have.
func TestNames(t *testing.T) {
	for src, want := range map[string]string{
		`\u03B5`: "ε", `\u{3b5}`: "ε", `a\u00e91`: "aé1", `$\u0061`: "$a", `\u{20BB7}`: "𠮷", `a\u200d`: "a\u200d",
	} {
		_, layout, err := ParseLayout("a.js", "x = "+src)
		if err != nil {
			t.Errorf("%s: %v", src, err)
		} else if got := layout.Names[len("x = ")]; got != want {
			t.Errorf("%s is %q, want %q", src, got, want)
		}
	}
	const none, invalid = "an escape in a name that needs none", "invalid escape"
	for src, want := range map[string]string{
		`\u0031a`: invalid + " in a name", `a\u0020`: invalid + " in a name", `\ud842\udfb7`: invalid + " in a name", `a\u{110000}`: invalid, `a\u{}`: invalid,
		`a\u00zz`: invalid, `a\u00`: "incomplete escape", `a\x61`: `unexpected character '\\'`, `\`: `unexpected character '\\'`,
		`tru\u0065`: none, `\u0061sync () => 1`: none, `\u0061`: none,
	} {
		_, err := Parse("a.js", "x = "+src)
		if err == nil || !strings.HasSuffix(err.Error(), ": "+want) {
			t.Errorf("%s: %v, want %s", src, err, want)
		}
	}
}
