package tailwind4

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
)

const forShadowRootImport = `@import "go4wind/shadow-root.css";`

// inShadowRoot returns npm's CSS with all that the import for a shadow root changes: The
// values that classes start from are there for all browsers, and for the element that has the
// shadow root.
func inShadowRoot(css string) string {
	before, block, ok := strings.Cut(css, "@layer properties {\n  @supports "+noPropertySupport+" {\n")
	if !ok {
		return css
	}
	block = strings.TrimSuffix(block, "  }\n}\n")
	block = strings.ReplaceAll("\n"+block, "\n  ", "\n")
	block = strings.Replace(block, "\n  *, ::before,", "\n  :host, *, ::before,", 1)
	return before + "@layer properties {" + block + "}\n"
}

// TestShadowRoot builds the recorded stylesheets with the import for a shadow root. That is
// npm's CSS but for what inShadowRoot does.
func TestShadowRoot(t *testing.T) {
	var upstream struct{ Files map[string][]recorded }
	readRecorded(t, "../testdata/tailwind4/upstream.json.gz", &upstream)
	var cases []recorded
	for _, name := range slices.Sorted(maps.Keys(upstream.Files)) {
		cases = append(cases, upstream.Files[name]...)
	}
	for _, name := range []string{"stylesheets", "plugins"} {
		var data struct{ Cases []recorded }
		readRecorded(t, "../testdata/tailwind4/"+name+".json.gz", &data)
		cases = append(cases, data.Cases...)
	}
	built, changed := 0, 0
	for i, r := range cases {
		if r.JS || r.Error != "" || r.Features == 0 || r.Polyfills != nil && *r.Polyfills != int(atPropertyPolyfill|colorMixPolyfill) {
			continue
		}
		o := Options{Base: r.Base, LoadStylesheet: r.load, LoadModule: r.loadModule}
		page, err := Compile(r.CSS, o)
		if err != nil {
			continue // go4windjs reads these
		}
		c, err := Compile(forShadowRootImport+strings.TrimPrefix(r.CSS, "\ufeff"), o)
		if err != nil {
			t.Fatalf("%d: %s\n\n%v", i, r.CSS, err)
		}
		for _, b := range r.Builds {
			// Some have a stylesheet of their own that is called tailwindcss
			if css, err := page.Build(b.Candidates); err != nil || css != b.CSS {
				break
			}
			css, err := c.Build(b.Candidates)
			want := inShadowRoot(b.CSS)
			if err != nil || css != want {
				t.Fatalf("%d: %s\n\n%q\n\nerror %v, %s", i, r.CSS, b.Candidates, err, difference(css, want))
			}
			if built++; want != b.CSS {
				changed++
			}
		}
	}
	if t.Logf("%d builds, in %d there are such values", built, changed); changed < 750 {
		t.Error("that is not enough")
	}

	// And all classes that Tailwind has
	var data recordedClasses
	readRecorded(t, "../testdata/tailwind4/classes.json.gz", &data)
	for _, list := range data.Lists {
		css, want := build(t, forShadowRootImport+`@import "tailwindcss";`, list.Classes), inShadowRoot(list.CSS)
		if css != want || want == list.CSS {
			t.Errorf("%s: %s", list.Name, difference(css, want))
		}
	}
}

// TestShadowRootImport writes the import in other ways and places.
func TestShadowRootImport(t *testing.T) {
	const css, own = `@import "tailwindcss/utilities";`, `@property --own { syntax: "*"; inherits: true; initial-value: 1 }`
	files := map[string]string{"app.css": css + forShadowRootImport + own, "part.css": forShadowRootImport, "page.css": css}
	load := func(id, base string) (Stylesheet, error) {
		text, ok := files[strings.TrimPrefix(id, "./")]
		if !ok {
			return Stylesheet{}, errors.ErrUnsupported
		}
		return Stylesheet{Content: text}, nil
	}
	built := func(css string, o Options) string {
		t.Helper()
		o.LoadStylesheet = load
		c, err := Compile(css, o)
		if err != nil {
			t.Fatalf("%s: %v", css, err)
		}
		out, err := c.Build([]string{"border", "p-[1px]"})
		if err != nil {
			t.Fatalf("%s: %v", css, err)
		}
		return out
	}
	page := built(css+own, Options{})
	want := inShadowRoot(page)
	const end = `@layer properties {
  :root, :host {
    --own: 1;
  }
  :host, *, ::before, ::after, ::backdrop {
    --tw-border-style: solid;
  }
}
`
	if !strings.HasSuffix(want, end) || strings.HasSuffix(page, end) {
		t.Fatalf("%s\nis not only at the end of\n%s", end, want)
	}
	for _, line := range []string{
		`@import "go4wind/shadow-root.css";`, `@import 'go4wind/shadow-root';`,
		`@import "./part.css";`, `@reference "go4wind/shadow-root.css";`,
	} {
		for _, css := range []string{line + css + own, css + line + own, css + own + line} {
			if got := built(css, Options{}); got != want {
				t.Errorf("%s\n%s", css, difference(got, want))
			}
		}
	}

	// A component that takes the classes of such a stylesheet is in a shadow root too
	component := func(name string) string { return `@reference "./` + name + `"; .a { @apply border; }` }
	if got, want := built(component("app.css"), Options{}), inShadowRoot(built(component("page.css"), Options{})); got != want || !strings.Contains(got, ":host") {
		t.Errorf("a component:\n%s\nwant\n%s", got, want)
	}

	// It says nothing about a CSS module, and changes nothing without such values
	if got, want := built(css+forShadowRootImport+own, Options{NoPropertyFallback: true}), built(css+own, Options{NoPropertyFallback: true}); got != want {
		t.Errorf("a module: %s", difference(got, want))
	}
	c, err := Compile(css+forShadowRootImport, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.Build([]string{"p-[1px]"}); err != nil || got != build(t, css, []string{"p-[1px]"}) {
		t.Errorf("without such values: %v\n%s", err, got)
	}
}
