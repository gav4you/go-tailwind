package main

import (
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/go4windhttp"
)

// TestStylesheet fails when app.css is out of date. Then run go generate.
func TestStylesheet(t *testing.T) {
	res, err := go4wind.Diff(styleOptions, "app.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
}

func TestPage(t *testing.T) {
	h := handler(go4windhttp.New("/styles/", appCSS), templates)
	get := func(path string) string {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Errorf("GET %s = %d %s", path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	link := regexp.MustCompile(`<link rel="stylesheet" href="(.*?)">`).FindStringSubmatch(get("/"))
	if link == nil {
		t.Fatal("the page has no stylesheet")
	}
	if get(link[1]) != appCSS {
		t.Errorf("GET %s is not app.css", link[1])
	}
}
