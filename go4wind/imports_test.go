package go4wind

import (
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// parsedImports is what go/parser finds.
func parsedImports(file string) []string {
	f, _ := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
	if f == nil {
		return nil
	}
	var out []string
	for _, s := range f.Imports {
		if path, err := strconv.Unquote(s.Path.Value); err == nil && !notImported(path) {
			out = append(out, path)
		}
	}
	return out
}

// TestImports: the imports are those that go/parser finds, also in a file that
// ends anywhere, and wherever the first part that is read ends.
func TestImports(t *testing.T) {
	const text = "\ufeff// Copyright\n\n//go:build linux\n\n/* a **/ package /* b */ x; import \"a\" ;import b \"b/c\"\nimport . `c`\n\n" +
		"import (\n\t_ \"d\" // \"e\"\n\t\"\\x66\"; ü1 \"g\"\r\n\n\t/* \"h\"\n */ \"i\"\n)\nimport ()\nimport \"C\"\nimport \"{{.Module}}/k\"\n\ntempl T() {\n\timport \"j\"\n}\n"
	file := filepath.Join(t.TempDir(), "x.templ")
	check := func(text string) []string {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		got, want := importsOf(file), parsedImports(file)
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", strings.TrimLeft(text, "/ "), got, want)
		}
		return got
	}
	if got := strings.Join(check(text), " "); got != "a b/c c d f g i" {
		t.Errorf("got %s", got)
	}
	for i := range text {
		check(text[:i])
		check("//" + strings.Repeat(" ", 16<<10-2-i) + text[len("\ufeff"):])
	}
	for _, text := range []string{"import \"a\"\n", "package x\nimport a b \"c\"\nimport \"d\"\n", "{% package x %}\n{% import \"a\" %}\n"} {
		check(text)
	}
}

// TestGoSource: in all of Go's own source, the imports are those that go/parser
// finds, and the files for this computer those that go/build takes.
func TestGoSource(t *testing.T) {
	t.Parallel()
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Skip(err)
	}
	system := build.Default
	system.CgoEnabled = true
	files := 0
	err = filepath.WalkDir(filepath.Join(strings.TrimSpace(string(out)), "src"), func(file string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || filepath.Ext(file) != ".go" {
			return err
		}
		files++
		h := readHead(file)
		if want := parsedImports(file); !slices.Equal(h.imports, want) {
			t.Errorf("%s: imports %q, want %q", file, h.imports, want)
		}
		if !isSource(e.Name()) || strings.Contains(strings.Join(h.constraints, ""), "goexperiment") {
			return nil
		}
		if want, err := system.MatchFile(filepath.Dir(file), e.Name()); err == nil && isBuilt(e.Name(), h.constraints) != want {
			t.Errorf("%s: is for this computer: %v", file, want)
		}
		return nil
	})
	if err != nil || files < 1000 {
		t.Skipf("%d files, %v", files, err)
	}
}
