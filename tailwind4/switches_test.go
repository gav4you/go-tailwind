package tailwind4

import (
	"strings"
	"testing"
)

const themeSwitch = `@import "go4wind/theme.css";`

// TestSwitchedOff: without the import, everything that it gives a meaning to stays as npm's
// Tailwind has it.
func TestSwitchedOff(t *testing.T) {
	var data struct{ Cases []recorded }
	readRecorded(t, "../testdata/tailwind4/switched-off.json.gz", &data)
	for _, r := range data.Cases {
		t.Run(r.Test, func(t *testing.T) {
			r.check(t)
			// And with it there is something else
			o := Options{Base: r.Base, LoadStylesheet: r.load, LoadModule: r.loadModule}
			c, err := Compile(strings.Replace(r.CSS, defaultInput, themeInput, 1), o)
			if err != nil {
				return
			}
			if css, err := c.Build(r.Builds[0].Candidates); err == nil && css == r.Builds[0].CSS {
				t.Errorf("the import changes nothing in\n%s", r.CSS)
			}
		})
	}
}

// TestThemeSwitchAlone builds the stylesheets of Tailwind's own tests and all of its classes
// with the import, which changes nothing by itself.
func TestThemeSwitchAlone(t *testing.T) {
	var upstream struct{ Files map[string][]recorded }
	readRecorded(t, "../testdata/tailwind4/upstream.json.gz", &upstream)
	var stylesheets struct{ Cases []recorded }
	readRecorded(t, "../testdata/tailwind4/stylesheets.json.gz", &stylesheets)
	cases := stylesheets.Cases
	for _, file := range upstream.Files {
		cases = append(cases, file...)
	}
	built := 0
	for _, r := range cases {
		if r.JS || r.Error != "" || r.Features == 0 || r.Polyfills != nil && *r.Polyfills != int(atPropertyPolyfill|colorMixPolyfill) {
			continue
		}
		o := Options{Base: r.Base, LoadStylesheet: r.load, LoadModule: r.loadModule}
		without, err := Compile(r.CSS, o)
		if err != nil {
			continue // go4windjs reads these
		}
		if len(without.passedOver) > 0 {
			continue // some have words in a `@theme` that mean nothing in Tailwind
		}
		with, err := Compile(themeSwitch+strings.TrimPrefix(r.CSS, "\ufeff"), o)
		if err != nil {
			t.Errorf("%s\n\n%v", r.CSS, err)
			continue
		}
		for _, b := range r.Builds {
			if css, err := without.Build(b.Candidates); err != nil || css != b.CSS {
				break // some have a stylesheet of their own that is called tailwindcss
			}
			if css, err := with.Build(b.Candidates); err != nil || css != b.CSS {
				t.Errorf("%s\n\n%q\n\nerror %v, %s", r.CSS, b.Candidates, err, difference(css, b.CSS))
				break
			}
			built++
		}
	}
	if t.Logf("%d builds", built); built < 1500 {
		t.Error("that is not enough")
	}
	var data recordedClasses
	readRecorded(t, "../testdata/tailwind4/classes.json.gz", &data)
	for _, list := range data.Lists {
		if css := build(t, themeInput, list.Classes); css != list.CSS {
			t.Errorf("%s: %s", list.Name, difference(css, list.CSS))
		}
	}
}

// TestOwnStylesheets: a name that go4wind doesn't have says which there are.
func TestOwnStylesheets(t *testing.T) {
	for _, id := range []string{"go4wind/extra", "go4wind/fixes", "go4wind/theme", "go4wind/shadow-root", "go4wind/typography"} {
		compiled(t, defaultInput+`@import "`+id+`";`)
		compiled(t, defaultInput+`@import "`+id+`.css";`)
	}
	const want = "There is no stylesheet `go4wind/themes.css`. This version of go4wind has `go4wind/extra.css`, `go4wind/fixes.css`, `go4wind/preflight.css`, `go4wind/shadow-root.css`, `go4wind/theme.css` and `go4wind/typography.css`"
	if _, err := Compile(`@import "go4wind/themes.css";`, Options{Base: t.TempDir(), LoadStylesheet: LoadFile}); err == nil || err.Error() != want {
		t.Errorf("%v\nwant %s", err, want)
	}
}
