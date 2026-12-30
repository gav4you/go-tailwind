package go4windhttp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestLiveInBrowser goes through the pages of an app in development in a real browser, while
// the app changes, and looks whether the page is up to date after each step, or says why it
// can't be. The steps are random: someone presses a link, sends a form or goes back, a template
// changes, the stylesheet doesn't build, the app restarts. In half of the apps htmx or Turbo
// puts the next page into the open one. Before that it opens pages that are too wide for a phone,
// and does what they say about it (wide_test.go).
//
// It runs only with a seed for the steps in LIVE_SEED, and with the packages of reference/.
// reference/fuzz/hunt.mjs has it run every night. WEBDRIVER names the program that drives the
// browser, such as chromedriver (which it takes without that), geckodriver, msedgedriver,
// safaridriver or WebKitWebDriver, and BROWSER the browser, if that is in an unusual place.
func TestLiveInBrowser(t *testing.T) {
	seed, err := strconv.ParseUint(os.Getenv("LIVE_SEED"), 10, 64)
	if err != nil {
		t.Skip("there is no seed in LIVE_SEED")
	}
	program := cmp.Or(os.Getenv("WEBDRIVER"), "chromedriver")
	t.Run("wide pages", func(t *testing.T) { testWidePages(t, program, seed) })
	for _, name := range boosts {
		if _, err := os.Stat(boostFile(name)); err != nil {
			t.Fatalf("%v. Run npm ci in reference/ first", err)
		}
	}
	walks, windows := 40, 4
	if isSafari(program) {
		walks, windows = 20, 1 // it has only one at a time
	}
	numbers := make(chan int, walks)
	if one, err := strconv.Atoi(os.Getenv("LIVE_WALK")); err == nil {
		windows = 1
		numbers <- one
	} else {
		for i := range walks {
			numbers <- i
		}
	}
	close(numbers)
	var mu sync.Mutex
	steps, wrong := 0, 0
	var slowest time.Duration
	t.Run("walks", func(t *testing.T) {
		for range windows {
			t.Run("", func(t *testing.T) {
				t.Parallel()
				b := openBrowser(t, program)
				defer func() { b.close() }()
				for i := range numbers {
					w := &walk{Rand: rand.New(rand.NewPCG(seed, uint64(i))), browser: b}
					err := w.run()
					if errors.Is(err, context.DeadlineExceeded) {
						// Safari's driver stops answering now and then. If the page is the
						// reason, it does so again.
						t.Logf("walk %d again, because the driver stopped answering:\n%s", i, strings.Join(w.log[max(0, len(w.log)-9):], "\n"))
						b.close()
						b = openBrowser(t, program)
						w = &walk{Rand: rand.New(rand.NewPCG(seed, uint64(i))), browser: b}
						err = w.run()
					}
					mu.Lock()
					steps += w.steps
					slowest = max(slowest, w.slowest)
					if err != nil {
						wrong++
						t.Errorf("LIVE_SEED=%d LIVE_WALK=%d: %v\n%s", seed, i, err, strings.Join(w.log, "\n"))
					} else if os.Getenv("LIVE_WALK") != "" {
						t.Log(strings.Join(w.log, "\n"))
					}
					mu.Unlock()
				}
			})
		}
	})
	t.Logf("%d compared, %d wrong, the slowest took %v", steps, wrong, slowest)
}

// ---- the app ----

// devApp is a small app in development.
type devApp struct {
	addr string
	note func(format string, args ...any)
	stop func()

	mu     sync.Mutex
	rand   *rand.Rand
	src    *testSource
	styles *Styles

	version int            // of its templates
	broken  bool           // a template has an error
	slow    time.Duration  // how long it takes for a page
	cache   string         // what its pages say about caches
	flaky   int            // so many times of a hundred the network fails when live.js asks for a page
	failed  int            // so many times it did so one after the other
	sent    int            // how many forms came
	open    int            // so many of them have no answer yet
	asked   map[string]int // how often a browser asked for a page, by the request, such as GET /list
	checked int            // how often live.js did

	inParts   bool   // a page takes that long twice, and the first part comes in between
	isEndless bool   // its pages never end, as one with a log
	boost     string // the script of htmx or Turbo, which puts the next page into the open one, or ""
	isBare    bool   // its pages have no tag <head>
	isPlain   bool   // forms don't go through that script
}

// boosts are such scripts, in reference/node_modules.
var boosts = []string{
	"htmx-1/dist/htmx.min.js",
	"htmx.org/dist/htmx.min.js",
	"htmx-4/dist/htmx.min.js",
	"@hotwired/turbo/dist/turbo.es2017-umd.js",
}

func boostFile(name string) string {
	return filepath.Join("..", "reference", "node_modules", filepath.FromSlash(name))
}

// start starts the app. Each run has a Live of its own, as after a restart.
func (a *devApp) start(css string, failure error) error {
	l, err := net.Listen("tcp", cmp.Or(a.addr, "127.0.0.1:0"))
	for start := time.Now(); err != nil; l, err = net.Listen("tcp", a.addr) {
		if time.Since(start) > 5*time.Second {
			return err
		}
		time.Sleep(10 * time.Millisecond) // the system has not let go of it yet
	}
	a.addr = l.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	src := &testSource{changes: make(chan bool), told: make(chan struct{})}
	styles := Live(ctx, "/styles/", src)
	src.set(css, failure, false)
	mux := http.NewServeMux()
	mux.Handle("/styles/", styles)
	mux.HandleFunc("/", a.page)
	srv := &http.Server{Handler: mux}
	a.change(func() { a.src, a.styles = src, styles })
	a.stop = func() { srv.Close(); cancel() }
	go srv.Serve(l)
	return nil
}

// change changes something in the app, or looks at it.
func (a *devApp) change(f func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f()
}

// requests returns how many pages the app has made.
func (a *devApp) requests() (n int) {
	a.change(func() {
		n = a.checked
		for _, times := range a.asked {
			n += times
		}
	})
	return n
}

func (a *devApp) page(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/favicon.ico":
		http.NotFound(w, r)
		return
	case "/boost.js":
		http.ServeFile(w, r, boostFile(a.boost))
		return
	}
	// live.js looks at what the page is now.
	isScript := r.Header.Get("Accept") == "text/html" && r.Header.Get("HX-Request") == ""
	a.mu.Lock()
	version, broken, slow, cache, tags := a.version, a.broken, a.slow, a.cache, a.styles.Tags()
	fails := false
	if isScript {
		a.checked++
		if fails = a.failed < 2 && a.rand.IntN(100) < a.flaky; fails {
			a.failed++
		} else {
			a.failed = 0
		}
	} else {
		a.asked[r.Method+" "+r.URL.Path]++
	}
	if r.Method == "POST" {
		a.sent++
		a.open++
	}
	a.mu.Unlock()
	switch {
	case fails:
		a.note("    live.js: %s, but the network fails", r.URL.Path)
		panic(http.ErrAbortHandler)
	case isScript:
		a.note("    live.js: %s", r.URL.Path)
	default:
		a.note("    %s %s", r.Method, r.URL.Path)
	}
	time.Sleep(slow)
	if r.Method == "POST" {
		a.change(func() { a.open-- })
	}
	switch {
	case r.URL.Path == "/save" && r.Method == "POST":
		http.Redirect(w, r, "/list", http.StatusSeeOther)
		return
	case broken || r.URL.Path == "/fail":
		http.Error(w, "the template has an error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if cache != "" {
		w.Header().Set("Cache-Control", cache)
	}
	if r.URL.Path == "/invalid" || r.Method == "POST" && strings.Contains(a.boost, "turbo") { // it ignores others
		w.WriteHeader(http.StatusUnprocessableEntity)
	}
	start, body, plain := "<html><head>", "</head><body>", ""
	if a.boost != "" {
		tags = `<script src="/boost.js" defer></script>` + tags
		body = `</head><body hx-boost="true">`
		if a.isBare {
			start, body = "", `<body hx-boost="true">`
		}
		if a.isPlain {
			plain = ` hx-boost="false" data-turbo="false"`
		}
	}
	fmt.Fprintf(w, "<!DOCTYPE html>%s<title>%s</title>%s%s\n", start, r.URL.Path, tags, body)
	fmt.Fprintf(w, "<p id=\"what\">%s %s</p><p id=\"version\">%d</p><p id=\"styles\">styles</p>\n", r.Method, r.URL.Path, version)
	// With this, the message at the bottom of the window is in front of some buttons. And Safari
	// shows a page that is still coming only when it has some text.
	fmt.Fprintf(w, "<p>%s</p>\n", strings.Repeat("Some text of the page. ", 20))
	for _, name := range []string{"home", "list", "order"} {
		fmt.Fprintf(w, "<a id=\"to-%[1]s\" href=\"/%[1]s\">%[1]s</a>\n", name)
	}
	for _, name := range []string{"order", "invalid", "save", "fail"} {
		fmt.Fprintf(w, "<form method=\"post\" action=\"/%[1]s\"%[2]s><button id=\"send-%[1]s\">%[1]s</button></form>\n", name, plain)
	}
	if a.inParts {
		http.NewResponseController(w).Flush()
		time.Sleep(slow)
	}
	fmt.Fprint(w, `<form action="/search"><input name="q" value="1"><button id="to-search">search</button></form><a id="to-top" href="#what">top</a>`)
	if a.isEndless {
		http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}
}

// ---- walking ----

// A walk is a number of steps in one tab.
type walk struct {
	*rand.Rand
	browser *driver
	app     devApp
	styles  int   // the version of the stylesheet
	failure error // of the last build
	hidden  bool  // the window is

	sent    int               // how many forms the user sent
	again   int               // so many can come once more, because the app ended before it answered them
	ordered time.Time         // when that was the last one for /order, which is also the address of a link
	want    string            // the request that has to have made the page, "an error" for one without the script, or "" if that isn't known
	isBusy  bool              // the browser can still be on the way to another page
	gone    int               // the step that led to another page, if the one before must no longer show
	leaving string            // the entry of the history to which it goes back or forward, or ""
	maybe   bool              // or to another one
	pages   map[string]string // the requests that made the pages in the history, by the key of the entry
	mayFail bool              // the browser can have asked for the page while the app was broken or gone
	mayMiss bool              // with htmx or Turbo: a page that the script asks for can be missing, because the app ended or someone went back
	clicked time.Time         // when the last click was
	failed  bool              // it got nothing from the app before

	steps   int
	slowest time.Duration // the longest time until a page was up to date
	mu      sync.Mutex
	log     []string
}

func (w *walk) note(format string, args ...any) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.log = append(w.log, fmt.Sprintf("%6d ms  ", time.Now().UnixMilli()%1e6)+fmt.Sprintf(format, args...))
}

func (w *walk) pick(of ...string) string { return of[w.IntN(len(of))] }

func (w *walk) run() error {
	a := &w.app
	a.note, a.rand, a.asked = w.note, rand.New(rand.NewPCG(w.Uint64(), 0)), map[string]int{}
	a.cache = w.pick("", "", "no-cache", "no-store", "max-age=60")
	a.flaky = w.IntN(3) / 2 * 30
	a.inParts = w.IntN(4) == 0
	if w.IntN(2) == 0 {
		a.boost, a.isBare, a.isPlain = w.pick(boosts...), w.IntN(4) == 0, w.IntN(2) == 0
		if a.cache == "max-age=60" {
			a.cache = "" // then it can put an old page into this one, and live.js can't know
		}
	} else {
		a.isEndless = w.IntN(4) == 0
	}
	w.styles, w.pages = 1, map[string]string{}
	w.note("caches: %q, the network fails %d times of 100, pages in parts: %v, without end: %v", a.cache, a.flaky, a.inParts, a.isEndless)
	w.note("script: %q, no <head>: %v, plain forms: %v", a.boost, a.isBare, a.isPlain)
	if err := a.start(w.css(), nil); err != nil {
		return err
	}
	defer func() { a.stop() }()
	if err := w.browser.newTab(); err != nil {
		return err
	}
	if err := w.open("/home"); err != nil {
		return err
	}
	// A page can't follow if the app ends before the browser has live.js for the first time.
	if err := w.settle(); err != nil {
		return err
	}
	w.browser.limit = 20 * time.Second
	for range 5 + w.IntN(30) {
		w.steps++
		if err := w.step(); err != nil {
			return err
		}
		w.isBusy = true
		// Sometimes the next one comes before the page can follow. But a driver can't go back
		// or forward and do something else in the page.
		if w.leaving != "" || w.IntN(4) > 0 {
			if err := w.settle(); err != nil {
				return err
			}
		}
	}
	if err := w.settle(); err != nil {
		return err
	}
	// Nothing more happens then, also once the app has said its state again. But after a restart
	// the page can look right before live.js knows of it, and that waits a second after a click.
	rest := max(pulse/2, time.Until(w.clicked.Add(pulse))) + 4*a.slow
	if a.boost != "" || a.isEndless {
		rest += pulse // if this page is not the one that could not load again, or live.js waits for its end
	}
	a.change(func() {
		if a.flaky > 0 {
			rest += pulse
		}
		a.flaky = 0
	})
	time.Sleep(rest)
	before := a.requests()
	time.Sleep(pulse + pulse/4)
	if err := w.settle(); err != nil {
		return fmt.Errorf("later: %w", err)
	}
	if n := a.requests() - before; n > 0 {
		return fmt.Errorf("nothing changed, but there were %d more requests for pages", n)
	}
	return nil
}

// css returns the stylesheet. The z-index of a text says which version it is.
func (w *walk) css() string { return fmt.Sprintf("#styles{position:relative;z-index:%d}", w.styles) }

// step does one thing, as the user or in the app.
func (w *walk) step() error {
	a := &w.app
	switch n := w.IntN(100); {
	case n < 20:
		name := w.pick("home", "list", "order", "search")
		if name == "order" {
			// live.js takes what comes from there within three seconds for the answer to a form.
			time.Sleep(time.Until(w.ordered.Add(3 * time.Second)))
		}
		return w.press("to-"+name, "GET", "/"+name, "GET /"+name)
	case n < 35:
		name := w.pick("order", "invalid", "save", "fail")
		want := "POST /" + name
		switch name {
		case "save":
			want = "GET /list"
		case "fail":
			want = "an error"
		case "order":
			w.ordered = time.Now()
		}
		return w.press("send-"+name, "POST", "/"+name, want)
	case n < 38:
		w.note("press to-top") // this stays in the page
		w.clicked = time.Now()
		if err := w.browser.click("#to-top"); err != nil {
			w.note("  %.60v", err)
		}
	case n < 44:
		return w.move("back")
	case n < 49:
		return w.move("forward")
	case n < 52:
		if err := w.settle(); err != nil {
			return err
		}
		return w.open("/" + w.pick("home", "list"))
	case n < 68:
		w.newTemplate()
	case n < 76:
		w.styles++
		w.failure = nil
		w.note("styles %d", w.styles)
		a.src.set(w.css(), nil, false)
	case n < 82:
		w.failure = nil
		if w.IntN(2) == 0 {
			w.failure = errors.New("no such class")
		}
		w.note("build: %v", w.failure)
		a.src.set(w.css(), w.failure, false)
	case n < 87:
		a.change(func() { a.broken = !a.broken })
		w.mayFail = true
		w.note("template with an error: %v", a.broken)
		a.src.set(w.css(), w.failure, true)
	case n < 91:
		w.note("the app ends")
		a.change(func() { w.again = a.open })
		a.stop()
		w.mayFail, w.mayMiss = true, true
		time.Sleep(time.Duration(w.IntN(2)*w.IntN(800)) * time.Millisecond)
		a.change(func() { a.version += w.IntN(2) })
		w.note("the app starts, template %d", a.version)
		return a.start(w.css(), w.failure)
	case n < 94:
		w.hidden = !w.hidden
		w.note("hidden: %v", w.hidden)
		return w.browser.hide(w.hidden)
	case n < 97:
		a.change(func() { a.slow = time.Duration(w.IntN(2)*w.IntN(400)) * time.Millisecond })
		w.note("a page takes %v", a.slow)
	default:
		d := time.Duration(w.IntN(1200)) * time.Millisecond
		w.note("wait %v", d)
		time.Sleep(d)
	}
	return nil
}

func (w *walk) newTemplate() {
	a := &w.app
	a.change(func() { a.version++ })
	w.styles += w.IntN(2)
	w.note("template %d, styles %d", a.version, w.styles)
	a.src.set(w.css(), w.failure, true)
}

// open opens a page, as with the browser's address bar, or loads it again if it is that one.
func (w *walk) open(path string) error {
	var is string
	err := w.browser.eval("return location.pathname", &is)
	w.want, w.leaving = "GET "+path, ""
	command, in := "/url", map[string]any{"url": "http://" + w.app.addr + path}
	if err == nil && is == path {
		if w.app.boost != "" {
			// If htmx or Turbo adds an entry to the history in the moment in which the page loads
			// again, Chrome and the page have two opinions on which one it is.
			time.Sleep(w.app.slow + pulse/5)
		}
		command, in = "/refresh", map[string]any{}
		w.note("load %s again", path)
	} else {
		w.note("open %s", path)
	}
	_, err = w.asks("GET "+path, func() error { return w.browser.do("POST", command, in, nil) })
	w.gone = w.steps
	return err
}

// press presses a link or a button, with which the browser asks for that path. want is what it
// shows then.
func (w *walk) press(id, method, path, want string) error {
	w.note("press %s", id)
	for start := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		var page struct {
			HasOne, IsDone, IsError bool
			Path, Entry             string
		}
		err := w.browser.eval("return { HasOne: !!document.getElementById(arguments[0]),"+
			" IsDone: document.readyState == 'complete', IsError: "+isError+","+
			" Path: location.pathname, Entry: window.navigation?.currentEntry?.key ?? '' }", &page, id)
		if err == nil && !page.HasOne && (page.IsDone || page.IsError || w.app.isEndless && time.Since(start) > time.Second) {
			w.failed = w.failed || page.IsError
			return w.open("/home")
		}
		if err == nil {
			// The next page can take its place. In Firefox the answer to a form also does so when
			// this one has not loaded completely.
			if page.Path == path || !page.IsDone {
				delete(w.pages, page.Entry)
			}
			w.want, w.leaving, w.clicked = "", "", time.Now()
			var isAsked bool
			if isAsked, err = w.asks(method+" "+path, func() error { return w.browser.click("#" + id) }); isAsked {
				w.want, w.gone = want, w.steps // nothing else may take its place now
			}
			if err != nil && strings.Contains(err.Error(), "click intercepted") {
				w.note("  close the message in front of it")
				w.browser.click("[role=alert] button")
			}
		}
		if err == nil {
			break
		}
		if time.Since(start) > 5*time.Second {
			return err
		}
		w.note("  %.60v", err) // the page loads again in this moment
	}
	if method == "POST" {
		w.sent++
	}
	return nil
}

// asks takes a step that leads to that request, and returns whether the browser sent it. It
// doesn't if it has the page, is busy with another one, or changes the page in that moment.
func (w *walk) asks(request string, step func() error) (bool, error) {
	times := func() (n int) {
		w.app.change(func() { n = w.app.asked[request] })
		return n
	}
	before := times()
	var ok bool
	w.browser.eval("window.walk = arguments[0]; return true", &ok, w.steps)
	if err := step(); err != nil {
		return false, err
	}
	limit := time.Second / 2
	if w.hidden {
		limit = 2 * time.Second // Safari takes its time in a window that is hidden
	}
	for start := time.Now(); time.Since(start) < limit; time.Sleep(time.Millisecond) {
		if times() > before {
			return true, nil
		}
	}
	w.note("  the browser did not send %s", request)
	return false, nil
}

// move goes back or forward, if there is something. A template can change just then.
func (w *walk) move(where string) error {
	var entry string
	// In Safari, a page that took the place of another one can be there twice, with the same key
	err := w.browser.eval("const all = window.navigation?.entries() ?? [], now = window.navigation?.currentEntry;"+
		" const way = arguments[0] == 'back' ? all.slice(0, now?.index).reverse() : all.slice(now?.index + 1);"+
		" return way.find((entry) => entry.key != now.key)?.key ?? ''", &entry, where)
	if err != nil || entry == "" {
		return nil
	}
	w.note("%s", where)
	w.want, w.leaving, w.gone, w.mayMiss = "", entry, 0, true // the page before is where it can go to
	// Firefox can also have it twice with two keys, such as after a link to the page itself. And
	// an error has another entry once the browser has got the page.
	w.maybe = w.isBusy || !w.browser.isChromium || w.failed
	if err := w.browser.do("POST", "/"+where, map[string]any{}, nil); err != nil {
		w.note("  %.60v", err) // the driver waited for something else, as when the page loads again just then
		w.leaving = ""
	}
	if w.IntN(3) == 0 {
		w.newTemplate()
	}
	return nil
}

// isError is a condition in a script: the browser shows a page of its own.
const isError = "/^(about:neterror|chrome-error:)/.test(document.documentURI)"

// shown is what the browser shows.
type shown struct {
	Address string
	What    string // the request that made the page
	Version string // of its template
	Styles  string // the version of the stylesheet
	Notice  string
	Text    string
	IsLive  bool // the script has run
	IsDone  bool
	Age     float64 // in milliseconds
	IsError bool
	Hidden  bool
	Entry   string // which one it is in the history of the tab
	Step    int    // the last one that led away from it
}

const look = `
	const text = (id) => document.getElementById(id)?.textContent ?? '';
	const styles = document.getElementById('styles');
	return {
		Address: location.href,
		What: text('what'),
		Version: text('version'),
		Styles: styles ? getComputedStyle(styles).zIndex : '',
		Notice: document.querySelector('[role=alert]')?.textContent ?? '',
		Text: document.body?.textContent.trim().slice(0, 60) ?? '',
		IsLive: !!window[document.querySelector('script[data-page]')?.src],
		IsDone: document.readyState == 'complete',
		Age: performance.now(),
		IsError: ` + isError + `,
		Hidden: document.hidden,
		Entry: window.navigation?.currentEntry?.key ?? '',
		Step: window.walk ?? 0,
	};`

// settle waits until the browser shows what it has to.
func (w *walk) settle() error {
	a := &w.app
	var s shown
	var why string
	start, limit := time.Now(), 8*time.Second
	if w.steps == 0 {
		limit = time.Minute // the browser is still starting
	}
	for ; ; time.Sleep(20 * time.Millisecond) {
		s = shown{}
		err := w.browser.eval(look, &s)
		if err == nil {
			if why = w.isWrong(s, time.Since(start)); why == "" {
				break
			}
		}
		if time.Since(start) < limit {
			continue
		}
		if err != nil {
			return err
		}
		return fmt.Errorf("%s: %+v; it has to be %q, template %d, styles %d, build: %v, template with an error: %v, %d forms",
			why, s, w.want, a.version, w.styles, w.failure, a.broken, w.sent)
	}
	w.note("  after %v: %s, template %s, styles %s, %.50q", time.Since(start).Round(time.Millisecond), cmp.Or(s.What, fmt.Sprintf("%.50q", s.Text)), s.Version, s.Styles, s.Notice)
	if a.flaky == 0 && !a.isEndless && w.steps > 0 {
		w.slowest = max(w.slowest, time.Since(start)-8*a.slow)
	}
	w.want, w.gone, w.leaving, w.isBusy, w.mayFail = "an error", 0, "", false, a.broken
	if s.IsLive {
		w.want = s.What
	}
	w.failed = w.failed || s.IsError
	if s.Entry != "" && !w.isInPlaceOfAnswer(s) {
		w.pages[s.Entry] = w.want
	}
	a.change(func() {
		w.again = max(0, w.again-max(0, a.sent-w.sent))
		w.sent = a.sent
	})
	return nil
}

// isInPlaceOfAnswer returns whether the page at that address answers a form, and another one shows:
// htmx leaves the page before in its place when it can't get the answer once more.
func (w *walk) isInPlaceOfAnswer(s shown) bool {
	address, err := url.Parse(s.Address)
	return err == nil && w.app.boost != "" && strings.HasPrefix(w.pages[s.Entry], "POST ") && s.What != "GET "+address.Path
}

// isWrong says what is wrong with what the browser shows, or "".
func (w *walk) isWrong(s shown, waited time.Duration) string {
	a := &w.app
	a.mu.Lock()
	defer a.mu.Unlock()
	was, want, gone, leaving := w.pages[cmp.Or(s.Entry, w.leaving)], w.want, w.gone, w.leaving
	if a.boost != "" {
		want, gone, leaving = "", 0, "" // which page that script shows, and when, is its own business
	}
	switch {
	// A browser sends a form once more if the connection ends before it hears anything. Firefox
	// does so also when someone goes back to it.
	case a.sent > w.sent+w.again && !w.mayFail && !(w.failed && leaving != ""):
		return "the app got more forms than the user sent"
	case a.sent < w.sent && waited < time.Second: // it can also take two quick clicks for one
		return "a form is still on the way"
	case gone != 0 && s.Step == gone:
		return "this is still the page before"
	case s.IsError && (w.mayFail || a.boost != "" && w.mayMiss || w.want == "an error" ||
		leaving != "" && (w.maybe || was == "" || strings.HasPrefix(was, "POST"))):
		return "" // the app is gone, or the browser would have to send a form again and asks first
	case !s.IsDone && !s.IsLive && (w.mayFail || w.want == "an error") && s.Age > 2000:
		return "" // the page broke off when the app ended, before the script could run
	case s.Text == "" && s.IsLive && w.mayFail && strings.Contains(s.Notice, "This page answers a form"):
		return "" // it broke off after that, and to load it again would send the form once more
	case !s.IsDone && !(a.isEndless && s.IsLive) || s.Text == "":
		return "the page is still loading"
	case leaving != "" && s.Entry != leaving && !(w.maybe && waited > 3*time.Second):
		return "the browser did not go there"
	case !s.IsLive && (want == "" || want == "an error" || w.mayFail):
		return ""
	case want != "" && s.What != want:
		return "this is another page"
	case leaving != "" && was != "" && was != "an error" && s.What != was:
		return "the page was " + was
	case s.Hidden:
		return "" // it follows when it shows again
	}
	isNew := s.Version == strconv.Itoa(a.version)
	isAnswer := strings.HasPrefix(s.What, "POST ") || w.isInPlaceOfAnswer(s)
	says := func(text string) bool { return strings.Contains(s.Notice, text) }
	switch {
	case a.broken && (says("the app now answers") || w.failure != nil && says(w.failure.Error())):
		return ""
	case w.failure != nil && !says(w.failure.Error()):
		return "the page does not say that the stylesheet did not build"
	case w.failure == nil && says("did not build"):
		return "the page says that the stylesheet did not build"
	case !isNew && !isAnswer:
		return "the page is old"
	case !isNew && w.failure == nil && !says("This page answers a form"):
		return "the page is old, and does not say so"
	case isNew && !isAnswer && !a.broken && w.failure == nil && s.Notice != "":
		return "the page says something although it is up to date"
	case s.Styles != strconv.Itoa(w.styles):
		return "the styles are old"
	}
	return ""
}

// ---- the browser ----

// A driver is a session with a browser, through a program that speaks the WebDriver protocol.
type driver struct {
	url        string
	isChromium bool
	vendor     string        // goog or ms, in the addresses of what only Chrome and Edge can
	limit      time.Duration // for an answer
	hangs      bool          // it gave none
	close      func()
}

func isSafari(program string) bool { return strings.Contains(filepath.Base(program), "safari") }

func openBrowser(t *testing.T, program string) *driver {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	_, port, _ := net.SplitHostPort(addr)
	cmd := exec.Command(program, "--port="+port)
	if err := cmd.Start(); err != nil {
		t.Fatalf("%v. WEBDRIVER can name another driver", err)
	}
	// On a computer that is busy, a browser can take a minute to start.
	d := &driver{url: "http://" + addr, isChromium: true, limit: 2 * time.Minute}
	d.close = func() {
		if !d.hangs {
			d.do("DELETE", "", nil, nil)
			d.url = "http://" + addr
			d.do("GET", "/shutdown", nil, nil) // npm has a script that starts it, and to end only that is not enough
		}
		cmd.Process.Kill()
		cmd.Wait()
	}
	for start := time.Now(); d.do("GET", "/status", nil, nil) != nil; time.Sleep(50 * time.Millisecond) {
		if time.Since(start) > 30*time.Second {
			t.Fatalf("%s does not start", program)
		}
	}

	want := map[string]any{"pageLoadStrategy": "none"}
	options, args := "goog:chromeOptions", []string{"--headless=new", "--no-first-run", "--disable-gpu"}
	switch name := filepath.Base(program); {
	case strings.Contains(name, "edge"):
		options = "ms:edgeOptions"
	case strings.Contains(name, "gecko"):
		options, args, d.isChromium = "moz:firefoxOptions", []string{"-headless"}, false
	case isSafari(name):
		options, d.isChromium = "", false
	case strings.Contains(name, "WebKit"): // Safari's engine, on Linux
		options, args, d.isChromium = "webkitgtk:browserOptions", []string{"--automation"}, false
	}
	if options != "" {
		if d.isChromium && os.Getuid() == 0 {
			args = append(args, "--no-sandbox")
		}
		browser := map[string]any{"args": args}
		if name := os.Getenv("BROWSER"); name != "" {
			browser["binary"] = name
		}
		want[options] = browser
		d.vendor, _, _ = strings.Cut(options, ":")
	}
	var session struct{ SessionID string }
	start := func() error {
		return d.do("POST", "/session", map[string]any{"capabilities": map[string]any{"alwaysMatch": want}}, &session)
	}
	err = start()
	if err != nil && isSafari(program) && os.Getenv("CI") != "" {
		// It still belongs to a session that did not end well. On a Mac that someone uses, Safari
		// is theirs, and they have to end it themselves.
		for _, signal := range []string{"-TERM", "-KILL"} {
			exec.Command("pkill", signal, "-x", "Safari").Run()
			time.Sleep(3 * time.Second)
		}
		err = start()
	}
	if err != nil {
		t.Fatal(err)
	}
	d.url += "/session/" + session.SessionID
	if err := d.do("POST", "/timeouts", map[string]any{"pageLoad": 2000}, nil); err != nil {
		t.Fatal(err)
	}
	return d
}

// do sends a command to the driver. It reads the answer into out, if that is not nil.
func (d *driver) do(method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	ctx, cancel := context.WithTimeout(context.Background(), d.limit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, d.url+path, body)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		d.hangs = d.hangs || errors.Is(err, context.DeadlineExceeded)
		return err
	}
	defer res.Body.Close()
	var answer struct{ Value json.RawMessage }
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		var e struct{ Error, Message string }
		json.Unmarshal(answer.Value, &e)
		return fmt.Errorf("%s: %.300s", e.Error, e.Message)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(answer.Value, out)
}

// eval runs a script in the page.
func (d *driver) eval(script string, out any, args ...any) error {
	return d.do("POST", "/execute/sync", map[string]any{"script": script, "args": append([]any{}, args...)}, out)
}

// devTools calls one of the functions that the developer tools of Chrome and Edge have.
func (d *driver) devTools(name string, params map[string]any) error {
	if params == nil {
		params = map[string]any{}
	}
	return d.do("POST", "/"+d.vendor+"/cdp/execute", map[string]any{"cmd": name, "params": params}, nil)
}

// click clicks on an element.
func (d *driver) click(selector string) error {
	var element map[string]string
	if err := d.do("POST", "/element", map[string]any{"using": "css selector", "value": selector}, &element); err != nil {
		return err
	}
	for _, id := range element {
		return d.do("POST", "/element/"+id+"/click", map[string]any{}, nil)
	}
	return errors.New("the driver found nothing")
}

// newTab opens a new tab in place of the one before.
func (d *driver) newTab() error {
	var tab struct{ Handle string }
	if err := d.do("POST", "/window/new", map[string]any{"type": "tab"}, &tab); err != nil {
		return err
	}
	if err := d.do("DELETE", "/window", nil, nil); err != nil {
		return err
	}
	return d.do("POST", "/window", map[string]any{"handle": tab.Handle}, nil)
}

// hide hides the window, or shows it again.
func (d *driver) hide(hidden bool) error {
	if hidden {
		return d.do("POST", "/window/minimize", map[string]any{}, nil)
	}
	return d.do("POST", "/window/rect", map[string]any{"width": 900, "height": 700}, nil)
}
