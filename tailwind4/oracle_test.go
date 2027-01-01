package tailwind4

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
)

// The tests in this file and in classes_test.go compare this package with npm
// tailwindcss. What that gives is recorded in testdata/tailwind4 by the scripts
// in reference/tailwind4, so the tests need no Node.

// recorded is a stylesheet with what npm tailwindcss gives for it.
type recorded struct {
	Test      string // what it is for
	CSS       string
	Base      string
	Polyfills *int
	Sheets    []struct{ ID, From, Base, Content string } // that it imports
	Modules   []struct {                                 // its plugins and configs
		Kind                   ModuleKind
		ID, From, Base, Source string
	}
	JS       bool // the source of its plugin or config is not here
	Error    string
	Features int
	Root     json.RawMessage
	Sources  []Source
	Builds   []recordedBuild
	Maps     struct{ Plain, Optimized string } // see checkSourceMaps; the fixtures have these in another file

	fixes fixes // whether it was npm tailwindcss with the corrections of its mistakes
}

// withFixes are the corrections of Tailwind's mistakes. The variable TAILWIND4_FIXES turns them
// on in the tests that compare. It names a folder with recordings of a Tailwind that has them:
// see reference/tailwind4/fixes.mjs.
var withFixes = fixes{os.Getenv("TAILWIND4_FIXES") != ""}

// asked returns a stylesheet that asks for these corrections, if they are on.
func asked(css string) string {
	if withFixes.corrected {
		return `@import "go4wind/fixes.css";` + css
	}
	return css
}

type recordedBuild struct {
	Candidates []string
	CSS, Error string
}

func readRecorded(t testing.TB, path string, data any) {
	t.Helper()
	if withFixes.corrected {
		if _, err := os.Stat(filepath.Join(os.Getenv("TAILWIND4_FIXES"), filepath.Base(path))); err == nil {
			path = filepath.Join(os.Getenv("TAILWIND4_FIXES"), filepath.Base(path))
		}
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
	var raw json.RawMessage
	if err := json.NewDecoder(z).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	var made struct{ Version string }
	if err := json.Unmarshal(raw, &made); err != nil {
		t.Fatal(err)
	}
	if made.Version != Version {
		t.Fatalf("%s is of Tailwind %s, not %s", path, made.Version, Version)
	}
	if err := json.Unmarshal(raw, data); err != nil {
		t.Fatal(err)
	}
}

func (r *recorded) load(id, base string) (Stylesheet, error) {
	for _, s := range r.Sheets {
		if s.ID == id && s.From == base {
			return Stylesheet{Content: s.Content, Base: s.Base}, nil
		}
	}
	if css, _, ok := r.fixes.builtIn(id); ok {
		return Stylesheet{Content: css}, nil
	}
	if sheet, ok := PackageStylesheet(id); ok {
		return Stylesheet{Content: sheet.Content}, nil
	}
	return Stylesheet{}, fmt.Errorf("no stylesheet %s", id)
}

func (r *recorded) loadModule(m ModuleRequest) (Module, error) {
	for _, recorded := range r.Modules {
		if recorded.ID == m.ID && recorded.From == m.Base && recorded.Kind == m.Kind {
			m.ReadFile = func(path string) ([]byte, error) {
				if filepath.Base(path) == "module.js" {
					return []byte(recorded.Source), nil
				}
				return nil, fs.ErrNotExist
			}
			module, err := readModule("module.js", m)
			module.Base = recorded.Base
			return module, err
		}
	}
	return LoadModule(m)
}

// compile compiles the stylesheet. from is the name of its file, if it should
// know where things are.
func (r *recorded) compile(from string) (c *Compiler, err error) {
	defer catch(&err)
	p := atPropertyPolyfill | colorMixPolyfill
	if r.Polyfills != nil {
		p = polyfills(*r.Polyfills)
	}
	load := loaders{stylesheet: r.load, module: r.loadModule, budget: newBudget(0), unclosed: new([]*Place), fixes: r.fixes}
	if from != "" {
		load.stylesheet = func(id, base string) (Stylesheet, error) {
			s, err := r.load(id, base)
			s.Path = id
			return s, err
		}
	}
	if strings.HasPrefix(r.Error, "No `loadModule` function") {
		load.module = nil
	}
	ast, _ := Stylesheet{Content: r.CSS, Path: from}.parse(r.fixes, nil)
	c = compile(ast, r.Base, load, p)
	c.input = r.CSS
	return c, c.mistakes.first
}

// place is where in a plugin an error is.
var place = regexp.MustCompile(`^module\.js:\d+:\d+: `)

func (r *recorded) check(t *testing.T) {
	t.Helper()
	c, err := r.compile("")
	var unsupported *tailwind.UnsupportedError
	if errors.As(err, &unsupported) {
		refuses(t, err)
	}
	if err != nil || r.Error != "" {
		// It says that it was not told how to load a module
		if err != nil && strings.HasPrefix(r.Error, "No `loadModule` function") && strings.HasPrefix(err.Error(), "No `LoadModule` option") {
			return
		}
		// Here a config must be an object. This one is a stand-in for a config
		if err != nil && r.Error == "" && strings.Contains(err.Error(), "the file exports no config") {
			return
		}
		// A quoted string that ends in an emoji instead of the quote loses half of it
		if err == nil || strings.ToValidUTF8(place.ReplaceAllString(err.Error(), ""), "\ufffd") != r.Error {
			t.Fatalf("%s\n\nerror: %v\nwant:  %s", r.CSS, err, r.Error)
		}
		return
	}
	if int(c.features) != r.Features {
		t.Errorf("%s\n\nfeatures: %b\nwant:     %b", r.CSS, c.features, r.Features)
	}
	if sources := c.Sources(); len(sources)+len(r.Sources) > 0 && !reflect.DeepEqual(sources, r.Sources) {
		t.Errorf("%s\n\nsources: %v\nwant:    %v", r.CSS, sources, r.Sources)
	}
	var root any
	if at := c.Root(); at != nil && at.None {
		root = "none"
	} else if at != nil {
		root = map[string]any{"base": at.Base, "pattern": at.Pattern}
	}
	if len(r.Root) > 0 {
		var want any
		if err := json.Unmarshal(r.Root, &want); err != nil || !reflect.DeepEqual(root, want) {
			t.Errorf("%s\n\nroot: %q\nwant: %s, %v", r.CSS, root, r.Root, err)
		}
	}
	for _, b := range r.Builds {
		css, err := c.Build(b.Candidates)
		if errors.As(err, &unsupported) {
			refuses(t, err)
		}
		if err != nil || b.Error != "" {
			if err == nil || err.Error() != b.Error {
				t.Fatalf("%s\n\n%q\n\nerror: %v\nwant:  %s", r.CSS, b.Candidates, err, b.Error)
			}
			continue
		}
		if css != b.CSS {
			t.Fatalf("%s\n\n%q\n\n%s", r.CSS, b.Candidates, difference(css, b.CSS))
		}
	}
}

// refuses ends the test of a stylesheet with a plugin that LoadModule can't read. New
// random ones can have such a plugin, those in testdata have none.
func refuses(t *testing.T, err error) {
	t.Helper()
	if os.Getenv("TAILWIND4_STYLESHEETS") == "" {
		t.Fatal(err)
	}
	t.Skip(err)
}

// difference shows the lines around the first one that is not the same.
func difference(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	i := 0
	for i < len(g) && i < len(w) && g[i] == w[i] {
		i++
	}
	show := func(lines []string) string {
		return strings.Join(lines[max(i-3, 0):min(i+4, len(lines))], "\n")
	}
	return fmt.Sprintf("line %d\ngot:\n%s\n\nwant:\n%s", i+1, show(g), show(w))
}

// TestUpstream compiles the stylesheets in Tailwind's own unit tests.
func TestUpstream(t *testing.T) {
	path := os.Getenv("TAILWIND4_UPSTREAM")
	if path == "" {
		path = "../testdata/tailwind4/upstream.json.gz"
	}
	var data struct{ Files map[string][]recorded }
	readRecorded(t, path, &data)
	for name, cases := range data.Files {
		t.Run(name, func(t *testing.T) {
			for i, r := range cases {
				if r.JS {
					continue
				}
				r.fixes = withFixes
				t.Run(fmt.Sprintf("%d %s", i, r.Test), r.check)
			}
		})
	}
}

// TestStylesheets compiles examples, mistakes and unusual stylesheets.
func TestStylesheets(t *testing.T) {
	path := os.Getenv("TAILWIND4_STYLESHEETS") // see reference/tailwind4/stylesheets.mjs
	if path == "" {
		path = "../testdata/tailwind4/stylesheets.json.gz"
	}
	var data struct{ Cases []recorded }
	readRecorded(t, path, &data)
	for i, r := range data.Cases {
		t.Run(fmt.Sprintf("%d %s", i, r.Test), func(t *testing.T) {
			r.fixes = withFixes
			r.check(t)
			if r.Maps.Plain != "" {
				r.checkSourceMaps(t, "source maps")
			}
		})
	}
}
