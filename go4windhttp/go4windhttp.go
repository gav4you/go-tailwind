// Package go4windhttp serves a Tailwind stylesheet from a Go web app.
//
// In production the stylesheet is part of the binary: go generate builds it,
// go:embed takes it in, and New serves it. This gets the package, and the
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
// Either way a page links to the stylesheet with Tags, in html/template:
//
//	<head>{{.Styles.Tags}}</head>
//
// or, as Styles is also a templ component, in templ:
//
//	<head>@styles</head>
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
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Styles is a stylesheet served over HTTP: the handler for its address, and
// the tags that link a page to it.
type Styles struct {
	prefix string
	fixed  sheet
	live   *live // nil when the stylesheet is fixed
}

// New serves css, a finished stylesheet. The prefix is the path the handler
// is mounted at, as browsers see it: "/styles/", or "/app/styles/" behind a
// proxy that strips "/app", or "https://cdn.example.com/styles/".
//
// The stylesheet's address contains a hash of its content, so browsers keep
// it for good and still get the new one after a deploy.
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

// Tags returns the HTML that links a page to the stylesheet, for its head.
// In development that includes the script that keeps the page up to date, so
// call Tags for each page rather than once.
func (s *Styles) Tags() template.HTML {
	tags := `<link rel="stylesheet" href="` + html.EscapeString(s.Href()) + `">`
	if s.live != nil {
		tags += s.live.script(s.prefix)
	}
	return template.HTML(tags)
}

// Render writes Tags. It makes Styles a templ component.
func (s *Styles) Render(_ context.Context, w io.Writer) error {
	_, err := io.WriteString(w, string(s.Tags()))
	return err
}

// ServeHTTP serves the stylesheet. It looks only at the last part of the
// path, so it works wherever it is mounted.
func (s *Styles) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := path.Base(r.URL.Path)
	switch {
	case s.live != nil && s.live.serve(w, r, name):
	case sheetName.MatchString(name):
		s.fixed.serve(w, r, name)
	default:
		http.NotFound(w, r)
	}
}

// sheet is one version of the stylesheet, ready to serve.
type sheet struct {
	file string // app.<hash>.css
	hash string
	css  []byte
	gzip []byte // nil when not compressed
}

// sheetName matches the file name of any version of the stylesheet.
var sheetName = regexp.MustCompile(`^app(\.[0-9a-f]+)?\.css$`)

func newSheet(css string) sheet {
	sum := sha256.Sum256([]byte(css))
	hash := hex.EncodeToString(sum[:6])
	return sheet{file: "app." + hash + ".css", hash: hash, css: []byte(css)}
}

func (s *sheet) compress() {
	var b bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&b, gzip.BestCompression) // fails only for an unknown level
	zw.Write(s.css)                                        // a bytes.Buffer takes every write
	zw.Close()
	if b.Len() < len(s.css) {
		s.gzip = b.Bytes()
	}
}

func (s *sheet) serve(w http.ResponseWriter, r *http.Request, name string) {
	h := w.Header()
	if name == s.file {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		// Another version's address, from a page made before or after this
		// deploy. These styles are the closest there are, but nobody may keep
		// them under that name.
		h.Set("Cache-Control", "no-cache")
	}
	h.Set("Content-Type", "text/css; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	body, etag := s.css, s.hash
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
