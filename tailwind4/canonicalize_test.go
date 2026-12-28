package tailwind4

import (
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// canonicalizeCall is a list of class names, and what Tailwind makes of it.
type canonicalizeCall struct {
	Classes, Result             []string
	Rem                         float64
	Collapse, LogicalToPhysical bool
}

func (c *canonicalizeCall) options() CanonicalizeOptions {
	return CanonicalizeOptions{Rem: c.Rem, Collapse: c.Collapse, LogicalToPhysical: c.LogicalToPhysical}
}

// TestCanonicalizeUpstream runs Tailwind's own tests.
func TestCanonicalizeUpstream(t *testing.T) {
	var data struct {
		Texts   []string
		Records []struct {
			Test, CSS string
			Sheets    map[string]int
			Modules   map[string]string
			Calls     []canonicalizeCall
		}
	}
	readRecorded(t, "../testdata/tailwind4/canonicalize-upstream.json.gz", &data)
	for _, record := range data.Records {
		t.Run(record.Test, func(t *testing.T) {
			t.Parallel()
			compiler, err := func() (c *Compiler, err error) {
				defer catch(&err)
				load := loaders{budget: newBudget(0), unclosed: new([]*Place)}
				load.stylesheet = func(id, _ string) (Stylesheet, error) {
					return Stylesheet{Content: data.Texts[record.Sheets[id]]}, nil
				}
				load.module = func(r ModuleRequest) (Module, error) {
					r.ReadFile = func(path string) ([]byte, error) {
						if filepath.Base(path) == "module.js" {
							return []byte(record.Modules[r.ID]), nil
						}
						return nil, fs.ErrNotExist
					}
					return readModule("module.js", r)
				}
				return compile(parseCSS(record.CSS), "", load, atPropertyPolyfill|colorMixPolyfill), nil
			}()
			if err != nil {
				t.Fatal(err)
			}
			canonicalizers := map[CanonicalizeOptions]*Canonicalizer{}
			for _, call := range record.Calls {
				z := canonicalizers[call.options()]
				if z == nil {
					z = compiler.Canonicalizer(call.options())
					canonicalizers[call.options()] = z
				}
				if got := z.Classes(call.Classes); !slices.Equal(got, call.Result) {
					t.Errorf("%s\n got %s\nwant %s", strings.Join(call.Classes, " "), strings.Join(got, " "), strings.Join(call.Result, " "))
				}
			}
		})
	}
}
