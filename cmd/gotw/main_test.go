package main

import (
	"strings"
	"testing"
)

func TestSplitGlobs(t *testing.T) {
	for in, want := range map[string]string{
		"./**/*.{templ,go}":                   "./**/*.{templ,go}",
		"./**/*.templ,./**/*.go":              "./**/*.templ|./**/*.go",
		"./a/**/*.{ts,tsx}, ../b/*.{html,js}": "./a/**/*.{ts,tsx}|../b/*.{html,js}",
	} {
		if got := strings.Join(splitGlobs(in), "|"); got != want {
			t.Errorf("splitGlobs(%q) = %q, want %q", in, got, want)
		}
	}
}
