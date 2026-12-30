// Package go4windhttp serves a Tailwind stylesheet from a Go web app.
//
// In production the stylesheet is part of the binary: go generate builds it,
// go:embed takes it in, and [New] serves it. This gets the package, and the
// command for go generate:
//
//	go get -tool github.com/gav4you/go4wind/cmd/go4wind
//
// In the app:
//
//	//go:generate go tool go4wind -i input.css -minify -o app.css
//
//	//go:embed app.css
//	var appCSS string
//
//	styles := go4windhttp.New("/styles/", appCSS)
//	mux.Handle("GET /styles/", styles)
//
// In development, package go4winddev returns the same type, but builds the
// stylesheet from its sources while the app runs and keeps open pages up to
// date. It is a package of its own so that a production binary need not
// contain the CSS engine: this one uses only the standard library.
//
// An app that has a folder with its files already can leave its pages as they
// are, and put the handler at the address that its stylesheet has there. An
// embedded file from http.FileServer is loaded in full for each page, and this
// one once:
//
//	mux.Handle("GET /static/", http.FileServerFS(files))
//	mux.Handle("GET /static/output.css", go4windhttp.New("/static/", css))
//
// Otherwise a page links to the stylesheet with [Styles.Tags], in html/template:
//
//	<head>{{.Styles.Tags}}</head>
//
// or, as [Styles] is also a templ component, in templ:
//
//	<head>@styles</head>
//
// Styles also merges classes, for components that take some from the page:
// see [Styles.Merge].
package go4windhttp

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"html"
	"html/template"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gav4you/go4wind/go4windmerge"
	"github.com/gav4you/go4wind/internal/themeswitch"
)

// Styles is a stylesheet served over HTTP: the handler for its address, and
// the tags that link a page to it.
type Styles struct {
	// ThemeSwitch adds a script to the tags with which people choose a light or a dark page,
	// or another theme. It remembers the choice, and sets it before the page shows. A button
	// for it is <button data-set-theme="light,dark">. Set this before the first page.
	//
	// The handler has the script as theme.js under its prefix too, for a page that writes its
	// own tag, such as one with a nonce.
	//
	// https://github.com/gav4you/go4wind/blob/main/docs/themes.md#a-switch-for-the-theme
	// has more.
	ThemeSwitch bool

	prefix string
	fixed  sheet
	live   *live                       // nil when the stylesheet is fixed
	merger func() *go4windmerge.Merger // for the stylesheet as it is now
}

// New serves css, a finished stylesheet. The prefix is the path the handler
// is mounted at, as browsers see it: "/styles/", or "/app/styles/" behind a
// proxy that strips "/app", or "https://cdn.example.com/styles/".
//
// The pattern "GET /styles/" goes with most other routes of an app. If one of
// them starts with two wildcards, such as "GET /{user}/{repo}", Go's router
// needs "GET /styles/{file}" to know which one comes first.
//
// The stylesheet's address contains a hash of its content, so browsers keep
// it for good and still get the new one after a deploy. The handler also serves
// it under any other name that ends in .css. Then browsers ask with each page
// whether the one that they have is still right.
//
// New panics when css is empty: go generate has not run, and every page
// would be unstyled.
func New(prefix, css string) *Styles {
	if strings.TrimSpace(css) == "" {
		panic("go4windhttp: the stylesheet is empty: run go generate before go build")
	}
	s := newStyles(prefix)
	s.fixed = newSheet(css)
	s.fixed.compress()
	s.merger = sync.OnceValue(func() *go4windmerge.Merger { return go4windmerge.New(css) })
	return s
}

func newStyles(prefix string) *Styles {
	return &Styles{prefix: strings.TrimSuffix(prefix, "/") + "/"}
}

// Href is the stylesheet's address, for a page that writes its own link tag.
func (s *Styles) Href() string {
	if s.live != nil {
		return s.prefix + s.live.href()
	}
	return s.prefix + s.fixed.file
}

// Tags returns the HTML that links a page to the stylesheet, for its head,
// and the script for [Styles.ThemeSwitch]. In development that includes the
// script that keeps the page up to date, so call Tags for each page rather
// than once.
func (s *Styles) Tags() template.HTML {
	tags := `<link rel="stylesheet" href="` + html.EscapeString(s.Href()) + `">`
	if s.ThemeSwitch {
		tags = `<script src="` + html.EscapeString(s.prefix+themeSwitch().file) + `"></script>` + tags
	}
	if s.live != nil {
		tags += s.live.script(s.prefix)
	}
	return template.HTML(tags)
}

// Render writes Tags. It makes [Styles] a templ component.
func (s *Styles) Render(_ context.Context, w io.Writer) error {
	_, err := io.WriteString(w, string(s.Tags()))
	return err
}

// Merge joins lists of classes and leaves out those that later ones replace, so
// that a page can change the look of a component:
//
//	styles.Merge("px-4 py-2 bg-brand", "p-3") // "bg-brand p-3"
//
// It finds out what a class does from the stylesheet, and in development always
// from the latest one. Package go4windmerge says more about what goes.
func (s *Styles) Merge(classes ...string) string {
	return s.merger().Merge(classes...)
}

// Explain tells which classes Merge leaves out of the same lists, and which ones
// replace them.
func (s *Styles) Explain(classes ...string) []go4windmerge.Replaced {
	return s.merger().Explain(classes...)
}

// ServeHTTP serves the stylesheet. It looks only at the last part of the
// path, so it works wherever it is mounted, and under any name for a stylesheet.
func (s *Styles) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := path.Base(r.URL.Path)
	switch {
	case strings.HasPrefix(name, "theme.") && strings.HasSuffix(name, ".js"):
		themeSwitch().serve(w, r, name)
	case s.live != nil && s.live.serve(w, r, name):
	case isSheet(name):
		s.fixed.serve(w, r, name)
	default:
		http.NotFound(w, r)
	}
}

// sheet is one version of the stylesheet, ready to serve, or the script for themes.
type sheet struct {
	file string // app.<hash>.css
	kind string // its Content-Type
	hash string
	text []byte
	gzip []byte // nil when not compressed
}

// isSheet reports whether name can be the stylesheet's: that of any version, or
// the one that the app's pages link to.
func isSheet(name string) bool { return strings.HasSuffix(name, ".css") }

func newSheet(css string) sheet { return newFile("app", ".css", "text/css", css) }

func newFile(name, ext, kind, text string) sheet {
	sum := sha256.Sum256([]byte(text))
	hash := hex.EncodeToString(sum[:6])
	return sheet{file: name + "." + hash + ext, kind: kind + "; charset=utf-8", hash: hash, text: []byte(text)}
}

// themeSwitch is the script for [Styles.ThemeSwitch].
var themeSwitch = sync.OnceValue(func() *sheet {
	s := newFile("theme", ".js", "text/javascript", themeswitch.Short())
	s.compress()
	return &s
})

func (s *sheet) compress() {
	var b bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&b, gzip.BestCompression) // fails only for an unknown level
	zw.Write(s.text)                                       // a bytes.Buffer takes every write
	zw.Close()
	if b.Len() < len(s.text) {
		s.gzip = b.Bytes()
	}
}

func (s *sheet) serve(w http.ResponseWriter, r *http.Request, name string) {
	h := w.Header()
	if name == s.file {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		// Another version's address, from a page made before or after this
		// deploy, or one that stays the same. These styles are the closest there
		// are, but nobody may keep them under that name.
		h.Set("Cache-Control", "no-cache")
	}
	h.Set("Content-Type", s.kind)
	h.Set("X-Content-Type-Options", "nosniff")
	body, etag := s.text, s.hash
	if s.gzip != nil && !compresses(h) {
		h.Add("Vary", "Accept-Encoding")
		if acceptsGzip(r.Header.Get("Accept-Encoding")) {
			body, etag = s.gzip, s.hash+"-gzip"
			h.Set("Content-Encoding", "gzip")
			// ServeContent leaves the length out of an encoded response.
			h.Set("Content-Length", strconv.Itoa(len(body)))
		}
	}
	h.Set("ETag", `"`+etag+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

// compresses reports whether middleware around the handler compresses the
// response, going by the headers it has set. Some, such as echo's and gin's,
// would compress a second time.
func compresses(h http.Header) bool {
	vary := strings.ToLower(strings.Join(h.Values("Vary"), ","))
	return h.Get("Content-Encoding") != "" || strings.Contains(vary, "accept-encoding")
}

func acceptsGzip(header string) bool {
	for coding := range strings.SplitSeq(strings.ReplaceAll(header, " ", ""), ",") {
		name, weight, _ := strings.Cut(coding, ";")
		if strings.EqualFold(name, "gzip") {
			q, err := strconv.ParseFloat(strings.TrimPrefix(weight, "q="), 64)
			return err != nil || q > 0
		}
	}
	return false
}
