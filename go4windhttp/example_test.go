package go4windhttp_test

import (
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"testing/fstest"

	"github.com/gav4you/go4wind/go4windhttp"
)

// An app that serves its stylesheet, and a page with a link to it. The address
// changes when the stylesheet does, so browsers can keep it for good.
func Example() {
	// In an app, go generate builds this and go:embed takes it in.
	const appCSS = `.p-4{padding:1rem}`

	styles := go4windhttp.New("/styles/", appCSS)
	page := template.Must(template.New("page").Parse(
		`<head>{{.Styles.Tags}}</head><body class="p-4">Hello</body>`))

	mux := http.NewServeMux()
	mux.Handle("GET /styles/", styles)
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) {
		page.Execute(w, map[string]any{"Styles": styles})
	})

	// An app calls http.ListenAndServe(":8080", mux) here.
	for _, address := range []string{"/", styles.Href()} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", address, nil))
		fmt.Println(w.Body)
	}
	// Output:
	// <head><link rel="stylesheet" href="/styles/app.1b0881465984.css"></head><body class="p-4">Hello</body>
	// .p-4{padding:1rem}
}

// An app that has a folder with its files already. One more line serves the
// stylesheet at the address that it has there, so no page has to change.
func ExampleNew() {
	// In an app, go:embed takes these in.
	files := fstest.MapFS{
		"static/logo.svg":   {Data: []byte("<svg/>")},
		"static/output.css": {Data: []byte(".p-4{padding:1rem}")},
	}
	css, _ := fs.ReadFile(files, "static/output.css")

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServerFS(files))
	mux.Handle("GET /static/output.css", go4windhttp.New("/static/", string(css)))

	// A browser gets the stylesheet with the first page. With the next one it
	// asks whether that has changed.
	r := httptest.NewRequest("GET", "/static/output.css", nil)
	for range 2 {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		fmt.Println(w.Code, w.Body)
		r.Header.Set("If-None-Match", w.Header().Get("ETag"))
	}
	// Output:
	// 200 .p-4{padding:1rem}
	// 304
}

// A button with classes of its own, to which a page can give more. Those of the
// page count.
func ExampleStyles_Merge() {
	styles := go4windhttp.New("/styles/", `
		.bg-brand { background-color: #663399 }
		.p-3 { padding: 0.75rem }
		.px-4 { padding-left: 1rem; padding-right: 1rem }
		.py-2 { padding-top: 0.5rem; padding-bottom: 0.5rem }
	`)
	button := template.Must(template.New("button").Parse(
		`<button class="{{.Styles.Merge "px-4 py-2 bg-brand" .Class}}">Send</button>`))
	button.Execute(os.Stdout, map[string]any{"Styles": styles, "Class": "p-3"})
	// Output: <button class="bg-brand p-3">Send</button>
}
