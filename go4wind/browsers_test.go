package go4wind

import (
	"slices"
	"strings"
	"testing"
)

// TestBrowsersTailwind4: colors that older browsers don't know have others beside
// them for these. internal/lightningcss compares the bytes with the original.
func TestBrowsersTailwind4(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"a.html": `<p class="text-brand">`, "input.css": `@import "tailwindcss/utilities"; @theme { --color-brand: oklch(60% .2 250) }`})
	const (
		modern   = "--color-brand: oklch(60% .2 250);"
		fallback = "--color-brand: #0083e3;"
	)
	for _, c := range []struct {
		browsers []string
		want     string
		warnings []string
	}{
		{nil, modern, nil},
		{[]string{"chrome 111", "safari 17"}, modern, nil},
		{[]string{"chrome 99", "safari 15.4"}, fallback, nil},
		{[]string{"chrome 98", "safari 15.4", "ie 11"}, fallback,
			[]string{"the stylesheet does nothing in chrome 98 and ie 11, because Tailwind 4 needs cascade layers. Tailwind 3 is for browsers without them"}},
	} {
		fromFiles, err := Build(Options{Dir: p.dir, Input: p.path("input.css"), Browsers: c.browsers, Optimize: true})
		if err != nil {
			t.Fatal(err)
		}
		fromTexts, err := BuildText(TextOptions{CSS: `@import "tailwindcss/utilities"; @theme { --color-brand: oklch(60% .2 250) }`, Content: []string{"text-brand"}, Browsers: c.browsers, Optimize: true})
		if err != nil {
			t.Fatal(err)
		}
		for name, res := range map[string]Result{"Build": fromFiles, "BuildText": fromTexts} {
			if !strings.Contains(res.CSS, c.want) || strings.Contains(res.CSS, "@supports (color: lab(") != (c.want == fallback) || !slices.Equal(res.Warnings, c.warnings) {
				t.Errorf("%s, %q: the warnings %q, want %q, and %s in\n%s", name, c.browsers, res.Warnings, c.warnings, c.want, res.CSS)
			}
		}
		if len(c.browsers) == 0 {
			continue
		}
		// They have it optimized
		without, err := Build(Options{Dir: p.dir, Input: p.path("input.css"), Browsers: c.browsers})
		if err != nil || without.CSS != fromFiles.CSS {
			t.Errorf("%q without Optimize: %v\n%s", c.browsers, err, without.CSS)
		}
	}
}

// TestBrowsersTailwind3: they count besides those of the project's browserslist
// config.
func TestBrowsersTailwind3(t *testing.T) {
	t.Setenv("BROWSERSLIST", "")
	p := newProject(t, map[string]string{"input.css": "@tailwind utilities; .a { color: #ff000080; transition: transform 1s }"})
	build := func(o Options) Result {
		t.Helper()
		o.Version, o.Dir, o.Input, o.Candidates = 3, p.dir, p.path("input.css"), []string{"select-none", "flex"}
		res, err := Build(o)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	for _, c := range []struct {
		browsers string // of the option
		config   string // of the project
		same     string // both together
	}{
		{"chrome 20", `{}`, `{ "browserslist": "defaults, chrome >= 20" }`},
		{"chrome 20", `{ "browserslist": ["ie 11"] }`, `{ "browserslist": ["ie 11", "chrome >= 20"] }`},
		{"safari 9.1, ios_saf 8", `{ "browserslist": "chrome 120" }`, `{ "browserslist": "chrome 120, safari >= 9.1, ios_saf >= 8" }`},
		// One that is not in browserslist's data yet
		{"safari 99", `{ "browserslist": "chrome 120" }`, `{ "browserslist": "chrome 120, last 1 safari version" }`},
	} {
		for _, minify := range []bool{false, true} {
			p.write("package.json", c.config)
			before := build(Options{Minify: minify})
			got := build(Options{Minify: minify, Browsers: strings.Split(c.browsers, ",")})
			p.write("package.json", c.same)
			want := build(Options{Minify: minify})
			if got.CSS != want.CSS || got.CSS == before.CSS {
				t.Errorf("%s with %s, minify %t:\n%s\nwant\n%s\nand without them\n%s", c.browsers, c.config, minify, got.CSS, want.CSS, before.CSS)
			}
		}
	}
	for _, c := range []struct {
		o    Options
		want string
	}{
		{Options{}, ""},
		{Options{Pipeline: PostCSS, Minify: true}, ""},
		{Options{NoAutoprefixer: true}, "the browsers change nothing, because"},
		{Options{Pipeline: PostCSS}, "the browsers change nothing, because"},
	} {
		c.o.Browsers = []string{"chrome 20"}
		if got := strings.Join(build(c.o).Warnings, "\n"); !strings.HasPrefix(got, c.want) || c.want == "" && got != "" {
			t.Errorf("%+v: warnings %q, want %q", c.o, got, c.want)
		}
	}
}

func TestBrowsersErrors(t *testing.T) {
	t.Parallel()
	const wrong = `go4wind: "chrome" is not a browser with its oldest version, such as chrome 99`
	if _, err := Build(Options{Dir: t.TempDir(), Browsers: []string{"chrome"}}); err == nil || err.Error() != wrong {
		t.Errorf("Build: %v", err)
	}
	if _, err := BuildText(TextOptions{Browsers: []string{"chrome"}}); err == nil || err.Error() != wrong {
		t.Errorf("BuildText: %v", err)
	}
	if _, err := Build(Options{Dir: t.TempDir(), Pipeline: Next, Browsers: []string{"chrome 99"}}); err == nil || !strings.Contains(err.Error(), "the pipeline next") {
		t.Errorf("with the pipeline next: %v", err)
	}
}
