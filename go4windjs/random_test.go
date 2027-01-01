package go4windjs

import (
	"cmp"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/cssdiff"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/recorded"
	"github.com/gav4you/go4wind/tailwind"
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

// passOver ends the test of a case that the engine can't do. New random ones can have that,
// from the recording that variable names. Those in testdata have none.
func passOver(t *testing.T, variable string, err error) {
	t.Helper()
	if os.Getenv(variable) == "" {
		t.Fatal(err)
	}
	t.Skip(err)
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
				passOver(t, "TAILWIND3_CASES", err) // Tailwind writes the JavaScript into the CSS
			case err != nil && strings.Contains(err.Error(), needsPostCSS):
				passOver(t, "TAILWIND3_CASES", err)
			case (err != nil) != (p.PostCSS == nil):
				t.Errorf("%v\nwant %s\n%s\n%s", err, p.Error, p.Config, p.CSS)
			case err == nil && res.CSS != *p.PostCSS:
				r := cssdiff.Compare(*p.PostCSS, res.CSS)
				t.Errorf("%s\n%s\n%s\n%s", r.Summary(), r.Report(3), p.Config, p.CSS)
			}
		})
	}
}

// TestRandomMigrate has random configs with one to four parts that go4wind can't read without
// the engine. What Migrate makes of them has to give the same CSS as from Tailwind.
func TestRandomMigrate(t *testing.T) {
	var data struct {
		Cases []struct {
			Name, Config, CSS, Extension, Content string
			PostCSS                               *string
			Error                                 string
		}
	}
	readRandom(t, "tailwind3.json.gz", "TAILWIND3_CASES", &data)
	var changed, noted atomic.Int64
	for i, p := range data.Cases {
		if p.Config == "" || p.PostCSS == nil {
			continue
		}
		t.Run(p.Name, func(t *testing.T) {
			t.Parallel()
			dir, page := t.TempDir(), "index."+p.Extension
			config, _ := hidden(rand.New(rand.NewPCG(uint64(i), 1)), strings.Replace(p.Config, "./index.html", "./"+page, 1))
			for name, text := range map[string]string{"tailwind.config.js": config, "input.css": p.CSS, page: p.Content} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			m, err := Migrate(filepath.Join(dir, "tailwind.config.js"))
			switch {
			case err != nil && strings.Contains(err.Error(), needsPostCSS):
				passOver(t, "TAILWIND3_CASES", err)
			case err != nil:
				t.Fatalf("%v\n%s", err, config)
			}
			if m.Changed {
				changed.Add(1)
			}
			if m.Notes != nil {
				noted.Add(1)
			}
			res, err := go4wind.Build(go4wind.Options{Dir: dir, Input: filepath.Join(dir, "input.css"), Content: []string{"./" + page}, ReadConfig: m.ReadConfig, Pipeline: go4wind.PostCSS})
			switch {
			case err != nil:
				t.Errorf("%v\n%s\nmigrated:\n%s", err, config, m.Config)
			case res.CSS != *p.PostCSS && m.Notes == nil:
				r := cssdiff.Compare(*p.PostCSS, res.CSS)
				if !isFine(p.Config, p.CSS, r) {
					t.Errorf("%s\n%s\n%s\nmigrated:\n%s", r.Summary(), r.Report(3), config, m.Config)
				}
			}
		})
	}
	t.Cleanup(func() { t.Logf("%d configs changed, %d with notes", changed.Load(), noted.Load()) })
}

var (
	changesOwn  = regexp.MustCompile(`(?:set|remove|add)\((own\d)`)
	variantName = regexp.MustCompile(`const name = '([^']+)'`)
)

// isFine reports whether what Migrate writes can give this other CSS without a note.
func isFine(config, css string, r *cssdiff.Result) bool {
	_, theme, _ := strings.Cut(config, "module.exports")
	theme, _, _ = strings.Cut(theme, "plugins:")
	// A plugin changes an object that is not in the config, and another plugin uses it. The
	// command compares the CSS of the project and says so.
	for _, m := range changesOwn.FindAllStringSubmatch(config, -1) {
		if !strings.Contains(theme, m[1]) {
			return true
		}
	}
	names := []string{`\\2c `} // group-hover:[--a:b,c]
	for _, m := range variantName.FindAllStringSubmatch(config, -1) {
		x := regexp.QuoteMeta(m[1] + `\:`)
		names = append(names, x+x, `\.`+x+`[\w-]+\.[\w-]`) // x:b for a rule of .a.b
	}
	switch {
	case strings.Contains(config, "modifySelectors(({ className })"), // dark:w-1/2
		strings.Contains(config, "own = (selector)") && regexp.MustCompile(strings.Join(names, "|")).MatchString(r.Report(3)):
		return true // a function that makes the names of classes itself gets some of them wrong
	case strings.Contains(config, "container.walkRules(") && nests(tailwind.ParseCSS(css)):
		return true // it changes a rule in a rule by itself
	}
	if len(r.Missing)+len(r.Extra)+len(r.Misordered) > 0 {
		return false
	}
	// The spaces in CSS that a function parses stay, and what comes later takes them over
	return len(r.Changed) == 0 && strings.Contains(config, "postcss.parse(") ||
		// A function can make a rule twice. Tailwind merges the two, and drops only some of the declarations that come again
		len(r.Changed) > 0 && !slices.ContainsFunc(r.Changed, func(b [2]cssdiff.Block) bool { return once(b[0].Body) != once(b[1].Body) })
}

// once is a list of declarations without those that come again later in it.
func once(body string) string {
	all := strings.Split(body, ";\n")
	var list []string
	for i, d := range all {
		if !slices.Contains(all[i+1:], d) {
			list = append(list, d)
		}
	}
	return strings.Join(list, ";\n")
}

// nests reports whether a rule is in another one.
func nests(n *tailwind.Node) bool {
	return slices.ContainsFunc(n.Nodes, func(c *tailwind.Node) bool {
		return n.Type == tailwind.RuleNode && c.Type == tailwind.RuleNode || nests(c)
	})
}

// TestLoadingMigrate does the same with random configs that import other files and packages.
// None of the packages is there for the new config.
func TestLoadingMigrate(t *testing.T) {
	var changed, noted atomic.Int64
	cases, err := recorded.Loading3("../testdata", func(name string, _ func(string) ([]byte, error)) (*tailwind.Obj, error) {
		text, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		old, ok := hidden(rand.New(rand.NewPCG(uint64(len(text)), 1)), string(text))
		if ok {
			if err := os.WriteFile(name, []byte(old), 0o644); err != nil {
				return nil, err
			}
		}
		m, err := Migrate(name)
		if err != nil {
			return nil, fmt.Errorf("%w\n%s", err, old)
		}
		if m.Changed {
			changed.Add(1)
		}
		if m.Notes != nil {
			noted.Add(1)
		}
		config, err := m.ReadConfig("", nil)
		if err != nil {
			err = fmt.Errorf("%w\n%s\nmigrated:\n%s", err, old, m.Config)
		}
		return config, err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			spacing, err := c.Build()
			if err != nil && wrongPlugin.MatchString(err.Error()) {
				t.Skip(err) // here it runs, in the recording it didn't
			}
			if spacing != c.Want || (err != nil) != (c.Error != "") {
				t.Errorf("got %s %v\nwant %s %s", spacing, err, c.Want, c.Error)
			}
		})
	}
	t.Cleanup(func() { t.Logf("%d of %d configs changed, %d with notes", changed.Load(), len(cases), noted.Load()) })
}

var wrongPlugin = regexp.MustCompile(`needs an object with styles|needs functions|something that needs a JavaScript engine|without 'new'|something that is not data`)

// hidden returns a config with some more around some of its expressions, which gives the same
// value, but which go4wind can't read.
func hidden(r *rand.Rand, config string) (text string, ok bool) {
	_, layout, err := jsread.ParseLayout("tailwind.config.js", config)
	if err != nil {
		return "", false
	}
	var all []jsread.Range
	for _, e := range layout.Exprs {
		if e.Key == "" {
			all = append(all, e)
		}
	}
	slices.SortFunc(all, func(a, b jsread.Range) int { return cmp.Or(b.Start-a.Start, b.End-a.End) })
	for range 1 + r.IntN(4) {
		if len(all) == 0 {
			break
		}
		e := all[r.IntN(len(all))]
		all = slices.DeleteFunc(all, func(o jsread.Range) bool { return o.End > e.Start }) // the rest comes before it
		text := config[:e.Start] + "Reflect.get([" + config[e.Start:e.End] + ", (0, eval)('')], 0)" + config[e.End:]
		if _, _, err := jsread.ParseLayout("tailwind.config.js", text); err == nil { // (x.a as string) = 1 needs the name
			config = text
		}
	}
	return config, true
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
					passOver(t, "CONFIG_PROGRAMS", err)
				}
			}
			if err != nil && strings.Contains(err.Error(), "only for texts in ASCII") {
				passOver(t, "CONFIG_PROGRAMS", err)
			}
			if (err != nil) != (c.Error != "") || got != c.Want {
				t.Errorf("%s\ngot  %s %v\nwant %s %s", c.Src, got, err, c.Want, c.Error)
			}
		})
	}
}

// TestHasPower compares hasPower with one expression that says the same.
func TestHasPower(t *testing.T) {
	inOne := regexp.MustCompile(`[^/*]\*\*[^/*]`)
	parts := []string{"*", "/", "a", " ", "\n", "é", "**", "/**"}
	random := rand.New(rand.NewPCG(1, 2))
	for range 100_000 {
		var b strings.Builder
		for range random.IntN(8) {
			b.WriteString(parts[random.IntN(len(parts))])
		}
		if src := b.String(); hasPower(src) != inOne.MatchString(src) {
			t.Fatalf("hasPower(%q) is %v", src, hasPower(src))
		}
	}
}
