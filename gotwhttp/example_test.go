package gotwhttp_test

import (
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"

	"github.com/gav4you/go4wind/gotwhttp"
)

// An app that serves its stylesheet, and a page with a link to it. The address
// changes when the stylesheet does, so browsers can keep it for good.
func Example() {
	// In an app, go generate builds this and go:embed takes it in.
	const appCSS = `.p-4{padding:1rem}`

	styles := gotwhttp.New("/styles/", appCSS)
	page := template.Must(template.New("page").Parse(
		`<head>{{.Styles.Tags}}</head><body class="p-4">Hello</body>`))

	mux := http.NewServeMux()
	mux.Handle("/styles/", styles)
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

// A button with classes of its own, to which a page can give more. Those of the
// page count.
func ExampleStyles_Merge() {
	styles := gotwhttp.New("/styles/", `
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
