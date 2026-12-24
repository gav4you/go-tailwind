package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go-tailwind/internal/recorded"
)

const root = "../.."

// TestMain makes this program do what the one that compare starts does.
func TestMain(m *testing.M) {
	if len(os.Args) == 5 && os.Args[1] == "builds" {
		from, err := strconv.Atoi(os.Args[4])
		if err == nil {
			err = fragile.printBuilds(os.Stdout, os.Args[3], from)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

// fragile is an engine that ends the program in some builds.
var fragile = engine{major: 9, suites: func(testdata string) ([]recorded.Suite, error) {
	if testdata != "testdata" {
		return nil, fmt.Errorf("no recordings in %s", testdata)
	}
	return []recorded.Suite{
		{Name: "stylesheets", Cases: []recorded.Case{
			{Name: "the same", Want: ".a {}", Build: func() (string, error) { return ".a {}", nil }},
			{Name: "no memory", Want: ".a {}", Build: func() (string, error) {
				fmt.Fprint(os.Stderr, "runtime: out of memory\nfatal error: out of memory\n\ngoroutine 1 [running]:\n")
				os.Exit(2)
				return "", nil
			}},
			{Name: "exit", Want: ".a {}", Build: func() (string, error) { os.Exit(3); return "", nil }},
			{Name: "endless", Want: ".a {}", Build: func() (string, error) { time.Sleep(time.Hour); return "", nil }},
			{Name: "known", Gap: "why", Want: ".a {}", Build: func() (string, error) { return ".b {}", nil }},
		}},
		{Name: "class names", Cases: []recorded.Case{
			{Name: "list", Classes: []string{"a", "b"}, Want: ".a {b: c}", Build: func() (string, error) { return ".a {b: d}", nil }},
		}},
	}, nil
}}

func TestBuilds(t *testing.T) {
	defer func(d time.Duration) { buildTime = d }(buildTime)
	buildTime = 2 * time.Second
	got, err := fragile.builds(t.Context(), os.Args[0], "testdata")
	if err != nil {
		t.Fatal(err)
	}
	failed := func(name, why string) built {
		return built{Suite: "stylesheets", Name: name, Size: 1, Count: 1, Differences: []recorded.Difference{{Want: "a result", Got: why}}}
	}
	want := []built{
		{Suite: "stylesheets", Name: "the same", Size: 1},
		failed("no memory", "stops: out of memory"),
		failed("exit", "stops: exit status 3"),
		failed("endless", "does not end in 2s"),
		{Suite: "stylesheets", Name: "known", Size: 1, Gap: "why", Count: 1, Differences: []recorded.Difference{{Rule: ".a", Want: "nothing in it"}, {Rule: ".b", Got: "nothing in it"}}},
		{Suite: "class names", Name: "list", Size: 2, Count: 1, Groups: []group{{Count: 1, Of: 1, Example: recorded.Difference{Rule: ".a", Class: "a", Want: "b: c", Got: "b: d"}}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}

	if _, err := fragile.builds(t.Context(), os.Args[0], "elsewhere"); err == nil || !strings.Contains(err.Error(), "no recordings in elsewhere") {
		t.Errorf("without recordings: %v", err)
	}
}

// A script that writes something is either run for a new version, or there is a
// reason why not.
func TestScripts(t *testing.T) {
	listed := map[string]bool{}
	for _, e := range engines {
		for _, s := range e.scripts() {
			name := path.Join(e.npm, s.file)
			if listed[name] {
				t.Errorf("%s is in the list twice", name)
			}
			listed[name] = true
			if _, err := os.Stat(filepath.Join(root, name)); err != nil {
				t.Error(err)
			}
		}
	}
	for name := range otherScripts {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil || listed[name] {
			t.Errorf("%s: in the list of engines.go: %v, %v", name, listed[name], err)
		}
	}
	writes := regexp.MustCompile(`^(dump|export|harvest|make)-`)
	for _, e := range engines {
		files, err := os.ReadDir(filepath.Join(root, e.npm))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if name := path.Join(e.npm, f.Name()); writes.MatchString(f.Name()) && !listed[name] && otherScripts[name] == "" {
				t.Errorf("%s: say in tools/releases/engines.go whether a new version of Tailwind needs it", name)
			}
		}
	}
}

// The version of an engine is where rename looks for it.
func TestRename(t *testing.T) {
	const next = "9.8.7"
	for _, e := range engines {
		folder := t.TempDir()
		names := []string{e.npm + "/package.json"}
		for _, pattern := range e.names {
			files, err := filepath.Glob(filepath.Join(root, pattern))
			if err != nil || len(files) == 0 {
				t.Fatalf("%s: %v, %v", pattern, files, err)
			}
			for _, file := range files {
				names = append(names, path.Join(path.Dir(pattern), filepath.Base(file)))
			}
		}
		for _, s := range e.scripts() {
			names = append(names, path.Join(e.npm, s.file))
		}
		for _, name := range names {
			b, err := os.ReadFile(filepath.Join(root, name))
			if err != nil {
				t.Fatal(err)
			}
			if err := writeNew(filepath.Join(folder, name), b); err != nil {
				t.Fatal(err)
			}
		}
		banner := filepath.Join(folder, "testdata/ref/out.css")
		if err := writeNew(banner, []byte("/*! tailwindcss v"+e.version+" | MIT */")); err != nil {
			t.Fatal(err)
		}

		changed, err := e.rename(folder, next)
		if err != nil {
			t.Fatal(err)
		}
		if len(changed) < 4 || !slices.Contains(changed, e.npm+"/package.json") || !slices.Contains(changed, "testdata/ref/out.css") {
			t.Errorf("Tailwind %d: only %q", e.major, changed)
		}
		if b, err := os.ReadFile(banner); string(b) != "/*! tailwindcss v9.8.7 | MIT */" {
			t.Errorf("%s, %v", b, err)
		}
		code := regexp.MustCompile(`["']` + regexp.QuoteMeta(e.version) + `["']`)
		for _, name := range names {
			b, err := os.ReadFile(filepath.Join(folder, name))
			if m := code.Find(b); err != nil || m != nil {
				t.Errorf("%s still has %s, %v", name, m, err)
			}
		}
	}
}

func TestCheck(t *testing.T) {
	versions := map[string]any{}
	for _, v := range []string{"2.2.19", "3.4.17", "3.4.9", "3.99.1", "3.99.0", "4.0.0-beta.1", "4.0.0", "6.1.0", "6.2.0-alpha.1", "0.0.0-insiders.1234567"} {
		versions[v] = map[string]any{}
	}
	versions["3.99.2"] = map[string]any{"deprecated": "a mistake"}
	serveNPM(t, map[string]any{"versions": versions, "dist-tags": map[string]string{"insiders": "0.0.0-insiders.1234567"}})

	all, err := check(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range all {
		got = append(got, n.String())
	}
	want := []string{
		"Tailwind 3: 3.99.1 is out, and the engine matches " + engines[0].version,
		"Tailwind 4: the engine matches the newest version, " + engines[1].version,
		"Tailwind 6: 6.1.0 is out, and there is no engine for it",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}

	output := filepath.Join(t.TempDir(), "output")
	t.Setenv("GITHUB_OUTPUT", output)
	if err := command(t.Context(), []string{"check"}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(output); string(b) != `versions=["3.99.1"]`+"\n" {
		t.Errorf("%s, %v", b, err)
	}

	for argument, want := range map[string]string{
		"3":                      "3 " + engines[0].version,
		"4":                      "4 " + engines[1].version,
		"3.1.0":                  "3 3.1.0",
		"insiders":               "4 0.0.0-insiders.1234567",
		"0.0.0-insiders.7654321": "4 0.0.0-insiders.7654321",
		"6.1.0":                  "there is no engine for Tailwind 6",
		"next":                   `"next" is not a version of Tailwind`,
	} {
		e, version, err := find(t.Context(), argument)
		got := fmt.Sprint(err)
		if err == nil {
			got = fmt.Sprintf("%d %s", e.major, version)
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", argument, got, want)
		}
	}
}

func serveNPM(t *testing.T, about any) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tailwindcss" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(about)
	}))
	t.Cleanup(s.Close)
	was := npm
	t.Cleanup(func() { npm = was })
	npm = registry{s.URL, s.Client()}
}

func TestChangelog(t *testing.T) {
	const text = `# Changelog

## [Unreleased]

- Later

## [4.1.0] - 2025-04-01

- Four

## [3.4.19] - 2025-12-10

### Fixed

- Nineteen ([#19](https://github.com/tailwindlabs/tailwindcss/pull/19))

## [3.4.18] - 2025-10-01

- Eighteen

## [3.4.17] - 2024-12-17

- Seventeen

[unreleased]: https://github.com/tailwindlabs/tailwindcss/compare/v4.1.0...HEAD
`
	for _, c := range []struct{ after, upTo, want, date string }{
		{"3.4.17", "3.4.19", "## [3.4.19] - 2025-12-10\n\n### Fixed\n\n- Nineteen ([#19](https://github.com/tailwindlabs/tailwindcss/pull/19))\n\n## [3.4.18] - 2025-10-01\n\n- Eighteen", "2025-12-10"},
		{"3.4.18", "3.4.18", "", ""},
		{"4.1.0", "0.0.0-insiders.1234567", "## [Unreleased]\n\n- Later", ""},
	} {
		if got, date := changelog(text, c.after, c.upTo); got != c.want || date != c.date {
			t.Errorf("%s to %s: got %q, %q", c.after, c.upTo, got, date)
		}
	}
}

func TestChangedDependencies(t *testing.T) {
	folder := t.TempDir()
	for name, content := range map[string]string{
		"a/package-lock.json": `{"packages": {"node_modules/enhanced-resolve": {"version": "5.1.0"}, "node_modules/other": {"version": "1.0.0"}}}`,
		"b/package-lock.json": `{"packages": {"node_modules/enhanced-resolve": {"version": "5.1.0"}, "node_modules/@tailwindcss/node/node_modules/enhanced-resolve": {"version": "5.2.0"}, "node_modules/other": {"version": "2.0.0"}}}`,
		"a/Cargo.lock":        "[[package]]\nname = \"globset\"\nversion = \"0.4.1\"\n\n[[package]]\nname = \"walkdir\"\nversion = \"2.5.0\"\n",
		"b/Cargo.lock":        "[[package]]\nname = \"globset\"\nversion = \"0.4.2\"\n\n[[package]]\nname = \"walkdir\"\nversion = \"2.5.0\"\n",
	} {
		if err := writeNew(filepath.Join(folder, name), []byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	a, b := filepath.Join(folder, "a"), filepath.Join(folder, "b")
	got, err := engines[1].changedDependencies(a, b, a, b)
	if want := []dependency{{"enhanced-resolve", "5.1.0", "5.2.0"}, {"globset", "0.4.1", "0.4.2"}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}
	// Those of version 3 are all there
	versions, err := engines[0].dependencies(filepath.Join(root, "reference"), "")
	if err != nil || len(versions) != len(engines[0].packages) {
		t.Errorf("%v, %v", versions, err)
	}
}

func TestPlain(t *testing.T) {
	for text, want := range map[string]string{
		"### Fixed\n\n- Use `@apply` and @layer ([#1](https://a.b/1), [#2](https://a.b/2))": "##### Fixed\n\n- Use `@apply` and `@layer`",
		"- See [the docs](https://a.b) or #12, a@b.c":                                       "- See the docs or `#12`, a@b.c",
	} {
		if got := plain(text); got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
}

func TestFence(t *testing.T) {
	if got, want := fence("css", "a\n```\nb\n"), "````css\na\n```\nb\n````"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := code("a|`b`\nc"), "`` a\\|`b` c ``"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLooks(t *testing.T) {
	for class, want := range map[string][]string{
		"flex":                       {"flex"},
		"p-1.5":                      {"p-…", "…-1.5"},
		"!-mt-px":                    {"!-…", "mt-…", "…-px"},
		"bg-red-500/50":              {"…/50", "bg-red-…", "…-500"},
		"w-[calc(1px-2px)]":          {"w-…", "…-[calc(1px-2px)]"},
		"w-(--a-b)/2":                {"…/2", "w-…", "…-(--a-b)"},
		"[mask-type:a/b]":            {"[mask-type:…]"},
		"sm:hover:p-1":               {"sm:…", "hover:…", "p-…", "…-1"},
		"group-[a:b]:p-1":            {"group-[a:b]:…", "group-…:…", "…-[a:b]:…", "p-…", "…-1"},
		`before:content-['a\]:b']`:   {"before:…", "content-…", `…-['a\]:b']`},
		"supports-[a:b]/name:hidden": {"supports-[a:b]/name:…", "supports-…:…", "…-[a:b]/name:…", "hidden"},
	} {
		if got := looks(class); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", class, got, want)
		}
	}
}

func TestGroupClasses(t *testing.T) {
	var classes []string
	for _, name := range []string{"w", "h", "p", "bg-conic"} {
		for _, value := range []string{"[1px]", "[clamp(1px,2px)]", "[url(a)]", "[a]", "[b]"} {
			classes = append(classes, name+"-"+value)
		}
	}
	differ := []recorded.Difference{{Rule: ":root", Want: "a: b"}}
	for _, c := range classes {
		if strings.Contains(c, "clamp") || strings.HasPrefix(c, "bg-conic") || c == "p-[1px]" {
			differ = append(differ, recorded.Difference{Rule: "." + c, Class: c, Want: "a: b", Got: "a: c"})
		}
	}
	count, got := groupClasses(classes, differ)
	want := []group{
		{Like: "bg-conic-…", Count: 5, Of: 5, Example: differ[8]},
		{Like: "…-[clamp(1px,2px)]", Count: 4, Of: 4, Example: differ[1]},
		{Count: 2, Of: 2, Example: differ[3]},
	}
	if count != 10 || !reflect.DeepEqual(got, want) {
		t.Errorf("%d: got  %+v\nwant %+v", count, got, want)
	}
}

func TestCompareFile(t *testing.T) {
	old, new := t.TempDir(), t.TempDir()
	write := func(folder, name, content string) {
		if err := writeNew(filepath.Join(folder, name), []byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	write(old, "version", "at 3.4.17 // 3.4.17")
	write(new, "version", "at 3.4.18 // 3.4.17")
	write(old, "content", "at 3.4.17, a")
	write(new, "content", "at 3.4.18, b")
	write(new, "new", "a")
	for name, want := range map[string]*writtenFile{
		"version": nil,
		"content": {"content", "at 3.4.18, a", "at 3.4.18, b"},
		"new":     {"new", "", "a"},
	} {
		if got, err := compareFile(old, new, name, "3.4.17", "3.4.18"); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, %v", name, got, err)
		}
	}
}

func TestReadTests(t *testing.T) {
	// go test -json, with fewer fields
	const events = `
{"ImportPath":"x/bad [x/bad.test]","Action":"build-output","Output":"bad/a_test.go:3:30: declared and not used: x\n"}
{"ImportPath":"x/bad [x/bad.test]","Action":"build-fail"}
{"Action":"start","Package":"x/bad"}
{"Action":"output","Package":"x/bad","Output":"FAIL\tx/bad [build failed]\n"}
{"Action":"fail","Package":"x/bad","FailedBuild":"x/bad [x/bad.test]"}
{"Action":"run","Package":"x/a","Test":"TestA"}
{"Action":"output","Package":"x/a","Test":"TestA","Output":"=== RUN   TestA\n"}
{"Action":"run","Package":"x/a","Test":"TestA/w-1/2"}
{"Action":"output","Package":"x/a","Test":"TestA/w-1/2","Output":"    --- FAIL: TestA/w-1/2 (0.00s)\n"}
{"Action":"output","Package":"x/a","Test":"TestA/w-1/2","Output":"        a_test.go:9: got 1\n"}
{"Action":"fail","Package":"x/a","Test":"TestA/w-1/2"}
{"Action":"run","Package":"x/a","Test":"TestA/two"}
{"Action":"pass","Package":"x/a","Test":"TestA/two"}
{"Action":"fail","Package":"x/a","Test":"TestA"}
{"Action":"run","Package":"x/a","Test":"TestB"}
{"Action":"skip","Package":"x/a","Test":"TestB"}
{"Action":"output","Package":"x/a","Output":"FAIL\n"}
{"Action":"fail","Package":"x/a"}
{"Action":"run","Package":"x/memory","Test":"TestA"}
{"Action":"pass","Package":"x/memory","Test":"TestA"}
{"Action":"run","Package":"x/memory","Test":"TestB"}
{"Action":"run","Package":"x/memory","Test":"TestB/in"}
{"Action":"output","Package":"x/memory","Test":"TestB/in","Output":"runtime: out of memory: cannot allocate 268435456-byte block (1618640896 in use)\n"}
{"Action":"output","Package":"x/memory","Test":"TestB/in","Output":"fatal error: out of memory\n"}
{"Action":"run","Package":"x/memory","Test":"TestWaits"}
{"Action":"output","Package":"x/memory","Output":"FAIL\tx/memory\t1.123s\n"}
{"Action":"fail","Package":"x/memory"}
{"Action":"run","Package":"x/killed","Test":"TestA"}
{"Action":"output","Package":"x/killed","Output":"signal: killed\n"}
{"Action":"output","Package":"x/killed","Output":"FAIL\tx/killed\t1.123s\n"}
{"Action":"fail","Package":"x/killed"}
{"Action":"run","Package":"x/panic","Test":"TestA"}
{"Action":"output","Package":"x/panic","Test":"TestA","Output":"panic: oh [recovered, repanicked]\n"}
{"Action":"fail","Package":"x/panic","Test":"TestA"}
{"Action":"fail","Package":"x/panic"}
{"Action":"output","Package":"x/none","Output":"?   \tx/none\t[no test files]\n"}
{"Action":"skip","Package":"x/none"}
`
	got, err := readTests(strings.NewReader(events))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]*testPackage{
		"x/bad":    {path: "x/bad", failed: []failure{{"x/bad", "", 1, 1, "FAIL\tx/bad [build failed]\nbad/a_test.go:3:30: declared and not used: x"}}},
		"x/a":      {path: "x/a", ran: 3, failed: []failure{{"x/a", "TestA", 1, 2, "w-1/2\n        a_test.go:9: got 1"}}},
		"x/memory": {path: "x/memory", ran: 2, stopped: []failure{{"x/memory", "TestB", 1, 1, "stops: out of memory"}}},
		"x/killed": {path: "x/killed", stopped: []failure{{"x/killed", "TestA", 1, 1, "stops: signal: killed\nFAIL\tx/killed\t1.123s"}}},
		"x/panic":  {path: "x/panic", stopped: []failure{{"x/panic", "TestA", 1, 1, "panic: oh [recovered, repanicked]"}}},
		"x/none":   {path: "x/none"},
	}
	for name, p := range want {
		if !reflect.DeepEqual(got[name], p) {
			t.Errorf("%s:\n got  %+v\n want %+v", name, got[name], p)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d packages, want %d", len(got), len(want))
	}
}

// TestIssues goes through the days of two engines.
func TestIssues(t *testing.T) {
	g := &fakeGitHub{t: t, author: "github-actions[bot]"}
	s := httptest.NewServer(g)
	defer s.Close()
	tr := tracker{api: s.URL, repository: "o/r", token: "secret", author: g.author, log: io.Discard}

	const run = "https://github.com/o/r/actions/runs/"
	three := news{3, "3.4.17", "3.4.19"}
	four := news{4, "4.3.5", "4.3.5"}
	report := func(version string) map[int]*comparison {
		return map[int]*comparison{3: {Major: 3, Engine: "3.4.17", Version: version}}
	}
	day := 0
	for _, c := range []struct {
		about   string
		all     []news
		reports map[int]*comparison
		want    string // the requests that change something
	}{
		{"a release", []news{three, four}, report("3.4.19"), `POST /issues Tailwind CSS 3.4.19 is out, the engine matches 3.4.17`},
		{"nothing new", []news{three, four}, report("3.4.19"), ""},
		{"no report", []news{three, four}, nil, `PATCH /issues/1 Tailwind CSS 3.4.19 is out, the engine matches 3.4.17`},
		{"the next release", []news{{3, "3.4.17", "3.4.20"}, four}, report("3.4.20"), "PATCH /issues/1 Tailwind CSS 3.4.20 is out, the engine matches 3.4.17\n" +
			"POST /issues/1/comments Tailwind CSS 3.4.20 is out, and the report above is about it now."},
		{"two engines", []news{{3, "3.4.17", "3.4.20"}, {4, "4.3.5", "4.4.0"}}, report("3.4.20"), `POST /issues Tailwind CSS 4.4.0 is out, the engine matches 4.3.5`},
		{"both have caught up", []news{{3, "3.4.20", "3.4.20"}, {4, "4.4.0", "4.4.0"}}, nil, "POST /issues/1/comments The engine matches Tailwind CSS 3.4.20 now.\nPATCH /issues/1 closed completed\n" +
			"POST /issues/2/comments The engine matches Tailwind CSS 4.4.0 now.\nPATCH /issues/2 closed completed"},
		{"nothing to do", []news{{3, "3.4.20", "3.4.20"}, {4, "4.4.0", "4.4.0"}}, nil, ""},
		{"a new major version", []news{{3, "3.4.20", "3.4.20"}, {4, "4.4.0", "4.4.0"}, {5, "", "5.0.0"}}, nil, `POST /issues Tailwind CSS 5.0.0 is out, and there is no engine for it`},
		{"another release", []news{{3, "3.4.20", "3.4.21"}, {4, "4.4.0", "4.4.0"}, {5, "", "5.0.0"}}, nil, `POST /issues Tailwind CSS 3.4.21 is out, the engine matches 3.4.20`},
	} {
		day++
		g.requests = nil
		if err := tr.file(t.Context(), c.all, c.reports, fmt.Sprint(run, day)); err != nil {
			t.Fatalf("%s: %v", c.about, err)
		}
		if got := strings.Join(g.requests, "\n"); got != c.want {
			t.Errorf("%s:\ngot  %s\nwant %s", c.about, got, c.want)
		}
	}

	// Closed by hand, it stays closed until there is another release
	for _, i := range g.issues {
		i.State = "closed"
	}
	g.requests = nil
	g.author = "someone"
	g.create(map[string]string{"title": "Not the bot", "body": "<!-- tailwind-release: 3.4.99 -->"})
	g.author = tr.author
	for _, newest := range []string{"3.4.21", "3.4.22"} {
		if err := tr.file(t.Context(), []news{{3, "3.4.20", newest}}, nil, run+"1"); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := strings.Join(g.requests, "\n"), "POST /issues Tailwind CSS 3.4.22 is out, the engine matches 3.4.20"; got != want {
		t.Errorf("closed by hand:\ngot  %s\nwant %s", got, want)
	}
}

// fakeGitHub is as much of GitHub's API as a tracker uses.
type fakeGitHub struct {
	t        *testing.T
	author   string
	issues   []*issue // newest first
	requests []string // those that change something
}

func (g *fakeGitHub) create(fields map[string]string) {
	i := &issue{Number: len(g.issues) + 1, State: "open", Title: fields["title"], Body: fields["body"]}
	i.User.Login = g.author
	g.issues = append([]*issue{i}, g.issues...)
}

func (g *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, ok := strings.CutPrefix(r.URL.Path, "/repos/o/r")
	if !ok || r.Header.Get("Authorization") != "Bearer secret" {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodGet && name == "/issues" && r.FormValue("state") == "all" {
		json.NewEncoder(w).Encode(g.issues)
		return
	}
	var fields map[string]string
	if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
		g.t.Error(err)
	}
	var said []string
	for _, key := range []string{"title", "state", "state_reason"} {
		if fields[key] != "" {
			said = append(said, fields[key])
		}
	}
	var number int
	switch fmt.Sscanf(name, "/issues/%d", &number); {
	case r.Method == http.MethodPost && name == "/issues":
		g.create(fields)
	case strings.HasSuffix(name, "/comments"):
		said = []string{fields["body"]}
	default:
		i := g.issues[len(g.issues)-number]
		if fields["title"] != "" {
			i.Title, i.Body = fields["title"], fields["body"]
		}
		if fields["state"] != "" {
			i.State = fields["state"]
		}
	}
	g.requests = append(g.requests, r.Method+" "+name+" "+strings.Join(said, " "))
	io.WriteString(w, "{}")
}

// TestReport checks that the report stays short enough, and whole.
func TestReport(t *testing.T) {
	c := &comparison{Major: 4, Engine: "4.3.5", Version: "4.4.0", Date: "2027-01-02", Changelog: strings.Repeat("- A change in `@apply`\n", 2000)}
	long := recorded.Difference{Rule: ".a", Want: strings.Repeat("a: b; ", 200), Got: strings.Repeat("a: c; ", 200)}
	for i := range 500 {
		c.Source = append(c.Source, changedFile{Name: fmt.Sprintf("packages/tailwindcss/src/%d.ts", i), Added: i})
		c.Tests = append(c.Tests, failure{Package: "github.com/gav4you/go-tailwind/tailwind4", Test: fmt.Sprint("Test", i), Failed: 2, Of: 3, Output: strings.Repeat("a long line\n", 100)})
	}
	for range 5 {
		s := suiteResult{Name: "Suite", Size: 12345}
		for i := range 500 {
			s.New = append(s.New, built{Name: fmt.Sprint("case ", i), Size: 1, Count: 1, Differences: []recorded.Difference{long, long, long}})
		}
		c.Suites = append(c.Suites, s)
	}
	text := c.markdown()
	if len(text) > maxReport+5000 || len(text) < maxReport/2 {
		t.Errorf("%d characters", len(text))
	}
	for _, want := range []string{
		"[Tailwind CSS 4.4.0](https://github.com/tailwindlabs/tailwindcss/releases/tag/v4.4.0) came out on 2027-01-02",
		"| Suite | 12,345 | 500 | 0 |",
		"| `packages/tailwindcss/src/499.ts` | 499 | 0 |\n",
		"go run ./tools/releases update 4.4.0\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("not in the report: %s", want)
		}
	}
	if n := strings.Count(text, "<details>"); n != strings.Count(text, "</details>") {
		t.Errorf("%d <details>, but %d </details>", n, strings.Count(text, "</details>"))
	}
}

func TestPasses(t *testing.T) {
	good := []built{
		{Suite: "a", Size: 1, Name: "same"},
		{Suite: "a", Size: 1, Name: "known", Gap: "why", Count: 1},
		{Suite: "a", Size: 1, Name: "unread", Unread: "a function"},
		{Suite: "b", Size: 1000, Name: "classes"},
	}
	if c := (&comparison{Suites: suiteResults(good)}); !c.passes() || len(c.Suites) != 2 || c.Suites[0].Known != 1 || c.Suites[0].Unread != 1 || c.Suites[1].Size != 1000 {
		t.Errorf("%+v", c)
	}
	for _, bad := range []*comparison{
		{Version: "3.4.18"},
		{Suites: suiteResults(append(good, built{Suite: "b", Size: 1000, Count: 2}))},
		{Suites: suiteResults(append(good, built{Suite: "a", Size: 1, Gap: "why"}))},
		{Problems: []problem{{Step: "npm"}}},
		{Files: []writtenFile{{Name: "a"}}},
	} {
		if bad.passes() {
			t.Errorf("passes: %+v", bad)
		}
	}
}
