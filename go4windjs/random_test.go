package go4windjs

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/cssdiff"
	"github.com/gav4you/go4wind/internal/jsmodule"
)

// readRandom reads a recording from testdata/random, or the one that a variable
// names, as the core's tests of the same names do.
func readRandom(t *testing.T, name, variable string, data any) {
	path := os.Getenv(variable)
	if path == "" {
		path = filepath.Join("../testdata/random", name)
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
	if err := json.NewDecoder(z).Decode(data); err != nil {
		t.Fatal(err)
	}
}

// TestRandomProjects builds the random projects of package go4wind with their configs run
// by the engine, and expects the same CSS as from Tailwind.
func TestRandomProjects(t *testing.T) {
	var data struct {
		Cases []struct {
			Name, Config, CSS, Extension, Content string
			PostCSS                               *string
			Error                                 string
		}
	}
	readRandom(t, "tailwind3.json.gz", "TAILWIND3_CASES", &data)
	for _, p := range data.Cases {
		if p.Config == "" || p.PostCSS == nil && p.Error == "" {
			continue
		}
		t.Run(p.Name, func(t *testing.T) {
			t.Parallel()
			dir, page := t.TempDir(), "index."+p.Extension
			for name, text := range map[string]string{"tailwind.config.js": strings.Replace(p.Config, "./index.html", "./"+page, 1), "input.css": p.CSS, page: p.Content} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			res, err := go4wind.Build(go4wind.Options{Dir: dir, Input: filepath.Join(dir, "input.css"), Content: []string{"./" + page}, ReadConfig: ReadConfig, Pipeline: go4wind.PostCSS})
			switch {
			case err != nil && strings.Contains(err.Error(), "a function where Tailwind needs a plain value"):
				t.Skip(err) // Tailwind writes the JavaScript into the CSS
			case err != nil && strings.Contains(err.Error(), needsPostCSS):
				t.Skip(err)
			case (err != nil) != (p.PostCSS == nil):
				t.Errorf("%v\nwant %s\n%s\n%s", err, p.Error, p.Config, p.CSS)
			case err == nil && res.CSS != *p.PostCSS:
				r := cssdiff.Compare(*p.PostCSS, res.CSS)
				t.Errorf("%s\n%s\n%s\n%s", r.Summary(), r.Report(3), p.Config, p.CSS)
			}
		})
	}
}

// TestConfigPrograms runs random programs, and expects what Node makes of them: those with
// JavaScript's own functions, and those that change stylesheets as plugins do, with the
// engine's own nodes. It may refuse a few of these. The other programs of the recording need
// packages from npm, or are about the order of steps and the like, where the engine differs
// in rare cases.
func TestConfigPrograms(t *testing.T) {
	var data struct {
		Start string
		Cases []struct{ Name, Src, Want, Error string }
	}
	readRandom(t, "programs.json.gz", "CONFIG_PROGRAMS", &data)
	start := regexp.MustCompile(`require\('(?:lodash|postcss-js|postcss-selector-parser)'\)`).ReplaceAllString(data.Start, "null")
	var styles, refused atomic.Int32
	t.Cleanup(func() {
		if refused.Load() > styles.Load()/20 {
			t.Errorf("the engine refuses %d of %d programs that change stylesheets", refused.Load(), styles.Load())
		}
	})
	for _, c := range data.Cases {
		// The second kind searches long texts, for which the engine can take minutes.
		functions := strings.HasPrefix(c.Src, "show(") && !strings.HasPrefix(c.Src, "show(((re, t)")
		changes := strings.HasPrefix(c.Src, "changed(styleText)") && !strings.Contains(c.Src, ".process(") && !strings.Contains(c.Src, "js.")
		if !functions && !changes {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			got := ""
			err := func() (err error) {
				defer inFile("config.js", &err)
				e := newEngine(jsmodule.FromDisk)
				e.run(func() {
					got = e.main("config.js", []byte(start+"module.exports = { x: "+c.Src+" }")).(*goja.Object).Get("x").String()
				})
				return nil
			}()
			if changes {
				styles.Add(1)
				if err != nil && strings.Contains(err.Error(), needsPostCSS) {
					refused.Add(1)
					t.Skip(err)
				}
			}
			if err != nil && strings.Contains(err.Error(), "only for texts in ASCII") {
				t.Skip(err)
			}
			if (err != nil) != (c.Error != "") || got != c.Want {
				t.Errorf("%s\ngot  %s %v\nwant %s %s", c.Src, got, err, c.Want, c.Error)
			}
		})
	}
}
