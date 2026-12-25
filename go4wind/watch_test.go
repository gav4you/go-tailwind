package go4wind

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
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
	case <-time.After(10 * time.Second):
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
	p := newProject(t, map[string]string{
		"input.css": "@tailwind utilities;\n", "tailwind.json": configJSON(t, nil), "a.templ": "p-1",
	})
	b := NewBuilder(p.options())
	watches := []<-chan Event{p.watch(b), p.watch(b)}
	for _, events := range watches {
		p.check(next(t, events), "", "", "p-1")
	}
	p.write("a.templ", "p-2")
	for range 50 {
		if res, err := b.Build(); err != nil || !strings.Contains(res.CSS, ".p-2 {") {
			t.Errorf("Build missed the save: err %v, CSS\n%s", err, res.CSS)
		}
		time.Sleep(time.Millisecond)
	}
	for _, events := range watches {
		p.check(next(t, events), "a.templ", "", "p-2")
		quiet(t, events)
	}
}
