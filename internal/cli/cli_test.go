package cli

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
)

func TestSplitGlobs(t *testing.T) {
	for in, want := range map[string]string{
		"./**/*.{templ,go}":                   "./**/*.{templ,go}",
		"./**/*.templ,./**/*.go":              "./**/*.templ|./**/*.go",
		"./a/**/*.{ts,tsx}, ../b/*.{html,js}": "./a/**/*.{ts,tsx}|../b/*.{html,js}",
	} {
		if got := strings.Join(SplitGlobs(in), "|"); got != want {
			t.Errorf("SplitGlobs(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMessage(t *testing.T) {
	command = "go4wind"
	if got, want := message(errors.New("no file")), "go4wind: no file"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	err := fmt.Errorf("config: %w", &tailwind.UnsupportedError{File: "a.js", Line: 1, Col: 2, What: ".map"})
	got := message(err)
	if want := "go4wind: config: a.js:1:2: .map can't be read without a JavaScript engine\n"; !strings.HasPrefix(got, want) || !strings.Contains(got, "go4windjs") {
		t.Errorf("got %q, want %q and where to find go4windjs", got, want)
	}
}
