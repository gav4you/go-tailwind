package templpages

import (
	"strings"
	"testing"
)

// views has the components of the pages in TestGoPages.
const views = `
-- go.mod --
module example.com/shop
-- views/views.templ --
package views

type Data struct {
	Title, Kind string
	Content templ.Component
	Names []string
	User *User
}

templ Layout(title string, content templ.Component) {
	<main class="flex">
		@content
	</main>
}

templ Frame() {
	<main class="grid">
		{ children... }
	</main>
}

templ Page(d Data) {
	<main class={ "block", templ.KV("dark", d.Kind == "dark") }>
		@d.Content
	</main>
}

templ Home(name string) {
	<h1 class="truncate">{ name }</h1>
}

templ About() {
	<h2></h2>
}

templ Row(name string) {
	<li>{ name }</li>
}

templ Rows(all ...templ.Component) {
	<ul>
		for _, one := range all {
			@one
		}
	</ul>
}

templ Names(d Data) {
	if len(d.Names) == 0 {
		<i>none</i>
	}
	for _, name := range d.Names {
		<b>{ name }</b>
	}
	if d.User != nil {
		<u></u>
	}
}
`

// unknownNames is the page with the component Names in it when nothing is known of its data.
const unknownNames = `<main class="flex">{{if .}}<i>none</i>{{end}}{{range .}}<b>{{.}}</b>{{end}}{{if .}}<u></u>{{end}}</main>`

// TestGoPages has Go code, and the pages that there are because of it.
func TestGoPages(t *testing.T) {
	for _, tt := range []struct{ name, code, want string }{
		{"in one call", `
func home(w http.ResponseWriter, r *http.Request) {
	views.Layout("Home", views.Home(r.FormValue("name"))).Render(r.Context(), w)
}`, `<main class="flex"><h1 class="truncate">{{.}}</h1></main>`},
		{"in the brackets", `
func home(w http.ResponseWriter, r *http.Request) {
	ctx := templ.WithChildren(r.Context(), views.Home("Ada"))
	if err := views.Frame().Render(ctx, w); err != nil {
		panic(err)
	}
}`, `<main class="grid"><h1 class="truncate">Ada</h1></main>`},
		{"in a field", `
var about = views.Page(views.Data{Kind: "dark", Content: views.About()})`, `<main class="block dark"><h2></h2></main>`},
		{"one in the other", `
func home() templ.Component { return views.Layout("", views.Page(views.Data{Content: views.About()})) }`,
			`<main class="flex"><main class="block"><h2></h2></main></main>`},
		{"through a function", `
type server struct{}

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, views.Home("Ada"))
	render(w, r, http.StatusOK, views.About())
}

func (s *server) render(w http.ResponseWriter, r *http.Request, content templ.Component) {
	render(w, r, http.StatusOK, views.Layout("Shop", content))
}

func render(w http.ResponseWriter, r *http.Request, status int, page templ.Component) {
	w.WriteHeader(status)
	page.Render(r.Context(), w)
}`, `<main class="flex"><h1 class="truncate">Ada</h1></main>`},
		{"a function that returns one", `
func framed(content templ.Component) templ.Component { return views.Layout("", content) }

func about(w http.ResponseWriter, r *http.Request) { framed(views.About()).Render(r.Context(), w) }

func home(w http.ResponseWriter, r *http.Request) { framed(content(r)).Render(r.Context(), w) }

func content(r *http.Request) templ.Component {
	if r.FormValue("new") != "" {
		return views.About()
	}
	return views.Home("Ada")
}`, `
<main class="flex"><h2></h2></main>
<main class="flex">{{if .}}About{{else}}<h1 class="truncate">Ada</h1>{{end}}</main>`}, // what is above has its name only
		{"one of several", `
func home(w http.ResponseWriter, r *http.Request) {
	var content templ.Component
	switch r.FormValue("tab") {
	case "about":
		content = views.About()
	case "a":
		content = views.Home("a")
	case "b":
		content = views.Home("b")
	default:
		http.NotFound(w, r)
		return
	}
	views.Layout("Home", content).Render(r.Context(), w)
}`, `<main class="flex">{{if .}}<h2></h2>{{else}}<h1 class="truncate">{{if .}}a{{else}}b{{end}}</h1>{{end}}</main>`},
		{"the same with other data", `
func dark() { show(views.Page(views.Data{Kind: "dark", Content: views.Home("Ada")})) }

func light() { show(views.Page(views.Data{Kind: "light", Content: views.Home("Bob")})) }`,
			`<main class="block {{if .}}dark{{end}}"><h1 class="truncate">{{if .}}Ada{{else}}Bob{{end}}</h1></main>`},
		{"a list", `
func list(names []string) {
	rows := []templ.Component{views.About()}
	for _, name := range names {
		rows = append(rows, views.Row(name))
	}
	show(views.Rows(rows...))
	show(views.Rows(views.Row("a"), views.Row("b")))
}`, `
<ul><h2></h2>{{range .}}{{template "one" .}}{{end}}{{if .}}<li>{{.}}</li>{{end}}</ul>
<ul><li>a</li><li>b</li></ul>`},
		{"a list of which nothing is known", `
func list() { show(views.Layout("", views.Rows(rows()...))) }`, `<main class="flex"><ul>{{range .}}{{template "one" .}}{{end}}</ul></main>`},
		{"something or nothing", `
func names(id int) { show(views.Layout("", views.Names(views.Data{Names: []string{"Ada"}, User: user(id)}))) }

func user(id int) *views.User {
	if id == 0 {
		return nil
	}
	return &views.User{ID: id}
}`, `<main class="flex"><b>Ada</b>{{if .}}<u></u>{{end}}</main>`},
		{"data that is read", `
func names(w http.ResponseWriter, r *http.Request) {
	var data views.Data
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		return
	}
	show(views.Layout("", views.Names(data)))
}`, unknownNames},
		{"data that isn't", `
func names(w http.ResponseWriter, r *http.Request) {
	data := views.Data{Names: []string{"Ada"}}
	data.User = &views.User{}
	log.Println(data)
	show(views.Layout("", views.Names(data)))
}`, `<main class="flex"><b>Ada</b><u></u></main>`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := goPages(t, tt.code); got != strings.TrimSpace(tt.want) {
				t.Errorf("got\n%s\nwant\n%s", got, strings.TrimSpace(tt.want))
			}
		})
	}
}

// TestChangedData has Go code that fills or changes its data in a way that isn't gone after.
// So nothing may be known of it.
func TestChangedData(t *testing.T) {
	const shown = `show(views.Layout("", views.Names(data)))`
	for name, code := range map[string]string{
		"a pointer":                   `var data views.Data; db.Load(&data)`,
		"a pointer to a field":        `var data views.Data; db.Load(&data.Names, &data.User)`,
		"a pointer in a variable":     `at := &views.Data{}; db.Load(at); data := *at`,
		"a pointer to a variable":     `var d views.Data; at := &d; db.Load(at); data := *at`,
		"a new one":                   `at := new(views.Data); db.Load(at); data := *at`,
		"a map":                       `all := map[string][]string{"x": nil}; fill(all); data := views.Data{Names: all["x"], User: user}`,
		"a map that was made":         `all := make(map[string]views.Data); db.Load(all); data := all["x"]`,
		"a list that was made":        `all := make([]views.Data, n); for i := range all { all[i] = one(i) }; data := all[0]`,
		"a method":                    `var s store; s.load(); data := s.data`,
		"a method of another package": `var s other.Store; s.Load(); data := s.Data`,
		"a function in another one":   `var data views.Data; db.View(func(tx *Tx) error { data = tx.Data(); return nil })`,
		"later":                       `var data views.Data; defer func() { data = x }()`,
		"at the same time":            `var data views.Data; go func() { data = x }()`,
		"the type of something":       `var data views.Data; switch v := v.(type) { case views.Data: data = v; case *views.Data: data = *v }`,
		"what comes first":            `var data views.Data; select { case data = <-c: case <-done: return }`,
		"a jump":                      `var data views.Data; again: for { for { if x { data = y; break again } } }`,
		"a variable of the package":   `data := views.Data{Names: allNames, User: aUser}`,
		"a loop, further down":        `var data views.Data; for i := 0; i < 9; i++ { if i > 0 { ` + shown + ` }; data = x }`,
		"a loop, with a pointer":      `var data views.Data; for rows.Next() { if ok { ` + shown + ` }; rows.Scan(&data) }`,
		"a loop over a list":          `var data views.Data; for i := range users { if i > 0 { ` + shown + ` }; data.Names, data.User = append(data.Names, "x"), user }`,
	} {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(code, shown) {
				code += "; " + shown
			}
			got := goPages(t, `
var allNames, aUser = []string{"x"}, (*User)(nil)

func init() { allNames, aUser = os.Args, user() }

type store struct{ data views.Data }

func (s *store) load() { s.data = read() }

func fill(all map[string][]string) { all["x"] = read() }

func handle(w http.ResponseWriter, r *http.Request) { `+code+` }`)
			if got != unknownNames {
				t.Errorf("got\n%s", got)
			}
		})
	}
}

// goPages returns the pages that there are because of some code.
func goPages(t *testing.T, code string) string {
	t.Helper()
	const head = "-- main.go --\npackage main\n\nimport (\n\t\"net/http\"\n\n\t\"example.com/shop/views\"\n)\n"
	alone := map[string]bool{}
	for _, page := range strings.Split(texts(pagesOf(t, views)), "\n") {
		alone[page] = true
	}
	var all []string
	for _, page := range strings.Split(texts(pagesOf(t, views+head+code+"\n")), "\n") {
		if !alone[page] {
			all = append(all, page)
		}
	}
	return strings.Join(all, "\n")
}
