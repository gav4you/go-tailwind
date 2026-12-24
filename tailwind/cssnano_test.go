package tailwind

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// TestMinify minifies the examples in reference/fuzz/cssnano.txt, some for more
// than one list of browsers, and expects what the cssnano in npm tailwindcss makes
// of them (reference/fuzz/cssnano.mjs).
func TestMinify(t *testing.T) {
	f, err := os.Open("../testdata/minify.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	testMinify(t, f)
}

// TestRandomMinify does the same with random stylesheets. CSSNANO_CASES names a
// recording of others.
func TestRandomMinify(t *testing.T) {
	file := "../testdata/random/cssnano.json.gz"
	if other := os.Getenv("CSSNANO_CASES"); other != "" {
		file = other
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	testMinify(t, z)
}

func testMinify(t *testing.T, recording io.Reader) {
	var recorded struct {
		Version string
		Cases   []struct{ CSS, Browsers, Minified string }
	}
	if err := json.NewDecoder(recording).Decode(&recorded); err != nil {
		t.Fatal(err)
	}
	if recorded.Version != Version || len(recorded.Cases) == 0 {
		t.Fatalf("%d stylesheets of Tailwind %s", len(recorded.Cases), recorded.Version)
	}
	for i, c := range recorded.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			got, err := minifyFor(c.CSS, c.Browsers)
			if err != nil || got != c.Minified {
				t.Errorf("for %s: %v\n in   %s\n got  %s\n want %s", c.Browsers, err, c.CSS, got, c.Minified)
			}
		})
	}
}

// minifyFor minifies a stylesheet without looking for anything else in it.
func minifyFor(css, browsers string) (minified string, err error) {
	defer catchBuildError(&err)
	c := &Context{opts: Options{From: "minify/input.css", ReadFile: func(path string) ([]byte, error) {
		if filepath.Base(path) == ".browserslistrc" {
			return []byte(browsers), nil
		}
		return nil, fs.ErrNotExist
	}}}
	root := parseCSSFile(css, "input.css")
	c.minify(root)
	return Format(root), nil
}
