package gotwjs_test

import (
	"testing"

	"github.com/gav4you/go4wind/gotwjs"
	"github.com/gav4you/go4wind/internal/recorded"
	"github.com/gav4you/go4wind/tailwind"
)

// TestRecorded builds the stylesheets in Tailwind's own tests whose configs
// package tailwind cannot read by itself.
func TestRecorded(t *testing.T) {
	plain, err := recorded.Tailwind3("../testdata", tailwind.ReadConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	suites, err := recorded.Tailwind3("../testdata", gotwjs.ReadConfig)
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range suites {
		for j, c := range s.Cases {
			if plain[i].Cases[j].Check().Unread == "" {
				continue
			}
			t.Run(c.Name, func(t *testing.T) {
				c.Test(t)
			})
		}
	}
}
