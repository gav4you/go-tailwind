package go4wind

import (
	"strings"
	"testing"
)

// TestBrowserslist: the vendor prefixes are for the browsers in the project's
// browserslist config, also when there is no input file to search from.
func TestBrowserslist(t *testing.T) {
	t.Setenv("BROWSERSLIST", "")
	p := newProject(t, map[string]string{"input.css": "@tailwind utilities;\n"})
	for _, step := range []struct {
		config   string
		prefixes int // of select-none: -webkit- and -moz-
	}{
		{`{}`, 2},
		{`{ "browserslist": "chrome 120" }`, 0},
		{`{ "browserslist": ["chrome 120", "safari 17"] }`, 1},
	} {
		p.write("package.json", step.config)
		for _, input := range []string{"", p.path("input.css")} {
			o := Options{Version: 3, Dir: p.dir, Input: input, Candidates: []string{"select-none"}}
			res, err := Build(o)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Count(res.CSS, "-user-select: none"); got != step.prefixes {
				t.Errorf("%s, input %q: %d prefixes, want %d:\n%s", step.config, input, got, step.prefixes, res.CSS)
			}
			o.NoAutoprefixer = true
			if res, err = Build(o); err != nil || strings.Contains(res.CSS, "-user-select: none") {
				t.Errorf("%s, input %q, without autoprefixer: error %v, CSS\n%s", step.config, input, err, res.CSS)
			}
		}
	}
	p.write("package.json", `{ "browserslist": "last 2 netscape versions" }`)
	if _, err := Build(Options{Version: 3, Dir: p.dir, Candidates: []string{"flex"}}); err == nil || !strings.Contains(err.Error(), "Unknown browser netscape") {
		t.Errorf("error %v", err)
	}
}
