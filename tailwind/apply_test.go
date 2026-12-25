package tailwind

import (
	"crypto/sha256"
	"encoding/hex"
	"github.com/gav4you/go4wind/internal/cssdiff"
	"os"
	"strings"
	"testing"
)

// TestApplyFixtures runs the self-written @apply cases in testdata/apply
// (expected output from the Tailwind 3 CLI, see
// reference/make-apply-fixtures.cjs) with the default config.
func TestApplyFixtures(t *testing.T) { runCLIFixtures(t, "apply", false) }

// TestAutoprefixerFixtures runs the self-written autoprefixer cases (CLI
// output with its default autoprefixer pass).
func TestAutoprefixerFixtures(t *testing.T) { runCLIFixtures(t, "autoprefixer", false) }

// TestExtractorE2EFixtures runs the two end-to-end cases of Tailwind's
// tests/extractor-edge-cases.test.js (inputs copied verbatim) through the CLI.
func TestExtractorE2EFixtures(t *testing.T) { runCLIFixtures(t, "extractor-e2e", false) }

// TestLayerFixtures runs the custom @layer cases: self-written ones, then
// random stylesheets (random-*).
func TestLayerFixtures(t *testing.T) { runCLIFixtures(t, "layers", false) }

// TestApplyOutsideRule: these filled the stack, or lost the @apply without a word.
func TestApplyOutsideRule(t *testing.T) {
	cfg, err := ResolveConfig(NewObj())
	if err != nil {
		t.Fatal(err)
	}
	for _, css := range []string{
		"@apply flex;",
		"@tailwind utilities;\n@apply flex;",
		"@tailwind components;\n@layer components { @apply flex; .a { color: red } }",
	} {
		if _, err := Build(cfg, css, []string{"flex", "a"}); err == nil || !strings.HasSuffix(err.Error(), "`@apply` has to be inside a rule, as in `.card { @apply flex }`") {
			t.Errorf("%q: error %v", css, err)
		}
	}
}

// TestGridForIE: Internet Explorer's own grid is not there. A stylesheet can ask for it
// with a comment, which is an error where Tailwind would write something.
func TestGridForIE(t *testing.T) {
	cfg, err := ResolveConfig(NewObj())
	if err != nil {
		t.Fatal(err)
	}
	const areas = ".a { grid-template-areas: 'a b' }\n.b { grid-area: a }"
	for css, want := range map[string]string{
		areas:                                    "",
		"/* autoprefixer grid: on */\n" + areas:  "<css input>:3:6: go4wind can't write grid-area for Internet Explorer, which \"autoprefixer grid\" asks for. No other browser needs it, so take that comment out",
		"/* autoprefixer grid: off */\n" + areas: "",
		"/* autoprefixer grid: on */\n.b { grid-area: a }": "",
	} {
		got := ""
		if _, err := BuildWith(cfg, css, nil, Options{Autoprefixer: true}); err != nil {
			got = err.Error()
		}
		if got != want {
			t.Errorf("%s\ngot the error %q\nwant %q", css, got, want)
		}
	}
}

// TestSupportsMistakes: Tailwind's autoprefixer ends at these too, with "Unknown node type in
// node creation" or "Cannot read properties of undefined".
func TestSupportsMistakes(t *testing.T) {
	cfg, err := ResolveConfig(NewObj())
	if err != nil {
		t.Fatal(err)
	}
	for params, want := range map[string]string{
		"(: grid)":             `There is no property in "(: grid)" of @supports`,
		"not (:has(a)) or (b)": `There is no property in "(:has(a))" of @supports`,
		"( )":                  `There is no property in "( )" of @supports`,
		"(display: grid))":     `There is a closing bracket too many in "@supports (display: grid))"`,
	} {
		_, err := BuildWith(cfg, ".a { top: 0 }\n\t@supports "+params+" { .b { top: 0 } }", nil, Options{Autoprefixer: true})
		if want = "<css input>:2:2: " + want; err == nil || err.Error() != want {
			t.Errorf("%s: got the error %v\nwant %s", params, err, want)
		}
	}
}

// TestPostCSSFixtures runs all fixture inputs through the PostCSS-plugin
// pipeline (expected-postcss.json: postcss([tailwindcss(config)]) output).
func TestPostCSSFixtures(t *testing.T) {
	for _, dir := range []string{"apply", "autoprefixer", "extractor-e2e", "layers"} {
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
		Config             fixtureConfig
	}
	var expected map[string]struct{ CSS, Error string }
	readJSON(t, "../testdata/"+dir+"/cases.json", &cases)
	readJSON(t, "../testdata/"+dir+"/"+expFile, &expected)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			cfg := c.Config.load(t)
			opts := Options{Autoprefixer: c.Autoprefixer}
			if postcss {
				opts = Options{PostCSS: true}
			}
			got, err := BuildWith(cfg, c.CSS, candidatesIn(cfg, c.Content), opts)
			want := expected[c.Name]
			if want.Error != "" {
				// Tailwind gives no place for a mistake in a selector
				if err == nil || err.Error() != want.Error && !strings.HasSuffix(err.Error(), ": "+want.Error) {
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

// fixtureConfig is what a fixture changes in Tailwind's default config.
type fixtureConfig struct {
	Important   any
	Separator   string
	DarkMode    any
	CorePlugins map[string]bool // false: off
}

func (f fixtureConfig) load(t *testing.T) *Config {
	t.Helper()
	cfg, err := LoadResolvedConfigFile("../testdata/default-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	if f.Important != nil {
		cfg.Important = f.Important
	}
	if f.Separator != "" {
		cfg.Separator = f.Separator
	}
	if f.DarkMode != nil {
		cfg.DarkMode = f.DarkMode
	}
	if f.CorePlugins != nil {
		for name := range corePlugins() {
			if on, ok := f.CorePlugins[name]; on || !ok {
				cfg.CorePlugins = append(cfg.CorePlugins, name)
			}
		}
	}
	return cfg
}

func candidatesIn(cfg *Config, content string) []string {
	set := map[string]bool{}
	NewExtractor(cfg).AddContent(content, set)
	var cands []string
	for k := range set {
		cands = append(cands, k)
	}
	return cands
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
			// Recorded with 3.4.17. The version that the output names does not count.
			got = strings.Replace(got, "tailwindcss v"+tailwindVersion+" ", "tailwindcss v3.4.17 ", 1)
			if sum := sha256.Sum256([]byte(got)); len(got) != tc.size || hex.EncodeToString(sum[:]) != tc.sha {
				t.Fatalf("output (%d bytes, sha256 %x) differs from the recorded Tailwind output (%d bytes, %s)", len(got), sum, tc.size, tc.sha)
			}
		})
	}
}
