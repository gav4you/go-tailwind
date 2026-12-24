package tailwind4

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
)

// TestSourceMaps compares the source maps for the recorded stylesheets, and
// where mistakes in them are, with those of npm tailwindcss.
func TestSourceMaps(t *testing.T) {
	var maps struct {
		Upstream    map[string][]string
		Stylesheets []string
	}
	var upstream struct{ Files map[string][]recorded }
	var stylesheets struct{ Cases []recorded }
	readRecorded(t, "../testdata/tailwind4/source-maps.json.gz", &maps)
	readRecorded(t, "../testdata/tailwind4/upstream.json.gz", &upstream)
	readRecorded(t, "../testdata/tailwind4/stylesheets.json.gz", &stylesheets)
	upstream.Files["stylesheets"], maps.Upstream["stylesheets"] = stylesheets.Cases, maps.Stylesheets

	same := 0
	for name, cases := range upstream.Files {
		for i, r := range cases {
			want := maps.Upstream[name][i]
			if r.JS {
				continue
			}
			c, err := r.compile("input.css")
			if err != nil {
				// Tailwind has a place only for some mistakes
				if strings.Contains(want, ":") && err.Error() != want {
					t.Errorf("%s %d: %s\n\nerror: %v\nwant:  %s", name, i, r.CSS, err, want)
				}
				continue
			}
			var texts []string
			for _, b := range r.Builds {
				if _, err = c.Build(b.Candidates); err != nil {
					break
				}
				texts = append(texts, c.SourceMap().String())
			}
			var needsEngine *tailwind.UnsupportedError
			if errors.As(err, &needsEngine) {
				continue
			}
			hash := sha256.Sum256([]byte(strings.Join(texts, "\n")))
			if got := hex.EncodeToString(hash[:])[:16]; got != want {
				t.Errorf("%s %d: %s\n\nThe source map is another one. reference/tailwind4/source-maps.mjs shows the right one", name, i, r.CSS)
				continue
			}
			same++
		}
	}
	if same < 3900 {
		t.Errorf("only %d source maps were compared", same)
	}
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
