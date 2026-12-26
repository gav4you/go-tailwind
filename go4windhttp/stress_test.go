package go4windhttp

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestStress is temporary: a template changes in the moment in which someone sends a form or
// presses a link. How often does that get lost?
func TestStress(t *testing.T) {
	if os.Getenv("LIVE_STRESS") == "" {
		t.Skip()
	}
	program := cmp.Or(os.Getenv("WEBDRIVER"), "chromedriver")
	was := liveJS
	slow, _ := time.ParseDuration(os.Getenv("LIVE_SLOW"))
	for _, variant := range []string{"final"} {
		liveJS = was
		liveFile = "live." + newSheet(liveJS).hash + ".js"
		for _, id := range []string{"send-order", "to-list"} {
			t.Run(variant+", "+id, func(t *testing.T) {
				r := rand.New(rand.NewPCG(uint64(os.Getpid()), 2))
				w := &walk{Rand: r, browser: openBrowser(t, program)}
				a := &w.app
				a.note, a.rand, a.asked = w.note, r, map[string]int{}
				w.styles, w.pages = 1, map[string]string{}
				if err := a.start(w.css(), nil); err != nil {
					t.Fatal(err)
				}
				defer a.stop()
				defer w.browser.close()
				a.change(func() { a.slow = slow })
				if err := w.browser.newTab(); err != nil {
					t.Fatal(err)
				}
				lost, clicked, broken, tries := 0, 0, 0, 0
				path := map[string]string{"send-order": "POST /order", "to-list": "GET /list"}[id]
				for end := time.Now().Add(60 * time.Second); time.Now().Before(end); {
					w.log = nil
					w.steps++
					if err := w.open("/home"); err != nil {
						t.Fatal(err)
					}
					time.Sleep(10 * time.Millisecond)
					a.change(func() { w.sent = a.sent })
					if err := w.settle(); err != nil {
						t.Fatal(err)
					}
					tries++
					var before int
					a.change(func() { before = a.asked[path] })
					d := r.IntN(250 + int(slow.Milliseconds())*30)
					var yes bool
					w.browser.eval("setTimeout(() => document.getElementById(arguments[0]).click(), arguments[1] / 10); return true", &yes, id, d)
					w.newTemplate()
					ok := false
					for start := time.Now(); !ok && time.Since(start) < 1500*time.Millisecond; time.Sleep(2 * time.Millisecond) {
						a.change(func() { ok = a.asked[path] > before })
						if time.Since(start) > 250*time.Millisecond+4*slow {
							w.mu.Lock()
							isClicked := strings.Contains(strings.Join(w.log, "\n"), "/event click")
							w.mu.Unlock()
							if !isClicked {
								break
							}
						}
					}
					time.Sleep(20 * time.Millisecond)
					w.mu.Lock()
					all := strings.Join(w.log, "\n")
					w.mu.Unlock()
					if tries < 2 {
						t.Logf("ok: %v, %v:\n%s", ok, d, all)
					}
					if strings.Contains(all, "/event click") {
						clicked++
					}
					if !ok {
						lost++
						if strings.Contains(all, "/event click") {
							broken++
						}
						if broken < 6 && strings.Contains(all, "/event click") {
							t.Logf("lost, %v:\n%s", d, strings.Join(w.log, "\n"))
						}
					}
				}
				t.Logf("%s, %s: %d tries, %d clicks, %d of them got lost", variant, id, tries, clicked, broken)
			})
		}
	}
}

// TestFirstPaint is temporary: when does the script run in a page that never ends?
func TestFirstPaint(t *testing.T) {
	if os.Getenv("LIVE_STRESS") == "" {
		t.Skip()
	}
	program := cmp.Or(os.Getenv("WEBDRIVER"), "chromedriver")
	src := &testSource{changes: make(chan bool), told: make(chan struct{})}
	styles := Live(t.Context(), "/styles/", src)
	src.set("p{color:red}", nil, false)
	mux := http.NewServeMux()
	mux.Handle("GET /styles/", styles)
	mux.HandleFunc("GET /page", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.FormValue("n"))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, "<!DOCTYPE html><title>Page</title>%s\n<p id=what>%s</p>\n", styles.Tags(), strings.Repeat("a b ", n/4))
		http.NewResponseController(w).Flush()
		<-r.Context().Done()
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	b := openBrowser(t, program)
	defer b.close()
	for _, n := range []int{0, 40, 200, 392, 408, 600, 1000} {
		if err := b.newTab(); err != nil {
			t.Fatal(err)
		}
		if err := b.do("POST", "/url", map[string]any{"url": fmt.Sprintf("%s/page?n=%d", server.URL, n)}, nil); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		var runs bool
		for !runs && time.Since(start) < 4*time.Second {
			time.Sleep(20 * time.Millisecond)
			b.eval("const s = document.querySelector('script[src*=live]'); return !!s && !!window[s.src]", &runs)
		}
		var state string
		b.eval("return document.readyState + ' ' + performance.getEntriesByType('paint').map((e) => e.name + ' ' + e.startTime.toFixed()).join()", &state)
		t.Logf("%d characters: the script runs: %v, after %v, %s", n, runs, time.Since(start).Round(time.Millisecond), state)
	}
}
