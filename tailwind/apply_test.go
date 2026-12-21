package tailwind

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestApplyFixtures runs the self-written @apply cases in testdata/apply
// (expected output from the Tailwind 3.4.17 CLI, see
// reference/make-apply-fixtures.cjs) with the default config.
func TestApplyFixtures(t *testing.T) {
	var cases []struct{ Name, CSS, Content string }
	var expected map[string]struct{ CSS, Error string }
	for path, v := range map[string]any{"../testdata/apply/cases.json": &cases, "../testdata/apply/expected.json": &expected} {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			cfg, err := LoadResolvedConfigFile("../testdata/default-resolved-config.json")
			if err != nil {
				t.Fatal(err)
			}
			set := map[string]bool{}
			NewExtractor(cfg).AddContent(c.Content, set)
			var cands []string
			for k := range set {
				cands = append(cands, k)
			}
			got, err := Build(cfg, c.CSS, cands)
			want := expected[c.Name]
			if want.Error != "" {
				if err == nil || !strings.Contains(want.Error, err.Error()) {
					t.Fatalf("want error %q, got %v", want.Error, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != want.CSS {
				t.Errorf("mismatch\n--- want\n%s\n--- got\n%s", want.CSS, got)
			}
		})
	}
}

// TestPostizGlobalApply builds Postiz's global.scss (compiled by
// reference/compile-global.cjs; it holds the 35 live @apply rules) with the
// Postiz candidates and expects the Tailwind CLI's output byte for byte.
// Skips when the compiled files (ignored, AGPL content) are not present.
func TestPostizGlobalApply(t *testing.T) {
	in, err1 := os.ReadFile("../reference/out/global.css")
	want, err2 := os.ReadFile("../reference/out/global-tw-noprefix.css")
	if err1 != nil || err2 != nil {
		t.Skip("run reference/compile-global.cjs first")
	}
	var cands []string
	for _, f := range []string{"../testdata/candidates-hit.txt", "../testdata/candidates-miss.txt"} {
		cands = append(cands, readLines(t, f)...)
	}
	got, err := Build(postizConfig(t), string(in), cands)
	if err != nil {
		t.Fatal(err)
	}
	if got != strings.ReplaceAll(string(want), "\r\n", "\n") {
		t.Fatalf("global.scss output differs from Tailwind (%d vs %d bytes); see cmd/twdiff", len(got), len(want))
	}
}
