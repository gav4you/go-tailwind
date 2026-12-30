package go4wind

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// TestReadAhead: a first build finds and reads the files while a plugin loads. What happens
// to them meanwhile counts, and so does a config with other files.
func TestReadAhead(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(max(2, runtime.GOMAXPROCS(0))))
	const css = "@theme { --spacing: 1px }\n@plugin './plugin.js';\n@tailwind utilities;"
	content := func(patterns ...any) *tailwind.Obj { return tailwind.NewObj("content", patterns) }
	for name, tt := range map[string]struct {
		config  *tailwind.Obj
		happens func(p *project) // while the plugin loads
		want    string           // the classes
		isUsed  bool             // the search counts, so that there is no other one
	}{
		"nothing":                 {nil, nil, "p-1 p-2", true},
		"an edit":                 {nil, func(p *project) { p.write("sub/b.html", "p-3") }, "p-1 p-3", true},
		"a new file":              {nil, func(p *project) { p.write("sub/c.html", "p-3") }, "p-1 p-2 p-3", false},
		"a file less":             {nil, func(p *project) { p.remove("sub/b.html") }, "p-1", false},
		"a new .gitignore":        {nil, func(p *project) { p.write("sub/.gitignore", "b.html") }, "p-1", false},
		"another .gitignore":      {nil, func(p *project) { p.write(".gitignore", "out\nb.html") }, "p-1", false},
		"a config with one more":  {content("./out/d.html"), nil, "p-1 p-2 p-4", false},
		"a config with one less":  {content("!./sub/b.html"), nil, "p-1", false},
		"a config and an edit":    {content("./out/d.html"), func(p *project) { p.write("out/d.html", "p-5") }, "p-1 p-2 p-5", false},
		"a config and a new file": {content("./out/*"), func(p *project) { p.write("out/e.html", "p-6") }, "p-1 p-2 p-4 p-6", false},
	} {
		p := newProject(t, map[string]string{"app.css": css, "a.html": "p-1", "sub/b.html": "p-2", "out/d.html": "p-4", ".gitignore": "out\n"})
		if tt.config != nil {
			p.write("app.css", "@config './config.js';\n"+css)
		}
		// A search or a file counts again when something has changed right before it
		old := time.Now().Add(-time.Hour)
		for _, path := range []string{"", "sub", "out", "a.html", "sub/b.html", "out/d.html", ".gitignore"} {
			if err := os.Chtimes(p.path(path), old, old); err != nil {
				t.Fatal(err)
			}
		}
		var b *Builder
		var ahead *aheadReader
		b = NewBuilder(Options{Dir: p.dir, Input: p.path("app.css"), LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
			if r.Kind == tailwind4.ConfigModule {
				return tailwind4.Module{Base: p.dir, Config: tt.config}, nil
			}
			ahead = b.ahead
			<-ahead.hasFound
			ahead.reading.busy.Wait()
			if got := slices.Sorted(slices.Values(ahead.content.Candidates())); !slices.Equal(got, []string{"p-1", "p-2"}) {
				t.Errorf("%s: it has read %q", name, got)
			}
			if tt.happens != nil {
				tt.happens(p)
			}
			return tailwind4.Module{Plugin: &tailwind.PluginDef{}}, nil
		}})
		for i := range 2 {
			res, err := b.Build()
			if got := strings.Join(regexp.MustCompile(`\bp-\d`).FindAllString(res.CSS, -1), " "); err != nil || got != tt.want {
				t.Errorf("%s: error %v, classes %q, want %q", name, err, got, tt.want)
			}
			if i == 0 && (b.found == ahead.found) != tt.isUsed {
				t.Errorf("%s: whether the search counts is %v", name, !tt.isUsed)
			}
		}
		path := filepath.ToSlash(p.path("a.html")) // the scanner names them so, also on Windows
		if s := ahead.files[path]; s == nil || b.files[path] != s {
			t.Errorf("%s: it has read a file again", name)
		}
	}
}

// TestReadAheadErrors: when the stylesheet can't be built, nothing goes on, and the next
// build is a first one.
func TestReadAheadErrors(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(max(2, runtime.GOMAXPROCS(0))))
	files := map[string]string{"app.css": "@theme { --spacing: 1px }\n@plugin './plugin.js';\n@tailwind utilities;"}
	for i := range 200 {
		files[fmt.Sprintf("%d.html", i)] = fmt.Sprintf("p-%d", i)
	}
	p := newProject(t, files)
	broken, loaded := true, 0
	b := NewBuilder(Options{Dir: p.dir, Input: p.path("app.css"), LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
		if loaded++; broken {
			return tailwind4.Module{}, errors.ErrUnsupported
		}
		return tailwind4.Module{Plugin: &tailwind.PluginDef{}}, nil
	}})
	for _, step := range []struct {
		css  string
		want string // the error
	}{
		{"", "unsupported operation"},
		{"\n", "unsupported operation"},
		{"@source './{a';", "not valid"},
		{"@source not '0.html';", ""},
	} {
		p.write("app.css", files["app.css"]+step.css)
		res, err := b.Build()
		if step.want != "" && (err == nil || !strings.Contains(err.Error(), step.want)) || step.want == "" && (err != nil || res.Candidates < 199) {
			t.Errorf("%q: error %v, want %q", step.css, err, step.want)
		}
		if b.ahead != nil {
			t.Errorf("%q: it goes on", step.css)
		}
		broken = loaded < 2
	}
}
