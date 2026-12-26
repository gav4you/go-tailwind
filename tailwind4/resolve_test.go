package tailwind4

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A project is a folder with stylesheets and packages, and `@import` rules in
// some of them. In the texts `/ROOT/` stands for the folder.
type project struct {
	Files   map[string]string // by path
	Links   map[string]string
	Plugins bool // it has `@plugin` rules instead
	Imports []struct {
		ID, From string
		Path     *string
		Error    string
	}
}

// TestFindFiles looks for the stylesheets and plugins that stylesheets name, in
// random projects. What the npm package finds is recorded by
// reference/tailwind4/imports.mjs.
func TestFindFiles(t *testing.T) {
	path := os.Getenv("TAILWIND4_IMPORTS")
	if path == "" {
		if runtime.GOOS != "linux" {
			t.Skip("some names are not possible, or the same as others")
		}
		path = "../testdata/tailwind4/imports.json.gz"
	}
	var data struct{ Projects []project }
	readRecorded(t, path, &data)
	all, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	for i, p := range data.Projects {
		p.check(t, filepath.Join(all, "project"), i)
	}
}

func (p *project) check(t *testing.T, folder string, i int) {
	defer os.RemoveAll(folder)
	root := filepath.Join(folder, "a", "b", "c", "d", "e") // for ids that start with `../`
	real := func(text string) string { return strings.ReplaceAll(text, "/ROOT/", filepath.ToSlash(root)+"/") }
	for name, content := range p.Files {
		write(t, root, name, real(content))
	}
	for name, target := range p.Links {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755))
		must(t, os.Symlink(real(target), filepath.Join(root, name)))
	}
	find, rule := LoadFile, "@import"
	if p.Plugins {
		find, rule = findPlugin, "@plugin"
	}
	for _, r := range p.Imports {
		sheet, err := find(real(r.ID), filepath.Join(root, r.From))
		got, want := "", r.Error
		switch {
		case err != nil:
			got = strings.ReplaceAll(filepath.ToSlash(err.Error()), filepath.ToSlash(root), "/ROOT")
		default:
			got = "read " + sheet.Content + " from " + strings.TrimPrefix(sheet.Path, root) + " in " + strings.TrimPrefix(sheet.Base, root)
		}
		if r.Path != nil {
			file := filepath.Join(root, strings.ReplaceAll(*r.Path, "\x00#", "#")) // it does not get rid of its escapes
			content, err := os.ReadFile(file)
			if !p.Plugins { // npm looked for the plugin, but did not read it
				must(t, err)
			}
			want = "read " + string(content) + " from " + strings.TrimPrefix(file, root) + " in " + strings.TrimPrefix(filepath.Dir(file), root)
		}
		switch {
		case got == want:
		case strings.HasPrefix(want, "ENOENT: ") && (errors.Is(err, fs.ErrNotExist) || err == nil && !exists(sheet.Path)):
		// The npm package cannot read files with a `#` in their path
		case strings.HasPrefix(want, "The argument 'path' must be a string, Uint8Array, or URL without null bytes") && (err == nil || errors.Is(err, fs.ErrNotExist)):
		// It has more to say about some mistakes
		case err != nil && strings.HasPrefix(want, got+". In that "):
		// It gives up where the main stylesheets of folders lead in a circle
		case strings.HasPrefix(want, "Recursion in resolving"):
		default:
			t.Errorf("%d: %s %q in %q\ngot:  %s\nwant: %s", i, rule, r.ID, r.From, got, want)
		}
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// findPlugin is LoadFile for a plugin. The file may be missing when there is a `?`
// in the name.
func findPlugin(id, base string) (Stylesheet, error) {
	path, err := FindModule(id, base)
	if err != nil {
		return Stylesheet{}, err
	}
	content, _ := os.ReadFile(path)
	return Stylesheet{Content: string(content), Base: filepath.Dir(path), Path: path}, nil
}

// TestLoadFileFolders is about where it looks for packages, what it says about a
// broken one, and names with a `#`. The recorded projects do not have this.
func TestLoadFileFolders(t *testing.T) {
	folder, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	write(t, folder, "web/app.css", "app")
	write(t, folder, "web/node_modules/a.css", "a")
	write(t, folder, "web/node_modules/a#b.css", "a#b")
	write(t, folder, "web/package.json", `{ "imports": { "#e?f": "a#b.css" } }`)
	write(t, folder, "x/a.css", "wrong a")
	write(t, folder, "x/b/index.css", "b")
	write(t, folder, "y/b/index.css", "wrong b")
	write(t, folder, "y/c.css", "c")
	write(t, folder, "z/d.css", "d")
	write(t, folder, "y/broken/package.json", "{")
	t.Chdir(folder)
	t.Setenv("NODE_PATH", strings.Join([]string{"", filepath.Join(folder, "x"), filepath.Join(folder, "y"), "z"}, string(filepath.ListSeparator)))

	for id, want := range map[string]string{
		"./app.css": "app",
		"a":         "a",
		"a#b":       "a#b",
		"#e?f":      "a#b",
		"b":         "b",
		"c":         "c",
		"d":         "Can't resolve 'd' in '" + filepath.Join(folder, "web") + "'",
		"broken":    filepath.Join(folder, "y", "broken", "package.json") + ": unexpected end of JSON input",
	} {
		sheet, err := LoadFile(id, "web")
		got := sheet.Content
		if err != nil {
			got = err.Error()
		}
		if got != want {
			t.Errorf("%s: %s, want %s", id, got, want)
		}
	}
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t testing.TB, folder, name, content string) {
	t.Helper()
	path := filepath.Join(folder, name)
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(content), 0o644))
}
