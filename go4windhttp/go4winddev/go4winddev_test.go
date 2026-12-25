package go4winddev

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/go4windhttp"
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
func page(t *testing.T, s *go4windhttp.Styles) (href, mark string) {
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
	s := New(t.Context(), "/styles/", go4wind.Options{
		ConfigPath: "../../testdata/default-resolved-config.json",
		Content:    []string{"*.html"},
		Dir:        dir,
		Input:      input,
		Pipeline:   go4wind.Next,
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
	for _, want := range []string{"Tailwind 3", "no-such-class"} {
		select {
		case line := <-log:
			if !strings.Contains(line, want) {
				t.Errorf("logged %s, want %s", line, want)
			}
		case <-time.After(10 * time.Second):
			t.Errorf("%s was not logged", want)
		}
	}
}

// Pages ignore edits of Go files, but not one that puts an error right.
// New has to open what hears about saves before it returns, and so before the app
// listens on its port. Otherwise that port can still be taken when a tool stops the app
// and starts the next one (see notify.Early).
func TestNewOpensEarly(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("this looks into /proc")
	}
	isOpen := func() bool {
		files, err := os.ReadDir("/proc/self/fd")
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(files, func(f os.DirEntry) bool {
			to, _ := os.Readlink("/proc/self/fd/" + f.Name())
			return strings.HasSuffix(to, "inotify")
		})
	}
	eventually(t, "the end of the tests before", func() bool { return !isOpen() })
	input := filepath.Join(t.TempDir(), "input.css")
	write(t, input, "@tailwind utilities;")
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1)) // so that nothing else opens it
	New(t.Context(), "/styles/", go4wind.Options{Input: input})
	if !isOpen() {
		t.Error("nothing hears about saves yet")
	}
}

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
		see(go4wind.Event{Err: tt.err, Changed: []string{"/app/main.go"}, Result: go4wind.Result{Files: []string{"/app/main.go"}}})
		if heard != tt.want {
			t.Errorf("after edit %d (error: %v), pages heard of %d, want %d", i+1, tt.err, heard, tt.want)
		}
	}
}

func TestWarnings(t *testing.T) {
	log := make(lines, 10)
	defer slog.SetDefault(slog.Default())
	slog.SetDefault(slog.New(slog.NewTextHandler(log, nil)))

	see := (&source{}).follow(func(bool) {})
	for i, tt := range []struct {
		res  go4wind.Result
		want []string
	}{
		{go4wind.Result{Warnings: []string{"old option"}}, []string{"old option"}},
		{go4wind.Result{Warnings: []string{"old option", "old plugin"}}, []string{"old plugin"}},
		{go4wind.Result{}, nil},
		{go4wind.Result{Warnings: []string{"old option"}}, []string{"old option"}},
		{go4wind.Result{Version: 4, VersionReason: "a.css has @theme"}, []string{`"go4winddev: Tailwind 4" because="a.css has @theme"`}},
		{go4wind.Result{Version: 4, VersionReason: "a.css has @utility"}, nil},
		{go4wind.Result{Version: 3, VersionReason: "a.css has @tailwind base"}, []string{"Tailwind 3"}},
		{go4wind.Result{Version: 4}, nil}, // named in the options
	} {
		see(go4wind.Event{Result: tt.res})
		if len(log) != len(tt.want) {
			t.Fatalf("build %d logged %d lines, want %q", i+1, len(log), tt.want)
		}
		for _, want := range tt.want {
			if line := <-log; !strings.Contains(line, want) {
				t.Errorf("build %d logged %s, want %q", i+1, line, want)
			}
		}
	}
}

func TestConcerns(t *testing.T) {
	path := func(name string) string {
		abs, _ := filepath.Abs(name)
		return filepath.ToSlash(abs)
	}
	dir := t.TempDir()
	database, text := filepath.Join(dir, "shop.db-wal"), filepath.Join(dir, "visits.txt")
	write(t, database, "7\x7f\x06\x82\x00-\xe2\x18")
	write(t, text, "12")
	named := go4wind.Options{ConfigPath: "theme.txt"}
	for _, tt := range []struct {
		o       go4wind.Options
		changed []string
		err     error
		styles  bool
		page    string
	}{
		{named, nil, nil, true, ""},
		{named, []string{"/app/input.css"}, nil, true, ""},
		{named, []string{path("theme.txt")}, nil, true, ""},
		{go4wind.Options{}, []string{"/app/tailwind.config.json"}, nil, true, ""},
		{go4wind.Options{}, []string{"/app/tailwind.config.js"}, nil, true, ""},
		{go4wind.Options{}, []string{"/app/tailwind.config.mts", "/app/theme.cjs"}, nil, true, ""},
		{named, []string{"/app/index.html"}, nil, false, "/app/index.html"},
		{named, []string{"/app/index.gohtml"}, nil, false, "/app/index.gohtml"},
		{named, []string{path("web/index.html")}, nil, false, "web/index.html"},
		{named, []string{"/app/index.html", "/app/input.css", "/app/menu.html"}, nil, true, "/app/index.html"},
		{named, []string{"/app/page.templ", "/app/page_templ.go"}, nil, false, ""},
		{named, []string{"/app/go.mod", "/app/go.sum", "/go.work"}, nil, false, ""},
		{named, []string{"/app/page.templ", "/app/page_templ.go"}, errors.New("unsupported value"), true, ""},
		{named, []string{"/app/input.css", "/app/main.go"}, nil, true, ""},
		{named, []string{"/web/src/App.tsx"}, nil, true, ""},

		// The app writes these next to its code, or an editor while someone types.
		{named, []string{"/app/orders.json", "/app/events.jsonl", "/app/data/list.csv"}, nil, true, ""},
		{named, []string{filepath.ToSlash(database)}, nil, true, ""},
		{named, []string{filepath.ToSlash(database), "/app/index.html"}, nil, true, "/app/index.html"},
		{named, []string{"/app/.index.html.swp", "/app/#index.html#", "/app/index.html~"}, nil, true, ""},
		{named, []string{filepath.ToSlash(text)}, nil, false, filepath.ToSlash(text)},
	} {
		styles, page := (&source{o: tt.o}).concerns(go4wind.Event{Changed: tt.changed, Err: tt.err})
		if styles != tt.styles || page != tt.page {
			t.Errorf("concerns(%s, %v) = %v, %q, want %v, %q", tt.changed, tt.err, styles, page, tt.styles, tt.page)
		}
	}
}
