package go4windhttp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// testSource is a Source whose builds the test decides.
type testSource struct {
	mu      sync.Mutex
	css     string
	err     error
	builds  int
	changes chan bool
	told    chan struct{} // after changed returned
}

func (s *testSource) Build() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.builds++
	return s.css, s.err
}

func (s *testSource) Watch(ctx context.Context, changed func(pages bool)) {
	for {
		select {
		case pages := <-s.changes:
			changed(pages)
			s.told <- struct{}{}
		case <-ctx.Done():
			return
		}
	}
}

func (s *testSource) Page() string { return "home.html" }

// set changes what Build returns, and returns once the server knows of it.
func (s *testSource) set(css string, err error, pages bool) {
	s.mu.Lock()
	s.css, s.err = css, err
	s.mu.Unlock()
	s.changes <- pages
	<-s.told
}

func liveServer(t *testing.T, configure func(*http.Server)) (s *Styles, src *testSource, url string) {
	t.Helper()
	src = &testSource{changes: make(chan bool), told: make(chan struct{})}
	s = Live(t.Context(), "/styles/", src)
	srv := httptest.NewUnstartedServer(s)
	if configure != nil {
		configure(srv.Config)
	}
	srv.Start()
	t.Cleanup(srv.Close)
	return s, src, srv.URL
}

// follow connects to the server as live.js does and returns the states it
// sends. The channel is closed when the connection ends.
func follow(t *testing.T, url string) <-chan state {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", url+"/styles/live", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"Content-Type":      "text/event-stream",
		"Cache-Control":     "no-cache, no-transform",
		"X-Accel-Buffering": "no",
	} {
		if got := res.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	states := make(chan state)
	go func() {
		defer close(states)
		defer res.Body.Close()
		for sc := bufio.NewScanner(res.Body); sc.Scan(); {
			if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				var st state
				if err := json.Unmarshal([]byte(data), &st); err != nil {
					t.Error(err)
				}
				select {
				case states <- st:
				case <-t.Context().Done():
					return
				}
			}
		}
	}()
	return states
}

func next(t *testing.T, states <-chan state) state {
	t.Helper()
	select {
	case st, ok := <-states:
		if !ok {
			t.Fatal("the connection ended")
		}
		return st
	case <-time.After(10 * time.Second):
		t.Fatal("no state came")
	}
	return state{}
}

// ended checks that the connection ends without another state.
func ended(t *testing.T, states <-chan state) {
	t.Helper()
	select {
	case st, open := <-states:
		if open {
			t.Errorf("another state came: %+v", st)
		}
	case <-time.After(5 * time.Second):
		t.Error("the connection stays open")
	}
}

func fetch(t *testing.T, url string) (status int, css string) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if got := res.Header.Get("Cache-Control"); got != "no-cache" && got != "no-store" {
		t.Errorf("GET %s: Cache-Control = %q, so a browser may keep it", url, got)
	}
	return res.StatusCode, body(t, res)
}

func TestLiveUpdates(t *testing.T) {
	s, src, url := liveServer(t, nil)
	states := follow(t, url)
	first := next(t, states)
	if first.CSS != "" || first.Error != "" || first.Page == "" || first.File != "" {
		t.Errorf("before the first build: %+v", first)
	}
	if tags := string(s.Tags()); !strings.Contains(tags, `href="/styles/app.css"`) || !strings.Contains(tags, `data-page="`+first.Page+`"`) {
		t.Errorf("Tags before the first build: %s", tags)
	}

	src.set("a{}", nil, false)
	a := next(t, states)
	if a.CSS == "" || a.Error != "" || a.Page != first.Page {
		t.Errorf("after the first build: %+v", a)
	}
	if status, css := fetch(t, url+"/styles/"+a.CSS); status != 200 || css != "a{}" {
		t.Errorf("GET %s = %d %q", a.CSS, status, css)
	}

	// Only the styles changed: pages stay, under the same mark.
	src.set("b{}", nil, false)
	b := next(t, states)
	if b.CSS == a.CSS || b.Page != a.Page {
		t.Errorf("after new styles: %+v, before: %+v", b, a)
	}
	for _, name := range []string{a.CSS, "output.css"} { // one out of date, and one of the app's own
		if status, css := fetch(t, url+"/styles/"+name); status != 200 || css != "b{}" {
			t.Errorf("GET %s = %d %q; want the current styles", name, status, css)
		}
	}

	// A failed build keeps the last good styles.
	src.set("b{}", errors.New("unclosed block"), false)
	bad := next(t, states)
	if bad.Error != "unclosed block" || bad.CSS != b.CSS || bad.Page != b.Page {
		t.Errorf("after a failed build: %+v, before: %+v", bad, b)
	}
	if status, css := fetch(t, url+s.Href()); status != 200 || css != "b{}" {
		t.Errorf("GET %s = %d %q; want the last good styles", s.Href(), status, css)
	}

	// The pages changed: they have to load again.
	src.set("b{}", nil, true)
	if st := next(t, states); st.Error != "" || st.CSS != b.CSS || st.Page == b.Page || st.File != "home.html" {
		t.Errorf("after a template change: %+v, before: %+v", st, b)
	}

	// An empty stylesheet is one too, so the old one has to go.
	src.set("", nil, false)
	if st := next(t, states); st.CSS == "" || st.CSS == b.CSS {
		t.Errorf("after all styles are gone: %+v, before: %+v", st, b)
	}
	if status, css := fetch(t, url+s.Href()); status != 200 || css != "" {
		t.Errorf("GET %s = %d %q; want an empty stylesheet", s.Href(), status, css)
	}

	// Another run of the app has other marks, even with the same styles.
	_, src, url = liveServer(t, nil)
	src.set("b{}", nil, false)
	if st := next(t, follow(t, url)); st.Page == first.Page || st.CSS != b.CSS {
		t.Errorf("after a restart: %+v, before: %+v", st, first)
	}
}

// When a page loads again, and when it must not.
func TestLiveScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("this test needs Node")
	}
	if out, err := exec.Command(node, "testdata/live.mjs").CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}

// Browsers keep the script. So a page has it also when the app ends as the page loads.
func TestLiveScriptAddress(t *testing.T) {
	s, _, _ := liveServer(t, nil)
	_, address, _ := strings.Cut(string(s.Tags()), `<script src="`)
	address, _, _ = strings.Cut(address, `"`)
	for address, want := range map[string]string{
		address:                   "max-age=31536000, immutable",
		"/styles/live.js":         "no-cache",
		"/styles/live.0123456.js": "no-cache", // a page of another version of go4windhttp
	} {
		res := get(s, "GET", address)
		if got := res.Header.Get("Cache-Control"); res.StatusCode != 200 || got != want || body(t, res) != liveJS {
			t.Errorf("GET %s = %d, Cache-Control = %q, want %q and the script", address, res.StatusCode, got, want)
		}
		if got := res.Header.Get("Content-Type"); got != "text/javascript; charset=utf-8" {
			t.Errorf("GET %s has Content-Type = %q", address, got) // which browsers need where an app sends nosniff
		}
	}
}

func TestLiveWithoutStylesheet(t *testing.T) {
	_, src, url := liveServer(t, nil)
	src.set("", errors.New("no such file"), false)
	if status, text := fetch(t, url+"/styles/app.css"); status != 503 || !strings.Contains(text, "no such file") {
		t.Errorf("after a failed first build = %d %q; want 503 and the error", status, text)
	}
	if st := next(t, follow(t, url)); st.CSS != "" || st.Error != "no such file" {
		t.Errorf("after a failed first build: %+v", st)
	}
}

// Merging goes by the stylesheet as it is now.
func TestLiveMerge(t *testing.T) {
	const two, four = ".p-2{padding:.5rem}", ".p-4{padding:1rem}"
	src := &testSource{css: two + four, changes: make(chan bool), told: make(chan struct{})}
	s := Live(t.Context(), "/styles/", src)
	check := func(when, want string) {
		t.Helper()
		if got := s.Merge("p-2 p-4"); got != want {
			t.Errorf("%s, Merge = %q, want %q", when, got, want)
		}
	}
	check("before Watch says anything", "p-4")
	if check("a second time", "p-4"); src.builds != 1 {
		t.Errorf("%d builds for two pages, want 1", src.builds)
	}
	src.set(two, nil, false)
	check("without p-4 in the stylesheet", "p-2 p-4")
	src.set(two+four, nil, false)
	check("with p-4 again", "p-4")
	src.set(two+four, errors.New("unclosed block"), false)
	check("after a failed build", "p-4")

	s, src, _ = liveServer(t, nil)
	src.set("", errors.New("no such file"), false)
	check("without a stylesheet", "p-2 p-4")
	src.set(two+four, nil, false)
	check("after the first good build", "p-4")
}

// A browser has few connections. Pages beyond the first few take turns, so
// that it can still load others.
func TestLiveManyPages(t *testing.T) {
	_, src, url := liveServer(t, nil)
	first, err := http.Get(url + "/styles/live")
	if err != nil {
		t.Fatal(err)
	}
	var pages []<-chan state
	for range maxPages + 2 {
		states := follow(t, url)
		next(t, states)
		pages = append(pages, states)
	}
	if text := body(t, first); !strings.HasSuffix(text, "\n\nretry: 2000\n") {
		t.Errorf("the first page got %q, want one that says when to come back", text)
	}
	ended(t, pages[0])
	ended(t, pages[1])
	src.set("a{}", nil, false)
	for i, states := range pages[2:] {
		if st := next(t, states); st.CSS == "" {
			t.Errorf("page %d got %+v, want the new stylesheet", i+2, st)
		}
	}

	// They can come faster than the others leave.
	l := &live{}
	for range maxPages + 2 {
		l.join()
	}

	// Pages that left do not count.
	l = &live{}
	turn := l.join()
	for range 2 * maxPages {
		l.leave(l.join())
	}
	select {
	case <-turn:
		t.Error("a page made room for pages that had left")
	default:
	}
}

// Shutdown waits for responses to end. An open page must not hold it up.
func TestLiveShutdown(t *testing.T) {
	var srv *http.Server
	_, _, url := liveServer(t, func(s *http.Server) { srv = s })
	states := follow(t, url)
	next(t, states)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		t.Errorf("Shutdown: %v", err)
	}
	ended(t, states)
}

func TestLiveContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	srv := httptest.NewServer(Live(ctx, "/styles/", &testSource{}))
	t.Cleanup(srv.Close)
	states := follow(t, srv.URL)
	next(t, states)
	cancel()
	ended(t, states)
}

func TestLiveOutlastsTimeouts(t *testing.T) {
	t.Parallel()
	_, src, url := liveServer(t, func(s *http.Server) {
		s.ReadTimeout = 200 * time.Millisecond
		s.WriteTimeout = 200 * time.Millisecond
	})
	states := follow(t, url)
	next(t, states)
	time.Sleep(500 * time.Millisecond)
	src.set("a{}", nil, false)
	if st := next(t, states); st.CSS == "" {
		t.Errorf("state = %+v, want the new stylesheet", st)
	}
}

// A page hears the state again when nothing changes, so that it can tell when
// the connection is dead.
func TestLivePulse(t *testing.T) {
	t.Parallel()
	_, src, url := liveServer(t, nil)
	src.set("a{}", nil, false)
	states := follow(t, url)
	if first, again := next(t, states), next(t, states); again != first {
		t.Errorf("without a change, the state went from %+v to %+v", first, again)
	}
}

// Some proxies pass on what the app sends, and never flush.
func TestLiveBehindProxy(t *testing.T) {
	_, src, url := liveServer(t, nil)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, err := http.NewRequestWithContext(r.Context(), "GET", url+r.URL.Path, nil)
		if err != nil {
			t.Error(err)
			return
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		defer res.Body.Close()
		maps.Copy(w.Header(), res.Header)
		io.Copy(w, res.Body) // until the page leaves
	}))
	t.Cleanup(proxy.Close)
	states := follow(t, proxy.URL)
	next(t, states)
	for _, css := range []string{"a{}", "b{}", "c{}"} {
		start := time.Now()
		src.set(css, nil, false)
		if st, want := next(t, states), newSheet(css).file; st.CSS != want {
			t.Errorf("state = %+v, want %s", st, want)
		}
		if d := time.Since(start); d > pulse/2 {
			t.Errorf("the state came after %v", d)
		}
	}
}

// Behind middleware that cannot stream, a page gets the state and an end, and
// connects again.
func TestLiveWithoutStreaming(t *testing.T) {
	s := Live(t.Context(), "/styles/", &testSource{})
	w := httptest.NewRecorder()
	s.ServeHTTP(struct{ http.ResponseWriter }{w}, httptest.NewRequest("GET", "/styles/live", nil))
	if got := w.Body.String(); !strings.Contains(got, "\ndata: {") || !strings.HasSuffix(got, "\n\n") {
		t.Errorf("body = %q", got)
	}
}
