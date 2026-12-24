// Package gotwdev serves a Tailwind stylesheet while you work on it. It
// builds the stylesheet from its sources when the app starts, and again
// whenever one of them changes, and keeps open pages up to date:
//
//   - new styles replace the old ones without loading the page again;
//   - pages load again when a template changes or the app restarts;
//   - an error in the styles or in a template shows in the page until it is
//     fixed, and the page keeps its last good styles.
//
// An app in development uses it in place of gotwhttp.New, and everything
// else stays the same:
//
//	styles := gotwdev.New(ctx, "/styles/", gotw.Options{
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
package gotwdev

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"

	"github.com/gav4you/go4wind/gotw"
	"github.com/gav4you/go4wind/gotwhttp"
)

// New builds and serves the stylesheet that o describes, and follows its
// sources until ctx is done. The prefix is the one gotwhttp.New takes, and
// paths in o are relative to the folder the app runs in. With log/slog it logs
// which version of Tailwind CSS the project uses, warnings, and a build that
// fails, which shows in the page too.
func New(ctx context.Context, prefix string, o gotw.Options) *gotwhttp.Styles {
	return gotwhttp.Live(ctx, prefix, &source{o, gotw.NewBuilder(o)})
}

// source makes a gotw.Builder a gotwhttp.Source.
type source struct {
	o gotw.Options
	b *gotw.Builder
}

func (s *source) Build() (css string, err error) {
	res, err := s.b.Build()
	return res.WithSourceMap(), err
}

func (s *source) Watch(ctx context.Context, changed func(pages bool)) {
	if err := s.b.Watch(ctx, s.follow(changed)); err != nil {
		slog.Error("gotwdev: the stylesheet cannot be built with these options", "err", err)
		changed(false)
	}
}

// follow returns the function that gets every build of the stylesheet. It
// calls changed for those that open pages have to hear of.
func (s *source) follow(changed func(pages bool)) func(gotw.Event) {
	failed, version := false, 0
	var warnings []string
	return func(e gotw.Event) {
		if e.Version != version && e.VersionReason != "" {
			slog.Info(fmt.Sprintf("gotwdev: Tailwind %d", e.Version), "because", e.VersionReason)
		}
		version = e.Version
		for _, w := range e.Warnings {
			if !slices.Contains(warnings, w) {
				slog.Warn("gotwdev: " + w)
			}
		}
		warnings = e.Warnings
		if e.Err != nil {
			slog.Error("gotwdev: the stylesheet did not build", "err", e.Err)
		} else if e.Candidates == 0 && s.o.Candidates == nil {
			dir, _ := filepath.Abs(s.o.Dir)
			slog.Warn("gotwdev: no files match the content globs, so there are no utility classes", "dir", dir)
		}
		styles, pages := s.concerns(e)
		if styles || pages || failed {
			changed(pages)
		}
		failed = e.Err != nil
	}
}

// concerns says what open pages need after a build: the styles (or why there
// are no new ones), or to load again.
func (s *source) concerns(e gotw.Event) (styles, pages bool) {
	styles = e.Err != nil || len(e.Changed) == 0 // the first build lists no files
	config := s.o.ConfigPath
	if config == "" {
		config = filepath.Join(s.o.Dir, "tailwind.config.json")
	}
	config, _ = filepath.Abs(config)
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
		default:
			if file == filepath.ToSlash(config) {
				styles = true
			} else {
				pages = true
			}
		}
	}
	return styles, pages
}
