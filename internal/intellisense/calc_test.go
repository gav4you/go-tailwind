package intellisense

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"testing"
)

// readJSON reads a file in testdata of the repository.
func readJSON(t *testing.T, name string, into any) {
	t.Helper()
	file, err := os.Open("../../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	unpacked, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(unpacked).Decode(into); err != nil {
		t.Fatal(err)
	}
}

// TestEvaluate compares with @csstools/css-calc, whose values reference/make-calc-fixtures.mjs
// records.
func TestEvaluate(t *testing.T) {
	var cases [][2]*string
	readJSON(t, "calc.json.gz", &cases)
	known := 0
	for _, c := range cases {
		expression, want := *c[0], "none"
		if c[1] != nil {
			known++
			// It leaves a whole number as it is written: "+2px"
			var ok bool
			if want, ok = Evaluate(*c[1]); !ok {
				t.Errorf("%s: can't read %s", expression, *c[1])
			}
		}
		got, ok := Evaluate(expression)
		if !ok {
			got = "none"
		}
		if got != want {
			t.Errorf("%s: got %s, want %s", expression, got, want)
		}
	}
	if len(cases) < 4000 || known < 1000 {
		t.Errorf("only %d expressions, %d of them with a value", len(cases), known)
	}
}
