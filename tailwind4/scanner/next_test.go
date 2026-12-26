package scanner_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// TestNext compares the scanner with Tailwind's main branch, as the test of the same
// name in tailwind4 does with the compiler.
func TestNext(t *testing.T) {
	files, err := filepath.Glob("../../testdata/tailwind4/next/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var data struct {
			Texts []struct {
				Text, Extension string
				Names           []string
			}
		}
		if err := json.Unmarshal(b, &data); err != nil {
			t.Fatal(err)
		}
		for _, r := range data.Texts {
			if got := scanner.Extract([]byte(r.Text), r.Extension); !slices.Equal(got, r.Names) {
				t.Errorf("%s: %s: %q\n%s", filepath.Base(file), r.Extension, r.Text, difference(got, r.Names))
			}
		}
	}
}
