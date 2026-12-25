package go4wind

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// TestStdioVite: the Vite plugin gets what npm @tailwindcss/vite makes of the same
// stylesheets, with a source map and the files to watch
// (reference/tailwind4/make-vite-fixtures.mjs).
func TestStdioVite(t *testing.T) {
	t.Parallel()
	var recorded struct {
		Version string
		Cases   []struct {
			Name  string
			Files map[string]string
			Edits []map[string]string // saved one after the other
			Talk  []json.RawMessage
			Want  []struct {
				Unchanged bool
				CSS, Map  string
				Error, At string
				Files     []string
				Globs     []string
			}
		}
	}
	ReadRecorded(t, "vite", &recorded)
	if recorded.Version != tailwind4.Version || len(recorded.Cases) == 0 {
		t.Fatalf("%d cases of Tailwind %s", len(recorded.Cases), recorded.Version)
	}

	b := startStdio(t, Options{})
	for _, c := range recorded.Cases {
		t.Run(c.Name, func(t *testing.T) {
			p := newProject(t, c.Files)
			dir := filepath.ToSlash(p.dir) // as in Vite
			short := func(name string) string {
				if runtime.GOOS == "windows" && strings.Contains(name, `\`) {
					t.Errorf("Vite has slashes in the names of files, not as in %s", name)
				}
				if name, err := filepath.Rel(p.dir, name); err == nil {
					return filepath.ToSlash(name)
				}
				return name
			}
			// What was said, without that of the plugin after its request
			var requests []stdioRequest
			var questions []fileQuestion
			answers := map[fileQuestion]string{}
			for _, line := range c.Talk {
				line = []byte(strings.ReplaceAll(string(line), "DIR", strings.Trim(asJSON(dir), `"`)))
				var q stdioQuestion
				var req stdioRequest
				if err := errors.Join(json.Unmarshal(line, &q), json.Unmarshal(line, &req)); err != nil {
					t.Fatal(err)
				}
				switch {
				case q.Find != fileQuestion{}:
					questions = append(questions, q.Find)
				case req.Vite != nil:
					requests = append(requests, req)
				default:
					answers[questions[len(questions)-1]] = req.Found
				}
			}
			for i, want := range c.Want {
				if i > 0 {
					for name, text := range c.Edits[i-1] {
						p.write(name, text)
					}
				}
				if len(requests) == 0 { // for ids that are not for the plugin
					if !want.Unchanged {
						t.Error("there was no request")
					}
					break
				}
				got := b.askWith(requests[i], func(q fileQuestion) string {
					q.Base = filepath.ToSlash(q.Base)
					found, ok := answers[q]
					if !ok {
						t.Errorf("asks for %+v", q)
					}
					return found
				})

				reason, at := "", ""
				if e := got.Error; e != nil {
					if reason = strings.ReplaceAll(filepath.ToSlash(e.Reason), dir, "DIR"); e.Line > 0 {
						file := e.File
						if file == requests[i].From {
							file = requests[i].Vite.File
						}
						at = fmt.Sprintf("%s:%d:%d", short(file), e.Line, e.Column)
					}
				}
				isOfSystem := strings.HasPrefix(want.Error, "open ") && runtime.GOOS == "windows"
				if reason != want.Error && !isOfSystem || at != want.At {
					t.Errorf("error %q at %s\nwant  %q at %s", reason, at, want.Error, want.At)
				}
				if got.Unchanged != want.Unchanged || got.CSS != want.CSS {
					t.Errorf("unchanged %v, CSS\n%s\nwant %v\n%s", got.Unchanged, got.CSS, want.Unchanged, want.CSS)
				}
				if want.Map == "" || strings.HasPrefix(want.Map, "{") { // or npm has it for a text that it changed
					var gotMap, wantMap map[string]any
					if got.Map != "" {
						if err := json.Unmarshal([]byte(got.Map), &gotMap); err != nil {
							t.Error(err)
						}
						for i, name := range gotMap["sources"].([]any) {
							if name := name.(string); filepath.IsAbs(name) {
								gotMap["sources"].([]any)[i] = short(name)
							}
						}
					}
					if want.Map != "" {
						json.Unmarshal([]byte(want.Map), &wantMap)
					}
					if !reflect.DeepEqual(gotMap, wantMap) {
						t.Errorf("source map %s\nwant %s", got.Map, want.Map)
					}
				}
				files, globs := []string{}, []string{}
				for _, file := range got.Files {
					files = append(files, short(file))
				}
				for _, g := range got.Globs {
					folder, err := filepath.Rel(filepath.FromSlash(requests[i].Dir), g.Dir)
					if err != nil {
						t.Error(err)
					}
					globs = append(globs, path.Join(filepath.ToSlash(folder), g.Glob))
				}
				slices.Sort(files)
				slices.Sort(globs)
				if !slices.Equal(files, want.Files) || !slices.Equal(globs, want.Globs) {
					t.Errorf("watches %q %q\nwant    %q %q", files, globs, want.Files, want.Globs)
				}
				if len(got.Warnings) > 0 {
					t.Errorf("warnings %q", got.Warnings)
				}
			}
		})
	}
}

// TestStdioViteQuestions: Vite says where the files are that a stylesheet names. It
// can ask for the next stylesheet before that.
func TestStdioViteQuestions(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"theme.css": "@theme { --spacing: 1px }", "own/b.css": ".b { top: 0 }"})
	request := func(name, css string) stdioRequest {
		return stdioRequest{CSS: css, From: p.path(name), Dir: p.dir, Vite: &viteRequest{File: p.path(name), Environment: "client"}}
	}
	b := startStdio(t, Options{})
	first, second := request("a.css", "@import '#theme';\n@tailwind utilities;\n.a { @apply p-1 }"), request("c.css", "@tailwind utilities;\n.c { top: 0 }")
	first.ID, second.ID = 1, 2
	b.write(first)
	b.write(second)
	if got, want := string(b.read()), `{"id":1,"find":{"kind":"css","name":"#theme","base":`+asJSON(p.dir)+"}}\n"; got != want {
		t.Errorf("asked %s\nwant  %s", got, want)
	}
	b.write(stdioRequest{ID: 1, Found: p.path("theme.css")})
	wants := map[int]string{1: "padding: var(--spacing)", 2: ".c {"}
	for range 2 {
		var got stdioAnswer
		err := json.Unmarshal(b.read(), &got)
		if want := wants[got.ID]; err != nil || got.Error != nil || want == "" || !strings.Contains(got.CSS, want) {
			t.Errorf("%v, answered %s", err, asJSON(got))
		}
		delete(wants, got.ID)
	}

	// It can fail to look
	first.ID = 3
	first.CSS = "\n@import '#other';"
	b.write(first)
	b.read()
	b.write(stdioRequest{ID: 3, Error: "no more files"})
	var got stdioAnswer
	want := stdioError{Reason: "no more files", Offset: -1, File: first.From, Line: 2, Column: 1}
	if err := json.Unmarshal(b.read(), &got); err != nil || got.Error == nil || !reflect.DeepEqual(*got.Error, want) {
		t.Errorf("an error of Vite: %v, answered %s", err, asJSON(got))
	}

	// What it doesn't know is looked for as with the command, also later
	asked := 0
	find := func(q fileQuestion) string { asked++; return "" }
	missing := request("d.css", "@import './own/b.css';\n@import './own/late.css';\n@tailwind utilities;")
	if got := b.askWith(missing, find); got.Error == nil || !strings.HasPrefix(got.Error.Reason, "Can't resolve './own/late.css'") || got.Error.Line != 2 || asked != 2 {
		t.Errorf("a missing file: %s, after %d questions", asJSON(got), asked)
	}
	p.write("own/late.css", ".late { top: 0 }")
	if got := b.askWith(missing, find); got.Error != nil || !strings.Contains(got.CSS, ".b {") || !strings.Contains(got.CSS, ".late {") {
		t.Errorf("when it is there: %s", asJSON(got))
	}

	// Plugins that are written in Go need no file, and Tailwind's stylesheets neither
	asked = 0
	if got := b.askWith(request("e.css", "@import 'tailwindcss';\n@plugin '@tailwindcss/typography';\n.e { @apply prose }"), find); got.Error != nil || asked != 0 {
		t.Errorf("with a plugin in Go: %+v, after %d questions", got.Error, asked)
	}
}

// TestStdioViteOptions: the options of a program that runs a Node build with Stdio
// count in Vite too.
func TestStdioViteOptions(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"a.html": "p-[1px]"})
	ask := func(o Options, req stdioRequest) stdioAnswer {
		t.Helper()
		req.From, req.Dir = p.path("app.css"), p.dir
		req.Vite = &viteRequest{File: req.From, Environment: "client", SourceMap: true}
		return startStdio(t, o).askWith(req, func(fileQuestion) string { return "" })
	}
	const css = "@tailwind utilities;"
	if got := ask(Options{Candidates: []string{"p-[2px]"}}, stdioRequest{CSS: css}); len(got.Files)+len(got.Globs) > 0 || !strings.Contains(got.CSS, "2px") || strings.Contains(got.CSS, "1px") || got.Map == "" {
		t.Errorf("with Candidates: %s", asJSON(got))
	}
	if got := ask(Options{Minify: true}, stdioRequest{CSS: css}); !strings.HasSuffix(got.CSS, "\n.p-\\[1px\\]{padding:1px}") || got.Map != "" {
		t.Errorf("with Minify: %s", asJSON(got))
	}
	if got := ask(Options{Version: 3}, stdioRequest{CSS: css}); !strings.Contains(got.CSS, "1px") {
		t.Errorf("with Version 3, which Vite has no plugin for: %s", asJSON(got))
	}
	loads := Options{LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
		return tailwind4.Module{Plugin: &tailwind.PluginDef{}}, nil
	}}
	if got := ask(loads, stdioRequest{CSS: "@plugin 'any';" + css}); got.Error != nil {
		t.Errorf("with LoadModule: %+v", got.Error)
	}
	p.write("a.html", "")
	if got := ask(Options{}, stdioRequest{CSS: css}); got.Error != nil || len(got.Warnings) > 0 {
		t.Errorf("without classes, where Tailwind says nothing: %s", asJSON(got))
	}
}
