package jsmath

import (
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

// testdata/pow.txt has Node's results (reference/make-pow-cases.cjs).
func TestPow(t *testing.T) {
	b, err := os.ReadFile("testdata/pow.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var n [3]float64
		for i, s := range strings.Fields(line) {
			u, err := strconv.ParseUint(s, 16, 64)
			if err != nil {
				t.Fatal(err)
			}
			n[i] = math.Float64frombits(u)
		}
		got, want := Pow(n[0], n[1]), n[2]
		if math.Float64bits(got) != math.Float64bits(want) && !(math.IsNaN(got) && math.IsNaN(want)) {
			t.Errorf("%v ** %v = %v, Node gives %v", n[0], n[1], got, want)
		}
	}
}
