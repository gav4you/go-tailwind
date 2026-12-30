package go4wind

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gav4you/go4wind/internal/cssdiff"
	"github.com/gav4you/go4wind/tailwind"
)

// randomProject is a project that reference/fuzz/tailwind3.mjs made, with what
// real Tailwind makes of it: the CSS of each pipeline, or an error.
type randomProject struct {
	Name, Config, CSS, Extension, Content string
	PostCSS, CLI, Next                    *string
	Minified                              *string // the CLI's with Minify
	Error                                 string  // of the pipelines without CSS
	CLIError                              string  // if it is another one
}

// TestRandomProjects builds random projects and expects what real Tailwind
// gives for them, byte for byte. Most of those in testdata/random came out
// wrong once. TAILWIND3_CASES names a recording of others, of which it may
// refuse more.
func TestRandomProjects(t *testing.T) {
	var refused atomic.Int32
	path := "../testdata/random/tailwind3.json.gz"
	if other := os.Getenv("TAILWIND3_CASES"); other != "" {
		path = other
	} else {
		t.Cleanup(func() {
			if n := refused.Load(); n > 1 {
				t.Errorf("go4wind can't read the config of %d projects, and before it was one", n)
			}
		})
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Version string
		Cases   []randomProject
	}
	if err := json.NewDecoder(z).Decode(&data); err != nil {
		t.Fatal(err)
	}
	t.Parallel()
	for _, p := range data.Cases {
		t.Run(p.Name, func(t *testing.T) {
			t.Parallel()
			p.check(t, &refused)
		})
	}
}

// check builds the project. If its config can't be read, it counts that in refused.
func (p *randomProject) check(t *testing.T, refused *atomic.Int32) {
	dir := t.TempDir()
	files := map[string]string{"input.css": p.CSS, "index." + p.Extension: p.Content}
	if p.Config != "" {
		files["tailwind.config.js"] = strings.Replace(p.Config, "./index.html", "./index."+p.Extension, 1)
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	input := filepath.Join(dir, "input.css")
	cliError := p.CLIError
	if cliError == "" && p.CLI == nil {
		cliError = p.Error
	}
	for _, c := range []struct {
		pipeline Pipeline
		minify   bool
		want     *string
		err      string
	}{{PostCSS, false, p.PostCSS, p.Error}, {CLI, false, p.CLI, cliError}, {CLI, true, p.Minified, cliError}, {Next, false, p.Next, p.Error}} {
		if c.want == nil && c.err == "" {
			continue // not to be compared
		}
		res, err := Build(Options{Dir: dir, Input: input, Content: []string{"./index." + p.Extension}, Pipeline: c.pipeline, Minify: c.minify})
		var unsupported *tailwind.UnsupportedError
		if errors.As(err, &unsupported) {
			refused.Add(1)
			t.Skip(err)
		}
		name := string(c.pipeline)
		if c.minify {
			name += " -minify"
		}
		if err != nil && strings.Contains(err.Error(), "a function where Tailwind needs a plain value") && (c.want == nil || strings.Contains(*c.want, "=>")) {
			t.Skip(err) // Tailwind writes the JavaScript into the CSS
		}
		switch {
		case err != nil && c.want != nil:
			t.Fatalf("%s: %v\n%s", name, err, p)
		case err != nil:
			if got, want := errorText(err.Error()), errorText(c.err); got != want {
				t.Fatalf("%s: %s\nwant %s\n%s", name, got, want, p)
			}
		case c.want == nil:
			t.Fatalf("%s: no error, want %s\n%s", name, c.err, p)
		case res.CSS != *c.want:
			r := cssdiff.Compare(*c.want, res.CSS)
			t.Fatalf("%s: %s\n%s\n%s", name, r.Summary(), r.Report(3), p)
		}
	}
	// No tool says what go4wind check has to find in it. But it must get through.
	if _, err := Check(Options{Dir: dir, Input: input, Content: []string{"./index." + p.Extension}}, CheckOptions{Strict: true}); err != nil && strings.Contains(err.Error(), "runtime error") {
		t.Fatalf("go4wind check: %v\n%s", err, p)
	}
}

var (
	errorPlace = regexp.MustCompile(`^(go4wind: )?(.*?(<css input>|input\.css)(:\d+:\d+)?: )?`)
	errorHints = regexp.MustCompile("(in your theme config\\.|resolve to a string\\.|within a `@layer` directive\\.) .*")
)

// errorText is what two error messages must have in common: the first line,
// without the place, which go4wind gives more exactly for some @apply rules, and
// without the names that a wrong theme() path could have had, and what a class in
// @apply needs.
func errorText(message string) string {
	message, _, _ = strings.Cut(errorPlace.ReplaceAllString(message, ""), "\n")
	return errorHints.ReplaceAllString(message, "$1")
}

func (p *randomProject) String() string {
	return fmt.Sprintf("--- tailwind.config.js\n%s--- input.css\n%s\n--- index.%s\n%s", p.Config, p.CSS, p.Extension, p.Content)
}
