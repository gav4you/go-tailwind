package gotw

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gav4you/go-tailwind/internal/cssdiff"
)

// templVariantsRatchet is how many blocks of the variant fixture may still
// differ, by pipeline (PM decision 10d).
var templVariantsRatchet = map[Pipeline]int{PostCSS: 0, Next: 0}

// TestTemplVariants (PM decision 10d): a templ file holding Tailwind
// 3.4.17's whole variant list (each variant and value, arbitrary values and
// variants, stacked pairs and triples, with !, negative and arbitrary
// utilities), made by reference/make-variant-fixture.cjs, builds through
// gotw.Build as templ content to Tailwind's PostCSS output and, through the
// Next pipeline, to npm lightningcss 1.33.0's.
func TestTemplVariants(t *testing.T) {
	const dir = "../testdata/templ-variants"
	b, err := os.ReadFile(filepath.Join(dir, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Candidates int    `json:"candidates"`
		CSS        string `json:"css"`
		NextCSS    string `json:"nextCss"`
	}
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(t.TempDir(), "input.css")
	if err := os.WriteFile(input, []byte("@tailwind utilities;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, pl := range []Pipeline{PostCSS, Next} {
		res, err := Build(Options{ConfigPath: "../testdata/default-resolved-config.json", Content: []string{"./**/*.templ"},
			Dir: dir, Input: input, Pipeline: pl})
		if err != nil {
			t.Fatal(err)
		}
		ref := want.CSS
		if pl == Next {
			ref = want.NextCSS
		}
		r := cssdiff.Compare(ref, res.CSS)
		t.Logf("%s: %d candidates; twdiff total %d (missing %d, extra %d, changed %d, misordered %d) of %d blocks; byte-identical %v",
			pl, res.Candidates, r.Total(), len(r.Missing), len(r.Extra), len(r.Changed), len(r.Misordered), r.RefBlocks, r.ByteEqual)
		for i, m := range r.Missing {
			if i < 10 {
				t.Logf("  missing %v", m)
			}
		}
		for i, m := range r.Extra {
			if i < 10 {
				t.Logf("  extra %v", m)
			}
		}
		for i, m := range r.Changed {
			if i < 10 {
				t.Logf("  changed %v", m)
			}
		}
		if r.Total() > templVariantsRatchet[pl] {
			t.Errorf("%s: %d blocks differ, ratchet is %d", pl, r.Total(), templVariantsRatchet[pl])
		}
	}
}
