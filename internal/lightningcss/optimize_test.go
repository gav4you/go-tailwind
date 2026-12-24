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
	"path/filepath"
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
					check("Next", *c.Next, got, err)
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

func readJSON(t *testing.T, file string, v any) {
	t.Helper()
	if err := json.Unmarshal(readData(t, file), v); err != nil {
		t.Fatal(err)
	}
}
