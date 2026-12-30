package jsmath

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestFunctions(t *testing.T) {
	for name, f := range map[string]func(float64) float64{
		"cbrt": Cbrt, "sin": Sin, "cos": Cos, "tan": Tan, "asin": Asin, "acos": Acos, "atan": Atan, "round": Round,
		"exp": Exp, "log": Log, "log2": Log2, "log10": Log10,
	} {
		compare(t, name, func(n []float64) float64 { return f(n[0]) })
	}
	compare(t, "pow", func(n []float64) float64 { return Pow(n[0], n[1]) })
	compare(t, "atan2", func(n []float64) float64 { return Atan2(n[0], n[1]) })
	compare(t, "hypot", func(n []float64) float64 { return Hypot(n...) })
	compare(t, "hypots", func(n []float64) float64 { return Hypot(n...) })
	compare(t, "fixed", func(n []float64) float64 { return Fixed(n[0], int(n[1])) })
}

func TestFormat(t *testing.T) {
	texts(t, "format", func(x float64, text string) {
		if got := Format(x); got != text {
			t.Errorf("Format(%v) = %q, Node gives %q", x, got, text)
		}
	})
}

func TestToBase(t *testing.T) {
	texts(t, "base", func(x float64, text string) {
		digits, want, _ := strings.Cut(text, " ")
		base, err := strconv.Atoi(digits)
		if err != nil {
			t.Fatal(err)
		}
		if got := ToBase(x, base); got != want {
			t.Errorf("ToBase(%v, %d) = %q, Node gives %q", x, base, got, want)
		}
	})
}

func TestToPrecision(t *testing.T) {
	texts(t, "precision", func(x float64, text string) {
		digits, want, _ := strings.Cut(text, " ")
		n, err := strconv.Atoi(digits)
		if err != nil {
			t.Fatal(err)
		}
		if got := ToPrecision(x, n); got != want {
			t.Errorf("ToPrecision(%v, %d) = %q, Node gives %q", x, n, got, want)
		}
	})
}

func TestNumber(t *testing.T) {
	texts(t, "number", func(x float64, text string) {
		if got := Number(text); !same(got, x) {
			t.Errorf("Number(%q) = %v, Node gives %v", text, got, x)
		}
	})
}

func TestParseFloat(t *testing.T) {
	texts(t, "parse", func(x float64, text string) {
		if got := ParseFloat(text); !same(got, x) {
			t.Errorf("ParseFloat(%q) = %v, Node gives %v", text, got, x)
		}
	})
}

func TestParseInt(t *testing.T) {
	texts(t, "integer", func(x float64, text string) {
		digits, s, _ := strings.Cut(text, " ")
		base, err := strconv.ParseInt(digits, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		if got := ParseInt(s, int32(base)); !same(got, x) {
			t.Errorf("ParseInt(%q, %d) = %v, Node gives %v", s, base, got, x)
		}
	})
}

// texts calls f with the pairs of a number and a text in testdata/name.txt.
func texts(t *testing.T, name string, f func(x float64, text string)) {
	b, err := os.ReadFile("testdata/" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		number, text, _ := strings.Cut(line, " ")
		u, err := strconv.ParseUint(number, 16, 64)
		if err != nil {
			t.Fatal(err)
		}
		var s string
		if err := json.Unmarshal([]byte(text), &s); err != nil {
			t.Fatal(err)
		}
		f(math.Float64frombits(u), s)
	}
}

// same says whether two numbers have the same bits, or are both none.
func same(a, b float64) bool {
	return math.Float64bits(a) == math.Float64bits(b) || a != a && b != b
}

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
		if got := f(n); !same(got, want) {
			t.Errorf("%s%v = %v, Node gives %v", name, n, got, want)
		}
	}
}
