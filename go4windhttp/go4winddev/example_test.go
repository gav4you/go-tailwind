package go4winddev_test

import (
	"context"
	"html/template"
	"log"
	"net/http"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/go4windhttp/go4winddev"
)

// An app that you work on: open pages show what you save in the stylesheet and in
// the templates.
func Example() {
	styles := go4winddev.New(context.Background(), "/styles/", go4wind.Options{
		Input:  "input.css",
		Minify: true,
	})
	http.Handle("GET /styles/", styles)
	http.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) {
		// Read for each request, because it can have changed. The page has
		// {{.Styles.Tags}} in its head.
		page, err := template.ParseFiles("templates/index.html")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		page.Execute(w, map[string]any{"Styles": styles})
	})
	log.Fatal(http.ListenAndServe("localhost:8080", nil))
}
