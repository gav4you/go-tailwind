package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// TestStylesheet runs the command in main.go's go:generate line. It must write
// static/app.css byte for byte as Tailwind 3.4.17 itself does with the same
// theme and files (reference/make-mixed-fixtures.cjs).
func TestStylesheet(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`(?m)^//go:generate go (.*) -o static/app.css$`).FindStringSubmatch(string(src))
	if line == nil {
		t.Fatal("no go:generate line")
	}
	cmd := exec.Command("go", strings.Fields(line[1])...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr.String())
	}
	want, err := os.ReadFile("static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("gotw writes another stylesheet than Tailwind:\n%s", got)
	}
}

func TestPage(t *testing.T) {
	h := (&app{orders: []order{{Item: "Lamp", Quantity: 2}}}).routes()
	do := func(method, path, body string, status int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		if rec.Code != status {
			t.Errorf("%s %s %s: %d, want %d", method, path, body, rec.Code, status)
		}
		return rec.Body.String()
	}
	do("POST", "/api/orders", `{"item":"Chair","quantity":4}`, http.StatusCreated)
	do("POST", "/api/orders", `{"item":"","quantity":4}`, http.StatusBadRequest)
	do("POST", "/api/orders", `{"item":"Desk"}`, http.StatusBadRequest)
	page := do("GET", "/", "", http.StatusOK)
	for _, s := range []string{"Lamp", "Chair", `href="/static/app.css"`, `id="new-order"`, "bg-amber-100 text-amber-800"} {
		if !strings.Contains(page, s) {
			t.Errorf("the page lacks %q", s)
		}
	}
	if strings.Contains(page, "Desk") {
		t.Error("the page has an order that was refused")
	}
	css := do("GET", "/static/app.css", "", http.StatusOK)
	for _, s := range []string{".bg-brand-700 {", `.hover\:bg-brand-700:hover {`} {
		if !strings.Contains(css, s) {
			t.Errorf("the stylesheet lacks %s", s)
		}
	}
}
