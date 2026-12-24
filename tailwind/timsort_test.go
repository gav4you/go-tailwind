package tailwind

import (
	"encoding/json"
	"os"
	"testing"
)

// TestSort compares v8Sort with Node, which sorted the same lists
// (reference/make-sort-cases.cjs): the order, also where the comparison contradicts
// itself, and how often it is asked.
func TestSort(t *testing.T) {
	b, err := os.ReadFile("../testdata/sort.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Length, Seed, Run, Range, Comparison, M, Compared int
		Hash                                              uint32
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	comparisons := []func(a, b, m int) int{
		func(a, b, _ int) int { return a - b },
		func(a, b, m int) int { return (a*7+b*13)%m - 3 },
		func(a, b, m int) int {
			if (a^b)%m == 0 {
				return a%5 - b%5
			}
			return a - b
		},
	}
	for _, c := range cases {
		list, order := make([]int, c.Length), make([]int, c.Length)
		x := int64(c.Seed)
		for i := range list {
			x = x * 48271 % 2147483647
			list[i], order[i] = i/c.Run*2+int(x%int64(c.Range)), i
		}
		compared, hash := 0, uint32(0)
		for _, i := range v8Sort(order, func(i, j int) int {
			compared++
			return comparisons[c.Comparison](list[i], list[j], c.M)
		}) {
			hash = hash*31 + uint32(i)
		}
		if compared != c.Compared || hash != c.Hash {
			t.Errorf("%+v: got %d comparisons and the hash %d", c, compared, hash)
		}
	}
}
