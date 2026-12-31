package tailwind

import (
	"cmp"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type globTree struct {
	Name  string
	Files []string
	Links map[string]string // link -> target
	Cases []struct {
		Dir     string
		Content []string
		Files   []string
	}
}

// make writes the tree to a temporary folder and returns its real path.
func (g *globTree) make(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	at := func(name string) string {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, f := range g.Files {
		if err := os.WriteFile(at(f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for l, to := range g.Links {
		link := at(l)
		if target := filepath.Join(filepath.Dir(link), filepath.FromSlash(to)); runtime.GOOS == "windows" {
			// npm and pnpm link folders with junctions there
			if fi, err := os.Stat(target); err == nil && fi.IsDir() {
				if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
					t.Fatalf("mklink: %v\n%s", err, out)
				}
				continue
			}
		}
		if err := os.Symlink(filepath.FromSlash(to), link); err != nil {
			if runtime.GOOS == "windows" {
				t.Skip("links to files need a privilege on Windows:", err)
			}
			t.Fatal(err)
		}
	}
	return root
}

// TestGlobFiles checks GlobFiles against the files Tailwind 3 itself
// finds: reference/make-glob-fixtures.cjs made the same folders and recorded
// them.
func TestGlobFiles(t *testing.T) {
	var trees []globTree
	readJSON(t, "../testdata/glob.json", &trees)
	for _, tree := range trees {
		t.Run(tree.Name, tree.check)
	}
}

// TestGlobFilesRandom does the same with random folders and globs
// (reference/fuzz/globs.mjs). GLOB_CASES names a recording of others.
func TestGlobFilesRandom(t *testing.T) {
	var recorded struct {
		Version string
		Trees   []globTree
	}
	readJSON(t, cmp.Or(os.Getenv("GLOB_CASES"), "../testdata/random/globs.json.gz"), &recorded)
	if recorded.Version != Version || len(recorded.Trees) == 0 {
		t.Fatalf("%d folders of Tailwind %s", len(recorded.Trees), recorded.Version)
	}
	for i, tree := range recorded.Trees {
		t.Run(strconv.Itoa(i), tree.check)
	}
}

// otherOnWindows are patterns with which Tailwind finds other files there than on the
// system with the recordings, see splitQuestionMark and prunes.
var otherOnWindows = regexp.MustCompile(`\?|^![^*{]*[()\[\]][^*{/]*$`)

func (g *globTree) check(t *testing.T) {
	t.Parallel()
	root := g.make(t)
	for _, c := range g.Cases {
		if runtime.GOOS == "windows" && os.Getenv("GLOB_CASES") == "" && slices.ContainsFunc(c.Content, otherOnWindows.MatchString) {
			continue
		}
		content := slices.Clone(c.Content)
		for i := range content {
			content[i] = strings.Replace(content[i], "/ROOT/", filepath.ToSlash(root)+"/", 1)
		}
		files, err := GlobFiles(filepath.Join(root, c.Dir), content)
		if err != nil {
			t.Errorf("%s %q: %v", c.Dir, c.Content, err)
			continue
		}
		if !slices.IsSorted(files) {
			t.Errorf("%s %q: not sorted: %q", c.Dir, c.Content, files)
		}
		got := []string{}
		for _, f := range files {
			got = append(got, strings.TrimPrefix(realPath(f), realPath(root)+"/"))
		}
		slices.Sort(got)
		if want := slices.Sorted(slices.Values(c.Files)); !slices.Equal(got, want) {
			t.Errorf("%s %q:\n got %q\nwant %q", c.Dir, c.Content, got, want)
		}
	}
}

// TestGlobFilesOnce: a file is listed once, also if one pattern leads to it through a link, one
// doesn't, and a third leaves out what is behind the link. Links to the folders that they are
// in would give it a million paths.
func TestGlobFilesOnce(t *testing.T) {
	tree := globTree{Files: []string{"src/a.tsx"}, Links: map[string]string{"link": "src", "src/self": "../src", "src/up": ".."}}
	root := filepath.ToSlash(tree.make(t))
	for _, c := range []struct {
		content []string
		want    string
	}{
		{[]string{"./link/**/*.tsx", "./src/**/*.tsx"}, "/src/a.tsx"},
		{[]string{"./link/**/*.tsx", "./src/**/*.tsx", "!./*nk/**"}, "/src/a.tsx"},
		{[]string{"./**/*.tsx"}, "/link/a.tsx"},
	} {
		if got, err := GlobFiles(root, c.content); err != nil || !slices.Equal(got, []string{root + c.want}) {
			t.Errorf("%q: got %q, %v, want %s", c.content, got, err, c.want)
		}
	}
}

func TestSplitQuestionMark(t *testing.T) {
	for _, c := range []struct {
		pattern, base string
		rest          []string
	}{
		{"/src/C?rd.tsx", "/src", []string{"C?rd.tsx"}},
		{"/C?rd.tsx", "/", []string{"C?rd.tsx"}},
		{"/src/C?rd/x.tsx", "/src/C?rd/x.tsx", nil}, // no such folder
		{"/src/C?rd/*.tsx", "/src/C?rd", []string{"*.tsx"}},
		{"/src/Card/*.t?x", "/src/Card", []string{"*.t?x"}},
		{"!/src/(app)/C?rd/(ui)/x.tsx", "/src/(app)", []string{"C?rd", `\(ui\)`, "x.tsx"}},
		{"!/src/C?rd/*.tsx", "/src", []string{"C?rd", "*.tsx"}},
	} {
		p, negated := strings.CutPrefix(c.pattern, "!")
		base, rest := splitGlob(p)
		base, rest = splitQuestionMark(filepath.FromSlash(base), rest, negated)
		if base = filepath.ToSlash(base); base != c.base || !slices.Equal(rest, c.rest) {
			t.Errorf("%s: %q %q, want %q %q", c.pattern, base, rest, c.base, c.rest)
		}
	}
}

// TestGlobInfo: a file has the path it was found under, and the size and time
// of the real file.
func TestGlobInfo(t *testing.T) {
	tree := globTree{
		Files: []string{"ui/Button.tsx", "web/App.tsx"},
		Links: map[string]string{"web/ui": "../ui", "web/Copy.tsx": "../ui/Button.tsx"},
	}
	root := tree.make(t)
	when := time.Date(2020, 1, 2, 3, 4, 6, 0, time.UTC)
	button := filepath.Join(root, "ui", "Button.tsx")
	if err := os.WriteFile(button, []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(button, when, when); err != nil {
		t.Fatal(err)
	}
	files, err := GlobInfo(filepath.Join(root, "web"), []string{"./ui/*.tsx", "./*.tsx"})
	if err != nil || len(files) != 2 {
		t.Fatalf("got %v, %v", files, err)
	}
	f := files[1]
	if base := filepath.ToSlash(root) + "/web/"; files[0].Path != base+"App.tsx" || f.Path != base+"Copy.tsx" && f.Path != base+"ui/Button.tsx" {
		t.Errorf("paths %q and %q", files[0].Path, f.Path)
	}
	if f.Size != 5 || !f.ModTime.Equal(when) {
		t.Errorf("size %d, time %v; want 5, %v", f.Size, f.ModTime, when)
	}
}

// TestFoldersToSkip: this module in a vendor folder and what the go command keeps
// can be in the folder of a project, and are found only by a glob that starts in
// there.
func TestFoldersToSkip(t *testing.T) {
	const own = "vendor/github.com/gav4you/go4wind/"
	tree := globTree{Files: []string{
		"page.go", "vendor/example.com/ui/button.go", own + "go4wind/own1.go", "app/" + own + "own2.go",
		"go/pkg/mod/example.com/ui@v1.0.0/card.go", "go-build/00/compiled.go",
	}}
	root := tree.make(t)
	t.Setenv("GOMODCACHE", filepath.Join(root, "go", "pkg", "mod"))
	t.Setenv("GOCACHE", filepath.Join(root, "go-build"))
	for _, c := range []struct{ glob, want string }{
		{"./**/*.go", "page.go button.go"},
		{"./vendor/**/*.go", "button.go"},
		{"./*/github.com/gav4you/go4wind/**/*.go", ""},
		{"./" + own + "**/*.go", "own1.go"},
		{"./app/" + own + "*.go", "own2.go"},
		{"./go/pkg/mod/example.com/ui@v1.0.0/*.go", "card.go"},
		{"./go-build/*/*.go", "compiled.go"},
	} {
		files, err := GlobFiles(root, []string{c.glob})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range files {
			got = append(got, path.Base(f))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: got %q, want %s", c.glob, files, c.want)
		}
	}
}

// TestGlobFromRoot: a glob that begins with a slash starts in the root of the file system,
// on Windows in that of the drive, and not in the folder of the project.
func TestGlobFromRoot(t *testing.T) {
	root := (&globTree{Files: []string{"pages/a.html"}}).make(t)
	withoutDrive := filepath.ToSlash(root[len(filepath.VolumeName(root)):])
	for glob, want := range map[string]int{"pages/*.html": 1, "/pages/*.html": 0, withoutDrive + "/pages/*.html": 1} {
		if files, err := GlobFiles(root, []string{glob}); err != nil || len(files) != want {
			t.Errorf("%s: got %q, %v, want %d files", glob, files, err, want)
		}
	}
}

// TestEscapeGlob finds a file in a folder whose name is full of characters that
// mean something in globs, by names that EscapeGlob makes and by one with
// brackets, which is how it escapes on Windows.
func TestEscapeGlob(t *testing.T) {
	name, brackets := "!a (b) [c] {d,e} +(f) [g", "./!a [(]b[)] [[]c[]] [{]d,e[}] +[(]f[)] [[]g"
	if runtime.GOOS != "windows" {
		name, brackets = name+` (h|i)*?\`, brackets+` [(]h[|]i[)][*][?]\\`
	}
	tree := globTree{Files: []string{name + "/a.html", name + "/dist/b.html", "c.html"}}
	root := tree.make(t)
	share := root
	if runtime.GOOS == "windows" { // the same folder as a network share
		if s := `\\localhost\` + strings.Replace(root, ":", "$", 1); exists(s) {
			share = s
		} else {
			t.Log("not tested with a network share:", s)
		}
	}
	for _, c := range []struct {
		globs []string
		want  string
	}{
		{[]string{EscapeGlob(name) + "/*.html"}, "a.html"},
		{[]string{EscapeGlob(filepath.Join(root, name)) + "/*.html"}, "a.html"},
		{[]string{EscapeGlob(filepath.Join(share, name)) + "/*.html"}, "a.html"},
		{[]string{EscapeGlob(filepath.Join(name, "a.html"))}, "a.html"},
		{[]string{brackets + "/*.html"}, "a.html"},
		{[]string{"./**/*.html", "!" + EscapeGlob(name) + "/dist"}, "a.html c.html"},
		{[]string{"./**/*.html", "!" + EscapeGlob(name) + "/**"}, "c.html"},
		{[]string{"./**/*.html", "!" + brackets + "/**"}, "c.html"},
	} {
		files, err := GlobFiles(root, c.globs)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range files {
			got = append(got, path.Base(f))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%q: got %q, want %s", c.globs, files, c.want)
		}
	}
}

func exists(name string) bool {
	_, err := os.Stat(name)
	return err == nil
}

// TestMatchGlobs: the files don't have to be there.
func TestMatchGlobs(t *testing.T) {
	root := t.TempDir()
	for _, c := range []struct{ globs, matches, others string }{
		{"**/*.html", "a.html app/a.html app/b/a.html .app/a.html .a.html", "a.htm ../a.html"},
		{"app/**", "app/a.html app/b/c/.d app", "apple/a.html a.html b/app/a.html"},
		{"**/node_modules/** **/.git", "node_modules/a/b.css x/node_modules/b.css .git x/.git", "node_module/a.css .github .git/a"},
		{"./app/{a,b}/*.html", "app/a/x.html app/b/x.html", "app/c/x.html app/a/x/y.html"},
		{"../other/*.css app/a.css", "../other/a.css app/a.css", "other/a.css app/b.css"},
		{"", "", "a.html"},
	} {
		globs := strings.Fields(c.globs)
		for i, glob := range globs {
			if i%2 == 1 { // with its whole path
				globs[i] = filepath.Join(EscapeGlob(root), glob)
			}
		}
		matches, err := MatchGlobs(root, globs)
		if err != nil {
			t.Errorf("%s: %v", c.globs, err)
			continue
		}
		for _, name := range strings.Fields(c.matches) {
			if !matches(filepath.Join(root, name)) {
				t.Errorf("%s doesn't match %s", c.globs, name)
			}
		}
		for _, name := range strings.Fields(c.others) {
			if matches(filepath.Join(root, name)) {
				t.Errorf("%s matches %s", c.globs, name)
			}
		}
	}
	if _, err := MatchGlobs(root, []string{"a/{1..1001}/*.css"}); err == nil || !strings.Contains(err.Error(), `pattern "a/{1..1001}/*.css": `) {
		t.Errorf("got %v", err)
	}
}

// TestExpandRange has what fill-range 7.1.1 makes of these.
func TestExpandRange(t *testing.T) {
	for text, want := range map[string]string{
		"1..3": "1 2 3", "3..1": "3 2 1", "1..1": "1", "-1..1": "-1 0 1", "1..6..2": "1 3 5", "6..1..-2": "6 4 2", "1..2..0": "1 2",
		"08..11": "08 09 10 11", "9..010": "009 010", "-01..1": "-01 000 001", "1..4..02": "01 03", "0..00": "00", "0..0": "0", "-0..1": "0 1",
		"a..c": "a b c", "C..A": "C B A", "a..f..2": "a c e", "a..f..02": "a c e",
	} {
		if got := strings.Join(expandRange(text), " "); got != want {
			t.Errorf("%s: got %s, want %s", text, got, want)
		}
	}
	if got := len(expandRange("1..1000")); got != 1000 {
		t.Errorf("1..1000 has %d parts", got)
	}
}

func TestGlobFilesErrors(t *testing.T) {
	for _, p := range []string{"./{1..1001}/*.tsx", "./{A..z}.tsx", "./{foo..bar}.tsx", "./{1.5..3}.tsx", "./{5..-9223372036854775808}.tsx", strings.Repeat("a/", 64) + "*.tsx"} {
		if files, err := GlobFiles(t.TempDir(), []string{p}); err == nil || len(files) > 0 {
			t.Errorf("%q: got %q, %v; want an error", p, files, err)
		}
	}
}
