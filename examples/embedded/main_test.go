package main

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4windhttp"
)

// TestPage also says when there is a mistake in input.css, before the app starts
// with it.
func TestPage(t *testing.T) {
	css, err := stylesheet()
	if err != nil {
		t.Fatal(err)
	}
	h := handler(go4windhttp.New("/styles/", css))
	get := func(path string) string {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Errorf("GET %s = %d %s", path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	page := get("/")
	if n := strings.Count(page, "</section>"); n != 4 || !strings.Contains(page, "</html>") {
		t.Errorf("the page has %d tides:\n%s", n, page)
	}
	link := regexp.MustCompile(`<link rel="stylesheet" href="(.*?)">`).FindStringSubmatch(page)
	if link == nil {
		t.Fatalf("the page has no stylesheet:\n%s", page)
	}
	styles := get(link[1])
	for _, class := range []string{".min-h-screen{", ".card{", ".bg-sea{"} { // the last two are in templates/parts
		if !strings.Contains(styles, class) {
			t.Errorf("the stylesheet has no %s", class)
		}
	}
}
