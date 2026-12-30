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
	"slices"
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
}

type recordedBuild struct {
	Candidates []string
	CSS, Error string
}

func readRecorded(t testing.TB, path string, data any) {
	t.Helper()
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
	if css, _, ok := builtIn(id); ok {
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
	load := loaders{r.load, r.loadModule, newBudget(0), nil, nil, new([]*Place)}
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
	ast, _ := Stylesheet{Content: r.CSS, Path: from}.parse(nil)
	c = compile(ast, r.Base, load, p)
	c.input = r.CSS
	return c, nil
}

// place is where in a plugin an error is.
var place = regexp.MustCompile(`^module\.js:\d+:\d+: `)

func (r *recorded) check(t *testing.T) {
	t.Helper()
	c, err := r.compile("")
	var unsupported *tailwind.UnsupportedError
	if errors.As(err, &unsupported) {
		t.Skip(err)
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
		if err == nil || place.ReplaceAllString(err.Error(), "") != r.Error {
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
	root := "null"
	if at := c.Root(); at != nil && at.None {
		root = `"none"`
	} else if at != nil {
		root = fmt.Sprintf(`{"base":%q,"pattern":%q}`, at.Base, at.Pattern)
	}
	if want := string(r.Root); root != want && want != "" {
		t.Errorf("%s\n\nroot: %s\nwant: %s", r.CSS, root, want)
	}
	for _, b := range r.Builds {
		css, err := c.Build(b.Candidates)
		if errors.As(err, &unsupported) {
			t.Skip(err)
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
	r.checkReset(t, c)
}

// others are classes with a variant, a variable of the theme, keyframes and an `@property`.
var others = strings.Fields("mt-3 hover:text-red-500/50 max-md:font-mono animate-spin [--x:var(--color-lime-500)] before:shadow-lg --text-xs not-a-class")

// checkReset builds the first ones once more, after others, and wants what there was then.
func (r *recorded) checkReset(t *testing.T, c *Compiler) {
	t.Helper()
	if len(r.Builds) == 0 || r.Builds[0].Error != "" {
		return
	}
	for range 2 { // what a reset gives back must not have changed either
		c.Reset()
		if _, err := c.Build(others); err != nil {
			return // a mistake in a plugin or utility that one of these uses
		}
		c.Reset()
		css, err := c.Build(r.Builds[0].Candidates)
		if err != nil || css != r.Builds[0].CSS {
			t.Fatalf("%s\n\n%q after others\n\nerror: %v\n%s", r.CSS, r.Builds[0].Candidates, err, difference(css, r.Builds[0].CSS))
		}
	}
	fresh, err := r.compile("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fresh.Build(r.Builds[0].Candidates); err != nil || !slices.Equal(fresh.Warnings(), c.Warnings()) {
		t.Fatalf("%s\n\nwarnings: %q\nwant:     %q, %v", r.CSS, c.Warnings(), fresh.Warnings(), err)
	}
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
	var data struct{ Files map[string][]recorded }
	readRecorded(t, "../testdata/tailwind4/upstream.json.gz", &data)
	for name, cases := range data.Files {
		t.Run(name, func(t *testing.T) {
			for i, r := range cases {
				if r.JS {
					continue
				}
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
			r.check(t)
			if r.Maps.Plain != "" {
				r.checkSourceMaps(t, "source maps")
			}
		})
	}
}
