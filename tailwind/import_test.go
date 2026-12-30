package tailwind

import (
	"cmp"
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
)

// importCase is a project of stylesheets that import each other, and what the pipelines
// of reference/make-import-fixtures.cjs made of it.
type importCase struct {
	Name, Input, Content string
	Files, Links         map[string]string
	Imported, CLI        *importResult
}

type importResult struct {
	CSS, Error string
	Warnings   []string // the command prints none
}

// write puts the files of the case in a new directory.
func (c *importCase) write(t *testing.T) (dir string) {
	t.Helper()
	dir = writeSheets(t, c.Files)
	for link, target := range c.Links {
		path := filepath.Join(dir, link)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.FromSlash(target), path); err != nil {
			t.Skip("no symbolic links here:", err)
		}
	}
	if c.Input == "" {
		c.Input = "in.css"
	}
	return dir
}

// errorRe splits an error, behind the name of the plugin that stopped, into the place and
// the rest.
var errorRe = regexp.MustCompile(`(?s)^(?:[a-z-]+: )?(DIR/[^\n]*?:\d+:\d+: )?(.*)$`)

// check compares what build makes of a case in the directory dir. There is no tailwindcss
// package next to the files here, so @import "tailwindcss/..." must do without.
func (want *importResult) check(t *testing.T, dir string, build func(opts Options) (string, error)) {
	t.Helper()
	// Messages have the directory as DIR and slashes, as in the recording. That was the
	// working directory there, to which a data: URL belongs.
	here := absPath(".") + string(filepath.Separator) + "data:"
	clean := func(s string) string {
		return filepath.ToSlash(strings.NewReplacer(dir, "DIR", here, "DIR/data:").Replace(s))
	}
	warnings := []string{}
	got, err := build(Options{Warn: func(m string) {
		if at, m, ok := strings.Cut(clean(m), ": postcss-import: "); ok {
			warnings = append(warnings, "postcss-import: "+at+": "+m)
		}
	}})
	if want.Error != "" {
		if err == nil {
			t.Fatalf("no error, want %q", want.Error)
		}
		m, w := errorRe.FindStringSubmatch(clean(err.Error())), errorRe.FindStringSubmatch(want.Error)
		// Tailwind knows no place in a selector, and for an @apply in a @layer it has the
		// place of the @tailwind rule.
		isElsewhere := w[1] == "" || m[1] != "" && strings.Contains(w[2], "class does not exist")
		if !strings.HasPrefix(m[2], w[2]) || m[1] != w[1] && !isElsewhere { // there can be a hint behind it
			t.Fatalf("want error %q, got %q", want.Error, m[0])
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if got = strings.ReplaceAll(got, filepath.ToSlash(dir), "DIR"); got != want.CSS {
		t.Errorf("mismatch\n--- want\n%s\n--- got\n%s", want.CSS, got)
	}
	if want.Warnings != nil && !reflect.DeepEqual(warnings, want.Warnings) {
		t.Errorf("want warnings %q, got %q", want.Warnings, warnings)
	}
}

// TestImportFixtures builds the stylesheets in testdata/imports like the Tailwind CLI,
// postcss([tailwindcss]) and postcss([postcss-import, tailwindcss]).
func TestImportFixtures(t *testing.T) {
	var cases []importCase
	var expected map[string]map[string]*importResult
	readJSON(t, "../testdata/imports/cases.json", &cases)
	readJSON(t, "../testdata/imports/expected.json", &expected)
	cfg := fixtureConfig{CorePlugins: map[string]bool{"preflight": false}}.load(t)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			dir := c.write(t)
			for pipeline, set := range map[string]Options{"cli": {}, "postcss": {PostCSS: true}, "inline": {PostCSS: true, InlineImports: true}} {
				t.Run(pipeline, func(t *testing.T) {
					expected[c.Name][pipeline].check(t, dir, func(opts Options) (string, error) {
						opts.From, opts.PostCSS, opts.InlineImports = filepath.Join(dir, c.Input), set.PostCSS, set.InlineImports
						return BuildWith(cfg, c.Files[c.Input], candidatesIn(cfg, c.Content), opts)
					})
				})
			}
		})
	}
}

// TestImportRandom does the same with random projects (reference/fuzz/imports.mjs): with
// the imports alone, and with some of them for the command. IMPORT_CASES is a recording to
// compare with instead.
func TestImportRandom(t *testing.T) {
	file := cmp.Or(os.Getenv("IMPORT_CASES"), "../testdata/random/imports.json.gz")
	var recorded struct{ Projects []importCase }
	readJSON(t, file, &recorded)
	cfg := fixtureConfig{CorePlugins: map[string]bool{"preflight": false}}.load(t)
	for i, c := range recorded.Projects {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			dir := c.write(t)
			from, css := filepath.Join(dir, c.Input), strings.ReplaceAll(c.Files[c.Input], "/ROOT/", filepath.ToSlash(dir)+"/")
			c.Imported.check(t, dir, func(opts Options) (out string, err error) {
				defer catchBuildError(&err)
				root := parseCSSFile(css, from)
				(&Context{opts: opts}).inlineImports(root)
				return Format(root), nil
			})
			if c.CLI != nil {
				c.CLI.check(t, dir, func(opts Options) (string, error) {
					opts.From = from
					return BuildWith(cfg, css, candidatesIn(cfg, c.Content), opts)
				})
			}
		})
	}
}

// writeSheets writes files in a new directory and returns its real path. In the files
// /ROOT/ stands for it.
func writeSheets(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.ReplaceAll(text, "/ROOT/", filepath.ToSlash(dir)+"/")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestImportWarnings: an @import that Tailwind leaves in the output without a
// word is reported, with what to do about it.
func TestImportWarnings(t *testing.T) {
	cfg := fixtureConfig{}.load(t)
	css := "@import \"https://example.com/x.css\";\n@import \"./a.css\";\n@import \"tailwindcss/utilities\" screen;\n@import 'tailwindcss/utilities';\n@media print {\n  @import \"./a.css\";\n  @import \"tailwindcss\";\n}\n"
	dir := writeSheets(t, map[string]string{"in.css": css, "a.css": ".a { color: red }"})
	const lacks = " is not inlined, so the output lacks the styles of that file. "
	inline := "Set InlineImports (go4wind -inline-imports) to include them."
	directives := "Use the `@tailwind` directives to include them."
	top := "Move it to the top level of the file to include them."
	for _, tc := range []struct {
		name string
		opts Options
		want []string
	}{
		{"cli", Options{}, []string{
			"in.css:3:1: `@import \"tailwindcss/utilities\" screen`" + lacks + directives,
			"in.css:6:3: `@import \"./a.css\"`" + lacks + top,
			"in.css:7:3: `@import \"tailwindcss\"`" + lacks + directives}},
		{"postcss", Options{PostCSS: true}, []string{
			"in.css:2:1: `@import \"./a.css\"`" + lacks + inline,
			"in.css:3:1: `@import \"tailwindcss/utilities\" screen`" + lacks + directives,
			"in.css:6:3: `@import \"./a.css\"`" + lacks + inline,
			"in.css:7:3: `@import \"tailwindcss\"`" + lacks + directives}},
		{"inline", Options{PostCSS: true, InlineImports: true}, []string{
			"in.css:6:3: `@import \"./a.css\"`" + lacks + top,
			"in.css:7:3: `@import \"tailwindcss\"`" + lacks + directives}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			tc.opts.From = filepath.Join(dir, "in.css")
			tc.opts.Warn = func(m string) { got = append(got, strings.TrimPrefix(m, dir+string(filepath.Separator))) }
			if _, err := BuildWith(cfg, css, []string{"p-1"}, tc.opts); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("want\n%s\ngot\n%s", strings.Join(tc.want, "\n"), strings.Join(got, "\n"))
			}
		})
	}
}

// TestOpenRules: an @import or @tailwind without its semicolon is reported.
func TestOpenRules(t *testing.T) {
	const missing = ": a semicolon is missing at the end of this `@%s`, so browsers pass over it and over the rule after it."
	cfg := fixtureConfig{}.load(t)
	dir := writeSheets(t, map[string]string{"a.css": ".a { color: red }"})
	for _, tc := range []struct{ css, at, name string }{
		{"@import './a.css' /* @b */ screen;\n@tailwind base;\n@media print {\n  @tailwind utilities\n}\n", "", ""},
		{"@import url('https://example.com/a@b.css');@import 'https://example.com/@a.css';\n@tailwind utilities", "", ""},
		{"@tailwind base\n@tailwind components;\n@tailwind utilities;\n", "1:1", "tailwind"},
		{"@tailwind base;\n@tailwind utilities\n.a { color: red }\n", "2:1", "tailwind"},
		{"@charset 'utf-8';\n@import './a.css'\n@tailwind utilities;\n", "2:1", "import"},
	} {
		var got []string
		file := filepath.Join(dir, "in.css")
		if _, err := BuildWith(cfg, tc.css, []string{"p-1"}, Options{From: file, Warn: func(m string) { got = append(got, m) }}); err != nil {
			t.Fatal(tc.css, err)
		}
		var want []string
		if tc.at != "" {
			want = []string{file + ":" + tc.at + fmt.Sprintf(missing, tc.name)}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", tc.css, got, want)
		}
	}
}

// TestImportReadFile: ReadFile is asked for every place an @import could mean,
// in order, and its content is what gets built.
func TestImportReadFile(t *testing.T) {
	cfg := fixtureConfig{}.load(t)
	dir := writeSheets(t, nil) // the files below are only in ReadFile
	files := map[string]string{
		"src/a.css":                     "@import \"kit\";\n.a { color: red }\n",
		"node_modules/kit/package.json": `{"style": "dist/kit"}`,
		"node_modules/kit/dist/kit.css": ".kit { color: red }\n",
	}
	var asked []string
	opts := Options{From: filepath.Join(dir, "src", "in.css"), ReadFile: func(path string) ([]byte, error) {
		if !filepath.IsAbs(path) {
			t.Errorf("%s is not absolute", path)
		}
		name, err := filepath.Rel(dir, path)
		if err != nil || strings.HasPrefix(name, "..") {
			return nil, fs.ErrNotExist
		}
		name = filepath.ToSlash(name)
		asked = append(asked, name)
		if text, ok := files[name]; ok {
			return []byte(text), nil
		}
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}}
	got, err := BuildWith(cfg, "@import \"./a\";\n@tailwind utilities;\n", nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	if want := ".kit {\n  color: red\n}\n\n.a {\n  color: red\n}\n"; got != want {
		t.Errorf("want %q, got %q", want, got)
	}
	folder := func(dir string) []string {
		return []string{dir, dir + ".css", dir + "/package.json", dir + "/index", dir + "/index.css"}
	}
	want := []string{"src/a", "src/a.css"}
	for _, dir := range []string{"src/kit", "src/web_modules/kit", "src/node_modules/kit", "web_modules/kit"} {
		want = append(want, folder(dir)...)
	}
	want = append(want, "node_modules/kit", "node_modules/kit.css", "node_modules/kit/package.json", "node_modules/kit/dist/kit", "node_modules/kit/dist/kit.css")
	if !reflect.DeepEqual(asked, want) {
		t.Errorf("want\n%s\nasked\n%s", strings.Join(want, "\n"), strings.Join(asked, "\n"))
	}

	broken := errors.New("disk on fire")
	opts.ReadFile = func(string) ([]byte, error) { return nil, broken }
	if _, err := BuildWith(cfg, "@import \"./a\";\n", nil, opts); err == nil || !strings.Contains(err.Error(), broken.Error()) {
		t.Errorf("want error %q, got %v", broken, err)
	}
}

// TestImportFolder: a folder with the name of the import is not read as a file.
func TestImportFolder(t *testing.T) {
	cfg := fixtureConfig{}.load(t)
	dir := writeSheets(t, map[string]string{"theme/x.txt": "", "theme.css": ".theme { color: red }\n"})
	got, err := BuildWith(cfg, "@import \"./theme\";\n", nil, Options{From: filepath.Join(dir, "in.css")})
	if want := ".theme {\n  color: red\n}\n"; err != nil || got != want {
		t.Errorf("want %q, got %q, %v", want, got, err)
	}
}

// TestImportRound: two folders whose package.json name each other have no stylesheet, and
// looking for it ends.
func TestImportRound(t *testing.T) {
	cfg := fixtureConfig{}.load(t)
	for _, field := range []string{"style", "main"} {
		dir := writeSheets(t, map[string]string{
			"a/package.json": `{"` + field + `": "../b.css"}`, "b.css/package.json": `{"` + field + `": "../c.css"}`, "c.css/package.json": `{"` + field + `": "../b.css"}`,
		})
		_, err := BuildWith(cfg, "@import \"./a\";\n", nil, Options{From: filepath.Join(dir, "in.css")})
		if err == nil || !strings.Contains(err.Error(), "Failed to find './a'") {
			t.Errorf("%s: %v", field, err)
		}
	}
}

// TestImportDevice: a device is not a file, as for postcss-import. /dev/zero has no
// end.
func TestImportDevice(t *testing.T) {
	const zero = "/dev/zero"
	if _, err := os.Stat(zero); err != nil {
		t.Skip("no devices here:", err)
	}
	cfg := fixtureConfig{}.load(t)
	dir := writeSheets(t, nil)
	if err := os.Symlink(zero, filepath.Join(dir, "zero.css")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{zero, "./zero.css", "./zero"} {
		_, err := BuildWith(cfg, "@import \""+name+"\";\n", nil, Options{From: filepath.Join(dir, "in.css")})
		if want := filepath.Join(dir, "in.css") + ":1:1: Failed to find '" + name + "'"; err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("got %v, want %s", err, want)
		}
	}
}

// TestImportAbsolute: an @import can give the whole path of a file. postcss-import
// looks for it in the folder of the sheet first.
func TestImportAbsolute(t *testing.T) {
	cfg := fixtureConfig{}.load(t)
	dir := writeSheets(t, map[string]string{"a.css": ".a { color: red }\n"})
	got, err := BuildWith(cfg, "@import \""+filepath.ToSlash(dir)+"/a.css\";\n", nil, Options{From: filepath.Join(dir, "in.css")})
	if want := ".a {\n  color: red\n}\n"; err != nil || got != want {
		t.Errorf("want %q, got %q, %v", want, got, err)
	}
}

// TestImportDataURLTwice: postcss-import crashes on this one.
func TestImportDataURLTwice(t *testing.T) {
	const imp = "@import url(data:text/css;base64,LmEge30=);\n" // .a {}
	got, err := Build(fixtureConfig{}.load(t), imp+imp, nil)
	if want := ".a {\n}\n"; err != nil || got != want {
		t.Errorf("want %q, got %q, %v", want, got, err)
	}
}

// TestImportCircularMedia: postcss-import never ends on a circle whose media
// queries or layers grow each time around. Here it is an error.
func TestImportCircularMedia(t *testing.T) {
	cfg := fixtureConfig{}.load(t)
	for name, files := range map[string]map[string]string{
		"layer": {"a.css": "@import \"./b.css\" layer(x);\n.a { color: red }", "b.css": "@import \"./a.css\";\n.b { color: red }"},
		"media": {"a.css": "@import \"./a.css\" (min-width: 1px);\n@import \"./a.css\" (min-width: 2px);\n.a { color: red }"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := writeSheets(t, files)
			_, err := BuildWith(cfg, "@import \"./a.css\";\n", nil, Options{From: filepath.Join(dir, "in.css")})
			if err == nil || !strings.HasPrefix(err.Error(), dir) || !strings.Contains(err.Error(), ".css:1:1: Circular `@import` of "+dir) {
				t.Errorf("got %v", err)
			}
		})
	}
}
