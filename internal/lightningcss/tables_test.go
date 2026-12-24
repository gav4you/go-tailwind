// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestEnumsDigest (PM decision 10b): every keyword list the port uses is read
// from data/enums.json, which reference/export-lightningcss-tables.cjs makes
// from the crates' sources and stamps with a digest of its lists. The digest
// is recomputed here, so a list edited by hand instead of regenerated fails.
func TestEnumsDigest(t *testing.T) {
	var b strings.Builder
	keys := func(m map[string]bool) []string {
		var l []string
		for k := range m {
			l = append(l, k)
		}
		sort.Strings(l)
		return l
	}
	set := func(f func(add func(string))) map[string]bool {
		m := map[string]bool{}
		f(func(k string) { m[k] = true })
		return m
	}
	en := set(func(add func(string)) {
		for k := range enumsFile().Enums {
			add(k)
		}
	})
	for _, k := range keys(en) {
		b.WriteString(k + "=" + strings.Join(enumsFile().Enums[k], ",") + "\n")
	}
	for _, k := range keys(set(func(add func(string)) {
		for k := range enumsFile().LengthUnits {
			add(k)
		}
	})) {
		b.WriteString("unit:" + k + "=" + enumsFile().LengthUnits[k] + "\n")
	}
	for _, k := range keys(set(func(add func(string)) {
		for k := range enumsFile().NamedColors {
			add(k)
		}
	})) {
		c := enumsFile().NamedColors[k]
		b.WriteString("color:" + k + "=" + strconv.Itoa(int(c[0])) + "," + strconv.Itoa(int(c[1])) + "," + strconv.Itoa(int(c[2])) + "\n")
	}
	for _, k := range keys(set(func(add func(string)) {
		for k := range enumsFile().ShortColors {
			add(k)
		}
	})) {
		b.WriteString("short:" + k + "=" + enumsFile().ShortColors[k] + "\n")
	}
	sum := sha256.Sum256([]byte(b.String()))
	if got := hex.EncodeToString(sum[:]); got != enumsFile().Digest {
		t.Fatalf("data/enums.json lists do not match their digest (%s, recorded %s): regenerate with reference/export-lightningcss-tables.cjs", got, enumsFile().Digest)
	}
}

// TestTablesFresh reruns the generator in --check mode when the sources are
// at hand: LIGHTNINGCSS_SRC (a checkout at v1.33.0) and CSSPARSER_SRC
// (cssparser 0.37.0's crate source), and node with reference/node_modules.
func TestTablesFresh(t *testing.T) {
	lc, cp := os.Getenv("LIGHTNINGCSS_SRC"), os.Getenv("CSSPARSER_SRC")
	if lc == "" || cp == "" {
		t.Skip("set LIGHTNINGCSS_SRC and CSSPARSER_SRC to check data/ against the sources")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found")
	}
	out, err := exec.Command(node, filepath.Join("..", "..", "reference", "export-lightningcss-tables.cjs"), "--check", lc, cp).CombinedOutput()
	if err != nil {
		t.Fatalf("data/ is stale:\n%s", out)
	}
}
