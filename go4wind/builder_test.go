package go4wind

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gav4you/go4wind/internal/lightningcss"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// configJSON is Tailwind's default config with some keys changed.
func configJSON(t testing.TB, change map[string]any) string {
	t.Helper()
	b, err := os.ReadFile("../testdata/default-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	if change == nil {
		return string(b)
	}
	var cfg map[string]json.RawMessage
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	for k, v := range change {
		if cfg[k], err = json.Marshal(v); err != nil {
			t.Fatal(err)
		}
	}
	if b, err = json.Marshal(cfg); err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// testEdits runs test for some projects. The function edit changes something
// at random, and says what. The edits follow each other faster than file times
// change. With both they make a project for Tailwind 4 of one for 3, and back.
func testEdits(t *testing.T, test func(t *testing.T, o Options, both bool, edit func() string)) {
	variants, err := os.ReadFile("../testdata/templ-variants/variants.templ")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(variants), "\n")
	own := []string{"btn md:btn", "part hover:part", "u-1 group-hover:u-1", "text-brand", "p-[theme(spacing.nope)]"} // classes of the inputs, parts and configs
	inputs := []string{
		"@tailwind base;\n@tailwind components;\n@tailwind utilities;\n",
		"@tailwind utilities;\n.card { @apply p-2 hover:underline [color:red]; }\n",
		"@tailwind utilities;\n.card { @apply nope; }\n",
		".plain { color: theme('colors.red.500') }\n",
		"@import './part.css';\n@tailwind components;\n@tailwind utilities;\n@layer components { .btn { @apply p-3 hover:underline; color: theme('colors.brand', red) } }\n",
		"@tailwind utilities;\n@layer utilities { .u-1 { top: 0 } }\n@variants hover { .v { left: 0 } }\n",
		"@config './tailwind.config.json';\n@tailwind components;\n@tailwind utilities;\n",
	}
	parts := []string{
		".part { color: red }\n",
		"@layer components { .part { @apply m-1 } }\n",
		"@import './more.css';\n@layer utilities { .part { left: 0 } .u-1 { top: 1px } }\n",
		"",
		".part {",
	}
	// Some for Tailwind 4, which leaves the configs aside.
	inputs4 := []string{
		"@import 'tailwindcss';\n",
		"@import 'tailwindcss';\n@import './part.css';\n.card { @apply p-2 hover:underline; }\n",
		"@import 'tailwindcss';\n.card { @apply nope; }\n",
		"@import 'tailwindcss' source('./views/deep');\n@import './more';\n",
		"@import 'tailwindcss' source(none);\n@source './views/*.templ';\n@source not './views/b.templ';\n@source './skip';\n",
		inputs[0], inputs[4],
	}
	parts4 := []string{
		"@theme { --color-brand: red; }\n",
		"@import './more.css';\n@utility u-1 { top: 1px; }\n.part { color: var(--color-brand) }\n",
		"@custom-variant hover (&:focus);\n",
		"",
		".part {",
	}
	// Without a ConfigPath the config is the first of these files there is.
	configs := []struct{ name, text string }{
		{"tailwind.config.json", configJSON(t, map[string]any{"content": []string{"./**/*.templ", "!./skip/**"}})},
		{"tailwind.config.json", configJSON(t, map[string]any{"content": []string{"./**/*.{templ,go}"}, "darkMode": "class"})},
		{"tailwind.config.json", configJSON(t, map[string]any{"content": []string{"./views/*.templ"}, "separator": "_"})},
		{"tailwind.config.json", "{"},
		{"tailwind.config.js", "module.exports = { content: ['./**/*.templ'], safelist: ['p-7'], theme: { extend: { colors: { brand: require('./brand') } } } }"},
		{"tailwind.config.js", "module.exports = { theme: { extend: { colors: { brand: require('./brand') } } } }"},
	}
	for seed, run := range []struct {
		name          string
		pipeline      Pipeline
		both          bool
		inputs, parts []string
	}{
		{"cli", CLI, false, inputs, parts},
		{"postcss", PostCSS, false, inputs, parts},
		{"next", Next, false, inputs, parts},
		{"tailwind 4", CLI, true, inputs4, parts4},
		{"no input CSS", CLI, true, inputs4, parts4},
	} {
		t.Run(run.name, func(t *testing.T) {
			t.Parallel()
			inputs, parts := run.inputs, run.parts
			rnd := rand.New(rand.NewSource(int64(seed)))
			pick := func(from []string) string { return from[rnd.Intn(len(from))] }
			line := func() string {
				if rnd.Intn(3) == 0 {
					return pick(own)
				}
				return pick(lines)
			}
			p := newProject(t, map[string]string{
				"input.css": inputs[4], "part.css": parts[2], "more.css": ".more { top: 0 }\n",
				configs[0].name: configs[0].text, "brand.js": "module.exports = '#123456'", "views/brand.js": "module.exports = '#654321'",
			})
			o := p.options()
			o.Pipeline, o.Content, o.ConfigPath, o.InlineImports = run.pipeline, nil, "", rnd.Intn(2) == 0
			o.SourceMap = run.both
			dirs := []string{""} // where the config can be
			if run.name == "no input CSS" {
				o.Input, o.Frontend, dirs = "", []string{"views"}, []string{"", "views/"}
			}
			files := map[string][]string{}
			save := func(name string) { p.write(name, strings.Join(files[name], "\n")) }
			create := func() string {
				name := fmt.Sprintf("%s%c.%s", pick([]string{"", "views/", "views/deep/", "skip/"}), 'a'+rune(rnd.Intn(5)), pick([]string{"templ", "templ", "go"}))
				files[name] = nil
				for range rnd.Intn(8) {
					files[name] = append(files[name], line())
				}
				save(name)
				return name
			}
			for range 4 {
				create()
			}
			existing := func() string {
				var names []string
				for name := range files {
					names = append(names, name)
				}
				if len(names) == 0 {
					return create()
				}
				slices.Sort(names)
				return pick(names)
			}
			type edit struct {
				name string
				edit func() string
			}
			edits := []edit{
				{"create", create},
				{"add a line", func() string {
					name := existing()
					files[name] = append(files[name], line())
					save(name)
					return name
				}},
				{"replace a line", func() string {
					name := existing()
					if l := files[name]; len(l) > 0 {
						l[rnd.Intn(len(l))] = line()
					}
					save(name)
					return name
				}},
				{"change one letter", func() string { // so the size stays the same
					name := existing()
					for i, l := range files[name] {
						if strings.Contains(l, "font-bold") {
							files[name][i] = strings.Replace(l, "font-bold", "font-sans", 1)
							break
						}
					}
					save(name)
					return name
				}},
				{"empty", func() string {
					name := existing()
					files[name] = nil
					save(name)
					return name
				}},
				{"remove", func() string {
					name := existing()
					delete(files, name)
					p.remove(name)
					return name
				}},
				{"rename", func() string {
					from, to := existing(), fmt.Sprintf("views/r%d.templ", rnd.Intn(3))
					p.write(to, "") // makes the folder
					if err := os.Rename(p.path(from), p.path(to)); err != nil {
						t.Fatal(err)
					}
					files[to] = files[from]
					if from != to {
						delete(files, from)
					}
					return from + " to " + to
				}},
				{"touch", func() string { name := existing(); save(name); return name }},
				{"input", func() string {
					above := strings.Repeat("\n", len(files)%2) // which changes only the source map
					p.write("input.css", above+pick(inputs))
					return "input.css"
				}},
				{"imported CSS", func() string {
					if rnd.Intn(6) == 0 {
						os.Remove(p.path("part.css"))
						return "remove part.css"
					}
					name := pick([]string{"part.css", "part.css", "more.css"})
					p.write(name, pick(parts))
					return name
				}},
				{"config", func() string {
					if o.Input == "" && rnd.Intn(2) == 0 { // so that it is for Tailwind 4 now
						for _, dir := range dirs {
							for _, name := range []string{"tailwind.config.js", "tailwind.config.json", "package.json"} {
								os.Remove(p.path(dir + name))
							}
						}
						return "remove all"
					}
					dir := pick(dirs)
					if rnd.Intn(4) == 0 {
						os.Remove(p.path(dir + "tailwind.config.js"))
						return "remove " + dir + "tailwind.config.js"
					}
					c := configs[rnd.Intn(len(configs))]
					p.write(dir+c.name, c.text)
					return dir + c.name
				}},
				{"package.json", func() string {
					name := pick(dirs) + "package.json"
					p.write(name, pick([]string{"", `{"dependencies": {"tailwindcss": "^3.4"}}`}))
					return name
				}},
				{"required file", func() string {
					p.write("brand.js", pick([]string{"module.exports = 'red'", "module.exports = '#abcdef'", "module.exports = '#fedcba'", "module.exports = nope()"}))
					return "brand.js"
				}},
				{"browserslist", func() string {
					os.Remove(p.path(".browserslistrc"))
					os.Remove(p.path("package.json"))
					name := pick([]string{".browserslistrc", "package.json", "none"})
					switch name {
					case ".browserslistrc":
						p.write(name, pick([]string{"chrome 120", "chrome 20\nie 10", "> 0.1%", "nope 1"}))
					case "package.json":
						p.write(name, `{ "browserslist": `+pick([]string{`"firefox 60"`, `["safari 8", "ios 8"]`, `"last 2 versions"`})+` }`)
					}
					return name
				}},
			}

			if run.both { // Tailwind 3 reads no ignore files
				ignore := edit{"ignore file", func() string {
					name := pick([]string{".gitignore", ".gitignore", "views/.gitignore", ".ignore"})
					if rnd.Intn(4) == 0 {
						os.Remove(p.path(name))
						return "remove " + name
					}
					p.write(name, pick([]string{"", "skip/\n", "*.go\n", "/views/*\n!/views/deep\n", "a.*\nb.*\n", "deep\n"}))
					return name
				}}
				edits = append(edits, ignore, ignore, ignore)
			}
			test(t, o, run.both, func() string {
				e := edits[rnd.Intn(len(edits))]
				return e.name + " " + e.edit()
			})
		})
	}
}

// crashRe matches what guard makes of a mistake in the Go code. No input is refused like that.
var crashRe = regexp.MustCompile(`This is a mistake in go4wind`)

// TestCrash has a function crash that every question about a project calls. The answer is an error
// that says where it was.
func TestCrash(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"input.css":  `@import "tailwindcss"; @config "./tailwind.config.js";`,
		"index.html": `<p class="flex">`, "tailwind.config.js": `module.exports = { content: ["./index.html"] }`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	o := Options{Dir: dir, Input: filepath.Join(dir, "input.css"), LoadModule: func(tailwind4.ModuleRequest) (tailwind4.Module, error) {
		var none map[string]int
		none["a"] = 1
		return tailwind4.Module{}, nil
	}}
	want := regexp.MustCompile(`^go4wind: assignment to entry in nil map\nThis is a mistake in go4wind, .* and the version: go4wind/builder_test\.go:\d+, `)
	for name, ask := range map[string]func() error{
		"Build":        func() error { _, err := Build(o); return err },
		"Check":        func() error { _, err := Check(o, CheckOptions{}); return err },
		"NewSorter":    func() error { _, err := NewSorter(o); return err },
		"Sort":         func() error { _, err := Sort(o, SortOptions{}); return err },
		"Canonicalize": func() error { _, err := Canonicalize(o, CanonicalizeOptions{}); return err },
	} {
		if err := ask(); err == nil || !want.MatchString(err.Error()) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// buildDiff says how a build differs from a clean one, or "". A Builder does not
// look again for the reason why there are no classes when another file changes.
func buildDiff(got Result, gotErr error, want Result, wantErr error) string {
	for _, res := range []*Result{&got, &want} {
		res.Warnings = slices.Clone(res.Warnings)
		for i, w := range res.Warnings {
			if because := "the stylesheet has no classes, because "; strings.HasPrefix(w, because) {
				res.Warnings[i] = because
			}
		}
	}
	switch {
	case fmt.Sprint(gotErr) != fmt.Sprint(wantErr):
		return fmt.Sprintf("error %v, want %v", gotErr, wantErr)
	case crashRe.MatchString(fmt.Sprint(wantErr)):
		return fmt.Sprintf("both crash: %v", wantErr)
	case got.Version != want.Version || got.VersionReason != want.VersionReason:
		return fmt.Sprintf("Tailwind %d (%s), want %d (%s)", got.Version, got.VersionReason, want.Version, want.VersionReason)
	case wantErr != nil: // the rest is from the last one that built
	case got.SourceMap != want.SourceMap:
		return fmt.Sprintf("source map %s, want %s", got.SourceMap, want.SourceMap)
	case got.CSS != want.CSS || !slices.Equal(got.Files, want.Files) || got.Candidates != want.Candidates || !slices.Equal(got.Warnings, want.Warnings):
		return fmt.Sprintf("%d candidates in %v, want %d in %v; warnings %q, want %q; CSS\n%s\nwant\n%s",
			got.Candidates, got.Files, want.Candidates, want.Files, got.Warnings, want.Warnings, got.CSS, want.CSS)
	}
	return ""
}

// TestBuilderEdits: after every edit of a project, a Builder gives what a
// clean build of the files gives, byte for byte, or the same error.
func TestBuilderEdits(t *testing.T) {
	testEdits(t, func(t *testing.T, o Options, both bool, edit func() string) {
		b := NewBuilder(o)
		var last Result
		var lastErr error
		versions := map[int]int{}
		did := "the start"
		for i := range 200 {
			rev := b.rev
			got, gotErr := b.Build()
			want, wantErr := Build(o)
			if diff := buildDiff(got, gotErr, want, wantErr); diff != "" {
				t.Fatalf("after edit %d (%s): %s", i, did, diff)
			}
			if gotErr != nil && (got.CSS != last.CSS || !slices.Equal(got.Files, last.Files)) {
				t.Fatalf("after edit %d (%s): not the last result that built", i, did)
			}
			versions[got.Version]++
			if i > 0 && got.CSS != last.CSS && fmt.Sprint(gotErr) == fmt.Sprint(lastErr) && len(b.changedSince(rev)) == 0 {
				t.Fatalf("after edit %d (%s): new CSS, but no file that Watch can report", i, did)
			}
			last, lastErr = got, gotErr
			did = edit()
		}
		if both && (versions[3] < 10 || versions[4] < 10) {
			t.Errorf("builds for each version: %v", versions)
		}
	})
}

// TestWatchEdits: soon after every edit, Watch reports what a clean build gives.
// Only a new file far from the others needs one of the regular searches.
func TestWatchEdits(t *testing.T) {
	testEdits(t, func(t *testing.T, o Options, both bool, edit func() string) {
		w := calmWatch{watcher: watcher{b: NewBuilder(o)}}
		var files []string
		did, ignored := "the start", 0
		for i := range 100 {
			want, wantErr := Build(o)
			d := w.diff(want, wantErr)
			if d != "" && strings.Contains(did, " views/deep/") {
				w.next = time.Time{}
				w.search()
				d = w.diff(want, wantErr)
			}
			if d != "" {
				t.Fatalf("after edit %d (%s): %s", i, did, d)
			}
			if strings.HasPrefix(did, "ignore file ") && !slices.Equal(files, want.Files) {
				ignored++
			}
			files, did = want.Files, edit()
		}
		if both && ignored < 2 {
			t.Errorf("%d edits of an ignore file made a difference", ignored)
		}
	})
}

// calmWatch is a Watch that looks until nothing moves any more.
type calmWatch struct {
	watcher
	last Event
}

func (w *calmWatch) untilCalm() Event {
	for calm := 0; calm < 2; calm++ {
		e, report, wait := w.look()
		if report {
			w.last = e
		}
		if report || wait == pause {
			calm = -1
		}
	}
	return w.last
}

// diff says how the last event differs from a clean build.
func (w *calmWatch) diff(want Result, wantErr error) string {
	w.untilCalm()
	want.VersionReason = w.last.VersionReason // no news
	if want.Version == 0 {
		want.Version = w.last.Version // that of the stylesheet that is gone
	}
	return buildDiff(w.last.Result, w.last.Err, want, wantErr)
}

// TestBuilderSameTime: a save that leaves the size and the time of a file as
// they were is seen, because file systems keep times in steps.
func TestBuilderSameTime(t *testing.T) {
	p := newProject(t, map[string]string{
		"input.css": "@tailwind utilities;\n", "tailwind.json": configJSON(t, nil), "a.templ": "p-1",
	})
	b := NewBuilder(p.options())
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	defer func() { clock = time.Now }()
	at := time.Now().Truncate(time.Second)
	for later, at := range map[time.Duration]time.Time{
		1900 * time.Millisecond: at,
		90 * time.Millisecond:   at.Add(500 * time.Millisecond),
	} {
		clock = func() time.Time { return at.Add(later) }
		for _, class := range []string{"p-2", "p-3", "p-4"} {
			p.write("a.templ", class)
			if err := os.Chtimes(p.path("a.templ"), at, at); err != nil {
				t.Fatal(err)
			}
			if res, err := b.Build(); err != nil || !strings.Contains(res.CSS, "."+class+" {") {
				t.Errorf("saved %s at %v: err %v, CSS\n%s", class, at, err, res.CSS)
			}
		}
	}
}

// TestBuilderSkips: the minifier, which takes the longest, does not run
// again when an edit leaves Tailwind's output as it was.
func TestBuilderSkips(t *testing.T) {
	saved := runLightningCSS
	defer func() { runLightningCSS = saved }()
	runs := 0
	runLightningCSS = func(css string, targets lightningcss.Targets) (lightningcss.Output, error) {
		runs++
		if strings.Contains(css, ".p-9") {
			panic("not ported")
		}
		return saved(css, targets)
	}
	p := newProject(t, map[string]string{
		"input.css": "@tailwind utilities;\n", "tailwind.json": configJSON(t, nil), "a.templ": "p-1", "b.templ": "text",
	})
	o := p.options()
	o.Pipeline = Next
	b := NewBuilder(o)
	for i, step := range []struct {
		text string // of b.templ
		runs int
		fail bool
	}{
		{"text", 1, false},
		{"text", 1, false},
		{"other text p-1", 1, false},
		{"p-2", 2, false},
		{"p-2 text", 2, false},
		{"p-9", 3, true},
		{"p-9", 3, true},
		{"p-2 text", 3, false},
	} {
		p.write("b.templ", step.text)
		res, err := b.Build()
		if runs != step.runs || (err != nil) != step.fail || !strings.Contains(res.CSS, ".p-1") {
			t.Errorf("step %d: %d runs, err %v, want %d runs; CSS %s", i, runs, err, step.runs, res.CSS)
		}
	}
}

// In all tests but the next one, no program has a plugin of its own.
func init() { hasRegistered = func() bool { return false } }

// TestBuilderSkips4: with Tailwind 4, an edit that leaves the classes as they were gives
// the last stylesheet again, and the same warnings. A plugin that a program has in Go can
// do something else each time, so it is asked again.
func TestBuilderSkips4(t *testing.T) {
	before := hasRegistered
	hasRegistered = tailwind4.HasRegistered
	defer func() { hasRegistered = before }()
	icons := []any{"icon-a"}
	tailwind4.RegisterPlugin("test-icons", func(*tailwind.Obj) (*tailwind.PluginDef, error) {
		return &tailwind.PluginDef{Handler: func(api *tailwind.PluginAPI) {
			for _, icon := range icons {
				api.AddUtilities(tailwind.NewObj("."+icon.(string), tailwind.NewObj("color", "red")), nil)
			}
		}}, nil
	})
	const css = "@import 'tailwindcss/utilities';\n@import url(x.css) layer(x)\n;* { padding: 0 }"
	for _, tt := range []struct {
		name, css string
		every     bool // each edit compiles it again, and otherwise none
	}{
		{"alone", css, false},
		{"with a plugin", css + "@plugin 'test-icons';", true},
	} {
		p := newProject(t, map[string]string{"input.css": tt.css, "a.html": "p-1", "b.html": "text"})
		o := Options{Dir: p.dir, Input: p.path("input.css"), Version: 4}
		b := NewBuilder(o)
		builds := 0
		for i, text := range []string{ // of b.html
			"text", // the first one compiles it to know where the files are
			"text",
			"other text p-1",
			"p-2 icon-b",
			"icon-b, p-2 again",
			"hover:text p-2", // no class, but a variant
			"text",
			"--spacing",
			"icon-b",
		} {
			p.write("b.html", text)
			if i == 8 {
				icons = append(icons, "icon-b")
			}
			got, err := b.Build()
			want, wantErr := Build(o)
			if diff := buildDiff(got, err, want, wantErr); diff != "" {
				t.Errorf("%s, step %d: %s", tt.name, i, diff)
			}
			e := b.engine.(*tailwind4Engine)
			if i == 0 {
				compile := e.compile
				e.compile = func() (*tailwind4.Compiler, error) {
					builds++
					return compile()
				}
				continue
			}
			if isNew := builds > 0; isNew != (tt.every && i > 1) {
				t.Errorf("%s, step %d: compiled %d times", tt.name, i, builds)
			}
			builds = 0
		}
	}
}

// TestPrograms: class names in a compiled program don't count. It can be in the
// folder of its pages, and it is full of words that are class names too.
func TestPrograms(t *testing.T) {
	for _, o := range []Options{{Version: 3, Content: []string{"./**/*"}}, {Version: 4}} {
		p := newProject(t, map[string]string{"page.html": "p-1"})
		o.Dir = p.dir
		b := NewBuilder(o)
		for _, step := range []struct{ app, want string }{
			{"#!/bin/sh\necho p-2", "p-1 p-2"},
			{"\x7fELF\x02\x01\x01 p-2 p-3", "p-1"},
			{"MZ is not enough for a program: p-3", "p-1 p-3"},
			{"MZ\x90\x00 PE\x00\x00 p-3", "p-1"},
		} {
			p.write("app", step.app)
			res, err := b.Build()
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(regexp.MustCompile(`p-\d`).FindAllString(res.CSS, -1), " "); got != step.want {
				t.Errorf("Tailwind %d, %q: got %s, want %s", o.Version, step.app, got, step.want)
			}
		}
	}
}

// TestBuilderCandidates: with Candidates no content is read, and edits of the
// config and the input CSS still count.
func TestBuilderCandidates(t *testing.T) {
	p := newProject(t, map[string]string{
		"input.css": "@tailwind utilities;\n", "tailwind.json": configJSON(t, nil), "a.templ": "p-1",
	})
	o := p.options()
	o.Candidates = []string{"p-2", "hover:p-3"}
	b := NewBuilder(o)
	for _, input := range []string{"@tailwind utilities;\n", ".x{color:red}\n@tailwind utilities;\n"} {
		p.write("input.css", input)
		got, err := b.Build()
		if err != nil {
			t.Fatal(err)
		}
		if want, err := Build(o); err != nil || got.CSS != want.CSS || got.Files != nil || got.Candidates != 2 {
			t.Errorf("got %+v, want %+v (err %v)", got, want, err)
		}
		if strings.Contains(got.CSS, ".x") != strings.Contains(input, ".x") || !strings.Contains(got.CSS, ".p-2") || strings.Contains(got.CSS, ".p-1") {
			t.Errorf("unexpected CSS\n%s", got.CSS)
		}
	}
}

// TestInputs: a build says which files it read besides those with classes, also when it
// failed.
func TestInputs(t *testing.T) {
	const page = `
-- a.html --
<p class="flex">
-- css/b.css --
.b { color: red }
-- colors.js --
module.exports = { a: 'red' }
`
	for _, tt := range []struct{ name, files, want string }{
		{"Tailwind 4", page + "-- css/app.css --\n@import 'tailwindcss';\n@import './b.css';\n@config '../tw.js';\n@plugin 'daisyui';\n@plugin 'x';\n" +
			"-- tw.js --\nmodule.exports = { theme: { colors: require('./colors') } }\n-- node_modules/x/index.js --\nmodule.exports = () => {}\n", "colors.js css/app.css css/b.css tw.js"},
		{"Tailwind 3", page + "-- css/app.css --\n@import './b.css';\n@tailwind utilities;\n" +
			"-- tailwind.config.js --\nmodule.exports = { content: ['*.html'], theme: { colors: require('./colors') } }\n", "colors.js css/app.css css/b.css tailwind.config.js"},
		{"a mistake", page + "-- css/app.css --\n@import 'tailwindcss';\n@import './b.css';\na { @apply nix; }\n", "css/app.css css/b.css"},
		{"a mistake in a config", page + "-- css/app.css --\n@tailwind utilities;\n-- tailwind.config.js --\nmodule.exports = {\n", "css/app.css tailwind.config.js"},
	} {
		o := writeProject(t, tt.files)
		o.ConfigPath, o.Content, o.Input = "", nil, filepath.Join(o.Dir, "css/app.css")
		res, err := Build(o)
		if isMistake := strings.HasPrefix(tt.name, "a mistake"); (err != nil) != isMistake {
			t.Errorf("%s: error %v", tt.name, err)
		}
		if got := strings.ReplaceAll(strings.Join(res.Inputs, " "), filepath.ToSlash(o.Dir)+"/", ""); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.name, got, tt.want)
		}
	}
}

// TestBuildersAtOnce: Builders of every pipeline can work at the same time,
// and so can the callers of one. Run it with -race.
func TestBuildersAtOnce(t *testing.T) {
	p := newProject(t, map[string]string{
		"input.css": "@tailwind base;\n@tailwind utilities;\n.a{@apply select-none}\n", "tailwind.json": configJSON(t, nil), "a.templ": "p-1",
	})
	var wg sync.WaitGroup
	for _, pipeline := range []Pipeline{CLI, PostCSS, Next} {
		o := p.options()
		o.Pipeline = pipeline
		shared := NewBuilder(o)
		for range 2 {
			for _, b := range []*Builder{shared, NewBuilder(o)} {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for range 3 {
						if _, err := b.Build(); err != nil {
							t.Error(err)
						}
					}
				}()
			}
		}
	}
	for _, text := range []string{"p-1 backdrop-blur", "p-1 hover:p-2", "p-1 sm:p-3"} {
		p.write("a.templ", text)
	}
	wg.Wait()
}

// BenchmarkBuilder is what a save costs, next to a clean build: in a small
// templ project, and in one with the input CSS and all the classes of Postiz
// (75,850 candidates in 741 files).
func BenchmarkBuilder(b *testing.B) {
	read := func(name string) string {
		text, err := os.ReadFile("../testdata/" + name)
		if err != nil {
			b.Fatal(err)
		}
		return string(text)
	}
	small := map[string]string{"tailwind.json": configJSON(b, nil), "input.css": "@tailwind base;\n@tailwind components;\n@tailwind utilities;\n"}
	for _, name := range []string{"page.templ", "classes.go", "components/button.templ", "components/button_templ.go"} {
		small["views/"+name] = read("templ/" + name)
	}
	large := map[string]string{"tailwind.json": read("postiz-resolved-config.json"), "input.css": read("ref/global.min.css")}
	for i, line := range strings.Split(read("candidates-hit.txt")+read("candidates-miss.txt"), "\n") {
		large[fmt.Sprintf("views/%d.templ", i%741)] += line + "\n"
	}
	large4 := maps.Clone(large)
	delete(large4, "tailwind.json")
	large4["input.css"] = `@import "tailwindcss";`
	for _, project := range []struct {
		name    string
		files   map[string]string
		plugins []string
	}{
		{"small", small, nil},
		{"large", large, []string{"tailwind-scrollbar", "tailwindcss-rtl"}},
		{"large4", large4, nil},
	} {
		p := newProject(b, project.files)
		for _, pipeline := range []Pipeline{CLI, PostCSS, Next} {
			o := p.options()
			if project.files["tailwind.json"] == "" {
				o = Options{Dir: p.dir, Input: o.Input}
			}
			o.Pipeline, o.Plugins = pipeline, project.plugins
			builder := NewBuilder(o)
			for _, save := range []struct {
				name string
				text func(i int) string // of the file that is saved, or nil for a clean build
			}{
				{"clean", nil},
				{"new class", func(i int) string { return fmt.Sprintf("<p class=\"p-[%dpx]\">", 1000+i) }},
				{"new text", func(i int) string { return fmt.Sprintf("<p>text %d", i) }},
			} {
				b.Run(fmt.Sprintf("%s/%s/%s", project.name, pipeline, save.name), func(b *testing.B) {
					build := func() (Result, error) { return Build(o) }
					if save.text != nil {
						build = builder.Build
					}
					if _, err := build(); err != nil {
						b.Fatal(err)
					}
					for i := 0; b.Loop(); i++ {
						if save.text != nil {
							p.write("views/saved.templ", save.text(i))
						}
						if _, err := build(); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
		}
	}
}
