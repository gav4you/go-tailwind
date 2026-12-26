package jslang

import (
	"encoding/json"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestDefault(t *testing.T) {
	if runtime.GOOS == "windows" {
		if got := Default(); len(got) < 2 {
			t.Errorf("the language of the system is %q", got)
		}
		return
	}
	// What Node 24.24.0 says with these variables.
	for _, tt := range [][4]string{
		{"", "", "", ""},
		{"C", "", "", "en-US"},
		{"C.UTF-8", "", "", "en-US"},
		{"POSIX", "da_DK.UTF-8", "", "en-US"},
		{"da_DK.UTF-8", "en_US", "en_US", "da-DK"},
		{"cs", "", "", "cs"},
	} {
		t.Setenv("LC_ALL", tt[0])
		t.Setenv("LC_MESSAGES", tt[1])
		t.Setenv("LANG", tt[2])
		if got := Default(); got != tt[3] {
			t.Errorf("%q: got %q, want %q", tt[:3], got, tt[3])
		}
	}
}

// TestNumberFormat compares with what Node writes (reference/make-language-cases.cjs).
// NUMBERS is another file of such cases.
func TestNumberFormat(t *testing.T) {
	name := os.Getenv("NUMBERS")
	if name == "" {
		name = "testdata/numbers.jsonl"
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	failed := 0
	for line := range strings.Lines(string(data)) {
		var c [4]any
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			t.Fatal(err)
		}
		options := c[0].(map[string]any)
		x, err := strconv.ParseFloat(c[1].(string), 64)
		if err != nil {
			t.Fatal(err)
		}
		f, err := NewNumberFormat(func(name string) any {
			if options[name] == "NaN" {
				return math.NaN()
			}
			return options[name]
		})
		var got, problem any
		if _, ok := err.(RangeError); ok {
			problem = "RangeError"
		} else if err != nil {
			problem = err.Error()
		} else {
			got = f.Format(x)
		}
		if got != c[2] || problem != c[3] {
			if failed++; failed > 20 {
				t.Fatal("and more")
			}
			t.Errorf("%s: got %v, %v", strings.TrimSpace(line), got, problem)
		}
	}
	for _, tt := range [][2]any{{"style", "currency"}, {"notation", "compact"}, {"signDisplay", "always"}, {"useGrouping", "?"}, {"maximumFractionDigits", "2"}} {
		_, err := NewNumberFormat(func(name string) any {
			if name == tt[0] {
				return tt[1]
			}
			return nil
		})
		if want := Unsupported(tt[0].(string)); err != want {
			t.Errorf("%v: got %v, want %v", tt, err, want)
		}
	}
}
