package jsmath

import (
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestPow(t *testing.T)  { compare(t, "pow", func(n []float64) float64 { return Pow(n[0], n[1]) }) }
func TestCbrt(t *testing.T) { compare(t, "cbrt", func(n []float64) float64 { return Cbrt(n[0]) }) }

// compare calls f with the numbers in testdata/name.txt, which has Node's
// results (reference/make-math-cases.cjs).
func compare(t *testing.T, name string, f func(n []float64) float64) {
	b, err := os.ReadFile("testdata/" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var n []float64
		for _, s := range strings.Fields(line) {
			u, err := strconv.ParseUint(s, 16, 64)
			if err != nil {
				t.Fatal(err)
			}
			n = append(n, math.Float64frombits(u))
		}
		n, want := n[:len(n)-1], n[len(n)-1]
		got := f(n)
		if math.Float64bits(got) != math.Float64bits(want) && !(math.IsNaN(got) && math.IsNaN(want)) {
			t.Errorf("%s%v = %v, Node gives %v", name, n, got, want)
		}
	}
}
