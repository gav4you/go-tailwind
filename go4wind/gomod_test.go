package go4wind

import (
	"reflect"
	"slices"
	"testing"
)

func TestParseGoMod(t *testing.T) {
	got, ok := parseGoMod([]byte(`// Deprecated: "not" anymore
module example.com/app // module example.com/no

go 1.24.0

toolchain go1.25.1

require (
	example.com/a v1.0.0
	"example.com/b" v1.2.3 // indirect
	// example.com/no v1.0.0
	example.com/C v0.1.0
	example.com/d v1.0.0

	example.com/e v1.0.0+incompatible
)

require example.com/f v1.0.0

replace example.com/a => ../a

replace (
	example.com/C => example.com/fork v1.1.0
	example.com/d v1.0.0 => example.com/d v1.0.1
	example.com/e v0.9.0 => ./e
)

exclude example.com/f v0.9.0

retract [v1.0.0, v1.1.0]

retract (
	v0.1.0
	v0.2.0
)

tool example.com/a/cmd

ignore ./node_modules

ignore (
	static
)

godebug default=go1.21
`))
	want := goMod{"example.com/app", "go1.24.0", []requirement{
		{"example.com/a", "../a", ""},
		{"example.com/b", "example.com/b", "v1.2.3"},
		{"example.com/C", "example.com/fork", "v1.1.0"},
		{"example.com/d", "example.com/d", "v1.0.1"},
		{"example.com/e", "example.com/e", "v1.0.0+incompatible"},
		{"example.com/f", "example.com/f", "v1.0.0"},
	}, []string{"./node_modules", "static"}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v\nwant %+v", got, ok, want)
	}

	for _, text := range []string{
		"",
		"go 1.24\n",
		"module\n",
		"module a\n\nrequire (\n\tb v1.0.0\n",
		"module a\n\nrequire b\n",
		"module a\n\nrequire b v1.0.0\nrequire b v1.1.0\n",
		"module a\n\nrequire b v1.0.0\nexclude b v1.0.0\n",
		"module a\n\nrequire b v1.0.0\nreplace b => \"../b c\"\n",
		"module a\n\nreplace b\n",
		"module a\n\nnew b\n",
	} {
		if m, ok := parseGoMod([]byte(text)); ok {
			t.Errorf("%q gives %+v", text, m)
		}
	}

	// What a module needs is also read from a file with something else in it.
	m, ok := parseGoMod([]byte("module a\n\nnew b\n\nrequire (\n\tc v1.0.0\n\td\n\t\"e f\" v1.0.0\n\tg v1.0.0\n)\n"))
	if want := []requirement{{"c", "c", "v1.0.0"}, {"g", "g", "v1.0.0"}}; ok || !slices.Equal(m.requires, want) {
		t.Errorf("got %+v, %v, want %+v", m.requires, ok, want)
	}
}
