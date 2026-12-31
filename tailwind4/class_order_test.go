package tailwind4

import (
	"cmp"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// orderedLists are lists of class names with the order that Tailwind gives them.
type orderedLists struct {
	CSS   string
	Lists [][2]string
}

// check compares them. The stylesheet is an argument, since it can ask for more than Tailwind
// was given.
func (r *orderedLists) check(t *testing.T, css string) {
	compiler, err := Compile(css, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, list := range r.Lists {
		names := strings.Fields(list[0])
		order, err := compiler.ClassOrder(names)
		if err != nil {
			t.Fatal(err)
		}
		if got := places(order); got != list[1] {
			t.Errorf("%s\ngot  %s\nwant %s\nwith %s", list[0], got, list[1], css)
		}
	}
}

// TestClassOrder compares with the order that Tailwind gives, see
// reference/tailwind4/class-order.mjs.
func TestClassOrder(t *testing.T) {
	var data struct{ Cases []orderedLists }
	readRecorded(t, cmp.Or(os.Getenv("GO4WIND_CLASS_ORDER"), "../testdata/tailwind4/class-order.json.gz"), &data)
	lists := 0
	for _, c := range data.Cases {
		c.check(t, asked(c.CSS))
		lists += len(c.Lists)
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
