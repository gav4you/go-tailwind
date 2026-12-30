package jsmodule

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestCwd: a shell can come to a folder through a link. Node gives the folder itself.
func TestCwd(t *testing.T) {
	dir := RealPath(t.TempDir())
	want, link := filepath.Join(dir, "folder"), filepath.Join(dir, "link")
	if err := os.Mkdir(want, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("folder", link); err != nil {
		t.Skip(err)
	}
	if runtime.GOOS == "windows" {
		want = link
	}
	t.Chdir(link)
	if got, err := Cwd(); err != nil || got != filepath.ToSlash(want) {
		t.Errorf("Cwd() = %q, %v, want %q", got, err, want)
	}
	if got, err := Resolve("a", "../b"); err != nil || got != filepath.ToSlash(want)+"/b" {
		t.Errorf("Resolve() = %q, %v, want %q/b", got, err, want)
	}
}

// TestFrom expects what path.resolve(dir, p) is in Node.
func TestFrom(t *testing.T) {
	cases := [][3]string{{"/a/b", "../x", "/a/x"}, {"/a/b", "x/./y", "/a/b/x/y"}, {"/a/b", "/x/../y", "/y"}, {"/a/b", "/", "/"}, {"/a/b", "", "/a/b"}}
	if runtime.GOOS == "windows" {
		cases = [][3]string{
			{`C:\a\b`, "../x", `C:\a\x`}, {`C:\a\b`, "D:/x", `D:\x`}, {`C:\a\b`, "", `C:\a\b`},
			{`C:\a\b`, "/x/../y", `C:\y`}, {`C:\a\b`, `\x`, `C:\x`}, {`C:\a\b`, "/", `C:\`}, {`\\host\share\a`, "/x", `\\host\share\x`},
		}
	}
	for _, c := range cases {
		if got := From(c[0], c[1]); got != c[2] {
			t.Errorf("From(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// TestNewURL expects what new URL("file:" + path).href is in Node 18 to 24, or "" for paths that
// not all of them take alike, or that a URL has another meaning for.
func TestNewURL(t *testing.T) {
	for _, c := range [][2]string{
		{"/a/b.js", "file:///a/b.js"},
		{"/a b/ü/ß.js", "file:///a%20b/%C3%BC/%C3%9F.js"},
		{"/it's/(x)/[id]/a&b=c,d;e@f!~*+$.js", "file:///it's/(x)/[id]/a&b=c,d;e@f!~*+$.js"},
		{"/a\"b<c>d`e{f}.js", "file:///a%22b%3Cc%3Ed%60e%7Bf%7D.js"},
		{"C:/a/b.js", "file:///C:/a/b.js"},
		{"C:/", "file:///C:/"},
		{"/a", "file:///a"},
		{"/€/😀.js", "file:///%E2%82%AC/%F0%9F%98%80.js"},
		{"///a/b.js", "file:///a/b.js"}, // "file://" + __filename
		{"/a%20b.js", ""}, {"/a/../b.js", ""}, {"/a?b.js", ""}, {"/a#b.js", ""}, {"/a|b.js", ""}, {"/a^b.js", ""},
		{"/a.js ", ""}, {"/a\nb.js", ""}, {"//host/a.js", ""}, {"a.js", ""},
	} {
		if got, ok := NewURL(c[0]); got != c[1] || ok != (c[1] != "") {
			t.Errorf("NewURL(%q) = %q, %v, want %q", c[0], got, ok, c[1])
		}
	}
}

// testdata/path.json has what Node's path.posix returns
// (reference/make-path-cases.cjs).
func TestPath(t *testing.T) {
	b, err := os.ReadFile("testdata/path.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Normalize, Dirname, Basename, Extname map[string]string
		IsAbsolute                            map[string]bool
		Join, Relative, Basename2             [][3]string
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	check := func(name string, got, want any, args ...any) {
		if got != want {
			t.Errorf("%s(%q) = %q, Node gives %q", name, args, got, want)
		}
	}
	for p, want := range cases.Normalize {
		check("normalize", Normalize(p), want, p)
	}
	for p, want := range cases.Dirname {
		check("dirname", Dirname(p), want, p)
	}
	for p, want := range cases.Basename {
		check("basename", Basename(p, ""), want, p)
	}
	for p, want := range cases.Extname {
		check("extname", Extname(p), want, p)
	}
	for p, want := range cases.IsAbsolute {
		check("isAbsolute", IsAbs(p), want, p)
	}
	for _, c := range cases.Join {
		check("join", Join(c[0], c[1]), c[2], c[0], c[1])
	}
	for _, c := range cases.Basename2 {
		check("basename", Basename(c[0], c[1]), c[2], c[0], c[1])
	}
	for _, c := range cases.Relative {
		got, err := Relative(c[0], c[1])
		if err != nil {
			t.Error(err)
		}
		check("relative", got, c[2], c[0], c[1])
	}
}
