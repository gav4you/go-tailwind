package go4wind

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gav4you/go4wind/internal/notify"
)

// project is a small project in a temporary folder.
type project struct {
	t     testing.TB
	dir   string
	saved map[string]time.Time // when each file was last written
}

func newProject(t testing.TB, files map[string]string) *project {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := &project{t, dir, map[string]time.Time{}}
	for name, text := range files {
		p.write(name, text)
	}
	return p
}

func (p *project) path(name string) string { return filepath.Join(p.dir, filepath.FromSlash(name)) }

// write saves a file. It gets a later time than before even where files have
// only whole seconds, because Watch can't see a second save within one there.
func (p *project) write(name, text string) {
	p.t.Helper()
	path := p.path(name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil {
		p.t.Fatal(err)
	}
	at := st.ModTime()
	if last := p.saved[name]; !at.After(last) {
		at = last.Add(time.Second)
		if err := os.Chtimes(path, at, at); err != nil {
			p.t.Fatal(err)
		}
	}
	p.saved[name] = at
}

// unreadable is a file that nobody can read on Linux, not even root. NetBSD has
// it too, but with a new time whenever one looks, as if it never came to rest.
const unreadable = "/proc/self/mem"

func hasUnreadable() bool {
	_, err := os.Stat(unreadable)
	return err == nil && runtime.GOOS == "linux"
}

func (p *project) remove(name string) {
	p.t.Helper()
	if err := os.Remove(p.path(name)); err != nil {
		p.t.Fatal(err)
	}
}

func (p *project) options() Options {
	return Options{ConfigPath: p.path("tailwind.json"), Dir: p.dir, Content: TemplContent, Input: p.path("input.css"), Pipeline: PostCSS}
}

// watch runs b.Watch until the test ends and returns its events.
func (p *project) watch(b *Builder) <-chan Event {
	ctx, cancel := context.WithCancel(context.Background())
	events, done := make(chan Event, 100), make(chan error)
	go func() { done <- b.Watch(ctx, func(e Event) { events <- e }) }()
	p.t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			p.t.Errorf("Watch returned %v after its context was cancelled", err)
		}
	})
	return events
}

func next(t *testing.T, events <-chan Event) Event {
	t.Helper()
	select {
	case e := <-events:
		return e
	case <-time.After(30 * time.Second): // on a busy computer a search for new files can be due late
		t.Fatal("no event")
		panic("unreachable")
	}
}

func quiet(t *testing.T, events <-chan Event) {
	t.Helper()
	select {
	case e := <-events:
		t.Fatalf("unexpected event: changed %v, err %v", e.Changed, e.Err)
	case <-time.After(400 * time.Millisecond):
	}
}

// names are the changed files of an event, relative to the project.
func (p *project) names(e Event) string {
	var names []string
	for _, f := range e.Changed {
		names = append(names, strings.TrimPrefix(f, filepath.ToSlash(p.dir)+"/"))
	}
	return strings.Join(names, " ")
}

// check checks an event: the files that changed, an error if one is wanted,
// and which of the classes p-1 to p-9 the CSS has.
func (p *project) check(e Event, changed, errText, classes string) {
	p.t.Helper()
	var got []string
	for i := range 9 {
		if c := fmt.Sprintf("p-%d", i+1); strings.Contains(e.CSS, "."+c+" {") {
			got = append(got, c)
		}
	}
	if (e.Err != nil) != (errText != "") || e.Err != nil && !strings.Contains(e.Err.Error(), errText) {
		p.t.Fatalf("err %v, want %q", e.Err, errText)
	}
	if p.names(e) != changed {
		p.t.Fatalf("changed %q, want %q", p.names(e), changed)
	}
	if strings.Join(got, " ") != classes {
		p.t.Fatalf("classes %v, want %q, in\n%s", got, classes, e.CSS)
	}
}

func TestWatch(t *testing.T) {
	p := newProject(t, map[string]string{
		"input.css": "@tailwind utilities;\n",
		"a.templ":   `<p class="p-1">`,
		"empty/x":   "",
	})
	o := p.options()
	o.InlineImports = true
	events := p.watch(NewBuilder(o))
	want := func(changed, errText, classes string) {
		t.Helper()
		p.check(next(t, events), changed, errText, classes)
	}
	// Without a config the first build fails. Writing one recovers.
	want("", "tailwind.json", "")
	p.write("tailwind.json", configJSON(t, nil))
	want("tailwind.json", "", "p-1")

	p.write("a.templ", `<p class="p-2">`) // the same size
	want("a.templ", "", "p-2")
	p.write("new/b.templ", `<p class="p-3">`)
	want("new/b.templ", "", "p-2 p-3")
	p.write("empty/c.templ", `<p class="p-4">`)
	want("empty/c.templ", "", "p-2 p-3 p-4")
	p.write("a.templ", `<p class="p-2">text</p>`) // no new class
	want("a.templ", "", "p-2 p-3 p-4")
	p.remove("new/b.templ")
	want("new/b.templ", "", "p-2 p-4")

	// The last good stylesheet stays while there is an error.
	p.write("input.css", "@tailwind utilities;\n.x { @apply nope }\n")
	want("input.css", "nope", "p-2 p-4")
	p.write("a.templ", `<p class="p-5">`)
	want("a.templ", "nope", "p-2 p-4")
	p.write("input.css", "@tailwind utilities;\n")
	want("input.css", "", "p-4 p-5")
	p.write("tailwind.json", "{")
	want("tailwind.json", "tailwind.json:1:1: ", "p-4 p-5")
	p.write("tailwind.json", configJSON(t, map[string]any{"prefix": "x-"}))
	want("tailwind.json", "", "")
	p.write("tailwind.json", configJSON(t, nil))
	want("tailwind.json", "", "p-4 p-5")

	// Files that the input CSS imports.
	p.write("input.css", "@tailwind utilities;\n@import './css/x';\n")
	want("input.css", "", "p-4 p-5")
	p.write("input.css", "@import './css/x';\n@tailwind utilities;\n")
	want("input.css", "Failed to find './css/x'", "p-4 p-5")
	p.write("css/x.css", "@import './y.css';\n.x { color: red }\n")
	want("css/x.css", "Failed to find './y.css'", "p-4 p-5")
	p.write("css/y.css", ".p-1 { color: blue }\n")
	want("css/y.css", "", "p-1 p-4 p-5")
	p.write("css/y.css", ".p-2 { color: blue }\n")
	want("css/y.css", "", "p-2 p-4 p-5")

	// A save that changes nothing is no event.
	p.write("a.templ", `<p class="p-5">`)
	quiet(t, events)
}

// TestWatchWaits goes through the looks of Watch one by one, to see what it
// makes of files that are still being written.
func TestWatchWaits(t *testing.T) {
	p := newProject(t, map[string]string{
		"input.css": "@tailwind utilities;\n", "tailwind.json": configJSON(t, nil), "a.templ": "p-1", "b.templ": "text",
	})
	o := p.options()
	o.InlineImports = true
	b := NewBuilder(o)
	w := watcher{b: b}
	look := func() Event {
		t.Helper()
		e, report, _ := w.look()
		if !report {
			t.Fatal("no event")
		}
		return e
	}
	none := func(looks int) {
		t.Helper()
		for i := range looks {
			if e, report, _ := w.look(); report {
				t.Fatalf("event at look %d: changed %q, err %v", i+1, p.names(e), e.Err)
			}
		}
	}
	// calm checks that Watch is back at its normal pace.
	calm := func() {
		t.Helper()
		if e, report, wait := w.look(); report || wait < pace {
			t.Fatalf("looks again after %v, event %v, err %v", wait, report, e.Err)
		}
	}
	p.check(look(), "", "", "p-1")
	calm()

	// A file that is emptied, then written in two parts. Linux can show it
	// empty before it has its new time.
	old := time.Now().Add(-time.Hour)
	p.write("a.templ", "")
	if err := os.Chtimes(p.path("a.templ"), old, old); err != nil {
		t.Fatal(err)
	}
	none(maxPauses - 3)
	for _, text := range []string{"p-", "p-2 p-3"} {
		p.write("a.templ", text)
		none(1)
	}
	p.check(look(), "a.templ", "", "p-2 p-3")
	calm()

	// One that stays empty.
	p.write("a.templ", "")
	none(maxPauses)
	p.check(look(), "a.templ", "", "")
	calm()

	// A file that is moved out of the way, then replaced.
	p.write("a.templ.new", "p-4")
	if err := os.Rename(p.path("a.templ"), p.path("a.templ.old")); err != nil {
		t.Fatal(err)
	}
	none(1)
	w.next = time.Time{}
	w.search()
	if err := os.Rename(p.path("a.templ.new"), p.path("a.templ")); err != nil {
		t.Fatal(err)
	}
	none(1)
	p.check(look(), "a.templ", "", "p-4")
	calm()

	// A file that cannot be read for a while, and one that stays so.
	p.remove("input.css")
	if err := os.Mkdir(p.path("input.css"), 0o755); err != nil {
		t.Fatal(err)
	}
	none(maxPauses / 2)
	p.remove("input.css")
	p.write("input.css", "@tailwind utilities;\n.x {}\n")
	none(1)
	p.check(look(), "input.css", "", "p-4")
	p.remove("input.css")
	none(maxPauses)
	p.check(look(), "input.css", "input.css", "p-4")
	calm()
	p.write("input.css", "@tailwind utilities;\n")
	none(1)
	p.check(look(), "input.css", "", "p-4")

	// A file that never comes to rest.
	for i := range maxPauses {
		p.write("a.templ", strings.Repeat(" ", i)+"p-5")
		none(1)
	}
	p.write("a.templ", "p-6")
	p.check(look(), "a.templ", "", "p-6")

	// A save with the same content, and one that Build sees first.
	p.write("a.templ", "p-6")
	none(2)
	calm()
	p.write("a.templ", "p-7 p-8")
	if res, err := b.Build(); err != nil || !strings.Contains(res.CSS, ".p-7") {
		t.Fatalf("Build missed the save: err %v, CSS\n%s", err, res.CSS)
	}
	none(1)
	p.check(look(), "a.templ", "", "p-7 p-8")
	calm()

	// A Build in the middle of a save, while the file is gone.
	p.remove("a.templ")
	if res, err := b.Build(); err != nil || strings.Contains(res.CSS, ".p-7") {
		t.Fatalf("Build missed that a file is gone: err %v, CSS\n%s", err, res.CSS)
	}
	p.write("a.templ", "p-9")
	none(1)
	p.check(look(), "a.templ", "", "p-9")
	calm()

	// A new file that cannot be read.
	if hasUnreadable() {
		if err := os.Symlink(unreadable, p.path("c.templ")); err != nil {
			t.Fatal(err)
		}
		none(maxPauses)
		p.check(look(), "", "c.templ", "p-9")
		calm()
		p.remove("c.templ")
		none(1)
		p.check(look(), "c.templ", "", "p-9")
	}

	// A new import is watched from the same event on. The build found it, so
	// it takes one more look to know that nobody was writing it.
	p.write("theme.css", ".p-1 {}\n.p-5 { color: red }\n")
	p.write("input.css", "@import './theme.css';\n@tailwind utilities;\n")
	none(2)
	p.check(look(), "input.css", "", "p-1 p-5 p-9")
	calm()
	p.write("theme.css", ".p-5 { color: red }\n")
	none(1)
	p.check(look(), "theme.css", "", "p-5 p-9")
	calm()

	// Two new files so soon after each other that the folder keeps its time.
	defer func() { clock, stat = time.Now, statFile }()
	at := time.Now().Truncate(time.Second).Add(time.Second / 2)
	clock = func() time.Time { return at.Add(90 * time.Millisecond) }
	for _, file := range []string{"d.templ", "e.templ"} {
		p.write(file, "p-1")
		if err := os.Chtimes(p.dir, at, at); err != nil {
			t.Fatal(err)
		}
		none(1)
		p.check(look(), file, "", "p-1 p-5 p-9")
	}

	// A look that takes long does not keep the next one waiting for long.
	stat = func(path string) entry {
		time.Sleep(10 * time.Millisecond)
		return statFile(path)
	}
	if _, _, wait := w.look(); wait != time.Second {
		t.Errorf("looks again after %v", wait)
	}
}

// TestWatchTold goes through the looks of Watch one by one, to see how long it waits. That
// depends on whether the system told about the changes that the looks find.
func TestWatchTold(t *testing.T) {
	p := newProject(t, map[string]string{
		"input.css": "@import 'tailwindcss/utilities';\n@import 'pkg';\n@theme { --spacing: 1px; }\n", "a.html": "p-1", "b.html": "text", "far/away/x.png": "",
		"node_modules/pkg/index.css": ".a {}", "node_modules/pkg/new.css": ".b {}",
	})
	news := make(chan struct{}, 1)
	w := &watcher{b: NewBuilder(Options{Version: 4, Dir: p.dir, Input: p.path("input.css")}), news: news, all: true}
	want := p.looks(w)
	// wait is for a look without a change, after the time for a search has come
	wait := func(least, most time.Duration) {
		t.Helper()
		w.next = time.Time{}
		w.search()
		e, report, wait := w.look()
		if report || wait < least || wait > most {
			t.Fatalf("event %v for %q, looks again after %v, want %v to %v", report, p.names(e), wait, least, most)
		}
	}
	tell := func() { news <- struct{}{} }
	// settle gives the folders an older time. A new one could have more files within the same step of its clock
	settle := func() {
		t.Helper()
		for _, folder := range []string{"", "far", "far/away"} {
			old := time.Now().Add(-time.Hour)
			if err := os.Chtimes(p.path(folder), old, old); err != nil {
				t.Fatal(err)
			}
		}
		wait(calm, calm)
	}
	want(0, "", "p-1")
	wait(pace, time.Second)

	// What changed while the listener began to listen says nothing about it
	p.write("a.html", "p-2")
	w.fresh = true
	want(1, "a.html", "p-2")
	wait(pace, time.Second)

	// Now it listens. It is enough if the message comes shortly after the change
	p.write("a.html", "p-3")
	w.look()
	tell()
	want(0, "a.html", "p-3")
	wait(calm, calm)
	settle()
	searched := w.b.found
	p.write("a.html", "p-4")
	tell()
	want(1, "a.html", "p-4")
	wait(calm, calm)
	if w.b.found != searched {
		t.Error("searched for new files although the folders have the same as before")
	}

	// A new file farther away
	p.write("far/away/c.html", "p-5")
	tell()
	_, report, d := w.look()
	if report || d > time.Second {
		t.Fatalf("event %v, looks again after %v", report, d)
	}
	w.next = time.Time{}
	w.search()
	want(1, "far/away/c.html", "p-4 p-5")
	wait(calm, calm)

	// Nobody asks for messages about where a name leads
	p.write("node_modules/pkg/package.json", `{ "style": "new.css" }`)
	want(2, "node_modules/pkg/new.css", "p-4 p-5")
	wait(calm, calm)

	// Messages about other files, without end. The first can be about the stylesheet. After each
	// there is one look, and none for a search that isn't needed
	settle()
	for i := range 12 {
		tell()
		w.next = time.Time{}
		w.search()
		_, report, d := w.look()
		least := min(time.Duration(i+1)*noise, pace)
		if i == 0 {
			least = 0
		}
		if report || d != calm || w.idle != i+1 || w.deaf < least || i == 0 && w.deaf != 0 {
			t.Errorf("event %v, looks again after %v, and does not listen for %v after message %d of %d without a change", report, d, w.deaf, w.idle, i+1)
		}
	}
	wait(calm, calm)
	if w.idle != 0 || w.deaf != 0 {
		t.Errorf("does not listen for %v after a look of its own", w.deaf)
	}

	// Nobody told about this one, so there can be more of the kind
	p.write("a.html", "p-6")
	want(1, "a.html", "p-5 p-6")
	wait(pace, time.Second)
	p.write("a.html", "p-7")
	tell()
	want(1, "a.html", "p-5 p-7")
	wait(pace, time.Second)
}

// TestWatchListens: Watch sees a save as soon as the system tells about it. Here it has
// nothing else to go by, because it never gets to a look of its own.
func TestWatchListens(t *testing.T) {
	if l := notify.New(t.Context()); l == nil {
		t.Skip("nothing tells about changes on " + runtime.GOOS)
	} else {
		l.Close()
	}
	t.Cleanup(func() { after = time.After })
	var looks atomic.Bool // whether it also looks at the files when nobody told it anything
	after = func(d time.Duration) <-chan time.Time {
		if !looks.Load() && (d == pace || d >= calm) {
			return nil
		}
		return time.After(d)
	}
	for _, version := range []int{3, 4} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			files := map[string]string{"input.css": "@import 'tailwindcss/utilities';\n@theme { --spacing: 1px; }\n", "web/a.html": "p-1", "web/sub/b.html": "text", "far/away/x.png": ""}
			if version == 3 {
				files["input.css"] = "@tailwind utilities;\n"
			}
			looks.Store(false)
			p := newProject(t, files)
			events := p.watch(NewBuilder(Options{Version: version, Dir: p.dir, Input: p.path("input.css")}))
			want := func(changed, classes string) {
				t.Helper()
				p.check(next(t, events), changed, "", classes)
			}
			want("", "p-1")
			time.Sleep(4 * pause) // it begins to listen after the first event
			p.write("web/a.html", "p-2")
			want("web/a.html", "p-2")
			p.write("web/a.tmp~", "p-3")
			if err := os.Rename(p.path("web/a.tmp~"), p.path("web/a.html")); err != nil {
				t.Fatal(err)
			}
			want("web/a.html", "p-3")
			p.write("web/a.html", "")
			p.write("web/a.html", "p-4")
			want("web/a.html", "p-4")
			p.write("web/c.html", "p-5")
			want("web/c.html", "p-4 p-5")
			p.write("web/c.html", "p-6")
			want("web/c.html", "p-4 p-6")
			p.remove("web/c.html")
			want("web/c.html", "p-4")
			p.write("new/d.html", "p-7")
			want("new/d.html", "p-4 p-7")
			p.write("new/d.html", "p-8")
			want("new/d.html", "p-4 p-8")

			// Only a search finds this one. If the last one took long, because the computer is
			// busy, the next one is due after some looks. That the system tells about this folder
			// is for TestFollowsAll
			looks.Store(true)
			p.write("far/away/e.html", "p-9")
			want("far/away/e.html", "p-4 p-8 p-9")
		})
	}
}

// TestWatchSaves saves again and again in the ways in which editors do that. Watch misses no
// save, and the last stylesheet is that of a clean build.
func TestWatchSaves(t *testing.T) {
	ways := map[string]func(path, text string) error{
		"in place": func(path, text string) error {
			f, err := os.OpenFile(path, os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			defer f.Close()
			if _, err := f.WriteString(text); err != nil {
				return err
			}
			return f.Truncate(int64(len(text)))
		},
		"emptied first": func(path, text string) error {
			if err := os.WriteFile(path, nil, 0o644); err != nil {
				return err
			}
			time.Sleep(time.Duration(rand.IntN(5)) * time.Millisecond)
			return os.WriteFile(path, []byte(text), 0o644)
		},
		"another file in its place": func(path, text string) error {
			if err := os.WriteFile(path+"~", []byte(text), 0o644); err != nil {
				return err
			}
			for start := time.Now(); ; time.Sleep(time.Millisecond) { // on Windows not while it is read
				if err := os.Rename(path+"~", path); err == nil || time.Since(start) > 5*time.Second {
					return err
				}
			}
		},
	}
	for name, save := range ways {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"input.css": "@import 'tailwindcss/utilities';\n"}
			for i := range 30 {
				files[fmt.Sprintf("part%d/page%d.html", i/10, i)] = "text"
			}
			p := newProject(t, files)
			o := Options{Version: 4, Dir: p.dir, Input: p.path("input.css")}
			events := p.watch(NewBuilder(o))
			e := next(t, events)
			for i := range 60 {
				n := rand.IntN(30)
				// Some systems only have steps of a hundredth of a second, or longer ones, and
				// then the size has to tell that a file is another one.
				text := fmt.Sprintf("w-[%dpx]%*s", i+100, i+1, "")
				if err := save(p.path(fmt.Sprintf("part%d/page%d.html", n/10, n)), text); err != nil {
					t.Fatal(err)
				}
				for !strings.Contains(e.CSS, fmt.Sprintf("width: %dpx", i+100)) {
					e = next(t, events)
				}
				time.Sleep(time.Duration(rand.IntN(30)) * time.Millisecond)
			}
			if res, err := Build(o); err != nil || e.Err != nil || res.CSS != e.CSS {
				t.Errorf("err %v and %v, the last stylesheet is\n%s\nnot\n%s", err, e.Err, e.CSS, res.CSS)
			}
		})
	}
}

// TestWatchHalfSaves: a save can begin at any moment, also between two steps
// of a look. No event shows a file that was emptied and not written yet, or
// that was half written during the look.
func TestWatchHalfSaves(t *testing.T) {
	files := map[string]string{
		"input.css": "@import './part.css';\n@tailwind utilities;\n", "part.css": ".part { color: red }\n",
		"tailwind.json": configJSON(t, nil), "a.templ": "p-1", "b.templ": "p-2",
	}
	testHalfSaves(t, files, func(p *project) Options {
		o := p.options()
		o.InlineImports = true
		return o
	})
}

func testHalfSaves(t *testing.T, files map[string]string, options func(p *project) Options) {
	p := newProject(t, files)
	w := watcher{b: NewBuilder(options(p))}
	defer func() { stat = statFile }()
	look := func() (e Event, report bool) {
		t.Helper()
		if e, report, _ = w.look(); report {
			for _, class := range []string{".part", ".p-1", ".p-2"} {
				if e.Err != nil || !strings.Contains(e.CSS, class) {
					t.Errorf("changed %q, err %v, no %s in\n%s", p.names(e), e.Err, class, e.CSS)
				}
			}
			if strings.Contains(e.CSS, ".p-9") {
				t.Errorf("changed %q, and ignored.html was not ignored in\n%s", p.names(e), e.CSS)
			}
		}
		return e, report
	}
	look()
	spaces := ""
	save := func(name string, age time.Duration) {
		t.Helper()
		spaces += " " // so that the file changes
		p.write(name, files[name]+spaces)
		at := time.Now().Add(-age)
		if err := os.Chtimes(p.path(name), at, at); err != nil {
			t.Fatal(err)
		}
	}
	// halve goes through a save of the file that begins right after Watch
	// asked for its size for the step-th time, while b.templ is saved too. It
	// returns how often Watch asked.
	halve := func(name string, age time.Duration, half string, step int) (asked int) {
		t.Helper()
		save("b.templ", 0)
		stat = func(path string) entry {
			e := statFile(path)
			if path == p.path(name) {
				if asked++; asked == step {
					p.write(name, half)
				}
			}
			return e
		}
		for range 5 {
			look()
			if half != "" && asked >= step {
				break
			}
		}
		stat = statFile
		save(name, age)
		for range maxPauses {
			if e, report := look(); report && strings.Contains(p.names(e), name) {
				return asked
			}
		}
		switch filepath.Ext(name) {
		case ".go", ".mod", ".work", ".gitignore": // they only say which files count, and those are the same again
		default:
			t.Fatalf("no event for %s, half saved at step %d", name, step)
		}
		return asked
	}
	for name, text := range files {
		if name == "b.templ" || name == "ignored.html" {
			continue
		}
		for _, half := range []string{"", text[:len(text)/2]} {
			for _, age := range []time.Duration{0, time.Hour} { // a file saved just now is read again
				for step := 1; halve(name, age, half, step) >= step; step++ {
				}
			}
		}
	}
}

// TestWatchOtherFiles: files did not change because the input CSS or the config names
// them now, also when that is saved between two looks at it.
func TestWatchOtherFiles(t *testing.T) {
	defer func() { stat = statFile }()
	for _, test := range []struct {
		file, before, after string
		others              string // which are saved at the same time
	}{
		{"app.css", "@import 'tailwindcss' source('./web');\n", "@import 'tailwindcss';\n", ""},
		{"app.css", "@import 'tailwindcss' source('./web');\n", "@import 'tailwindcss';\n", "new/c.html web/a.html"},
		{"app.css", "@import 'tailwindcss';\n", "@import 'tailwindcss' source('./web');\n", ""},
		{"app.css", "@import 'tailwindcss' source('./web');\n", "@tailwind utilities;\n", ""}, // for Tailwind 3
		{"tailwind.config.js", "module.exports = { content: ['./web/*'] }\n", "module.exports = { content: ['./*/*'] }\n", ""},
		{"tailwind.config.js", "module.exports = { content: ['./web/*'] }\n", "module.exports = { content: ['./*/*'] }\n", "new/c.html web/a.html"},
	} {
		for step := 1; ; step++ {
			p := newProject(t, map[string]string{"app.css": "@tailwind utilities;\n", "web/a.html": "p-1", "css/b.html": "p-2"})
			write := func(name, text string, age time.Duration) {
				p.write(name, text)
				at := time.Now().Add(-age)
				if err := os.Chtimes(p.path(name), at, at); err != nil {
					t.Fatal(err)
				}
			}
			write("web/a.html", "p-1", time.Hour)
			write("css/b.html", "p-2", time.Hour)
			write(test.file, test.before, time.Hour)
			w := watcher{b: NewBuilder(Options{Dir: p.dir, Input: p.path("app.css")})}
			w.look()
			asked := 0
			stat = func(path string) entry {
				e := statFile(path)
				if path == p.path(test.file) {
					if asked++; asked == step {
						write(test.file, test.after, 0)
						for _, name := range strings.Fields(test.others) {
							write(name, "p-3", -time.Second) // the clock of the file system can be behind
						}
					}
				}
				return e
			}
			w.look()
			stat = statFile
			if asked < step {
				break
			}
			var got []string
			for range maxPauses {
				if e, report, _ := w.look(); report {
					got = append(got, p.names(e))
				}
			}
			want := strings.Fields(test.file + " " + test.others)
			slices.Sort(want)
			if strings.Join(got, "; ") != strings.Join(want, " ") {
				t.Errorf("%s saved at step %d with %s\nchanged %q, want %q", test.file, step, test.after, got, want)
			}
		}
	}
}

// TestWatchOptions: a mistake that no edit can put right ends Watch at once.
func TestWatchOptions(t *testing.T) {
	p := newProject(t, nil)
	for want, change := range map[string]func(*Options){
		"no-such-one": func(o *Options) { o.Plugins = []string{"no-such-one"} },
		"webpack":     func(o *Options) { o.Pipeline = "webpack" },
	} {
		o := p.options()
		change(&o)
		err := Watch(context.Background(), o, func(e Event) { t.Errorf("%s: got an event", want) })
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v, want one about %s", err, want)
		}
	}
}

// TestWatchFolders: a look sees new files in folders near others, also if the
// folder is new or was empty. Files farther away need a search, which Watch
// does less often.
func TestWatchFolders(t *testing.T) {
	for file, needsSearch := range map[string]bool{
		"b.templ": false, "views/b.templ": false, "views/sub/b.templ": false, "empty/b.templ": false, "new/sub/b.templ": false,
		"deep/1/2/b.templ": false, "deep/1/2/new/b.templ": false, "deep/1/2/sub/b.templ": false,
		"empty/sub/b.templ": true,
	} {
		p := newProject(t, map[string]string{
			"input.css": "@tailwind utilities;\n", "tailwind.json": configJSON(t, nil),
			"views/a.templ": "p-1", "views/sub/x": "", "empty/sub/x": "", "deep/1/2/3/c.templ": "text", "deep/1/2/sub/x": "",
		})
		w := watcher{b: NewBuilder(p.options())}
		e, _, _ := w.look()
		p.check(e, "", "", "p-1")
		w.search()
		searched := w.b.found

		// Files that come and go in a folder are news once.
		for i := range 3 {
			p.write("views/a.templ~", "p-9")
			w.look()
			if (w.b.found != searched) != (i == 0) {
				t.Errorf("time %d: searched is %v", i, w.b.found != searched)
			}
			searched = w.b.found
			p.remove("views/a.templ~")
			w.look()
		}

		p.write(file, "p-2")
		if needsSearch {
			if _, _, wait := w.look(); wait == pause {
				t.Fatalf("saw %s without a search", file)
			}
			w.next = time.Time{}
			w.search()
		}
		w.look()
		e, _, _ = w.look()
		p.check(e, file, "", "p-1 p-2")
	}
}

// TestWatchAndBuild: one Builder can serve several Watch calls and Builds at
// once. Whoever is the first to see a save, every Watch reports it. Run it
// with -race.
func TestWatchAndBuild(t *testing.T) {
	for version, css := range map[int]string{
		3: "@tailwind utilities;\n",
		4: "@import 'tailwindcss/utilities';\n@theme { --spacing: 1px; }\n",
	} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			t.Parallel()
			p := newProject(t, map[string]string{"input.css": css, "a.templ": "p-1", "sub/b.templ": "text"})
			b := NewBuilder(Options{Version: version, Dir: p.dir, Input: p.path("input.css")})
			watches := []<-chan Event{p.watch(b), p.watch(b)}
			for _, events := range watches {
				p.check(next(t, events), "", "", "p-1")
			}
			p.write("a.templ", "p-2")
			for i := range 50 {
				if i == 25 {
					p.write("sub/c.templ", "p-3") // the next Build searches for it
				}
				if res, err := b.Build(); err != nil || !strings.Contains(res.CSS, ".p-2 {") || (i >= 25) != strings.Contains(res.CSS, ".p-3 {") {
					t.Errorf("Build missed a save: err %v, CSS\n%s", err, res.CSS)
				}
				time.Sleep(time.Millisecond)
			}
			for _, events := range watches {
				var e Event
				changed := "" // in one event or two
				for !strings.Contains(e.CSS, ".p-3 {") {
					e = next(t, events)
					changed += p.names(e) + " "
				}
				p.check(e, p.names(e), "", "p-2 p-3")
				if changed != "a.templ sub/c.templ " {
					t.Errorf("changed %q", changed)
				}
				quiet(t, events)
			}
		})
	}
}

// TestToFollow: the system tells about each file that is there, also an empty one, and about the
// folders in which others can come.
func TestToFollow(t *testing.T) {
	p := newProject(t, nil)
	name := func(name string) string { return filepath.ToSlash(p.path(name)) }
	got := NewBuilder(Options{Dir: p.dir}).toFollow(listing{
		content: []entry{{name("a.html"), 9, 1}, {name("web/empty.html"), 0, 1}},
		deps:    []entry{{name("css/late.css"), notThere, 0}, {name("plugins") + "/", 3, 1}},
	})
	want := notify.Files{Tree: p.dir, Files: []string{p.path("a.html"), p.path("web/empty.html")}, Folders: []string{p.dir, p.path("web"), p.path("css"), p.path("plugins")}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

// TestFollowsAll: when a program writes to a file, the system only tells about it if that is in
// this list. So the list needs all that a build has read, and what decides which files it reads.
// Another list has the folders in which it tells about new files.
func TestFollowsAll(t *testing.T) {
	const config, plugin = "module.exports = { content: ['./web/**/*.html'], plugins: [require('./plugin')] }\n", "module.exports = function () {}\n"
	for version, files := range map[int]map[string]string{
		3: {"input.css": "@import './more.css';\n@tailwind utilities;\n", "tailwind.config.js": config, "plugin.js": plugin},
		4: {"input.css": "@import './more.css';\n@import 'tailwindcss/utilities';\n@config './tailwind.config.js';\n", "tailwind.config.js": config, "plugin.js": plugin, ".gitignore": "/none\n", "web/.gitignore": "/none\n"},
	} {
		files["more.css"], files["web/a.html"] = ".more { color: red }\n", "p-1"
		p := newProject(t, files)
		p.write("web/far/away/x.png", "")
		b := NewBuilder(Options{Version: version, Dir: p.dir, Input: p.path("input.css")})
		if _, err := b.Build(); err != nil {
			t.Fatal(err)
		}
		list := b.toFollow(b.look(false))
		for name := range files {
			if !slices.Contains(list.Files, p.path(name)) {
				t.Errorf("Tailwind %d: %s is missing", version, name)
			}
		}
		folders := []string{"", "web", "web/far"}
		if version == 4 { // for 3 every look searches everywhere, if that is due
			folders = append(folders, "web/far/away")
		}
		for _, name := range folders {
			if !slices.Contains(list.Folders, p.path(name)) {
				t.Errorf("Tailwind %d: the folder %q is missing", version, name)
			}
		}
	}
}
