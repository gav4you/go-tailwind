package gotw

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go-tailwind/internal/cssdiff"
	"github.com/gav4you/go-tailwind/tailwind"
)

// TestMixedContent builds one stylesheet for a Go back end and a Node front
// end: testdata/mixed/ has a small templ, Go, .gohtml, .tmpl, HTML, JSX, TSX,
// Vue, Svelte, Astro, Markdown and MDX file and every JavaScript and
// TypeScript extension. reference/make-mixed-fixtures.cjs ran Tailwind 3.4.17
// over them with the same globs and recorded what it looked up in each file
// and its CSS. Go must find the same files, the same candidates in each and
// all three CSS outputs byte for byte.
func TestMixedContent(t *testing.T) {
	const dir, config = "../testdata/mixed", "../testdata/default-resolved-config.json"
	b, err := os.ReadFile(filepath.Join(dir, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Content              []string
		Candidates           map[string][]string
		CSS, CLICSS, NextCSS string
	}
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(t.TempDir(), "input.css")
	if err := os.WriteFile(in, []byte("@tailwind utilities;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	o := Options{ConfigPath: config, Dir: dir, Frontend: []string{"web"}, Input: in, NoAutoprefixer: true}
	if got := o.addFrontends(nil, config); !slices.Equal(got, want.Content) {
		t.Fatalf("globs %q\n want %q", got, want.Content)
	}
	for _, p := range []struct {
		pipeline Pipeline
		css      string
	}{{PostCSS, want.CSS}, {CLI, want.CLICSS}, {Next, want.NextCSS}} {
		o.Pipeline = p.pipeline
		res, err := Build(o)
		if err != nil {
			t.Fatal(err)
		}
		if p.css == "" || res.CSS != p.css {
			r := cssdiff.Compare(p.css, res.CSS)
			t.Errorf("%s: CSS differs from Tailwind's: %s\n%s", p.pipeline, r.Summary(), r.Report(10))
		}
		var files []string
		for _, f := range res.Files {
			_, name, _ := strings.Cut(f, "/testdata/mixed/")
			files = append(files, name)
		}
		if names := slices.Sorted(maps.Keys(want.Candidates)); !slices.Equal(files, names) {
			t.Errorf("%s: files %q\n want %q", p.pipeline, files, names)
		}
	}

	o.Frontend = []string{"web", "wbe"}
	if res, err := Build(o); err == nil || !strings.Contains(err.Error(), `"wbe"`) {
		t.Errorf("a front end that isn't there: %d files, error %v", len(res.Files), err)
	}

	cfg, err := tailwind.LoadResolvedConfigFile(config)
	if err != nil {
		t.Fatal(err)
	}
	for f, list := range want.Candidates {
		set, err := tailwind.ExtractFiles(cfg, []string{filepath.Join(dir, f)})
		if err != nil {
			t.Fatal(err)
		}
		if got, list := slices.Sorted(maps.Keys(set)), slices.Sorted(slices.Values(list)); !slices.Equal(got, list) {
			t.Errorf("%s: candidates\n got %q\nwant %q", f, got, list)
		}
	}
}

// TestFrontendGlobs: a config in a front end's folder has its globs read from
// there, and they replace the ones for all files of that front end.
func TestFrontendGlobs(t *testing.T) {
	abs, err := filepath.Abs("site")
	if err != nil {
		t.Fatal(err)
	}
	abs = filepath.ToSlash(abs)
	web := []string{"web"}
	odd := tailwind.EscapeGlob("web [1]")
	for _, c := range []struct {
		o        Options
		in, want string
		all      string // the front ends with all files scanned
	}{
		{Options{ConfigPath: "tailwind.json"}, "./src/**/*.tsx", "./src/**/*.tsx", ""},
		{Options{Frontend: web}, "./src/**/*.tsx", "./src/**/*.tsx", "web"}, // a config as a Go value
		{Options{ConfigPath: "tailwind.json", Frontend: web}, "./src/**/*.tsx", "./src/**/*.tsx", "web"},
		{Options{ConfigPath: "website/tailwind.json", Frontend: web}, "./src/**/*.tsx", "./src/**/*.tsx", "web"},
		{Options{ConfigPath: "web/tailwind.json", Frontend: web}, "./src/**/*.tsx", "web/src/**/*.tsx", ""},
		{Options{ConfigPath: "web/tailwind.json", Frontend: web}, "!./src/gen", "!web/src/gen", ""},
		{Options{ConfigPath: "web/tailwind.json", Frontend: web}, "!(a|b)/*.tsx", "web/!(a|b)/*.tsx", ""},
		{Options{ConfigPath: "web/tailwind.json", Frontend: web}, "../ui/**/*.tsx", "ui/**/*.tsx", ""},
		{Options{ConfigPath: "web/tailwind.json", Frontend: web}, abs + "/*.tsx", abs + "/*.tsx", ""},
		{Options{ConfigPath: "web/tailwind.json", Frontend: []string{"admin", "./web/"}}, "./src/**/*.tsx", "web/src/**/*.tsx", "admin"},
		{Options{ConfigPath: "web/tailwind.json", Frontend: web, Content: []string{}}, "./src/**/*.tsx", "./src/**/*.tsx", "web"},
		{Options{ConfigPath: "site/web/tailwind.json", Dir: "site", Frontend: web}, "./src/**/*.tsx", "web/src/**/*.tsx", ""},
		{Options{ConfigPath: "site/tailwind.json", Dir: "api", Frontend: []string{"../site"}}, "./src/**/*.tsx", "../site/src/**/*.tsx", ""},
		{Options{ConfigPath: "site/tailwind.json", Frontend: []string{abs}}, "./src/**/*.tsx", abs + "/src/**/*.tsx", ""},
		{Options{ConfigPath: "web [1]/tailwind.json", Frontend: []string{"web [1]"}}, "./src/**/*.tsx", odd + "/src/**/*.tsx", ""},
		{Options{ConfigPath: "tailwind.json", Frontend: []string{"web [1]"}}, "./src/**/*.tsx", "./src/**/*.tsx", odd},
	} {
		globs := c.o.addFrontends([]string{c.in}, c.o.ConfigPath)
		var all []string
		for _, g := range globs {
			if f, ok := strings.CutSuffix(g, "/"+frontendContent); ok {
				all = append(all, f)
			}
		}
		if globs[0] != c.want || strings.Join(all, " ") != c.all {
			t.Errorf("%s with config %s, front ends %q: got %s and all of %q, want %s and all of %q", c.in, c.o.ConfigPath, c.o.Frontend, globs[0], all, c.want, c.all)
		}
	}
}

// TestFrontendConfig: without ConfigPath, the config is the one in Dir, or else
// the one in a front end's folder.
func TestFrontendConfig(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("in.css", "@tailwind utilities;")
	write("main.go", `package main; const button = "bg-brand mt-1"`)
	write("web/tailwind.config.js", `export default {
		content: ['./src/**/*.jsx'],
		theme: { extend: { colors: { brand: '#14968a' } } },
	}`)
	write("web/src/App.jsx", `<p className="mt-2 text-brand">`)
	write("web/tools/dev.jsx", `<p className="mt-3">`)
	b := NewBuilder(Options{Dir: dir, Frontend: []string{"web"}, Input: filepath.Join(dir, "in.css"), Pipeline: Next})
	check := func(want string) {
		t.Helper()
		if res, err := b.Build(); err != nil || res.CSS != want {
			t.Errorf("got %q, %v\nwant %q", res.CSS, err, want)
		}
	}
	check(".mt-1{margin-top:.25rem}.mt-2{margin-top:.5rem}.bg-brand{--tw-bg-opacity:1;background-color:rgb(20 150 138/var(--tw-bg-opacity,1))}.text-brand{--tw-text-opacity:1;color:rgb(20 150 138/var(--tw-text-opacity,1))}")

	write("web/src/Menu.jsx", `<p className="mt-4">`)
	write("web/src/App.jsx", `<p className="mt-2">`)
	check(".mt-1{margin-top:.25rem}.mt-2{margin-top:.5rem}.mt-4{margin-top:1rem}.bg-brand{--tw-bg-opacity:1;background-color:rgb(20 150 138/var(--tw-bg-opacity,1))}")

	// A config in Dir comes first. It says nothing about web, so all of web counts.
	write("tailwind.config.js", `module.exports = { content: ['./docs/*.html'] }`)
	write("docs/index.html", `<p class="mt-5">`)
	check(".mt-1{margin-top:.25rem}.mt-2{margin-top:.5rem}.mt-3{margin-top:.75rem}.mt-4{margin-top:1rem}.mt-5{margin-top:1.25rem}")
}

// TestFrontendTailwind4: Tailwind 4 gets both sides as well, wherever the front
// end is and whatever the stylesheet has in `source(…)`. What `@source not`
// leaves out stays out.
func TestFrontendTailwind4(t *testing.T) {
	dir := t.TempDir()
	tree(t, dir, "", map[string]string{
		"app/page.templ":               `<main class="flex">`,
		"web/src/App.jsx":              `<p className="grid">`,
		"web/old/App.jsx":              `<p className="hidden">`,
		"web/node_modules/ui/index.js": `const c = "block"`,
	})
	input := filepath.Join(dir, "web", "src", "index.css")
	for _, source := range []string{"", "source(none)", `source("../src")`} {
		tree(t, dir, "web/src", map[string]string{"index.css": `@tailwind utilities ` + source + `; @source not "../old";`})
		for _, o := range []Options{
			{Dir: dir, Frontend: []string{"web"}},
			{Dir: filepath.Join(dir, "app"), Frontend: []string{"../web"}},
			{Dir: filepath.Join(dir, "app"), Frontend: []string{filepath.Join(dir, "web")}},
		} {
			o.Input = input
			res, err := Build(o)
			_, css, _ := strings.Cut(res.CSS, "\n") // the first line is Tailwind's licence
			if want := ".flex {\n  display: flex;\n}\n.grid {\n  display: grid;\n}\n"; err != nil || css != want {
				t.Errorf("%s in %s with %q: got %q, %v\nwant %q", source, o.Dir, o.Frontend, css, err, want)
			}
		}
	}
}
