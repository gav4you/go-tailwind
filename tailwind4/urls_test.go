package tailwind4

import "testing"

// TestRebaseURLs: the addresses in a stylesheet that another one imports become
// what npm @tailwindcss/node makes of them (reference/tailwind4/urls.mjs).
func TestRebaseURLs(t *testing.T) {
	var recorded struct {
		Values [][4]string // the folder of the stylesheet, that of the other one, the value, the new value
	}
	readRecorded(t, "../testdata/tailwind4/urls.json.gz", &recorded)
	if len(recorded.Values) == 0 {
		t.Fatal("no values")
	}
	for _, v := range recorded.Values {
		n := decl("background", v[2])
		fixes{}.rebaseURLs([]*node{n}, v[0], v[1])
		if n.value != v[3] {
			t.Errorf("%q from %s to %s: %q, want %q", v[2], v[0], v[1], n.value, v[3])
		}
	}
}
