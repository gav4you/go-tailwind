package gotw

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gav4you/go-tailwind/internal/cssdiff"
)

// TestTemplColors (decision 10e): a templ page with modern colours in
// arbitrary values and an input sheet with modern colours in hand-written
// CSS build through gotw.Build to Tailwind 3.4.17's PostCSS output and,
// through the Next pipeline, to npm lightningcss 1.33.0's, byte for byte.
// The expected output is made by reference/make-color-fixtures.cjs.
func TestTemplColors(t *testing.T) {
	const dir = "../testdata/templ-colors"
	b, err := os.ReadFile(filepath.Join(dir, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		CSS     string `json:"css"`
		NextCSS string `json:"nextCss"`
	}
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	for pl, ref := range map[Pipeline]string{PostCSS: want.CSS, Next: want.NextCSS} {
		t.Run(string(pl), func(t *testing.T) {
			res, err := Build(Options{ConfigPath: "../testdata/default-resolved-config.json", Content: []string{"./**/*.templ"},
				Dir: dir, Input: filepath.Join(dir, "input.css"), Pipeline: pl})
			if err != nil {
				t.Fatal(err)
			}
			if res.CSS == ref {
				return
			}
			r := cssdiff.Compare(ref, res.CSS)
			t.Errorf("%d of %d blocks differ\nmissing %v\nextra %v\nchanged %v\nmisordered %v",
				r.Total(), r.RefBlocks, r.Missing, r.Extra, r.Changed, r.Misordered)
		})
	}
}
