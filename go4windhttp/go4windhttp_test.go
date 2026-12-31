package go4windhttp

import (
	"bytes"
	"compress/gzip"
	"go/build"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gav4you/go4wind/go4windmerge"
	"github.com/gav4you/go4wind/internal/themeswitch"
)

var testCSS = strings.Repeat(".flex{display:flex}.p-4{padding:1rem}", 40)

// get requests path from h, with headers given as name, value pairs.
func get(h http.Handler, method, path string, headers ...string) *http.Response {
	r := httptest.NewRequest(method, path, nil)
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func body(t *testing.T, res *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestStylesheet(t *testing.T) {
	s := New("/styles/", testCSS)
	res := get(s, "GET", s.Href())
	if got := body(t, res); res.StatusCode != 200 || got != testCSS {
		t.Errorf("GET %s = %d, %d bytes; want 200 and the stylesheet", s.Href(), res.StatusCode, len(got))
	}
	for name, want := range map[string]string{
		"Content-Type":           "text/css; charset=utf-8",
		"Cache-Control":          "public, max-age=31536000, immutable",
		"Vary":                   "Accept-Encoding",
		"X-Content-Type-Options": "nosniff",
		"Content-Encoding":       "",
	} {
		if got := res.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}

	if other := New("/styles/", testCSS+"a{}"); other.Href() == s.Href() {
		t.Errorf("two stylesheets share the address %s", s.Href())
	}
	if again := New("/styles/", testCSS); again.Href() != s.Href() {
		t.Errorf("the same stylesheet is at %s and at %s", s.Href(), again.Href())
	}
}

// During a deploy, pages ask one version of the app for the other's
// stylesheet. A cache that kept the answer would keep the wrong styles.
func TestOtherVersion(t *testing.T) {
	s := New("/styles/", testCSS)
	for _, path := range []string{"/styles/app.0123456789ab.css", "/styles/app.css", "/styles/other.css"} {
		res := get(s, "GET", path)
		if got := body(t, res); res.StatusCode != 200 || got != testCSS {
			t.Errorf("GET %s = %d, %d bytes; want 200 and the stylesheet", path, res.StatusCode, len(got))
		}
		if got := res.Header.Get("Cache-Control"); got != "no-cache" {
			t.Errorf("GET %s: Cache-Control = %q, want no-cache", path, got)
		}
	}
}

func TestCompression(t *testing.T) {
	s := New("/styles/", testCSS)
	for header, want := range map[string]bool{
		"gzip, deflate, br, zstd": true,
		"br;q=1.0, GZIP;q=0.5":    true,
		"gzip;q=0, br":            false,
		"br":                      false,
		"x-gzip":                  false,
		"":                        false,
	} {
		res := get(s, "GET", s.Href(), "Accept-Encoding", header)
		if got := res.Header.Get("Content-Encoding") == "gzip"; got != want {
			t.Errorf("Accept-Encoding %q: compressed = %v, want %v", header, got, want)
		}
	}

	plain := get(s, "GET", s.Href())
	res := get(s, "GET", s.Href(), "Accept-Encoding", "gzip")
	if res.ContentLength <= 0 || res.ContentLength >= int64(len(testCSS)) {
		t.Errorf("Content-Length = %d, want less than %d", res.ContentLength, len(testCSS))
	}
	if a, b := plain.Header.Get("ETag"), res.Header.Get("ETag"); a == b {
		t.Errorf("both encodings have the ETag %s", a)
	}
	zr, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if _, err := io.Copy(&b, zr); err != nil || b.String() != testCSS {
		t.Errorf("decompressed to %d bytes, %v; want the stylesheet", b.Len(), err)
	}

	tiny := New("/styles/", "a{b:c}")
	res = get(tiny, "GET", tiny.Href(), "Accept-Encoding", "gzip")
	if res.Header.Get("Content-Encoding") != "" || body(t, res) != "a{b:c}" {
		t.Error("a stylesheet that gzip makes longer was compressed")
	}
}

// Compressing middleware that does not look whether a response is compressed
// already must get one that is not.
func TestCompressionMiddleware(t *testing.T) {
	s := New("/styles/", testCSS)
	for name, value := range map[string]string{
		"Vary":             "Origin, Accept-Encoding", // as echo sets it
		"Content-Encoding": "gzip",                    // as gin sets it
	} {
		w := httptest.NewRecorder()
		w.Header().Set(name, value)
		r := httptest.NewRequest("GET", s.Href(), nil)
		r.Header.Set("Accept-Encoding", "gzip")
		s.ServeHTTP(w, r)
		if w.Body.String() != testCSS {
			t.Errorf("with %s: %s set, the response was compressed", name, value)
		}
		if got := w.Header().Values(name); len(got) != 1 || got[0] != value {
			t.Errorf("%s is now %q", name, got)
		}
	}
}

func TestRequests(t *testing.T) {
	s := New("/styles/", testCSS)
	etag := get(s, "GET", s.Href()).Header.Get("ETag")
	for _, tt := range []struct {
		method, path string
		headers      []string
		status       int
	}{
		{"HEAD", s.Href(), nil, 200},
		{"GET", s.Href(), []string{"If-None-Match", etag}, 304},
		{"GET", s.Href(), []string{"If-None-Match", `"other"`}, 200},
		{"GET", s.Href(), []string{"Range", "bytes=0-9"}, 206},
		{"POST", s.Href(), nil, 405},
		{"GET", "/styles/", nil, 404},
		{"GET", "/styles/app.css.map", nil, 404},
		// These exist only in development.
		{"GET", "/styles/live", nil, 404},
		{"GET", "/styles/live.js", nil, 404},
	} {
		res := get(s, tt.method, tt.path, tt.headers...)
		if res.StatusCode != tt.status {
			t.Errorf("%s %s %q = %d, want %d", tt.method, tt.path, tt.headers, res.StatusCode, tt.status)
		}
		if allow := res.Header.Get("Allow"); tt.status == 405 && allow != "GET, HEAD" {
			t.Errorf("%s %s allows %q", tt.method, tt.path, allow)
		}
		if b := body(t, res); tt.method == "HEAD" && b != "" {
			t.Errorf("HEAD %s has a body of %d bytes", tt.path, len(b))
		}
	}
}

func TestMounts(t *testing.T) {
	for _, tt := range []struct{ prefix, mount, strip, beside string }{
		{"/styles/", "GET /styles/", "", "GET /"},
		{"/styles/", "GET /styles/{file}", "", "GET /{user}/{repo}"},
		{"/styles", "/styles/", "", "/"},
		{"/app/styles/", "/app/", "/app", "/"},
	} {
		s := New(tt.prefix, testCSS)
		mux := http.NewServeMux()
		mux.Handle(tt.mount, http.StripPrefix(tt.strip, s))
		mux.HandleFunc(tt.beside, http.NotFound) // panics if Go can't tell which one comes first
		if res := get(mux, "GET", s.Href()); res.StatusCode != 200 {
			t.Errorf("prefix %q mounted at %q: GET %s = %d", tt.prefix, tt.mount, s.Href(), res.StatusCode)
		}
	}
	if s := New("https://cdn.example.com/styles/", testCSS); !strings.HasPrefix(s.Href(), "https://cdn.example.com/styles/app.") {
		t.Errorf("Href = %s", s.Href())
	}
}

// TestOwnAddress: an app that has a folder with its files can put the handler at
// the address of the stylesheet in it, whatever its name is.
func TestOwnAddress(t *testing.T) {
	files := fstest.MapFS{
		"static/css/output.css": {Data: []byte(testCSS)},
		"static/print.css":      {Data: []byte("@page{}")},
	}
	app := func(css string) http.Handler {
		mux := http.NewServeMux()
		mux.Handle("GET /static/", http.FileServerFS(files))
		mux.Handle("GET /static/css/output.css", New("/static/css/", css))
		return mux
	}
	const address = "/static/css/output.css"
	mux := app(testCSS)
	first := get(mux, "GET", address, "Accept-Encoding", "gzip")
	if first.StatusCode != 200 || first.Header.Get("Content-Encoding") != "gzip" || first.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("GET %s = %d %v; want it compressed, and not to be kept without asking", address, first.StatusCode, first.Header)
	}
	asks := []string{"Accept-Encoding", "gzip", "If-None-Match", first.Header.Get("ETag")}
	if again := get(mux, "GET", address, asks...); again.StatusCode != 304 || body(t, again) != "" {
		t.Errorf("GET %s again = %d; want 304 and nothing more", address, again.StatusCode)
	}
	if later := get(app(testCSS+"a{}"), "GET", address, asks...); later.StatusCode != 200 {
		t.Errorf("GET %s after a deploy = %d; want the new stylesheet", address, later.StatusCode)
	}
	if got := body(t, get(mux, "GET", "/static/print.css")); got != "@page{}" {
		t.Errorf("another stylesheet in the folder is now %.40q", got)
	}
}

func TestTags(t *testing.T) {
	s := New("/styles/", testCSS)
	want := `<head><link rel="stylesheet" href="` + s.Href() + `"></head>`

	var b strings.Builder
	page := template.Must(template.New("").Parse(`<head>{{.Styles.Tags}}</head>`))
	if err := page.Execute(&b, map[string]any{"Styles": s}); err != nil || b.String() != want {
		t.Errorf("html/template wrote %s, %v; want %s", b.String(), err, want)
	}

	b.Reset()
	b.WriteString("<head>")
	if err := s.Render(t.Context(), &b); err != nil || b.String()+"</head>" != want {
		t.Errorf("Render wrote %s, %v; want %s", b.String(), err, want)
	}
}

// TestThemeSwitch: a page has the script only if the app asks for it, and before the stylesheet,
// so that nothing shows without it. Browsers keep it like the stylesheet.
func TestThemeSwitch(t *testing.T) {
	live, _, _ := liveServer(t, nil)
	for name, s := range map[string]*Styles{"production": New("/styles/", testCSS), "development": live} {
		if tags := string(s.Tags()); strings.Contains(tags, "theme.") {
			t.Errorf("in %s the script is there without being asked for: %s", name, tags)
		}
		s.ThemeSwitch = true
		tags := string(s.Tags())
		rest, ok := strings.CutPrefix(tags, `<script src="/styles/theme.`)
		hash, rest, _ := strings.Cut(rest, `.js"></script>`)
		if !ok || !strings.HasPrefix(rest, `<link rel="stylesheet" href="/styles/app.`) {
			t.Errorf("in %s the tags are %s", name, tags)
		}
		for path, cache := range map[string]string{
			"/styles/theme." + hash + ".js": "public, max-age=31536000, immutable",
			"/styles/theme.js":              "no-cache",
			"/styles/theme.0123456789ab.js": "no-cache",
		} {
			res := get(s, "GET", path)
			if got := body(t, res); res.StatusCode != 200 || got != themeswitch.Short() {
				t.Errorf("in %s GET %s = %d, %d bytes; want 200 and the script", name, path, res.StatusCode, len(got))
			}
			if got := [2]string{res.Header.Get("Content-Type"), res.Header.Get("Cache-Control")}; got != [2]string{"text/javascript; charset=utf-8", cache} {
				t.Errorf("in %s GET %s has the headers %q", name, path, got)
			}
		}
		if res := get(s, "GET", "/styles/theme.js", "Accept-Encoding", "gzip"); res.ContentLength <= 0 || res.ContentLength > 2048 {
			t.Errorf("in %s a browser loads %d bytes for the script, want 2 KB at most", name, res.ContentLength)
		}
	}
}

func TestMerge(t *testing.T) {
	s := New("/styles/", ".p-2{padding:.5rem}.p-4{padding:1rem}.flex{display:flex}")
	if got := s.Merge("flex p-2", "p-4 mark"); got != "flex p-4 mark" {
		t.Errorf("Merge = %q", got)
	}
	want := []go4windmerge.Replaced{{Class: "p-2", By: []string{"p-4"}}}
	if got := s.Explain("flex p-2", "p-4 mark"); !reflect.DeepEqual(got, want) {
		t.Errorf("Explain = %v, want %v", got, want)
	}

	var b strings.Builder
	page := template.Must(template.New("").Parse(`<a class="{{.Styles.Merge "flex p-2" .Class}}">`))
	if err := page.Execute(&b, map[string]any{"Styles": s, "Class": "p-4"}); err != nil || b.String() != `<a class="flex p-4">` {
		t.Errorf("html/template wrote %s, %v", b.String(), err)
	}
}

func TestEmptyStylesheet(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("New took an empty stylesheet")
		}
	}()
	New("/styles/", " \n")
}

// The CSS engine must not get into production binaries.
func TestImports(t *testing.T) {
	const themeswitch = "github.com/gav4you/go4wind/internal/themeswitch"
	for _, dir := range []string{".", "../internal/themeswitch"} {
		pkg, err := build.ImportDir(dir, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range pkg.Imports {
			// Package go4windmerge has the same test, without an exception.
			if strings.Contains(path, ".") && path != "github.com/gav4you/go4wind/go4windmerge" && path != themeswitch {
				t.Errorf("%s imports %s, which is not in the standard library", dir, path)
			}
		}
	}
}
