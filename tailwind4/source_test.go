package tailwind4

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/lightningcss"
	"github.com/gav4you/go4wind/tailwind"
)

// TestSourceMaps compares the source maps for the recorded stylesheets, and
// where mistakes in them are, with those of npm tailwindcss. The minified CSS, and what
// lightningcss prints without minifying, have maps too.
func TestSourceMaps(t *testing.T) {
	var maps struct {
		Files map[string]struct{ Plain, Optimized []string }
	}
	var upstream struct{ Files map[string][]recorded }
	var stylesheets struct{ Cases []recorded }
	readRecorded(t, "../testdata/tailwind4/source-maps.json.gz", &maps)
	readRecorded(t, "../testdata/tailwind4/upstream.json.gz", &upstream)
	readRecorded(t, "../testdata/tailwind4/stylesheets.json.gz", &stylesheets)
	upstream.Files["stylesheets"] = stylesheets.Cases
	var pairs [][2]string
	data, err := os.ReadFile("../testdata/lightningcss/upstream.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &pairs); err != nil {
		t.Fatal(err)
	}
	for _, p := range pairs {
		upstream.Files["lightningcss"] = append(upstream.Files["lightningcss"], recorded{CSS: p[0], Builds: make([]recordedBuild, 1)})
	}

	same, optimized := 0, 0
	for name, cases := range upstream.Files {
		for i, r := range cases {
			if r.JS {
				continue
			}
			r.Maps.Plain, r.Maps.Optimized = maps.Files[name].Plain[i], maps.Files[name].Optimized[i]
			if r.checkSourceMaps(t, fmt.Sprint(name, " ", i)) {
				same++
				if r.Maps.Optimized != "" {
					optimized++
				}
			}
		}
	}
	if same < 6400 || optimized < 6000 {
		t.Errorf("only %d source maps were compared, and %d of optimized CSS", same, optimized)
	}
}

// checkSourceMaps builds a recorded stylesheet with source maps. r.Maps has a hash of
// those that npm tailwindcss makes, or its message about a mistake with the place. The
// result says whether maps were compared.
func (r *recorded) checkSourceMaps(t *testing.T, name string) bool {
	c, err := r.compile("input.css")
	if err != nil {
		// Tailwind has a place only for some mistakes
		if want := r.Maps.Plain; strings.Contains(want, ":") && err.Error() != want {
			t.Errorf("%s: %s\n\nerror: %v\nwant:  %s", name, r.CSS, err, want)
		}
		return false
	}
	var plain, minified, pretty []string
	for _, b := range r.Builds {
		var css string
		if css, err = c.Build(b.Candidates); err != nil {
			break
		}
		m := c.SourceMap()
		plain = append(plain, m.String())
		if r.Maps.Optimized == "" {
			continue // npm's is wrong, see optimizedMap in source-maps.mjs
		}
		small, mistake := optimizedMap(css, m, true)
		if mistake != nil {
			break // such as a custom media query that isn't there. The recording stops here, too
		}
		long, mistake := optimizedMap(css, m, false)
		if mistake != nil {
			t.Fatalf("%s: %v", name, mistake)
		}
		minified, pretty = append(minified, small), append(pretty, long)
	}
	var needsEngine *tailwind.UnsupportedError
	if errors.As(err, &needsEngine) {
		return false
	}
	hash := func(maps []string, length int) string {
		sum := sha256.Sum256([]byte(strings.Join(maps, "\n")))
		return hex.EncodeToString(sum[:])[:length]
	}
	if hash(plain, 16) != r.Maps.Plain {
		if notPrinted(c.tree) {
			return false
		}
		t.Errorf("%s: %s\n\nThe source map is another one. reference/tailwind4/source-maps.mjs shows the right one", name, r.CSS)
		return true
	}
	got := hash(append(minified, pretty...), 8)
	if strings.HasPrefix(r.Maps.Optimized, "minified ") {
		got = "minified " + hash(minified, 8)
	}
	if r.Maps.Optimized != "" && got != r.Maps.Optimized {
		t.Errorf("%s: %s\n\nThe source map of the optimized CSS is another one. reference/tailwind4/source-maps.mjs shows the right one", name, r.CSS)
	}
	return true
}

// notPrinted says whether a tree has nodes that the CSS doesn't have, for example those
// of a variant with `@scope` in `@keyframes`. npm tailwindcss has them in its source map,
// with the place that they have in the file as that in the CSS.
func notPrinted(ast []*node) bool {
	return slices.ContainsFunc(ast, func(n *node) bool {
		return n.kind == contextNode || n.kind == atRootNode || notPrinted(n.nodes)
	})
}

// TestSourceMapThen has CSS for which the source maps of lightningcss are wrong: it takes
// the bytes before a rule for its column, and doesn't count all lines.
func TestSourceMapThen(t *testing.T) {
	for _, test := range []struct {
		css, want string
		minify    bool
	}{
		{".é🎉 { color: red } .b { color: blue }", "AAAA,eAAoB", true},       // to 1:16, from 1:21
		{".a { --a: 1\n  2 }\n\n.b { color: red }", "AAAA;;;;;AAGA", false}, // to 6:1, from 4:1
	} {
		c, err := Compile(test.css, Options{From: "/a.css"})
		if err != nil {
			t.Fatal(err)
		}
		css, err := c.Build(nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := optimizedMap(css, c.SourceMap(), test.minify)
		if err != nil || !strings.Contains(got, `"mappings":"`+test.want+`"`) {
			t.Errorf("%s\ngot  %s, %v\nwant %s", test.css, got, err, test.want)
		}
	}
}

// optimizedMap returns the source map of what the last step makes of the CSS with map m.
func optimizedMap(css string, m *SourceMap, minify bool) (string, error) {
	out, err := lightningcss.OptimizeUpTo(0, css, minify, lightningcss.Browsers{})
	for _, step := range out.Steps {
		m = m.Then(step.CSS, step.Starts)
	}
	return m.String(), err
}

// TestPlaces checks where the message about a mistake says that it is.
func TestPlaces(t *testing.T) {
	sheets := map[string]string{
		"broken.css": ".a {\n  color: red;\n\n.b { color: blue; }\n",
		"button.css": "/* ü 🎉 */ .button { @apply flex text-foo; }",
	}
	load := func(id, _ string) (Stylesheet, error) {
		css, ok := sheets[id]
		if !ok {
			return Stylesheet{}, &Error{Message: fmt.Sprintf("Can't resolve '%s'", id)}
		}
		return Stylesheet{Content: css, Path: "/css/" + id}, nil
	}
	for _, test := range []struct{ css, want string }{
		// Mistakes in the syntax
		{".a {\n  color: red;", "/css/app.css:1:1: Missing closing } at .a"},
		{"@import 'broken.css';", "/css/broken.css:1:1: Missing closing } at .a"},

		{"\n@import 'nothing.css';", "/css/app.css:2:1: Can't resolve 'nothing.css'"},
		{".a {\n  color: theme(--x);\n}", "/css/app.css:2:3: Could not resolve value for theme function: `theme(--x)`"},
		{".a { @variant b { color: red; } }", "/css/app.css:1:6: Cannot use `@variant` with unknown variant: b"},
		{"@media print { @plugin './a.js'; }", "/css/app.css:1:16: `@plugin` cannot be nested."},

		// Class names in `@apply`
		{".a {\n  @apply flex\n    foo;\n}", "/css/app.css:3:5: Cannot apply unknown utility class `foo`"},
		{"@import 'button.css';", "/css/button.css:1:34: Cannot apply unknown utility class `text-foo`"},
		{"@utility a { @apply b; }\n@utility b { @apply a; }", "/css/app.css:1:21: You cannot `@apply` the `b` utility here"},
		{".a { @apply foo-bar foo; }", "/css/app.css:1:13: Cannot apply unknown utility class `foo-bar`"},
		{".a { @apply ; }", "/css/app.css:1:6: Cannot apply unknown utility class ``"},

		// Mistakes in the import of Tailwind's own stylesheet
		{"@import 'tailwindcss/theme.css';\n@import 'tailwindcss' prefix(A);", "/css/app.css:2:1: The prefix \"A\" is invalid."},
		{"@import 'tailwindcss' source(x);", "/css/app.css:1:1: `source(…)` paths must be quoted."},
	} {
		_, err := Compile(test.css, Options{From: "/css/app.css", LoadStylesheet: load})
		if got := fmt.Sprint(err); !strings.HasPrefix(got, test.want) {
			t.Errorf("%s\n\ngot:  %s\nwant: %s", test.css, got, test.want)
		}
	}
}
