// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/cssdiff"
)

// The wider differential corpus of PM decision 10c (testdata/sheets, from
// reference/make-sheets.cjs): four MIT real-world sheets, Tailwind 3.4.17's
// own .test.css fixtures, every rule of each alone, and the css`...`
// literals of Tailwind's tests, all against npm lightningcss 1.33.0.
var realSheets = []string{"bootstrap", "pico", "open-props", "open-props-normalize", "bulma",
	"tailwind-arbitrary-values", "tailwind-basic-usage", "tailwind-raw-content", "tailwind-variants"}

// realSheetRatchet: whole-sheet twdiff totals; may only go down.
var realSheetRatchet = map[string]int{
	"bootstrap": 0, "pico": 0, "open-props": 0, "open-props-normalize": 0, "bulma": 0,
	"tailwind-arbitrary-values": 0, "tailwind-basic-usage": 0, "tailwind-raw-content": 0, "tailwind-variants": 0,
}

// realRulesRatchet: per-rule failures (and the Tailwind test literals);
// may only go down.
var realRulesRatchet = map[string]int{
	"bootstrap": 0, "pico": 0, "open-props": 0, "open-props-normalize": 0, "bulma": 0,
	"tailwind-arbitrary-values": 0, "tailwind-basic-usage": 0, "tailwind-raw-content": 0, "tailwind-variants": 0,
	"twtests": 0,
}

func TestRealSheets(t *testing.T) {
	for _, name := range realSheets {
		in := readData(t, "../../testdata/sheets/"+name+".css.gz")
		want := readData(t, "../../testdata/sheets/"+name+".next.css.gz")
		got := safeRun(string(in))
		r := cssdiff.Compare(string(want), got)
		n := r.Total()
		t.Logf("%s: twdiff total %d (missing %d, extra %d, changed %d, misordered %d) of %d blocks; byte-identical: %v",
			name, n, len(r.Missing), len(r.Extra), len(r.Changed), len(r.Misordered), r.RefBlocks, r.ByteEqual)
		if strings.HasPrefix(got, "PANIC: ") {
			t.Logf("  %s", got)
		}
		if n > realSheetRatchet[name] {
			t.Errorf("%s: %d blocks differ, ratchet is %d", name, n, realSheetRatchet[name])
		}
	}
}

func loadRealRules(t *testing.T) map[string][][2]string {
	var rules map[string][][2]string
	if err := json.Unmarshal(readData(t, "../../testdata/sheets/rules.json.gz"), &rules); err != nil {
		t.Fatal(err)
	}
	var tw [][2]string
	if err := json.Unmarshal(readData(t, "../../testdata/sheets/twtests.json.gz"), &tw); err != nil {
		t.Fatal(err)
	}
	rules["twtests"] = tw
	return rules
}

func TestRealRules(t *testing.T) {
	rules := loadRealRules(t)
	names := append(append([]string(nil), realSheets...), "twtests")
	for _, name := range names {
		bad, panics := 0, 0
		for _, p := range rules[name] {
			got := safeRun(p[0])
			if strings.HasPrefix(got, "PANIC: ") {
				panics++
			}
			if got != p[1] {
				bad++
			}
		}
		t.Logf("%s: %d of %d rules differ (%d panics)", name, bad, len(rules[name]), panics)
		if bad > realRulesRatchet[name] {
			t.Errorf("%s: %d rules differ, ratchet is %d", name, bad, realRulesRatchet[name])
		}
	}
}

// TestDumpRealRules writes the differing rules to $LCSS_DUMP (debug aid),
// sorted by sheet; LCSS_ONLY picks one sheet.
func TestDumpRealRules(t *testing.T) {
	out := os.Getenv("LCSS_DUMP")
	if out == "" {
		t.Skip("set LCSS_DUMP")
	}
	only := os.Getenv("LCSS_ONLY")
	rules := loadRealRules(t)
	var names []string
	for n := range rules {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		if only != "" && only != name {
			continue
		}
		for _, p := range rules[name] {
			if got := safeRun(p[0]); got != p[1] {
				b.WriteString(name + "\n IN   " + p[0] + "\n WANT " + p[1] + "\n GOT  " + got + "\n")
			}
		}
	}
	os.WriteFile(out, []byte(b.String()), 0o644)
}
