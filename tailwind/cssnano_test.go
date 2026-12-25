package tailwind

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestMinify minifies the examples in reference/fuzz/cssnano.txt, some for more
// than one list of browsers, and expects what the cssnano in npm tailwindcss makes
// of them (reference/fuzz/cssnano.mjs).
func TestMinify(t *testing.T) {
	f, err := os.Open("../testdata/minify.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	testMinify(t, f)
}

// TestRandomMinify does the same with random stylesheets. CSSNANO_CASES names a
// recording of others.
func TestRandomMinify(t *testing.T) {
	file := "../testdata/random/cssnano.json.gz"
	if other := os.Getenv("CSSNANO_CASES"); other != "" {
		file = other
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	testMinify(t, z)
}

func testMinify(t *testing.T, recording io.Reader) {
	var recorded struct {
		Version string
		Cases   []struct{ CSS, Browsers, Minified string }
	}
	if err := json.NewDecoder(recording).Decode(&recorded); err != nil {
		t.Fatal(err)
	}
	if recorded.Version != Version || len(recorded.Cases) == 0 {
		t.Fatalf("%d stylesheets of Tailwind %s", len(recorded.Cases), recorded.Version)
	}
	for i, c := range recorded.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			got, err := minifyFor(c.CSS, c.Browsers)
			if err != nil || got != c.Minified {
				t.Errorf("for %s: %v\n in   %s\n got  %s\n want %s", c.Browsers, err, c.CSS, got, c.Minified)
			}
		})
	}
}

// minifyFor minifies a stylesheet without looking for anything else in it.
func minifyFor(css, browsers string) (minified string, err error) {
	defer catchBuildError(&err)
	c := &Context{opts: Options{From: "minify/input.css", ReadFile: func(path string) ([]byte, error) {
		if filepath.Base(path) == ".browserslistrc" {
			return []byte(browsers), nil
		}
		return nil, fs.ErrNotExist
	}}}
	root := parseCSSFile(css, "input.css")
	c.minify(root)
	return Format(root), nil
}

// TestMinifyOtherwise has CSS that go4wind minifies in another way than cssnano on
// purpose (NOTES.md, "The minifier for Tailwind 3").
func TestMinifyOtherwise(t *testing.T) {
	for _, c := range []struct{ css, want string }{
		// cssnano stops with an error.
		{"a { transition: , color 1s }", "a{transition:,color 1s}"},
		{"a { box-shadow: , red 1px 1px }", "a{box-shadow:,red 1px 1px}"},
		{"a { background: -webkit-radial-gradient( , red) }", "a{background:-webkit-radial-gradient(,red)}"},
		{"a { background: linear-gradient(to foo, red, blue) }", "a{background:linear-gradient(to foo,red,blue)}"},
		{"a:: , b { c: d }", "a::,b{c:d}"},
		{": { c: d }", ":{c:d}"},
		{"a ) { c: d }", "a ){c:d}"},
		{"[] { c: d }", "[]{c:d}"},
		{`["a"] { c: d }`, `["a"]{c:d}`},
		{"[a=b(c)] { d: e }", "[a=b(c)]{d:e}"},
		{"[=b] { c: d }", "[=b]{c:d}"},
		{"a:b.c(d) { e: f }", "a:b.c(d){e:f}"},
		// It goes on forever.
		{`a { content: "/* b" }`, `a{content:"/* b"}`},
		// It loses styles, because a statement of the same name follows.
		{"@layer a { b { c: d } } @layer a;", "@layer a{b{c:d}}@layer a;"},
		{"@media print { b { c: d } } @media print;", "@media print{b{c:d}}@media print;"},
		// It loses the third value.
		{"a { columns: 1 2 3 }", "a{columns:1 2 3}"},
		// It makes a selector of a comment, so that browsers skip the rule.
		{".a, /*! b */ .c { d: e }", ".a,.c{d:e}"},
		// It writes \,|b, [ab], [a=undefined(b)] and NaN.
		{"a, |b { c: d }", "a,|b{c:d}"},
		{"|a,|b,c:is(|d,[e|f]) { g: h }", "c:is(|d,[e|f]),|a,|b{g:h}"},
		{"[a/**/|b] { c: d }", "[a|b]{c:d}"},
		{"[a=](b) { c: d }", "[a=](b){c:d}"},
		{"@media (aspect-ratio: 0/0) { a { b: c } }", "@media (aspect-ratio:0/0){a{b:c}}"},
		{`a { b: url("data:image/svg+xml,<svg><path transform='rotate(c)' d='M0 0h1'/></svg>") }`, `a{b:url('data:image/svg+xml;charset=utf-8,<svg><path d="M0 0h1"/></svg>')}`},
		// It writes a string that ends in the middle.
		{"a { b: url(data:image/svg+xml,<svg><text>c\nd</text></svg>) }", "a{b:url(data:image/svg+xml,<svg><text>c\nd</text></svg>)}"},
		// It makes them shorter, and go4wind doesn't.
		{"a { b: url(http://é.com/c/../d) url(http://[::1]/c/../d) url(http://0x7f.1/c/../d) }", "a{b:url(http://é.com/c/../d) url(http://[::1]/c/../d) url(http://0x7f.1/c/../d)}"},
		{`a { b: url("data:image/svg+xml,%3Csvg%3E%3Cstyle%3Ea{b:c}%3C/style%3E%3C/svg%3E") }`, `a{b:url("data:image/svg+xml,%3Csvg%3E%3Cstyle%3Ea{b:c}%3C/style%3E%3C/svg%3E")}`},
		{"a { b: calc(1px" + strings.Repeat(" + 1px", maxCalcTokens/2) + ") }", "a{b:calc(1px" + strings.Repeat(" + 1px", maxCalcTokens/2) + ")}"},
	} {
		got, err := minifyFor(c.css, "chrome 120")
		if err != nil || got != c.want {
			t.Errorf("%.200s\n got  %.200s, %v\n want %.200s", c.css, got, err, c.want)
		}
	}
}

// TestMinifyDeep: brackets in brackets take a lot of time and memory, so there is
// a limit.
func TestMinifyDeep(t *testing.T) {
	const want = "Brackets are nested more than 1000 levels deep"
	for _, css := range []string{
		"a(b){c:d}", ":is(b){c:d}", "a{b:(c)}", "a{b:calc(1px)}", "@media (a){b{c:d}}", "@supports (a:b){c{d:e}}", "@container (a){b{c:d}}",
	} {
		open, closed := strings.IndexByte(css, '('), strings.IndexByte(css, ')')
		deep := func(n int) string {
			return css[:open] + strings.Repeat("(", n) + css[open+1:closed] + strings.Repeat(")", n) + css[closed+1:]
		}
		if strings.HasPrefix(css, ":is") {
			deep = func(n int) string { return strings.Repeat(":is(", n) + "b" + strings.Repeat(")", n) + "{c:d}" }
		}
		if _, err := minifyFor(deep(500), "chrome 120"); err != nil {
			t.Errorf("%s with 500 levels: %v", css, err)
		}
		if got, err := minifyFor(deep(1500), "chrome 120"); err != nil && !strings.Contains(err.Error(), want) || err == nil && got != deep(1500) {
			t.Errorf("%s with 1,500 levels: %v, %d bytes", css, err, len(got))
		}
	}
}

// TestMinifyWithoutInput: when a build has no input file, cssnano takes the
// browsers of the package tailwindcss for those of the project.
func TestMinifyWithoutInput(t *testing.T) {
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, ".browserslistrc"), []byte("ie 8"), 0o600); err != nil {
		t.Fatal(err)
	}
	for from, want := range map[string]string{
		filepath.Join(folder, "input.css"): "a{color:rgba(255,0,0,.5)}",
		folder:                             "a{color:#ff000080}",
	} {
		root := parseCSSFile("a { color: rgb(255 0 0 / 50%) }", "")
		(&Context{opts: Options{From: from}}).minify(root)
		if got := Format(root); got != want {
			t.Errorf("for %s: got %s, want %s", from, got, want)
		}
	}
}
