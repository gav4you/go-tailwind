package gotw

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/gav4you/go-tailwind/internal/cssdiff"
	"github.com/gav4you/go-tailwind/tailwind"
)

// TestTemplContent checks the default extractor on templ and Go sources
// against Tailwind 3.4.17 itself (PM decision 9b). The fixtures in
// testdata/templ/ are hand-written templ components, Go files with class
// strings and an excerpt shaped like templ's generated *_templ.go;
// reference/make-templ-fixtures.cjs ran Tailwind over them as a PostCSS
// plugin with content ./**/*.{templ,go} and recorded the files it read, every
// candidate it looked up (hit and miss) and its CSS. Go must give the same
// files, the same candidate set and the same CSS byte for byte.
func TestTemplContent(t *testing.T) {
	const dir = "../testdata/templ"
	b, err := os.ReadFile(filepath.Join(dir, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Content, Files, Hit, Miss []string
		CSS                       string
	}
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}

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

// TestBuildRecoversPanics: input the Go lightningcss port does not cover
// (here color-scheme: light dark, which needs a prefers-color-scheme rule
// upstream adds) is an error from Build, not a panic.
func TestBuildRecoversPanics(t *testing.T) {
	in := filepath.Join(t.TempDir(), "input.css")
	if err := os.WriteFile(in, []byte(".a{color-scheme:light dark}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Build(Options{
		ConfigPath: "../testdata/default-resolved-config.json",
		Input:      in,
		Candidates: []string{},
		Pipeline:   Next,
	})
	if err == nil || !strings.Contains(err.Error(), "add_dark_rule") {
		t.Fatalf("want an add_dark_rule error, got %v", err)
	}
}
