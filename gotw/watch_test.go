package gotw

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// project is a small project in a temporary folder.
type project struct {
	t   *testing.T
	dir string
}

func newProject(t *testing.T, files map[string]string) *project {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := &project{t, dir}
	for name, text := range files {
		p.write(name, text)
	}
	return p
}

func (p *project) path(name string) string { return filepath.Join(p.dir, filepath.FromSlash(name)) }

func (p *project) write(name, text string) {
	p.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p.path(name)), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(p.path(name), []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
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

// watch runs Watch until the test ends and returns its events.
func (p *project) watch(o Options) <-chan Event {
	ctx, cancel := context.WithCancel(context.Background())
	events, done := make(chan Event, 100), make(chan error)
	go func() { done <- Watch(ctx, o, func(e Event) { events <- e }) }()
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

func testConfig(t *testing.T) string {
	b, err := os.ReadFile("../testdata/default-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestWatch(t *testing.T) {
	p := newProject(t, map[string]string{
		"input.css": "@tailwind utilities;\n",
		"a.templ":   `<p class="p-1">`,
	})
	events := p.watch(p.options())
	want := func(changed string, classes ...string) {
		t.Helper()
		e := next(t, events)
		var names []string
		for _, f := range e.Changed {
			names = append(names, strings.TrimPrefix(f, filepath.ToSlash(p.dir)+"/"))
		}
		if e.Err != nil || strings.Join(names, " ") != changed {
			t.Fatalf("changed %v, err %v; want changed %q", e.Changed, e.Err, changed)
		}
		var got []string
		for _, c := range []string{"p-1", "p-2", "p-3", "p-4"} {
			if strings.Contains(e.CSS, "."+c+" {") {
				got = append(got, c)
			}
		}
		if !slices.Equal(got, classes) {
			t.Fatalf("classes %v, want %v in\n%s", got, classes, e.CSS)
		}
	}

	// Without a config the first build fails; writing one recovers.
	if e := next(t, events); e.Err == nil || e.CSS != "" || e.Changed != nil {
		t.Fatalf("want an error for the missing config, got %+v", e)
	}
	p.write("tailwind.json", testConfig(t))
	want("a.templ input.css tailwind.json", "p-1")

	p.write("a.templ", `<p class="p-2">`) // the same size
	want("a.templ", "p-2")
	p.write("new/b.templ", `<p class="p-3">`)
	want("new/b.templ", "p-2", "p-3")
	p.write("a.templ", `<p class="p-2">text</p>`)
	want("a.templ", "p-2", "p-3")
	p.remove("new/b.templ")
	want("new/b.templ", "p-2")
	quiet(t, events)
}
