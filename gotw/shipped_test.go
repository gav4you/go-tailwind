package gotw

import (
	"os"
	"strings"
	"testing"

	"github.com/gav4you/go-tailwind/internal/cssdiff"
)

func lines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// TestShippedSheet runs the Next pipeline end to end: Postiz's global.scss
// compiled by sass "compressed" (testdata/ref/global.min.css,
// reference/make-shipped.cjs) -> Tailwind as a PostCSS plugin -> the
// lightningcss minify of Next 16's Turbopack build. The result must be the
// stylesheet the pinned Postiz image ships, byte for byte (PM decision 9a).
// The candidates are Tailwind's own for Postiz's content
// (reference/dump-candidates.cjs), so the read-only Postiz clone is not needed.
func TestShippedSheet(t *testing.T) {
	cands := append(lines(t, "../testdata/candidates-hit.txt"), lines(t, "../testdata/candidates-miss.txt")...)
	res, err := Build(Options{
		ConfigPath: "../testdata/postiz-resolved-config.json",
		Plugins:    []string{"tailwind-scrollbar", "tailwindcss-rtl", "postiz-child"},
		Input:      "../testdata/ref/global.min.css",
		Candidates: cands,
		Pipeline:   Next,
	})
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../testdata/ref/shipped/0hyfa9l_9i0cn.css")
	if err != nil {
		t.Fatal(err)
	}
	if res.CSS != string(want) {
		r := cssdiff.Compare(string(want), res.CSS)
		t.Fatalf("differs from the shipped sheet: %s\n%s", r.Summary(), r.Report(10))
	}
}
