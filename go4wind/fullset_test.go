package go4wind

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/cssdiff"
)

func gz(t *testing.T, path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(r)
	return string(out)
}

var classRe = regexp.MustCompile(`\.((?:\\[0-9a-fA-F]{1,6} ?|\\.|[A-Za-z0-9_\-\x80-\x{10FFFF}])+)`)
var hexRe = regexp.MustCompile(`\\([0-9a-fA-F]{1,6}) ?|\\(.)`)

func unescape(s string) string {
	return hexRe.ReplaceAllStringFunc(s, func(m string) string {
		sm := hexRe.FindStringSubmatch(m)
		if sm[1] != "" {
			n, _ := strconv.ParseUint(sm[1], 16, 32)
			return string(rune(n))
		}
		return sm[2]
	})
}

// TestEngineFullSet (PM decision 10c, advisor point 6): every class of
// Tailwind 3's full utility set (testdata/lightningcss/twfull.css, made
// by reference/make-tailwind-full.cjs with safelist /.*/), taken from its
// selectors and given to the Go engine as candidates with the default
// config, builds to Tailwind's own output byte for byte, and through the
// Next pipeline to npm lightningcss's.
func TestEngineFullSet(t *testing.T) {
	ref := gz(t, "../testdata/lightningcss/twfull.css.gz")
	refNext := gz(t, "../testdata/lightningcss/twfull.next.css.gz")
	config, err := filepath.Abs("../testdata/default-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Parallel()
	set := map[string]bool{}
	// selectors only: text before each '{'
	for _, part := range strings.Split(ref, "{") {
		i := strings.LastIndexAny(part, "};")
		sel := part[i+1:]
		if strings.Contains(sel, ":") && strings.HasPrefix(strings.TrimSpace(sel), "--") {
			continue
		}
		for _, m := range classRe.FindAllStringSubmatch(sel, -1) {
			set[unescape(m[1])] = true
		}
	}
	var cands []string
	for c := range set {
		cands = append(cands, c)
	}
	sort.Strings(cands)
	t.Logf("%d candidates", len(cands))
	for _, pl := range []Pipeline{PostCSS, Next} {
		res, err := Build(Options{ConfigPath: config, Candidates: cands, Pipeline: pl})
		if err != nil {
			t.Fatal(err)
		}
		want := ref
		if pl == Next {
			want = refNext
		}
		r := cssdiff.Compare(want, res.CSS)
		t.Logf("%s: twdiff total %d (missing %d, extra %d, changed %d, misordered %d) of %d blocks; byte-identical %v",
			pl, r.Total(), len(r.Missing), len(r.Extra), len(r.Changed), len(r.Misordered), r.RefBlocks, r.ByteEqual)
		if !r.ByteEqual {
			t.Errorf("%s: the full set differs from Tailwind's output", pl)
		}
	}
}
