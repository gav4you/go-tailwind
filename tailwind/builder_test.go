package tailwind

import (
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"unsafe"
)

// orderSensitive are candidates whose place in the sheet depends on the
// others: arbitrary variants and properties, equal sort keys, and ones that
// come to nothing after they registered something.
var orderSensitive = strings.Fields(`
	[color:red] ![color:red] hover:[color:red] [color:blue] ![color:blue] [mask-type:luminance]
	[&>*]:p-1 [&>*]:p-2 [&_p]:p-1 [&_p]:[color:red] [&:hover]:p-1 [@media_print]:p-1 [@media(min-width:100px)]:p-1
	[&>*]:[&_p]:p-1 [&_p]:[&>*]:p-1 hover:[&>*]:p-1 [&>*]:hover:p-1 group-[.x]:[&_a]:p-1
	p-1 p-2 p-10 p-[1px] p-[10px] p-[2px] -m-1 -m-[1px] m-[1px]
	min-[100px]:p-1 min-[50px]:p-1 max-[100px]:p-1 max-[50px]:p-1 sm:p-1 md:p-1 max-md:p-1
	supports-[display:grid]:p-1 data-[a=b]:p-1 aria-[c=d]:p-1 group-hover/x:p-1 peer-[.y]/z:p-1
	bg-red-500 bg-red-500/50 bg-[red] bg-[url(x.png)] text-[red] text-[1px] text-[var(--x)] text-sm/6
	container md:container space-x-1 divide-y placeholder:p-1 before:p-1 after:content-['x'] animate-spin
	[nope]:p-1 [&]:nope [a:b [x]:[y:z] nope:[color:red] nope words of prose.
	hidden flex block grow transition blur-sm backdrop-blur select-none appearance-none
`)

const applyCSS = `@tailwind base;
@tailwind components;
.card { @apply p-2 [color:red] ![color:red] hover:[color:red] [&>*]:p-1 md:flex; margin: theme(spacing.4) }
@media (min-width: 1px) { .card { color: theme('colors.red.500') } }
@tailwind utilities;
.btn { @apply card p-[3px] [&_p]:p-1 select-none !important }
@screen md { .btn { top: 0 } }
`

// layersCSS has rules of its own to generate, some of them in another file.
const layersCSS = `@charset "utf-8";
@import "./more.css" screen;
@import "./cards.css";
@tailwind base;
@layer base { h1, .title { @apply p-2; color: theme('colors.red.500') } }
@tailwind components;
@layer components {
  .btn, .link { color: red }
  .btn:hover { @apply card hover:[&>*]:p-1 }
  @media (min-width: 1px) { .btn .icon { @apply m-1 } }
}
@tailwind utilities;
@layer utilities { .tight { letter-spacing: -1px } .tight { top: 0 } }
@variants hover { .old { color: blue } }
.own { @apply btn md:tight select-none }
`

var layersFiles = map[string]string{
	"more.css":  ".more { margin: theme(spacing.4) }",
	"cards.css": "@layer components { .card { @apply p-2 [color:red] ![color:red] md:flex } .card > .x-1 { color: red } }",
}

var layersClasses = strings.Fields(`
	btn link title icon card more tight old x-1 own h1 hover:card md:btn !card [&>*]:card group-hover:tight
	[&_p]:tight hover:[&>*]:btn md:old !tight -tight btn/50 hover:x-1 md:title sm:hover:card peer-hover:link
`)

// TestBuilder: a Builder gives what a clean build gives, byte for byte,
// whatever candidates came and went before.
func TestBuilder(t *testing.T) {
	cfg, err := LoadResolvedConfigFile("../testdata/default-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	variants, err := ExtractFiles(cfg, []string{"../testdata/templ-variants/variants.templ"})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Plugins = append(cfg.Plugins, func(api *PluginAPI) { // then duration-[1s] is ambiguous
		api.MatchUtilities([]NamedUtility{{Name: "duration", Fn: func(value, _ any) []*Obj {
			return []*Obj{NewObj("animationDuration", value)}
		}}}, MatchOptions{})
	})
	oneFile := strings.Replace(layersCSS, `@import "./cards.css";`, "", 1) + layersFiles["cards.css"]
	for name, test := range map[string]struct {
		css  string
		opts Options
	}{
		"postcss":                  {applyCSS, Options{PostCSS: true}},
		"cli":                      {applyCSS, Options{Autoprefixer: true}},
		"cli without autoprefixer": {applyCSS, Options{}},
		"layers, postcss":          {oneFile, Options{PostCSS: true}},
		"layers, inline imports":   {layersCSS, Options{PostCSS: true, InlineImports: true}},
		"layers, cli":              {layersCSS, Options{Autoprefixer: true}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			css, opts := test.css, test.opts
			reads, warnings := 0, []string(nil)
			opts.From = "/css/input.css"
			opts.Warn = func(message string) { warnings = append(warnings, message) }
			opts.ReadFile = func(path string) ([]byte, error) {
				reads++
				if text, ok := layersFiles[filepath.Base(path)]; ok {
					return []byte(text), nil
				}
				return nil, fs.ErrNotExist
			}
			rnd := rand.New(rand.NewSource(1))
			pool := make([]string, 0, len(variants))
			for c := range variants {
				pool = append(pool, c)
			}
			slices.Sort(pool)
			rnd.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
			pool = append(pool[:100], orderSensitive...)
			pool = append(pool, "duration-[1s]", "md:duration-[2s]")
			if css != applyCSS {
				pool = append(pool, layersClasses...)
			}

			b := NewBuilder(cfg, css, opts)
			on := map[string]bool{}
			for round := range 60 {
				var toggled []string
				for range 1 + rnd.Intn(12) {
					c := pool[rnd.Intn(len(pool))]
					on[c] = !on[c]
					toggled = append(toggled, c)
				}
				var cands []string
				for c, ok := range on {
					if ok {
						cands = append(cands, c)
					}
				}
				reads, warnings = 0, nil
				got, err := b.Build(cands)
				if err != nil {
					t.Fatal(err)
				}
				if round > 0 && reads > 0 {
					t.Fatalf("round %d read imported files again", round)
				}
				gotWarnings := warnings
				warnings = nil
				want, err := BuildWith(cfg, css, cands, opts)
				if err != nil {
					t.Fatal(err)
				}
				if got != want {
					t.Fatalf("round %d, after toggling %q: %s", round, toggled, firstDiff(got, want))
				}
				if !slices.Equal(gotWarnings, warnings) {
					t.Fatalf("round %d: warnings %q, want %q", round, gotWarnings, warnings)
				}
			}
		})
	}
}

func firstDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range min(len(g), len(w)) {
		if g[i] != w[i] {
			from := max(0, i-3)
			return "first difference in line " + strings.Join(append([]string{"", "got:"}, append(g[from:min(len(g), i+4)], append([]string{"want:"}, w[from:min(len(w), i+4)]...)...)...), "\n")
		}
	}
	return "one is longer"
}

// TestSheet builds sheets that share a config in turns. Each gives what it
// gives alone, also when a safelist pattern matches a class of its @layer.
func TestSheet(t *testing.T) {
	cfg, err := ResolveConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Safelist, cfg.SafelistPatterns = []string{"m-1"}, []SafelistPattern{{Pattern: "^(card|p-1$)"}}
	opts := Options{PostCSS: true}
	first := NewBuilder(cfg, directives, opts)
	sheets := map[string]*Builder{directives: first}
	for _, css := range []string{
		directives + "@layer utilities { .card-a { top: 0 } .m-1 { left: 0 } }",
		directives + "@layer components { .card-b { @apply p-1 card-c } .card-c { top: 1px } }",
		directives + ".x { @apply m-1 }",
		".y { @apply p-1 }",
	} {
		sheets[css] = first.Sheet(css, opts)
	}
	for _, candidates := range [][]string{nil, {"card-a", "md:card-b", "p-2"}, {"p-2", "hover:m-1"}, nil} {
		for css, b := range sheets { // in any order
			want, err := BuildWith(cfg, css, candidates, opts)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := b.Build(candidates); err != nil || got != want {
				t.Errorf("%q with %s: %v\n%s\nwant\n%s", css, candidates, err, got, want)
			}
		}
	}
}

// TestPluginsRunOnce: the plugins of a config run once for all stylesheets, or twice if one asks
// which kind of build it is. No stylesheet gets what another one adds.
func TestPluginsRunOnce(t *testing.T) {
	for _, asks := range []bool{false, true} {
		cfg, err := ResolveConfig(nil)
		if err != nil {
			t.Fatal(err)
		}
		runs := 0
		cfg.Plugins = append(cfg.Plugins, func(api *PluginAPI) {
			runs++
			name := ".all"
			if asks && !api.isCommand() {
				name = ".postcss"
			}
			for _, side := range []string{"top", "left", "right"} { // a list with room for one more
				api.AddUtilities(NewObj(name, NewObj(side, "0")), nil)
			}
			api.warn("it runs")
			api.MatchUtilities([]NamedUtility{{Name: "tab", Fn: func(value, _ any) []*Obj {
				api.warn("tab " + value.(string))
				return []*Obj{NewObj("tabSize", value)}
			}}}, MatchOptions{})
		})
		const own = "@tailwind utilities; @layer utilities { .all { color: %s } .postcss { color: %[1]s } .%[1]s { top: 0 } }"
		sheets := []struct {
			css     string
			postcss bool
		}{
			{"@tailwind utilities;", false},
			{fmt.Sprintf(own, "red"), false},
			{fmt.Sprintf(own, "blue"), false},
			{"@tailwind utilities; .x { @apply p-1 }", false},
			{"@tailwind utilities;", true},
			{fmt.Sprintf(own, "green"), true},
		}
		classes := strings.Fields("all postcss red blue green tab-[1] hover:tab-[2]")
		var want []string
		for _, sheet := range sheets {
			css, err := BuildWith(cfg, sheet.css, classes, Options{PostCSS: sheet.postcss})
			if err != nil {
				t.Fatal(err)
			}
			want = append(want, css)
		}
		ordered := []string{"[&_a]:p-1", "[&_z]:p-1"}
		wantOrder, err := BuildWith(cfg, sheets[0].css, ordered, Options{})
		if err != nil {
			t.Fatal(err)
		}

		runs = 0
		said := make([]string, len(sheets)+1)
		options := func(i int) Options {
			return Options{PostCSS: i < len(sheets) && sheets[i].postcss, Warn: func(message string) { said[i] += message + ", " }}
		}
		first := NewBuilder(cfg, "", options(len(sheets)))
		builders := make([]*Builder, len(sheets))
		for i, sheet := range sheets {
			builders[i] = first.Sheet(sheet.css, options(i))
		}
		for _, some := range [][]string{classes[:2], classes[:5], classes} { // with rules that have to come again
			for i, b := range builders {
				got, err := b.Build(some)
				if err != nil {
					t.Fatal(err)
				}
				if len(some) == len(classes) && got != want[i] {
					t.Errorf("%s: %s", sheets[i].css, firstDiff(got, want[i]))
				}
				b.kept.matches = nil
			}
		}
		ctx := first.Context()
		if _, err := ctx.ClassOrder([]string{"[&_z]:tab-[1]", "[&_a]:tab-[1]"}); err != nil {
			t.Fatal(err)
		}
		if got, err := first.Sheet(sheets[0].css+" ", Options{}).Build(ordered); err != nil || strings.TrimSpace(got) != strings.TrimSpace(wantOrder) {
			t.Errorf("after a question about other classes: %v, %s", err, firstDiff(got, wantOrder))
		}
		var has []string
		for _, class := range append(classes, "tab-[3]") {
			if ctx.HasClass(class) {
				has = append(has, class)
			}
		}
		static, wantRuns, wantSaid := "all", 1, "it runs, "
		if asks {
			static, wantRuns, wantSaid = "postcss", 2, "it runs, it runs, "
		}
		if want := []string{static, "tab-[1]", "hover:tab-[2]", "tab-[3]"}; !slices.Equal(has, want) {
			t.Errorf("the config has %q, want %q", has, want)
		}
		e, err := first.Editor(sheets[1].css, Options{})
		if err != nil {
			t.Fatal(err)
		}
		for class, want := range map[string]bool{"all": true, "red": true, "blue": false, "tab-[4]": true} {
			if css := e.CSS(class); (css != nil) != want {
				t.Errorf("the editor has %s: %v", class, css)
			}
		}
		if e.context().builder != nil {
			t.Error("the editor keeps the rules of all classes")
		}

		if runs != wantRuns {
			t.Errorf("the plugin ran %d times, want %d", runs, wantRuns)
		}
		if got := said[len(sheets)]; got != wantSaid {
			t.Errorf("the first Builder got %q, want %q", got, wantSaid)
		}
		for i := range sheets {
			if want := "tab 1, tab 2, "; said[i] != want {
				t.Errorf("stylesheet %d got %q, want %q", i, said[i], want)
			}
		}
	}
}

// TestBuilderKeeps: rules are generated once, and candidates that generate
// none do not cause a build. Only its warnings come again.
func TestBuilderKeeps(t *testing.T) {
	cfg, err := LoadResolvedConfigFile("../testdata/default-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	warnings := 0
	b := NewBuilder(cfg, "@tailwind utilities; @layer utilities { .own { @apply p-1 } } @import 'x';", Options{
		PostCSS: true, Warn: func(string) { warnings++ },
	})
	build := func(cands ...string) string {
		t.Helper()
		warnings = 0
		out, err := b.Build(cands)
		if err != nil {
			t.Fatal(err)
		}
		if warnings != 1 {
			t.Errorf("%d warnings, want 1", warnings)
		}
		return out
	}
	out, rules := build("p-1", "hover:p-2", "prose"), b.kept.matches["hover:p-2"]
	if len(rules) != 1 {
		t.Fatalf("hover:p-2 has %d kept rules, want 1", len(rules))
	}
	if again := build("hover:p-2", "other", "words", "p-1"); unsafe.StringData(again) != unsafe.StringData(out) {
		t.Error("built again although the same candidates generate rules")
	}
	if more := build("p-1", "hover:p-2", "p-3"); !strings.Contains(more, ".p-3") {
		t.Errorf("no p-3 in\n%s", more)
	}
	if b.kept.matches["hover:p-2"][0] != rules[0] {
		t.Error("the rules of hover:p-2 were generated again")
	}
	if back := build("p-1", "hover:p-2"); back != out {
		t.Errorf("got\n%s\nwant\n%s", back, out)
	}
}

// TestBuilderError: a failed build does not disturb the next one.
func TestBuilderError(t *testing.T) {
	cfg, err := LoadResolvedConfigFile("../testdata/default-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	b := NewBuilder(cfg, "@tailwind utilities; .a { @apply nope }", Options{PostCSS: true})
	for range 2 {
		if _, err := b.Build([]string{"p-1"}); err == nil || !strings.Contains(err.Error(), "`nope` class does not exist") {
			t.Fatalf("got error %v", err)
		}
	}
}

// TestContent: Content holds the candidates ExtractFiles collects from the
// same files, whatever was edited before.
func TestContent(t *testing.T) {
	cfg, err := LoadResolvedConfigFile("../testdata/default-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	var pool []string
	for _, f := range []string{"page.templ", "classes.go", "components/button.templ", "components/button_templ.go"} {
		b, err := os.ReadFile("../testdata/templ/" + f)
		if err != nil {
			t.Fatal(err)
		}
		pool = append(pool, strings.Split(string(b), "\n")...)
	}
	pool = append(pool, "", "  ", "<p class:hidden={x}>", "<p class='p-1'>\r")

	dir := t.TempDir()
	rnd := rand.New(rand.NewSource(1))
	names := []string{"a.templ", "b.go", "c.svelte"}
	texts := map[string][]string{}
	c := NewContent(cfg)
	for round := range 150 {
		name := names[rnd.Intn(len(names))]
		path := filepath.Join(dir, name)
		if lines, ok := texts[name]; ok && rnd.Intn(8) == 0 {
			delete(texts, name)
			c.Remove(path)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		} else {
			lines = slices.Clone(lines)
			for range 1 + rnd.Intn(5) {
				i := rnd.Intn(len(lines) + 1)
				if i < len(lines) && rnd.Intn(3) == 0 {
					lines = slices.Delete(lines, i, i+1)
				} else {
					lines = slices.Insert(lines, i, pool[rnd.Intn(len(pool))])
				}
			}
			texts[name] = lines
			text := strings.Join(lines, "\n")
			c.Set(path, text)
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		var files []string
		for name := range texts {
			files = append(files, filepath.Join(dir, name))
		}
		set, err := ExtractFiles(cfg, files)
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		for cand := range set {
			want = append(want, cand)
		}
		got := c.Candidates()
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("round %d, after editing %s:\n got %q\nwant %q", round, name, got, want)
		}
	}
	for name := range texts {
		c.Remove(filepath.Join(dir, name))
	}
	if left := c.Candidates(); len(left) > 0 {
		t.Errorf("%q left of no content", left)
	}
}

// TestContentParallel: several goroutines can edit different files at once.
func TestContentParallel(t *testing.T) {
	pool := []string{"", "p-1", "m-1 p-1", "<p class='hover:p-2'>", "class=\"m-1\"", "a-1", "b-1", "c-1 a-1"}
	c := NewContent(&Config{})
	texts := make([]string, 40)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rnd := rand.New(rand.NewSource(int64(g)))
			for range 500 {
				i := rnd.Intn(5)*8 + g
				if rnd.Intn(4) == 0 {
					texts[i] = ""
					c.Remove(fmt.Sprint(i, ".html"))
					continue
				}
				texts[i] = pool[rnd.Intn(len(pool))] + "\n" + pool[rnd.Intn(len(pool))]
				if err := c.Set(fmt.Sprint(i, ".html"), texts[i]); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	once := NewContent(&Config{})
	for i, text := range texts {
		once.Set(fmt.Sprint(i, ".html"), text)
	}
	got, want := c.Candidates(), once.Candidates()
	slices.Sort(got)
	slices.Sort(want)
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	for i := range texts {
		c.Remove(fmt.Sprint(i, ".html"))
	}
	if left := c.Candidates(); len(left) > 0 {
		t.Errorf("%q left of no content", left)
	}
}
