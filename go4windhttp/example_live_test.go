package go4windhttp_test

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gav4you/go4wind/go4windhttp"
)

// file is a stylesheet that another program writes while the app runs.
type file string

func (f file) Build() (string, error) {
	css, err := os.ReadFile(string(f))
	return string(css), err
}

func (f file) Watch(ctx context.Context, changed func(pages bool)) {
	last, _ := f.Build()
	changed(false)
	for {
		select {
		case <-time.After(200 * time.Millisecond):
		case <-ctx.Done():
			return
		}
		if css, err := f.Build(); err == nil && css != last {
			last = css
			changed(false)
		}
	}
}

// Open pages follow a stylesheet that something else builds, such as a front end
// with a build of its own.
func ExampleLive() {
	styles := go4windhttp.Live(context.Background(), "/styles/", file("web/dist/app.css"))
	http.Handle("GET /styles/", styles)
	// Pages link to it with {{.Styles.Tags}}, as they do for New.
	log.Fatal(http.ListenAndServe("localhost:8080", nil))
}
