package tailwind

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestParseJSON reads random texts, most of them with a mistake, with the reader of a
// config and with encoding/json.
func TestParseJSON(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	pick := func(from ...string) string { return from[r.IntN(len(from))] }
	space := func() string { return pick("", "", "", " ", "\n\t", "\r\n ", "\u00a0") }
	text := func() string {
		s := `"`
		for range r.IntN(4) {
			s += pick("a", "é", "😀", " ", "/", `\/`, `\"`, `\\`, `\n`, `\b\f\r\t`, `\u00e9`, `\u0000`, `\ud83d\ude00`, `\ud83d`,
				`\ude00\ud83d`, `\ud83d\u0041`, `\uD83D`, `\u12`, `\x41`, `\'`, "\t", "\x7f", "\u2028", "\ufffd", "\xff", "\xed\xa0\xbd")
		}
		return s + `"`
	}
	var value func(depth int) string
	value = func(depth int) string {
		s := space()
		switch n := r.IntN(9); {
		case n < 2 && depth < 4:
			s += "{"
			for i := range r.IntN(4) * r.IntN(8) {
				if i > 0 {
					s += ","
				}
				s += space() + pick(text(), text(), `"a"`, `"b"`, `"1"`, `"01"`, `"20"`, `"-1"`, `"4294967294"`, `"4294967295"`, `"__proto__"`) + space() + ":" + value(depth+1)
			}
			s += space() + "}"
		case n < 4 && depth < 4:
			s += "["
			for i := range r.IntN(4) {
				if i > 0 {
					s += ","
				}
				s += value(depth + 1)
			}
			s += space() + "]"
		case n < 6:
			s += text()
		case n < 8:
			s += pick("0", "-0", "1", "-1.50", "1e3", "1E+2", "2.5e-7", "1e400", "-1e400", "1e-400", "123456789012345678901234567890", "01", "+1", ".5", "1.", "1e", "-", "0x10", "NaN", "Infinity")
		default:
			s += pick("true", "false", "null", "null", "nul", "True", "undefined")
		}
		return s + space()
	}
	valid := 0
	for range 40_000 {
		s := value(0)
		if r.IntN(4) == 0 { // one more mistake, which may be none
			i := r.IntN(len(s))
			s = s[:i] + pick("", ",", `"`, "}", "]", "{", "[", ":", "1", "\\", "//", "\x00") + s[i+r.IntN(2):]
		}
		got, err := ParseJSON([]byte(s))
		want, wantErr := decodeJSON([]byte(s))
		if !reflect.DeepEqual(got, want) || fmt.Sprint(err) != fmt.Sprint(wantErr) {
			t.Fatalf("%q\ngot  %#v, %v\nwant %#v, %v", s, got, err, want, wantErr)
		}
		if err == nil {
			valid++
		}
	}
	if valid < 10_000 {
		t.Errorf("only %d texts without a mistake", valid)
	}
	for _, n := range []int{9_999, 10_000, 10_001, 10_002, 100_000} {
		s := strings.Repeat("[", n) + strings.Repeat("]", n)
		_, err := ParseJSON([]byte(s))
		if _, want := decodeJSON([]byte(s)); fmt.Sprint(err) != fmt.Sprint(want) {
			t.Errorf("%d lists in each other: %v, want %v", n, err, want)
		}
	}
}

// TestObj changes objects at random, with few keys and with many, and compares them with
// a map and a list of its keys.
func TestObj(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for range 2_000 {
		o, names, values := NewObj(), []string{}, map[string]any{}
		if r.IntN(2) == 0 {
			o = &Obj{}
		}
		keys := 1 + r.IntN(3*maxFew)
		for i := range r.IntN(100) {
			k := fmt.Sprint("k", r.IntN(keys))
			if r.IntN(4) == 0 {
				k = fmt.Sprint(r.IntN(keys))
			}
			switch _, has := values[k]; r.IntN(5) {
			case 0:
				o.Delete(k)
				delete(values, k)
				names = slices.DeleteFunc(names, func(name string) bool { return name == k })
			case 1:
				before, copied := o, o.Clone()
				if o = copied; r.IntN(2) == 0 {
					o = cloneDeep(before).(*Obj)
				}
				before.Set("only in the other", true)
				before.Delete(k)
			case 2:
				names = slices.Clone(names)
				r.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
				slices.SortStableFunc(names, compareKeys) // as these are in every object
				o.order(slices.Clone(names))
			default:
				o.Set(k, float64(i))
				if values[k] = float64(i); !has {
					names = append(names, k)
					slices.SortStableFunc(names, compareKeys)
				}
			}
			got := map[string]any{}
			var order []string
			for k, v := range o.All() {
				order, got[k] = append(order, k), v
				if w, ok := o.Get(k); !ok || w != v {
					t.Fatalf("Get(%q) is %v, %v and not %v", k, w, ok, v)
				}
			}
			if !slices.Equal(order, names) || !slices.Equal(o.keys(), names) || !maps.Equal(got, values) || o.Len() != len(names) {
				t.Fatalf("got  %v %v\nwant %v %v", order, got, names, values)
			}
			if _, ok := o.Get(k); ok != o.Has(k) || ok != slices.Contains(names, k) {
				t.Fatalf("Has(%q) is %v", k, ok)
			}
		}
	}
}

// compareKeys sorts keys that are numbers in front of the others.
func compareKeys(a, b string) int {
	n, isNumber := isArrayIndex(a)
	m, other := isArrayIndex(b)
	switch {
	case isNumber && other:
		return int(n) - int(m)
	case isNumber:
		return -1
	case other:
		return 1
	}
	return 0
}
