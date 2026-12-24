package cli

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gav4you/go-tailwind/tailwind"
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
	command = "gotw"
	if got, want := message(errors.New("no file")), "gotw: no file"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	err := fmt.Errorf("config: %w", &tailwind.UnsupportedError{File: "a.js", Line: 1, Col: 2, What: ".map"})
	got := message(err)
	if want := "gotw: config: a.js:1:2: .map can't be read without a JavaScript engine\n"; !strings.HasPrefix(got, want) || !strings.Contains(got, "gotwjs") {
		t.Errorf("got %q, want %q and where to find gotwjs", got, want)
	}
}
