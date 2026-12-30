package go4windhttp

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gav4you/go4wind/go4windmerge"
)

// Source is a stylesheet that changes while the app runs. Its methods are
// called from several goroutines at once.
type Source interface {
	// Build returns the stylesheet as its sources are now. Every request for
	// the stylesheet calls it, so it should be quick when nothing changed.
	// With an error, css is the last good stylesheet, or empty if there is
	// none.
	Build() (css string, err error)
	// Watch calls changed when it starts and after every change of the
	// sources, until ctx is done. With pages set, the pages changed too, not
	// only their styles, and open ones have to load again.
	Watch(ctx context.Context, changed func(pages bool))
}

// Live serves a stylesheet that changes while the app runs, and keeps open
// pages up to date, until ctx is done. Package go4winddev calls it with the
// [Source] for package go4wind; call it directly only for a stylesheet that
// something else builds.
func Live(ctx context.Context, prefix string, src Source) *Styles {
	s := newStyles(prefix)
	s.live = &live{
		src:     src,
		done:    ctx.Done(),
		run:     strconv.FormatInt(time.Now().UnixNano(), 36),
		changed: make(chan struct{}),
		servers: map[*http.Server]<-chan struct{}{},
	}
	s.merger = s.live.merger
	go src.Watch(ctx, s.live.update)
	return s
}

// live is a changing stylesheet and the state that open pages follow.
type live struct {
	src  Source
	done <-chan struct{}
	run  string // tells this run of the app from the one before

	mu      sync.Mutex
	css     string               // the current stylesheet
	file    string               // its name, "" before the first good build
	merge   *go4windmerge.Merger // for it, nil until a page needs one
	err     error                // why the last build failed
	reloads int
	reason  string        // the file that the last of them was for
	changed chan struct{} // closed, and replaced, when any of these changes
	servers map[*http.Server]<-chan struct{}
	pages   []chan struct{} // one for each page that follows, oldest first
}

// maxPages is how many pages follow at once; more take turns. Over HTTP/1.1 a
// browser opens six connections to a server, for all its tabs, windows and
// frames together, and needs some of them to load anything else.
const maxPages = 4

// pulse is how often a page hears the state when nothing changes, so that it
// can tell a dead connection from a quiet one.
const pulse = 2 * time.Second

// state is what a page is told; live.js acts on it.
type state struct {
	Page  string `json:"page"`  // differs once open pages have to load again
	File  string `json:"file"`  // the file that changed then, "" if that is not known
	CSS   string `json:"css"`   // the current stylesheet, "" if there is none
	Error string `json:"error"` // why the last build failed, "" if it did not
}

// namer is a [Source] that can name the file that pages had to load again for
// last. Watch calls changed right after it changed.
type namer interface{ Page() string }

func (l *live) update(pages bool) {
	css, err := l.src.Build()
	l.mu.Lock()
	defer l.mu.Unlock()
	if err == nil || css != "" {
		if css != l.css {
			l.css, l.merge = css, nil
		}
		l.file = newSheet(css).file
	}
	l.err = err
	if pages {
		l.reloads++
		if src, ok := l.src.(namer); ok {
			l.reason = src.Page()
		}
	}
	close(l.changed)
	l.changed = make(chan struct{})
}

// state returns the state now, and a channel that is closed when it changes.
func (l *live) state() (state, <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	st := state{Page: fmt.Sprintf("%s.%d", l.run, l.reloads), File: l.reason, CSS: l.file}
	if l.err != nil {
		st.Error = l.err.Error()
	}
	return st, l.changed
}

// href returns the file name of the current stylesheet. Before the first
// build it is one that serves whatever that build gives.
func (l *live) href() string {
	if st, _ := l.state(); st.CSS != "" {
		return st.CSS
	}
	return "app.css"
}

// merger returns the Merger for the current stylesheet.
func (l *live) merger() *go4windmerge.Merger {
	if st, _ := l.state(); st.CSS == "" && st.Error == "" {
		l.update(false) // the first page is faster than the first build
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.merge == nil {
		l.merge = go4windmerge.New(l.css)
	}
	return l.merge
}

// script returns the tag for live.js. It runs before the page shows, so that it knows of a form
// that someone sends from the first part of a page that takes long. With defer it would run at
// the end of the page, and in Safari also with async.
func (l *live) script(prefix string) string {
	st, _ := l.state()
	return `<script src="` + html.EscapeString(prefix+liveFile) + `" data-page="` + st.Page + `"></script>`
}

//go:embed live.js
var liveJS string

// liveFile is the name of the script. Browsers keep it, so that a page has it also when the
// app ends in the moment in which the page loads. Then it hears from the next run of the app.
var liveFile = "live." + newSheet(liveJS).hash + ".js"

// serve answers a request for one of the files under the prefix, and reports
// whether there is one with that name.
func (l *live) serve(w http.ResponseWriter, r *http.Request, name string) bool {
	switch {
	case name == "live":
		l.follow(w, r)
	case strings.HasPrefix(name, "live.") && strings.HasSuffix(name, ".js"):
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		if name == liveFile {
			w.Header().Set("Cache-Control", "max-age=31536000, immutable")
		}
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader(liveJS))
	case isSheet(name):
		css, err := l.src.Build()
		if css == "" && err != nil {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "there is no stylesheet yet: "+err.Error(), http.StatusServiceUnavailable)
			break
		}
		s := newSheet(css)
		s.serve(w, r, "") // under no name of its own, so that browsers always ask again
	default:
		return false
	}
	return true
}

// follow sends the state, and sends it again whenever it changes, as
// server-sent events.
func (l *live) follow(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	// Proxies would hold everything back: nginx to fill its buffer, and the dev
	// servers of Node tools to compress it.
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	if r.Method == http.MethodHead {
		return
	}
	// The server's WriteTimeout is not meant for a response without an end. If
	// it cannot be lifted, the page is cut off and connects again.
	rc := http.NewResponseController(w)
	rc.SetWriteDeadline(time.Time{})
	closing := l.closing(r)
	turn := l.join()
	defer l.leave(turn)
	fmt.Fprint(w, "retry: 500\n") // connect again soon after the app restarts
	for {
		st, changed := l.state()
		data, _ := json.Marshal(st) // three strings always encode
		// Some middleware holds back the first kilobyte or so, to see if it is
		// worth compressing, and proxies that never flush hold back the last six,
		// such as air's before v1.64. The comment fills both, so that every state
		// arrives at once.
		fmt.Fprintf(w, "data: %s\n\n:%8192s\n\n", data, "")
		if rc.Flush() != nil {
			return // this writer cannot stream: the page connects again instead
		}
		select {
		case <-changed:
		case <-time.After(pulse):
		case <-turn:
			fmt.Fprint(w, "retry: 2000\n") // let others have theirs
			return
		case <-closing:
			return
		case <-l.done:
			return
		case <-r.Context().Done():
			return
		}
	}
}

// join adds a page to those that follow. The channel is closed when the page
// has to make room for another.
func (l *live) join() chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	turn := make(chan struct{})
	l.pages = append(l.pages, turn)
	if len(l.pages) > maxPages {
		close(l.pages[0])
		l.pages = l.pages[1:]
	}
	return turn
}

func (l *live) leave(turn chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pages = slices.DeleteFunc(l.pages, func(c chan struct{}) bool { return c == turn })
}

// closing returns a channel that is closed when the request's server starts
// to shut down. Shutdown waits for every response to end, so without this an
// open page would hold up each restart of the app.
func (l *live) closing(r *http.Request) <-chan struct{} {
	srv, ok := r.Context().Value(http.ServerContextKey).(*http.Server)
	if !ok {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.servers[srv] == nil {
		c := make(chan struct{})
		srv.RegisterOnShutdown(sync.OnceFunc(func() { close(c) }))
		l.servers[srv] = c
	}
	return l.servers[srv]
}
