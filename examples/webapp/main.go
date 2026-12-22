// Command webapp is a small Go web app styled with gotw.
//
//	go run .         serves the stylesheet that is built into the binary
//	go run . -dev    rebuilds it, and updates open pages, as you edit
//	                 templates/ and input.css
//
// After an edit, go generate puts the new stylesheet into app.css for the
// next go build. The test fails when that was forgotten.
package main

import (
	"context"
	"embed"
	"flag"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"

	"github.com/gav4you/go-tailwind/gotw"
	"github.com/gav4you/go-tailwind/gotwhttp"
	"github.com/gav4you/go-tailwind/gotwhttp/gotwdev"
)

//go:generate go run ../../cmd/gotw -c ../../testdata/default-resolved-config.json -content templates/*.html -i input.css -pipeline next -o app.css

// styleOptions are what go generate builds app.css with.
var styleOptions = gotw.Options{
	ConfigPath: "../../testdata/default-resolved-config.json",
	Content:    []string{"templates/*.html"},
	Input:      "input.css",
	Pipeline:   gotw.Next,
}

//go:embed app.css
var appCSS string

//go:embed templates
var templates embed.FS

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	dev := flag.Bool("dev", false, "use the files on disk and follow their changes")
	flag.Parse()

	var styles *gotwhttp.Styles
	var files fs.FS
	if *dev {
		styles = gotwdev.New(context.Background(), "/styles/", styleOptions)
		files = os.DirFS(".")
	} else {
		styles = gotwhttp.New("/styles/", appCSS)
		files = templates
	}
	log.Printf("listening on http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, handler(styles, files)))
}

func handler(styles *gotwhttp.Styles, files fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/styles/", styles)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		// Parsed for each request, so that development shows every edit.
		page, err := template.ParseFS(files, "templates/index.html")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		page.Execute(w, map[string]any{
			"Styles": styles,
			"Guests": []struct{ Name, Note string }{
				{"Ada", "Lovely place. The engine in the hall kept me up."},
				{"Grace", "Found a moth in the relay. Kept it."},
			},
		})
	})
	return mux
}
