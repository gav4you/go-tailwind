// Command embedded is a small Go web app that builds its stylesheet when it
// starts, from the templates in the program. There is no generated file to
// publish, so this is enough to run it:
//
//	go run github.com/gav4you/go4wind/examples/embedded@latest
package main

import (
	"embed"
	"flag"
	"html/template"
	"io/fs"
	"log"
	"net/http"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/go4windhttp"
)

//go:embed input.css
var inputCSS string

//go:embed templates
var templates embed.FS

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	flag.Parse()

	css, err := stylesheet()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("listening on http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, handler(go4windhttp.New("/styles/", css))))
}

// stylesheet builds the CSS for the classes in the templates.
func stylesheet() (string, error) {
	var pages []string
	err := fs.WalkDir(templates, ".", func(path string, file fs.DirEntry, err error) error {
		if err != nil || file.IsDir() {
			return err
		}
		page, err := templates.ReadFile(path)
		pages = append(pages, string(page))
		return err
	})
	if err != nil {
		return "", err
	}
	res, err := go4wind.BuildText(go4wind.TextOptions{CSS: inputCSS, Content: pages, Minify: true})
	return res.CSS, err
}

func handler(styles *go4windhttp.Styles) http.Handler {
	pages := template.Must(template.ParseFS(templates, "templates/*.html", "templates/*/*.html"))
	mux := http.NewServeMux()
	mux.Handle("GET /styles/", styles)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		pages.ExecuteTemplate(w, "index.html", map[string]any{
			"Styles": styles,
			"Tides": []tide{
				{"04:12", "High", 82}, {"10:31", "Low", 14}, {"16:40", "High", 91}, {"22:58", "Low", 9},
			},
		})
	})
	return mux
}

type tide struct {
	Time, Name string
	Level      int // in percent
}
