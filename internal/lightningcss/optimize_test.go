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
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestOptimize compares Optimize with npm @tailwindcss/node, minified and not
// (reference/tailwind4/make-optimize-fixtures.mjs).
func TestOptimize(t *testing.T) {
	var recorded struct {
		Cases []struct {
			CSS              string
			Classes          string // instead of CSS: a list in classes.json.gz, with hashes as results
			Minified, Pretty string
			Error            string
			Line, Column     int
		}
	}
	var classes struct {
		Lists []struct{ Name, CSS string }
	}
	for name, v := range map[string]any{"optimize": &recorded, "classes": &classes} {
		if err := json.Unmarshal(readData(t, "../../testdata/tailwind4/"+name+".json.gz"), v); err != nil {
			t.Fatal(err)
		}
	}
	lists := map[string]string{}
	for _, l := range classes.Lists {
		lists[l.Name] = l.CSS
	}
	hash := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return hex.EncodeToString(sum[:])
	}

	if len(recorded.Cases) == 0 {
		t.Fatal("no stylesheets")
	}
	for _, minify := range []bool{true, false} {
		t.Run(map[bool]string{true: "minified", false: "pretty"}[minify], func(t *testing.T) {
			t.Parallel()
			digits := 0
			for _, c := range recorded.Cases {
				css, name, want := c.CSS, c.CSS, c.Pretty
				if minify {
					want = c.Minified
				}
				if c.Classes != "" {
					css, name = lists[c.Classes], c.Classes
					if css == "" {
						t.Fatalf("no list of classes %q", c.Classes)
					}
				}
				got, _, err := Optimize(css, minify)
				if c.Error != "" {
					want := (&Error{Message: c.Error, Line: c.Line, Column: c.Column}).Error()
					if e := (*Error)(nil); !errors.As(err, &e) || e.Error() != want {
						t.Errorf("%.300s\n got:  %v\n want: %v", name, err, want)
					}
					continue
				}
				if err != nil {
					t.Errorf("%.300s\n got the error %v", name, err)
					continue
				}
				if c.Classes != "" {
					got = hash(got)
				}
				switch {
				case got == want:
				case c.Classes == "" && sameButDigits(got, want):
					digits++
				default:
					t.Errorf("%.300s\n got:  %.600s\n want: %.600s", name, got, want)
				}
			}
			// The last digit of a colour depends on the C library that lightningcss
			// runs with. One stylesheet has .00853085 here and .00853086 there.
			if digits > 1 {
				t.Errorf("%d results differ in the digits of a number, want 1", digits)
			}
		})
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
		out, skipped, err := Optimize(c.css, true)
		var got []string
		for _, s := range skipped {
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
			t.Errorf("%s\n got:  %q, %v\n want: %q\n %s", c.css, got, err, c.want, out)
		}
	}
}

var fraction = regexp.MustCompile(`\.\d+`)

// sameButDigits reports whether only the fractions of numbers differ.
func sameButDigits(a, b string) bool {
	return fraction.ReplaceAllString(a, ".") == fraction.ReplaceAllString(b, ".")
}
