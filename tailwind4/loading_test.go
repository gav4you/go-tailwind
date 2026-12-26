package tailwind4_test

import (
	"errors"
	"os"
	"testing"

	"github.com/gav4you/go4wind/internal/recorded"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// TestLoading builds projects whose plugin or config imports other files.
// LoadModule can read only some of them: with the others it has to say so.
func TestLoading(t *testing.T) {
	cases, err := recorded.Loading("../testdata", tailwind4.LoadModule)
	if err != nil {
		t.Fatal(err)
	}
	read := 0
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			css, err := c.Build()
			var unsupported *tailwind.UnsupportedError
			switch {
			case errors.As(err, &unsupported):
			case css != c.Want || (err != nil) != (c.Error != ""):
				t.Errorf("got %v:\n%s\nwant %s:\n%s", err, css, c.Error, c.Want)
			case err == nil:
				read++
			}
		})
	}
	t.Logf("read %d of %d", read, len(cases))
	if atLeast := 1966; os.Getenv("TAILWIND4_LOADING") == "" && read < atLeast {
		t.Errorf("read %d projects, before it was %d", read, atLeast)
	}
}

// TestConfigs builds random projects with a config or with plugins of their own.
func TestConfigs(t *testing.T) {
	cases, err := recorded.Configs("../testdata", tailwind4.LoadModule)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			c.Test(t)
		})
	}
}
