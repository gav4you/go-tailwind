package gotw

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gav4you/go-tailwind/internal/cssdiff"
)

// TestConfigFiles builds the projects in testdata/config from their own
// tailwind.config.js or .ts, and expects what the Tailwind CLI writes for them
// (reference/make-config-fixtures.cjs).
func TestConfigFiles(t *testing.T) {
	dirs, _ := filepath.Glob("../testdata/config/*/expected.css")
	if len(dirs) == 0 {
		t.Fatal("no fixtures")
	}
	for _, f := range dirs {
		dir := filepath.Dir(f)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			want, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			o := Options{Dir: dir, Input: filepath.Join(dir, "input.css")}
			if _, err := os.Stat(o.Input); err != nil {
				o.Input = "../testdata/config/input.css"
			}
			if more, _ := filepath.Glob(dir + "/config/tailwind.config.*"); len(more) > 0 {
				o.ConfigPath = more[0]
			}
			res, err := Build(o)
			if err != nil {
				t.Fatal(err)
			}
			if res.CSS != string(want) {
				r := cssdiff.Compare(string(want), res.CSS)
				t.Errorf("differs from Tailwind's CSS: %s\n%s", r.Summary(), r.Report(5))
			}
		})
	}
}
