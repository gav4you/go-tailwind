package jsmodule

import (
	"encoding/json"
	"os"
	"testing"
)

// testdata/path.json has what Node's path.posix returns
// (reference/make-path-cases.cjs).
func TestPath(t *testing.T) {
	b, err := os.ReadFile("testdata/path.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Normalize, Dirname, Basename, Extname map[string]string
		IsAbsolute                            map[string]bool
		Join, Relative, Basename2             [][3]string
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	check := func(name string, got, want any, args ...any) {
		if got != want {
			t.Errorf("%s(%q) = %q, Node gives %q", name, args, got, want)
		}
	}
	for p, want := range cases.Normalize {
		check("normalize", Normalize(p), want, p)
	}
	for p, want := range cases.Dirname {
		check("dirname", Dirname(p), want, p)
	}
	for p, want := range cases.Basename {
		check("basename", Basename(p, ""), want, p)
	}
	for p, want := range cases.Extname {
		check("extname", Extname(p), want, p)
	}
	for p, want := range cases.IsAbsolute {
		check("isAbsolute", IsAbs(p), want, p)
	}
	for _, c := range cases.Join {
		check("join", Join(c[0], c[1]), c[2], c[0], c[1])
	}
	for _, c := range cases.Basename2 {
		check("basename", Basename(c[0], c[1]), c[2], c[0], c[1])
	}
	for _, c := range cases.Relative {
		got, err := Relative(c[0], c[1])
		if err != nil {
			t.Error(err)
		}
		check("relative", got, c[2], c[0], c[1])
	}
}
