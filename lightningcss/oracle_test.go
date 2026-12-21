// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"encoding/json"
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
var ratchet = map[string]int{"decls": 3369, "rules": 3782, "heldout": 14}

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

// splitTopLevel splits minified CSS into its top-level rules.
func splitTopLevel(css string) []string {
	var out []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(css); i++ {
		c := css[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				out = append(out, css[start:i+1])
				start = i + 1
			}
		case c == ';' && depth == 0:
			out = append(out, css[start:i+1])
			start = i + 1
		}
	}
	if start < len(css) {
		out = append(out, css[start:])
	}
	return out
}

// ruleDiff counts the rules of want missing from got (as multisets).
func ruleDiff(want, got string) (int, int, []string) {
	w, g := splitTopLevel(want), splitTopLevel(got)
	have := map[string]int{}
	for _, r := range g {
		have[r]++
	}
	var missing []string
	for _, r := range w {
		if have[r] > 0 {
			have[r]--
		} else {
			missing = append(missing, r)
		}
	}
	return len(missing), len(w), missing
}

// sheetRatchet: rules of the reference that differ; may only go down.
var sheetRatchet = map[string]int{"shipped": 1126, "next": 1190}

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
		n, total, missing := ruleDiff(string(want), got)
		t.Logf("%s: %d of %d rules differ; byte-identical: %v", c.name, n, total, got == string(want))
		if testing.Verbose() {
			for i, m := range missing {
				if i >= 5 {
					break
				}
				t.Logf("  missing: %.200s", m)
			}
		}
		if n > sheetRatchet[c.name] {
			t.Errorf("%s: %d rules differ, ratchet is %d", c.name, n, sheetRatchet[c.name])
		}
	}
}
