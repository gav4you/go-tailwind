// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"testing"
)

// TestOptimize compares Optimize with npm @tailwindcss/node, minified and not
// (reference/tailwind4/make-optimize-fixtures.mjs, and optimize.mjs there for
// random stylesheets).
func TestOptimize(t *testing.T) {
	path := os.Getenv("TAILWIND4_OPTIMIZE")
	if path == "" {
		path = "../../testdata/tailwind4/optimize.json.gz"
	}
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
	for path, v := range map[string]any{path: &recorded, "../../testdata/tailwind4/classes.json.gz": &classes} {
		if err := json.Unmarshal(readData(t, path), v); err != nil {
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
	for i, c := range recorded.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			css, name := c.CSS, c.CSS
			if c.Classes != "" {
				css, name = lists[c.Classes], c.Classes
				if css == "" {
					t.Fatalf("no list of classes %q", c.Classes)
				}
			}
			for _, minify := range []bool{true, false} {
				want := c.Pretty
				if minify {
					want = c.Minified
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
				if got != want {
					at := 0
					for at < min(len(got), len(want)) && got[at] == want[at] {
						at++
					}
					at = max(0, at-100)
					t.Errorf("%.300s\n got:  %.400s\n want: %.400s", name, got[at:], want[at:])
				}
			}
		})
	}
}
