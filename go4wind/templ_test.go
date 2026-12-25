package go4wind

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/cssdiff"
	"github.com/gav4you/go4wind/internal/lightningcss"
	"github.com/gav4you/go4wind/tailwind"
)

// TestTemplContent checks the default extractor on templ and Go sources
// against Tailwind 3 itself (PM decision 9b). The fixtures in
// testdata/templ/ are hand-written templ components, Go files with class
// strings and an excerpt shaped like templ's generated *_templ.go;
// reference/make-templ-fixtures.cjs ran Tailwind over them as a PostCSS
// plugin with content ./**/*.{templ,go} and recorded the files it read, every
// candidate it looked up (hit and miss) and its CSS, and ran the Tailwind CLI
// binary (--no-autoprefixer) on the same content, and npm lightningcss 1.33.0
// with Turbopack's options on the PostCSS output. Go must give the same
// files, the same candidate set and all three CSS outputs byte for byte.
func TestTemplContent(t *testing.T) {
	const dir = "../testdata/templ"
	b, err := os.ReadFile(filepath.Join(dir, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Content, Files, Hit, Miss []string
		CSS, CLICSS, NextCSS      string `json:"-"`
	}
	var raw struct {
		CSS     string `json:"css"`
		CLICSS  string `json:"cliCss"`
		NextCSS string `json:"nextCss"`
	}
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	want.CSS, want.CLICSS, want.NextCSS = raw.CSS, raw.CLICSS, raw.NextCSS

	cfg, err := tailwind.LoadResolvedConfigFile("../testdata/default-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	files, err := tailwind.GlobFiles(dir, want.Content)
	if err != nil {
		t.Fatal(err)
	}
	abs, _ := filepath.Abs(dir)
	var rel []string
	for _, f := range files {
		rel = append(rel, strings.TrimPrefix(f, filepath.ToSlash(abs)+"/"))
	}
	if strings.Join(rel, "\n") != strings.Join(want.Files, "\n") {
		t.Fatalf("files:\n got %q\nwant %q", rel, want.Files)
	}

	set, err := tailwind.ExtractFiles(cfg, files)
	if err != nil {
		t.Fatal(err)
	}
	wantSet := map[string]bool{}
	for _, c := range append(append([]string{}, want.Hit...), want.Miss...) {
		wantSet[c] = true
	}
	var missing, extra []string
	for c := range wantSet {
		if !set[c] {
			missing = append(missing, c)
		}
	}
	for c := range set {
		if !wantSet[c] {
			extra = append(extra, c)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing)+len(extra) > 0 {
		t.Errorf("candidates differ from Tailwind's (%d vs %d): missing %q, extra %q", len(set), len(wantSet), missing, extra)
	}

	// Through the package API, the way a templ project would call it.
	in := filepath.Join(t.TempDir(), "input.css")
	if err := os.WriteFile(in, []byte("@tailwind utilities;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Build(Options{
		ConfigPath: "../testdata/default-resolved-config.json",
		Content:    want.Content,
		Dir:        dir,
		Input:      in,
		Pipeline:   PostCSS,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.CSS != want.CSS {
		r := cssdiff.Compare(want.CSS, res.CSS)
		t.Fatalf("CSS differs from Tailwind's: %s\n%s", r.Summary(), r.Report(10))
	}

	// The same through the Tailwind CLI binary (--no-autoprefixer).
	res, err = Build(Options{
		ConfigPath:     "../testdata/default-resolved-config.json",
		Content:        want.Content,
		Dir:            dir,
		Input:          in,
		Pipeline:       CLI,
		NoAutoprefixer: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if want.CLICSS == "" || res.CSS != want.CLICSS {
		r := cssdiff.Compare(want.CLICSS, res.CSS)
		t.Fatalf("CSS differs from the Tailwind CLI's: %s\n%s", r.Summary(), r.Report(10))
	}

	// And through the Next pipeline: npm lightningcss 1.33.0 is the oracle.
	res, err = Build(Options{
		ConfigPath: "../testdata/default-resolved-config.json",
		Content:    want.Content,
		Dir:        dir,
		Input:      in,
		Pipeline:   Next,
	})
	if err != nil {
		t.Fatal(err)
	}
	if want.NextCSS == "" || res.CSS != want.NextCSS {
		r := cssdiff.Compare(want.NextCSS, res.CSS)
		t.Fatalf("CSS differs from lightningcss's: %s\n%s", r.Summary(), r.Report(10))
	}
}

// TestTemplContentGlobs: TemplContent covers .templ files and Go files,
// including templ's generated *_templ.go.
func TestTemplContentGlobs(t *testing.T) {
	files, err := tailwind.GlobFiles("../testdata/templ", TemplContent)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}
	sort.Strings(names)
	if got := strings.Join(names, " "); got != "button.templ button_templ.go classes.go page.templ" {
		t.Fatalf("TemplContent matched %s", got)
	}
}

// TestBuildRecoversPanics: a panic in the Go ports (input they refuse) is
// an error from Build, not a crash. No input reaches one through Next's
// targets now (color-scheme: light dark, which did, is ported), so the
// minifier is swapped for one that panics.
func TestBuildRecoversPanics(t *testing.T) {
	in := filepath.Join(t.TempDir(), "input.css")
	if err := os.WriteFile(in, []byte(".a{color-scheme:light dark}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := Options{
		ConfigPath: "../testdata/default-resolved-config.json",
		Input:      in,
		Candidates: []string{},
		Pipeline:   Next,
	}
	res, err := Build(opts)
	const want = ".a{--lightningcss-light:initial;--lightningcss-dark: ;color-scheme:light dark}@media (prefers-color-scheme:dark){.a{--lightningcss-light: ;--lightningcss-dark:initial}}"
	if err != nil || !strings.Contains(res.CSS, want) {
		t.Fatalf("light dark: err %v, CSS %q", err, res.CSS)
	}
	saved := runLightningCSS
	defer func() { runLightningCSS = saved }()
	runLightningCSS = func(string, lightningcss.Targets) (string, []lightningcss.Skipped, error) { panic("not ported") }
	if _, err := Build(opts); err == nil || !strings.Contains(err.Error(), "not ported") {
		t.Fatalf("want the panic as an error, got %v", err)
	}
}

// TestBuildUnclosedURL has classes that lack a bracket. They make no CSS, and
// the others still do.
func TestBuildUnclosedURL(t *testing.T) {
	res, err := Build(Options{
		ConfigPath: "../testdata/default-resolved-config.json",
		Candidates: []string{"flex", "bg-[url(/a.png]", "bg-[url(/a.png)_url(]", "bg-red-500/[url(]"},
		Pipeline:   PostCSS,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.CSS, ".flex {") || strings.Contains(res.CSS, "url(") {
		t.Error(res.CSS[strings.LastIndex(res.CSS, "}\n.")+1:])
	}
}
