// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"encoding/json"

	"github.com/gav4you/go-tailwind/internal/cssdiff"
	"os"
	"strings"
	"testing"
)

// Run is the whole Turbopack step: parse, minify, print minified.
func Run(css string, t Targets) string {
	s := ParseStylesheet(strings.TrimPrefix(css, "\ufeff"))
	s.Minify(t)
	return s.ToCSS(true, t)
}

func loadPairs(t *testing.T, path string) [][2]string {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var list [][2]string
	if json.Unmarshal(b, &list) == nil {
		return list
	}
	var m map[string][2]string
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, v := range m {
		list = append(list, v)
	}
	return list
}

// ratchet: the pass counts may only go up. Raise them as the port grows.
var ratchet = map[string]int{"decls": 3416, "rules": 3999, "heldout": 21}

func TestOracle(t *testing.T) {
	for _, name := range []string{"decls", "rules", "heldout"} {
		pairs := loadPairs(t, "../testdata/lightningcss/"+name+".json")
		pass, shown := 0, 0
		for _, p := range pairs {
			in, want := p[0], p[1]
			if name == "decls" {
				in = "a{" + in + "}"
			}
			got := Run(in, NextTargets)
			if got == want {
				pass++
			} else if shown < 8 && testing.Verbose() {
				shown++
				t.Logf("%s:\n in:   %.200s\n want: %.200s\n got:  %.200s", name, in, want, got)
			}
		}
		t.Logf("%s: %d/%d", name, pass, len(pairs))
		if pass < ratchet[name] {
			t.Errorf("%s: %d passing, ratchet is %d", name, pass, ratchet[name])
		}
	}
}

// TestDumpFailures writes failing cases to $LCSS_DUMP (debug aid).
func TestDumpFailures(t *testing.T) {
	out := os.Getenv("LCSS_DUMP")
	if out == "" {
		t.Skip("set LCSS_DUMP")
	}
	var b strings.Builder
	for _, name := range []string{"decls", "rules", "heldout"} {
		for _, p := range loadPairs(t, "../testdata/lightningcss/"+name+".json") {
			in := p[0]
			if name == "decls" {
				in = "a{" + in + "}"
			}
			if got := Run(in, NextTargets); got != p[1] {
				b.WriteString(name + "\n IN   " + in + "\n WANT " + p[1] + "\n GOT  " + got + "\n")
			}
		}
	}
	os.WriteFile(out, []byte(b.String()), 0o644)
}

// sheetRatchet: twdiff totals against the reference; may only go down.
var sheetRatchet = map[string]int{"shipped": 957, "next": 1020}

func TestSheets(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"shipped", "../testdata/ref/postiz-pipeline.min.css", "../testdata/ref/shipped/0hyfa9l_9i0cn.css"},
		{"next", "../testdata/ref/postiz-pipeline.css", "../testdata/ref/postiz-pipeline.next.css"},
	} {
		in, err := os.ReadFile(c.in)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(c.want)
		if err != nil {
			t.Fatal(err)
		}
		got := Run(string(in), NextTargets)
		r := cssdiff.Compare(string(want), got)
		n := r.Total()
		t.Logf("%s: twdiff total %d (missing %d, extra %d, changed %d, misordered %d) of %d blocks; byte-identical: %v",
			c.name, n, len(r.Missing), len(r.Extra), len(r.Changed), len(r.Misordered), r.RefBlocks, r.ByteEqual)
		if testing.Verbose() {
			for i, ch := range r.Changed {
				if i >= 5 {
					break
				}
				t.Logf("  changed %.120s\n    want %.200s\n    got  %.200s", ch[0].Key, ch[0].Body, ch[1].Body)
			}
		}
		if n > sheetRatchet[c.name] {
			t.Errorf("%s: %d rules differ, ratchet is %d", c.name, n, sheetRatchet[c.name])
		}
	}
}
