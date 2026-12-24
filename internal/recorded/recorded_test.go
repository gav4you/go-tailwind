package recorded

import (
	"errors"
	"reflect"
	"testing"

	"github.com/gav4you/go-tailwind/tailwind4"
)

// TestRecorded builds what is recorded of Tailwind 4. Package tailwind4 has
// tests for the same recordings; this one is for Tailwind4 and Check.
func TestRecorded(t *testing.T) {
	suites, err := Tailwind4("../../testdata", tailwind4.LoadModule)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range suites {
		if s.Size() < 1000 {
			t.Errorf("%s: only %d", s.Name, s.Size())
		}
		for _, c := range s.Cases {
			t.Run(c.Name, func(t *testing.T) {
				t.Parallel()
				c.Test(t)
			})
		}
	}
}

func TestCheck(t *testing.T) {
	build := func(css string, err error) func() (string, error) {
		return func() (string, error) { return css, err }
	}
	for _, c := range []struct {
		name string
		Case
		want []Difference
	}{
		{"the same", Case{Want: ".a {\n  b: c;\n}\n", Build: build(".a {\n  b: c;\n}\n", nil)}, nil},
		{"the same error", Case{Error: "no", Build: build("", errors.New("no"))}, nil},
		{"the same error in a config", Case{Error: "no", Build: build("", errors.New("tailwind.config.js:2:1: no"))}, nil},
		{"another error", Case{Error: "no", Build: build("", errors.New("app.css: no"))}, []Difference{{Want: "error: no", Got: "error: app.css: no"}}},
		{"no error", Case{Error: "no", Build: build("", nil)}, []Difference{{Want: "error: no", Got: "no CSS"}}},
		{"an error", Case{Want: ".a {}", Build: build("", errors.New("no"))}, []Difference{{Want: "CSS, without an error", Got: "error: no"}}},
		{"a panic", Case{Want: ".a {}", Build: func() (string, error) { panic("oh") }}, []Difference{{Want: "CSS, without an error", Got: "panic: oh"}}},
		{
			"one declaration",
			Case{Want: "@media print { .a { b: c; d: e } }", Build: build("@media print { .a { b: c; d: f; g: h } }", nil)},
			[]Difference{{Rule: "@media print > .a", Want: "d: e", Got: "d: f; g: h"}},
		},
		{
			"another order in a rule",
			Case{Want: ".a { b: c; d: e }", Build: build(".a { d: e; b: c }", nil)},
			[]Difference{{Rule: ".a", Want: "b: c; d: e", Got: "d: e; b: c"}},
		},
		{
			"one rule more, one less, one moved",
			Case{Want: ".a {b: 1} .c {b: 2} .d {b: 3} .e {b: 4}", Build: build(".d {b: 3} .a {b: 1} .c {b: 2} .f {}", nil)},
			[]Difference{{Rule: ".e", Want: "b: 4"}, {Rule: ".f", Got: "nothing in it"}, {Rule: ".d", Want: "b: 3", Got: "b: 3"}},
		},
		{"space", Case{Want: ".a {\n  b: c\n}", Build: build(".a {\n b: c\n}", nil)}, []Difference{{Want: `"  b: c"`, Got: `" b: c"`}}},
		{
			"class names",
			Case{Classes: []string{"group", "group-hover:p-[1px,2px]"}, Want: `.group:hover .group-hover\:p-\[1px\2c 2px\] { b: c }`, Build: build("", nil)},
			[]Difference{{Rule: `.group:hover .group-hover\:p-\[1px\2c 2px\]`, Class: "group-hover:p-[1px,2px]", Want: "b: c"}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := c.Check().Differences; !reflect.DeepEqual(got, c.want) {
				t.Errorf("got  %#v\nwant %#v", got, c.want)
			}
		})
	}
}

func TestClassOf(t *testing.T) {
	classes := map[string]bool{"a": true, "sm:a": true, "2xl:p-1.5": true, "w-1/2": true, "é": true, "peer": true, "[&_p]:x": true, "!mt-1": true}
	for selector, want := range map[string]string{
		"@media (min-width: 1px) > .sm\\:a":           "sm:a",
		`.\32xl\:p-1\.5`:                              "2xl:p-1.5",
		`.\32 xl\:p-1\.5:hover`:                       "2xl:p-1.5",
		`.w-1\/2::before`:                             "w-1/2",
		`.peer:checked ~ .é`:                          "peer",
		`@layer utilities > .\[\&_p\]\:x > & p`:       "[&_p]:x",
		`.\!mt-1`:                                     "!mt-1",
		`:root, :host`:                                "",
		`@media (min-width: 1.5px) > .unknown > .a\b`: "",
	} {
		if got := classOf(selector, classes); got != want {
			t.Errorf("%s: got %q, want %q", selector, got, want)
		}
	}
}
