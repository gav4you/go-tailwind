package tailwind

import (
	"cmp"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestPrefixes writes the prefixes for the examples in reference/fuzz/autoprefixer.txt,
// some for more than one list of browsers, and expects what the autoprefixer in npm
// tailwindcss makes of them (reference/fuzz/autoprefixer.mjs).
func TestPrefixes(t *testing.T) { testPrefixes(t, "../testdata/autoprefixer/examples.json") }

// TestRandomPrefixes does the same with random stylesheets for random browsers.
// AUTOPREFIXER_CASES names a recording of others.
func TestRandomPrefixes(t *testing.T) {
	testPrefixes(t, cmp.Or(os.Getenv("AUTOPREFIXER_CASES"), "../testdata/random/autoprefixer.json.gz"))
}

func testPrefixes(t *testing.T, recording string) {
	type stylesheet struct{ CSS, Browsers, Selected, Error, Prefixed string }
	var recorded struct {
		Version string
		Cases   []stylesheet
	}
	readJSON(t, recording, &recorded)
	if recorded.Version != Version || len(recorded.Cases) == 0 {
		t.Fatalf("%d stylesheets of Tailwind %s", len(recorded.Cases), recorded.Version)
	}
	// Those for the same browsers together, because their tables take longer than a stylesheet
	stylesheets := map[string][]stylesheet{}
	for _, c := range recorded.Cases {
		stylesheets[c.Browsers] = append(stylesheets[c.Browsers], c)
	}
	for browsers, cases := range stylesheets {
		t.Run(browsers, func(t *testing.T) {
			t.Parallel()
			selected, err := trySelect([]string{browsers})
			if message := cases[0].Error; message != "" {
				if err == nil || err.Error() != "browserslist: "+message {
					t.Errorf("got error %v, want %s", err, message)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if want := cases[0].Selected; want != "" && strings.Join(slices.Sorted(slices.Values(selected)), ", ") != want {
				t.Fatalf("got %q\nwant %s", selected, want)
			}
			prefixes := newAPPrefixes(loadAPData(), selected)
			for _, c := range cases {
				if got, err := tryPrefixes(c.CSS, prefixes); err != nil || got != c.Prefixed {
					t.Errorf("%v\n in   %s\n got  %s\n want %s", err, c.CSS, got, c.Prefixed)
				}
			}
		})
	}
}

func tryPrefixes(css string, prefixes *apPrefixes) (prefixed string, err error) {
	defer catchBuildError(&err)
	root := parseCSSFile(css, "input.css")
	autoprefixWith(prefixes, root)
	return Format(root), nil
}
