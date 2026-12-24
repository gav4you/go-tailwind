package tailwind_test

import (
	"testing"

	"github.com/gav4you/go-tailwind/internal/recorded"
	"github.com/gav4you/go-tailwind/tailwind"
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
