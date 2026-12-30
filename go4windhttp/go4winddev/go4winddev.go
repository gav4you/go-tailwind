// Package go4winddev serves a Tailwind stylesheet while you work on it. It
// builds the stylesheet from its sources when the app starts, and again
// whenever one of them changes, and keeps open pages up to date:
//
//   - new styles replace the old ones without loading the page again;
//   - pages load again when a template changes or the app restarts;
//   - an error in the styles or in a template shows in the page until it is
//     fixed, and the page keeps its last good styles;
//   - a page that is wider than the phone it is open on names the element that
//     makes it so wide, and a class with which it fits, and one that a phone
//     shows very small has the line that its <head> lacks;
//   - when someone taps a field at which an iPhone would make the whole page
//     larger, because its text is small, the page names a class against that.
//
// An app in development uses it in place of [go4windhttp.New], and everything
// else stays the same:
//
//	styles := go4winddev.New(ctx, "/styles/", go4wind.Options{
//		Input:  "input.css",
//		Minify: true,
//	})
//	mux.Handle("GET /styles/", styles)
//
// Give go generate the same options, so that production gets the styles seen
// in development.
//
// If the app sends a Content-Security-Policy, that has to allow 'self' for
// scripts, styles and connections. Nonces alone are not enough, because Tags
// adds none.
//
// An app that chooses between the two as it starts, by a flag or an
// environment variable, has the CSS engine in its production binary, about
// 10 MB. Choose with a build tag to leave it out.
package go4winddev

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/go4windhttp"
	"github.com/gav4you/go4wind/internal/notify"
)

// New builds and serves the stylesheet that o describes, and follows its
// sources until ctx is done. The prefix is the one [go4windhttp.New] takes, and
// paths in o are relative to the folder the app runs in. With log/slog it logs
// which version of Tailwind CSS the project uses, warnings, and a build that
// fails, which shows in the page too.
func New(ctx context.Context, prefix string, o go4wind.Options) *go4windhttp.Styles {
	return go4windhttp.Live(notify.Early(ctx), prefix, &source{o: o, b: go4wind.NewBuilder(o)})
}

// source makes a go4wind.Builder a go4windhttp.Source.
type source struct {
	o    go4wind.Options
	b    *go4wind.Builder
	page string // the file that pages had to load again for last
}

// Page is for go4windhttp, which names the file in a page that did not load
// again.
func (s *source) Page() string { return s.page }

func (s *source) Build() (css string, err error) {
	res, err := s.b.Build()
	return res.WithSourceMap(), err
}

func (s *source) Watch(ctx context.Context, changed func(pages bool)) {
	if err := s.b.Watch(ctx, s.follow(changed)); err != nil {
		slog.Error("go4winddev: the stylesheet cannot be built with these options", "err", err)
		changed(false)
	}
}

// follow returns the function that gets every build of the stylesheet. It
// calls changed for those that open pages have to hear of.
func (s *source) follow(changed func(pages bool)) func(go4wind.Event) {
	failed, version := false, 0
	var warnings []string
	return func(e go4wind.Event) {
		if e.Version != version && e.VersionReason != "" {
			slog.Info(fmt.Sprintf("go4winddev: Tailwind %d", e.Version), "because", e.VersionReason)
		}
		version = e.Version
		for _, w := range e.Warnings {
			if !slices.Contains(warnings, w) {
				slog.Warn("go4winddev: " + w)
			}
		}
		warnings = e.Warnings
		if e.Err != nil {
			slog.Error("go4winddev: the stylesheet did not build", "err", e.Err)
		}
		styles, page := s.concerns(e)
		if page != "" {
			s.page = page
		}
		if styles || page != "" || failed {
			changed(page != "")
		}
		failed = e.Err != nil
	}
}

// concerns says what open pages need after a build: the styles (or why there
// are no new ones), or to load again because of the file that page names.
func (s *source) concerns(e go4wind.Event) (styles bool, page string) {
	styles = e.Err != nil || len(e.Changed) == 0 // the first build lists no files
	config, _ := filepath.Abs(s.o.ConfigPath)
	for _, file := range e.Changed {
		switch filepath.Ext(file) {
		case ".go", ".templ", ".mod", ".sum", ".work":
			// Compiled into the app, so pages change when it restarts. Until
			// then they are better off with the styles they have: the new ones
			// may lack a class that they still use.
		case ".css":
			styles = true
		case ".js", ".cjs", ".mjs", ".jsx", ".ts", ".cts", ".mts", ".tsx", ".vue", ".svelte":
			// The config, or a front end with a dev server of its own that
			// sees to the pages.
			styles = true
		case ".json", ".jsonl", ".csv":
			// A config, or data. If the app itself writes it, whenever it serves
			// a page, pages would load again for ever.
			styles = true
		default:
			if file == filepath.ToSlash(config) || isData(file) {
				styles = true
			} else if page == "" {
				page = short(file)
			}
		}
	}
	return styles, page
}

// isData reports whether a file is no template, although Tailwind reads it for
// classes: a database or another binary file, which the app may write next to
// its code, or one that an editor keeps while someone types.
func isData(file string) bool {
	name := filepath.Base(file)
	if name[0] == '.' || name[0] == '#' || strings.HasSuffix(name, "~") {
		return true
	}
	f, err := os.Open(file)
	if err != nil {
		return false // removed, perhaps a template
	}
	defer f.Close()
	start, _ := io.ReadAll(io.LimitReader(f, 8000)) // git looks at as much
	return bytes.IndexByte(start, 0) >= 0
}

// short returns the path of a file from the folder that the app runs in, if
// the file is in there.
func short(file string) string {
	dir, err := os.Getwd()
	if err != nil {
		return file
	}
	rel, err := filepath.Rel(dir, file)
	if err != nil || !filepath.IsLocal(rel) {
		return file
	}
	return filepath.ToSlash(rel)
}
