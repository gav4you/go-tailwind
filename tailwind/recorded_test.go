package tailwind_test

import (
	"errors"
	"os"
	"testing"

	"github.com/gav4you/go4wind/internal/recorded"
	"github.com/gav4you/go4wind/tailwind"
)

// TestRecorded builds the stylesheets in Tailwind's own tests and lists of
// unusual class names, and compares with what npm tailwindcss makes of them.
func TestRecorded(t *testing.T) {
	suites, err := recorded.Tailwind3("../testdata", tailwind.ReadConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range suites {
		t.Run(s.Name, func(t *testing.T) {
			for _, c := range s.Cases {
				t.Run(c.Name, func(t *testing.T) { c.Test(t) })
			}
		})
	}
}

// TestLoadingRandom reads the configs of random projects that import files in every way.
func TestLoadingRandom(t *testing.T) {
	cases, err := recorded.Loading3("../testdata", tailwind.ReadConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	read := 0
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			spacing, err := c.Build()
			var unsupported *tailwind.UnsupportedError
			switch {
			case errors.As(err, &unsupported):
			case spacing != c.Want || (err != nil) != (c.Error != ""):
				t.Errorf("got %s %v\nwant %s %s", spacing, err, c.Want, c.Error)
			default:
				read++
			}
		})
	}
	t.Logf("read %d of %d", read, len(cases))
	if atLeast := 1447; os.Getenv("TAILWIND3_LOADING") == "" && read < atLeast {
		t.Errorf("read %d projects, before it was %d", read, atLeast)
	}
}
