package gotw

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/cssdiff"
	"github.com/gav4you/go4wind/tailwind"
)

// randomProject is a project that reference/fuzz/tailwind3.mjs made, with what
// real Tailwind makes of it: the CSS of each pipeline, or an error.
type randomProject struct {
	Name, Config, CSS, Extension, Content string
	PostCSS, CLI, Next                    *string // nil: not to be compared
	Minified                              *string // the CLI's with Minify
	Error                                 string
}

// TestRandomProjects builds random projects and expects what real Tailwind
// gives for them, byte for byte. Most of those in testdata/random came out
// wrong once. TAILWIND3_CASES names a recording of others.
func TestRandomProjects(t *testing.T) {
	path := "../testdata/random/tailwind3.json.gz"
	if other := os.Getenv("TAILWIND3_CASES"); other != "" {
		path = other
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
	for _, p := range data.Cases {
		t.Run(p.Name, func(t *testing.T) {
			t.Parallel()
			p.check(t)
		})
	}
}

func (p *randomProject) check(t *testing.T) {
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
	for _, c := range []struct {
		pipeline Pipeline
		minify   bool
		want     *string
	}{{PostCSS, false, p.PostCSS}, {CLI, false, p.CLI}, {CLI, true, p.Minified}, {Next, false, p.Next}} {
		if c.want == nil && p.Error == "" {
			continue
		}
		res, err := Build(Options{Dir: dir, Input: input, Content: []string{"./index." + p.Extension}, Pipeline: c.pipeline, Minify: c.minify})
		var unsupported *tailwind.UnsupportedError
		if errors.As(err, &unsupported) {
			t.Skip(err)
		}
		switch {
		case err != nil && p.Error == "":
			t.Fatalf("%s: %v\n%s", c.pipeline, err, p)
		case err == nil && p.Error != "":
			t.Fatalf("%s: no error, want %s\n%s", c.pipeline, p.Error, p)
		case err != nil:
			if got, want := errorText(err.Error()), errorText(p.Error); got != want {
				t.Fatalf("%s: %s\nwant %s\n%s", c.pipeline, got, want, p)
			}
		default:
			if res.CSS != *c.want && !(c.pipeline == Next && sameButLastDigits(res.CSS, *c.want)) {
				r := cssdiff.Compare(*c.want, res.CSS)
				t.Fatalf("%s: %s\n%s\n%s", c.pipeline, r.Summary(), r.Report(3), p)
			}
		}
	}
}

var fraction = regexp.MustCompile(`\d*\.\d+`)

// sameButLastDigits reports whether two stylesheets differ only in the last
// digits of numbers. In the colours that lightningcss calculates, these depend on
// the C library that it runs with.
func sameButLastDigits(a, b string) bool {
	if fraction.ReplaceAllString(a, "") != fraction.ReplaceAllString(b, "") {
		return false
	}
	others := fraction.FindAllString(b, -1)
	for i, number := range fraction.FindAllString(a, -1) {
		x, _ := strconv.ParseFloat(number, 64)
		y, _ := strconv.ParseFloat(others[i], 64)
		if math.Abs(x-y) > 1e-5*max(1, x) {
			return false
		}
	}
	return true
}

var (
	errorPlace = regexp.MustCompile(`^(gotw: )?(.*?(<css input>|input\.css)(:\d+:\d+)?: )?`)
	errorHints = regexp.MustCompile(`(in your theme config\.|resolve to a string\.) .*`)
)

// errorText is what two error messages must have in common: the first line,
// without the place, which gotw gives more exactly for some @apply rules, and
// without the names that a wrong theme() path could have had.
func errorText(message string) string {
	message, _, _ = strings.Cut(errorPlace.ReplaceAllString(message, ""), "\n")
	return errorHints.ReplaceAllString(message, "$1")
}

func (p *randomProject) String() string {
	return fmt.Sprintf("--- tailwind.config.js\n%s--- input.css\n%s\n--- index.%s\n%s", p.Config, p.CSS, p.Extension, p.Content)
}
