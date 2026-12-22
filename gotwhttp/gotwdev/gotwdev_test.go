package gotwdev

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go-tailwind/gotw"
	"github.com/gav4you/go-tailwind/gotwhttp"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for start := time.Now(); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Since(start) > 10*time.Second {
			t.Fatalf("%s: did not happen", what)
		}
	}
}

// page is what a page made now would contain: the stylesheet's address, and
// the mark that tells open pages to load again once it differs.
func page(t *testing.T, s *gotwhttp.Styles) (href, mark string) {
	t.Helper()
	m := regexp.MustCompile(`href="(.*?)".* data-page="(.*?)"`).FindStringSubmatch(string(s.Tags()))
	if m == nil {
		t.Fatalf("Tags = %s", s.Tags())
	}
	return m[1], m[2]
}

// lines is a log to receive from.
type lines chan string

func (l lines) Write(b []byte) (int, error) {
	l <- string(b)
	return len(b), nil
}

func TestNew(t *testing.T) {
	log := make(lines, 10)
	defer slog.SetDefault(slog.Default())
	slog.SetDefault(slog.New(slog.NewTextHandler(log, nil)))

	dir := t.TempDir()
	html, input := filepath.Join(dir, "page.html"), filepath.Join(dir, "input.css")
	write(t, html, `<p class="p-4">`)
	write(t, input, "@tailwind utilities;")
	s := New(t.Context(), "/styles/", gotw.Options{
		ConfigPath: "../../testdata/default-resolved-config.json",
		Content:    []string{"*.html"},
		Dir:        dir,
		Input:      input,
		Pipeline:   gotw.Next,
	})
	get := func() string {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", s.Href(), nil))
		if w.Code != http.StatusOK {
			t.Errorf("GET %s = %d %s", s.Href(), w.Code, w.Body)
		}
		return w.Body.String()
	}

	if css := get(); css != ".p-4{padding:1rem}" {
		t.Errorf("the first request got %q", css)
	}
	eventually(t, "the first build is known to pages", func() bool { href, _ := page(t, s); return href != "/styles/app.css" })
	firstHref, firstMark := page(t, s)

	// A request right after a save gets the new styles, and open pages load
	// again.
	write(t, html, `<p class="p-4 m-7">`)
	if css := get(); css != ".m-7{margin:1.75rem}.p-4{padding:1rem}" {
		t.Errorf("right after a save, a request got %q", css)
	}
	eventually(t, "pages load again after a template change", func() bool { _, mark := page(t, s); return mark != firstMark })
	href, mark := page(t, s)
	if href == firstHref {
		t.Error("new styles have the old address")
	}

	// New styles alone do not make pages load again.
	write(t, input, "@tailwind utilities; a{color:red}")
	eventually(t, "pages get new styles", func() bool { h, _ := page(t, s); return h != href })
	if _, m := page(t, s); m != mark {
		t.Error("pages load again although only their styles changed")
	}

	// An error leaves the last good styles in place.
	good := get()
	write(t, input, "a{@apply no-such-class}")
	if css := get(); css != good {
		t.Errorf("after an error, a request got %q, want %q", css, good)
	}
	select {
	case line := <-log:
		if !strings.Contains(line, "no-such-class") {
			t.Errorf("logged %s", line)
		}
	case <-time.After(10 * time.Second):
		t.Error("the error was not logged")
	}
}

// Pages ignore edits of Go files, but not one that puts an error right.
func TestErrorInGoFile(t *testing.T) {
	heard := 0
	see := (&source{}).follow(func(pages bool) { heard++ })
	for i, tt := range []struct {
		err  error
		want int
	}{
		{nil, 0},
		{errors.New("unsupported value"), 1},
		{nil, 2},
		{nil, 2},
	} {
		see(gotw.Event{Err: tt.err, Changed: []string{"/app/main.go"}, Result: gotw.Result{Files: []string{"/app/main.go"}}})
		if heard != tt.want {
			t.Errorf("after edit %d (error: %v), pages heard of %d, want %d", i+1, tt.err, heard, tt.want)
		}
	}
}

func TestConcerns(t *testing.T) {
	s := &source{o: gotw.Options{ConfigPath: "tailwind.json"}}
	abs, _ := filepath.Abs("tailwind.json")
	config := filepath.ToSlash(abs)
	for _, tt := range []struct {
		changed       []string
		err           error
		styles, pages bool
	}{
		{nil, nil, true, false},
		{[]string{"/app/input.css"}, nil, true, false},
		{[]string{config}, nil, true, false},
		{[]string{"/app/index.html"}, nil, false, true},
		{[]string{"/app/index.gohtml"}, nil, false, true},
		{[]string{"/app/other.json"}, nil, false, true},
		{[]string{"/app/index.html", "/app/input.css"}, nil, true, true},
		{[]string{"/app/page.templ", "/app/page_templ.go"}, nil, false, false},
		{[]string{"/app/page.templ", "/app/page_templ.go"}, errors.New("unsupported value"), true, false},
		{[]string{"/app/input.css", "/app/main.go"}, nil, true, false},
		{[]string{"/web/src/App.tsx"}, nil, true, false},
	} {
		styles, pages := s.concerns(gotw.Event{Changed: tt.changed, Err: tt.err})
		if styles != tt.styles || pages != tt.pages {
			t.Errorf("concerns(%s, %v) = %v, %v, want %v, %v", tt.changed, tt.err, styles, pages, tt.styles, tt.pages)
		}
	}
}
