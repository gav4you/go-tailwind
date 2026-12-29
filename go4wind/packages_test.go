package go4wind

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

// inPackages returns the files of the npm packages whose stylesheets go4wind has.
func inPackages(t *testing.T) map[string]string {
	files := map[string]string{
		"tw-animate-css/package.json": `{ "version": "1.5.0", "exports": { ".": { "style": "./dist/tw-animate.css" }, "./prefix": { "style": "./dist/tw-animate-prefix.css" } } }`,
		"shadcn/package.json":         `{ "version": "4.24.1", "exports": { ".": "./dist/index.js", "./tailwind.css": "./dist/tailwind.css" } }`,
	}
	for _, name := range []string{"tw-animate-css", "tw-animate-css/prefix", "shadcn/tailwind.css"} {
		sheet, ok := tailwind4.PackageStylesheet(name)
		if !ok {
			t.Fatalf("there is no %s", name)
		}
		folder, file, _ := strings.Cut(sheet.Path, "/")
		files[folder+"/dist/"+file] = sheet.Content
	}
	return files
}

// theme is a stylesheet as projects with shadcn/ui have it.
const theme = `@import "tailwindcss";
@import "tw-animate-css";
@import "shadcn/tailwind.css";
@custom-variant dark (&:is(.dark *));
@theme inline { --color-background: var(--background); }
:root { --background: white; }
.card { @apply animate-in fade-in-0; }
`

const themePage = `<div class="bg-background data-open:animate-in data-closed:animate-out zoom-in-95 slide-in-from-top-2 no-scrollbar shimmer dark:flex"></div>`

// TestBuiltInPackages: the stylesheets of these packages are there without them, and give
// the same as with them.
func TestBuiltInPackages(t *testing.T) {
	prefixed := strings.NewReplacer(`"tailwindcss"`, `"tailwindcss" prefix(tw)`, "tw-animate-css", "tw-animate-css/prefix", "@apply animate-in fade-in-0", "@apply tw:animate-in tw:fade-in-0")
	for name, c := range map[string]struct{ css, page string }{
		"no prefix": {theme, themePage},
		"a prefix":  {prefixed.Replace(theme), strings.ReplaceAll(themePage, `="`, `="tw:animate-out tw:slide-out-to-left-3 `)},
	} {
		p := newProject(t, map[string]string{"css/app.css": c.css, "a.html": c.page})
		for _, o := range []Options{{}, {Minify: true}, {Pipeline: PostCSS}} {
			o.Dir, o.Input = p.dir, p.path("css/app.css")
			got, err := Build(o)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			installed := newProject(t, map[string]string{"css/app.css": c.css, "a.html": c.page})
			for file, text := range inPackages(t) {
				installed.write("node_modules/"+file, text)
			}
			o.Dir, o.Input = installed.dir, installed.path("css/app.css")
			want, err := Build(o)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if got.CSS != want.CSS || got.Candidates != want.Candidates || len(got.Warnings) > 0 {
				t.Errorf("%s: without the packages it is\n%s\nwant\n%s\nwarnings %q", name, got.CSS, want.CSS, got.Warnings)
			}
			if !strings.Contains(got.CSS, "--tw-enter-opacity") || len(got.Inputs) != 1 {
				t.Errorf("%s: files %q, CSS\n%s", name, got.Inputs, got.CSS)
			}
			if o.Pipeline == PostCSS {
				continue
			}
			if fromTexts, err := BuildText(TextOptions{CSS: c.css, Content: []string{c.page}, Minify: o.Minify}); err != nil || fromTexts.CSS != got.CSS {
				t.Errorf("%s: error %v, CSS from texts\n%s\nwant\n%s", name, err, fromTexts.CSS, got.CSS)
			}
		}
	}
}

// TestPackageInstalled: the package of the project is used when there is one, also from
// the build after the one that it was installed for.
func TestPackageInstalled(t *testing.T) {
	const own = ".own { color: red; }"
	p := newProject(t, map[string]string{"web/css/app.css": `@import "tw-animate-css"; @tailwind utilities;`, "web/a.html": `<p class="fade-in">`})
	b := NewBuilder(Options{Dir: p.path("web"), Input: p.path("web/css/app.css")})
	for _, step := range []struct {
		change func()
		isOwn  bool
	}{
		{func() {}, false},
		{func() {
			p.write("node_modules/tw-animate-css/index.css", own)
			p.write("node_modules/tw-animate-css/package.json", "{}")
		}, true},
		{func() { p.write("web/a.html", `<p class="fade-in p-1">`) }, true},
		{func() { p.write("node_modules/tw-animate-css/index.css", own+" .new { color: red; }") }, true},
		{func() {
			if err := os.RemoveAll(p.path("node_modules")); err != nil {
				t.Fatal(err)
			}
		}, false},
		{func() {
			p.write("web/css/node_modules/tw-animate-css/style.css", own)
			p.write("web/css/node_modules/tw-animate-css/package.json", `{ "style": "style.css" }`)
		}, true},
	} {
		step.change()
		res, err := b.Build()
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(res.CSS, ".own"); got != step.isOwn || strings.Contains(res.CSS, "--tw-enter-opacity") == step.isOwn {
			t.Errorf("own %t, want %t:\n%s", got, step.isOwn, res.CSS)
		}
		clean, err := Build(b.o)
		if err != nil || clean.CSS != res.CSS {
			t.Errorf("another CSS than in a new build:\n%s\nwant\n%s", res.CSS, clean.CSS)
		}
	}
}

// TestPackagesInNodeBuilds: the plugins for Node builds have the stylesheets too when
// the build doesn't find them, and there is no file to watch then.
func TestPackagesInNodeBuilds(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"css/app.css": theme, "a.html": themePage})
	name := p.path("css/app.css")
	want, err := Build(Options{Dir: p.dir, Input: name, Optimize: true})
	if err != nil {
		t.Fatal(err)
	}
	b := startStdio(t, Options{})
	for tool, req := range map[string]stdioRequest{
		"PostCSS": {Tree: treeOf(t, theme, name)},
		"Vite":    {CSS: theme, Vite: &viteRequest{File: name, Environment: "client"}},
		"webpack": {CSS: theme, Webpack: &webpackRequest{File: name}},
		"Bun":     {CSS: theme, Bundler: &bundlerRequest{}},
	} {
		req.From, req.Dir, req.Optimize = name, p.dir, true
		got := b.askWith(req, func(fileQuestion) string { return "" })
		if got.Error != nil || strings.TrimSpace(got.CSS) != strings.TrimSpace(want.CSS) {
			t.Errorf("%s: %+v, CSS\n%s\nwant\n%s", tool, got.Error, got.CSS, want.CSS)
		}
		if files := strings.Join(got.Files, " "); filepath.ToSlash(files) != filepath.ToSlash(p.path("a.html")) {
			t.Errorf("%s: it watches %s", tool, files)
		}
	}

	// Vite can have the package in a place of its own
	own := filepath.ToSlash(p.path("own.css"))
	p.write("own.css", ".own { color: red; }")
	got := startStdio(t, Options{}).askWith(stdioRequest{CSS: theme, From: name, Dir: p.dir, Vite: &viteRequest{File: name, Environment: "client"}}, func(q fileQuestion) string {
		if q.Name == "shadcn/tailwind.css" {
			return own
		}
		return ""
	})
	if got.Error != nil || !strings.Contains(got.CSS, ".own {") || strings.Contains(got.CSS, "scrollbar") || !slices.Contains(got.Files, own) {
		t.Errorf("%+v, it watches %q, CSS\n%s", got.Error, got.Files, got.CSS)
	}
}

// TestPackagePlaces: a mistake is in the `@import` then, and a source map has a name for
// each of the stylesheets.
func TestPackagePlaces(t *testing.T) {
	p := newProject(t, map[string]string{"css/app.css": "@import 'tailwindcss';\n@import 'tw-animate-css' layer(x);", "a.html": themePage})
	o := Options{Dir: p.dir, Input: p.path("css/app.css"), SourceMap: true}
	if _, err := Build(o); err == nil || err.Error() != p.path("css/app.css")+":2:1: `@utility` cannot be nested." {
		t.Errorf("error %v", err)
	}
	p.write("css/app.css", theme)
	res, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	var sourceMap struct{ Sources, SourcesContent []string }
	if err := json.Unmarshal([]byte(res.SourceMap), &sourceMap); err != nil {
		t.Fatal(err)
	}
	for i, name := range sourceMap.Sources {
		sourceMap.Sources[i] = strings.TrimPrefix(filepath.ToSlash(name), filepath.ToSlash(p.dir)+"/")
	}
	slices.Sort(sourceMap.Sources)
	if got, want := strings.Join(sourceMap.Sources, " "), "css/app.css shadcn/tailwind.css tailwindcss/index.css tw-animate-css/tw-animate.css"; got != want {
		t.Errorf("the source map has %s, want %s", got, want)
	}
	if len(sourceMap.SourcesContent) != len(sourceMap.Sources) || slices.Contains(sourceMap.SourcesContent, "") {
		t.Errorf("the source map lacks a stylesheet: %d of %d", len(sourceMap.SourcesContent), len(sourceMap.Sources))
	}
}

// TestMissingPackages: the message says what to write in place of a package that isn't
// there.
func TestMissingPackages(t *testing.T) {
	const without = ": it is not installed. Without Node, put the stylesheet of the package next to this one and write @import "
	p := newProject(t, map[string]string{
		"css/a.css": "a {}", "css/parts/b.css": "b {}", "css/c.css": "@import 'none';",
		"node_modules/ui/package.json": `{ "exports": { ".": "./index.js" } }`, "node_modules/ui/other.css": "u {}", "node_modules/plain/package.json": "{}",
	})
	for css, want := range map[string]string{
		"@import 'flowbite/src/themes/default';": "css/app.css:2:1: Can't resolve 'flowbite/src/themes/default' in 'css'" + without + `"./default.css"`,
		"@import 'swiper/css';":                  "css/app.css:2:1: Can't resolve 'swiper/css' in 'css'" + without + `"./swiper.css"`,
		"@import '@fontsource/inter';":           "css/app.css:2:1: Can't resolve '@fontsource/inter' in 'css'" + without + `"./inter.css"`,
		"@import 'tw-animate-css/none.css';":     "css/app.css:2:1: Can't resolve 'tw-animate-css/none.css' in 'css'" + without + `"./none.css"`,
		"@reference 'none';":                     "css/app.css:2:1: Can't resolve 'none' in 'css'" + without + `"./none.css"`,
		"@import './c.css';":                     "css/c.css:1:1: Can't resolve 'none' in 'css'" + without + `"./none.css"`,
		"@import 'a.css';":                       `css/app.css:2:1: Can't resolve 'a.css' in 'css': without ./ this is the name of a package. For the file, write @import "./a.css"`,
		"@import 'a';":                           `css/app.css:2:1: Can't resolve 'a' in 'css': without ./ this is the name of a package. For the file, write @import "./a"`,
		"@import 'parts/b.css';":                 `css/app.css:2:1: Can't resolve 'parts/b.css' in 'css': without ./ this is the name of a package. For the file, write @import "./parts/b.css"`,
		"@import './none.css';":                  "css/app.css:2:1: Can't resolve './none.css' in 'css'",
		"@import '../none.css';":                 "css/app.css:2:1: Can't resolve '../none.css' in 'css'",
		"@import '#none';":                       "css/app.css:2:1: Can't resolve '#none' in 'css'",
		"@import 'plain/none.css';":              "css/app.css:2:1: Can't resolve 'plain/none.css' in 'css'",
		"@import 'ui/other.css';":                `css/app.css:2:1: "./other.css" is not exported under the condition "style" from package node_modules/ui (see exports field in node_modules/ui/package.json)`,
	} {
		p.write("css/app.css", "@import 'tailwindcss';\n"+css)
		_, err := Build(Options{Dir: p.dir, Input: p.path("css/app.css")})
		if err == nil {
			t.Errorf("%s: no error", css)
			continue
		}
		if got := strings.ReplaceAll(filepath.ToSlash(err.Error()), filepath.ToSlash(p.dir)+"/", ""); got != want {
			t.Errorf("%s\n%s\nwant\n%s", css, got, want)
		}
	}
}
