// Command mixed is a small web app with a Go back end and a Node front end
// that share one Tailwind theme and one stylesheet.
//
// Go renders the page in views/orders.gohtml. The form on it is the React
// component in web/src. The theme of both is web/tailwind.config.js, and gotw
// writes the stylesheet for both, static/app.css.
package main

import (
	"encoding/json"
	"html/template"
	"log"
	"net/http"
	"sync"
)

//go:generate go run github.com/gav4you/go-tailwind/cmd/gotw -c web/tailwind.json -frontend web -o static/app.css

type order struct {
	Item     string `json:"item"`
	Quantity int    `json:"quantity"`
	Sent     bool   `json:"-"`
}

// StatusClass is the colour of the order's status label. gotw finds class
// names in Go code as well.
func (o order) StatusClass() string {
	if o.Sent {
		return "bg-brand-100 text-brand-800"
	}
	return "bg-amber-100 text-amber-800"
}

type app struct {
	mu     sync.Mutex
	orders []order
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.page)
	mux.HandleFunc("POST /api/orders", a.add)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServer(http.Dir("web/dist"))))
	return mux
}

func (a *app) page(w http.ResponseWriter, r *http.Request) {
	t, err := template.ParseFiles("views/orders.gohtml")
	if err == nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		err = t.Execute(w, a.orders)
	}
	if err != nil {
		log.Print(err)
		http.Error(w, "The page could not be shown.", http.StatusInternalServerError)
	}
}

func (a *app) add(w http.ResponseWriter, r *http.Request) {
	var o order
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&o)
	if err != nil || o.Item == "" || o.Quantity < 1 {
		http.Error(w, "An order needs an item and a quantity.", http.StatusBadRequest)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.orders = append(a.orders, o)
	w.WriteHeader(http.StatusCreated)
}

func main() {
	a := &app{orders: []order{
		{Item: "Notebook", Quantity: 3, Sent: true},
		{Item: "Desk lamp", Quantity: 1, Sent: true},
		{Item: "Pencil set", Quantity: 12},
	}}
	log.Print("Open http://localhost:8080")
	log.Fatal(http.ListenAndServe("localhost:8080", a.routes()))
}
