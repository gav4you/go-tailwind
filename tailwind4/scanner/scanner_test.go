package scanner_test

import (
	"cmp"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// TestTexts, TestTrees and TestPatterns compare this package with the scanner of
// npm @tailwindcss/oxide. What that finds is recorded in testdata/tailwind4 by
// reference/tailwind4/make-scanner-fixtures.mjs, so the tests need no Node.

// readRecorded reads a recording, or the file that an environment variable
// names.
func readRecorded(t testing.TB, name, variable string, data any) {
	t.Helper()
	path := os.Getenv(variable)
	if path == "" {
		path = "../../testdata/tailwind4/" + name + ".json.gz"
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

type recordedTexts struct {
	Version   string
	Languages []string
	Strings   []struct {
		Text  string
		Names [][]string // for each of the languages
	}
	Texts []struct {
		Extension, Text string
		Names           []string
	}
}

// TestTexts looks for names in the strings of Tailwind's own tests, read as
// each language, and in examples and random texts.
func TestTexts(t *testing.T) {
	var data recordedTexts
	readRecorded(t, "texts", "TAILWIND4_TEXTS", &data)
	if data.Version != tailwind4.Version {
		t.Fatalf("the recording is of Tailwind %s", data.Version)
	}
	check := func(text, extension string, want []string) {
		if got := scanner.Extract([]byte(text), extension); !slices.Equal(got, want) {
			t.Errorf("%s: %q\n%s", extension, text, difference(got, want))
		}
	}
	for _, s := range data.Strings {
		for i, language := range data.Languages {
			check(s.Text, language, s.Names[i])
		}
	}
	for _, r := range data.Texts {
		check(r.Text, r.Extension, r.Names)
	}
}

// difference tells what only one of two sorted lists has.
func difference(got, want []string) string {
	without := func(list, other []string) []string {
		return slices.DeleteFunc(slices.Clone(list), func(s string) bool { return slices.Contains(other, s) })
	}
	return "too many: " + strings.Join(without(got, want), " ") + "\nmissing:  " + strings.Join(without(want, got), " ")
}

// A tree is a folder with files, and sources that name some of them. In the
// texts `/ROOT/` stands for the folder.
type tree struct {
	Files   map[string]string // by path
	Folders []string
	Links   map[string]string
	Current string
	Sources []tailwind4.Source
	Found   struct {
		Files, Names []string
		Globs        [][2]string // folder and pattern
	}
}

type recordedTrees struct {
	Version         string
	Upstream, Trees []tree
}

// TestTrees looks for the files that sources name, in the folders of Tailwind's
// own tests, in examples and in random ones.
func TestTrees(t *testing.T) {
	var data recordedTrees
	readRecorded(t, "trees", "TAILWIND4_TREES", &data)
	if data.Version != tailwind4.Version {
		t.Fatalf("the recording is of Tailwind %s", data.Version)
	}
	trees := data.Upstream
	if runtime.GOOS == "linux" || os.Getenv("TAILWIND4_TREES") != "" { // elsewhere some names are not possible, or the same as others
		trees = append(trees, data.Trees...)
	}
	all, err := filepath.EvalSymlinks(t.TempDir()) // as when it was recorded
	must(t, err)
	t.Chdir(all)
	for i, tr := range trees {
		tr.check(t, filepath.Join(all, "tree"), i)
	}
}

func (tr *tree) check(t *testing.T, folder string, i int) {
	defer os.RemoveAll(folder)

	// The tree is a few folders deep, for sources that start with `../`
	root := filepath.Join(folder, "a", "b", "c", "d", "e")
	real := func(text string) string { return strings.ReplaceAll(text, "/ROOT/", filepath.ToSlash(root)+"/") }
	for _, name := range append(tr.Folders, ".") {
		must(t, os.MkdirAll(filepath.Join(root, name), 0o755))
	}
	for name, content := range tr.Files {
		write(t, root, name, real(content))
	}
	for name, target := range tr.Links {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755))
		must(t, os.Symlink(real(target), filepath.Join(root, name)))
	}

	var sources []tailwind4.Source
	for _, s := range tr.Sources {
		sources = append(sources, tailwind4.Source{Base: filepath.Join(root, s.Base), Pattern: real(s.Pattern), Negated: s.Negated})
	}
	must(t, os.Chdir(filepath.Join(root, tr.Current)))
	s, err := scanner.New(sources)
	must(t, err)
	names := s.Scan()

	// A file can be found by its own path and through a link
	var files []string
	for _, file := range s.Files() {
		file, err := filepath.EvalSymlinks(file)
		must(t, err)
		file, err = filepath.Rel(root, file)
		must(t, err)
		files = append(files, filepath.ToSlash(file))
	}
	must(t, os.Chdir(filepath.Dir(folder)))
	slices.Sort(files)
	files = slices.Compact(files)
	slices.Sort(tr.Found.Files)
	if !slices.Equal(files, tr.Found.Files) || !slices.Equal(names, tr.Found.Names) {
		t.Errorf("%d: %+v\nfiles %s\nnames %s", i, tr, difference(files, tr.Found.Files), difference(names, tr.Found.Names))
	}

	must(t, os.Chdir(filepath.Join(root, tr.Current)))
	found, err := scanner.Find(sources, os.ReadFile)
	must(t, err)
	must(t, os.Chdir(filepath.Dir(folder)))
	extensions := regexp.MustCompile(`\*\.\{[^}]*\}`)
	patterns := func(folder, pattern string) (list []string) {
		if len(tr.Links) == 0 {
			return []string{folder + " " + pattern}
		}
		// The recording has no extensions then. Each pattern of the folder counts by itself
		pattern = extensions.ReplaceAllString(pattern, "*")
		for _, one := range strings.Split(strings.Trim(pattern, "{}"), ",") {
			list = append(list, folder+" "+one)
		}
		return list
	}
	var globs, want []string
	for _, g := range tr.Found.Globs {
		want = append(want, patterns(cmp.Or(g[0], "."), g[1])...)
	}
	for _, g := range found.Globs() {
		in, err := filepath.Rel(root, g.Folder)
		must(t, err)
		globs = append(globs, patterns(filepath.ToSlash(in), g.Pattern)...)
	}
	if len(tr.Links) > 0 {
		// npm's scanner leaves out the folders that come after some links
		globs = slices.DeleteFunc(globs, func(g string) bool { return !slices.Contains(want, g) })
	}
	slices.Sort(globs)
	slices.Sort(want)
	if !slices.Equal(globs, want) {
		t.Errorf("%d: %+v\nglobs %s", i, tr, difference(globs, want))
	}
}

// TestBackslashInIgnore: in a .gitignore file a backslash makes the next character mean
// itself. But on Windows it ends the name of a folder when it is next to a `**`.
func TestBackslashInIgnore(t *testing.T) {
	folder := t.TempDir()
	for _, file := range []string{"a/x/b.html", "c/x/b.html", "d/x/b.html"} {
		write(t, folder, file, "")
	}
	write(t, folder, ".gitignore", "a/**\\b.html\nc\\\\**\nd/**/b.html\n")
	files, err := scanner.Files([]tailwind4.Source{{Base: folder, Pattern: "**/*"}})
	must(t, err)
	want := 2
	if runtime.GOOS == "windows" {
		want = 0
	}
	if len(files) != want {
		t.Errorf("found %q", files)
	}
}

// TestPatterns looks for the files in one folder that patterns name, and those
// that ignore files leave. There are some examples, and the rest is random.
func TestPatterns(t *testing.T) {
	var data struct {
		Version string
		Files   []string
		Cases   []struct {
			Sources []tailwind4.Source
			Ignore  string
			Found   []int // of the files
			Error   bool
		}
	}
	readRecorded(t, "patterns", "TAILWIND4_PATTERNS", &data)
	if data.Version != tailwind4.Version {
		t.Fatalf("the recording is of Tailwind %s", data.Version)
	}
	folder, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	folder = filepath.Join(folder, "a", "b", "c", "d", "e", "f") // for patterns with `..`
	for _, file := range data.Files {
		write(t, folder, file, "")
	}
	cases := data.Cases
	recordedElsewhere := runtime.GOOS == "windows" && os.Getenv("TAILWIND4_PATTERNS") == ""
	if recordedElsewhere { // it takes much longer to open files on Windows
		cases = cases[:min(len(cases), 1000)]
	}
	for i, c := range cases {
		escaped := strings.Contains(c.Ignore, `**\`) || strings.Contains(c.Ignore, `\**`)
		for i := range c.Sources {
			c.Sources[i].Base = folder
			escaped = escaped || strings.Contains(c.Sources[i].Pattern, `\`)
		}
		if escaped && recordedElsewhere {
			continue // it separates folders on Windows
		}
		write(t, folder, ".gitignore", c.Ignore)
		files, err := scanner.Files(c.Sources)
		if err != nil || c.Error {
			if err == nil || !c.Error {
				t.Errorf("%d: %+v\nerror: %v, want one: %t", i, c, err, c.Error)
			}
			continue
		}
		var got, want []string
		for _, file := range files {
			file, err := filepath.Rel(folder, file)
			must(t, err)
			got = append(got, filepath.ToSlash(file))
		}
		for _, file := range c.Found {
			want = append(want, data.Files[file])
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%d: %+v\n%s", i, c, difference(got, want))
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
	file := filepath.Join(folder, name)
	must(t, os.MkdirAll(filepath.Dir(file), 0o755))
	must(t, os.WriteFile(file, []byte(content), 0o644))
}

// BenchmarkScan looks for the class names in this repository.
func BenchmarkScan(b *testing.B) {
	for b.Loop() {
		s, err := scanner.New([]tailwind4.Source{{Base: "../..", Pattern: "**/*"}})
		must(b, err)
		s.Scan()
	}
}

// FuzzExtract looks for a text that makes the scanner crash or never end.
func FuzzExtract(f *testing.F) {
	var data recordedTexts
	readRecorded(f, "texts", "TAILWIND4_TEXTS", &data)
	for _, r := range data.Texts[:1000] {
		f.Add([]byte(r.Text), r.Extension)
	}
	f.Fuzz(func(t *testing.T, text []byte, extension string) {
		for _, name := range scanner.Extract(text, extension) {
			if name == "" || !utf8.ValidString(name) || strings.ContainsAny(name, "\n ") {
				t.Errorf("%q is not a name", name)
			}
		}
	})
}

// FuzzPattern does the same for the pattern of a source.
func FuzzPattern(f *testing.F) {
	var data recordedTrees
	readRecorded(f, "trees", "TAILWIND4_TREES", &data)
	for _, tr := range data.Trees[:200] {
		for _, s := range tr.Sources {
			f.Add(s.Pattern, s.Negated)
		}
	}
	folder := filepath.Join(f.TempDir(), "a", "b", "c", "d", "e", "f") // for a pattern such as `{.,a}./**`
	for _, name := range []string{"a.html", "b.html", "ab/a.js", "ab/b/a.html", "{a/b.html", "[a]/b.html", "é/a.html"} {
		write(f, folder, name, "a")
	}
	f.Fuzz(func(t *testing.T, pattern string, negated bool) {
		if strings.Contains(pattern, "..") || strings.Count(pattern, "{") > 4 {
			t.Skip("it can stand for very many patterns, or for the whole computer")
		}
		s, err := scanner.New([]tailwind4.Source{{Base: folder, Pattern: "**/*"}, {Base: folder, Pattern: "./" + pattern, Negated: negated}})
		if err == nil {
			s.Scan()
		}
	})
}
