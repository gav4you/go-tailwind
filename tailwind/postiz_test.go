package tailwind

import (
	"os"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/cssdiff"
)

func readLines(t *testing.T, path string) []string {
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

// postizConfig has Postiz's plugins as its config does. tailwindcss-rtl is the version that
// Postiz installs, and not that of the port. So these tests also show that a project with
// another version of a plugin keeps its CSS.
func postizConfig(t *testing.T) *Config {
	t.Helper()
	cfg, err := LoadConfigFile("../testdata/postiz/tailwind.config.cjs", nil)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// TestPostizGenerator feeds every candidate Tailwind 3 extracted from
// the Postiz sources (the ones it used and the ones it rejected) and expects
// the reference stylesheets byte for byte, with and without autoprefixer.
func TestPostizGenerator(t *testing.T) {
	for _, tc := range []struct {
		ref    string
		prefix bool
	}{{"../testdata/ref/postiz-noprefix.css", false}, {"../testdata/ref/postiz.css", true}} {
		t.Run(tc.ref[len("../testdata/ref/"):], func(t *testing.T) {
			cands := append(readLines(t, "../testdata/candidates-hit.txt"), readLines(t, "../testdata/candidates-miss.txt")...)
			got, err := BuildWith(postizConfig(t), "@tailwind base;\n@tailwind components;\n@tailwind utilities;\n", cands, Options{Autoprefixer: tc.prefix})
			if err != nil {
				t.Fatal(err)
			}
			ref, err := os.ReadFile(tc.ref)
			if err != nil {
				t.Fatal(err)
			}
			want := strings.ReplaceAll(string(ref), "\r\n", "\n")
			r := cssdiff.Compare(want, got)
			if r.Total() != 0 {
				t.Fatalf("diff vs reference: %s\n%s", r.Summary(), r.Report(20))
			}
			if got != want {
				t.Fatalf("same blocks but bytes differ (%d vs %d)", len(got), len(want))
			}
		})
	}
}

func TestCandidatePermutations(t *testing.T) {
	got := candidatePermutations("bg-red-500/50")
	if len(got) == 0 || got[0] != (permutation{"bg-red-500", "/50"}) {
		t.Fatalf("got %v", got)
	}
	got = candidatePermutations("w-[10px]")
	if len(got) == 0 || got[0] != (permutation{"w", "[10px]"}) {
		t.Fatalf("got %v", got)
	}
}

func TestConsumeEscape(t *testing.T) {
	r := parseSelector(`.grid-cols-\[minmax\(0\2c 1fr\)_auto\]`)
	if n := len(r.sels[0].nodes); n != 1 {
		t.Fatalf("want one class node, got %d: %q", n, r.String())
	}
	if v := r.sels[0].nodes[0].value; v != "grid-cols-[minmax(0,1fr)_auto]" {
		t.Fatalf("value %q", v)
	}
}
