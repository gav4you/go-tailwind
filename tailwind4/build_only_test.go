package tailwind4

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"testing"
)

// TestBuildOnly builds the recorded stylesheets several times with other class names. A
// Compiler that has forgotten those of the builds before makes the same as a new one.
// With BUILD_ONLY_SEED it does so for all of them and with other names.
func TestBuildOnly(t *testing.T) {
	seed, step := uint64(1), 16
	if text := os.Getenv("BUILD_ONLY_SEED"); text != "" {
		n, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		seed, step = n, 1
	}
	var upstream struct{ Files map[string][]recorded }
	readRecorded(t, "../testdata/tailwind4/upstream.json.gz", &upstream)
	var cases []recorded
	for _, name := range slices.Sorted(maps.Keys(upstream.Files)) {
		cases = append(cases, upstream.Files[name]...)
	}
	for _, name := range []string{"stylesheets", "plugins", "configs", "optimize"} {
		var data struct{ Cases []recorded }
		readRecorded(t, "../testdata/tailwind4/"+name+".json.gz", &data)
		cases = append(cases, data.Cases...)
	}
	names := []string{"[&_p]:flex", "[&__p]:flex", "[&_p]:hover:grid", "hover:foo", "foo:flex", "--color-red-500", "--spacing", "not-group-hover/x:flex"}
	for _, r := range cases {
		for _, b := range r.Builds {
			names = append(names, b.Candidates...)
		}
	}
	slices.Sort(names)
	names = slices.Compact(names)

	random, built, failed := rand.New(rand.NewPCG(seed, 0)), 0, 0
	for i := int(seed) % step; i < len(cases); i += step {
		r := cases[i]
		if r.JS {
			continue
		}
		c, err := r.compile("")
		if err != nil {
			continue
		}
		var own []string
		for _, b := range r.Builds {
			own = append(own, b.Candidates...)
		}
		for range 3 {
			var classes []string
			for range random.IntN(8) {
				if len(own) > 0 {
					classes = append(classes, own[random.IntN(len(own))])
				}
			}
			for range random.IntN(20) {
				classes = append(classes, names[random.IntN(len(names))])
			}
			got, gotErr := c.BuildOnly(classes)
			fresh, err := r.compile("")
			if err != nil {
				t.Fatal(err)
			}
			want, wantErr := fresh.Build(classes)
			built++
			if fmt.Sprint(gotErr) != fmt.Sprint(wantErr) {
				t.Errorf("%d: %s\n\n%q\n\nerror: %v\nwant:  %v", i, r.CSS, classes, gotErr, wantErr)
			} else if got != want {
				t.Errorf("%d: %s\n\n%q\n\n%s", i, r.CSS, classes, difference(got, want))
			}
			if gotErr != nil {
				failed++
				if c, err = r.compile(""); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if t.Logf("%d builds, %d of them with an error, from %d names", built, failed, len(names)); built < 1500 {
		t.Error("that is not enough")
	}
}

// TestBuildOnlyForgets gives a Compiler other class names many times, as an editor does in
// a long day. It must not remember all of them, nor count what it made for them.
func TestBuildOnlyForgets(t *testing.T) {
	const css = "@theme { --spacing: 1px } @tailwind utilities;"
	test := func(options Options, builds int, build func(c *Compiler, i int) (string, error)) {
		t.Helper()
		c, err := Compile(css, options)
		if err != nil {
			t.Fatal(err)
		}
		for i := range builds {
			if i%50 == 0 {
				fresh, err := Compile(css, options)
				if err != nil {
					t.Fatal(err)
				}
				want, _ := build(fresh, i)
				if got, err := build(c, i); err != nil || got != want {
					t.Fatalf("build %d: error %v, %s", i, err, difference(got, want))
				}
			} else if _, err := build(c, i); err != nil {
				t.Fatalf("build %d: %v", i, err)
			}
		}
	}
	most := 0
	test(Options{}, 200, func(c *Compiler, i int) (string, error) {
		classes := make([]string, 200)
		for j := range classes {
			classes[j] = fmt.Sprintf("hover:w-%d", i*len(classes)+j)
		}
		css, err := c.BuildOnly(classes)
		most = max(most, len(c.ds.parsed))
		return css, err
	})
	if most <= maxRemembered || most > maxRemembered+1000 {
		t.Errorf("it remembers %d class names", most)
	}
	test(Options{MaxCSS: 1}, 2000, func(c *Compiler, i int) (string, error) {
		return c.BuildOnly([]string{"hover:flex", "focus:flex", fmt.Sprintf("aria-%c:flex", 'a'+i%2)}) // the order of the variants is another one
	})
}
