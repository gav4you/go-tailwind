package tailwind4

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/lightningcss"
)

// TestNext compares the port with Tailwind's main branch, for the fixes that it has
// already and the last release does not. testdata/tailwind4/next has a file for each
// pull request of Tailwind, and reference/tailwind4/next.mjs writes them.
func TestNext(t *testing.T) {
	files, err := filepath.Glob("../testdata/tailwind4/next/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".json"), func(t *testing.T) {
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var data struct {
				Cases []struct {
					recorded
					Optimized string // the last build, minified
				}
				Addresses []struct{ Value, From, To, Rebased string }
			}
			if err := json.Unmarshal(b, &data); err != nil {
				t.Fatal(err)
			}
			for _, a := range data.Addresses {
				n := decl("background", a.Value)
				if (fixes{}).rebaseURLs([]*node{n}, a.From, a.To); n.value != a.Rebased {
					t.Errorf("%q from %s to %s: %q, want %q", a.Value, a.From, a.To, n.value, a.Rebased)
				}
			}
			for _, c := range data.Cases {
				t.Run(c.Test, func(t *testing.T) {
					c.check(t)
					if c.Optimized == "" {
						return
					}
					got, err := lightningcss.Optimize(c.Builds[len(c.Builds)-1].CSS, true, lightningcss.Browsers{})
					if err != nil || got != c.Optimized {
						t.Errorf("minified: %v\n%s\nwant:\n%s", err, got, c.Optimized)
					}
				})
			}
		})
	}
}
