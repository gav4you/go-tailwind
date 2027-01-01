package tailwind

import (
	"cmp"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestClassOrder compares with the order that Tailwind gives, see
// reference/make-order-fixtures.cjs.
func TestClassOrder(t *testing.T) {
	f, err := os.Open(cmp.Or(os.Getenv("GO4WIND_CLASS_ORDER"), "../testdata/class-order/tailwind3.json.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var recorded struct {
		Cases []struct {
			Config string
			Lists  [][2]string
		}
	}
	if err := json.NewDecoder(z).Decode(&recorded); err != nil {
		t.Fatal(err)
	}
	lists := 0
	for _, c := range recorded.Cases {
		file := filepath.Join(t.TempDir(), "tailwind.config.js")
		if err := os.WriteFile(file, []byte("module.exports = "+c.Config), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadConfigFile(file, os.ReadFile)
		if err != nil {
			t.Errorf("%v\n%s", err, c.Config)
			continue
		}
		ctx := NewContext(cfg)
		for _, list := range c.Lists {
			names := strings.Fields(list[0])
			order, err := ctx.ClassOrder(names)
			if err != nil {
				t.Errorf("%v\n%s", err, c.Config)
				break
			}
			if got := places(order); got != list[1] {
				t.Errorf("%s\ngot  %s\nwant %s\nwith %s", list[0], got, list[1], c.Config)
			}
			lists++
		}
	}
	t.Log(lists, "lists")
}

// places counts the places of the names from 0 on.
func places(order []int) string {
	known := slices.Compact(slices.Sorted(slices.Values(order)))
	if len(known) > 0 && known[0] < 0 {
		known = known[1:]
	}
	var out []string
	for _, place := range order {
		at, ok := slices.BinarySearch(known, place)
		if !ok {
			at = -1
		}
		out = append(out, strconv.Itoa(at))
	}
	return strings.Join(out, " ")
}
