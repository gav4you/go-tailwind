package tailwind

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/around"
)

type sheet = around.Sheet[*Node]

// parsed is what a plugin for PostCSS gets of a file.
func parsed(css, file string) sheet {
	root := parseCSSFile(css, file)
	return toSheet(root)
}

// TestAround runs Tailwind between other plugins.
func TestAround(t *testing.T) {
	plain, err := ResolveConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	var read []string
	opts := Options{From: "/in.css", Autoprefixer: true, ReadFile: func(path string) ([]byte, error) {
		read = append(read, path)
		return nil, fs.ErrNotExist
	}}
	opts.Around = &around.Plugins[*Node]{All: func(css, from string, uses func(string), tailwind func(sheet) (sheet, error)) (sheet, error) {
		uses("/other.css")
		if from != "/in.css" {
			t.Errorf("from %q", from)
		}
		s, err := tailwind(parsed(strings.ReplaceAll(css, "$one", "flex"), from))
		if err != nil {
			return s, err
		}
		s.Root.WalkRules(func(n *Node) {
			n.Append(NewDecl("user-select", "none"))
		})
		return s, nil
	}}
	build := func(css string) (string, error) { return BuildWith(plain, css, []string{"p-4"}, opts) }

	got, err := build(".a { @apply $one }\n@tailwind utilities;")
	if want := ".a {\n  display: flex;\n  -webkit-user-select: none;\n     -moz-user-select: none;\n          user-select: none\n}\n\n.p-4 {\n  padding: 1rem;\n  -webkit-user-select: none;\n     -moz-user-select: none;\n          user-select: none\n}"; err != nil || strings.TrimSpace(got) != want {
		t.Errorf("%v\n%s\nwant\n%s", err, got, want)
	}
	if !slices.Contains(read, "/other.css") {
		t.Errorf("read %q", read)
	}

	// A mistake keeps its place, also of a file that a plugin has imported
	var where *BuildError
	if _, err := build(".a {\n  @apply nothing }"); !errors.As(err, &where) || !strings.HasPrefix(err.Error(), "/in.css:2:3: ") {
		t.Errorf("a mistake in the stylesheet: %v", err)
	}
	imports := ""
	opts.Warn = func(message string) { imports += message }
	if _, err := build("@import './b.css';"); err != nil || !strings.Contains(imports, "Put postcss-import before tailwindcss in the PostCSS config to include them.") {
		t.Errorf("an import that nobody inlined: %v, %q", err, imports)
	}
	opts.Around.All = func(string, string, func(string), func(sheet) (sheet, error)) (sheet, error) {
		return sheet{}, errors.New("it is broken")
	}
	if _, err := build(""); err == nil || err.Error() != "it is broken" {
		t.Errorf("a plugin that fails: %v", err)
	}
}

// TestAroundAfter runs plugins of the project in place of autoprefixer and cssnano.
func TestAroundAfter(t *testing.T) {
	plain, err := ResolveConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	opts := Options{From: t.TempDir(), Autoprefixer: true, Minify: true, Around: &around.Plugins[*Node]{
		After: func(s sheet, from string, _ func(string)) (sheet, error) {
			calls++
			if from != "" {
				t.Errorf("from %q, and there is no file", from)
			}
			return sheet{Root: s.Root}, nil // a plugin can lose where the nodes come from
		},
		Prefixes: true, Minifies: true,
	}}
	got, err := BuildWith(plain, "@tailwind utilities;", []string{"select-none"}, opts)
	if err != nil || calls != 1 || strings.Contains(got, "-webkit-") || !strings.Contains(got, "user-select: none") {
		t.Errorf("%v, %d calls\n%s", err, calls, got)
	}
	opts.Around.Prefixes, opts.Around.Minifies = false, false
	if got, err = BuildWith(plain, "@tailwind utilities;", []string{"select-none"}, opts); err != nil || got != ".select-none{-webkit-user-select:none;-moz-user-select:none;user-select:none}" {
		t.Errorf("%v\n%s", err, got)
	}
}
