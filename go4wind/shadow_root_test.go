package go4wind

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

// TestShadowRoot: the import for a shadow root works in files, in texts and in all plugins
// for Node builds. There is no file for it.
func TestShadowRoot(t *testing.T) {
	t.Parallel()
	const css = "@import \"tailwindcss\";\n@import \"go4wind/shadow-root.css\";\n.card { @apply shadow-lg; }"
	const page = `<p class="border translate-x-4">`
	p := newProject(t, map[string]string{"css/app.css": css, "a.html": page})
	name := p.path("css/app.css")
	want, err := Build(Options{Dir: p.dir, Input: name, Optimize: true, SourceMap: true})
	if err != nil {
		t.Fatal(err)
	}
	const values = "@layer properties {\n  :host, *, :before, :after, ::backdrop {\n    --tw-translate-x: 0;"
	if !strings.Contains(want.CSS, values) || strings.Contains(want.CSS, "-moz-orient") || len(want.Warnings) > 0 {
		t.Errorf("warnings %q, CSS\n%s", want.Warnings, want.CSS)
	}
	if !slices.Equal(want.Inputs, []string{filepath.ToSlash(name)}) && !slices.Equal(want.Inputs, []string{name}) {
		t.Errorf("it is made of %q", want.Inputs)
	}
	text, err := BuildText(TextOptions{CSS: css, Content: []string{page}, Optimize: true})
	if err != nil || text.CSS != want.CSS {
		t.Errorf("from texts: error %v, CSS\n%s", err, text.CSS)
	}
	b := startStdio(t, Options{})
	for tool, req := range map[string]stdioRequest{
		"PostCSS": {Tree: treeOf(t, css, name)},
		"Vite":    {CSS: css, Vite: &viteRequest{File: name, Environment: "client"}},
		"webpack": {CSS: css, Webpack: &webpackRequest{File: name}},
		"Bun":     {CSS: css, Bundler: &bundlerRequest{}},
	} {
		req.From, req.Dir, req.Optimize = name, p.dir, true
		got := b.askWith(req, func(q fileQuestion) string {
			t.Errorf("%s: it asks where %s is", tool, q.Name)
			return ""
		})
		if got.Error != nil || strings.TrimSpace(got.CSS) != strings.TrimSpace(want.CSS) {
			t.Errorf("%s: %+v, CSS\n%s\nwant\n%s", tool, got.Error, got.CSS, want.CSS)
		}
		if files := strings.Join(got.Files, " "); filepath.ToSlash(files) != filepath.ToSlash(p.path("a.html")) {
			t.Errorf("%s: it watches %s", tool, files)
		}
	}
}

// TestShadowRootInBrowser: in Chrome, all classes look the same in a shadow root as on a page
// when the stylesheet has the line for it, one at a time and several in elements inside each
// other. Without that line thousands don't. It runs only when CHROME names a browser.
func TestShadowRootInBrowser(t *testing.T) {
	if os.Getenv("CHROME") == "" {
		t.Skip("there is no browser in CHROME")
	}
	for name, line := range map[string]string{"with": `@import "go4wind/shadow-root.css";`, "without": ""} {
		c, err := tailwind4.Compile(`@import "tailwindcss";`+line, tailwind4.Options{})
		if err != nil {
			t.Fatal(err)
		}
		classes := c.ClassList()
		css, err := c.Build(classes)
		if err != nil {
			t.Fatal(err)
		}
		var pieces []string
		for _, class := range classes {
			pieces = append(pieces, `<p class="`+class+`">text <b>bold</b></p>`)
		}
		r := rand.New(rand.NewPCG(1, 2))
		some := func() string {
			return fmt.Sprintf(`class="%s %s %s"`, classes[r.IntN(len(classes))], classes[r.IntN(len(classes))], classes[r.IntN(len(classes))])
		}
		for range 5000 {
			pieces = append(pieces, `<div `+some()+`><p `+some()+`>text <b `+some()+`>bold</b></p></div>`)
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			q := question{CSS: css, Width: 800, Look: "shadow root"}
			for i := 0; i < len(pieces); i += 100 {
				q.Groups = append(q.Groups, pieces[i:min(i+100, len(pieces))])
			}
			single, several, first := 0, 0, ""
			for i, group := range q.ask(t) {
				for k, answer := range group {
					if answer == "" {
						continue
					}
					if first == "" {
						first = ", first " + pieces[i*100+k] + ": " + answer
					}
					if i*100+k < len(classes) {
						single++
					} else {
						several++
					}
				}
			}
			text := fmt.Sprintf("%d of %d classes look different, and %d of 5000 pieces with nine%s", single, len(classes), several, first)
			t.Log(text)
			if line != "" && single+several > 0 || line == "" && single < 5000 {
				t.Error(text)
			}
		})
	}
}
