package tailwind

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
)

// TestExtractorCases compares ExtractLine with Tailwind's defaultExtractor
// output (order and duplicates included) for hand-written lines
// (reference/extractor-lines.txt, dumped by reference/dump-extractor.cjs).
func TestExtractorCases(t *testing.T) {
	b, err := os.ReadFile("../testdata/extractor-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Line string   `json:"line"`
		Out  []string `json:"out"`
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	e := NewExtractor(&Config{Separator: ":"})
	for _, c := range cases {
		var got []string
		for _, m := range e.ExtractLine(c.Line) {
			if m != "!*" {
				got = append(got, m)
			}
		}
		if !reflect.DeepEqual(got, c.Out) && !(len(got) == 0 && len(c.Out) == 0) {
			t.Errorf("line %q\n got  %q\n want %q", c.Line, got, c.Out)
		}
	}
}

// TestExtractorRandom compares ExtractLine with Tailwind's defaultExtractor
// on random lines (reference/dump-extractor.cjs), by a hash of the output.
func TestExtractorRandom(t *testing.T) {
	b, err := os.ReadFile("../testdata/extractor-random.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Lines   []string
		Configs []struct {
			Separator, Prefix string
			Out               []string
		}
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases.Configs {
		e := NewExtractor(&Config{Separator: c.Separator, Prefix: c.Prefix})
		wrong := 0
		for i, line := range cases.Lines {
			got := e.ExtractLine(line)
			if hash := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(got, "\n"))))[:12]; hash != c.Out[i] {
				if wrong++; wrong <= 3 {
					t.Errorf("separator %q, prefix %q, line %d %q: output differs from Tailwind's extractor\n got %d %q", c.Separator, c.Prefix, i, line, len(got), got)
				}
			}
		}
		if wrong > 0 {
			t.Errorf("separator %q, prefix %q: %d of %d lines differ", c.Separator, c.Prefix, wrong, len(cases.Lines))
		}
	}
}

// TestExtractorSeparators: Tailwind throws for these separators, because they
// make an invalid regular expression. Here they work like any other.
func TestExtractorSeparators(t *testing.T) {
	for _, sep := range []string{"+", "*", "(", ")", "[", `\`, "{2}", "(?:"} {
		class := "hover" + sep + "p-2"
		if got := NewExtractor(&Config{Separator: sep}).ExtractLine(class); !slices.Contains(got, class) {
			t.Errorf("separator %q: found %q, not %q", sep, got, class)
		}
	}
}

// TestExtractorLongLines: lines without a space. The first three took time with
// the second or third power of their length. The last ended the process, because
// a group in the patterns repeated too often.
func TestExtractorLongLines(t *testing.T) {
	e := NewExtractor(&Config{Separator: ":"})
	for _, c := range []struct {
		begin, part string
		times       int
		end         string
		names       int
	}{
		{"", "[a:", 100_000, "", 400_000},
		{"", "a:", 100_000, "", 400_002},
		{"", ":", 200_000, "", 0},
		{"x", "-a", 1_000_000, "-[", 6},
	} {
		if got := e.ExtractLine(c.begin + strings.Repeat(c.part, c.times) + c.end); len(got) != c.names {
			t.Errorf("%s, %d times %s, %s: %d names, want %d", c.begin, c.times, c.part, c.end, len(got), c.names)
		}
	}
}

// TestJSRegexRandom compares the engine the extractor runs on with Node, on
// random regular expressions (reference/dump-extractor.cjs).
func TestJSRegexRandom(t *testing.T) {
	b, err := os.ReadFile("../testdata/jsregex-random.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Source string
		Inputs []string
		Out    [][]string
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	wrong := 0
	for _, c := range cases {
		re, err := compileJSRegex(c.Source)
		if err != nil {
			t.Errorf("/%s/: %v", c.Source, err)
			continue
		}
		for i, input := range c.Inputs {
			if got := re.MatchAll(input); !slices.Equal(got, c.Out[i]) {
				if wrong++; wrong <= 10 {
					t.Errorf("/%s/g on %q: got %q, want %q", c.Source, input, got, c.Out[i])
				}
			}
		}
	}
	if wrong > 0 {
		t.Errorf("%d of %d inputs differ", wrong, 4*len(cases))
	}
}

// TestPostizExtractor needs the read-only Postiz clone (not in git) and
// checks that globbing + extraction reproduce Tailwind's candidate set.
func TestPostizExtractor(t *testing.T) {
	src := "../reference/postiz-src"
	fe := filepath.Join(src, "apps", "frontend")
	if _, err := os.Stat(fe); err != nil {
		t.Skip("reference/postiz-src not present")
	}
	files, err := GlobFiles(fe, []string{"./src/**/*.{ts,tsx,html}", "../../libraries/**/*.{ts,tsx,html}"})
	if err != nil {
		t.Fatal(err)
	}
	if want, err := os.ReadFile("../reference/out/postiz-files.txt"); err == nil {
		absSrc, _ := filepath.Abs(src)
		var rel []string
		for _, f := range files {
			r, _ := filepath.Rel(absSrc, filepath.FromSlash(f))
			rel = append(rel, filepath.ToSlash(r))
		}
		sort.Strings(rel)
		if got := strings.Join(rel, "\n") + "\n"; got != strings.ReplaceAll(string(want), "\r\n", "\n") {
			t.Fatalf("file list differs from fast-glob (%d files vs %d lines)", len(rel), strings.Count(string(want), "\n"))
		}
	}
	set, err := ExtractFiles(&Config{Separator: ":"}, files)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for _, f := range []string{"../testdata/candidates-hit.txt", "../testdata/candidates-miss.txt"} {
		for _, l := range readLines(t, f) {
			want[l] = true
		}
	}
	delete(set, "")
	var missing, extra []string
	for k := range want {
		if !set[k] {
			missing = append(missing, k)
		}
	}
	for k := range set {
		if !want[k] {
			extra = append(extra, k)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing)+len(extra) > 0 {
		lim := func(s []string) []string {
			if len(s) > 15 {
				return s[:15]
			}
			return s
		}
		t.Fatalf("%d files; candidates: missing %d %q, extra %d %q", len(files), len(missing), lim(missing), len(extra), lim(extra))
	}
	t.Logf("%d files, %d candidates: identical to Tailwind's", len(files), len(set))
}

// TestTailwindExtractorTests runs Tailwind's own extractor tests
// (tests/default-extractor.test.js, exported by
// reference/dump-tailwind-extractor-tests.cjs): the Go extractor must give
// exactly the real extractor's output for each input (order and duplicates
// included), which also satisfies every toContain / not.toContain there.
func TestTailwindExtractorTests(t *testing.T) {
	b, err := os.ReadFile("../testdata/tailwind-extractor-tests.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Input        string
		Out                []string
		Includes, Excludes []string
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	e := NewExtractor(&Config{Separator: ":"})
	n := 0
	for _, c := range cases {
		got := e.ExtractLine(c.Input)
		has := map[string]bool{}
		for _, g := range got {
			has[g] = true
		}
		for _, s := range c.Includes {
			if !has[s] {
				t.Errorf("%s: missing %q", c.Name, s)
			}
			n++
		}
		for _, s := range c.Excludes {
			if has[s] {
				t.Errorf("%s: unexpected %q", c.Name, s)
			}
			n++
		}
		if !reflect.DeepEqual(got, c.Out) && !(len(got) == 0 && len(c.Out) == 0) {
			t.Errorf("%s: output differs from Tailwind's extractor\n got  %d %q\n want %d %q", c.Name, len(got), got, len(c.Out), c.Out)
		}
	}
	t.Logf("%d cases, %d assertions", len(cases), n)
}
