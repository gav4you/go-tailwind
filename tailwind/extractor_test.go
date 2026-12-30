package tailwind

import (
	"cmp"
	"encoding/json"
	"fmt"
	"iter"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestExtractorCases compares what is found in hand-written lines
// (reference/extractor-lines.txt) with what Tailwind's defaultExtractor finds
// (reference/dump-extractor.cjs).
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
		checkFound(t, e, c.Line, c.Out)
	}
}

// checkFound compares what is found in a line with what Tailwind finds: all of it in its
// order, and the names that a build looks for. "!*" is none of them.
func checkFound(t *testing.T, e *Extractor, line string, want []string) {
	t.Helper()
	want = slices.Collect(withoutBareStar(want))
	if got := slices.Collect(withoutBareStar(e.ExtractLine(line))); !slices.Equal(got, want) {
		t.Errorf("line %q\n got  %q\n want %q", line, got, want)
	}
	names := func(found iter.Seq[string]) []string { return slices.Compact(slices.Sorted(found)) }
	if got, want := names(e.candidates(line)), names(slices.Values(want)); !slices.Equal(got, want) {
		t.Errorf("line %q, for a build\n got  %q\n want %q", line, got, want)
	}
}

// TestExtractorRandom does the same with random texts as pages have them, for more than
// one separator and prefix. The expressions of the extractor run on an engine of their own,
// so it also compares that one with Node, on random regular expressions.
// reference/fuzz/extractor.mjs records both. EXTRACTOR_CASES names a recording of others.
func TestExtractorRandom(t *testing.T) {
	var recorded struct {
		Version string
		Texts   []struct {
			Separator, Prefix, Text string
			Found                   [][]string // in each line
		}
		Regexes []struct {
			Source  string
			Inputs  []string
			Matches [][]string
		}
	}
	readJSON(t, cmp.Or(os.Getenv("EXTRACTOR_CASES"), "../testdata/random/extractor.json.gz"), &recorded)
	if recorded.Version != Version || len(recorded.Texts) == 0 || len(recorded.Regexes) == 0 {
		t.Fatalf("%d texts and %d expressions of Tailwind %s", len(recorded.Texts), len(recorded.Regexes), recorded.Version)
	}
	extractors := map[[2]string]*Extractor{}
	for i, c := range recorded.Texts {
		config := [2]string{c.Separator, c.Prefix}
		if extractors[config] == nil {
			extractors[config] = NewExtractor(&Config{Separator: c.Separator, Prefix: c.Prefix})
		}
		t.Run(fmt.Sprintf("text %d, separator %q, prefix %q", i, c.Separator, c.Prefix), func(t *testing.T) {
			t.Parallel()
			lines := slices.Collect(jsLines(c.Text))
			if len(lines) != len(c.Found) {
				t.Fatalf("%d lines, want %d", len(lines), len(c.Found))
			}
			for i, line := range lines {
				checkFound(t, extractors[config], line, c.Found[i])
			}
		})
	}
	for i, c := range recorded.Regexes {
		t.Run(fmt.Sprintf("expression %d", i), func(t *testing.T) {
			t.Parallel()
			re, err := compileJSRegex(c.Source)
			if err != nil {
				t.Fatalf("/%s/: %v", c.Source, err)
			}
			for i, input := range c.Inputs {
				if got := re.MatchAll(input); !slices.Equal(got, c.Matches[i]) {
					t.Errorf("/%s/g on %q: got %q, want %q", c.Source, input, got, c.Matches[i])
				}
			}
		})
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

// TestJSRegexLeast: what an expression still needs has to be there before it tries all
// ways to get to it. This one took half a minute, and takes no time in Node.
func TestJSRegexLeast(t *testing.T) {
	start := time.Now()
	found := mustJSRegex(`((?:(?:\w?)*|\w?)+?\s?)+([ab]c+){2}\s+c`).MatchAll("acacabbbb")
	if took := time.Since(start); len(found) > 0 || took > 5*time.Second {
		t.Errorf("found %q after %v", found, took)
	}
}

// TestJSRegexLongRuns: a repeat that takes 32 units or more has code of its own, see repeatLong.
// Go's regexp finds the same with these expressions.
func TestJSRegexLongRuns(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	pick := func(of ...string) string { return of[rnd.IntN(len(of))] }
	some := 0
	for range 3000 {
		source, input := "", ""
		for range 1 + rnd.IntN(3) {
			source += pick("a", "[ab]", "[^b]", `\w`, `\S`) + pick("*", "+", "*?", "+?", "{3,}", "{40,}", "{35,}?")
		}
		source += pick("b", "c", "ab", "a", "$")
		for range 1 + rnd.IntN(4) {
			input += strings.Repeat(pick("a", "a", "ab"), rnd.IntN(60)) + pick("", "b", "c", " ")
		}
		if want := regexp.MustCompile(source).FindString(input); want != "" {
			some++
			if got := mustJSRegex(source).MatchAll(input); got[0] != want {
				t.Errorf("/%s/ on %q: got %q, want %q", source, input, got[0], want)
			}
		} else if strings.HasSuffix(source, "$") {
			continue // it can match nothing at the end
		} else if got := mustJSRegex(source).MatchAll(input); len(got) > 0 {
			t.Errorf("/%s/ on %q: got %q, want nothing", source, input, got[0])
		}
	}
	if some < 1000 {
		t.Errorf("only %d of them match", some)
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
		has := map[string]bool{}
		for _, found := range e.ExtractLine(c.Input) {
			has[found] = true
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
		checkFound(t, e, c.Input, c.Out)
	}
	t.Logf("%d cases, %d assertions", len(cases), n)
}
