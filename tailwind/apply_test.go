package tailwind

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/gav4you/go-tailwind/internal/cssdiff"
	"os"
	"strings"
	"testing"
)

// TestApplyFixtures runs the self-written @apply cases in testdata/apply
// (expected output from the Tailwind 3.4.17 CLI, see
// reference/make-apply-fixtures.cjs) with the default config.
func TestApplyFixtures(t *testing.T) { runCLIFixtures(t, "apply", false) }

// TestAutoprefixerFixtures runs the self-written autoprefixer cases (CLI
// output with its default autoprefixer pass).
func TestAutoprefixerFixtures(t *testing.T) { runCLIFixtures(t, "autoprefixer", false) }

// TestExtractorE2EFixtures runs the two end-to-end cases of Tailwind's
// tests/extractor-edge-cases.test.js (inputs copied verbatim) through the CLI.
func TestExtractorE2EFixtures(t *testing.T) { runCLIFixtures(t, "extractor-e2e", false) }

// TestPostCSSFixtures runs all fixture inputs through the PostCSS-plugin
// pipeline (expected-postcss.json: postcss([tailwindcss(config)]) output).
func TestPostCSSFixtures(t *testing.T) {
	for _, dir := range []string{"apply", "autoprefixer", "extractor-e2e"} {
		t.Run(dir, func(t *testing.T) { runCLIFixtures(t, dir, true) })
	}
}

func runCLIFixtures(t *testing.T, dir string, postcss bool) {
	expFile := "expected.json"
	if postcss {
		expFile = "expected-postcss.json"
	}
	var cases []struct {
		Name, CSS, Content string
		Autoprefixer       bool
	}
	var expected map[string]struct{ CSS, Error string }
	for path, v := range map[string]any{"../testdata/" + dir + "/cases.json": &cases, "../testdata/" + dir + "/" + expFile: &expected} {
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
			opts := Options{Autoprefixer: c.Autoprefixer}
			if postcss {
				opts = Options{PostCSS: true}
			}
			got, err := BuildWith(cfg, c.CSS, cands, opts)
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

// TestPostizPipeline builds Postiz's global.scss output (testdata/ref/
// global.css) the way Postiz's own pipeline runs Tailwind: as a PostCSS
// plugin from apps/frontend/postcss.config.mjs (reference/make-pipeline.cjs),
// and expects testdata/ref/postiz-pipeline.css byte for byte.
func TestPostizPipeline(t *testing.T) {
	// global.css: sass "expanded" (reference/make-pipeline.cjs);
	// global.min.css: sass "compressed", what Postiz's Turbopack build feeds
	// Tailwind (reference/make-shipped.cjs).
	for in, want := range map[string]string{
		"global.css":     "postiz-pipeline.css",
		"global.min.css": "postiz-pipeline.min.css",
	} {
		t.Run(in, func(t *testing.T) {
			src, err := os.ReadFile("../testdata/ref/" + in)
			if err != nil {
				t.Fatal(err)
			}
			exp, err := os.ReadFile("../testdata/ref/" + want)
			if err != nil {
				t.Fatal(err)
			}
			var cands []string
			for _, f := range []string{"../testdata/candidates-hit.txt", "../testdata/candidates-miss.txt"} {
				cands = append(cands, readLines(t, f)...)
			}
			got, err := BuildWith(postizConfig(t), strings.ReplaceAll(string(src), "\r\n", "\n"), cands, Options{PostCSS: true})
			if err != nil {
				t.Fatal(err)
			}
			if w := strings.ReplaceAll(string(exp), "\r\n", "\n"); got != w {
				r := cssdiff.Compare(w, got)
				t.Fatalf("differs from Postiz's PostCSS pipeline: %s\n%s", r.Summary(), r.Report(10))
			}
		})
	}
}

// TestPostizGlobalApply builds Postiz's global.scss as compiled by
// reference/compile-global.cjs (committed as testdata/ref/global.css, PM
// decision 7; it holds the 35 live @apply rules) with the Postiz candidates
// and expects the Tailwind CLI's output byte for byte. The CLI outputs are
// not committed: when reference/out/ has them they are compared directly,
// otherwise the output must match their recorded sha256 and size.
func TestPostizGlobalApply(t *testing.T) {
	in, err := os.ReadFile("../testdata/ref/global.css")
	if err != nil {
		t.Fatal(err)
	}
	var cands []string
	for _, f := range []string{"../testdata/candidates-hit.txt", "../testdata/candidates-miss.txt"} {
		cands = append(cands, readLines(t, f)...)
	}
	for _, tc := range []struct {
		ref    string
		prefix bool
		size   int
		sha    string
	}{
		{"global-tw-noprefix.css", false, 617832, "9d67d7e9001c08b89489600f6d09adf51091b8ca052c8611998680473cf17b9c"},
		{"global-tw.css", true, 618309, "26b8bd3df2101ae46362d0cc582871f2abc596efae8973a2652319660768f69b"},
	} {
		t.Run(tc.ref, func(t *testing.T) {
			got, err := BuildWith(postizConfig(t), strings.ReplaceAll(string(in), "\r\n", "\n"), cands, Options{Autoprefixer: tc.prefix})
			if err != nil {
				t.Fatal(err)
			}
			if want, err := os.ReadFile("../reference/out/" + tc.ref); err == nil {
				if got != strings.ReplaceAll(string(want), "\r\n", "\n") {
					t.Fatalf("global.scss output differs from Tailwind (%d vs %d bytes); see cmd/twdiff", len(got), len(want))
				}
			}
			if sum := sha256.Sum256([]byte(got)); len(got) != tc.size || hex.EncodeToString(sum[:]) != tc.sha {
				t.Fatalf("output (%d bytes, sha256 %x) differs from the recorded Tailwind output (%d bytes, %s)", len(got), sum, tc.size, tc.sha)
			}
		})
	}
}
