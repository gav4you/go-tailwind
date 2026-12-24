// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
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
				got, err := Optimize(css, minify)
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

var fraction = regexp.MustCompile(`\.\d+`)

// sameButDigits reports whether only the fractions of numbers differ.
func sameButDigits(a, b string) bool {
	return fraction.ReplaceAllString(a, ".") == fraction.ReplaceAllString(b, ".")
}
