// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestOptimize compares Optimize with npm @tailwindcss/node, minified and not
// (reference/tailwind4/make-optimize-fixtures.mjs, and optimize.mjs there for
// random stylesheets), and with npm lightningcss for CSS such as people write by
// hand, also for older browsers and as Next runs it (any-css.mjs).
func TestOptimize(t *testing.T) {
	files := []string{"tailwind4/optimize", "lightningcss/examples", "random/lightningcss"}
	for i, name := range files {
		files[i] = "../../testdata/" + name + ".json.gz"
	}
	if file := os.Getenv("TAILWIND4_OPTIMIZE"); file != "" {
		files = []string{file}
		room = 10 // upstream has no limits
	}
	var classes struct {
		Lists []struct{ Name, CSS string }
	}
	readJSON(t, "../../testdata/tailwind4/classes.json.gz", &classes)
	lists := map[string]string{}
	for _, l := range classes.Lists {
		lists[l.Name] = l.CSS
	}
	hash := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return hex.EncodeToString(sum[:])
	}

	for _, file := range files {
		var recorded struct {
			Cases []struct {
				CSS              string
				Classes          string // instead of CSS: a list in classes.json.gz, with hashes as results
				Minified, Pretty string
				Error            string
				Line, Column     int
				Next             *string // what Next makes of it
				Older            []struct {
					Browsers []string
					Minified string
				}
			}
		}
		readJSON(t, file, &recorded)
		if len(recorded.Cases) == 0 {
			t.Fatalf("no stylesheets in %s", file)
		}
		for i, c := range recorded.Cases {
			t.Run(strings.TrimSuffix(filepath.Base(file), ".json.gz")+"/"+strconv.Itoa(i), func(t *testing.T) {
				t.Parallel()
				css, name := c.CSS, c.CSS
				if c.Classes != "" {
					css, name = lists[c.Classes], c.Classes
					if css == "" {
						t.Fatalf("no list of classes %q", c.Classes)
					}
				}
				check := func(how, want string, got string, err error) {
					t.Helper()
					if err != nil {
						t.Errorf("%s: %.300s\n got the error %v", how, name, err)
						return
					}
					if c.Classes != "" {
						got = hash(got)
					}
					if got != want {
						at := 0
						for at < min(len(got), len(want)) && got[at] == want[at] {
							at++
						}
						at = max(0, at-100)
						t.Errorf("%s: %.300s\n got:  %.400s\n want: %.400s", how, name, got[at:], want[at:])
					}
				}
				if c.Next != nil {
					got, err := Run(css, NextTargets)
					check("Next", *c.Next, got.CSS, err)
				}
				if c.Error != "" {
					want := (&Error{Message: c.Error, Line: c.Line, Column: c.Column}).Error()
					for _, minify := range []bool{true, false} {
						_, err := Optimize(css, minify, Browsers{})
						if e := (*Error)(nil); !errors.As(err, &e) || e.Error() != want {
							t.Errorf("%.300s\n got:  %v\n want: %v", name, err, want)
						}
					}
					return
				}
				got, err := Optimize(css, true, Browsers{})
				check("minified", c.Minified, got, err)
				got, err = Optimize(css, false, Browsers{})
				check("pretty", c.Pretty, got, err)
				for _, o := range c.Older {
					older, err := ParseBrowsers(o.Browsers)
					if err != nil {
						t.Fatal(err)
					}
					got, err := Optimize(css, true, older)
					check(strings.Join(o.Browsers, ", "), o.Minified, got, err)
				}
			})
		}
	}
}

// TestSkipped has CSS that browsers can't read. As upstream does, the output lacks
// the declarations before it in the same rule too, although browsers read those.
func TestSkipped(t *testing.T) {
	for _, c := range []struct {
		css  string
		want []string
	}{
		{"a { color: red; background: var(...); margin: 0 }", []string{"declaration 1:17 background: var(...) and color"}},
		{":root { --a: b; -webkit-order: 1 !important; -ms-c: d; order: 2; --*: e }", []string{"declaration 1:66 --*: e and --a, -ms-c, order, -webkit-order"}},
		{"a { background: var(...); margin: 0 }", []string{"declaration 1:5 background: var(...)"}},
		{"a { left 0 }\nb { top: 0; ; left 0; left 1 }", []string{"declaration 1:5 left 0", "declaration 2:15 left 0 and top", "declaration 2:23 left 1"}},
		{"a { top: 0; .b { left: 0 } right: 0; bottom 0 }", []string{"declaration 1:38 bottom 0 and top"}},
		{"@media print {\n  [data-theme=90s] { top: 0 }\n}", []string{"rule 2:3 [data-theme=90s]"}},
		{"a { top: 0; b:not(9x) { left 0 } }", []string{"rule 1:13 b:not(9x) and top"}},
		{"*/ a { left 0 }\n@import 'b.css';", []string{"rule 1:1 */ a", "rule 2:1 @import 'b.css'"}},
		{"a { @font-face { src: url(b) } }", []string{"rule 1:5 @font-face"}},
		{"@font-face { font-family: b; ä 0 }", []string{"declaration 1:30 ä 0"}},
		{"@property --b { syntax: '*'; left 0 }", []string{"rule 1:1 @property --b"}},
		{"@keyframes b { 0% { top 0 } 1 { top: 0 } @media print { a { top: 0 } } }",
			[]string{"declaration 1:21 top 0", "rule 1:29 1", "rule 1:42 @media print"}},
		{"@page { top: 0; left 0; @top-left { left 0 } }", []string{"declaration 1:17 left 0", "declaration 1:37 left 0"}},
		{"a { width: 1foo; b: c; d:hover { top: var(--b) } } @e { f } a::g { top: 0 } @media h { a { top: 0 } }", nil},
	} {
		out, err := OptimizeUpTo(0, c.css, true, Browsers{})
		var got []string
		for _, s := range out.Skipped {
			what := "declaration"
			if s.IsRule {
				what = "rule"
			}
			line, column := location(c.css, s.Pos)
			text := fmt.Sprintf("%s %d:%d %s", what, line, column, s.Text)
			if s.Lost != nil {
				text += " and " + strings.Join(s.Lost, ", ")
			}
			got = append(got, text)
		}
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s\n got:  %q, %v\n want: %q\n %s", c.css, got, err, c.want, out.CSS)
		}
	}
}

// TestStarts has the rules of the output, and what each is made from. In place of `right`
// it is what comes after its colon, as upstream. That it is the same for all kinds of rules
// is in TestSourceMaps of ../../tailwind4.
func TestStarts(t *testing.T) {
	const css = "/*! é */ .é { top: 0 }\n@media not (hover: hover) { .ü { top: 0; &:hover { left: 0 } right: 0 } }\n" +
		"@media not (width) { .ü { top: 1px } } .b, .c:fullscreen { top: 0 } @keyframes d { to { top: 0 } } .e { @media print { top: 0 } }"
	older, err := ParseBrowsers([]string{"safari 8"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		older Browsers
		want  string
	}{
		{Browsers{}, `
.é < .é
@media not all and (hover:hover) < @media not (hover: hover)
.ü < .ü
.ü:hover < &:hover
.ü < 0
@media not all and (width) < @media not (width)
.ü < .ü
.b < .b, .c:fullscreen
.c:fullscreen < .b, .c:fullscreen
@keyframes d < @keyframes d
@media print < @media print
.e < top: 0`},
		{older, `
.é < .é
@media not all and (hover:hover) < @media not (hover: hover)
.ü < .ü
.ü:hover < &:hover
.ü < 0
@media not all and (width) < @media not (width)
.ü < .ü
.b < .b, .c:fullscreen
.c:-webkit-full-screen < .b, .c:fullscreen
.c:fullscreen < .b, .c:fullscreen
@-webkit-keyframes d < @keyframes d
@media print < @media print
.e < top: 0`},
	} {
		out, err := OptimizeUpTo(0, css, true, c.older)
		if err != nil {
			t.Fatal(err)
		}
		head := func(css string, at int) string {
			return strings.TrimSpace(css[at : at+strings.IndexAny(css[at:], "{}")])
		}
		from := map[int]int{}
		for _, s := range out.Steps[0].Starts {
			from[s[0]] = s[1]
		}
		got := ""
		for _, s := range out.Steps[1].Starts {
			at, ok := from[s[1]]
			if !ok {
				t.Errorf("%s was not there after the first step", head(out.CSS, s[0]))
			}
			got += "\n" + head(out.CSS, s[0]) + " < " + head(css, at)
		}
		if got != c.want {
			t.Errorf("%s\n got:%s\n want:%s", out.CSS, got, c.want)
		}
	}
}

func readJSON(t *testing.T, file string, v any) {
	t.Helper()
	if err := json.Unmarshal(readData(t, file), v); err != nil {
		t.Fatal(err)
	}
}
