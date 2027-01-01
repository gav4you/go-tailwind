package go4wind

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// kit is a component library that has a stylesheet for its components, which uses other
// files of the library. Each class is in one place only.
var (
	kit = map[string]string{
		"go.mod":               "module example.com/kit\n\ngo 1.24\n",
		"index.css":            "@import './css/theme.css';\n",
		"css/css.go":           "package css\n",
		"css/theme.css":        "@import './colors';\n@source '../helpers';\n.kit { color: var(--color-kit) }\n",
		"css/colors.css":       "@theme { --color-kit: #123456 }\n",
		"helpers/helpers.go":   "package helpers\n\nconst Box = \"p-1\"\n",
		"views/views.go":       "package views\n",
		"views/button.templ":   `<button class="p-2 text-kit">`,
		"views/old/card.templ": `<p class="p-3">`,
	}
	// kitApp has the same classes as its library, and p-9 that isn't scanned.
	kitApp = map[string]string{
		"go.mod":      "module example.com/app\n\ngo 1.24\n\nrequire example.com/kit v1.0.0\n",
		"main.go":     "package main\n\nfunc main() {}\n",
		"web/a.html":  `<p class="p-9">`,
		"web/app.css": "@import 'tailwindcss' source(none);\n@import 'example.com/kit/css/theme.css';\n@source 'example.com/kit/views';\n@source not 'example.com/kit/views/old/*.templ';\n",
	}
)

const replaceKit = "\nreplace example.com/kit => ../kit\n"

// TestGoFiles: a stylesheet can name what is in a Go module by its path in Go. The result
// is the same as with the folder of the module in place of that path.
func TestGoFiles(t *testing.T) {
	kitCache := func(t *testing.T, dir string) {
		proxy(t, dir, map[string]map[string]string{"example.com/kit": kit})
		tree(t, dir, "app", kitApp)
		download(t, dir, "example.com/kit")
	}
	for _, tc := range []struct {
		name   string
		setup  func(t *testing.T, dir string)
		folder string // of the module, seen from the stylesheet
		askGo  bool   // go.mod doesn't say where it is
	}{
		{name: "replace directive", folder: "../../kit", setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", kitApp, map[string]string{"go.mod": kitApp["go.mod"] + replaceKit})
		}},
		{name: "module cache", folder: "../../cache/example.com/kit@v1.0.0", setup: kitCache},
		{name: "vendor", folder: "../vendor/example.com/kit", setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", kitApp, map[string]string{
				"go.mod":  kitApp["go.mod"] + replaceKit,
				"main.go": "package main\n\nimport (\n\t_ \"example.com/kit/css\"\n\t_ \"example.com/kit/helpers\"\n\t_ \"example.com/kit/views\"\n)\n\nfunc main() {}\n",
			})
			goRun(t, filepath.Join(dir, "app"), "mod", "vendor")
			remove(t, dir, "kit")
		}},
		{name: "vendor without the folders that no package imports", folder: "../../cache/example.com/kit@v1.0.0", setup: func(t *testing.T, dir string) {
			kitCache(t, dir)
			tree(t, dir, "app", map[string]string{"vendor/modules.txt": "# example.com/kit v1.0.0\n## explicit; go 1.24\n"})
		}},
		{name: "workspace", askGo: true, folder: "../../kit", setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", kitApp)
			tree(t, dir, "", map[string]string{"go.work": "go 1.24\n\nuse (\n\t./app\n\t./kit\n)\n"})
		}},
		{name: "vendor of a workspace", askGo: true, folder: "../../vendor/example.com/kit", setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", kitApp, map[string]string{
				"main.go": "package main\n\nimport (\n\t_ \"example.com/kit/css\"\n\t_ \"example.com/kit/helpers\"\n\t_ \"example.com/kit/views\"\n)\n\nfunc main() {}\n",
			})
			tree(t, dir, "", map[string]string{"go.work": "go 1.24\n\nuse ./app\n\nreplace example.com/kit => ./kit\n"})
			goRun(t, dir, "work", "vendor")
			remove(t, dir, "kit")
		}},
		{name: "its own module", folder: "..", setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", kitApp, kit)
		}},
		{name: "front end with a go.mod of its own", folder: "../../kit", setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", kitApp, map[string]string{"go.mod": kitApp["go.mod"] + replaceKit, "web/go.mod": "module web\n"})
		}},
		{name: "front end with an empty go.mod", folder: "../../kit", setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", kitApp, map[string]string{"go.mod": kitApp["go.mod"] + replaceKit, "web/go.mod": "\n"})
		}},
		{name: "folder that is a module too", folder: "../../kit", setup: func(t *testing.T, dir string) {
			tree(t, dir, "app", kitApp, map[string]string{"go.mod": kitApp["go.mod"] + replaceKit})
			tree(t, dir, "kit", map[string]string{"css/go.mod": "module example.com/kit/css\n"})
		}},
	} {
		test := func(t *testing.T, find func(t *testing.T)) {
			offline(t)
			dir := realPath(t.TempDir())
			tree(t, dir, "kit", kit)
			tc.setup(t, dir)
			find(t)
			app := filepath.Join(dir, "app")
			input := filepath.Join(app, "web", "app.css")
			build := func() Result {
				t.Helper()
				res, err := Build(Options{Dir: app, Input: input, Minify: true, NoLibraries: os.Getenv("PATH") == ""})
				if err != nil {
					t.Fatal(err)
				}
				return res
			}
			got := build()
			for _, want := range []string{"--color-kit:#123456", ".p-1{", ".p-2{", ".text-kit{", ".kit{"} {
				if !strings.Contains(got.CSS, want) {
					t.Errorf("no %s in\n%s", want, got.CSS)
				}
			}
			tree(t, dir, "app", map[string]string{"web/app.css": strings.ReplaceAll(kitApp["web/app.css"], "example.com/kit/", tc.folder+"/")})
			if want := build(); got.CSS != want.CSS || !slices.Equal(got.Files, want.Files) || len(got.Warnings) > 0 {
				t.Errorf("warnings %q, files %q, CSS\n%s\nwant files %q, CSS\n%s", got.Warnings, got.Files, got.CSS, want.Files, want.CSS)
			}
		}
		if tc.askGo {
			t.Run(tc.name, func(t *testing.T) { test(t, func(t *testing.T) {}) })
		} else {
			bothWays(t, tc.name, test)
		}
	}
}

// TestGoFilesNames: what a name in a stylesheet leads to.
func TestGoFilesNames(t *testing.T) {
	offline(t)
	dir := realPath(t.TempDir())
	color := func(name string) string { return "@theme static { --color-" + name + ": red }\n" }
	tree(t, dir, "kit", kit, map[string]string{
		"css/dots.min.css":      color("dots"),
		"css/paper.css":         ".own { color: black }\n",
		"plugins/box.css":       "@plugin './box.js';\n",
		"plugins/box.js":        "module.exports = ({ addUtilities }) => addUtilities({ '.box': { top: '1px' } })\n",
		"pkg/package.json":      `{ "style": "main.css" }`,
		"pkg/main.css":          color("main"),
		"app/entry.css":         "@import 'tailwindcss';\n",
		"node_modules/x/x.css":  "", // so that there is such a folder
		"other/example.com/a.b": "",
	})
	tree(t, dir, "short", map[string]string{"go.mod": "module short\n", "short.css": color("short")})
	tree(t, dir, "sub", map[string]string{"go.mod": "module example.com/kit/sub\n", "a.css": color("sub")})
	tree(t, dir, "app", map[string]string{
		"go.mod": kitApp["go.mod"] + "require example.com/kit/sub v1.0.0\nrequire short v1.0.0\n" + replaceKit +
			"replace example.com/kit/sub => ../sub\nreplace short => ../short\n",
		"web/node_modules/example.com/kit/npm.css": color("npm"),
		"web/own.example/a.html":                   "p-7",
	})
	tree(t, dir, "kit", map[string]string{"sub/a.css": color("hidden"), "npm.css": color("hidden"), "sub/b.css": color("below")})
	t.Setenv("PATH", "")
	for css, want := range map[string]string{
		"@import 'example.com/kit';":                      "--color-kit: .p-1{",
		"@import 'example.com/kit/';":                     "--color-kit: .p-1{",
		"@import 'example.com/kit/css/theme';":            "--color-kit: .p-1{",
		"@import 'example.com/kit/css/dots.min';":         "--color-dots:",
		"@import 'example.com/kit/pkg';":                  "--color-main:",
		"@import 'example.com/kit/plugins/box';":          ".box{top:1px}",
		"@reference 'example.com/kit/css/dots.min.css';":  "",
		"@import 'example.com/kit/sub/a.css';":            "--color-sub:",   // that of the module by this name
		"@import 'example.com/kit/sub/b.css';":            "--color-below:", // which doesn't have this
		"@import 'example.com/kit/npm.css';":              "--color-npm:",   // npm's packages go first
		"@import 'short/short.css';":                      "--color-short:",
		"@import 'example.com/kit/css/paper.css' print;":  "@media print{",
		"@source 'example.com/kit';":                      ".p-1{ .p-2{ .p-3{",
		"@source 'example.com/kit/';":                     ".p-1{ .p-2{ .p-3{",
		"@source 'example.com/kit/views/old/card.templ';": ".p-3{",
		"@source 'example.com/kit/*/{button,x}.templ';":   ".p-2{",
		"@source 'example.com/kit/v*/*.{html,templ}';":    ".p-2{",
		"@source 'own.example/*';":                        ".p-7{", // it is a folder here
		"@source './own.example/*';":                      ".p-7{",
		"@source not 'example.com/none/a';":               "",
	} {
		tree(t, dir, "app", map[string]string{"web/app.css": "@import 'tailwindcss' source(none);\n@source inline('box');\n" + css})
		res, err := Build(Options{Dir: filepath.Join(dir, "app"), Input: filepath.Join(dir, "app", "web", "app.css"), Minify: true})
		if err != nil {
			t.Errorf("%s: %v", css, err)
			continue
		}
		var got []string
		for _, text := range []string{"--color-kit:", "--color-dots:", "--color-main:", ".box{top:1px}", "--color-sub:", "--color-below:", "--color-npm:", "--color-short:", "--color-hidden:", "@media print{", ".p-1{", ".p-2{", ".p-3{", ".p-7{"} {
			if strings.Contains(res.CSS, text) {
				got = append(got, text)
			}
		}
		if got := strings.Join(got, " "); got != want {
			t.Errorf("%s\ngot  %s\nwant %s", css, got, want)
		}
	}
	// The version of Tailwind can be in the stylesheet of a module only
	tree(t, dir, "app", map[string]string{"web/app.css": "@import 'example.com/kit/app/entry.css';", "web/a.html": `<p class="p-1">`})
	res, err := Build(Options{Dir: filepath.Join(dir, "app"), Input: filepath.Join(dir, "app", "web", "app.css")})
	if err != nil || res.Version != 4 || !strings.Contains(res.CSS, ".p-1 {") {
		t.Errorf("version %d, err %v", res.Version, err)
	}
}

// TestGoFilesMissing: when there is no such file, the message says what is wrong.
func TestGoFilesMissing(t *testing.T) {
	theme, views := "@import 'example.com/kit/css/theme.css';", "@source 'example.com/kit/views';"
	inWork := map[string]string{"go.work": "go 1.24\n\nuse ./app\n", "app/go.mod": kitApp["go.mod"] + replaceKit}
	for name, tt := range map[string]struct {
		files map[string]string // besides the module in the folder kit
		css   string
		o     Options
		noGo  bool // there is no go command
		want  string
	}{
		"no go.mod":            {css: theme, want: "there is no go.mod to find its module with"},
		"not in go.mod":        {files: map[string]string{"app/go.mod": "module example.com/app\n\ngo 1.24\n"}, css: theme, want: "no module in DIR/app/go.mod has such a path. Add it with go get"},
		"not in either go.mod": {files: map[string]string{"go.mod": "module a\n\ngo 1.24\n", "app/go.mod": "module b\n\ngo 1.24\n"}, css: theme, want: "no module in DIR/app/go.mod and DIR/go.mod has such a path. Add it with go get"},
		"not in the module":    {files: map[string]string{"app/go.mod": kitApp["go.mod"] + replaceKit}, css: "@import 'example.com/kit/css/none.css';", want: "there is no css/none.css in DIR/kit, the folder of the module example.com/kit"},
		"no main stylesheet":   {files: map[string]string{"app/go.mod": kitApp["go.mod"] + replaceKit}, css: "@import 'example.com/kit/views/';", want: "there is no views/ in DIR/kit, the folder of the module example.com/kit"},
		"not to be downloaded": {files: map[string]string{"app/go.mod": kitApp["go.mod"]}, css: theme, want: "missing go.sum entry for module providing package example.com/kit; to add: go mod download example.com/kit"},
		"vendored": {files: map[string]string{"app/go.mod": kitApp["go.mod"], "app/vendor/modules.txt": "# example.com/kit v1.0.0\n## explicit\n"}, css: theme,
			want: "go mod vendor copies only the folders of packages that are imported, and missing go.sum entry for module providing package example.com/kit; to add: go mod download example.com/kit"},
		"without the libraries": {files: inWork, css: theme, o: Options{NoLibraries: true}, want: "finding its module takes the go command, which -no-libraries turns off"},
		"without Go":            {files: inWork, css: theme, noGo: true, want: `exec: "go": executable file not found in `},

		"source, no go.mod":          {css: views, want: "there is no go.mod to find its module with"},
		"source, not in go.mod":      {files: map[string]string{"app/go.mod": "module example.com/app\n\ngo 1.24\n"}, css: views, want: "no module in DIR/app/go.mod has such a path. Add it with go get"},
		"source, not in the module":  {files: map[string]string{"app/go.mod": kitApp["go.mod"] + replaceKit}, css: "@source 'example.com/kit/none/**/*.templ';", want: "there is no none/**/*.templ in DIR/kit, the folder of the module example.com/kit"},
		"source, no such folder":     {files: map[string]string{"app/go.mod": kitApp["go.mod"] + replaceKit}, css: "@source 'none/views';"},
		"source, without components": {files: inWork, css: views, o: Options{NoLibraries: true}, want: "finding its module takes the go command, which -no-libraries turns off"},
	} {
		t.Run(name, func(t *testing.T) {
			offline(t)
			dir := realPath(t.TempDir())
			t.Setenv("GOMODCACHE", filepath.Join(dir, "cache"))
			tree(t, dir, "kit", kit)
			tree(t, dir, "", tt.files, map[string]string{"app/app.css": "@import 'tailwindcss';\n" + tt.css, "app/a.html": `<p class="p-1">`})
			if tt.noGo {
				t.Setenv("PATH", "")
			}
			o := tt.o
			o.Dir, o.Input = filepath.Join(dir, "app"), filepath.Join(dir, "app", "app.css")
			res, err := Build(o)
			said, want := strings.Join(res.Warnings, "\n"), ""
			name := strings.Split(tt.css, "'")[1]
			switch {
			case strings.HasPrefix(tt.css, "@import"):
				said, want = fmt.Sprint(err), fmt.Sprintf("DIR/app/app.css:2:1: Can't resolve '%s' in 'DIR/app': %s", name, tt.want)
			case err != nil:
				t.Fatal(err)
			case tt.want != "":
				want = fmt.Sprintf("classes from %s may be missing: %s", name, tt.want)
			}
			said = filepath.ToSlash(strings.ReplaceAll(said, dir, "DIR"))
			if said != want && !(tt.noGo && strings.HasPrefix(said, want)) {
				t.Errorf("it says\n%s\nwant\n%s", said, want)
			}
		})
	}
}

// TestGoFilesDownload: on a machine that doesn't have the module yet, a build downloads it,
// and no other.
func TestGoFilesDownload(t *testing.T) {
	for name, css := range map[string]string{"stylesheet": "@import 'example.com/kit/css/theme.css';", "source": "@source 'example.com/kit/views';"} {
		t.Run(name, func(t *testing.T) { testGoFilesDownload(t, css) })
	}
}

// TestGoFilesShortPath: the same for a module whose path has no "/", such as gioui.org.
func TestGoFilesShortPath(t *testing.T) {
	offline(t)
	dir := realPath(t.TempDir())
	proxy(t, dir, map[string]map[string]string{"example.com": {"go.mod": "module example.com\n\ngo 1.24\n", "index.css": ".kit { top: 0 }\n"}})
	tree(t, dir, "app", map[string]string{
		"go.mod": "module example.org/app\n\ngo 1.24\n\nrequire example.com v1.0.0\n", "app.css": "@import 'tailwindcss' source(none);\n@import 'example.com';\n",
	})
	download(t, dir, "example.com")
	t.Setenv("GOFLAGS", "-modcacherw") // so that the test can delete it
	t.Setenv("GOMODCACHE", filepath.Join(dir, "cache2"))
	res, err := Build(Options{Dir: filepath.Join(dir, "app"), Input: filepath.Join(dir, "app", "app.css")})
	if err != nil || len(res.Warnings) > 0 || !strings.Contains(res.CSS, ".kit {") {
		t.Errorf("err %v, warnings %q, CSS\n%s", err, res.Warnings, res.CSS)
	}
}

func testGoFilesDownload(t *testing.T, css string) {
	offline(t)
	dir := realPath(t.TempDir())
	other := map[string]string{"go.mod": "module example.com/other\n\ngo 1.24\n", "p.go": "package p\n"}
	proxy(t, dir, map[string]map[string]string{"example.com/kit": kit, "example.com/other": other})
	tree(t, dir, "app", kitApp, map[string]string{
		"go.mod": kitApp["go.mod"] + "\nrequire example.com/other v1.0.0\n", "web/app.css": "@import 'tailwindcss';\n" + css,
	})
	download(t, dir, "example.com/kit", "example.com/other")
	t.Setenv("GOFLAGS", "-modcacherw") // so that the test can delete it
	t.Setenv("GOMODCACHE", filepath.Join(dir, "cache2"))
	goMod, _ := os.ReadFile(filepath.Join(dir, "app", "go.mod"))
	for range 2 {
		res, err := Build(Options{Dir: filepath.Join(dir, "app"), Input: filepath.Join(dir, "app", "web", "app.css")})
		if err != nil || len(res.Warnings) > 0 || !strings.Contains(res.CSS, ".p-") {
			t.Fatalf("err %v, warnings %q, CSS\n%s", err, res.Warnings, res.CSS)
		}
		var zips []string
		filepath.WalkDir(filepath.Join(dir, "cache2"), func(path string, e fs.DirEntry, err error) error {
			if filepath.Ext(path) == ".zip" {
				zips = append(zips, filepath.Base(filepath.Dir(filepath.Dir(path))))
			}
			return err
		})
		if !slices.Equal(zips, []string{"kit"}) {
			t.Errorf("downloaded %q", zips)
		}
		t.Setenv("PATH", "") // no need for the go command any more
	}
	if now, _ := os.ReadFile(filepath.Join(dir, "app", "go.mod")); string(now) != string(goMod) {
		t.Errorf("go.mod is another one now:\n%s", now)
	}
}

// TestWatchGoFiles: Watch follows the stylesheet of a module, and go.mod.
func TestWatchGoFiles(t *testing.T) {
	offline(t)
	p := newProject(t, nil)
	for name, text := range kitApp {
		p.write("app/"+name, text)
	}
	for _, folder := range []string{"kit", "kit2"} {
		for name, text := range kit {
			p.write(folder+"/"+name, strings.ReplaceAll(text, "#123456", "#"+strings.Repeat(fmt.Sprint(len(folder)), 6)))
		}
	}
	p.write("app/go.mod", "module example.com/app\n\ngo 1.24\n")
	events := p.watch(NewBuilder(Options{Dir: p.path("app"), Input: p.path("app/web/app.css"), Minify: true}))
	want := func(changed, errText, css string) {
		t.Helper()
		e := next(t, events)
		if p.names(e) != changed || errText == "" && e.Err != nil || !strings.Contains(fmt.Sprint(e.Err), errText) || !strings.Contains(e.CSS, css) {
			t.Fatalf("changed %q, err %v, want %q and %q, and %s in\n%s", p.names(e), e.Err, changed, errText, css, e.CSS)
		}
	}
	want("", "Add it with go get", "")
	p.write("app/go.mod", kitApp["go.mod"]+replaceKit)
	want("app/go.mod", "", "--color-kit:#333")
	p.write("kit/css/colors.css", "@theme { --color-kit: #abcdef }\n")
	want("kit/css/colors.css", "", "--color-kit:#abcdef")
	p.write("kit/views/button.templ", `<button class="p-8">`)
	want("kit/views/button.templ", "", ".p-8{")
	p.write("app/go.mod", strings.Replace(kitApp["go.mod"]+replaceKit, "../kit", "../kit2", 1))
	want("app/go.mod", "", "--color-kit:#444")
	p.write("kit/css/colors.css", "")
	quiet(t, events)

	// The go command says it now, and it is asked again only when something changed
	p.write("go.work", "go 1.24\n\nuse (\n\t./app\n\t./kit2\n)\n")
	want("go.work", "", "--color-kit:#444")
	t.Setenv("PATH", "")
	p.write("kit2/css/colors.css", "@theme { --color-kit: #fedcba }\n")
	want("kit2/css/colors.css", "", "--color-kit:#fedcba")
	p.write("app/web/app.css", "@import 'tailwindcss';\n@import 'example.com/kit/css/colors.css';\n.a { color: var(--color-kit) }\n")
	want("app/web/app.css", "executable file not found", "--color-kit:#fedcba")
}

// TestCheckGoFiles: Check knows the classes from the stylesheet of a module.
func TestCheckGoFiles(t *testing.T) {
	offline(t)
	dir := realPath(t.TempDir())
	tree(t, dir, "kit", kit)
	tree(t, dir, "app", kitApp, map[string]string{
		"go.mod":      kitApp["go.mod"] + replaceKit,
		"web/app.css": "@import 'tailwindcss';\n@import 'example.com/kit/css/theme.css';\n",
		"web/a.html":  `<p class="p-1 bg-kit bg-kitt kit">`,
	})
	res, err := Check(Options{Dir: filepath.Join(dir, "app"), Input: filepath.Join(dir, "app", "web", "app.css")}, CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, f := range res.Problems {
		found = append(found, f.Class)
	}
	if got := strings.Join(found, " "); got != "bg-kitt" {
		t.Errorf("it finds %q", got)
	}
}

// TestStdioGoFiles: in a Node build too, when Node doesn't know the name. The build is
// told to watch go.mod.
func TestStdioGoFiles(t *testing.T) {
	offline(t)
	p := newProject(t, nil)
	for name, text := range kitApp {
		p.write("app/"+name, text)
	}
	for name, text := range kit {
		p.write("kit/"+name, text)
	}
	p.write("app/go.mod", kitApp["go.mod"]+replaceKit)
	b := startStdio(t, Options{})
	css, file := kitApp["web/app.css"], p.path("app/web/app.css")
	for name, req := range map[string]stdioRequest{
		"PostCSS": {Tree: treeOf(t, css, file)},
		"Vite":    {CSS: css, Vite: &viteRequest{File: file, Environment: "client"}},
	} {
		req.From, req.Dir = file, p.path("app")
		var asked []string
		got := b.askWith(req, func(q fileQuestion) string {
			asked = append(asked, asJSON(q))
			return ""
		})
		if got.Error != nil {
			t.Errorf("%s: %s", name, asJSON(got.Error))
			continue
		}
		text := asJSON(got)
		for _, want := range []string{".p-1", ".p-2", "kit/css/colors.css", "kit/helpers", "app/go.mod"} {
			if !strings.Contains(filepath.ToSlash(strings.ReplaceAll(text, `\\`, "/")), want) {
				t.Errorf("%s: no %s in\n%s", name, want, text)
			}
		}
		if name == "Vite" && len(asked) == 0 {
			t.Error("Vite wasn't asked")
		}
	}
}
