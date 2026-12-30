package prettiercss

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestFormat compares with what Prettier writes, which reference/upgrade/prettier.mjs
// records. The tests need no Node.
func TestFormat(t *testing.T) {
	f, err := os.Open("../../testdata/tailwind4/upgrade-prettier.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Cases [][2]any // a stylesheet, and the result: nil for an error, and 0 if Prettier never ends
	}
	if err := json.NewDecoder(z).Decode(&data); err != nil {
		t.Fatal(err)
	}
	if len(data.Cases) < 3000 {
		t.Fatalf("only %d stylesheets", len(data.Cases))
	}
	for _, c := range data.Cases {
		css := c[0].(string)
		got, err := format(css, true)
		switch want := c[1].(type) {
		case nil:
			if err == nil {
				t.Errorf("%q\n got %q\nwant an error", css, got)
			}
		case string:
			if err != nil {
				t.Errorf("%q\n got the error %v\nwant %q", css, err, want)
			} else if got != want {
				t.Errorf("%q\n got %q\nwant %q", css, got, want)
			}
		}
	}
}

// TestBetter has what Prettier 3.9.6 gets wrong.
func TestBetter(t *testing.T) {
	for _, c := range [][2]string{
		// It breaks these comments
		{`@import /* a */;`, "@import /* a */;\n"},
		{`@supports  /* a */ (display:grid){}`, "@supports /* a */ (display: grid) {\n}\n"},
		{`a{*zoom:1 /* a */ 2}`, "a {\n  *zoom: 1 /* a */ 2;\n}\n"},
		// It never comes back from these
		{`| {a:b}`, "| {\n  a: b;\n}\n"},
		{`a| b{c:d}`, "a| b {\n  c: d;\n}\n"},
		{`@media url("(")  {a{b:c}}`, "@media url(\"(\") {\n  a {\n    b: c;\n  }\n}\n"},
	} {
		if got, err := Format(c[0]); err != nil || got != c[1] {
			t.Errorf("%q\n got %q, %v\nwant %q", c[0], got, err, c[1])
		}
	}
}

func TestDeep(t *testing.T) {
	for _, css := range []string{
		strings.Repeat("a{", 5000) + strings.Repeat("}", 5000),
		"a{b:" + strings.Repeat("(", 5000) + strings.Repeat(")", 5000) + "}",
		strings.Repeat(":not(", 5000) + strings.Repeat(")", 5000) + "{}",
	} {
		if _, err := Format(css); err != nil {
			t.Error(err)
		}
	}
}
