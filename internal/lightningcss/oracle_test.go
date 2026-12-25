// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/cssdiff"
)

// readData reads a testdata file, gunzipping a .gz one.
func readData(t testing.TB, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasSuffix(path, ".gz") {
		r, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if b, err = io.ReadAll(r); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

// safeRun is Run with a panic or an error turned into an output that never
// matches.
func safeRun(in string) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = fmt.Sprintf("PANIC: %v", r)
		}
	}()
	res, err := Run(in, NextTargets)
	if err != nil {
		return fmt.Sprintf("ERROR: %v", err)
	}
	return res.CSS
}

func loadPairs(t testing.TB, path string) [][2]string {
	b := readData(t, path)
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
var ratchet = map[string]int{"decls": 3610, "rules": 4928, "heldout": 42, "upstream": 2614, "twfull-decls": 117648}

// oracleFiles: decls/rules/heldout come from Postiz's sheet and Tailwind's
// fixtures (make-lightningcss-fixtures.cjs); upstream from lightningcss's own
// unit tests (harvest-lightningcss-tests.cjs); twfull-decls from Tailwind's
// full utility set (make-tailwind-full.cjs).
var oracleFiles = map[string]string{
	"decls": "decls.json", "rules": "rules.json", "heldout": "heldout.json",
	"upstream": "upstream.json", "twfull-decls": "twfull-decls.json.gz",
}

func TestOracle(t *testing.T) {
	for _, name := range []string{"decls", "rules", "heldout", "upstream", "twfull-decls"} {
		pairs := loadPairs(t, "../../testdata/lightningcss/"+oracleFiles[name])
		pass, shown, panics := 0, 0, 0
		for _, p := range pairs {
			in, want := p[0], p[1]
			if name == "decls" || name == "twfull-decls" {
				in = "a{" + in + "}"
			}
			got := safeRun(in)
			if strings.HasPrefix(got, "PANIC: ") {
				panics++
			}
			if got == want {
				pass++
			} else if shown < 8 && testing.Verbose() {
				shown++
				t.Logf("%s:\n in:   %.200s\n want: %.200s\n got:  %.200s", name, in, want, got)
			}
		}
		t.Logf("%s: %d/%d (%d panics)", name, pass, len(pairs), panics)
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
	only := os.Getenv("LCSS_ONLY")
	for _, name := range []string{"decls", "rules", "heldout", "upstream", "twfull-decls"} {
		if only != "" && only != name {
			continue
		}
		for _, p := range loadPairs(t, "../../testdata/lightningcss/"+oracleFiles[name]) {
			in := p[0]
			if name == "decls" || name == "twfull-decls" {
				in = "a{" + in + "}"
			}
			if got := safeRun(in); got != p[1] {
				b.WriteString(name + "\n IN   " + in + "\n WANT " + p[1] + "\n GOT  " + got + "\n")
			}
		}
	}
	os.WriteFile(out, []byte(b.String()), 0o644)
}

// sheetRatchet: twdiff totals against the reference; may only go down.
var sheetRatchet = map[string]int{"shipped": 0, "next": 0, "twfull": 0}

func TestSheets(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"shipped", "../../testdata/ref/postiz-pipeline.min.css", "../../testdata/ref/shipped/0hyfa9l_9i0cn.css"},
		{"next", "../../testdata/ref/postiz-pipeline.css", "../../testdata/ref/postiz-pipeline.next.css"},
		{"twfull", "../../testdata/lightningcss/twfull.css.gz", "../../testdata/lightningcss/twfull.next.css.gz"},
	} {
		in, want := readData(t, c.in), readData(t, c.want)
		got := safeRun(string(in))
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
