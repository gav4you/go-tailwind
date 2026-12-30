package go4wind

import (
	"archive/zip"
	"errors"
	"fmt"
	"go/build"
	"io/fs"
	"maps"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gav4you/go4wind/tailwind"
)

// The modules the tests below build an app with. Each class is in one place
// only, so a class in the stylesheet tells which file was scanned.
var (
	// ui is a component library.
	ui = map[string]string{
		"go.mod": "module example.com/ui\n\ngo 1.24\n\nrequire github.com/a-h/templ v0.3.0\n",
		"button/button.templ": `package button

import "example.com/ui/internal/styles"

templ Button() {
	<button class={ "p-1", styles.Button }></button>
}
`,
		// Generated from button.templ: not read, so p-2 must not turn up.
		"button/button_templ.go": `package button

import (
	"example.com/ui/internal/styles"
	"github.com/a-h/templ"
)

func Button() templ.Component { return templ.Raw("p-2", styles.Button) }
`,
		"button/button.js":          `chip.className = "p-3"`,
		"button/button_test.go":     "package button\n\nconst inTest = \"p-4\"\n",
		"internal/styles/styles.go": "package styles\n\nconst Button = \"p-5\"\n",
		// Class names for the app's own markup, no components.
		"theme/theme.go": "package theme\n\nconst Panel = \"p-6\"\n",
		// Written by hand, without a template.
		"icon/icon.go": `package icon

import "github.com/a-h/templ"

func Icon() templ.Component { return templ.Raw("p-7") }
`,
		// Not imported by the app.
		"unused/unused_templ.go": `package unused

import (
	_ "example.com/missing"
	"github.com/a-h/templ"
)

func Unused() templ.Component { return templ.Raw("p-8") }
`,
	}

	templStub = map[string]string{
		"go.mod":   "module github.com/a-h/templ\n\ngo 1.24\n",
		"templ.go": "package templ\n\ntype Component interface{}\n\nfunc Raw(s ...string) Component { return \"p-9\" }\n",
	}

	// app uses ui/button and ui/theme from a template and ui/icon from Go.
	app = map[string]string{
		"go.mod": "module example.com/app\n\ngo 1.24\n\nrequire (\n\texample.com/ui v1.0.0\n\tgithub.com/a-h/templ v0.3.0\n)\n",
		"main.go": `package main

import (
	"example.com/app/views"
	"example.com/ui/icon"
)

func main() { println(views.Home(), icon.Icon()) }
`,
		"views/home.templ": `package views

import (
	"example.com/ui/button"
	"example.com/ui/theme"
)

templ Home() {
	<main class={ "m-1", theme.Panel }>@button.Button()</main>
}
`,
		"views/home_templ.go": `package views

import (
	"example.com/ui/button"
	"example.com/ui/theme"
	"github.com/a-h/templ"
)

func Home() templ.Component { return templ.Raw("m-1", theme.Panel, button.Button().(string)) }
`,
		// The app's own files are up to its content globs, so m-9 must not turn up.
		"views/home.js": `x.className = "m-9"`,
		// A module of its own that is not part of the app.
		"tools/go.mod":   "module example.com/app/tools\n\ngo 1.24\n",
		"tools/tools.go": "package tools\n\nimport _ \"example.com/missing\"\n",
	}
)

const (
	replaceUI    = "\nreplace example.com/ui => ../ui\n"
	replaceTempl = "\nreplace github.com/a-h/templ => ../templ\n"

	// workspace is a go.work file that takes the place of both.
	workspace = "go 1.24\n\nuse (\n\t./app\n\t./ui\n)\n\nreplace github.com/a-h/templ => ./templ\n"
)

// tree writes files into dir/name. A file given again later wins; an empty one
// is left out.
func tree(t *testing.T, dir, name string, files ...map[string]string) {
	t.Helper()
	all := map[string]string{}
	for _, f := range files {
		maps.Copy(all, f)
	}
	for f, text := range all {
		if text == "" {
			continue
		}
		path := filepath.Join(dir, name, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// remove deletes files or directories below dir.
func remove(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
	}
}

func goRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// offline makes the go command use nothing but the test's own files.
func offline(t *testing.T) {
	for k, v := range map[string]string{"GOENV": "off", "GOPROXY": "off", "GOFLAGS": "", "GOWORK": "", "GO111MODULE": "", "GOTOOLCHAIN": "local"} {
		t.Setenv(k, v)
	}
}

// askGo has the go command find the packages also where go.mod is enough: which
// files have a tag is left to it.
func askGo(t *testing.T) { t.Setenv("GOFLAGS", os.Getenv("GOFLAGS")+" -tags=none") }

// bothWays runs a test with the packages found from go.mod, and with the go
// command.
func bothWays(t *testing.T, name string, test func(t *testing.T, find func(t *testing.T))) {
	t.Run(name, func(t *testing.T) { test(t, func(t *testing.T) { t.Setenv("PATH", "") }) })
	t.Run(name+" with the go command", func(t *testing.T) { test(t, askGo) })
}

// classes builds the utilities for o and returns the p-* and m-* classes in the
// stylesheet, in order, and the whole result.
func classes(t *testing.T, o Options) (string, Result) {
	t.Helper()
	o.ConfigPath = "../testdata/default-resolved-config.json"
	o.Input = filepath.Join(t.TempDir(), "input.css")
	if err := os.WriteFile(o.Input, []byte("@tailwind utilities;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	o.Pipeline = PostCSS
	res, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for line := range strings.Lines(res.CSS) {
		if c, ok := strings.CutSuffix(strings.TrimSpace(line), " {"); ok && (strings.HasPrefix(c, ".p-") || strings.HasPrefix(c, ".m-")) {
			found = append(found, c[1:])
		}
	}
	slices.Sort(found)
	return strings.Join(found, " "), res
}

// TestLibraries: an app gets the classes of the component packages it imports,
// and only of those, wherever they are.
func TestLibraries(t *testing.T) {
	const (
		ofUI = "p-1 p-3 p-5 p-6 p-7" // button, its script and its helper, theme, icon
		all  = "m-1 " + ofUI
	)
	notGenerated := map[string]string{"views/home_templ.go": ""}
	for _, tc := range []struct {
		name    string
		setup   func(t *testing.T, dir string)
		app     string   // Options.Dir, below the test's directory (default app)
		content []string // default TemplContent
		web     []string // Options.Frontend
		want    string   // default all
		askGo   bool     // go.mod does not say where the packages are
	}{
		{name: "replace directive", setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", app, map[string]string{"go.mod": app["go.mod"] + replaceUI + replaceTempl})
		}},
		{name: "templates not generated yet", setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", app, notGenerated, map[string]string{"go.mod": app["go.mod"] + replaceUI + replaceTempl})
		}},
		{name: "import only in the template so far", setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", app, map[string]string{
				"go.mod":              app["go.mod"] + replaceUI + replaceTempl,
				"views/home_templ.go": "package views\n\nfunc Home() any { return nil }\n",
			})
		}},
		{name: "library newer than its generated code", setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", app, map[string]string{"go.mod": app["go.mod"] + replaceUI + replaceTempl})
			tree(t, dir, "ui", map[string]string{"button/button_templ.go": "package button\n\nimport \"github.com/a-h/templ\"\n\nfunc Button() templ.Component { return nil }\n"})
		}},
		{name: "library not generated yet", setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", app, map[string]string{"go.mod": app["go.mod"] + replaceUI + replaceTempl})
			remove(t, dir, "ui/button/button_templ.go", "ui/button/button_test.go")
		}},
		{name: "only templates in content", content: []string{"./**/*.templ"}, setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", app, map[string]string{"go.mod": app["go.mod"] + replaceUI + replaceTempl})
		}},
		{name: "vendor left out of content", askGo: true, content: append([]string{"!./vendor/**"}, TemplContent...), setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", app, map[string]string{"go.mod": app["go.mod"] + replaceUI + replaceTempl})
			goRun(t, filepath.Join(dir, "app"), "mod", "vendor")
			remove(t, dir, "ui") // so only the copy in vendor is left
		}},
		{name: "workspace", askGo: true, setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", app)
			tree(t, dir, "", map[string]string{"go.work": workspace})
		}},
		{name: "example app in the library's repository, nothing generated yet", askGo: true, app: "ui/example", setup: func(t *testing.T, dir string) {
			example := maps.Clone(app)
			for f, text := range example {
				example[f] = strings.ReplaceAll(text, "example.com/app", "example.com/ui/example")
			}
			tree(t, dir, "ui/example", example, notGenerated)
			tree(t, dir, "", map[string]string{"go.work": strings.Replace(workspace, "./app", "./ui/example", 1)})
			remove(t, dir, "ui/button/button_templ.go", "ui/button/button_test.go")
		}},
		{name: "module cache", setup: moduleCache},
		{name: "package whose path is also that of a module", askGo: true, setup: func(t *testing.T, dir string) {
			proxy(t, dir, map[string]map[string]string{"example.com/ui": ui, "example.com/ui/theme": {
				"go.mod": "module example.com/ui/theme\n\ngo 1.24\n", "dark/dark.go": "package dark\n",
			}})
			tree(t, dir, "app", app, map[string]string{"go.mod": app["go.mod"] + "\nrequire example.com/ui/theme v1.0.0\n" + replaceTempl})
			download(t, dir, "example.com/ui", "example.com/ui/theme")
		}},
		// As a Tailwind config lists a library by hand. The library is not taken
		// for an app, or the import missing in ui/unused would give a warning.
		{name: "module cache in content", content: append([]string{"../cache/example.com/ui@v1.0.0/**/*.templ"}, TemplContent...), setup: moduleCache},
		{name: "front end beside the Go module", app: "web", content: []string{"./*.html", "../app/**/*.templ"}, setup: besideFrontEnd, want: "m-1 m-2 " + ofUI},
		{name: "front end beside the Go module, Go files only", app: "web", content: []string{"./**/*.{html,go}", "../app/**/*.go"}, setup: besideFrontEnd, want: "m-1 m-2 " + ofUI},
		{name: "front end beside the Go module, by its folder", web: []string{"../web"}, setup: besideFrontEnd, want: "m-1 m-2 " + ofUI},
		{name: "folders that go.mod has under ignore", setup: func(t *testing.T, dir string) {
			if !slices.Contains(build.Default.ReleaseTags, "go1.25") {
				t.Skip("it is new in Go 1.25")
			}
			const unused = "package old\n\nimport _ \"example.com/ui/unused\"\n"
			tree(t, dir, "app", app, map[string]string{
				"go.mod":             app["go.mod"] + "\nignore ./old\n\nignore (\n\tviews/build\n\tgen\n)\n" + replaceUI + replaceTempl,
				"main.go":            "package main\n\nimport \"example.com/app/views\"\n\nfunc main() { println(views.Home()) }\n",
				"old/old.go":         unused,
				"old/a/old.go":       unused,
				"views/build/a.go":   unused,
				"a/views/build/a.go": unused,
				"views/gen/gen.go":   unused,
				"views/old/old.go":   "package old\n\nimport _ \"example.com/ui/icon\"\n", // ./old is only the one at the top
			})
		}},
		{name: "library open in an editor", setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", app, map[string]string{"go.mod": app["go.mod"] + replaceUI + replaceTempl})
			// The lock Emacs makes, a link to nowhere.
			if err := os.Symlink("me@host.1", filepath.Join(dir, "ui", "button", ".#button.templ")); err != nil {
				t.Skip(err)
			}
		}},
	} {
		test := func(t *testing.T, find func(t *testing.T)) {
			offline(t)
			dir := realPath(t.TempDir())
			tree(t, dir, "ui", ui)
			tree(t, dir, "templ", templStub)
			tc.setup(t, dir)
			find(t)
			if tc.app == "" {
				tc.app = "app"
			}
			if tc.content == nil {
				tc.content = TemplContent
			}
			if tc.want == "" {
				tc.want = all
			}
			got, res := classes(t, Options{Dir: filepath.Join(dir, tc.app), Content: tc.content, Frontend: tc.web})
			if got != tc.want {
				t.Errorf("classes %s, want %s\nfiles %s", got, tc.want, strings.Join(res.Files, "\n      "))
			}
			if l := strings.Join(res.Libraries, " "); l != "example.com/ui" || len(res.Warnings) > 0 {
				t.Errorf("libraries %q, warnings %q", l, res.Warnings)
			}
		}
		if tc.askGo {
			t.Run(tc.name, func(t *testing.T) { test(t, func(t *testing.T) {}) })
		} else {
			bothWays(t, tc.name, test)
		}
	}
}

// besideFrontEnd puts a front end that is not in a Go module next to the app. It
// has a Go file, as some npm packages do.
func besideFrontEnd(t *testing.T, dir string) {
	tree(t, dir, "app", app, map[string]string{"go.mod": app["go.mod"] + replaceUI + replaceTempl})
	tree(t, dir, "web", map[string]string{"index.html": `<p class="m-2"></p>`, "node_modules/pkg/pkg.go": "package pkg\n"})
}

// moduleCache has the app download ui from a proxy, which is a directory.
func moduleCache(t *testing.T, dir string) {
	proxy(t, dir, map[string]map[string]string{"example.com/ui": ui})
	tree(t, dir, "app", app, map[string]string{"go.mod": app["go.mod"] + replaceTempl})
	download(t, dir, "example.com/ui")
}

// proxy makes a module proxy with version 1.0.0 of each module, and an empty
// module cache.
func proxy(t *testing.T, dir string, modules map[string]map[string]string) {
	proxy := filepath.Join(dir, "proxy")
	t.Setenv("GOPROXY", "file:///"+strings.TrimPrefix(filepath.ToSlash(proxy), "/"))
	t.Setenv("GOMODCACHE", filepath.Join(dir, "cache"))
	t.Setenv("GOSUMDB", "off")
	for path, files := range modules {
		tree(t, proxy, escaped(path)+"/@v", map[string]string{"v1.0.0.info": `{"Version":"v1.0.0"}`, "v1.0.0.mod": files["go.mod"]})
		f, err := os.Create(filepath.Join(proxy, filepath.FromSlash(escaped(path)), "@v", "v1.0.0.zip"))
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(f)
		for name, text := range files {
			w, err := z.Create(path + "@v1.0.0/" + name)
			if err == nil {
				_, err = w.Write([]byte(text))
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := errors.Join(z.Close(), f.Close()); err != nil {
			t.Fatal(err)
		}
	}
}

// download has the go command download modules for the app and note their sums.
func download(t *testing.T, dir string, modules ...string) {
	flags := os.Getenv("GOFLAGS")
	t.Setenv("GOFLAGS", "-mod=mod -modcacherw")
	goRun(t, filepath.Join(dir, "app"), append([]string{"mod", "download"}, modules...)...)
	t.Setenv("GOFLAGS", flags)
}

// TestLibrariesGomponents: components can be made with gomponents too, under its
// new or its old path. Its own packages have none.
func TestLibrariesGomponents(t *testing.T) {
	for _, gomponents := range []string{"maragu.dev/gomponents", "github.com/maragudk/gomponents"} {
		bothWays(t, gomponents, func(t *testing.T, find func(t *testing.T)) {
			offline(t)
			dir := realPath(t.TempDir())
			tree(t, dir, "gomponents", map[string]string{
				"go.mod":        "module " + gomponents + "\n\ngo 1.24\n",
				"gomponents.go": "package gomponents\n\ntype Node interface{}\n\nfunc Attr(name, value string) Node { return \"p-9\" }\n",
				"html/html.go":  "package html\n\nimport g \"" + gomponents + "\"\n\nfunc Class(v string) g.Node { return g.Attr(\"class\", v+\"p-8\") }\n",
			})
			tree(t, dir, "kit", map[string]string{
				"go.mod":           "module example.com/kit\n\ngo 1.24\n\nrequire " + gomponents + " v1.0.0\n",
				"button/button.go": "package button\n\nimport (\n\t\"example.com/kit/styles\"\n\tg \"" + gomponents + "\"\n\t. \"" + gomponents + "/html\"\n)\n\nfunc Button() g.Node { return Class(\"p-1 \" + styles.Button) }\n",
				"styles/styles.go": "package styles\n\nconst Button = \"p-2\"\n",
				"unused/unused.go": "package unused\n\nimport _ \"" + gomponents + "\"\n\nconst Unused = \"p-3\"\n",
			})
			tree(t, dir, "app", map[string]string{
				"go.mod":  "module example.com/app\n\ngo 1.24\n\nrequire (\n\texample.com/kit v1.0.0\n\t" + gomponents + " v1.0.0\n)\n\nreplace example.com/kit => ../kit\n\nreplace " + gomponents + " => ../gomponents\n",
				"main.go": "package main\n\nimport (\n\t\"example.com/kit/button\"\n\t. \"" + gomponents + "/html\"\n)\n\nfunc main() { println(Class(\"m-1\"), button.Button()) }\n",
			})
			find(t)
			got, res := classes(t, Options{Dir: filepath.Join(dir, "app"), Content: TemplContent})
			if got != "m-1 p-1 p-2" || strings.Join(res.Libraries, " ") != "example.com/kit" || len(res.Warnings) > 0 {
				t.Errorf("classes %s, libraries %q, warnings %q", got, res.Libraries, res.Warnings)
			}
		})
	}
}

// TestLibrariesDownload: on a machine that does not have the modules yet, a build
// downloads the component libraries and nothing else but the go.mod files that
// say which modules are some.
func TestLibrariesDownload(t *testing.T) {
	offline(t)
	dir := realPath(t.TempDir())
	module := func(path string) map[string]string {
		return map[string]string{"go.mod": "module " + path + "\n\ngo 1.24\n", "p.go": "package p\n\nconst Class = \"p-9\"\n"}
	}
	proxy(t, dir, map[string]map[string]string{"example.com/ui": ui, "example.com/Other": module("example.com/Other"), "example.com/unused": module("example.com/unused")})
	tree(t, dir, "templ", templStub)
	tree(t, dir, "app", app, map[string]string{
		"go.mod":   app["go.mod"] + "\nrequire example.com/Other v1.0.0\n\nrequire example.com/unused v1.0.0\n" + replaceTempl,
		"other.go": "package main\n\nimport _ \"example.com/Other\"\n",
	})
	download(t, dir, "example.com/ui", "example.com/Other", "example.com/unused")
	o := Options{Dir: filepath.Join(dir, "app"), Content: TemplContent}
	t.Setenv("GOFLAGS", "-modcacherw") // so that the test can delete it

	t.Setenv("GOMODCACHE", filepath.Join(dir, "cache2"))
	t.Run("offline", func(t *testing.T) {
		t.Setenv("GOPROXY", "off")
		got, res := classes(t, o)
		if want := "classes from example.com/Other, example.com/ui/button and 2 more may be missing: "; got != "m-1" || len(res.Warnings) != 1 || !strings.HasPrefix(res.Warnings[0], want) {
			t.Errorf("classes %s, want m-1; warnings %q, want one that starts with %q", got, res.Warnings, want)
		}
	})
	for range 2 {
		if got, res := classes(t, o); got != "m-1 p-1 p-3 p-5 p-6 p-7" || len(res.Warnings) > 0 {
			t.Errorf("classes %s, warnings %q", got, res.Warnings)
		}
		var files []string
		cache := filepath.Join(dir, "cache2", "cache", "download")
		filepath.WalkDir(cache, func(path string, e fs.DirEntry, err error) error {
			if ext := filepath.Ext(path); ext == ".mod" || ext == ".zip" {
				rel, _ := filepath.Rel(cache, path)
				files = append(files, filepath.ToSlash(rel))
			}
			return err
		})
		if want := []string{"example.com/!other/@v/v1.0.0.mod", "example.com/ui/@v/v1.0.0.mod", "example.com/ui/@v/v1.0.0.zip"}; !slices.Equal(files, want) {
			t.Errorf("downloaded %q, want %q", files, want)
		}
		t.Setenv("PATH", "") // no need for the go command any more
	}
}

// TestLibrariesSameModule: components shared by the apps of one module. An app
// gets the packages it imports with what they need, not the rest of its own
// module's code and not the libraries of another app.
func TestLibrariesSameModule(t *testing.T) {
	mono := map[string]string{
		"go.mod":                    strings.Replace(app["go.mod"], "example.com/app", "example.com/mono", 1) + replaceUI + replaceTempl,
		"shop/home.templ":           "package shop\n\nimport \"example.com/mono/shared/card\"\n\ntempl Home() {\n\t<p class=\"m-1\">@card.Card()</p>\n}\n",
		"shop/shop.go":              "package shop\n\nimport _ \"example.com/mono/store\"\n",
		"store/store.go":            "package store\n\nconst Table = \"m-2\"\n",
		"shared/card/card.templ":    "package card\n\nimport \"example.com/mono/shared/styles\"\n\ntempl Card() {\n\t<p class={ \"m-3\", styles.Card }></p>\n}\n",
		"shared/card/card_templ.go": "package card\n\nimport (\n\t_ \"example.com/mono/shared/styles\"\n\t_ \"github.com/a-h/templ\"\n)\n",
		"shared/styles/styles.go":   "package styles\n\nconst Card = \"m-4\"\n",
		"admin/admin.go":            "package admin\n\nimport _ \"example.com/ui/button\"\n",
	}
	for _, tc := range []struct {
		name    string
		without []string
		content []string
		want    string
	}{
		{"generated", nil, TemplContent, "m-1 m-3 m-4"},
		{"not generated yet", []string{"shop/shop.go", "shared/card/card_templ.go"}, TemplContent, "m-1 m-3 m-4"},
		{"with Go files of another app", nil, append([]string{"../admin/*.go"}, TemplContent...), "m-1 m-3 m-4 p-1 p-3 p-5"},
	} {
		bothWays(t, tc.name, func(t *testing.T, find func(t *testing.T)) {
			offline(t)
			find(t)
			dir := realPath(t.TempDir())
			tree(t, dir, "ui", ui)
			tree(t, dir, "templ", templStub)
			files := maps.Clone(mono)
			for _, f := range tc.without {
				delete(files, f)
			}
			tree(t, dir, "mono", files)
			o := Options{Dir: filepath.Join(dir, "mono", "shop"), Content: tc.content}
			got, res := classes(t, o)
			if got != tc.want || len(res.Warnings) > 0 {
				t.Errorf("classes %s, want %s; warnings %q", got, tc.want, res.Warnings)
			}

			// The same with dir given through a link, and the files not.
			link := filepath.Join(dir, "link")
			if err := os.Symlink("mono", link); err != nil {
				t.Skip(err)
			}
			content, err := tailwind.GlobFiles(o.Dir, o.Content)
			if err != nil {
				t.Fatal(err)
			}
			want := res.Files
			if l := findLibraries(filepath.Join(link, "shop"), content, os.ReadFile); !slices.Equal(sorted(append(content, l.files...)), want) {
				t.Errorf("through a link: found %q, want what is not content of %q", l.files, want)
			}
		})
	}
}

// TestLibrariesLikeContent: the stylesheet is the one that the same packages
// listed by hand give, in the content globs or with @source. NoLibraries leaves
// them out.
func TestLibrariesLikeContent(t *testing.T) {
	offline(t)
	dir := realPath(t.TempDir())
	tree(t, dir, "ui", ui)
	tree(t, dir, "templ", templStub)
	tree(t, dir, "app", app, map[string]string{"go.mod": app["go.mod"] + replaceUI + replaceTempl})
	o := Options{Dir: filepath.Join(dir, "app"), Content: TemplContent}
	_, found := classes(t, o)
	o.NoLibraries = true
	if got, res := classes(t, o); got != "m-1" || res.Libraries != nil {
		t.Errorf("NoLibraries: classes %s, want m-1; libraries %q", got, res.Libraries)
	}
	o.Content = append([]string{"../ui/button/*.{templ,js}", "../ui/{internal/styles,theme,icon}/*.go"}, TemplContent...)
	if _, listed := classes(t, o); found.CSS != listed.CSS || !slices.Equal(found.Files, listed.Files) {
		t.Errorf("found by import:\n%s\n%s\nlisted by hand:\n%s\n%s", found.Files, found.CSS, listed.Files, listed.CSS)
	}

	tailwind4 := func(css string, noLibraries bool) Result {
		t.Helper()
		tree(t, dir, "app", map[string]string{"app.css": "@import \"tailwindcss\";\n" + css})
		res, err := Build(Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "app.css"), NoLibraries: noLibraries})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	found = tailwind4("", false)
	listed := tailwind4("@source \"../ui/button/*.{templ,js}\";\n@source \"../ui/{internal/styles,theme,icon}/*.go\";\n@source not \"../ui/button/*.go\";\n", true)
	if found.CSS != listed.CSS || !slices.Equal(found.Files, listed.Files) || !strings.Contains(found.CSS, ".p-7 {") || len(found.Libraries) != 1 {
		t.Errorf("Tailwind 4, found by import:\n%s\n%s\nlisted by hand:\n%s\n%s", found.Files, found.CSS, listed.Files, listed.CSS)
	}
}

// TestLibrariesWarnings: what cannot be looked at is reported, and the rest is
// built.
func TestLibrariesWarnings(t *testing.T) {
	offline(t)
	dir := realPath(t.TempDir())
	tree(t, dir, "ui", ui)
	tree(t, dir, "templ", templStub)
	tree(t, dir, "app", app, map[string]string{
		"go.mod":           app["go.mod"] + replaceUI + replaceTempl,
		"views/more.templ": "package views\n\nimport (\n\t\"example.com/app/db\"\n\t\"example.com/missing/card\"\n\t\"example.com/ui/theme/dark\"\n)\n\ntempl More(u db.User) {\n\t<p class={ \"m-2\", dark.Panel }>@card.Card()</p>\n}\n",
		"db/query.sql":     "SELECT 'p-9';\n",
	})
	o := Options{Dir: filepath.Join(dir, "app"), Content: TemplContent}
	got, res := classes(t, o)
	if want := "m-1 m-2 p-1 p-3 p-5 p-6 p-7"; got != want {
		t.Errorf("missing packages: classes %s, want %s", got, want)
	}
	// go get would not help with a package of the app itself.
	own := "classes from example.com/app/db may be missing: the project has no Go files there. If a tool such as sqlc writes them, run that first"
	if w := res.Warnings; len(w) != 3 || w[0] != own ||
		!strings.HasPrefix(w[1], "classes from example.com/missing/card may be missing: ") ||
		!strings.HasPrefix(w[2], "classes from example.com/ui/theme/dark may be missing: ") {
		t.Errorf("missing packages: warnings %q", w)
	}
	t.Run("ask go", func(t *testing.T) {
		askGo(t)
		if _, asked := classes(t, o); !slices.Equal(asked.Warnings, res.Warnings) {
			t.Errorf("missing packages: warnings %q, want %q", asked.Warnings, res.Warnings)
		}
	})

	t.Setenv("PATH", "")
	got, res = classes(t, o)
	if want := "m-1 m-2 p-1 p-3 p-5 p-6 p-7"; got != want || len(res.Warnings) != 2 || res.Warnings[0] != own ||
		!strings.HasPrefix(res.Warnings[1], "classes from example.com/missing/card and example.com/ui/theme/dark may be missing: ") {
		t.Errorf("no go command: classes %s, want %s; warnings %q", got, want, res.Warnings)
	}
	askGo(t)
	got, res = classes(t, o)
	if got != "m-1 m-2" || len(res.Warnings) != 1 || !strings.HasPrefix(res.Warnings[0], "classes from packages imported in ") {
		t.Errorf("no go command, but more than go.mod counts: classes %s, want m-1 m-2; warnings %q", got, res.Warnings)
	}

	remove(t, dir, "app/go.mod", "app/tools")
	got, res = classes(t, o)
	if got != "m-1 m-2" || len(res.Warnings) != 1 || !strings.HasSuffix(res.Warnings[0], ": there is no go.mod to find them with") {
		t.Errorf("no go.mod: classes %s, want m-1 m-2; warnings %q", got, res.Warnings)
	}
}

// TestLibrariesVendoredWorkspace: go work vendor puts the packages of others beside go.work, and
// from then on the go command only takes them from there.
func TestLibrariesVendoredWorkspace(t *testing.T) {
	offline(t)
	dir := realPath(t.TempDir())
	tree(t, dir, "ui", ui)
	tree(t, dir, "templ", templStub)
	tree(t, dir, "app", app)
	tree(t, dir, "", map[string]string{"go.work": workspace})
	o := Options{Dir: filepath.Join(dir, "app"), Content: TemplContent, ConfigPath: "../testdata/default-resolved-config.json"}
	b := NewBuilder(o)
	same := func(what string) []string {
		t.Helper()
		got, gotErr := b.Build()
		want, wantErr := Build(o)
		if gotErr != nil || wantErr != nil || got.CSS != want.CSS || !slices.Equal(got.Warnings, want.Warnings) {
			t.Errorf("%s: warnings %q, error %v; a clean build has the warnings %q, error %v", what, got.Warnings, gotErr, want.Warnings, wantErr)
		}
		return want.Warnings
	}
	if w := same("without it"); len(w) > 0 {
		t.Errorf("without it: warnings %q", w)
	}
	tree(t, dir, "", map[string]string{"vendor/modules.txt": "## workspace\n"})
	if w := same("without the packages"); len(w) == 0 {
		t.Error("without the packages: no warning")
	}
	remove(t, dir, "vendor")
	same("without it again")
}

// TestLibrariesEdits: after every edit of an app and of its library, a Builder
// gives what a clean build of the files gives, and that is what it gives with the
// go command.
func TestLibrariesEdits(t *testing.T) {
	type edit struct{ file, text string } // an empty text removes the file
	template := func(pkg, class string, imports ...string) string {
		s := "package " + pkg + "\n\n"
		for _, path := range imports {
			s += "import \"" + path + "\"\n"
		}
		return s + "\ntempl T() {\n\t<p class=\"" + class + "\"></p>\n}\n"
	}
	code := func(pkg, class string, imports ...string) string {
		s := "package " + pkg + "\n\n"
		for _, path := range imports {
			s += "import _ \"" + path + "\"\n"
		}
		return s + "\nconst Class = \"" + class + "\"\n"
	}
	withReplace := app["go.mod"] + replaceUI + replaceTempl
	edits := []edit{
		{"app/views/home.templ", template("views", "m-1", "example.com/ui/button")},
		{"app/views/home.templ", template("views", "m-2", "example.com/ui/button")},
		{"app/views/home.templ", template("views", "m-1", "example.com/ui/theme")},
		{"app/views/home.templ", template("views", "m-1", "example.com/ui/card", "example.com/ui/theme")},
		{"app/views/home.templ", template("views", "m-1")},
		{"app/views/home.templ", ""},
		{"app/views/home_templ.go", app["views/home_templ.go"]},
		{"app/views/home_templ.go", ""},
		{"app/views/new/new.templ", template("new", "m-3", "example.com/ui/icon")},
		{"app/views/new/new.templ", ""},
		{"app/main.go", app["main.go"]},
		{"app/main.go", code("main", "m-4", "example.com/app/views")},
		{"app/main.go", code("main", "m-4", "example.com/ui/unused")},
		{"app/helper/helper.go", code("helper", "m-5", "example.com/ui/icon")},
		{"app/helper/helper.go", code("helper", "m-5")},
		{"app/helper", ""},
		{"app/views/go.mod", "module example.com/app/views\n"},
		{"app/views/go.mod", ""},
		{"app/go.mod", withReplace},
		{"app/go.mod", app["go.mod"] + replaceTempl},
		{"app/go.mod", "module\n"},
		{"app/go.mod", ""},
		{"go.work", workspace},
		{"go.work", ""},
		{"ui/button/button.templ", ui["button/button.templ"]},
		{"ui/button/button.templ", template("button", "p-1 p-2")},
		{"ui/button/button_templ.go", ui["button/button_templ.go"]},
		{"ui/button/button_templ.go", ""},
		{"ui/button/button.js", ui["button/button.js"]},
		{"ui/button/button.js", ""},
		{"ui/button/button.min.js", `chip.className = "p-10"`},
		{"ui/card/card.templ", template("card", "p-11", "example.com/ui/icon")},
		{"ui/card/card.templ", ""},
		{"ui/theme/more.go", "package theme\n\nconst More = \"p-12\"\n"},
		{"ui/theme/more.go", ""},
		{"ui/theme/theme.go", "package theme\n\nimport _ \"example.com/ui/internal/styles\"\n\nconst Panel = \"p-6\"\n"},
		{"ui/theme/theme.go", ui["theme/theme.go"]},
		{"ui/internal/styles/styles.go", ui["internal/styles/styles.go"]},
		{"ui/internal/styles/styles.go", "package styles\n\nconst Button = \"p-14\"\n"},
	}
	const config = "../testdata/default-resolved-config.json"
	for seed, o := range []Options{
		{ConfigPath: config, Content: TemplContent},
		{ConfigPath: config, Content: []string{"./**/*.templ"}},
		{Version: 4},
	} {
		t.Run(fmt.Sprint(o.Version, o.Content), func(t *testing.T) {
			offline(t)
			dir := realPath(t.TempDir())
			tree(t, dir, "ui", ui)
			tree(t, dir, "templ", templStub)
			tree(t, dir, "app", app, map[string]string{"go.mod": withReplace})
			o.Dir = filepath.Join(dir, "app")
			b := NewBuilder(o)
			rnd := rand.New(rand.NewSource(int64(seed)))
			did := []string{"the start"}
			for range 40 {
				got, gotErr := b.Build()
				want, wantErr := Build(o)
				if gotErr != nil || wantErr != nil {
					t.Fatalf("after %s: error %v; a clean build gives %v", strings.Join(did, "\n"), gotErr, wantErr)
				}
				if got.CSS != want.CSS || !slices.Equal(got.Files, want.Files) || !slices.Equal(got.Libraries, want.Libraries) || !slices.Equal(got.Warnings, want.Warnings) {
					t.Fatalf("after %s:\nfiles %q\nlibraries %q, warnings %q\na clean build gives\nfiles %q\nlibraries %q, warnings %q",
						strings.Join(did, "\n"), got.Files, got.Libraries, got.Warnings, want.Files, want.Libraries, want.Warnings)
				}
				t.Setenv("GOFLAGS", "")
				askGo(t)
				asked, err := Build(o)
				t.Setenv("GOFLAGS", "")
				if err != nil || got.CSS != asked.CSS || !slices.Equal(got.Files, asked.Files) || !slices.Equal(got.Libraries, asked.Libraries) {
					t.Fatalf("after %s:\nfiles %q\nlibraries %q, warnings %q\nwith the go command\nfiles %q\nlibraries %q, warnings %q, error %v",
						strings.Join(did, "\n"), got.Files, got.Libraries, got.Warnings, asked.Files, asked.Libraries, asked.Warnings, err)
				}
				e := edits[rnd.Intn(len(edits))]
				did = append(did, fmt.Sprintf("%s: %q", e.file, e.text))
				if e.text == "" {
					remove(t, dir, e.file)
					continue
				}
				tree(t, dir, "", map[string]string{e.file: e.text})
				if rnd.Intn(4) > 0 { // or the Builder looks again at every file that is this new
					at := time.Now().Add(time.Duration(len(did)-1000) * time.Second)
					if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(e.file)), at, at); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

// TestWatchLibraries: Watch follows new imports and edits in a library, and
// names the files that were saved. Other saves don't run the go command.
func TestWatchLibraries(t *testing.T) {
	t.Run("go.mod", func(t *testing.T) { testWatchLibraries(t, false) })
	t.Run("workspace", func(t *testing.T) { testWatchLibraries(t, true) })
}

func testWatchLibraries(t *testing.T, workspace bool) {
	offline(t)
	goMod := app["go.mod"] + replaceTempl
	page := func(class string, imports ...string) string {
		s := "package views\n\n"
		for _, path := range imports {
			s += "import _ \"example.com/ui/" + path + "\"\n"
		}
		return s + "\ntempl Home() {\n\t<main class=\"" + class + "\"></main>\n}\n"
	}
	p := newProject(t, map[string]string{
		"tailwind.json":        configJSON(t, nil),
		"input.css":            "@tailwind utilities;\n",
		"app/go.mod":           goMod + replaceUI,
		"app/main.go":          "package main\n",
		"app/views/home.templ": page("p-4"),
	})
	tree(t, p.dir, "ui", ui)
	tree(t, p.dir, "templ", templStub)
	if workspace {
		p.write("go.work", "go 1.24\n\nuse ./app\n")
	}
	o := p.options()
	o.Dir, o.Content = p.path("app"), []string{"./**/*.templ"}
	events := p.watch(NewBuilder(o))
	want := func(changed, classes, library, warning string) {
		t.Helper()
		e := next(t, events)
		p.check(e, changed, "", classes)
		if l := strings.Join(e.Libraries, " "); l != library {
			t.Fatalf("libraries %q, want %q", l, library)
		}
		if w := strings.Join(e.Warnings, "\n"); !strings.Contains(w, warning) || warning == "" && w != "" {
			t.Fatalf("warnings %q, want %q", w, warning)
		}
	}
	want("", "p-4", "", "")
	p.write("app/views/home.templ", page("p-4", "button"))
	want("app/views/home.templ", "p-1 p-3 p-4 p-5", "example.com/ui", "")
	p.write("app/main.go", "package main\n\nimport _ \"example.com/ui/icon\"\n") // not content
	want("app/main.go", "p-1 p-3 p-4 p-5 p-7", "example.com/ui", "")
	p.write("app/new/new.go", "package new\n\nimport _ \"example.com/ui/theme\"\n")
	want("app/new/new.go", "p-1 p-3 p-4 p-5 p-6 p-7", "example.com/ui", "")
	p.write("ui/button/button.templ", strings.Replace(ui["button/button.templ"], "p-1", "p-2", 1))
	want("ui/button/button.templ", "p-2 p-3 p-4 p-5 p-6 p-7", "example.com/ui", "")
	p.write("ui/button/more.go", "package button\n\nconst more = \"p-8\"\n")
	want("ui/button/more.go", "p-2 p-3 p-4 p-5 p-6 p-7 p-8", "example.com/ui", "")
	p.remove("ui/button/more.go")
	want("ui/button/more.go", "p-2 p-3 p-4 p-5 p-6 p-7", "example.com/ui", "")
	p.write("app/go.mod", goMod)
	want("app/go.mod", "p-4", "", "classes from example.com/ui/button, example.com/ui/icon and example.com/ui/theme may be missing: ")
	p.write("app/go.mod", goMod+replaceUI)
	want("app/go.mod", "p-2 p-3 p-4 p-5 p-6 p-7", "example.com/ui", "")
	if !workspace {
		quiet(t, events)
		return
	}

	path := os.Getenv("PATH")
	t.Setenv("PATH", "")
	p.write("app/views/home.templ", page("p-1", "button"))
	want("app/views/home.templ", "p-1 p-2 p-3 p-5 p-6 p-7", "example.com/ui", "")
	p.write("app/views/home.templ", page("p-1"))
	want("app/views/home.templ", "p-1", "", "classes from packages imported in ")
	t.Setenv("PATH", path)
	p.write("app/views/home.templ", page("p-9"))
	want("app/views/home.templ", "p-6 p-7 p-9", "example.com/ui", "")
	quiet(t, events)
}

// TestLibrariesSameTime: a Go file can import something else and still have the
// time and size it had.
func TestLibrariesSameTime(t *testing.T) {
	offline(t)
	dir := realPath(t.TempDir())
	tree(t, dir, "ui", ui)
	tree(t, dir, "templ", templStub)
	tree(t, dir, "app", map[string]string{"go.mod": app["go.mod"] + replaceUI + replaceTempl, "a.templ": "p-9"})
	b := NewBuilder(Options{ConfigPath: "../testdata/default-resolved-config.json", Dir: filepath.Join(dir, "app"), Content: []string{"./*.templ"}, Pipeline: PostCSS})
	at := time.Now().Truncate(time.Second).Add(time.Second / 2)
	clock = func() time.Time { return at.Add(90 * time.Millisecond) }
	defer func() { clock = time.Now }()
	for _, path := range []string{"icon", "button", "icon"} {
		tree(t, dir, "app", map[string]string{"main.go": fmt.Sprintf("package main\n\nimport _ \"example.com/ui/%s\"%*s\n", path, 9-len(path), "")})
		if err := os.Chtimes(filepath.Join(dir, "app", "main.go"), at, at); err != nil {
			t.Fatal(err)
		}
		res, err := b.Build()
		if err != nil || strings.Contains(res.CSS, ".p-7 {") != (path == "icon") || strings.Contains(res.CSS, ".p-1 {") != (path == "button") {
			t.Fatalf("importing %s: err %v, files %q", path, err, res.Files)
		}
	}
}

// TestLibrariesSavedDuringLook: a file can be saved at any time while Watch looks at the
// files. The event names it alone, also when others are just as new.
func TestLibrariesSavedDuringLook(t *testing.T) {
	icon := "package main\n\nimport _ \"example.com/ui/icon\"\n"
	for name, save := range map[string]struct{ file, before, after, was, is string }{
		"template": {"home.templ", "p-4", "package main\n\nimport _ \"example.com/ui/button\"\n\n// p-4\n", "p-4", "p-1 p-3 p-4 p-5"},
		"Go file":  {"main.go", "package main\n", icon, "p-4", "p-4 p-7"},
		"new":      {"icon.go", "", icon, "p-4", "p-4 p-7"},
		"removed":  {"icon.go", icon, "", "p-4 p-7", "p-4"},
		"go.mod":   {"go.mod", app["go.mod"] + replaceTempl, app["go.mod"] + replaceTempl + replaceUI, "p-4", "p-4 p-7"},
	} {
		t.Run(name, func(t *testing.T) {
			offline(t)
			defer func() { clock = time.Now }()
			p := newProject(t, map[string]string{"tailwind.json": configJSON(t, nil), "input.css": "@tailwind utilities;\n"})
			tree(t, p.dir, "ui", ui)
			tree(t, p.dir, "templ", templStub)
			for call, saved := 1, true; saved; call++ {
				app := map[string]string{"go.mod": app["go.mod"] + replaceUI + replaceTempl, "main.go": "package main\n", "home.templ": "p-4"}
				if save.file == "go.mod" {
					app["icon.go"] = icon
				}
				app[save.file] = save.before
				dir := fmt.Sprintf("app%d/", call)
				for file, text := range app {
					if text != "" {
						p.write(dir+file, text)
					}
				}
				o := p.options()
				o.Dir, o.Content = p.path(dir), []string{"./*.templ"}
				w := watcher{b: NewBuilder(o)}
				e, _, _ := w.look()
				p.check(e, "", "", save.was)

				// The look asks for the time at every step.
				var calls atomic.Int32
				clock = func() time.Time {
					if calls.Add(1) != int32(call) {
					} else if save.after == "" {
						p.remove(dir + save.file)
					} else {
						p.write(dir+save.file, save.after)
					}
					return time.Now()
				}
				e, report, _ := w.look()
				clock = time.Now
				if saved = calls.Load() >= int32(call); !saved {
					break
				}
				for looks := 0; !report && looks < 5; looks++ {
					e, report, _ = w.look()
				}
				if !report || p.names(e) != dir+save.file {
					t.Errorf("saved at step %d: reported %v, changed %q", call, report, p.names(e))
				}
				p.check(e, p.names(e), "", save.is)
			}
		})
	}
}

// TestLibrariesHalfSaves: no event shows a library without its class because
// one of the files that lead to it is half saved.
func TestLibrariesHalfSaves(t *testing.T) {
	const goMod = "module example.com/app\n\ngo 1.24\n"
	for name, places := range map[string]map[string]string{
		"workspace": {"go.mod": goMod, "go.work": "go 1.24\n\nuse .\n\nuse ./ui\n"},
		"replace":   {"go.mod": goMod + "\nrequire example.com/ui v0.0.0\n\nreplace example.com/ui => ./ui\n"},
	} {
		t.Run(name, func(t *testing.T) {
			offline(t)
			files := map[string]string{
				"input.css": "@tailwind utilities;\n.part { color: red }\n", "tailwind.json": configJSON(t, nil), "b.templ": "p-2",
				"ui/ui.templ": "package ui\n\n// p-1\n", "ui/ui.go": "package ui\n", "ui/go.mod": "module example.com/ui\n\ngo 1.24\n",
				"app.go": "package app\n\nimport _ \"example.com/ui\"\n",
			}
			maps.Copy(files, places)
			testHalfSaves(t, files, func(p *project) Options {
				o := p.options()
				o.Content = []string{"./*.templ"}
				return o
			})
		})
	}
}
